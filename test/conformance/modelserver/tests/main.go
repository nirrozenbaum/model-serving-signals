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

// Package tests holds the conformance tests of the model-server contract, one per contract signal.
// Each test registers itself in ConformanceTests from an init function.
package tests

import "sigs.k8s.io/model-serving-signals/test/conformance/modelserver/suite"

// ConformanceTests holds every conformance test.
var ConformanceTests []suite.ConformanceTest

// The contract signals under test, by their name in pkg/contract.
const (
	RequestDurationSignal    = "gen_ai.server.request.duration"
	TimeToFirstTokenSignal   = "gen_ai.server.time_to_first_token"
	TimePerOutputTokenSignal = "gen_ai.server.time_per_output_token"
	RequestQueuedSignal      = "gen_ai.server.request.queued"
	RequestRunningSignal     = "gen_ai.server.request.running"
	KVCacheUtilizationSignal = "gen_ai.server.kv_cache.utilization"
)

const (
	// requestCount is the number of requests a test sends to count the observations they cause.
	requestCount = 5
	// completionTokens is the size of the completions of those requests. It is more than one token, so that
	// every request has a time per output token.
	completionTokens = 16
)
