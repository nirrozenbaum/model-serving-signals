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

// Package suite defines the conformance test suite of the model-server contract.
//
// The unit under test is a model-server Pod. The suite only knows the Pod's endpoints, so a Pod made of an
// engine plus the metrics exporter and an engine that emits the contract natively are tested the same way.
//
// The tests count the requests they send, so the Pod must serve no other traffic while the suite runs.
package suite

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"sigs.k8s.io/model-serving-signals/pkg/translator"
	"sigs.k8s.io/model-serving-signals/test/common/inference"
)

const (
	// setupTimeout bounds how long the Pod may take to serve its first inference request.
	setupTimeout = 5 * time.Minute
	// setupRequestTimeout bounds one attempt at that request.
	setupRequestTimeout = 30 * time.Second
)

// ConformanceTest is used to define each individual conformance test.
type ConformanceTest struct {
	ShortName   string
	Description string
	Test        func(*testing.T, *ConformanceTestSuite)
}

// Options can be used to initialize a ConformanceTestSuite.
type Options struct {
	// MetricsScraper scrapes the contract metrics endpoint of the Pod under test.
	MetricsScraper translator.Scraper
	// InferenceClient sends inference requests to the Pod under test.
	InferenceClient *inference.Client
	// RunTest is the name of a single test to run, instead of the whole suite.
	RunTest string
	// SkipTests are the names of the tests to skip.
	SkipTests []string
	// Implementation describes the model server under test, for the conformance report.
	Implementation Implementation
	// ReportOutputPath is the file where to write the conformance report. No report is written when empty.
	ReportOutputPath string
}

// ConformanceTestSuite defines the test suite used to run the model-server conformance tests.
type ConformanceTestSuite struct {
	MetricsScraper  translator.Scraper
	InferenceClient *inference.Client
	RunTest         string
	SkipTests       []string
	Implementation  Implementation

	// passed, skipped and failed hold the names of the tests of the last run, by outcome.
	passed, skipped, failed []string
}

// NewConformanceTestSuite is a helper to use for creating a new ConformanceTestSuite.
func NewConformanceTestSuite(options Options) (*ConformanceTestSuite, error) {
	if options.MetricsScraper == nil {
		return nil, errors.New("a scraper of the metrics endpoint of the Pod under test is required")
	}
	if options.InferenceClient == nil {
		return nil, errors.New("an inference client of the Pod under test is required")
	}
	return &ConformanceTestSuite{
		MetricsScraper:  options.MetricsScraper,
		InferenceClient: options.InferenceClient,
		RunTest:         options.RunTest,
		SkipTests:       options.SkipTests,
		Implementation:  options.Implementation,
	}, nil
}

// Setup waits until the Pod under test serves inference requests. A Pod can be ready before it has loaded or
// discovered its model.
func (suite *ConformanceTestSuite) Setup(t *testing.T) {
	t.Helper()
	eventually(t, setupTimeout, func() (bool, string) {
		ctx, cancel := context.WithTimeout(t.Context(), setupRequestTimeout)
		defer cancel()
		if err := suite.InferenceClient.Complete(ctx, 1); err != nil {
			return false, "the Pod does not serve inference requests: " + err.Error()
		}
		return true, ""
	})
}

// Run runs the provided set of conformance tests, one at a time, and records their outcome for the report.
func (suite *ConformanceTestSuite) Run(t *testing.T, tests []ConformanceTest) {
	suite.passed, suite.skipped, suite.failed = nil, nil, nil
	for _, test := range tests {
		skipped := false
		passed := t.Run(test.ShortName, func(t *testing.T) {
			// Deferred, because skipping a test exits its goroutine.
			defer func() { skipped = t.Skipped() }()
			test.Run(t, suite)
		})
		switch {
		case skipped:
			suite.skipped = append(suite.skipped, test.ShortName)
		case passed:
			suite.passed = append(suite.passed, test.ShortName)
		default:
			suite.failed = append(suite.failed, test.ShortName)
		}
	}
}

// Run runs an individual test, unless the suite options exclude it.
func (test *ConformanceTest) Run(t *testing.T, suite *ConformanceTestSuite) {
	if slices.Contains(suite.SkipTests, test.ShortName) || suite.RunTest != "" && suite.RunTest != test.ShortName {
		t.Skipf("Skipping %s: test explicitly skipped", test.ShortName)
	}
	test.Test(t, suite)
}
