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
	"regexp"
	"strings"

	"charm.land/bubbles/v2/filepicker"
	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/docker/compose/v5/internal/tui/client"
	"github.com/docker/compose/v5/internal/tui/theme"
)

// The file browser is the Bubbles file picker, themed, inside a panel. Around
// it Deck adds what a Compose project needs: opening the Compose file of the
// directory on screen (o), a prompt to type any path (/), home (~), the
// "places" (tab: start directory, home, the roots or drives of the disk and
// the directory of every engine project) and a hidden-files toggle (.).
//
// The picker reads the disk itself. The client.Hub is still the seam for
// everything else: it checks a directory before the picker enters it (the
// picker ignores a read error and would show the previous directory under the
// new name), resolves typed paths, finds Compose files and lists the roots.

const (
	maxPlaceProjects = 30
	maxPathInput     = 1024
	maxPickerRows    = 30
)

// browseFailedMsg reports a directory the picker could not enter.
type browseFailedMsg struct {
	dir, prev string
	err       error
}

// dirDiscoveredMsg is the answer of "open the Compose file of this directory".
type dirDiscoveredMsg struct {
	dir string
	t   client.Target
	ok  bool
}

// pickerRows is the number of entries the picker shows: the panel keeps a row
// for its border (2) and one for the note under the list.
func (m *Model) pickerRows() int { return min(max(m.h-5, 3), maxPickerRows) }

// newPicker returns a picker positioned on dir. A new one is built for every
// jump (typed path, home, a place): the component keeps a stack of views of the
// directories it walked through, and a stale one could point past the end of
// another directory.
func (m *Model) newPicker(dir string) filepicker.Model {
	fp := filepicker.New()
	fp.CurrentDirectory = dir
	fp.AllowedTypes = []string{".yaml", ".yml"}
	fp.ShowPermissions, fp.ShowSize, fp.AutoHeight = false, false, false
	fp.ShowHidden = m.proj.hidden
	fp.Cursor = m.pick("▌", ">")
	fp.KeyMap.Back = key.NewBinding(key.WithKeys("h", "backspace", "left")) // esc leaves the browser
	fp.Styles = m.th.Picker()
	fp.SetHeight(m.pickerRows())
	return fp
}

// checked wraps a command of the picker: before it reads target, the hub
// checks the directory so that a failure is reported and undone.
func (m *Model) checked(cmd tea.Cmd, target, prev string) tea.Cmd {
	if cmd == nil || target == prev {
		return cmd
	}
	hub, ctx := m.hub, m.root.ctx
	return func() tea.Msg {
		if _, err := hub.Browse(ctx, target); err != nil {
			return browseFailedMsg{dir: target, prev: prev, err: err}
		}
		return cmd()
	}
}

// startBrowser opens the browser on dir (the one we left, else the start dir).
func (m *Model) enterBrowser() tea.Cmd {
	if m.hub == nil {
		return nil
	}
	m.screen = screenBrowser
	m.proj.typing, m.proj.inPlaces, m.proj.berr = false, false, ""
	dir := m.proj.fp.CurrentDirectory
	if dir == "" {
		dir = m.hub.Cwd()
	}
	return m.showDir(dir, "")
}

// showDir puts the picker on dir.
func (m *Model) showDir(dir, prev string) tea.Cmd {
	m.proj.inPlaces, m.proj.berr = false, ""
	m.proj.fp = m.newPicker(dir)
	return m.checked(m.proj.fp.Init(), dir, prev)
}

// onBrowserKey handles the keys of the file browser.
func (m *Model) onBrowserKey(msg tea.KeyPressMsg) tea.Cmd {
	k := m.keys
	if m.proj.inPlaces {
		return m.onPlacesKey(msg)
	}
	switch {
	case key.Matches(msg, k.Back):
		m.screen = screenProjects
		return m.listProjectsCmd()
	case key.Matches(msg, k.HomeDir):
		if home := m.hub.Home(); home != "" {
			return m.browseCmd(home)
		}
		return nil
	case key.Matches(msg, k.GoTo):
		m.proj.typing, m.proj.input = true, strings.TrimSuffix(m.proj.fp.CurrentDirectory, string(filepath.Separator))+string(filepath.Separator)
		return nil
	case key.Matches(msg, k.Places):
		return m.placesCmd()
	case key.Matches(msg, k.OpenDir):
		dir, hub, ctx := m.proj.fp.CurrentDirectory, m.hub, m.root.ctx
		return func() tea.Msg {
			t, ok := hub.Discover(ctx, dir)
			return dirDiscoveredMsg{dir: dir, t: t, ok: ok}
		}
	case key.Matches(msg, k.Hidden):
		m.proj.hidden = !m.proj.hidden
		m.proj.fp.ShowHidden = m.proj.hidden
		return m.proj.fp.Init()
	case key.Matches(msg, k.ParentDir):
		if cd := m.proj.fp.CurrentDirectory; filepath.Dir(cd) == cd { // above a root come the places
			return m.placesCmd()
		}
	}
	return m.forwardToPicker(msg)
}

// forwardToPicker gives a message to the picker and reacts to its outcome.
func (m *Model) forwardToPicker(msg tea.Msg) tea.Cmd {
	prev := m.proj.fp.CurrentDirectory
	if kp, ok := msg.(tea.KeyPressMsg); ok && m.proj.fp.HighlightedPath() == "" && key.Matches(kp, m.proj.fp.KeyMap.Open) {
		return nil // nothing under the cursor yet (the listing is still being read)
	}
	fp, cmd := m.proj.fp.Update(msg)
	m.proj.fp = fp
	if ok, path := fp.DidSelectFile(msg); ok {
		m.proj.fp.Path = ""
		return m.openFile(path)
	}
	if ok, path := fp.DidSelectDisabledFile(msg); ok {
		m.proj.fp.Path = ""
		m.proj.berr = oneLine(filepath.Base(path)) + " is not a YAML file"
	} else if _, isKey := msg.(tea.KeyPressMsg); isKey {
		m.proj.berr = ""
	}
	return m.checked(cmd, fp.CurrentDirectory, prev)
}

// openFile opens a Compose file picked in the browser.
func (m *Model) openFile(path string) tea.Cmd {
	if m.switchRefused() {
		m.screen = screenProjects
		return nil
	}
	t := client.Target{ConfigFiles: []string{path}, WorkingDir: filepath.Dir(path)}
	m.openSeq++
	m.proj.opening = path
	m.proj.err = ""
	m.screen = screenProjects
	return m.openCmd(t)
}

// onPathKey edits the "go to" prompt.
func (m *Model) onPathKey(msg tea.KeyPressMsg) tea.Cmd {
	switch msg.String() {
	case "esc":
		m.proj.typing = false
	case "enter":
		m.proj.typing = false
		if p := m.resolvePath(m.proj.input); p != "" {
			return m.browseCmd(p)
		}
	case "backspace":
		if r := []rune(m.proj.input); len(r) > 0 {
			m.proj.input = string(r[:len(r)-1])
		}
	case "ctrl+u":
		m.proj.input = ""
	default:
		if t := strings.Map(printable, msg.Text); t != "" && len(m.proj.input) < maxPathInput {
			m.proj.input += t
		}
	}
	return nil
}

func printable(r rune) rune {
	if r < 0x20 || (r >= 0x7f && r < 0xa0) {
		return -1
	}
	return r
}

// resolvePath turns what was typed into a path: ~ is home, a relative path is
// relative to the directory on screen.
func (m *Model) resolvePath(in string) string {
	in = strings.TrimSpace(in)
	switch {
	case in == "":
		return ""
	case in == "~" || strings.HasPrefix(in, "~/") || strings.HasPrefix(in, `~\`):
		if home := m.hub.Home(); home != "" {
			return filepath.Join(home, in[1:])
		}
	case !filepath.IsAbs(in):
		return filepath.Join(m.proj.fp.CurrentDirectory, in)
	}
	return in
}

// placesCmd builds the "places" view.
func (m *Model) placesCmd() tea.Cmd {
	hub := m.hub
	var projects []client.Entry
	for _, p := range m.proj.list {
		if len(p.ConfigFiles) > 0 && len(projects) < maxPlaceProjects {
			d := filepath.Dir(p.ConfigFiles[0])
			projects = append(projects, client.Entry{Name: "project " + p.Name, IsDir: true, Path: d, Detail: d})
		}
	}
	return func() tea.Msg {
		var es []client.Entry
		add := func(name, path string) {
			if path == "" {
				return
			}
			for _, e := range es {
				if e.Path == path && e.Name == name {
					return
				}
			}
			es = append(es, client.Entry{Name: name, IsDir: true, Path: path, Detail: path})
		}
		add("start directory", hub.Cwd())
		add("home", hub.Home())
		for _, r := range hub.Roots() {
			add("root", r)
		}
		for _, e := range projects {
			add(e.Name, e.Path)
		}
		return placesMsg{entries: es}
	}
}

type placesMsg struct{ entries []client.Entry }

func (m *Model) onPlacesKey(msg tea.KeyPressMsg) tea.Cmd {
	k := m.keys
	switch {
	case key.Matches(msg, k.Down):
		m.proj.pcursor = min(m.proj.pcursor+1, max(len(m.proj.places)-1, 0))
	case key.Matches(msg, k.Up):
		m.proj.pcursor = max(m.proj.pcursor-1, 0)
	case key.Matches(msg, k.Top):
		m.proj.pcursor = 0
	case key.Matches(msg, k.Bottom):
		m.proj.pcursor = max(len(m.proj.places)-1, 0)
	case key.Matches(msg, k.Select):
		if m.proj.pcursor < len(m.proj.places) {
			return m.browseCmd(m.proj.places[m.proj.pcursor].Path)
		}
	case key.Matches(msg, k.Places) && m.proj.fp.CurrentDirectory != "":
		m.proj.inPlaces = false // back to the directory we were in
	case key.Matches(msg, k.GoTo):
		m.proj.typing, m.proj.input = true, ""
	case key.Matches(msg, k.HomeDir):
		if home := m.hub.Home(); home != "" {
			return m.browseCmd(home)
		}
	case key.Matches(msg, k.Back):
		m.screen = screenProjects
		return m.listProjectsCmd()
	}
	return nil
}

// onBrowserMsg handles the answers of the browser's commands and the messages
// of the picker itself.
func (m *Model) onBrowserMsg(msg tea.Msg) tea.Cmd {
	switch msg.(type) {
	case listingMsg, placesMsg, browseFailedMsg, dirDiscoveredMsg:
		if m.screen != screenBrowser {
			return nil // the answer of a browser the user has left
		}
	}
	switch msg := msg.(type) {
	case listingMsg: // a typed path, home or a place was resolved by the hub
		if msg.err != nil {
			m.proj.berr = oneLine(msg.err.Error())
			return nil
		}
		if f := msg.listing.Focus; f != "" { // a file: open it
			if ext := strings.ToLower(filepath.Ext(f)); ext != ".yaml" && ext != ".yml" {
				m.proj.berr = oneLine(f) + " is not a YAML file"
				return nil
			}
			return m.openFile(filepath.Join(msg.listing.Dir, f))
		}
		return m.showDir(msg.listing.Dir, "")
	case placesMsg:
		m.proj.places, m.proj.pcursor, m.proj.inPlaces, m.proj.berr = msg.entries, 0, true, ""
	case browseFailedMsg:
		if msg.dir != m.proj.fp.CurrentDirectory {
			return nil // superseded by a later move
		}
		m.proj.berr = oneLine(fmt.Sprintf("cannot open %s: %v", msg.dir, msg.err))
		if msg.prev != "" && msg.prev != msg.dir {
			m.proj.fp = m.newPicker(msg.prev)
			return m.proj.fp.Init()
		}
	case dirDiscoveredMsg:
		if !msg.ok {
			m.proj.berr = "no Compose file in " + oneLine(msg.dir)
			return nil
		}
		return m.openFile(msg.t.ConfigFiles[0])
	default:
		fp, cmd := m.proj.fp.Update(msg) // its own directory listings
		m.proj.fp = fp
		return cmd
	}
	return nil
}

// --- views ---------------------------------------------------------------------

func (m *Model) browserBody(h int) string {
	return center(m.browserPanel(min(m.w, 140), h), m.w, h)
}

func (m *Model) browserPanel(w, h int) string {
	pen := m.th.Plain()
	inner := w - 4
	where := oneLine(m.proj.fp.CurrentDirectory)
	var lines []string
	if m.proj.inPlaces {
		where = "places"
		lines = m.placesLines(pen, inner)
	} else {
		lines = strings.Split(strings.TrimRight(m.proj.fp.View(), "\n"), "\n")
		for i := range lines {
			lines[i] = onlySGR(lines[i])
		}
	}
	rows := min(len(lines), m.pickerRows())
	lines = lines[:rows]
	var note string
	switch {
	case m.proj.typing:
		note = pen.Text(theme.Accent, "go to ") + pen.Bold(theme.Fg, m.trunc(m.proj.input, max(inner-8, 4))) + pen.Text(theme.Accent, m.pick("▏", "_"))
	case m.proj.berr != "":
		note = pen.Text(theme.Err, m.trunc(m.proj.berr, inner))
	case !m.proj.inPlaces && m.proj.fp.HighlightedPath() != "":
		hp := m.proj.fp.HighlightedPath()
		note = pen.Text(theme.Muted, m.trunc(oneLine(hp), inner-16))
		if client.IsComposeFile(filepath.Base(hp)) {
			note += pen.Text(theme.OK, "  "+m.dot()+" Compose file")
		}
	}
	lines = append(lines, note)
	panelH := min(h, len(lines)+2)
	title := m.title(true, "Open a Compose file") + pen.Text(theme.Muted, " "+m.dot()+" ") + pen.Text(theme.Sub, m.trunc(where, max(w-30, 10)))
	return m.panel(panelSpec{title: title, lines: lines, w: w, h: panelH, pad: 1, focus: true})
}

var sgrOnly = regexp.MustCompile(`\x1b\[[0-9;:]*m`)

// onlySGR keeps the colour sequences of the picker's own styles and drops every
// other control character of s: file names come from the disk, and a name can
// hold an escape sequence that would clear the screen or retitle the window.
func onlySGR(s string) string {
	var out strings.Builder
	last := 0
	for _, loc := range sgrOnly.FindAllStringIndex(s, -1) {
		out.WriteString(strings.Map(printable, s[last:loc[0]]))
		out.WriteString(s[loc[0]:loc[1]])
		last = loc[1]
	}
	out.WriteString(strings.Map(printable, s[last:]))
	return out.String()
}

func (m *Model) placesLines(pen theme.Pen, inner int) []string {
	rows := m.pickerRows()
	start := max(m.proj.pcursor-rows+1, 0)
	var lines []string
	for i := start; i < len(m.proj.places) && len(lines) < rows; i++ {
		e := m.proj.places[i]
		sel := i == m.proj.pcursor
		p := pen
		cur := p.Sp(1)
		if sel {
			p = m.th.On(theme.Focus)
			cur = p.Bold(theme.Accent, m.pick("▌", ">"))
		}
		name := oneLine(e.Name)
		line := cur + p.Sp(1) + p.Bold(theme.Accent, m.pick("▸ ", "> ")+name) + p.Text(theme.Muted, m.trunc("  "+m.dot()+" "+oneLine(e.Detail), max(inner-len(name)-6, 4)))
		lines = append(lines, p.Pad(line, inner))
	}
	return lines
}
