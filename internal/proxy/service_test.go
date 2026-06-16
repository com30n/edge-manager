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
)

func TestListMergesIngressServiceAndEndpointSlice(t *testing.T) {
	portName := "http"
	targetPort := int32(8123)
	client := fake.NewSimpleClientset(
		&corev1.Service{
			ObjectMeta: metav1.ObjectMeta{Name: "ha", Namespace: "edge-proxy", Labels: routeLabels("ha")},
			Spec: corev1.ServiceSpec{
				ClusterIP: "10.0.0.10",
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
					labelPartOf:                  partOfValue,
					discoveryv1.LabelServiceName: "ha",
				},
			},
			AddressType: discoveryv1.AddressTypeIPv4,
			Endpoints:   []discoveryv1.Endpoint{{Addresses: []string{"192.168.1.94"}}},
			Ports:       []discoveryv1.EndpointPort{{Name: &portName, Port: &targetPort, Protocol: protocolPtr(corev1.ProtocolTCP)}},
		},
		&networkingv1.Ingress{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "ha",
				Namespace: "edge-proxy",
				Labels:    routeLabels("ha"),
				Annotations: map[string]string{
					annotationHostname:    "ha.home.example.dev",
					annotationSSLRedirect: "true",
				},
			},
			Spec: networkingv1.IngressSpec{
				IngressClassName: stringPtr("nginx"),
				Rules: []networkingv1.IngressRule{{
					Host: "ha.home.example.dev",
					IngressRuleValue: networkingv1.IngressRuleValue{HTTP: &networkingv1.HTTPIngressRuleValue{
						Paths: []networkingv1.HTTPIngressPath{{
							Path:     "/",
							PathType: pathTypePtr(networkingv1.PathTypePrefix),
						}},
					}},
				}},
				TLS: []networkingv1.IngressTLS{{Hosts: []string{"ha.home.example.dev"}}},
			},
		},
	)

	service := NewService(client, Options{Namespace: "edge-proxy", IngressClassName: "nginx"})
	routes, err := service.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(routes) != 1 {
		t.Fatalf("expected one route, got %d", len(routes))
	}
	route := routes[0]
	if route.Name != "ha" || route.Host != "ha.home.example.dev" || route.TargetIP != "192.168.1.94" {
		t.Fatalf("unexpected route: %#v", route)
	}
	if route.TargetPort != 8123 || route.ServicePort != 80 || route.Scheme != "http" {
		t.Fatalf("unexpected port data: %#v", route)
	}
}

func TestValidateRejectsInvalidRoute(t *testing.T) {
	route := HostRoute{
		Name:             "Bad_Name",
		Host:             "https://ha.home.example.dev",
		TargetIP:         "192.168.1.94",
		TargetPort:       8123,
		ServicePort:      80,
		Scheme:           "http",
		Path:             "/",
		IngressClassName: "nginx",
	}
	if err := validate(route); err == nil {
		t.Fatal("expected invalid route error")
	}
}

func TestWithDefaultsSetsServicePortFromScheme(t *testing.T) {
	service := NewService(fake.NewSimpleClientset(), Options{Namespace: "edge-proxy", IngressClassName: "nginx"})

	httpRoute := service.withDefaults(HostRoute{Name: "ha", Scheme: "http"})
	if httpRoute.ServicePort != 80 {
		t.Fatalf("expected http service port 80, got %d", httpRoute.ServicePort)
	}

	httpsRoute := service.withDefaults(HostRoute{Name: "nas", Scheme: "https"})
	if httpsRoute.ServicePort != 443 {
		t.Fatalf("expected https service port 443, got %d", httpsRoute.ServicePort)
	}
}

func routeLabels(name string) map[string]string {
	return map[string]string{
		labelName:   name,
		labelPartOf: partOfValue,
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
