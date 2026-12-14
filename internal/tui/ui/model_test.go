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

	tea "charm.land/bubbletea/v2"
	"gotest.tools/v3/assert"
	"gotest.tools/v3/golden"

	cc "github.com/docker/compose/v5/internal/tui/composeclient"
	"github.com/docker/compose/v5/internal/tui/composeclient/fake"
	"github.com/docker/compose/v5/internal/tui/ui/theme"
)

func TestServicesViewLoads(t *testing.T) {
	h := newHarness(t, fake.New(), nil)
	h.loaded()
	screen := h.screen()
	for _, want := range []string{"services · shop", "✗ running", "unhealthy", "✔ running", "● running", "2/2", " r  restart"} {
		assert.Assert(t, strings.Contains(screen, want), "missing %q in:\n%s", want, screen)
	}
}

func TestGoldenSizes(t *testing.T) {
	for _, sz := range []struct {
		name string
		w, h int
	}{{"80x24", 80, 24}, {"200x50", 200, 50}, {"79x24", 79, 24}} {
		t.Run(sz.name, func(t *testing.T) {
			h := newHarness(t, fake.New(), nil)
			h.loaded()
			h.resize(sz.w, sz.h)
			golden.Assert(t, h.screen(), "services-"+sz.name+".golden")
		})
	}
}

func TestResizeRoundTrip(t *testing.T) {
	h := newHarness(t, fake.New(), nil)
	h.loaded()
	before := h.screen()
	h.resize(200, 50)
	wide := h.screen()
	assert.Assert(t, strings.Contains(wide, "IMAGE"), "wide screen adds the IMAGE column")
	assert.Equal(t, len(strings.Split(wide, "\n")), 50)
	h.resize(60, 20)
	assert.Assert(t, strings.Contains(h.screen(), "Terminal too small") && strings.Contains(h.screen(), "60×20 — docker compose tui needs 80×24"))
	h.resize(80, 24)
	assert.Equal(t, h.screen(), before)
}

func TestEveryLineFitsTheTerminal(t *testing.T) {
	for _, sz := range [][2]int{{80, 24}, {100, 30}, {200, 50}} {
		h := newHarness(t, fake.New(), nil)
		h.loaded()
		h.resize(sz[0], sz[1])
		lines := strings.Split(h.screen(), "\n")
		assert.Equal(t, len(lines), sz[1])
		for _, l := range lines {
			assert.Assert(t, len([]rune(l)) <= sz[0], "line too wide: %q", l)
		}
	}
}

func TestEventUpdatesStatus(t *testing.T) {
	f := fake.New()
	h := newHarness(t, f, nil)
	h.loaded()
	h.until("events subscribed", func(Model) bool { return f.OpenEventStreams() == 1 })
	// the api container turns healthy: the row changes without a listing
	cs := fake.ShopContainers()
	cs[0].Health = cc.HealthHealthy
	f.SetContainers(cs)
	f.Emit(cc.Event{ContainerID: "id-api-1", Service: "api", Action: "health_status: healthy"})
	h.until("api healthy", func(m Model) bool {
		for _, r := range m.serviceRows() {
			if r.Name == "api" {
				return r.Kind == theme.Healthy
			}
		}
		return false
	})
}

func TestEventBurstIsCoalesced(t *testing.T) {
	f := fake.New()
	h := newHarness(t, f, nil)
	h.loaded()
	h.until("events subscribed", func(Model) bool { return f.OpenEventStreams() == 1 })
	before := f.PsCalls()
	for range 500 {
		f.Emit(cc.Event{ContainerID: "id-db-1", Service: "db", Action: "health_status: starting"})
	}
	f.Emit(cc.Event{ContainerID: "id-db-1", Service: "db", Action: "health_status: healthy"})
	h.until("burst applied and reconciled", func(m Model) bool { return f.PsCalls() > before && !m.psPending })
	assert.Assert(t, f.PsCalls()-before <= 3, "a burst must cost a few listings, got %d", f.PsCalls()-before)
}

func TestApplyEvents(t *testing.T) {
	cs := fake.ShopContainers()
	out := applyEvents(cs, []cc.Event{
		{ContainerID: "id-db-1", Action: "die", ExitCode: 137},
		{ContainerID: "id-cache-1", Action: "pause"},
		{ContainerID: "id-mail-1", Action: "destroy"},
		{ContainerID: "unknown", Action: "die"},
	})
	assert.Equal(t, cs[2].State, cc.StateRunning, "the input is not modified")
	assert.Equal(t, out[2].State, cc.StateExited)
	assert.Equal(t, out[2].ExitCode, 137)
	assert.Equal(t, out[1].State, cc.StatePaused)
	assert.Equal(t, len(out), len(cs)-1)
}

func TestRestartService(t *testing.T) {
	f := fake.New()
	h := newHarness(t, f, nil)
	h.loaded()
	h.press("G", "r") // J4: worker is the last row
	h.until("restart done", func(m Model) bool { return strings.Contains(m.flash.Text, "done in") })
	assert.DeepEqual(t, f.Actions(), []cc.Action{{Verb: cc.VerbRestart, Project: "shop", Services: []string{"worker"}}})
	assert.Assert(t, strings.Contains(h.screen(), "✔ restart worker done in"), h.screen())
	assert.Assert(t, strings.Contains(h.screen(), "$ docker compose -p shop restart worker"))
	assert.Equal(t, h.keys, 2)
}

func TestRestartFailureIsShown(t *testing.T) {
	f := fake.New()
	f.SetOpErr(assertErr("boom"))
	h := newHarness(t, f, nil)
	h.loaded()
	h.press("r")
	h.until("failure", func(m Model) bool { return m.flash.Level == flashError })
	assert.Assert(t, strings.Contains(h.screen(), "✗ restart api failed: boom"), h.screen())
}

type assertErr string

func (e assertErr) Error() string { return string(e) }

func TestReadOnlyDisablesRestart(t *testing.T) {
	f := fake.New()
	h := newHarness(t, f, func(o *Options) { o.ReadOnly = true })
	h.loaded()
	assert.Assert(t, !strings.Contains(h.screen(), " r  restart"), "legend hides mutating keys")
	assert.Assert(t, strings.Contains(h.screen(), "READ-ONLY"))
	h.press("r")
	assert.Equal(t, len(f.Actions()), 0)
	assert.Assert(t, strings.Contains(h.m.flash.Text, "read-only"))
}

func TestLogsView(t *testing.T) {
	f := fake.New()
	f.AddLog(cc.LogLine{Container: "shop-api-1", Service: "api", Text: "\x1b[31mERROR\x1b[0m pool: timeout\r"})
	f.AddLog(cc.LogLine{Container: "shop-db-1", Service: "db", Text: "never shown"})
	h := newHarness(t, f, nil)
	h.loaded()
	h.press("l")
	h.until("log line", func(m Model) bool { return m.logs.ring != nil && m.logs.ring.Len() == 1 })
	screen := h.screen()
	assert.Assert(t, strings.Contains(screen, "logs · api"), screen)
	assert.Assert(t, strings.Contains(screen, "api-1 │ ERROR pool: timeout"), screen)
	assert.Assert(t, !strings.Contains(screen, "never shown"))

	f.AddLog(cc.LogLine{Container: "shop-api-1", Service: "api", Text: "second"})
	h.until("follow", func(m Model) bool { return m.logs.ring.Len() == 2 })

	h.press("esc")
	assert.Equal(t, h.m.view(), viewServices)
	h.until("logs stream closed", func(Model) bool { return true })
}

func TestLogScrollStopsFollowing(t *testing.T) {
	f := fake.New()
	for range 100 {
		f.AddLog(cc.LogLine{Container: "shop-api-1", Service: "api", Text: "line"})
	}
	h := newHarness(t, f, nil)
	h.loaded()
	h.press("l")
	h.until("history", func(m Model) bool { return m.logs.ring != nil && m.logs.ring.Len() == 100 })
	h.press("k")
	assert.Assert(t, !h.m.logs.follow)
	assert.Equal(t, h.m.logs.fromEnd, 1)
	h.press("G")
	assert.Assert(t, h.m.logs.follow)
}

func TestLogBufferIsBounded(t *testing.T) {
	f := fake.New()
	for range 50 {
		f.AddLog(cc.LogLine{Container: "shop-api-1", Service: "api", Text: "line"})
	}
	h := newHarness(t, f, func(o *Options) { o.LogCap = 10 })
	h.loaded()
	h.press("l")
	h.until("history", func(m Model) bool { return m.logs.ring != nil && m.logs.ring.Total >= 50 })
	assert.Equal(t, h.m.logs.ring.Len(), 10)
}

func TestNoProjectOpensProjectsView(t *testing.T) {
	f := fake.New()
	f.SetProjectErr(cc.ErrNoProject)
	h := newHarness(t, f, nil)
	h.until("projects", func(m Model) bool { return len(m.stacks) == 4 })
	assert.Equal(t, h.m.view(), viewProjects)
	assert.Assert(t, strings.Contains(h.screen(), "4 projects"), h.screen())
	h.press("j", "j", "j", "enter") // shop
	h.until("opened", func(m Model) bool { return m.hasProject && m.loaded })
	assert.Equal(t, h.m.view(), viewServices)
	assert.Assert(t, strings.Contains(h.screen(), "projects › shop › services"), h.screen())
	h.press("esc")
	assert.Equal(t, h.m.view(), viewProjects)
}

func TestOpenProjectWithMissingFiles(t *testing.T) {
	f := fake.New()
	f.SetProjectErr(cc.ErrNoProject)
	h := newHarness(t, f, nil)
	h.until("projects", func(m Model) bool { return len(m.stacks) == 4 })
	h.press("enter") // blog: no model
	h.until("opened", func(m Model) bool { return m.hasProject })
	assert.Assert(t, strings.Contains(h.screen(), "label-only mode"), h.screen())
}

func TestEngineDownThenBack(t *testing.T) {
	f := fake.New()
	f.SetPingErr(assertErr("connection refused"))
	h := newHarness(t, f, nil)
	h.until("stale", func(m Model) bool { return m.stale })
	assert.Assert(t, strings.Contains(h.screen(), "engine ✗ down"), h.screen())
	assert.Assert(t, strings.Contains(h.screen(), "engine unreachable — retrying"))
	h.press("r")
	assert.Equal(t, len(f.Actions()), 0, "mutating keys are disabled while stale")
	f.SetPingErr(nil)
	h.until("recovered", func(m Model) bool { return !m.stale && m.stacksLoaded && m.cwdResolved })
	assert.Assert(t, !strings.Contains(h.screen(), "engine ✗ down"))
}

func TestEventStreamLostIsResubscribed(t *testing.T) {
	f := fake.New()
	h := newHarness(t, f, nil)
	h.loaded()
	h.until("subscribed", func(Model) bool { return f.OpenEventStreams() == 1 })
	f.EndEvents(assertErr("EOF"))
	h.until("stale", func(m Model) bool { return m.stale })
	h.until("resubscribed", func(m Model) bool { return !m.stale && f.OpenEventStreams() == 1 })
}

func TestQuit(t *testing.T) {
	h := newHarness(t, fake.New(), nil)
	h.loaded()
	next, cmd := h.m.Update(tea.KeyPressMsg{Code: 'q', Text: "q"})
	assert.Assert(t, next.(Model).quitting)
	assert.Assert(t, cmd != nil)
}

func TestSanitize(t *testing.T) {
	assert.Equal(t, sanitize("a\tb\x1b[1mc\x1b[0m\r\x07"), "a    bc")
}

func TestStartsOnProjectsWithCwdPreselected(t *testing.T) {
	f := fake.New()
	h := newHarness(t, f, nil)
	h.listLoaded()
	assert.DeepEqual(t, h.m.stack, []viewID{viewProjects})
	assert.Equal(t, h.m.projCur.Row, 0)
	rows := h.m.projectRows()
	assert.Assert(t, rows[0].Cwd && rows[0].Stack.Name == "shop", "the working directory's project is pinned first: %+v", rows[0])
	assert.Assert(t, strings.Contains(h.screen(), "shop (cwd)"), h.screen())
	assert.Equal(t, f.OpenProjectCalls(), 0)
}

func TestEnterOnCwdUsesTheResolvedModel(t *testing.T) {
	f := fake.New()
	h := newHarness(t, f, nil)
	h.listLoaded()
	h.press("enter")
	h.until("services", func(m Model) bool { return m.loaded && m.view() == viewServices })
	assert.Equal(t, f.OpenProjectCalls(), 0, "the -f/-p semantics of the CLI are kept")
	assert.Assert(t, !h.m.project.LabelOnly)
}

func TestEscFromServicesReturnsToTheList(t *testing.T) {
	h := newHarness(t, fake.New(), nil)
	h.loaded()
	h.press("esc")
	assert.Equal(t, h.m.view(), viewProjects)
	assert.Equal(t, h.m.projCur.Row, 0)
	h.press("esc")
	assert.Equal(t, h.m.view(), viewProjects, "esc on the list does nothing")
}

func TestCwdProjectNotCreatedIsStillListed(t *testing.T) {
	f := fake.New()
	f.SetStacks(nil)
	h := newHarness(t, f, nil)
	h.listLoaded()
	assert.Assert(t, strings.Contains(h.screen(), "shop (cwd)"), h.screen())
	assert.Assert(t, strings.Contains(h.screen(), "not created"), h.screen())
}
