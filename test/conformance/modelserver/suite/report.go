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

package suite

import (
	"errors"
	"time"
)

// Result is the overall outcome of a conformance run.
type Result string

const (
	// Success indicates that every test ran and passed: the model server is conformant.
	Success Result = "success"
	// Partial indicates that the tests that ran passed, but some were skipped: the model server is not
	// considered conformant.
	Partial Result = "partial"
	// Failure indicates that at least one test failed.
	Failure Result = "failure"
)

// Report is a report of the results of a conformance run.
type Report struct {
	Implementation `json:"implementation"`

	// Date indicates the date that this report was generated.
	Date string `json:"date"`

	// Result is the overall outcome of the run.
	Result Result `json:"result"`

	// Statistics includes numerical statistics on the result of the run.
	Statistics Statistics `json:"statistics"`

	// SkippedTests indicates which tests were explicitly disabled in the run.
	SkippedTests []string `json:"skippedTests,omitempty"`

	// FailedTests indicates which tests were failing during the run.
	FailedTests []string `json:"failedTests,omitempty"`
}

// Implementation provides metadata information on the model server which ran the conformance tests.
type Implementation struct {
	// Organization refers to the company, group or individual which maintains the model server.
	Organization string `json:"organization"`

	// Project indicates the name of the project or repository of the model server.
	Project string `json:"project"`

	// URL indicates a human-usable URL where more information about the model server can be found.
	URL string `json:"url"`

	// Version indicates the version of the model server that was used for testing.
	Version string `json:"version"`

	// Contact indicates contact information for the maintainers of the model server.
	Contact []string `json:"contact,omitempty"`
}

// Statistics includes numerical summaries of the number of conformance tests that passed, failed or were
// skipped.
type Statistics struct {
	Passed  int `json:"passed"`
	Skipped int `json:"skipped"`
	Failed  int `json:"failed"`
}

// Validate checks that the fields a report needs to identify the model server are set.
func (i Implementation) Validate() error {
	if i.Organization == "" {
		return errors.New("implementation's organization can not be empty")
	}
	if i.Project == "" {
		return errors.New("implementation's project can not be empty")
	}
	if i.URL == "" {
		return errors.New("implementation's url can not be empty")
	}
	if i.Version == "" {
		return errors.New("implementation's version can not be empty")
	}
	return nil
}

// Report emits a Report for the previously completed test run.
func (suite *ConformanceTestSuite) Report() Report {
	result := Success
	switch {
	case len(suite.failed) > 0:
		result = Failure
	case len(suite.skipped) > 0:
		result = Partial
	}
	return Report{
		Implementation: suite.Implementation,
		Date:           time.Now().Format(time.RFC3339),
		Result:         result,
		Statistics: Statistics{
			Passed:  len(suite.passed),
			Skipped: len(suite.skipped),
			Failed:  len(suite.failed),
		},
		SkippedTests: suite.skipped,
		FailedTests:  suite.failed,
	}
}
