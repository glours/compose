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
	// headerLeft is the width of the context block of the header.
	headerLeft = 34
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
	lines := make([]string, 0, m.h)
	lines = append(lines, m.header()...)
	lines = append(lines, "")
	lines = append(lines, m.body(m.h-5)...)
	lines = append(lines, m.crumbs(), m.flashLine())
	for i, l := range lines {
		lines[i] = ansi.Truncate(l, m.w, "")
	}
	return strings.Join(lines, "\n")
}

func (m Model) header() []string {
	engine := m.th.Style(theme.OK).Render(m.th.Glyph(theme.Running)) + " engine"
	if m.stale {
		engine = m.th.Style(theme.Error).Render(m.th.Glyph(theme.Failed)) + " engine down"
	}
	name := "no project"
	if m.hasProject {
		name = m.project.Name
	}
	ctx := m.engine.info.Context
	line1 := " " + name
	if ctx != "" {
		line1 += " · " + ctx
	}
	line1 += " · " + engine

	var line2 strings.Builder
	line2.WriteString(" ")
	switch {
	case m.hasProject && m.project.LabelOnly:
		line2.WriteString("label-only")
	case m.hasProject && len(m.project.ConfigFiles) > 0:
		line2.WriteString(filepath.Base(m.project.ConfigFiles[0]))
	}
	for _, b := range []struct {
		on  bool
		txt string
		tok theme.Token
	}{{m.opts.ReadOnly, "READ-ONLY", theme.Warn}, {m.opts.DryRun, "DRY-RUN", theme.Warn}, {m.stale, "STALE", theme.Error}} {
		if b.on {
			line2.WriteString(" " + m.th.Style(b.tok).Bold(true).Render(b.txt))
		}
	}

	leg1, leg2 := splitLegend(legend(m.view(), m.opts.ReadOnly), m.w-headerLeft-1)
	return []string{
		padTo(line1, headerLeft) + leg1,
		padTo(line2.String(), headerLeft) + leg2,
	}
}

func padTo(s string, w int) string {
	s = ansi.Truncate(s, w, "…")
	return s + strings.Repeat(" ", max(0, w-ansi.StringWidth(s)))
}

// splitLegend packs the legend items on two lines of at most width cells.
func splitLegend(items []string, width int) (string, string) {
	var l1, l2 string
	for _, it := range items {
		switch {
		case l2 == "" && ansi.StringWidth(l1)+ansi.StringWidth(it) < width:
			l1 += it + " "
		default:
			l2 += it + " "
		}
	}
	return strings.TrimSpace(l1), strings.TrimSpace(l2)
}

func (m Model) body(h int) []string {
	inner := h - 2
	switch m.view() {
	case viewProjects:
		return m.frame(fmt.Sprintf("projects[%d]", len(m.projectRows())), "", m.projectsTable(m.w-2, inner), h)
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
		right := ""
		if m.stale {
			right = "stale"
		}
		title := fmt.Sprintf("services(%s)[%d]", m.project.Name, len(m.serviceRows()))
		return m.frame(title, right, m.servicesTable(m.w-2, inner), h)
	}
}

// frame draws a bordered box of exactly m.w × h cells around lines.
func (m Model) frame(title, right string, lines []string, h int) []string {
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
	out = append(out, b[4]+strings.Repeat(b[1], inner)+b[5])
	return out
}

func (m Model) crumbs() string {
	var parts []string
	for _, v := range m.stack {
		switch v {
		case viewProjects:
			parts = append(parts, "<projects>")
		case viewServices:
			parts = append(parts, "<"+m.project.Name+">", "<services>")
		case viewLogs:
			parts = append(parts, "<logs>")
		}
	}
	return " " + m.th.Style(theme.Muted).Render(strings.Join(parts, " "))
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
