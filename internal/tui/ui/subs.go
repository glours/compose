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

package ui

import (
	"context"
	"sync"
	"sync/atomic"
)

// subs owns the cancel functions of the streams the model has started. It lives
// outside the model value and is only used from tea.Cmds, never from Update.
//
// Cmds run in their own goroutines, so a start and the stop that supersedes it
// can execute in either order. Every start and stop therefore carries the
// generation of the model that issued it, and a key never goes back to an older
// generation: a late start of a superseded stream gets an already cancelled
// context.
// entry is a live stream and the generation that started it.
type entry struct {
	gen    int
	cancel context.CancelFunc
}

type subs struct {
	root    context.Context
	mu      sync.Mutex
	cancels map[string]entry
	floor   map[string]int
	seq     atomic.Uint64
}

func newSubs(root context.Context) *subs {
	return &subs{root: root, cancels: map[string]entry{}, floor: map[string]int{}}
}

// next numbers the refreshes in the order their Cmds start.
func (s *subs) next() uint64 { return s.seq.Add(1) }

// start cancels the stream registered under key, if any, and returns the context of its replacement.
func (s *subs) start(key string, gen int) context.Context {
	s.mu.Lock()
	defer s.mu.Unlock()
	ctx, cancel := context.WithCancel(s.root)
	if gen < s.floor[key] {
		cancel()
		return ctx
	}
	s.floor[key] = gen
	if old, ok := s.cancels[key]; ok {
		old.cancel()
	}
	s.cancels[key] = entry{gen: gen, cancel: cancel}
	return ctx
}

// stop cancels the stream registered under key, unless it is newer than gen, and every later start of an older generation.
func (s *subs) stop(key string, gen int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.floor[key] = max(s.floor[key], gen)
	if e, ok := s.cancels[key]; ok && e.gen <= gen { // a newer stream is not ours to stop
		e.cancel()
		delete(s.cancels, key)
	}
}

// stopAll cancels every stream.
func (s *subs) stopAll() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, e := range s.cancels {
		e.cancel()
		delete(s.cancels, k)
	}
}
