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

func (m *Model) tabTitle() string {
	if m.tab == tabHealth {
		return "Logs [Health] "
	}
	return "[Logs] Health "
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

var errorLine = regexp.MustCompile(`(?i)\b(error|fatal|panic|exception|fail(ed|ure)?)\b`)

// healthLines builds the content of the Health tab for the selected service.
func (m *Model) healthLines() []string {
	svc := m.selected()
	if svc == "" {
		return nil
	}
	r := m.rows[m.cursor]
	c := m.focusContainer()
	d, haveDetail := m.details[c.ID]
	head := fmt.Sprintf("%s %s %s %s", svc, m.dot(), m.th.ForState(r.State).Render(m.th.Glyph(r.State)), r.Detail)
	if haveDetail && d.FailingStreak > 0 {
		head += fmt.Sprintf(" %s failing streak %d", m.dot(), d.FailingStreak)
	}
	lines := []string{head}
	switch {
	case c.ID == "":
		return append(lines, m.th.Muted.Render("no container yet"))
	case m.detailErr[c.ID] != "":
		lines = append(lines, m.th.Warn.Render("cannot inspect: "+m.detailErr[c.ID]))
	case !haveDetail:
		lines = append(lines, m.th.Muted.Render("inspecting"+m.ell()))
	default:
		lines = append(lines, m.probeLines(d)...)
	}
	lines = append(lines, m.th.Muted.Render(m.rule()+" context "+m.rule()), m.dependsLine(svc))
	if haveDetail {
		lines = append(lines, fmt.Sprintf("restarts %d %s OOM %s %s exit %d", d.RestartCount, m.dot(), yesNo(d.OOMKilled), m.dot(), d.ExitCode))
		if d.Error != "" {
			lines = append(lines, m.th.Error.Render("error: "+oneLine(d.Error)))
		}
	}
	lines = append(lines, m.th.Muted.Render(m.rule()+" recent errors in "+svc+" logs "+m.rule()))
	errs := m.recentErrors(svc, 3)
	if len(errs) == 0 {
		errs = []string{m.th.Muted.Render("none")}
	}
	return append(lines, errs...)
}

func (m *Model) probeLines(d client.Detail) []string {
	var lines []string
	if len(d.Test) == 0 {
		return []string{m.th.Muted.Render("no healthcheck")}
	}
	test := d.Test
	if len(test) > 1 && (test[0] == "CMD" || test[0] == "CMD-SHELL") {
		test = test[1:]
	}
	lines = append(lines, "test  "+oneLine(strings.Join(test, " ")),
		fmt.Sprintf("every %s %s timeout %s %s retries %d %s start %s", d.Interval, m.dot(), d.Timeout, m.dot(), d.Retries, m.dot(), d.StartPeriod),
		m.th.Muted.Render(m.rule()+" last probes "+m.rule()))
	probes := d.Probes
	if len(probes) > 4 {
		probes = probes[len(probes)-4:]
	}
	for i := len(probes) - 1; i >= 0; i-- {
		p := probes[i]
		style := m.th.OK
		if p.ExitCode != 0 {
			style = m.th.Error
		}
		lines = append(lines, fmt.Sprintf("%s %s %s", p.Start.Format("15:04:05"), style.Render(fmt.Sprintf("exit %d", p.ExitCode)), oneLine(p.Output)))
	}
	return lines
}

func (m *Model) dependsLine(svc string) string {
	var deps []string
	for _, s := range m.project.Services {
		if s.Name != svc {
			continue
		}
		for _, dep := range s.DependsOn {
			for _, r := range m.rows {
				if r.Name == dep {
					deps = append(deps, fmt.Sprintf("%s %s %s", dep, m.th.ForState(r.State).Render(m.th.Glyph(r.State)), r.State))
				}
			}
		}
	}
	if len(deps) == 0 {
		return "depends_on  " + m.th.Muted.Render("none")
	}
	return "depends_on  " + strings.Join(deps, " "+m.dot()+" ")
}

// recentErrors returns the last n log lines of a service that look like errors.
func (m *Model) recentErrors(svc string, n int) []string {
	var out []string
	lines := m.logs.Tail(map[string]bool{svc: true}, 200, 0)
	for i := len(lines) - 1; i >= 0 && len(out) < n; i-- {
		if errorLine.MatchString(lines[i].Text) {
			out = append(out, m.th.Error.Render(lines[i].Text))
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
	inner := w - 2
	lines := m.healthLines()
	rows := h - 2
	wrapped := make([]string, 0, len(lines))
	for _, l := range lines {
		// probe output and errors are the point of this tab: wrap, don't cut
		wrapped = append(wrapped, strings.Split(ansi.Wrap(l, inner, ""), "\n")...)
	}
	if len(wrapped) > rows {
		wrapped = wrapped[:rows]
	}
	lines = wrapped
	return m.box(m.tabTitle()+m.selectedTitle(), "", lines, w, h, m.focus == paneLogs)
}

func (m *Model) selectedTitle() string { return m.selected() + " " }
