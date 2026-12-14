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
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	cc "github.com/docker/compose/v5/internal/tui/composeclient"
	"github.com/docker/compose/v5/internal/tui/ui/theme"
)

// previewMsg is the answer to a preview: what an `up` of the project would do.
type previewMsg struct {
	gen   int
	name  string
	items []cc.PlanItem
	err   error
}

func previewCmd(c cc.ComposeClient, s *subs, gen int, name string) tea.Cmd {
	return func() tea.Msg {
		ctx := s.start("preview", gen)
		items, err := c.Preview(ctx, name)
		return previewMsg{gen: gen, name: name, items: items, err: err}
	}
}

// startPreview asks what an `up` would do now. It is worth asking when the project has containers to compare
// with and a model to compare them to; one preview runs at a time and leaving the view cancels it.
func (m Model) startPreview() (Model, tea.Cmd) {
	if !m.hasProject || m.project.LabelOnly || m.project.LoadErr != nil || len(m.containers) == 0 {
		return m, nil
	}
	m.previewGen++
	m.plan, m.planFor = nil, ""
	return m, previewCmd(m.client, m.subs, m.previewGen, m.project.Name)
}

func (m Model) onPreview(msg previewMsg) Model {
	if msg.gen != m.previewGen || !m.hasProject || m.project.Name != msg.name || msg.err != nil {
		return m // an answer for something we left (or a preview that could not be made: say nothing)
	}
	m.plan, m.planFor = msg.items, msg.name
	return m
}

// stopPreview forgets the plan and cancels the preview in flight.
func (m Model) stopPreview() (Model, tea.Cmd) {
	m.previewGen++
	m.plan, m.planFor = nil, ""
	return m, stopCmd(m.subs, "preview", m.previewGen)
}

// planChange is what an `up` would do to a service, the strongest over its containers.
func (m Model) planChange(service string) (cc.Change, bool) {
	if m.planFor != m.project.Name {
		return cc.Unchanged, false
	}
	best, found := cc.Unchanged, false
	for _, it := range m.plan {
		if m.isRerunOfCompleted(it) {
			continue
		}
		if it.Service == service && it.Change > best {
			best, found = it.Change, true
		}
	}
	return best, found
}

// changeText names a change for a table: "recreate", "create", "start".
func changeText(c cc.Change) string {
	switch c {
	case cc.Recreate:
		return "recreate"
	case cc.Create:
		return "create"
	case cc.Start:
		return "start"
	}
	return ""
}

// planSummary is the plan as a sentence: "up will recreate api, web · create newsvc".
func (m Model) planSummary() string {
	if m.planFor != m.project.Name {
		return ""
	}
	by := map[cc.Change][]string{}
	for _, it := range m.plan {
		if it.Change != cc.Unchanged && !m.isRerunOfCompleted(it) {
			by[it.Change] = append(by[it.Change], it.Service)
		}
	}
	var parts []string
	for _, c := range []cc.Change{cc.Recreate, cc.Create, cc.Start} {
		if names := by[c]; len(names) > 0 {
			slices.Sort(names)
			parts = append(parts, changeText(c)+" "+strings.Join(slices.Compact(names), ", "))
		}
	}
	if len(parts) == 0 {
		return ""
	}
	return "up will " + strings.Join(parts, " · ")
}

// isRerunOfCompleted is the start of a one-shot that has run to completion: `up` runs it again, every time,
// which is not a change of the configuration and would keep the banner up for ever.
func (m Model) isRerunOfCompleted(it cc.PlanItem) bool {
	if it.Change != cc.Start {
		return false
	}
	for _, r := range m.serviceRows() {
		if r.Name == it.Service {
			return r.Kind == theme.Completed
		}
	}
	return false
}
