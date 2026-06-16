# Release Process

This project releases from SemVer git tags. A tag named `vX.Y.Z` publishes a container image and an OCI Helm chart with version `X.Y.Z`.

## Commit and Changelog Rules

Use Conventional Commits so `git-cliff` can generate a useful changelog:

- `feat: add route import` for user-facing features.
- `fix: preserve custom annotations` for bug fixes.
- `docs: update install notes` for documentation.
- `ci: publish helm chart` for workflow changes.
- `build: update Dockerfile` for build/package changes.
- `chore(release): prepare v0.2.0` for release-only commits.

Breaking changes must use `!` or a `BREAKING CHANGE:` footer, for example `feat!: rename values key`.

Before each release, update `CHANGELOG.md` from conventional commits:

```sh
git cliff --unreleased --tag v0.2.0 --prepend CHANGELOG.md
```

Review and edit the generated text so it is understandable to users. Keep an `## [Unreleased]` section at the top for work that has not shipped yet.
Review and edit the generated text so it is understandable to users. Use `git cliff --unreleased` to preview pending changes; keep committed `CHANGELOG.md` focused on released versions.

## Cutting a Release

1. Choose the next version using SemVer: patch for fixes, minor for features, major for breaking changes.
2. Update `CHANGELOG.md` and commit it:

   ```sh
   git add CHANGELOG.md
   git commit -m "chore(release): prepare v0.2.0"
   ```

3. Create an annotated tag and push it:

   ```sh
   git tag -a v0.2.0 -m "v0.2.0"
   git push origin main
   git push origin v0.2.0
   ```

4. The `Release` workflow validates the tag and changelog, runs tests, pushes the image, pushes the chart, and creates a GitHub Release.

Pre-release tags such as `v0.2.0-rc.1` publish only the exact image/chart tag. Stable tags also publish `MAJOR.MINOR` and `latest`; `MAJOR` is published only for `1.0.0` and later.

After the first GHCR publish, check package visibility in GitHub Packages and make the image and chart public if this repository is open source.

## Published Artifacts

For repository owner `<owner>` and release `v0.2.0`, the workflow publishes:

- Image: `ghcr.io/<owner>/edge-manager:0.2.0`
- Stable image aliases: `ghcr.io/<owner>/edge-manager:0.2`, `ghcr.io/<owner>/edge-manager:latest`
- Helm chart: `oci://ghcr.io/<owner>/charts/edge-manager --version 0.2.0`

Install a released chart with:

```sh
helm upgrade --install edge-manager oci://ghcr.io/<owner>/charts/edge-manager \
  --version 0.2.0 \
  --namespace edge-manager \
  --create-namespace \
  -f edge-manager-values.yaml
```
