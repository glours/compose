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
	"path/filepath"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/docker/compose/v5/internal/tui/client"
	"github.com/docker/compose/v5/internal/tui/theme"
)

// projectsState is the state of the projects screen and of the file browser.
type projectsState struct {
	list    []client.ProjectInfo
	here    *client.Target // the Compose file of the working directory
	loaded  bool
	err     string
	notice  string
	opening string // what is being opened
	cursor  int

	listing client.Listing
	bcursor int
	berr    string
}

type projectItem struct {
	label  string
	detail string
	target client.Target
	browse bool // the "open a Compose file" row
}

// items are the rows of the projects screen: the project of the working
// directory first, then the engine's projects, then the browser entry.
func (m *Model) projectItems() []projectItem {
	var items []projectItem
	if h := m.proj.here; h != nil {
		items = append(items, projectItem{
			label:  "this directory",
			detail: shortPath(firstOr(h.ConfigFiles)),
			target: *h,
		})
	}
	for _, p := range m.proj.list {
		items = append(items, projectItem{
			label:  p.Name,
			detail: p.Status,
			target: client.Target{Name: p.Name, ConfigFiles: p.ConfigFiles},
		})
	}
	return append(items, projectItem{label: "Open a Compose file" + m.ell(), browse: true})
}

func firstOr(s []string) string {
	if len(s) > 0 {
		return s[0]
	}
	return ""
}

func shortPath(p string) string { return p }

// --- commands --------------------------------------------------------------

type projectsMsg struct {
	list []client.ProjectInfo
	err  error
}

type hereMsg struct {
	target client.Target
	ok     bool
}

type listingMsg struct {
	listing client.Listing
	err     error
}

type projectOpenedMsg struct {
	seq    int
	target client.Target
	c      client.Client
	err    error
}

func (m *Model) listProjectsCmd() tea.Cmd {
	hub, ctx := m.hub, m.root.ctx
	if hub == nil {
		return nil
	}
	return tea.Batch(
		func() tea.Msg {
			list, err := hub.List(ctx)
			return projectsMsg{list: list, err: err}
		},
		func() tea.Msg {
			t, ok := hub.Discover(ctx, hub.Cwd())
			return hereMsg{target: t, ok: ok}
		})
}

func (m *Model) browseCmd(dir string) tea.Cmd {
	hub, ctx := m.hub, m.root.ctx
	return func() tea.Msg {
		l, err := hub.Browse(ctx, dir)
		return listingMsg{listing: l, err: err}
	}
}

func (m *Model) openCmd(t client.Target) tea.Cmd {
	hub, ctx, seq := m.hub, m.root.ctx, m.openSeq
	return func() tea.Msg {
		c, err := hub.Open(ctx, t)
		return projectOpenedMsg{seq: seq, target: t, c: c, err: err}
	}
}

// --- update ------------------------------------------------------------------

func (m *Model) onProjectsMsg(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case projectsMsg:
		m.proj.loaded = true
		m.proj.err = ""
		if msg.err != nil {
			m.proj.err = oneLine(msg.err.Error())
		}
		m.proj.list = msg.list
		m.proj.cursor = min(m.proj.cursor, len(m.projectItems())-1)
	case hereMsg:
		m.proj.here = nil
		if msg.ok {
			t := msg.target
			m.proj.here = &t
		}
		m.proj.cursor = max(min(m.proj.cursor, len(m.projectItems())-1), 0)
	case listingMsg:
		m.proj.listing, m.proj.berr, m.proj.bcursor = msg.listing, "", 0
		if msg.err != nil {
			m.proj.berr = oneLine(msg.err.Error())
		}
	case projectOpenedMsg:
		if msg.seq != m.openSeq {
			return nil // superseded by a later request
		}
		m.proj.opening = ""
		if m.screen != screenProjects {
			return nil // the user went back meanwhile
		}
		if msg.err == nil && m.switchRefused() {
			return nil // an operation started since the request
		}
		if msg.err != nil {
			m.proj.err = "cannot open " + describeTarget(msg.target) + ": " + oneLine(msg.err.Error())
			return nil
		}
		return m.startSession(msg.c)
	}
	return nil
}

// switchRefused reports (on the list) that a project cannot be opened while an
// operation of the current one runs: switching would cancel it half way.
func (m *Model) switchRefused() bool {
	if len(m.ops) == 0 {
		return false
	}
	m.proj.err = "an operation is still running: wait for it to finish before opening another project"
	return true
}

func describeTarget(t client.Target) string {
	switch {
	case t.Name != "":
		return "project " + t.Name
	case len(t.ConfigFiles) > 0:
		return t.ConfigFiles[0]
	default:
		return t.WorkingDir
	}
}

// startSession makes c the open project: everything that belongs to the
// previous one is dropped, its goroutines are stopped, and the new project's
// startup sequence begins.
func (m *Model) startSession(c client.Client) tea.Cmd {
	old := m.sup
	stop := func() tea.Msg { old.Stop(3 * time.Second); return nil }
	if m.watchPump != nil {
		m.watchPump.stop()
	}
	m.sess++
	m.evPump, m.logPump = nil, nil // stopped with the session
	m.engineLost, m.pingBusy = false, false
	m.sup = m.root.child()
	m.c, m.project = c, c.Project()
	m.screen, m.phase, m.loaded, m.stale = screenDashboard, phaseLoading, false, false
	m.engineErr, m.pingTries, m.pingTimer, m.psPending = nil, 0, false, false
	m.containers = map[string]client.Container{}
	m.marked = map[string]bool{}
	m.details, m.detailErr, m.inflight = map[string]client.Detail{}, map[string]string{}, map[string]bool{}
	m.ops, m.busy, m.notes, m.watchNotes = map[int]*op{}, map[string]int{}, map[string]string{}, map[string]string{}
	m.logs = newLogs()
	m.activity, m.dialog = nil, nil
	m.cursor, m.scroll, m.focus, m.tab, m.follow = 0, 0, paneServices, tabLogs, true
	m.watching, m.watchPump = false, nil
	m.watchGen++
	m.evGen += 2 // messages of the previous project's streams are stale
	m.logGen += 2
	m.backoff = map[streamKind]time.Duration{}
	m.lastEvent, m.lastLog = time.Time{}, time.Time{}
	m.rebuild()
	return tea.Batch(stop, m.pingCmd())
}

// onProjectsKey handles the keys of the projects screen.
func (m *Model) onProjectsKey(msg tea.KeyPressMsg) tea.Cmd {
	items := m.projectItems()
	k := m.keys
	switch {
	case key.Matches(msg, k.Down):
		m.proj.cursor = min(m.proj.cursor+1, len(items)-1)
	case key.Matches(msg, k.Up):
		m.proj.cursor = max(m.proj.cursor-1, 0)
	case key.Matches(msg, k.Top):
		m.proj.cursor = 0
	case key.Matches(msg, k.Bottom):
		m.proj.cursor = len(items) - 1
	case key.Matches(msg, k.Select):
		if m.proj.cursor >= len(items) {
			return nil
		}
		it := items[m.proj.cursor]
		if it.browse {
			return m.enterBrowser()
		}
		if m.switchRefused() {
			return nil
		}
		m.proj.opening = describeTarget(it.target)
		m.proj.err = ""
		m.openSeq++
		return m.openCmd(it.target)
	case key.Matches(msg, k.Browse):
		return m.enterBrowser()
	case key.Matches(msg, k.Refresh):
		m.proj.loaded = false
		return m.listProjectsCmd()
	case key.Matches(msg, k.Back):
		if m.c != nil {
			m.screen = screenDashboard
		}
	}
	return nil
}

func (m *Model) enterBrowser() tea.Cmd {
	if m.hub == nil {
		return nil
	}
	m.screen = screenBrowser
	dir := m.proj.listing.Dir
	if dir == "" {
		dir = m.hub.Cwd()
	}
	return m.browseCmd(dir)
}

// onBrowserKey handles the keys of the directory browser.
func (m *Model) onBrowserKey(msg tea.KeyPressMsg) tea.Cmd {
	entries := m.proj.listing.Entries
	k := m.keys
	switch {
	case key.Matches(msg, k.Down):
		m.proj.bcursor = min(m.proj.bcursor+1, max(len(entries)-1, 0))
	case key.Matches(msg, k.Up):
		m.proj.bcursor = max(m.proj.bcursor-1, 0)
	case key.Matches(msg, k.Top):
		m.proj.bcursor = 0
	case key.Matches(msg, k.Bottom):
		m.proj.bcursor = max(len(entries)-1, 0)
	case key.Matches(msg, k.ParentDir):
		return m.browseCmd(filepath.Dir(m.proj.listing.Dir))
	case key.Matches(msg, k.HomeDir):
		return m.browseCmd(m.hub.Cwd())
	case key.Matches(msg, k.Select):
		return m.openEntry(entries)
	case key.Matches(msg, k.Back):
		m.screen = screenProjects
		return m.listProjectsCmd()
	}
	return nil
}

func (m *Model) openEntry(entries []client.Entry) tea.Cmd {
	if m.proj.bcursor >= len(entries) {
		return nil
	}
	e := entries[m.proj.bcursor]
	path := filepath.Join(m.proj.listing.Dir, e.Name)
	if e.IsDir {
		return m.browseCmd(path)
	}
	if m.switchRefused() {
		m.screen = screenProjects
		return nil
	}
	t := client.Target{ConfigFiles: []string{path}, WorkingDir: m.proj.listing.Dir}
	m.openSeq++
	m.proj.opening = path
	m.proj.err = ""
	m.screen = screenProjects
	return m.openCmd(t)
}

// --- views -------------------------------------------------------------------

func (m *Model) projectsBody(h int) string {
	return center(m.projectsPanels(min(m.w, 140), h), m.w, h)
}

func (m *Model) projectsPanels(w, h int) string {
	listW := w
	if w >= 120 {
		listW = w - 52
	}
	pen := m.th.Plain()
	items := m.projectItems()
	inner := listW - 4
	lines := []string{pen.Text(theme.Muted, "  NAME                  STATUS                        CONFIG")}
	var notes []string
	switch {
	case m.proj.opening != "":
		notes = []string{pen.Text(theme.Warn, "opening "+m.proj.opening+m.ell())}
	case m.proj.err != "":
		notes = []string{pen.Text(theme.Err, m.proj.err)}
	case m.proj.notice != "":
		wrapped := strings.Split(ansi.Wrap(oneLine(m.proj.notice), max(inner, 10), ""), "\n")
		for _, l := range wrapped[:min(len(wrapped), 3)] {
			notes = append(notes, pen.Text(theme.Warn, l))
		}
	case !m.proj.loaded:
		notes = []string{pen.Text(theme.Muted, "loading projects"+m.ell())}
	case len(m.proj.list) == 0 && m.proj.here == nil:
		notes = []string{pen.Text(theme.Muted, "no Compose project is running on this engine: open a Compose file below")}
	}
	panelH := min(h, 2+1+len(items)+1+len(notes))
	rows := panelH - 2 - 1 - 1 - len(notes)
	start := max(m.proj.cursor-rows+1, 0)
	for i := start; i < len(items) && len(lines) < 1+rows; i++ {
		lines = append(lines, m.projectLine(i, items[i], inner))
	}
	lines = append(lines, "")
	lines = append(lines, notes...)
	list := m.panel(panelSpec{title: m.title(true, "Projects"), right: pen.Text(theme.Muted, fmt.Sprintf("%d on the engine", len(m.proj.list))), lines: lines, w: listW, h: panelH, pad: 1, focus: true})
	if listW == w {
		return list
	}
	cardH := max(panelH, 12)
	return lipgloss.JoinHorizontal(lipgloss.Top, list, m.projectCardOf(items, w-listW, min(cardH, h)))
}

// projectLine draws a row of the projects list.
func (m *Model) projectLine(i int, it projectItem, inner int) string {
	pen := m.th.Plain()
	sel := i == m.proj.cursor
	if sel {
		pen = m.th.On(theme.Focus)
	}
	cur := pen.Sp(1)
	if sel {
		cur = pen.Bold(theme.Accent, m.pick("▌", ">"))
	}
	var line string
	switch {
	case it.browse:
		line = cur + pen.Sp(1) + pen.Bold(theme.Accent, it.label)
	default:
		name := pen.Bold(theme.Fg, pen.Pad(oneLine(it.label), 21))
		if it.target.Name != "" {
			name = pen.Svc(theme.HashIndex(it.label), pen.Pad(oneLine(it.label), 21))
		}
		detail := oneLine(it.detail)
		role := theme.Muted
		switch {
		case strings.Contains(detail, "exited") || strings.Contains(detail, "dead") || strings.Contains(detail, "restarting"):
			role = theme.Warn
		case strings.Contains(detail, "running"):
			role = theme.OK
		}
		cfg := oneLine(strings.Join(it.target.ConfigFiles, ", "))
		if it.target.Name == "" {
			detail, cfg = "", ""
		}
		line = cur + pen.Sp(1) + name + pen.Sp(1) + pen.Text(role, pen.Pad(detail, 29)) + pen.Sp(1) + pen.Text(theme.Sub, cfg)
		if it.target.Name == "" {
			line = cur + pen.Sp(1) + name + pen.Sp(1) + pen.Text(theme.Sub, pen.Pad("", 29)+" "+oneLine(it.detail))
		}
	}
	return pen.Pad(line, inner)
}

// projectCardOf describes the selected project next to the list.
func (m *Model) projectCardOf(items []projectItem, w, h int) string {
	pen := m.th.Plain()
	var lines []string
	title := "Selected"
	if m.proj.cursor >= 0 && m.proj.cursor < len(items) {
		it := items[m.proj.cursor]
		label := func(s string) string { return pen.Text(theme.Muted, fmt.Sprintf("%-8s", s)) }
		switch {
		case it.browse:
			lines = []string{
				pen.Text(theme.Fg, "Browse the file system for a"), pen.Text(theme.Fg, "Compose file."), "",
				pen.Text(theme.Sub, "Press ") + m.th.Keycap(m.enterKey()) + pen.Text(theme.Sub, "to browse"),
			}
		default:
			title = it.label
			if it.detail != "" && it.target.Name != "" {
				lines = append(lines, label("status")+pen.Text(theme.Sub, oneLine(it.detail)))
			}
			for i, f := range it.target.ConfigFiles {
				k := ""
				if i == 0 {
					k = "files"
				}
				lines = append(lines, label(k)+pen.Text(theme.Sub, oneLine(f)))
			}
			if it.target.WorkingDir != "" {
				lines = append(lines, label("dir")+pen.Text(theme.Sub, oneLine(it.target.WorkingDir)))
			}
			lines = append(lines, "", pen.Text(theme.Sub, "Press ")+m.th.Keycap(m.enterKey())+pen.Text(theme.Sub, "to open"))
		}
	}
	return m.panel(panelSpec{title: m.title(false, oneLine(title)), lines: lines, w: w, h: h, pad: 1})
}

func (m *Model) enterKey() string { return m.keys.Select.Help().Key }

func (m *Model) browserBody(h int) string {
	return center(m.browserPanel(min(m.w, 140), h), m.w, h)
}

func (m *Model) browserPanel(w, h int) string {
	pen := m.th.Plain()
	inner := w - 4
	l := m.proj.listing
	var notes []string
	switch {
	case m.proj.berr != "":
		notes = []string{pen.Text(theme.Err, m.trunc(m.proj.berr, inner))}
	case len(l.Entries) == 0:
		notes = []string{pen.Text(theme.Muted, "no sub-directory or Compose file here")}
	}
	panelH := min(h, len(l.Entries)+len(notes)+2)
	rows := panelH - 2 - len(notes)
	lines := make([]string, 0, h)
	start := max(m.proj.bcursor-rows+1, 0)
	for i := start; i < len(l.Entries) && len(lines) < rows; i++ {
		e := l.Entries[i]
		sel := i == m.proj.bcursor
		p := pen
		if sel {
			p = m.th.On(theme.Focus)
		}
		cur := p.Sp(1)
		if sel {
			cur = p.Bold(theme.Accent, m.pick("▌", ">"))
		}
		name := oneLine(e.Name)
		var line string
		if e.IsDir {
			line = cur + p.Sp(1) + p.Bold(theme.Accent, m.pick("▸ ", "> ")+name+"/")
		} else {
			line = cur + p.Sp(1) + p.Bold(theme.OK, m.pick("◆ ", "* ")+name) + p.Text(theme.Muted, "  "+m.dot()+" Compose file")
		}
		lines = append(lines, p.Pad(line, inner))
	}
	lines = append(lines, notes...)
	title := m.title(true, "Open a Compose file") + pen.Text(theme.Muted, " "+m.dot()+" ") + pen.Text(theme.Sub, m.trunc(l.Dir, max(w-30, 10)))
	return m.panel(panelSpec{title: title, lines: lines, w: w, h: panelH, pad: 1, focus: true})
}

// screenFooterKeys are the hints of the projects screen and of the browser.
func (m *Model) screenFooterKeys() []key.Binding {
	k := m.keys
	if m.screen == screenBrowser {
		return []key.Binding{k.Up, k.Select, k.ParentDir, k.HomeDir, k.Back, k.Help, k.Quit}
	}
	hints := []key.Binding{k.Up, k.Select, k.Browse, k.Refresh, k.Help, k.Quit}
	if m.c != nil {
		hints = append(hints[:4:4], k.Back, k.Help, k.Quit)
	}
	return hints
}
