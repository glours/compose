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

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/docker/compose/v5/internal/tui/client"
	"github.com/docker/compose/v5/internal/tui/theme"
)

// paletteState is the command palette: every verb the Deck can run, each with
// the exact command line it would run for the current targets. It is generic:
// the rows come from client.Verbs, so a verb that gains a Letter shows up here.
type paletteState struct {
	cursor    int
	filter    string
	filtering bool
	last      string // the letter of the verb run last: the cursor opens on it
}

// paletteRow is one line of the palette.
type paletteRow struct {
	Letter string
	Title  string
	Cmd    string
	Verb   string // the command path ("" for the help row)
}

func (r paletteRow) cmdText() string {
	if r.Verb == "" {
		return r.Cmd
	}
	return "$ " + r.Cmd
}

// openPalette shows the palette, with the cursor on the verb run last.
func (m *Model) openPalette() tea.Cmd {
	p := &paletteState{last: m.palLast}
	for i, r := range m.paletteRows() {
		if r.Letter == m.palLast {
			p.cursor = i
		}
	}
	m.palette = p
	return nil
}

// paletteOrder puts the verbs of everyday use first; the others follow in the
// order of the table.
var paletteOrder = []string{"up", "stop", "start", "restart", "down", "watch", "logs", "ls"}

// paletteRows are the rows to show: the help row, then the verbs that can run
// now, minus those read-only mode hides, filtered by what was typed.
func (m *Model) paletteRows() []paletteRow {
	rows := []paletteRow{{Letter: "?", Title: "help", Cmd: "the keys of this screen"}}
	verbs := slices.Clone(client.Verbs)
	rank := func(v client.Verb) int {
		if i := slices.Index(paletteOrder, v.Path); i >= 0 {
			return i
		}
		return len(paletteOrder)
	}
	slices.SortStableFunc(verbs, func(a, b client.Verb) int { return rank(a) - rank(b) })
	for _, v := range verbs {
		if !v.Available || v.Letter == "" || (m.opts.ReadOnly && v.Mutates()) {
			continue
		}
		rows = append(rows, paletteRow{Letter: v.Letter, Title: strings.TrimPrefix(v.Path, "alpha "), Cmd: m.verbCmdline(v.Path), Verb: v.Path})
	}
	if f := strings.ToLower(m.palette.filterText()); f != "" {
		rows = slices.DeleteFunc(rows, func(r paletteRow) bool {
			return !strings.Contains(strings.ToLower(r.Title+" "+r.Cmd), f)
		})
	}
	return rows
}

func (p *paletteState) filterText() string {
	if p == nil {
		return ""
	}
	return p.filter
}

// verbCmdline is the command line a verb runs for the current targets.
func (m *Model) verbCmdline(path string) string {
	targets := joinNames(m.targets())
	with := func(s string) string { return strings.TrimSpace(s + " " + targets) }
	switch path {
	case "up":
		return "docker compose up -d"
	case "down":
		return "docker compose down"
	case "stop", "start", "restart":
		return with("docker compose " + path)
	case "watch":
		return "docker compose watch"
	case "logs":
		return with("docker compose logs -f")
	case "ls":
		return "docker compose ls -a"
	}
	return "docker compose " + path
}

// onPaletteKey handles the keys of the palette, which swallows all of them.
func (m *Model) onPaletteKey(msg tea.KeyPressMsg) tea.Cmd {
	p := m.palette
	k := m.keys
	if p.filtering {
		switch {
		case key.Matches(msg, k.Cancel) && msg.String() == "esc":
			p.filtering, p.filter, p.cursor = false, "", 0
		case msg.String() == "enter":
			p.filtering = false
		case msg.String() == "backspace":
			if r := []rune(p.filter); len(r) > 0 {
				p.filter = string(r[:len(r)-1])
			}
			p.cursor = 0
		case msg.Text != "":
			p.filter += msg.Text
			p.cursor = 0
		}
		return nil
	}
	rows := m.paletteRows()
	switch {
	case msg.String() == "esc" && p.filter != "":
		p.filter, p.cursor = "", 0
	case msg.String() == "esc" || key.Matches(msg, k.Palette):
		m.palette = nil
	case key.Matches(msg, k.Down):
		p.cursor = min(p.cursor+1, max(len(rows)-1, 0))
	case key.Matches(msg, k.Up):
		p.cursor = max(p.cursor-1, 0)
	case msg.String() == "/":
		p.filtering = true
	case msg.String() == "enter":
		if p.cursor < len(rows) {
			return m.runPalette(rows[p.cursor])
		}
	default:
		for _, r := range rows {
			if msg.Text == r.Letter {
				return m.runPalette(r)
			}
		}
	}
	return nil
}

// runPalette closes the palette and runs the row, the way its dashboard key
// does: the palette adds no behaviour of its own.
func (m *Model) runPalette(r paletteRow) tea.Cmd {
	m.palette = nil
	m.palLast = r.Letter
	switch r.Verb {
	case "":
		m.showHelp = true
	case "up":
		return m.up(nil)
	case "down":
		return m.openDown()
	case "stop":
		return m.stopTargets()
	case "start":
		return m.start(m.targets())
	case "restart":
		return m.restart()
	case "watch":
		return m.toggleWatch()
	case "ls":
		if m.hub != nil {
			m.screen = screenProjects
			m.proj.loaded = false
			return m.listProjectsCmd()
		}
		m.pushActivity(activity{At: m.now, Verb: "ls", Status: client.OpWarning, Text: "no engine access to list projects"})
	case "logs":
		m.tab, m.focus = tabLogs, paneLogs
	default:
		m.pushActivity(activity{At: m.now, Verb: r.Verb, Status: client.OpWarning, Text: "not available from the palette yet"})
	}
	return nil
}

// paletteView renders the palette as a panel of at most w columns.
func (m *Model) paletteView(w, h int) []string {
	width := min(w-4, 76)
	pen := m.th.On(theme.Raised)
	rows := m.paletteRows()
	p := m.palette
	room := max(min(len(rows), h-9), 1)
	start := 0
	if p.cursor >= room {
		start = p.cursor - room + 1
	}
	inner := width - 4
	lines := []string{""}
	for i := start; i < len(rows) && i < start+room; i++ {
		r := rows[i]
		rp := pen
		cur := pen.Sp(1)
		if i == p.cursor {
			rp = m.th.On(theme.Focus)
			cur = rp.Bold(theme.Accent, m.pick("▌", ">"))
		}
		line := cur + m.th.Keycap(r.Letter) + rp.Sp(1) + rp.Bold(theme.Fg, padTo(r.Title, 9)) + rp.Sp(1) + rp.Text(theme.Sub, m.trunc(r.cmdText(), inner-16))
		lines = append(lines, rp.Pad(line, inner))
	}
	if len(rows) == 0 {
		lines = append(lines, pen.Text(theme.Muted, " nothing matches"))
	}
	more := ""
	if len(rows) > room {
		more = fmt.Sprintf("%d of %d", p.cursor+1, len(rows))
	}
	lines = append(lines, "")
	hint := m.th.Keycap("⏎") + pen.Text(theme.Sub, "run") + pen.Sp(1) + m.th.Keycap("/") + pen.Text(theme.Sub, "filter") + pen.Sp(1) + m.th.Keycap("esc") + pen.Text(theme.Sub, "close")
	if p.filtering || p.filter != "" {
		hint = pen.Text(theme.Accent, "/ "+p.filter+m.pick("▏", "_"))
	}
	lines = append(lines, hint)
	return strings.Split(m.panel(panelSpec{
		title: pen.Bold(theme.Fg, "Commands"), right: pen.Text(theme.Muted, more), lines: lines, w: width, h: len(lines) + 2, pad: 1, focus: true, surface: theme.Raised,
	}), "\n")
}
