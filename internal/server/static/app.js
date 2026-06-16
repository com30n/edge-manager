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

let routes = [];
let pendingDeleteName = "";
let appConfig = {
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
    ingress: {
      ...appConfig.ingress,
      ...(config.ingress || {}),
    },
    endpointSlice: {
      ...appConfig.endpointSlice,
      ...(config.endpointSlice || {}),
    },
  };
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
      route.status?.loadBalancer,
      route.status?.endpointSlice,
    ]
      .filter(Boolean)
      .join(" ")
      .toLowerCase();
    const matchesSearch = query === "" || haystack.includes(query);
    const matchesScheme = scheme === "all" || route.scheme === scheme;
    const hasIngress = Boolean(route.host);
    const matchesStatus =
      status === "all" ||
      (status === "ingress" && hasIngress) ||
      (status === "service-only" && !hasIngress);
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
  form.elements.host.value = route.host || "";
  form.elements.targetIP.value = route.targetIP || "";
  form.elements.targetPort.value = route.targetPort || "";
  form.elements.scheme.value = route.scheme || defaultScheme();
  form.elements.servicePort.value = route.servicePort || defaultServicePort(route);
  form.elements.path.value = route.path || defaultPath();
  form.elements.pathType.value = route.pathType || defaultPathType();
  form.elements.ingressClassName.value = route.ingressClassName || defaultIngressClassName();
  form.elements.tls.checked = route.tls !== false;
  form.elements.sslRedirect.checked = route.sslRedirect !== false;
  form.elements.extraAnnotations.value = route.extraAnnotations
    ? JSON.stringify(route.extraAnnotations, null, 2)
    : "";
  document.querySelector(".advanced").open = Boolean(route.extraAnnotations && Object.keys(route.extraAnnotations).length);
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
  form.elements.path.value = defaultPath();
  form.elements.pathType.value = defaultPathType();
  form.elements.ingressClassName.value = defaultIngressClassName();
  form.elements.servicePort.value = defaultServicePort({ scheme: form.elements.scheme.value });
  form.elements.tls.checked = appConfig.defaults.tls !== false;
  form.elements.sslRedirect.checked = appConfig.defaults.sslRedirect !== false;
  document.querySelector(".advanced").open = false;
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
    host: form.elements.host.value.trim(),
    targetIP: form.elements.targetIP.value.trim(),
    targetPort: Number(form.elements.targetPort.value),
    scheme: form.elements.scheme.value,
    servicePort: Number(form.elements.servicePort.value || 0),
    path: form.elements.path.value.trim() || defaultPath(),
    pathType: form.elements.pathType.value || defaultPathType(),
    ingressClassName: form.elements.ingressClassName.value.trim() || defaultIngressClassName(),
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
    fallback.textContent = "No ingress host";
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
  name.textContent = route.name;
  wrapper.append(link, name);
  return wrapper;
}

function kubernetesSummary(route) {
  const wrapper = document.createElement("div");
  wrapper.className = "kube-summary";
  const servicePort = route.servicePort || defaultServicePort(route);
  wrapper.append(kubeLine("Service", `:${servicePort} -> :${route.targetPort || "?"}`));
  wrapper.append(kubeLine("Ingress", ingressState(route), route.host ? "" : "warn"));
  wrapper.append(kubeLine("EndpointSlice", route.status?.endpointSlice || "Missing", route.status?.endpointSlice ? "" : "warn"));
  return wrapper;
}

function ingressState(route) {
  if (!route.host) return "No public host";
  if (route.status?.loadBalancer) return route.status.loadBalancer;
  return "Waiting for LB";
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
