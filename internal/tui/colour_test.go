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
	"fmt"
	"image/color"
	"math/rand/v2"
	"regexp"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
	"gotest.tools/v3/assert"

	"github.com/docker/compose/v5/internal/tui/client"
	"github.com/docker/compose/v5/internal/tui/client/fake"
	"github.com/docker/compose/v5/internal/tui/theme"
)

// run is a piece of text and the SGR parameters it is drawn with.
type run struct{ sgr, text string }

var sgrSeq = regexp.MustCompile(`\x1b\[([0-9;]*)m`)

// runsOf splits a rendered line into runs. The theme paints flat segments,
// each starting from a reset, so the last sequence before a text is its style.
func runsOf(line string) []run {
	var out []run
	cur, last := "", 0
	for _, loc := range sgrSeq.FindAllStringSubmatchIndex(line, -1) {
		if txt := line[last:loc[0]]; txt != "" {
			out = append(out, run{cur, txt})
		}
		cur = line[loc[2]:loc[3]]
		if cur == "0" {
			cur = ""
		}
		last = loc[1]
	}
	if txt := line[last:]; txt != "" {
		out = append(out, run{cur, txt})
	}
	return out
}

// fgOf and bgOf are the SGR parameters that paint a colour.
func fgOf(c color.Color) string { return sgrParams(ansi.NewStyle().ForegroundColor(c).String()) }
func bgOf(c color.Color) string { return sgrParams(ansi.NewStyle().BackgroundColor(c).String()) }

func sgrParams(seq string) string { return strings.TrimSuffix(strings.TrimPrefix(seq, "\x1b["), "m") }

// find returns the first run containing needle, on any line.
func find(t *testing.T, content, needle string) run {
	t.Helper()
	for _, l := range strings.Split(content, "\n") {
		for _, r := range runsOf(l) {
			if strings.Contains(r.text, needle) {
				return r
			}
		}
	}
	t.Fatalf("%q is not on the screen:\n%s", needle, ansi.Strip(content))
	return run{}
}

// has tells whether a run has all the given parameters: a colour from fgOf or
// bgOf, or an attribute such as "1" (bold) or "7" (reverse).
func has(r run, params ...string) bool {
	toks := strings.Split(r.sgr, ";")
	var attrs []string
	for i := 0; i < len(toks); i++ {
		if (toks[i] == "38" || toks[i] == "48") && i+4 < len(toks) && toks[i+1] == "2" {
			i += 4 // the colour is compared whole, below
			continue
		}
		attrs = append(attrs, toks[i])
	}
	for _, p := range params {
		if strings.Contains(p, ";") {
			if !strings.Contains(r.sgr, p) {
				return false
			}
		} else if !slices.Contains(attrs, p) {
			return false
		}
	}
	return true
}

// findOnLine is find restricted to the first line that contains marker.
func findOnLine(t *testing.T, content, marker, needle string) run {
	t.Helper()
	for _, l := range strings.Split(content, "\n") {
		if strings.Contains(ansi.Strip(l), marker) {
			return find(t, l, needle)
		}
	}
	t.Fatalf("no line with %q:\n%s", marker, ansi.Strip(content))
	return run{}
}

func TestColoursFollowTheTheme(t *testing.T) {
	for _, dark := range []bool{true, false} {
		m, _ := shopModel(t, 120, 30)
		if !dark {
			send(m, tea.BackgroundColorMsg{Color: color.White})
		}
		p := theme.NewPalette(dark)
		content := m.View().Content
		lines := strings.Split(content, "\n")

		sel := findOnLine(t, content, "1/1   8080", "unhealthy")
		assert.Assert(t, has(sel, bgOf(p.FocusBg), fgOf(p.Err)), "dark=%v: the selected row is on FocusBg: %q", dark, sel.sgr)
		cache := find(t, content, "cache")
		assert.Assert(t, has(cache, fgOf(p.Svc[1])), "dark=%v: a service name has its hue", dark)
		assert.Assert(t, !has(cache, bgOf(p.FocusBg)), "dark=%v: only the cursor row is selected", dark)

		banner := runsOf(lines[1])
		assert.Assert(t, has(banner[0], bgOf(p.ErrBg)), "dark=%v: the banner is tinted: %q", dark, banner[0].sgr)
		assert.Assert(t, has(find(t, lines[len(lines)-1], "restart"), fgOf(p.Sub)), "dark=%v", dark)
		assert.Assert(t, has(find(t, lines[len(lines)-1], " r "), bgOf(p.KeyBg)), "dark=%v: keycaps are on KeyBg", dark)

		errTok := find(t, content, "ERROR")
		assert.Assert(t, has(errTok, fgOf(p.Err), "1"), "dark=%v: ERROR is bold red: %q", dark, errTok.sgr)
		assert.Assert(t, has(find(t, content, "200"), fgOf(p.OK)), "dark=%v: HTTP 200 is green", dark)
		assert.Assert(t, has(find(t, content, "Services"), fgOf(p.Accent)), "dark=%v: the focused panel's title is accent", dark)
	}
}

func TestADialogDimsWhatIsBehindIt(t *testing.T) {
	m, _ := shopModel(t, 120, 30)
	plain := find(t, m.View().Content, "cache").sgr
	press(m, "D", "v")
	content := m.View().Content
	p := theme.NewPalette(true)
	assert.Assert(t, find(t, content, "cache").sgr != plain, "the screen behind the dialog is dimmed")
	assert.Assert(t, has(find(t, content, "DESTROYS DATA"), bgOf(p.ErrBg), fgOf(p.Err)))
	assert.Assert(t, has(find(t, content, "Down project"), bgOf(p.Panel)), "the dialog is a raised surface")
}

func TestNoColorKeepsTheCues(t *testing.T) {
	m, _ := shopModelOpts(t, 120, 30, Options{NoColor: true})
	content := m.View().Content
	assert.Assert(t, !strings.Contains(content, "38;") && !strings.Contains(content, "48;"), "no colour is emitted")
	assert.Assert(t, has(findOnLine(t, content, "1/1   8080", "unhealthy"), "7"), "the selected row is reversed")
	assert.Assert(t, strings.Contains(content, "┏"), "the focused panel has a heavy border")
	assert.Assert(t, strings.Contains(frame(m), "[1] Services"))

	// what the terminal gets once the renderer drops colours as well
	var out strings.Builder
	w := colorprofile.Writer{Forward: &out, Profile: colorprofile.Ascii}
	_, err := w.WriteString(shopFrame(t, false))
	assert.NilError(t, err)
	assert.Assert(t, !strings.Contains(out.String(), "38;"))
}

func shopFrame(t *testing.T, noColor bool) string {
	m, _ := shopModelOpts(t, 120, 30, Options{NoColor: noColor})
	return m.View().Content
}

// TestFramesAreAlwaysTheSizeOfTheTerminal renders every screen at many sizes,
// with names and logs made of wide, combining and control characters, and
// checks that each line is exactly as wide as the terminal.
func TestFramesAreAlwaysTheSizeOfTheTerminal(t *testing.T) {
	rng := rand.New(rand.NewPCG(7, 11))
	sizes := [][2]int{{80, 24}, {120, 30}, {200, 50}, {80, 60}, {220, 24}}
	for range 6 {
		sizes = append(sizes, [2]int{80 + rng.IntN(141), 24 + rng.IntN(37)})
	}
	screens := map[string][]string{
		"dashboard": nil, "logs": {"enter"}, "health": {"!"}, "help": {"?"}, "dialog": {"D"}, "destructive": {"D", "v", "i"},
		"marked": {"space", "j", "space", "r"},
	}
	wide := []client.LogLine{
		{Service: "api", Container: "api-1", Text: "日本語のログ 🙂 ERROR 宽字符 GET /x 503 " + strings.Repeat("あ", 80)},
		{Service: "db", Container: "dé-1", Text: "e\u0301 combining \x07 bell and tab\tend"},
		{Service: "web", Container: "web-1", Text: "WARN " + strings.Repeat("x", 300)},
	}
	for _, ascii := range []bool{false, true} {
		for _, dark := range []bool{true, false} {
			for _, sz := range sizes {
				for name, keys := range screens {
					m, _ := shopModelOpts(t, sz[0], sz[1], Options{ASCII: ascii})
					if !dark {
						send(m, tea.BackgroundColorMsg{Color: color.White})
					}
					m.project.Name = "プロジェクト🙂shop"
					if ascii {
						m.project.Name = "shop"
					} else {
						send(m, logsMsg{gen: 1, batch: wide})
					}
					cmd := press(m, keys...)
					if name == "health" {
						step(m, cmd) // the inspection behind the Health tab; the other commands are timers
					}
					assertFrameFits(t, m, sz, ascii, name)
				}
			}
		}
	}
}

// assertFrameFits checks that the frame has the height of the terminal, that
// each line has its width and that ASCII mode draws nothing else.
func assertFrameFits(t *testing.T, m *Model, sz [2]int, ascii bool, name string) {
	t.Helper()
	lines := strings.Split(m.View().Content, "\n")
	assert.Equal(t, len(lines), sz[1], "%s %v ascii=%v", name, sz, ascii)
	for i, l := range lines {
		assert.Equal(t, lipgloss.Width(l), sz[0], "%s %v ascii=%v line %d: %q", name, sz, ascii, i, ansi.Strip(l))
		if !ascii {
			continue
		}
		for _, r := range ansi.Strip(l) {
			assert.Assert(t, r < 0x80, "%s %v: non-ASCII %q on line %d: %q", name, sz, r, i, ansi.Strip(l))
		}
	}
}

func TestPickerFramesAreAlwaysTheSizeOfTheTerminal(t *testing.T) {
	here := &client.Target{ConfigFiles: []string{"/home/me/日本語/compose.yaml"}, WorkingDir: "/home/me/日本語"}
	for _, sz := range [][2]int{{80, 24}, {120, 30}, {200, 50}, {131, 41}} {
		for _, keys := range [][]string{nil, {"?"}, {"j", "j"}, {"o"}, {"o", "enter"}} {
			m, _ := pickerModel(t, sz[0], sz[1], here)
			press(m, keys...)
			lines := strings.Split(m.View().Content, "\n")
			assert.Equal(t, len(lines), sz[1], "%v %v", sz, keys)
			for i, l := range lines {
				assert.Equal(t, lipgloss.Width(l), sz[0], "%v %v line %d: %q", sz, keys, i, ansi.Strip(l))
			}
		}
	}
	p, cs := fake.Shop()
	m := New(fake.New(p, cs), newSupervisor(t.Context()), Options{})
	send(m, tea.WindowSizeMsg{Width: 100, Height: 30}, tickMsg(t0), pingMsg{err: errTest, at: t0})
	for i, l := range strings.Split(m.View().Content, "\n") {
		assert.Equal(t, lipgloss.Width(l), 100, "engine down line %d", i)
	}
}

func TestNoColorEmitsNoColourOnAnyScreen(t *testing.T) {
	allowed := map[string]bool{"": true, "0": true, "1": true, "2": true, "7": true, "22": true, "27": true}
	check := func(name string, m *Model) {
		t.Helper()
		for _, mm := range sgrSeq.FindAllStringSubmatch(m.View().Content, -1) {
			for _, p := range strings.Split(mm[1], ";") {
				assert.Assert(t, allowed[p], "%s: colour sequence %q with NO_COLOR", name, mm[0])
			}
		}
	}
	for _, ascii := range []bool{false, true} {
		for name, keys := range map[string][]string{"dashboard": nil, "help": {"?"}, "dialog": {"D", "v"}, "health": {"!"}, "logs": {"enter"}} {
			m, _ := shopModelOpts(t, 120, 30, Options{NoColor: true, ASCII: ascii})
			cmd := press(m, keys...)
			if name == "health" {
				step(m, cmd)
			}
			check(name, m)
		}
	}
	here := &client.Target{ConfigFiles: []string{"/home/me/app/compose.yaml"}, WorkingDir: "/home/me/app"}
	tr := makeTree(t)
	for name, keys := range map[string][]string{"projects": nil, "projects help": {"?"}, "browser": {"o"}, "places": {"o", "tab"}, "typing": {"o", "/"}} {
		hub := testHub(t)
		hub.Here = here
		hub.Dir, hub.HomeDir = tr.src, tr.home
		m := New(nil, newSupervisor(t.Context()), Options{Hub: diskHub{hub}, NoColor: true})
		send(m, tea.WindowSizeMsg{Width: 100, Height: 30}, tickMsg(t0), projectsMsg{list: hub.Projects}, hereMsg{target: *here, ok: true})
		for _, k := range keys {
			drive(m, press(m, k))
		}
		check(name, m)
	}
}

var volName = regexp.MustCompile(`vol\d+_data|a_rather_long_volume_name_number_\d+`)

func TestTheDownDialogNeverHidesHowManyVolumesAreCut(t *testing.T) {
	for _, sz := range [][2]int{{80, 24}, {100, 30}, {200, 50}} {
		for _, n := range []int{1, 3, 8, 30} {
			for _, long := range []bool{false, true} {
				m, _ := shopModel(t, sz[0], sz[1])
				m.project.Volumes = nil
				for i := range n {
					name := fmt.Sprintf("vol%d_data", i)
					if long {
						name = fmt.Sprintf("a_rather_long_volume_name_number_%d_%s", i, strings.Repeat("x", 30))
					}
					m.project.Volumes = append(m.project.Volumes, name)
				}
				press(m, "D", "v")
				f := frame(m)
				lines := strings.Split(f, "\n")
				shown := 0
				in := false // only the dialog's list: the project card behind it names them too
				for _, l := range lines {
					switch {
					case strings.Contains(l, "remove named volumes"):
						in = true
					case strings.Contains(l, "remove images"):
						in = false
					case in:
						shown += len(volName.FindAllString(l, -1))
					}
				}
				if shown == n {
					continue
				}
				// some volumes are not listed: the count says how many
				want := fmt.Sprintf("+%d more", n-shown)
				assert.Assert(t, strings.Contains(f, want), "%v n=%d long=%v: %q missing (shown %d)\n%s", sz, n, long, want, shown, f)
			}
		}
	}
}
