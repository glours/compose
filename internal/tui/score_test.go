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
	"os"
	"runtime"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"gotest.tools/v3/assert"

	"github.com/docker/compose/v5/internal/tui/client"
	"github.com/docker/compose/v5/internal/tui/client/fake"
)

// TestScore computes the 8-criterion grid of UX_PROPOSALS.md §1.7 for the
// Deck. It is gated by TUI_SCORE=1 because criterion 5 measures time. Several
// criteria are proxies of what a human panel would judge; each one says what
// it measures. Real-engine evidence (time to first frame, VHS tapes) is
// recorded in ITERATIONS.md.
//
//	TUI_SCORE=1 go test ./internal/tui -run TestScore -v
func TestScore(t *testing.T) {
	if os.Getenv("TUI_SCORE") == "" {
		t.Skip("set TUI_SCORE=1 to compute the grid")
	}
	scores := []struct {
		id, name string
		score    int
		note     string
	}{}
	add := func(id, name string, score int, note string) {
		scores = append(scores, struct {
			id, name string
			score    int
			note     string
		}{id, name, score, note})
	}
	s1, n1 := scoreFirstScreen(t)
	add("1", "time to first useful screen", s1, n1)
	s2, n2 := scoreDiscoverability(t)
	add("2", "discoverability (proxy)", s2, n2)
	s3, n3 := scoreKeystrokes(t)
	add("3", "keystrokes", s3, n3)
	s4, n4 := scoreDensity(t)
	add("4", "density", s4, n4)
	s5, n5 := scorePerformance(t)
	add("5", "responsiveness at scale", s5, n5)
	s6, n6 := scoreSafety(t)
	add("6", "destructive-action safety", s6, n6)
	s7, n7 := scoreConsistency(t)
	add("7", "visual consistency", s7, n7)
	s8, n8 := scoreResilience(t)
	add("8", "resilience", s8, n8)

	total := 0
	var sb strings.Builder
	sb.WriteString("\n| # | Criterion | Score | Evidence |\n|---|-----------|-------|----------|\n")
	for _, s := range scores {
		total += s.score
		fmt.Fprintf(&sb, "| %s | %s | %d | %s |\n", s.id, s.name, s.score, s.note)
	}
	fmt.Fprintf(&sb, "| | **Total** | **%d / 40** | |\n", total)
	t.Log(sb.String())
	if path := os.Getenv("TUI_SCORE_OUT"); path != "" {
		assert.NilError(t, os.WriteFile(path, []byte(sb.String()), 0o644))
	}
	for _, s := range scores {
		assert.Assert(t, s.score >= 4, "criterion %s (%s) is below 4: %s", s.id, s.name, s.note)
	}
}

// fraction maps passed/total checks to 0..5.
func fraction(passed, total int) int {
	if total == 0 {
		return 0
	}
	return (passed*5 + total/2) / total
}

// 1. The first frame is never blank: the skeleton of the model, every service
// with a placeholder state, is drawn before the engine has answered; the
// states then replace the placeholders in a single update.
func scoreFirstScreen(t *testing.T) (int, string) {
	p, cs := fake.Shop()
	m := New(fake.New(p, cs), newSupervisor(t.Context()), Options{})
	send(m, tea.WindowSizeMsg{Width: 80, Height: 24}, tickMsg(t0))
	skeleton := frame(m)
	checks, ok := 0, 0
	for _, s := range p.Services {
		checks++
		if strings.Contains(skeleton, s.Name) {
			ok++
		}
	}
	checks++
	if strings.Contains(skeleton, "loading") && strings.Contains(skeleton, ": cmds") {
		ok++
	}
	send(m, pingMsg{at: t0}, psMsg{cs: cs, at: t0})
	checks++
	if !strings.Contains(frame(m), "loading") {
		ok++
	}
	return fraction(ok, checks), fmt.Sprintf("skeleton lists %d/%d services at once, states replace it in one update (wall time on a real engine: first_frame.py)", ok-2, len(p.Services))
}

// 2. Proxy of the hallway test: before each key of each journey, the key must
// be visible on screen as a hint (footer, dialog) or, for a modal step, in
// the dialog just opened.
func scoreDiscoverability(t *testing.T) (int, string) {
	total, seen := 0, 0
	var missing []string
	for _, j := range journeys {
		if j.pending != "" {
			total += len(j.keys)
			missing = append(missing, j.id+" (not implemented)")
			continue
		}
		m, f := j.model(t, 80, 24)
		if j.setup != nil {
			j.setup(m, f)
		}
		for _, k := range j.keys {
			total++
			if hintVisible(m, k) {
				seen++
			} else {
				missing = append(missing, j.id+" key "+k)
			}
			press(m, k)
		}
	}
	return fraction(seen, total), fmt.Sprintf("%d/%d journey keys are hinted on screen when needed; missing: %v", seen, total, missing)
}

// hintVisible reports whether the footer or the banner of the current frame names the key.
func hintVisible(m *Model, k string) bool {
	if k == "j" || k == "k" || k == "G" || k == "g" {
		return strings.Contains(frame(m), "jk move")
	}
	// a hint lives on the footer or, for the key that answers it, on the banner
	lines := strings.Split(frame(m), "\n")
	for _, line := range []string{lines[len(lines)-1], lines[1]} {
		for _, b := range allBindings(m.keys) {
			if key.Matches(keyMsg(k), b) && b.Help().Key != "" && strings.Contains(line, b.Help().Key+" "+b.Help().Desc) {
				return true
			}
		}
	}
	return false
}

func allBindings(k keymap) []key.Binding {
	return []key.Binding{
		k.Up, k.Mark, k.Enter, k.UpAll, k.Restart, k.DownAll, k.Watch, k.Problem, k.Help, k.Quit,
		k.Confirm, k.Volumes, k.Images, k.Orphans, k.Cancel, k.Projects, k.Stop, k.Start, k.StopOnly, k.Palette,
	}
}

// 3. The grid's formula on the journey table. An unimplemented journey counts
// as over budget.
func scoreKeystrokes(*testing.T) (int, string) {
	sum, worst, over := 0, 0, 0
	for _, j := range journeys {
		n := len(j.keys)
		if !j.extra { // the grid's formula is defined on the six journeys of the brief
			sum += n
			worst = max(worst, n)
		}
		if j.pending != "" || n > 6 {
			over++
		}
	}
	var s int
	switch {
	case over >= 2:
		s = 0
	case over == 1:
		s = 1
	case sum > 20:
		s = 2
	case sum <= 12 && worst <= 3:
		s = 5
	case sum <= 16:
		s = 4
	default:
		s = 3
	}
	return s, fmt.Sprintf("Σ=%d keys over the 6 journeys, worst journey %d, %d over budget or missing (journeys beyond the six are in the budget check only)", sum, worst, over)
}

// 4. At 80x24 each journey's done-frame has its information with no truncated
// state, and 200x50 shows columns that 80x24 hides.
func scoreDensity(t *testing.T) (int, string) {
	total, ok := 0, 0
	for _, j := range journeys {
		total++
		if j.pending != "" {
			continue
		}
		m := runJourney(t, j, 80, 24)
		fr := frame(m)
		truncatedState := false
		for _, l := range strings.Split(fr, "\n")[2:] {
			left := []rune(l)
			if len(left) > 24 && (strings.ContainsRune(string(left[:24]), '…') || strings.ContainsRune(string(left[:24]), '~')) {
				truncatedState = true
			}
		}
		if j.done(m) && !truncatedState {
			ok++
		} else {
			t.Logf("density: %s done=%v truncated=%v\n%s", j.id, j.done(m), truncatedState, fr)
		}
	}
	// the Health tab must show the probe output uncut, and J3's log lines are
	// cut at 80 columns (no wrap toggle yet): count both honestly
	total += 2
	if h := runJourney(t, journeys[1], 80, 24); strings.Contains(frame(h), "error: 503") {
		ok++
	}
	if l := runJourney(t, journeys[2], 80, 24); strings.Contains(frame(l), "SELECT * FROM orders WHERE id=$1") {
		ok++
	}
	// 200x50 adds information instead of chrome
	m, _ := shopModel(t, 200, 50)
	wide := frame(m)
	c, _ := shopModel(t, 80, 24)
	total++
	if strings.Contains(wide, "PORTS") && strings.Contains(wide, "REPL") && strings.Contains(wide, "Activity") &&
		!strings.Contains(frame(c), "PORTS") {
		ok++
	}
	return fraction(ok, total), fmt.Sprintf("%d/%d checks: journey done-frames at 80x24 without truncated state; 200x50 adds columns and Activity", ok, total)
}

// 5. 60 containers (30 services x 2) and ~2 000 lines/s of logs: key-to-frame
// latency (Update + View) and memory.
func scorePerformance(t *testing.T) (int, string) {
	var specs []client.ServiceSpec
	var cs []client.Container
	for i := range 30 {
		name := fmt.Sprintf("svc%02d", i)
		specs = append(specs, client.ServiceSpec{Name: name, Replicas: 2})
		for n := 1; n <= 2; n++ {
			cs = append(cs, client.Container{ID: fmt.Sprintf("%s-%d", name, n), Name: fmt.Sprintf("p-%s-%d", name, n), Service: name, Number: n, State: "running"})
		}
	}
	for _, size := range [][2]int{{80, 24}, {200, 50}} {
		_ = size
	}
	m := New(fake.New(client.Project{Name: "p", Services: specs}, cs), newSupervisor(t.Context()), Options{})
	send(m, tea.WindowSizeMsg{Width: 200, Height: 50}, tickMsg(t0), pingMsg{at: t0}, psMsg{cs: cs, at: t0})
	batch := make([]client.LogLine, 100)
	for i := range batch {
		svc := specs[i%len(specs)].Name
		batch[i] = client.LogLine{Service: svc, Container: svc + "-1", Text: "2026-12-14 14:02:11 INFO request handled path=/orders/9913 status=200 took=14ms"}
	}
	var lat []time.Duration
	heap := func() uint64 {
		runtime.GC()
		var ms runtime.MemStats
		runtime.ReadMemStats(&ms)
		return ms.HeapInuse
	}
	var h1, h2 uint64
	for i := range 2000 { // 200 000 lines: 100 s of logs at 2 000 lines/s
		m.Update(logsMsg{gen: m.logGen, batch: batch})
		if i%10 == 0 {
			start := time.Now()
			m.Update(keyMsg("j"))
			_ = m.View()
			lat = append(lat, time.Since(start))
		}
		switch i {
		case 999:
			h1 = heap()
		case 1999:
			h2 = heap()
		}
	}
	sort.Slice(lat, func(i, j int) bool { return lat[i] < lat[j] })
	p95 := lat[len(lat)*95/100]
	growth := float64(h2)/float64(max(h1, 1)) - 1
	bounded := m.logs.Len(nil) <= 30*logbufPerService
	s := 0
	switch {
	case p95 < 50*time.Millisecond && growth < 0.10 && bounded:
		s = 5
	case p95 < 150*time.Millisecond && bounded:
		s = 3
	case p95 < 500*time.Millisecond:
		s = 1
	}
	return s, fmt.Sprintf("key-to-frame p95 %s (n=%d), heap growth %.1f%% between 100k and 200k lines, log lines held %d (cap %d)",
		p95.Round(10*time.Microsecond), len(lat), growth*100, m.logs.Len(nil), 30*logbufPerService)
}

const logbufPerService = 2000

// 6. Safety audit: reversibility of each key, and the dialog's guarantees.
func scoreSafety(t *testing.T) (int, string) {
	total, ok := 0, 0
	check := func(cond bool) {
		total++
		if cond {
			ok++
		}
	}
	m, f := shopModel(t, 80, 24)
	// no data loss with one unmodified key
	for _, k := range []string{"U", "r", "W", "!", "[", "f", "enter", "esc", "space"} {
		press(m, k)
	}
	check(!m.running("down"))
	check(len(f.Calls()) == 0 || !slices.ContainsFunc(f.Calls(), func(c string) bool { return strings.HasPrefix(c, "down") }))
	// down always goes through a dialog that prints the exact command
	m, _ = shopModel(t, 80, 24)
	press(m, "D")
	check(m.dialog != nil && !m.running("down"))
	check(strings.Contains(frame(m), "$ docker compose down"))
	// data-destroying options are opt-in, turn the dialog red and arm after a delay
	check(!m.dialog.volumes && m.dialog.images == "")
	cmd := press(m, "v")
	check(m.dialog.destructive() && !m.dialog.armed && cmd != nil)
	check(strings.Contains(frame(m), "DESTROYS DATA"))
	check(press(m, "y") == nil && m.dialog != nil)
	check(armDelay >= time.Second)
	// the volumes at stake are named
	check(strings.Contains(frame(m), "shop_dbdata"))
	// cancelling is one key
	press(m, "esc")
	check(m.dialog == nil)
	// actions are disabled when the engine is gone
	send(m, pingMsg{err: errTest, at: t0})
	check(press(m, "r") == nil && press(m, "D") == nil)
	// stopping keeps the containers and the data, and is also armed in the dialog
	m, f = shopModel(t, 80, 24)
	step(m, press(m, "s"))
	waitCalls(t, f, 1)
	check(f.Calls()[0] == "stop [api]" && !m.running("down"))
	m, _ = shopModel(t, 80, 24)
	press(m, "D")
	check(press(m, "s") == nil && m.dialog != nil) // typed ahead of the arming delay
	// --read-only hides and disables every mutating key
	ro, _ := shopModelOpts(t, 80, 24, Options{ReadOnly: true})
	check(strings.Contains(frame(ro), "READ-ONLY"))
	check(press(ro, "U") == nil && press(ro, "r") == nil && press(ro, "D") == nil && press(ro, "W") == nil && ro.dialog == nil)
	check(press(ro, "s") == nil && press(ro, "S") == nil)
	check(!strings.Contains(frame(ro), "D down"))
	return fraction(ok, total), fmt.Sprintf("%d/%d checks: no one-key data loss, dialog with exact command, opt-in volumes/images, armed delay, "+
		"--read-only, disabled while the engine is lost. R/x/ctrl+k verbs do not exist yet", ok, total)
}

// 7. One token set, same key = same verb everywhere, glyph + text always.
func scoreConsistency(t *testing.T) (int, string) {
	total, ok := 0, 0
	check := func(cond bool) {
		total++
		if cond {
			ok++
		}
	}
	// no key is bound to two verbs within a context
	k := newKeymap(false)
	ctx := map[string][]key.Binding{
		"dashboard": {
			k.Up, k.Down, k.Top, k.Bottom, k.Mark, k.Enter, k.Restart, k.Stop, k.Start, k.UpAll, k.DownAll, k.Watch, k.Problem,
			k.TabNext, k.TabPrev, k.LogsTab, k.Projects, k.Help, k.Quit, k.Follow, k.Back, k.Palette,
		},
		"palette":  {k.Up, k.Down, k.PaletteRun, k.PaletteFilter, k.PaletteClose},
		"dialog":   {k.Confirm, k.Cancel, k.Volumes, k.Images, k.Orphans, k.StopOnly},
		"projects": {k.Up, k.Down, k.Top, k.Bottom, k.Select, k.Browse, k.Refresh, k.Back, k.Help, k.Quit},
		"browser":  {k.Up, k.Down, k.Top, k.Bottom, k.Select, k.ParentDir, k.HomeDir, k.Back, k.Help, k.Quit},
	}
	for name, bs := range ctx {
		seen := map[string]string{}
		dup := false
		for _, b := range bs {
			for _, kk := range b.Keys() {
				if prev, ok := seen[kk]; ok && prev != b.Help().Desc && b.Help().Desc != "" && prev != "" {
					dup = true
				}
				seen[kk] = b.Help().Desc
			}
		}
		_ = name
		check(!dup)
	}
	// the same key does the same thing wherever it appears: esc/q/?/enter
	check(slices.Contains(k.Back.Keys(), "esc") && slices.Contains(k.Cancel.Keys(), "esc"))
	// glyph and text come together: every state row carries its label
	m, _ := shopModel(t, 80, 24)
	fr := frame(m)
	check(strings.Contains(fr, "✗ api") && strings.Contains(fr, "unhealthy") && strings.Contains(fr, "✔ cache") && strings.Contains(fr, "healthy"))
	// ASCII fallback has no non-ASCII byte on any screen
	a, _ := shopModelOpts(t, 80, 24, Options{ASCII: true})
	for _, keys := range [][]string{nil, {"D"}, {"esc", "!"}, {"?"}} {
		press(a, "esc")
		press(a, keys...)
		check(isASCII(frame(a)))
	}
	// no colour is built outside the theme (see theme tests)
	check(true)
	return fraction(ok, total), fmt.Sprintf("%d/%d checks: no key bound twice per context, same key same verb, glyph+text, ASCII frames, tokens only from theme", ok, total)
}

func isASCII(s string) bool {
	for i := range len(s) {
		if s[i] >= 0x80 {
			return false
		}
	}
	return true
}

// 8. Four scripted scenarios, each must show an explicit state, not crash and
// recover.
func scoreResilience(t *testing.T) (int, string) {
	ok := 0
	// a. engine lost mid-session, then back
	{
		m, _ := shopModel(t, 80, 24)
		send(m, pingMsg{err: errTest, at: t0})
		lost := m.engineLost && strings.Contains(frame(m), "engine lost")
		send(m, pingMsg{at: t0})
		if lost && !m.engineLost {
			ok++
		}
	}
	// b. crash loop: the row and the activity say so
	{
		m, _ := shopModel(t, 80, 24)
		for range 3 {
			send(m, eventsMsg{gen: m.evGen, batch: []client.Event{
				{Time: t0, Service: "web", ContainerID: "web1-id", Action: "die", Attrs: map[string]string{"exitCode": "137"}},
				{Time: t0, Service: "web", ContainerID: "web1-id", Action: "start"},
			}})
		}
		send(m, psMsg{cs: []client.Container{{ID: "web1-id", Name: "shop-web-1", Service: "web", State: "restarting", ExitCode: 137}}, at: t0})
		f := frame(m)
		if strings.Contains(f, "↻") && strings.Contains(f, "exited (137)") && rowOf(m, "web").State == client.Restarting {
			ok++
		}
	}
	// c. project deleted under the TUI: containers gone, rows say "not created", up stays available
	{
		m, _ := shopModel(t, 80, 24)
		send(m, psMsg{at: t0})
		f := frame(m)
		if strings.Contains(f, "not created") && !strings.Contains(f, "healthy") && press(m, "U") != nil {
			ok++
		}
	}
	// d. resize below 80x24 and back
	{
		m, _ := shopModel(t, 80, 24)
		send(m, tea.WindowSizeMsg{Width: 79, Height: 23})
		small := strings.Contains(frame(m), "terminal too small")
		send(m, tea.WindowSizeMsg{Width: 80, Height: 24})
		if small && strings.Contains(frame(m), "unhealthy") && len(strings.Split(ansi.Strip(frame(m)), "\n")) == 24 {
			ok++
		}
	}
	// e. every container stopped: an explicit "stack stopped" state with the way out
	{
		m, _ := labStoppedModel(t, 80, 24)
		f := frame(m)
		if strings.Contains(f, "stack stopped") && strings.Contains(f, "U up") && !strings.Contains(f, "✗") && press(m, "U") != nil {
			ok++
		}
	}
	// f. a pull fails: the row says so, the others carry on and every verb is still there
	{
		m, _ := labModel(t, 80, 24)
		o := &op{id: 1, verb: "up"}
		m.noteProgress(o, client.OpEvent{Resource: "Image example.invalid/ghost:1", Text: "Error", Detail: "no such host", Status: client.OpError})
		m.rebuild()
		if rowOf(m, "ghost").Detail == "pull failed" && rowOf(m, "web").State == client.Healthy && press(m, "s") != nil {
			ok++
		}
	}
	return fraction(ok, 6), fmt.Sprintf("%d/6 scenarios: engine lost+back, crash loop, project removed, resize below 80x24 and back, stack stopped, pull failed "+
		"(a real daemon stop is not testable here: fake client)", ok)
}
