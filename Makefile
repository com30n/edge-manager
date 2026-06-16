.PHONY: test run build docker-build helm-lint

IMAGE ?= edge-manager:local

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
