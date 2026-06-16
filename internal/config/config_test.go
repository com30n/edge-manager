package config

import "testing"

func TestMapEnvAcceptsScalarAnnotationValues(t *testing.T) {
	t.Setenv("EDGE_EXTERNAL_DNS_DEFAULT_ANNOTATIONS", `{"external-dns.alpha.kubernetes.io/ttl":60,"example.com/enabled":true}`)

	values := mapEnv("EDGE_EXTERNAL_DNS_DEFAULT_ANNOTATIONS")
	if values["external-dns.alpha.kubernetes.io/ttl"] != "60" {
		t.Fatalf("expected numeric value to be stringified, got %#v", values)
	}
	if values["example.com/enabled"] != "true" {
		t.Fatalf("expected bool value to be stringified, got %#v", values)
	}
}

func TestOptionalEnvAllowsEmptyValue(t *testing.T) {
	t.Setenv("EDGE_BACKEND_PROTOCOL_ANNOTATION", "")

	if value := optionalEnv("EDGE_BACKEND_PROTOCOL_ANNOTATION", "fallback"); value != "" {
		t.Fatalf("expected explicit empty value, got %q", value)
	}
}
