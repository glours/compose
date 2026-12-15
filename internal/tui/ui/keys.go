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
	"slices"

	tea "charm.land/bubbletea/v2"

	cc "github.com/docker/compose/v5/internal/tui/composeclient"
)

type actionID int

const (
	actDown actionID = iota + 1
	actUp
	actTop
	actBottom
	actPgDown
	actPgUp
	actOpen
	actBack
	actRestart
	actLogs
	actFollow
	actHelp
	actQuit
	actBrowse
	actParent
	actHome
	actHidden
	actRoot
	actOpenDir
	actUpService
	actUpProject
	actStartOp
	actStopOp
	actDownProject
	actReload
	actMark
	actMarkDigit
	actMarkAll
	actUpOptions
	actRunJob
	actPalette
	actMouse
)

// group orders the footer and the help: what you do, how you move, the rest.
type group int

const (
	groupAct group = iota
	groupNav
	groupGlobal
)

// binding is one entry of the keymap. Dispatch, footer and help are all
// generated from this table, so they cannot drift from the behaviour.
type binding struct {
	ID actionID
	// Keys are tea.KeyPressMsg.String() values; the first one is shown first.
	Keys []string
	// Cap is the keycap in the footer and Label its text; an empty Cap keeps the binding out of the footer.
	Cap, Label string
	// Help is the sentence of the help overlay.
	Help string
	// HelpKeys is how the help names the keys when listing all of them would be noise ("1-9").
	HelpKeys string
	// Views the binding applies to; nil means every view.
	Views []viewID
	Group group
	// Prio is 1 for keys always shown in the footer, 2 when there is room, 3 for the help only.
	Prio     int
	Mutating bool
}

var (
	listViews = []viewID{viewProjects, viewServices, viewBrowse}
	allViews  = []viewID{viewProjects, viewServices, viewLogs, viewBrowse}
)

var bindings = []binding{
	{
		ID: actOpen, Keys: []string{"enter", "l", "right"}, Cap: "enter", Label: "open",
		Help: "Open the project, directory or Compose file", Views: []viewID{viewProjects, viewBrowse}, Group: groupAct, Prio: 1,
	},
	{ID: actBrowse, Keys: []string{"o"}, Cap: "o", Label: "browse", Help: "Browse the file system for a Compose file or project", Views: []viewID{viewProjects, viewServices}, Group: groupAct, Prio: 1},
	{
		ID: actParent, Keys: []string{"backspace", "ctrl+h", "h", "left"}, Cap: "backspace", Label: "up",
		Help: "Go to the parent directory (up to the root of the disk)", Views: []viewID{viewBrowse}, Group: groupAct, Prio: 1,
	},
	{ID: actHome, Keys: []string{"~"}, Cap: "~", Label: "home", Help: "Go to your home directory", Views: []viewID{viewBrowse}, Group: groupAct, Prio: 2},
	{
		ID: actOpenDir, Keys: []string{"o"}, Cap: "o", Label: "open dir", Views: []viewID{viewBrowse}, Group: groupAct, Prio: 1,
		Help: "Open the Compose project of this directory (the files Compose would pick there)",
	},
	{ID: actRoot, Keys: []string{"/"}, Cap: "/", Label: "root", Help: "Go to the root of the file system (the drive root on Windows)", Views: []viewID{viewBrowse}, Group: groupAct, Prio: 2},
	{ID: actHidden, Keys: []string{"."}, Cap: ".", Label: "hidden", Help: "Show or hide hidden entries", Views: []viewID{viewBrowse}, Group: groupAct, Prio: 2},
	{ID: actRestart, Keys: []string{"r"}, Cap: "r", Label: "restart", Help: "Restart the service", Views: []viewID{viewServices}, Group: groupAct, Prio: 1, Mutating: true},
	{ID: actUpService, Keys: []string{"u"}, Cap: "u", Label: "up", Help: "Create and start the service (up -d <service>)", Views: []viewID{viewServices}, Group: groupAct, Prio: 1, Mutating: true},
	{
		ID: actUpProject, Keys: []string{"U"}, Cap: "U", Label: "up all", Help: "Create and start the whole project (up -d)",
		Views: []viewID{viewProjects, viewServices}, Group: groupAct, Prio: 2, Mutating: true,
	},
	{ID: actStartOp, Keys: []string{"S"}, Cap: "S", Label: "start", Help: "Start the stopped containers (start)", Views: []viewID{viewProjects, viewServices}, Group: groupAct, Prio: 2, Mutating: true},
	{ID: actStopOp, Keys: []string{"s"}, Cap: "s", Label: "stop", Help: "Stop the containers, keeping them (stop)", Views: []viewID{viewProjects, viewServices}, Group: groupAct, Prio: 1, Mutating: true},
	{
		ID: actDownProject, Keys: []string{"ctrl+d"}, Cap: "ctrl+d", Label: "down", Help: "Bring the project down, after a confirmation (down)",
		Views: []viewID{viewProjects, viewServices}, Group: groupAct, Prio: 2, Mutating: true,
	},
	{
		ID: actReload, Keys: []string{"ctrl+r"}, Cap: "ctrl+r", Label: "reload", Help: "Load the compose files of the project again",
		Views: []viewID{viewProjects, viewServices}, Group: groupAct, Prio: 2,
	},
	{
		ID: actMark, Keys: []string{"space", " "}, HelpKeys: "space", Cap: "space", Label: "mark", Help: "Mark the service: actions apply to the marked (esc clears)",
		Views: []viewID{viewServices}, Group: groupAct, Prio: 1,
	},
	{
		ID: actMarkDigit, Keys: []string{"1", "2", "3", "4", "5", "6", "7", "8", "9"}, HelpKeys: "1-9", Help: "Mark the Nth row of the screen (1-9)",
		Views: []viewID{viewServices}, Group: groupAct, Prio: 3,
	},
	{ID: actMarkAll, Keys: []string{"*"}, Help: "Mark every service, or none", Views: []viewID{viewServices}, Group: groupAct, Prio: 3},
	{
		ID: actUpOptions, Keys: []string{"b"}, Cap: "b", Label: "build", Help: "Up with options: build, pull always, no build",
		Views: []viewID{viewServices}, Group: groupAct, Prio: 2, Mutating: true,
	},
	{
		ID: actRunJob, Keys: []string{"t"}, Cap: "t", Label: "run", Help: "Run the job now, or run a one-shot service again",
		Views: []viewID{viewServices}, Group: groupAct, Prio: 2, Mutating: true,
	},
	{
		ID: actPalette, Keys: []string{":", "ctrl+p"}, Cap: ":", Label: "command", HelpKeys: ":", Help: "Command line (ctrl+p too): any command, CLI shown",
		Views: []viewID{viewProjects, viewServices, viewLogs}, Group: groupAct, Prio: 1,
	},
	{ID: actLogs, Keys: []string{"l"}, Cap: "l", Label: "logs", Help: "Follow the logs of the service", Views: []viewID{viewServices}, Group: groupAct, Prio: 1},
	{ID: actFollow, Keys: []string{"s"}, Cap: "s", Label: "follow", Help: "Pause or resume following", Views: []viewID{viewLogs}, Group: groupAct, Prio: 1},
	{ID: actBottom, Keys: []string{"G", "end"}, Cap: "G", Label: "end", Help: "Jump to the last row (logs: and follow)", Views: allViews, Group: groupNav, Prio: 2},
	{ID: actDown, Keys: []string{"j", "down"}, Cap: "j/k", Label: "move", Help: "Move down (logs: towards newer lines)", Views: allViews, Group: groupNav, Prio: 1},
	{ID: actUp, Keys: []string{"k", "up"}, Help: "Move up (logs: towards older lines)", Views: allViews, Group: groupNav, Prio: 3},
	{ID: actTop, Keys: []string{"g", "home"}, Help: "Jump to the first row", Views: listViews, Group: groupNav, Prio: 3},
	{ID: actPgDown, Keys: []string{"pgdown"}, Help: "Page down (PgUp: page up)", Views: allViews, Group: groupNav, Prio: 3},
	{ID: actPgUp, Keys: []string{"pgup"}, Help: "", Views: allViews, Group: groupNav, Prio: 3},
	{ID: actBack, Keys: []string{"esc"}, Cap: "esc", Label: "back", Help: "Go back", Views: []viewID{viewServices, viewLogs, viewBrowse}, Group: groupGlobal, Prio: 1},
	{ID: actHelp, Keys: []string{"?"}, Cap: "?", Label: "help", Help: "Show or hide this help", Group: groupGlobal, Prio: 1},
	{ID: actMouse, Keys: []string{"M"}, Help: "Mouse on or off (off: the terminal selects text)", Group: groupGlobal, Prio: 3},
	{ID: actQuit, Keys: []string{"q"}, Cap: "q", Label: "quit", Help: "Quit (ctrl+c quits at once)", Group: groupGlobal, Prio: 1},
}

func (b binding) appliesTo(v viewID) bool { return b.Views == nil || slices.Contains(b.Views, v) }

// lookup resolves a key: the bindings of the view win over the global ones.
func lookup(v viewID, key string) (binding, bool) {
	for _, global := range []bool{false, true} {
		for _, b := range bindings {
			if (b.Views == nil) == global && b.appliesTo(v) && slices.Contains(b.Keys, key) {
				return b, true
			}
		}
	}
	return binding{}, false
}

// viewBindings are the bindings that apply to a view, in the order of the footer.
func viewBindings(v viewID, readOnly bool) []binding {
	var out []binding
	for _, b := range bindings {
		if b.appliesTo(v) && (!b.Mutating || !readOnly) {
			out = append(out, b)
		}
	}
	slices.SortStableFunc(out, func(a, b binding) int {
		if a.Group != b.Group {
			return int(a.Group) - int(b.Group)
		}
		return a.Prio - b.Prio
	})
	return out
}

func (m Model) handleKey(k tea.KeyPressMsg) (Model, tea.Cmd) {
	key := k.String()
	armed := m.quitArmed
	m.quitArmed = false
	switch {
	case key == "ctrl+c", key == "q" && (m.runningOps() == 0 || armed) && m.dlg == nil && m.pal == nil:
		m.quitting = true
		return m, tea.Sequence(stopAllCmd(m.subs), tea.Quit)
	case m.pal != nil && m.dlg == nil && m.w >= minWidth && m.h >= minHeight:
		return m.paletteKey(k) // the command line has the keyboard
	case m.dlg != nil:
		if m.w < minWidth || m.h < minHeight {
			return m, nil
		}
		return m.dialogKey(key) // the dialog has the keyboard
	case key == "q" && m.pal == nil:
		// quitting cancels the running operation, which can leave a service half restarted.
		m.quitArmed = true
		return m.setFlash(flashWarn, "an operation is still running: press q again to abort it, or wait", ""), nil
	case m.w < minWidth || m.h < minHeight:
		return m, nil // the screen shows only the "too small" notice: do not act on what cannot be seen
	}
	if m.help {
		return m.helpKey(key), nil
	}
	b, ok := lookup(m.view(), key)
	if !ok {
		return m, nil
	}
	if b.Mutating && m.opts.ReadOnly {
		return m.setFlash(flashWarn, "read-only mode: "+b.Label+" is disabled", ""), nil
	}
	m.key = k
	next, cmd, _ := m.dispatch(b.ID)
	return next, cmd
}

// dispatch performs an action in the current view; handled is false when the view has no use for it.
func (m Model) dispatch(id actionID) (_ Model, _ tea.Cmd, handled bool) {
	if id == actPalette {
		return m.openPalette(), nil, true
	}
	if id == actMouse {
		m.mouseOff = !m.mouseOff
		return m, nil, true
	}
	if id == actHelp {
		m.help, m.helpOff = true, 0
		return m, nil, true
	}
	switch m.view() {
	case viewProjects:
		return m.projectsAction(id)
	case viewServices:
		return m.servicesAction(id)
	case viewLogs:
		return m.logsAction(id)
	case viewBrowse:
		return m.browseAction(id)
	}
	return m, nil, false
}

func (m Model) tableHeight() int { return m.layout().tableRows(m.view()) }

// selectedService is the service under the cursor.
func (m Model) selectedService() (serviceRow, bool) {
	rows := m.serviceRows()
	if m.svcCur.Row < 0 || m.svcCur.Row >= len(rows) {
		return serviceRow{}, false
	}
	return rows[m.svcCur.Row], true
}

// moveCursor applies a navigation action to a cursor over n rows.
func moveCursor(c cursor, id actionID, n, h int) (cursor, bool) {
	switch id {
	case actDown:
		return c.moved(1, n, h), true
	case actUp:
		return c.moved(-1, n, h), true
	case actTop:
		return c.moved(-n, n, h), true
	case actBottom:
		return c.moved(n, n, h), true
	case actPgDown:
		return c.moved(h, n, h), true
	case actPgUp:
		return c.moved(-h, n, h), true
	}
	return c, false
}

func (m Model) servicesAction(id actionID) (Model, tea.Cmd, bool) {
	var moved bool
	if m.svcCur, moved = moveCursor(m.svcCur, id, len(m.serviceRows()), m.tableHeight()); moved {
		return m, nil, true
	}
	switch id {
	case actBack:
		if len(m.marks) > 0 { // the first esc forgets the marks
			m.marks = nil
			return m, nil, true
		}
		m.stack = slices.Clone(m.stack[:len(m.stack)-1])
		m, stop := m.stopPreview()
		return m, tea.Batch(stacksCmd(m.client, m.subs), stop), true // the list shows the state the project is in now
	case actBrowse:
		next, cmd := m.openBrowser()
		return next, cmd, true
	case actRestart:
		next, cmd := m.restart()
		return next, cmd, true
	case actLogs:
		next, cmd := m.openLogs()
		return next, cmd, true
	case actUpService, actUpProject, actStartOp, actStopOp:
		next, cmd := m.serviceAction(opVerb(id), id == actUpProject)
		return next, cmd, true
	case actDownProject:
		return m.openDown(m.project.Name, len(m.containers)), nil, true
	case actReload:
		next, cmd := m.reload()
		return next, cmd, true
	case actMark:
		if r, ok := m.selectedService(); ok {
			m = m.toggleMark(r.Name)
		}
		return m, nil, true
	case actMarkDigit:
		if d := m.key.Text; len(d) == 1 && d[0] >= '1' && d[0] <= '9' {
			m = m.markDigit(int(d[0] - '0'))
		}
		return m, nil, true
	case actMarkAll:
		return m.markAll(), nil, true
	case actUpOptions:
		return m.openUpOptions(), nil, true
	case actRunJob:
		next, cmd := m.runJob()
		return next, cmd, true
	}
	return m, nil, false
}

// mutate is the gate of every mutation: read-only mode, an unreachable engine, a missing target.
func (m Model) mutate(a cc.Action, label string) (Model, tea.Cmd) {
	if a.Project == "" && !m.opts.ReadOnly && !m.stale {
		return m, nil
	}
	if why := m.gate(a, label); why != "" {
		return m.setFlash(flashWarn, why, ""), nil
	}
	return m.startOp(a)
}

// gate is why a mutation cannot start now (read-only, engine unreachable, another operation on the project), or "".
func (m Model) gate(a cc.Action, label string) string {
	switch {
	case m.opts.ReadOnly:
		return "read-only mode: " + label + " is disabled"
	case m.stale:
		return "engine unreachable: " + label + " is disabled"
	}
	return m.busy(a)
}

// serviceAction is a verb on the selected service (or on the whole project when whole is set).
func (m Model) serviceAction(v cc.Verb, whole bool) (Model, tea.Cmd) {
	a := cc.Action{Verb: v, Project: m.project.Name}
	if !whole {
		targets, skipped := m.serviceTargets()
		if len(targets) == 0 {
			if r, ok := m.rowNamed(skipped); ok {
				return m.setFlash(flashInfo, notAService(r), ""), nil
			}
			return m, nil
		}
		a.Services = targets
	}
	if v == cc.VerbUp && m.project.LoadErr != nil {
		return m.setFlash(flashWarn, "up needs a valid compose file: "+invalidSummary(*m.project.LoadErr, m.opts.Home), ""), nil
	}
	if v == cc.VerbUp && m.project.LabelOnly {
		return m.setFlash(flashWarn, "up needs the compose file: this project is known from its containers only", ""), nil
	}
	return m.mutate(a, string(v))
}

// busy is the reason an action cannot start now: creating, removing or running at the same time as another
// operation on the project would race on the same containers; stopping or starting beside each other is fine.
func (m Model) busy(a cc.Action) string {
	heavy := func(v cc.Verb) bool { return v == cc.VerbUp || v == cc.VerbDown || v == cc.VerbRun }
	for _, o := range m.ops {
		if !o.Done && o.Action.Project == a.Project && (heavy(a.Verb) || heavy(o.Action.Verb)) {
			return "an operation is already running on " + a.Project + " (" + o.label() + "): wait for it (q twice aborts it)"
		}
	}
	return ""
}

// projectAction is a verb on the project under the cursor of the list.
func (m Model) projectAction(v cc.Verb) (Model, tea.Cmd) {
	r, ok := m.selectedRow()
	if !ok {
		return m, nil
	}
	if v == cc.VerbUp && r.Model != nil && r.Model.LoadErr != nil {
		return m.setFlash(flashWarn, "up needs a valid compose file: "+invalidSummary(*r.Model.LoadErr, m.opts.Home), ""), nil
	}
	if v == cc.VerbUp && r.Model == nil {
		return m.setFlash(flashWarn, "open "+r.Stack.Name+" first (enter): up needs its compose file", ""), nil
	}
	return m.mutate(cc.Action{Verb: v, Project: r.Stack.Name}, string(v))
}

func (m Model) restart() (Model, tea.Cmd) { return m.serviceAction(cc.VerbRestart, false) }

func (m Model) openLogs() (Model, tea.Cmd) {
	targets := m.actionTargets()
	if len(targets) == 0 {
		return m, nil
	}
	return m.openLogsFor(targets, cc.LogRequest{Services: targets, Tail: 200, Follow: true})
}

// openLogsFor opens the logs view on a request; the runs of a job are not part of the services' logs (gap G27).
func (m Model) openLogsFor(targets []string, req cc.LogRequest) (Model, tea.Cmd) {
	m = m.newLogs(targets)
	if m.view() == viewLogs {
		m.stack = slices.Clone(m.stack[:len(m.stack)-1])
	}
	m.stack = append(slices.Clone(m.stack), viewLogs)
	if runs := m.lastRuns(targets); len(runs) > 0 {
		req = cc.LogRequest{Containers: runs, Tail: req.Tail, Follow: false}
	}
	return m, startLogsCmd(m.client, m.subs, m.logsGen, m.project.Name, req, m.opts.LogInterval, 2000)
}

func (m Model) logsAction(id actionID) (Model, tea.Cmd, bool) {
	h := m.logsHeight()
	switch id {
	case actBack:
		m.stack = slices.Clone(m.stack[:len(m.stack)-1])
		m.logsGen++ // anything still in flight is stale
		return m, stopCmd(m.subs, "logs", m.logsGen), true
	case actFollow:
		m.logs.follow = !m.logs.follow
		if m.logs.follow {
			m.logs.fromEnd = 0
		}
	case actBottom:
		m.logs.follow, m.logs.fromEnd = true, 0
	case actUp:
		m = m.scrollLogs(1)
	case actDown:
		m = m.scrollLogs(-1)
	case actPgUp:
		m = m.scrollLogs(h)
	case actPgDown:
		m = m.scrollLogs(-h)
	default:
		return m, nil, false
	}
	return m, nil, true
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

func (m Model) projectsAction(id actionID) (Model, tea.Cmd, bool) {
	rows := m.projectRows()
	var moved bool
	if m.projCur, moved = moveCursor(m.projCur, id, len(rows), m.tableHeight()); moved {
		return m, nil, true
	}
	if id == actBrowse {
		next, cmd := m.openBrowser()
		return next, cmd, true
	}
	if id == actReload {
		next, cmd := m.reload()
		return next, cmd, true
	}
	if id == actDownProject {
		r, ok := m.selectedRow()
		n := 0
		for _, s := range stackCounts(r.Stack.Status) {
			n += s.N
		}
		if !ok {
			return m, nil, true
		}
		return m.openDown(r.Stack.Name, n), nil, true
	}
	if id == actUpProject || id == actStartOp || id == actStopOp {
		next, cmd := m.projectAction(opVerb(id))
		return next, cmd, true
	}
	if id != actOpen {
		return m, nil, false
	}
	if m.projCur.Row >= len(rows) {
		return m, nil, true
	}
	r := rows[m.projCur.Row]
	if r.Model != nil {
		next, cmd := m.openProject(*r.Model)
		return next, cmd, true
	}
	return m, openCmd(m.client, m.subs, r.Stack), true
}

func opVerb(id actionID) cc.Verb {
	switch id {
	case actStartOp:
		return cc.VerbStart
	case actStopOp:
		return cc.VerbStop
	}
	return cc.VerbUp
}

// dialogBindings are the keys shown while a dialog is open; dialogKey handles them, so these only feed the footer.
func dialogBindings(d *dialog) []binding {
	out := []binding{{Cap: "y", Label: map[bool]string{true: "run", false: "confirm"}[d.up != nil], Group: groupAct, Prio: 1}}
	if d.down != nil {
		out = append(out, binding{Cap: "v", Label: "volumes", Group: groupAct, Prio: 1}, binding{Cap: "o", Label: "orphans", Group: groupAct, Prio: 1})
	}
	if d.up != nil {
		out = append(out, binding{Cap: "b", Label: "build", Group: groupAct, Prio: 1}, binding{Cap: "p", Label: "pull", Group: groupAct, Prio: 1}, binding{Cap: "a", Label: "all", Group: groupAct, Prio: 1})
	}
	return append(out, binding{Cap: "esc", Label: "cancel", Group: groupGlobal, Prio: 1})
}

// lastRuns are the last runs of the targets that are jobs; empty unless all of them are.
func (m Model) lastRuns(targets []string) []cc.Container {
	var out []cc.Container
	for _, name := range targets {
		var row serviceRow
		for _, r := range m.serviceRows() {
			if r.Name == name {
				row = r
			}
		}
		if !row.Job || len(row.Runs) == 0 {
			return nil
		}
		out = append(out, row.Runs[0])
	}
	return out
}

// runJob runs the job under the cursor, or a one-shot service again.
func (m Model) runJob() (Model, tea.Cmd) {
	r, ok := m.selectedService()
	if !ok {
		return m, nil
	}
	return m.runRow(r)
}

// runAction is what running a row means: a job runs, a one-shot service is recreated; why says when it cannot.
func (m Model) runAction(r serviceRow) (cc.Action, string) {
	a := cc.Action{Project: m.project.Name, Services: []string{r.Name}}
	switch {
	case r.Job && r.JobSpec.ManualDisabled:
		return a, r.Name + " is declared with manual: false: it runs on its schedule only"
	case r.Job:
		a.Verb = cc.VerbRun
	case r.Spec.OneShot:
		a.Verb, a.ForceRecreate = cc.VerbUp, true // a one-shot that ended runs again by being recreated
	default:
		return a, r.Name + " keeps running: t runs jobs and one-shot services (r restarts a service)"
	}
	if m.project.LoadErr != nil || m.project.LabelOnly {
		return a, "running needs the compose file"
	}
	return a, ""
}

// runRow runs a job, or a one-shot service again.
func (m Model) runRow(r serviceRow) (Model, tea.Cmd) {
	a, why := m.runAction(r)
	if why != "" {
		level := flashWarn
		if !r.Job && !r.Spec.OneShot {
			level = flashInfo
		}
		return m.setFlash(level, why, ""), nil
	}
	return m.mutate(a, "run")
}
