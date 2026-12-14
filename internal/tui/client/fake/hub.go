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

package fake

import (
	"context"
	"errors"
	"path"
	"slices"
	"strings"
	"sync"

	"github.com/docker/compose/v5/internal/tui/client"
)

// Hub is a scriptable client.Hub.
type Hub struct {
	mu       sync.Mutex
	Projects []client.ProjectInfo
	ListErr  error
	Dirs     map[string]client.Listing // by absolute path
	Here     *client.Target            // what Discover finds in the working directory
	Dir      string                    // the working directory
	HomeDir  string
	RootDirs []string
	OpenFn   func(t client.Target) (client.Client, error)
	opened   []client.Target
}

var _ client.Hub = (*Hub)(nil)

// List implements client.Hub.
func (h *Hub) List(context.Context) ([]client.ProjectInfo, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Clone(h.Projects), h.ListErr
}

// Open implements client.Hub.
func (h *Hub) Open(_ context.Context, t client.Target) (client.Client, error) {
	h.mu.Lock()
	h.opened = append(h.opened, t)
	fn := h.OpenFn
	h.mu.Unlock()
	if fn == nil {
		return nil, errors.New("fake hub: nothing to open")
	}
	return fn(t)
}

// Opened returns the targets opened so far.
func (h *Hub) Opened() []client.Target {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Clone(h.opened)
}

// Browse implements client.Hub.
func (h *Hub) Browse(_ context.Context, dir string) (client.Listing, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	l, ok := h.Dirs[dir]
	if !ok { // a file of a known directory: its directory, cursor on it
		parent, base := path.Split(strings.TrimSuffix(dir, "/"))
		if pl, found := h.Dirs[strings.TrimSuffix(parent, "/")]; found {
			for _, e := range pl.Entries {
				if e.Name == base && !e.IsDir {
					pl.Focus = base
					return pl, nil
				}
			}
		}
	}
	if !ok {
		return client.Listing{Dir: dir}, errors.New("no such directory: " + dir)
	}
	return l, nil
}

// Discover implements client.Hub.
func (h *Hub) Discover(_ context.Context, dir string) (client.Target, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.Here != nil && dir == h.Dir {
		return *h.Here, true
	}
	return client.Target{}, false
}

// Cwd implements client.Hub.
func (h *Hub) Cwd() string { return h.Dir }

// Home implements client.Hub.
func (h *Hub) Home() string { return h.HomeDir }

// Roots implements client.Hub.
func (h *Hub) Roots() []string { return h.RootDirs }
