package config

import "os"

type Config struct {
	Addr             string
	Namespace        string
	IngressClassName string
	FieldManager     string
}

func Load() Config {
	return Config{
		Addr:             env("EDGE_ADDR", ":8080"),
		Namespace:        env("EDGE_NAMESPACE", "edge-proxy"),
		IngressClassName: env("EDGE_INGRESS_CLASS", "nginx"),
		FieldManager:     env("EDGE_FIELD_MANAGER", "edge-manager"),
	}
}

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
