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
	"github.com/charmbracelet/x/ansi"

	"github.com/docker/compose/v5/internal/tui/client"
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
	w := m.w
	items := m.projectItems()
	inner := w - 2
	lines := []string{m.th.Muted.Render(m.trunc("    NAME                  STATUS                        CONFIG", inner))}
	rows := h - 2 - 1
	start := max(m.proj.cursor-rows+1, 0)
	for i := start; i < len(items) && len(lines) < h-2; i++ {
		it := items[i]
		cur := " "
		if i == m.proj.cursor {
			cur = ">"
		}
		var line string
		switch {
		case it.browse:
			line = cur + "  " + m.th.Accent.Render(it.label)
		case it.target.Name == "":
			line = cur + "  " + padTo(m.trunc(oneLine(it.label), 21), 21) + " " + padTo("", 29) + " " + oneLine(it.detail)
		default:
			cfg := oneLine(strings.Join(it.target.ConfigFiles, ", "))
			line = cur + "  " + padTo(m.trunc(oneLine(it.label), 21), 21) + " " + padTo(m.trunc(oneLine(it.detail), 29), 29) + " " + cfg
		}
		line = m.trunc(line, inner)
		if i == m.proj.cursor {
			line = m.th.Selected.Render(padTo(ansi.Strip(line), inner))
		}
		lines = append(lines, line)
	}
	lines = append(lines, "")
	switch {
	case m.proj.opening != "":
		lines = append(lines, m.th.Warn.Render(" opening "+m.proj.opening+m.ell()))
	case m.proj.err != "":
		lines = append(lines, m.th.Error.Render(" "+m.proj.err))
	case m.proj.notice != "":
		wrapped := strings.Split(ansi.Wrap(oneLine(m.proj.notice), max(w-4, 10), ""), "\n")
		for _, l := range wrapped[:min(len(wrapped), 3)] {
			lines = append(lines, m.th.Warn.Render(" "+l))
		}
	case !m.proj.loaded:
		lines = append(lines, m.th.Muted.Render(" loading projects"+m.ell()))
	case len(m.proj.list) == 0 && m.proj.here == nil:
		lines = append(lines, m.th.Muted.Render(" no Compose project is running on this engine: open a Compose file below"))
	}
	title := "Projects "
	return m.box(title, fmt.Sprintf("%d on the engine", len(m.proj.list)), lines, w, h, true)
}

func (m *Model) browserBody(h int) string {
	w := m.w
	inner := w - 2
	l := m.proj.listing
	lines := make([]string, 0, h)
	rows := h - 2
	start := max(m.proj.bcursor-rows+1, 0)
	for i := start; i < len(l.Entries) && len(lines) < rows; i++ {
		e := l.Entries[i]
		cur, name := " ", oneLine(e.Name)
		if i == m.proj.bcursor {
			cur = ">"
		}
		var line string
		switch {
		case e.IsDir:
			line = cur + " " + m.th.Accent.Render(name+"/")
		default:
			line = cur + " " + m.th.OK.Render(name) + m.th.Muted.Render("  "+m.dot()+" Compose file")
		}
		line = m.trunc(line, inner)
		if i == m.proj.bcursor {
			line = m.th.Selected.Render(padTo(ansi.Strip(line), inner))
		}
		lines = append(lines, line)
	}
	switch {
	case m.proj.berr != "":
		lines = append(lines, m.th.Error.Render(" "+m.trunc(m.proj.berr, inner-2)))
	case len(l.Entries) == 0:
		lines = append(lines, m.th.Muted.Render(" no sub-directory or Compose file here"))
	}
	return m.box("Open a Compose file "+m.dot()+" "+m.trunc(l.Dir, max(w-30, 10))+" ", "", lines, w, h, true)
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
