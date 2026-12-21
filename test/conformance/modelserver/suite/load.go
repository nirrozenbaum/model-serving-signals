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
	"context"
	"sync"
	"testing"
	"time"
)

const (
	// heldCompletionTokens is the size of the completions that keep a request in flight.
	heldCompletionTokens = 512
	// retryInterval spaces out the requests of a held slot after one of them failed.
	retryInterval = 100 * time.Millisecond
)

// HoldRequests keeps n completion requests in flight until the returned stop function is called. Each of the n
// slots sends one streaming request after the other, so the Pod never serves more than n of them at once.
// Stopping cancels the requests in flight and waits for them to return.
func (suite *ConformanceTestSuite) HoldRequests(t *testing.T, n int) (stop func()) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	var slots sync.WaitGroup
	for range n {
		slots.Go(func() {
			for ctx.Err() == nil {
				if _, err := suite.InferenceClient.Stream(ctx, heldCompletionTokens); err != nil && ctx.Err() == nil {
					t.Errorf("held inference request failed: %v", err)
					time.Sleep(retryInterval)
				}
			}
		})
	}
	stop = sync.OnceFunc(func() {
		cancel()
		slots.Wait()
	})
	t.Cleanup(stop)
	return stop
}
