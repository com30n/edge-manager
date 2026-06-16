FROM golang:1.26-alpine AS build

WORKDIR /src
COPY go.mod go.sum* ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/edge-manager ./cmd/edge-manager

FROM gcr.io/distroless/static-debian12:nonroot

COPY --from=build /out/edge-manager /edge-manager
USER nonroot:nonroot
EXPOSE 8080
ENTRYPOINT ["/edge-manager"]
