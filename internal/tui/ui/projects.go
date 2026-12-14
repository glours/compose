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

func (m Model) projectsTable(width, height int) []string {
	cols := []column{
		{Title: "PROJECT"},
		{Title: "STATUS", Priority: 1},
		{Title: "CONFIG FILES", Priority: 2},
	}
	prows := m.projectRows()
	rows := make([]row, len(prows))
	for i, pr := range prows {
		s := pr.Stack
		rows[i] = row{Cells: []cell{
			{Text: s.Name + projectTag(pr), Tok: theme.Plain},
			{Text: statusText(s.Status), Tok: theme.Muted},
			{Text: dash(strings.Join(s.ConfigFiles, ",")), Tok: theme.Muted},
		}}
	}
	return renderTable(m.th, cols, rows, m.projCur, width, height)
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

func statusText(s string) string {
	if s == "" {
		return "not created"
	}
	return s
}
