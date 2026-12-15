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
	"path/filepath"
	"slices"
	"strings"

	"charm.land/bubbles/v2/filepicker"
	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	cc "github.com/docker/compose/v5/internal/tui/composeclient"
	"github.com/docker/compose/v5/internal/tui/ui/theme"
)

// browseState is the directory browser: the Bubbles file picker lists and moves,
// and what Compose sees in the directory (read through the ComposeClient, so it is
// bounded, fake-able and generation-checked) is kept next to it.
type browseState struct {
	pk filepicker.Model
	// dir is what Compose sees in the directory the picker shows.
	dir       cc.Dir
	raw       []cc.RawEntry
	truncated bool
	hidden    bool
	// gen numbers the directory changes; the answers of a directory we have left are dropped.
	gen int
	// pgen numbers the reads of the picker: only the answer to the latest one counts.
	pgen int
	// waiting is whether the picker's listing is on its way: until it arrives the picker still holds
	// the previous one, which its keys must not act on.
	waiting bool
	// want is the directory being read.
	want    string
	loading bool
}

// pickerMsg carries a message of the file picker (its directory listing) with the
// generation it was asked in: the picker itself cannot tell a stale answer.
type pickerMsg struct {
	pgen  int
	inner tea.Msg
}

// openableTypes are the files the browser can open as a Compose file.
var openableTypes = []string{".yaml", ".yml"}

// browseStart is the directory the browser opens on.
func (m Model) browseStart() string {
	switch {
	case m.view() == viewServices && m.project.WorkingDir != "":
		return m.project.WorkingDir
	case m.cwd != nil && m.cwd.WorkingDir != "":
		return m.cwd.WorkingDir
	case m.opts.StartDir != "":
		return m.opts.StartDir
	case m.opts.Home != "":
		return m.opts.Home
	}
	return string(filepath.Separator)
}

func (m Model) openBrowser() (Model, tea.Cmd) {
	m.browse = browseState{gen: m.browse.gen, pgen: m.browse.pgen} // the numbering never goes back: an old answer stays stale
	m.stack = append(slices.Clone(m.stack), viewBrowse)
	return m.gotoDir(m.browseStart())
}

// bindingKeys are the keys of an action in the browser, for the picker's key map:
// the picker moves with the keys the footer and the help advertise.
func bindingKeys(id actionID) []string {
	for _, b := range bindings {
		if b.ID == id && b.appliesTo(viewBrowse) {
			return b.Keys
		}
	}
	return nil
}

func pickerKeyMap() filepicker.KeyMap {
	k := func(id actionID) key.Binding { return key.NewBinding(key.WithKeys(bindingKeys(id)...)) }
	return filepicker.KeyMap{
		GoToTop: k(actTop), GoToLast: k(actBottom), Down: k(actDown), Up: k(actUp),
		PageUp: k(actPgUp), PageDown: k(actPgDown), Back: k(actParent), Open: k(actOpen),
		Select: key.NewBinding(key.WithKeys("enter")),
	}
}

// newPicker is a picker on a directory, with the keys of the bindings and our styles.
func (m Model) newPicker(path string) filepicker.Model {
	pk := filepicker.New()
	pk.CurrentDirectory = path
	pk.AllowedTypes = openableTypes
	pk.ShowPermissions, pk.ShowSize, pk.AutoHeight = false, false, false
	pk.ShowHidden = m.browse.hidden
	pk.KeyMap = pickerKeyMap()
	pk.Cursor = m.th.Cursor()
	pk.SetHeight(m.layout().tableRows(viewBrowse))
	return pk
}

// pickerStyles are the Cockpit styles of the picker, re-made for every frame (the theme can change).
func pickerStyles(th theme.Theme) filepicker.Styles {
	sel := th.SelectedRow()
	return filepicker.Styles{
		Cursor:           th.Style(theme.Accent), // drawn on every row, blank when not selected: no surface here
		DisabledCursor:   th.Style(theme.Muted),
		Selected:         th.Style(theme.Plain).Inherit(sel),
		DisabledSelected: th.Style(theme.Muted).Inherit(sel),
		Directory:        th.Style(theme.Accent).Bold(true),
		File:             th.Style(theme.Plain),
		DisabledFile:     th.Style(theme.Muted),
		Symlink:          th.Style(theme.Sub),
		Permission:       th.Style(theme.Muted),
		FileSize:         th.Style(theme.Muted),
		EmptyDirectory:   th.Style(theme.Muted).PaddingLeft(2).SetString("empty directory (. shows hidden entries)"),
	}
}

// gotoDir shows a directory: a fresh picker on it, and the read of what Compose sees there.
func (m Model) gotoDir(path string) (Model, tea.Cmd) {
	path = filepath.Clean(path)
	m.browse.gen++
	m.browse.want, m.browse.loading = path, true
	m.browse.pk = m.newPicker(path)
	return m, tea.Batch(m.browse.tag(m.browse.pk.Init()), readDirCmd(m.client, m.subs, m.browse.gen, path))
}

// tag numbers the Cmd of the picker (a directory read): its answer counts only while it is the latest.
func (b *browseState) tag(cmd tea.Cmd) tea.Cmd {
	if cmd == nil {
		return nil
	}
	b.pgen++
	b.waiting = true
	pgen := b.pgen
	return func() tea.Msg { return pickerMsg{pgen: pgen, inner: cmd()} }
}

func (m Model) onPicker(msg pickerMsg) (Model, tea.Cmd) {
	if msg.pgen != m.browse.pgen || m.view() != viewBrowse {
		return m, nil
	}
	var cmd tea.Cmd
	m.browse.pk, cmd = m.browse.pk.Update(msg.inner)
	m.browse.waiting = false
	if m.browse.pk.HighlightedPath() == "" && len(m.browse.dir.Entries) > 0 && len(m.browse.pk.KeyMap.GoToLast.Keys()) > 0 {
		// the listing got shorter than the picker's cursor: bring the cursor back onto the last entry
		m.browse.pk, _ = m.browse.pk.Update(keyMsg(m.browse.pk.KeyMap.GoToLast.Keys()[0]))
	}
	return m, m.browse.tag(cmd)
}

// onDir is the answer of the read of what Compose sees in the directory.
func (m Model) onDir(msg dirMsg) (Model, tea.Cmd) {
	b := &m.browse
	if msg.gen != b.gen || msg.path != b.want || m.view() != viewBrowse {
		return m, nil
	}
	b.loading = false
	if msg.err != nil {
		// the picker went there already: bring it back to the last directory we could read, or climb
		// from an unreadable first one until one can be read
		back := b.dir.Path
		m = m.setFlash(flashError, fmt.Sprintf("cannot open %s: %s", homeRel(msg.path, m.opts.Home), firstLine(msg.err.Error())), "")
		if back == "" || back == msg.path {
			// no readable directory to go back to (or it is the one that failed): climb until one can be read
			m.browse.dir = cc.Dir{}
			if parent := filepath.Dir(msg.path); parent != msg.path {
				return m.gotoDir(parent)
			}
			return m, nil
		}
		return m.gotoDir(back)
	}
	b.raw, b.truncated = msg.raw, msg.truncated
	b.dir = cc.BuildDir(msg.path, msg.raw, b.hidden, msg.truncated)
	return m, nil
}

// browseNav gives a key to the picker and follows it: a directory change starts the read of the new one,
// a selected file is opened.
func (m Model) browseNav() (Model, tea.Cmd) {
	b := &m.browse
	if b.pk.KeyMap.Open.Keys() == nil {
		return m, nil // no picker yet
	}
	if key.Matches(m.key, b.pk.KeyMap.Open) && (b.waiting || b.pk.HighlightedPath() == "") {
		return m, nil // there is nothing to open yet: the listing is on its way (the picker would act on the previous one)
	}
	before := b.pk.CurrentDirectory
	var cmd tea.Cmd
	b.pk, cmd = b.pk.Update(m.key)
	if ok, path := b.pk.DidSelectFile(m.key); ok {
		b.pk.Path = ""
		return m.openFile(path)
	}
	if ok, path := b.pk.DidSelectDisabledFile(m.key); ok {
		return m.setFlash(flashWarn, filepath.Base(path)+" is not a YAML file: only .yaml and .yml files can be opened", ""), nil
	}
	if after := b.pk.CurrentDirectory; after != before {
		b.gen++
		b.want, b.loading = after, true
		return m, tea.Batch(b.tag(cmd), readDirCmd(m.client, m.subs, b.gen, after))
	}
	return m, b.tag(cmd)
}

func (m Model) browseAction(id actionID) (Model, tea.Cmd, bool) {
	b := &m.browse
	switch id {
	case actUp, actDown, actTop, actBottom, actPgUp, actPgDown, actParent, actOpen:
		next, cmd := m.browseNav()
		return next, cmd, true
	case actBack:
		m.stack = slices.Clone(m.stack[:len(m.stack)-1])
		m.browse.gen++ // an answer still in flight is stale
		m.browse.pgen++
		m.openSeq++
		if strings.HasPrefix(m.flash.Text, "opening ") {
			m.flash = flash{}
		}
	case actHome:
		if m.opts.Home == "" {
			return m, nil, true
		}
		next, cmd := m.gotoDir(m.opts.Home)
		return next, cmd, true
	case actRoot:
		next, cmd := m.gotoDir(filepath.VolumeName(b.dir.Path) + string(filepath.Separator))
		return next, cmd, true
	case actHidden:
		b.hidden = !b.hidden
		b.dir = cc.BuildDir(b.dir.Path, b.raw, b.hidden, b.truncated)
		b.pk.ShowHidden = b.hidden // the picker keeps its place and reads again
		return m, b.tag(b.pk.Init()), true
	case actOpenDir:
		if b.loading || b.dir.Path != b.pk.CurrentDirectory {
			return m.setFlash(flashInfo, "still reading the directory…", ""), nil, true
		}
		if len(b.dir.Project) == 0 {
			return m.setFlash(flashWarn, "no Compose file in "+homeRel(b.dir.Path, m.opts.Home), ""), nil, true
		}
		next, cmd := m.openTarget(cc.OpenTarget{Dir: b.dir.Path})
		return next, cmd, true
	default:
		return m, nil, false
	}
	return m, nil, true
}

// openFile opens a Compose file picked in the browser: the directory when it is the file
// Compose would take there, that file alone otherwise.
func (m Model) openFile(path string) (Model, tea.Cmd) {
	if m.browse.loading || m.browse.dir.Path != m.browse.pk.CurrentDirectory {
		return m.setFlash(flashInfo, "still reading the directory…", ""), nil
	}
	dir, name := filepath.Dir(path), filepath.Base(path)
	if p := m.browse.dir.Project; dir == m.browse.dir.Path && len(p) > 0 && filepath.Base(p[0]) == name {
		return m.openTarget(cc.OpenTarget{Dir: dir})
	}
	return m.openTarget(cc.OpenTarget{Dir: dir, Files: []string{path}})
}

// openTarget starts loading a project; only the answer to the latest request counts.
func (m Model) openTarget(t cc.OpenTarget) (Model, tea.Cmd) {
	m.openSeq++
	m = m.setFlash(flashInfo, "opening "+homeRel(t.Dir, m.opts.Home)+"…", "")
	return m, openPathCmd(m.client, m.subs, m.openSeq, t)
}

func (m Model) onPathOpened(msg pathOpenedMsg) (Model, tea.Cmd) {
	if msg.seq != m.openSeq || m.view() != viewBrowse {
		return m, nil // the user has moved on
	}
	if msg.err != nil {
		return m.setFlash(flashError, fmt.Sprintf("cannot open %s: %s", homeRel(msg.target.Dir, m.opts.Home), firstLine(msg.err.Error())), ""), nil
	}
	p := msg.project
	targets := make(map[string]cc.OpenTarget, len(m.targets)+1)
	for k, v := range m.targets {
		targets[k] = v
	}
	targets[p.Name] = msg.target
	m.targets = targets
	m.opened = slices.DeleteFunc(slices.Clone(m.opened), func(o cc.Project) bool { return o.Name == p.Name })
	m.opened = append(m.opened, p)
	m.stack = []viewID{viewProjects}
	m.projCur = cursor{}
	if i := slices.IndexFunc(m.projectRows(), func(r projectRow) bool { return r.Stack.Name == p.Name }); i >= 0 {
		m.projCur.Row = i
	}
	next, cmd := m.openProject(p)
	next = next.setFlash(flashOK, "opened "+p.Name, "$ "+msg.target.CLI(func(s string) string { return homeRel(s, m.opts.Home) }))
	if len(p.Warnings) > 0 {
		next = next.setFlash(flashWarn, p.Warnings[0], "")
	}
	return next, tea.Batch(cmd, stacksCmd(m.client, m.subs))
}

// browseBody is the picker in a box, under a line that says what Compose would do with the directory.
func (m Model) browseBody(lay layout) []string {
	th := m.th
	b := m.browse
	title := th.Header().Render("open") + plain(th, theme.Muted, " · ") + plain(th, theme.Sub, ellipsizePath(homeRel(b.pk.CurrentDirectory, m.opts.Home), max(10, m.w/2)))
	var right string
	switch {
	case b.loading:
		right = plain(th, theme.Muted, "reading "+homeRel(b.want, m.opts.Home)+"…")
	case b.truncated || b.dir.Truncated:
		right = plain(th, theme.Warn, fmt.Sprintf("what compose sees: first %d entries", len(b.dir.Entries)))
	}
	w, h := m.w, lay.bodyRows
	if lay.wide {
		w, h = lay.mainW, lay.main
	}
	lines := append([]string{m.dirLine()}, m.pickerLines(w-4, h-3)...)
	out := box(th, title, right, lines, w, h, theme.Border)
	if lay.wide {
		out = joinCols(th, out, lay.mainW, m.dirCard(lay.sideW, lay.main), 1)
	}
	return out
}

// dirLine says what Compose would do with the directory on screen.
func (m Model) dirLine() string {
	th, b := m.th, m.browse
	if len(b.dir.Project) == 0 {
		return plain(th, theme.Muted, "No Compose file in this directory")
	}
	note := strings.Join(baseNames(b.dir.Project), " + ")
	if b.dir.HasDotEnv {
		note += " · .env"
	}
	if ig := b.dir.Ignored; len(ig) > 0 {
		note += " · ignores " + strings.Join(ig, ", ")
	}
	return m.zone("k:o", keycap(th, "o")+" "+th.Style(theme.Accent).Bold(true).Render("open this directory")) + "  " + plain(th, theme.Muted, note)
}

// pickerLines is what the picker draws, in our styles, with the selected row's surface to the edge.
func (m Model) pickerLines(width, height int) []string {
	th := m.th
	pk := m.browse.pk
	pk.Styles, pk.Cursor = pickerStyles(th), th.Cursor()
	pk.SetHeight(height)
	lines := strings.Split(strings.TrimRight(styledOnly(pk.View()), "\n"), "\n")
	sel := th.SelectedRow()
	for i, l := range lines {
		if plainLine := ansi.Strip(l); strings.HasPrefix(plainLine, th.Cursor()) { // the selected row, with its surface to the edge
			rest := strings.TrimPrefix(plainLine, th.Cursor())
			lines[i] = th.Style(theme.Accent).Inherit(sel).Render(th.Cursor()) + sel.Render(rest+strings.Repeat(" ", max(0, width-ansi.StringWidth(plainLine))))
		}
	}
	lines = lines[:min(len(lines), height)]
	for i, l := range lines {
		if strings.TrimSpace(ansi.Strip(l)) != "" {
			lines[i] = m.rowZone("f", i, l+strings.Repeat(" ", max(0, width-ansi.StringWidth(l)))) // the whole row is the target
		}
	}
	return lines
}

// styledOnly keeps the text and the colours (SGR) of s and drops every other control and escape sequence: a file
// name can hold any byte, and what the picker draws must not move the cursor, clear the screen or forge a zone.
func styledOnly(s string) string {
	var b strings.Builder
	var state byte
	for s != "" {
		seq, width, n, next := ansi.DecodeSequence(s, state, nil)
		state = next
		switch {
		case seq == "\n", width > 0, ansi.HasCsiPrefix(seq) && strings.HasSuffix(seq, "m"):
			b.WriteString(seq)
		}
		s = s[n:]
	}
	return b.String()
}

// dirCard says what `docker compose` would do in the directory.
func (m Model) dirCard(w, h int) []string {
	th := m.th
	b := m.browse
	cw := w - 4
	var lines []string
	if len(b.dir.Project) == 0 {
		lines = []string{plain(th, theme.Muted, "No Compose file in this directory."), "", plain(th, theme.Muted, "Enter opens a folder; on a .yaml file it opens that file.")}
	} else {
		lines = []string{pill(th, theme.OK, th.Glyph(theme.Healthy)+" Compose project"), ""}
		fields := []field{{"Compose picks", plain(th, theme.Accent, strings.Join(baseNames(b.dir.Project), " + "))}}
		fields = append(fields, field{".env", plain(th, theme.Sub, yesNo(b.dir.HasDotEnv))})
		if len(b.dir.Ignored) > 0 {
			fields = append(fields, field{"Ignored", plain(th, theme.Warn, strings.Join(b.dir.Ignored, ", "))})
		}
		lines = append(lines, fieldLines(th, fields, cw)...)
		lines = append(lines, "", m.zone("k:o", keycap(th, "o")+" "+plain(th, theme.Sub, "open this directory")))
		lines = append(lines, "", plain(th, theme.Muted, "Equivalent CLI"), "  "+plain(th, theme.Sub, "$ docker compose --project-directory "+shellQuote(homeRel(b.dir.Path, m.opts.Home))))
	}
	return box(th, th.Header().Render("directory"), plain(th, theme.Muted, "what compose sees"), lines, w, min(h, len(lines)+2), theme.Accent)
}

func baseNames(paths []string) []string {
	out := make([]string, len(paths))
	for i, p := range paths {
		out[i] = filepath.Base(p)
	}
	return out
}

// shellQuote quotes a path for display when a shell would split it.
func shellQuote(s string) string {
	if strings.ContainsAny(s, " \t'\"$&;|<>()`") {
		return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
	}
	return s
}

// resized gives the picker a new height and keeps its cursor in view: the picker only recomputes the
// bottom of its window, so the cursor is brought back by walking from the top to the entry it was on.
func (b browseState) resized(height int) browseState {
	name := filepath.Base(b.pk.HighlightedPath())
	b.pk.SetHeight(height)
	b.pk, _ = b.pk.Update(tea.WindowSizeMsg{})
	if b.pk.HighlightedPath() == "" || len(b.pk.KeyMap.GoToTop.Keys()) == 0 || len(b.pk.KeyMap.Down.Keys()) == 0 {
		return b
	}
	b.pk, _ = b.pk.Update(keyMsg(b.pk.KeyMap.GoToTop.Keys()[0]))
	for range maxWalk {
		if filepath.Base(b.pk.HighlightedPath()) == name {
			break
		}
		b.pk, _ = b.pk.Update(keyMsg(b.pk.KeyMap.Down.Keys()[0]))
	}
	return b
}

// maxWalk bounds the walk of resized.
const maxWalk = 1 << 20

// keyMsg is the key press of a one-rune key name.
func keyMsg(name string) tea.KeyPressMsg {
	r := []rune(name)
	return tea.KeyPressMsg{Code: r[0], Text: name}
}
