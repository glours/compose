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

// Every widget returns lines of exactly the requested width, measured in cells.

// fit cuts s to w cells with an ellipsis, then pads it with spaces.
func fit(th theme.Theme, s string, w int) string {
	if w <= 0 {
		return ""
	}
	if ansi.StringWidth(s) > w {
		s = ansi.Truncate(s, w, th.Sym().Ellipsis)
	}
	return s + strings.Repeat(" ", max(0, w-ansi.StringWidth(s)))
}

// lr places left and right on one line of w cells. The right part is never
// cut; the left one gives way.
func lr(th theme.Theme, left, right string, w int) string {
	rw := ansi.StringWidth(right)
	if rw >= w {
		return fit(th, right, w)
	}
	if right == "" {
		return fit(th, left, w)
	}
	return fit(th, left, w-rw-1) + " " + right
}

// box draws a rounded panel of exactly w × h cells. The title is embedded in
// the top border, the right title after it; the right one is dropped first
// when the box is narrow. Content lines get one cell of padding on each side.
func box(th theme.Theme, title, right string, lines []string, w, h int, border theme.Token) []string {
	if w < 4 || h < 2 {
		return make([]string, max(0, h))
	}
	sym := th.Sym()
	bs := th.Style(border)
	b := func(s string) string { return bs.Render(s) }
	inner := w - 2
	lead := b(sym.Border[0]+sym.Border[4]) + " " + title + " "
	tail := ""
	if right != "" {
		tail = " " + right + " " + b(sym.Border[4])
	}
	if w-ansi.StringWidth(lead)-ansi.StringWidth(tail)-1 < 1 {
		tail = ""
	}
	lead = ansi.Truncate(lead, w-1, sym.Ellipsis)
	top := lead + b(strings.Repeat(sym.Border[4], max(0, w-1-ansi.StringWidth(lead)-ansi.StringWidth(tail)))) + tail
	out := make([]string, 0, h)
	out = append(out, top+b(sym.Border[1]))
	for i := range h - 2 {
		l := ""
		if i < len(lines) {
			l = lines[i]
		}
		out = append(out, b(sym.Border[5])+" "+fit(th, l, inner-2)+" "+b(sym.Border[5]))
	}
	return append(out, b(sym.Border[2]+strings.Repeat(sym.Border[4], inner)+sym.Border[3]))
}

// pill is a coloured badge; without colour it is bracketed.
func pill(th theme.Theme, tone theme.Token, text string) string {
	if th.NoColor {
		return "[" + text + "]"
	}
	return th.Pill(tone).Render(" " + text + " ")
}

// seg is a piece of styled text of a surface (banner, chip row).
type seg struct {
	Text string
	Tok  theme.Token
	Bold bool
}

// onFill renders segments over a background, so the surface has no holes.
func onFill(th theme.Theme, bg color.Color, segs ...seg) string {
	var b strings.Builder
	for _, s := range segs {
		st := th.Style(s.Tok).Bold(s.Bold)
		if bg != nil {
			st = st.Background(bg)
		}
		b.WriteString(st.Render(s.Text))
	}
	return b.String()
}

// banner is a full-width row on a tinted surface: a marker, a message and keys on the right.
func banner(th theme.Theme, tone theme.Token, left []seg, right string, w int) string {
	bg := th.Fill(tone)
	mark := "▌"
	if th.ASCII {
		mark = "|"
	}
	l := onFill(th, bg, append([]seg{{Text: mark + " ", Tok: tone, Bold: true}}, left...)...)
	rw := ansi.StringWidth(right)
	cut := ansi.Truncate(l, max(0, w-rw-2), th.Sym().Ellipsis)
	gap := strings.Repeat(" ", max(0, w-ansi.StringWidth(cut)-rw-1))
	row := cut + onFill(th, bg, seg{Text: gap}) + right + onFill(th, bg, seg{Text: " "})
	return fit(th, row, w)
}

type field struct{ Label, Value string }

// fieldLines is the aligned label / value block of every card.
func fieldLines(th theme.Theme, fields []field, w int) []string {
	lw := 0
	for _, f := range fields {
		lw = max(lw, ansi.StringWidth(f.Label))
	}
	out := make([]string, 0, len(fields))
	for _, f := range fields {
		label := th.Style(theme.Muted).Render(f.Label + strings.Repeat(" ", lw-ansi.StringWidth(f.Label)))
		out = append(out, fit(th, label+"  "+f.Value, w))
	}
	return out
}

// barSeg is a share of a state bar.
type barSeg struct {
	Kind theme.Kind
	N    int
}

// stateBar draws the shares as a bar of w cells, coloured by state.
func stateBar(th theme.Theme, segs []barSeg, w int) string {
	total := 0
	for _, s := range segs {
		total += s.N
	}
	ch := "━"
	if th.ASCII {
		ch = "="
	}
	if total == 0 || w <= 0 {
		return th.Style(theme.Faint).Render(strings.Repeat(ch, max(0, w)))
	}
	var b strings.Builder
	used := 0
	for i, s := range segs {
		n := s.N * w / total
		if i == len(segs)-1 {
			n = w - used
		}
		if s.N > 0 && n == 0 && used < w {
			n = 1
		}
		n = min(n, w-used)
		b.WriteString(th.Style(s.Kind.Token()).Render(strings.Repeat(ch, n)))
		used += n
	}
	return b.String()
}

// joinCols puts two blocks of lines side by side. The left block is padded to
// leftW and both are padded to the height of the taller one.
func joinCols(th theme.Theme, left []string, leftW int, right []string, gap int) []string {
	n := max(len(left), len(right))
	out := make([]string, n)
	for i := range n {
		l, r := "", ""
		if i < len(left) {
			l = left[i]
		}
		if i < len(right) {
			r = right[i]
		}
		out[i] = fit(th, l, leftW) + strings.Repeat(" ", gap) + r
	}
	return out
}

// plain is a style helper for text with a token and no surface.
func plain(th theme.Theme, tok theme.Token, s string) string { return th.Style(tok).Render(s) }

// onlyColours keeps the text and the colours (SGR: ESC [ digits ; : m) of s, and drops every other control and
// escape sequence: what reaches a frame can hold any byte (a file name, an image name in a compose file), and it
// must not move the cursor, clear the screen, set the title or forge a mouse zone.
func onlyColours(s string) string {
	var b strings.Builder
	var state byte
	for s != "" {
		seq, width, n, next := ansi.DecodeSequence(s, state, nil)
		state = next
		if seq == "\n" || width > 0 || isColour(seq) {
			b.WriteString(seq)
		}
		s = s[n:]
	}
	return b.String()
}

// isColour is whether seq is an SGR sequence (and nothing that looks like one).
func isColour(seq string) bool {
	if len(seq) < 3 || seq[0] != 0x1b || seq[1] != '[' || seq[len(seq)-1] != 'm' {
		return false
	}
	for _, c := range []byte(seq[2 : len(seq)-1]) {
		if (c < '0' || c > '9') && c != ';' && c != ':' {
			return false
		}
	}
	return true
}
