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
	"testing"

	"sigs.k8s.io/model-serving-signals/test/conformance/modelserver/suite"
)

func init() {
	ConformanceTests = append(ConformanceTests, RequestRunning)
}

var RequestRunning = suite.ConformanceTest{
	ShortName:   "RequestRunning",
	Description: "gen_ai.server.request.running reports the number of requests the Pod is executing",
	Test: func(t *testing.T, s *suite.ConformanceTestSuite) {
		const inFlight = 4

		requireNoRequests(t, s, RequestRunningSignal)

		stop := s.HoldRequests(t, inFlight)
		suite.Eventually(t, func() (bool, string) {
			running := requests(t, s.Scrape(t), RequestRunningSignal)
			return running >= 1,
				fmt.Sprintf("%s reports %g requests while %d are in flight", RequestRunningSignal, running, inFlight)
		})
		requireAtMost(t, s, inFlight, RequestRunningSignal)
		stop()

		requireNoRequests(t, s, RequestRunningSignal)
	},
}
