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

package tests

import (
	"fmt"
	"strings"
	"testing"

	dto "github.com/prometheus/client_model/go"

	"sigs.k8s.io/model-serving-signals/test/conformance/modelserver/suite"
)

// requests returns the number of requests a request gauge signal reports, across its series.
func requests(t *testing.T, families map[string]*dto.MetricFamily, signalName string) float64 {
	t.Helper()
	var total float64
	for _, value := range suite.Gauge(t, families, signalName) {
		total += value
	}
	return total
}

// requireNoRequests waits until a request gauge signal reports no request, as it must while the Pod is idle.
func requireNoRequests(t *testing.T, s *suite.ConformanceTestSuite, signalName string) {
	t.Helper()
	suite.Eventually(t, func() (bool, string) {
		count := requests(t, s.Scrape(t), signalName)
		return count == 0, fmt.Sprintf("%s reports %g requests while the Pod serves none", signalName, count)
	})
}

// requireAtMost samples request gauge signals, which together must never report a negative number of requests,
// nor more than the number of requests in flight.
func requireAtMost(t *testing.T, s *suite.ConformanceTestSuite, inFlight int, signalNames ...string) {
	t.Helper()
	s.Sample(t, func(families map[string]*dto.MetricFamily) {
		var count float64
		for _, signalName := range signalNames {
			count += requests(t, families, signalName)
		}
		if count < 0 || count > float64(inFlight) {
			t.Fatalf("%s report %g requests while %d are in flight", strings.Join(signalNames, " and "), count, inFlight)
		}
	})
}
