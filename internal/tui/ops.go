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
	"errors"
	"fmt"
	"regexp"
	"slices"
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
	if o := m.anyOp(); o != nil { // one mutating operation at a time
		m.pushActivity(activity{At: m.now, Verb: a.verb, Status: client.OpWarning, Text: "wait: " + o.verb + " is running"})
		return nil
	}
	m.forgetFailures(a.services)
	m.opSeq++
	id := m.opSeq
	m.ops[id] = &op{id: id, verb: a.verb, services: a.services, busy: a.busy, running: m.runningIDs(a)}
	if a.busy {
		for _, s := range a.services {
			m.busy[s]++
			m.busyVerb[s] = a.verb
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

// reason is the line of an error that says what went wrong: the last useful
// one (a build error opens with the Dockerfile excerpt and ends with the cause).
func reason(err error) string {
	lines := errorLines(err.Error(), 1<<10)
	switch {
	case len(lines) == 0:
		return err.Error()
	case len(lines) <= 2:
		return strings.TrimPrefix(strings.Join(lines, " "), daemonPrefix)
	}
	return lines[len(lines)-1]
}

// daemonPrefix opens most engine errors and tells nothing.
const daemonPrefix = "Error response from daemon: "

const allServices = "all services"

var numberSuffix = regexp.MustCompile(`-\d+$`)

// restart restarts the targets. The row shows the restarting state at once,
// before the engine confirms it.
func (m *Model) restart() tea.Cmd {
	targets := m.targets()
	if len(targets) == 0 || m.blocked("restart") {
		return nil
	}
	if o := m.orphanTarget(targets); o != "" {
		m.warnOrphan("restart", o)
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

func (m *Model) warnOrphan(verb, name string) {
	m.pushActivity(activity{At: m.now, Verb: verb, Status: client.OpWarning, Text: name + " is not in the compose file: D then o removes it"})
}

// up brings the project up, like `docker compose up -d`, for the services
// (nil: all).
func (m *Model) up(services []string) tea.Cmd {
	if m.project.LabelOnly {
		m.pushActivity(activity{At: m.now, Verb: "up", Status: client.OpError, Text: "needs a compose file (label-only mode)"})
		return nil
	}
	c := m.c
	cmdline := "docker compose up -d"
	if len(services) > 0 {
		cmdline += " " + joinNames(services)
	}
	return m.startAction(action{
		verb:     "up",
		services: services,
		cmdline:  cmdline,
		run: func(ctx context.Context, sink func(client.OpEvent)) error {
			return c.Up(ctx, services, sink)
		},
	})
}

// stop stops the targets (nil: the whole project) and keeps their containers.
func (m *Model) stop(targets []string) tea.Cmd {
	if m.blocked("stop") {
		return nil
	}
	if len(targets) > 0 && m.noContainers(targets) {
		m.pushActivity(activity{At: m.now, Verb: "stop", Status: client.OpWarning, Text: opTarget(targets) + " has no container to stop"})
		return nil
	}
	if o := m.orphanTarget(targets); o != "" {
		m.warnOrphan("stop", o)
		return nil
	}
	c := m.c
	cmdline := "docker compose stop"
	if len(targets) > 0 {
		cmdline += " " + joinNames(targets)
	}
	return m.startAction(action{
		verb:     "stop",
		services: targets,
		cmdline:  cmdline,
		busy:     len(targets) > 0,
		run: func(ctx context.Context, sink func(client.OpEvent)) error {
			return c.Stop(ctx, targets, sink)
		},
	})
}

// stopTargets stops the marked services or the one under the cursor.
func (m *Model) stopTargets() tea.Cmd {
	targets := m.targets()
	if len(targets) == 0 {
		return nil
	}
	return m.stop(targets)
}

// start starts the targets. `start` cannot create a container, so a service
// that has none (never created, behind a profile, or whose pull failed) goes
// through `up`.
func (m *Model) start(targets []string) tea.Cmd {
	if len(targets) == 0 || m.blocked("start") {
		return nil
	}
	if o := m.orphanTarget(targets); o != "" {
		m.warnOrphan("start", o)
		return nil
	}
	for _, r := range m.rowsOf(targets) {
		if r.State == client.Paused {
			m.pushActivity(activity{At: m.now, Verb: "start", Status: client.OpWarning, Text: r.Name + " is paused: docker compose unpause " + r.Name})
			return nil
		}
	}
	if m.allUp(targets) {
		m.pushActivity(activity{At: m.now, Verb: "start", Status: client.OpWarning, Text: opTarget(targets) + " already running"})
		return nil
	}
	if m.needsCreate(targets) {
		return m.up(targets)
	}
	c := m.c
	return m.startAction(action{
		verb:     "start",
		services: targets,
		cmdline:  "docker compose start " + joinNames(targets),
		run: func(ctx context.Context, sink func(client.OpEvent)) error {
			return c.Start(ctx, targets, sink)
		},
	})
}

// anyOp returns the oldest running mutating operation, if there is one.
func (m *Model) anyOp() *op {
	var found *op
	for _, o := range m.ops {
		if found == nil || o.id < found.id {
			found = o
		}
	}
	return found
}

func (m *Model) rowsOf(targets []string) []row {
	var out []row
	for _, r := range m.rows {
		if slices.Contains(targets, r.Name) {
			out = append(out, r)
		}
	}
	return out
}

func (m *Model) allUp(targets []string) bool {
	rs := m.rowsOf(targets)
	for _, r := range rs {
		switch r.State {
		case client.Running, client.Healthy, client.Starting, client.Restarting, client.Unhealthy:
		default:
			return false
		}
	}
	return len(rs) > 0
}

// noContainers reports whether none of the targets has a container.
func (m *Model) noContainers(targets []string) bool {
	for _, r := range m.rowsOf(targets) {
		if r.Total > 0 {
			return false
		}
	}
	return true
}

func (m *Model) needsCreate(targets []string) bool {
	for _, r := range m.rowsOf(targets) {
		if r.Total == 0 && !r.Orphan { // no container: `start` would find nothing to start
			return true
		}
	}
	return false
}

// runningIDs are the containers of a stopping operation that are up.
func (m *Model) runningIDs(a action) map[string]bool {
	switch a.verb {
	case "stop", "down", "restart":
	default:
		return nil
	}
	ids := map[string]bool{}
	for id, c := range m.containers {
		// a restart also restarts the dependents declared with restart: true,
		// so it covers every running container; stop covers its targets
		if c.State != "exited" && c.State != "created" && (len(a.services) == 0 || a.verb == "restart" || slices.Contains(a.services, c.Service)) {
			ids[id] = true
		}
	}
	return ids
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

// forgetFailures drops the failures of the services an operation is about to
// retry (all of them when it targets the whole project).
func (m *Model) forgetFailures(services []string) {
	if len(services) == 0 {
		clear(m.failures)
		return
	}
	for _, s := range services {
		delete(m.failures, s)
	}
}

const (
	maxLayerImages = 16 // images whose layers are tracked at once
	maxLayers      = 64 // layers tracked per image
)

// noteProgress folds one progress event into the operation and, when it
// concerns a container or an image of a service, into that service's row.
func (m *Model) noteProgress(o *op, e client.OpEvent) {
	if e.Parent != "" { // a layer of an image pull: only its share of the pull counts
		m.noteLayer(o, e)
		return
	}
	if e.Text != "" {
		o.last = oneLine(strings.TrimSpace(e.Resource + " " + e.Text))
	}
	if label, ok := outcomeLabels[e.Text]; ok && e.Status == client.OpDone && strings.HasPrefix(e.Resource, "Container ") {
		if o.outcome == nil {
			o.outcome = map[string]string{}
		}
		if outcomeRank(label) >= outcomeRank(o.outcome[e.Resource]) {
			o.outcome[e.Resource] = label
		}
	}
	m.trackWorking(o, e)
	svcs := m.servicesOfResource(e.Resource)
	if e.Status == client.OpError {
		m.noteFailure(svcs, e)
		return
	}
	if e.Text == "" || e.Text == "Running" {
		return
	}
	for _, svc := range svcs {
		m.notes[svc] = oneLine(e.Text)
	}
}

// trackWorking remembers the resources an operation has not finished with.
func (m *Model) trackWorking(o *op, e client.OpEvent) {
	if o.working == nil {
		o.working = map[string]string{}
	}
	if e.Status == client.OpWorking {
		if _, tracked := o.working[e.Resource]; tracked || len(o.working) < maxLayers {
			o.working[e.Resource] = e.Text
		}
		return
	}
	delete(o.working, e.Resource)
}

func (m *Model) noteLayer(o *op, e client.OpEvent) {
	if o.layers == nil {
		o.layers = map[string]map[string]int{}
	}
	layers := o.layers[e.Parent]
	if layers == nil {
		if len(o.layers) >= maxLayerImages {
			return
		}
		layers = map[string]int{}
		o.layers[e.Parent] = layers
	}
	if _, known := layers[e.Resource]; !known && len(layers) >= maxLayers {
		return
	}
	layers[e.Resource] = e.Percent
	sum := 0
	for _, p := range layers {
		sum += p
	}
	for _, svc := range m.servicesOfResource(e.Parent) {
		m.notes[svc] = fmt.Sprintf("Pulling %d%%", sum/len(layers))
	}
}

// noteFailure records the message of an error event for the services it is
// about: an image that cannot be pulled, a container that cannot start.
func (m *Model) noteFailure(svcs []string, e client.OpEvent) {
	kind := "start"
	if strings.HasPrefix(e.Resource, "Image ") {
		kind = "pull"
	}
	msg := e.Detail
	if msg == "" {
		msg = e.Text
	}
	for _, svc := range svcs {
		m.failures[svc] = failure{kind: kind, msg: msg}
	}
}

// failUnfinished blames a failed operation for what it never finished: the
// bake build raises no error event of its own (gap G23). Only operations that
// bring services up can fail that way.
func (m *Model) failUnfinished(o *op, err error) {
	if errors.Is(err, context.Canceled) || (o.verb != "up" && o.verb != "start") {
		return
	}
	for res, text := range o.working {
		kind := "start"
		if strings.HasPrefix(res, "Image ") {
			kind = "pull"
			if strings.HasPrefix(text, "Build") {
				kind = "build"
			}
		}
		for _, svc := range m.servicesOfResource(res) {
			if _, known := m.failures[svc]; !known {
				m.failures[svc] = failure{kind: kind, msg: err.Error()}
			}
		}
	}
}

// servicesOfResource maps "Container shop-web-1" to ["web"] and "Image
// nginx:alpine" to the services that use that image (nil when the resource
// is not one of a known service).
func (m *Model) servicesOfResource(res string) []string {
	if ref, ok := strings.CutPrefix(res, "Image "); ok {
		var out []string
		for _, s := range m.project.Services {
			if s.Image == ref {
				out = append(out, s.Name)
			}
		}
		return out
	}
	name, ok := strings.CutPrefix(res, "Container ")
	if !ok {
		return nil
	}
	name = strings.TrimPrefix(name, m.project.Name+"-")
	name = numberSuffix.ReplaceAllString(name, "")
	for _, s := range m.project.Services {
		if s.Name == name {
			return []string{name}
		}
	}
	return nil
}

// outcomeLabels name what happened to a container, from the final text of its
// progress events (stable identifiers, pkg/api/event.go).
var outcomeLabels = map[string]string{
	"Running": "unchanged", "Started": "started", "Created": "created", "Recreated": "recreated",
	"Restarted": "restarted", "Stopped": "stopped", "Removed": "removed",
}

// outcomeOrder ranks the outcomes of one container: a container that was
// created was started too, and one that was recreated was created.
var outcomeOrder = []string{"", "unchanged", "started", "stopped", "restarted", "created", "removed", "recreated"}

func outcomeRank(label string) int { return slices.Index(outcomeOrder, label) }

// outcomeSummary counts containers by outcome: "1 recreated · 6 unchanged".
func (m *Model) outcomeSummary(o *op) string {
	counts := map[string]int{}
	for _, label := range o.outcome {
		counts[label]++
	}
	var parts []string
	for _, label := range slices.Backward(outcomeOrder) {
		if n := counts[label]; n > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", n, label))
		}
	}
	return strings.Join(parts, " "+m.dot()+" ")
}

func (m *Model) onOpDone(msg opDoneMsg) tea.Cmd {
	m.now = msg.at
	o := m.ops[msg.id]
	if o == nil {
		return nil
	}
	delete(m.ops, msg.id)
	switch o.verb {
	case "stop", "down", "restart":
		m.stopScope = stopScope{ids: o.running, until: msg.at.Add(stopGrace)}
	}
	m.markStopped()
	if msg.err != nil {
		m.failUnfinished(o, msg.err)
	}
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
			a.Status, a.Text = client.OpError, oneLine(fmt.Sprintf("%s failed after %s: %s", target, elapsed, reason(msg.err)))
		} else {
			a.Status, a.Text = client.OpDone, fmt.Sprintf("%s done in %s", target, elapsed)
			if sum := m.outcomeSummary(o); sum != "" {
				a.Text += " " + m.dot() + " " + sum
			}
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
