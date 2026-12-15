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
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
	"gotest.tools/v3/assert"
	"gotest.tools/v3/golden"

	cc "github.com/docker/compose/v5/internal/tui/composeclient"
	"github.com/docker/compose/v5/internal/tui/composeclient/fake"
	"github.com/docker/compose/v5/internal/tui/ui/theme"
)

// labHarness shows the lab project (see fake.SetLab) with the inspects done.
func labHarness(t *testing.T) *harness {
	t.Helper()
	f := fake.New()
	f.SetLab()
	h := newHarness(t, f, nil)
	h.loaded()
	h.until("inspected", func(m Model) bool { return len(m.details) > 0 && len(m.inspecting) == 0 })
	return h
}

func rowOf(t *testing.T, m Model, name string) serviceRow {
	t.Helper()
	for _, r := range m.serviceRows() {
		if r.Name == name {
			return r
		}
	}
	t.Fatalf("no service %q", name)
	return serviceRow{}
}

func TestLabStatesAreAllTold(t *testing.T) {
	h := labHarness(t)
	m := h.m
	for _, tt := range []struct {
		name  string
		kind  theme.Kind
		state string
	}{
		{"api", theme.Running, "running"},
		{"web", theme.Running, "running"},
		{"built", theme.NotCreated, "not created"},
		{"migrate", theme.Completed, "completed (0) · 2.1s"},
		{"crashy", theme.Inactive, "profile crash"},
		{"debug", theme.Inactive, "profile debug"},
		{"old", theme.Running, "running"},
	} {
		r := rowOf(t, m, tt.name)
		assert.Equal(t, r.Kind, tt.kind, tt.name)
		assert.Equal(t, r.State, tt.state, tt.name)
	}
	assert.Assert(t, rowOf(t, m, "old").Orphan, "a container of a service the file lacks is an orphan")
	assert.Assert(t, !rowOf(t, m, "api").Orphan)
	assert.Assert(t, rowOf(t, m, "debug").Inactive && !rowOf(t, m, "web").Inactive)
	assert.Equal(t, len(rowOf(t, m, "migrate").Runs), 1, "the one-off run is listed under its service")
	assert.Equal(t, rowOf(t, m, "migrate").Kind, theme.Completed, "a failed one-off run does not change the state of the service")
	a := m.alertSpec()
	assert.Assert(t, a.on, "the failed run of the nightly job is the one thing wrong: completed and inactive are not alerts")
	assert.Assert(t, strings.Contains(ansi.Strip(a.render(m.th, 120, nil)), "nightly failed (2)"), ansi.Strip(a.render(m.th, 120, nil)))
	assert.Equal(t, m.failing(), 1)
	// the inactive services come last
	rows := m.serviceRows()
	assert.Assert(t, rows[len(rows)-1].Inactive)
}

func TestLabScreenTellsIt(t *testing.T) {
	h := labHarness(t)
	h.resize(200, 50)
	screen := h.screen()
	for _, want := range []string{"✓ completed (0) · 2.1s", "○ profile crash", "old (orphan)", "· not created"} {
		assert.Assert(t, strings.Contains(screen, want), "%q:\n%s", want, screen)
	}
	h.goToService("migrate")
	assert.Assert(t, strings.Contains(h.screen(), "One-off runs") && strings.Contains(h.screen(), "migrate-run-4f2a"), h.screen())
	assert.Assert(t, strings.Contains(h.screen(), "Runs to completion"), h.screen())
}

func TestContainerKindReadsExitCodes(t *testing.T) {
	for _, tt := range []struct {
		c    cc.Container
		d    cc.ContainerDetail
		kind theme.Kind
		text string
	}{
		{cc.Container{State: cc.StateExited, ExitCode: 0}, cc.ContainerDetail{}, theme.Stopped, "exited (0)"},
		{cc.Container{State: cc.StateExited, ExitCode: 143}, cc.ContainerDetail{}, theme.Stopped, "stopped (SIGTERM)"},
		{cc.Container{State: cc.StateExited, ExitCode: 137}, cc.ContainerDetail{}, theme.Stopped, "stopped (SIGKILL)"},
		{cc.Container{State: cc.StateExited, ExitCode: 137}, cc.ContainerDetail{OOMKilled: true}, theme.Failed, "OOM killed"},
		{cc.Container{State: cc.StateExited, ExitCode: 1}, cc.ContainerDetail{}, theme.Failed, "exited (1)"},
		{cc.Container{State: cc.StateRestarting}, cc.ContainerDetail{RestartCount: 5}, theme.Restarting, "restarting ×5"},
		{cc.Container{State: cc.StateRestarting}, cc.ContainerDetail{}, theme.Restarting, "restarting"},
		{cc.Container{State: cc.StateRunning, Health: cc.HealthUnhealthy}, cc.ContainerDetail{}, theme.Failed, "running"},
		{cc.Container{State: cc.StatePaused}, cc.ContainerDetail{}, theme.Paused, "paused"},
	} {
		k, text := containerKind(tt.c, tt.d)
		assert.Equal(t, k, tt.kind, "%+v", tt.c)
		assert.Equal(t, text, tt.text, "%+v", tt.c)
	}
}

func TestStoppedByStopIsNotAFailure(t *testing.T) {
	f := fake.New()
	cs := fake.ShopContainers()
	f.SetContainers(cs)
	h := newHarness(t, f, nil)
	h.loaded()
	cs[6].State, cs[6].ExitCode = cc.StateExited, 143 // web, after `docker compose stop web`
	f.SetContainers(cs)
	h.send(refreshDueMsg{})
	h.until("web stopped", func(m Model) bool { return rowOf(t, m, "web").State == "stopped (SIGTERM)" })
	assert.Equal(t, rowOf(t, h.m, "web").Kind, theme.Stopped)
	assert.Equal(t, h.m.failing(), 1, "only api (unhealthy) needs attention")
}

func TestCrashLoopShowsTheRestartCountAndTheAlert(t *testing.T) {
	f := fake.New()
	p := fake.LabProject()
	f.SetProject(p)
	f.SetContainers([]cc.Container{{ID: "id-crashy-1", Name: "lab-crashy-1", Project: "lab", Service: "crashy", State: cc.StateRestarting, ExitCode: 1}})
	f.SetDetail("id-crashy-1", cc.ContainerDetail{RestartCount: 5})
	h := newHarness(t, f, nil)
	h.loaded()
	h.until("count", func(m Model) bool { return rowOf(t, m, "crashy").State == "restarting ×5" })
	a := h.m.alertSpec()
	assert.Assert(t, a.on && a.tone == theme.Warn)
	assert.Assert(t, strings.Contains(h.screen(), "crashy restarting ×5"), h.screen())
}

func TestInspectIsBoundedAndCached(t *testing.T) {
	f := fake.New()
	var cs []cc.Container
	for i := range 20 {
		cs = append(cs, cc.Container{ID: fmt.Sprintf("id-%d", i), Name: fmt.Sprintf("shop-job%d-1", i), Project: "shop", Service: fmt.Sprintf("job%d", i), State: cc.StateExited})
	}
	f.SetContainers(cs)
	h := newHarness(t, f, nil)
	h.loaded()
	h.until("first batch", func(m Model) bool { return len(m.details) == maxInspect && len(m.inspecting) == 0 })
	assert.Equal(t, f.InspectCalls(), maxInspect, "one refresh asks for at most %d containers", maxInspect)
	h.send(refreshDueMsg{})
	h.until("second batch", func(m Model) bool { return len(m.details) == 2*maxInspect && len(m.inspecting) == 0 })
	assert.Equal(t, f.InspectCalls(), 2*maxInspect, "what is known in its state is not asked again")

	// a container that goes away leaves the cache
	f.SetContainers(cs[:3])
	h.send(refreshDueMsg{})
	h.until("pruned", func(m Model) bool { return len(m.details) <= 3 })
}

func TestUpOnAnInactiveServiceEnablesItsProfile(t *testing.T) {
	f := fake.New()
	f.SetLab()
	h := newHarness(t, f, nil)
	h.loaded()
	h.goToService("debug")
	h.press("u")
	h.until("issued", func(Model) bool { return len(f.Actions()) == 1 })
	assert.Equal(t, f.Actions()[0].CLI(), "docker compose -p lab up -d debug")
}

func (h *harness) goToService(name string) {
	h.t.Helper()
	h.press("g")
	for range 100 {
		if r, ok := h.m.selectedService(); ok && r.Name == name {
			return
		}
		h.press("j")
	}
	h.t.Fatalf("no service %q", name)
}

func TestLabServicesGoldens(t *testing.T) {
	for _, sz := range []struct {
		name string
		w, h int
	}{{"80x24", 80, 24}, {"120x30", 120, 30}, {"200x50", 200, 50}} {
		t.Run(sz.name, func(t *testing.T) {
			h := labHarness(t)
			h.resize(sz.w, sz.h)
			h.goToService("migrate")
			golden.Assert(t, h.screen(), "services-lab-"+sz.name+".golden")
		})
	}
}

func TestFormatDuration(t *testing.T) {
	for d, want := range map[time.Duration]string{
		40 * time.Millisecond: "40ms", 2100 * time.Millisecond: "2.1s", 64 * time.Second: "1m04s", 125 * time.Minute: "2h05m",
	} {
		assert.Equal(t, formatDuration(d), want)
	}
}
