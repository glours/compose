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
	"regexp"
	"strconv"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"gotest.tools/v3/assert"
	"gotest.tools/v3/golden"

	"github.com/docker/compose/v5/internal/tui/composeclient/fake"
	"github.com/docker/compose/v5/internal/tui/ui/theme"
)

func TestBindingsAreUniquePerView(t *testing.T) {
	for _, v := range allViews {
		seen := map[string]actionID{}
		for _, b := range bindings {
			if !b.appliesTo(v) {
				continue
			}
			for _, k := range b.Keys {
				prev, dup := seen[k]
				assert.Assert(t, !dup, "key %q is bound twice in %s (actions %d and %d)", k, viewNames[v], prev, b.ID)
				seen[k] = b.ID
			}
		}
	}
}

// Every advertised key does something: the footer and the help cannot promise a dead key.
func TestEveryBindingIsHandled(t *testing.T) {
	for _, v := range allViews {
		h := newHarness(t, fake.New(), nil)
		h.loaded()
		for _, b := range bindings {
			if !b.appliesTo(v) {
				continue
			}
			m := h.m
			m.stack = []viewID{viewProjects}
			switch v {
			case viewServices:
				m.stack = []viewID{viewProjects, viewServices}
			case viewLogs:
				m = m.newLogs([]string{"api"})
				m.stack = []viewID{viewProjects, viewServices, viewLogs}
			case viewBrowse:
				m.stack = []viewID{viewProjects, viewBrowse}
			}
			if b.ID == actQuit {
				continue // handled before the table, by the quit guard
			}
			_, _, handled := m.dispatch(b.ID)
			assert.Assert(t, handled, "%s: action %v (%v) has a binding but no behaviour", viewNames[v], b.ID, b.Keys)
		}
	}
}

func TestFooterNeverTruncatesAnItem(t *testing.T) {
	th := theme.Theme{Dark: true}
	for _, v := range allViews {
		items := viewBindings(v, false)
		for _, w := range []int{80, 100, 120, 200} {
			for _, rows := range []int{2, 3} {
				lines := footerLines(th, items, w, rows, nil)
				assert.Assert(t, len(lines) >= 1 && len(lines) <= rows, "%d rows at %d", len(lines), w)
				text := ansi.Strip(strings.Join(lines, "\n"))
				for _, l := range lines {
					assert.Assert(t, ansi.StringWidth(l) <= w, "%q is wider than %d", ansi.Strip(l), w)
				}
				for _, b := range items {
					if b.Cap != "" && b.Prio == 1 {
						assert.Assert(t, strings.Contains(text, b.Label), "%s at %dx%d lost %q:\n%s", viewNames[v], w, rows, b.Label, text)
					}
				}
			}
		}
	}
}

func TestFooterWrapsInsteadOfTruncating(t *testing.T) {
	th := theme.Theme{Dark: true}
	var many []binding
	for i := range 30 {
		many = append(many, binding{Cap: strconv.Itoa(i), Label: fmt.Sprintf("action-%d", i), Prio: 2})
	}
	lines := footerLines(th, many, 80, 3, nil)
	assert.Equal(t, len(lines), 1, "too many items for 3 rows: fall back")
	assert.Assert(t, strings.Contains(ansi.Strip(lines[0]), "help") && strings.Contains(ansi.Strip(lines[0]), "quit"))

	some := many[:10]
	lines = footerLines(th, some, 80, 3, nil)
	assert.Assert(t, len(lines) > 1 && len(lines) <= 3, "wraps on %d rows", len(lines))
	for _, b := range some {
		assert.Assert(t, strings.Contains(ansi.Strip(strings.Join(lines, " ")), b.Label), "lost %q", b.Label)
	}
}

func TestFooterHidesMutatingKeysInReadOnly(t *testing.T) {
	h := newHarness(t, fake.New(), func(o *Options) { o.ReadOnly = true })
	h.loaded()
	assert.Assert(t, !strings.Contains(strings.Join(h.m.layout().footer, ""), "restart"))
	h.press("r")
	assert.Assert(t, strings.Contains(h.m.flash.Text, "read-only"), h.m.flash.Text)
}

func TestLayoutAgreesWithTheCursorArithmetic(t *testing.T) {
	for _, sz := range [][2]int{{80, 24}, {80, 30}, {120, 40}, {200, 50}} {
		h := newHarness(t, fake.New(), nil)
		h.loaded()
		h.resize(sz[0], sz[1])
		lay := h.m.layout()
		assert.Equal(t, strings.Count(h.m.render(), "\n")+1, sz[1], "the screen is exactly h rows")
		if lay.wide {
			assert.Equal(t, h.m.tableHeight(), lay.main-3)
		} else {
			assert.Equal(t, h.m.tableHeight(), lay.bodyRows-3)
		}
		h.press("G")
		assert.Assert(t, regexp.MustCompile(`worker +● running`).MatchString(h.screen()), "the last row stays visible at %v:\n%s", sz, h.screen())
	}
}

func TestHeaderKeepsTheEngineStatus(t *testing.T) {
	f := fake.New()
	p := fake.ShopProject()
	p.Name = strings.Repeat("very-long-project-name-", 4)
	f.SetProject(p)
	h := newHarness(t, f, func(o *Options) { o.ReadOnly = true })
	h.listLoaded()
	h.send(named["enter"])
	h.until("opened", func(m Model) bool { return m.hasProject })
	first := strings.SplitN(h.screen(), "\n", 2)[0]
	assert.Assert(t, strings.Contains(first, "engine 29.0 ●") && strings.Contains(first, "READ-ONLY"), first)
}

func TestHelpListsEveryBindingOfTheView(t *testing.T) {
	h := newHarness(t, fake.New(), nil)
	h.loaded()
	h.press("?")
	assert.Assert(t, h.m.help)
	h.resize(80, 40)
	screen := h.screen()
	for _, b := range viewBindings(viewServices, false) {
		assert.Assert(t, strings.Contains(screen, b.Help), "help misses %q:\n%s", b.Help, screen)
	}
	assert.Assert(t, strings.Contains(screen, "Status") && strings.Contains(screen, "failed"), screen)
	h.press("?")
	assert.Assert(t, !h.m.help)
}

func TestHelpSwallowsOtherKeys(t *testing.T) {
	f := fake.New()
	h := newHarness(t, f, nil)
	h.loaded()
	h.press("?", "r", "l")
	assert.Equal(t, len(f.Actions()), 0)
	assert.Equal(t, h.m.view(), viewServices)
	h.press("esc")
	assert.Assert(t, !h.m.help)
	assert.Equal(t, h.m.view(), viewServices, "esc closes the help, not the view")
}

func TestHelpMarksDisabledKeysInReadOnly(t *testing.T) {
	h := newHarness(t, fake.New(), func(o *Options) { o.ReadOnly = true })
	h.loaded()
	h.resize(100, 40)
	h.press("?")
	assert.Assert(t, strings.Contains(h.screen(), "disabled: read-only"), h.screen())
}

func TestSelectedRowKeepsTheCellColours(t *testing.T) {
	h := newHarness(t, fake.New(), nil)
	h.loaded()
	out := h.m.View().Content
	var sel string
	for _, l := range strings.Split(out, "\n") {
		if strings.Contains(ansi.Strip(l), "▸") {
			sel = l
		}
	}
	assert.Assert(t, sel != "")
	assert.Assert(t, !strings.Contains(sel, "\x1b[7m"), "no reverse video bar: %q", sel)
	assert.Assert(t, strings.Contains(sel, "\x1b[1m") || strings.Contains(sel, ";1m") || strings.Contains(sel, "1;"), "selected row is bold: %q", sel)
}

func TestHelpGoldens(t *testing.T) {
	for _, sz := range []struct {
		name string
		w, h int
	}{{"80x24", 80, 24}, {"200x50", 200, 50}} {
		for _, v := range []string{"projects", "services"} {
			t.Run(v+"-"+sz.name, func(t *testing.T) {
				h := newHarness(t, fake.New(), nil)
				h.listLoaded()
				if v == "services" {
					h.send(named["enter"])
					h.until("services", func(m Model) bool { return m.loaded })
				}
				h.resize(sz.w, sz.h)
				h.send(tea.KeyPressMsg{Code: '?', Text: "?"})
				golden.Assert(t, h.screen(), "help-"+v+"-"+sz.name+".golden")
			})
		}
	}
}

func TestProjectsGoldens(t *testing.T) {
	for _, sz := range []struct {
		name string
		w, h int
	}{{"80x24", 80, 24}, {"200x50", 200, 50}} {
		t.Run(sz.name, func(t *testing.T) {
			h := newHarness(t, fake.New(), nil)
			h.listLoaded()
			h.resize(sz.w, sz.h)
			golden.Assert(t, h.screen(), "projects-"+sz.name+".golden")
		})
	}
}

func TestHelpScrollIsBounded(t *testing.T) {
	h := newHarness(t, fake.New(), nil)
	h.loaded()
	h.press("?")
	last := len(h.m.helpContent()) - h.m.helpRows(h.m.h)
	for range 60 {
		h.press("j")
	}
	assert.Equal(t, h.m.helpOff, max(0, last))
	h.press("k")
	assert.Equal(t, h.m.helpOff, max(0, last)-1, "one k scrolls back at once")
	for range 60 {
		h.press("k")
	}
	assert.Equal(t, h.m.helpOff, 0)
}

func TestOverlayKeepsTheBorderAlignedOverWideRunes(t *testing.T) {
	base := []string{strings.Repeat("日本語", 10), strings.Repeat("日本語", 10)}
	for x := 1; x < 6; x++ {
		out := overlay(base, []string{"[box]"}, x, 1, 60)
		for _, l := range out {
			assert.Equal(t, ansi.StringWidth(l), 60, "x=%d %q", x, l)
		}
		assert.Assert(t, strings.Contains(out[1], "[box]"))
	}
}
