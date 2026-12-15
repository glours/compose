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

// Package ui is the Bubble Tea model of the Navigator TUI. Update is pure: every
// side effect is a tea.Cmd built in cmds.go.
package ui

import (
	"context"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	cc "github.com/docker/compose/v5/internal/tui/composeclient"
	"github.com/docker/compose/v5/internal/tui/logbuf"
	"github.com/docker/compose/v5/internal/tui/ui/theme"
)

// Options configures the model.
type Options struct {
	// Context bounds every stream the model starts.
	Context context.Context
	Client  cc.ComposeClient
	Theme   theme.Theme
	// ReadOnly hides and disables every mutating key.
	ReadOnly bool
	// DryRun is shown as a badge: operations are simulated by Compose.
	DryRun bool
	// Home shortens paths with ~; StartDir is where the working directory is.
	Home, StartDir string
	// Clock defaults to time.Now.
	Clock func() time.Time
	// StampInterval is how often the compose files of the projects on screen are looked at; default 2s, negative: never.
	StampInterval time.Duration
	// ArmDelay is how long a destructive dialog ignores its confirmation; default 1s.
	ArmDelay time.Duration
	// LogCap is the size of the log buffer in lines; default 20 000.
	LogCap int
	// Intervals, with their defaults.
	EventInterval   time.Duration // 100ms
	LogInterval     time.Duration // 50ms
	RefreshDebounce time.Duration // 300ms
	RetryDelay      time.Duration // 2s
}

func (o Options) withDefaults() Options {
	if o.Context == nil {
		o.Context = context.Background()
	}
	if o.Clock == nil {
		o.Clock = time.Now
	}
	if o.StampInterval == 0 {
		o.StampInterval = 2 * time.Second
	}
	if o.ArmDelay == 0 {
		o.ArmDelay = time.Second
	}
	if o.LogCap == 0 {
		o.LogCap = 20000
	}
	if o.EventInterval == 0 {
		o.EventInterval = 100 * time.Millisecond
	}
	if o.LogInterval == 0 {
		o.LogInterval = 50 * time.Millisecond
	}
	if o.RefreshDebounce == 0 {
		o.RefreshDebounce = 300 * time.Millisecond
	}
	if o.RetryDelay == 0 {
		o.RetryDelay = 2 * time.Second
	}
	return o
}

type viewID int

const (
	viewProjects viewID = iota
	viewServices
	viewLogs
	viewBrowse
)

type engineState struct {
	checked bool
	info    cc.EngineInfo
}

type flashLevel int

const (
	flashInfo flashLevel = iota
	flashOK
	flashWarn
	flashError
)

type flash struct {
	Text  string
	CLI   string
	Level flashLevel
}

// Model is the Bubble Tea model. It is a value; the only shared mutable parts
// are the log ring (mutated in Update, bounded) and the subscription registry
// (touched by Cmds only).
type Model struct {
	opts   Options
	client cc.ComposeClient
	subs   *subs
	th     theme.Theme

	w, h int

	engine     engineState
	stale      bool
	staleCause string

	project    cc.Project
	hasProject bool
	stacks     []cc.Stack
	// cwd is the project of the working directory, when there is one; it is
	// listed first among the projects but never opened on its own.
	cwd          *cc.Project
	cwdResolved  bool
	stacksLoaded bool
	// opened are the projects the user opened from outside the list.
	opened     []cc.Project
	containers []cc.Container
	loaded     bool

	stack   []viewID
	projCur cursor
	svcCur  cursor
	logs    logsState
	browse  browseState

	flash         flash
	activity      []activityEntry
	plan          []cc.PlanItem
	planFor       string
	previewGen    int
	marks         map[string]bool
	stamps        map[string]string
	changed       map[string]bool
	targets       map[string]cc.OpenTarget
	details       map[string]detailEntry
	inspecting    []string
	eventsGen     int
	logsGen       int
	opSeq         int
	ops           []op
	containersSeq uint64
	quitArmed     bool
	openSeq       uint64
	help          bool
	dlg           *dialog
	pal           *palette
	history       []string
	key           tea.KeyPressMsg // the key being handled: the browser gives it to the file picker
	helpOff       int
	psPending     bool
	retrying      bool
	lastEventAt   time.Time
	quitting      bool
	// zones is set while the screen is composed to be scanned for what can be clicked; mouseOff gives the
	// mouse back to the terminal (native text selection); lastClick tells a double click.
	zones, mouseOff bool
	lastClick       click
}

type logEntry struct {
	Service   string
	Container string
	Text      string
	Marker    bool
}

type logsState struct {
	ring    *logbuf.Ring[logEntry]
	targets []string
	follow  bool
	fromEnd int
	ended   bool
}

// New returns the initial model.
func New(opts Options) Model {
	opts = opts.withDefaults()
	return Model{
		opts:   opts,
		client: opts.Client,
		subs:   newSubs(opts.Context),
		th:     opts.Theme,
		w:      80,
		h:      24,
		stack:  []viewID{viewProjects},
	}
}

// Shutdown cancels every stream. It is safe to call more than once.
func (m Model) Shutdown() { m.subs.stopAll() }

// Init implements tea.Model.
func (m Model) Init() tea.Cmd {
	return tea.Batch(pingCmd(m.client, m.subs), projectCmd(m.client, m.subs), stacksCmd(m.client, m.subs), tea.RequestBackgroundColor, m.stampTick())
}

func (m Model) view() viewID { return m.stack[len(m.stack)-1] }

// Update implements tea.Model.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
		return m.normalized(), nil
	case tea.BackgroundColorMsg:
		m.th.Dark = msg.IsDark()
		return m, nil
	case tea.KeyPressMsg:
		next, cmd := m.handleKey(msg)
		return next.normalized(), cmd
	case tea.MouseMsg:
		next, cmd := m.onMouse(msg)
		return next.normalized(), cmd
	case tea.PasteMsg:
		if m.pal != nil && m.dlg == nil { // a paste is text of the command line, on one line
			p := *m.pal
			p.text, p.sel, p.hist = appendTyped(p.text, strings.NewReplacer("\r", " ", "\n", " ").Replace(msg.Content)), 0, -1
			m.pal = &p
		}
		return m, nil
	}
	next, cmd := m.handleData(msg)
	return next.normalized(), cmd
}

// normalized clamps cursors to the data and the layout.
func (m Model) normalized() Model {
	h := m.tableHeight()
	m.projCur = m.projCur.clamp(len(m.projectRows()), h)
	m.svcCur = m.svcCur.clamp(len(m.serviceRows()), h)
	if m.view() == viewBrowse && m.browse.pk.KeyMap.Open.Keys() != nil {
		if h := m.layout().tableRows(viewBrowse); m.browse.pk.Height() != h {
			m.browse = m.browse.resized(h)
		}
	}
	if m.logs.ring != nil {
		m.logs.fromEnd = max(0, min(m.logs.fromEnd, max(0, m.logs.ring.Len()-1)))
	}
	return m
}

func (m Model) setFlash(level flashLevel, text, cli string) Model {
	m.flash = flash{Text: sanitize(firstLine(text)), CLI: cli, Level: level}
	return m
}
