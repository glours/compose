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
	"strings"

	"github.com/docker/compose/v5/internal/tui/ui/theme"
)

func (m Model) projectsTable(width, height int) []string {
	cols := []column{
		{Title: "PROJECT"},
		{Title: "STATUS", Priority: 1},
		{Title: "CONFIG FILES", Priority: 2},
	}
	rows := make([]row, len(m.stacks))
	for i, s := range m.stacks {
		rows[i] = row{Cells: []cell{
			{Text: s.Name, Tok: theme.Plain},
			{Text: dash(s.Status), Tok: theme.Muted},
			{Text: dash(strings.Join(s.ConfigFiles, ",")), Tok: theme.Muted},
		}}
	}
	return renderTable(m.th, cols, rows, m.projCur, width, height)
}
