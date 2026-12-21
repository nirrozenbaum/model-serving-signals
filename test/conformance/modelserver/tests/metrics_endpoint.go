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

	"github.com/stretchr/testify/require"

	"sigs.k8s.io/model-serving-signals/test/conformance/modelserver/suite"
)

func init() {
	ConformanceTests = append(ConformanceTests, MetricsEndpoint)
}

var MetricsEndpoint = suite.ConformanceTest{
	ShortName:   "MetricsEndpoint",
	Description: "The Pod serves a metrics endpoint that answers with a valid Prometheus text exposition",
	Test: func(t *testing.T, s *suite.ConformanceTestSuite) {
		families := s.Scrape(t)
		require.NotEmpty(t, families, "the metrics endpoint must expose at least one metric")
	},
}
