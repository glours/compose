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
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"gotest.tools/v3/assert"
)

type batchMsg struct {
	items   []int
	dropped int
}

type endMsg struct{ err error }

func batch(items []int, dropped int) tea.Msg { return batchMsg{items, dropped} }
func end(err error) tea.Msg                  { return endMsg{err} }

func TestPumpCoalesces(t *testing.T) {
	p := newPump[int](100)
	for i := range 10 {
		p.push(i)
	}
	msg := p.next(t.Context(), time.Millisecond, batch, end)()
	assert.DeepEqual(t, msg.(batchMsg).items, []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9})
}

func TestPumpDropOldestCounts(t *testing.T) {
	p := newPump[int](3)
	for i := range 5 {
		p.push(i)
	}
	msg := p.next(t.Context(), time.Millisecond, batch, end)().(batchMsg)
	assert.DeepEqual(t, msg.items, []int{2, 3, 4})
	assert.Equal(t, msg.dropped, 2)
}

func TestPumpEndsAfterDrain(t *testing.T) {
	p := newPump[int](3)
	p.push(1)
	p.finish(context.DeadlineExceeded)
	assert.Equal(t, len(p.next(t.Context(), time.Millisecond, batch, end)().(batchMsg).items), 1)
	msg := p.next(t.Context(), time.Millisecond, batch, end)().(endMsg)
	assert.ErrorIs(t, msg.err, context.DeadlineExceeded)
}

func TestPumpNextStopsOnCancel(t *testing.T) {
	defer verifyNoLeaks(t)
	p := newPump[int](3)
	ctx, cancel := context.WithCancel(t.Context())
	res := make(chan tea.Msg)
	go func() { res <- p.next(ctx, time.Millisecond, batch, end)() }()
	cancel()
	assert.Assert(t, <-res == nil)
}

func TestSupervisorStopWaits(t *testing.T) {
	defer verifyNoLeaks(t)
	s := newSupervisor(t.Context())
	s.Go(func(ctx context.Context) { <-ctx.Done() })
	s.Stop(time.Second)
}

func TestPumpDoesNotLoseItemsPushedBeforeFinish(t *testing.T) {
	p := newPump[int](10)
	p.push(1)
	cmd := p.next(t.Context(), time.Millisecond, batch, end)
	p.finish(nil)
	p.push(2) // too late for the producer contract, but still delivered when done wins the race
	got := cmd().(batchMsg)
	assert.Assert(t, len(got.items) >= 1)
	rest := p.next(t.Context(), time.Millisecond, batch, end)()
	if b, ok := rest.(batchMsg); ok {
		rest = p.next(t.Context(), time.Millisecond, batch, end)()
		assert.Equal(t, len(b.items)+len(got.items), 2)
	}
	_, ended := rest.(endMsg)
	assert.Assert(t, ended)
}

func TestSupervisorRefusesAfterStop(t *testing.T) {
	s := newSupervisor(t.Context())
	s.Stop(time.Second)
	ran := false
	s.Go(func(context.Context) { ran = true })
	s.Stop(time.Second)
	assert.Assert(t, !ran)
}

func TestStopCancelsTheProducer(t *testing.T) {
	defer verifyNoLeaks(t)
	s := newSupervisor(t.Context())
	p := newPump[int](1)
	ctx, cancel := context.WithCancel(s.ctx)
	p.cancel = cancel
	s.Go(func(context.Context) { <-ctx.Done(); p.finish(ctx.Err()) })
	p.stop()
	s.Stop(time.Second)
}
