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
	"testing"

	"charm.land/bubbles/v2/key"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"gotest.tools/v3/assert"

	"github.com/docker/compose/v5/internal/tui/theme"
)

func TestPanelIsExactlyItsSize(t *testing.T) {
	m, _ := shopModel(t, 120, 30)
	pen := m.th.Plain()
	for _, title := range []string{"", "Logs", strings.Repeat("long title ", 20), "日本語のタイトル🙂", "e\u0301e\u0301"} {
		for _, right := range []string{"", "● follow · 12 lines", strings.Repeat("あ", 40)} {
			for _, sz := range [][2]int{{4, 2}, {10, 3}, {30, 6}, {80, 12}} {
				out := m.panel(panelSpec{
					title: pen.Bold(theme.Fg, title), right: right, foot: "foot", w: sz[0], h: sz[1], pad: 1,
					lines: []string{"日本語 🙂 " + strings.Repeat("x", 100), pen.Text(theme.Err, "ok")},
				})
				lines := strings.Split(out, "\n")
				assert.Equal(t, len(lines), sz[1], "title %q right %q size %v", title, right, sz)
				for _, l := range lines {
					assert.Equal(t, lipgloss.Width(l), sz[0], "title %q right %q size %v: %q", title, right, sz, ansi.Strip(l))
				}
			}
		}
	}
}

// TestFooterNeverCutsAHint checks that the keycap footer is never wider than
// the terminal and keeps whole hints only.
func TestFooterNeverCutsAHint(t *testing.T) {
	m, _ := shopModel(t, 80, 24)
	k := m.keys
	bindings := m.visible([]key.Binding{k.Up, k.Mark, k.UpAll, k.Restart, k.DownAll, k.Watch, k.Problem, k.Help, k.Quit})
	for w := 10; w <= 220; w++ {
		out := m.hints(bindings, w)
		assert.Assert(t, lipgloss.Width(out) <= w, "width %d: %q", w, ansi.Strip(out))
		plain := ansi.Strip(out)
		for _, b := range bindings {
			h := b.Help()
			if i := strings.Index(plain, " "+h.Key+" "); i >= 0 {
				assert.Assert(t, strings.Contains(plain, " "+h.Key+" "+h.Desc), "width %d: %q is cut in %q", w, h.Desc, plain)
			}
		}
	}
}

func TestLogColouringKeepsTheText(t *testing.T) {
	m, _ := shopModel(t, 120, 30)
	pen := m.th.Plain()
	for _, txt := range []string{
		"INFO  http: GET /orders/9912 200 14ms",
		"ERROR amqp: dial tcp queue:5672: connect: connection refused",
		"warn worker[1] job 8812 retrying: upstream api returned 503",
		"level=error msg=\"x\" status=502",
		"日本語 ERROR 503 🙂",
		"no level and 404 but not http",
		"",
	} {
		assert.Equal(t, ansi.Strip(m.colorLog(pen, txt)), txt)
	}
	p := theme.NewPalette(true)
	assert.Assert(t, has(find(t, m.colorLog(pen, "GET /x 503 ok"), "503"), fgOf(p.Err), "1"))
	assert.Assert(t, has(find(t, m.colorLog(pen, "no level and 404 but not http"), "404"), fgOf(p.Fg)), "codes are only coloured on HTTP lines")
}
