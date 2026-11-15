package proxy

import (
	"context"
	"testing"

	corev1 "k8s.io/api/core/v1"
	discoveryv1 "k8s.io/api/discovery/v1"
	networkingv1 "k8s.io/api/networking/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/intstr"
	"k8s.io/client-go/kubernetes/fake"
	gatewayfake "sigs.k8s.io/gateway-api/pkg/client/clientset/versioned/fake"
)

func TestListMergesIngressServiceAndEndpointSlice(t *testing.T) {
	portName := "http"
	targetPort := int32(8123)
	client := fake.NewSimpleClientset(
		&corev1.Service{
			ObjectMeta: metav1.ObjectMeta{Name: "ha", Namespace: "edge-proxy", Labels: routeLabels("ha")},
			Spec: corev1.ServiceSpec{
				ClusterIP: "192.0.2.11",
				Ports: []corev1.ServicePort{{
					Name:       portName,
					Port:       80,
					Protocol:   corev1.ProtocolTCP,
					TargetPort: intstr.FromInt(int(targetPort)),
				}},
			},
		},
		&discoveryv1.EndpointSlice{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "ha",
				Namespace: "edge-proxy",
				Labels: map[string]string{
					labelName:                    "ha",
					labelPartOf:                  defaultPartOfLabelValue,
					discoveryv1.LabelServiceName: "ha",
				},
			},
			AddressType: discoveryv1.AddressTypeIPv4,
			Endpoints:   []discoveryv1.Endpoint{{Addresses: []string{"192.0.2.10"}}},
			Ports:       []discoveryv1.EndpointPort{{Name: &portName, Port: &targetPort, Protocol: protocolPtr(corev1.ProtocolTCP)}},
		},
		&networkingv1.Ingress{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "ha",
				Namespace: "edge-proxy",
				Labels:    routeLabels("ha"),
				Annotations: map[string]string{
					defaultExternalDNSHostnameAnnotation: "test.example.dev",
					defaultSSLRedirectAnnotation:         "true",
				},
			},
			Spec: networkingv1.IngressSpec{
				IngressClassName: stringPtr("nginx"),
				Rules: []networkingv1.IngressRule{{
					Host: "test.example.dev",
					IngressRuleValue: networkingv1.IngressRuleValue{HTTP: &networkingv1.HTTPIngressRuleValue{
						Paths: []networkingv1.HTTPIngressPath{{
							Path:     "/",
							PathType: pathTypePtr(networkingv1.PathTypePrefix),
						}},
					}},
				}},
				TLS: []networkingv1.IngressTLS{{Hosts: []string{"test.example.dev"}}},
			},
		},
	)

	service := newTestService(client, Options{Namespace: "edge-proxy", IngressClassName: "nginx"})
	routes, err := service.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(routes) != 1 {
		t.Fatalf("expected one route, got %d", len(routes))
	}
	route := routes[0]
	if route.Name != "ha" || route.Host != "test.example.dev" || route.TargetIP != "192.0.2.10" {
		t.Fatalf("unexpected route: %#v", route)
	}
	if route.TargetPort != 8123 || route.ServicePort != 80 || route.Scheme != "http" {
		t.Fatalf("unexpected port data: %#v", route)
	}
}

func TestValidateRejectsInvalidRoute(t *testing.T) {
	service := newTestService(fake.NewSimpleClientset(), Options{Namespace: "edge-proxy", IngressClassName: "nginx"})
	route := HostRoute{
		Name:             "Bad_Name",
		Host:             "https://test.example.dev",
		TargetIP:         "192.0.2.10",
		TargetPort:       8123,
		ServicePort:      80,
		Scheme:           "http",
		Path:             "/",
		PathType:         "Prefix",
		IngressClassName: "nginx",
	}
	if err := service.validate(route); err == nil {
		t.Fatal("expected invalid route error")
	}
}

func TestWithDefaultsSetsServicePortFromScheme(t *testing.T) {
	service := newTestService(fake.NewSimpleClientset(), Options{Namespace: "edge-proxy", IngressClassName: "nginx"})

	httpRoute := service.withDefaults(HostRoute{Name: "ha", Scheme: "http"})
	if httpRoute.ServicePort != 80 {
		t.Fatalf("expected http service port 80, got %d", httpRoute.ServicePort)
	}

	httpsRoute := service.withDefaults(HostRoute{Name: "nas", Scheme: "https"})
	if httpsRoute.ServicePort != 443 {
		t.Fatalf("expected https service port 443, got %d", httpsRoute.ServicePort)
	}
}

func TestApplyUsesConfiguredDefaultsAndAnnotations(t *testing.T) {
	service := newTestService(fake.NewSimpleClientset(), Options{
		Namespace:                     "edge-proxy",
		IngressClassName:              "traefik",
		FieldManager:                  "edge-manager-test",
		PartOfLabelValue:              "custom-edge",
		ManagedByLabelValue:           "custom-manager",
		DefaultScheme:                 "https",
		HTTPServicePort:               8080,
		HTTPSServicePort:              8443,
		DefaultPath:                   "/app",
		DefaultPathType:               "Exact",
		ExternalDNSHostnameAnnotation: "dns.example.io/hostname",
		ExternalDNSDefaultAnnotations: map[string]string{"dns.example.io/ttl": "60"},
		IngressDefaultAnnotations:     map[string]string{"cert-manager.io/cluster-issuer": "internal"},
		BackendProtocolAnnotation:     "proxy.example.io/backend-protocol",
		SSLRedirectAnnotation:         "proxy.example.io/ssl-redirect",
	})

	route := service.withDefaults(HostRoute{
		Name:       "app",
		Host:       "app.example.com",
		TargetIP:   "192.0.2.10",
		TargetPort: 9443,
		TLS:        true,
	})
	if err := service.validate(route); err != nil {
		t.Fatal(err)
	}
	if route.ServicePort != 8443 || route.Scheme != "https" || route.Path != "/app" || route.PathType != "Exact" {
		t.Fatalf("defaults were not applied: %#v", route)
	}

	serviceApply := service.serviceApply(route)
	if serviceApply.Labels[labelPartOf] != "custom-edge" || serviceApply.Labels[labelManagedBy] != "custom-manager" {
		t.Fatalf("unexpected service labels: %#v", serviceApply.Labels)
	}
	if serviceApply.Annotations[annotationManagedBy] != "custom-manager" {
		t.Fatalf("expected service managed annotation, got %#v", serviceApply.Annotations)
	}

	ingress := service.ingressApply(route)
	if ingress.Spec.IngressClassName == nil || *ingress.Spec.IngressClassName != "traefik" {
		t.Fatalf("unexpected ingress class: %#v", ingress.Spec.IngressClassName)
	}
	if ingress.Labels[labelPartOf] != "custom-edge" || ingress.Labels[labelManagedBy] != "custom-manager" {
		t.Fatalf("unexpected labels: %#v", ingress.Labels)
	}
	if ingress.Annotations["dns.example.io/hostname"] != "app.example.com" ||
		ingress.Annotations[annotationManagedBy] != "custom-manager" ||
		ingress.Annotations["dns.example.io/ttl"] != "60" ||
		ingress.Annotations["cert-manager.io/cluster-issuer"] != "internal" ||
		ingress.Annotations["proxy.example.io/backend-protocol"] != "HTTPS" ||
		ingress.Annotations["proxy.example.io/ssl-redirect"] != "false" {
		t.Fatalf("unexpected annotations: %#v", ingress.Annotations)
	}
	path := ingress.Spec.Rules[0].HTTP.Paths[0]
	if path.Path == nil || *path.Path != "/app" || path.PathType == nil || *path.PathType != networkingv1.PathTypeExact {
		t.Fatalf("unexpected path: %#v", path)
	}

	endpointSlice := service.endpointSliceApply(route)
	if endpointSlice.AddressType == nil || *endpointSlice.AddressType != discoveryv1.AddressTypeIPv4 {
		t.Fatalf("unexpected address type: %#v", endpointSlice.AddressType)
	}
	if endpointSlice.Annotations[annotationManagedBy] != "custom-manager" {
		t.Fatalf("expected endpointslice managed annotation, got %#v", endpointSlice.Annotations)
	}
}

func TestGatewayRouteApplyUsesConfiguredParentRef(t *testing.T) {
	service := newTestService(fake.NewSimpleClientset(), Options{
		Namespace:            "edge-proxy",
		IngressRoutesEnabled: false,
		GatewayRoutesEnabled: true,
		GatewayParentRefs: []GatewayParentRef{{
			Name:        "edge-gateway",
			Namespace:   "gateway-system",
			SectionName: "https",
		}},
	})

	route := service.withDefaults(HostRoute{
		Name:       "app",
		Host:       "app.example.com",
		TargetIP:   "192.0.2.10",
		TargetPort: 8080,
	})
	if err := service.validate(route); err != nil {
		t.Fatal(err)
	}
	if route.RouteType != routeTypeGateway {
		t.Fatalf("expected gateway route type, got %#v", route)
	}

	httpRoute := service.httpRouteApply(route)
	if httpRoute.Annotations[annotationManagedBy] != defaultManagedByLabelValue {
		t.Fatalf("expected httproute managed annotation, got %#v", httpRoute.Annotations)
	}
	if len(httpRoute.Spec.Hostnames) != 1 || httpRoute.Spec.Hostnames[0] != "app.example.com" {
		t.Fatalf("unexpected hostnames: %#v", httpRoute.Spec.Hostnames)
	}
	parent := httpRoute.Spec.ParentRefs[0]
	if parent.Name == nil || *parent.Name != "edge-gateway" || parent.Namespace == nil || *parent.Namespace != "gateway-system" || parent.SectionName == nil || *parent.SectionName != "https" {
		t.Fatalf("unexpected parent ref: %#v", parent)
	}
	backend := httpRoute.Spec.Rules[0].BackendRefs[0]
	if backend.Name == nil || *backend.Name != "app" || backend.Port == nil || *backend.Port != 80 {
		t.Fatalf("unexpected backend ref: %#v", backend)
	}
}

func TestListReadOnlyIncludesSingleRouteNamespaces(t *testing.T) {
	client := fake.NewSimpleClientset(
		&networkingv1.Ingress{
			ObjectMeta: metav1.ObjectMeta{Name: "books", Namespace: "audiobookshelf"},
			Spec: networkingv1.IngressSpec{
				IngressClassName: stringPtr("nginx"),
				Rules: []networkingv1.IngressRule{{
					Host: "books.example.com",
				}},
			},
		},
		&networkingv1.Ingress{
			ObjectMeta: metav1.ObjectMeta{Name: "managed", Namespace: "edge-proxy", Labels: routeLabels("managed")},
			Spec:       networkingv1.IngressSpec{Rules: []networkingv1.IngressRule{{Host: "managed.example.com"}}},
		},
	)
	service := newTestService(client, Options{Namespace: "edge-proxy", ReadOnlyEnabled: true})

	snapshots, err := service.ListReadOnly(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(snapshots) != 1 {
		t.Fatalf("expected one read-only namespace, got %#v", snapshots)
	}
	if snapshots[0].Namespace != "audiobookshelf" || len(snapshots[0].Routes) != 1 || snapshots[0].Routes[0].Name != "books" {
		t.Fatalf("unexpected snapshots: %#v", snapshots)
	}
}

func newTestService(client *fake.Clientset, opts Options) *Service {
	return NewService(client, gatewayfake.NewSimpleClientset(), opts)
}

func routeLabels(name string) map[string]string {
	return map[string]string{
		labelName:   name,
		labelPartOf: defaultPartOfLabelValue,
	}
}

func stringPtr(value string) *string {
	return &value
}

func pathTypePtr(value networkingv1.PathType) *networkingv1.PathType {
	return &value
}

func protocolPtr(value corev1.Protocol) *corev1.Protocol {
	return &value
}
