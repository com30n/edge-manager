.PHONY: test run build docker-build helm-lint helm-template release-validate release-chart changelog

IMAGE ?= edge-manager:local
VERSION ?= 0.1.0
RELEASE_IMAGE_REPOSITORY ?= ghcr.io/example/edge-manager

test:
	go test ./...

run:
	EDGE_NAMESPACE=edge-proxy EDGE_INGRESS_CLASS=nginx go run ./cmd/edge-manager

build:
	go build -o bin/edge-manager ./cmd/edge-manager

docker-build:
	docker build -t $(IMAGE) .

helm-lint:
	helm lint charts/edge-manager

helm-template:
	helm template edge-manager charts/edge-manager

release-validate:
	bash scripts/release/validate-tag.sh v$(VERSION)

release-chart:
	bash scripts/release/prepare-chart.sh $(VERSION) $(RELEASE_IMAGE_REPOSITORY) dist/chart-source
	helm package dist/chart-source --version $(VERSION) --app-version $(VERSION) --destination dist/charts

changelog:
	git cliff --unreleased --tag v$(VERSION) --prepend CHANGELOG.md
