# Repository Guidelines

## Project Structure & Module Organization

This repository is intended for a web service that manages Kubernetes `Ingress` and `Service` manifests for k0s clusters, so `external-dns` can publish DNS records to AdGuard. Keep backend code in `app/`, API routes under `app/api/`, Kubernetes logic under `app/services/`, and configuration under `app/core/`. Place frontend code in `web/`, sample manifests in `examples/`, operational notes in `docs/`, and tests in `tests/api/` or `tests/services/`.

## Build, Test, and Development Commands

The project is not scaffolded yet; replace these with real commands as tooling is added:

- `uvicorn app.main:app --reload` runs the FastAPI service locally.
- `pytest` runs backend tests.
- `npm install` installs frontend dependencies when `web/package.json` exists.
- `npm run dev --prefix web` starts the UI development server.
- `kubectl apply --dry-run=server -f examples/` validates sample manifests against a cluster.

## Coding Style & Naming Conventions

Use Python 3.12+ with four-space indentation and type hints. Keep API handlers separate from Kubernetes operations. Name modules with `snake_case`, Pydantic schemas as `PascalCase`, and API routes by resource, for example `hosts.py` or `manifests.py`. Kubernetes object names must be DNS-safe and predictable, such as `edge-<host-slug>`.

## Testing Guidelines

Use `pytest` for backend tests. Test manifest generation without a live cluster, then gate Kubernetes API integration tests behind explicit environment flags. Name tests `test_<behavior>.py` and use fixtures for sample host, service, ingress, and annotation data. Cover create, update, delete, validation failures, and idempotent re-apply behavior.

## Commit & Pull Request Guidelines

No Git history is available yet, so use short imperative commit messages, for example `Add ingress manifest renderer`. Pull requests should include the problem solved, API/UI screenshots when the interface changes, example generated manifests, and notes about cluster-impacting behavior. Link issues and call out RBAC, kubeconfig, or AdGuard/external-dns configuration changes.

## Security & Configuration Tips

Never commit kubeconfig files, AdGuard credentials, tokens, or production hostnames. Keep local settings in `.env` and document required variables in `.env.example`. Use least-privilege Kubernetes RBAC: the service should only manage namespaces and object kinds it owns. Validate hostnames, target services, ports, and annotations before applying manifests.

## Agent-Specific Instructions

Before editing generated manifests or controller logic, inspect the expected external-dns annotations and the target namespace behavior. Preserve user-managed Kubernetes objects unless they carry this project’s ownership labels.
