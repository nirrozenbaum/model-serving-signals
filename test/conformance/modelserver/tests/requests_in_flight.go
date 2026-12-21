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
	ConformanceTests = append(ConformanceTests, RequestsInFlight)
}

var RequestsInFlight = suite.ConformanceTest{
	ShortName:   "RequestsInFlight",
	Description: "gen_ai.server.request.queued and gen_ai.server.request.running never count the same request twice",
	Test: func(t *testing.T, s *suite.ConformanceTestSuite) {
		const inFlight = 8

		// A request is either queued or running, so both signals of one scrape together cannot report more
		// requests than are in flight.
		stop := s.HoldRequests(t, inFlight)
		requireAtMost(t, s, inFlight, RequestQueuedSignal, RequestRunningSignal)
		stop()
	},
}
