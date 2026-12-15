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
	if m.c == nil {
		return tea.Batch(m.listProjectsCmd(), tickCmd(), tea.RequestBackgroundColor)
	}
	return tea.Batch(m.pingCmd(), tickCmd(), tea.RequestBackgroundColor)
}

// Update handles one message. It performs no I/O and starts no goroutine.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
		if m.screen == screenBrowser && m.proj.fp.CurrentDirectory != "" {
			// the picker cannot grow back or keep its cursor in view: start over
			m.proj.fp = m.newPicker(m.proj.fp.CurrentDirectory)
			cmd = m.proj.fp.Init()
		}
		if layoutFor(m.w, m.h) == layoutTooSmall { // nothing may stay open behind the warning
			m.dialog, m.palette, m.showHelp = nil, nil, false
		}
	case tea.BackgroundColorMsg:
		m.dark = msg.IsDark()
		m.th = theme.New(theme.Options{Dark: m.dark, ASCII: m.opts.ASCII, NoColor: m.opts.NoColor})
	case tea.KeyPressMsg:
		cmd = m.onKey(msg)
	case tickMsg:
		m.now = time.Time(msg)
		cmd = m.onTick()
	case pingMsg:
		if msg.sess == m.sess {
			cmd = m.onPing(msg)
		}
	case retryPingMsg:
		if msg.sess == m.sess {
			m.pingTimer = false
			cmd = m.pingCmd()
		}
	case psMsg:
		if msg.sess == m.sess {
			cmd = m.onPs(msg)
		}
	case psRequestMsg:
		if msg.sess == m.sess {
			cmd = m.psCmd()
		}
	case projectsMsg, hereMsg, projectOpenedMsg:
		cmd = m.onProjectsMsg(msg)
	case listingMsg, placesMsg, browseFailedMsg, dirDiscoveredMsg:
		cmd = m.onBrowserMsg(msg)
	case armMsg:
		m.onArm(msg)
	case watchStartedMsg, watchMsg, watchEndedMsg:
		cmd = m.onWatch(msg)
	case inspectMsg:
		if msg.sess == m.sess {
			m.onInspect(msg)
		}
	case eventsStartedMsg, logsStartedMsg, eventsMsg, logsMsg, streamEndedMsg, retryMsg:
		cmd = m.onStream(msg)
	case opStartedMsg, opProgressMsg, opDoneMsg:
		cmd = m.onOp(msg)
	default:
		cmd = m.onBrowserMsg(msg) // the picker's own messages
	}
	if extra := m.inspectCmd(); extra != nil {
		cmd = tea.Batch(cmd, extra)
	}
	return m, cmd
}

func (m *Model) onPing(msg pingMsg) tea.Cmd {
	m.now = msg.at
	if m.phase == phaseDashboard { // the periodic probe of a running session
		return m.onProbe(msg)
	}
	if msg.err != nil {
		m.phase, m.engineErr = phaseEngineDown, msg.err
		m.pingTries++
		if m.pingTimer { // one retry chain at a time
			return nil
		}
		m.pingTimer = true
		return retryAfter(backoffFor(m.pingTries), retryPingMsg{sess: m.sess})
	}
	m.phase, m.engineErr, m.pingTries, m.stale = phaseDashboard, nil, 0, false
	m.evGen++
	m.logGen++
	return tea.Batch(m.psCmd(), m.startEvents(m.evGen, time.Time{}), m.startLogs(m.logGen, "200", time.Time{}))
}

// probeEvery is the number of ticks (seconds) between two engine probes.
const probeEvery = 5

func (m *Model) onTick() tea.Cmd {
	m.tickN++
	if m.c == nil || m.phase != phaseDashboard || m.pingBusy || m.tickN%probeEvery != 0 {
		return tickCmd()
	}
	m.pingBusy = true
	return tea.Batch(tickCmd(), m.pingCmd())
}

// onProbe handles the answer of a periodic probe: the engine going away
// freezes the screen in a stale state and disables the actions; its return
// re-subscribes the streams from where they stopped (gaps G10, G13).
func (m *Model) onProbe(msg pingMsg) tea.Cmd {
	m.pingBusy = false
	switch {
	case msg.err != nil && !m.engineLost:
		m.engineLost, m.stale, m.lastLog = true, true, msg.at
		m.pushActivity(activity{At: msg.at, Verb: "engine", Status: client.OpError, Text: "unreachable, retrying: " + msg.err.Error()})
	case msg.err == nil && m.engineLost:
		m.engineLost, m.stale = false, false
		m.detailErr = map[string]string{} // failed inspections are worth another try
		m.pushActivity(activity{At: msg.at, Verb: "engine", Status: client.OpDone, Text: "reachable again, streams re-subscribed"})
		return m.resubscribe()
	}
	return nil
}

// resubscribe replaces both streams, from the last event and the moment the
// logs stopped, and reconciles the table with Ps.
func (m *Model) resubscribe() tea.Cmd {
	if m.evPump != nil {
		m.evPump.stop()
	}
	if m.logPump != nil {
		m.logPump.stop()
	}
	m.evPump, m.logPump = nil, nil
	m.evGen++
	m.logGen++
	since := m.lastEvent
	if !since.IsZero() {
		since = since.Add(time.Nanosecond)
	}
	return tea.Batch(m.psCmd(), m.startEvents(m.evGen, since), m.startLogs(m.logGen, "all", m.lastLog))
}

// blocked reports whether actions are disabled, and says why.
func (m *Model) blocked(verb string) bool {
	if m.opts.ReadOnly {
		m.pushActivity(activity{At: m.now, Verb: verb, Status: client.OpWarning, Text: "disabled: read-only mode"})
		return true
	}
	if !m.engineLost {
		return false
	}
	m.pushActivity(activity{At: m.now, Verb: verb, Status: client.OpWarning, Text: "disabled while the engine is unreachable"})
	return true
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
			return retryAfter(2*time.Second, psRequestMsg{sess: m.sess})
		}
		return nil
	}
	m.containers = make(map[string]client.Container, len(msg.cs))
	for _, c := range msg.cs {
		m.containers[c.ID] = c
	}
	m.loaded = true
	for id := range m.stoppedByUs { // a dropped start or destroy event must not leave a stale mark
		if c, ok := m.containers[id]; !ok || c.State != "exited" {
			delete(m.stoppedByUs, id)
		}
	}
	m.markStopped()
	m.rebuild()
	return nil
}

// ourStop reports whether a stop of ours, running or just ended, covers the
// container.
func (m *Model) ourStop(id string) bool {
	for _, o := range m.ops {
		switch o.verb {
		case "stop", "down", "restart":
			if o.running[id] {
				return true
			}
		}
	}
	return m.now.Before(m.stopScope.until) && m.stopScope.ids[id]
}

// markStopped reads the SIGKILL exits of the services our last stop covered
// as stops, whatever order the events and the end of the operation arrived in.
func (m *Model) markStopped() {
	sc := m.stopScope
	if !m.now.Before(sc.until) {
		return
	}
	for id, c := range m.containers {
		if c.State == "exited" && c.ExitCode == 137 && sc.ids[id] {
			m.stoppedByUs[id] = true
		}
	}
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
		m.evPump = msg.p
		if !m.engineLost {
			m.stale = false
		}
		return m.nextEvents(msg.gen, msg.p)
	case logsStartedMsg:
		if msg.gen != m.logGen {
			msg.p.stop()
			return nil
		}
		m.logPump = msg.p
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
	return retryAfter(psDebounce, psRequestMsg{sess: m.sess})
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
		delete(m.details, c.ID)
		delete(m.detailErr, c.ID)
		c.State, c.ExitCode, c.Health = "running", 0, ""
		delete(m.stoppedByUs, c.ID)
		if m.hasHealthcheck(c.Service) {
			c.Health = "starting"
		}
	case "die":
		delete(m.details, c.ID) // exit code, OOM and restart count changed
		delete(m.detailErr, c.ID)
		c.State = "exited"
		c.ExitCode, _ = strconv.Atoi(e.Attrs["exitCode"])
		if c.ExitCode == 137 && m.ourStop(c.ID) {
			m.stoppedByUs[c.ID] = true
		}
		m.noteDie(c, e)
	case "pause":
		c.State = "paused"
	case "health_status":
		c.Health = arg
		delete(m.details, c.ID) // the probe log changed: ask again
		delete(m.detailErr, c.ID)
		m.noteHealth(c, arg, e.Time)
	case "oom":
		delete(m.details, c.ID)
		delete(m.detailErr, c.ID)
		m.pushActivity(activity{At: e.Time, Verb: "event", Status: client.OpError, Text: c.Name + " killed by the OOM killer"})
	case "destroy":
		delete(m.details, e.ContainerID)
		delete(m.detailErr, e.ContainerID)
		delete(m.containers, e.ContainerID)
		delete(m.stoppedByUs, e.ContainerID)
		return true
	default:
		return false
	}
	m.containers[c.ID] = c
	return true
}

func (m *Model) noteDie(c client.Container, e client.Event) {
	// containers stopped by an operation of ours exit by signal: not news
	signalStop := c.ExitCode == 143 || c.ExitCode == 130 || (c.ExitCode == 137 && m.ourStop(c.ID))
	if c.ExitCode != 0 && !signalStop && len(m.ops) == 0 {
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

// onKey dispatches a key press by phase and focus.
func (m *Model) onKey(msg tea.KeyPressMsg) tea.Cmd {
	if m.screen == screenBrowser && m.proj.typing && msg.String() != "ctrl+c" { // letters are text here, q does not quit
		if layoutFor(m.w, m.h) == layoutTooSmall {
			return nil
		}
		return m.onPathKey(msg)
	}
	if m.palette != nil && m.palette.filtering && msg.String() != "ctrl+c" { // letters are text here, q does not quit
		return m.onPaletteKey(msg)
	}
	if key.Matches(msg, m.keys.Quit) {
		return tea.Quit
	}
	if layoutFor(m.w, m.h) == layoutTooSmall {
		return nil // the screen shows nothing but the warning: no blind actions
	}
	if m.showHelp { // any key closes the help
		m.showHelp = false
		return nil
	}
	if key.Matches(msg, m.keys.Help) && m.dialog == nil && m.palette == nil && (m.screen != screenDashboard || m.phase != phaseEngineDown) {
		m.showHelp = true
		return nil
	}
	switch m.screen {
	case screenProjects:
		return m.onProjectsKey(msg)
	case screenBrowser:
		return m.onBrowserKey(msg)
	case screenDashboard:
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
	if m.dialog != nil {
		return m.onDialogKey(msg)
	}
	if m.palette != nil {
		return m.onPaletteKey(msg)
	}
	switch {
	case key.Matches(msg, m.keys.Palette):
		return m.openPalette()
	case key.Matches(msg, m.keys.UpAll):
		return m.up(nil)
	case key.Matches(msg, m.keys.DownAll):
		return m.openDown()
	case key.Matches(msg, m.keys.Watch):
		return m.toggleWatch()
	case key.Matches(msg, m.keys.Projects) && m.hub != nil:
		m.screen = screenProjects
		m.proj.loaded = false
		return m.listProjectsCmd()
	}
	if m.onTabKey(msg) {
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
	case key.Matches(msg, m.keys.Stop):
		return m.stopTargets()
	case key.Matches(msg, m.keys.Start):
		return m.start(m.targets())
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
	case key.Matches(msg, m.keys.Stop):
		return m.stopTargets()
	case key.Matches(msg, m.keys.Start):
		return m.start(m.targets())
	}
	return nil
}
