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
	"io"
	"sort"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/docker/compose/v5/internal/tui/client"
	"github.com/docker/compose/v5/internal/tui/logbuf"
	"github.com/docker/compose/v5/internal/tui/theme"
)

// Options configure the TUI.
type Options struct {
	In  io.Reader
	Out io.Writer
	// NoColor drops every colour; bold, reverse, faint and the glyphs remain.
	NoColor bool
	// ASCII selects ASCII glyphs and borders (non-UTF-8 locales).
	ASCII bool
	// Hub gives access to the engine's projects and to the file system. With
	// it, the user can switch project (P) and open a Compose file.
	Hub client.Hub
	// ReadOnly hides and disables every action that changes the project.
	ReadOnly bool
	// Notice is shown on the projects screen, e.g. why no project was opened.
	Notice string
}

type screen int

const (
	screenDashboard screen = iota
	screenProjects
	screenBrowser
)

type phase int

const (
	phaseLoading phase = iota
	phaseEngineDown
	phaseDashboard
)

type tab int

const (
	tabLogs tab = iota
	tabHealth
)

type pane int

const (
	paneServices pane = iota
	paneLogs
)

// Tunables, with the reasoning in docs/tui/ARCHITECTURE.md.
const (
	logsInterval   = 50 * time.Millisecond
	eventsInterval = 100 * time.Millisecond
	opsInterval    = 100 * time.Millisecond
	psDebounce     = 300 * time.Millisecond
	pumpCap        = 4096
	maxActivity    = 200
	maxBackoff     = 10 * time.Second
)

type row struct {
	Name    string
	Index   int
	Spec    client.ServiceSpec
	State   client.State
	Detail  string
	Running int
	Total   int
	Ports   string
	Busy    bool
}

type activity struct {
	At     time.Time
	Ended  time.Time // when the operation finished (zero while it runs)
	OpID   int       // 0 for notable events
	Verb   string
	Status client.OpStatus
	Text   string
	Cmd    string
}

type op struct {
	id       int
	verb     string
	services []string
	started  time.Time
	last     string
	busy     bool
}

// Model is the Bubble Tea model of the Deck. Update is the only place that
// changes it, and it performs no I/O: side effects are tea.Cmds.
type Model struct {
	c       client.Client // nil until a project is open
	root    *supervisor
	sess    int         // the open project's session; async answers carrying another one are dropped
	openSeq int         // the latest project open request
	sup     *supervisor // the supervisor of the open project's session
	opts    Options
	th      theme.Styles
	keys    keymap

	screen   screen
	showHelp bool
	hub      client.Hub
	proj     projectsState
	now      time.Time
	w, h     int
	phase    phase
	loaded   bool
	dark     bool
	project  client.Project

	engineErr error
	pingTries int
	stale     bool

	containers map[string]client.Container
	rows       []row
	cursor     int
	marked     map[string]bool
	focus      pane
	tab        tab
	details    map[string]client.Detail // engine inspect results by container ID
	detailErr  map[string]string
	inflight   map[string]bool

	logs   *logbuf.Buffer
	follow bool
	scroll int

	evGen, logGen int
	backoff       map[streamKind]time.Duration
	lastLog       time.Time
	lastEvent     time.Time
	psPending     bool
	pingBusy      bool
	engineLost    bool
	tickN         int
	evPump        *pump[client.Event]
	logPump       *pump[client.LogLine]
	pingTimer     bool

	ops        map[int]*op
	dialog     *confirmDialog
	watching   bool
	watchGen   int
	watchPump  *pump[client.WatchEvent]
	watchNotes map[string]string
	dialogSeq  int
	opSeq      int
	busy       map[string]int
	notes      map[string]string // per-service progress text of the running operations
	activity   []activity
}

// New returns the initial model.
func New(c client.Client, sup *supervisor, o Options) *Model {
	m := &Model{
		c:          c,
		root:       sup,
		sup:        sup.child(), // every session, the first included, is stopped as a unit
		hub:        o.Hub,
		opts:       o,
		keys:       newKeymap(o.ASCII),
		dark:       true,
		containers: map[string]client.Container{},
		marked:     map[string]bool{},
		details:    map[string]client.Detail{},
		detailErr:  map[string]string{},
		inflight:   map[string]bool{},
		logs:       logbuf.New(logbuf.DefaultPerService),
		follow:     true,
		backoff:    map[streamKind]time.Duration{},
		ops:        map[int]*op{},
		busy:       map[string]int{},
		notes:      map[string]string{},
		watchNotes: map[string]string{},
		w:          80,
		h:          24,
	}
	m.th = theme.New(theme.Options{Dark: m.dark, ASCII: o.ASCII, NoColor: o.NoColor})
	if c != nil {
		m.project = c.Project()
	} else {
		m.screen = screenProjects
		m.proj.notice = o.Notice
	}
	m.rebuild()
	return m
}

// rebuild recomputes the service rows from the project and the containers.
func (m *Model) rebuild() {
	specs := m.project.Services
	if len(specs) == 0 { // label-only: the containers are the model
		seen := map[string]bool{}
		for _, c := range m.containers {
			if !c.OneOff && c.Service != "" && !seen[c.Service] {
				seen[c.Service] = true
				specs = append(specs, client.ServiceSpec{Name: c.Service, Replicas: 1})
			}
		}
		sort.Slice(specs, func(i, j int) bool { return specs[i].Name < specs[j].Name })
	}
	byService := map[string][]client.Container{}
	for _, c := range m.containers {
		byService[c.Service] = append(byService[c.Service], c)
	}
	rows := make([]row, 0, len(specs))
	for i, s := range specs {
		cs := byService[s.Name]
		r := row{Name: s.Name, Index: i, Spec: s, State: client.ServiceState(s, cs)}
		r.Running, r.Total = client.Replicas(s, cs)
		r.Detail = r.State.String()
		var ports []client.Port
		for _, c := range cs {
			if c.OneOff {
				continue
			}
			ports = append(ports, c.Ports...)
			if r.State == client.Failed && client.ContainerState(c) == client.Failed {
				r.Detail = fmt.Sprintf("exited (%d)", c.ExitCode)
			}
		}
		sort.Slice(ports, func(i, j int) bool { return ports[i].Host < ports[j].Host })
		r.Ports = client.FormatPorts(ports, m.pick("→", "->"))
		m.decorate(&r)
		rows = append(rows, r)
	}
	m.rows = rows
	if m.cursor >= len(rows) {
		m.cursor = max(len(rows)-1, 0)
	}
}

// decorate overlays the transient state of a row: a restart in progress, the
// progress text of an operation, or what the watcher is doing.
func (m *Model) decorate(r *row) {
	if m.busy[r.Name] > 0 {
		r.Busy, r.State, r.Detail = true, client.Restarting, "restarting"
		return
	}
	if note := m.watchNotes[r.Name]; note != "" && r.State != client.NotCreated {
		r.Detail = note
		return
	}
	if note := m.notes[r.Name]; note != "" {
		if r.State == client.NotCreated || r.State == client.Stopped {
			r.State = client.Starting
		}
		if r.State == client.Starting || r.State == client.Running {
			r.Detail = note
		}
	}
}

// selected returns the service under the cursor ("" when there is none).
func (m *Model) selected() string {
	if m.cursor < len(m.rows) {
		return m.rows[m.cursor].Name
	}
	return ""
}

// targets are the services an action applies to: the marked ones, or the
// service under the cursor.
func (m *Model) targets() []string {
	var out []string
	for _, r := range m.rows {
		if m.marked[r.Name] {
			out = append(out, r.Name)
		}
	}
	if len(out) == 0 && m.selected() != "" {
		out = []string{m.selected()}
	}
	return out
}

// logFilter is the set of services whose logs are shown (nil: all).
func (m *Model) logFilter() map[string]bool {
	ts := m.targets()
	if len(ts) == 0 {
		return nil
	}
	f := make(map[string]bool, len(ts))
	for _, t := range ts {
		f[t] = true
	}
	return f
}

func (m *Model) pushActivity(a activity) {
	a.Text, a.Verb, a.Cmd = oneLine(a.Text), oneLine(a.Verb), oneLine(a.Cmd)
	m.activity = append(m.activity, a)
	if len(m.activity) > maxActivity {
		m.activity = append(m.activity[:0], m.activity[len(m.activity)-maxActivity:]...)
	}
}

// statusEntry is what the one-line status shows: the latest operation while it
// runs and for a few seconds after, else the latest entry.
func (m *Model) statusEntry() (activity, bool) {
	for i := len(m.activity) - 1; i >= 0; i-- {
		a := m.activity[i]
		if a.OpID == 0 {
			continue
		}
		if a.Ended.IsZero() || m.now.Sub(a.Ended) < statusHold {
			return a, true
		}
		break
	}
	return m.lastActivity()
}

// statusHold is how long a finished operation stays in the status line.
const statusHold = 8 * time.Second

func (m *Model) lastActivity() (activity, bool) {
	if len(m.activity) == 0 {
		return activity{}, false
	}
	return m.activity[len(m.activity)-1], true
}

func newLogs() *logbuf.Buffer { return logbuf.New(logbuf.DefaultPerService) }

func joinNames(ns []string) string { return strings.Join(ns, " ") }

var _ tea.Model = (*Model)(nil)
