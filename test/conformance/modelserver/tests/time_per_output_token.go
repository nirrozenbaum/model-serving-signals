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
	ConformanceTests = append(ConformanceTests, TimePerOutputToken)
}

var TimePerOutputToken = suite.ConformanceTest{
	ShortName:   "TimePerOutputToken",
	Description: "gen_ai.server.time_per_output_token records the average time, in seconds, per output token after the first, of every successful response",
	Test: func(t *testing.T, s *suite.ConformanceTestSuite) {
		start := time.Now()
		increase := observeRequests(t, s, TimePerOutputTokenSignal, func() error {
			_, err := s.InferenceClient.Stream(t.Context(), completionTokens)
			return err
		})
		elapsed := time.Since(start)

		require.Positive(t, increase.Sum, "the recorded times per output token must be positive")
		// The time per token of a request cannot exceed the duration of that request. This also catches times
		// recorded in another unit than seconds.
		require.LessOrEqual(t, increase.Sum, elapsed.Seconds(),
			"the recorded times per output token must not exceed the %s the requests took for the client", elapsed)
	},
}
