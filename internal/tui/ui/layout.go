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
	// bodyRows is the height of the body: the screen minus header, alert, status row and footer.
	bodyRows int
	// alert is whether a banner row sits between the header and the body.
	alert bool
	// footer is the key hints, one string per row (never truncated).
	footer []string
	// wide is the dashboard layout: a table with a card beside it and panels around.
	wide bool
	// hero, main and panel are the heights of the stacked regions of the wide layout;
	// the main region holds the table (left) and the card (right).
	hero, main, panel int
	// mainW and sideW are the widths of the table and of the card.
	mainW, sideW int
}

const (
	headerRows, statusRows = 1, 1
	// wideMinW and wideMinH are the size from which the dashboard layout is used.
	wideMinW, wideMinH = 120, 30
	heroRows           = 4
	// cardRows is what the card beside the table needs.
	cardRows = 16
	// panelMin is the least height worth a panel.
	panelMin = 6
)

func (m Model) layout() layout {
	maxFooter := 2
	if m.h >= 30 {
		maxFooter = 3
	}
	items := viewBindings(m.view(), m.opts.ReadOnly)
	if m.view() == viewProjects && len(m.projectRows()) == 0 {
		items = slices.DeleteFunc(items, func(b binding) bool { return b.Group != groupGlobal }) // nothing to open or move on
	}
	if m.dlg != nil {
		items = dialogBindings(m.dlg)
	} else if m.pal != nil {
		items = paletteBindings()
	}
	footer := footerLines(m.th, items, m.w, maxFooter, m.zone)
	l := layout{footer: footer, alert: m.alertSpec().on}
	l.bodyRows = m.h - headerRows - statusRows - len(footer)
	if l.alert {
		l.bodyRows--
	}
	l.bodyRows = max(1, l.bodyRows)
	switch m.view() {
	case viewProjects:
		l = m.splitBody(l, len(m.projectRows()), heroRows, m.selectedServices()+3)
	case viewServices:
		l = m.splitBody(l, len(m.serviceRows()), 0, min(len(m.activity), activityRows)+3)
	case viewBrowse:
		l = m.splitBody(l, l.bodyRows, 0, 0)
	}
	return l
}

// splitBody decides the wide layout: the table is as high as its rows (and the
// card), the panel below it as high as its content, and the hero row on top.
func (m Model) splitBody(l layout, rows, hero, wantPanel int) layout {
	if m.w < wideMinW || m.h < wideMinH || l.bodyRows < 20 {
		return l
	}
	l.wide = true
	l.hero = hero
	l.sideW = max(44, min(76, m.w*2/5))
	l.mainW = m.w - l.sideW - 1
	avail := l.bodyRows - hero
	l.main = min(avail, max(rows+3, cardRows))
	if wantPanel > 0 {
		l.panel = min(avail-l.main, max(panelMin, wantPanel))
		if l.panel < panelMin {
			l.main, l.panel = avail, 0
		}
	}
	return l
}

// tableRows is the number of data rows the list of the current view shows.
func (l layout) tableRows(v viewID) int {
	if l.wide {
		return max(1, l.main-3) // box borders and the header row
	}
	rows := l.bodyRows - 3 // box borders and the header row
	if v == viewProjects {
		rows-- // the compact view keeps one line for the selected project
	}
	return max(1, rows)
}
