package proxy

type HostRoute struct {
	Name             string            `json:"name"`
	RouteType        string            `json:"routeType"`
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
	GatewayParentRef GatewayParentRef  `json:"gatewayParentRef,omitempty"`
	ExtraAnnotations map[string]string `json:"extraAnnotations,omitempty"`
	Status           RouteStatus       `json:"status,omitempty"`
}

type GatewayParentRef struct {
	Name        string `json:"name"`
	Namespace   string `json:"namespace,omitempty"`
	SectionName string `json:"sectionName,omitempty"`
}

type RouteStatus struct {
	ClusterIP     string `json:"clusterIP,omitempty"`
	LoadBalancer  string `json:"loadBalancer,omitempty"`
	EndpointSlice string `json:"endpointSlice,omitempty"`
	HTTPRoute     string `json:"httpRoute,omitempty"`
}

type NamespaceSnapshot struct {
	Namespace string          `json:"namespace"`
	Routes    []ReadOnlyRoute `json:"routes"`
}

type ReadOnlyRoute struct {
	Kind          string             `json:"kind"`
	Namespace     string             `json:"namespace"`
	Name          string             `json:"name"`
	Hosts         []string           `json:"hosts,omitempty"`
	IngressClass  string             `json:"ingressClass,omitempty"`
	ParentRefs    []GatewayParentRef `json:"parentRefs,omitempty"`
	TLS           bool               `json:"tls,omitempty"`
	LoadBalancer  string             `json:"loadBalancer,omitempty"`
	ManagedByEdge bool               `json:"managedByEdge,omitempty"`
}
