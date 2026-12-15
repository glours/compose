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
	"image/color"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/docker/compose/v5/internal/tui/ui/theme"
)

// column is a table column. Columns with a higher priority number are dropped
// first when the terminal is narrow; column 0 is never dropped.
type column struct {
	Title    string
	Priority int
	Right    bool
	// Flex marks the column that gives up width first (never column 0 when one is set).
	Flex bool
	// Shrink fits a text to a width; the default cuts with an ellipsis at the end.
	Shrink func(s string, w int) string
}

type cell struct {
	Text string
	Tok  theme.Token
	// Fg overrides the colour of Tok (the hue of a service); nil keeps it.
	Fg color.Color
	// Bold makes the cell stand out (the name of the row).
	Bold bool
}

// row is one row of a table.
type row struct {
	Cells []cell
}

// cursor is the position state of any table view.
type cursor struct {
	Row    int
	Offset int
}

// clamp keeps the cursor and the scroll offset valid for n rows shown in height lines.
func (c cursor) clamp(n, height int) cursor {
	if n == 0 {
		return cursor{}
	}
	c.Row = max(0, min(c.Row, n-1))
	if height < 1 {
		height = 1
	}
	if c.Row < c.Offset {
		c.Offset = c.Row
	}
	if c.Row >= c.Offset+height {
		c.Offset = c.Row - height + 1
	}
	c.Offset = max(0, min(c.Offset, max(0, n-height)))
	return c
}

// moved returns the cursor moved by delta rows.
func (c cursor) moved(delta, n, height int) cursor {
	c.Row += delta
	return c.clamp(n, height)
}

const (
	flexFloor   = 16
	gutterWidth = 2 // cursor marker and a space
	columnGap   = 2
)

// layoutColumns decides which columns fit in width and how wide they are: the
// least important are dropped first, then the flex column (or the first one) shrinks.
func layoutColumns(cols []column, rows []row, width int) (keep []int, widths []int) {
	full := make([]int, len(cols))
	for i, c := range cols {
		full[i] = ansi.StringWidth(c.Title)
		for _, r := range rows {
			full[i] = max(full[i], ansi.StringWidth(r.Cells[i].Text))
		}
	}
	keep = make([]int, len(cols))
	for i := range cols {
		keep[i] = i
	}
	// floor is the width a column can be squeezed to before it is dropped.
	floor := func(i int) int {
		if cols[i].Flex {
			return min(full[i], flexFloor)
		}
		return full[i]
	}
	total := func() int {
		t := columnGap * (len(keep) - 1)
		for _, i := range keep {
			t += floor(i)
		}
		return t
	}
	for total() > width && len(keep) > 1 {
		worst := -1
		for k, i := range keep {
			if i == 0 {
				continue
			}
			if worst == -1 || cols[i].Priority >= cols[keep[worst]].Priority {
				worst = k
			}
		}
		if worst == -1 {
			break
		}
		keep = append(keep[:worst], keep[worst+1:]...)
	}
	widths = make([]int, len(keep))
	spare := width - columnGap*(len(keep)-1)
	for k, i := range keep {
		widths[k] = floor(i)
		spare -= widths[k]
	}
	// the flex column (or the first one, when none) takes what is left, up to its natural width
	target := 0
	for k, i := range keep {
		if cols[i].Flex {
			target = k
		}
	}
	widths[target] = max(4, min(full[keep[target]], widths[target]+spare))
	if !cols[keep[target]].Flex && spare < 0 {
		widths[target] = max(4, full[keep[target]]+spare)
	}
	return keep, widths
}

func pad(s string, w int, right bool, shrink func(string, int) string) string {
	if ansi.StringWidth(s) > w {
		if shrink != nil {
			s = shrink(s, w)
		}
		s = ansi.Truncate(s, w, "…")
	}
	gap := strings.Repeat(" ", max(0, w-ansi.StringWidth(s)))
	if right {
		return gap + s
	}
	return s + gap
}

// tableZones wrap the rows of a table (and the gutter of each) in zones; the zero value wraps nothing.
type tableZones struct {
	row, gutter func(ri int, s string) string
}

// renderTable draws the header row and the visible rows. The selected row keeps
// the colour of its cells: it is told apart by the marker, bold and a subtle background.
func renderTable(th theme.Theme, cols []column, rows []row, cur cursor, width, height int, z tableZones) []string {
	keep, widths := layoutColumns(cols, rows, max(1, width-gutterWidth))
	line := func(texts func(i int) cell, selected bool, ri int) string {
		var b strings.Builder
		for k, i := range keep {
			c := texts(i)
			if k > 0 {
				gap := strings.Repeat(" ", columnGap)
				if selected {
					gap = th.SelectedRow().Render(gap)
				}
				b.WriteString(gap)
			}
			st := th.Style(c.Tok)
			if c.Fg != nil && !th.NoColor {
				st = st.Foreground(c.Fg)
			}
			st = st.Bold(c.Bold)
			if selected {
				st = st.Inherit(th.SelectedRow())
			}
			b.WriteString(st.Render(pad(c.Text, widths[k], cols[i].Right, cols[i].Shrink)))
		}
		out := b.String()
		marker := "  "
		if selected {
			marker = th.Style(theme.Accent).Inherit(th.SelectedRow()).Render(th.Cursor()) + th.SelectedRow().Render(" ")
			out += th.SelectedRow().Render(strings.Repeat(" ", max(0, width-gutterWidth-ansi.StringWidth(out))))
		}
		if z.gutter != nil && ri >= 0 {
			marker = z.gutter(ri, marker)
		}
		return marker + out
	}

	lines := make([]string, 0, height)
	lines = append(lines, line(func(i int) cell { return cell{Text: cols[i].Title, Tok: theme.Muted} }, false, -1))
	end := min(len(rows), cur.Offset+height-1)
	for ri := cur.Offset; ri < end; ri++ {
		r := rows[ri]
		l := line(func(i int) cell { return r.Cells[i] }, ri == cur.Row, ri)
		if z.row != nil { // the whole width of the row is the target, selected or not
			l = z.row(ri, l+strings.Repeat(" ", max(0, width-ansi.StringWidth(l))))
		}
		lines = append(lines, l)
	}
	return lines
}
