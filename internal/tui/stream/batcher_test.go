/*
   Copyright 2026 Docker Compose CLI authors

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

package stream

import (
	"context"
	"testing"
	"time"

	"go.uber.org/goleak"
	"gotest.tools/v3/assert"
)

func TestMain(m *testing.M) { goleak.VerifyTestMain(m) }

func TestBatcherCoalescesBurst(t *testing.T) {
	in := make(chan int)
	out := Batcher(t.Context(), in, 20*time.Millisecond, 100)
	go func() {
		for i := range 50 {
			in <- i
		}
		close(in)
	}()
	total, batches := 0, 0
	for b := range out {
		total += len(b.Items)
		batches++
	}
	assert.Equal(t, total, 50)
	assert.Assert(t, batches < 50, "expected coalescing, got %d batches", batches)
}

func TestBatcherDropsOldest(t *testing.T) {
	in := make(chan int)
	out := Batcher(t.Context(), in, time.Hour, 3)
	for i := range 10 {
		in <- i
	}
	close(in)
	b := <-out
	assert.DeepEqual(t, b.Items, []int{7, 8, 9})
	assert.Equal(t, b.Dropped, 7)
	_, ok := <-out
	assert.Assert(t, !ok)
}

func TestBatcherStopsOnContext(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	in := make(chan int)
	out := Batcher(ctx, in, time.Hour, 3)
	cancel()
	_, ok := <-out
	assert.Assert(t, !ok)
}
