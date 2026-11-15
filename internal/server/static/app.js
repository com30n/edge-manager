const form = document.querySelector("#route-form");
const routesEl = document.querySelector("#routes");
const countEl = document.querySelector("#count");
const formTitle = document.querySelector("#form-title");
const formSubtitle = document.querySelector("#form-subtitle");
const formMessage = document.querySelector("#form-message");
const tableMessage = document.querySelector("#table-message");
const template = document.querySelector("#route-template");
const refreshButton = document.querySelector("#refresh");
const newHostButton = document.querySelector("#new-host");
const resetButton = document.querySelector("#reset-form");
const searchInput = document.querySelector("#search");
const schemeFilter = document.querySelector("#scheme-filter");
const statusFilter = document.querySelector("#status-filter");
const managedNamespaceEl = document.querySelector("#managed-namespace");
const readOnlyPanel = document.querySelector(".readonly-panel");
const readOnlyCount = document.querySelector("#readonly-count");
const readOnlyMessage = document.querySelector("#readonly-message");
const readOnlyNamespaces = document.querySelector("#readonly-namespaces");

let routes = [];
let readOnlySnapshots = [];
let pendingDeleteName = "";
let appConfig = {
  namespace: "edge-proxy",
  readOnly: { enabled: true },
  routing: { ingress: true, gateway: false },
  defaults: {
    scheme: "http",
    ingressClassName: "nginx",
    servicePorts: { http: 80, https: 443 },
    path: "/",
    pathType: "Prefix",
    tls: true,
    sslRedirect: true,
  },
  endpointSlice: { addressType: "IPv4" },
  externalDNS: { enabled: true, hostnameAnnotation: "external-dns.alpha.kubernetes.io/hostname", defaultAnnotations: {} },
  ingress: { defaultAnnotations: {}, backendProtocolAnnotation: "", sslRedirectAnnotation: "" },
  gateway: { parentRefs: [] },
};

async function api(path, options = {}) {
  const response = await fetch(path, {
    headers: { "Content-Type": "application/json", ...(options.headers || {}) },
    ...options,
  });
  if (!response.ok) {
    const body = await response.json().catch(() => ({ error: response.statusText }));
    throw new Error(body.error || response.statusText);
  }
  if (response.status === 204) return null;
  return response.json();
}

async function loadRoutes() {
  tableMessage.textContent = "Loading...";
  routes = await api("/api/hosts");
  pendingDeleteName = "";
  tableMessage.textContent = "";
  renderRoutes();
  await loadReadOnly();
}

async function loadReadOnly() {
  if (!appConfig.readOnly?.enabled) {
    readOnlyPanel.hidden = true;
    return;
  }
  readOnlyMessage.textContent = "Loading...";
  try {
    readOnlySnapshots = await api("/api/read-only");
    readOnlyMessage.textContent = "";
    renderReadOnly();
  } catch (error) {
    readOnlyPanel.hidden = false;
    readOnlyNamespaces.innerHTML = "";
    readOnlyCount.textContent = "Read-only namespace overview is unavailable.";
    readOnlyMessage.textContent = error.message;
  }
}

async function loadConfig() {
  const config = await api("/api/config");
  appConfig = {
    ...appConfig,
    ...config,
    defaults: {
      ...appConfig.defaults,
      ...(config.defaults || {}),
      servicePorts: {
        ...appConfig.defaults.servicePorts,
        ...(config.defaults?.servicePorts || {}),
      },
    },
    externalDNS: {
      ...appConfig.externalDNS,
      ...(config.externalDNS || {}),
    },
    readOnly: {
      ...appConfig.readOnly,
      ...(config.readOnly || {}),
    },
    routing: {
      ...appConfig.routing,
      ...(config.routing || {}),
    },
    ingress: {
      ...appConfig.ingress,
      ...(config.ingress || {}),
    },
    gateway: {
      ...appConfig.gateway,
      ...(config.gateway || {}),
    },
    endpointSlice: {
      ...appConfig.endpointSlice,
      ...(config.endpointSlice || {}),
    },
  };
  managedNamespaceEl.textContent = appConfig.namespace || "edge-proxy";
  syncProviderControls();
  syncGatewayParentOptions();
}

function renderRoutes() {
  const visibleRoutes = filteredRoutes();
  routesEl.innerHTML = "";
  countEl.textContent =
    visibleRoutes.length === routes.length
      ? `${routes.length} ${routes.length === 1 ? "record" : "records"}`
      : `Showing ${visibleRoutes.length} of ${routes.length}`;

  if (visibleRoutes.length === 0) {
    const empty = document.createElement("tr");
    empty.innerHTML = '<td colspan="4" class="empty">No hosts match the current filters.</td>';
    routesEl.append(empty);
    return;
  }

  for (const route of visibleRoutes) {
    const row = template.content.firstElementChild.cloneNode(true);
    row.dataset.name = route.name;
    row.classList.toggle("selected", form.elements.name.value === route.name);
    row.querySelector(".route-cell").append(hostSummary(route));
    row.querySelector(".upstream-cell").append(upstreamSummary(route));
    row.querySelector(".kube-cell").append(kubernetesSummary(route));
    row.querySelector(".row-actions").append(rowActions(route));
    routesEl.append(row);
  }
}

function renderReadOnly() {
  readOnlyNamespaces.innerHTML = "";
  const snapshots = readOnlySnapshots.filter((item) => (item.routes || []).length > 0);
  readOnlyPanel.hidden = !appConfig.readOnly?.enabled || snapshots.length === 0;
  const total = snapshots.reduce((sum, item) => sum + (item.routes || []).length, 0);
  readOnlyCount.textContent =
    total === 0
      ? "No read-only routes outside the managed namespace."
      : `${total} read-only routes in ${snapshots.length} ${snapshots.length === 1 ? "namespace" : "namespaces"}`;

  for (const snapshot of snapshots) {
    const details = document.createElement("details");
    details.className = "namespace-details";
    details.open = true;
    const summary = document.createElement("summary");
    const title = document.createElement("span");
    title.textContent = snapshot.namespace;
    const count = document.createElement("span");
    count.className = "namespace-count";
    count.textContent = `${snapshot.routes.length} routes`;
    summary.append(title, count);
    details.append(summary);

    const wrap = document.createElement("div");
    wrap.className = "readonly-table-wrap table-wrap";
    const table = document.createElement("table");
    table.className = "readonly-table";
    table.innerHTML = `
      <colgroup>
        <col class="readonly-route-col" />
        <col class="readonly-kube-col" />
        <col class="readonly-status-col" />
      </colgroup>
      <thead>
        <tr>
          <th>Route</th>
          <th>Cluster objects</th>
          <th>Status</th>
        </tr>
      </thead>
      <tbody></tbody>
    `;
    const tbody = table.querySelector("tbody");
    for (const route of snapshot.routes) {
      const row = document.createElement("tr");
      const routeCell = document.createElement("td");
      routeCell.className = "route-cell";
      routeCell.append(readOnlyRouteSummary(route));

      const kubeCell = document.createElement("td");
      kubeCell.className = "kube-cell";
      kubeCell.append(readOnlyKubernetesSummary(route));

      const statusCell = document.createElement("td");
      statusCell.className = "kube-cell";
      statusCell.append(readOnlyStatusSummary(route));

      row.append(routeCell, kubeCell, statusCell);
      tbody.append(row);
    }
    wrap.append(table);
    details.append(wrap);
    readOnlyNamespaces.append(details);
  }
}

function filteredRoutes() {
  const query = searchInput.value.trim().toLowerCase();
  const scheme = schemeFilter.value;
  const status = statusFilter.value;
  return routes.filter((route) => {
    const haystack = [
      route.name,
      route.host,
      route.targetIP,
      route.targetPort,
      route.routeType,
      formatGatewayRef(route.gatewayParentRef),
      route.status?.loadBalancer,
      route.status?.httpRoute,
      route.status?.endpointSlice,
    ]
      .filter(Boolean)
      .join(" ")
      .toLowerCase();
    const matchesSearch = query === "" || haystack.includes(query);
    const matchesScheme = scheme === "all" || route.scheme === scheme;
    const matchesStatus = status === "all" || routeType(route) === status;
    return matchesSearch && matchesScheme && matchesStatus;
  });
}

function rowActions(route) {
  const wrapper = document.createElement("div");
  wrapper.className = "action-stack";

  if (pendingDeleteName === route.name) {
    const confirm = document.createElement("button");
    confirm.type = "button";
    confirm.className = "danger solid";
    confirm.textContent = "Confirm";
    confirm.addEventListener("click", () => confirmDelete(route));

    const cancel = document.createElement("button");
    cancel.type = "button";
    cancel.className = "secondary";
    cancel.textContent = "Cancel";
    cancel.addEventListener("click", () => {
      pendingDeleteName = "";
      renderRoutes();
    });

    wrapper.append(confirm, cancel);
    return wrapper;
  }

  const edit = document.createElement("button");
  edit.type = "button";
  edit.className = "secondary";
  edit.textContent = "Edit";
  edit.addEventListener("click", () => fillForm(route));

  const remove = document.createElement("button");
  remove.type = "button";
  remove.className = "danger";
  remove.textContent = "Delete";
  remove.addEventListener("click", () => {
    pendingDeleteName = route.name;
    tableMessage.textContent = `Confirm deletion of ${route.name}.`;
    renderRoutes();
  });

  wrapper.append(edit, remove);
  return wrapper;
}

async function confirmDelete(route) {
  tableMessage.textContent = `Deleting ${route.name}...`;
  try {
    await api(`/api/hosts/${route.name}`, { method: "DELETE" });
    routes = routes.filter((item) => item.name !== route.name);
    if (form.elements.name.value === route.name) {
      clearForm();
    } else {
      pendingDeleteName = "";
      renderRoutes();
    }
    tableMessage.textContent = `Deleted ${route.name}.`;
  } catch (error) {
    tableMessage.textContent = error.message;
  }
}

function fillForm(route) {
  formTitle.textContent = `Edit ${route.name}`;
  formSubtitle.textContent = route.host || "Service-only route";
  form.elements.name.value = route.name || "";
  form.elements.routeType.value = routeType(route);
  form.elements.host.value = route.host || "";
  form.elements.targetIP.value = route.targetIP || "";
  form.elements.targetPort.value = route.targetPort || "";
  form.elements.scheme.value = route.scheme || defaultScheme();
  form.elements.servicePort.value = route.servicePort || defaultServicePort(route);
  form.elements.path.value = route.path || defaultPath();
  form.elements.pathType.value = route.pathType || defaultPathType();
  form.elements.ingressClassName.value = route.ingressClassName || defaultIngressClassName();
  form.elements.gatewayParentRef.value = serializeGatewayRef(route.gatewayParentRef || defaultGatewayParentRef());
  form.elements.tls.checked = route.tls !== false;
  form.elements.sslRedirect.checked = route.sslRedirect !== false;
  form.elements.extraAnnotations.value = route.extraAnnotations
    ? JSON.stringify(route.extraAnnotations, null, 2)
    : "";
  document.querySelector(".advanced").open = Boolean(route.extraAnnotations && Object.keys(route.extraAnnotations).length);
  syncProviderVisibility();
  formMessage.textContent = "";
  pendingDeleteName = "";
  renderRoutes();
  form.elements.name.focus();
}

function clearForm() {
  form.reset();
  formTitle.textContent = "New host";
  formSubtitle.textContent = "Create a reverse-proxy record.";
  form.elements.scheme.value = defaultScheme();
  form.elements.routeType.value = defaultRouteType();
  form.elements.path.value = defaultPath();
  form.elements.pathType.value = defaultPathType();
  form.elements.ingressClassName.value = defaultIngressClassName();
  form.elements.gatewayParentRef.value = serializeGatewayRef(defaultGatewayParentRef());
  form.elements.servicePort.value = defaultServicePort({ scheme: form.elements.scheme.value });
  form.elements.tls.checked = appConfig.defaults.tls !== false;
  form.elements.sslRedirect.checked = appConfig.defaults.sslRedirect !== false;
  document.querySelector(".advanced").open = false;
  syncProviderVisibility();
  formMessage.textContent = "";
  pendingDeleteName = "";
  renderRoutes();
}

function readForm() {
  const extraText = form.elements.extraAnnotations.value.trim();
  let extraAnnotations = {};
  if (extraText) {
    extraAnnotations = JSON.parse(extraText);
  }
  return {
    name: form.elements.name.value.trim(),
    routeType: form.elements.routeType.value,
    host: form.elements.host.value.trim(),
    targetIP: form.elements.targetIP.value.trim(),
    targetPort: Number(form.elements.targetPort.value),
    scheme: form.elements.scheme.value,
    servicePort: Number(form.elements.servicePort.value || 0),
    path: form.elements.path.value.trim() || defaultPath(),
    pathType: form.elements.pathType.value || defaultPathType(),
    ingressClassName: form.elements.ingressClassName.value.trim() || defaultIngressClassName(),
    gatewayParentRef: parseGatewayRef(form.elements.gatewayParentRef.value),
    tls: form.elements.tls.checked,
    sslRedirect: form.elements.sslRedirect.checked,
    extraAnnotations,
  };
}

function badge(text, tone) {
  const item = document.createElement("span");
  item.className = `badge ${tone}`;
  item.textContent = text;
  return item;
}

function defaultServicePort(route) {
  return route.scheme === "https" ? Number(appConfig.defaults.servicePorts.https || 443) : Number(appConfig.defaults.servicePorts.http || 80);
}

function defaultScheme() {
  return appConfig.defaults.scheme || "http";
}

function defaultPath() {
  return appConfig.defaults.path || "/";
}

function defaultPathType() {
  return appConfig.defaults.pathType || "Prefix";
}

function defaultIngressClassName() {
  return appConfig.defaults.ingressClassName || "nginx";
}

function defaultRouteType() {
  if (appConfig.routing?.ingress !== false) return "ingress";
  return "gateway";
}

function routeType(route) {
  return route.routeType || (route.status?.httpRoute ? "gateway" : "ingress");
}

function defaultGatewayParentRef() {
  return appConfig.gateway?.parentRefs?.[0] || {};
}

function serializeGatewayRef(ref = {}) {
  if (!ref.name) return "";
  return [ref.namespace || "", ref.name || "", ref.sectionName || ""].join("/");
}

function parseGatewayRef(value) {
  const [namespace, name, sectionName] = String(value || "").split("/");
  return { namespace, name, sectionName };
}

function formatGatewayRef(ref = {}) {
  if (!ref.name) return "";
  const namespace = ref.namespace ? `${ref.namespace}/` : "";
  const section = ref.sectionName ? `:${ref.sectionName}` : "";
  return `${namespace}${ref.name}${section}`;
}

function syncProviderControls() {
  setOptionAvailable(form.elements.routeType, "ingress", appConfig.routing?.ingress !== false);
  setOptionAvailable(form.elements.routeType, "gateway", appConfig.routing?.gateway === true);
  setOptionAvailable(statusFilter, "ingress", appConfig.routing?.ingress !== false);
  setOptionAvailable(statusFilter, "gateway", appConfig.routing?.gateway === true);
  if (form.elements.routeType.selectedOptions[0]?.hidden) {
    form.elements.routeType.value = defaultRouteType();
  }
  if (statusFilter.selectedOptions[0]?.hidden) {
    statusFilter.value = "all";
  }
  syncProviderVisibility();
}

function setOptionAvailable(select, value, available) {
  const option = [...select.options].find((item) => item.value === value);
  if (!option) return;
  option.hidden = !available;
  option.disabled = !available;
}

function syncGatewayParentOptions() {
  const select = form.elements.gatewayParentRef;
  select.innerHTML = "";
  const parentRefs = appConfig.gateway?.parentRefs || [];
  if (parentRefs.length === 0) {
    const option = document.createElement("option");
    option.value = "";
    option.textContent = "No gateway configured";
    select.append(option);
    return;
  }
  for (const ref of parentRefs) {
    const option = document.createElement("option");
    option.value = serializeGatewayRef(ref);
    option.textContent = formatGatewayRef(ref);
    select.append(option);
  }
}

function syncProviderVisibility() {
  const isGateway = form.elements.routeType.value === "gateway";
  document.querySelectorAll(".ingress-only").forEach((item) => {
    item.hidden = isGateway;
  });
  document.querySelectorAll(".gateway-only").forEach((item) => {
    item.hidden = !isGateway;
  });
}

function upstreamSummary(route) {
  const wrapper = document.createElement("div");
  wrapper.className = "upstream-summary";
  const scheme = route.scheme || "http";
  const meta = document.createElement("div");
  meta.className = "upstream-meta";
  meta.append(badge(scheme.toUpperCase(), scheme === "https" ? "https" : "http"));
  const label = document.createElement("span");
  label.className = "summary-label";
  label.textContent = "Target";
  meta.append(label);
  const address = document.createElement("span");
  address.className = "target-address";
  address.textContent = `${route.targetIP || "?"}:${route.targetPort || "?"}`;
  wrapper.append(meta, address);
  return wrapper;
}

function syncServicePortWithScheme() {
  const current = form.elements.servicePort.value.trim();
  const defaultPorts = [
    String(appConfig.defaults.servicePorts.http || 80),
    String(appConfig.defaults.servicePorts.https || 443),
  ];
  if (current !== "" && !defaultPorts.includes(current)) return;
  form.elements.servicePort.value = defaultServicePort({ scheme: form.elements.scheme.value });
}

function hostSummary(route) {
  const wrapper = document.createElement("div");
  wrapper.className = "host-summary";
  if (!route.host) {
    const name = document.createElement("strong");
    name.textContent = route.name;
    const fallback = document.createElement("span");
    fallback.className = "route-meta";
    fallback.textContent = `No public host · ${routeType(route) === "gateway" ? "Gateway API" : "Ingress"}`;
    wrapper.append(name, fallback);
    return wrapper;
  }
  const link = document.createElement("a");
  link.className = "host";
  link.href = `${route.scheme === "https" ? "https" : "http"}://${route.host}`;
  link.target = "_blank";
  link.rel = "noopener noreferrer";
  link.textContent = route.host;
  const name = document.createElement("span");
  name.className = "route-meta";
  name.textContent = `${route.name} · ${routeType(route) === "gateway" ? "Gateway API" : "Ingress"}`;
  wrapper.append(link, name);
  return wrapper;
}

function kubernetesSummary(route) {
  const wrapper = document.createElement("div");
  wrapper.className = "kube-summary";
  const servicePort = route.servicePort || defaultServicePort(route);
  wrapper.append(kubeLine("Service", `:${servicePort} -> :${route.targetPort || "?"}`));
  if (routeType(route) === "gateway") {
    wrapper.append(kubeLine("HTTPRoute", httpRouteState(route), route.status?.httpRoute ? "" : "warn"));
    wrapper.append(kubeLine("Gateway", formatGatewayRef(route.gatewayParentRef) || "Not configured", route.gatewayParentRef?.name ? "" : "warn"));
  } else {
    wrapper.append(kubeLine("Ingress", ingressState(route), route.host ? "" : "warn"));
  }
  wrapper.append(kubeLine("EndpointSlice", route.status?.endpointSlice || "Missing", route.status?.endpointSlice ? "" : "warn"));
  return wrapper;
}

function readOnlyRouteSummary(route) {
  const wrapper = document.createElement("div");
  wrapper.className = "host-summary";
  const hosts = route.hosts || [];
  if (hosts.length === 0) {
    const name = document.createElement("strong");
    name.textContent = route.name;
    const fallback = document.createElement("span");
    fallback.className = "route-meta";
    fallback.textContent = `No public host · ${readOnlyProviderLabel(route)}`;
    wrapper.append(name, fallback);
    return wrapper;
  }

  const link = document.createElement("a");
  link.className = "host";
  link.href = `${route.tls ? "https" : "http"}://${hosts[0]}`;
  link.target = "_blank";
  link.rel = "noopener noreferrer";
  link.textContent = hosts[0];
  link.title = hosts.join(", ");

  const meta = document.createElement("span");
  meta.className = "route-meta";
  meta.textContent = `${route.name} · ${readOnlyProviderLabel(route)}${hosts.length > 1 ? ` · +${hosts.length - 1} ${hosts.length === 2 ? "host" : "hosts"}` : ""}`;
  wrapper.append(link, meta);
  return wrapper;
}

function readOnlyKubernetesSummary(route) {
  const wrapper = document.createElement("div");
  wrapper.className = "kube-summary";
  wrapper.append(kubeLine("Namespace", route.namespace || "Unknown"));
  if (route.kind === "HTTPRoute") {
    const gateways = route.parentRefs?.map(formatGatewayRef).join(", ") || "Not configured";
    wrapper.append(kubeLine("Gateway", gateways, route.parentRefs?.length ? "" : "warn"));
  } else {
    wrapper.append(kubeLine("Class", route.ingressClass || "Default"));
  }
  return wrapper;
}

function readOnlyStatusSummary(route) {
  const wrapper = document.createElement("div");
  wrapper.className = "kube-summary";
  wrapper.append(kubeLine("Provider", route.kind));
  if (route.kind === "HTTPRoute") {
    wrapper.append(kubeLine("TLS", route.tls ? "Enabled" : "Off"));
    return wrapper;
  }
  wrapper.append(kubeLine("Address", route.loadBalancer || "Waiting for LB", route.loadBalancer ? "" : "warn"));
  return wrapper;
}

function readOnlyProviderLabel(route) {
  return route.kind === "HTTPRoute" ? "Gateway API" : "Ingress";
}

function ingressState(route) {
  if (!route.host) return "No public host";
  if (route.status?.loadBalancer) return route.status.loadBalancer;
  return "Waiting for LB";
}

function httpRouteState(route) {
  if (route.status?.httpRoute) return route.status.httpRoute;
  return route.host ? "Pending" : "No public host";
}

function kubeLine(label, value, tone = "") {
  const line = document.createElement("div");
  line.className = "kube-line";
  const name = document.createElement("span");
  name.className = `kube-label ${tone}`.trim();
  name.textContent = label;
  const detail = document.createElement("span");
  detail.className = "kube-value";
  detail.textContent = value;
  line.append(name, detail);
  return line;
}

function escapeHTML(value) {
  return String(value).replace(/[&<>"']/g, (char) => ({
    "&": "&amp;",
    "<": "&lt;",
    ">": "&gt;",
    '"': "&quot;",
    "'": "&#039;",
  })[char]);
}

form.addEventListener("submit", async (event) => {
  event.preventDefault();
  formMessage.textContent = "Saving...";
  try {
    const route = readForm();
    await api(`/api/hosts/${route.name}`, {
      method: "PUT",
      body: JSON.stringify(route),
    });
    await loadRoutes();
    const saved = routes.find((item) => item.name === route.name);
    if (saved) fillForm(saved);
    formMessage.textContent = "Saved.";
  } catch (error) {
    formMessage.textContent = error.message;
  }
});

refreshButton.addEventListener("click", () => loadRoutes().catch((error) => {
  tableMessage.textContent = error.message;
}));
newHostButton.addEventListener("click", clearForm);
resetButton.addEventListener("click", clearForm);
searchInput.addEventListener("input", renderRoutes);
schemeFilter.addEventListener("change", renderRoutes);
statusFilter.addEventListener("change", renderRoutes);
form.elements.scheme.addEventListener("change", syncServicePortWithScheme);
form.elements.routeType.addEventListener("change", syncProviderVisibility);

async function init() {
  try {
    await loadConfig();
  } catch (error) {
    formMessage.textContent = `Using built-in defaults: ${error.message}`;
  }
  clearForm();
  await loadRoutes();
}

init().catch((error) => {
  tableMessage.textContent = error.message;
  routesEl.innerHTML = '<tr><td colspan="4" class="empty">Unable to load hosts.</td></tr>';
});
