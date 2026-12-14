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
	"slices"
	"strings"

	"github.com/charmbracelet/x/ansi"

	cc "github.com/docker/compose/v5/internal/tui/composeclient"
	"github.com/docker/compose/v5/internal/tui/ui/theme"
)

// projectRow is one line of the projects list.
type projectRow struct {
	Stack cc.Stack
	// Cwd marks the project of the working directory.
	Cwd bool
	// Opened marks a project the user opened from the file browser.
	Opened bool
	// Model is the loaded project when we have it: opening the row must not reload it.
	Model *cc.Project
}

// projectRows merges the engine's projects with the working directory's one
// (pinned first) and the projects opened by hand.
func (m Model) projectRows() []projectRow {
	byName := map[string]int{}
	var rows []projectRow
	for _, s := range m.stacks {
		byName[s.Name] = len(rows)
		rows = append(rows, projectRow{Stack: s})
	}
	attach := func(p cc.Project, cwd bool) {
		i, ok := byName[p.Name]
		if !ok {
			i = len(rows)
			byName[p.Name] = i
			rows = append(rows, projectRow{Stack: cc.Stack{Name: p.Name, ConfigFiles: p.ConfigFiles}})
		}
		rows[i].Model = &p
		rows[i].Cwd = rows[i].Cwd || cwd
		rows[i].Opened = rows[i].Opened || !cwd
		if len(rows[i].Stack.ConfigFiles) == 0 {
			rows[i].Stack.ConfigFiles = p.ConfigFiles
		}
	}
	for _, p := range m.opened {
		attach(p, false)
	}
	if m.cwd != nil {
		attach(*m.cwd, true)
	}
	slices.SortStableFunc(rows, func(a, b projectRow) int {
		switch {
		case a.Cwd != b.Cwd:
			if a.Cwd {
				return -1
			}
			return 1
		default:
			return strings.Compare(a.Stack.Name, b.Stack.Name)
		}
	})
	return rows
}

// projectsTable is the list of projects, or the empty state when there is none.
func (m Model) projectsTable(width, height int) []string {
	prows := m.projectRows()
	if len(prows) == 0 {
		return m.emptyProjects(width, height)
	}
	cols := []column{
		{Title: "PROJECT"},
		{Title: "STATUS", Priority: 1},
		{Title: "DIRECTORY", Priority: 2, Flex: true, Shrink: ellipsizePath},
		{Title: "FILES", Priority: 3},
	}
	rows := make([]row, len(prows))
	for i, pr := range prows {
		kind, text := stackState(pr.Stack.Status)
		dir, names := splitFiles(pr.Stack.ConfigFiles, m.opts.Home)
		rows[i] = row{Cells: []cell{
			{Text: pr.Stack.Name + projectTag(pr), Tok: theme.Plain},
			{Text: m.th.Glyph(kind) + " " + text, Tok: kind.Token()},
			{Text: dash(dir), Tok: theme.Muted},
			{Text: filesSummary(names, 40), Tok: theme.Muted},
		}}
	}
	return renderTable(m.th, cols, rows, m.projCur, width, height)
}

// emptyProjects tells what to do when there is nothing to list.
func (m Model) emptyProjects(width, height int) []string {
	var lines []string
	switch {
	case !m.stacksLoaded || !m.cwdResolved:
		lines = []string{m.th.Style(theme.Muted).Render("Loading projects…")}
	default:
		lines = []string{
			m.th.Header().Render("No Compose project found."),
			m.th.Style(theme.Muted).Render("Nothing in " + homeRel(m.opts.StartDir, m.opts.Home) + " and no project on " + m.contextName() + "."),
			"",
		}
		for _, b := range viewBindings(viewProjects, m.opts.ReadOnly) {
			if b.Cap != "" && b.Prio == 1 && b.ID != actOpen && b.ID != actDown {
				lines = append(lines, keycap(m.th, b.Cap)+" "+b.Label)
			}
		}
	}
	block := 0
	for _, l := range lines {
		block = max(block, ansi.StringWidth(l))
	}
	out := make([]string, 0, height)
	for range max(0, (height-len(lines))/3) {
		out = append(out, "")
	}
	for _, l := range lines {
		out = append(out, strings.Repeat(" ", max(0, (width-block)/2))+l)
	}
	return out
}

func (m Model) contextName() string {
	if c := m.engine.info.Context; c != "" {
		return "context " + c
	}
	return "this engine"
}

// compactDetail is the one-line version of the details, for small screens.
func (m Model) compactDetail(width int) string {
	rows := m.projectRows()
	if m.projCur.Row >= len(rows) || len(rows[m.projCur.Row].Stack.ConfigFiles) == 0 {
		return ""
	}
	dir, names := splitFiles(rows[m.projCur.Row].Stack.ConfigFiles, m.opts.Home)
	files := filesSummary(names, width/2)
	text := ellipsizePath(dir, max(8, width-ansi.StringWidth(files)-2)) + "  " + files
	return m.th.Style(theme.Muted).Render(ansi.Truncate(text, width, "…"))
}

// projectDetails describes the selected project: where it lives and what it is made of.
func (m Model) projectDetails() []string {
	rows := m.projectRows()
	if m.projCur.Row >= len(rows) {
		return nil
	}
	r := rows[m.projCur.Row]
	kind, text := stackState(r.Stack.Status)
	out := []string{
		m.th.Header().Render(r.Stack.Name+projectTag(r)) + "  " + m.th.Style(kind.Token()).Render(m.th.Glyph(kind)+" "+text),
	}
	files := r.Stack.ConfigFiles
	if len(files) == 0 {
		return append(out, m.th.Style(theme.Muted).Render("no configuration file recorded"))
	}
	for i, f := range files {
		if i == 3 {
			out = append(out, m.th.Style(theme.Muted).Render(fmt.Sprintf("  +%d more", len(files)-3)))
			break
		}
		label := "Files      "
		if i > 0 {
			label = "           "
		}
		out = append(out, m.th.Style(theme.Muted).Render(label)+homeRel(f, m.opts.Home))
	}
	return out
}

func projectTag(r projectRow) string {
	switch {
	case r.Cwd:
		return " (cwd)"
	case r.Opened:
		return " (opened)"
	}
	return ""
}
