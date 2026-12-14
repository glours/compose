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
	"strings"
	"testing"

	"gotest.tools/v3/assert"
	"gotest.tools/v3/golden"

	cc "github.com/docker/compose/v5/internal/tui/composeclient"
	"github.com/docker/compose/v5/internal/tui/composeclient/fake"
)

var sizes = []struct {
	name string
	w, h int
}{{"80x24", 80, 24}, {"200x50", 200, 50}, {"79x24", 79, 24}}

func homeOpts(o *Options) { o.Home, o.StartDir = "/Users/glours", "/Users/glours/src/empty" }

func TestProjectsLongPathsGoldens(t *testing.T) {
	for _, sz := range sizes {
		t.Run(sz.name, func(t *testing.T) {
			f := fake.New()
			f.SetLongPaths()
			f.SetProjectErr(cc.ErrNoProject)
			h := newHarness(t, f, homeOpts)
			h.listLoaded()
			h.resize(sz.w, sz.h)
			golden.Assert(t, h.screen(), "projects-longpaths-"+sz.name+".golden")
		})
	}
}

func TestProjectsLongPathsAreShortenedNotCrammed(t *testing.T) {
	f := fake.New()
	f.SetLongPaths()
	f.SetProjectErr(cc.ErrNoProject)
	h := newHarness(t, f, homeOpts)
	h.listLoaded()
	h.resize(100, 40)
	screen := h.screen()
	assert.Assert(t, strings.Contains(screen, "~/sources/avatars"), screen)
	assert.Assert(t, strings.Contains(screen, "compose.yaml, compose.override.yaml"), screen)
	assert.Assert(t, !strings.Contains(screen, "/Users/glours"), "home is shortened:\n%s", screen)
	assert.Assert(t, strings.Contains(screen, "…"), "the deep path is ellipsized:\n%s", screen)
	for _, l := range strings.Split(screen, "\n") {
		assert.Assert(t, !strings.Contains(l, "yaml,/"), "files are not glued with a bare comma: %q", l)
	}
}

func TestProjectsEmptyState(t *testing.T) {
	for _, sz := range sizes[:2] {
		t.Run(sz.name, func(t *testing.T) {
			f := fake.New()
			f.SetEmpty()
			h := newHarness(t, f, homeOpts)
			h.listLoaded()
			h.resize(sz.w, sz.h)
			screen := h.screen()
			assert.Assert(t, strings.Contains(screen, "No Compose project found."), screen)
			assert.Assert(t, strings.Contains(screen, "~/src/empty"), screen)
			golden.Assert(t, screen, "projects-empty-"+sz.name+".golden")
		})
	}
}

func TestProjectsLoadingIsNotTheEmptyState(t *testing.T) {
	h := newHarness(t, fake.New(), homeOpts)
	screen := h.screen() // nothing has been answered yet
	assert.Assert(t, strings.Contains(screen, "Loading projects…"), screen)
	assert.Assert(t, !strings.Contains(screen, "No Compose project"), screen)
	golden.Assert(t, screen, "projects-loading-80x24.golden")
}

func TestProjectsReadOnlyGolden(t *testing.T) {
	h := newHarness(t, fake.New(), func(o *Options) { homeOpts(o); o.ReadOnly = true })
	h.listLoaded()
	golden.Assert(t, h.screen(), "projects-readonly-80x24.golden")
}

func TestProjectDetailsFollowTheSelection(t *testing.T) {
	f := fake.New()
	f.SetLongPaths()
	f.SetProjectErr(cc.ErrNoProject)
	h := newHarness(t, f, homeOpts)
	h.listLoaded()
	h.resize(200, 50)
	h.press("j", "j")
	screen := h.screen()
	assert.Assert(t, strings.Contains(screen, "split") && strings.Contains(screen, "+1 more"), screen)
	assert.Assert(t, strings.Contains(screen, "~/work/a/compose.yaml"), screen)
}
