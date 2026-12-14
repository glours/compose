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
	"fmt"
	"strings"
	"testing"
	"time"

	"gotest.tools/v3/assert"

	cc "github.com/docker/compose/v5/internal/tui/composeclient"
	"github.com/docker/compose/v5/internal/tui/composeclient/fake"
	"github.com/docker/compose/v5/internal/tui/ui/theme"
)

func TestWhatARunPrintsIsNotAccumulated(t *testing.T) {
	f := fake.New()
	h := newHarness(t, f, nil)
	h.loaded()
	m := h.m
	m.ops = []op{{ID: 1, Action: cc.Action{Verb: cc.VerbRun, Project: "shop"}, res: map[string]resState{}}}
	start := time.Now()
	for i := range 20000 {
		m, _ = m.onOpProgress(opProgressMsg{id: 1, ev: cc.OpEvent{Resource: "output", Text: fmt.Sprintf("line %d of a very chatty job", i)}})
	}
	assert.Assert(t, time.Since(start) < 3*time.Second, "20 000 lines took %v", time.Since(start))
	assert.Equal(t, len(m.ops[0].res), 0, "output is not a resource")
	assert.Equal(t, m.ops[0].lastOutput, "line 19999 of a very chatty job")

	for i := range 3 * maxResources { // layers of a pull
		m, _ = m.onOpProgress(opProgressMsg{id: 1, ev: cc.OpEvent{Resource: fmt.Sprintf("layer%d", i), Parent: "Image x", Text: fmt.Sprintf("Downloading %dB", i)}})
	}
	assert.Assert(t, len(m.ops[0].res) <= maxResources, "%d resources", len(m.ops[0].res))
	for _, r := range m.ops[0].res {
		assert.Assert(t, len(r.Seen) < 64, "what a resource went through stays small: %q", r.Seen)
	}
}

func TestSeenWordsKeepsOnlyWhatTellsWhatUpDid(t *testing.T) {
	s := ""
	for _, w := range []string{"Recreate", "Recreated", "Starting", "Started", "Started", "Downloading 12MB"} {
		s = seenWords(s, w)
	}
	assert.Equal(t, s, "|recreate|recreated|starting|started")
}

func TestAnotherProjectsOperationPaintsNothingHere(t *testing.T) {
	f := fake.New()
	h := newHarness(t, f, nil)
	h.loaded()
	m := h.m
	m.ops = []op{{ID: 1, Action: cc.Action{Verb: cc.VerbUp, Project: "blog"}, res: map[string]resState{}}}
	_, _, ok := m.opBadge("api")
	assert.Assert(t, !ok, "an up of blog says nothing about the services of shop")
	m.ops[0].Action.Project = "shop"
	_, _, ok = m.opBadge("api")
	assert.Assert(t, ok)
}

func TestVerbsLeaveJobsAndOrphansAlone(t *testing.T) {
	f := fake.New()
	f.SetLab()
	h := newHarness(t, f, nil)
	h.loaded()
	h.press("*")
	for _, name := range h.m.marked() {
		r, _ := h.m.rowNamed(name)
		assert.Assert(t, r.isService(), "%s is marked but is not a service", name)
	}
	assert.Assert(t, len(h.m.marked()) > 0)
	h.press("esc")
	h.goToService("seed")
	h.press("u")
	assert.Assert(t, strings.Contains(h.m.flash.Text, "seed is a job: t runs it"), h.m.flash.Text)
	h.press("space")
	assert.Equal(t, len(h.m.marked()), 0, "a job cannot be marked")
	h.goToService("old")
	h.press("s")
	assert.Assert(t, strings.Contains(h.m.flash.Text, "old is an orphan"), h.m.flash.Text)
	h.press("b")
	assert.Assert(t, h.m.dlg == nil, h.m.flash.Text)
	assert.Equal(t, len(f.Actions()), 0, "nothing was asked of Compose")
}

func TestWhatTheFileSaysNeverReachesTheTerminal(t *testing.T) {
	f := fake.New()
	evil := yamlErr
	evil.Msg = "bad \x1b[2J\x1b]0;pwned\x07 thing"
	evil.Path = "services.\x1b[31ma"
	evil.Excerpt = []cc.ExcerptLine{{N: 4, Text: "  command: \x1b[2Joops\x9b31m", Mark: true}}
	f.SetInvalid(evil)
	h := newHarness(t, f, browseOpts)
	h.listLoaded()
	h.resize(200, 50)
	for _, view := range []string{"list", "services"} {
		if view == "services" {
			h.press("enter")
			h.until("listed", func(m Model) bool { return m.loaded })
		}
		out := h.m.View().Content
		for _, bad := range []string{"\x1b[2J", "\x1b]0;", "\x07", "\x9b"} {
			assert.Assert(t, !strings.Contains(out, bad), "%s view carries %q", view, bad)
		}
	}
}

func TestACompleteFailureTextIsSanitised(t *testing.T) {
	err := errors.New("boom \x1b[2J here")
	assert.Assert(t, !strings.Contains(opFailure(err), "\x1b"))
}

func TestQuestionsAboutDataAreReadBeforeTheyAreAnswered(t *testing.T) {
	f := fake.New()
	f.ScriptOp(cc.VerbUp, []cc.OpEvent{{Prompt: &cc.Prompt{Message: "Volume data changed. Recreate it? (data will be lost)", Default: false}}}, nil)
	h := newHarness(t, f, nil)
	h.loaded()
	h.press("U")
	h.until("question", func(m Model) bool { return m.dlg != nil && m.dlg.prompt != nil })
	assert.Assert(t, h.m.dlg.risky && h.m.dlg.tone() == theme.Error)
	h.press("y")
	assert.Assert(t, h.m.dlg != nil, "an early y is ignored")
	assert.Equal(t, len(f.PromptAnswers()), 0)
	h.press("esc") // no is always allowed at once
	h.until("answered", func(Model) bool { return len(f.PromptAnswers()) == 1 })
	assert.DeepEqual(t, f.PromptAnswers(), []bool{false})
}

func TestAQuestionDoesNotHijackADialogOrHideBehindHelp(t *testing.T) {
	f := fake.New()
	f.OpDelay = 150 * time.Millisecond
	f.ScriptOp(cc.VerbUp, []cc.OpEvent{{Prompt: &cc.Prompt{Message: "Recreate the thing?", Default: false}}}, nil)
	h := newHarness(t, f, nil)
	h.loaded()
	h.press("U")
	h.press("ctrl+d") // the user opens the down dialog while the up is working
	assert.Assert(t, h.m.dlg != nil && h.m.dlg.down != nil)
	h.until("answered by default", func(Model) bool { return len(f.PromptAnswers()) == 1 })
	assert.DeepEqual(t, f.PromptAnswers(), []bool{false})
	assert.Assert(t, h.m.dlg != nil && h.m.dlg.down != nil, "the dialog the user is reading is still there")
}

func TestHelpGivesWayToAQuestion(t *testing.T) {
	f := fake.New()
	f.OpDelay = 150 * time.Millisecond
	f.ScriptOp(cc.VerbUp, []cc.OpEvent{{Prompt: &cc.Prompt{Message: "Recreate the thing?"}}}, nil)
	h := newHarness(t, f, nil)
	h.loaded()
	h.press("U", "?")
	assert.Assert(t, h.m.help)
	h.until("question", func(m Model) bool { return m.dlg != nil && m.dlg.prompt != nil })
	assert.Assert(t, !h.m.help, "the question is on top, not behind the help")
	h.press("esc")
}

func TestCreatingAndRemovingDoNotOverlapOnAProject(t *testing.T) {
	f := fake.New()
	f.OpDelay = 300 * time.Millisecond
	h := newHarness(t, f, nil)
	h.loaded()
	h.press("U", "U")
	assert.Equal(t, h.m.runningOps(), 1, "a second up on the same project waits")
	assert.Assert(t, strings.Contains(h.m.flash.Text, "already running"), h.m.flash.Text)
	h.press("ctrl+d", "y")
	assert.Equal(t, h.m.runningOps(), 1, "down waits for the up too")
	h.until("done", func(m Model) bool { return m.runningOps() == 0 })
	// stops beside each other are fine
	h.press("s", "j", "s")
	assert.Equal(t, h.m.runningOps(), 2)
}

func TestAJobStoppedBySignalIsNotAFailure(t *testing.T) {
	f := fake.New()
	f.SetLab()
	cs := fake.LabContainers()
	for i := range cs {
		if cs[i].Service == "seed" {
			cs[i].ExitCode = 143
		}
	}
	f.SetContainers(cs)
	h := newHarness(t, f, nil)
	h.loaded()
	r := rowOf(t, h.m, "seed")
	assert.Equal(t, r.Kind, theme.Stopped)
	assert.Equal(t, r.State, "stopped (SIGTERM)")
}

func TestDockerSocketErrorsAreNotRegistryErrors(t *testing.T) {
	kind, hint := classifyOpError("Cannot connect to the Docker daemon at unix:///var/run/docker.sock. Is the docker daemon running? connection refused")
	assert.Equal(t, kind, errGeneric)
	assert.Assert(t, strings.Contains(hint, "engine is not reachable"), hint)
}

func TestReloadBaselineIsTheStampAtLoadTime(t *testing.T) {
	f := fake.New()
	h := newHarness(t, f, func(o *Options) { o.StampInterval = 15 * time.Millisecond })
	h.loaded()
	h.until("baseline at open", func(m Model) bool { return m.stamps["shop"] != "" })
	calls := f.StampCalls()
	assert.Assert(t, calls >= 1)
	h.press("ctrl+r")
	h.until("reloaded", func(m Model) bool { return strings.Contains(m.flash.Text, "reloaded") })
	h.until("new baseline", func(m Model) bool { return m.stamps["shop"] != "" })
}

func TestAPullOfManyLayersDoesNotCrowdOutTheContainers(t *testing.T) {
	f := fake.New()
	h := newHarness(t, f, nil)
	h.loaded()
	m := h.m
	m.ops = []op{{ID: 1, Action: cc.Action{Verb: cc.VerbUp, Project: "shop"}, res: map[string]resState{}}}
	for i := range 40 { // forty images of twenty layers
		img := fmt.Sprintf("Image img%d", i)
		m, _ = m.onOpProgress(opProgressMsg{id: 1, ev: cc.OpEvent{Resource: img, Text: "Pulling"}})
		for l := range 20 {
			m, _ = m.onOpProgress(opProgressMsg{id: 1, ev: cc.OpEvent{Resource: fmt.Sprintf("%d-%d", i, l), Parent: img, Text: "Pulling fs layer"}})
		}
	}
	m, _ = m.onOpProgress(opProgressMsg{id: 1, ev: cc.OpEvent{Resource: "Container shop-api-1", Text: "Running", Status: cc.OpDone}})
	_, ok := m.ops[0].res["Container shop-api-1"]
	assert.Assert(t, ok, "the containers are still tracked after 800 layers")
	assert.Equal(t, countResources(m.ops[0].res, true), maxResources)
}
