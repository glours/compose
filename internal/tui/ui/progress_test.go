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
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gotest.tools/v3/assert"
	"gotest.tools/v3/golden"

	cc "github.com/docker/compose/v5/internal/tui/composeclient"
	"github.com/docker/compose/v5/internal/tui/composeclient/fake"
	"github.com/docker/compose/v5/internal/tui/ui/theme"
)

// pullingModel is the lab with an `up` in flight that is pulling busybox:1.36 (the image of `pulled`).
func pullingModel(t *testing.T) Model {
	t.Helper()
	f := fake.New()
	f.SetLab()
	h := newHarness(t, f, nil)
	h.loaded()
	m := h.m
	m.ops = []op{{ID: 1, Action: cc.Action{Verb: cc.VerbUp, Project: "lab"}, res: map[string]resState{}}}
	feed := func(ev cc.OpEvent) {
		m, _ = m.onOpProgress(opProgressMsg{id: 1, ev: ev}) // the Cmd waits for a channel nobody feeds: dropped
	}
	feed(cc.OpEvent{Resource: "Image busybox:1.36", Text: "Pulling", Status: cc.OpWorking})
	feed(cc.OpEvent{Resource: "aaa", Parent: "Image busybox:1.36", Text: "Pulling fs layer", Status: cc.OpWorking})
	feed(cc.OpEvent{Resource: "bbb", Parent: "Image busybox:1.36", Text: "Pulling fs layer", Status: cc.OpWorking})
	feed(cc.OpEvent{Resource: "aaa", Parent: "Image busybox:1.36", Text: "Download complete", Status: cc.OpDone, Percent: 100})
	return m
}

func TestPullProgressShowsOnTheServiceThatNeedsTheImage(t *testing.T) {
	m := pullingModel(t)
	kind, text, ok := m.opBadge("pulled")
	assert.Assert(t, ok)
	assert.Equal(t, kind, theme.Starting)
	assert.Equal(t, text, "Pulling 50%", "one layer of two is done")
	_, _, ok = m.opBadge("web")
	assert.Assert(t, ok, "the whole project is being brought up: web is asked for, nothing reported yet")
	m.ops[0].Action.Services = []string{"pulled"}
	_, _, ok = m.opBadge("web")
	assert.Assert(t, !ok, "an up of one service says nothing of the others")
}

func TestUpFailureIsExplainedAndKeptUntilTheNextOperation(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("testdata", "errors", "port-conflict.txt"))
	assert.NilError(t, err)
	f := fake.New()
	f.SetLab()
	f.ScriptOp(cc.VerbUp, []cc.OpEvent{
		{Resource: "Container lab-pulled-1", Text: "Error", Status: cc.OpError},
	}, errors.New(strings.TrimSpace(string(b))))
	h := newHarness(t, f, nil)
	h.loaded()
	h.press("U")
	h.until("failed", func(m Model) bool { _, failed := m.failedOp(); return failed })
	assert.Assert(t, strings.Contains(h.m.flash.Text, "port 18080 is already in use on this machine"), h.m.flash.Text)
	a := h.m.alertSpec()
	assert.Assert(t, a.on && a.tone == theme.Error, "%+v", a)
	h.resize(200, 50)
	screen := h.screen()
	for _, want := range []string{"up failed", "port 18080 is already in use", "✗ failed"} {
		assert.Assert(t, strings.Contains(screen, want), "%q:\n%s", want, screen)
	}
	assert.Equal(t, len(f.Actions()), 1)

	h.press("s") // anything else started clears the banner and the badges
	h.until("next op", func(m Model) bool { return m.runningOps() == 0 && len(m.ops) == 2 })
	_, failed := h.m.failedOp()
	assert.Assert(t, !failed)
	assert.Assert(t, !h.m.alertSpec().on || !h.m.opFailed(), "the banner is gone (the activity keeps the history)")
}

func TestRunningOperationsShowNoErrorBanner(t *testing.T) {
	f := fake.New()
	f.OpDelay = 200 * 1e6
	h := newHarness(t, f, nil)
	h.loaded()
	h.press("s")
	_, failed := h.m.failedOp()
	assert.Assert(t, !failed)
	h.until("done", func(m Model) bool { return m.runningOps() == 0 })
}

func TestPullAndFailureGoldens(t *testing.T) {
	for _, sz := range sizes[:2] {
		t.Run(sz.name, func(t *testing.T) {
			m := pullingModel(t)
			h := newHarness(t, fake.New(), nil)
			h.m = m
			h.resize(sz.w, sz.h)
			golden.Assert(t, h.screen(), "services-pulling-"+sz.name+".golden")
		})
	}
}
