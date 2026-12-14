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
	"path/filepath"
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

func (m Model) render() string {
	if m.w < minWidth || m.h < minHeight {
		return fmt.Sprintf("terminal too small (needs %d×%d, have %d×%d)", minWidth, minHeight, m.w, m.h)
	}
	lay := m.layout()
	body := m.body(lay.bodyRows)
	if m.help {
		box, x, y := m.helpBox(lay.bodyRows)
		body = overlay(body, box, x, y, m.w)
	}
	lines := make([]string, 0, m.h)
	lines = append(lines, m.header())
	lines = append(lines, body...)
	lines = append(lines, m.flashLine())
	lines = append(lines, lay.footer...)
	for i, l := range lines {
		lines[i] = ansi.Truncate(l, m.w, "")
	}
	return strings.Join(lines, "\n")
}

// header is one line: what we are looking at on the left, the engine and the
// mode badges on the right, which are never cut.
func (m Model) header() string {
	engine := m.th.Style(theme.OK).Render(m.th.Glyph(theme.Running)) + " engine"
	if v := m.engine.info.Version; v != "" {
		engine += " " + v
	}
	if m.stale {
		engine = m.th.Style(theme.Error).Render(m.th.Glyph(theme.Failed)) + " engine down"
	}
	var right strings.Builder
	right.WriteString(engine)
	for _, b := range []struct {
		on  bool
		txt string
		tok theme.Token
	}{{m.opts.ReadOnly, "READ-ONLY", theme.Warn}, {m.opts.DryRun, "DRY-RUN", theme.Warn}, {m.stale, "STALE", theme.Error}} {
		if b.on {
			right.WriteString("  " + m.th.Style(b.tok).Bold(true).Render(b.txt))
		}
	}
	name := "projects"
	switch {
	case m.view() == viewBrowse:
		name = "open a project"
	case m.view() != viewProjects && m.hasProject:
		name = m.project.Name
	}
	left := " " + m.th.Header().Render(name)
	if ctx := m.engine.info.Context; ctx != "" {
		left += m.th.Style(theme.Muted).Render(" · " + ctx)
	}
	return padTo(left, m.w-ansi.StringWidth(right.String())-2) + "  " + right.String()
}

func padTo(s string, w int) string {
	s = ansi.Truncate(s, w, "…")
	return s + strings.Repeat(" ", max(0, w-ansi.StringWidth(s)))
}

func (m Model) body(h int) []string {
	inner := h - 2
	switch m.view() {
	case viewProjects:
		return m.projectsBody(h)
	case viewBrowse:
		return m.browseBody(h)
	case viewLogs:
		right := "follow " + m.th.Glyph(theme.Running)
		if !m.logs.follow {
			right = fmt.Sprintf("paused · %d lines back", m.logs.fromEnd)
		}
		if m.logs.ended {
			right = "stream ended"
		}
		title := "logs(" + strings.Join(m.logs.targets, ",") + ")"
		return m.frame(title, right, m.logsLines(m.w-2, inner), h)
	default:
		var right []string
		switch {
		case m.project.LabelOnly:
			right = append(right, "label-only")
		case len(m.project.ConfigFiles) > 0:
			f := filepath.Base(m.project.ConfigFiles[0])
			if n := len(m.project.ConfigFiles); n > 1 {
				f += fmt.Sprintf(" +%d", n-1)
			}
			right = append(right, f)
		}
		if m.stale {
			right = append(right, "stale")
		}
		title := fmt.Sprintf("services(%s)[%d]", m.project.Name, len(m.serviceRows()))
		return m.frame(title, strings.Join(right, " · "), m.servicesTable(m.w-2, inner), h)
	}
}

// frame draws a bordered box of exactly m.w × h cells around lines.
func (m Model) frame(title, right string, lines []string, h int) []string {
	return m.framed(title, right, m.crumbs(), lines, h)
}

// frameOnly is a frame without breadcrumbs, for a secondary box.
func (m Model) frameOnly(title string, lines []string, h int) []string {
	return m.framed(title, "", "", lines, h)
}

func (m Model) framed(title, right, crumbs string, lines []string, h int) []string {
	b := [...]string{"┌", "─", "┐", "│", "└", "┘"}
	if m.th.ASCII {
		b = [...]string{"+", "-", "+", "|", "+", "+"}
	}
	inner := m.w - 2
	head := b[1] + title + " "
	if right != "" {
		head += strings.Repeat(b[1], max(1, inner-ansi.StringWidth(head)-ansi.StringWidth(right)-2)) + " " + right + " "
	}
	head = ansi.Truncate(head, inner, "")
	head += strings.Repeat(b[1], max(0, inner-ansi.StringWidth(head)))

	out := make([]string, 0, h)
	out = append(out, b[0]+m.th.Header().Render(head)+b[2])
	for i := range h - 2 {
		l := ""
		if i < len(lines) {
			l = lines[i]
		}
		l = ansi.Truncate(l, inner, "")
		out = append(out, b[3]+l+strings.Repeat(" ", max(0, inner-ansi.StringWidth(l)))+b[3])
	}
	bottom := b[1]
	if crumbs != "" {
		bottom += " " + m.th.Style(theme.Muted).Render(crumbs) + " "
	}
	bottom += strings.Repeat(b[1], max(0, inner-ansi.StringWidth(bottom)))
	out = append(out, b[4]+ansi.Truncate(bottom, inner, "")+b[5])
	return out
}

// crumbs is the path of views that led here, for the bottom border of the frame.
func (m Model) crumbs() string {
	sep := " › "
	if m.th.ASCII {
		sep = " > "
	}
	var parts []string
	for _, v := range m.stack {
		switch v {
		case viewProjects:
			parts = append(parts, "projects")
		case viewServices:
			parts = append(parts, m.project.Name, "services")
		case viewLogs:
			parts = append(parts, "logs")
		case viewBrowse:
			parts = append(parts, "open")
		}
	}
	return strings.Join(parts, sep)
}

func (m Model) flashLine() string {
	f := m.flash
	if f.Text == "" {
		return ""
	}
	tok := map[flashLevel]theme.Token{flashInfo: theme.Plain, flashOK: theme.OK, flashWarn: theme.Warn, flashError: theme.Error}[f.Level]
	out := " " + m.th.Style(tok).Render(f.Text)
	if f.CLI != "" {
		out += "  " + m.th.Style(theme.Muted).Render(f.CLI)
	}
	return out
}

// projectsBody is the list and, under it, the details of the selected project.
func (m Model) projectsBody(h int) []string {
	title := fmt.Sprintf("projects[%d]", len(m.projectRows()))
	lay := m.layout()
	listH := h - lay.detailRows
	table := m.projectsTable(m.w-2, listH-2)
	if lay.detailRows == 0 {
		// compact: the first detail line sits under the table
		table = append(table[:min(len(table), listH-3)], make([]string, max(0, listH-3-len(table)))...)
		if d := m.compactDetail(m.w - 4); d != "" {
			table = append(table, "  "+d)
		}
		return m.frame(title, "", table, h)
	}
	out := m.frame(title, "", table, listH)
	box := m.projectDetails()
	for i := range box {
		box[i] = " " + box[i]
	}
	if len(m.projectRows()) == 0 {
		box = nil
	}
	return append(out, m.frameOnly("details", box, lay.detailRows)...)
}
