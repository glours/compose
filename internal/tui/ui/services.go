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
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"

	cc "github.com/docker/compose/v5/internal/tui/composeclient"
	"github.com/docker/compose/v5/internal/tui/ui/theme"
)

// serviceRow is one line of the services table: a service with its containers rolled up.
type serviceRow struct {
	Name       string
	Kind       theme.Kind
	State      string
	Health     string
	Running    int
	Desired    int
	Ports      []string
	Image      string
	Containers []cc.Container
}

// severity orders statuses from least to most worrying, to roll replicas up.
func severity(k theme.Kind) int {
	switch k {
	case theme.Failed:
		return 6
	case theme.Restarting:
		return 5
	case theme.Starting:
		return 4
	case theme.Paused:
		return 3
	case theme.Stopped:
		return 2
	case theme.Running, theme.Healthy:
		return 1
	default:
		return 0
	}
}

// serviceRows rolls the containers up per service, in alphabetical order. The
// model's services come first so the table has its rows before any container exists.
func (m Model) serviceRows() []serviceRow {
	byName := map[string]*serviceRow{}
	var names []string
	add := func(name string) *serviceRow {
		if r, ok := byName[name]; ok {
			return r
		}
		byName[name] = &serviceRow{Name: name, Kind: theme.NotCreated}
		names = append(names, name)
		return byName[name]
	}
	for _, s := range m.project.Services {
		r := add(s.Name)
		r.Desired, r.Ports = s.Replicas, s.Ports
	}
	for _, c := range m.containers {
		if c.OneOff || c.Service == "" {
			continue
		}
		r := add(c.Service)
		r.Containers = append(r.Containers, c)
	}
	slices.Sort(names)
	rows := make([]serviceRow, 0, len(names))
	for _, n := range names {
		r := byName[n]
		r.rollUp()
		rows = append(rows, *r)
	}
	return rows
}

func (r *serviceRow) rollUp() {
	r.Desired = max(r.Desired, len(r.Containers))
	if len(r.Containers) == 0 {
		r.State = "not created"
		return
	}
	worst := -1
	for _, c := range r.Containers {
		k := theme.Classify(c.State, c.Health, c.ExitCode)
		if c.State == cc.StateRunning || c.State == cc.StateRestarting {
			r.Running++
		}
		if sev := severity(k); sev > worst {
			worst, r.Kind, r.State, r.Health = sev, k, c.State, c.Health
		}
		if r.Image == "" {
			r.Image = c.Image
		}
		if len(r.Ports) == 0 {
			r.Ports = c.Ports
		}
	}
}

func (m Model) servicesTable(width, height int) []string {
	cols := []column{
		{Title: "SERVICE"},
		{Title: "STATE"},
		{Title: "HEALTH", Priority: 1},
		{Title: "REPL", Priority: 2},
		{Title: "PORTS", Priority: 3},
		{Title: "IMAGE", Priority: 4},
	}
	rows := m.serviceRows()
	out := make([]row, len(rows))
	for i, s := range rows {
		state, health := s.State, s.Health
		if !m.loaded {
			state = "…"
		}
		if health == "" {
			health = "-"
		}
		tok, glyphKind := s.Kind.Token(), s.Kind
		if bk, text, ok := m.opBadge(s.Name); ok { // an operation is working on it: say what
			tok, glyphKind, state = bk.Token(), bk, text
		}
		out[i] = row{Cells: []cell{
			{Text: s.Name, Fg: m.th.P().Svc[i%8], Bold: true},
			{Text: m.th.Glyph(glyphKind) + " " + state, Tok: tok},
			{Text: health, Tok: healthToken(s.Health)},
			{Text: fmt.Sprintf("%d/%d", s.Running, s.Desired), Tok: theme.Sub},
			{Text: dash(strings.Join(s.Ports, ",")), Tok: theme.Sub},
			{Text: dash(s.Image), Tok: theme.Muted},
		}}
	}
	return renderTable(m.th, cols, out, m.svcCur, width, height)
}

// servicesBody is the whole body of the services view.
func (m Model) servicesBody(lay layout) []string {
	th := m.th
	var right []string
	switch {
	case m.project.LabelOnly:
		right = append(right, "label-only")
	case len(m.project.ConfigFiles) > 0:
		_, names := splitFiles(m.project.ConfigFiles, m.opts.Home)
		right = append(right, filesSummary(names, 40))
	}
	if m.stale {
		right = append(right, "stale")
	}
	title := th.Header().Render("services") + plain(th, theme.Muted, " · "+m.project.Name)
	rt := plain(th, theme.Muted, strings.Join(right, " · "))
	if !lay.wide {
		inner := lay.bodyRows - 2
		lines := m.servicesTable(m.w-4, inner)
		// room left under a short list shows what the selected service is made of
		if spare := inner - len(lines); spare >= 4 {
			lines = append(lines, make([]string, spare-len(m.serviceBrief(m.w-4, spare)))...)
			lines = append(lines, m.serviceBrief(m.w-4, spare)...)
		}
		return box(th, title, rt, lines, m.w, lay.bodyRows, theme.Border)
	}
	left := box(th, title, rt, m.servicesTable(lay.mainW-4, lay.main-2), lay.mainW, lay.main, theme.Border)
	out := joinCols(th, left, lay.mainW, m.serviceCard(lay.sideW, lay.main), 1)
	if lay.panel > 0 {
		out = append(out, m.activityPanel(m.w, lay.panel)...)
	}
	return out
}

// serviceCard describes the selected service from the model and its containers.
func (m Model) serviceCard(w, h int) []string {
	th := m.th
	r, ok := m.selectedService()
	idx := m.svcCur.Row
	if !ok {
		return box(th, th.Header().Render("service"), "", nil, w, h, theme.Border)
	}
	cw := w - 4
	lines := []string{pill(th, r.Kind.Token(), th.Glyph(r.Kind)+" "+r.State)}
	if r.Health != "" && r.Health != cc.HealthNone {
		lines[0] += " " + pill(th, healthToken(r.Health), r.Health)
	}
	lines = append(lines, "")
	var spec cc.ServiceSpec
	for _, s := range m.project.Services {
		if s.Name == r.Name {
			spec = s
		}
	}
	fields := []field{
		{"Replicas", plain(th, theme.Sub, fmt.Sprintf("%d running of %d", r.Running, r.Desired))},
		{"Ports", plain(th, theme.Sub, dash(strings.Join(r.Ports, ", ")))},
		{"Image", plain(th, theme.Sub, dash(r.Image))},
		{"Healthcheck", plain(th, theme.Sub, yesNo(spec.HasHealthcheck))},
		{"Watch", plain(th, theme.Sub, yesNo(spec.HasWatch))},
	}
	lines = append(lines, fieldLines(th, fields, cw)...)
	if len(spec.DependsOn) > 0 {
		lines = append(lines, "", plain(th, theme.Muted, "Depends on"))
		byName := map[string]serviceRow{}
		for _, s := range m.serviceRows() {
			byName[s.Name] = s
		}
		for _, d := range spec.DependsOn {
			lines = append(lines, "  "+th.Mark(byName[d].Kind)+" "+plain(th, theme.Plain, d)+" "+plain(th, theme.Muted, byName[d].State))
		}
	}
	if len(r.Containers) > 0 {
		lines = append(lines, "", plain(th, theme.Muted, "Containers"))
		for _, c := range r.Containers {
			k := theme.Classify(c.State, c.Health, c.ExitCode)
			text := c.State
			if c.State == cc.StateExited {
				text += fmt.Sprintf(" (%d)", c.ExitCode)
			}
			lines = append(lines, "  "+th.Mark(k)+" "+strings.TrimPrefix(c.Name, m.project.Name+"-")+" "+plain(th, theme.Muted, text))
		}
	}
	title := th.ServiceHue(idx).Bold(true).Render(r.Name)
	return box(th, title, plain(th, theme.Muted, "service"), lines, w, h, theme.Accent)
}

// serviceBrief is the selected service in a few lines, for the room under a short list.
func (m Model) serviceBrief(w, rows int) []string {
	th := m.th
	r, ok := m.selectedService()
	if !ok {
		return nil
	}
	var spec cc.ServiceSpec
	for _, s := range m.project.Services {
		if s.Name == r.Name {
			spec = s
		}
	}
	out := []string{
		plain(th, theme.Faint, strings.Repeat(th.Sym().Rule, w)),
		th.ServiceHue(m.svcCur.Row).Bold(true).Render(r.Name) + "  " + plain(th, r.Kind.Token(), th.Glyph(r.Kind)+" "+r.State),
	}
	fields := []field{{"Image", plain(th, theme.Sub, dash(r.Image))}, {"Ports", plain(th, theme.Sub, dash(strings.Join(r.Ports, ", ")))}}
	if len(spec.DependsOn) > 0 {
		fields = append(fields, field{"Depends on", plain(th, theme.Sub, strings.Join(spec.DependsOn, ", "))})
	}
	out = append(out, fieldLines(th, fields, w)...)
	return out[:min(len(out), rows)]
}

func yesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

// activityPanel is what happened lately: container events and operations.
func (m Model) activityPanel(w, h int) []string {
	th := m.th
	n := max(0, h-2)
	var lines []string
	for _, a := range m.activity[max(0, len(m.activity)-n):] {
		lines = append(lines, plain(th, theme.Muted, a.At.Format("15:04:05"))+"  "+th.Mark(a.Kind)+" "+th.Header().Render(padRight(a.Subject, 10))+" "+plain(th, theme.Sub, a.Text))
	}
	if len(lines) == 0 {
		lines = []string{plain(th, theme.Muted, "Nothing yet: container events and the operations you run show up here.")}
	}
	return box(th, th.Header().Render("activity"), plain(th, theme.Muted, "events and operations"), lines, w, h, theme.Border)
}

func padRight(s string, w int) string {
	return s + strings.Repeat(" ", max(0, w-ansi.StringWidth(s)))
}

func healthToken(h string) theme.Token {
	switch h {
	case cc.HealthHealthy:
		return theme.OK
	case cc.HealthUnhealthy:
		return theme.Error
	case cc.HealthStarting:
		return theme.Warn
	default:
		return theme.Muted
	}
}

func dash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

// applyEvents folds container events into a copy of the container list: the
// optimistic half of the reconciliation, the other half being the debounced listing.
func applyEvents(cs []cc.Container, evs []cc.Event) []cc.Container {
	out := slices.Clone(cs)
	for _, e := range evs {
		i := slices.IndexFunc(out, func(c cc.Container) bool { return c.ID == e.ContainerID })
		if i < 0 {
			continue
		}
		c := &out[i]
		switch {
		case e.Action == "start" || e.Action == "restart" || e.Action == "unpause":
			c.State = cc.StateRunning
		case e.Action == "die":
			c.State, c.ExitCode, c.Health = cc.StateExited, e.ExitCode, cc.HealthNone
		case e.Action == "pause":
			c.State = cc.StatePaused
		case e.Action == "destroy":
			out = slices.Delete(out, i, i+1)
		case strings.HasPrefix(e.Action, "health_status: "):
			c.Health = strings.TrimPrefix(e.Action, "health_status: ")
		}
	}
	return out
}

// activityEntry is one line of the activity panel.
type activityEntry struct {
	At      time.Time
	Kind    theme.Kind
	Subject string
	Text    string
}

const (
	// activityRows is the height of the activity content the layout asks for.
	activityRows = 9
	// activityCap bounds the history kept.
	activityCap = 40
)

// withActivity appends entries to the bounded history.
func (m Model) withActivity(es ...activityEntry) Model {
	if len(es) == 0 {
		return m
	}
	all := append(slices.Clone(m.activity), es...)
	if len(all) > activityCap {
		all = all[len(all)-activityCap:]
	}
	m.activity = all
	return m
}

// eventActivity turns a container event into a history line; most actions are noise and give nothing.
func (m Model) eventActivity(e cc.Event) (activityEntry, bool) {
	a := activityEntry{At: e.Time, Subject: e.Service}
	if a.Subject == "" {
		a.Subject = strings.TrimPrefix(e.Name, m.project.Name+"-")
	}
	switch {
	case e.Action == "start":
		a.Kind, a.Text = theme.Running, "started"
	case e.Action == "restart":
		a.Kind, a.Text = theme.Restarting, "restarted"
	case e.Action == "die" && e.ExitCode == 0:
		a.Kind, a.Text = theme.Stopped, "exited (0)"
	case e.Action == "die":
		a.Kind, a.Text = theme.Failed, fmt.Sprintf("exited (%d)", e.ExitCode)
	case e.Action == "pause":
		a.Kind, a.Text = theme.Paused, "paused"
	case e.Action == "unpause":
		a.Kind, a.Text = theme.Running, "resumed"
	case e.Action == "destroy":
		a.Kind, a.Text = theme.NotCreated, "removed"
	case e.Action == "oom":
		a.Kind, a.Text = theme.Failed, "out of memory"
	case strings.HasPrefix(e.Action, "health_status: "):
		switch h := strings.TrimPrefix(e.Action, "health_status: "); h {
		case cc.HealthHealthy:
			a.Kind, a.Text = theme.Healthy, "became healthy"
		case cc.HealthUnhealthy:
			a.Kind, a.Text = theme.Failed, "became unhealthy"
		default:
			a.Kind, a.Text = theme.Starting, "health: "+h
		}
	default:
		return activityEntry{}, false
	}
	return a, true
}
