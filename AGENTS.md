# Repository Guidelines

## Project Structure

Edge Manager is a Go web service for managing Kubernetes reverse-proxy routes. Keep changes in the package that owns the behavior:

- `cmd/edge-manager/`: process entry point, dependency wiring, HTTP server startup.
- `internal/config/`: environment parsing for `EDGE_*` settings. Add new runtime knobs here first.
- `internal/kube/`: Kubernetes and Gateway API client construction from in-cluster config or `KUBECONFIG`.
- `internal/proxy/`: core Kubernetes logic. This renders, lists, applies, validates, and deletes `Ingress` or Gateway API `HTTPRoute`, selector-less `Service`, and `EndpointSlice` objects.
- `internal/server/`: HTTP API, embedded static assets, and response models such as `/api/config`.
- `internal/server/static/`: dependency-free HTML/CSS/JS UI. UI defaults should come from `/api/config`, not duplicated constants.
- `charts/edge-manager/`: Helm chart. Add install-time options in `values.yaml` and wire them through templates.
- `README.md`: user-facing setup notes. Update it when chart values, APIs, or install behavior changes.

## Implementation Notes

Managed routes are discovered through ownership labels, especially `app.kubernetes.io/part-of` from `managedLabels.partOf`. Generated managed objects also carry the annotation `managed-by: edge-manager`. Do not modify existing Kubernetes objects unless they carry this project’s configured ownership labels.

The apply path uses Kubernetes server-side apply for:

- `Service`: selector-less `ClusterIP` service with a named `http` or `https` port.
- `EndpointSlice`: manual endpoint target for the service.
- `Ingress`: host/path routing plus generated annotations.
- `HTTPRoute`: Gateway API route with configured parentRefs and the generated Service as backend.

Create/update expects a public DNS host and creates either an ingress-backed or gateway-backed route based on `routeType`. Listing may still show existing managed service-only records. Keep examples generic: use `app.example.com` and documentation IPs such as `192.0.2.10`; never commit private IPs, real home domains, kubeconfigs, tokens, or user-specific hostnames.

Ingress defaults, Gateway parent refs, external-dns annotations, path type, service ports, endpoint address type, and ownership labels are configurable. Avoid hardcoding `nginx`, Gateway names, external-dns keys, private domains, or target networks in Go or frontend code.

## Configuration Surface

The Helm chart maps these values to `EDGE_*` env vars:

- `targetNamespace`: namespace where managed route objects are created.
- `routing.ingress.enabled`, `routing.gateway.enabled`, `routing.gateway.parentRefs`: route provider availability and selectable Gateway parents.
- `readOnly.enabled`: cluster-wide read-only namespace overview for unmanaged Ingress/HTTPRoute objects.
- `ingressClassName`: default generated ingress class.
- `fieldManager`: server-side apply manager name.
- `managedLabels.partOf`, `managedLabels.managedBy`: ownership/discovery labels.
- `defaults.scheme`, `defaults.servicePorts.http`, `defaults.servicePorts.https`.
- `defaults.path`, `defaults.pathType`, `defaults.tls`, `defaults.sslRedirect`.
- `endpointSlice.addressType`: usually `IPv4`, optionally `IPv6` or `FQDN`.
- `externalDNS.enabled`, `externalDNS.hostnameAnnotation`, `externalDNS.defaultAnnotations`.
- `ingressController.backendProtocolAnnotation`, `ingressController.sslRedirectAnnotation`, `ingressController.defaultAnnotations`.
- `ingress.*`: ingress for the Edge Manager UI itself.
- Standard chart options: `image.*`, `serviceAccount.*`, `rbac.create`, `resources`, `nodeSelector`, `tolerations`, and `affinity`.

## Installation Agent Workflow

When asked to install this project into a user’s cluster, first gather the required facts. Do not guess cluster-specific values.

Ask for:

- Kubernetes access method: current `kubectl` context, kubeconfig path, or in-cluster install constraints.
- Release version to install and GitHub Packages owner, for example `0.2.0` from `oci://ghcr.io/<owner>/charts/edge-manager`.
- Custom image repository/tag only if the user explicitly wants to test a fork or development build.
- Release namespace for the app, for example `edge-manager`.
- Target namespace for managed routes, for example `edge-proxy`.
- Whether Helm may create the service account and RBAC.
- Ingress controller and generated route `ingressClassName`.
- Whether generated records should support Ingress, Gateway API, or both.
- Gateway API parent references, if `routing.gateway.enabled=true`.
- Whether cluster-wide read-only route overview should be enabled.
- Public host for the Edge Manager UI, or whether UI ingress should stay disabled.
- TLS behavior for the UI ingress and generated route ingresses.
- external-dns usage: enabled/disabled, hostname annotation key, TTL/target annotations if needed.
- Ingress-controller annotations: backend protocol key, SSL redirect key, cert-manager issuer, Traefik middlewares, or other defaults.
- Default upstream scheme and service ports.
- EndpointSlice address type.
- Resource requests/limits and scheduling constraints if the cluster requires them.

Then prepare a user-specific values file outside committed source, for example `/tmp/edge-manager-values.yaml`, and deploy the released OCI chart with:

```sh
helm upgrade --install edge-manager oci://ghcr.io/<owner>/charts/edge-manager \
  --version <version> \
  --namespace <release-namespace> \
  --create-namespace \
  -f /tmp/edge-manager-values.yaml
```

After deployment, verify:

- `kubectl rollout status deployment/edge-manager -n <release-namespace>`
- `kubectl get pod,svc,ingress -n <release-namespace>`
- `kubectl auth can-i create ingress -n <targetNamespace> --as system:serviceaccount:<release-namespace>:<serviceAccount>` when Ingress routing is enabled.
- `kubectl auth can-i create httproute.gateway.networking.k8s.io -n <targetNamespace> --as system:serviceaccount:<release-namespace>:<serviceAccount>` when Gateway routing is enabled.
- `GET /api/config` returns the intended defaults.
- The UI loads and can list existing managed routes.

Use the source checkout chart only for development or when the user explicitly asks to install an unreleased build. In that case, set `image.repository` and `image.tag` in the values file to the custom image the user provides.

## Development Commands

- `go test ./...` runs Go tests.
- `go run ./cmd/edge-manager` starts the service locally; set `KUBECONFIG` and `EDGE_*` variables as needed.
- `docker build -t edge-manager:local .` builds a local image.
- `helm lint charts/edge-manager` validates the chart.
- `helm template edge-manager charts/edge-manager` renders manifests for review.

## Testing Guidelines

Use Go’s `testing` package, `client-go` fake clients, and `sigs.k8s.io/gateway-api` fake clients for manifest behavior. Add or update tests for defaulting, generated annotations, ownership labels, path type, EndpointSlice address type, validation failures, and merge behavior across `Ingress`, `HTTPRoute`, `Service`, and `EndpointSlice`.

For UI changes, verify the rendered page, not just `node --check`. Check that the table is readable, no text overlaps, `/api/config` defaults appear in the form, and desktop layout has no horizontal overflow.

## Change Hygiene

Run `gofmt` on Go changes. Keep frontend dependency-free unless there is a strong reason. Update `README.md` whenever install options or public APIs change. Keep cluster-specific values out of Git unless the user explicitly asks for a private deployment overlay.

## Release Hygiene

Releases are driven by SemVer git tags like `v0.2.0`. Do not invent a second versioning scheme. The `Release` workflow derives the image tag, Helm chart version, chart appVersion, and packaged chart image default from the tag.

Use Conventional Commits for changelog automation. Update `CHANGELOG.md` with `git-cliff` before creating a release commit, and keep release-only commits in the form `chore(release): prepare vX.Y.Z`. See `docs/release.md` for the checklist and artifact names.
