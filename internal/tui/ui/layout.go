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

import "slices"

// layout is the vertical split of the screen. It is computed in one place so
// that rendering and the cursor arithmetic cannot disagree.
type layout struct {
	// bodyRows is the height of the framed body.
	bodyRows int
	// detailRows is the height of the details box under the projects list (0: none).
	detailRows int
	// footer is the key hints, one string per row (never truncated).
	footer []string
}

const headerRows, flashRows = 1, 1

func (m Model) layout() layout {
	maxFooter := 2
	if m.h >= 30 {
		maxFooter = 3
	}
	items := viewBindings(m.view(), m.opts.ReadOnly)
	if m.view() == viewProjects && len(m.projectRows()) == 0 {
		items = slices.DeleteFunc(items, func(b binding) bool { return b.Group != groupGlobal }) // nothing to open or move on
	}
	footer := footerLines(m.th, items, m.w, maxFooter)
	l := layout{
		bodyRows: max(1, m.h-headerRows-flashRows-len(footer)),
		footer:   footer,
	}
	if m.view() == viewProjects && l.bodyRows >= detailsMinBody {
		l.detailRows = detailRows
	}
	return l
}

const (
	detailRows     = 8  // the box: borders, name, up to 3 files and a "more" line
	detailsMinBody = 26 // below this the list keeps the whole body
)

// tableRows is the number of data rows the list of the current view shows.
func (l layout) tableRows(v viewID) int {
	rows := l.bodyRows - l.detailRows - 3 // frame borders and the header row
	if v == viewProjects && l.detailRows == 0 {
		rows-- // the compact view keeps one line for the selected project
	}
	return max(1, rows)
}
