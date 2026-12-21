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
	"testing"

	dto "github.com/prometheus/client_model/go"

	"sigs.k8s.io/model-serving-signals/test/conformance/modelserver/suite"
)

func init() {
	ConformanceTests = append(ConformanceTests, KVCacheUtilization)
}

var KVCacheUtilization = suite.ConformanceTest{
	ShortName:   "KVCacheUtilization",
	Description: "gen_ai.server.kv_cache.utilization reports the fraction of the KV cache in use, from 0 to 1",
	Test: func(t *testing.T, s *suite.ConformanceTestSuite) {
		const inFlight = 4

		// A fraction, not a percentage: every series stays within 0 and 1, idle and under load.
		requireFraction := func(families map[string]*dto.MetricFamily) {
			for _, utilization := range suite.Gauge(t, families, KVCacheUtilizationSignal) {
				if !(utilization >= 0 && utilization <= 1) {
					t.Fatalf("%s reports %g, which is not within 0 and 1", KVCacheUtilizationSignal, utilization)
				}
			}
		}

		s.Sample(t, requireFraction)

		stop := s.HoldRequests(t, inFlight)
		s.Sample(t, requireFraction)
		stop()
	},
}
