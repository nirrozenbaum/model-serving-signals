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

package suite

import (
	"context"
	"math"
	"testing"
	"time"

	dto "github.com/prometheus/client_model/go"

	"sigs.k8s.io/model-serving-signals/pkg/contract"
)

const (
	scrapeTimeout = 5 * time.Second
	// eventuallyTimeout bounds how long a signal may take to reflect what the Pod just did.
	eventuallyTimeout = 30 * time.Second
	pollInterval      = 250 * time.Millisecond
	// sampleCount is the number of scrapes of one Sample call.
	sampleCount = 10
)

// Scrape scrapes the metrics endpoint of the Pod under test, failing the test when it does not answer with a
// valid Prometheus text exposition.
func (suite *ConformanceTestSuite) Scrape(t *testing.T) map[string]*dto.MetricFamily {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), scrapeTimeout)
	defer cancel()
	families, err := suite.MetricsScraper.Scrape(ctx)
	if err != nil {
		t.Fatalf("the metrics endpoint must answer with a valid Prometheus text exposition: %v", err)
	}
	return families
}

// Sample scrapes the metrics endpoint several times in a row, passing every scrape to check.
func (suite *ConformanceTestSuite) Sample(t *testing.T, check func(families map[string]*dto.MetricFamily)) {
	t.Helper()
	for range sampleCount {
		check(suite.Scrape(t))
		time.Sleep(pollInterval)
	}
}

// Eventually polls condition until it reports true. On timeout it fails the test with the last message
// condition returned.
func Eventually(t *testing.T, condition func() (ok bool, message string)) {
	t.Helper()
	eventually(t, eventuallyTimeout, condition)
}

func eventually(t *testing.T, timeout time.Duration, condition func() (ok bool, message string)) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		ok, message := condition()
		if ok {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out after %s: %s", timeout, message)
		}
		time.Sleep(pollInterval)
	}
}

// HistogramTotal is the total of a histogram signal across its series.
type HistogramTotal struct {
	// Count is the number of observations.
	Count uint64
	// Sum is the sum of the observed values.
	Sum float64
}

// Histogram returns the total of a histogram contract signal across its series. Engines may split a signal
// into several series, for example by model. A signal that is not exposed counts as having no observations,
// since a histogram may only appear once it has some.
//
// It fails the test when the signal is exposed with another type or with inconsistent buckets.
func Histogram(t *testing.T, families map[string]*dto.MetricFamily, signalName string) HistogramTotal {
	t.Helper()
	signal := mustSignal(t, signalName)
	family, ok := families[signal.PrometheusName]
	if !ok {
		return HistogramTotal{}
	}
	if family.GetType() != dto.MetricType_HISTOGRAM {
		t.Fatalf("%s must be a histogram, got %s", signal.PrometheusName, family.GetType())
	}

	var total HistogramTotal
	for _, metric := range family.GetMetric() {
		histogram := metric.GetHistogram()
		mustHaveConsistentBuckets(t, signal, histogram)
		total.Count += histogram.GetSampleCount()
		total.Sum += histogram.GetSampleSum()
	}
	return total
}

// mustHaveConsistentBuckets fails the test unless the buckets are cumulative, sorted by upper bound, and end
// with a +Inf bucket that holds every observation.
func mustHaveConsistentBuckets(t *testing.T, signal *contract.Signal, histogram *dto.Histogram) {
	t.Helper()
	buckets := histogram.GetBucket()
	if len(buckets) == 0 {
		t.Fatalf("%s must expose its buckets", signal.PrometheusName)
	}
	for i := 1; i < len(buckets); i++ {
		if buckets[i].GetUpperBound() <= buckets[i-1].GetUpperBound() {
			t.Fatalf("%s buckets must be sorted by upper bound: le=%g follows le=%g",
				signal.PrometheusName, buckets[i].GetUpperBound(), buckets[i-1].GetUpperBound())
		}
		if buckets[i].GetCumulativeCount() < buckets[i-1].GetCumulativeCount() {
			t.Fatalf("%s buckets must be cumulative: le=%g holds %d observations, fewer than le=%g with %d",
				signal.PrometheusName, buckets[i].GetUpperBound(), buckets[i].GetCumulativeCount(),
				buckets[i-1].GetUpperBound(), buckets[i-1].GetCumulativeCount())
		}
	}
	last := buckets[len(buckets)-1]
	if !math.IsInf(last.GetUpperBound(), +1) {
		t.Fatalf("%s must end with a +Inf bucket, got le=%g", signal.PrometheusName, last.GetUpperBound())
	}
	if last.GetCumulativeCount() != histogram.GetSampleCount() {
		t.Fatalf("%s +Inf bucket must hold every observation: it holds %d of %d",
			signal.PrometheusName, last.GetCumulativeCount(), histogram.GetSampleCount())
	}
}

// Gauge returns the value of every series of a gauge contract signal. Engines may split a signal into several
// series, for example by model.
//
// It fails the test when the signal is not exposed, or is exposed with another type: unlike a histogram, a
// gauge has a value at all times.
func Gauge(t *testing.T, families map[string]*dto.MetricFamily, signalName string) []float64 {
	t.Helper()
	signal := mustSignal(t, signalName)
	family, ok := families[signal.PrometheusName]
	if !ok || len(family.GetMetric()) == 0 {
		t.Fatalf("the metrics endpoint must expose %s", signal.PrometheusName)
	}
	if family.GetType() != dto.MetricType_GAUGE {
		t.Fatalf("%s must be a gauge, got %s", signal.PrometheusName, family.GetType())
	}

	values := make([]float64, 0, len(family.GetMetric()))
	for _, metric := range family.GetMetric() {
		values = append(values, metric.GetGauge().GetValue())
	}
	return values
}

// mustSignal returns the contract signal of the given name.
func mustSignal(t *testing.T, signalName string) *contract.Signal {
	t.Helper()
	signal, ok := contract.Signals[signalName]
	if !ok {
		t.Fatalf("%q is not a contract signal", signalName)
	}
	return signal
}
