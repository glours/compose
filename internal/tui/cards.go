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
	"slices"
	"strings"

	"github.com/docker/compose/v5/internal/tui/client"
	"github.com/docker/compose/v5/internal/tui/theme"
)

// serviceCard is the card of the service under the cursor: its state, ports,
// dependencies, containers and, with the room left, its recent errors.
func (m *Model) serviceCard(w, h int, compact bool) string {
	pen := m.th.Plain()
	if m.cursor < 0 || m.cursor >= len(m.rows) {
		return m.panel(panelSpec{title: m.title(false, "Service"), w: w, h: h})
	}
	r := m.rows[m.cursor]
	total := max(r.Total, r.Spec.Replicas)
	ports := r.Ports
	if ports == "" {
		ports = "none"
	}
	title := pen.State(r.State, m.th.Glyph(r.State)) + pen.Sp(1) + pen.Svc(r.Index, r.Name)
	deps := m.dependsParts(r.Name)
	var lines []string
	if compact {
		lines = []string{
			pen.State(r.State, r.Detail),
			pen.Text(theme.Sub, fmt.Sprintf("%d/%d replicas", r.Running, total)),
			pen.Text(theme.Muted, "ports ") + pen.Text(theme.Sub, ports),
		}
		if len(deps) > 0 {
			lines = append(lines, pen.Text(theme.Muted, "needs ")+strings.Join(deps, pen.Sp(1)))
		}
		return m.panel(panelSpec{title: title, lines: lines, w: w, h: h, pad: 1})
	}
	lines = []string{
		pen.Bold(theme.StateRole(r.State), r.Detail) + pen.Text(theme.Muted, "  "+m.dot()+"  ") + pen.Text(theme.Sub, fmt.Sprintf("%d/%d replicas", r.Running, total)),
		pen.Text(theme.Muted, "ports       ") + pen.Text(theme.Sub, ports),
	}
	if len(deps) > 0 {
		lines = append(lines, pen.Text(theme.Muted, "depends_on  ")+strings.Join(deps, pen.Sp(2)))
	}
	if hint := m.rowHint(r); hint != "" {
		lines = append(lines, pen.Text(theme.Warn, hint))
	}
	if f, ok := m.failures[r.Name]; ok {
		if ls := errorLines(f.msg, 1); len(ls) > 0 {
			lines = append(lines, pen.Text(theme.Err, ls[0]))
		}
	}
	lines = append(lines, m.containerLines(r.Name, h-2-len(lines)-2)...)
	if room := h - 2 - len(lines) - 2; room > 0 {
		if errs := m.recentErrors(r.Name, min(room, 3)); len(errs) > 0 {
			lines = append(lines, "", pen.Bold(theme.Fg, "Recent errors"))
			lines = append(lines, errs...)
		}
	}
	if room := h - 2 - len(lines) - 2; room > 0 {
		lines = append(lines, "", pen.Bold(theme.Fg, "Recent logs"))
		lines = append(lines, m.recentLogs(r.Name, h-2-len(lines), w-4)...)
	}
	return m.panel(panelSpec{title: title, right: pen.Text(theme.Muted, "selected"), lines: lines, w: w, h: h, pad: 1})
}

// rowHint explains the rows that are not ordinary services.
func (m *Model) rowHint(r row) string {
	switch {
	case r.Orphan:
		return "not in the compose file " + m.dot() + " D, then o, removes it"
	case r.Spec.Inactive && r.Total == 0:
		return "profile " + strings.Join(r.Spec.Profiles, ",") + " is off " + m.dot() + " not started by U"
	}
	return ""
}

// containerLines lists the containers of a service, at most max of them.
func (m *Model) containerLines(svc string, limit int) []string {
	pen := m.th.Plain()
	var cs []client.Container
	for _, c := range m.containers {
		if c.Service == svc && !c.OneOff {
			cs = append(cs, c)
		}
	}
	slices.SortFunc(cs, func(a, b client.Container) int { return strings.Compare(a.Name, b.Name) })
	var out []string
	for _, c := range cs {
		if len(out) >= max(limit, 0) {
			break
		}
		st := client.ContainerState(c)
		out = append(out, pen.State(st, m.th.Glyph(st))+pen.Sp(1)+pen.Text(theme.Fg, c.Name)+pen.Text(theme.Muted, "  "+st.String()))
	}
	return out
}

// projectCard summarises the project: the state of every service, how many
// are ready, and where it comes from.
func (m *Model) projectCard(w, h int, lay layout) string {
	pen := m.th.Plain()
	counts := map[client.State]int{}
	ready := 0
	for _, r := range m.rows {
		counts[r.State]++
		if r.State == client.Healthy || r.State == client.Running {
			ready++
		}
	}
	var parts []string
	order := []client.State{client.Unhealthy, client.Failed, client.Restarting, client.Starting, client.Healthy, client.Running, client.Completed, client.Created, client.Stopped, client.Paused}
	for _, st := range order {
		if n := counts[st]; n > 0 {
			parts = append(parts, pen.State(st, fmt.Sprintf("%d %s", n, st)))
		}
	}
	files := make([]string, len(m.project.ConfigFiles))
	for i, f := range m.project.ConfigFiles {
		files[i] = filepath.Base(f)
	}
	vols := "none"
	if len(m.project.Volumes) > 0 {
		vols = strings.Join(m.project.Volumes, ", ")
	}
	ctx := m.project.Context
	if ctx == "" {
		ctx = "default"
	}
	label := func(s string) string { return pen.Text(theme.Muted, fmt.Sprintf("%-8s", s)) }
	lines := []string{
		m.stateMap() + pen.Sp(2) + strings.Join(parts, pen.Text(theme.Muted, " "+m.dot()+" ")),
		m.th.Bar(float64(ready)/float64(max(len(m.rows), 1)), 18) + pen.Sp(1) + pen.Bold(theme.Fg, fmt.Sprintf("%d/%d", ready, len(m.rows))) + pen.Text(theme.Sub, " ready"),
		"",
		label("files") + pen.Text(theme.Sub, oneLine(strings.Join(files, " + "))),
		label("dir") + pen.Text(theme.Sub, oneLine(m.project.WorkingDir)),
		label("volumes") + pen.Text(theme.Sub, oneLine(vols)),
		label("engine") + pen.Text(theme.Sub, oneLine(ctx+" "+m.dot()+" "+m.project.Host)),
	}
	if lay == layoutWide {
		var lg []string
		for _, st := range []client.State{client.Healthy, client.Running, client.Starting, client.Restarting, client.Unhealthy} {
			lg = append(lg, pen.State(st, m.th.Glyph(st))+pen.Text(theme.Muted, " "+st.String()))
		}
		lines = append(lines, strings.Join(lg, pen.Sp(2)))
	}
	right := pen.Text(theme.Muted, fmt.Sprintf("%d containers", len(m.containers)))
	return m.panel(panelSpec{title: m.title(false, "Project"), right: right, lines: lines, w: w, h: h, pad: 1})
}

// dependsParts are the dependencies of a service, as coloured glyph and name.
func (m *Model) dependsParts(svc string) []string {
	pen := m.th.Plain()
	var deps []string
	for _, s := range m.project.Services {
		if s.Name != svc {
			continue
		}
		for _, dep := range s.DependsOn {
			for _, r := range m.rows {
				if r.Name == dep {
					deps = append(deps, pen.State(r.State, m.th.Glyph(r.State))+pen.Sp(1)+pen.Svc(r.Index, dep))
				}
			}
		}
	}
	return deps
}

// recentLogs are the last n log lines of a service, coloured like the logs panel.
func (m *Model) recentLogs(svc string, n, w int) []string {
	pen := m.th.Plain()
	var out []string
	for _, l := range m.logs.Tail(map[string]bool{svc: true}, max(n, 0), 0) {
		out = append(out, m.colorLog(pen, m.trunc(l.Text, w)))
	}
	return out
}
