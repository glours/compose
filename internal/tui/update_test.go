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
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"gotest.tools/v3/assert"

	"github.com/docker/compose/v5/internal/tui/client"
	"github.com/docker/compose/v5/internal/tui/client/fake"
)

func TestPsBuildsRowsInProjectOrder(t *testing.T) {
	m, _ := shopModel(t, 80, 24)
	var names []string
	for _, r := range m.rows {
		names = append(names, r.Name)
	}
	assert.DeepEqual(t, names, []string{"api", "cache", "db", "mail", "proxy", "queue", "web", "worker"})
	assert.Equal(t, rowOf(m, "api").State, client.Unhealthy)
	assert.Equal(t, rowOf(m, "worker").Total, 2)
}

func TestLabelOnlyRowsFromPs(t *testing.T) {
	_, cs := fake.Shop()
	f := fake.New(client.Project{Name: "shop", LabelOnly: true}, cs)
	m := New(f, newSupervisor(t.Context()), Options{})
	send(m, psMsg{cs: cs, at: t0})
	assert.Equal(t, len(m.rows), 8)
	assert.Equal(t, m.rows[0].Name, "api")
}

func TestHealthEventFlipsRow(t *testing.T) {
	m, _ := shopModel(t, 80, 24)
	_, cmd := m.Update(eventsMsg{gen: 1, batch: []client.Event{{Time: t0, Service: "cache", ContainerID: "cache1-id", Action: "health_status: unhealthy"}}})
	assert.Equal(t, rowOf(m, "cache").State, client.Unhealthy)
	assert.Assert(t, cmd != nil, "a reconciliation is scheduled")
	last, _ := m.lastActivity()
	assert.Equal(t, last.Status, client.OpError)
}

func TestDieAndStartEvents(t *testing.T) {
	m, _ := shopModel(t, 80, 24)
	send(m, eventsMsg{gen: 1, batch: []client.Event{{Time: t0, Service: "mail", ContainerID: "mail1-id", Action: "die", Attrs: map[string]string{"exitCode": "137"}}}})
	assert.Equal(t, rowOf(m, "mail").State, client.Failed)
	assert.Equal(t, rowOf(m, "mail").Detail, "exited (137)")
	send(m, eventsMsg{gen: 1, batch: []client.Event{{Time: t0, Service: "mail", ContainerID: "mail1-id", Action: "start"}}})
	assert.Equal(t, rowOf(m, "mail").State, client.Running)
	send(m, eventsMsg{gen: 1, batch: []client.Event{{Time: t0, Service: "web", ContainerID: "web1-id", Action: "start"}}})
	assert.Equal(t, rowOf(m, "web").State, client.Starting, "a healthcheck makes a fresh container start in starting")
}

func TestNewContainerFromEvent(t *testing.T) {
	m, _ := shopModel(t, 80, 24)
	send(m, eventsMsg{gen: 1, batch: []client.Event{{Time: t0, Service: "worker", ContainerID: "w3", ContainerName: "shop-worker-3", Action: "start"}}})
	assert.Equal(t, rowOf(m, "worker").Total, 3)
	send(m, eventsMsg{gen: 1, batch: []client.Event{{Time: t0, Service: "worker", ContainerID: "w3", Action: "destroy"}}})
	assert.Equal(t, rowOf(m, "worker").Total, 2)
}

func TestStaleGenerationIgnored(t *testing.T) {
	m, _ := shopModel(t, 80, 24)
	send(m, eventsMsg{gen: 0, batch: []client.Event{{ContainerID: "mail1-id", Action: "die"}}})
	assert.Equal(t, rowOf(m, "mail").State, client.Running)
}

func TestCursorBoundsAndMarks(t *testing.T) {
	m, _ := shopModel(t, 80, 24)
	press(m, "k")
	assert.Equal(t, m.cursor, 0)
	press(m, "G")
	assert.Equal(t, m.cursor, 7)
	press(m, "j")
	assert.Equal(t, m.cursor, 7)
	press(m, "g", "space", "space")
	assert.Equal(t, len(m.marked), 0)
}

func TestMarkFiltersLogs(t *testing.T) {
	m, _ := shopModel(t, 80, 24)
	assert.Assert(t, strings.Contains(frame(m), "ERROR pool"))
	assert.Assert(t, !strings.Contains(frame(m), "listening on :3000"), "only the selection's logs are shown")
	press(m, "space", "G", "j", "space")
	assert.DeepEqual(t, m.targets(), []string{"api", "worker"})
	f := frame(m)
	assert.Assert(t, strings.Contains(f, "ERROR pool") && strings.Contains(f, "job=4411"))
	assert.Assert(t, !strings.Contains(f, "SELECT * FROM orders"))
}

func TestFollowToggle(t *testing.T) {
	m, _ := shopModel(t, 80, 24)
	press(m, "enter")
	assert.Equal(t, m.focus, paneLogs)
	press(m, "k")
	assert.Assert(t, !m.follow)
	assert.Equal(t, m.scroll, 1)
	press(m, "G")
	assert.Assert(t, m.follow)
	assert.Equal(t, m.scroll, 0)
	press(m, "f")
	assert.Assert(t, !m.follow)
	press(m, "esc")
	assert.Equal(t, m.focus, paneServices)
}

func TestRestartKeyIssuesOp(t *testing.T) {
	m, f := shopModel(t, 80, 24)
	f.RestartScript([]client.OpEvent{{Resource: "Container shop-worker-1", Text: "Restarting"}}, 0, nil)
	press(m, "G")
	cmd := press(m, "r")
	assert.Assert(t, cmd != nil)
	assert.Equal(t, rowOf(m, "worker").State, client.Restarting)
	assert.Assert(t, rowOf(m, "worker").Busy)
	last, _ := m.lastActivity()
	assert.Equal(t, last.Cmd, "docker compose restart worker")
	msg := cmd()
	started, ok := msg.(opStartedMsg)
	assert.Assert(t, ok, "%T", msg)
	_, cmd = m.Update(started)
	prog := cmd().(opProgressMsg)
	assert.Equal(t, prog.events[0].Text, "Restarting")
	_, cmd = m.Update(prog)
	done := cmd().(opDoneMsg)
	assert.NilError(t, done.err)
	done.at = started.at.Add(3100 * time.Millisecond)
	m.Update(done)
	assert.Assert(t, !rowOf(m, "worker").Busy)
	last, _ = m.lastActivity()
	assert.Equal(t, last.Status, client.OpDone)
	assert.Assert(t, strings.Contains(last.Text, "worker done in 3.1s"), last.Text)
}

func TestOpFailureIsShown(t *testing.T) {
	m, _ := shopModel(t, 80, 24)
	press(m, "r")
	m.Update(opStartedMsg{id: 1, p: newPump[client.OpEvent](1), at: t0})
	m.Update(opDoneMsg{id: 1, err: errors.New("boom"), at: t0.Add(time.Second)})
	last, _ := m.lastActivity()
	assert.Equal(t, last.Status, client.OpError)
	assert.Assert(t, strings.Contains(last.Text, "boom"))
}

func TestStreamEndedReArms(t *testing.T) {
	m, _ := shopModel(t, 80, 24)
	_, cmd := m.Update(streamEndedMsg{kind: kindLogs, gen: 1, at: t0})
	assert.Assert(t, cmd != nil)
	assert.Equal(t, m.backoff[kindLogs], time.Second)
	m.Update(streamEndedMsg{kind: kindLogs, gen: 1, at: t0})
	assert.Equal(t, m.backoff[kindLogs], 2*time.Second)
	_, cmd = m.Update(retryMsg{kind: kindLogs, gen: 1})
	assert.Equal(t, m.logGen, 2)
	assert.Assert(t, cmd != nil)
	// an end message of the superseded stream is ignored
	_, cmd = m.Update(streamEndedMsg{kind: kindLogs, gen: 1, at: t0})
	assert.Assert(t, cmd == nil)
}

func TestEventsStreamErrorMarksStale(t *testing.T) {
	m, _ := shopModel(t, 80, 24)
	send(m, streamEndedMsg{kind: kindEvents, gen: 1, err: errors.New("EOF"), at: t0})
	assert.Assert(t, m.stale)
	assert.Assert(t, strings.Contains(frame(m), "stale"))
	send(m, eventsMsg{gen: 1})
	assert.Assert(t, !m.stale)
}

func TestEngineDownScreen(t *testing.T) {
	p, cs := fake.Shop()
	f := fake.New(p, cs)
	f.SetPingErr(errors.New("connection refused"))
	m := New(f, newSupervisor(t.Context()), Options{})
	_, cmd := m.Update(pingMsg{err: errors.New("connection refused"), at: t0})
	assert.Assert(t, cmd != nil)
	assert.Equal(t, m.phase, phaseEngineDown)
	assert.Assert(t, strings.Contains(frame(m), "Cannot reach the Docker engine"))
	// r retries now; recovery loads the dashboard
	assert.Assert(t, press(m, "r") != nil)
	_, cmd = m.Update(pingMsg{at: t0})
	assert.Equal(t, m.phase, phaseDashboard)
	assert.Assert(t, cmd != nil)
}

func TestQuit(t *testing.T) {
	m, _ := shopModel(t, 80, 24)
	cmd := press(m, "q")
	_, isQuit := cmd().(tea.QuitMsg)
	assert.Assert(t, isQuit)
}

func TestLogCapsBoundMemory(t *testing.T) {
	m, _ := shopModel(t, 80, 24)
	batch := make([]client.LogLine, 5000)
	for i := range batch {
		batch[i] = client.LogLine{Service: "worker", Container: "worker-1", Text: "x"}
	}
	send(m, logsMsg{gen: 1, batch: batch}, logsMsg{gen: 1, batch: batch})
	assert.Assert(t, m.logs.Len(nil) <= 2000+10)
}

func TestTooSmall(t *testing.T) {
	m, _ := shopModel(t, 79, 23)
	assert.Assert(t, strings.Contains(frame(m), "terminal too small (needs 80x24, have 79x23)"))
	send(m, tea.WindowSizeMsg{Width: 80, Height: 24})
	assert.Assert(t, strings.Contains(frame(m), "Svc"))
}

func TestFrameFitsTerminal(t *testing.T) {
	for _, sz := range [][2]int{{80, 24}, {120, 30}, {200, 50}, {79, 23}, {100, 40}} {
		m, _ := shopModel(t, sz[0], sz[1])
		lines := strings.Split(frame(m), "\n")
		assert.Equal(t, len(lines), sz[1], "%v", sz)
		for _, l := range lines {
			assert.Equal(t, len([]rune(l)), sz[0], "%v: %q", sz, l)
		}
	}
}

func TestCheckTTY(t *testing.T) {
	assert.NilError(t, CheckTTY(true, true))
	for _, c := range [][2]bool{{false, true}, {true, false}, {false, false}} {
		assert.Error(t, CheckTTY(c[0], c[1]), NonTTYMessage)
	}
}

func TestOpErrorTextCannotBreakTheFrame(t *testing.T) {
	m, _ := shopModel(t, 80, 24)
	press(m, "r")
	m.Update(opStartedMsg{id: 1, p: newPump[client.OpEvent](1), at: t0})
	m.Update(opDoneMsg{id: 1, err: errors.New("line1\nline2\tx\x1b[31mred"), at: t0.Add(time.Second)})
	lines := strings.Split(frame(m), "\n")
	assert.Equal(t, len(lines), 24)
	for _, l := range lines {
		assert.Equal(t, len([]rune(l)), 80, "%q", l)
		assert.Assert(t, !strings.ContainsAny(l, "\t\x1b"))
	}
	assert.Assert(t, strings.Contains(frame(m), "line1 line2 xred"))
}

func TestPausedScrollStaysWithinTheBuffer(t *testing.T) {
	m, _ := shopModel(t, 80, 24)
	press(m, "enter", "k") // pause the api logs
	batch := make([]client.LogLine, 3000)
	for i := range batch {
		batch[i] = client.LogLine{Service: "worker", Container: "worker-1", Text: "x"}
	}
	send(m, logsMsg{gen: 1, batch: batch})
	assert.Equal(t, m.scroll, 1, "lines of hidden services do not move the viewport")
	press(m, "G", "g")
	send(m, logsMsg{gen: 1, batch: []client.LogLine{{Service: "api", Container: "api-1", Text: "y"}}})
	assert.Assert(t, m.scroll < m.logs.Len(m.logFilter()))
	assert.Assert(t, !strings.Contains(frame(m), "waiting for log lines"))
}

func TestOnePingRetryChain(t *testing.T) {
	p, cs := fake.Shop()
	m := New(fake.New(p, cs), newSupervisor(t.Context()), Options{})
	_, first := m.Update(pingMsg{err: errTest, at: t0})
	assert.Assert(t, first != nil)
	_, second := m.Update(pingMsg{err: errTest, at: t0}) // e.g. after pressing r
	assert.Assert(t, second == nil, "a retry is already scheduled")
	m.Update(retryPingMsg{})
	_, third := m.Update(pingMsg{err: errTest, at: t0})
	assert.Assert(t, third != nil)
	// once up, a late failing probe does not take the dashboard down
	m.Update(pingMsg{at: t0})
	m.Update(pingMsg{err: errTest, at: t0})
	assert.Equal(t, m.phase, phaseDashboard)
}

func TestFirstPsFailureRetries(t *testing.T) {
	p, cs := fake.Shop()
	m := New(fake.New(p, cs), newSupervisor(t.Context()), Options{})
	_, cmd := m.Update(psMsg{err: errTest, at: t0})
	assert.Assert(t, cmd != nil)
	assert.Assert(t, !m.loaded)
}

func TestDroppedEventsTriggerReconcile(t *testing.T) {
	m, _ := shopModel(t, 80, 24)
	_, cmd := m.Update(eventsMsg{gen: 1, dropped: 5})
	assert.Assert(t, cmd != nil)
	assert.Assert(t, m.psPending)
}

func TestLongProjectNameKeepsEngineBadge(t *testing.T) {
	m, _ := shopModel(t, 80, 24)
	m.project.Name = strings.Repeat("very-long-project-name-", 5)
	assert.Assert(t, strings.Contains(strings.Split(frame(m), "\n")[0], "engine  14:02"))
}

func TestDownDialogIsOptInAndArmed(t *testing.T) {
	m, f := shopModel(t, 80, 24)
	open := press(m, "D")
	assert.Assert(t, m.dialog != nil)
	assert.Assert(t, press(m, "y") == nil)
	assert.Assert(t, m.dialog != nil, "a typed-ahead y does not confirm a dialog that just opened")
	assert.Assert(t, strings.Contains(frame(m), "armed in 1s"))
	m.Update(open().(armMsg))
	fr := frame(m)
	assert.Assert(t, strings.Contains(fr, "$ docker compose down"), fr)
	assert.Assert(t, !strings.Contains(fr, "--volumes"), "volumes are opt-in")
	assert.Assert(t, strings.Contains(fr, "shop_dbdata"), "the volumes at stake are named")

	// data-destroying options turn the dialog red and disarm the confirm key
	cmd := press(m, "v")
	assert.Assert(t, cmd != nil)
	assert.Assert(t, strings.Contains(frame(m), "DESTROYS DATA"))
	assert.Assert(t, strings.Contains(frame(m), "$ docker compose down --volumes"))
	assert.Assert(t, press(m, "y") == nil)
	assert.Assert(t, m.dialog != nil, "typed-ahead y does not confirm")
	armed := cmd().(armMsg)
	m.Update(armed)
	press(m, "o")
	start := press(m, "y")
	assert.Assert(t, m.dialog == nil)
	assert.Assert(t, start != nil)
	_ = step(m, start)
	assert.Assert(t, slices.Contains(waitCalls(t, f, 1), "down {Volumes:true RemoveOrphans:true Images:}"))
}

func TestDownDialogCancel(t *testing.T) {
	m, f := shopModel(t, 80, 24)
	press(m, "D", "esc")
	assert.Assert(t, m.dialog == nil)
	press(m, "D", "n")
	assert.Assert(t, m.dialog == nil)
	assert.Assert(t, !m.running("down"))
	assert.Equal(t, len(f.Calls()), 0)
}

func TestStaleArmTimerIsIgnored(t *testing.T) {
	m, _ := shopModel(t, 80, 24)
	press(m, "D")
	cmd := press(m, "v")
	first := cmd().(armMsg)
	cmd = press(m, "i") // changes the options again: new timer
	second := cmd().(armMsg)
	m.Update(first)
	assert.Assert(t, !m.dialog.armed)
	m.Update(second)
	assert.Assert(t, m.dialog.armed)
}

func TestUpInLabelOnlyModeExplains(t *testing.T) {
	_, cs := fake.Shop()
	m := New(fake.New(client.Project{Name: "shop", LabelOnly: true}, cs), newSupervisor(t.Context()), Options{})
	send(m, tea.WindowSizeMsg{Width: 80, Height: 24}, pingMsg{at: t0}, psMsg{cs: cs, at: t0})
	assert.Assert(t, press(m, "U") == nil)
	last, _ := m.lastActivity()
	assert.Assert(t, strings.Contains(last.Text, "label-only"))
}

func TestOpProgressShowsOnRowsAndClearsAtTheEnd(t *testing.T) {
	m, f := shopModel(t, 80, 24)
	send(m, psMsg{at: t0})
	f.OpScript("up", []client.OpEvent{{Resource: "Container shop-web-1", Text: "Starting"}, {Resource: "Network shop_default", Text: "Created"}}, 0, nil)
	cmd := press(m, "U")
	cmd = step(m, cmd)
	cmd = step(m, cmd)
	assert.Equal(t, rowOf(m, "web").Detail, "Starting")
	assert.Equal(t, rowOf(m, "web").State, client.Starting)
	for cmd != nil {
		if _, done := m.ops[1]; !done {
			break
		}
		cmd = step(m, cmd)
	}
	assert.Equal(t, rowOf(m, "web").State, client.NotCreated)
	last, _ := m.lastActivity()
	assert.Equal(t, last.Status, client.OpDone)
}

func TestNextProblemJumpsAndWraps(t *testing.T) {
	m, f := shopModel(t, 80, 24)
	send(m, eventsMsg{gen: 1, batch: []client.Event{{Time: t0, Service: "web", ContainerID: "web1-id", Action: "die", Attrs: map[string]string{"exitCode": "1"}}}})
	cmd := press(m, "!")
	assert.Equal(t, m.selected(), "web", "the next problem after the cursor")
	assert.Equal(t, m.tab, tabHealth)
	assert.Assert(t, cmd != nil)
	step(m, cmd)
	assert.Assert(t, slices.Contains(f.Calls(), "inspect web1-id"))
	press(m, "!")
	assert.Equal(t, m.selected(), "api", "wraps around")
	press(m, "!")
	assert.Equal(t, m.selected(), "web")
	press(m, "l")
	assert.Equal(t, m.tab, tabLogs)
}

func TestNoProblemSaysSo(t *testing.T) {
	m, _ := shopModel(t, 80, 24)
	send(m, eventsMsg{gen: 1, batch: []client.Event{{Time: t0, Service: "api", ContainerID: "api1-id", Action: "health_status: healthy"}}})
	press(m, "!")
	assert.Equal(t, m.tab, tabLogs)
	last, _ := m.lastActivity()
	assert.Assert(t, strings.Contains(last.Text, "no service needs attention"))
}

func TestHealthTabReinspectsOnHealthEvent(t *testing.T) {
	m, f := shopModel(t, 80, 24)
	step(m, press(m, "!"))
	assert.Assert(t, strings.Contains(frame(m), "exit 22"))
	n := len(f.Calls())
	_, cmd := m.Update(eventsMsg{gen: 1, batch: []client.Event{{Time: t0, Service: "api", ContainerID: "api1-id", Action: "health_status: unhealthy"}}})
	assert.Assert(t, cmd != nil)
	assert.Assert(t, strings.Contains(frame(m), "inspecting"))
	_ = n
}

func TestHealthTabWithoutHealthcheck(t *testing.T) {
	m, _ := shopModel(t, 80, 24)
	cmd := press(m, "j", "j", "j", "]") // mail has no healthcheck
	assert.Equal(t, m.selected(), "mail")
	step(m, cmd)
	assert.Assert(t, strings.Contains(frame(m), "no healthcheck"), frame(m))
}

func TestInspectFailureIsShown(t *testing.T) {
	m, _ := shopModel(t, 80, 24)
	press(m, "]")
	m.Update(inspectMsg{id: "api1-id", err: errors.New("no such container\nretry"), at: t0})
	assert.Assert(t, strings.Contains(frame(m), "cannot inspect: no such container retry"))
}

func TestWatchToggle(t *testing.T) {
	m, f := shopModel(t, 80, 24)
	cmd := press(m, "W")
	assert.Assert(t, m.watching)
	assert.Assert(t, strings.Contains(frame(m), "watch: on"))
	cmd = step(m, cmd) // started
	f.EmitWatch(client.WatchEvent{Kind: client.WatchRebuild, Services: []string{"web"}, Text: `Rebuilding service(s) ["web"] after changes were detected...`})
	cmd = step(m, cmd)
	assert.Equal(t, rowOf(m, "web").Detail, "rebuilding")
	f.EmitWatch(client.WatchEvent{Kind: client.WatchBuilt, Services: []string{"web"}, Text: `service(s) ["web"] successfully built`})
	step(m, cmd)
	assert.Equal(t, rowOf(m, "web").Detail, "healthy")

	// stopping cancels the producer and makes the old messages stale
	press(m, "W")
	assert.Assert(t, !m.watching)
	assert.Assert(t, strings.Contains(frame(m), "watch: off"))
	_, cmd2 := m.Update(watchMsg{gen: 1, events: []client.WatchEvent{{Kind: client.WatchSync, Services: []string{"api"}}}})
	assert.Assert(t, cmd2 == nil)
	assert.Equal(t, rowOf(m, "api").Detail, "unhealthy")
}

func TestWatchEndedWithError(t *testing.T) {
	m, _ := shopModel(t, 80, 24)
	press(m, "W")
	m.Update(watchEndedMsg{gen: m.watchGen, err: errors.New("no service with a watch section"), at: t0})
	assert.Assert(t, !m.watching)
	last, _ := m.lastActivity()
	assert.Equal(t, last.Status, client.OpError)
}

func TestWatchInLabelOnlyMode(t *testing.T) {
	_, cs := fake.Shop()
	m := New(fake.New(client.Project{Name: "shop", LabelOnly: true}, cs), newSupervisor(t.Context()), Options{})
	send(m, tea.WindowSizeMsg{Width: 80, Height: 24}, pingMsg{at: t0}, psMsg{cs: cs, at: t0})
	assert.Assert(t, press(m, "W") == nil)
	assert.Assert(t, !m.watching)
}

func TestEngineLostMidSession(t *testing.T) {
	m, _ := shopModel(t, 80, 24)
	// the periodic probe: every fifth tick
	var probe tea.Cmd
	for range probeEvery {
		_, probe = m.Update(tickMsg(t0))
	}
	assert.Assert(t, probe != nil)
	assert.Assert(t, m.pingBusy)
	_, again := m.Update(tickMsg(t0))
	assert.Assert(t, again != nil)
	assert.Assert(t, m.pingBusy, "one probe at a time")

	send(m, pingMsg{err: errTest, at: t0})
	assert.Assert(t, m.engineLost && m.stale)
	assert.Equal(t, m.phase, phaseDashboard, "the last known state stays on screen")
	f := frame(m)
	assert.Assert(t, strings.Contains(f, "engine unreachable"), f)
	assert.Assert(t, strings.Contains(f, "api"), "the rows are still there")

	// the actions are disabled, with the reason
	for _, k := range []string{"U", "r", "D", "W"} {
		assert.Assert(t, press(m, k) == nil, k)
	}
	assert.Assert(t, m.dialog == nil && !m.watching && !m.running("restart"))
	last, _ := m.lastActivity()
	assert.Assert(t, strings.Contains(last.Text, "disabled while the engine is unreachable"))

	// it comes back: streams are re-subscribed from where they stopped
	m.lastEvent = t0
	oldGen := m.evGen
	m.pingBusy = true
	_, cmd := m.Update(pingMsg{at: t0.Add(time.Second)})
	assert.Assert(t, cmd != nil)
	assert.Assert(t, !m.engineLost && !m.stale)
	assert.Assert(t, m.evGen > oldGen)
	assert.Assert(t, strings.Contains(frame(m), "engine"))
	press(m, "D")
	assert.Assert(t, m.dialog != nil, "actions work again")
}

func TestStreamsKeepWorkingAfterAFailedProbeOnly(t *testing.T) {
	m, _ := shopModel(t, 80, 24)
	send(m, pingMsg{err: errTest, at: t0}, pingMsg{err: errTest, at: t0})
	assert.Equal(t, len(m.activity), 1, "the loss is reported once")
}

func TestReadOnlyHidesAndDisablesActions(t *testing.T) {
	m, f := shopModelOpts(t, 80, 24, Options{ReadOnly: true})
	fr := frame(m)
	assert.Assert(t, strings.Contains(fr, "READ-ONLY"))
	footer := strings.Split(fr, "\n")[23]
	for _, hidden := range []string{"U up", "r restart", "D down", "W watch"} {
		assert.Assert(t, !strings.Contains(footer, hidden), "%q in %q", hidden, footer)
	}
	assert.Assert(t, strings.Contains(footer, "jk move") && strings.Contains(footer, "! issue"))
	for _, k := range []string{"U", "r", "D", "W"} {
		assert.Assert(t, press(m, k) == nil, k)
	}
	assert.Assert(t, m.dialog == nil && !m.watching && !m.running("restart") && !m.running("up"))
	assert.Equal(t, len(f.Calls()), 0)
	last, _ := m.lastActivity()
	assert.Assert(t, strings.Contains(last.Text, "read-only"))
	press(m, "?")
	assert.Assert(t, !strings.Contains(frame(m), "Actions"))
}

func TestHealthProbeOutputIsWrappedNotCut(t *testing.T) {
	m, _ := shopModel(t, 80, 24)
	step(m, press(m, "!"))
	assert.Assert(t, strings.Contains(frame(m), "error: 503"), frame(m))
}

func TestStatusLineKeepsTheFinishedOperation(t *testing.T) {
	m, _ := shopModel(t, 80, 24)
	press(m, "r")
	m.Update(opStartedMsg{id: 1, p: newPump[client.OpEvent](1), at: t0})
	// a container exiting by signal during the operation is not news
	send(m, eventsMsg{gen: m.evGen, batch: []client.Event{{Time: t0, Service: "worker", ContainerID: "worker1-id", Action: "die", Attrs: map[string]string{"exitCode": "143"}}}})
	m.Update(opDoneMsg{id: 1, at: t0.Add(2 * time.Second)})
	send(m, tickMsg(t0.Add(3*time.Second)))
	assert.Assert(t, strings.Contains(frame(m), "restart api done in 2s"), frame(m))
	// an unrelated crash is news, but the operation stays for a few seconds
	send(m, eventsMsg{gen: m.evGen, batch: []client.Event{{Time: t0, Service: "mail", ContainerID: "mail1-id", Action: "die", Attrs: map[string]string{"exitCode": "1"}}}})
	assert.Assert(t, strings.Contains(frame(m), "restart api done"))
	send(m, tickMsg(t0.Add(30*time.Second)))
	assert.Assert(t, strings.Contains(frame(m), "exited (1)"))
}
