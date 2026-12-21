/*
Copyright The Kubernetes Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package e2e

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/wait"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
	"sigs.k8s.io/yaml"
)

const (
	defaultNamespace = "mss-e2e"
	metricsPath      = "/metrics"

	// A real engine downloads and loads its model, so readiness can take a while.
	deploymentReadyTimeout = 15 * time.Minute
	servableTimeout        = 2 * time.Minute
	namespaceDeleteTimeout = 2 * time.Minute
	pollInterval           = 2 * time.Second
	logTailLines           = 50

	// requestTimeout bounds every HTTP request to the pod. Port-forward streams
	// do not support deadlines, so this is what stops a hung request.
	requestTimeout = 2 * time.Minute
)

const (
	// exporterContainer is the name every e2e manifest gives the exporter sidecar.
	exporterContainer = "metrics-exporter"

	// Placeholders the test replaces in the manifest.
	profilePlaceholder          = "$E2E_PROFILE"
	mockerEngineTypePlaceholder = "$E2E_MOCKER_ENGINE_TYPE"
)

// mockerEngineTypes maps a catalog profile name to the mocker's --engine-type.
var mockerEngineTypes = map[string]string{
	"vllm":    "vllm",
	"sglang":  "sglang",
	"trt-llm": "trtllm",
}

// loadDeployment reads the Deployment manifest at path, fills its placeholders
// for the profile under test, and overrides the exporter image with E2E_IMAGE
// when it is set.
func loadDeployment(t *testing.T, path, profileName string) *appsv1.Deployment {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read manifest: %v", err)
	}
	manifest := strings.ReplaceAll(string(raw), profilePlaceholder, profileName)
	if strings.Contains(manifest, mockerEngineTypePlaceholder) {
		engineType, ok := mockerEngineTypes[profileName]
		if !ok {
			t.Fatalf("no mocker engine type for profile %q", profileName)
		}
		manifest = strings.ReplaceAll(manifest, mockerEngineTypePlaceholder, engineType)
	}

	deployment := &appsv1.Deployment{}
	if err := yaml.Unmarshal([]byte(manifest), deployment); err != nil {
		t.Fatalf("parse manifest %s: %v", path, err)
	}
	if deployment.Kind != "Deployment" {
		t.Fatalf("manifest %s must be a single Deployment, got kind %q", path, deployment.Kind)
	}
	if image := os.Getenv("E2E_IMAGE"); image != "" {
		exporterOf(t, deployment).Image = image
	}
	return deployment
}

// exporterOf returns the exporter sidecar of the deployment.
func exporterOf(t *testing.T, deployment *appsv1.Deployment) *corev1.Container {
	t.Helper()
	containers := deployment.Spec.Template.Spec.Containers
	for i := range containers {
		if containers[i].Name == exporterContainer {
			return &containers[i]
		}
	}
	t.Fatalf("deployment %s has no %q container", deployment.Name, exporterContainer)
	return nil
}

// exporterFlag returns the value of the exporter's --name=value argument.
func exporterFlag(t *testing.T, exporter *corev1.Container, name string) string {
	t.Helper()
	for _, arg := range exporter.Args {
		if value, ok := strings.CutPrefix(arg, "--"+name+"="); ok {
			return value
		}
	}
	t.Fatalf("container %q must set --%s=<value>", exporter.Name, name)
	return ""
}

// exporterPortFlag returns the exporter's --name=<port> argument as a port.
func exporterPortFlag(t *testing.T, exporter *corev1.Container, name string) int {
	t.Helper()
	value := exporterFlag(t, exporter, name)
	port, err := strconv.Atoi(value)
	if err != nil {
		t.Fatalf("invalid --%s %q: must be a TCP port", name, value)
	}
	return port
}

func envOr(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}

// cluster wraps the clients for the cluster in the current kube context.
type cluster struct {
	config    *rest.Config
	client    kubernetes.Interface
	namespace string
}

// newCluster connects to the current kube context. The namespace is E2E_NS.
func newCluster(t *testing.T) *cluster {
	t.Helper()
	config, err := clientcmd.NewNonInteractiveDeferredLoadingClientConfig(
		clientcmd.NewDefaultClientConfigLoadingRules(),
		&clientcmd.ConfigOverrides{},
	).ClientConfig()
	if err != nil {
		t.Fatalf("load kubeconfig: %v", err)
	}
	client, err := kubernetes.NewForConfig(config)
	if err != nil {
		t.Fatalf("create Kubernetes client: %v", err)
	}
	return &cluster{
		config:    config,
		client:    client,
		namespace: envOr("E2E_NS", defaultNamespace),
	}
}

// createNamespace creates the test namespace and registers a cleanup that
// deletes it, together with everything the test deployed into it.
func (c *cluster) createNamespace(t *testing.T) {
	t.Helper()
	namespaces := c.client.CoreV1().Namespaces()
	ns := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: c.namespace}}
	if _, err := namespaces.Create(t.Context(), ns, metav1.CreateOptions{}); err != nil {
		t.Fatalf("create namespace %s: %v", c.namespace, err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), namespaceDeleteTimeout)
		defer cancel()
		err := namespaces.Delete(ctx, c.namespace, metav1.DeleteOptions{})
		if err != nil && !apierrors.IsNotFound(err) {
			t.Errorf("delete namespace %s: %v", c.namespace, err)
			return
		}
		err = wait.PollUntilContextCancel(ctx, pollInterval, true, func(ctx context.Context) (bool, error) {
			_, err := namespaces.Get(ctx, c.namespace, metav1.GetOptions{})
			return apierrors.IsNotFound(err), nil
		})
		if err != nil {
			t.Errorf("wait for namespace %s to be deleted: %v", c.namespace, err)
		}
	})
}

// deploy creates the deployment, waits until one of its pods is ready, and
// returns that pod's name. It registers a cleanup that dumps the pods' state on
// failure; the namespace cleanup deletes them.
func (c *cluster) deploy(t *testing.T, deployment *appsv1.Deployment) string {
	t.Helper()
	deployment.Namespace = c.namespace
	deployments := c.client.AppsV1().Deployments(c.namespace)
	if _, err := deployments.Create(t.Context(), deployment, metav1.CreateOptions{}); err != nil {
		t.Fatalf("create deployment %s: %v", deployment.Name, err)
	}
	podSelector := metav1.ListOptions{LabelSelector: metav1.FormatLabelSelector(deployment.Spec.Selector)}
	pods := c.client.CoreV1().Pods(c.namespace)
	t.Cleanup(func() {
		if !t.Failed() {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
		defer cancel()
		list, err := pods.List(ctx, podSelector)
		if err != nil {
			t.Logf("list pods of deployment %s for debugging: %v", deployment.Name, err)
			return
		}
		for _, pod := range list.Items {
			c.dumpPod(ctx, t, pod.Name)
		}
	})

	var podName string
	err := wait.PollUntilContextTimeout(t.Context(), pollInterval, deploymentReadyTimeout, true, func(ctx context.Context) (bool, error) {
		list, err := pods.List(ctx, podSelector)
		if err != nil {
			return false, err
		}
		for _, pod := range list.Items {
			if isReady(&pod) {
				podName = pod.Name
				return true, nil
			}
		}
		return false, nil
	})
	if err != nil {
		t.Fatalf("wait for deployment %s to have a ready pod: %v", deployment.Name, err)
	}
	return podName
}

func isReady(pod *corev1.Pod) bool {
	for _, cond := range pod.Status.Conditions {
		if cond.Type == corev1.PodReady {
			return cond.Status == corev1.ConditionTrue
		}
	}
	return false
}

// dumpPod logs the pod's status and the tail of every container's logs.
func (c *cluster) dumpPod(ctx context.Context, t *testing.T, name string) {
	pods := c.client.CoreV1().Pods(c.namespace)
	pod, err := pods.Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		t.Logf("get pod %s for debugging: %v", name, err)
		return
	}
	t.Logf("pod %s phase=%s", name, pod.Status.Phase)
	for _, cs := range pod.Status.ContainerStatuses {
		t.Logf("container %s ready=%t restarts=%d state=%+v", cs.Name, cs.Ready, cs.RestartCount, cs.State)
	}
	tail := int64(logTailLines)
	for _, container := range pod.Spec.Containers {
		logs, err := pods.GetLogs(name, &corev1.PodLogOptions{Container: container.Name, TailLines: &tail}).DoRaw(ctx)
		if err != nil {
			t.Logf("logs of %s: %v", container.Name, err)
			continue
		}
		t.Logf("logs of %s:\n%s", container.Name, logs)
	}
}

// endpointPorts groups the three container ports the e2e test reaches.
type endpointPorts struct {
	inference     int
	engineMetrics int
	exporter      int
}

// endpoints addresses one pod's container ports through the API server's
// port-forward, so no local ports are opened.
type endpoints struct {
	client *http.Client
	host   string // <namespace>.<pod>, resolved by newPodTransport
	ports  endpointPorts
}

// endpoints returns the HTTP endpoints of the named pod. Idle port-forward
// connections are closed when the test ends.
func (c *cluster) endpoints(t *testing.T, pod string, ports endpointPorts) endpoints {
	t.Helper()
	transport := newPodTransport(c.client, c.config)
	t.Cleanup(transport.CloseIdleConnections)
	return endpoints{
		client: &http.Client{Transport: transport, Timeout: requestTimeout},
		host:   c.namespace + "." + pod,
		ports:  ports,
	}
}

func (e endpoints) url(port int, path string) string {
	return fmt.Sprintf("http://%s:%d%s", e.host, port, path)
}

func (e endpoints) inferenceURL(path string) string { return e.url(e.ports.inference, path) }
func (e endpoints) engineMetricsURL() string        { return e.url(e.ports.engineMetrics, metricsPath) }
func (e endpoints) exporterMetricsURL() string      { return e.url(e.ports.exporter, metricsPath) }

// waitServable polls until the inference endpoint lists a model and both
// metrics endpoints answer, and returns the model's name. Pod readiness does
// not cover model discovery.
func waitServable(t *testing.T, ep endpoints) string {
	t.Helper()
	var servedModel string
	err := wait.PollUntilContextTimeout(t.Context(), time.Second, servableTimeout, true, func(ctx context.Context) (bool, error) {
		models, err := get(ctx, ep.client, ep.inferenceURL("/v1/models"))
		if err != nil {
			return false, nil
		}
		var list struct {
			Data []struct {
				ID string `json:"id"`
			} `json:"data"`
		}
		if err := json.Unmarshal([]byte(models), &list); err != nil || len(list.Data) == 0 {
			return false, nil
		}
		for _, u := range []string{ep.engineMetricsURL(), ep.exporterMetricsURL()} {
			if _, err := get(ctx, ep.client, u); err != nil {
				return false, nil
			}
		}
		servedModel = list.Data[0].ID
		return true, nil
	})
	if err != nil {
		t.Fatalf("no model became servable: %v", err)
	}
	return servedModel
}

func get(ctx context.Context, client *http.Client, url string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	if resp.StatusCode != http.StatusOK {
		return "", errors.New(resp.Status)
	}
	return string(body), nil
}
