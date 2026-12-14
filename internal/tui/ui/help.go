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
	"slices"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/docker/compose/v5/internal/tui/ui/theme"
)

var viewNames = map[viewID]string{viewProjects: "projects", viewServices: "services", viewLogs: "logs", viewBrowse: "open a project"}

// helpContent is the text of the help overlay, generated from the bindings.
func (m Model) helpContent() []string {
	var out []string
	caps := func(b binding) string {
		if b.HelpKeys != "" {
			return keycap(m.th, b.HelpKeys)
		}
		var names []string
		for _, k := range b.Keys {
			names = append(names, keycap(m.th, k))
		}
		return strings.Join(names, " ")
	}
	width := 0
	for _, b := range bindings {
		if b.appliesTo(m.view()) {
			width = max(width, ansi.StringWidth(caps(b)))
		}
	}
	for _, g := range []group{groupAct, groupNav, groupGlobal} {
		out = append(out, m.th.Style(theme.Accent).Bold(true).Render(map[group]string{groupAct: "Actions", groupNav: "Move", groupGlobal: "Anywhere"}[g]))
		for _, b := range viewBindings(m.view(), false) {
			if b.Group != g || b.Help == "" {
				continue
			}
			c := caps(b)
			text := b.Help
			if b.Mutating && m.opts.ReadOnly {
				text = m.th.Style(theme.Muted).Render(text + " (disabled: read-only)")
			}
			out = append(out, c+strings.Repeat(" ", width-ansi.StringWidth(c)+2)+m.th.Style(theme.Sub).Render(text))
		}
		out = append(out, "")
	}
	out = append(out, m.th.Style(theme.Accent).Bold(true).Render("Status"))
	var marks []string
	for _, k := range []theme.Kind{theme.Healthy, theme.Running, theme.Starting, theme.Restarting, theme.Failed, theme.Stopped, theme.Paused, theme.Completed, theme.Inactive, theme.NotCreated} {
		marks = append(marks, m.th.Mark(k)+" "+kindName[k])
	}
	return append(out, strings.Join(marks[:4], "   "), strings.Join(marks[4:8], "   "), strings.Join(marks[8:], "   "))
}

var kindName = map[theme.Kind]string{
	theme.Healthy: "healthy", theme.Running: "running", theme.Starting: "starting", theme.Restarting: "restarting",
	theme.Failed: "failed", theme.Stopped: "stopped", theme.Paused: "paused", theme.NotCreated: "not created",
	theme.Completed: "completed", theme.Inactive: "inactive (profile)",
}

// helpBox is the overlay: a framed, scrollable window on helpContent.
func (m Model) helpBox(screenRows int) (out []string, x, y int) {
	th := m.th
	content := m.helpContent()
	inner := min(m.w-10, 72)
	rows := min(len(content), m.helpRows(screenRows))
	off := max(0, min(m.helpOff, len(content)-rows))
	right := plain(th, theme.Muted, "? or esc closes")
	if off+rows < len(content) {
		right = plain(th, theme.Muted, "j/k scrolls · ") + right
	}
	title := th.Header().Render("keys") + plain(th, theme.Muted, " · "+viewNames[m.view()])
	out = box(th, title, right, content[off:off+rows], inner+4, rows+2, theme.Accent)
	return out, (m.w - inner - 4) / 2, max(0, (screenRows-len(out))/2)
}

// helpRows is the number of content rows the help shows on a screen of that height.
func (m Model) helpRows(screenRows int) int { return max(1, screenRows-6) }

// helpKey handles a key while the help is open: only closing and scrolling act.
func (m Model) helpKey(key string) Model {
	switch key {
	case "?", "esc":
		m.help = false
	case "j", "down":
		m.helpOff++
	case "k", "up":
		m.helpOff--
	case "pgdown":
		m.helpOff += m.helpRows(m.h)
	case "pgup":
		m.helpOff -= m.helpRows(m.h)
	}
	last := max(0, len(m.helpContent())-m.helpRows(m.h))
	m.helpOff = max(0, min(m.helpOff, last))
	return m
}

// overlay draws box over base with its top-left corner at (x, y).
func overlay(base, box []string, x, y, width int) []string {
	out := slices.Clone(base)
	for i, bl := range box {
		r := y + i
		if r < 0 || r >= len(out) {
			continue
		}
		l := out[r]
		l += strings.Repeat(" ", max(0, width-ansi.StringWidth(l)))
		bw := ansi.StringWidth(bl)
		left, right := ansi.Truncate(l, x, ""), ansi.TruncateLeft(l, x+bw, "")
		if ansi.StringWidth(right) > width-x-bw { // the box edge falls inside a wide rune: drop it
			right = ansi.TruncateLeft(l, x+bw+1, "")
		}
		// a wide rune cut in half must not shift the border
		left += strings.Repeat(" ", max(0, x-ansi.StringWidth(left)))
		right += strings.Repeat(" ", max(0, width-x-bw-ansi.StringWidth(right)))
		out[r] = left + "\x1b[m" + bl + "\x1b[m" + right
	}
	return out
}
