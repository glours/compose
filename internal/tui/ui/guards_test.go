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

	"github.com/docker/compose/v5/internal/tui/composeclient/fake"
)

func TestQuitWhileOperationRunningNeedsConfirmation(t *testing.T) {
	h := newHarness(t, fake.New(), nil)
	h.loaded()
	h.m.ops = []op{{ID: 1}}
	h.press("q")
	assert.Assert(t, !h.m.quitting)
	assert.Assert(t, strings.Contains(h.m.flash.Text, "press q again"), h.m.flash.Text)
	h.press("q")
	assert.Assert(t, h.m.quitting)
}

func TestQuitConfirmationIsDisarmedByAnotherKey(t *testing.T) {
	h := newHarness(t, fake.New(), nil)
	h.loaded()
	h.m.ops = []op{{ID: 1}}
	h.press("q", "j", "q")
	assert.Assert(t, !h.m.quitting)
}

func TestCtrlCAlwaysQuits(t *testing.T) {
	h := newHarness(t, fake.New(), nil)
	h.loaded()
	h.m.ops = []op{{ID: 1}}
	h.send(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
	assert.Assert(t, h.m.quitting)
}

func TestKeysAreIgnoredWhenTooSmall(t *testing.T) {
	h := newHarness(t, fake.New(), nil)
	h.loaded()
	h.resize(60, 10)
	h.press("r")
	assert.Equal(t, h.m.runningOps(), 0)
	h.resize(80, 24)
	h.press("r")
	assert.Equal(t, h.m.runningOps(), 1)
}

func TestSanitizeBoundsLineLength(t *testing.T) {
	got := sanitize(strings.Repeat("é", maxLineBytes) + "\u0085x")
	assert.Assert(t, len(got) <= maxLineBytes+len("…"), len(got))
	assert.Assert(t, strings.HasSuffix(got, "…"))
	assert.Equal(t, sanitize("a\u009bb"), "ab", "C1 controls are dropped")
}

func TestFlashIsASingleSafeLine(t *testing.T) {
	m := Model{}.setFlash(flashInfo, "restart api\nsecond\x1b[2J", "")
	assert.Equal(t, m.flash.Text, "restart api")
}

func TestSubsNeverGoBackToAnOlderGeneration(t *testing.T) {
	s := newSubs(t.Context())
	newer := s.start("events", 2)
	older := s.start("events", 1) // a late Cmd of a superseded generation
	assert.Assert(t, older.Err() != nil, "stale start is cancelled at once")
	assert.NilError(t, newer.Err(), "and does not take the live stream down")

	logs := s.start("logs", 3)
	s.stop("logs", 4)
	assert.Assert(t, logs.Err() != nil)
	late := s.start("logs", 3) // the start that lost the race against the stop
	assert.Assert(t, late.Err() != nil)
	assert.NilError(t, s.start("logs", 5).Err())

	live := s.start("logs", 7)
	s.stop("logs", 6) // a delayed stop of the previous view
	assert.NilError(t, live.Err(), "does not kill a newer stream")
}

func TestContainersAnswersAreNotAppliedOutOfOrder(t *testing.T) {
	h := newHarness(t, fake.New(), nil)
	h.loaded()
	n := len(h.m.containers)
	h.m.containersSeq = 10
	next, _ := h.m.Update(containersMsg{seq: 9, project: h.m.project.Name})
	assert.Equal(t, len(next.(Model).containers), n)
}
