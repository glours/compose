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

// footerItem is a keycap with its label, and the group it belongs to.
type footerItem struct {
	text  string
	group group
	key   string
}

// footerLines packs the keycaps of the bindings in at most maxRows rows of
// width cells. An item is never split or cut: the least important items are
// dropped instead, and under the minimum only the help and quit keys are left.
func footerLines(th theme.Theme, items []binding, width, maxRows int, z zoneFunc) []string {
	render := func(maxPrio int) []string {
		var parts []footerItem
		for _, b := range items {
			if b.Cap != "" && b.Prio <= maxPrio {
				parts = append(parts, footerItem{keycap(th, b.Cap) + " " + plain(th, theme.Sub, b.Label), b.Group, capKey(b)})
			}
		}
		return pack(th, parts, width-1, z)
	}
	for _, prio := range []int{2, 1} {
		if lines := render(prio); len(lines) > 0 && len(lines) <= maxRows {
			return lines
		}
	}
	return []string{" " + z.wrap("k:?", keycap(th, "?")+" "+plain(th, theme.Sub, "help")) + "  " + z.wrap("k:q", keycap(th, "q")+" "+plain(th, theme.Sub, "quit"))}
}

// pack places the items on rows of at most width cells. Groups are told apart
// by a separator, which is only ever drawn inside a row.
func pack(th theme.Theme, parts []footerItem, width int, z zoneFunc) []string {
	var lines []string
	cur, curW := "", 0
	var last group
	sep := "  " + plain(th, theme.Faint, th.Sym().Sep) + "  "
	for _, p := range parts {
		w := ansi.StringWidth(p.text)
		p.text = z.wrap("k:"+p.key, p.text)
		glue := "  "
		if p.group != last {
			glue = sep
		}
		gw := ansi.StringWidth(glue)
		switch {
		case cur == "":
			cur, curW = p.text, w
		case curW+gw+w <= width:
			cur, curW = cur+glue+p.text, curW+gw+w
		default:
			lines = append(lines, " "+cur)
			cur, curW = p.text, w
		}
		last = p.group
	}
	if cur != "" {
		lines = append(lines, " "+cur)
	}
	return lines
}
