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
	ConformanceTests = append(ConformanceTests, TimeToFirstToken)
}

var TimeToFirstToken = suite.ConformanceTest{
	ShortName:   "TimeToFirstToken",
	Description: "gen_ai.server.time_to_first_token records the time, in seconds, to generate the first token of every successful response",
	Test: func(t *testing.T, s *suite.ConformanceTestSuite) {
		// The requests stream their response, so the client sees when the first token arrives.
		var firstTokens time.Duration
		increase := observeRequests(t, s, TimeToFirstTokenSignal, func() error {
			firstToken, err := s.InferenceClient.Stream(t.Context(), completionTokens)
			firstTokens += firstToken
			return err
		})

		require.Positive(t, increase.Sum, "the recorded times to first token must be positive")
		// The server generates a token before the client receives it. This also catches times recorded in
		// another unit than seconds.
		require.LessOrEqual(t, increase.Sum, firstTokens.Seconds(),
			"the recorded times to first token must not exceed the %s the first tokens took to reach the client", firstTokens)
	},
}
