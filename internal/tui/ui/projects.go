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

	"github.com/charmbracelet/x/ansi"

	cc "github.com/docker/compose/v5/internal/tui/composeclient"
	"github.com/docker/compose/v5/internal/tui/ui/theme"
)

// projectRow is one line of the projects list.
type projectRow struct {
	Stack cc.Stack
	// Cwd marks the project of the working directory.
	Cwd bool
	// Opened marks a project the user opened from the file browser.
	Opened bool
	// Model is the loaded project when we have it: opening the row must not reload it.
	Model *cc.Project
}

// projectRows merges the engine's projects with the working directory's one
// (pinned first) and the projects opened by hand.
func (m Model) projectRows() []projectRow {
	byName := map[string]int{}
	var rows []projectRow
	for _, s := range m.stacks {
		byName[s.Name] = len(rows)
		rows = append(rows, projectRow{Stack: s})
	}
	attach := func(p cc.Project, cwd bool) {
		i, ok := byName[p.Name]
		if !ok {
			i = len(rows)
			byName[p.Name] = i
			rows = append(rows, projectRow{Stack: cc.Stack{Name: p.Name, ConfigFiles: p.ConfigFiles}})
		}
		rows[i].Model = &p
		rows[i].Cwd = rows[i].Cwd || cwd
		rows[i].Opened = rows[i].Opened || !cwd
		if len(rows[i].Stack.ConfigFiles) == 0 {
			rows[i].Stack.ConfigFiles = p.ConfigFiles
		}
	}
	for _, p := range m.opened {
		attach(p, false)
	}
	if m.cwd != nil {
		attach(*m.cwd, true)
	}
	slices.SortStableFunc(rows, func(a, b projectRow) int {
		switch {
		case a.Cwd != b.Cwd:
			if a.Cwd {
				return -1
			}
			return 1
		default:
			return strings.Compare(a.Stack.Name, b.Stack.Name)
		}
	})
	return rows
}

// projectsTable is the list of projects.
func (m Model) projectsTable(width, height int) []string {
	prows := m.projectRows()
	cols := []column{
		{Title: "PROJECT"},
		{Title: "STATUS", Priority: 1},
		{Title: "DIRECTORY", Priority: 2, Flex: true, Shrink: ellipsizePath},
		{Title: "FILES", Priority: 3},
	}
	rows := make([]row, len(prows))
	for i, pr := range prows {
		kind, text := stackState(pr.Stack.Status)
		dir, names := splitFiles(pr.Stack.ConfigFiles, m.opts.Home)
		rows[i] = row{Cells: []cell{
			{Text: pr.Stack.Name + projectTag(pr), Tok: theme.Plain, Bold: true},
			m.projectStateCell(pr.Stack.Name, kind, text),
			{Text: dash(dir), Tok: theme.Sub},
			{Text: filesSummary(names, 40), Tok: theme.Muted},
		}}
	}
	return renderTable(m.th, cols, rows, m.projCur, width, height, tableZones{row: func(i int, s string) string { return m.rowZone("p", i, s) }})
}

// projectsBody is the whole body of the projects view.
func (m Model) projectsBody(lay layout) []string {
	if len(m.projectRows()) == 0 {
		return m.emptyProjects(lay.bodyRows)
	}
	if !lay.wide {
		return m.projectsCompact(lay)
	}
	out := m.projectHero(m.w)
	left := box(m.th, m.th.Header().Render("projects"), m.totalsTitle(), m.projectsTable(lay.mainW-4, lay.main-2), lay.mainW, lay.main, theme.Border)
	out = append(out, joinCols(m.th, left, lay.mainW, m.projectCard(lay.sideW, lay.main), 1)...)
	if lay.panel > 0 {
		out = append(out, m.projectServicesPanel(m.w, lay.panel)...)
	}
	return out
}

// projectsCompact is one box with the list and, under it, a line on the selected project.
func (m Model) projectsCompact(lay layout) []string {
	inner := lay.bodyRows - 2
	lines := m.projectsTable(m.w-4, inner-1)
	lines = append(lines[:min(len(lines), inner-1)], make([]string, max(0, inner-1-len(lines)))...)
	// room left under the list shows what the selected project is made of
	detail := m.compactDetail(m.w - 4)
	if spare := inner - 1 - len(m.projectsTable(m.w-4, inner-1)); spare >= 4 {
		d := m.projectBrief(m.w-4, spare)
		copy(lines[inner-1-len(d):], d)
		detail = "" // the brief says it already
	}
	lines = append(lines, detail)
	return box(m.th, m.th.Header().Render("projects"), "", lines, m.w, lay.bodyRows, theme.Border)
}

// emptyProjects tells what to do when there is nothing to list.
func (m Model) emptyProjects(h int) []string {
	th := m.th
	var lines []string
	tone := theme.Accent
	switch {
	case !m.stacksLoaded || !m.cwdResolved:
		tone = theme.Border
		lines = []string{plain(th, theme.Muted, "◌ Loading projects…")}
		if th.ASCII {
			lines[0] = plain(th, theme.Muted, "Loading projects...")
		}
	default:
		lines = []string{
			th.Header().Render("No Compose project found."),
			plain(th, theme.Muted, "Nothing in "+homeRel(m.opts.StartDir, m.opts.Home)+" and no project on "+m.contextName()+"."),
			"",
		}
		for _, b := range viewBindings(viewProjects, m.opts.ReadOnly) {
			if b.Cap != "" && b.Prio == 1 && b.ID != actOpen && b.ID != actDown {
				lines = append(lines, keycap(th, b.Cap)+" "+plain(th, theme.Sub, b.Label))
			}
		}
	}
	return centeredCard(th, th.Header().Render("projects"), lines, tone, m.w, h)
}

// centeredCard puts a card with the lines in the middle of a w × h area.
func centeredCard(th theme.Theme, title string, lines []string, tone theme.Token, w, h int) []string {
	cw := 24
	for _, l := range lines {
		cw = max(cw, ansi.StringWidth(l)+4)
	}
	cw = min(cw, w)
	ch := min(len(lines)+2, h)
	card := box(th, title, "", lines, cw, ch, tone)
	out := make([]string, 0, h)
	for range max(0, (h-ch)/3) {
		out = append(out, "")
	}
	for _, l := range card {
		out = append(out, strings.Repeat(" ", max(0, (w-cw)/2))+l)
	}
	return out
}

func (m Model) contextName() string {
	if c := m.engine.info.Context; c != "" {
		return "context " + c
	}
	return "this engine"
}

// compactDetail is the one-line version of the details, for small screens.
func (m Model) compactDetail(width int) string {
	rows := m.projectRows()
	if m.projCur.Row >= len(rows) || len(rows[m.projCur.Row].Stack.ConfigFiles) == 0 {
		return ""
	}
	dir, names := splitFiles(rows[m.projCur.Row].Stack.ConfigFiles, m.opts.Home)
	files := filesSummary(names, width/2)
	text := ellipsizePath(dir, max(8, width-ansi.StringWidth(files)-2)) + "  " + files
	return m.th.Style(theme.Muted).Render(ansi.Truncate(text, width, "…"))
}

// selectedRow is the project under the cursor.
func (m Model) selectedRow() (projectRow, bool) {
	rows := m.projectRows()
	if m.projCur.Row >= len(rows) {
		return projectRow{}, false
	}
	return rows[m.projCur.Row], true
}

// selectedServices is the number of services of the selected project, when its model is known.
func (m Model) selectedServices() int {
	if r, ok := m.selectedRow(); ok && r.Model != nil {
		return len(r.Model.Services)
	}
	return 0
}

// stackCounts reads the containers of a status like "running(2), exited(1)" by kind.
func stackCounts(status string) []barSeg {
	by := map[theme.Kind]int{}
	for _, mt := range stateCount.FindAllStringSubmatch(status, -1) {
		n, _ := strconv.Atoi(mt[2])
		k := theme.Stopped
		switch mt[1] {
		case "running":
			k = theme.Running
		case "restarting":
			k = theme.Restarting
		case "paused":
			k = theme.Paused
		case "dead":
			k = theme.Failed
		}
		by[k] += n
	}
	var out []barSeg
	for _, k := range []theme.Kind{theme.Running, theme.Restarting, theme.Paused, theme.Stopped, theme.Failed} {
		if by[k] > 0 {
			out = append(out, barSeg{Kind: k, N: by[k]})
		}
	}
	return out
}

// totals sums the containers of every project by kind.
func (m Model) totals() []barSeg {
	sum := map[theme.Kind]int{}
	for _, r := range m.projectRows() {
		for _, s := range stackCounts(r.Stack.Status) {
			sum[s.Kind] += s.N
		}
	}
	var out []barSeg
	for _, k := range []theme.Kind{theme.Running, theme.Restarting, theme.Paused, theme.Stopped, theme.Failed} {
		if sum[k] > 0 {
			out = append(out, barSeg{Kind: k, N: sum[k]})
		}
	}
	return out
}

func kindCount(segs []barSeg, kinds ...theme.Kind) int {
	n := 0
	for _, s := range segs {
		if slices.Contains(kinds, s.Kind) {
			n += s.N
		}
	}
	return n
}

// totalsTitle is the summary in the border of the list: the hero numbers without a row.
func (m Model) totalsTitle() string {
	t := m.totals()
	var parts []string
	for _, s := range t {
		parts = append(parts, plain(m.th, s.Kind.Token(), fmt.Sprintf("%s %d %s", m.th.Glyph(s.Kind), s.N, kindName[s.Kind])))
	}
	return strings.Join(parts, plain(m.th, theme.Muted, " · "))
}

// projectHero is the row of summary cards above the list.
func (m Model) projectHero(w int) []string {
	th := m.th
	t := m.totals()
	cw := (w - 3) / 4
	big := func(tok theme.Token, n int, label string) string {
		return th.Style(tok).Bold(true).Render(strconv.Itoa(n)) + " " + plain(th, theme.Sub, label)
	}
	n := len(m.projectRows())
	up, stopped := kindCount(t, theme.Running), kindCount(t, theme.Stopped, theme.Paused)
	bad := kindCount(t, theme.Failed, theme.Restarting)
	attention := big(theme.OK, 0, "all containers fine")
	if bad+stopped > 0 {
		tok := theme.Warn
		if bad > 0 {
			tok = theme.Error
		}
		attention = big(tok, bad+stopped, "stopped or failing")
	}
	engine := plain(th, theme.Sub, firstNonEmpty(m.engine.info.Context, "engine"))
	if v := m.engine.info.Version; v != "" {
		engine += plain(th, theme.Muted, "  "+v)
	}
	sub := plain(th, theme.Muted, firstNonEmpty(m.engine.info.Host, "-"))
	cards := [][2]string{
		{"projects", big(theme.Accent, n, plural(n, "project")) + "\n" + stateBar(th, t, cw-4)},
		{"running", big(theme.OK, up, "containers up") + "\n" + plain(th, theme.Muted, fmt.Sprintf("in %d %s", m.projectsWith(theme.Running), plural(m.projectsWith(theme.Running), "project")))},
		{"attention", attention + "\n" + plain(th, theme.Muted, "stopped, paused, restarting, failed")},
		{"engine", engine + "\n" + sub},
	}
	var out []string
	for i, c := range cards {
		width := cw
		if i == len(cards)-1 {
			width = w - 3*(cw+1)
		}
		out = joinColsStr(out, box(th, plain(th, theme.Sub, c[0]), "", strings.Split(c[1], "\n"), width, heroRows, theme.Border), i)
	}
	return out
}

func (m Model) projectsWith(k theme.Kind) int {
	n := 0
	for _, r := range m.projectRows() {
		if kindCount(stackCounts(r.Stack.Status), k) > 0 {
			n++
		}
	}
	return n
}

func firstNonEmpty(ss ...string) string {
	for _, s := range ss {
		if s != "" {
			return s
		}
	}
	return ""
}

// joinColsStr appends card to the row of cards, one cell apart (the first card starts the row).
func joinColsStr(row, card []string, i int) []string {
	if i == 0 {
		return card
	}
	for r := range row {
		row[r] += " " + card[r]
	}
	return row
}

// projectCard describes the selected project: its state, where it lives and what it is made of.
func (m Model) projectCard(w, h int) []string {
	th := m.th
	r, ok := m.selectedRow()
	if !ok {
		return box(th, th.Header().Render("project"), "", nil, w, h, theme.Border)
	}
	cw := w - 4
	title := th.Header().Render(r.Stack.Name) + plain(th, theme.Muted, projectTag(r))
	if r.Model != nil && r.Model.LoadErr != nil { // what is wrong first, in full
		lines := []string{pill(th, theme.Error, th.Glyph(theme.Failed)+" invalid compose file"), ""}
		lines = append(lines, invalidLines(th, *r.Model.LoadErr, m.opts.Home)...)
		lines = append(lines, "", plain(th, theme.Muted, "Fix the file and save: the TUI loads it again by itself."))
		return box(th, title, plain(th, theme.Muted, "project"), lines, w, h, theme.Error)
	}
	kind, text := stackState(r.Stack.Status)
	lines := []string{pill(th, kind.Token(), th.Glyph(kind)+" "+text), stateBar(th, stackCounts(r.Stack.Status), cw), ""}
	dir, names := splitFiles(r.Stack.ConfigFiles, m.opts.Home)
	source := "engine (running containers)"
	switch {
	case r.Cwd:
		source = "working directory"
	case r.Opened:
		source = "opened from the file browser"
	}
	fields := []field{{"Directory", plain(th, theme.Sub, dash(dir))}, {"Source", plain(th, theme.Sub, source)}}
	for i, n := range names {
		label := ""
		if i == 0 {
			label = "Files"
		}
		fields = append(fields, field{label, plain(th, theme.Accent, n)})
	}
	if len(names) == 0 {
		fields = append(fields, field{"Files", plain(th, theme.Muted, "no configuration file recorded")})
	}
	if r.Model != nil {
		fields = append(fields, field{"Services", plain(th, theme.Sub, strconv.Itoa(len(r.Model.Services)))})
	}
	lines = append(lines, fieldLines(th, fields, cw)...)
	lines = append(lines, "")
	for _, b := range viewBindings(viewProjects, m.opts.ReadOnly) {
		if b.Group == groupAct && b.Cap != "" && b.Prio == 1 {
			lines = append(lines, keycap(th, b.Cap)+" "+plain(th, theme.Sub, b.Label))
		}
	}
	return box(th, title, plain(th, theme.Muted, "project"), lines, w, h, theme.Accent)
}

// projectServicesPanel lists the services of the selected project, when its model is known.
func (m Model) projectServicesPanel(w, h int) []string {
	th := m.th
	r, ok := m.selectedRow()
	title := th.Header().Render("services")
	if !ok {
		return box(th, title, "", nil, w, h, theme.Border)
	}
	title += plain(th, theme.Muted, " · "+r.Stack.Name)
	if r.Model == nil {
		lines := []string{plain(th, theme.Muted, "The services of "+r.Stack.Name+" are known once it is open: "), keycap(th, "enter") + " " + plain(th, theme.Sub, "open it")}
		return box(th, title, "", lines, w, h, theme.Border)
	}
	cols := []column{{Title: "SERVICE"}, {Title: "REPLICAS", Priority: 3}, {Title: "PORTS", Priority: 2}, {Title: "DEPENDS ON", Priority: 1, Flex: true}, {Title: "CHECKS", Priority: 4}}
	rows := make([]row, 0, len(r.Model.Services))
	for i, s := range r.Model.Services {
		var checks []string
		if s.HasHealthcheck {
			checks = append(checks, "healthcheck")
		}
		if s.HasWatch {
			checks = append(checks, "watch")
		}
		rows = append(rows, row{Cells: []cell{
			{Text: s.Name, Fg: th.P().Svc[i%8], Bold: true},
			{Text: "×" + strconv.Itoa(max(1, s.Replicas)), Tok: theme.Sub},
			{Text: dash(strings.Join(s.Ports, ",")), Tok: theme.Sub},
			{Text: dash(strings.Join(s.DependsOn, ", ")), Tok: theme.Muted},
			{Text: dash(strings.Join(checks, ", ")), Tok: theme.Muted},
		}})
	}
	return box(th, title, plain(th, theme.Muted, fmt.Sprintf("%d from the Compose model", len(rows))), renderTable(th, cols, rows, cursor{Row: -1}, w-4, h-2, tableZones{}), w, h, theme.Border)
}

func projectTag(r projectRow) string {
	switch {
	case r.Cwd:
		return " (cwd)"
	case r.Opened:
		return " (opened)"
	}
	return ""
}

// projectBrief is the selected project in a few lines, for the room under a short list.
func (m Model) projectBrief(w, rows int) []string {
	th := m.th
	r, ok := m.selectedRow()
	if !ok {
		return nil
	}
	kind, text := stackState(r.Stack.Status)
	dir, names := splitFiles(r.Stack.ConfigFiles, m.opts.Home)
	out := []string{
		plain(th, theme.Faint, strings.Repeat(th.Sym().Rule, w)),
		th.Header().Render(r.Stack.Name) + plain(th, theme.Muted, projectTag(r)) + "  " + plain(th, kind.Token(), th.Glyph(kind)+" "+text),
	}
	out = append(out, fieldLines(th, []field{{"Directory", plain(th, theme.Sub, dash(dir))}, {"Files", plain(th, theme.Accent, strings.Join(names, ", "))}}, w)...)
	if r.Model != nil && r.Model.LoadErr != nil {
		out = append(out, plain(th, theme.Error, th.Glyph(theme.Failed)+" "+invalidSummary(*r.Model.LoadErr, m.opts.Home)))
	}
	if r.Model != nil && r.Model.LoadErr == nil {
		var svc []string
		for i, s := range r.Model.Services {
			svc = append(svc, th.ServiceHue(i).Render(s.Name))
		}
		out = append(out, fieldLines(th, []field{{"Services", strings.Join(svc, " ")}}, w)...)
	}
	return out[:min(len(out), rows)]
}

// projectStateCell is the state of a project, or what an operation is doing to it.
func (m Model) projectStateCell(name string, kind theme.Kind, text string) cell {
	if p, ok := m.projectNamed(name); ok && p.LoadErr != nil {
		return cell{Text: m.th.Glyph(theme.Failed) + " invalid compose file", Tok: theme.Error}
	}
	for _, o := range m.ops {
		if !o.Done && o.Action.Project == name {
			return cell{Text: m.th.Glyph(theme.Starting) + " " + o.label() + "…", Tok: theme.Warn}
		}
	}
	return cell{Text: m.th.Glyph(kind) + " " + text, Tok: kind.Token()}
}
