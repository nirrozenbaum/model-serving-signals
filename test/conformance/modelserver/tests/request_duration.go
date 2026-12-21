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
	"time"

	"github.com/stretchr/testify/require"

	"sigs.k8s.io/model-serving-signals/test/conformance/modelserver/suite"
)

func init() {
	ConformanceTests = append(ConformanceTests, RequestDuration)
}

var RequestDuration = suite.ConformanceTest{
	ShortName:   "RequestDuration",
	Description: "gen_ai.server.request.duration records the duration, in seconds, of every request the Pod serves",
	Test: func(t *testing.T, s *suite.ConformanceTestSuite) {
		start := time.Now()
		increase := observeRequests(t, s, RequestDurationSignal, func() error {
			return s.InferenceClient.Complete(t.Context(), completionTokens)
		})
		elapsed := time.Since(start)

		require.Positive(t, increase.Sum, "the recorded durations must be positive")
		// The requests ran one after the other, so the server cannot have spent more time on them than passed
		// for the client. This also catches durations recorded in another unit than seconds.
		require.LessOrEqual(t, increase.Sum, elapsed.Seconds(),
			"the recorded durations must not exceed the %s the requests took for the client", elapsed)
	},
}
