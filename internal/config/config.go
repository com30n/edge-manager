package config

import (
	"encoding/json"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	Addr                          string
	Namespace                     string
	IngressRoutesEnabled          bool
	GatewayRoutesEnabled          bool
	GatewayParentRefs             []GatewayParentRef
	ReadOnlyEnabled               bool
	IngressClassName              string
	FieldManager                  string
	PartOfLabelValue              string
	ManagedByLabelValue           string
	DefaultScheme                 string
	HTTPServicePort               int32
	HTTPSServicePort              int32
	DefaultPath                   string
	DefaultPathType               string
	DefaultTLS                    bool
	DefaultSSLRedirect            bool
	EndpointSliceAddressType      string
	ExternalDNSEnabled            bool
	ExternalDNSHostnameAnnotation string
	ExternalDNSDefaultAnnotations map[string]string
	IngressDefaultAnnotations     map[string]string
	BackendProtocolAnnotation     string
	SSLRedirectAnnotation         string
}

type GatewayParentRef struct {
	Name        string `json:"name"`
	Namespace   string `json:"namespace,omitempty"`
	SectionName string `json:"sectionName,omitempty"`
}

func Load() Config {
	return Config{
		Addr:                          env("EDGE_ADDR", ":8080"),
		Namespace:                     env("EDGE_NAMESPACE", "edge-proxy"),
		IngressRoutesEnabled:          boolEnv("EDGE_INGRESS_ROUTES_ENABLED", true),
		GatewayRoutesEnabled:          boolEnv("EDGE_GATEWAY_ROUTES_ENABLED", false),
		GatewayParentRefs:             gatewayParentRefsEnv("EDGE_GATEWAY_PARENT_REFS"),
		ReadOnlyEnabled:               boolEnv("EDGE_READ_ONLY_ENABLED", true),
		IngressClassName:              env("EDGE_INGRESS_CLASS", "nginx"),
		FieldManager:                  env("EDGE_FIELD_MANAGER", "edge-manager"),
		PartOfLabelValue:              env("EDGE_LABEL_PART_OF", "edge-proxy"),
		ManagedByLabelValue:           env("EDGE_LABEL_MANAGED_BY", "edge-manager"),
		DefaultScheme:                 env("EDGE_DEFAULT_SCHEME", "http"),
		HTTPServicePort:               int32Env("EDGE_SERVICE_PORT_HTTP", 80),
		HTTPSServicePort:              int32Env("EDGE_SERVICE_PORT_HTTPS", 443),
		DefaultPath:                   env("EDGE_DEFAULT_PATH", "/"),
		DefaultPathType:               env("EDGE_DEFAULT_PATH_TYPE", "Prefix"),
		DefaultTLS:                    boolEnv("EDGE_DEFAULT_TLS", true),
		DefaultSSLRedirect:            boolEnv("EDGE_DEFAULT_SSL_REDIRECT", true),
		EndpointSliceAddressType:      env("EDGE_ENDPOINT_SLICE_ADDRESS_TYPE", "IPv4"),
		ExternalDNSEnabled:            boolEnv("EDGE_EXTERNAL_DNS_ENABLED", true),
		ExternalDNSHostnameAnnotation: env("EDGE_EXTERNAL_DNS_HOSTNAME_ANNOTATION", "external-dns.alpha.kubernetes.io/hostname"),
		ExternalDNSDefaultAnnotations: mapEnv("EDGE_EXTERNAL_DNS_DEFAULT_ANNOTATIONS"),
		IngressDefaultAnnotations:     mapEnv("EDGE_INGRESS_DEFAULT_ANNOTATIONS"),
		BackendProtocolAnnotation:     optionalEnv("EDGE_BACKEND_PROTOCOL_ANNOTATION", "nginx.ingress.kubernetes.io/backend-protocol"),
		SSLRedirectAnnotation:         optionalEnv("EDGE_SSL_REDIRECT_ANNOTATION", "nginx.ingress.kubernetes.io/ssl-redirect"),
	}
}

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func optionalEnv(key, fallback string) string {
	value, ok := os.LookupEnv(key)
	if !ok {
		return fallback
	}
	return value
}

func boolEnv(key string, fallback bool) bool {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	parsed, err := strconv.ParseBool(value)
	if err != nil {
		return fallback
	}
	return parsed
}

func gatewayParentRefsEnv(key string) []GatewayParentRef {
	value := os.Getenv(key)
	if value == "" {
		return nil
	}
	var refs []GatewayParentRef
	if err := json.Unmarshal([]byte(value), &refs); err != nil {
		return nil
	}
	cleaned := make([]GatewayParentRef, 0, len(refs))
	for _, ref := range refs {
		ref.Name = envTrim(ref.Name)
		ref.Namespace = envTrim(ref.Namespace)
		ref.SectionName = envTrim(ref.SectionName)
		if ref.Name == "" {
			continue
		}
		cleaned = append(cleaned, ref)
	}
	return cleaned
}

func envTrim(value string) string {
	return strings.TrimSpace(value)
}

func int32Env(key string, fallback int32) int32 {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	parsed, err := strconv.ParseInt(value, 10, 32)
	if err != nil {
		return fallback
	}
	return int32(parsed)
}

func mapEnv(key string) map[string]string {
	value := os.Getenv(key)
	if value == "" {
		return map[string]string{}
	}
	raw := map[string]any{}
	if err := json.Unmarshal([]byte(value), &raw); err != nil {
		return map[string]string{}
	}
	parsed := make(map[string]string, len(raw))
	for key, value := range raw {
		switch typed := value.(type) {
		case string:
			parsed[key] = typed
		case bool:
			parsed[key] = strconv.FormatBool(typed)
		case float64:
			parsed[key] = strconv.FormatFloat(typed, 'f', -1, 64)
		}
	}
	return parsed
}
