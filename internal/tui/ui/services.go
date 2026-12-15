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
	// Runs are the one-off containers (`compose run`) of the service: they never count in its state.
	Runs []cc.Container
	// Spec is what the model says of the service (zero for an orphan).
	Spec cc.ServiceSpec
	// Orphan marks containers of a service the file no longer defines.
	Orphan bool
	// Inactive marks a service the active profiles leave out.
	Inactive bool
	// Job marks a job of the file; JobSpec is its declaration. Its runs are the one-off containers of its name.
	Job     bool
	JobSpec cc.JobSpec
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
	case theme.Running, theme.Healthy, theme.Completed:
		return 1
	default:
		return 0
	}
}

// serviceRows rolls the containers up per service, in alphabetical order. The model's services come
// first so the table has its rows before any container exists; the services the profiles leave out
// follow (unless something of them runs), and containers of services the file no longer has are orphans.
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
		r.Desired, r.Ports, r.Spec = s.Replicas, s.Ports, s
	}
	for _, j := range m.project.Jobs {
		r := add(j.Name)
		r.Job, r.JobSpec, r.Spec = true, j, cc.ServiceSpec{Name: j.Name, Image: j.Image}
	}
	for _, c := range m.containers {
		if c.Service == "" {
			continue
		}
		if c.OneOff {
			if r, ok := byName[c.Service]; ok {
				r.Runs = append(r.Runs, c)
			}
			continue
		}
		r := add(c.Service)
		r.Containers = append(r.Containers, c)
	}
	for _, s := range m.project.Inactive {
		if r, ok := byName[s.Name]; ok { // something of it runs: the profile is active in practice
			r.Spec = s
			continue
		}
		r := add(s.Name)
		r.Spec, r.Inactive, r.Ports = s, true, s.Ports
	}
	known := len(m.project.Services) + len(m.project.Inactive)
	slices.Sort(names)
	rows := make([]serviceRow, 0, len(names))
	for _, n := range names {
		r := byName[n]
		r.Orphan = known > 0 && !m.project.LabelOnly && r.Spec.Name == ""
		if r.Job {
			r.rollUpJob(m.detailOf)
		} else {
			r.rollUp(m.detailOf)
		}
		rows = append(rows, *r)
	}
	// services first, then the jobs, then the services the profiles leave out: they are not part of what runs
	group := func(r serviceRow) int {
		switch {
		case r.Inactive:
			return 2
		case r.Job:
			return 1
		}
		return 0
	}
	slices.SortStableFunc(rows, func(a, b serviceRow) int { return group(a) - group(b) })
	return rows
}

// rollUpJob reads the state of a job from its last run (the newest one-off container of its name).
func (r *serviceRow) rollUpJob(detail func(cc.Container) cc.ContainerDetail) {
	runs := slices.Clone(r.Runs)
	slices.SortStableFunc(runs, func(a, b cc.Container) int { return b.Created.Compare(a.Created) })
	r.Runs, r.Desired = runs, len(runs)
	switch {
	case len(runs) == 0 && r.JobSpec.ManualDisabled:
		r.Kind, r.State = theme.Inactive, "scheduled only"
	case len(runs) == 0:
		r.Kind, r.State = theme.NotCreated, "never run"
	default:
		last := runs[0]
		d := detail(last)
		switch {
		case last.State == cc.StateRunning || last.State == cc.StateRestarting:
			r.Kind, r.State, r.Running = theme.Running, "running", 1
		case last.State == cc.StateExited && last.ExitCode == 0:
			r.Kind, r.State = theme.Completed, completedText(d)
		case last.State == cc.StateExited:
			r.Kind, r.State = containerKind(last, d) // a signal is a stop, an OOM kill a failure, like for a service
			if r.Kind == theme.Failed && !d.OOMKilled {
				r.State = fmt.Sprintf("failed (%d)", last.ExitCode)
			}
		default:
			r.Kind, r.State = theme.Classify(last.State, last.Health, last.ExitCode), last.State
		}
	}
	r.Image = r.JobSpec.Image
}

func (r *serviceRow) rollUp(detail func(cc.Container) cc.ContainerDetail) {
	r.Desired = max(r.Desired, len(r.Containers))
	switch {
	case len(r.Containers) == 0 && r.Inactive:
		r.Kind, r.State = theme.Inactive, "profile "+strings.Join(r.Spec.Profiles, ",")
		return
	case len(r.Containers) == 0:
		r.State = "not created"
		return
	}
	worst := -1
	completed := 0
	for _, c := range r.Containers {
		d := detail(c)
		k, text := containerKind(c, d)
		if c.State == cc.StateRunning || c.State == cc.StateRestarting {
			r.Running++
		}
		if k == theme.Stopped && c.ExitCode == 0 && r.Spec.OneShot {
			completed++
			k, text = theme.Completed, completedText(d)
		}
		if sev := severity(k); sev > worst {
			worst, r.Kind, r.State, r.Health = sev, k, text, c.Health
		}
		if r.Image == "" {
			r.Image = c.Image
		}
		if len(r.Ports) == 0 {
			r.Ports = c.Ports
		}
	}
	if r.Image == "" || r.Spec.Image != "" {
		r.Image = r.Spec.Image
	}
}

// containerKind is the status of a container and the words for it. Exits by a signal (the
// aftermath of `stop` and `kill`) are a stop, not a failure, unless the engine says it was OOM-killed.
func containerKind(c cc.Container, d cc.ContainerDetail) (theme.Kind, string) {
	switch {
	case c.State == cc.StateRestarting:
		text := "restarting"
		if d.RestartCount > 0 {
			text += fmt.Sprintf(" ×%d", d.RestartCount)
		}
		return theme.Restarting, text
	case c.State == cc.StateExited && d.OOMKilled:
		return theme.Failed, "OOM killed"
	case c.State == cc.StateExited:
		switch c.ExitCode {
		case 0:
			return theme.Stopped, "exited (0)"
		case 130:
			return theme.Stopped, "stopped (SIGINT)"
		case 137:
			return theme.Stopped, "stopped (SIGKILL)"
		case 143:
			return theme.Stopped, "stopped (SIGTERM)"
		}
		return theme.Failed, fmt.Sprintf("exited (%d)", c.ExitCode)
	}
	return theme.Classify(c.State, c.Health, c.ExitCode), c.State
}

// completedText says a one-shot service finished well, and how long it took when we know.
func completedText(d cc.ContainerDetail) string {
	if dur := d.Duration(); dur > 0 {
		return "completed (0) · " + formatDuration(dur)
	}
	return "completed (0)"
}

// formatDuration is a duration for a table: 2.1s, 1m04s, 2h05m.
func formatDuration(d time.Duration) string {
	switch {
	case d < time.Second:
		return fmt.Sprintf("%dms", d.Milliseconds())
	case d < time.Minute:
		return fmt.Sprintf("%.1fs", d.Seconds())
	case d < time.Hour:
		return fmt.Sprintf("%dm%02ds", int(d.Minutes()), int(d.Seconds())%60)
	}
	return fmt.Sprintf("%dh%02dm", int(d.Hours()), int(d.Minutes())%60)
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
		if ch, ok := m.planChange(s.Name); ok && ch != cc.Unchanged && state != "…" && glyphKind == s.Kind && !s.Inactive {
			state += " → " + changeText(ch)
			tok = theme.Warn
		}
		repl, ports := fmt.Sprintf("%d/%d", s.Running, s.Desired), dash(strings.Join(s.Ports, ","))
		if s.Job {
			repl, ports = fmt.Sprintf("%d %s", s.Desired, plural(s.Desired, "run")), jobTrigger(s.JobSpec)
		}
		out[i] = row{Cells: []cell{
			{Text: m.markPrefix(s.Name) + s.Name + orphanTag(s), Fg: m.th.P().Svc[i%8], Bold: true},
			{Text: m.th.Glyph(glyphKind) + " " + state, Tok: tok},
			{Text: health, Tok: healthToken(s.Health)},
			{Text: repl, Tok: theme.Sub},
			{Text: ports, Tok: theme.Sub},
			{Text: dash(s.Image), Tok: theme.Muted},
		}}
	}
	return renderTable(m.th, cols, out, m.svcCur, width, height, tableZones{
		row:    func(i int, s string) string { return m.rowZone("s", i, s) },
		gutter: func(i int, s string) string { return m.zone("g:"+strconv.Itoa(i), s) },
	})
}

// servicesBody is the whole body of the services view.
func (m Model) servicesBody(lay layout) []string {
	th := m.th
	if m.project.LoadErr != nil && len(m.serviceRows()) == 0 { // nothing to list: say why, in full
		lines := invalidLines(th, *m.project.LoadErr, m.opts.Home)
		lines = append(lines, "", plain(th, theme.Muted, "Fix the file and save: the TUI loads it again by itself (or ctrl+r)."))
		return centeredCard(th, th.Header().Render("compose file cannot be loaded"), lines, theme.Error, m.w, lay.bodyRows)
	}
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
	if r.Job {
		return m.jobCard(r, idx, w, h)
	}
	lines := []string{pill(th, r.Kind.Token(), th.Glyph(r.Kind)+" "+r.State)}
	if r.Health != "" && r.Health != cc.HealthNone {
		lines[0] += " " + pill(th, healthToken(r.Health), r.Health)
	}
	lines = append(lines, "")
	spec := r.Spec
	fields := []field{{"Replicas", plain(th, theme.Sub, fmt.Sprintf("%d running of %d", r.Running, r.Desired))}}
	if len(r.Ports) > 0 {
		fields = append(fields, field{"Ports", plain(th, theme.Sub, strings.Join(r.Ports, ", "))})
	}
	fields = append(fields, field{"Image", plain(th, theme.Sub, dash(r.Image))})
	if spec.HasHealthcheck {
		fields = append(fields, field{"Healthcheck", plain(th, theme.Sub, "yes")})
	}
	if spec.HasWatch {
		fields = append(fields, field{"Watch", plain(th, theme.Sub, "yes")})
	}
	if spec.HasBuild {
		fields = append(fields, field{"Build", plain(th, theme.Sub, "from the Dockerfile")})
	}
	if spec.Restart != "" {
		fields = append(fields, field{"Restart", plain(th, theme.Sub, spec.Restart)})
	}
	if len(spec.Profiles) > 0 {
		fields = append(fields, field{"Profiles", plain(th, theme.Sub, strings.Join(spec.Profiles, ", "))})
	}
	if spec.OneShot {
		fields = append(fields, field{"Runs to completion", plain(th, theme.Sub, "yes: others wait for it")})
	}
	if r.Orphan {
		fields = append(fields, field{"Orphan", plain(th, theme.Warn, "no longer in the compose file")})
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
			k, text := containerKind(c, m.detailOf(c))
			lines = append(lines, "  "+th.Mark(k)+" "+strings.TrimPrefix(c.Name, m.project.Name+"-")+" "+plain(th, theme.Muted, text))
		}
	}
	if len(r.Runs) > 0 {
		lines = append(lines, "", plain(th, theme.Muted, "One-off runs"))
		for _, c := range r.Runs {
			k, text := containerKind(c, m.detailOf(c))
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
	spec := r.Spec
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

func orphanTag(r serviceRow) string {
	if r.Orphan {
		return " (orphan)"
	}
	return ""
}

// markPrefix is the mark in front of a name: shown only while something is marked, so that the table does not move for nothing.
func (m Model) markPrefix(name string) string {
	switch {
	case len(m.marks) == 0:
		return ""
	case m.marks[name]:
		return m.th.Sym().Logo + " "
	}
	return "  "
}

// jobTrigger says how a job starts: by hand, on a schedule, or on a schedule only.
func jobTrigger(j cc.JobSpec) string {
	switch {
	case len(j.Schedules) > 0 && j.ManualDisabled:
		return "cron " + strings.Join(j.Schedules, ", ") + " (only)"
	case len(j.Schedules) > 0:
		return "cron " + strings.Join(j.Schedules, ", ")
	}
	return "manual"
}

// jobCard describes a job: how it starts, and what its runs did.
func (m Model) jobCard(r serviceRow, idx, w, h int) []string {
	th := m.th
	cw := w - 4
	lines := []string{pill(th, r.Kind.Token(), th.Glyph(r.Kind)+" "+r.State), ""}
	fields := []field{{"Trigger", plain(th, theme.Sub, jobTrigger(r.JobSpec))}, {"Image", plain(th, theme.Sub, dash(r.JobSpec.Image))}}
	if r.JobSpec.HasBuild {
		fields = append(fields, field{"Build", plain(th, theme.Sub, "from the Dockerfile")})
	}
	lines = append(lines, fieldLines(th, fields, cw)...)
	if r.JobSpec.ManualDisabled {
		lines = append(lines, "", plain(th, theme.Warn, "manual: false — it runs on its schedule only"))
	} else {
		lines = append(lines, "", keycap(th, "t")+" "+plain(th, theme.Sub, "run it now")+"   "+keycap(th, "l")+" "+plain(th, theme.Sub, "logs of the last run"))
	}
	if len(r.Runs) > 0 {
		lines = append(lines, "", plain(th, theme.Muted, "Runs"))
		for _, c := range r.Runs[:min(len(r.Runs), 5)] {
			d := m.detailOf(c)
			k, text := containerKind(c, d)
			if c.State == cc.StateExited && c.ExitCode == 0 {
				k, text = theme.Completed, completedText(d)
			}
			lines = append(lines, "  "+th.Mark(k)+" "+strings.TrimPrefix(c.Name, m.project.Name+"-")+" "+plain(th, theme.Muted, text))
		}
	}
	return box(th, th.ServiceHue(idx).Bold(true).Render(r.Name), plain(th, theme.Muted, "job"), lines, w, h, theme.Accent)
}
