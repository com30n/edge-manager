package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/com30n/edge-manager/internal/config"
	"github.com/com30n/edge-manager/internal/kube"
	"github.com/com30n/edge-manager/internal/proxy"
	"github.com/com30n/edge-manager/internal/server"
)

func main() {
	cfg := config.Load()
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))

	clients, err := kube.NewClients()
	if err != nil {
		logger.Error("create kubernetes client", "error", err)
		os.Exit(1)
	}

	gatewayParentRefs := proxyGatewayParentRefs(cfg.GatewayParentRefs)
	ingressRoutesEnabled := cfg.IngressRoutesEnabled
	gatewayRoutesEnabled := cfg.GatewayRoutesEnabled
	if !ingressRoutesEnabled && !gatewayRoutesEnabled {
		ingressRoutesEnabled = true
	}
	proxyService := proxy.NewService(clients.Kubernetes, clients.Gateway, proxy.Options{
		Namespace:                     cfg.Namespace,
		IngressRoutesEnabled:          ingressRoutesEnabled,
		GatewayRoutesEnabled:          gatewayRoutesEnabled,
		GatewayParentRefs:             gatewayParentRefs,
		ReadOnlyEnabled:               cfg.ReadOnlyEnabled,
		IngressClassName:              cfg.IngressClassName,
		FieldManager:                  cfg.FieldManager,
		PartOfLabelValue:              cfg.PartOfLabelValue,
		ManagedByLabelValue:           cfg.ManagedByLabelValue,
		DefaultScheme:                 cfg.DefaultScheme,
		HTTPServicePort:               cfg.HTTPServicePort,
		HTTPSServicePort:              cfg.HTTPSServicePort,
		DefaultPath:                   cfg.DefaultPath,
		DefaultPathType:               cfg.DefaultPathType,
		DefaultTLSDisabled:            !cfg.DefaultTLS,
		DefaultSSLRedirectDisabled:    !cfg.DefaultSSLRedirect,
		EndpointSliceAddressType:      cfg.EndpointSliceAddressType,
		ExternalDNSDisabled:           !cfg.ExternalDNSEnabled,
		ExternalDNSHostnameAnnotation: cfg.ExternalDNSHostnameAnnotation,
		ExternalDNSDefaultAnnotations: cfg.ExternalDNSDefaultAnnotations,
		IngressDefaultAnnotations:     cfg.IngressDefaultAnnotations,
		BackendProtocolAnnotation:     cfg.BackendProtocolAnnotation,
		SSLRedirectAnnotation:         cfg.SSLRedirectAnnotation,
	})
	clientConfig := server.ClientConfig{
		Namespace: cfg.Namespace,
		ReadOnly:  server.ClientReadOnlyConfig{Enabled: cfg.ReadOnlyEnabled},
		Routing: server.ClientRoutingConfig{
			Ingress: ingressRoutesEnabled,
			Gateway: gatewayRoutesEnabled,
		},
		Defaults: server.ClientDefaults{
			Scheme:           cfg.DefaultScheme,
			IngressClassName: cfg.IngressClassName,
			Path:             cfg.DefaultPath,
			PathType:         cfg.DefaultPathType,
			TLS:              cfg.DefaultTLS,
			SSLRedirect:      cfg.DefaultSSLRedirect,
		},
		ExternalDNS: server.ClientExternalDNSConfig{
			Enabled:            cfg.ExternalDNSEnabled,
			HostnameAnnotation: cfg.ExternalDNSHostnameAnnotation,
			DefaultAnnotations: cfg.ExternalDNSDefaultAnnotations,
		},
		Ingress: server.ClientIngressConfig{
			DefaultAnnotations:        cfg.IngressDefaultAnnotations,
			BackendProtocolAnnotation: cfg.BackendProtocolAnnotation,
			SSLRedirectAnnotation:     cfg.SSLRedirectAnnotation,
		},
		Gateway: server.ClientGatewayConfig{
			ParentRefs: gatewayParentRefs,
		},
		EndpointSlice: server.ClientEndpointSliceConfig{
			AddressType: cfg.EndpointSliceAddressType,
		},
	}
	clientConfig.Defaults.ServicePorts.HTTP = cfg.HTTPServicePort
	clientConfig.Defaults.ServicePorts.HTTPS = cfg.HTTPSServicePort

	srv := &http.Server{
		Addr:         cfg.Addr,
		Handler:      server.New(proxyService, clientConfig, logger),
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	go func() {
		logger.Info("starting edge-manager", "addr", cfg.Addr, "namespace", cfg.Namespace)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Error("http server failed", "error", err)
			stop()
		}
	}()

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Error("shutdown failed", "error", err)
	}
}

func proxyGatewayParentRefs(refs []config.GatewayParentRef) []proxy.GatewayParentRef {
	out := make([]proxy.GatewayParentRef, 0, len(refs))
	for _, ref := range refs {
		out = append(out, proxy.GatewayParentRef{
			Name:        ref.Name,
			Namespace:   ref.Namespace,
			SectionName: ref.SectionName,
		})
	}
	return out
}
