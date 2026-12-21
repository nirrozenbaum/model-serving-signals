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

// Package modelserver runs the model-server conformance tests against a Pod.
package modelserver

import (
	"flag"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	clientset "k8s.io/client-go/kubernetes"
	"sigs.k8s.io/controller-runtime/pkg/client/config"
	"sigs.k8s.io/yaml"

	"sigs.k8s.io/model-serving-signals/pkg/translator"
	"sigs.k8s.io/model-serving-signals/test/common/dial"
	"sigs.k8s.io/model-serving-signals/test/common/inference"
	"sigs.k8s.io/model-serving-signals/test/conformance/modelserver/suite"
	"sigs.k8s.io/model-serving-signals/test/conformance/modelserver/tests"
)

const (
	defaultNamespace     = "default"
	defaultInferencePort = 8000
	defaultMetricsPort   = 9464
	defaultMetricsPath   = "/metrics"

	// requestTimeout bounds every HTTP request to the Pod. Port-forward streams do not support deadlines, so this
	// is what stops a hung request.
	requestTimeout = 2 * time.Minute
)

// Command-line flags of the model-server conformance tests.
var (
	pod           = flag.String("pod", "", "Name of the model-server Pod under test")
	namespace     = flag.String("namespace", defaultNamespace, "Namespace of the model-server Pod under test")
	model         = flag.String("model", "", "Name of the model the Pod serves")
	inferencePort = flag.Int("inference-port", defaultInferencePort, "Port of the Pod's OpenAI-compatible inference endpoint")
	metricsPort   = flag.Int("metrics-port", defaultMetricsPort, "Port of the Pod's contract metrics endpoint")
	metricsPath   = flag.String("metrics-path", defaultMetricsPath, "HTTP path of the Pod's contract metrics endpoint")
	runTest       = flag.String("run-test", "", "Name of a single test to run, instead of the whole suite")
	skipTests     = flag.String("skip-tests", "", "Comma-separated list of tests to skip")
	reportOutput  = flag.String("report-output", "", "The file where to write the conformance report")
	organization  = flag.String("organization", "", "Implementation's organization")
	project       = flag.String("project", "", "Implementation's project")
	url           = flag.String("url", "", "Implementation's url")
	version       = flag.String("version", "", "Implementation's version")
	contact       = flag.String("contact", "", "Comma-separated list of contact information for the maintainers")
)

// DefaultOptions will parse command line flags to populate a suite.Options struct.
// It will also initialize the HTTP client that reaches the Pod under test through the API server's port-forward.
func DefaultOptions(t *testing.T) suite.Options {
	require.NotEmpty(t, *pod, "the --pod flag is required")
	require.NotEmpty(t, *model, "the --model flag is required")

	cfg, err := config.GetConfig()
	require.NoError(t, err, "error loading Kubernetes config")
	clientset, err := clientset.NewForConfig(cfg)
	require.NoError(t, err, "error initializing Kubernetes clientset")

	transport := dial.NewPodTransport(clientset, cfg)
	t.Cleanup(transport.CloseIdleConnections)

	client := &http.Client{Transport: transport, Timeout: requestTimeout}
	// The pod transport resolves <namespace>.<pod> hosts.
	host := *namespace + "." + *pod

	return suite.Options{
		MetricsScraper:  translator.NewHTTPScraperWithClient(client, host, *metricsPort, *metricsPath),
		InferenceClient: inference.NewClient(client, host, *inferencePort, *model),
		RunTest:         *runTest,
		SkipTests:       splitList(*skipTests),
		Implementation: suite.Implementation{
			Organization: *organization,
			Project:      *project,
			URL:          *url,
			Version:      *version,
			Contact:      splitList(*contact),
		},
		ReportOutputPath: *reportOutput,
	}
}

// splitList splits the value of a comma-separated flag.
func splitList(value string) []string {
	if value == "" {
		return nil
	}
	return strings.Split(value, ",")
}

// RunConformance will run the model-server conformance tests
// using the default options computed from command line flags.
func RunConformance(t *testing.T) {
	RunConformanceWithOptions(t, DefaultOptions(t))
}

// RunConformanceWithOptions will run the model-server conformance tests
// with the supplied options.
func RunConformanceWithOptions(t *testing.T, opts suite.Options) {
	if opts.ReportOutputPath != "" {
		require.NoError(t, opts.Implementation.Validate(), "supplied Implementation details are not valid")
	}

	t.Log("Running conformance tests with:")
	t.Logf("  Run Test: %s", opts.RunTest)
	t.Logf("  Skip Tests: %v", opts.SkipTests)

	conformanceSuite, err := suite.NewConformanceTestSuite(opts)
	require.NoError(t, err, "error initializing conformance suite")

	conformanceSuite.Setup(t)
	conformanceSuite.Run(t, tests.ConformanceTests)

	if opts.ReportOutputPath != "" {
		rawReport, err := yaml.Marshal(conformanceSuite.Report())
		require.NoError(t, err, "error generating conformance report")
		require.NoError(t, os.WriteFile(opts.ReportOutputPath, rawReport, 0o600), "error writing report")
		t.Logf("Conformance report:\n%s", rawReport)
	}
}
