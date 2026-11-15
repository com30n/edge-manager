# Edge Manager

Edge Manager is a Kubernetes-native replacement for small reverse proxy managers. Instead of storing proxy records in a standalone application, it creates ordinary Kubernetes `Ingress` or Gateway API `HTTPRoute`, selector-less `Service`, and `EndpointSlice` objects. Your ingress or gateway controller routes traffic, ExternalDNS creates DNS records, and cert-manager or your controller can handle TLS certificates.

This is useful for homelab and internal-platform setups where the upstream service already exists on a LAN or another reachable network address, but you want DNS, routing, and ownership to stay visible in Kubernetes.

## How It Works

For every host entry, Edge Manager applies these objects in `targetNamespace`:

- `Ingress` or `HTTPRoute`: public host, path, routing provider, and annotations.
- `Service`: stable in-cluster backend referenced by the route object.
- `EndpointSlice`: manually points the Service at the target IP and port.

The web UI and JSON API manage only objects with the configured ownership labels and the `managed-by: edge-manager` annotation. Existing user-managed Kubernetes objects are left alone.

## Requirements

- Kubernetes cluster with `networking.k8s.io/v1` Ingress and EndpointSlice support.
- `kubectl` and Helm 3.
- An ingress controller, for example ingress-nginx, Traefik, HAProxy, or another controller that supports Kubernetes Ingress.
- Optional: Gateway API CRDs and a gateway controller if you want to create `HTTPRoute` records.
- ExternalDNS configured for your DNS provider, such as Cloudflare, Route53, RFC2136, Pi-hole, or an AdGuard Home webhook provider.
- Optional: cert-manager, if you want Kubernetes-managed certificates.

Edge Manager does not configure DNS or certificates by itself. It writes the Kubernetes objects and annotations those controllers consume.

## Example Platform Setup

The commands below are examples for a new cluster. Adapt versions, provider values, email addresses, and domain names for your environment.

### Ingress Controller

Example with ingress-nginx:

```sh
helm upgrade --install ingress-nginx ingress-nginx \
  --repo https://kubernetes.github.io/ingress-nginx \
  --namespace ingress-nginx \
  --create-namespace

kubectl wait --namespace ingress-nginx \
  --for=condition=ready pod \
  --selector=app.kubernetes.io/component=controller \
  --timeout=120s

kubectl get service ingress-nginx-controller --namespace ingress-nginx
```

Record the external IP or hostname of the controller. Your DNS records should point there.

### Gateway API

Gateway API routing is optional. Install the Gateway API CRDs and a compatible gateway controller before enabling `routing.gateway.enabled`. For example, Gateway API CRDs can be installed from the upstream release bundle:

```sh
kubectl apply -f https://github.com/kubernetes-sigs/gateway-api/releases/download/v1.4.1/standard-install.yaml
```

Then create or reuse a `Gateway` object and pass it through `routing.gateway.parentRefs`.

### ExternalDNS

ExternalDNS watches Kubernetes resources and writes records to a DNS provider. Edge Manager creates Ingress hosts and, by default, adds `external-dns.alpha.kubernetes.io/hostname`.

Install the Helm chart:

```sh
helm repo add external-dns https://kubernetes-sigs.github.io/external-dns/
helm repo update
```

Example `external-dns-values.yaml` for an RFC2136-compatible DNS server:

```yaml
provider:
  name: rfc2136

sources:
  - ingress

domainFilters:
  - example.com

registry: txt
txtOwnerId: edge-manager-example
policy: sync

extraArgs:
  - --rfc2136-host=192.0.2.53
  - --rfc2136-port=53
  - --rfc2136-zone=example.com
  - --rfc2136-tsig-secret-alg=hmac-sha256
  - --rfc2136-tsig-axfr

env:
  - name: EXTERNAL_DNS_RFC2136_TSIG_KEYNAME
    valueFrom:
      secretKeyRef:
        name: external-dns-rfc2136
        key: tsig-keyname
  - name: EXTERNAL_DNS_RFC2136_TSIG_SECRET
    valueFrom:
      secretKeyRef:
        name: external-dns-rfc2136
        key: tsig-secret
```

Create the secret and install ExternalDNS:

```sh
kubectl create namespace external-dns
kubectl -n external-dns create secret generic external-dns-rfc2136 \
  --from-literal=tsig-keyname=externaldns-key \
  --from-literal=tsig-secret='replace-me'

helm upgrade --install external-dns external-dns/external-dns \
  --namespace external-dns \
  -f external-dns-values.yaml
```

For AdGuard Home, use an ExternalDNS provider or webhook that supports it, then keep `sources: [ingress]` and set `domainFilters` to the zone Edge Manager will manage.

If you use Gateway API routes, configure ExternalDNS with the Gateway API sources supported by your provider/version, for example `gateway-httproute`.

### cert-manager

Install cert-manager:

```sh
helm install cert-manager oci://quay.io/jetstack/charts/cert-manager \
  --version v1.20.2 \
  --namespace cert-manager \
  --create-namespace \
  --set crds.enabled=true
```

Example ACME HTTP-01 `ClusterIssuer` for ingress class `nginx`:

```yaml
apiVersion: cert-manager.io/v1
kind: ClusterIssuer
metadata:
  name: letsencrypt-staging
spec:
  acme:
    email: admin@example.com
    server: https://acme-staging-v02.api.letsencrypt.org/directory
    privateKeySecretRef:
      name: letsencrypt-staging-account-key
    solvers:
      - http01:
          ingress:
            ingressClassName: nginx
```

Apply it with:

```sh
kubectl apply -f clusterissuer.yaml
```

For private zones or internal-only hosts, prefer DNS-01 or an internal CA. Edge Manager can add cert-manager annotations to managed Ingresses through Helm values. Generated route TLS and the chart UI Ingress currently set `spec.tls.hosts`; if your cert-manager flow requires `tls.secretName`, create certificates separately or add that support before relying on automatic ACME issuance.

## Install Edge Manager

Before installing, choose:

- `targetNamespace`: namespace where Edge Manager will create managed `Ingress`, `Service`, and `EndpointSlice` objects.
- `ingressClassName`: default ingress class for generated proxy records, for example `nginx` or `traefik`.
- Whether records should use Ingress, Gateway API, or both.
- Gateway parent references if Gateway API routing is enabled.
- `ingress.host`: DNS name for the Edge Manager UI itself.
- Optional default annotations for ExternalDNS, cert-manager, and your ingress controller.

Create the namespace where managed route objects will live. The Helm chart creates the application namespace, but it does not create `targetNamespace`:

```sh
kubectl create namespace edge-proxy --dry-run=client -o yaml | kubectl apply -f -
```

Create `edge-manager-values.yaml`:

```yaml
targetNamespace: edge-proxy
ingressClassName: nginx

routing:
  ingress:
    enabled: true
  gateway:
    enabled: false
    parentRefs: []
    # - name: edge-gateway
    #   namespace: gateway-system
    #   sectionName: http

readOnly:
  enabled: true

defaults:
  scheme: http
  servicePorts:
    http: 80
    https: 443
  path: /
  pathType: Prefix
  tls: true
  sslRedirect: true

externalDNS:
  enabled: true
  hostnameAnnotation: external-dns.alpha.kubernetes.io/hostname
  defaultAnnotations:
    external-dns.alpha.kubernetes.io/ttl: "60"

ingressController:
  backendProtocolAnnotation: nginx.ingress.kubernetes.io/backend-protocol
  sslRedirectAnnotation: nginx.ingress.kubernetes.io/ssl-redirect
  defaultAnnotations:
    cert-manager.io/cluster-issuer: letsencrypt-staging

ingress:
  enabled: true
  className: nginx
  host: edge-manager.example.com
  tls: true
  annotations:
    cert-manager.io/cluster-issuer: letsencrypt-staging
```

Remove the cert-manager annotations and set `tls: false` if your cluster does not issue certificates yet.

Install the released OCI Helm chart:

```sh
helm upgrade --install edge-manager oci://ghcr.io/com30n/charts/edge-manager \
  --version 0.1.0 \
  --namespace edge-manager \
  --create-namespace \
  -f edge-manager-values.yaml
```

Replace `0.1.0` with the version from the GitHub release you want to install. To inspect all chart values before installing:

```sh
helm show values oci://ghcr.io/com30n/charts/edge-manager --version 0.1.0
```

The released chart already defaults to the matching published image, for example `ghcr.io/com30n/edge-manager:0.1.0`. Override `image.repository` and `image.tag` only when testing a fork or a custom development build. The chart creates a `Role` in `targetNamespace` for `services`, `endpointslices`, enabled route providers, plus a `RoleBinding` to the Edge Manager service account. When `readOnly.enabled` is true, it also creates cluster-wide read-only permissions for viewing unmanaged route objects grouped by namespace in the UI.

For a fork, publish your own image and chart, then install from that owner instead:

```sh
helm upgrade --install edge-manager oci://ghcr.io/<owner>/charts/edge-manager \
  --version <version> \
  --namespace edge-manager \
  --create-namespace \
  -f edge-manager-values.yaml
```

If Helm returns `403 denied` while pulling from GHCR, check that both packages are public in GitHub Packages: `edge-manager` and `charts/edge-manager`. GHCR creates new packages as private by default. If the packages are public but your workstation still fails, clear stale registry credentials with `helm registry logout ghcr.io` or retry with a clean Helm registry config before reporting a chart issue.

## Verify

```sh
kubectl -n edge-manager rollout status deployment/edge-manager
kubectl -n edge-proxy get ingress,service,endpointslice
# If Gateway API routing is enabled:
kubectl -n edge-proxy get httproute,service,endpointslice
kubectl -n external-dns logs deploy/external-dns --tail=100
```

Open `https://edge-manager.example.com`, create a route named `app-example-com` for host `app.example.com`, and point it to a reachable upstream IP and port. Then verify:

```sh
kubectl -n edge-proxy get ingress app-example-com -o yaml
# Or, for Gateway API records:
kubectl -n edge-proxy get httproute app-example-com -o yaml
dig +short app.example.com
```

## Local Development

```sh
make test
make run
```

`make run` starts the Go server on `http://127.0.0.1:8080` with `EDGE_NAMESPACE=edge-proxy` and `EDGE_INGRESS_CLASS=nginx`.

Useful commands:

```sh
make build
make docker-build IMAGE=edge-manager:local
make helm-lint
go test ./...
```

## API

- `GET /api/hosts` lists managed routes.
- `GET /api/read-only` lists unmanaged Ingress/HTTPRoute objects outside `targetNamespace`, grouped by namespace.
- `GET /api/config` returns UI defaults from environment or Helm values.
- `POST /api/hosts` creates or updates a route.
- `PUT /api/hosts/{name}` creates or updates a named route.
- `DELETE /api/hosts/{name}` removes the managed public route object, `Service`, and matching `EndpointSlice`.

## Configuration

Most runtime settings are exposed as Helm values:

- `targetNamespace`: namespace for generated route objects.
- `routing.ingress.enabled`: enables Ingress-backed records.
- `routing.gateway.enabled`: enables Gateway API `HTTPRoute` records.
- `routing.gateway.parentRefs`: Gateway parent references users can select in the UI.
- `readOnly.enabled`: enables read-only namespace overview for unmanaged route objects.
- `ingressClassName`: default class for generated route Ingresses.
- `defaults.*`: UI and API defaults for scheme, ports, path, path type, TLS, and redirects.
- `externalDNS.*`: hostname annotation and default ExternalDNS annotations.
- `ingressController.*`: backend protocol, redirect, and controller-specific annotations.
- `endpointSlice.addressType`: usually `IPv4`, or `IPv6` for IPv6 targets.
- `managedLabels.*`: ownership labels used for discovery and protection; generated objects also get `managed-by: edge-manager`.
- `ingress.*`: optional Ingress that exposes the Edge Manager UI.

Equivalent environment variables are set in `charts/edge-manager/templates/deployment.yaml`.

## Releases

Releases are cut from SemVer tags such as `v0.1.0`. The `Release` GitHub Action publishes:

- container image: `ghcr.io/com30n/edge-manager:<version>`;
- stable image aliases: `<major>.<minor>` and `latest`; `<major>` starts at `1.0.0`;
- Helm chart: `oci://ghcr.io/com30n/charts/edge-manager --version <version>`;
- GitHub Release notes extracted from `CHANGELOG.md`.

Forks publish packages under their own GitHub owner. Use Conventional Commits and update `CHANGELOG.md` with `git-cliff` before tagging. See `docs/release.md` for the full release checklist.

## References

- ingress-nginx installation: <https://kubernetes.github.io/ingress-nginx/deploy/>
- Gateway API: <https://gateway-api.sigs.k8s.io/>
- ExternalDNS chart: <https://kubernetes-sigs.github.io/external-dns/latest/charts/external-dns/>
- ExternalDNS annotations: <https://kubernetes-sigs.github.io/external-dns/latest/docs/annotations/annotations/>
- ExternalDNS RFC2136 tutorial: <https://kubernetes-sigs.github.io/external-dns/latest/docs/tutorials/rfc2136/>
- cert-manager Helm install: <https://cert-manager.io/docs/installation/helm/>
- cert-manager Ingress usage: <https://cert-manager.io/docs/usage/ingress/>
