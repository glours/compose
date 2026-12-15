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
	"strings"
	"sync/atomic"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/exp/teatest/v2"
	"gotest.tools/v3/assert"

	"github.com/docker/compose/v5/internal/tui/client"
	"github.com/docker/compose/v5/internal/tui/client/fake"
)

// journey is one of the six journeys of UX_PROPOSALS.md §1.5, with the keys
// that do it on the fixture. Budget rules (§1.6): every journey <= 6 keys,
// 20 keys for all of them.
type journey struct {
	id      string
	keys    []string
	pending string      // reason, when the journey is not implemented yet
	steps   int         // commands to run after the last key (default 1)
	finish  bool        // run the operation to its end before checking
	extra   bool        // added by Phase 5: counts in the budget checks, not in the keystroke sum of the six
	fixture fixtureFunc // the project the journey runs on (default: the shop)
	setup   func(m *Model, f *fake.Fake)
	done    func(m *Model) bool
}

// fixtureFunc builds a dashboard model on a fixture at the given size.
type fixtureFunc func(t *testing.T, w, h int) (*Model, *fake.Fake)

func (j journey) model(t *testing.T, w, h int) (*Model, *fake.Fake) {
	t.Helper()
	if j.fixture != nil {
		return j.fixture(t, w, h)
	}
	return shopModel(t, w, h)
}

var journeys = []journey{
	{
		id:   "J1 start the stack",
		keys: []string{"U"},
		setup: func(m *Model, f *fake.Fake) {
			send(m, psMsg{at: t0}) // project down
			f.OpScript("up", []client.OpEvent{
				{Resource: "Container shop-db-1", Text: "Creating"},
				{Resource: "Container shop-api-1", Text: "Starting"},
			}, 0, nil)
		},
		done: func(m *Model) bool {
			f := frame(m)
			return m.running("up") && rowOf(m, "api").Detail == "Starting" && rowOf(m, "db").Detail == "Creating" &&
				strings.Contains(f, "up all services")
		},
	},
	{
		id:   "J2 why is api unhealthy",
		keys: []string{"!"},
		done: func(m *Model) bool {
			f := frame(m)
			return m.tab == tabHealth && strings.Contains(f, "exit 22") && strings.Contains(f, "failing streak 3") &&
				strings.Contains(f, "ERROR pool") && strings.Contains(f, "depends_on")
		},
	},
	{
		id:   "J3 follow logs of 3 services",
		keys: []string{"space", "j", "j", "space", "G", "space"},
		done: func(m *Model) bool {
			f := frame(m)
			return strings.Contains(f, "api + db + worker (marked)") && strings.Contains(f, "ERROR pool") &&
				strings.Contains(f, "LOG:  duration") && strings.Contains(f, "job=4411")
		},
	},
	{
		id:   "J4 restart worker",
		keys: []string{"G", "r"},
		done: func(m *Model) bool {
			f := frame(m)
			return rowOf(m, "worker").State == client.Restarting && strings.Contains(f, "restart worker")
		},
	},
	{
		id:    "J5 watch mode",
		keys:  []string{"W"},
		steps: 2,
		setup: func(_ *Model, f *fake.Fake) {
			f.EmitWatch(client.WatchEvent{Kind: client.WatchEnabled, Text: "Watch enabled"})
			f.EmitWatch(client.WatchEvent{Kind: client.WatchSync, Services: []string{"api"}, Text: `Syncing service "api" after 2 changes were detected`})
		},
		done: func(m *Model) bool {
			f := frame(m)
			return m.watching && strings.Contains(f, "watch: on") && strings.Contains(f, "Syncing service") && rowOf(m, "api").Detail == "syncing"
		},
	},
	{
		id:   "J6 clean up",
		keys: []string{"D", "y"},
		setup: func(_ *Model, f *fake.Fake) {
			f.OpScript("down", []client.OpEvent{{Resource: "Container shop-api-1", Text: "Stopping"}}, 0, nil)
		},
		done: func(m *Model) bool {
			return m.dialog == nil && m.running("down") && strings.Contains(frame(m), "down all services")
		},
	},
	{
		id:      "J7 start a stopped stack",
		extra:   true,
		fixture: labStoppedModel,
		keys:    []string{"U"},
		setup: func(_ *Model, f *fake.Fake) {
			f.OpScript("up", []client.OpEvent{
				{Resource: "Container lab-web-1", Text: "Starting"},
				{Resource: "Container lab-app-1", Text: "Starting"},
			}, 0, nil)
		},
		done: func(m *Model) bool {
			f := frame(m)
			return m.running("up") && rowOf(m, "web").Detail == "Starting" && rowOf(m, "app").State == client.Starting &&
				!strings.Contains(f, "stack stopped") && strings.Contains(f, "up all services")
		},
	},
	{
		id:    "J8 stop a service",
		extra: true,
		keys:  []string{"s"},
		setup: func(_ *Model, f *fake.Fake) {
			f.OpScript("stop", []client.OpEvent{{Resource: "Container shop-api-1", Text: "Stopping"}}, 0, nil)
		},
		done: func(m *Model) bool {
			return m.running("stop") && rowOf(m, "api").Detail == "stopping" && strings.Contains(frame(m), "stop api")
		},
	},
	{
		id:    "J9 start it again",
		extra: true,
		keys:  []string{"S"},
		setup: func(m *Model, f *fake.Fake) {
			_, cs := fake.Shop()
			for i := range cs {
				if cs[i].Service == "api" {
					cs[i].State, cs[i].ExitCode, cs[i].Health = "exited", 143, ""
				}
			}
			send(m, psMsg{cs: cs, at: t0})
			f.OpScript("start", []client.OpEvent{{Resource: "Container shop-api-1", Text: "Starting"}}, 0, nil)
		},
		done: func(m *Model) bool {
			return m.running("start") && rowOf(m, "api").State == client.Starting && strings.Contains(frame(m), "start api")
		},
	},
	{
		id:     "J10 converge a running stack",
		extra:  true,
		finish: true,
		keys:   []string{"U"},
		setup: func(_ *Model, f *fake.Fake) {
			_, cs := fake.Shop()
			var script []client.OpEvent
			for _, c := range cs {
				res := "Container " + c.Name
				if c.Service == "api" {
					script = append(script, client.OpEvent{Resource: res, Text: "Recreate"}, client.OpEvent{Resource: res, Text: "Recreated", Status: client.OpDone})
					continue
				}
				script = append(script, client.OpEvent{Resource: res, Text: "Running", Status: client.OpDone})
			}
			f.OpScript("up", script, 0, nil)
		},
		done: func(m *Model) bool {
			f := frame(m)
			return !m.running("up") && strings.Contains(f, "1 recreated") && strings.Contains(f, "8 unchanged")
		},
	},
	{
		id:      "J11 why did up fail",
		extra:   true,
		finish:  true,
		fixture: labModel,
		keys:    []string{"U"},
		setup: func(_ *Model, f *fake.Fake) {
			f.OpScript("up", []client.OpEvent{
				{Resource: "Image example.invalid/ghost:1", Text: "Pulling"},
				{Resource: "Image example.invalid/ghost:1", Text: "Error", Detail: "pull access denied for ghost, repository does not exist", Status: client.OpError},
			}, 0, errors.New("Error response from daemon: pull access denied for ghost, repository does not exist"))
		},
		done: func(m *Model) bool {
			f := frame(m)
			ghost := rowOf(m, "ghost")
			return !m.running("up") && ghost.State == client.Failed && ghost.Detail == "pull failed" &&
				strings.Contains(f, "pull access denied") && rowOf(m, "web").State == client.Healthy
		},
	},
	{
		id:    "J12 discover any command",
		extra: true,
		keys:  []string{":"},
		done: func(m *Model) bool {
			f := frame(m)
			return m.palette != nil && strings.Contains(f, "$ docker compose stop api") && strings.Contains(f, "$ docker compose restart api") &&
				strings.Contains(f, "$ docker compose up -d")
		},
	},
}

func TestJourneyBudget(t *testing.T) {
	total := 0
	for _, j := range journeys {
		assert.Assert(t, len(j.keys) <= 6, "%s uses %d keys", j.id, len(j.keys))
		total += len(j.keys)
	}
	assert.Assert(t, total <= 20, "journeys use %d keys", total)
}

func TestJourneys(t *testing.T) {
	for _, j := range journeys {
		t.Run(j.id, func(t *testing.T) {
			if j.pending != "" {
				t.Skip(j.pending)
			}
			for _, size := range [][2]int{{80, 24}, {200, 50}} {
				m := runJourney(t, j, size[0], size[1])
				assert.Assert(t, j.done(m), "%dx%d:\n%s", size[0], size[1], frame(m))
			}
		})
	}
}

// runJourney plays a journey's keys on the fixture and lets the commands they
// start deliver their first messages.
func runJourney(t *testing.T, j journey, w, h int) *Model {
	t.Helper()
	m, f := j.model(t, w, h)
	if j.setup != nil {
		j.setup(m, f)
	}
	var cmd tea.Cmd
	for _, k := range j.keys {
		cmd = press(m, k)
		if m.dialog != nil && !m.dialog.armed { // the human waits for the dialog to arm
			m.Update(armMsg{seq: m.dialog.seq})
		}
	}
	if j.finish {
		for range 200 {
			if len(m.ops) == 0 || cmd == nil {
				break
			}
			cmd = step(m, cmd)
		}
		return m
	}
	switch {
	case m.running("up") || m.running("down") || m.running("stop") || m.running("start"):
		cmd = step(m, cmd) // the operation starts
		step(m, cmd)       // its first progress
	case cmd != nil:
		for range max(j.steps, 1) { // e.g. the engine inspect behind the Health tab
			cmd = step(m, cmd)
		}
	}
	return m
}

// probe exposes the last frame of a program run by teatest: teatest's output
// is a stream of renderer diffs, which is not something to assert on.
type probe struct {
	*Model
	frame *atomic.Pointer[string]
}

func (p probe) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	_, cmd := p.Model.Update(msg)
	return p, cmd
}

func (p probe) View() tea.View {
	v := p.Model.View()
	s := ansi.Strip(v.Content)
	p.frame.Store(&s)
	return v
}

func waitFrame(t *testing.T, p probe, cond func(string) bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if f := p.frame.Load(); f != nil && cond(*f) {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	f := ""
	if s := p.frame.Load(); s != nil {
		f = *s
	}
	t.Fatalf("condition not reached; last frame:\n%s", f)
}

// TestProgramRestartJourney runs the real Bubble Tea program against the
// fake client: events and logs go through the pumps, the restart through an
// operation, and nothing leaks on exit.
func TestProgramRestartJourney(t *testing.T) {
	defer verifyNoLeaks(t)
	p, cs := fake.Shop()
	f := fake.New(p, cs)
	f.RestartScript([]client.OpEvent{{Resource: "Container shop-worker-1", Text: "Restarting"}, {Resource: "Container shop-worker-1", Text: "Started", Status: client.OpDone}}, 200*time.Millisecond, nil)
	sup := newSupervisor(t.Context())
	pr := probe{Model: New(f, sup, Options{}), frame: &atomic.Pointer[string]{}}
	tm := teatest.NewTestModel(t, pr, teatest.WithInitialTermSize(80, 24))

	waitFrame(t, pr, func(s string) bool { return strings.Contains(s, "✗ api") && strings.Contains(s, "unhealthy") })

	f.Log(client.LogLine{Service: "worker", Container: "worker-1", Text: "job=1 picked"})
	tm.Type("G")
	tm.Type("r")
	waitFrame(t, pr, func(s string) bool { return strings.Contains(s, "↻ worker") && strings.Contains(s, "restart worker") })
	waitFrame(t, pr, func(s string) bool { return strings.Contains(s, "worker done in") })
	waitFrame(t, pr, func(s string) bool { return strings.Contains(s, "job=1 picked") })

	// engine events flip a row without any key press
	f.Emit(client.Event{Time: time.Now(), Service: "cache", ContainerID: "cache1-id", Action: "health_status: unhealthy"})
	waitFrame(t, pr, func(s string) bool { return strings.Contains(s, "✗ cache") })

	tm.Type("q")
	tm.WaitFinished(t, teatest.WithFinalTimeout(3*time.Second))
	sup.Stop(2 * time.Second)
	assert.Assert(t, len(f.Calls()) > 0)
}
