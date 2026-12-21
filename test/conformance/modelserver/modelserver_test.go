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

package modelserver

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/stretchr/testify/require"
	"sigs.k8s.io/yaml"

	"sigs.k8s.io/model-serving-signals/pkg/contract"
	"sigs.k8s.io/model-serving-signals/pkg/translator"
	"sigs.k8s.io/model-serving-signals/test/common/inference"
	"sigs.k8s.io/model-serving-signals/test/conformance/modelserver/suite"
	"sigs.k8s.io/model-serving-signals/test/conformance/modelserver/tests"
)

func TestConformance(t *testing.T) {
	if *pod == "" {
		// A plain `go test ./...` never touches a cluster.
		t.Skip("--pod is unset; pass the model-server Pod under test")
	}
	RunConformance(t)
}

// TestConformantModelServer runs the whole suite against an in-process model server that follows the
// contract, so the suite itself is covered without a cluster.
func TestConformantModelServer(t *testing.T) {
	opts := fakeModelServerOptions(t)
	opts.ReportOutputPath = filepath.Join(t.TempDir(), "report.yaml")

	RunConformanceWithOptions(t, opts)

	report := readReport(t, opts.ReportOutputPath)
	require.Equal(t, suite.Success, report.Result)
	require.Equal(t, suite.Statistics{Passed: len(tests.ConformanceTests)}, report.Statistics)
	require.Equal(t, opts.Implementation, report.Implementation)
}

// TestSkippedTestsMakeTheResultPartial checks that a run which skips tests is not reported as conformant.
func TestSkippedTestsMakeTheResultPartial(t *testing.T) {
	opts := fakeModelServerOptions(t)
	opts.ReportOutputPath = filepath.Join(t.TempDir(), "report.yaml")
	opts.RunTest = tests.MetricsEndpoint.ShortName

	RunConformanceWithOptions(t, opts)

	report := readReport(t, opts.ReportOutputPath)
	require.Equal(t, suite.Partial, report.Result)
	require.Equal(t, suite.Statistics{Passed: 1, Skipped: len(tests.ConformanceTests) - 1}, report.Statistics)
	require.Len(t, report.SkippedTests, len(tests.ConformanceTests)-1)
}

func readReport(t *testing.T, path string) suite.Report {
	t.Helper()
	rawReport, err := os.ReadFile(path)
	require.NoError(t, err)
	var report suite.Report
	require.NoError(t, yaml.Unmarshal(rawReport, &report))
	return report
}

// fakeModelServerOptions starts an in-process model server that follows the contract, and returns the suite
// options that reach it.
func fakeModelServerOptions(t *testing.T) suite.Options {
	t.Helper()
	server := httptest.NewServer(newFakeModelServer())
	t.Cleanup(server.Close)

	address := server.Listener.Addr().(*net.TCPAddr)
	host, port := address.IP.String(), address.Port
	return suite.Options{
		MetricsScraper:  translator.NewHTTPScraper(host, port, defaultMetricsPath),
		InferenceClient: inference.NewClient(server.Client(), host, port, "fake-model"),
		Implementation: suite.Implementation{
			Organization: "kubernetes-sigs",
			Project:      "model-serving-signals",
			URL:          "https://github.com/kubernetes-sigs/model-serving-signals",
			Version:      "fake",
		},
	}
}

// tokenInterval is how long the fake model server takes to generate a token.
const tokenInterval = time.Millisecond

// fakeModelServer serves chat completions and records them in the contract signals.
type fakeModelServer struct {
	http.Handler

	requestDuration    prometheus.Histogram
	timeToFirstToken   prometheus.Histogram
	timePerOutputToken prometheus.Histogram
	requestRunning     prometheus.Gauge
}

func newFakeModelServer() *fakeModelServer {
	registry := prometheus.NewRegistry()
	histogram := func(signalName string) prometheus.Histogram {
		signal := contract.Signals[signalName]
		h := prometheus.NewHistogram(prometheus.HistogramOpts{Name: signal.PrometheusName, Help: signal.Description})
		registry.MustRegister(h)
		return h
	}
	gauge := func(signalName string) prometheus.Gauge {
		signal := contract.Signals[signalName]
		g := prometheus.NewGauge(prometheus.GaugeOpts{Name: signal.PrometheusName, Help: signal.Description})
		registry.MustRegister(g)
		return g
	}

	server := &fakeModelServer{
		requestDuration:    histogram(tests.RequestDurationSignal),
		timeToFirstToken:   histogram(tests.TimeToFirstTokenSignal),
		timePerOutputToken: histogram(tests.TimePerOutputTokenSignal),
		requestRunning:     gauge(tests.RequestRunningSignal),
	}
	// The fake has unlimited capacity, so it never queues a request and uses a constant share of its cache.
	gauge(tests.RequestQueuedSignal).Set(0)
	gauge(tests.KVCacheUtilizationSignal).Set(0.5)

	mux := http.NewServeMux()
	mux.Handle(defaultMetricsPath, promhttp.HandlerFor(registry, promhttp.HandlerOpts{}))
	mux.HandleFunc("/v1/chat/completions", server.complete)
	server.Handler = mux
	return server
}

// complete generates max_tokens tokens, one per tokenInterval, streaming them when the request asks for it.
func (s *fakeModelServer) complete(w http.ResponseWriter, r *http.Request) {
	var request struct {
		MaxTokens int  `json:"max_tokens"`
		Stream    bool `json:"stream"`
	}
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	start := time.Now()
	s.requestRunning.Inc()
	defer s.requestRunning.Dec()

	var firstToken time.Time
	for token := range request.MaxTokens {
		select {
		case <-r.Context().Done():
			return
		case <-time.After(tokenInterval):
		}
		if token == 0 {
			firstToken = time.Now()
			s.timeToFirstToken.Observe(firstToken.Sub(start).Seconds())
		}
		if request.Stream {
			_, _ = fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"token\"}}]}\n\n")
			w.(http.Flusher).Flush()
		}
	}
	if request.Stream {
		_, _ = fmt.Fprint(w, "data: [DONE]\n\n")
	} else {
		_, _ = fmt.Fprint(w, `{"choices":[{"message":{"role":"assistant","content":"tokens"}}]}`)
	}

	s.requestDuration.Observe(time.Since(start).Seconds())
	if request.MaxTokens > 1 {
		s.timePerOutputToken.Observe(time.Since(firstToken).Seconds() / float64(request.MaxTokens-1))
	}
}
