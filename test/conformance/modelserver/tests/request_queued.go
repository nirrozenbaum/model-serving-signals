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

	"sigs.k8s.io/model-serving-signals/test/conformance/modelserver/suite"
)

func init() {
	ConformanceTests = append(ConformanceTests, RequestQueued)
}

var RequestQueued = suite.ConformanceTest{
	ShortName:   "RequestQueued",
	Description: "gen_ai.server.request.queued reports the number of requests the Pod admitted but did not schedule yet",
	Test: func(t *testing.T, s *suite.ConformanceTestSuite) {
		// Whether requests queue depends on the capacity of the Pod, so the test cannot require a queue to
		// build up. It requires what holds at any capacity.
		const inFlight = 8

		requireNoRequests(t, s, RequestQueuedSignal)

		stop := s.HoldRequests(t, inFlight)
		requireAtMost(t, s, inFlight, RequestQueuedSignal)
		stop()

		requireNoRequests(t, s, RequestQueuedSignal)
	},
}
