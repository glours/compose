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
	// armedAt is when `y` starts to count: deleting volumes re-arms the dialog.
	armedAt time.Time
}

type armMsg struct{}

func (d dialog) tone() theme.Token {
	if d.down != nil && d.down.Volumes {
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
		return m.startOp(*d.down)
	case "v", "o":
		if d.down == nil {
			return m, nil
		}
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
	if m.dlg != nil && m.dlg.prompt != nil {
		return m, replyCmd(p, p.Default)
	}
	m.dlg = &dialog{title: "Compose asks", body: []string{p.Message}, prompt: p, armedAt: m.opts.Clock()}
	return m, nil
}

// dialogBox is the overlay: a box in the accent colour, red when data would be lost.
func (m Model) dialogBox(screenRows int) (out []string, x, y int) {
	th, d := m.th, m.dlg
	inner := min(m.w-8, 74)
	var lines []string
	cli := ""
	if d.down != nil {
		lines = d.downLines(th)
		cli = d.down.CLI()
	} else {
		lines = []string{d.body[0]}
	}
	lines = append(lines, "")
	if cli != "" {
		lines = append(lines, plain(th, theme.Muted, "Runs"), "  "+plain(th, theme.Sub, "$ "+cli), "")
		lines = append(lines, keycap(th, "v")+" "+plain(th, theme.Sub, "volumes")+"   "+keycap(th, "o")+" "+plain(th, theme.Sub, "orphans"))
		lines = append(lines, "")
	}
	confirm := keycap(th, "y") + " " + plain(th, theme.Sub, "confirm")
	if !d.armed(m.opts.Clock()) {
		confirm = plain(th, theme.Muted, "wait… (read what is deleted)")
	}
	lines = append(lines, confirm+"   "+keycap(th, "esc")+" "+plain(th, theme.Sub, "cancel"))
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
