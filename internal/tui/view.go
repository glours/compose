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
	"slices"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/docker/compose/v5/internal/tui/client"
	"github.com/docker/compose/v5/internal/tui/theme"
)

const (
	minWidth, minHeight = 80, 24
)

type layout int

const (
	layoutTooSmall layout = iota
	layoutCompact
	layoutNormal
	layoutWide
)

// layoutFor derives the layout from the terminal size (design system §1.8).
func layoutFor(w, h int) layout {
	switch {
	case w < minWidth || h < minHeight:
		return layoutTooSmall
	case w < 120 || h < 30:
		return layoutCompact
	case w < 180:
		return layoutNormal
	default:
		return layoutWide
	}
}

// View renders the whole screen. It is deterministic for a given model.
func (m *Model) View() tea.View {
	v := tea.NewView(m.render())
	v.AltScreen = true
	return v
}

func (m *Model) render() string {
	lay := layoutFor(m.w, m.h)
	if lay == layoutTooSmall {
		msg := fmt.Sprintf("terminal too small (needs %dx%d, have %dx%d)", minWidth, minHeight, m.w, m.h)
		return fitScreen(m.th.Plain().Bold(theme.Warn, msg), m.w, m.h)
	}
	if !m.showHelp && m.dialog == nil && m.palette == nil {
		return m.renderBase(lay)
	}
	// behind a modal the screen is dimmed: a read-only copy with the dimmed theme
	behind := *m
	behind.th = m.th.Dimmed()
	lines := strings.Split(behind.renderBase(lay), "\n")
	if m.showHelp {
		lines = overlay(lines, m.helpView(m.w), m.w)
	}
	if m.dialog != nil {
		lines = overlay(lines, m.dialogView(m.w), m.w)
	}
	if m.palette != nil {
		lines = overlay(lines, m.paletteView(m.w, m.h), m.w)
	}
	return strings.Join(lines, "\n")
}

// renderBase draws the screen without its modals.
func (m *Model) renderBase(lay layout) string {
	if m.screen == screenDashboard && m.phase == phaseEngineDown {
		return fitScreen(m.engineDownView(), m.w, m.h)
	}
	parts := []string{m.headerView()}
	bodyH := m.h - 2
	if m.screen == screenDashboard {
		if banner, ok := m.banner(); ok {
			parts = append(parts, banner)
			bodyH--
		}
	}
	var body string
	switch {
	case m.screen == screenProjects:
		body = m.projectsBody(bodyH)
	case m.screen == screenBrowser:
		body = m.browserBody(bodyH)
	case lay == layoutCompact:
		body = m.compactBody(bodyH-1) + "\n" + m.statusLine()
	default:
		body = m.fullBody(lay, bodyH)
	}
	// the footer is always the last row
	parts = append(parts, padLines(body, bodyH))
	parts = append(parts, m.footerView())
	return fitScreen(strings.Join(parts, "\n"), m.w, m.h)
}

// fitScreen pads or crops s to exactly w x h cells, so that the frame never
// scrolls and a smaller frame fully overwrites a larger one.
func fitScreen(s string, w, h int) string {
	lines := strings.Split(s, "\n")
	if len(lines) > h {
		lines = lines[:h]
	}
	for i, l := range lines {
		lines[i] = padTo(ansi.Truncate(l, w, ""), w)
	}
	for len(lines) < h {
		lines = append(lines, strings.Repeat(" ", w))
	}
	return strings.Join(lines, "\n")
}

// padLines adds empty lines to s up to n lines.
func padLines(s string, n int) string {
	if c := strings.Count(s, "\n") + 1; c < n {
		return s + strings.Repeat("\n", n-c)
	}
	return s
}

// center places a block in the middle of a w x h area when there is plenty of
// room, so that a short screen does not hug the top-left corner.
func center(block string, w, h int) string {
	lines := strings.Split(block, "\n")
	if h < 30 || len(lines) > h-6 {
		return block
	}
	bw := 0
	for _, l := range lines {
		bw = max(bw, lipgloss.Width(l))
	}
	if bw < w {
		margin := strings.Repeat(" ", (w-bw)/2)
		for i, l := range lines {
			lines[i] = margin + l
		}
	}
	return strings.Repeat("\n", (h-len(lines))/3) + strings.Join(lines, "\n")
}

func padTo(s string, w int) string {
	if d := w - lipgloss.Width(s); d > 0 {
		return s + strings.Repeat(" ", d)
	}
	return s
}

// ell, dot and rule are the punctuation of the frame, with ASCII fallbacks.
func (m *Model) ell() string  { return m.pick("…", "~") }
func (m *Model) dot() string  { return m.pick("·", "-") }
func (m *Model) rule() string { return m.pick("──", "--") }

func (m *Model) pick(unicode, ascii string) string {
	if m.opts.ASCII {
		return ascii
	}
	return unicode
}

func (m *Model) trunc(s string, w int) string {
	if w <= 0 {
		return ""
	}
	if lipgloss.Width(s) <= w {
		return s
	}
	if w < 2 {
		return ansi.Truncate(s, w, "")
	}
	return ansi.Truncate(s, w, m.ell())
}

func (m *Model) compactBody(h int) string {
	leftW := 25
	return lipgloss.JoinHorizontal(lipgloss.Top, m.compactLeft(leftW, h), m.mainPanel(m.w-leftW, h))
}

// compactLeft is the services panel, sized to its content, and under it a
// small card of the selected service when there is room.
func (m *Model) compactLeft(w, h int) string {
	svcH := min(len(m.rows)+2, h)
	if h-svcH < 4 {
		svcH = h
	}
	left := m.servicesPanel(w, svcH, layoutCompact)
	if svcH < h {
		left += "\n" + m.serviceCard(w, h-svcH, true)
	}
	return left
}

func (m *Model) fullBody(lay layout, h int) string {
	leftW := 56
	if lay == layoutWide {
		leftW = 72
	}
	rightW := m.w - leftW
	actH := min(max(len(m.activity), 1), 6) + 2
	logs := m.mainPanel(rightW, h-actH)
	act := m.activityPanel(rightW, actH)
	right := lipgloss.JoinVertical(lipgloss.Left, logs, act)
	return lipgloss.JoinHorizontal(lipgloss.Top, m.leftColumn(lay, leftW, h), right)
}

// leftColumn stacks the services panel, sized to its rows, the card of the
// selected service and the project card.
func (m *Model) leftColumn(lay layout, w, h int) string {
	svcH := min(len(m.rows)+3, h)
	rest := h - svcH
	if rest < 6 {
		return m.servicesPanel(w, h, lay)
	}
	projH := min(rest, 9)
	if lay == layoutWide {
		projH = min(rest, 10)
	}
	cardH := rest - projH
	if cardH < 6 {
		projH, cardH = rest, 0
	}
	parts := []string{m.servicesPanel(w, svcH, lay)}
	if cardH > 0 {
		parts = append(parts, m.serviceCard(w, cardH, false))
	}
	parts = append(parts, m.projectCard(w, projH, lay))
	return strings.Join(parts, "\n")
}

// title paints the title of a panel: the accent when it has the focus.
func (m *Model) title(focus bool, s string) string {
	if focus {
		return m.th.Plain().Bold(theme.Accent, s)
	}
	return m.th.Plain().Bold(theme.Sub, s)
}

func (m *Model) headerView() string {
	if m.screen != screenDashboard {
		return m.screenHeader()
	}
	pen := m.th.Plain()
	brand := m.brand()
	var counts []string
	n := map[string]int{}
	state := map[string]client.State{}
	order := []string{}
	for _, r := range m.rows {
		g := m.th.Glyph(r.State)
		if r.State == client.NotCreated {
			continue
		}
		if n[g] == 0 {
			order = append(order, g)
			state[g] = r.State
		}
		n[g]++
	}
	for _, g := range order {
		counts = append(counts, pen.Text(theme.Sub, strconv.Itoa(n[g]))+pen.State(state[g], g))
	}

	// right-hand items, by priority: the engine and the clock never go
	right := []string{m.engineBadge()}
	if !m.now.IsZero() {
		right[0] += pen.Sp(1) + pen.Text(theme.Sub, m.now.Format("15:04")) + pen.Sp(1)
	}
	if m.opts.ReadOnly {
		right = append(right, m.pill(theme.Caution, theme.Warn, "READ-ONLY"))
	}
	if m.watching {
		right = append(right, m.pill(theme.Good, theme.OK, "watch: on"))
	} else {
		right = append(right, m.pill(theme.Key, theme.Muted, "watch: off"))
	}
	if m.project.LabelOnly {
		right = append(right, m.pill(theme.Caution, theme.Warn, "label-only"))
	}
	if ctx := oneLine(m.project.Context); ctx != "" && ctx != "default" {
		right = append(right, m.pill(theme.Key, theme.Sub, "ctx "+ctx))
	}
	minLeft := plainWidth(brand) + 8
	used, shown := 0, 0
	for _, r := range right {
		need := plainWidth(r)
		if shown > 0 {
			need++
		}
		if shown > 0 && minLeft+used+need > m.w {
			break
		}
		used += need
		shown++
	}
	var rs strings.Builder
	for i := shown - 1; i >= 0; i-- {
		rs.WriteString(right[i])
		if i > 0 {
			rs.WriteString(pen.Sp(1))
		}
	}
	rightS := rs.String()

	left := brand + pen.Sp(1) + pen.Bold(theme.Fg, m.trunc(oneLine(m.project.Name), 24))
	if len(counts) > 0 {
		left += pen.Sp(2) + strings.Join(counts, pen.Sp(1))
	}
	return lr(pen, left, rightS, m.w)
}

// brand is the pill that opens the header.
func (m *Model) brand() string {
	return m.pill(theme.AccentFill, theme.OnAccent, m.pick("◆ ", "")+"Compose Deck")
}

func (m *Model) engineBadge() string {
	switch {
	case m.phase == phaseEngineDown:
		return m.pill(theme.Danger, theme.Err, m.th.Glyph(client.Failed)+" engine unreachable")
	case m.engineLost:
		return m.pill(theme.Danger, theme.Err, m.th.Glyph(client.Failed)+" engine lost")
	case m.stale:
		return m.pill(theme.Caution, theme.Warn, m.th.Glyph(client.Starting)+" stale")
	case m.phase == phaseLoading || !m.loaded:
		return m.pill(theme.Key, theme.Muted, "connecting"+m.ell())
	default:
		return m.pill(theme.Good, theme.OK, m.th.Glyph(client.Running)+" engine")
	}
}

// banner is the line that names the service in trouble, with what to do.
func (m *Model) banner() (string, bool) {
	if !m.loaded || m.engineLost {
		return "", false
	}
	var probs []row
	for _, r := range m.rows {
		if r.State.Problem() {
			probs = append(probs, r)
		}
	}
	if len(probs) == 0 {
		return m.idleBanner()
	}
	cur, sf, role := probs[0], theme.Caution, theme.Warn
	for i, r := range probs {
		if r.Name == m.selected() {
			cur = probs[i]
		}
		if r.State == client.Unhealthy || r.State == client.Failed {
			sf, role = theme.Danger, theme.Err
		}
	}
	idx := 1
	for i, r := range probs {
		if r.Name == cur.Name {
			idx = i + 1
		}
	}
	pen := m.th.On(sf)
	left := pen.Bold(role, m.pick("▌ ", "| ")) + pen.State(cur.State, m.th.Glyph(cur.State)) + pen.Sp(1) +
		pen.Svc(cur.Index, cur.Name) + pen.Sp(1) + pen.Text(theme.Fg, cur.Detail) +
		pen.Text(theme.Muted, " "+m.dot()+" ") + pen.Text(theme.Sub, fmt.Sprintf("problem %d of %d", idx, len(probs)))
	hint := func(k, d string) string { return pen.Bold(theme.Fg, k) + pen.Text(theme.Sub, " "+d) }
	right := hint("!", "issue") + pen.Sp(2)
	if !m.opts.ReadOnly {
		right += hint("r", "restart") + pen.Sp(1)
	}
	return lr(pen, left, right, m.w), true
}

func (m *Model) footerView() string {
	k := m.keys
	if m.screen != screenDashboard {
		return m.hints(m.visible(m.screenFooterKeys()), m.w)
	}
	// in priority order: what does not fit the width is dropped from the end,
	// except the pinned bindings, which always show
	pinned := []key.Binding{k.Palette, k.Quit}
	verbs := m.verbBindings()
	bindings := append(append([]key.Binding{k.Up, k.Mark, k.UpAll}, verbs...), k.DownAll, k.Watch)
	if m.hasProblem() { // the banner carries the hint otherwise
		bindings = append(bindings, k.Problem)
	}
	bindings = append(bindings, k.Projects, k.Enter, k.Help)
	switch {
	case m.dialog != nil:
		bindings, pinned = []key.Binding{k.Confirm, k.StopOnly, k.Volumes, k.Images, k.Orphans, k.Cancel}, nil
	case m.palette != nil:
		bindings, pinned = []key.Binding{k.Up, k.PaletteRun, k.PaletteFilter, k.PaletteClose}, nil
	case m.tab == tabHealth:
		bindings = append(append([]key.Binding{k.Up, k.LogsTab, k.TabNext, k.UpAll}, verbs...), k.DownAll, k.Watch)
		if m.hasProblem() {
			bindings = append(bindings, k.Problem)
		}
		bindings = append(bindings, k.Projects, k.Help)
	case m.focus == paneLogs:
		bindings = append(append([]key.Binding{k.Up, k.Follow, k.Top, k.Back}, verbs...), k.Help)
	}
	left := m.hintsPinned(m.visible(bindings), m.visible(pinned), m.w)
	pen := m.th.Plain()
	if m.dialog == nil && m.loaded {
		info := fmt.Sprintf("%d services %s %d containers", len(m.rows), m.dot(), len(m.containers))
		if room := m.w - plainWidth(left) - plainWidth(info) - 2; room >= 0 {
			left += pen.Sp(room) + pen.Text(theme.Muted, info)
		}
	}
	return left
}

// hasProblem reports whether a row is in trouble.
func (m *Model) hasProblem() bool {
	for _, r := range m.rows {
		if r.State.Problem() {
			return true
		}
	}
	return false
}

// verbBindings are the verbs offered for the row under the cursor: stop and
// restart when it runs, start when it does not.
func (m *Model) verbBindings() []key.Binding {
	if m.cursor >= len(m.rows) || m.rows[m.cursor].Orphan {
		return nil
	}
	switch m.rows[m.cursor].State {
	case client.Running, client.Healthy, client.Starting, client.Restarting, client.Unhealthy, client.Paused:
		return []key.Binding{m.keys.Stop, m.keys.Restart}
	default:
		return []key.Binding{m.keys.Start}
	}
}

// idleBanner tells that nothing of the stack is up, and how to start it: the
// stack was stopped (its containers exist), or it was never created.
func (m *Model) idleBanner() (string, bool) {
	if len(m.ops) > 0 || len(m.rows) == 0 {
		return "", false
	}
	exited := 0
	for _, r := range m.rows {
		switch r.State {
		case client.NotCreated:
		case client.Stopped, client.Completed, client.Created:
			if !r.Orphan {
				exited++
			}
		default:
			return "", false // something is up, or in trouble
		}
	}
	pen := m.th.On(theme.Caution)
	left := pen.Bold(theme.Warn, m.pick("▌ ", "| "))
	if exited == 0 {
		left += pen.Text(theme.Fg, "not created") + pen.Text(theme.Muted, " "+m.dot()+" ") + pen.Text(theme.Sub, "nothing of this project exists yet")
	} else {
		left += pen.State(client.Stopped, m.th.Glyph(client.Stopped)) + pen.Sp(1) + pen.Text(theme.Fg, "stack stopped") +
			pen.Text(theme.Muted, " "+m.dot()+" ") + pen.Text(theme.Sub, fmt.Sprintf("%d of %d services exited", exited, len(m.rows)))
	}
	right := ""
	if !m.opts.ReadOnly && !m.project.LabelOnly {
		right = pen.Bold(theme.Fg, "U") + pen.Text(theme.Sub, " up") + pen.Sp(1)
	}
	return lr(pen, left, right, m.w), true
}

// visible drops the bindings of the actions that read-only mode disables.
func (m *Model) visible(bindings []key.Binding) []key.Binding {
	if !m.opts.ReadOnly {
		return bindings
	}
	k := m.keys
	mutating := []key.Binding{k.UpAll, k.Restart, k.DownAll, k.Watch, k.Stop, k.Start}
	out := make([]key.Binding, 0, len(bindings))
	for _, b := range bindings {
		if slices.ContainsFunc(mutating, func(x key.Binding) bool { return slices.Equal(b.Keys(), x.Keys()) }) {
			continue
		}
		out = append(out, b)
	}
	return out
}

// screenHeader is the header of the projects screen and of the browser.
func (m *Model) screenHeader() string {
	pen := m.th.Plain()
	left := m.brand() + pen.Sp(1) + pen.Bold(theme.Fg, "Projects")
	right := ""
	if !m.now.IsZero() {
		right = pen.Text(theme.Sub, m.now.Format("15:04")) + pen.Sp(1)
	}
	return lr(pen, left, right, m.w)
}

func (m *Model) statusLine() string {
	pen := m.th.Plain()
	a, ok := m.statusEntry()
	if !ok {
		return pen.Sp(1) + pen.Text(theme.Muted, "no operation yet")
	}
	return pen.Sp(1) + m.activityLine(a, m.w-2, false)
}

// opProgress is the share of the services of a working operation that
// reached their goal.
func (m *Model) opProgress(a activity) (float64, bool) {
	o := m.ops[a.OpID]
	if a.Status != client.OpWorking || o == nil {
		return 0, false
	}
	names := o.services
	total, done := len(names), 0
	if total == 0 {
		total = len(m.rows)
	}
	for _, r := range m.rows {
		if (len(names) == 0 || slices.Contains(names, r.Name)) && !r.Busy && (r.State == client.Running || r.State == client.Healthy) {
			done++
		}
	}
	if total == 0 {
		return 0, false
	}
	return float64(done) / float64(total), true
}

func (m *Model) activityLine(a activity, w int, withCmd bool) string {
	pen := m.th.Plain()
	g, role := m.ell(), theme.Warn
	switch a.Status {
	case client.OpDone:
		g, role = m.th.Glyph(client.Healthy), theme.OK
	case client.OpError:
		g, role = m.th.Glyph(client.Failed), theme.Err
	case client.OpWarning:
		g, role = "!", theme.Warn
	case client.OpWorking:
		g = m.th.Glyph(client.Starting)
	}
	line := pen.Text(role, g) + pen.Sp(1) + pen.Bold(theme.Fg, a.Verb) + pen.Sp(1) + pen.Text(theme.Sub, a.Text)
	if withCmd {
		if frac, ok := m.opProgress(a); ok && w > 50 {
			line += pen.Sp(2) + m.th.Bar(frac, 10)
		}
		if a.Cmd != "" {
			cmd := pen.Text(theme.Muted, "$ "+a.Cmd)
			if plainWidth(line)+plainWidth(cmd)+4 < w {
				return lr(pen, line, cmd, w)
			}
		}
	}
	return pen.Pad(line, w)
}

func (m *Model) servicesPanel(w, h int, lay layout) string {
	pen := m.th.Plain()
	inner := w - 2
	nameW := 0
	for _, r := range m.rows {
		nameW = max(nameW, lipgloss.Width(r.Name))
	}
	nameW = min(max(nameW, 6), 14)
	if lay == layoutCompact {
		nameW = min(nameW, 8)
	}
	lines := make([]string, 0, h)
	if lay != layoutCompact {
		hdr := "    " + padTo("SERVICE", nameW) + " " + padTo("STATE", 16) + " " + padTo("REPL", 5) + " PORTS"
		lines = append(lines, pen.Text(theme.Muted, hdr))
	}
	// keep the cursor visible
	avail := h - 2 - len(lines)
	start := 0
	if m.cursor >= avail {
		start = m.cursor - avail + 1
	}
	for i := start; i < len(m.rows) && len(lines) < h-2; i++ {
		lines = append(lines, m.serviceLine(i, nameW, inner, lay))
	}
	focus := m.focus == paneServices
	title, foot := "[1] Services", ""
	if lay == layoutCompact {
		title = "[1]Svc"
	}
	if n := len(m.marked); n > 0 {
		foot = pen.Text(theme.Accent, fmt.Sprintf("%d marked", n))
	}
	return m.panel(panelSpec{title: m.title(focus, title), foot: foot, lines: lines, w: w, h: h, focus: focus})
}

func (m *Model) serviceLine(i, nameW, inner int, lay layout) string {
	r := m.rows[i]
	pen := m.th.Plain()
	if i == m.cursor && m.focus == paneServices {
		pen = m.th.On(theme.Focus)
	}
	cur, mark := pen.Sp(1), pen.Sp(1)
	if i == m.cursor {
		cur = pen.Bold(theme.Accent, m.pick("▌", ">"))
	}
	if m.marked[r.Name] {
		mark = pen.Bold(theme.Accent, "+")
	}
	state := r.State
	if !m.loaded {
		state = client.NotCreated
	}
	detail := r.Detail
	if !m.loaded {
		detail = "loading"
	}
	paintState := func(s string) string { return pen.State(state, s) }
	paintName := func(s string) string { return pen.Svc(r.Index, s) }
	sub := func(s string) string { return pen.Text(theme.Sub, s) }
	if m.engineLost { // last known state, greyed
		paintState = func(s string) string { return pen.Text(theme.Muted, s) }
		paintName, sub = paintState, paintState
	}
	glyph := paintState(m.th.Glyph(state))
	name := paintName(pen.Pad(m.trunc(r.Name, nameW), nameW))
	var line string
	if lay == layoutCompact {
		if r.Short != "" && m.loaded {
			detail = r.Short
		}
		line = cur + mark + glyph + pen.Sp(1) + name + pen.Sp(1) + paintState(detail)
	} else {
		total := max(r.Total, r.Spec.Replicas)
		replRole := theme.Sub
		if r.Running < total && m.loaded {
			replRole = theme.Warn
		}
		repl := pen.Text(replRole, fmt.Sprintf("%d/%d", r.Running, total))
		if m.engineLost {
			repl = sub(fmt.Sprintf("%d/%d", r.Running, total))
		}
		line = cur + mark + glyph + pen.Sp(1) + name + pen.Sp(1) + pen.Pad(paintState(m.trunc(detail, 16)), 16) + pen.Sp(1) +
			pen.Pad(repl, 5) + pen.Sp(1) + sub(r.Ports)
	}
	return pen.Pad(line, inner)
}

func (m *Model) logsPanel(w, h int) string {
	pen := m.th.Plain()
	inner := w - 4
	rows := h - 2
	filter := m.logFilter()
	scroll := min(m.scroll, max(m.logs.Len(filter)-1, 0))
	lines := m.logs.Tail(filter, rows, scroll)
	prefixW := 0
	for _, l := range lines {
		prefixW = max(prefixW, lipgloss.Width(l.Container))
	}
	prefixW = min(prefixW, 12)
	out := make([]string, 0, rows)
	for _, l := range lines {
		out = append(out, m.logRow(pen, l, prefixW, inner))
	}
	if len(out) == 0 {
		out = append(out, pen.Text(theme.Muted, "waiting for log lines"+m.ell()))
	}
	focus := m.focus == paneLogs
	count := pen.Text(theme.Muted, fmt.Sprintf(" %s %d lines", m.dot(), m.logs.Len(filter)))
	state := pen.Text(theme.OK, m.th.Glyph(client.Running)) + pen.Text(theme.Sub, " follow")
	if !m.follow {
		label := "paused"
		if m.scroll > 0 {
			label = fmt.Sprintf("paused -%d", scroll)
		}
		state = pen.Text(theme.Warn, m.th.Glyph(client.Paused)) + pen.Text(theme.Sub, " "+label)
	}
	return m.panel(panelSpec{title: m.logsTitle(), right: state + count, lines: out, w: w, h: h, pad: 1, focus: focus})
}

// logsTitle is the tabs of the main panel and the services they talk about.
func (m *Model) logsTitle() string {
	pen := m.th.Plain()
	t := m.th.Tab("Logs", m.tab == tabLogs) + m.th.Tab("Health", m.tab == tabHealth)
	names := m.targets()
	if len(names) == 0 {
		return t
	}
	parts := make([]string, len(names))
	for i, n := range names {
		parts[i] = pen.Svc(m.serviceIndex(n), n)
	}
	t += pen.Sp(1) + strings.Join(parts, pen.Text(theme.Muted, " + "))
	if m.tab == tabLogs && len(m.marked) > 0 {
		t += pen.Text(theme.Sub, " (marked)")
	}
	return t
}

func (m *Model) serviceIndex(name string) int {
	for _, r := range m.rows {
		if r.Name == name {
			return r.Index
		}
	}
	return 0
}

func (m *Model) activityPanel(w, h int) string {
	pen := m.th.Plain()
	inner := w - 4
	rows := h - 2
	entries := m.activity
	if len(entries) > rows {
		entries = entries[len(entries)-rows:]
	}
	lines := make([]string, 0, rows)
	for _, a := range entries {
		ts := "        "
		if !a.At.IsZero() {
			ts = a.At.Format("15:04:05")
		}
		lines = append(lines, pen.Text(theme.Muted, ts)+pen.Sp(2)+m.activityLine(a, inner-10, true))
	}
	if len(lines) == 0 {
		lines = append(lines, pen.Text(theme.Muted, "no activity yet"))
	}
	return m.panel(panelSpec{title: m.title(false, "Activity"), lines: lines, w: w, h: h, pad: 1})
}

func (m *Model) engineDownView() string {
	pen := m.th.Plain()
	host := m.project.Host
	if host == "" {
		host = "unknown"
	}
	ctx := m.project.Context
	if ctx == "" {
		ctx = "default"
	}
	retry := backoffFor(m.pingTries)
	lines := []string{
		"",
		pen.Sp(2) + pen.Bold(theme.Err, m.th.Glyph(client.Failed)+" Cannot reach the Docker engine"),
		"",
		pen.Sp(2) + pen.Text(theme.Muted, "context: ") + pen.Text(theme.Fg, ctx),
		pen.Sp(2) + pen.Text(theme.Muted, "host:    ") + pen.Text(theme.Fg, host),
	}
	if m.engineErr != nil {
		lines = append(lines, pen.Sp(2)+pen.Text(theme.Muted, "error:   ")+pen.Text(theme.Err, m.trunc(oneLine(m.engineErr.Error()), m.w-12)))
	}
	lines = append(lines, "",
		pen.Sp(2)+pen.Text(theme.Sub, fmt.Sprintf("retrying in up to %s %s ", retry, m.dot()))+m.th.Keycap("r")+pen.Text(theme.Sub, "retry now")+pen.Sp(1)+m.th.Keycap("q")+pen.Text(theme.Sub, "quit"),
		pen.Sp(2)+pen.Text(theme.Muted, "check: docker context ls "+m.dot()+" docker info"))
	return m.headerView() + "\n" + strings.Join(lines, "\n")
}
