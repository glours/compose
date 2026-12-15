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

package tui

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"gotest.tools/v3/assert"

	"github.com/docker/compose/v5/internal/tui/client"
)

func TestPaletteListsEveryAvailableVerbWithItsExactCommand(t *testing.T) {
	m, _ := shopModel(t, 120, 40)
	press(m, "space") // api marked
	press(m, ":")
	assert.Assert(t, m.palette != nil)
	f := frame(m)
	for _, want := range []string{
		"$ docker compose up -d", "$ docker compose stop api", "$ docker compose start api", "$ docker compose restart api",
		"$ docker compose down", "$ docker compose watch", "$ docker compose ls -a", "$ docker compose logs -f api",
	} {
		assert.Assert(t, strings.Contains(f, want), "%q missing in\n%s", want, f)
	}
}

func TestPaletteRunsByLetterLikeTheDashboardKey(t *testing.T) {
	m, f := shopModel(t, 120, 40)
	press(m, ":")
	cmd := press(m, "s")
	assert.Assert(t, m.palette == nil)
	assert.Equal(t, lastCmdline(m), "docker compose stop api")
	step(m, cmd)
	waitCalls(t, f, 1)
	assert.DeepEqual(t, f.Calls()[0], "stop [api]")
}

func TestPaletteEnterRunsTheHighlightedRowAndRemembersIt(t *testing.T) {
	m, _ := shopModel(t, 120, 40)
	press(m, ":", "j") // the first row is help; the next is the first verb
	rows := m.paletteRows()
	press(m, "enter")
	assert.Equal(t, m.palLast, rows[1].Letter)
	press(m, "esc") // whatever the verb opened
	m.dialog, m.showHelp = nil, false
	press(m, ":")
	assert.Equal(t, m.paletteRows()[m.palette.cursor].Letter, rows[1].Letter, "the palette opens on the last verb run")
}

func TestPaletteHelpRow(t *testing.T) {
	m, _ := shopModel(t, 120, 40)
	press(m, ":", "?")
	assert.Assert(t, m.showHelp && m.palette == nil)
}

func TestPaletteFilter(t *testing.T) {
	m, _ := shopModel(t, 120, 40)
	press(m, ":", "/", "r", "e", "s")
	assert.Assert(t, m.palette.filtering, "letters are text while filtering")
	assert.Assert(t, press(m, "q") == nil && m.palette.filter == "resq", "q is text here, it does not quit")
	press(m, "backspace")
	rows := m.paletteRows()
	var titles []string
	for _, r := range rows {
		titles = append(titles, r.Title)
	}
	assert.DeepEqual(t, titles, []string{"restart"})
	press(m, "backspace", "backspace", "backspace", "x", "enter")
	assert.Equal(t, len(m.paletteRows()), 0, "x matches nothing")
	press(m, "esc")
	assert.Assert(t, m.palette != nil && m.palette.filter == "")
	press(m, "esc")
	assert.Assert(t, m.palette == nil)
}

func TestPaletteReadOnlyHidesMutatingVerbs(t *testing.T) {
	m, _ := shopModelOpts(t, 120, 40, Options{ReadOnly: true})
	press(m, ":")
	for _, r := range m.paletteRows() {
		v, ok := client.Find(r.Verb)
		assert.Assert(t, r.Verb == "" || (ok && !v.Mutates()), "%s is shown in read-only mode", r.Title)
	}
	assert.Assert(t, press(m, "U") == nil) // not a row: ignored
	assert.Equal(t, len(m.ops), 0)
}

// TestPaletteLettersAreTheDashboardKeys: same key, same verb (criterion 7).
func TestPaletteLettersAreTheDashboardKeys(t *testing.T) {
	m, _ := shopModel(t, 120, 40)
	k := m.keys
	byVerb := map[string]string{
		"up": k.UpAll.Keys()[0], "down": k.DownAll.Keys()[0], "stop": k.Stop.Keys()[0], "start": k.Start.Keys()[0],
		"restart": k.Restart.Keys()[0], "watch": k.Watch.Keys()[0], "ls": k.Projects.Keys()[0], "logs": k.LogsTab.Keys()[0],
	}
	seen := map[string]string{}
	for _, v := range client.Verbs {
		if !v.Available || v.Letter == "" {
			continue
		}
		if want, ok := byVerb[v.Path]; ok {
			assert.Equal(t, v.Letter, want, v.Path)
		}
		assert.Equal(t, seen[v.Letter], "", "letter %q is used by %s and %s", v.Letter, seen[v.Letter], v.Path)
		seen[v.Letter] = v.Path
	}
	assert.Equal(t, seen["?"], "", "? is the help row")
}

func TestPaletteScrollsWithManyRows(t *testing.T) {
	m, _ := shopModel(t, 80, 24)
	press(m, ":")
	press(m, "G") // no such key in the palette: ignored
	for range 30 {
		press(m, "j")
	}
	rows := m.paletteRows()
	assert.Equal(t, m.palette.cursor, len(rows)-1)
	lines := strings.Split(frame(m), "\n")
	assert.Equal(t, len(lines), 24)
	assert.Assert(t, slices.ContainsFunc(lines, func(l string) bool { return strings.Contains(l, rows[len(rows)-1].Title) }))
}

func TestPaletteClosesOnResizeBelowTheMinimum(t *testing.T) {
	m, _ := shopModel(t, 80, 24)
	press(m, ":")
	send(m, windowSize(79, 23))
	assert.Assert(t, m.palette == nil)
}

func TestGoldenPalette(t *testing.T) {
	for _, sz := range [][2]int{{80, 24}, {200, 50}} {
		t.Run(fmt.Sprintf("%dx%d", sz[0], sz[1]), func(t *testing.T) {
			m, _ := shopModel(t, sz[0], sz[1])
			press(m, "space", ":")
			goldenFrame(t, m)
		})
	}
}

func TestPaletteKeysQuitAndCtrlC(t *testing.T) {
	m, _ := shopModel(t, 120, 40)
	press(m, ":")
	assert.Assert(t, press(m, "q") != nil, "q quits from the palette list")
	m, _ = shopModel(t, 120, 40)
	press(m, ":", "/", "a")
	assert.Assert(t, press(m, "ctrl+c") != nil, "ctrl+c quits even while typing a filter")
}

func TestPaletteAndHelpNeverCoexist(t *testing.T) {
	m, _ := shopModel(t, 120, 40)
	press(m, ":", "?")
	assert.Assert(t, m.showHelp && m.palette == nil)
	press(m, ":")
	assert.Assert(t, m.palette == nil, "the palette does not open over the help")
}

func TestEveryPaletteRowHasAHandler(t *testing.T) {
	m, _ := shopModel(t, 120, 40)
	for _, r := range m.paletteRows() {
		m, _ := shopModel(t, 120, 40)
		press(m, ":", r.Letter)
		for _, a := range m.activity {
			assert.Assert(t, !strings.Contains(a.Text, "not available from the palette"), "%s has no handler", r.Title)
		}
	}
}

func TestMutatesMatchesTheReadOnlyList(t *testing.T) {
	for _, p := range []string{"up", "down", "stop", "start", "restart", "watch", "kill", "rm"} {
		v, ok := client.Find(p)
		assert.Assert(t, ok, p)
		assert.Assert(t, v.Mutates(), p)
	}
	for _, p := range []string{"ls", "logs", "ps", "config", "images"} {
		v, ok := client.Find(p)
		assert.Assert(t, ok, p)
		assert.Assert(t, !v.Mutates(), p)
	}
}
