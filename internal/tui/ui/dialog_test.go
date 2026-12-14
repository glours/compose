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
	"sync/atomic"
	"testing"
	"time"

	"gotest.tools/v3/assert"
	"gotest.tools/v3/golden"

	cc "github.com/docker/compose/v5/internal/tui/composeclient"
	"github.com/docker/compose/v5/internal/tui/composeclient/fake"
)

func TestDownAsksFirstAndNamesTheCommand(t *testing.T) {
	f := fake.New()
	h := newHarness(t, f, nil)
	h.loaded()
	h.press("ctrl+d")
	assert.Assert(t, h.m.dlg != nil)
	screen := h.screen()
	for _, want := range []string{"Bring shop down", "9 containers of shop are stopped and removed", "$ docker compose -p shop down", "Volumes: kept"} {
		assert.Assert(t, strings.Contains(screen, want), "%q:\n%s", want, screen)
	}
	assert.Equal(t, len(f.Actions()), 0, "nothing runs before the confirmation")
	h.press("y")
	h.until("down ran", func(m Model) bool { return m.runningOps() == 0 && len(f.Actions()) == 1 })
	assert.Equal(t, f.Actions()[0].CLI(), "docker compose -p shop down")
	assert.Assert(t, h.m.dlg == nil)
	h.until("containers gone", func(m Model) bool { return len(m.containers) == 0 })
}

func TestDownCanBeCancelled(t *testing.T) {
	f := fake.New()
	h := newHarness(t, f, nil)
	h.loaded()
	h.press("ctrl+d", "esc")
	assert.Assert(t, h.m.dlg == nil)
	h.press("ctrl+d", "n")
	assert.Assert(t, h.m.dlg == nil)
	assert.Equal(t, len(f.Actions()), 0)
}

func TestDownWithVolumesNeedsAMomentAndShowsTheLoss(t *testing.T) {
	f := fake.New()
	var now atomic.Int64
	now.Store(time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC).UnixNano())
	h := newHarness(t, f, func(o *Options) { o.Clock = func() time.Time { return time.Unix(0, now.Load()) } })
	h.loaded()
	h.press("ctrl+d", "v")
	assert.Assert(t, strings.Contains(h.screen(), "DELETED"), h.screen())
	assert.Assert(t, strings.Contains(h.screen(), "--volumes"), h.screen())
	assert.Assert(t, strings.Contains(h.screen(), "wait…"), h.screen())
	h.press("y") // too early
	assert.Assert(t, h.m.dlg != nil && len(f.Actions()) == 0, "an early y does nothing")
	now.Add(int64(2 * h.m.opts.ArmDelay)) // the moment has passed
	h.press("o", "y")
	h.until("ran", func(Model) bool { return len(f.Actions()) == 1 })
	assert.Equal(t, f.Actions()[0].CLI(), "docker compose -p shop down --volumes --remove-orphans")
	// toggling back off is not destructive any more
	h.press("ctrl+d", "v", "v")
	assert.Assert(t, strings.Contains(h.screen(), "Volumes: kept"), h.screen())
}

func TestDialogOwnsTheKeyboard(t *testing.T) {
	f := fake.New()
	h := newHarness(t, f, nil)
	h.loaded()
	h.press("ctrl+d")
	h.press("q", "?", "r", "l", "j")
	assert.Assert(t, !h.m.quitting && !h.m.help && h.m.view() == viewServices && h.m.dlg != nil)
	assert.Equal(t, len(f.Actions()), 0)
	h.press("ctrl+c")
	assert.Assert(t, h.m.quitting, "ctrl+c still quits")
}

func TestDownIsGatedAndHiddenReadOnly(t *testing.T) {
	ro := newHarness(t, fake.New(), func(o *Options) { o.ReadOnly = true })
	ro.loaded()
	ro.press("ctrl+d")
	assert.Assert(t, ro.m.dlg == nil && strings.Contains(ro.m.flash.Text, "read-only"), ro.m.flash.Text)
	assert.Assert(t, !strings.Contains(strings.Join(ro.m.layout().footer, ""), "down"))
}

func TestDownFromTheProjectsList(t *testing.T) {
	f := fake.New()
	h := newHarness(t, f, nil)
	h.listLoaded()
	h.press("ctrl+d")
	assert.Assert(t, strings.Contains(h.screen(), "Bring shop down"), h.screen())
	h.press("y")
	h.until("down", func(Model) bool { return len(f.Actions()) == 1 })
	assert.Equal(t, f.Actions()[0].Project, "shop")
}

func TestComposeQuestionsReachTheUser(t *testing.T) {
	f := fake.New()
	f.ScriptOp(cc.VerbUp, []cc.OpEvent{
		{Prompt: &cc.Prompt{Message: "Volume \"data\" exists but its configuration has changed. Recreate it?", Default: false}},
		{Resource: "Container shop-api-1", Text: "Recreated", Status: cc.OpDone},
	}, nil)
	h := newHarness(t, f, nil)
	h.loaded()
	h.press("U")
	h.until("question", func(m Model) bool { return m.dlg != nil && m.dlg.prompt != nil })
	assert.Assert(t, strings.Contains(h.screen(), "Compose asks") && strings.Contains(h.screen(), "Recreate it?"), h.screen())
	h.press("y") // a stray key meant for something else does not answer a question about data
	assert.Assert(t, h.m.dlg != nil, "not armed yet")
	h.until("armed", func(m Model) bool { return m.dlg.armed(m.opts.Clock()) })
	h.press("y")
	h.until("answered", func(m Model) bool { return m.runningOps() == 0 })
	assert.DeepEqual(t, f.PromptAnswers(), []bool{true})

	f.ScriptOp(cc.VerbUp, []cc.OpEvent{{Prompt: &cc.Prompt{Message: "again?"}}}, nil)
	h.press("U")
	h.until("question", func(m Model) bool { return m.dlg != nil })
	h.press("esc") // esc declines at once: saying no is never dangerous
	h.until("declined", func(m Model) bool { return m.runningOps() == 0 })
	assert.DeepEqual(t, f.PromptAnswers(), []bool{true, false})
}

func TestQuittingWithAPendingQuestionLeavesNothingBehind(t *testing.T) {
	f := fake.New()
	f.ScriptOp(cc.VerbUp, []cc.OpEvent{{Prompt: &cc.Prompt{Message: "never answered"}}}, nil)
	h := newHarness(t, f, nil)
	h.loaded()
	h.press("U")
	h.until("question", func(m Model) bool { return m.dlg != nil })
	h.press("ctrl+c") // goleak (TestMain) fails the package if the operation or its prompt leaks
	assert.Assert(t, h.m.quitting)
}

func TestDialogGoldens(t *testing.T) {
	for _, sz := range sizes[:2] {
		t.Run(sz.name, func(t *testing.T) {
			h := newHarness(t, fake.New(), nil)
			h.loaded()
			h.resize(sz.w, sz.h)
			h.press("ctrl+d")
			golden.Assert(t, h.screen(), "dialog-down-"+sz.name+".golden")
			h.press("v")
			golden.Assert(t, h.screen(), "dialog-down-volumes-"+sz.name+".golden")
		})
	}
}

func TestDialogFrameIsExactlyTheTerminal(t *testing.T) {
	for _, mode := range []string{"dark", "light", "ascii", "nocolor"} {
		h := newHarness(t, fake.New(), nil)
		h.loaded()
		switch mode {
		case "light":
			h.m.th.Dark = false
		case "ascii":
			h.m.th.ASCII = true
		case "nocolor":
			h.m.th.NoColor = true
		}
		h.press("ctrl+d", "v")
		for _, sz := range frameSizes {
			h.resize(sz[0], sz[1])
			assertFrame(t, h.m.View().Content, sz[0], sz[1], "dialog "+mode)
		}
	}
}
