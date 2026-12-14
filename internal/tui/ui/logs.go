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
	"regexp"
	"slices"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/docker/compose/v5/internal/tui/ui/theme"
)

// sanitize makes a log line safe to put on the screen: no escape sequences, no
// carriage returns, tabs expanded, other control characters dropped, and the line cut to maxLineBytes.
func sanitize(s string) string {
	cut := len(s) > maxLineBytes
	if cut {
		s = strings.ToValidUTF8(s[:maxLineBytes], "")
	}
	s = ansi.Strip(s)
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == '\t':
			b.WriteString("    ")
		case r < 0x20 || (r >= 0x7f && r <= 0x9f):
		default:
			b.WriteRune(r)
		}
	}
	if cut {
		b.WriteString("…")
	}
	return b.String()
}

// maxLineBytes bounds the memory of the log ring: lines are cut when they enter it.
const maxLineBytes = 8 << 10

func (m Model) logsHeight() int { return max(1, m.layout().bodyRows-2) }

// shortName is a container name without the project prefix: "api-1".
func (m Model) shortName(l logEntry) string {
	name := l.Container
	if name == "" {
		name = l.Service
	}
	return strings.TrimPrefix(name, m.project.Name+"-")
}

// logsBody is the box around the visible window of the log buffer.
func (m Model) logsBody(h int) []string {
	th := m.th
	title := th.Header().Render("logs") + plain(th, theme.Muted, " · "+strings.Join(m.logs.targets, ", "))
	right := ""
	switch {
	case m.logs.ended:
		right = plain(th, theme.Muted, "stream ended")
	case m.logs.follow:
		right = plain(th, theme.OK, th.Glyph(theme.Running)+" following")
	default:
		right = plain(th, theme.Warn, fmt.Sprintf("paused · %d lines back", m.logs.fromEnd))
	}
	return box(th, title, right, m.logsLines(m.w-4, h-2), m.w, h, theme.Border)
}

var (
	levelRe = regexp.MustCompile(`^(?i:(ERROR|ERR|FATAL|WARN|WARNING|INFO|INF|DEBUG|DBG|LOG))\b`)
	httpRe  = regexp.MustCompile(`(^|[\s"])([1-5]\d{2})($|[\s"])`)
)

// highlight colours the severity word at the start of a log line and the HTTP
// status codes in it. The text is left as it is: only styles are added.
func highlight(th theme.Theme, text string) string {
	if th.NoColor {
		return text
	}
	var b strings.Builder
	rest := text
	if loc := levelRe.FindStringIndex(text); loc != nil {
		word := text[:loc[1]]
		tok := theme.Muted
		switch strings.ToUpper(word) {
		case "ERROR", "ERR", "FATAL":
			tok = theme.Error
		case "WARN", "WARNING":
			tok = theme.Warn
		}
		b.WriteString(th.Style(tok).Bold(tok != theme.Muted).Render(word))
		rest = text[loc[1]:]
	}
	last := 0
	for _, loc := range httpRe.FindAllStringSubmatchIndex(rest, -1) {
		s, e := loc[4], loc[5]
		tok := map[byte]theme.Token{'2': theme.OK, '3': theme.Accent, '4': theme.Warn, '5': theme.Error, '1': theme.Muted}[rest[s]]
		b.WriteString(plain(th, theme.Plain, rest[last:s]))
		b.WriteString(th.Style(tok).Bold(true).Render(rest[s:e]))
		last = e
	}
	b.WriteString(plain(th, theme.Plain, rest[last:]))
	return b.String()
}

// logsLines renders the visible window of the log buffer.
func (m Model) logsLines(width, height int) []string {
	if m.logs.ring == nil {
		return nil
	}
	th := m.th
	window := m.logs.ring.Window(height, m.logs.fromEnd)
	prefix := 0
	for _, l := range window {
		prefix = max(prefix, ansi.StringWidth(m.shortName(l)))
	}
	prefix = min(prefix, width/3)
	services := m.serviceNames()
	out := make([]string, 0, len(window))
	for _, l := range window {
		if l.Marker {
			text := " " + l.Text + " "
			out = append(out, plain(th, theme.Muted, ansi.Truncate(strings.Repeat(th.Sym().Dash, 3)+text+strings.Repeat(th.Sym().Dash, max(0, width-3-ansi.StringWidth(text))), width, "")))
			continue
		}
		name := pad(m.shortName(l), prefix, false, nil)
		hue := th.ServiceHue(max(slices.Index(services, l.Service), 0))
		out = append(out, ansi.Truncate(hue.Bold(true).Render(name)+" "+hue.Render(th.Sym().Sep)+" "+highlight(th, l.Text), width, th.Sym().Ellipsis))
	}
	return out
}

func (m Model) serviceNames() []string {
	rows := m.serviceRows()
	names := make([]string, len(rows))
	for i, r := range rows {
		names[i] = r.Name
	}
	return names
}
