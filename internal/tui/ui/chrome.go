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
	"strconv"
	"strings"

	"github.com/charmbracelet/x/ansi"

	cc "github.com/docker/compose/v5/internal/tui/composeclient"
	"github.com/docker/compose/v5/internal/tui/ui/theme"
)

// crumbParts are the views that led here: projects › shop › services.
func (m Model) crumbParts() []crumb {
	var parts []crumb
	for depth, v := range m.stack {
		switch v {
		case viewProjects:
			parts = append(parts, crumb{"projects", depth})
		case viewServices:
			parts = append(parts, crumb{m.project.Name, depth}, crumb{"services", depth})
		case viewLogs:
			parts = append(parts, crumb{"logs", depth})
		case viewBrowse:
			parts = append(parts, crumb{"open", depth})
		}
	}
	return parts
}

// crumb is a name of the breadcrumbs and the depth of the stack it leads back to.
type crumb struct {
	text  string
	depth int
}

// header is one row: the logo pill and where we are on the left, the engine
// and the mode badges on the right. The right part is never cut.
func (m Model) header() string {
	th := m.th
	sym := th.Sym()
	parts := m.crumbParts()
	crumbs := make([]string, len(parts))
	for i, p := range parts {
		if i == len(parts)-1 {
			crumbs[i] = th.Header().Render(p.text)
			continue
		}
		crumbs[i] = m.zone("c:"+strconv.Itoa(p.depth), plain(th, theme.Muted, p.text))
		if p.depth == len(m.stack)-1 { // the name of the view we are in
			crumbs[i] = plain(th, theme.Muted, p.text)
		}
	}
	left := pill(th, theme.Accent, sym.Logo+" compose") + " " + strings.Join(crumbs, plain(th, theme.Muted, sym.Crumb))
	if m.w >= wideMinW && m.hasProject && m.view() != viewProjects && m.view() != viewBrowse {
		dir, names := splitFiles(m.project.ConfigFiles, m.opts.Home)
		left += "  " + plain(th, theme.Muted, sym.Sep) + " " + plain(th, theme.Sub, dir) + "  " + plain(th, theme.Muted, filesSummary(names, 40))
	}

	build := func(withContext bool) string {
		var right []string
		if ctx := m.engine.info.Context; ctx != "" && withContext {
			right = append(right, plain(th, theme.Muted, "context ")+plain(th, theme.Sub, ctx))
		}
		engine := plain(th, theme.Muted, "engine ")
		switch {
		case m.stale:
			engine += th.Style(theme.Error).Bold(true).Render(th.Glyph(theme.Failed) + " down")
		default:
			if v := m.engine.info.Version; v != "" {
				engine += plain(th, theme.Sub, v) + " "
			}
			engine += plain(th, theme.OK, th.Glyph(theme.Running))
		}
		right = append(right, engine)
		var badges []string
		for _, b := range []struct {
			on   bool
			txt  string
			tone theme.Token
		}{{m.opts.ReadOnly, "READ-ONLY", theme.Warn}, {m.opts.DryRun, "DRY-RUN", theme.Warn}, {m.stale, "STALE", theme.Error}, {m.mouseOff, "MOUSE OFF", theme.Muted}} {
			if b.on {
				badges = append(badges, pill(th, b.tone, b.txt))
			}
		}
		return strings.Join(append([]string{strings.Join(right, " "+plain(th, theme.Faint, sym.Sep)+" ")}, badges...), " ")
	}
	// the context gives way before the breadcrumbs are cut
	r := build(true)
	if ansi.StringWidth(left)+ansi.StringWidth(r)+3 > m.w-2 {
		r = build(false)
	}
	return " " + lr(th, left, r, m.w-2) + " "
}

// statusLine is the row above the footer: the last message on the left, the
// facts of the view as chips on the right.
func (m Model) statusLine() string {
	chips := m.chips()
	left := ""
	if f := m.flash; f.Text != "" && (!m.stale || !strings.HasPrefix(f.Text, "engine unreachable")) {
		tok := map[flashLevel]theme.Token{flashInfo: theme.Sub, flashOK: theme.OK, flashWarn: theme.Warn, flashError: theme.Error}[f.Level]
		left = plain(m.th, tok, f.Text)
		if f.CLI != "" {
			left += "  " + plain(m.th, theme.Muted, f.CLI)
		}
	}
	if left != "" && ansi.StringWidth(left)+ansi.StringWidth(chips)+3 > m.w {
		chips = "" // the message wins over the chips
	}
	return " " + lr(m.th, left, chips, m.w-2) + " "
}

func (m Model) chips() string {
	th := m.th
	var parts []string
	add := func(tok theme.Token, s string) { parts = append(parts, plain(th, tok, s)) }
	switch m.view() {
	case viewProjects:
		if n := len(m.projectRows()); n > 0 {
			add(theme.Sub, fmt.Sprintf("%d %s", n, plural(n, "project")))
		}
	case viewServices:
		rows := m.serviceRows()
		add(theme.Sub, fmt.Sprintf("%d %s · %d containers", len(rows), plural(len(rows), "service"), len(m.containers)))
		if n := len(m.marked()); n > 0 {
			parts = append(parts, pill(th, theme.Accent, fmt.Sprintf("%d marked", n)))
		}
		if n := m.failing(); n > 0 {
			add(theme.Error, fmt.Sprintf("%s %d need attention", th.Glyph(theme.Failed), n))
		}
		if n := m.runningOps(); n > 0 {
			parts = append(parts, pill(th, theme.Accent, fmt.Sprintf("OPS %d", n)))
		}
	case viewLogs:
		if m.logs.follow {
			parts = append(parts, pill(th, theme.OK, "FOLLOW "+th.Glyph(theme.Running)))
		} else {
			parts = append(parts, pill(th, theme.Warn, fmt.Sprintf("PAUSED · %d back", m.logs.fromEnd)))
		}
		if m.logs.ring != nil {
			add(theme.Sub, fmt.Sprintf("%d %s", m.logs.ring.Len(), plural(m.logs.ring.Len(), "line")))
		}
	case viewBrowse:
		n := len(m.browse.dir.Entries)
		add(theme.Sub, fmt.Sprintf("%d %s", n, plural(n, "entry")))
	}
	return strings.Join(parts, plain(th, theme.Faint, "  "+th.Sym().Sep+"  "))
}

func plural(n int, word string) string {
	if n == 1 {
		return word
	}
	if strings.HasSuffix(word, "y") {
		return word[:len(word)-1] + "ies"
	}
	return word + "s"
}

// failing is the number of services that are failed or restarting.
func (m Model) failing() int {
	n := 0
	for _, r := range m.serviceRows() {
		if r.Kind == theme.Failed || r.Kind == theme.Restarting {
			n++
		}
	}
	return n
}

// alert is the red (or amber) row that says what is wrong right now.
type alert struct {
	on   bool
	tone theme.Token
	left []seg
	cap  []binding
	// target is 1 + the index of the service the banner is about (0: none): its keycaps act on that service.
	target int
}

func (a alert) render(th theme.Theme, w int, z zoneFunc) string {
	var keys []string
	for _, b := range a.cap {
		id := "k:" + capKey(b)
		if a.target > 0 && b.ID != actUpProject { // the whole project needs no target
			id = "t:" + strconv.Itoa(a.target-1) + ":" + capKey(b)
		}
		keys = append(keys, onFill(th, th.Fill(a.tone), seg{Text: " "})+z.wrap(id, keycap(th, b.Cap)+onFill(th, th.Fill(a.tone), seg{Text: " " + b.Label, Tok: theme.Sub})))
	}
	return banner(th, a.tone, a.left, strings.Join(keys, ""), w)
}

// alertSpec is the alert of the current view, if any: the engine being
// unreachable in every view, a failing service in the services view.
func (m Model) alertSpec() alert {
	th := m.th
	switch {
	case m.stale:
		cause := ""
		if m.staleCause != "" {
			cause = " · " + m.staleCause
		}
		return alert{on: true, tone: theme.Error, left: []seg{
			{Text: th.Glyph(theme.Failed) + " engine unreachable", Tok: theme.Error, Bold: true},
			{Text: " — retrying · the screen shows the last known state" + cause, Tok: theme.Sub},
		}}
	case m.view() == viewServices && m.hasProject && m.project.LoadErr != nil:
		return alert{on: true, tone: theme.Error, left: []seg{
			{Text: th.Glyph(theme.Failed) + " cannot load the compose file", Tok: theme.Error, Bold: true},
			{Text: " — " + invalidSummary(*m.project.LoadErr, m.opts.Home) + " · fix it and save: the TUI reloads by itself", Tok: theme.Sub},
		}}
	case m.view() == viewServices && m.hasProject && m.opFailed():
		o, _ := m.failedOp()
		a := alert{on: true, tone: theme.Error, left: []seg{
			{Text: th.Glyph(theme.Failed) + " " + o.label() + " failed", Tok: theme.Error, Bold: true},
			{Text: " — " + opFailure(o.Err), Tok: theme.Sub},
		}}
		retry := actUpProject
		if o.Action.Verb == cc.VerbRun {
			retry = actRunJob
		}
		if len(o.Action.Services) == 1 { // the keycaps act on the service that failed, not on the row under the cursor
			for i, r := range m.serviceRows() {
				if r.Name == o.Action.Services[0] {
					a.target = i + 1
				}
			}
		}
		for _, b := range viewBindings(viewServices, m.opts.ReadOnly) {
			if b.ID == retry || b.ID == actLogs {
				a.cap = append(a.cap, b)
			}
		}
		return a
	case m.view() == viewServices && m.hasProject && m.changed[m.project.Name]:
		return alert{on: true, tone: theme.Warn, left: []seg{
			{Text: th.Glyph(theme.Starting) + " " + m.project.Name + " changed on disk", Tok: theme.Warn, Bold: true},
			{Text: " — the screen shows the model loaded before · ", Tok: theme.Sub},
		}, cap: []binding{{Cap: "ctrl+r", Label: "reload"}}}
	case m.view() == viewServices && m.hasProject && m.planSummary() != "":
		a := alert{on: true, tone: theme.Warn, left: []seg{
			{Text: th.Glyph(theme.Starting) + " config changed", Tok: theme.Warn, Bold: true},
			{Text: " — " + m.planSummary(), Tok: theme.Sub},
		}}
		for _, b := range viewBindings(viewServices, m.opts.ReadOnly) {
			if b.ID == actUpProject {
				a.cap = append(a.cap, b)
			}
		}
		return a
	case m.view() == viewServices && m.hasProject:
		return m.serviceAlert()
	}
	return alert{}
}

// serviceAlert names the worst service when some need attention.
func (m Model) serviceAlert() alert {
	th := m.th
	rows := m.serviceRows()
	var worst *serviceRow
	worstAt, n := 0, 0
	for i := range rows {
		if rows[i].Kind != theme.Failed && rows[i].Kind != theme.Restarting {
			continue
		}
		n++
		if worst == nil || severity(rows[i].Kind) > severity(worst.Kind) {
			worst, worstAt = &rows[i], i
		}
	}
	if worst == nil {
		return alert{}
	}
	tone := theme.Error
	if worst.Kind == theme.Restarting {
		tone = theme.Warn
	}
	what := worst.State
	if worst.Health != "" && worst.Health != cc.HealthNone {
		what = worst.Health
	}
	a := alert{on: true, tone: tone, target: worstAt + 1, left: []seg{
		{Text: th.Glyph(worst.Kind) + " " + worst.Name, Tok: tone, Bold: true},
		{Text: " " + what, Tok: tone},
		{Text: fmt.Sprintf(" · %d of %d services need attention", n, len(rows)), Tok: theme.Sub},
	}}
	second := actRestart
	if worst.Job || worst.Spec.OneShot {
		second = actRunJob
	}
	for _, id := range []actionID{actLogs, second} {
		for _, b := range viewBindings(viewServices, m.opts.ReadOnly) {
			if b.ID == id {
				a.cap = append(a.cap, b)
			}
		}
	}
	return a
}

func (m Model) opFailed() bool {
	o, failed := m.failedOp()
	return failed && o.Action.Project == m.project.Name
}
