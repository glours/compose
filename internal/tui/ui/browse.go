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

	tea "charm.land/bubbletea/v2"

	cc "github.com/docker/compose/v5/internal/tui/composeclient"
	"github.com/docker/compose/v5/internal/tui/ui/theme"
)

// browseState is the directory browser. The directory is read by a Cmd; raw is
// kept so that toggling the hidden entries needs no I/O.
type browseState struct {
	dir       cc.Dir
	raw       []cc.RawEntry
	truncated bool
	hidden    bool
	cur       cursor
	// gen numbers the reads; the answer of a directory we have left is dropped.
	gen int
	// want is the directory being read.
	want    string
	loading bool
	// select is the entry to put the cursor on once the directory is read.
	selectName string
}

// browseRow is a line of the browser: the "open this directory" row or an entry.
type browseRow struct {
	// This is the synthetic first row of a directory that holds a project.
	This  bool
	Entry cc.DirEntry
}

func (b browseState) rows() []browseRow {
	var out []browseRow
	if len(b.dir.Project) > 0 {
		out = append(out, browseRow{This: true})
	}
	for _, e := range b.dir.Entries {
		out = append(out, browseRow{Entry: e})
	}
	return out
}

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
	m.browse = browseState{gen: m.browse.gen} // the numbering never goes back: an old answer stays stale
	m.stack = append(slices.Clone(m.stack), viewBrowse)
	return m.loadDir(m.browseStart(), "")
}

// loadDir asks for a directory; the browser keeps showing the previous one until it arrives.
func (m Model) loadDir(path, selectName string) (Model, tea.Cmd) {
	m.browse.gen++
	m.browse.want, m.browse.loading, m.browse.selectName = path, true, selectName
	return m, readDirCmd(m.client, m.subs, m.browse.gen, path)
}

func (m Model) onDir(msg dirMsg) (Model, tea.Cmd) {
	b := &m.browse
	if msg.gen != b.gen || msg.path != b.want || m.view() != viewBrowse {
		return m, nil
	}
	b.loading = false
	if msg.err != nil {
		if b.dir.Path == "" {
			// the first directory cannot be read: climb until one can
			if parent := filepath.Dir(msg.path); parent != msg.path {
				return m.loadDir(parent, filepath.Base(msg.path))
			}
		}
		return m.setFlash(flashError, fmt.Sprintf("cannot open %s: %s", homeRel(msg.path, m.opts.Home), firstLine(msg.err.Error())), ""), nil
	}
	b.raw, b.truncated = msg.raw, msg.truncated
	b.dir = cc.BuildDir(msg.path, msg.raw, b.hidden, msg.truncated)
	b.cur = cursor{}
	if i := slices.IndexFunc(b.rows(), func(r browseRow) bool { return !r.This && r.Entry.Name == b.selectName }); i >= 0 && b.selectName != "" {
		b.cur.Row = i
	}
	b.cur = b.cur.clamp(len(b.rows()), m.tableHeight())
	return m, nil
}

func (m Model) browseAction(id actionID) (Model, tea.Cmd, bool) {
	b := &m.browse
	rows := b.rows()
	var moved bool
	if b.cur, moved = moveCursor(b.cur, id, len(rows), m.tableHeight()); moved {
		return m, nil, true
	}
	switch id {
	case actBack:
		m.stack = slices.Clone(m.stack[:len(m.stack)-1])
		m.browse.gen++ // an answer still in flight is stale
		m.openSeq++
		if strings.HasPrefix(m.flash.Text, "opening ") {
			m.flash = flash{}
		}
	case actParent:
		if b.dir.Parent == "" {
			return m, nil, true
		}
		next, cmd := m.loadDir(b.dir.Parent, filepath.Base(b.dir.Path))
		return next, cmd, true
	case actHome:
		if m.opts.Home == "" {
			return m, nil, true
		}
		next, cmd := m.loadDir(m.opts.Home, "")
		return next, cmd, true
	case actHidden:
		b.hidden = !b.hidden
		keep := ""
		if b.cur.Row < len(rows) && !rows[b.cur.Row].This {
			keep = rows[b.cur.Row].Entry.Name
		}
		b.dir = cc.BuildDir(b.dir.Path, b.raw, b.hidden, b.truncated)
		b.cur = cursor{}
		if i := slices.IndexFunc(b.rows(), func(r browseRow) bool { return !r.This && r.Entry.Name == keep }); i >= 0 && keep != "" {
			b.cur.Row = i
		}
		b.cur = b.cur.clamp(len(b.rows()), m.tableHeight())
	case actOpen:
		if b.cur.Row >= len(rows) {
			return m, nil, true
		}
		next, cmd := m.openRow(rows[b.cur.Row])
		return next, cmd, true
	default:
		return m, nil, false
	}
	return m, nil, true
}

// openRow acts on a row: enter a directory, or load the project.
func (m Model) openRow(r browseRow) (Model, tea.Cmd) {
	dir := m.browse.dir.Path
	switch {
	case r.This, r.Entry.Kind == cc.EntryCompose && m.isDefaultFile(r.Entry.Name):
		return m.openTarget(cc.OpenTarget{Dir: dir})
	case r.Entry.Kind == cc.EntryDir:
		return m.loadDir(filepath.Join(dir, r.Entry.Name), "")
	default:
		f := filepath.Join(dir, r.Entry.Name)
		return m.openTarget(cc.OpenTarget{Dir: dir, Files: []string{f}})
	}
}

// isDefaultFile is whether name is the compose file `docker compose` picks in the directory.
func (m Model) isDefaultFile(name string) bool {
	p := m.browse.dir.Project
	return len(p) > 0 && filepath.Base(p[0]) == name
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

// browseBody is the framed listing of the directory and, on a wide screen,
// a card on what Compose would do with it.
func (m Model) browseBody(lay layout) []string {
	th := m.th
	b := m.browse
	title := th.Header().Render("open") + plain(th, theme.Muted, " · ") + plain(th, theme.Sub, ellipsizePath(homeRel(b.dir.Path, m.opts.Home), max(10, m.w/2)))
	var right string
	switch {
	case b.loading:
		right = plain(th, theme.Muted, "reading "+homeRel(b.want, m.opts.Home)+"…")
	case b.truncated || b.dir.Truncated:
		right = plain(th, theme.Warn, fmt.Sprintf("list cut at %d entries", len(b.dir.Entries)))
	}
	cols := []column{{Title: "NAME"}, {Title: "", Priority: 1, Flex: true}}
	rows := make([]row, 0, len(b.rows()))
	for _, r := range b.rows() {
		rows = append(rows, m.browseRowCells(r))
	}
	w, h := m.w, lay.bodyRows
	if lay.wide {
		w, h = lay.mainW, lay.main
	}
	table := renderTable(th, cols, rows, b.cur, w-4, h-2)
	if len(rows) == 0 && !b.loading {
		table = append(table[:min(len(table), 1)], "  "+plain(th, theme.Muted, "empty directory (. shows hidden entries)"))
	}
	out := box(th, title, right, table, w, h, theme.Border)
	if lay.wide {
		out = joinCols(th, out, lay.mainW, m.dirCard(lay.sideW, lay.main), 1)
	}
	return out
}

// dirCard says what `docker compose` would do in the directory.
func (m Model) dirCard(w, h int) []string {
	th := m.th
	b := m.browse
	cw := w - 4
	var lines []string
	if len(b.dir.Project) == 0 {
		lines = []string{plain(th, theme.Muted, "No Compose file in this directory."), "", plain(th, theme.Muted, "Enter opens a folder; on a Compose file it opens that project.")}
	} else {
		lines = []string{pill(th, theme.OK, th.Glyph(theme.Healthy)+" Compose project"), ""}
		fields := []field{{"Compose picks", plain(th, theme.Accent, strings.Join(baseNames(b.dir.Project), " + "))}}
		fields = append(fields, field{".env", plain(th, theme.Sub, yesNo(b.dir.HasDotEnv))})
		if len(b.dir.Ignored) > 0 {
			fields = append(fields, field{"Ignored", plain(th, theme.Warn, strings.Join(b.dir.Ignored, ", "))})
		}
		lines = append(lines, fieldLines(th, fields, cw)...)
		lines = append(lines, "", plain(th, theme.Muted, "Equivalent CLI"), "  "+plain(th, theme.Sub, "$ docker compose --project-directory "+shellQuote(homeRel(b.dir.Path, m.opts.Home))))
	}
	return box(th, th.Header().Render("directory"), plain(th, theme.Muted, "what compose sees"), lines, w, min(h, len(lines)+2), theme.Accent)
}

func (m Model) browseRowCells(r browseRow) row {
	if r.This {
		note := strings.Join(baseNames(m.browse.dir.Project), " + ")
		if m.browse.dir.HasDotEnv {
			note += " · .env"
		}
		if ig := m.browse.dir.Ignored; len(ig) > 0 {
			note += " · ignores " + strings.Join(ig, ", ")
		}
		return row{Cells: []cell{{Text: "▶ open this directory", Tok: theme.Accent, Bold: true}, {Text: note, Tok: theme.Muted}}}
	}
	e := r.Entry
	name, tok, note, bold := e.Name, theme.Plain, "", false
	switch e.Kind {
	case cc.EntryDir:
		name += "/"
		bold = true
	case cc.EntryCompose:
		tok, note, bold = theme.Accent, "Compose file", true
		if !m.isDefaultFile(e.Name) {
			note = "Compose file (not the default: this file only)"
		}
	case cc.EntryOverride:
		tok, note = theme.Accent, "override"
	case cc.EntryYAML:
		note = "open this file only"
	}
	switch {
	case e.Broken:
		tok, note = theme.Error, "broken link"
	case e.Symlink:
		name = strings.TrimSuffix(name, "/") + "@"
		note = "link"
	}
	return row{Cells: []cell{{Text: name, Tok: tok, Bold: bold}, {Text: note, Tok: theme.Muted}}}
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
