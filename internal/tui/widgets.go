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

package tui

import (
	"regexp"
	"strings"

	"charm.land/bubbles/v2/key"
	"github.com/charmbracelet/x/ansi"

	"github.com/docker/compose/v5/internal/tui/client"
	"github.com/docker/compose/v5/internal/tui/logbuf"
	"github.com/docker/compose/v5/internal/tui/theme"
)

// panelSpec describes a bordered panel. title, right and foot are already
// painted (with the pen of the panel's surface); lines are cropped and padded
// to the inside of the frame.
type panelSpec struct {
	title, right, foot string
	lines              []string
	w, h, pad          int
	focus, danger      bool
	surface            theme.Surface
}

// panel draws a panel of exactly w x h cells: a rounded border with the title
// embedded in the top edge and an optional right-hand title and footer.
func (m *Model) panel(p panelSpec) string {
	if p.w < 4 || p.h < 2 {
		return ""
	}
	pen := m.th.On(p.surface)
	b := m.th.Box(p.focus, p.danger)
	paintB := func(s string) string {
		if b.Bold {
			return pen.Bold(b.Role, s)
		}
		return pen.Text(b.Role, s)
	}
	rule := func(n int) string { return paintB(strings.Repeat(b.H, max(n, 0))) }
	inner := p.w - 2

	head := paintB(b.TL+b.H) + pen.Sp(1) + p.title + pen.Sp(1)
	if p.title == "" {
		head = paintB(b.TL + b.H)
	}
	tail := ""
	if p.right != "" {
		tail = pen.Sp(1) + p.right + pen.Sp(1) + paintB(b.H)
	}
	fill := p.w - 1 - ansi.StringWidth(head) - ansi.StringWidth(tail)
	if fill < 0 {
		tail = ""
		fill = p.w - 1 - ansi.StringWidth(head)
	}
	if fill < 0 {
		head = ansi.Truncate(head, p.w-1, "")
		fill = p.w - 1 - ansi.StringWidth(head)
	}
	out := make([]string, 0, p.h)
	out = append(out, head+rule(fill)+tail+paintB(b.TR))

	cw := inner - 2*p.pad
	for i := range p.h - 2 {
		line := ""
		if i < len(p.lines) {
			line = p.lines[i]
		}
		out = append(out, paintB(b.V)+pen.Sp(p.pad)+pen.Pad(line, cw)+pen.Sp(p.pad)+paintB(b.V))
	}

	bottom := paintB(b.BL) + rule(inner) + paintB(b.BR)
	if p.foot != "" {
		f := pen.Sp(1) + p.foot + pen.Sp(1)
		if n := ansi.StringWidth(f); n+2 <= inner {
			bottom = paintB(b.BL) + rule(inner-n-1) + f + paintB(b.H+b.BR)
		}
	}
	return strings.Join(append(out, bottom), "\n")
}

// plainWidth is the width of s without its styling.
func plainWidth(s string) int { return ansi.StringWidth(s) }

// hints renders key bindings as keycaps, keeping as many as fit the width:
// the bindings come in priority order and the last ones are dropped, never
// cut in the middle.
func (m *Model) hints(bindings []key.Binding, w int) string { return m.hintsPinned(bindings, nil, w) }

// hintsPinned is hints with bindings that always show: they are reserved
// first, and the others get what is left of the width.
func (m *Model) hintsPinned(bindings, pinned []key.Binding, w int) string {
	reserved := 0
	for _, b := range pinned {
		reserved += m.hintWidth(b)
	}
	pen := m.th.Plain()
	var parts []string
	for _, b := range append(m.fit(bindings, w-reserved), pinned...) {
		parts = append(parts, m.th.Keycap(b.Help().Key)+pen.Text(theme.Sub, b.Help().Desc))
	}
	return strings.Join(parts, pen.Sp(1)) + pen.Sp(1)
}

func (m *Model) hintWidth(b key.Binding) int {
	h := b.Help()
	if h.Key == "" {
		return 0
	}
	return plainWidth(h.Key) + 2 + plainWidth(h.Desc) + 1
}

// fit keeps the leading bindings that fit w, never cutting one.
func (m *Model) fit(bindings []key.Binding, w int) []key.Binding {
	var out []key.Binding
	width := 0
	for _, b := range bindings {
		h := b.Help()
		if h.Key == "" || (h.Key == "P" && m.hub == nil) {
			continue
		}
		if width+m.hintWidth(b) > w {
			break
		}
		width += m.hintWidth(b)
		out = append(out, b)
	}
	return out
}

// pill draws a label on a coloured surface.
func (m *Model) pill(sf theme.Surface, role theme.Role, text string) string {
	return m.th.On(sf).Bold(role, " "+text+" ")
}

// lr places left and right in w cells, cropping the left one.
func lr(pen theme.Pen, left, right string, w int) string {
	rw := plainWidth(right)
	if rw >= w {
		return pen.Pad(right, w)
	}
	return pen.Pad(left, w-rw) + right
}

var (
	levelHead = regexp.MustCompile(`^\s*(?:level=)?(?i:(ERROR|ERR|FATAL|PANIC|WARN|WARNING|INFO|DEBUG|TRACE|LOG|INF|DBG))\b`)
	httpCode  = regexp.MustCompile(`\b[1-5]\d{2}\b`)
)

var httpHints = []string{"GET ", "POST ", "PUT ", "DELETE ", "PATCH ", "HEAD ", "HTTP/", "status="}

// colorLog colours a (already cropped) log message: a leading level token and
// HTTP status codes. The segments are flat.
func (m *Model) colorLog(pen theme.Pen, txt string) string {
	var sb strings.Builder
	rest := txt
	if loc := levelHead.FindStringSubmatchIndex(rest); loc != nil {
		lvl := rest[loc[2]:loc[3]]
		sb.WriteString(pen.Text(theme.Fg, rest[:loc[2]]))
		switch strings.ToUpper(lvl) {
		case "ERROR", "ERR", "FATAL", "PANIC":
			sb.WriteString(pen.Bold(theme.Err, lvl))
		case "WARN", "WARNING":
			sb.WriteString(pen.Bold(theme.Warn, lvl))
		default:
			sb.WriteString(pen.Text(theme.Muted, lvl))
		}
		rest = rest[loc[3]:]
	}
	if !hasAny(rest, httpHints) {
		sb.WriteString(pen.Text(theme.Fg, rest))
		return sb.String()
	}
	last := 0
	for _, loc := range httpCode.FindAllStringIndex(rest, -1) {
		sb.WriteString(pen.Text(theme.Fg, rest[last:loc[0]]))
		code := rest[loc[0]:loc[1]]
		switch code[0] {
		case '2':
			sb.WriteString(pen.Bold(theme.OK, code))
		case '3':
			sb.WriteString(pen.Bold(theme.Accent, code))
		case '4':
			sb.WriteString(pen.Bold(theme.Warn, code))
		case '5':
			sb.WriteString(pen.Bold(theme.Err, code))
		default:
			sb.WriteString(pen.Text(theme.Fg, code))
		}
		last = loc[1]
	}
	sb.WriteString(pen.Text(theme.Fg, rest[last:]))
	return sb.String()
}

func hasAny(s string, subs []string) bool {
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}

// logRow draws one log line of w cells: the container in the hue of its
// service, a gutter, then the coloured message.
func (m *Model) logRow(pen theme.Pen, l logbuf.Line, prefixW, w int) string {
	if l.Kind == client.LogStatus {
		return pen.Text(theme.Muted, m.trunc(m.rule()+" "+l.Text+" "+m.rule(), w))
	}
	idx := m.serviceIndex(l.Service)
	sep := m.pick("│", "|")
	head := pen.Svc(idx, pen.Pad(m.trunc(l.Container, prefixW), prefixW)) + pen.Sp(1) + pen.Svc(idx, sep) + pen.Sp(1)
	return head + m.colorLog(pen, m.trunc(l.Text, w-prefixW-3))
}

// stateMap is one coloured glyph per service.
func (m *Model) stateMap() string {
	pen := m.th.Plain()
	var sb strings.Builder
	for _, r := range m.rows {
		sb.WriteString(pen.State(r.State, m.th.Glyph(r.State)))
	}
	return sb.String()
}
