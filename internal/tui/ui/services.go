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
		ports := strings.Join(s.Ports, ",")
		if ports == "" {
			ports = "-"
		}
		tok := s.Kind.Token()
		out[i] = row{Cells: []cell{
			{Text: m.th.Glyph(s.Kind) + " " + s.Name, Tok: tok},
			{Text: state, Tok: tok},
			{Text: health, Tok: healthToken(s.Health)},
			{Text: fmt.Sprintf("%d/%d", s.Running, s.Desired), Tok: theme.Plain},
			{Text: ports, Tok: theme.Plain},
			{Text: dash(s.Image), Tok: theme.Muted},
		}}
	}
	return renderTable(m.th, cols, out, m.svcCur, width, height)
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
