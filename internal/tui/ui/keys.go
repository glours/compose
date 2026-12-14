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
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	cc "github.com/docker/compose/v5/internal/tui/composeclient"
)

// binding is one entry of the keymap; the header legend and the help are
// generated from this table so they cannot drift from the behaviour.
type binding struct {
	Key      string
	Label    string
	Views    []viewID
	Mutating bool
}

var bindings = []binding{
	{Key: "enter", Label: "open", Views: []viewID{viewProjects, viewServices}},
	{Key: "r", Label: "restart", Views: []viewID{viewServices}, Mutating: true},
	{Key: "l", Label: "logs", Views: []viewID{viewServices}},
	{Key: "s", Label: "follow", Views: []viewID{viewLogs}},
	{Key: "G", Label: "end", Views: []viewID{viewLogs}},
	{Key: "esc", Label: "back", Views: []viewID{viewProjects, viewServices, viewLogs}},
	{Key: "q", Label: "quit", Views: []viewID{viewProjects, viewServices, viewLogs}},
}

// legend renders the keys that apply to a view.
func legend(v viewID, readOnly bool) []string {
	var out []string
	for _, b := range bindings {
		if !slices.Contains(b.Views, v) || (b.Mutating && readOnly) {
			continue
		}
		out = append(out, fmt.Sprintf("<%s>%s", b.Key, b.Label))
	}
	return out
}

func (m Model) handleKey(k tea.KeyPressMsg) (Model, tea.Cmd) {
	key := k.String()
	armed := m.quitArmed
	m.quitArmed = false
	switch {
	case key == "ctrl+c", key == "q" && (m.running == 0 || armed):
		m.quitting = true
		return m, tea.Sequence(stopAllCmd(m.subs), tea.Quit)
	case key == "q":
		// quitting cancels the running operation, which can leave a service half restarted.
		m.quitArmed = true
		return m.setFlash(flashWarn, "an operation is still running: press q again to abort it, or wait", ""), nil
	case m.w < minWidth || m.h < minHeight:
		return m, nil // the screen shows only the "too small" notice: do not act on what cannot be seen
	}
	switch m.view() {
	case viewProjects:
		return m.projectsKey(key)
	case viewServices:
		return m.servicesKey(key)
	case viewLogs:
		return m.logsKey(key)
	}
	return m, nil
}

func (m Model) tableHeight() int { return max(1, m.h-5-2-1) } // frame lines minus borders and the header row

// selectedService is the service under the cursor.
func (m Model) selectedService() (serviceRow, bool) {
	rows := m.serviceRows()
	if m.svcCur.Row < 0 || m.svcCur.Row >= len(rows) {
		return serviceRow{}, false
	}
	return rows[m.svcCur.Row], true
}

func (m Model) servicesKey(key string) (Model, tea.Cmd) {
	n, h := len(m.serviceRows()), m.tableHeight()
	switch key {
	case "j", "down":
		m.svcCur = m.svcCur.moved(1, n, h)
	case "k", "up":
		m.svcCur = m.svcCur.moved(-1, n, h)
	case "g", "home":
		m.svcCur = m.svcCur.moved(-n, n, h)
	case "G", "end":
		m.svcCur = m.svcCur.moved(n, n, h)
	case "pgdown":
		m.svcCur = m.svcCur.moved(h, n, h)
	case "pgup":
		m.svcCur = m.svcCur.moved(-h, n, h)
	case "esc":
		if len(m.stack) == 1 {
			m.stack = []viewID{viewProjects}
			return m, stacksCmd(m.client, m.subs)
		}
		m.stack = slices.Clone(m.stack[:len(m.stack)-1])
	case "r":
		return m.restart()
	case "l":
		return m.openLogs()
	}
	return m, nil
}

func (m Model) restart() (Model, tea.Cmd) {
	svc, ok := m.selectedService()
	switch {
	case m.opts.ReadOnly:
		return m.setFlash(flashWarn, "read-only mode: restart is disabled", ""), nil
	case m.stale:
		return m.setFlash(flashWarn, "engine unreachable: restart is disabled", ""), nil
	case !ok:
		return m, nil
	}
	a := cc.Action{Verb: cc.VerbRestart, Project: m.project.Name, Services: []string{svc.Name}}
	m.opSeq++
	m.running++
	m.opLabel = fmt.Sprintf("%s %s", a.Verb, strings.Join(a.Services, " "))
	m = m.setFlash(flashInfo, "↻ "+m.opLabel+"…", "$ "+a.CLI())
	return m, runCmd(m.client, m.subs, m.opSeq, a, m.opts.Clock)
}

func (m Model) openLogs() (Model, tea.Cmd) {
	svc, ok := m.selectedService()
	if !ok {
		return m, nil
	}
	m = m.newLogs([]string{svc.Name})
	m.stack = append(slices.Clone(m.stack), viewLogs)
	req := cc.LogRequest{Services: m.logs.targets, Tail: 200, Follow: true}
	return m, startLogsCmd(m.client, m.subs, m.logsGen, m.project.Name, req, m.opts.LogInterval, 2000)
}

func (m Model) logsKey(key string) (Model, tea.Cmd) {
	h := m.logsHeight()
	switch key {
	case "esc":
		m.stack = slices.Clone(m.stack[:len(m.stack)-1])
		m.logsGen++ // anything still in flight is stale
		return m, stopCmd(m.subs, "logs", m.logsGen)
	case "s":
		m.logs.follow = !m.logs.follow
		if m.logs.follow {
			m.logs.fromEnd = 0
		}
	case "G", "end":
		m.logs.follow, m.logs.fromEnd = true, 0
	case "k", "up":
		m = m.scrollLogs(1)
	case "j", "down":
		m = m.scrollLogs(-1)
	case "pgup":
		m = m.scrollLogs(h)
	case "pgdown":
		m = m.scrollLogs(-h)
	}
	return m, nil
}

// scrollLogs moves the viewport back (positive) or forward; going back stops following.
func (m Model) scrollLogs(delta int) Model {
	if m.logs.ring == nil {
		return m
	}
	m.logs.fromEnd = max(0, min(m.logs.fromEnd+delta, m.logs.ring.Len()-1))
	m.logs.follow = m.logs.fromEnd == 0
	return m
}

func (m Model) projectsKey(key string) (Model, tea.Cmd) {
	n, h := len(m.stacks), m.tableHeight()
	switch key {
	case "j", "down":
		m.projCur = m.projCur.moved(1, n, h)
	case "k", "up":
		m.projCur = m.projCur.moved(-1, n, h)
	case "g", "home":
		m.projCur = m.projCur.moved(-n, n, h)
	case "G", "end":
		m.projCur = m.projCur.moved(n, n, h)
	case "esc":
		switch {
		case len(m.stack) > 1:
			m.stack = slices.Clone(m.stack[:len(m.stack)-1])
		case m.hasProject:
			m.stack = []viewID{viewServices}
		}
	case "enter":
		if m.projCur.Row < n {
			return m, openCmd(m.client, m.subs, m.stacks[m.projCur.Row])
		}
	}
	return m, nil
}
