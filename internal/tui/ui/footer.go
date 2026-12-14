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

// keycap renders a key name the way the footer and the help show it.
func keycap(th theme.Theme, name string) string {
	if th.NoColor || th.ASCII {
		return "<" + name + ">"
	}
	return th.Keycap().Render(" " + strings.NewReplacer("enter", "⏎", "backspace", "⌫", "pgdown", "PgDn", "pgup", "PgUp", "up", "↑", "down", "↓").Replace(name) + " ")
}

// footerLines packs the keycaps of the bindings in at most maxRows rows of
// width cells. An item is never split or cut: the least important items are
// dropped instead, and under the minimum only the help and quit keys are left.
func footerLines(th theme.Theme, items []binding, width, maxRows int) []string {
	render := func(maxPrio int) []string {
		var parts []string
		for _, b := range items {
			if b.Cap != "" && b.Prio <= maxPrio {
				parts = append(parts, keycap(th, b.Cap)+" "+th.Style(theme.Muted).Render(b.Label))
			}
		}
		return pack(parts, width-1)
	}
	for _, prio := range []int{2, 1} {
		if lines := render(prio); len(lines) > 0 && len(lines) <= maxRows {
			return lines
		}
	}
	return []string{" " + keycap(th, "?") + " " + th.Style(theme.Muted).Render("help") + "  " + keycap(th, "q") + " " + th.Style(theme.Muted).Render("quit")}
}

// pack places the parts on rows of at most width cells, two spaces apart.
func pack(parts []string, width int) []string {
	var lines []string
	cur, curW := "", 0
	for _, p := range parts {
		w := ansi.StringWidth(p)
		switch {
		case cur == "":
			cur, curW = p, w
		case curW+2+w <= width:
			cur, curW = cur+"  "+p, curW+2+w
		default:
			lines = append(lines, " "+cur)
			cur, curW = p, w
		}
	}
	if cur != "" {
		lines = append(lines, " "+cur)
	}
	return lines
}
