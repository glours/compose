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
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/docker/compose/v5/internal/tui/client"
)

// action describes an operation the user can start.
type action struct {
	verb     string
	services []string // the targets, shown in the activity line
	cmdline  string   // the equivalent CLI command
	busy     bool     // mark the targets as restarting while it runs
	run      func(ctx context.Context, sink func(client.OpEvent)) error
}

// startAction records the operation and returns the command that runs it.
func (m *Model) startAction(a action) tea.Cmd {
	if m.blocked(a.verb) {
		return nil
	}
	m.opSeq++
	id := m.opSeq
	m.ops[id] = &op{id: id, verb: a.verb, services: a.services, busy: a.busy}
	if a.busy {
		for _, s := range a.services {
			m.busy[s]++
		}
	}
	m.pushActivity(activity{At: m.now, OpID: id, Verb: a.verb, Status: client.OpWorking, Text: opTarget(a.services), Cmd: a.cmdline})
	m.rebuild()
	return m.startOp(id, a.run)
}

func opTarget(services []string) string {
	if len(services) == 0 {
		return allServices
	}
	return joinNames(services)
}

const allServices = "all services"

var numberSuffix = regexp.MustCompile(`-\d+$`)

// restart restarts the targets. The row shows the restarting state at once,
// before the engine confirms it.
func (m *Model) restart() tea.Cmd {
	targets := m.targets()
	if len(targets) == 0 {
		return nil
	}
	c := m.c
	return m.startAction(action{
		verb:     "restart",
		services: targets,
		cmdline:  "docker compose restart " + joinNames(targets),
		busy:     true,
		run: func(ctx context.Context, sink func(client.OpEvent)) error {
			return c.Restart(ctx, targets, sink)
		},
	})
}

// up starts the whole project, like `docker compose up -d`.
func (m *Model) up() tea.Cmd {
	if m.project.LabelOnly {
		m.pushActivity(activity{At: m.now, Verb: "up", Status: client.OpError, Text: "needs a compose file (label-only mode)"})
		return nil
	}
	if m.running("up") {
		return nil
	}
	c := m.c
	return m.startAction(action{
		verb:    "up",
		cmdline: "docker compose up -d",
		run: func(ctx context.Context, sink func(client.OpEvent)) error {
			return c.Up(ctx, sink)
		},
	})
}

func (m *Model) running(verb string) bool {
	for _, o := range m.ops {
		if o.verb == verb {
			return true
		}
	}
	return false
}

// down stops and removes the project, with the options chosen in the dialog.
func (m *Model) down(req client.DownRequest) tea.Cmd {
	c := m.c
	return m.startAction(action{
		verb:    "down",
		cmdline: downCmdline(req),
		run: func(ctx context.Context, sink func(client.OpEvent)) error {
			return c.Down(ctx, req, sink)
		},
	})
}

func downCmdline(req client.DownRequest) string {
	parts := []string{"docker compose down"}
	if req.Volumes {
		parts = append(parts, "--volumes")
	}
	if req.Images != "" {
		parts = append(parts, "--rmi "+req.Images)
	}
	if req.RemoveOrphans {
		parts = append(parts, "--remove-orphans")
	}
	return strings.Join(parts, " ")
}

// onOp handles the lifecycle of operations.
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
			m.noteProgress(o, e)
		}
		m.refreshOpEntry(o)
		m.rebuild()
		return m.nextOp(msg.id, msg.p)
	case opDoneMsg:
		return m.onOpDone(msg)
	}
	return nil
}

// noteProgress folds one progress event into the operation and, when it
// concerns a container of a service, into that service's row.
func (m *Model) noteProgress(o *op, e client.OpEvent) {
	if e.Text != "" {
		o.last = oneLine(strings.TrimSpace(e.Resource + " " + e.Text))
	}
	if svc := m.serviceOfResource(e.Resource); svc != "" && e.Text != "" {
		m.notes[svc] = oneLine(e.Text)
	}
}

// serviceOfResource maps "Container shop-web-1" to "web" ("" when it is not
// a container of a known service).
func (m *Model) serviceOfResource(res string) string {
	name, ok := strings.CutPrefix(res, "Container ")
	if !ok {
		return ""
	}
	name = strings.TrimPrefix(name, m.project.Name+"-")
	name = numberSuffix.ReplaceAllString(name, "")
	for _, s := range m.project.Services {
		if s.Name == name {
			return name
		}
	}
	return ""
}

func (m *Model) onOpDone(msg opDoneMsg) tea.Cmd {
	m.now = msg.at
	o := m.ops[msg.id]
	if o == nil {
		return nil
	}
	delete(m.ops, msg.id)
	if o.busy {
		for _, s := range o.services {
			m.busy[s]--
			if m.busy[s] <= 0 {
				delete(m.busy, s)
			}
		}
	}
	if len(m.ops) == 0 {
		clear(m.notes)
	}
	elapsed := msg.at.Sub(o.started).Round(100 * time.Millisecond)
	target := opTarget(o.services)
	for i := range m.activity {
		a := &m.activity[i]
		if a.OpID != o.id {
			continue
		}
		a.Ended = msg.at
		if msg.err != nil {
			a.Status, a.Text = client.OpError, oneLine(fmt.Sprintf("%s failed after %s: %v", target, elapsed, msg.err))
		} else {
			a.Status, a.Text = client.OpDone, fmt.Sprintf("%s done in %s", target, elapsed)
		}
	}
	m.rebuild()
	return m.psCmd()
}

func (m *Model) refreshOpEntry(o *op) {
	for i := range m.activity {
		if a := &m.activity[i]; a.OpID == o.id {
			a.Status = client.OpWorking
			a.Text = opTarget(o.services)
			if o.last != "" {
				a.Text += " " + m.dot() + " " + o.last
			}
		}
	}
}
