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
	"strconv"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/docker/compose/v5/internal/tui/client"
	"github.com/docker/compose/v5/internal/tui/theme"
)

// Init starts the session: probe the engine, tick, ask for the background.
func (m *Model) Init() tea.Cmd {
	return tea.Batch(m.pingCmd(), tickCmd(), tea.RequestBackgroundColor)
}

// Update handles one message. It performs no I/O and starts no goroutine.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
	case tea.BackgroundColorMsg:
		m.dark = msg.IsDark()
		m.th = theme.New(theme.Options{Dark: m.dark, ASCII: m.opts.ASCII})
	case tea.KeyPressMsg:
		cmd = m.onKey(msg)
	case tickMsg:
		m.now = time.Time(msg)
		cmd = tickCmd()
	case pingMsg:
		cmd = m.onPing(msg)
	case retryPingMsg:
		m.pingTimer = false
		cmd = m.pingCmd()
	case psMsg:
		cmd = m.onPs(msg)
	case psRequestMsg:
		cmd = m.psCmd()
	case eventsStartedMsg, logsStartedMsg, eventsMsg, logsMsg, streamEndedMsg, retryMsg:
		cmd = m.onStream(msg)
	case opStartedMsg, opProgressMsg, opDoneMsg:
		cmd = m.onOp(msg)
	}
	return m, cmd
}

func (m *Model) onPing(msg pingMsg) tea.Cmd {
	m.now = msg.at
	if m.phase == phaseDashboard { // a late answer of an old probe
		return nil
	}
	if msg.err != nil {
		m.phase, m.engineErr = phaseEngineDown, msg.err
		m.pingTries++
		if m.pingTimer { // one retry chain at a time
			return nil
		}
		m.pingTimer = true
		return retryAfter(backoffFor(m.pingTries), retryPingMsg{})
	}
	m.phase, m.engineErr, m.pingTries, m.stale = phaseDashboard, nil, 0, false
	m.evGen++
	m.logGen++
	return tea.Batch(m.psCmd(), m.startEvents(m.evGen, time.Time{}), m.startLogs(m.logGen, "200", time.Time{}))
}

func backoffFor(tries int) time.Duration {
	d := time.Second << min(max(tries-1, 0), 4)
	return min(d, maxBackoff)
}

func (m *Model) onPs(msg psMsg) tea.Cmd {
	m.now = msg.at
	m.psPending = false
	if msg.err != nil {
		m.noteError("ps", msg.err)
		if !m.loaded { // the table is blank until a Ps succeeds
			m.psPending = true
			return retryAfter(2*time.Second, psRequestMsg{})
		}
		return nil
	}
	m.containers = make(map[string]client.Container, len(msg.cs))
	for _, c := range msg.cs {
		m.containers[c.ID] = c
	}
	m.loaded = true
	m.rebuild()
	return nil
}

func (m *Model) noteError(verb string, err error) {
	m.pushActivity(activity{At: m.now, Verb: verb, Status: client.OpError, Text: err.Error()})
}

// onStream handles the lifecycle and the batches of the events and logs
// streams. Messages of a superseded stream (older generation) are ignored.
func (m *Model) onStream(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case eventsStartedMsg:
		if msg.gen != m.evGen {
			msg.p.stop()
			return nil
		}
		return m.nextEvents(msg.gen, msg.p)
	case logsStartedMsg:
		if msg.gen != m.logGen {
			msg.p.stop()
			return nil
		}
		return m.nextLogs(msg.gen, msg.p)
	case eventsMsg:
		if msg.gen != m.evGen {
			return nil
		}
		m.backoff[kindEvents] = 0
		m.stale = false
		return tea.Batch(m.applyEvents(msg.batch, msg.dropped > 0), m.nextEvents(msg.gen, msg.p))
	case logsMsg:
		if msg.gen != m.logGen {
			return nil
		}
		m.backoff[kindLogs] = 0
		m.applyLogs(msg.batch)
		if msg.dropped > 0 {
			m.pushActivity(activity{At: m.now, Verb: "logs", Status: client.OpWarning, Text: strconv.Itoa(msg.dropped) + " lines dropped (slow terminal)"})
		}
		return m.nextLogs(msg.gen, msg.p)
	case streamEndedMsg:
		return m.onStreamEnded(msg)
	case retryMsg:
		return m.onRetry(msg)
	}
	return nil
}

func (m *Model) onStreamEnded(msg streamEndedMsg) tea.Cmd {
	m.now = msg.at
	gen := m.evGen
	if msg.kind == kindLogs {
		gen = m.logGen
	}
	if msg.gen != gen {
		return nil
	}
	// Streams end on their own (gaps G5, G10): re-arm with a backoff.
	d := m.backoff[msg.kind]
	d = min(max(d*2, time.Second), maxBackoff)
	m.backoff[msg.kind] = d
	if msg.kind == kindLogs {
		m.lastLog = msg.at
	}
	if msg.err != nil && msg.kind == kindEvents {
		m.stale = true
	}
	return retryAfter(d, retryMsg{kind: msg.kind, gen: gen})
}

func (m *Model) onRetry(msg retryMsg) tea.Cmd {
	if msg.kind == kindEvents {
		if msg.gen != m.evGen {
			return nil
		}
		m.evGen++
		since := m.lastEvent
		if !since.IsZero() {
			since = since.Add(time.Nanosecond) // the last event was applied already
		}
		return tea.Batch(m.startEvents(m.evGen, since), m.psCmd())
	}
	if msg.gen != m.logGen {
		return nil
	}
	m.logGen++
	return m.startLogs(m.logGen, "all", m.lastLog)
}

func (m *Model) applyLogs(batch []client.LogLine) {
	filter := m.logFilter()
	shown := 0
	for _, l := range batch {
		m.logs.Append(l)
		if filter == nil || filter[l.Service] {
			shown++
		}
	}
	if m.scroll > 0 && !m.follow {
		// keep the viewport anchored while paused, within what is stored
		m.scroll = min(m.scroll+shown, max(m.logs.Len(filter)-1, 0))
	}
}

// applyEvents folds raw engine events into the container table and returns
// the command that reconciles with Ps after a quiet period.
func (m *Model) applyEvents(batch []client.Event, dropped bool) tea.Cmd {
	changed := dropped // lost events: let Ps say what the state is
	for _, e := range batch {
		if e.Time.After(m.lastEvent) {
			m.lastEvent = e.Time
		}
		changed = m.applyEvent(e) || changed
	}
	if !changed {
		return nil
	}
	m.rebuild()
	if m.psPending {
		return nil
	}
	m.psPending = true
	return retryAfter(psDebounce, psRequestMsg{})
}

// applyEvent updates one container from an event and reports whether the
// table changed.
func (m *Model) applyEvent(e client.Event) bool {
	if strings.HasPrefix(e.Action, "exec_") || e.ContainerID == "" {
		return false
	}
	action, arg, _ := strings.Cut(e.Action, ": ")
	c, known := m.containers[e.ContainerID]
	if !known {
		if action == "destroy" {
			return false
		}
		c = client.Container{ID: e.ContainerID, Name: e.ContainerName, Service: e.Service, Number: numberFromName(e.ContainerName), State: "created"}
	}
	switch action {
	case "create":
		c.State = "created"
	case "start", "restart", "unpause":
		c.State, c.ExitCode, c.Health = "running", 0, ""
		if m.hasHealthcheck(c.Service) {
			c.Health = "starting"
		}
	case "die":
		c.State = "exited"
		c.ExitCode, _ = strconv.Atoi(e.Attrs["exitCode"])
		m.noteDie(c, e)
	case "pause":
		c.State = "paused"
	case "health_status":
		c.Health = arg
		m.noteHealth(c, arg, e.Time)
	case "oom":
		m.pushActivity(activity{At: e.Time, Verb: "event", Status: client.OpError, Text: c.Name + " killed by the OOM killer"})
	case "destroy":
		delete(m.containers, e.ContainerID)
		return true
	default:
		return false
	}
	m.containers[c.ID] = c
	return true
}

func (m *Model) noteDie(c client.Container, e client.Event) {
	if c.ExitCode != 0 {
		m.pushActivity(activity{At: e.Time, Verb: "event", Status: client.OpError, Text: fmt.Sprintf("%s exited (%d)", c.Name, c.ExitCode)})
	}
}

func (m *Model) noteHealth(c client.Container, health string, at time.Time) {
	st := client.OpDone
	if health == "unhealthy" {
		st = client.OpError
	}
	if health == "healthy" || health == "unhealthy" {
		m.pushActivity(activity{At: at, Verb: "health", Status: st, Text: c.Name + " " + health})
	}
}

func (m *Model) hasHealthcheck(service string) bool {
	for _, s := range m.project.Services {
		if s.Name == service {
			return s.Healthcheck
		}
	}
	return false
}

func numberFromName(name string) int {
	if i := strings.LastIndexByte(name, '-'); i >= 0 {
		n, _ := strconv.Atoi(name[i+1:])
		return n
	}
	return 0
}

// onOp handles the lifecycle of operations such as restart.
func (m *Model) onOp(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case opStartedMsg:
		o := m.ops[msg.id]
		if o == nil {
			msg.p.stop()
			return nil
		}
		o.started = msg.at
		m.now = msg.at
		return m.nextOp(msg.id, msg.p)
	case opProgressMsg:
		o := m.ops[msg.id]
		if o == nil {
			return nil
		}
		for _, e := range msg.events {
			if e.Text != "" {
				o.last = oneLine(strings.TrimSpace(e.Resource + " " + e.Text))
			}
		}
		m.refreshOpEntry(o, client.OpWorking)
		return m.nextOp(msg.id, msg.p)
	case opDoneMsg:
		return m.onOpDone(msg)
	}
	return nil
}

func (m *Model) onOpDone(msg opDoneMsg) tea.Cmd {
	m.now = msg.at
	o := m.ops[msg.id]
	if o == nil {
		return nil
	}
	delete(m.ops, msg.id)
	for _, s := range o.services {
		m.busy[s]--
		if m.busy[s] <= 0 {
			delete(m.busy, s)
		}
	}
	elapsed := msg.at.Sub(o.started).Round(100 * time.Millisecond)
	for i := range m.activity {
		a := &m.activity[i]
		if a.OpID != o.id {
			continue
		}
		if msg.err != nil {
			a.Status, a.Text = client.OpError, oneLine(fmt.Sprintf("%s failed after %s: %v", joinNames(o.services), elapsed, msg.err))
		} else {
			a.Status, a.Text = client.OpDone, fmt.Sprintf("%s done in %s", joinNames(o.services), elapsed)
		}
	}
	m.rebuild()
	return m.psCmd()
}

func (m *Model) refreshOpEntry(o *op, st client.OpStatus) {
	for i := range m.activity {
		if a := &m.activity[i]; a.OpID == o.id {
			a.Status = st
			a.Text = joinNames(o.services)
			if o.last != "" {
				a.Text += " " + m.dot() + " " + o.last
			}
		}
	}
}

// onKey dispatches a key press by phase and focus.
func (m *Model) onKey(msg tea.KeyPressMsg) tea.Cmd {
	if key.Matches(msg, m.keys.Quit) {
		return tea.Quit
	}
	if m.phase == phaseEngineDown {
		if key.Matches(msg, m.keys.Retry) {
			return m.pingCmd()
		}
		return nil
	}
	if m.phase != phaseDashboard {
		return nil
	}
	if m.focus == paneLogs {
		return m.onLogsKey(msg)
	}
	return m.onServicesKey(msg)
}

func (m *Model) onServicesKey(msg tea.KeyPressMsg) tea.Cmd {
	switch {
	case key.Matches(msg, m.keys.Down):
		m.cursor = min(m.cursor+1, max(len(m.rows)-1, 0))
		m.scroll = 0
	case key.Matches(msg, m.keys.Up):
		m.cursor = max(m.cursor-1, 0)
		m.scroll = 0
	case key.Matches(msg, m.keys.Top):
		m.cursor, m.scroll = 0, 0
	case key.Matches(msg, m.keys.Bottom):
		m.cursor, m.scroll = max(len(m.rows)-1, 0), 0
	case key.Matches(msg, m.keys.Mark):
		if s := m.selected(); s != "" {
			if m.marked[s] {
				delete(m.marked, s)
			} else {
				m.marked[s] = true
			}
			m.scroll = 0
		}
	case key.Matches(msg, m.keys.Enter):
		m.focus = paneLogs
	case key.Matches(msg, m.keys.Restart):
		return m.restart()
	}
	return nil
}

func (m *Model) onLogsKey(msg tea.KeyPressMsg) tea.Cmd {
	switch {
	case key.Matches(msg, m.keys.Back):
		m.focus = paneServices
	case key.Matches(msg, m.keys.Up):
		m.follow = false
		m.scroll = min(m.scroll+1, max(m.logs.Len(m.logFilter())-1, 0))
	case key.Matches(msg, m.keys.Down):
		m.scroll = max(m.scroll-1, 0)
		m.follow = m.scroll == 0
	case key.Matches(msg, m.keys.Top):
		m.follow = false
		m.scroll = max(m.logs.Len(m.logFilter())-1, 0)
	case key.Matches(msg, m.keys.Bottom):
		m.follow, m.scroll = true, 0
	case key.Matches(msg, m.keys.Follow):
		m.follow = !m.follow
		if m.follow {
			m.scroll = 0
		}
	case key.Matches(msg, m.keys.Restart):
		return m.restart()
	}
	return nil
}

// restart starts a restart of the targets. The row shows the restarting
// state at once, before the engine confirms it.
func (m *Model) restart() tea.Cmd {
	targets := m.targets()
	if len(targets) == 0 {
		return nil
	}
	m.opSeq++
	id := m.opSeq
	m.ops[id] = &op{id: id, verb: "restart", services: targets}
	for _, s := range targets {
		m.busy[s]++
	}
	m.pushActivity(activity{At: m.now, OpID: id, Verb: "restart", Status: client.OpWorking, Text: joinNames(targets), Cmd: "docker compose restart " + joinNames(targets)})
	m.rebuild()
	return m.startRestart(id, targets)
}
