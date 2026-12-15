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
	"bytes"
	"fmt"
	"image/color"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
	"gotest.tools/v3/assert"
	"gotest.tools/v3/golden"

	cc "github.com/docker/compose/v5/internal/tui/composeclient"
	"github.com/docker/compose/v5/internal/tui/composeclient/fake"
	"github.com/docker/compose/v5/internal/tui/ui/theme"
)

// assertFrame checks the one invariant of every screen: exactly h lines of exactly w cells.
func assertFrame(t *testing.T, content string, w, h int, what string) {
	t.Helper()
	lines := strings.Split(content, "\n")
	assert.Equal(t, len(lines), h, "%s: height", what)
	for i, l := range lines {
		if got := ansi.StringWidth(l); got != w {
			t.Fatalf("%s: line %d is %d cells, want %d: %q", what, i, got, w, ansi.Strip(l))
		}
	}
}

type scenario struct {
	name  string
	setup func(t *testing.T) *harness
}

func scenarios() []scenario {
	services := func(t *testing.T) *harness {
		h := newHarness(t, fake.New(), browseOpts)
		h.loaded()
		return h
	}
	return []scenario{
		{"projects", func(t *testing.T) *harness {
			h := newHarness(t, fake.New(), browseOpts)
			h.listLoaded()
			return h
		}},
		{"services", services},
		{"logs", func(t *testing.T) *harness {
			f := fake.New()
			f.AddLog(cc.LogLine{Container: "shop-api-1", Service: "api", Text: "ERROR boom 503 日本語"})
			h := newHarness(t, f, browseOpts)
			h.loaded()
			h.press("l")
			h.until("log", func(m Model) bool { return m.logs.ring != nil && m.logs.ring.Len() == 1 })
			return h
		}},
		{"help", func(t *testing.T) *harness {
			h := services(t)
			h.send(tea.KeyPressMsg{Code: '?', Text: "?"})
			return h
		}},
		{"browse", func(t *testing.T) *harness {
			h := newBrowseHarness(t)
			h.press("o")
			h.inDir("/src/shop")
			return h
		}},
		{"empty", func(t *testing.T) *harness {
			f := fake.New()
			f.SetEmpty()
			h := newHarness(t, f, browseOpts)
			h.listLoaded()
			return h
		}},
		{"invalid", func(t *testing.T) *harness {
			f := fake.New()
			f.SetInvalid(yamlErr)
			h := newHarness(t, f, browseOpts)
			h.listLoaded()
			h.press("enter")
			h.until("listed", func(m Model) bool { return m.loaded })
			return h
		}},
		{"lab", labHarness},
		{"palette", func(t *testing.T) *harness {
			h := services(t)
			h.press(":")
			return h
		}},
		{"palette-typed", func(t *testing.T) *harness {
			h := services(t)
			h.press(":")
			h.typeLine("restart --timeout 5 wor")
			return h
		}},
		{"palette-error", func(t *testing.T) *harness {
			h := services(t)
			h.press(":")
			h.typeLine("restart --bogus ")
			return h
		}},
		{"marked", func(t *testing.T) *harness {
			h := newHarness(t, fake.New(), browseOpts)
			h.loaded()
			h.press("1", "3", "b")
			return h
		}},
		{"stale", func(t *testing.T) *harness {
			f := fake.New()
			f.SetPingErr(assertErr("connection refused"))
			h := newHarness(t, f, browseOpts)
			h.until("stale", func(m Model) bool { return m.stale })
			return h
		}},
	}
}

var frameSizes = [][2]int{{80, 24}, {100, 30}, {119, 40}, {120, 30}, {160, 40}, {200, 50}, {79, 24}, {80, 23}, {10, 3}}

func TestEveryScreenIsExactlyTheTerminal(t *testing.T) {
	for _, sc := range scenarios() {
		for _, mode := range []string{"dark", "light", "ascii", "nocolor"} {
			t.Run(sc.name+"-"+mode, func(t *testing.T) {
				h := sc.setup(t)
				switch mode {
				case "light":
					h.m.th.Dark = false
				case "ascii":
					h.m.th.ASCII = true
				case "nocolor":
					h.m.th.NoColor = true
				}
				for _, sz := range frameSizes {
					h.resize(sz[0], sz[1])
					assertFrame(t, h.m.View().Content, sz[0], sz[1], fmt.Sprintf("%s %s %v", sc.name, mode, sz))
				}
			})
		}
	}
}

var (
	colourSGR = regexp.MustCompile(`\x1b\[[0-9;]*(?:3[0-7]|4[0-7]|9[0-7]|10[0-7]|38;|48;)[0-9;]*m`)
	trueColor = regexp.MustCompile(`\x1b\[[0-9;]*[34]8;2;`)
	indexed   = regexp.MustCompile(`\x1b\[[0-9;]*[34]8;5;`)
)

// TestDegradation is the colour contract: the same frame, written for each
// terminal profile, loses colour but never text, the cursor or the failure mark.
func TestDegradation(t *testing.T) {
	for _, sc := range scenarios() {
		t.Run(sc.name, func(t *testing.T) {
			h := sc.setup(t)
			h.resize(200, 50)
			content := h.m.View().Content
			plain := ansi.Strip(content)
			for _, p := range []struct {
				name string
				prof colorprofile.Profile
			}{{"truecolor", colorprofile.TrueColor}, {"ansi256", colorprofile.ANSI256}, {"ansi", colorprofile.ANSI}, {"ascii", colorprofile.ASCII}, {"notty", colorprofile.NoTTY}} {
				var buf bytes.Buffer
				w := colorprofile.Writer{Forward: &buf, Profile: p.prof}
				_, err := w.WriteString(content)
				assert.NilError(t, err)
				out := buf.String()
				assert.Equal(t, ansi.Strip(out), plain, "%s keeps the text", p.name)
				switch p.name {
				case "truecolor":
					assert.Assert(t, trueColor.MatchString(out), "truecolor frames use 24-bit colour")
				case "ansi256":
					assert.Assert(t, !trueColor.MatchString(out))
				case "ansi":
					assert.Assert(t, !trueColor.MatchString(out) && !indexed.MatchString(out))
				case "ascii":
					assert.Assert(t, !colourSGR.MatchString(out), "no colour: %q", out[:min(len(out), 200)])
				case "notty":
					assert.Assert(t, !strings.Contains(out, "\x1b"), "no escape at all")
				}
			}
		})
	}
}

func TestAsciiThemeUsesOnlyAscii(t *testing.T) {
	for _, sc := range scenarios() {
		if sc.name == "logs" {
			continue // log text is the user's, not ours
		}
		t.Run(sc.name, func(t *testing.T) {
			h := sc.setup(t)
			h.m.th.ASCII = true
			h.m.th.NoColor = true
			for _, sz := range [][2]int{{80, 24}, {200, 50}} {
				h.resize(sz[0], sz[1])
				for _, r := range h.screen() {
					if r > 127 {
						// fixture text of the engine (arrows in ports) is not chrome
						if r == '→' {
							continue
						}
						t.Fatalf("%s %v: non-ASCII %q in\n%s", sc.name, sz, r, h.screen())
					}
				}
			}
		})
	}
}

func sgrFg(c color.Color) string {
	r, g, b, _ := c.RGBA()
	return fmt.Sprintf("38;2;%d;%d;%d", r>>8, g>>8, b>>8)
}

func sgrBg(c color.Color) string {
	r, g, b, _ := c.RGBA()
	return fmt.Sprintf("48;2;%d;%d;%d", r>>8, g>>8, b>>8)
}

func TestSurfacesUseThePalette(t *testing.T) {
	h := newHarness(t, fake.New(), nil)
	h.loaded()
	h.resize(200, 50)
	lines := strings.Split(h.m.View().Content, "\n")
	p := h.m.th.P()
	var banner, selected, header string
	for _, l := range lines {
		switch plain := ansi.Strip(l); {
		case strings.Contains(plain, "services need attention"):
			banner = l
		case strings.Contains(plain, "▸ api"):
			selected = l
		case strings.Contains(plain, "◆ compose"):
			header = l
		}
	}
	assert.Assert(t, strings.Contains(banner, sgrBg(p.ErrBg)), "the alert is on the error surface")
	assert.Assert(t, strings.Contains(selected, sgrBg(p.FocusBg)), "the selected row has the focus surface")
	assert.Assert(t, strings.Contains(header, sgrBg(p.Accent)), "the logo pill is on the accent")
	footer := lines[len(lines)-1]
	assert.Assert(t, strings.Contains(footer, sgrBg(p.KeyBg)), "keycaps have their surface")
	assert.Assert(t, strings.Contains(strings.Join(lines, "\n"), sgrFg(p.Err)), "the failing service is in the error colour")

	h.m.th.Dark = false
	light := h.m.th.P()
	assert.Assert(t, strings.Contains(h.m.View().Content, sgrBg(light.ErrBg)), "light theme uses the light palette")
	assert.Assert(t, !strings.Contains(h.m.View().Content, sgrBg(p.ErrBg)))

	h.m.th.NoColor = true
	assert.Assert(t, !strings.Contains(h.m.View().Content, "48;2;"), "no colour mode has no surface")
}

func TestPalettesAreComplete(t *testing.T) {
	for _, dark := range []bool{true, false} {
		p := theme.Theme{Dark: dark}.P()
		for _, c := range []color.Color{p.Bg, p.Panel, p.Fg, p.Sub, p.Muted, p.Faint, p.Border, p.Accent, p.OnAccent, p.FocusBg, p.OK, p.Warn, p.Err, p.ErrBg, p.WarnBg, p.OKBg, p.KeyBg} {
			assert.Assert(t, c != nil)
		}
		for _, c := range p.Svc {
			assert.Assert(t, c != nil)
		}
	}
}

func TestDimBlendsTowardsTheBackground(t *testing.T) {
	th := theme.Theme{Dark: true}
	dim := th
	dim.Dim = true
	dist := func(a, b color.Color) int {
		ar, ag, ab, _ := a.RGBA()
		br, bg, bb, _ := b.RGBA()
		abs := func(x int) int { return max(x, -x) }
		return abs(int(ar>>8)-int(br>>8)) + abs(int(ag>>8)-int(bg>>8)) + abs(int(ab>>8)-int(bb>>8))
	}
	assert.Assert(t, dist(dim.P().Fg, th.P().Bg) < dist(th.P().Fg, th.P().Bg))
	assert.Assert(t, dist(dim.P().Err, th.P().Bg) < dist(th.P().Err, th.P().Bg))
}

func TestHelpDimsTheScreenBehindIt(t *testing.T) {
	h := newHarness(t, fake.New(), nil)
	h.loaded()
	h.resize(120, 40)
	before := h.m.View().Content
	h.send(tea.KeyPressMsg{Code: '?', Text: "?"})
	after := h.m.View().Content
	p, d := h.m.th.P(), func() theme.Palette { th := h.m.th; th.Dim = true; return th.P() }()
	assert.Assert(t, strings.Contains(before, sgrFg(p.OK)))
	first := strings.Split(after, "\n")[1] // the alert row is untouched by the box
	assert.Assert(t, !strings.Contains(first, sgrBg(p.ErrBg)) && strings.Contains(first, sgrBg(d.ErrBg)), "the screen behind the help is dimmed")
	assert.Assert(t, strings.Contains(after, sgrFg(p.Accent)), "the help itself is not")
}

func TestHeaderDropsTheContextBeforeTheBreadcrumbs(t *testing.T) {
	h := newHarness(t, fake.New(), nil)
	h.loaded()
	h.press("l")
	first := strings.SplitN(h.screen(), "\n", 2)[0]
	assert.Assert(t, strings.Contains(first, "projects › shop › services › logs"), first)
	assert.Assert(t, strings.Contains(first, "engine 29.0 ●"), first)
	h.resize(200, 50)
	assert.Assert(t, strings.Contains(strings.SplitN(h.screen(), "\n", 2)[0], "context desktop-linux"))
}

func TestFooterSeparatorsNeverStartOrEndARow(t *testing.T) {
	for _, sz := range frameSizes {
		if sz[0] < minWidth || sz[1] < minHeight {
			continue
		}
		h := newHarness(t, fake.New(), browseOpts)
		h.loaded()
		h.resize(sz[0], sz[1])
		for _, l := range h.m.layout().footer {
			plain := strings.TrimSpace(ansi.Strip(l))
			assert.Assert(t, !strings.HasPrefix(plain, "│") && !strings.HasSuffix(plain, "│"), "%v: %q", sz, plain)
		}
	}
}

func TestAlertAppearsForAFailingServiceOnly(t *testing.T) {
	h := newHarness(t, fake.New(), nil)
	h.loaded()
	a := h.m.alertSpec()
	assert.Assert(t, a.on)
	assert.Assert(t, strings.Contains(ansi.Strip(a.render(h.m.th, 100, nil)), "api unhealthy · 1 of 8 services need attention"))
	assert.Equal(t, len(a.cap), 2, "logs and restart are offered")

	ro := newHarness(t, fake.New(), func(o *Options) { o.ReadOnly = true })
	ro.loaded()
	assert.Equal(t, len(ro.m.alertSpec().cap), 1, "restart is not offered read-only")

	healthy := fake.New()
	cs := fake.ShopContainers()
	cs[0].Health = cc.HealthHealthy
	healthy.SetContainers(cs)
	hh := newHarness(t, healthy, nil)
	hh.loaded()
	assert.Assert(t, !hh.m.alertSpec().on, "nothing wrong, no alert")
	hh.resize(200, 50)
	assertFrame(t, hh.m.View().Content, 200, 50, "no alert")

	pl := newHarness(t, fake.New(), nil)
	pl.listLoaded()
	assert.Assert(t, !pl.m.alertSpec().on, "an exited project is not an alert")
}

func TestStaleEngineHasABannerInEveryView(t *testing.T) {
	f := fake.New()
	f.SetPingErr(assertErr("connection refused"))
	h := newHarness(t, f, nil)
	h.until("stale", func(m Model) bool { return m.stale })
	a := h.m.alertSpec()
	assert.Assert(t, a.on)
	assert.Assert(t, strings.Contains(ansi.Strip(a.render(h.m.th, 120, nil)), "engine unreachable"))
	assert.Assert(t, strings.Count(h.screen(), "engine unreachable") == 1, "said once, not in the status row too:\n%s", h.screen())
}

func TestStackCounts(t *testing.T) {
	tests := []struct {
		status string
		want   []barSeg
	}{
		{"running(2), exited(1)", []barSeg{{theme.Running, 2}, {theme.Stopped, 1}}},
		{"running(9)", []barSeg{{theme.Running, 9}}},
		{"restarting(1), paused(2), dead(1)", []barSeg{{theme.Restarting, 1}, {theme.Paused, 2}, {theme.Failed, 1}}},
		{"", nil},
		{"weird", nil},
	}
	for _, tt := range tests {
		assert.DeepEqual(t, stackCounts(tt.status), tt.want)
	}
}

func TestSplitBody(t *testing.T) {
	for _, tt := range []struct {
		w, h, rows int
		wide       bool
	}{{80, 24, 4, false}, {119, 40, 4, false}, {120, 29, 4, false}, {120, 30, 4, true}, {200, 50, 1, true}, {200, 50, 6, true}, {200, 50, 60, true}} {
		h := newHarness(t, fake.New(), nil)
		h.listLoaded()
		h.resize(tt.w, tt.h)
		lay := h.m.splitBody(h.m.layout(), tt.rows, heroRows, 8)
		assert.Equal(t, lay.wide, tt.wide, "%v", tt)
		if !lay.wide {
			continue
		}
		assert.Assert(t, lay.hero+lay.main+lay.panel <= lay.bodyRows, "%v: %d+%d+%d > %d", tt, lay.hero, lay.main, lay.panel, lay.bodyRows)
		assert.Equal(t, lay.mainW+1+lay.sideW, tt.w)
		assert.Assert(t, lay.main >= min(tt.rows+3, lay.bodyRows-lay.hero) || lay.main == lay.bodyRows-lay.hero, "the table keeps its rows: %+v", lay)
	}
}

func TestBoxGeometry(t *testing.T) {
	for _, ascii := range []bool{false, true} {
		th := theme.Theme{Dark: true, ASCII: ascii}
		for _, w := range []int{4, 5, 12, 40} {
			for _, title := range []string{"", "x", "a rather long title that does not fit"} {
				for _, right := range []string{"", "right", "a right title that is long too"} {
					out := box(th, title, right, []string{"line", "日本語 wide", strings.Repeat("long ", 20)}, w, 6, theme.Border)
					assertFrame(t, strings.Join(out, "\n"), w, 6, fmt.Sprintf("box %d %q %q", w, title, right))
				}
			}
		}
	}
	th := theme.Theme{Dark: true}
	narrow := ansi.Strip(box(th, "title", "right", nil, 14, 3, theme.Border)[0])
	assert.Assert(t, strings.Contains(narrow, "title") && !strings.Contains(narrow, "right"), "the right title gives way first: %q", narrow)
}

func TestLrKeepsTheRightSide(t *testing.T) {
	th := theme.Theme{Dark: true}
	out := lr(th, strings.Repeat("left ", 30), "RIGHT", 30)
	assert.Equal(t, ansi.StringWidth(out), 30)
	assert.Assert(t, strings.HasSuffix(ansi.Strip(out), "RIGHT"))
}

func TestStateBarWidth(t *testing.T) {
	th := theme.Theme{Dark: true}
	for _, w := range []int{1, 7, 30} {
		for _, segs := range [][]barSeg{nil, {{theme.Running, 1}}, {{theme.Running, 9}, {theme.Stopped, 1}, {theme.Failed, 1}}} {
			assert.Equal(t, ansi.StringWidth(stateBar(th, segs, w)), w)
		}
	}
}

func TestHighlight(t *testing.T) {
	th := theme.Theme{Dark: true}
	p := th.P()
	tests := []struct {
		in         string
		has, hasNo []string
	}{
		{"ERROR amqp: connection refused", []string{sgrFg(p.Err)}, nil},
		{"WARN http: GET /health 503 5001ms", []string{sgrFg(p.Warn), sgrFg(p.Err)}, nil},
		{"INFO GET /api 200 14ms", []string{sgrFg(p.OK), sgrFg(p.Muted)}, nil},
		{"listening on port 8080 and 1234567", nil, []string{sgrFg(p.OK), sgrFg(p.Err), sgrFg(p.Warn)}},
		{"took 404ms", nil, []string{sgrFg(p.Warn)}},
		{"plain line", nil, []string{"38;2"}},
	}
	for _, tt := range tests {
		out := highlight(th, tt.in)
		assert.Equal(t, ansi.Strip(out), tt.in, "the text is untouched")
		for _, s := range tt.has {
			assert.Assert(t, strings.Contains(out, s), "%q should have %s: %q", tt.in, s, out)
		}
		for _, s := range tt.hasNo {
			assert.Assert(t, !strings.Contains(out, s), "%q should not have %s: %q", tt.in, s, out)
		}
	}
	nc := theme.Theme{NoColor: true}
	assert.Equal(t, highlight(nc, "ERROR 500"), "ERROR 500")
}

func TestActivityIsBoundedAndOrdered(t *testing.T) {
	m := New(Options{})
	for i := range activityCap + 10 {
		m = m.withActivity(activityEntry{At: time.Unix(int64(i), 0), Text: strconv.Itoa(i)})
	}
	assert.Equal(t, len(m.activity), activityCap)
	assert.Equal(t, m.activity[0].Text, "10")
	assert.Equal(t, m.activity[len(m.activity)-1].Text, strconv.Itoa(activityCap+9))
}

func TestEventActivityMapping(t *testing.T) {
	m := New(Options{})
	m.project.Name = "shop"
	for _, tt := range []struct {
		ev   cc.Event
		kind theme.Kind
		text string
		ok   bool
	}{
		{cc.Event{Service: "api", Action: "die", ExitCode: 137}, theme.Failed, "exited (137)", true},
		{cc.Event{Service: "api", Action: "die"}, theme.Stopped, "exited (0)", true},
		{cc.Event{Service: "api", Action: "health_status: healthy"}, theme.Healthy, "became healthy", true},
		{cc.Event{Service: "api", Action: "health_status: unhealthy"}, theme.Failed, "became unhealthy", true},
		{cc.Event{Service: "api", Action: "start"}, theme.Running, "started", true},
		{cc.Event{Service: "api", Action: "exec_create: sh"}, 0, "", false},
	} {
		a, ok := m.eventActivity(tt.ev)
		assert.Equal(t, ok, tt.ok, tt.ev.Action)
		if ok {
			assert.Equal(t, a.Kind, tt.kind)
			assert.Equal(t, a.Text, tt.text)
		}
	}
}

func TestActivityFollowsEventsAndOperations(t *testing.T) {
	f := fake.New()
	h := newHarness(t, f, nil)
	h.loaded()
	h.until("events subscribed", func(Model) bool { return f.OpenEventStreams() == 1 })
	f.Emit(cc.Event{ContainerID: "id-db-1", Service: "db", Action: "health_status: unhealthy"})
	h.until("activity", func(m Model) bool { return len(m.activity) == 1 })
	h.press("r")
	h.until("operation", func(m Model) bool { return len(m.activity) == 2 })
	assert.Equal(t, h.m.activity[1].Subject, "operation")
	h.resize(200, 50)
	screen := h.screen()
	assert.Assert(t, strings.Contains(screen, "became unhealthy") && strings.Contains(screen, "restart"), screen)
}

// TestScreenGoldens pins the layout of every screen at the three breakpoints:
// compact (80×24), the first wide layout (120×30) and a big terminal.
func TestScreenGoldens(t *testing.T) {
	for _, sc := range scenarios() {
		if sc.name == "stale" {
			continue // its screen depends on the retries racing the first answers
		}
		for _, sz := range [][2]int{{80, 24}, {120, 30}, {200, 50}} {
			t.Run(fmt.Sprintf("%s-%dx%d", sc.name, sz[0], sz[1]), func(t *testing.T) {
				h := sc.setup(t)
				h.resize(sz[0], sz[1])
				golden.Assert(t, h.screen(), fmt.Sprintf("screen-%s-%dx%d.golden", sc.name, sz[0], sz[1]))
			})
		}
	}
}
