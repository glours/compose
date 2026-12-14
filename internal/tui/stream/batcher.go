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

// Package stream turns fast channels into rate-limited batches, so that a burst
// of engine events or log lines costs one render instead of thousands.
package stream

import (
	"context"
	"time"
)

// Batch is what a Batcher emits.
type Batch[T any] struct {
	Items []T
	// Dropped counts the oldest items discarded because the consumer was
	// slower than the producer and the batch hit its maximum size.
	Dropped int
}

// Batcher collects the values of in and emits them at most once per interval,
// in batches of at most maxItems; beyond that the oldest are dropped and
// counted. Producers are never blocked by a slow consumer. The output is closed
// once in is closed and drained, or ctx is done.
func Batcher[T any](ctx context.Context, in <-chan T, interval time.Duration, maxItems int) <-chan Batch[T] {
	out := make(chan Batch[T])
	go func() {
		defer close(out)
		tick := time.NewTicker(interval)
		defer tick.Stop()

		var (
			pending []T
			dropped int
			due     bool
			src     = in
		)
		for {
			var outc chan Batch[T]
			if (due || src == nil) && len(pending) > 0 {
				outc = out
			}
			if src == nil && len(pending) == 0 {
				return
			}
			select {
			case <-ctx.Done():
				return
			case v, ok := <-src:
				if !ok {
					src = nil
					continue
				}
				if len(pending) >= maxItems {
					copy(pending, pending[1:])
					pending = pending[:len(pending)-1]
					dropped++
				}
				pending = append(pending, v)
			case <-tick.C:
				due = true
			case outc <- Batch[T]{Items: pending, Dropped: dropped}:
				pending, dropped, due = nil, 0, false
			}
		}
	}()
	return out
}
