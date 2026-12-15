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
	"github.com/charmbracelet/x/ansi"

	cc "github.com/docker/compose/v5/internal/tui/composeclient"
	"github.com/docker/compose/v5/internal/tui/ui/theme"
)

// dialog is the confirmation of something that cannot be undone, or Compose's own question.
// It names the exact command it will run.
type dialog struct {
	title string
	// body is what the action does, from what the model knows.
	body []string
	// down is the action a confirmed dialog starts; prompt is the question of Compose it answers.
	down   *cc.Action
	prompt *cc.Prompt
	// up is the action of the up-options dialog; targets are the services it is about, all says every service instead.
	up      *cc.Action
	targets []string
	all     bool
	// risky is a question about data: it is shown as a danger.
	risky bool
	// armedAt is when `y` starts to count: deleting volumes re-arms the dialog.
	armedAt time.Time
}

type armMsg struct{}

// openUpOptions asks how to bring services up: build them (all or the marked), pull, or neither.
func (m Model) openUpOptions() Model {
	switch {
	case m.opts.ReadOnly:
		return m.setFlash(flashWarn, "read-only mode: up is disabled", "")
	case m.stale:
		return m.setFlash(flashWarn, "engine unreachable: up is disabled", "")
	case m.project.LoadErr != nil:
		return m.setFlash(flashWarn, "up needs a valid compose file: "+invalidSummary(*m.project.LoadErr, m.opts.Home), "")
	case m.project.LabelOnly:
		return m.setFlash(flashWarn, "up needs the compose file: this project is known from its containers only", "")
	}
	targets, skipped := m.serviceTargets()
	if len(targets) == 0 {
		if r, ok := m.rowNamed(skipped); ok {
			return m.setFlash(flashInfo, notAService(r), "")
		}
		return m
	}
	a := cc.Action{Verb: cc.VerbUp, Project: m.project.Name, Services: targets, Build: cc.BuildAlways}
	m.dlg = &dialog{title: "Up with options", up: &a, targets: targets, armedAt: m.opts.Clock()}
	return m
}

// upLines is the body of the up-options dialog for the choices as they are.
func (m Model) upLines(d dialog) []string {
	th := m.th
	a := d.up
	which := fmt.Sprintf("%s (%d marked)", strings.Join(d.targets, ", "), len(d.targets))
	if len(m.marked()) == 0 {
		which = strings.Join(d.targets, ", ")
	}
	if d.all {
		which = fmt.Sprintf("all %d services", len(m.project.Services))
	}
	builds := 0
	for _, s := range m.project.Services {
		if s.HasBuild && (d.all || slices.Contains(d.targets, s.Name)) {
			builds++
		}
	}
	build := map[string]string{
		"":             "only what is missing",
		cc.BuildAlways: "always (--build): " + buildsText(builds),
		cc.BuildNever:  "never (--no-build)",
	}[a.Build]
	pull := "when missing"
	if a.Pull == cc.PullAlways {
		pull = "always (--pull always)"
	}
	return []string{
		plain(th, theme.Muted, "Services  ") + plain(th, theme.Sub, which),
		plain(th, theme.Muted, "Build     ") + plain(th, theme.Sub, build),
		plain(th, theme.Muted, "Pull      ") + plain(th, theme.Sub, pull),
	}
}

func buildsText(n int) string {
	if n == 0 {
		return "none of them has a build section"
	}
	return fmt.Sprintf("%d of them %s a build section", n, map[bool]string{true: "has", false: "have"}[n == 1])
}

func (d dialog) tone() theme.Token {
	if (d.down != nil && d.down.Volumes) || d.risky {
		return theme.Error
	}
	return theme.Accent
}

// armed is whether a confirmation is accepted at that time.
func (d dialog) armed(now time.Time) bool { return !now.Before(d.armedAt) }

// openDown asks to bring a project down.
func (m Model) openDown(project string, containers int) Model {
	switch {
	case m.opts.ReadOnly:
		return m.setFlash(flashWarn, "read-only mode: down is disabled", "")
	case m.stale:
		return m.setFlash(flashWarn, "engine unreachable: down is disabled", "")
	case project == "":
		return m
	}
	d := &dialog{title: "Bring " + project + " down", down: &cc.Action{Verb: cc.VerbDown, Project: project}, armedAt: m.opts.Clock()}
	d.body = []string{fmt.Sprintf("%d %s of %s are stopped and removed, with the project's networks.", containers, plural(containers, "container"), project)}
	m.dlg = d
	return m
}

// downLines is the body of the down dialog for the toggles as they are.
func (d dialog) downLines(th theme.Theme) []string {
	out := slicesClone(d.body)
	if d.down.Volumes {
		out = append(out, plain(th, theme.Error, th.Glyph(theme.Failed)+" Volumes: the named and anonymous volumes are DELETED: their data is lost."))
	} else {
		out = append(out, plain(th, theme.Muted, "Volumes: kept."))
	}
	if d.down.RemoveOrphans {
		out = append(out, plain(th, theme.Warn, "Orphans: containers of services no longer in the file are removed too."))
	} else {
		out = append(out, plain(th, theme.Muted, "Orphans: kept."))
	}
	return out
}

func slicesClone(s []string) []string { return append([]string(nil), s...) }

// dialogKey handles a key while a dialog is open: only its own keys act.
func (m Model) dialogKey(key string) (Model, tea.Cmd) {
	d := m.dlg
	switch key {
	case "esc", "n":
		if d.prompt != nil {
			m.dlg = nil
			return m, replyCmd(d.prompt, false)
		}
		m.dlg = nil
	case "y", "enter":
		if !d.armed(m.opts.Clock()) {
			return m, nil // too early: the dialog says to wait
		}
		m.dlg = nil
		if d.prompt != nil {
			return m, replyCmd(d.prompt, true)
		}
		var a cc.Action
		if d.up != nil {
			a = *d.up
		} else {
			a = *d.down
		}
		if why := m.busy(a); why != "" {
			return m.setFlash(flashWarn, why, ""), nil
		}
		return m.startOp(a)
	case "b", "p", "a", "v", "o":
		return m.toggleDialog(key)
	}
	return m, nil
}

// replyCmd answers a question of Compose; the reply channel has room, so this never blocks.
func replyCmd(p *cc.Prompt, ok bool) tea.Cmd {
	return func() tea.Msg {
		select {
		case p.Reply <- ok:
		default:
		}
		return nil
	}
}

// onPrompt opens Compose's question as a dialog; a second question while one is open gets the default answer.
func (m Model) onPrompt(p *cc.Prompt) (Model, tea.Cmd) {
	if m.dlg != nil { // the user is in the middle of another dialog: it must not be answered by a key meant for it
		m = m.setFlash(flashWarn, "Compose asked: "+sanitize(firstLine(p.Message))+" — answered by default ("+map[bool]string{true: "yes", false: "no"}[p.Default]+")", "")
		return m, replyCmd(p, p.Default)
	}
	m.help = false // the question is not hidden behind the help
	m.pal = nil    // nor behind the command line: its answer keys wait for the delay, so typing does not answer it
	// a question about data is read first: the answer keys wait a moment
	m.dlg = &dialog{title: "Compose asks", body: []string{sanitize(p.Message)}, prompt: p, armedAt: m.opts.Clock().Add(m.opts.ArmDelay), risky: lossy(p.Message)}
	return m, tickCmd(m.opts.ArmDelay, armMsg{})
}

// lossy is whether a question of Compose is about losing something.
func lossy(msg string) bool {
	low := strings.ToLower(msg)
	return strings.Contains(low, "lost") || strings.Contains(low, "delete") || strings.Contains(low, "remove")
}

// dialogBox is the overlay: a box in the accent colour, red when data would be lost.
func (m Model) dialogBox(screenRows int) (out []string, x, y int) {
	th, d := m.th, m.dlg
	inner := min(m.w-8, 74)
	var lines []string
	cli := ""
	switch {
	case d.down != nil:
		lines = d.downLines(th)
		cli = d.down.CLI()
	case d.up != nil:
		lines = m.upLines(*d)
		cli = d.up.CLI()
	default:
		lines = []string{d.body[0]}
	}
	lines = append(lines, "")
	if cli != "" {
		lines = append(lines, plain(th, theme.Muted, "Runs"), "  "+plain(th, theme.Sub, "$ "+cli), "")
		if d.down != nil {
			lines = append(lines, m.zone("k:v", keycap(th, "v")+" "+plain(th, theme.Sub, "volumes"))+"   "+m.zone("k:o", keycap(th, "o")+" "+plain(th, theme.Sub, "orphans")))
		} else {
			btn := func(key, label string) string {
				return m.zone("k:"+key, keycap(th, key)+" "+plain(th, theme.Sub, label))
			}
			lines = append(lines, btn("b", "build")+"   "+btn("p", "pull")+"   "+btn("a", "all services"))
		}
		lines = append(lines, "")
	}
	confirm := m.zone("k:y", keycap(th, "y")+" "+plain(th, theme.Sub, map[bool]string{true: "run", false: "confirm"}[d.up != nil]))
	if !d.armed(m.opts.Clock()) {
		confirm = plain(th, theme.Muted, "wait… (read what is deleted)")
	}
	lines = append(lines, confirm+"   "+m.zone("k:esc", keycap(th, "esc")+" "+plain(th, theme.Sub, "cancel")))
	wrapped := make([]string, 0, len(lines))
	for _, l := range lines {
		wrapped = append(wrapped, wrapLine(l, inner-2)...)
	}
	h := min(len(wrapped)+2, screenRows-2)
	out = box(th, th.Header().Render(d.title), plain(th, theme.Muted, "y / esc"), wrapped, inner+2, h, d.tone())
	return out, (m.w - inner - 2) / 2, max(0, (screenRows-h)/3)
}

// wrapLine cuts a plain line at spaces to width cells; styled lines that fit are left alone.
func wrapLine(l string, width int) []string {
	if len([]rune(ansi.Strip(l))) <= width {
		return []string{l}
	}
	words := strings.Fields(l)
	var out []string
	cur := ""
	for _, w := range words {
		if cur != "" && len([]rune(ansi.Strip(cur+" "+w))) > width {
			out = append(out, cur)
			cur = w
			continue
		}
		cur = strings.TrimSpace(cur + " " + w)
	}
	return append(out, cur)
}

// toggleDialog changes one choice of the up-options or down dialog.
func (m Model) toggleDialog(key string) (Model, tea.Cmd) {
	d := m.dlg
	switch {
	case d.up != nil && (key == "b" || key == "p" || key == "a"):
		next := *d
		a := *d.up
		switch key {
		case "b": // missing → always → never
			a.Build = map[string]string{"": cc.BuildAlways, cc.BuildAlways: cc.BuildNever, cc.BuildNever: ""}[a.Build]
		case "p":
			if a.Pull == cc.PullAlways {
				a.Pull = ""
			} else {
				a.Pull = cc.PullAlways
			}
		default:
			next.all = !next.all
			a.Services = slices.Clone(next.targets)
			if next.all {
				a.Services = nil
			}
		}
		next.up = &a
		m.dlg = &next
	case d.down != nil && (key == "v" || key == "o"):
		next := *d
		a := *d.down
		if key == "v" {
			a.Volumes = !a.Volumes
			if a.Volumes { // deleting data: read it again before it can be confirmed
				next.armedAt = m.opts.Clock().Add(m.opts.ArmDelay)
			}
		} else {
			a.RemoveOrphans = !a.RemoveOrphans
		}
		next.down = &a
		m.dlg = &next
		if a.Volumes && key == "v" {
			return m, tickCmd(m.opts.ArmDelay, armMsg{})
		}
	}
	return m, nil
}
