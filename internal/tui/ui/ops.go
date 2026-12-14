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
	"time"

	tea "charm.land/bubbletea/v2"

	cc "github.com/docker/compose/v5/internal/tui/composeclient"
	"github.com/docker/compose/v5/internal/tui/ui/theme"
)

// maxOps bounds the operations kept: the running ones and the last finished ones.
const maxOps = 8

// resState is the latest word of the SDK about a resource of an operation.
type resState struct {
	ID      string
	Kind    cc.ResourceKind
	Name    string
	Text    string
	Status  cc.OpStatus
	Percent int
	Parent  string
	// Seen are the words the resource went through ("creating|created|starting|started"): the last one alone
	// cannot tell a created container from a recreated one.
	Seen string
}

// op is a mutation in flight or just finished: what the user asked and what the SDK reported.
type op struct {
	ID      int
	Action  cc.Action
	Started time.Time
	Done    bool
	Err     error
	Elapsed time.Duration
	res     map[string]resState
	order   []string
	// lastOutput is the last line a run printed.
	lastOutput string
}

// maxResources bounds what one operation remembers of the SDK's resources, layers of an image on one side and
// containers, images and networks on the other: a pull of many layers must not crowd out the containers.
const maxResources = 256

func (o op) label() string {
	return strings.TrimSpace(string(o.Action.Verb) + " " + strings.Join(o.Action.Services, " "))
}

// runningOps is the number of operations that have not finished.
func (m Model) runningOps() int {
	n := 0
	for _, o := range m.ops {
		if !o.Done {
			n++
		}
	}
	return n
}

func (m Model) opByID(id int) (op, bool) {
	if i := m.opIndex(id); i >= 0 {
		return m.ops[i], true
	}
	return op{}, false
}

func (m Model) opIndex(id int) int {
	return slices.IndexFunc(m.ops, func(o op) bool { return o.ID == id })
}

// startOp runs an action; the model keeps what the SDK reports about it.
func (m Model) startOp(a cc.Action) (Model, tea.Cmd) {
	m.opSeq++
	o := op{ID: m.opSeq, Action: a, Started: m.opts.Clock(), res: map[string]resState{}}
	ops := append(slices.Clone(m.ops), o)
	for len(ops) > maxOps {
		i := slices.IndexFunc(ops, func(o op) bool { return o.Done })
		if i < 0 {
			break
		}
		ops = slices.Delete(ops, i, i+1)
	}
	m.ops = ops
	m = m.setFlash(flashInfo, "↻ "+o.label()+"…", "$ "+a.CLI())
	return m, runCmd(m.client, m.subs, o.ID, a, m.opts.Clock)
}

// onOpProgress folds an event of the SDK into its operation.
func (m Model) onOpProgress(msg opProgressMsg) (Model, tea.Cmd) {
	if p := msg.ev.Prompt; p != nil { // Compose asks something and waits
		next, cmd := m.onPrompt(p)
		return next, tea.Batch(cmd, waitOpCmd(msg.id, msg.started, msg.ch, m.opts.Clock))
	}
	i := m.opIndex(msg.id)
	if i >= 0 && msg.ev.Resource == "output" { // what a run prints: only the last line is kept, never a history
		m.ops = slices.Clone(m.ops)
		m.ops[i].lastOutput = sanitize(msg.ev.Text)
		m = m.setFlash(flashInfo, fmt.Sprintf("↻ %s… %s", m.ops[i].label(), m.ops[i].lastOutput), m.flash.CLI)
		return m, waitOpCmd(msg.id, msg.started, msg.ch, m.opts.Clock)
	}
	if i >= 0 && msg.ev.Resource != "" {
		o := m.ops[i]
		res := make(map[string]resState, len(o.res)+1)
		for k, v := range o.res {
			res[k] = v
		}
		kind, name := cc.ClassifyResource(msg.ev.Resource)
		_, seen := res[msg.ev.Resource]
		if !seen && countResources(res, msg.ev.Parent != "") >= maxResources {
			return m, waitOpCmd(msg.id, msg.started, msg.ch, m.opts.Clock) // past the bound new resources are not tracked
		}
		if !seen {
			o.order = append(slices.Clone(o.order), msg.ev.Resource)
		}
		res[msg.ev.Resource] = resState{
			ID: msg.ev.Resource, Kind: kind, Name: name, Text: sanitize(msg.ev.Text), Status: msg.ev.Status, Percent: msg.ev.Percent, Parent: msg.ev.Parent,
			Seen: seenWords(res[msg.ev.Resource].Seen, msg.ev.Text),
		}
		o.res = res
		m.ops = slices.Clone(m.ops)
		m.ops[i] = o
		m = m.setFlash(flashInfo, fmt.Sprintf("↻ %s… %s", o.label(), strings.TrimSpace(msg.ev.Resource+" "+msg.ev.Text)), m.flash.CLI)
	}
	return m, waitOpCmd(msg.id, msg.started, msg.ch, m.opts.Clock)
}

// onOpDone ends an operation: the summary says what it did to the stack.
func (m Model) onOpDone(msg opDoneMsg) (Model, tea.Cmd) {
	label := "operation"
	summary := ""
	refresh := []tea.Cmd{stopCmd(m.subs, opKey(msg.id), 0), stacksCmd(m.client, m.subs)}
	if i := m.opIndex(msg.id); i >= 0 {
		if m.hasProject && m.project.Name == m.ops[i].Action.Project {
			refresh = append(refresh, containersCmd(m.client, m.subs, m.project.Name)) // the list of the open project only
		}
		m.ops = slices.Clone(m.ops)
		m.ops[i].Done, m.ops[i].Err, m.ops[i].Elapsed = true, msg.err, msg.elapsed
		label = m.ops[i].label()
		summary = m.converge(m.ops[i])
	}
	if o, ok := m.opByID(msg.id); ok && o.Action.Verb == cc.VerbUp && o.Action.Project == m.planFor {
		m.plan, m.planFor = nil, "" // done: nothing is left to apply
	}
	cmd := tea.Batch(refresh...)
	if msg.err != nil {
		why := opFailure(msg.err)
		m = m.withActivity(activityEntry{At: m.opts.Clock(), Kind: theme.Failed, Subject: "operation", Text: fmt.Sprintf("%s failed: %s", label, why)})
		return m.setFlash(flashError, fmt.Sprintf("✗ %s failed: %s", label, why), m.flash.CLI), cmd
	}
	text := fmt.Sprintf("%s done in %.1fs", label, msg.elapsed.Seconds())
	if summary != "" {
		text = summary + fmt.Sprintf(" · %.1fs", msg.elapsed.Seconds())
	}
	m = m.withActivity(activityEntry{At: m.opts.Clock(), Kind: theme.Healthy, Subject: "operation", Text: text})
	return m.setFlash(flashOK, "✔ "+text, m.flash.CLI), cmd
}

// opFailure is the error of an operation in a sentence: what to do when we know, else its first line.
func opFailure(err error) string {
	msg := sanitize(firstLine(err.Error()))
	if _, hint := classifyOpError(err.Error()); hint != "" {
		return sanitize(hint)
	}
	return msg
}

// failedOp is the last operation, when it failed: its banner stays until something else is started.
func (m Model) failedOp() (op, bool) {
	if len(m.ops) == 0 {
		return op{}, false
	}
	o := m.ops[len(m.ops)-1]
	return o, o.Done && o.Err != nil
}

// converge says what an up did, per outcome: "6 unchanged · 1 recreated (mail) · 1 created (cache)".
func (m Model) converge(o op) string {
	if o.Action.Verb != cc.VerbUp {
		return ""
	}
	groups := map[string][]string{}
	for _, id := range o.order {
		r := o.res[id]
		if r.Kind != cc.ResourceContainer {
			continue
		}
		svc := m.serviceOf(r.Name, o.Action.Project)
		seen := func(w string) bool { return strings.Contains(r.Seen, "|"+w) }
		switch {
		case seen("recreated"):
			groups["recreated"] = append(groups["recreated"], svc)
		case seen("created"):
			groups["created"] = append(groups["created"], svc)
		case seen("started"):
			groups["started"] = append(groups["started"], svc)
		case seen("running"):
			groups["unchanged"] = append(groups["unchanged"], svc)
		}
	}
	var parts []string
	for _, k := range []string{"unchanged", "recreated", "created", "started"} {
		names := groups[k]
		switch {
		case len(names) == 0:
		case k == "unchanged":
			parts = append(parts, fmt.Sprintf("%d unchanged", len(names)))
		default:
			parts = append(parts, fmt.Sprintf("%d %s (%s)", len(names), k, strings.Join(dedup(names), ", ")))
		}
	}
	if len(parts) == 0 {
		return ""
	}
	return "up " + o.Action.Project + ": " + strings.Join(parts, " · ")
}

func dedup(ss []string) []string {
	slices.Sort(ss)
	return slices.Compact(ss)
}

// serviceOf is the service of a container name: from the listing, else by the "<project>-<service>-<n>" pattern.
func (m Model) serviceOf(container, project string) string {
	for _, c := range m.containers {
		if c.Name == container && c.Service != "" {
			return c.Service
		}
	}
	rest := strings.TrimPrefix(container, project+"-")
	if i := strings.LastIndex(rest, "-"); i > 0 {
		return rest[:i]
	}
	return rest
}

// opBadge is what an operation says about a service, to show in place of its state: while it runs,
// and, for what failed, until the next operation.
func (m Model) opBadge(service string) (theme.Kind, string, bool) {
	for i := len(m.ops) - 1; i >= 0; i-- {
		o := m.ops[i]
		if o.Action.Project != m.project.Name || (o.Done && (o.Err == nil || i != len(m.ops)-1)) {
			continue
		}
		for _, id := range slices.Backward(o.order) {
			r := o.res[id]
			if !m.resourceIsOf(r, service, o.Action.Project) || (o.Done && r.Status != cc.OpError) {
				continue
			}
			text := r.Text
			if r.Kind == cc.ResourceImage {
				text = m.imageText(o, r)
			}
			if r.Status == cc.OpError {
				text = "failed"
			}
			return opKind(r), text, true
		}
		if !o.Done && (len(o.Action.Services) == 0 || slices.Contains(o.Action.Services, service)) {
			return theme.Starting, "…", true // asked for, nothing reported yet
		}
	}
	return 0, "", false
}

// resourceIsOf is whether a resource of an operation concerns the service: its container, or its image.
func (m Model) resourceIsOf(r resState, service, project string) bool {
	switch r.Kind {
	case cc.ResourceContainer:
		return m.serviceOf(r.Name, project) == service
	case cc.ResourceImage:
		for _, s := range append(slices.Clone(m.project.Services), m.project.Inactive...) {
			if s.Name == service && s.Image == r.Name {
				return true
			}
		}
	}
	return false
}

// imageText is the word of an image being pulled or built, with the share of its layers done.
func (m Model) imageText(o op, r resState) string {
	if r.Status != cc.OpWorking {
		return r.Text
	}
	done, total := 0, 0
	for _, id := range o.order {
		if c := o.res[id]; c.Parent == r.ID {
			total++
			if c.Status == cc.OpDone || c.Percent >= 100 {
				done++
			}
		}
	}
	if total == 0 {
		return r.Text
	}
	return fmt.Sprintf("%s %d%%", r.Text, 100*done/total)
}

// opKind is the status a resource word stands for.
func opKind(r resState) theme.Kind {
	switch r.Status {
	case cc.OpError:
		return theme.Failed
	case cc.OpWarning:
		return theme.Restarting
	case cc.OpWorking:
		return theme.Starting
	case cc.OpDone:
	}
	switch strings.ToLower(r.Text) {
	case "stopped", "exited":
		return theme.Stopped
	case "removed":
		return theme.NotCreated
	}
	return theme.Running
}

// seenWords adds the word of an event to what a resource has gone through, when it is one that tells what an `up`
// did (the text of a pull carries byte counts and must not pile up).
func seenWords(seen, text string) string {
	w := strings.ToLower(strings.TrimSpace(text))
	switch w {
	case "recreate", "recreated", "creating", "created", "starting", "started", "running":
		if !strings.Contains(seen, "|"+w) {
			return seen + "|" + w
		}
	}
	return seen
}

// countResources is the number of resources of the same sort: layers (which have a parent) or the others.
func countResources(res map[string]resState, layers bool) int {
	n := 0
	for _, r := range res {
		if (r.Parent != "") == layers {
			n++
		}
	}
	return n
}
