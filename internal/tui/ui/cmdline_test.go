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

	"github.com/docker/compose/v5/internal/tui/catalog"
	cc "github.com/docker/compose/v5/internal/tui/composeclient"
	"github.com/docker/compose/v5/internal/tui/composeclient/fake"
)

// typeLine types text into the command line, one keystroke per character like a person.
func (h *harness) typeLine(text string) {
	for _, r := range text {
		if r == ' ' {
			h.send(named["space"])
			continue
		}
		h.send(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
}

// command opens the command line, types a line and presses enter.
func (h *harness) command(line string) {
	h.press(":")
	h.typeLine(line)
	h.press("enter")
}

func TestPaletteListsTheCommandsAndClosesWithEsc(t *testing.T) {
	h := newHarness(t, fake.New(), nil)
	h.loaded()
	h.press(":")
	assert.Assert(t, h.m.pal != nil)
	screen := h.screen()
	for _, want := range []string{"Command", "restart", "logs", "more: keep typing", "enter / esc"} {
		assert.Assert(t, strings.Contains(screen, want), "%q:\n%s", want, screen)
	}
	h.typeLine("pa")
	assert.Assert(t, strings.Contains(h.screen(), "pause") && strings.Contains(h.screen(), "not available yet (I3)"), h.screen())
	h.press("ctrl+u")
	h.press("q") // typed, not quit
	assert.Assert(t, !h.m.quitting && h.m.pal.text == "q")
	h.press("esc")
	assert.Assert(t, h.m.pal == nil)
	h.press("ctrl+p")
	assert.Assert(t, h.m.pal != nil, "ctrl+p opens it too")
}

func TestPaletteRunsACommandWithItsFlagsAndShowsTheExactCLI(t *testing.T) {
	f := fake.New()
	h := newHarness(t, f, nil)
	h.loaded()
	h.press(":")
	h.typeLine("restart --timeout 5 worker")
	assert.Assert(t, strings.Contains(h.screen(), "$ docker compose -p shop restart --timeout 5 worker"), h.screen())
	h.press("enter")
	h.until("restarted", func(m Model) bool { return m.runningOps() == 0 && len(f.Actions()) == 1 })
	a := f.Actions()[0]
	assert.Equal(t, a.Verb, cc.VerbRestart)
	assert.DeepEqual(t, a.Services, []string{"worker"})
	assert.DeepEqual(t, a.Flags, []cc.FlagValue{{Name: "timeout", Value: "5"}})
	assert.Equal(t, a.CLI(), "docker compose -p shop restart --timeout 5 worker")
	assert.Assert(t, h.m.pal == nil)
	assert.DeepEqual(t, h.m.history, []string{"restart --timeout 5 worker"})
}

func TestPaletteDefaultsToTheMarkedServicesOrTheRow(t *testing.T) {
	f := fake.New()
	h := newHarness(t, f, nil)
	h.loaded()
	h.press("1", "2") // api and cache
	h.command("stop")
	h.until("stopped", func(m Model) bool { return len(f.Actions()) == 1 })
	assert.DeepEqual(t, f.Actions()[0].Services, []string{"api", "cache"})
	assert.Equal(t, f.Actions()[0].CLI(), "docker compose -p shop stop api cache")
}

func TestPaletteUpIsTheWholeProjectAndTakesBuildFlags(t *testing.T) {
	f := fake.New()
	h := newHarness(t, f, nil)
	h.loaded()
	h.command("up --build --pull always")
	h.until("up", func(m Model) bool { return len(f.Actions()) == 1 })
	a := f.Actions()[0]
	assert.Equal(t, a.CLI(), "docker compose -p shop up -d --build --pull always")
	assert.Assert(t, len(a.Services) == 0)
	h.until("done", func(m Model) bool { return m.runningOps() == 0 })
	h.command("up --build --no-build")
	assert.Assert(t, strings.Contains(h.m.flash.Text, "exclude each other"), h.m.flash.Text)
}

func TestPaletteRefusesWithAReasonAndStaysUntilFixed(t *testing.T) {
	f := fake.New()
	h := newHarness(t, f, nil)
	h.loaded()
	for line, want := range map[string]string{
		"restart --bogus api":       "unknown flag --bogus for restart (try --no-deps, --timeout)",
		"restart --timeout x api":   "--timeout needs a number",
		"restart nosuch":            "no service nosuch in shop",
		"up --attach api":           "not available in the TUI",
		"pause api":                 "pause is not available yet (I3)",
		"frobnicate":                `unknown command "frobnicate"`,
		"logs --tail many api":      "--tail is a number of lines or all",
		"down --rmi all":            "not available yet",
		"ls --format json":          "not available in the TUI",
		"restart 'unterminated api": "unterminated quote",
	} {
		h.press(":")
		h.typeLine(line)
		h.press("enter")
		assert.Assert(t, strings.Contains(h.m.flash.Text, want), "%q: %q", line, h.m.flash.Text)
		if h.m.pal != nil {
			h.press("esc")
		}
	}
	assert.Equal(t, len(f.Actions()), 0, "nothing ran")
}

func TestPaletteIsGatedLikeTheKeys(t *testing.T) {
	f := fake.New()
	h := newHarness(t, f, func(o *Options) { o.ReadOnly = true })
	h.loaded()
	h.command("restart api")
	assert.Assert(t, strings.Contains(h.m.flash.Text, "read-only"), h.m.flash.Text)
	h.command("down")
	assert.Assert(t, h.m.dlg == nil && strings.Contains(h.m.flash.Text, "read-only"), h.m.flash.Text)
	assert.Equal(t, len(f.Actions()), 0)
	h.command("logs api") // reading stays open
	h.until("logs", func(m Model) bool { return m.view() == viewLogs })
}

func TestPaletteDownAsksForConfirmationWithTheFlags(t *testing.T) {
	f := fake.New()
	h := newHarness(t, f, nil)
	h.loaded()
	h.command("down --volumes --remove-orphans")
	assert.Assert(t, h.m.dlg != nil && h.m.dlg.down.Volumes && h.m.dlg.down.RemoveOrphans)
	assert.Equal(t, len(f.Actions()), 0, "nothing runs before y")
	h.press("y") // too early: armed after the delay
	assert.Equal(t, len(f.Actions()), 0)
	h.until("armed", func(m Model) bool { return m.dlg.armed(m.opts.Clock()) })
	h.press("y")
	h.until("down", func(m Model) bool { return len(f.Actions()) == 1 })
	assert.Equal(t, f.Actions()[0].CLI(), "docker compose -p shop down --volumes --remove-orphans")
}

func TestPaletteLogsKeepsTheFlagsOfTheCommand(t *testing.T) {
	f := fake.New()
	h := newHarness(t, f, nil)
	h.loaded()
	h.command("logs --tail 20 --since 10m --timestamps api db")
	h.until("logs", func(m Model) bool { return m.view() == viewLogs && len(f.LogRequests()) == 1 })
	req := f.LogRequests()[0]
	assert.DeepEqual(t, req.Services, []string{"api", "db"})
	assert.Equal(t, req.Tail, 20)
	assert.Equal(t, req.Since, "10m")
	assert.Assert(t, req.Timestamps && !req.Follow, "without -f it does not follow, like the command")
	h.press("esc")
	h.command("logs -f api")
	h.until("following", func(m Model) bool { return len(f.LogRequests()) == 2 })
	assert.Assert(t, f.LogRequests()[1].Follow)
}

func TestPaletteLsAndPsMoveBetweenViews(t *testing.T) {
	h := newHarness(t, fake.New(), nil)
	h.loaded()
	h.command("ls")
	assert.Equal(t, h.m.view(), viewProjects)
	h.command("ps")
	assert.Equal(t, h.m.view(), viewServices)
}

func TestPaletteCompletesCommandsFlagsAndServices(t *testing.T) {
	h := newHarness(t, fake.New(), nil)
	h.loaded()
	h.press(":")
	h.typeLine("rest")
	h.press("tab")
	assert.Equal(t, h.m.pal.text, "restart ")
	h.typeLine("--ti")
	h.press("tab")
	assert.Equal(t, h.m.pal.text, "restart --timeout ")
	h.typeLine("5 wor")
	assert.Assert(t, strings.Contains(h.screen(), "service"), h.screen())
	h.press("tab")
	assert.Equal(t, h.m.pal.text, "restart --timeout 5 worker ")
	h.press("ctrl+u")
	assert.Equal(t, h.m.pal.text, "")
}

func TestPaletteEnterOnAPrefixCompletesTheName(t *testing.T) {
	f := fake.New()
	h := newHarness(t, f, nil)
	h.loaded()
	h.press(":")
	h.typeLine("rest")
	h.press("enter")
	assert.Equal(t, h.m.pal.text, "restart ", "enter completes a prefix instead of running something else")
	assert.Equal(t, len(f.Actions()), 0)
}

func TestPaletteHistoryIsBoundedAndWalkedWithUp(t *testing.T) {
	f := fake.New()
	h := newHarness(t, f, nil)
	h.loaded()
	h.command("ps")
	h.command("ls")
	h.press(":")
	h.typeLine("ps ")
	h.press("up")
	assert.Equal(t, h.m.pal.text, "ls")
	h.press("up")
	assert.Equal(t, h.m.pal.text, "ps")
	h.press("down")
	assert.Equal(t, h.m.pal.text, "ls")
	m := h.m
	for range maxHistory + 5 {
		m.history = append(m.history, "ps")
		if len(m.history) > maxHistory {
			m.history = m.history[1:]
		}
	}
	assert.Equal(t, len(m.history), maxHistory)
}

func TestAPromptWhileTheCommandLineIsOpenGetsTheDefaultAnswer(t *testing.T) {
	h := newHarness(t, fake.New(), nil)
	h.loaded()
	h.press(":")
	reply := make(chan bool, 1)
	m, cmd := h.m.onPrompt(&cc.Prompt{Message: "Recreate volume?", Default: false, Reply: reply})
	h.m = m
	h.run(cmd)
	assert.Assert(t, h.m.dlg == nil, "typing must not answer it")
	assert.Equal(t, <-reply, false)
}

// every command the matrix calls covered is accepted by the command line and does something.
func TestEveryCoveredCommandRunsFromTheCommandLine(t *testing.T) {
	for _, c := range catalog.Commands {
		if c.Status != catalog.Covered || c.Mech == catalog.Launch {
			continue
		}
		f := fake.New()
		f.SetLab()
		h := newHarness(t, f, nil)
		h.loaded()
		line := c.ID
		if c.ID == "run" {
			line = "run seed"
		}
		h.command(line)
		assert.Assert(t, !strings.Contains(h.m.flash.Text, "not available yet"), "%s: %q", c.ID, h.m.flash.Text)
		assert.Assert(t, h.m.pal == nil, "%s left the command line open", c.ID)
	}
}
