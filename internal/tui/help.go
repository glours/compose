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
	"strings"

	"charm.land/bubbles/v2/key"
	"github.com/charmbracelet/x/ansi"
)

type helpSection struct {
	title string
	keys  []key.Binding
}

// helpSections lists the keys of the current screen, generated from the key
// bindings so that the help can never disagree with what the keys do.
func (m *Model) helpSections() []helpSection {
	k := m.keys
	switch m.screen {
	case screenProjects:
		return []helpSection{{"Projects", m.withBack([]key.Binding{k.Up, k.Top, k.Select, k.Browse, k.Refresh}, k)}}
	case screenBrowser:
		return []helpSection{{"File browser", []key.Binding{k.Up, k.Top, k.Select, k.ParentDir, k.HomeDir, k.Back, k.Quit}}}
	case screenDashboard:
	}
	secs := []helpSection{
		{"Services", []key.Binding{k.Up, k.Top, k.Mark, k.Enter, k.Problem}},
		{"Actions", m.visible([]key.Binding{k.UpAll, k.Restart, k.Watch, k.DownAll})},
		{"Main panel", []key.Binding{k.TabNext, k.LogsTab, k.Follow, k.Back}},
	}
	if m.opts.ReadOnly {
		secs = append(secs[:1:1], secs[2:]...)
	}
	other := []key.Binding{k.Quit}
	if m.hub != nil {
		other = []key.Binding{k.Projects, k.Quit}
	}
	return append(secs, helpSection{"Other", other})
}

// withBack appends esc (only when there is a dashboard to go back to) and q.
func (m *Model) withBack(keys []key.Binding, k keymap) []key.Binding {
	if m.c != nil {
		keys = append(keys, k.Back)
	}
	return append(keys, k.Quit)
}

// helpDescriptions give a sentence per binding, by its key.
var helpDescriptions = map[string]string{
	"jk":        "move the cursor (or scroll the logs)",
	"g/G":       "jump to the top / bottom",
	"␣":         "mark a service: logs and actions then apply to the marked ones",
	"spc":       "mark a service: logs and actions then apply to the marked ones",
	"⏎":         "open: focus the logs, a project or a directory",
	"ret":       "open: focus the logs, a project or a directory",
	"!":         "jump to the next service in trouble and open its Health tab",
	"U":         "up: create and start the whole project",
	"r":         "restart the marked services (or the one under the cursor)",
	"r|refresh": "reload the list of projects",
	"r|retry":   "retry the connection to the engine",
	"W":         "start / stop watching files (docker compose watch)",
	"D":         "down: stop and remove the project, with a confirmation",
	"[ ]":       "switch the main panel between Logs and Health",
	"l":         "back to the Logs tab",
	"f":         "follow / pause the logs",
	"esc":       "go back",
	"P":         "projects: switch project or open a Compose file",
	"?":         "this help",
	"q":         "quit",
	"o":         "browse the file system for a Compose file",
	"bksp":      "go to the parent directory",
	"~":         "back to the directory tui was started in",
	"y":         "confirm",
	"v":         "toggle: remove volumes",
	"i":         "cycle: remove images",
}

// helpView renders the help box.
func (m *Model) helpView(w int) []string {
	width := min(w, 80)
	inner := width - 2
	var lines []string
	for _, s := range m.helpSections() {
		lines = append(lines, m.th.Header.Render(" "+s.title))
		for _, b := range s.keys {
			h := b.Help()
			desc := helpDescriptions[h.Key+"|"+h.Desc]
			if desc == "" {
				desc = helpDescriptions[h.Key]
			}
			if desc == "" {
				desc = h.Desc
			}
			lines = append(lines, "  "+m.th.Accent.Render(padTo(h.Key, 6))+" "+desc)
		}
	}
	lines = append(lines, m.th.Muted.Render(" any key closes this help"))
	hz, vt, tl, tr, bl, br := "─", "│", "┌", "┐", "└", "┘"
	if m.opts.ASCII {
		hz, vt, tl, tr, bl, br = "-", "|", "+", "+", "+", "+"
	}
	top := tl + hz + " Help " + strings.Repeat(hz, max(inner-7, 0)) + tr
	out := []string{m.th.BorderFocus.Render(ansi.Truncate(top, width, ""))}
	for _, l := range lines {
		out = append(out, m.th.BorderFocus.Render(vt)+padTo(ansi.Truncate(l, inner, ""), inner)+m.th.BorderFocus.Render(vt))
	}
	out = append(out, m.th.BorderFocus.Render(bl+strings.Repeat(hz, inner)+br))
	return out
}
