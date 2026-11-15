# Changelog

All notable changes to this project are documented here.

## [Unreleased]

## [0.2.0]

### Added

- Managed objects now include the `managed-by: edge-manager` annotation.
- Gateway API `HTTPRoute` support with selectable Gateway parent references.
- Read-only UI overview of unmanaged Ingress/HTTPRoute objects in other namespaces.

## [0.1.0]

### Added

- Initial Edge Manager service, API, static web UI, Dockerfile, and Helm chart.
- Kubernetes route management through `Ingress`, selector-less `Service`, and manual `EndpointSlice` objects.
- Configurable ingress class, route defaults, ExternalDNS annotations, ingress-controller annotations, and ownership labels.
