package proxy

type HostRoute struct {
	Name             string            `json:"name"`
	Host             string            `json:"host"`
	TargetIP         string            `json:"targetIP"`
	TargetPort       int32             `json:"targetPort"`
	Scheme           string            `json:"scheme"`
	ServicePort      int32             `json:"servicePort"`
	Path             string            `json:"path"`
	PathType         string            `json:"pathType"`
	TLS              bool              `json:"tls"`
	SSLRedirect      bool              `json:"sslRedirect"`
	IngressClassName string            `json:"ingressClassName"`
	ExtraAnnotations map[string]string `json:"extraAnnotations,omitempty"`
	Status           RouteStatus       `json:"status,omitempty"`
}

type RouteStatus struct {
	ClusterIP     string `json:"clusterIP,omitempty"`
	LoadBalancer  string `json:"loadBalancer,omitempty"`
	EndpointSlice string `json:"endpointSlice,omitempty"`
}
