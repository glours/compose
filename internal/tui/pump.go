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

package tui

import (
	"context"
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"
)

// pump moves items from a producer goroutine to the Bubble Tea loop. push
// never blocks: when the buffer is full the oldest item is dropped and
// counted. next waits for items, sleeps for a short coalescing window, then
// returns everything buffered as one message, so a burst of N events costs
// one Update and one render, not N.
type pump[T any] struct {
	mu      sync.Mutex
	buf     []T
	max     int
	dropped int
	cancel  context.CancelFunc
	err     error
	notify  chan struct{}
	done    chan struct{}
	closed  bool
}

func newPump[T any](maxItems int) *pump[T] {
	return &pump[T]{max: maxItems, notify: make(chan struct{}, 1), done: make(chan struct{})}
}

func (p *pump[T]) push(v T) {
	p.mu.Lock()
	if len(p.buf) >= p.max {
		copy(p.buf, p.buf[1:])
		p.buf = p.buf[:len(p.buf)-1]
		p.dropped++
	}
	p.buf = append(p.buf, v)
	p.mu.Unlock()
	select {
	case p.notify <- struct{}{}:
	default:
	}
}

// finish marks the producer as done, with its final error.
func (p *pump[T]) finish(err error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return
	}
	p.closed = true
	p.err = err
	close(p.done)
}

func (p *pump[T]) drain() ([]T, int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	b, d := p.buf, p.dropped
	p.buf, p.dropped = nil, 0
	return b, d
}

// stop cancels the producer, if it has a context of its own, and ends the pump.
func (p *pump[T]) stop() {
	if p.cancel != nil {
		p.cancel()
	}
	p.finish(nil)
}

func (p *pump[T]) result() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.err
}

// next returns a Cmd that delivers the next batch through batch, or, once
// the producer finished and the buffer is empty, the message built by end.
// It returns nil when ctx is cancelled.
func (p *pump[T]) next(ctx context.Context, interval time.Duration, batch func([]T, int) tea.Msg, end func(error) tea.Msg) tea.Cmd {
	return func() tea.Msg {
		select {
		case <-p.notify:
		case <-p.done:
		case <-ctx.Done():
			return nil
		}
		select {
		case <-time.After(interval):
		case <-ctx.Done():
			return nil
		}
		items, dropped := p.drain()
		if len(items) > 0 || dropped > 0 {
			return batch(items, dropped)
		}
		select {
		case <-p.done:
			// the producer may have pushed its last items after the drain above
			if items, dropped := p.drain(); len(items) > 0 || dropped > 0 {
				return batch(items, dropped)
			}
			return end(p.result())
		default:
			// woken by a stale notification: wait again
			return p.next(ctx, interval, batch, end)()
		}
	}
}
