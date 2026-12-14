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
	"time"

	"gotest.tools/v3/assert"
	"gotest.tools/v3/golden"

	cc "github.com/docker/compose/v5/internal/tui/composeclient"
	"github.com/docker/compose/v5/internal/tui/composeclient/fake"
)

var yamlErr = cc.LoadError{
	File: "/src/shop/compose.yaml", Line: 4, Col: 4, Msg: "did not find expected key",
	Excerpt: []cc.ExcerptLine{
		{N: 2, Text: "  a:"}, {N: 3, Text: "    image: busybox:1.37"}, {N: 4, Text: "   command: oops", Mark: true}, {N: 5, Text: "  b:"},
	},
}

func invalidHarness(t *testing.T, mutate ...func(*Options)) (*harness, *fake.Client) {
	t.Helper()
	f := fake.New()
	f.SetInvalid(yamlErr)
	h := newHarness(t, f, func(o *Options) {
		browseOpts(o)
		for _, m := range mutate {
			m(o)
		}
	})
	h.listLoaded()
	return h, f
}

func TestInvalidProjectIsInTheListWithItsReason(t *testing.T) {
	h, _ := invalidHarness(t)
	h.resize(200, 50)
	screen := h.screen()
	for _, want := range []string{"✗ invalid compose file", "~/shop/compose.yaml:4:4", "did not find expected key", "command: oops", "the TUI loads it again by itself"} {
		assert.Assert(t, strings.Contains(screen, want), "%q:\n%s", want, screen)
	}
	h.resize(80, 24)
	assert.Assert(t, strings.Contains(h.screen(), "invalid compose file"), h.screen())
	assert.Assert(t, strings.Contains(h.screen(), "did not find expected key"), "the compact brief says why:\n"+h.screen())
}

func TestInvalidProjectStaysUsable(t *testing.T) {
	h, f := invalidHarness(t)
	h.press("U")
	assert.Assert(t, strings.Contains(h.m.flash.Text, "up needs a valid compose file: ~/shop/compose.yaml:4:4"), h.m.flash.Text)
	assert.Equal(t, len(f.Actions()), 0)

	h.press("enter") // it opens: label-only, with the reason in full
	assert.Equal(t, h.m.view(), viewServices)
	h.until("listed", func(m Model) bool { return m.loaded })
	assert.Assert(t, strings.Contains(h.screen(), "cannot load the compose file"), h.screen())
	assert.Assert(t, h.m.alertSpec().on)
	h.press("u")
	assert.Assert(t, strings.Contains(h.m.flash.Text, "up needs a valid compose file"), h.m.flash.Text)

	h.press("s") // what runs can still be stopped, from its labels
	h.until("stop issued", func(Model) bool { return len(f.Actions()) == 1 })
	assert.Equal(t, f.Actions()[0].CLI(), "docker compose -p shop stop api")
	assertFrame(t, h.m.View().Content, 80, 24, "invalid services")
}

func TestFixingTheFileBringsTheProjectBack(t *testing.T) {
	h, f := invalidHarness(t, func(o *Options) { o.StampInterval = 15 * time.Millisecond })
	h.until("baseline", func(m Model) bool { return m.stamps["shop"] != "" })
	assert.Assert(t, h.m.cwd.LoadErr != nil)
	f.SetProject(fake.ShopProject()) // the user edits the file and saves it
	f.Touch()
	h.until("reloaded", func(m Model) bool { return m.cwd != nil && m.cwd.LoadErr == nil })
	assert.Assert(t, strings.Contains(h.m.flash.Text, "reloaded"), h.m.flash.Text)
	assert.Assert(t, !strings.Contains(h.screen(), "invalid compose file"), h.screen())
	h.press("U")
	h.until("up runs", func(Model) bool { return len(f.Actions()) == 1 })
}

func TestBreakingTheOpenFileSaysSoAndReloadShowsWhy(t *testing.T) {
	f := fake.New()
	h := newHarness(t, f, func(o *Options) { o.StampInterval = 15 * time.Millisecond })
	h.loaded()
	h.until("baseline", func(m Model) bool { return m.stamps["shop"] != "" })
	f.SetInvalid(yamlErr)
	f.Touch()
	h.until("changed", func(m Model) bool { return m.changed["shop"] })
	assert.Assert(t, strings.Contains(h.screen(), "shop changed on disk"), h.screen())
	assert.Assert(t, strings.Contains(h.screen(), "ctrl+r  reload"), h.screen())
	assert.Equal(t, len(h.m.serviceRows()), 8, "the screen keeps the model it has until the reload")
	h.press("ctrl+r")
	h.until("reloaded", func(m Model) bool { return m.project.LoadErr != nil })
	assert.Assert(t, !h.m.changed["shop"])
	assert.Assert(t, strings.Contains(h.screen(), "cannot load the compose file"), h.screen())
}

func TestReloadKeepsTheCursorOnTheSameService(t *testing.T) {
	f := fake.New()
	h := newHarness(t, f, nil)
	h.loaded()
	h.goToService("proxy")
	h.press("ctrl+r")
	h.until("reloaded", func(m Model) bool { return strings.Contains(m.flash.Text, "reloaded") })
	r, _ := h.m.selectedService()
	assert.Equal(t, r.Name, "proxy")
}

func TestInvalidGoldens(t *testing.T) {
	for _, sz := range sizes[:2] {
		t.Run(sz.name, func(t *testing.T) {
			h, _ := invalidHarness(t)
			h.resize(sz.w, sz.h)
			golden.Assert(t, h.screen(), "projects-invalid-"+sz.name+".golden")
			h.press("enter")
			h.until("listed", func(m Model) bool { return m.loaded })
			golden.Assert(t, h.screen(), "services-invalid-"+sz.name+".golden")
		})
	}
}
