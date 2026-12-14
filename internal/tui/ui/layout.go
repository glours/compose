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

// layout is the vertical split of the screen. It is computed in one place so
// that rendering and the cursor arithmetic cannot disagree.
type layout struct {
	// bodyRows is the height of the framed body.
	bodyRows int
	// footer is the key hints, one string per row (never truncated).
	footer []string
}

const headerRows, flashRows = 1, 1

func (m Model) layout() layout {
	maxFooter := 2
	if m.h >= 30 {
		maxFooter = 3
	}
	footer := footerLines(m.th, viewBindings(m.view(), m.opts.ReadOnly), m.w, maxFooter)
	return layout{
		bodyRows: max(1, m.h-headerRows-flashRows-len(footer)),
		footer:   footer,
	}
}
