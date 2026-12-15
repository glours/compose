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
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/exp/teatest/v2"
	"gotest.tools/v3/assert"
	"gotest.tools/v3/golden"

	cc "github.com/docker/compose/v5/internal/tui/composeclient"
	"github.com/docker/compose/v5/internal/tui/composeclient/fake"
)

// zoneText is what is drawn under a zone.
func zoneText(lines []string, z hit) string {
	return ansi.Cut(lines[z.y], z.x, z.x+z.w)
}

// zonedFrame is the screen with its zones scanned: the clean lines and the zones.
func zonedFrame(m Model) ([]string, []hit) {
	m.zones = true
	clean, hits := scanZones(m.frame())
	return strings.Split(ansi.Strip(clean), "\n"), hits
}

// zoneNamed is the zone whose id is id.
func zoneNamed(t *testing.T, m Model, id string) hit {
	t.Helper()
	lines, hits := zonedFrame(m)
	for _, z := range hits {
		if z.id == id {
			return z
		}
	}
	t.Fatalf("no zone %q on the screen:\n%s", id, strings.Join(lines, "\n"))
	return hit{}
}

// zoneWith is the zone whose text contains text, among the zones of a kind ("k:", "r:s:"…).
func zoneWith(t *testing.T, m Model, prefix, text string) hit {
	t.Helper()
	lines, hits := zonedFrame(m)
	for _, z := range hits {
		if strings.HasPrefix(z.id, prefix) && strings.Contains(zoneText(lines, z), text) {
			return z
		}
	}
	t.Fatalf("no %q zone with %q:\n%s", prefix, text, strings.Join(lines, "\n"))
	return hit{}
}

func (h *harness) clickAt(x, y int) {
	h.send(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
}

// clickZone clicks on the middle of a zone.
func (h *harness) clickZone(z hit) { h.clickAt(z.x+z.w/2, z.y) }

func (h *harness) wheel(button tea.MouseButton) {
	h.send(tea.MouseWheelMsg{X: 10, Y: 10, Button: button})
}

func TestTheFrameShownHasNoMarkersAndTheSameCellsAsTheZonedOne(t *testing.T) {
	h := newHarness(t, fake.New(), nil)
	h.loaded()
	for _, size := range [][2]int{{80, 24}, {120, 30}, {200, 50}} {
		h.resize(size[0], size[1])
		for _, open := range []string{"", "?", ":", "ctrl+d"} {
			if open != "" {
				h.press(open)
			}
			shown := h.m.View().Content
			assert.Assert(t, !strings.Contains(shown, "\x1b_z"), "%v %q", size, open)
			zoned := h.m
			zoned.zones = true
			clean, _ := scanZones(zoned.frame())
			assert.Equal(t, clean, shown, "%v %q: the zones change nothing that is drawn", size, open)
			lines := strings.Split(shown, "\n")
			assert.Equal(t, len(lines), size[1])
			for _, l := range lines {
				assert.Equal(t, ansi.StringWidth(l), size[0])
			}
			if open != "" {
				h.press("esc")
			}
		}
	}
}

func TestEveryZoneIsInsideTheFrameAndOnWhatItNames(t *testing.T) {
	h := newHarness(t, fake.New(), nil)
	h.loaded()
	for _, size := range [][2]int{{80, 24}, {120, 30}, {200, 50}} {
		h.resize(size[0], size[1])
		lines, hits := zonedFrame(h.m)
		assert.Assert(t, len(hits) > 0)
		names := map[int]string{}
		for i, r := range h.m.serviceRows() {
			names[i] = r.Name
		}
		for _, z := range hits {
			assert.Assert(t, z.x >= 0 && z.w > 0 && z.x+z.w <= size[0] && z.y >= 0 && z.y < size[1], "%v %+v", size, z)
			text := zoneText(lines, z)
			if !strings.HasPrefix(z.id, "g:") { // the gutter is the blank margin of a row
				assert.Assert(t, strings.TrimSpace(text) != "", "%v %+v is blank", size, z)
			}
			if strings.HasPrefix(z.id, "r:s:") {
				i := int(z.id[len("r:s:")] - '0')
				assert.Assert(t, strings.Contains(text, names[i]), "%v row %d: %q", size, i, text)
			}
		}
	}
}

func TestZonesFollowTheLayoutAfterAResize(t *testing.T) {
	h := newHarness(t, fake.New(), nil)
	h.loaded()
	h.resize(200, 50)
	lowest := func() hit { // the banner has a restart keycap too: the footer is the lowest
		lines, hits := zonedFrame(h.m)
		var z hit
		for _, c := range hits {
			if strings.HasPrefix(c.id, "k:") && strings.Contains(zoneText(lines, c), "restart") && c.y >= z.y {
				z = c
			}
		}
		return z
	}
	assert.Assert(t, lowest().y > 24, "the footer is at the bottom of a tall terminal")
	h.resize(80, 24)
	narrow := lowest()
	assert.Assert(t, narrow.y < 24)
	h.clickZone(narrow) // the old coordinates would miss
	h.until("restart ran", func(m Model) bool { return len(h.fake.Actions()) == 1 })
}

func TestOnlyWhatIsDrawnCanBeClicked(t *testing.T) {
	h := newHarness(t, fake.New(), ReadOnlyOff)
	h.loaded()
	before := h.m.svcCur.Row
	h.clickAt(0, 0) // the margin of the header
	h.clickAt(79, 12)
	assert.Equal(t, h.m.svcCur.Row, before)
	assert.Equal(t, len(h.m.ops), 0)
	h.clickAt(500, 500)
	h.send(tea.MouseClickMsg{X: -1, Y: -1, Button: tea.MouseLeft})
	assert.Equal(t, h.m.svcCur.Row, before)
	assert.Equal(t, len(h.m.ops), 0)
	assert.Equal(t, h.m.view(), viewServices)
}

// ReadOnlyOff is the default options; it only says so in the test.
func ReadOnlyOff(*Options) {}

func TestAFooterKeycapDoesWhatItsKeyDoes(t *testing.T) {
	f := fake.New()
	h := newHarness(t, f, nil)
	h.loaded()
	h.goToService("worker")
	h.clickZone(zoneWith(t, h.m, "k:", "restart"))
	h.until("restart ran", func(m Model) bool { return len(f.Actions()) == 1 })
	assert.Equal(t, f.Actions()[0].Services[0], "worker")
	h.clickZone(zoneWith(t, h.m, "k:", "logs"))
	assert.Equal(t, h.m.view(), viewLogs)
	h.clickZone(zoneWith(t, h.m, "k:", "back"))
	assert.Equal(t, h.m.view(), viewServices)
}

func TestAClickIsRefusedInReadOnlyModeLikeTheKey(t *testing.T) {
	f := fake.New()
	h := newHarness(t, f, func(o *Options) { o.ReadOnly = true })
	h.loaded()
	_, hits := zonedFrame(h.m)
	for _, z := range hits {
		assert.Assert(t, z.id != "k:r" && z.id != "k:ctrl+d" && z.id != "k:u", "a read-only footer has no %s", z.id)
	}
	// the keys themselves are refused, so a click that names one is too
	for _, key := range []string{"r", "u", "U", "s", "S", "ctrl+d", "b", "t"} {
		next, _ := h.m.resolve("k:"+key, false)
		assert.Equal(t, len(next.ops), 0, key)
		assert.Assert(t, next.dlg == nil, key)
	}
	assert.Equal(t, len(f.Actions()), 0)
}

func TestClickingRowsSelectsAndADoubleClickOpens(t *testing.T) {
	now := time.Unix(1000, 0)
	h := newHarness(t, fake.New(), func(o *Options) { o.Clock = func() time.Time { return now } })
	h.listLoaded()
	row := zoneNamed(t, h.m, "r:p:0")
	h.clickZone(row)
	assert.Equal(t, h.m.view(), viewProjects, "one click only selects")
	now = now.Add(doubleClick + time.Millisecond)
	h.clickZone(row)
	assert.Equal(t, h.m.view(), viewProjects, "a slow second click is a first one")
	now = now.Add(doubleClick / 2)
	h.clickZone(row)
	h.until("services", func(m Model) bool { return m.view() == viewServices && m.loaded })
	// services: a click selects, a double click opens the logs
	third := zoneNamed(t, h.m, "r:s:2")
	h.clickZone(third)
	assert.Equal(t, h.m.svcCur.Row, 2)
	assert.Equal(t, h.m.view(), viewServices)
	h.clickZone(zoneNamed(t, h.m, "r:s:1"))
	assert.Equal(t, h.m.svcCur.Row, 1, "another row is another click")
	h.clickZone(zoneNamed(t, h.m, "r:s:1"))
	assert.Equal(t, h.m.view(), viewLogs)
}

func TestTheGutterMarksAndTheCrumbsGoBack(t *testing.T) {
	h := newHarness(t, fake.New(), nil)
	h.loaded()
	h.clickZone(zoneNamed(t, h.m, "g:2"))
	assert.Equal(t, h.m.svcCur.Row, 2)
	assert.Equal(t, len(h.m.marks), 1)
	h.clickZone(zoneWith(t, h.m, "k:", "logs"))
	assert.Equal(t, h.m.view(), viewLogs)
	h.clickZone(zoneNamed(t, h.m, "c:0"))
	assert.Equal(t, h.m.view(), viewProjects, "the first crumb goes back to the list, whatever it takes")
}

func TestTheWheelScrollsTheViewUnderIt(t *testing.T) {
	h := newHarness(t, fake.New(), nil)
	h.loaded()
	h.wheel(tea.MouseWheelDown)
	assert.Equal(t, h.m.svcCur.Row, wheelRows)
	h.wheel(tea.MouseWheelDown)
	h.wheel(tea.MouseWheelDown)
	assert.Equal(t, h.m.svcCur.Row, len(h.m.serviceRows())-1, "it stops at the last row")
	h.wheel(tea.MouseWheelUp)
	assert.Equal(t, h.m.svcCur.Row, len(h.m.serviceRows())-1-wheelRows)
	h.press("?")
	off := h.m.helpOff
	h.wheel(tea.MouseWheelDown)
	assert.Assert(t, h.m.helpOff > off, "the help scrolls")
	assert.Equal(t, h.m.svcCur.Row, len(h.m.serviceRows())-1-wheelRows, "and not what is behind it")
}

func TestAClickOutsideABoxClosesItAndInsideDoesNot(t *testing.T) {
	f := fake.New()
	h := newHarness(t, f, nil)
	h.loaded()
	for _, open := range []string{"?", ":", "ctrl+d"} {
		h.press(open)
		h.clickAt(0, 1) // outside every box
		assert.Assert(t, !h.m.help && h.m.pal == nil && h.m.dlg == nil, "%q closes", open)
		h.press(open)
		lines, hits := zonedFrame(h.m)
		var box hit
		for _, z := range hits {
			if z.id == "n" {
				box = z
			}
		}
		assert.Assert(t, box.w > 0, "%q: %s", open, strings.Join(lines, "\n"))
		h.clickAt(box.x+1, box.y) // the border of the box itself
		assert.Assert(t, h.m.help || h.m.pal != nil || h.m.dlg != nil, "%q stays", open)
		h.press("esc")
	}
	assert.Equal(t, len(f.Actions()), 0)
}

func TestTheDialogHasButtons(t *testing.T) {
	f := fake.New()
	now := time.Unix(1000, 0) // the clock stands still: the dialog stays unarmed until it is moved
	h := newHarness(t, f, func(o *Options) { o.Clock = func() time.Time { return now } })
	h.loaded()
	h.press("ctrl+d")
	h.clickZone(zoneNamed(t, h.m, "k:v"))
	assert.Assert(t, h.m.dlg.down.Volumes, "volumes toggled")
	h.clickZone(zoneNamed(t, h.m, "k:o"))
	assert.Assert(t, h.m.dlg.down.RemoveOrphans)
	assert.Assert(t, strings.Contains(h.screen(), "wait…"), "deleting volumes waits before it can be confirmed")
	h.clickZone(zoneNamed(t, h.m, "k:y")) // the keycap of the footer is the key: too early
	assert.Assert(t, h.m.dlg != nil)
	assert.Equal(t, len(f.Actions()), 0)
	h.clickZone(zoneNamed(t, h.m, "k:esc"))
	assert.Assert(t, h.m.dlg == nil)
	assert.Equal(t, len(f.Actions()), 0)
	h.press("ctrl+d")
	now = now.Add(time.Hour)
	h.clickZone(zoneNamed(t, h.m, "k:y"))
	h.until("down ran", func(m Model) bool { return len(f.Actions()) == 1 })
}

func TestTheCommandLineSuggestionsAreClickable(t *testing.T) {
	f := fake.New()
	h := newHarness(t, f, nil)
	h.loaded()
	h.press(":")
	h.typeLine("re")
	z := zoneWith(t, h.m, "r:c:", "restart")
	h.clickZone(z)
	assert.Equal(t, h.m.pal.sel, int(z.id[len("r:c:")]-'0'))
	h.clickZone(z) // a second click is a double click: enter completes the name
	assert.Assert(t, strings.HasPrefix(h.m.pal.text, "restart"), h.m.pal.text)
	assert.Equal(t, len(f.Actions()), 0, "a name is not a command yet")
}

func TestMTurnsTheMouseOffAndOn(t *testing.T) {
	h := newHarness(t, fake.New(), nil)
	h.loaded()
	assert.Equal(t, h.m.View().MouseMode, tea.MouseModeCellMotion)
	h.press("M")
	assert.Equal(t, h.m.View().MouseMode, tea.MouseModeNone)
	assert.Assert(t, strings.Contains(h.screen(), "MOUSE OFF"))
	row := h.m.svcCur.Row
	h.wheel(tea.MouseWheelDown)
	h.clickAt(5, 5)
	assert.Equal(t, h.m.svcCur.Row, row, "a mouse that is off does nothing")
	h.press("M")
	assert.Equal(t, h.m.View().MouseMode, tea.MouseModeCellMotion)
	assert.Assert(t, !strings.Contains(h.screen(), "MOUSE OFF"))
}

func TestTheMouseIsIgnoredWhenTheTerminalIsTooSmall(t *testing.T) {
	h := newHarness(t, fake.New(), nil)
	h.loaded()
	h.resize(79, 24)
	row := h.m.svcCur.Row
	h.wheel(tea.MouseWheelDown)
	h.clickAt(5, 5)
	assert.Equal(t, h.m.svcCur.Row, row)
}

func TestSyntheticKeysAreTheKeysOfTheBindings(t *testing.T) {
	for _, b := range bindings {
		for _, k := range b.Keys {
			if k == " " {
				continue // the alias of space
			}
			assert.Equal(t, synthKey(k).String(), k, "binding key %q", k)
		}
		if b.Cap != "" {
			assert.Equal(t, synthKey(capKey(b)).String() != "", true, b.Cap)
		}
	}
	for _, k := range []string{"enter", "esc", "tab", "y", "ctrl+d", "down", "pgup"} {
		assert.Equal(t, synthKey(k).String(), k)
	}
	assert.Assert(t, lookupSpace(), "space marks")
}

func lookupSpace() bool {
	b, ok := lookup(viewServices, synthKey("space").String())
	return ok && b.ID == actMark
}

func TestEveryKeycapOfTheFooterPressesTheBindingItShows(t *testing.T) {
	for _, v := range []viewID{viewProjects, viewServices, viewLogs, viewBrowse} {
		for _, b := range viewBindings(v, false) {
			if b.Cap == "" {
				continue
			}
			got, ok := lookup(v, capKey(b))
			assert.Assert(t, ok && got.ID == b.ID, "view %d: the keycap %q presses %q", v, b.Cap, capKey(b))
		}
	}
}

// every region of every screen, clicked once and twice on a read-only model, starts nothing.
func TestNoClickMutatesInReadOnlyMode(t *testing.T) {
	for _, size := range [][2]int{{80, 24}, {200, 50}} {
		h := newHarness(t, fake.New(), func(o *Options) { o.ReadOnly = true })
		h.listLoaded()
		h.resize(size[0], size[1])
		screens := map[string]Model{"projects": h.m}
		h.send(named["enter"])
		h.until("services", func(m Model) bool { return m.loaded && m.hasProject })
		screens["services"] = h.m
		h.press("space")
		screens["marked"] = h.m
		for _, open := range []string{"?", ":"} {
			h.press(open)
			screens[open] = h.m
			h.press("esc")
		}
		h.press("l")
		screens["logs"] = h.m
		h.press("esc")
		for name, m := range screens {
			_, hits := zonedFrame(m)
			assert.Assert(t, len(hits) > 0, name)
			for _, z := range hits {
				for _, double := range []bool{false, true} {
					next, _ := m.clickAt(z.x+z.w/2, z.y)
					if double {
						next, _ = next.clickAt(z.x+z.w/2, z.y)
					}
					assert.Equal(t, len(next.ops), 0, "%s %v %s %v", name, size, z.id, double)
					assert.Assert(t, next.dlg == nil, "%s %v %s", name, size, z.id)
				}
			}
		}
	}
}

func TestTheSameSweepStartsThingsWhenNotReadOnly(t *testing.T) {
	h := newHarness(t, fake.New(), nil)
	h.loaded()
	started := false
	_, hits := zonedFrame(h.m)
	for _, z := range hits {
		next, _ := h.m.clickAt(z.x+z.w/2, z.y)
		started = started || len(next.ops) > 0 || next.dlg != nil
	}
	assert.Assert(t, started, "the sweep is not vacuous")
}

func TestTheFilePickerRowsAreClickable(t *testing.T) {
	h := browser(t)
	lines, hits := zonedFrame(h.m)
	var rows []hit
	for _, z := range hits {
		if strings.HasPrefix(z.id, "r:f:") {
			rows = append(rows, z)
		}
	}
	assert.Assert(t, len(rows) >= 2, strings.Join(lines, "\n"))
	last := rows[len(rows)-1]
	want := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(zoneText(lines, last)), h.m.th.Cursor()))
	h.clickZone(last)
	assert.Assert(t, strings.Contains(want, filepath.Base(h.m.browse.pk.HighlightedPath())), "clicked %q, the picker is on %q", want, h.m.browse.pk.HighlightedPath())
	first := rows[0]
	h.clickZone(first)
	lines, _ = zonedFrame(h.m)
	assert.Assert(t, strings.Contains(zoneText(lines, first), h.m.th.Cursor()), "the first row is selected: %q", zoneText(lines, first))
	// a double click on a directory goes into it
	h.clickZone(first)
	h.clickZone(first)
	h.until("in src", func(m Model) bool { return m.browse.want == h.real("/src/shop/src") })
}

func TestTheBrowserCanBeOpenedAndLeftWithTheMouse(t *testing.T) {
	h := newBrowseHarness(t)
	h.clickZone(zoneWith(t, h.m, "k:", "browse"))
	h.inDir("/src/shop")
	h.clickZone(zoneNamed(t, h.m, "c:0")) // the crumb "projects"
	assert.Equal(t, h.m.view(), viewProjects)
	h.clickZone(zoneWith(t, h.m, "k:", "browse"))
	h.inDir("/src/shop")
	h.clickZone(zoneWith(t, h.m, "k:", "open this directory"))
	h.until("opening", func(m Model) bool { return strings.HasPrefix(m.flash.Text, "opening ") || m.view() == viewServices })
}

func TestNoClickMutatesInTheBrowserInReadOnlyMode(t *testing.T) {
	root, f, opts := browseEnv(t)
	h := newHarness(t, f, func(o *Options) { opts(o); o.ReadOnly = true })
	h.root = root
	h.listLoaded()
	h.press("o")
	h.inDir("/src/shop")
	_, hits := zonedFrame(h.m)
	assert.Assert(t, len(hits) > 0)
	for _, z := range hits {
		next, _ := h.m.clickAt(z.x+z.w/2, z.y)
		next, _ = next.clickAt(z.x+z.w/2, z.y)
		assert.Equal(t, len(next.ops), 0, z.id)
	}
	assert.Equal(t, len(f.Actions()), 0)
}

// rowCoordinates are where the service row i is on a harness-sized screen, for a program of the same size.
func rowCoordinates(t *testing.T, w, hh, i int) (x, y int, name string) {
	t.Helper()
	h := newHarness(t, fake.New(), nil)
	h.loaded()
	h.until("containers", func(m Model) bool { return len(m.containers) > 0 })
	h.resize(w, hh)
	z := zoneNamed(t, h.m, "r:s:"+strconv.Itoa(i))
	return z.x + z.w/2, z.y, h.m.serviceRows()[i].Name
}

// waitActions is whether the client has been asked for n actions within a few seconds.
func waitActions(f *fake.Client, n int) bool {
	for range 500 {
		if len(f.Actions()) >= n {
			return true
		}
		time.Sleep(10 * time.Millisecond)
	}
	return false
}

func TestProgramMouseAtBothSizes(t *testing.T) {
	for _, size := range [][2]int{{80, 24}, {200, 50}} {
		t.Run(strconv.Itoa(size[0]), func(t *testing.T) {
			x, y, name := rowCoordinates(t, size[0], size[1], 3)
			f := fake.New()
			p := startProgram(t, f)
			p.tm.Send(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
			p.waitFor("(cwd)")
			assert.Assert(t, strings.Contains(p.out.String(), "\x1b[?1002h"), "the program asks the terminal for the mouse")
			p.key("enter")
			p.waitFor("need attention") // the banner is there: the rows are where they will stay
			p.tm.Send(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
			p.tm.Send(tea.MouseMotionMsg{X: 1, Y: 1})
			p.tm.Send(tea.MouseReleaseMsg{X: x, Y: y, Button: tea.MouseLeft})
			p.key("r")
			assert.Assert(t, waitActions(f, 1))
			assert.DeepEqual(t, f.Actions(), []cc.Action{{Verb: cc.VerbRestart, Project: "shop", Services: []string{name}}})
			// a resize in the middle: the next click lands on the new layout
			p.tm.Send(tea.WindowSizeMsg{Width: 80, Height: 24})
			x, y, name = rowCoordinates(t, 80, 24, 5)
			p.tm.Send(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
			p.key("r")
			assert.Assert(t, waitActions(f, 2))
			assert.DeepEqual(t, f.Actions()[1].Services, []string{name})
			p.key("q")
			p.key("q") // twice when a restart is still running
			p.tm.WaitFinished(t, teatest.WithFinalTimeout(5*time.Second))
		})
	}
}

func TestMouseGoldens(t *testing.T) {
	for _, size := range [][2]int{{80, 24}, {200, 50}} {
		h := newHarness(t, fake.New(), nil)
		h.loaded()
		h.resize(size[0], size[1])
		h.clickZone(zoneNamed(t, h.m, "r:s:4"))
		golden.Assert(t, h.screen(), fmt.Sprintf("mouse-services-selected-%dx%d.golden", size[0], size[1]))
		h.press("ctrl+d")
		h.clickZone(zoneNamed(t, h.m, "k:o"))
		golden.Assert(t, h.screen(), fmt.Sprintf("mouse-dialog-%dx%d.golden", size[0], size[1]))
	}
}

func TestTheWheelScrollsTheLogsAndTheSuggestions(t *testing.T) {
	f := fake.New()
	for i := range 100 {
		f.AddLog(cc.LogLine{Container: "shop-api-1", Service: "api", Text: fmt.Sprintf("line %d", i)})
	}
	h := newHarness(t, f, nil)
	h.loaded()
	h.press("l")
	h.until("logs", func(m Model) bool { return m.logs.ring != nil && m.logs.ring.Len() >= 100 })
	assert.Equal(t, h.m.logs.fromEnd, 0)
	h.wheel(tea.MouseWheelUp)
	assert.Equal(t, h.m.logs.fromEnd, wheelRows, "scrolling up pauses and goes back")
	assert.Assert(t, !h.m.logs.follow)
	h.wheel(tea.MouseWheelDown)
	assert.Equal(t, h.m.logs.fromEnd, 0)
	h.press("esc", ":")
	h.wheel(tea.MouseWheelDown)
	assert.Equal(t, h.m.pal.sel, wheelRows, "the wheel chooses a suggestion")
}

func TestAFileNameCannotMoveTheCursorOrForgeAZone(t *testing.T) {
	assert.Equal(t, onlyColours("\x1b[1mdir\x1b[mx\x1b[2Jy\x1b_zsk:q\x1b\\z\x07\r\n"), "\x1b[1mdir\x1b[mxyz")
	h := newBrowseHarness(t)
	evil := "a\x1b[2Jb\x1b_zsk:q\x1b\\c\x1b]0;pwned\x07"
	assert.NilError(t, os.WriteFile(h.real("/src/shop/"+evil), []byte("x"), 0o644))
	h.press("o")
	h.inDir("/src/shop")
	h.until("the file is listed", func(m Model) bool { return strings.Contains(ansi.Strip(m.View().Content), "abc") })
	for _, shown := range []string{h.m.View().Content, h.m.render()} {
		assert.Assert(t, !strings.Contains(shown, "\x1b[2J") && !strings.Contains(shown, "\x1b_z") && !strings.Contains(shown, "\x1b]"), "%q", shown)
	}
	_, hits := zonedFrame(h.m)
	quits := 0
	for _, z := range hits {
		if z.id == "k:q" {
			quits++
		}
	}
	assert.Equal(t, quits, 1, "only the footer quits: the file name forged no zone")
}

// evil is text that tries everything: a forged zone, a cleared screen, a new window title.
const evil = "\x1b_zsk:Z\x1b\\b\x1b_ze\x1b\\\x1b[2J\x1b]0;pwned\x07\x1b_zsk:Z\nsecond line\r"

// evilize appends evil to every string reachable from v (maps are left alone).
func evilize(v reflect.Value) {
	switch v.Kind() {
	case reflect.String:
		if v.CanSet() {
			v.SetString(v.String() + evil)
		}
	case reflect.Pointer:
		if !v.IsNil() {
			evilize(v.Elem())
		}
	case reflect.Struct:
		for i := range v.NumField() {
			evilize(v.Field(i))
		}
	case reflect.Slice:
		for i := range v.Len() {
			evilize(v.Index(i))
		}
	}
}

func TestNoTextFromOutsideCanForgeAZoneOrReachTheTerminal(t *testing.T) {
	h := newHarness(t, fake.New(), nil)
	h.loaded()
	h.until("containers", func(m Model) bool { return len(m.containers) > 0 })
	for _, f := range []any{&h.m.project, &h.m.stacks, &h.m.containers, &h.m.engine.info, &h.m.plan} {
		evilize(reflect.ValueOf(f).Elem())
	}
	if h.m.cwd != nil {
		evilize(reflect.ValueOf(h.m.cwd).Elem())
	}
	for _, size := range [][2]int{{80, 24}, {120, 30}, {200, 50}} {
		h.resize(size[0], size[1])
		for _, open := range []string{"", "?", ":", "ctrl+d", "b"} {
			if open != "" {
				h.press(open)
			}
			shown := h.m.View().Content
			assertCleanFrame(t, shown, size[0], size[1], fmt.Sprintf("%v %q", size, open))
			_, hits := zonedFrame(h.m)
			for _, z := range hits {
				assert.Assert(t, !strings.Contains(z.id, "Z"), "%v %q: forged zone %+v", size, open, z)
			}
			if open != "" {
				h.press("esc")
			}
		}
		h.press("l")
		shown := h.m.View().Content
		assertCleanFrame(t, shown, size[0], size[1], "logs")
		h.press("esc", "esc")
		h.loaded()
	}
}

func TestOnlyColoursKeepsTextAndSGRAndNothingElse(t *testing.T) {
	assert.Equal(t, onlyColours("\x1b[1;38;2;1;2;3mdir\x1b[mx\x1b[2Jy\x1b_zsk:q\x1b\\z\x07\r"), "\x1b[1;38;2;1;2;3mdir\x1b[mxyz")
	for _, evil := range []string{"\x1b[>4;2m", "\x1b[?1049m", "\x1b[$m", "\x9b31m", "\x1b[%m", "\x1b]0;t\x07", "\x1bP1$r\x1b\\"} {
		assert.Equal(t, onlyColours("a"+evil+"b"), "ab", "%q", evil)
	}
}

func TestABannerButtonActsOnTheServiceItNames(t *testing.T) {
	f := fake.New()
	h := newHarness(t, f, nil)
	h.loaded()
	h.until("containers", func(m Model) bool { return len(m.containers) > 0 && m.alertSpec().target > 0 })
	worst := h.m.serviceRows()[h.m.alertSpec().target-1].Name
	h.goToService("db")
	assert.Assert(t, worst != "db")
	_, hits := zonedFrame(h.m)
	var banner hit
	lines, _ := zonedFrame(h.m)
	for _, z := range hits {
		if strings.HasPrefix(z.id, "t:") && strings.Contains(zoneText(lines, z), "restart") {
			banner = z
		}
	}
	assert.Assert(t, banner.w > 0, strings.Join(lines, "\n"))
	h.clickZone(banner)
	h.until("restart ran", func(m Model) bool { return len(f.Actions()) == 1 })
	assert.DeepEqual(t, f.Actions()[0].Services, []string{worst})
	// with marks the keys act on the marks, and the button says no instead of acting on something else
	h.until("done", func(m Model) bool { return m.runningOps() == 0 })
	h.goToService("db")
	h.press("space")
	h.clickZone(banner)
	assert.Assert(t, strings.Contains(h.m.flash.Text, "marked"), h.m.flash.Text)
	assert.Equal(t, len(f.Actions()), 1)
}

func TestEveryRowIsClickableOnItsWholeWidth(t *testing.T) {
	h := newHarness(t, fake.New(), nil)
	h.loaded()
	for _, size := range [][2]int{{80, 24}, {200, 50}} {
		h.resize(size[0], size[1])
		_, hits := zonedFrame(h.m)
		width := map[string]int{}
		for _, z := range hits {
			if strings.HasPrefix(z.id, "r:s:") {
				width[z.id] = z.w
			}
		}
		assert.Assert(t, len(width) > 2)
		for id, w := range width {
			assert.Equal(t, w, width["r:s:0"], "%v %s", size, id)
		}
	}
}

func TestAMarkerWithoutTheTagOfTheProcessIsText(t *testing.T) {
	clean, hits := scanZones("a\x1b_zsk:Z\x1b\\b\x1b_ze\x1b\\c")
	assert.Equal(t, len(hits), 0)
	assert.Assert(t, strings.Contains(clean, "k:Z"))
	_, hits = scanZones("a" + zoneStart + "k:q" + zoneEnd + "bc" + zoneStop + zoneEnd + "d")
	assert.Equal(t, len(hits), 1)
	assert.Equal(t, hits[0], hit{x: 1, y: 0, w: 2, id: "k:q"})
}

// assertCleanFrame: exactly h lines of w cells, and nothing but text and colours in them.
func assertCleanFrame(t *testing.T, frame string, w, h int, what string) {
	t.Helper()
	lines := strings.Split(frame, "\n")
	assert.Equal(t, len(lines), h, "%s: lines", what)
	for i, l := range lines {
		assert.Equal(t, ansi.StringWidth(l), w, "%s: line %d", what, i)
		assert.Equal(t, l, onlyColours(l), "%s: line %d holds more than text and colours", what, i)
	}
}

func TestAFailedOperationBannerActsOnTheServiceThatFailed(t *testing.T) {
	f := fake.New()
	h := newHarness(t, f, nil)
	h.loaded()
	h.until("containers", func(m Model) bool { return len(m.containers) > 0 })
	h.goToService("db")
	h.m.ops = append(h.m.ops, op{Action: cc.Action{Verb: cc.VerbRun, Project: "shop", Services: []string{"worker"}}, Done: true, Err: errors.New("boom")})
	a := h.m.alertSpec()
	assert.Assert(t, a.target > 0)
	assert.Equal(t, h.m.serviceRows()[a.target-1].Name, "worker")
	lines, hits := zonedFrame(h.m)
	var logs hit
	for _, z := range hits {
		if strings.HasPrefix(z.id, "t:") && strings.Contains(zoneText(lines, z), "logs") {
			logs = z
		}
	}
	assert.Assert(t, logs.w > 0, strings.Join(lines, "\n"))
	h.clickZone(logs)
	assert.Equal(t, h.m.view(), viewLogs)
	assert.DeepEqual(t, h.m.logs.targets, []string{"worker"})
}
