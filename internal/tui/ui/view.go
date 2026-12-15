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
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/docker/compose/v5/internal/tui/ui/theme"
)

const (
	minWidth  = 80
	minHeight = 24
)

// View implements tea.Model.
func (m Model) View() tea.View {
	v := tea.NewView(m.render())
	v.AltScreen = true
	v.WindowTitle = "docker compose tui"
	return v
}

// render is exactly m.h lines of exactly m.w cells.
func (m Model) render() string {
	if m.w < 1 || m.h < 1 {
		return ""
	}
	if m.w < minWidth || m.h < minHeight {
		return m.tooSmall()
	}
	var lines []string
	if m.help || m.dlg != nil || m.pal != nil {
		// the screen behind a help or a dialog is dimmed; the box itself is not
		dim := m
		dim.th.Dim = true
		lines = dim.screen()
		box, x, y := m.helpBox(m.h)
		switch {
		case m.dlg != nil && !m.help:
			box, x, y = m.dialogBox(m.h)
		case m.pal != nil && !m.help:
			box, x, y = m.paletteBox(m.h)
		}
		lines = overlay(lines, box, x, y, m.w)
	} else {
		lines = m.screen()
	}
	for i, l := range lines {
		if m.th.ASCII {
			l = asciiChrome.Replace(l)
		}
		lines[i] = fit(m.th, l, m.w)
	}
	return strings.Join(lines, "\n")
}

// asciiChrome maps the one-cell symbols of the chrome to ASCII for terminals
// that cannot show them; every replacement keeps the width.
var asciiChrome = strings.NewReplacer("·", "-", "—", "-", "×", "x", "▶", ">", "…", ".", "›", ">", "│", "|", "↑", "^", "↓", "v")

// screen is the header, the alert, the body, the status row and the footer.
func (m Model) screen() []string {
	lay := m.layout()
	lines := make([]string, 0, m.h)
	lines = append(lines, m.header())
	if lay.alert {
		lines = append(lines, m.alertSpec().render(m.th, m.w))
	}
	lines = append(lines, m.body(lay)...)
	lines = append(lines, m.statusLine())
	return append(lines, lay.footer...)
}

func (m Model) tooSmall() string {
	x := "×"
	if m.th.ASCII {
		x = "x"
	}
	text := []string{
		m.th.Style(theme.Warn).Bold(true).Render("Terminal too small"),
		m.th.Style(theme.Muted).Render(fmt.Sprintf("%d%s%d — docker compose tui needs %d%s%d", m.w, x, m.h, minWidth, x, minHeight)),
	}
	lines := make([]string, m.h)
	top := (m.h - len(text)) / 2
	for i, t := range text {
		if r := top + i; r >= 0 && r < m.h {
			t = ansi.Truncate(t, m.w, "")
			lines[r] = strings.Repeat(" ", max(0, (m.w-ansi.StringWidth(t))/2)) + t
		}
	}
	for i, l := range lines {
		lines[i] = fit(m.th, l, m.w)
	}
	return strings.Join(lines, "\n")
}

// body is exactly lay.bodyRows lines.
func (m Model) body(lay layout) []string {
	var out []string
	switch m.view() {
	case viewProjects:
		out = m.projectsBody(lay)
	case viewBrowse:
		out = m.browseBody(lay)
	case viewLogs:
		out = m.logsBody(lay.bodyRows)
	default:
		out = m.servicesBody(lay)
	}
	for len(out) < lay.bodyRows {
		out = append(out, "")
	}
	return out[:lay.bodyRows]
}
