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

	"github.com/charmbracelet/x/ansi"

	"github.com/docker/compose/v5/internal/tui/ui/theme"
)

// column is a table column. Columns with a higher priority number are dropped
// first when the terminal is narrow; column 0 is never dropped.
type column struct {
	Title    string
	Priority int
	Right    bool
}

// cell is one cell of a row.
type cell struct {
	Text string
	Tok  theme.Token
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

// layoutColumns picks the columns that fit in width and their widths.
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
	total := func() int {
		t := 0
		for _, i := range keep {
			t += full[i] + 1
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
	for k, i := range keep {
		widths[k] = full[i]
	}
	if over := total() - width; over > 0 {
		widths[0] = max(4, widths[0]-over)
	}
	return keep, widths
}

func pad(s string, w int, right bool) string {
	s = ansi.Truncate(s, w, "…")
	gap := strings.Repeat(" ", max(0, w-ansi.StringWidth(s)))
	if right {
		return gap + s
	}
	return s + gap
}

// renderTable renders the header and the visible rows as lines of exactly width cells.
func renderTable(th theme.Theme, cols []column, rows []row, cur cursor, width, height int) []string {
	inner := width - 1 // one-cell gutter holding the cursor marker
	keep, widths := layoutColumns(cols, rows, inner)
	line := func(texts func(i int) (string, theme.Token), selected bool) string {
		var b strings.Builder
		for k, i := range keep {
			text, tok := texts(i)
			cellText := pad(text, widths[k], cols[i].Right) + " "
			if selected {
				b.WriteString(cellText)
			} else {
				b.WriteString(th.Style(tok).Render(cellText))
			}
		}
		out := ansi.Truncate(b.String(), inner, "")
		out += strings.Repeat(" ", max(0, inner-ansi.StringWidth(out)))
		if selected {
			return th.Selected().Render(">" + ansi.Strip(out))
		}
		return " " + out
	}

	lines := make([]string, 0, height)
	header := line(func(i int) (string, theme.Token) { return cols[i].Title, theme.Plain }, false)
	lines = append(lines, th.Header().Render(ansi.Strip(header)))
	end := min(len(rows), cur.Offset+height-1)
	for ri := cur.Offset; ri < end; ri++ {
		r := rows[ri]
		lines = append(lines, line(func(i int) (string, theme.Token) { return r.Cells[i].Text, r.Cells[i].Tok }, ri == cur.Row))
	}
	return lines
}
