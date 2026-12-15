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
	"regexp"
	"slices"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/docker/compose/v5/internal/tui/client"
	"github.com/docker/compose/v5/internal/tui/theme"
)

// onTabKey handles the keys that work in both panes: the problem jump and
// the main panel's tabs.
func (m *Model) onTabKey(msg tea.KeyPressMsg) bool {
	switch {
	case key.Matches(msg, m.keys.Problem):
		m.nextProblem()
	case key.Matches(msg, m.keys.TabNext), key.Matches(msg, m.keys.TabPrev):
		m.tab = map[tab]tab{tabLogs: tabHealth, tabHealth: tabLogs}[m.tab]
	case key.Matches(msg, m.keys.LogsTab):
		m.tab = tabLogs
	default:
		return false
	}
	return true
}

// nextProblem moves the cursor to the next service that needs attention and
// opens its Health tab.
func (m *Model) nextProblem() {
	n := len(m.rows)
	for i := 1; i <= n; i++ {
		idx := (m.cursor + i) % n
		if m.rows[idx].State.Problem() {
			m.cursor, m.scroll, m.tab, m.focus = idx, 0, tabHealth, paneServices
			return
		}
	}
	m.pushActivity(activity{At: m.now, Verb: "problem", Status: client.OpDone, Text: "no service needs attention"})
}

// mainPanel is the right-hand panel of the selected tab.
func (m *Model) mainPanel(w, h int) string {
	if m.tab == tabHealth {
		return m.healthPanel(w, h)
	}
	return m.logsPanel(w, h)
}

// focusContainer is the container the Health tab talks about: the selected
// service's first container with a problem, else its first container.
func (m *Model) focusContainer() client.Container {
	var cs []client.Container
	for _, c := range m.containers {
		if c.Service == m.selected() && !c.OneOff {
			cs = append(cs, c)
		}
	}
	slices.SortFunc(cs, func(a, b client.Container) int {
		if d := a.Number - b.Number; d != 0 {
			return d
		}
		return strings.Compare(a.Name, b.Name)
	})
	for _, c := range cs {
		if client.ContainerState(c).Problem() {
			return c
		}
	}
	if len(cs) > 0 {
		return cs[0]
	}
	return client.Container{}
}

// inspectCmd asks the engine about the container of the Health tab, once.
func (m *Model) inspectCmd() tea.Cmd {
	if m.tab != tabHealth || m.phase != phaseDashboard {
		return nil
	}
	id := m.focusContainer().ID
	if id == "" || m.inflight[id] {
		return nil
	}
	if _, ok := m.details[id]; ok {
		return nil
	}
	if _, failed := m.detailErr[id]; failed {
		return nil
	}
	m.inflight[id] = true
	c, ctx, sess := m.c, m.sup.ctx, m.sess
	return func() tea.Msg {
		d, err := c.Inspect(ctx, id)
		return inspectMsg{sess: sess, id: id, detail: d, err: err, at: time.Now()}
	}
}

func (m *Model) onInspect(msg inspectMsg) {
	delete(m.inflight, msg.id)
	m.now = msg.at
	if msg.err != nil {
		m.detailErr[msg.id] = oneLine(msg.err.Error())
		return
	}
	m.details[msg.id] = msg.detail
}

// errorLines keeps the last n useful lines of an error message: a build
// error comes with the Dockerfile excerpt, rules and blank lines included.
func errorLines(msg string, n int) []string {
	var out []string
	for _, l := range strings.Split(msg, "\n") {
		l = oneLine(strings.TrimSpace(l))
		if l == "" || strings.Trim(l, "-") == "" {
			continue
		}
		out = append(out, l)
	}
	if len(out) > n {
		out = out[len(out)-n:]
	}
	return out
}

var errorLine = regexp.MustCompile(`(?i)\b(error|fatal|panic|exception|fail(ed|ure)?)\b`)

// section is the header line of a block of the Health tab, with muted meta
// on the right.
func (m *Model) section(title, meta string) string {
	pen := m.th.Plain()
	line := pen.Bold(theme.Fg, title)
	if meta != "" {
		line += pen.Sp(2) + pen.Text(theme.Muted, meta)
	}
	return line
}

// healthLines builds the content of the Health tab for the selected service.
func (m *Model) healthLines() []string {
	svc := m.selected()
	if svc == "" {
		return nil
	}
	pen := m.th.Plain()
	r := m.rows[m.cursor]
	c := m.focusContainer()
	d, haveDetail := m.details[c.ID]
	sf, role := stateSurface(r.State)
	head := m.th.On(sf).Bold(role, " "+m.th.Glyph(r.State)+" "+r.Detail+" ")
	if haveDetail && d.FailingStreak > 0 {
		head += pen.Sp(1) + pen.Text(theme.Sub, fmt.Sprintf("failing streak %d", d.FailingStreak))
	}
	lines := []string{head}
	if f, ok := m.failures[svc]; ok {
		lines = append(lines, m.section("Last operation", f.kind+" failed"))
		for _, l := range errorLines(f.msg, 4) {
			lines = append(lines, pen.Text(theme.Err, l))
		}
	}
	switch {
	case c.ID == "":
		return append(lines, pen.Text(theme.Muted, "no container yet"))
	case m.detailErr[c.ID] != "":
		lines = append(lines, pen.Text(theme.Warn, "cannot inspect: "+m.detailErr[c.ID]))
	case !haveDetail:
		lines = append(lines, pen.Text(theme.Muted, "inspecting"+m.ell()))
	default:
		lines = append(lines, m.probeLines(d)...)
	}
	lines = append(lines, m.section("Context", ""), m.dependsLine(svc))
	if haveDetail {
		lines = append(lines, pen.Text(theme.Sub, fmt.Sprintf("restarts %d %s OOM %s %s exit %d", d.RestartCount, m.dot(), yesNo(d.OOMKilled), m.dot(), d.ExitCode)))
		if d.Error != "" {
			lines = append(lines, pen.Text(theme.Err, "error: "+oneLine(d.Error)))
		}
	}
	lines = append(lines, m.section("Recent errors", "in "+svc+" logs"))
	errs := m.recentErrors(svc, 3)
	if len(errs) == 0 {
		errs = []string{pen.Text(theme.Muted, "none")}
	}
	return append(lines, errs...)
}

// stateSurface is the surface and role that mark a state on a pill.
func stateSurface(st client.State) (theme.Surface, theme.Role) {
	switch theme.StateRole(st) {
	case theme.OK:
		return theme.Good, theme.OK
	case theme.Warn:
		return theme.Caution, theme.Warn
	case theme.Err:
		return theme.Danger, theme.Err
	default:
		return theme.Key, theme.Muted
	}
}

func (m *Model) probeLines(d client.Detail) []string {
	pen := m.th.Plain()
	if len(d.Test) == 0 {
		return []string{pen.Text(theme.Muted, "no healthcheck")}
	}
	test := d.Test
	if len(test) > 1 && (test[0] == "CMD" || test[0] == "CMD-SHELL") {
		test = test[1:]
	}
	meta := fmt.Sprintf("every %s %s timeout %s %s retries %d %s start %s", d.Interval, m.dot(), d.Timeout, m.dot(), d.Retries, m.dot(), d.StartPeriod)
	lines := []string{
		m.section("Healthcheck", meta),
		pen.Text(theme.Muted, "test  ") + pen.Text(theme.Fg, oneLine(strings.Join(test, " "))),
		m.section("Last probes", ""),
	}
	probes := d.Probes
	if len(probes) > 4 {
		probes = probes[len(probes)-4:]
	}
	for i := len(probes) - 1; i >= 0; i-- {
		p := probes[i]
		glyph, role := m.th.Glyph(client.Healthy), theme.OK
		if p.ExitCode != 0 {
			glyph, role = m.th.Glyph(client.Failed), theme.Err
		}
		lines = append(lines, pen.Text(theme.Muted, p.Start.Format("15:04:05"))+pen.Sp(1)+pen.Text(role, glyph)+pen.Sp(1)+
			pen.Bold(role, fmt.Sprintf("exit %d", p.ExitCode))+pen.Sp(1)+pen.Text(theme.Fg, oneLine(p.Output)))
	}
	return lines
}

func (m *Model) dependsLine(svc string) string {
	pen := m.th.Plain()
	deps := m.dependsParts(svc)
	if len(deps) == 0 {
		return pen.Text(theme.Muted, "depends_on  ") + pen.Text(theme.Muted, "none")
	}
	return pen.Text(theme.Muted, "depends_on  ") + strings.Join(deps, pen.Text(theme.Muted, " "+m.dot()+" "))
}

// recentErrors returns the last n log lines of a service that look like errors.
func (m *Model) recentErrors(svc string, n int) []string {
	pen := m.th.Plain()
	var out []string
	lines := m.logs.Tail(map[string]bool{svc: true}, 200, 0)
	for i := len(lines) - 1; i >= 0 && len(out) < n; i-- {
		if errorLine.MatchString(lines[i].Text) {
			out = append(out, pen.Text(theme.Err, lines[i].Text))
		}
	}
	return out
}

func yesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

func (m *Model) healthPanel(w, h int) string {
	inner := w - 4
	lines := m.healthLines()
	wrapped := make([]string, 0, len(lines))
	for _, l := range lines {
		// probe output and errors are the point of this tab: wrap, don't cut
		wrapped = append(wrapped, strings.Split(ansi.Wrap(l, inner, ""), "\n")...)
	}
	return m.panel(panelSpec{title: m.logsTitle(), lines: wrapped, w: w, h: h, pad: 1, focus: m.focus == paneLogs})
}
