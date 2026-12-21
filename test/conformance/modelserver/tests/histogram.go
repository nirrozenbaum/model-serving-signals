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

	"github.com/stretchr/testify/require"

	"sigs.k8s.io/model-serving-signals/test/conformance/modelserver/suite"
)

// observeRequests sends requestCount requests, one after the other, and returns how much the histogram signal
// grew. It fails the test unless the signal recorded exactly one observation per request.
func observeRequests(t *testing.T, s *suite.ConformanceTestSuite, signalName string, send func() error) suite.HistogramTotal {
	t.Helper()
	before := suite.Histogram(t, s.Scrape(t), signalName)
	for range requestCount {
		require.NoError(t, send(), "inference request failed")
	}

	// The engine may record a request shortly after it answered it.
	var after suite.HistogramTotal
	suite.Eventually(t, func() (bool, string) {
		after = suite.Histogram(t, s.Scrape(t), signalName)
		return after.Count >= before.Count+requestCount,
			fmt.Sprintf("%s recorded %d observations for %d requests", signalName, after.Count-before.Count, requestCount)
	})
	require.Equal(t, before.Count+requestCount, after.Count,
		"%s must record exactly one observation per request", signalName)

	return suite.HistogramTotal{Count: after.Count - before.Count, Sum: after.Sum - before.Sum}
}
