# Edge Manager

Edge Manager is a small Go web service for managing reverse-proxy entries in the `edge-proxy` namespace.

The current cluster pattern is:

- `Ingress` with `ingressClassName: nginx`
- `external-dns.alpha.kubernetes.io/hostname` for AdGuard DNS publishing
- selector-less `Service` with a named `http` or `https` port
- manual `EndpointSlice` with the target LAN IP and port
- shared label `app.kubernetes.io/part-of=edge-proxy`

## Local Development

```sh
go test ./...
EDGE_NAMESPACE=edge-proxy EDGE_INGRESS_CLASS=nginx go run ./cmd/edge-manager
```

Open `http://127.0.0.1:8080` and manage hosts from the UI.

## API

- `GET /api/hosts` lists routes from `Ingress`, `Service`, and `EndpointSlice`.
- `POST /api/hosts` creates or updates a route.
- `PUT /api/hosts/{name}` creates or updates a named route.
- `DELETE /api/hosts/{name}` removes the `Ingress`, `Service`, and matching `EndpointSlice`.

## Container

```sh
docker build -t edge-manager:local .
```

## Helm

```sh
helm lint charts/edge-manager
helm install edge-manager charts/edge-manager \
  --namespace edge-manager \
  --create-namespace \
  --set image.repository=your-registry/edge-manager \
  --set image.tag=latest \
  --set targetNamespace=edge-proxy
```

The chart creates RBAC in `targetNamespace` for `services`, `ingresses`, and `endpointslices`.
