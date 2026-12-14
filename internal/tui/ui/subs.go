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
)

// subs owns the cancel functions of the streams the model has started. It lives
// outside the model value and is only used from tea.Cmds, never from Update.
type subs struct {
	root    context.Context
	mu      sync.Mutex
	cancels map[string]context.CancelFunc
}

func newSubs(root context.Context) *subs {
	return &subs{root: root, cancels: map[string]context.CancelFunc{}}
}

// start cancels the stream registered under key, if any, and returns the context of its replacement.
func (s *subs) start(key string) context.Context {
	s.mu.Lock()
	defer s.mu.Unlock()
	if cancel := s.cancels[key]; cancel != nil {
		cancel()
	}
	ctx, cancel := context.WithCancel(s.root)
	s.cancels[key] = cancel
	return ctx
}

// stop cancels the stream registered under key.
func (s *subs) stop(key string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if cancel := s.cancels[key]; cancel != nil {
		cancel()
		delete(s.cancels, key)
	}
}

// stopAll cancels every stream.
func (s *subs) stopAll() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, cancel := range s.cancels {
		cancel()
		delete(s.cancels, k)
	}
}
