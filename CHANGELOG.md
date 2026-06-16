# Changelog

All notable changes to this project are documented here.

## [0.1.0]

### Added

- Initial Edge Manager service, API, static web UI, Dockerfile, and Helm chart.
- Kubernetes route management through `Ingress`, selector-less `Service`, and manual `EndpointSlice` objects.
- Configurable ingress class, route defaults, ExternalDNS annotations, ingress-controller annotations, and ownership labels.
