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
	out := []string{m.th.Header().Render("Keys — " + viewNames[m.view()])}
	caps := func(b binding) string {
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
		for _, b := range viewBindings(m.view(), false) {
			if b.Group != g || b.Help == "" {
				continue
			}
			c := caps(b)
			text := b.Help
			if b.Mutating && m.opts.ReadOnly {
				text = m.th.Style(theme.Muted).Render(text + " (disabled: read-only)")
			}
			out = append(out, c+strings.Repeat(" ", width-ansi.StringWidth(c)+2)+text)
		}
		out = append(out, "")
	}
	out = append(out, m.th.Header().Render("Status"))
	var marks []string
	for _, k := range []theme.Kind{theme.Healthy, theme.Running, theme.Starting, theme.Restarting, theme.Failed, theme.Stopped, theme.Paused, theme.NotCreated} {
		marks = append(marks, m.th.Mark(k)+" "+kindName[k])
	}
	return append(out, strings.Join(marks[:4], "   "), strings.Join(marks[4:], "   "))
}

var kindName = map[theme.Kind]string{
	theme.Healthy: "healthy", theme.Running: "running", theme.Starting: "starting", theme.Restarting: "restarting",
	theme.Failed: "failed", theme.Stopped: "stopped", theme.Paused: "paused", theme.NotCreated: "not created",
}

// helpBox is the overlay: a framed, scrollable window on helpContent.
func (m Model) helpBox(bodyRows int) (box []string, x, y int) {
	content := m.helpContent()
	inner := min(m.w-10, 70)
	rows := min(len(content), bodyRows-4)
	off := max(0, min(m.helpOff, len(content)-rows))
	b := [...]string{"┌", "─", "┐", "│", "└", "┘"}
	if m.th.ASCII {
		b = [...]string{"+", "-", "+", "|", "+", "+"}
	}
	bottom := b[1] + " ? or esc closes "
	if off+rows < len(content) {
		bottom += "· ↓ more "
	}
	bottom += strings.Repeat(b[1], max(0, inner+2-ansi.StringWidth(bottom)))
	box = append(box, b[0]+strings.Repeat(b[1], inner+2)+b[2])
	for _, l := range content[off : off+rows] {
		l = ansi.Truncate(l, inner, "…")
		box = append(box, b[3]+" "+l+strings.Repeat(" ", inner-ansi.StringWidth(l))+" "+b[3])
	}
	box = append(box, b[4]+ansi.Truncate(bottom, inner+2, "")+b[5])
	return box, (m.w - inner - 4) / 2, max(0, (bodyRows-len(box))/2)
}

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
		m.helpOff += m.layout().bodyRows - 4
	case "pgup":
		m.helpOff -= m.layout().bodyRows - 4
	}
	last := max(0, len(m.helpContent())-max(1, m.layout().bodyRows-4))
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
		out[r] = left + bl + right
	}
	return out
}
