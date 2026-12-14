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

// logsLines renders the visible window of the log buffer.
func (m Model) logsLines(width, height int) []string {
	if m.logs.ring == nil {
		return nil
	}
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
			out = append(out, m.th.Style(theme.Muted).Render(ansi.Truncate("── "+l.Text+" ──", width, "…")))
			continue
		}
		name := pad(m.shortName(l), prefix, false, nil)
		hue := slices.Index(services, l.Service)
		out = append(out, ansi.Truncate(m.th.ServiceHue(max(hue, 0)).Render(name)+"  "+l.Text, width, "…"))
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
