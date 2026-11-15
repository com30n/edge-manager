package server

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"

	"github.com/com30n/edge-manager/internal/proxy"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
)

type ProxyService interface {
	List(ctx context.Context) ([]proxy.HostRoute, error)
	ListReadOnly(ctx context.Context) ([]proxy.NamespaceSnapshot, error)
	Get(ctx context.Context, name string) (proxy.HostRoute, error)
	Apply(ctx context.Context, route proxy.HostRoute) (proxy.HostRoute, error)
	Delete(ctx context.Context, name string) error
}

type ClientConfig struct {
	Namespace     string                    `json:"namespace"`
	ReadOnly      ClientReadOnlyConfig      `json:"readOnly"`
	Defaults      ClientDefaults            `json:"defaults"`
	Routing       ClientRoutingConfig       `json:"routing"`
	ExternalDNS   ClientExternalDNSConfig   `json:"externalDNS"`
	Ingress       ClientIngressConfig       `json:"ingress"`
	Gateway       ClientGatewayConfig       `json:"gateway"`
	EndpointSlice ClientEndpointSliceConfig `json:"endpointSlice"`
}

type ClientReadOnlyConfig struct {
	Enabled bool `json:"enabled"`
}

type ClientRoutingConfig struct {
	Ingress bool `json:"ingress"`
	Gateway bool `json:"gateway"`
}

type ClientDefaults struct {
	Scheme           string `json:"scheme"`
	IngressClassName string `json:"ingressClassName"`
	ServicePorts     struct {
		HTTP  int32 `json:"http"`
		HTTPS int32 `json:"https"`
	} `json:"servicePorts"`
	Path        string `json:"path"`
	PathType    string `json:"pathType"`
	TLS         bool   `json:"tls"`
	SSLRedirect bool   `json:"sslRedirect"`
}

type ClientGatewayConfig struct {
	ParentRefs []proxy.GatewayParentRef `json:"parentRefs"`
}

type ClientExternalDNSConfig struct {
	Enabled            bool              `json:"enabled"`
	HostnameAnnotation string            `json:"hostnameAnnotation"`
	DefaultAnnotations map[string]string `json:"defaultAnnotations"`
}

type ClientIngressConfig struct {
	DefaultAnnotations        map[string]string `json:"defaultAnnotations"`
	BackendProtocolAnnotation string            `json:"backendProtocolAnnotation"`
	SSLRedirectAnnotation     string            `json:"sslRedirectAnnotation"`
}

type ClientEndpointSliceConfig struct {
	AddressType string `json:"addressType"`
}

func New(proxyService ProxyService, clientConfig ClientConfig, logger *slog.Logger) http.Handler {
	mux := http.NewServeMux()
	app := &app{proxy: proxyService, clientConfig: clientConfig, logger: logger}

	static, _ := fs.Sub(staticFiles, "static")
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServer(http.FS(static))))
	mux.HandleFunc("GET /api/config", app.getConfig)
	mux.HandleFunc("GET /api/hosts", app.listHosts)
	mux.HandleFunc("GET /api/read-only", app.listReadOnly)
	mux.HandleFunc("POST /api/hosts", app.applyHost)
	mux.HandleFunc("PUT /api/hosts/{name}", app.applyNamedHost)
	mux.HandleFunc("DELETE /api/hosts/{name}", app.deleteHost)
	mux.HandleFunc("GET /", app.index)

	return withSecurityHeaders(mux)
}

type app struct {
	proxy        ProxyService
	clientConfig ClientConfig
	logger       *slog.Logger
}

func (a *app) index(w http.ResponseWriter, r *http.Request) {
	data, err := staticFiles.ReadFile("static/index.html")
	if err != nil {
		http.Error(w, "index not found", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(data)
}

func (a *app) listHosts(w http.ResponseWriter, r *http.Request) {
	routes, err := a.proxy.List(r.Context())
	if err != nil {
		a.writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, routes)
}

func (a *app) listReadOnly(w http.ResponseWriter, r *http.Request) {
	snapshots, err := a.proxy.ListReadOnly(r.Context())
	if err != nil {
		a.writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, snapshots)
}

func (a *app) getConfig(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, a.clientConfig)
}

func (a *app) applyHost(w http.ResponseWriter, r *http.Request) {
	var route proxy.HostRoute
	if err := json.NewDecoder(r.Body).Decode(&route); err != nil {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "invalid JSON body"})
		return
	}
	applied, err := a.proxy.Apply(r.Context(), route)
	if err != nil {
		a.writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, applied)
}

func (a *app) applyNamedHost(w http.ResponseWriter, r *http.Request) {
	var route proxy.HostRoute
	if err := json.NewDecoder(r.Body).Decode(&route); err != nil {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "invalid JSON body"})
		return
	}
	route.Name = r.PathValue("name")
	applied, err := a.proxy.Apply(r.Context(), route)
	if err != nil {
		a.writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, applied)
}

func (a *app) deleteHost(w http.ResponseWriter, r *http.Request) {
	if err := a.proxy.Delete(r.Context(), r.PathValue("name")); err != nil {
		a.writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *app) writeError(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	message := "internal server error"
	var statusErr apierrors.APIStatus
	switch {
	case errors.As(err, &statusErr):
		status = int(statusErr.Status().Code)
		message = statusErr.Status().Message
	case err != nil:
		status = http.StatusBadRequest
		message = err.Error()
	}
	if status == 0 {
		status = http.StatusInternalServerError
	}
	a.logger.Warn("request failed", "status", status, "error", err)
	writeJSON(w, status, errorResponse{Error: message})
}

type errorResponse struct {
	Error string `json:"error"`
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func withSecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		next.ServeHTTP(w, r)
	})
}
