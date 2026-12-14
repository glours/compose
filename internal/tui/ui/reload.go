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

	tea "charm.land/bubbletea/v2"

	cc "github.com/docker/compose/v5/internal/tui/composeclient"
	"github.com/docker/compose/v5/internal/tui/ui/theme"
)

type (
	// stampTickMsg wakes the watch of the files of the projects on screen.
	stampTickMsg struct{}
	// stampMsg is the fingerprint of a project's files.
	stampMsg struct {
		name, stamp string
		err         error
	}
	// reloadedMsg is a project loaded again from where it came from.
	reloadedMsg struct {
		name    string
		project cc.Project
		err     error
	}
)

// stampEvery is how often the files are looked at; negative disables the watch.
func (m Model) stampEvery() time.Duration { return m.opts.StampInterval }

func (m Model) stampTick() tea.Cmd {
	if m.stampEvery() < 0 {
		return nil
	}
	return tickCmd(m.stampEvery(), stampTickMsg{})
}

// watched are the projects whose files are looked at: the open one, and any project of the list that
// cannot be loaded (so that fixing the file brings it back by itself).
func (m Model) watched() []cc.Project {
	var out []cc.Project
	if m.hasProject && m.view() != viewProjects && m.view() != viewBrowse {
		out = append(out, m.project)
	}
	for _, r := range m.projectRows() {
		if r.Model != nil && r.Model.LoadErr != nil && !slices.ContainsFunc(out, func(p cc.Project) bool { return p.Name == r.Model.Name }) {
			out = append(out, *r.Model)
		}
	}
	return out
}

func (m Model) onStampTick() (Model, tea.Cmd) {
	var cmds []tea.Cmd
	for _, p := range m.watched() {
		cmds = append(cmds, stampCmd(m.client, m.subs, p))
	}
	cmds = append(cmds, m.stampTick())
	return m, tea.Batch(cmds...)
}

func stampCmd(c cc.ComposeClient, s *subs, p cc.Project) tea.Cmd {
	return func() tea.Msg {
		st, err := c.Stamp(s.root, p)
		return stampMsg{name: p.Name, stamp: st, err: err}
	}
}

// onStamp compares a fingerprint with the one the project was loaded under; the first one is that baseline.
func (m Model) onStamp(msg stampMsg) (Model, tea.Cmd) {
	if msg.err != nil {
		return m, nil
	}
	old, seen := m.stamps[msg.name]
	stamps := make(map[string]string, len(m.stamps)+1)
	for k, v := range m.stamps {
		stamps[k] = v
	}
	stamps[msg.name] = msg.stamp
	m.stamps = stamps
	if !seen || old == msg.stamp {
		return m, nil
	}
	if p, ok := m.projectNamed(msg.name); ok && p.LoadErr != nil {
		return m, m.reloadCmd(msg.name) // it could not be loaded: it may now, so try
	}
	changed := make(map[string]bool, len(m.changed)+1)
	for k, v := range m.changed {
		changed[k] = v
	}
	changed[msg.name] = true
	m.changed = changed
	return m, nil
}

// projectNamed is the project of that name we hold: the open one, the working directory's or an opened one.
func (m Model) projectNamed(name string) (cc.Project, bool) {
	switch {
	case m.hasProject && m.project.Name == name:
		return m.project, true
	case m.cwd != nil && m.cwd.Name == name:
		return *m.cwd, true
	}
	for _, p := range m.opened {
		if p.Name == name {
			return p, true
		}
	}
	return cc.Project{}, false
}

// reloadCmd loads a project again the way it was loaded the first time.
func (m Model) reloadCmd(name string) tea.Cmd {
	c, s := m.client, m.subs
	switch {
	case m.cwd != nil && m.cwd.Name == name:
		return func() tea.Msg {
			p, err := c.CurrentProject(s.root)
			return reloadedMsg{name: name, project: p, err: err}
		}
	case m.targets[name].Dir != "":
		t := m.targets[name]
		return func() tea.Msg {
			p, err := c.OpenPath(s.root, t)
			return reloadedMsg{name: name, project: p, err: err}
		}
	}
	for _, st := range m.stacks {
		if st.Name == name {
			return func() tea.Msg {
				p, err := c.OpenProject(s.root, st)
				return reloadedMsg{name: name, project: p, err: err}
			}
		}
	}
	return nil
}

// onReloaded swaps the new model in wherever the project is held, keeping the cursor on the same service.
func (m Model) onReloaded(msg reloadedMsg) (Model, tea.Cmd) {
	if msg.err != nil {
		return m.setFlash(flashError, "cannot reload "+msg.name+": "+firstLine(msg.err.Error()), ""), nil
	}
	p := msg.project
	if m.cwd != nil && m.cwd.Name == msg.name {
		m.cwd = &p
	}
	m.opened = slices.Clone(m.opened)
	for i := range m.opened {
		if m.opened[i].Name == msg.name {
			m.opened[i] = p
		}
	}
	if m.hasProject && m.project.Name == msg.name {
		keep := ""
		if r, ok := m.selectedService(); ok {
			keep = r.Name
		}
		m.project = p
		if i := slices.IndexFunc(m.serviceRows(), func(r serviceRow) bool { return r.Name == keep }); i >= 0 && keep != "" {
			m.svcCur.Row = i
		}
	}
	changed := make(map[string]bool, len(m.changed))
	for k, v := range m.changed {
		if k != msg.name {
			changed[k] = v
		}
	}
	m.changed = changed
	stamps := make(map[string]string, len(m.stamps))
	for k, v := range m.stamps {
		if k != msg.name {
			stamps[k] = v // the next look is the new baseline: what we hold is what is on disk now
		}
	}
	m.stamps = stamps
	if p.LoadErr != nil {
		m, stop := m.stopPreview()
		return m.setFlash(flashError, "✗ "+p.Name+": "+sanitize(p.LoadErr.String()), ""), stop
	}
	m = m.setFlash(flashOK, "✔ "+p.Name+" reloaded", "")
	stamp := stampCmd(m.client, m.subs, p) // the baseline of the new model, taken now
	if m.hasProject && m.project.Name == msg.name && m.view() == viewServices {
		next, preview := m.startPreview() // the new model against what runs
		return next, tea.Batch(preview, stamp)
	}
	return m, stamp
}

// reload is the key: load the project of the view again.
func (m Model) reload() (Model, tea.Cmd) {
	name := m.project.Name
	if m.view() == viewProjects {
		r, ok := m.selectedRow()
		if !ok {
			return m, nil
		}
		name = r.Stack.Name
	}
	cmd := m.reloadCmd(name)
	if cmd == nil {
		return m.setFlash(flashInfo, name+" has no compose file to reload", ""), nil
	}
	return m.setFlash(flashInfo, "↻ reloading "+name+"…", ""), cmd
}

// invalidLines tell why a project cannot be loaded: the reason, then the lines around it.
func invalidLines(th theme.Theme, le cc.LoadError, home string) []string {
	var out []string
	if w := le.Where(); w != "" {
		out = append(out, plain(th, theme.Sub, sanitize(homeRel(w, home))))
	}
	reason := sanitize(le.Msg) // the file is untrusted: what it says never reaches the terminal as is
	if le.Path != "" {
		reason = sanitize(le.Path) + ": " + reason
	}
	out = append(out, th.Style(theme.Error).Bold(true).Render(reason))
	for _, l := range le.Excerpt {
		mark, tok := " ", theme.Muted
		if l.Mark {
			mark, tok = th.Cursor(), theme.Error
		}
		out = append(out, plain(th, tok, fmt.Sprintf("%s %3d │ %s", mark, l.N, sanitize(l.Text))))
	}
	return out
}

// invalidSummary is the one-line version.
func invalidSummary(le cc.LoadError, home string) string {
	var parts []string
	if w := le.Where(); w != "" {
		parts = append(parts, sanitize(homeRel(w, home)))
	}
	parts = append(parts, sanitize(strings.TrimSpace(strings.TrimPrefix(le.Path+": "+le.Msg, ": "))))
	return strings.Join(parts, " — ")
}
