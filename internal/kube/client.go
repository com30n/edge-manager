package kube

import (
	"os"
	"path/filepath"

	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
	gatewayclientset "sigs.k8s.io/gateway-api/pkg/client/clientset/versioned"
)

type Clients struct {
	Kubernetes kubernetes.Interface
	Gateway    gatewayclientset.Interface
}

func NewClient() (kubernetes.Interface, error) {
	clients, err := NewClients()
	if err != nil {
		return nil, err
	}
	return clients.Kubernetes, nil
}

func NewClients() (Clients, error) {
	cfg, err := rest.InClusterConfig()
	if err != nil {
		cfg, err = clientcmd.BuildConfigFromFlags("", kubeconfigPath())
		if err != nil {
			return Clients{}, err
		}
	}
	kubeClient, err := kubernetes.NewForConfig(cfg)
	if err != nil {
		return Clients{}, err
	}
	gatewayClient, err := gatewayclientset.NewForConfig(cfg)
	if err != nil {
		return Clients{}, err
	}
	return Clients{Kubernetes: kubeClient, Gateway: gatewayClient}, nil
}

func kubeconfigPath() string {
	if path := os.Getenv("KUBECONFIG"); path != "" {
		return path
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".kube", "config")
}
