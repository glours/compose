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
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/docker/compose/v5/internal/tui/catalog"
	cc "github.com/docker/compose/v5/internal/tui/composeclient"
)

// paletteProject is the project a command typed in the command line is about: the one under the cursor of the list,
// or the one on screen.
func (m Model) paletteProject() string {
	if m.view() == viewProjects {
		if r, ok := m.selectedRow(); ok {
			return r.Stack.Name
		}
		return ""
	}
	if m.hasProject {
		return m.project.Name
	}
	return ""
}

// invocationAction turns a parsed command into the Action it runs, or says why it cannot be one here.
func (m Model) invocationAction(inv catalog.Invocation) (cc.Action, string) {
	c := inv.Command
	project := m.paletteProject()
	if project == "" {
		return cc.Action{}, "open a project first (enter): " + c.ID + " is about a project"
	}
	a := cc.Action{Verb: cc.Verb(c.ID), Project: project}
	if strings.Contains(c.Scope, "services") {
		svcs, why := m.invocationServices(c, inv.Args)
		if why != "" {
			return cc.Action{}, why
		}
		a.Services = svcs
	} else if len(inv.Args) > 0 {
		return cc.Action{}, c.ID + " takes no argument here (got " + inv.Args[0] + ")"
	}
	if c.ID == "run" {
		return m.runInvocationAction(inv, a)
	}
	for _, f := range inv.Flags {
		if why := applyFlag(&a, f); why != "" {
			return cc.Action{}, why
		}
	}
	has := func(name string) bool {
		return slices.ContainsFunc(inv.Flags, func(f catalog.FlagValue) bool { return f.Name == name })
	}
	if has("build") && has("no-build") {
		return cc.Action{}, "--build and --no-build exclude each other"
	}
	return a, ""
}

// invocationServices are the services a command is about: the ones typed, else the marks or the row under the cursor
// for commands that are about services only; commands that are about the project (up, down) default to all of it,
// like on the command line.
func (m Model) invocationServices(c catalog.Command, args []string) ([]string, string) {
	if len(args) > 0 {
		if m.view() == viewProjects {
			return nil, "open the project first (enter) to name its services"
		}
		for _, name := range args {
			r, ok := m.rowNamed(name)
			switch {
			case !ok:
				return nil, "no service " + name + " in " + m.project.Name
			case !r.isService() && c.ID != "run" && c.ID != "logs":
				return nil, notAService(r)
			}
		}
		return args, ""
	}
	if strings.Contains(c.Scope, "project") || m.view() == viewProjects {
		return nil, ""
	}
	targets, skipped := m.serviceTargets()
	if c.ID == "logs" || c.ID == "run" {
		targets = m.actionTargets() // jobs are logged and run too
	}
	if len(targets) == 0 {
		if r, ok := m.rowNamed(skipped); ok {
			return nil, notAService(r)
		}
		return nil, "name a service: " + c.ID + " <service>"
	}
	return targets, ""
}

// applyFlag sets what a flag changes in the action: the options the SDK path knows have their field, the rest ride along.
func applyFlag(a *cc.Action, f catalog.FlagValue) string {
	switch {
	case a.Verb == cc.VerbUp && f.Name == "build":
		a.Build = cc.BuildAlways
	case a.Verb == cc.VerbUp && f.Name == "no-build":
		a.Build = cc.BuildNever
	case a.Verb == cc.VerbUp && f.Name == "pull":
		switch f.Value {
		case "always":
			a.Pull = cc.PullAlways
		default:
			return "up --pull " + f.Value + " is not available yet (it overrides every service's pull_policy): only always"
		}
	case a.Verb == cc.VerbUp && f.Name == "force-recreate":
		a.ForceRecreate = true
	case a.Verb == cc.VerbDown && f.Name == "volumes":
		a.Volumes = true
	case a.Verb == cc.VerbDown && f.Name == "remove-orphans":
		a.RemoveOrphans = true
	default:
		a.Flags = append(a.Flags, cc.FlagValue{Name: f.Name, Value: f.Value, Switch: f.Switch})
	}
	return ""
}

// runnable are the commands the command line can run today: a command of the matrix is only accepted when it is
// covered AND wired here, so that what is previewed is what runs.
var runnable = map[string]bool{"up": true, "down": true, "start": true, "stop": true, "restart": true, "run": true, "logs": true, "ls": true, "ps": true}

// unavailable says why a command cannot run from the command line, or "".
func unavailable(c catalog.Command) string {
	switch {
	case c.Status == catalog.NotApplicable:
		return fmt.Sprintf("%s is not available in the TUI: %s (classic command: %s)", c.ID, c.Note, c.CLI)
	case c.Status == catalog.Planned || !runnable[c.ID]:
		return fmt.Sprintf("%s is not available yet (%s): classic command: %s", c.ID, firstNonEmpty(c.Iter, "later"), c.CLI)
	}
	return ""
}

// refusal is why a command typed in the command line cannot run now, or "": the same answer for the preview and for
// enter, so that what is shown as running is what runs. a is the action the command is, when it is one.
func (m Model) refusal(inv catalog.Invocation) (cc.Action, string) {
	c := inv.Command
	if why := unavailable(c); why != "" {
		return cc.Action{}, why
	}
	switch c.ID {
	case "ls":
		if len(inv.Args) > 0 || len(inv.Flags) > 0 {
			return cc.Action{}, "ls takes no argument here: it shows the list of projects"
		}
		return cc.Action{}, ""
	case "ps":
		switch {
		case len(inv.Args) > 0 || len(inv.Flags) > 0:
			return cc.Action{}, "ps takes no argument here: it shows the services of the project"
		case m.view() == viewProjects:
			return cc.Action{}, "open a project first (enter): ps shows its services"
		}
		return cc.Action{}, ""
	}
	a, why := m.invocationAction(inv)
	if why != "" {
		return cc.Action{}, why
	}
	if why := m.runtimeRefusal(a, inv); why != "" {
		return cc.Action{}, why
	}
	if cli := a.CLI(); !m.previewFits(cli) {
		return cc.Action{}, "the command is too long to be shown in full at this size: widen the terminal or shorten it"
	}
	return a, ""
}

// runtimeRefusal are the refusals that depend on the state of the TUI rather than on the command.
func (m Model) runtimeRefusal(a cc.Action, inv catalog.Invocation) string {
	if a.Verb != cc.VerbLogs {
		if why := m.gate(a, string(a.Verb)); why != "" {
			return why
		}
	}
	switch a.Verb {
	case cc.VerbLogs:
		return m.logsRefusal(a, inv)
	case cc.VerbUp:
		r, ok := m.projectModel(a.Project)
		switch {
		case !ok:
			return "open " + a.Project + " first (enter): up needs its compose file"
		case r.LoadErr != nil:
			return "up needs a valid compose file: " + invalidSummary(*r.LoadErr, m.opts.Home)
		case r.LabelOnly:
			return "up needs the compose file: this project is known from its containers only"
		}
	}
	return ""
}

// logsRefusal is why `logs` cannot show what was typed.
func (m Model) logsRefusal(a cc.Action, inv catalog.Invocation) string {
	if m.project.Name != a.Project || !m.hasProject {
		return "open " + a.Project + " first (enter): logs are of the project on screen"
	}
	job := len(m.lastRuns(a.Services)) > 0 // the runs of a job come from the engine, which takes the tail only
	for _, f := range inv.Flags {
		switch f.Name {
		case "since", "until", "index", "timestamps", "follow":
			if job {
				return "the logs of a job's last run take --tail only, not --" + f.Name
			}
		case "tail":
			if _, err := logTail(f.Value); err != nil {
				return err.Error()
			}
		}
		if f.Name == "index" && f.Value != "0" && len(a.Services) != 1 {
			return "--index requires one service to be selected"
		}
	}
	return ""
}

// logTail is the number of lines of --tail: -1 for all.
func logTail(v string) (int, error) {
	if v == "all" {
		return -1, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 1 || strconv.Itoa(n) != v {
		return 0, fmt.Errorf("--tail is a number of lines (1 or more) or all, not %s", v)
	}
	return n, nil
}

// runInvocation runs a command typed in the command line, through the same gates as the keys.
func (m Model) runInvocation(inv catalog.Invocation) (Model, tea.Cmd) {
	a, why := m.refusal(inv)
	if why != "" {
		return m.setFlash(flashWarn, why, ""), nil
	}
	switch inv.Command.ID {
	case "ls":
		return m.showProjects()
	case "ps":
		return m.showServices()
	}
	switch a.Verb {
	case cc.VerbLogs:
		return m.logsOf(a, inv)
	case cc.VerbDown:
		return m.confirmDown(a)
	}
	return m.mutate(a, string(a.Verb))
}

// projectModel is the loaded model of a project, when the TUI has it.
func (m Model) projectModel(name string) (cc.Project, bool) {
	if m.hasProject && m.project.Name == name {
		return m.project, true
	}
	for _, r := range m.projectRows() {
		if r.Stack.Name == name && r.Model != nil {
			return *r.Model, true
		}
	}
	return cc.Project{}, false
}

// showProjects goes back to the list of projects (`ls`).
func (m Model) showProjects() (Model, tea.Cmd) {
	var stop tea.Cmd
	if m.view() == viewLogs {
		m.logsGen++
		stop = stopCmd(m.subs, "logs", m.logsGen)
	}
	m.stack = []viewID{viewProjects}
	m, stopPrev := m.stopPreview()
	return m, tea.Batch(stacksCmd(m.client, m.subs), stop, stopPrev)
}

// showServices is the services of the project on screen (`ps`).
func (m Model) showServices() (Model, tea.Cmd) {
	if !m.hasProject {
		return m.setFlash(flashInfo, "open a project first (enter)", ""), nil
	}
	if m.view() == viewLogs {
		m.logsGen++
		m.stack = slices.Clone(m.stack[:len(m.stack)-1])
		return m, stopCmd(m.subs, "logs", m.logsGen)
	}
	return m, nil
}

// confirmDown opens the confirmation of `down` with the flags that were typed.
func (m Model) confirmDown(a cc.Action) (Model, tea.Cmd) {
	n := len(m.containers)
	if m.view() == viewProjects {
		n = 0
		if r, ok := m.selectedRow(); ok {
			for _, s := range stackCounts(r.Stack.Status) {
				n += s.N
			}
		}
	}
	m = m.openDown(a.Project, n)
	if m.dlg != nil && m.dlg.down != nil {
		d := *m.dlg
		down := *d.down
		down.Volumes, down.RemoveOrphans = a.Volumes, a.RemoveOrphans
		if down.Volumes { // deleting data: read it before it can be confirmed
			d.armedAt = m.opts.Clock().Add(m.opts.ArmDelay)
		}
		d.down = &down
		m.dlg = &d
		if down.Volumes {
			return m, tickCmd(m.opts.ArmDelay, armMsg{})
		}
	}
	return m, nil
}

// logsOf opens the logs of the command `logs`, with its flags: it follows only with -f, like the command.
func (m Model) logsOf(a cc.Action, inv catalog.Invocation) (Model, tea.Cmd) {
	req := cc.LogRequest{Services: a.Services, Tail: -1}
	for _, f := range inv.Flags {
		switch f.Name {
		case "follow":
			req.Follow = true
		case "tail":
			req.Tail, _ = logTail(f.Value) // checked by the refusal
		case "since":
			req.Since = f.Value
		case "until":
			req.Until = f.Value
		case "index":
			req.Index, _ = strconv.Atoi(f.Value)
		case "timestamps":
			req.Timestamps = true
		}
	}
	return m.openLogsFor(a.Services, req)
}

// runInvocationAction is the action of `run <job or service>`: exactly one name and no flag, and what it runs is what
// the TUI does for that row (a job runs, a one-shot service is recreated), so the CLI shown is that one.
func (m Model) runInvocationAction(inv catalog.Invocation, a cc.Action) (cc.Action, string) {
	if len(inv.Flags) > 0 {
		return cc.Action{}, "run takes no flag in the TUI yet"
	}
	if len(a.Services) != 1 {
		return cc.Action{}, "name the job to run: run <job>"
	}
	r, ok := m.rowNamed(a.Services[0])
	if !ok {
		return cc.Action{}, "no service " + a.Services[0]
	}
	ra, why := m.runAction(r)
	ra.Project = a.Project
	return ra, why
}
