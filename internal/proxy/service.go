package proxy

import (
	"context"
	"fmt"
	"net/netip"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	corev1 "k8s.io/api/core/v1"
	discoveryv1 "k8s.io/api/discovery/v1"
	networkingv1 "k8s.io/api/networking/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/util/intstr"
	coreapply "k8s.io/client-go/applyconfigurations/core/v1"
	discoveryapply "k8s.io/client-go/applyconfigurations/discovery/v1"
	networkingapply "k8s.io/client-go/applyconfigurations/networking/v1"
	"k8s.io/client-go/kubernetes"
)

const (
	labelName      = "app.kubernetes.io/name"
	labelPartOf    = "app.kubernetes.io/part-of"
	labelManagedBy = "app.kubernetes.io/managed-by"

	defaultPartOfLabelValue              = "edge-proxy"
	defaultManagedByLabelValue           = "edge-manager"
	defaultExternalDNSHostnameAnnotation = "external-dns.alpha.kubernetes.io/hostname"
	defaultBackendProtocolAnnotation     = "nginx.ingress.kubernetes.io/backend-protocol"
	defaultSSLRedirectAnnotation         = "nginx.ingress.kubernetes.io/ssl-redirect"
)

var dnsLabel = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`)

type Options struct {
	Namespace                     string
	IngressClassName              string
	FieldManager                  string
	PartOfLabelValue              string
	ManagedByLabelValue           string
	DefaultScheme                 string
	HTTPServicePort               int32
	HTTPSServicePort              int32
	DefaultPath                   string
	DefaultPathType               string
	DefaultTLSDisabled            bool
	DefaultSSLRedirectDisabled    bool
	EndpointSliceAddressType      string
	ExternalDNSDisabled           bool
	ExternalDNSHostnameAnnotation string
	ExternalDNSDefaultAnnotations map[string]string
	IngressDefaultAnnotations     map[string]string
	BackendProtocolAnnotation     string
	SSLRedirectAnnotation         string
}

type Service struct {
	client                        kubernetes.Interface
	namespace                     string
	ingressClassName              string
	fieldManager                  string
	partOfLabelValue              string
	managedByLabelValue           string
	defaultScheme                 string
	httpServicePort               int32
	httpsServicePort              int32
	defaultPath                   string
	defaultPathType               string
	defaultTLS                    bool
	defaultSSLRedirect            bool
	endpointSliceAddressType      discoveryv1.AddressType
	externalDNSEnabled            bool
	externalDNSHostnameAnnotation string
	externalDNSDefaultAnnotations map[string]string
	ingressDefaultAnnotations     map[string]string
	backendProtocolAnnotation     string
	sslRedirectAnnotation         string
}

func NewService(client kubernetes.Interface, opts Options) *Service {
	defaultScheme := strings.ToLower(fallback(opts.DefaultScheme, "http"))
	if !slices.Contains([]string{"http", "https"}, defaultScheme) {
		defaultScheme = "http"
	}
	httpServicePort := opts.HTTPServicePort
	if httpServicePort == 0 {
		httpServicePort = 80
	}
	httpsServicePort := opts.HTTPSServicePort
	if httpsServicePort == 0 {
		httpsServicePort = 443
	}
	return &Service{
		client:                        client,
		namespace:                     fallback(opts.Namespace, "edge-proxy"),
		ingressClassName:              fallback(opts.IngressClassName, "nginx"),
		fieldManager:                  fallback(opts.FieldManager, "edge-manager"),
		partOfLabelValue:              fallback(opts.PartOfLabelValue, defaultPartOfLabelValue),
		managedByLabelValue:           fallback(opts.ManagedByLabelValue, defaultManagedByLabelValue),
		defaultScheme:                 defaultScheme,
		httpServicePort:               httpServicePort,
		httpsServicePort:              httpsServicePort,
		defaultPath:                   fallback(opts.DefaultPath, "/"),
		defaultPathType:               normalizePathType(fallback(opts.DefaultPathType, string(networkingv1.PathTypePrefix))),
		defaultTLS:                    !opts.DefaultTLSDisabled,
		defaultSSLRedirect:            !opts.DefaultSSLRedirectDisabled,
		endpointSliceAddressType:      normalizeAddressType(opts.EndpointSliceAddressType),
		externalDNSEnabled:            !opts.ExternalDNSDisabled,
		externalDNSHostnameAnnotation: fallback(opts.ExternalDNSHostnameAnnotation, defaultExternalDNSHostnameAnnotation),
		externalDNSDefaultAnnotations: copyMap(opts.ExternalDNSDefaultAnnotations),
		ingressDefaultAnnotations:     copyMap(opts.IngressDefaultAnnotations),
		backendProtocolAnnotation:     opts.BackendProtocolAnnotation,
		sslRedirectAnnotation:         opts.SSLRedirectAnnotation,
	}
}

func (s *Service) List(ctx context.Context) ([]HostRoute, error) {
	selector := labels.SelectorFromSet(labels.Set{labelPartOf: s.partOfLabelValue}).String()

	ingresses, err := s.client.NetworkingV1().Ingresses(s.namespace).List(ctx, metav1.ListOptions{LabelSelector: selector})
	if err != nil {
		return nil, err
	}
	services, err := s.client.CoreV1().Services(s.namespace).List(ctx, metav1.ListOptions{LabelSelector: selector})
	if err != nil {
		return nil, err
	}
	slicesList, err := s.client.DiscoveryV1().EndpointSlices(s.namespace).List(ctx, metav1.ListOptions{LabelSelector: selector})
	if err != nil {
		return nil, err
	}

	byName := map[string]*HostRoute{}
	for i := range services.Items {
		service := &services.Items[i]
		route := s.baseRoute(service.Name)
		route.mergeService(service)
		byName[service.Name] = route
	}
	for i := range ingresses.Items {
		ingress := &ingresses.Items[i]
		route := byName[ingress.Name]
		if route == nil {
			route = s.baseRoute(ingress.Name)
			byName[ingress.Name] = route
		}
		s.mergeIngress(route, ingress)
	}
	for i := range slicesList.Items {
		endpointSlice := &slicesList.Items[i]
		serviceName := endpointSlice.Labels[discoveryv1.LabelServiceName]
		if serviceName == "" {
			serviceName = endpointSlice.Name
		}
		route := byName[serviceName]
		if route == nil {
			route = s.baseRoute(serviceName)
			byName[serviceName] = route
		}
		route.mergeEndpointSlice(endpointSlice)
	}

	routes := make([]HostRoute, 0, len(byName))
	for _, route := range byName {
		routes = append(routes, *route)
	}
	sort.Slice(routes, func(i, j int) bool {
		return routes[i].Name < routes[j].Name
	})
	return routes, nil
}

func (s *Service) Apply(ctx context.Context, route HostRoute) (HostRoute, error) {
	route = s.withDefaults(route)
	if err := s.validate(route); err != nil {
		return HostRoute{}, err
	}
	if err := s.ensureWritable(ctx, route.Name); err != nil {
		return HostRoute{}, err
	}

	if _, err := s.client.CoreV1().Services(s.namespace).Apply(ctx, s.serviceApply(route), metav1.ApplyOptions{
		FieldManager: s.fieldManager,
		Force:        true,
	}); err != nil {
		return HostRoute{}, fmt.Errorf("apply service: %w", err)
	}
	if _, err := s.client.DiscoveryV1().EndpointSlices(s.namespace).Apply(ctx, s.endpointSliceApply(route), metav1.ApplyOptions{
		FieldManager: s.fieldManager,
		Force:        true,
	}); err != nil {
		return HostRoute{}, fmt.Errorf("apply endpointslice: %w", err)
	}
	if _, err := s.client.NetworkingV1().Ingresses(s.namespace).Apply(ctx, s.ingressApply(route), metav1.ApplyOptions{
		FieldManager: s.fieldManager,
		Force:        true,
	}); err != nil {
		return HostRoute{}, fmt.Errorf("apply ingress: %w", err)
	}

	applied, err := s.Get(ctx, route.Name)
	if err != nil {
		return route, nil
	}
	return applied, nil
}

func (s *Service) Get(ctx context.Context, name string) (HostRoute, error) {
	routes, err := s.List(ctx)
	if err != nil {
		return HostRoute{}, err
	}
	for _, route := range routes {
		if route.Name == name {
			return route, nil
		}
	}
	return HostRoute{}, apierrors.NewNotFound(corev1.Resource("service"), name)
}

func (s *Service) Delete(ctx context.Context, name string) error {
	if !validDNSLabel(name) {
		return fmt.Errorf("invalid route name %q", name)
	}
	if err := s.ensureWritable(ctx, name); err != nil {
		return err
	}
	propagation := metav1.DeletePropagationForeground
	deleteOptions := metav1.DeleteOptions{PropagationPolicy: &propagation}

	if err := s.deleteEndpointSlices(ctx, name); err != nil {
		return err
	}
	if err := s.client.NetworkingV1().Ingresses(s.namespace).Delete(ctx, name, deleteOptions); err != nil && !apierrors.IsNotFound(err) {
		return err
	}
	if err := s.client.CoreV1().Services(s.namespace).Delete(ctx, name, deleteOptions); err != nil && !apierrors.IsNotFound(err) {
		return err
	}
	return nil
}

func (s *Service) ensureWritable(ctx context.Context, name string) error {
	if err := s.ensureOwnedService(ctx, name); err != nil {
		return err
	}
	if err := s.ensureOwnedIngress(ctx, name); err != nil {
		return err
	}
	return nil
}

func (s *Service) ensureOwnedService(ctx context.Context, name string) error {
	item, err := s.client.CoreV1().Services(s.namespace).Get(ctx, name, metav1.GetOptions{})
	if apierrors.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if item.Labels[labelPartOf] != s.partOfLabelValue {
		return fmt.Errorf("service %q exists but is not labeled %s=%s", name, labelPartOf, s.partOfLabelValue)
	}
	return nil
}

func (s *Service) ensureOwnedIngress(ctx context.Context, name string) error {
	item, err := s.client.NetworkingV1().Ingresses(s.namespace).Get(ctx, name, metav1.GetOptions{})
	if apierrors.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if item.Labels[labelPartOf] != s.partOfLabelValue {
		return fmt.Errorf("ingress %q exists but is not labeled %s=%s", name, labelPartOf, s.partOfLabelValue)
	}
	return nil
}

func (s *Service) deleteEndpointSlices(ctx context.Context, name string) error {
	selector := labels.SelectorFromSet(labels.Set{
		labelPartOf:                  s.partOfLabelValue,
		discoveryv1.LabelServiceName: name,
	}).String()
	items, err := s.client.DiscoveryV1().EndpointSlices(s.namespace).List(ctx, metav1.ListOptions{LabelSelector: selector})
	if err != nil {
		return err
	}
	for _, item := range items.Items {
		if err := s.client.DiscoveryV1().EndpointSlices(s.namespace).Delete(ctx, item.Name, metav1.DeleteOptions{}); err != nil && !apierrors.IsNotFound(err) {
			return err
		}
	}
	return nil
}

func (s *Service) baseRoute(name string) *HostRoute {
	return &HostRoute{
		Name:             name,
		Scheme:           s.defaultScheme,
		ServicePort:      s.defaultServicePort(s.defaultScheme),
		Path:             s.defaultPath,
		PathType:         s.defaultPathType,
		TLS:              s.defaultTLS,
		SSLRedirect:      s.defaultSSLRedirect,
		IngressClassName: s.ingressClassName,
	}
}

func (s *Service) withDefaults(route HostRoute) HostRoute {
	route.Name = strings.TrimSpace(strings.ToLower(route.Name))
	route.Host = strings.TrimSpace(strings.ToLower(route.Host))
	route.TargetIP = strings.TrimSpace(route.TargetIP)
	route.Scheme = strings.ToLower(strings.TrimSpace(route.Scheme))
	route.Path = strings.TrimSpace(route.Path)
	route.IngressClassName = strings.TrimSpace(route.IngressClassName)
	route.PathType = normalizePathType(route.PathType)
	if route.Scheme == "" {
		route.Scheme = s.defaultScheme
	}
	if route.Path == "" {
		route.Path = s.defaultPath
	}
	if route.PathType == "" {
		route.PathType = s.defaultPathType
	}
	if route.IngressClassName == "" {
		route.IngressClassName = s.ingressClassName
	}
	if route.ServicePort == 0 {
		route.ServicePort = s.defaultServicePort(route.Scheme)
	}
	return route
}

func (s *Service) defaultServicePort(scheme string) int32 {
	if scheme == "https" {
		return s.httpsServicePort
	}
	return s.httpServicePort
}

func (s *Service) serviceApply(route HostRoute) *coreapply.ServiceApplyConfiguration {
	portName := route.portName()
	return coreapply.Service(route.Name, "").
		WithLabels(s.commonLabels(route)).
		WithSpec(coreapply.ServiceSpec().
			WithType(corev1.ServiceTypeClusterIP).
			WithPorts(coreapply.ServicePort().
				WithName(portName).
				WithProtocol(corev1.ProtocolTCP).
				WithPort(route.ServicePort).
				WithTargetPort(intstr.FromInt(int(route.TargetPort)))))
}

func (s *Service) endpointSliceApply(route HostRoute) *discoveryapply.EndpointSliceApplyConfiguration {
	portName := route.portName()
	return discoveryapply.EndpointSlice(route.Name, "").
		WithAddressType(s.endpointSliceAddressType).
		WithLabels(s.endpointSliceLabels(route)).
		WithPorts(discoveryapply.EndpointPort().
			WithName(portName).
			WithProtocol(corev1.ProtocolTCP).
			WithPort(route.TargetPort)).
		WithEndpoints(discoveryapply.Endpoint().
			WithAddresses(route.TargetIP))
}

func (s *Service) ingressApply(route HostRoute) *networkingapply.IngressApplyConfiguration {
	pathType := networkingv1.PathType(route.PathType)
	backend := networkingapply.IngressBackend().
		WithService(networkingapply.IngressServiceBackend().
			WithName(route.Name).
			WithPort(networkingapply.ServiceBackendPort().
				WithName(route.portName())))
	path := networkingapply.HTTPIngressPath().
		WithPath(route.Path).
		WithPathType(pathType).
		WithBackend(backend)
	rule := networkingapply.IngressRule().
		WithHost(route.Host).
		WithHTTP(networkingapply.HTTPIngressRuleValue().WithPaths(path))
	apply := networkingapply.Ingress(route.Name, "").
		WithLabels(s.commonLabels(route)).
		WithAnnotations(s.ingressAnnotations(route)).
		WithSpec(networkingapply.IngressSpec().
			WithIngressClassName(route.IngressClassName).
			WithRules(rule))
	if route.TLS {
		apply.Spec.WithTLS(networkingapply.IngressTLS().WithHosts(route.Host))
	}
	return apply
}

func (s *Service) commonLabels(route HostRoute) map[string]string {
	return map[string]string{
		labelName:      route.Name,
		labelPartOf:    s.partOfLabelValue,
		labelManagedBy: s.managedByLabelValue,
	}
}

func (s *Service) endpointSliceLabels(route HostRoute) map[string]string {
	labels := s.commonLabels(route)
	labels[discoveryv1.LabelServiceName] = route.Name
	labels[discoveryv1.LabelManagedBy] = s.managedByLabelValue
	return labels
}

func (s *Service) ingressAnnotations(route HostRoute) map[string]string {
	annotations := copyMap(s.ingressDefaultAnnotations)
	if s.externalDNSEnabled {
		for key, value := range s.externalDNSDefaultAnnotations {
			annotations[key] = value
		}
		if s.externalDNSHostnameAnnotation != "" {
			annotations[s.externalDNSHostnameAnnotation] = route.Host
		}
	}
	if s.sslRedirectAnnotation != "" {
		annotations[s.sslRedirectAnnotation] = strconv.FormatBool(route.SSLRedirect)
	}
	if route.Scheme == "https" && s.backendProtocolAnnotation != "" {
		annotations[s.backendProtocolAnnotation] = "HTTPS"
	}
	for key, value := range route.ExtraAnnotations {
		if s.ignoredAnnotation(key) {
			continue
		}
		annotations[key] = value
	}
	return annotations
}

func (route *HostRoute) mergeService(service *corev1.Service) {
	route.Status.ClusterIP = service.Spec.ClusterIP
	if len(service.Spec.Ports) == 0 {
		return
	}
	port := service.Spec.Ports[0]
	route.ServicePort = port.Port
	if port.TargetPort.IntVal > 0 {
		route.TargetPort = port.TargetPort.IntVal
	}
	if port.Name == "https" {
		route.Scheme = "https"
	}
}

func (route *HostRoute) mergeEndpointSlice(endpointSlice *discoveryv1.EndpointSlice) {
	route.Status.EndpointSlice = endpointSlice.Name
	if len(endpointSlice.Endpoints) > 0 && len(endpointSlice.Endpoints[0].Addresses) > 0 {
		route.TargetIP = endpointSlice.Endpoints[0].Addresses[0]
	}
	if len(endpointSlice.Ports) > 0 {
		port := endpointSlice.Ports[0]
		if port.Port != nil {
			route.TargetPort = *port.Port
		}
		if port.Name != nil && *port.Name == "https" {
			route.Scheme = "https"
		}
	}
}

func (s *Service) mergeIngress(route *HostRoute, ingress *networkingv1.Ingress) {
	if ingress.Spec.IngressClassName != nil {
		route.IngressClassName = *ingress.Spec.IngressClassName
	}
	if len(ingress.Spec.Rules) > 0 {
		rule := ingress.Spec.Rules[0]
		route.Host = rule.Host
		if rule.HTTP != nil && len(rule.HTTP.Paths) > 0 {
			path := rule.HTTP.Paths[0]
			route.Path = path.Path
			if path.PathType != nil {
				route.PathType = string(*path.PathType)
			}
			if path.Backend.Service != nil {
				if path.Backend.Service.Port.Name == "https" {
					route.Scheme = "https"
				}
			}
		}
	}
	route.TLS = len(ingress.Spec.TLS) > 0
	route.ExtraAnnotations = map[string]string{}
	for key, value := range ingress.Annotations {
		switch {
		case key == s.backendProtocolAnnotation:
			if strings.EqualFold(value, "https") {
				route.Scheme = "https"
			}
		case key == s.sslRedirectAnnotation:
			route.SSLRedirect = value != "false"
		case s.ignoredAnnotation(key):
			continue
		default:
			route.ExtraAnnotations[key] = value
		}
	}
	route.Status.LoadBalancer = ingressLoadBalancer(ingress)
}

func ingressLoadBalancer(ingress *networkingv1.Ingress) string {
	if len(ingress.Status.LoadBalancer.Ingress) == 0 {
		return ""
	}
	entry := ingress.Status.LoadBalancer.Ingress[0]
	if entry.IP != "" {
		return entry.IP
	}
	return entry.Hostname
}

func (route HostRoute) portName() string {
	if route.Scheme == "https" {
		return "https"
	}
	return "http"
}

func (s *Service) validate(route HostRoute) error {
	if !validDNSLabel(route.Name) {
		return fmt.Errorf("name must be a DNS label")
	}
	if !validHost(route.Host) {
		return fmt.Errorf("host must be a DNS name without scheme")
	}
	if _, err := netip.ParseAddr(route.TargetIP); err != nil {
		return fmt.Errorf("targetIP must be a valid IP address")
	}
	if route.TargetPort <= 0 || route.TargetPort > 65535 {
		return fmt.Errorf("targetPort must be between 1 and 65535")
	}
	if route.ServicePort <= 0 || route.ServicePort > 65535 {
		return fmt.Errorf("servicePort must be between 1 and 65535")
	}
	if !slices.Contains([]string{"http", "https"}, route.Scheme) {
		return fmt.Errorf("scheme must be http or https")
	}
	if !strings.HasPrefix(route.Path, "/") {
		return fmt.Errorf("path must start with /")
	}
	if !validPathType(route.PathType) {
		return fmt.Errorf("pathType must be Exact, Prefix, or ImplementationSpecific")
	}
	if route.IngressClassName == "" {
		return fmt.Errorf("ingressClassName is required")
	}
	return nil
}

func validDNSLabel(value string) bool {
	return len(value) <= 63 && dnsLabel.MatchString(value)
}

func validHost(value string) bool {
	if value == "" || len(value) > 253 || strings.Contains(value, "://") {
		return false
	}
	labels := strings.Split(strings.TrimSuffix(value, "."), ".")
	if len(labels) < 2 {
		return false
	}
	for _, label := range labels {
		if !validDNSLabel(label) {
			return false
		}
	}
	return true
}

func (s *Service) ignoredAnnotation(key string) bool {
	if key == "kubectl.kubernetes.io/last-applied-configuration" {
		return true
	}
	if s.externalDNSEnabled && key == s.externalDNSHostnameAnnotation {
		return true
	}
	if key == s.backendProtocolAnnotation || key == s.sslRedirectAnnotation {
		return true
	}
	if _, ok := s.externalDNSDefaultAnnotations[key]; ok {
		return true
	}
	if _, ok := s.ingressDefaultAnnotations[key]; ok {
		return true
	}
	return false
}

func normalizePathType(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "":
		return ""
	case "exact":
		return string(networkingv1.PathTypeExact)
	case "prefix":
		return string(networkingv1.PathTypePrefix)
	case "implementationspecific", "implementation-specific":
		return string(networkingv1.PathTypeImplementationSpecific)
	default:
		return value
	}
}

func validPathType(value string) bool {
	return slices.Contains([]string{
		string(networkingv1.PathTypeExact),
		string(networkingv1.PathTypePrefix),
		string(networkingv1.PathTypeImplementationSpecific),
	}, value)
}

func normalizeAddressType(value string) discoveryv1.AddressType {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "ipv6":
		return discoveryv1.AddressTypeIPv6
	case "fqdn":
		return discoveryv1.AddressTypeFQDN
	default:
		return discoveryv1.AddressTypeIPv4
	}
}

func copyMap(values map[string]string) map[string]string {
	copied := make(map[string]string, len(values))
	for key, value := range values {
		copied[key] = value
	}
	return copied
}

func fallback(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}
