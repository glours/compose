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
)

// supervisor owns every goroutine the TUI starts, so that exiting waits for
// them. Goroutines are only started from tea.Cmds, never from Update.
type supervisor struct {
	ctx     context.Context
	cancel  context.CancelFunc
	parent  *supervisor // a session's supervisor is also waited for by the root
	mu      sync.Mutex
	stopped bool
	wg      sync.WaitGroup
}

func newSupervisor(parent context.Context) *supervisor {
	ctx, cancel := context.WithCancel(parent)
	return &supervisor{ctx: ctx, cancel: cancel}
}

// child returns the supervisor of a project session: stopping it ends the
// session's goroutines, and stopping the root waits for them too.
func (s *supervisor) child() *supervisor {
	c := newSupervisor(s.ctx)
	c.parent = s
	return c
}

// Go runs f in a tracked goroutine.
func (s *supervisor) Go(f func(ctx context.Context)) {
	s.mu.Lock()
	if s.stopped { // a Cmd that outlived Run: nothing may start any more
		s.mu.Unlock()
		return
	}
	s.wg.Add(1)
	s.mu.Unlock()
	if s.parent != nil && !s.parent.enter() {
		s.wg.Done()
		return
	}
	go func() {
		defer s.wg.Done()
		if s.parent != nil {
			defer s.parent.wg.Done()
		}
		f(s.ctx)
	}()
}

// Stop cancels everything and waits up to timeout for the goroutines to end.
func (s *supervisor) Stop(timeout time.Duration) {
	s.mu.Lock()
	s.stopped = true
	s.mu.Unlock()
	s.cancel()
	done := make(chan struct{})
	go func() {
		s.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(timeout):
	}
}

// enter registers one goroutine of a child with this supervisor.
func (s *supervisor) enter() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stopped {
		return false
	}
	s.wg.Add(1)
	return true
}
