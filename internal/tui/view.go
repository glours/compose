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
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/docker/compose/v5/internal/tui/client"
)

const (
	minWidth, minHeight = 80, 24
	activityHeight      = 8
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
		return fitScreen(m.th.Warn.Render(msg), m.w, m.h)
	}
	if m.screen == screenDashboard && m.phase == phaseEngineDown {
		return fitScreen(m.engineDownView(), m.w, m.h)
	}
	header := m.headerView()
	footer := m.footerView()
	bodyH := m.h - 2
	var body string
	switch {
	case m.screen == screenProjects:
		body = m.projectsBody(bodyH)
	case m.screen == screenBrowser:
		body = m.browserBody(bodyH)
	case lay == layoutCompact:
		body = m.compactBody(bodyH - 1)
		body += "\n" + m.statusLine()
	default:
		body = m.fullBody(lay, bodyH)
	}
	screen := fitScreen(strings.Join([]string{header, body, footer}, "\n"), m.w, m.h)
	if m.showHelp {
		screen = strings.Join(overlay(strings.Split(screen, "\n"), m.helpView(m.w), m.w), "\n")
	}
	if m.dialog != nil {
		screen = strings.Join(overlay(strings.Split(screen, "\n"), m.dialogView(m.w), m.w), "\n")
	}
	return screen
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
	left := m.servicesPanel(leftW, h, layoutCompact)
	right := m.mainPanel(m.w-leftW, h)
	return lipgloss.JoinHorizontal(lipgloss.Top, left, right)
}

func (m *Model) fullBody(lay layout, h int) string {
	leftW := 56
	if lay == layoutWide {
		leftW = 72
	}
	left := m.servicesPanel(leftW, h, lay)
	rightW := m.w - leftW
	logs := m.mainPanel(rightW, h-activityHeight)
	act := m.activityPanel(rightW, activityHeight)
	right := lipgloss.JoinVertical(lipgloss.Left, logs, act)
	return lipgloss.JoinHorizontal(lipgloss.Top, left, right)
}

// box draws a titled panel of exactly w x h cells around lines.
func (m *Model) box(title, footer string, lines []string, w, h int, focus bool) string {
	hz, vt, tl, tr, bl, br := "─", "│", "┌", "┐", "└", "┘"
	if m.opts.ASCII {
		hz, vt, tl, tr, bl, br = "-", "|", "+", "+", "+", "+"
	}
	bs := m.th.Border
	if focus {
		bs = m.th.BorderFocus
	}
	inner := w - 2
	top := tl + hz + title
	if d := inner - lipgloss.Width(top) + 1; d > 0 {
		top += strings.Repeat(hz, d)
	} else {
		top = ansi.Truncate(top, inner+1, "")
	}
	top += tr
	bottom := bl + strings.Repeat(hz, inner) + br
	if footer != "" {
		f := hz + footer + hz
		if lipgloss.Width(f) < inner {
			bottom = bl + strings.Repeat(hz, inner-lipgloss.Width(f)-1) + f + hz + br
		}
	}
	out := make([]string, 0, h)
	out = append(out, bs.Render(top))
	for i := range h - 2 {
		l := ""
		if i < len(lines) {
			l = lines[i]
		}
		l = padTo(ansi.Truncate(l, inner, ""), inner)
		out = append(out, bs.Render(vt)+l+bs.Render(vt))
	}
	out = append(out, bs.Render(bottom))
	return strings.Join(out, "\n")
}

func (m *Model) headerView() string {
	if m.screen != screenDashboard {
		return m.screenHeader()
	}
	var counts []string
	n := map[string]int{}
	order := []string{}
	for _, r := range m.rows {
		g := m.th.Glyph(r.State)
		if r.State == client.NotCreated {
			continue
		}
		if n[g] == 0 {
			order = append(order, g)
		}
		n[g]++
	}
	for _, g := range order {
		counts = append(counts, fmt.Sprintf("%d%s", n[g], g))
	}
	left := m.th.Header.Render(" Compose Deck ") + m.pick("▸", ">") + " " + m.trunc(oneLine(m.project.Name), 24)
	if len(counts) > 0 {
		left += "  " + strings.Join(counts, " ")
	}
	if m.watching {
		left += "  " + m.th.OK.Render("watch: on")
	} else {
		left += "  " + m.th.Muted.Render("watch: off")
	}
	if m.project.LabelOnly {
		left += "  " + m.th.Warn.Render("label-only")
	}
	if m.opts.ReadOnly {
		left += "  " + m.th.Warn.Render("READ-ONLY")
	}
	right := m.engineBadge()
	if !m.now.IsZero() {
		right += "  " + m.now.Format("15:04")
	}
	// the engine badge and the clock win over the rest of the header
	if room := m.w - lipgloss.Width(right) - 2; lipgloss.Width(left) > room {
		left = ansi.Truncate(left, max(room, 0), "")
	}
	gap := max(m.w-lipgloss.Width(left)-lipgloss.Width(right)-1, 1)
	return left + strings.Repeat(" ", gap) + right
}

func (m *Model) engineBadge() string {
	switch {
	case m.phase == phaseEngineDown:
		return m.th.Error.Render(m.th.Glyph(client.Failed) + " engine unreachable")
	case m.engineLost:
		return m.th.Error.Render(m.th.Glyph(client.Failed) + " engine lost")
	case m.stale:
		return m.th.Warn.Render(m.th.Glyph(client.Starting) + " stale")
	case m.phase == phaseLoading || !m.loaded:
		return m.th.Muted.Render("connecting" + m.ell())
	default:
		return m.th.OK.Render(m.th.Glyph(client.Running) + " engine")
	}
}

func (m *Model) footerView() string {
	k := m.keys
	if m.screen != screenDashboard {
		return m.hints(m.screenFooterKeys())
	}
	// in priority order: what does not fit the width is dropped from the end
	bindings := []key.Binding{k.Up, k.Mark, k.UpAll, k.Restart, k.DownAll, k.Watch, k.Problem, k.Projects, k.Help, k.Quit, k.Enter}
	switch {
	case m.dialog != nil:
		bindings = []key.Binding{k.Confirm, k.Volumes, k.Images, k.Orphans, k.Cancel}
	case m.tab == tabHealth:
		bindings = []key.Binding{k.Up, k.LogsTab, k.TabNext, k.UpAll, k.Restart, k.DownAll, k.Watch, k.Problem, k.Help, k.Quit, k.Projects}
	case m.focus == paneLogs:
		bindings = []key.Binding{k.Up, k.Follow, k.Top, k.Back, k.Restart, k.Help, k.Quit}
	}
	return m.hints(m.visible(bindings))
}

// visible drops the bindings of the actions that read-only mode disables.
func (m *Model) visible(bindings []key.Binding) []key.Binding {
	if !m.opts.ReadOnly {
		return bindings
	}
	k := m.keys
	out := make([]key.Binding, 0, len(bindings))
	for _, b := range bindings {
		if slices.Equal(b.Keys(), k.UpAll.Keys()) || slices.Equal(b.Keys(), k.Restart.Keys()) || slices.Equal(b.Keys(), k.DownAll.Keys()) || slices.Equal(b.Keys(), k.Watch.Keys()) {
			continue
		}
		out = append(out, b)
	}
	return out
}

// hints renders key bindings as the footer line, keeping as many as fit.
func (m *Model) hints(bindings []key.Binding) string {
	var parts []string
	width := 1
	for _, b := range bindings {
		h := b.Help()
		if h.Key == "" || (h.Key == "P" && m.hub == nil) {
			continue
		}
		p := h.Key + " " + h.Desc
		need := lipgloss.Width(p)
		if len(parts) > 0 {
			need += 2
		}
		if width+need > m.w {
			break
		}
		width += need
		parts = append(parts, p)
	}
	return " " + m.th.Muted.Render(strings.Join(parts, "  "))
}

// screenHeader is the header of the projects screen and of the browser.
func (m *Model) screenHeader() string {
	left := m.th.Header.Render(" Compose Deck ") + m.pick("▸", ">") + " " + m.th.Header.Render("Projects")
	right := ""
	if !m.now.IsZero() {
		right = m.now.Format("15:04")
	}
	return left + strings.Repeat(" ", max(m.w-lipgloss.Width(left)-lipgloss.Width(right)-1, 1)) + right
}

func (m *Model) statusLine() string {
	a, ok := m.lastActivity()
	if !ok {
		return " " + m.th.Muted.Render("no operation yet")
	}
	return " " + m.activityLine(a, m.w-2, false)
}

func (m *Model) activityLine(a activity, w int, withCmd bool) string {
	g, st := m.ell(), m.th.Warn
	switch a.Status {
	case client.OpDone:
		g, st = m.th.Glyph(client.Healthy), m.th.OK
	case client.OpError:
		g, st = m.th.Glyph(client.Failed), m.th.Error
	case client.OpWarning:
		g, st = "!", m.th.Warn
	case client.OpWorking:
		g = m.th.Glyph(client.Starting)
	}
	line := st.Render(g) + " " + a.Verb + " " + a.Text
	if withCmd && a.Cmd != "" {
		cmdW := lipgloss.Width(a.Cmd) + 2
		if lipgloss.Width(line)+cmdW+2 < w {
			line = padTo(line, w-cmdW) + m.th.Muted.Render("$ "+a.Cmd)
		}
	}
	return m.trunc(line, w)
}

func (m *Model) servicesPanel(w, h int, lay layout) string {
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
		lines = append(lines, m.th.Muted.Render(m.trunc(hdr, inner)))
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
	title := "[1] Services"
	if lay == layoutCompact {
		title = "[1]Svc"
	}
	return m.box(title+" ", m.markedNote(), lines, w, h, m.focus == paneServices)
}

func (m *Model) markedNote() string {
	if n := len(m.marked); n > 0 {
		return fmt.Sprintf("%d marked", n)
	}
	return ""
}

func (m *Model) serviceLine(i, nameW, inner int, lay layout) string {
	r := m.rows[i]
	cur, mark := " ", " "
	if i == m.cursor {
		cur = ">"
	}
	if m.marked[r.Name] {
		mark = "+"
	}
	state := r.State
	if !m.loaded {
		state = client.NotCreated
	}
	glyph := m.th.ForState(state).Render(m.th.Glyph(state))
	detail := r.Detail
	if !m.loaded {
		detail = "loading"
	}
	name := padTo(m.trunc(r.Name, nameW), nameW)
	var line string
	if lay == layoutCompact {
		line = cur + mark + glyph + " " + name + " " + m.th.ForState(state).Render(detail)
	} else {
		repl := fmt.Sprintf("%d/%d", r.Running, max(r.Total, r.Spec.Replicas))
		line = cur + mark + glyph + " " + name + " " + padTo(m.th.ForState(state).Render(m.trunc(detail, 16)), 16) + " " + padTo(repl, 5) + " " + r.Ports
	}
	line = m.trunc(line, inner)
	if i == m.cursor && m.focus == paneServices {
		return m.th.Selected.Render(padTo(ansi.Strip(line), inner))
	}
	if m.engineLost { // last known state, greyed
		return m.th.Muted.Render(ansi.Strip(line))
	}
	return line
}

func (m *Model) logsPanel(w, h int) string {
	inner := w - 2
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
	sep := "│"
	if m.opts.ASCII {
		sep = "|"
	}
	for _, l := range lines {
		if l.Kind == client.LogStatus {
			out = append(out, m.th.Muted.Render(m.trunc(m.rule()+" "+l.Text+" "+m.rule(), inner)))
			continue
		}
		style := m.th.ServiceStyle(m.serviceIndex(l.Service))
		out = append(out, style.Render(padTo(m.trunc(l.Container, prefixW), prefixW))+" "+sep+" "+m.trunc(l.Text, inner-prefixW-3))
	}
	if len(out) == 0 {
		out = append(out, m.th.Muted.Render(" waiting for log lines"+m.ell()))
	}
	title := m.tabTitle()
	if names := m.targets(); len(names) > 0 {
		title += m.logsTitle(names)
	}
	state := "follow"
	if !m.follow {
		state = "paused"
		if m.scroll > 0 {
			state = fmt.Sprintf("paused -%d", scroll)
		}
	}
	footer := fmt.Sprintf("%s %s %d lines", state, m.dot(), m.logs.Len(filter))
	return m.box(title+" ", footer, out, w, h, m.focus == paneLogs)
}

func (m *Model) logsTitle(names []string) string {
	t := strings.Join(names, " + ")
	if len(m.marked) > 0 {
		t += " (marked)"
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
	inner := w - 2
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
		lines = append(lines, m.th.Muted.Render(ts)+"  "+m.activityLine(a, inner-10, true))
	}
	if len(lines) == 0 {
		lines = append(lines, m.th.Muted.Render(" no activity yet"))
	}
	return m.box("Activity ", "", lines, w, h, false)
}

func (m *Model) engineDownView() string {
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
		m.th.Error.Render("  " + m.th.Glyph(client.Failed) + " Cannot reach the Docker engine"),
		"",
		"  context: " + ctx,
		"  host:    " + host,
	}
	if m.engineErr != nil {
		lines = append(lines, "  error:   "+m.trunc(oneLine(m.engineErr.Error()), m.w-12))
	}
	lines = append(lines, "", fmt.Sprintf("  retrying in up to %s %s r retry now %s q quit", retry, m.dot(), m.dot()), "  check: docker context ls "+m.dot()+" docker info")
	return m.headerView() + "\n" + strings.Join(lines, "\n")
}
