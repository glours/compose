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

	"github.com/charmbracelet/x/ansi"
	"gotest.tools/v3/assert"

	cc "github.com/docker/compose/v5/internal/tui/composeclient"
	"github.com/docker/compose/v5/internal/tui/composeclient/fake"
	"github.com/docker/compose/v5/internal/tui/ui/theme"
)

func TestJobsAreRowsWithTheStateOfTheirLastRun(t *testing.T) {
	h := labHarness(t)
	m := h.m
	for _, tt := range []struct {
		name  string
		kind  theme.Kind
		state string
		runs  int
	}{
		{"seed", theme.Completed, "completed (0) · 12.0s", 1},
		{"nightly", theme.Failed, "failed (2)", 1},
		{"frozen", theme.Inactive, "scheduled only", 0},
	} {
		r := rowOf(t, m, tt.name)
		assert.Assert(t, r.Job, tt.name)
		assert.Equal(t, r.Kind, tt.kind, tt.name)
		assert.Equal(t, r.State, tt.state, tt.name)
		assert.Equal(t, len(r.Runs), tt.runs, tt.name)
	}
	assert.Equal(t, jobTrigger(rowOf(t, m, "seed").JobSpec), "manual")
	assert.Equal(t, jobTrigger(rowOf(t, m, "nightly").JobSpec), "cron 0 3 * * *")
	assert.Equal(t, jobTrigger(rowOf(t, m, "frozen").JobSpec), "cron */5 * * * * (only)")
	// services, then jobs, then what the profiles leave out
	var order []string
	for _, r := range m.serviceRows() {
		order = append(order, r.Name)
	}
	assert.Assert(t, indexOf(order, "web") < indexOf(order, "frozen") && indexOf(order, "seed") < indexOf(order, "crashy"), "%v", order)
	h.resize(200, 50)
	h.goToService("nightly")
	screen := h.screen()
	for _, want := range []string{"1 run", "cron 0 3 * * *", "failed (2)", "job", "Trigger", "nightly-run-aa11"} {
		assert.Assert(t, strings.Contains(screen, want), "%q:\n%s", want, screen)
	}
}

func indexOf(ss []string, s string) int {
	for i, x := range ss {
		if x == s {
			return i
		}
	}
	return -1
}

func TestRunningAJobAddsARun(t *testing.T) {
	f := fake.New()
	f.SetLab()
	h := newHarness(t, f, nil)
	h.loaded()
	h.goToService("seed")
	h.press("t")
	h.until("issued", func(Model) bool { return len(f.Actions()) == 1 })
	assert.Equal(t, f.Actions()[0].CLI(), "docker compose -p lab run -T seed")
	h.until("run listed", func(m Model) bool { return m.runningOps() == 0 && len(rowOf(t, m, "seed").Runs) == 2 })
	assert.Equal(t, rowOf(t, h.m, "seed").Kind, theme.Completed, "exit 0 is not a failure")
	assert.Assert(t, !strings.Contains(h.m.flash.Text, "failed"), h.m.flash.Text)
}

func TestAFailingJobIsAFailureWithItsExitCode(t *testing.T) {
	f := fake.New()
	f.SetLab()
	f.SetRunExit("seed", 2)
	h := newHarness(t, f, nil)
	h.loaded()
	h.goToService("seed")
	h.press("t")
	h.until("failed", func(m Model) bool { _, failed := m.failedOp(); return failed })
	assert.Assert(t, strings.Contains(h.m.flash.Text, "seed exited with code 2"), h.m.flash.Text)
	h.until("listed", func(m Model) bool { return rowOf(t, m, "seed").Kind == theme.Failed })
	assert.Equal(t, rowOf(t, h.m, "seed").State, "failed (2)")
	banner := ansi.Strip(h.m.alertSpec().render(h.m.th, 140, nil))
	assert.Assert(t, strings.Contains(banner, "seed exited with code 2") && strings.Contains(banner, "t  run") && strings.Contains(banner, "l  logs"), banner)
}

func TestRunAgainOfAOneShotServiceRecreatesIt(t *testing.T) {
	f := fake.New()
	f.SetLab()
	h := newHarness(t, f, nil)
	h.loaded()
	h.goToService("migrate")
	h.press("t")
	h.until("issued", func(Model) bool { return len(f.Actions()) == 1 })
	assert.Equal(t, f.Actions()[0].CLI(), "docker compose -p lab up -d --force-recreate migrate")
}

func TestRunRefusesWhatIsNotAJob(t *testing.T) {
	f := fake.New()
	f.SetLab()
	h := newHarness(t, f, nil)
	h.loaded()
	h.goToService("web")
	h.press("t")
	assert.Assert(t, strings.Contains(h.m.flash.Text, "keeps running"), h.m.flash.Text)
	h.goToService("frozen")
	h.press("t")
	assert.Assert(t, strings.Contains(h.m.flash.Text, "manual: false"), h.m.flash.Text)
	assert.Equal(t, len(f.Actions()), 0)

	ro := newHarness(t, fake.New(), func(o *Options) { o.ReadOnly = true })
	ro.loaded()
	ro.press("t")
	assert.Assert(t, strings.Contains(ro.m.flash.Text, "read-only"), ro.m.flash.Text)
}

func TestJobLogsAreTheLogsOfItsLastRun(t *testing.T) {
	f := fake.New()
	f.SetLab()
	f.AddLog(cc.LogLine{Container: "lab-seed-run-aa11", Service: "seed", Text: "seeding 3 rows"})
	f.AddLog(cc.LogLine{Container: "lab-web-1", Service: "web", Text: "not the job"})
	h := newHarness(t, f, nil)
	h.loaded()
	h.goToService("seed")
	h.press("l")
	assert.Equal(t, h.m.view(), viewLogs)
	h.until("lines", func(m Model) bool { return m.logs.ring != nil && m.logs.ring.Len() == 1 })
	assert.Assert(t, strings.Contains(h.screen(), "seeding 3 rows") && !strings.Contains(h.screen(), "not the job"), h.screen())
}

// J9: run the seed job again.
func TestJourneyRerunAJob(t *testing.T) {
	f := fake.New()
	f.SetLab()
	h := newHarness(t, f, nil)
	h.listLoaded()
	keys := []string{"enter", "G", "k", "k", "k", "t"} // the seed job: three rows above the last (profile) service
	assert.Assert(t, len(keys) <= journeyMax)
	h.press(keys...)
	h.until("issued", func(Model) bool { return len(f.Actions()) >= 1 })
	assert.Equal(t, f.Actions()[0].CLI(), "docker compose -p lab run -T seed")
}
