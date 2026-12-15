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
	"strings"
	"testing"
	"time"

	"gotest.tools/v3/assert"

	"github.com/docker/compose/v5/internal/tui/client"
)

func TestLabRowsShowEveryKindOfService(t *testing.T) {
	m, _ := labModel(t, 120, 40)
	assert.Equal(t, rowOf(m, "web").State, client.Healthy)
	assert.Equal(t, rowOf(m, "migrate").State, client.Completed)
	assert.Equal(t, rowOf(m, "seed").State, client.Failed)
	assert.Equal(t, rowOf(m, "seed").Detail, "exited (3)")
	assert.Equal(t, rowOf(m, "crash").State, client.Restarting)
	debug := rowOf(m, "debug")
	assert.Equal(t, debug.State, client.NotCreated)
	assert.Equal(t, debug.Detail, "profile: debug")
	orphan := rowOf(m, "legacy")
	assert.Assert(t, orphan.Orphan)
	assert.Equal(t, orphan.Detail, "orphan: running")
	// the one-off container of web is not a replica of web
	assert.Equal(t, rowOf(m, "web").Total, 1)
	f := frame(m)
	for _, want := range []string{"✓ migrate", "done", "profile: debug", "orphan: running"} {
		assert.Assert(t, strings.Contains(f, want), "%q missing in\n%s", want, f)
	}
}

func TestOrphanRowsAreReadOnly(t *testing.T) {
	m, f := labModel(t, 120, 40)
	press(m, "G") // the orphan sorts last
	assert.Equal(t, m.selected(), "legacy")
	assert.Assert(t, press(m, "r") == nil)
	assert.Assert(t, strings.Contains(frame(m), "not in the compose file"))
	assert.Equal(t, len(f.Calls()), 0)
}

func TestStoppedStackBanner(t *testing.T) {
	m, _ := labStoppedModel(t, 80, 24)
	f := frame(m)
	assert.Assert(t, strings.Contains(f, "stack stopped"), f)
	assert.Assert(t, strings.Contains(f, "U up"), f)
	assert.Equal(t, rowOf(m, "app").State, client.Stopped)
	assert.Equal(t, rowOf(m, "web").State, client.Stopped)
	_, banner := m.banner()
	assert.Assert(t, banner)
	// no containers at all: never created
	send(m, psMsg{at: t0})
	f = frame(m)
	assert.Assert(t, strings.Contains(f, "not created") && strings.Contains(f, "U up"), f)
	// the banner goes away as soon as an operation runs, and with a service up
	press(m, "U")
	assert.Assert(t, !strings.Contains(frame(m), "nothing of this project"), frame(m))
	m, _ = shopModel(t, 80, 24)
	assert.Assert(t, !strings.Contains(frame(m), "stack stopped"))
}

func TestReadOnlyStoppedBannerHasNoUpHint(t *testing.T) {
	m, _ := shopModelOpts(t, 80, 24, Options{ReadOnly: true})
	send(m, psMsg{at: t0})
	f := frame(m)
	assert.Assert(t, strings.Contains(f, "not created") && !strings.Contains(f, "U up"), f)
}

func TestSigkillDuringOurStopIsAStop(t *testing.T) {
	m, _ := shopModel(t, 80, 24)
	die := func() {
		send(m, eventsMsg{gen: m.evGen, batch: []client.Event{
			{Time: t0, Service: "web", ContainerID: "web1-id", Action: "die", Attrs: map[string]string{"exitCode": "137"}},
		}})
	}
	die() // nobody asked: a crash
	assert.Equal(t, rowOf(m, "web").State, client.Failed)
	send(m, eventsMsg{gen: m.evGen, batch: []client.Event{{Time: t0, Service: "web", ContainerID: "web1-id", Action: "start"}}})
	m.ops[1] = &op{id: 1, verb: "stop", running: map[string]bool{"web1-id": true}}
	die()
	assert.Equal(t, rowOf(m, "web").State, client.Stopped)
	// started again: a later SIGKILL is a crash again
	delete(m.ops, 1)
	send(m, eventsMsg{gen: m.evGen, batch: []client.Event{{Time: t0, Service: "web", ContainerID: "web1-id", Action: "start"}}})
	die()
	assert.Equal(t, rowOf(m, "web").State, client.Failed)
}

func TestSigkillExitReachingUsAfterTheStopEndedIsAStop(t *testing.T) {
	m, _ := shopModel(t, 80, 24)
	m.ops[1] = &op{id: 1, verb: "stop", services: []string{"web"}, running: map[string]bool{"web1-id": true}}
	m.Update(opDoneMsg{id: 1, at: t0})
	// the die event was lost (reconnect) or late: only the Ps says so
	send(m, psMsg{cs: []client.Container{
		{ID: "web1-id", Name: "shop-web-1", Service: "web", State: "exited", ExitCode: 137},
		{ID: "db1-id", Name: "shop-db-1", Service: "db", State: "exited", ExitCode: 137},
	}, at: t0})
	assert.Equal(t, rowOf(m, "web").State, client.Stopped)
	assert.Equal(t, rowOf(m, "db").State, client.Failed, "not covered by that stop")
}

func TestOOMKilledBeforeTheStopStaysAFailure(t *testing.T) {
	m, _ := shopModel(t, 80, 24)
	// db was already dead (SIGKILL by the OOM killer) when the stack was stopped
	send(m, psMsg{cs: []client.Container{
		{ID: "web1-id", Name: "shop-web-1", Service: "web", State: "running"},
		{ID: "db1-id", Name: "shop-db-1", Service: "db", State: "exited", ExitCode: 137},
	}, at: t0})
	m.ops[1] = &op{id: 1, verb: "down", running: m.runningIDs(action{verb: "down"})}
	m.Update(opDoneMsg{id: 1, at: t0})
	send(m, psMsg{cs: []client.Container{
		{ID: "web1-id", Name: "shop-web-1", Service: "web", State: "exited", ExitCode: 137},
		{ID: "db1-id", Name: "shop-db-1", Service: "db", State: "exited", ExitCode: 137},
	}, at: t0})
	assert.Equal(t, rowOf(m, "web").State, client.Stopped)
	assert.Equal(t, rowOf(m, "db").State, client.Failed)
}

func TestLateDieOfOurStopMakesNoNoise(t *testing.T) {
	m, _ := shopModel(t, 80, 24)
	m.ops[1] = &op{id: 1, verb: "stop", running: map[string]bool{"web1-id": true}}
	m.Update(opDoneMsg{id: 1, at: t0})
	before := len(m.activity)
	m.Update(tickMsg(t0))
	send(m, eventsMsg{gen: m.evGen, batch: []client.Event{
		{Time: t0, Service: "web", ContainerID: "web1-id", Action: "die", Attrs: map[string]string{"exitCode": "137"}},
	}})
	for _, a := range m.activity[before:] {
		assert.Assert(t, !strings.Contains(a.Text, "exited (137)"), a.Text)
	}
	assert.Equal(t, rowOf(m, "web").State, client.Stopped)
	// long after the grace period the same exit is a crash again
	m.Update(tickMsg(t0.Add(stopGrace + time.Second)))
	m.Update(eventsMsg{gen: m.evGen, batch: []client.Event{{Time: t0, Service: "db", ContainerID: "db1-id", Action: "die", Attrs: map[string]string{"exitCode": "137"}}}})
	assert.Equal(t, rowOf(m, "db").State, client.Failed)
}

func TestStaleStopMarksArePrunedByPs(t *testing.T) {
	m, _ := shopModel(t, 80, 24)
	m.stoppedByUs["web1-id"] = true
	m.stoppedByUs["gone-id"] = true
	send(m, psMsg{cs: []client.Container{{ID: "web1-id", Name: "shop-web-1", Service: "web", State: "running"}}, at: t0})
	assert.Equal(t, len(m.stoppedByUs), 0)
}

func TestCreatedContainerIsNotStarting(t *testing.T) {
	m, _ := shopModel(t, 80, 24)
	send(m, psMsg{cs: []client.Container{{ID: "web1-id", Name: "shop-web-1", Service: "web", State: "created"}}, at: t0})
	assert.Equal(t, rowOf(m, "web").State, client.Created)
	assert.Assert(t, !rowOf(m, "web").State.Problem())
}
