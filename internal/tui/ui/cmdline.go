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
	"unicode"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/docker/compose/v5/internal/tui/catalog"
	"github.com/docker/compose/v5/internal/tui/ui/theme"
)

// maxHistory bounds the command history, kept in memory for the session.
const maxHistory = 50

// maxSuggest is how many suggestions the palette shows at once.
const maxSuggest = 8

// palette is the command line opened with `:` (or ctrl+p): every command of the Compose CLI, typed with its flags,
// validated against the coverage matrix, with the exact CLI shown before it runs. It is the one entry point that
// lists everything the TUI can do; the single keys are shortcuts to it.
type palette struct {
	text string
	sel  int
	// hist is where the history walk is (-1 when not walking).
	hist int
}

// openPalette opens the command line on the empty text.
func (m Model) openPalette() Model {
	m.pal = &palette{hist: -1}
	return m
}

// paletteBindings feed the footer while the command line is open.
func paletteBindings() []binding {
	return []binding{
		{Cap: "enter", Label: "run", Group: groupAct, Prio: 1},
		{Cap: "tab", Label: "complete", Group: groupAct, Prio: 1},
		{Cap: "↑/↓", Label: "choose", Group: groupAct, Prio: 1},
		{Cap: "esc", Label: "close", Group: groupGlobal, Prio: 1},
	}
}

// paletteKey handles a key while the command line is open: it has the keyboard.
func (m Model) paletteKey(k tea.KeyPressMsg) (Model, tea.Cmd) {
	p := *m.pal
	key := k.String()
	rows := m.suggestions(p.text)
	switch key {
	case "esc":
		m.pal = nil
		return m, nil
	case "enter":
		return m.submitPalette(p, rows)
	case "tab":
		p.text = m.complete(p, rows)
	case "down", "ctrl+n":
		if len(rows) > 0 {
			p.sel = (p.sel + 1) % len(rows)
		} else if p.hist >= 0 {
			p = m.walkHistory(p, -1)
		}
	case "up", "ctrl+p":
		switch {
		case len(rows) > 0 && p.hist < 0 && !m.pastName(p.text):
			p.sel = (p.sel + len(rows) - 1) % len(rows)
		default:
			p = m.walkHistory(p, 1)
		}
	case "backspace":
		p.text = dropLast(p.text)
		p.sel, p.hist = 0, -1
	case "ctrl+u":
		p.text, p.sel, p.hist = "", 0, -1
	case "ctrl+w":
		p.text = strings.TrimRight(p.text, " ")
		if i := strings.LastIndexByte(p.text, ' '); i >= 0 {
			p.text = p.text[:i+1]
		} else {
			p.text = ""
		}
		p.sel, p.hist = 0, -1
	default:
		if t := k.Text; t != "" && !k.Mod.Contains(tea.ModCtrl) && !k.Mod.Contains(tea.ModAlt) {
			p.text = appendTyped(p.text, t)
			p.sel, p.hist = 0, -1
		}
	}
	m.pal = &p
	return m, nil
}

// typed keeps what a key typed that a one-line input can take.
func typed(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r < 0x20 || r == 0x7f || (r >= 0x80 && r <= 0x9f):
		case unicode.In(r, unicode.Cf, unicode.Zl, unicode.Zp):
			// invisible format characters, bidi controls and line separators: they could reorder or hide the CLI shown
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// maxLine bounds the text of the command line and every history entry.
const maxLine = 1024

// appendTyped adds typed text to the line, up to maxLine bytes.
func appendTyped(text, add string) string {
	add = typed(add)
	if room := maxLine - len(text); len(add) > room {
		add = strings.ToValidUTF8(add[:max(room, 0)], "")
	}
	return text + add
}

func dropLast(s string) string {
	if s == "" {
		return s
	}
	_, n := utf8.DecodeLastRuneInString(s)
	return s[:len(s)-n]
}

// pastName is whether the text has got past the command name (a space follows a known command).
func (m Model) pastName(text string) bool {
	toks, _ := catalog.Tokenize(text)
	if _, _, ok := catalog.Lookup(toks); !ok {
		return false
	}
	return strings.HasSuffix(text, " ") || len(toks) > 1
}

// walkHistory moves in the history: dir 1 goes back in time.
func (m Model) walkHistory(p palette, dir int) palette {
	if len(m.history) == 0 {
		return p
	}
	i := p.hist + dir
	switch {
	case i < 0:
		p.text, p.hist = "", -1
	case i < len(m.history):
		p.hist = i
		p.text = m.history[len(m.history)-1-i]
	}
	return p
}

// suggestion is one row of the palette: a command to complete, a flag, or a service.
type suggestion struct {
	text   string // replaces the word being typed
	label  string
	detail string
	tone   theme.Token
}

// suggestions are the completions for the text: commands while the name is typed, then flags and services.
func (m Model) suggestions(text string) []suggestion {
	toks, err := catalog.Tokenize(text)
	if err != nil {
		return nil
	}
	cmd, rest, ok := catalog.Lookup(toks)
	if !ok || (!strings.HasSuffix(text, " ") && len(toks) == len(strings.Fields(cmd.ID)) && len(rest) == 0 && !exactOnly(text, cmd)) {
		return m.commandSuggestions(text)
	}
	word := ""
	if !strings.HasSuffix(text, " ") && len(rest) > 0 {
		word = rest[len(rest)-1]
	}
	if f, ok := awaitedValue(cmd, rest, word != ""); ok { // the word being typed is the value of a flag
		return valueSuggestions(f, word)
	}
	if strings.HasPrefix(word, "-") {
		return flagSuggestions(cmd, word)
	}
	var out []suggestion
	if strings.Contains(cmd.Scope, "services") {
		for _, r := range m.serviceRows() {
			if (r.isService() || cmd.ID == "run" || cmd.ID == "logs") && strings.HasPrefix(r.Name, word) && !slices.Contains(rest, r.Name) {
				out = append(out, suggestion{text: r.Name, label: r.Name, detail: "service", tone: theme.Sub})
			}
		}
	}
	return out
}

// valueSuggestions are the choices of a flag whose value is being typed.
func valueSuggestions(f catalog.Flag, word string) []suggestion {
	var out []suggestion
	for _, c := range f.Choices {
		if strings.HasPrefix(c, word) && c != "*" {
			out = append(out, suggestion{text: c, label: c, detail: "--" + f.Name, tone: theme.Sub})
		}
	}
	return out
}

// flagSuggestions are the flags of the command that start with what is typed.
func flagSuggestions(cmd catalog.Command, word string) []suggestion {
	var out []suggestion
	for _, f := range cmd.UsableFlags() {
		name := "--" + f.Name
		if strings.HasPrefix(name, word) {
			d := kindHint(f)
			if f.Short != "" {
				d = "-" + f.Short + " " + d
			}
			out = append(out, suggestion{text: name, label: name, detail: d, tone: theme.Sub})
		}
	}
	return out
}

// awaitedValue is the flag whose value is being typed: the word before the current one is a flag that takes a value.
func awaitedValue(cmd catalog.Command, rest []string, typing bool) (catalog.Flag, bool) {
	prev := len(rest) - 1
	if typing {
		prev--
	}
	if prev < 0 || !strings.HasPrefix(rest[prev], "-") || strings.Contains(rest[prev], "=") || rest[prev] == "--" {
		return catalog.Flag{}, false
	}
	f, ok := cmd.Flag(strings.TrimLeft(rest[prev], "-"))
	return f, ok && f.Kind != catalog.Bool
}

// exactOnly is whether the text is a command that is also the prefix of others ("up" and "unpause" do not collide,
// "pull" and "push" do not either, but "ps" and "pause"...): an exact name counts as the command.
func exactOnly(text string, cmd catalog.Command) bool {
	return strings.TrimSpace(text) == cmd.ID
}

func kindHint(f catalog.Flag) string {
	switch f.Kind {
	case catalog.Int:
		return "number"
	case catalog.Text:
		return "text"
	case catalog.List:
		return "text (repeatable)"
	case catalog.Choice:
		return strings.Join(f.Choices, "|")
	case catalog.Bool:
	}
	return "switch"
}

func (m Model) commandSuggestions(text string) []suggestion {
	var out []suggestion
	for _, c := range catalog.Match(text) {
		s := suggestion{text: c.ID, label: c.ID, detail: c.Where, tone: theme.Plain}
		switch c.Effective() {
		case catalog.Planned:
			s.detail, s.tone = "not available yet ("+c.Iter+")", theme.Muted
		case catalog.Partial, catalog.Covered:
			s.detail = c.Where
		case catalog.Inherit, catalog.NotApplicable:
		}
		out = append(out, s)
	}
	slices.SortStableFunc(out, func(a, b suggestion) int { return toneRank(a.tone) - toneRank(b.tone) })
	return out
}

func toneRank(t theme.Token) int {
	if t == theme.Muted {
		return 1
	}
	return 0
}

// complete is the text after tab: the selected suggestion replaces the word being typed.
func (m Model) complete(p palette, rows []suggestion) string {
	if len(rows) == 0 {
		return p.text
	}
	s := rows[min(p.sel, len(rows)-1)]
	if toks, _ := catalog.Tokenize(p.text); len(toks) == 0 || !m.pastName(p.text) && !catalogHas(toks) {
		return s.text + " "
	}
	if strings.HasSuffix(p.text, " ") {
		return p.text + s.text + " "
	}
	if i := strings.LastIndexByte(p.text, ' '); i >= 0 && m.pastName(p.text) {
		return p.text[:i+1] + s.text + " "
	}
	return s.text + " "
}

func catalogHas(toks []string) bool {
	_, _, ok := catalog.Lookup(toks)
	return ok
}

// submitPalette runs the line, or completes the command name when the line is still only a prefix of one.
func (m Model) submitPalette(p palette, rows []suggestion) (Model, tea.Cmd) {
	toks, err := catalog.Tokenize(p.text)
	if err != nil {
		return m.setFlash(flashWarn, err.Error(), ""), nil
	}
	if _, _, ok := catalog.Lookup(toks); !ok {
		if len(rows) > 0 {
			p.text, p.sel = rows[min(p.sel, len(rows)-1)].text+" ", 0
			m.pal = &p
			return m, nil
		}
		if len(toks) == 0 {
			return m, nil
		}
		return m.setFlash(flashWarn, fmt.Sprintf("unknown command %q: type a name, tab completes", toks[0]), ""), nil
	}
	inv, err := catalog.Parse(p.text)
	if err != nil {
		return m.setFlash(flashWarn, err.Error(), ""), nil
	}
	m.pal = nil
	m.history = append(slices.Clone(m.history), strings.TrimSpace(p.text))
	if len(m.history) > maxHistory {
		m.history = slices.Clone(m.history[len(m.history)-maxHistory:])
	}
	return m.runInvocation(inv)
}

// preview is what the command line would run: the exact CLI, or why it cannot; hint is said when no process runs.
func (m Model) preview(text string) (cli, problem, hint string) {
	toks, err := catalog.Tokenize(text)
	if err != nil || len(toks) == 0 {
		return "", "", ""
	}
	if _, _, ok := catalog.Lookup(toks); !ok {
		return "", "", ""
	}
	inv, err := catalog.Parse(text)
	if err != nil {
		return "", err.Error(), ""
	}
	a, why := m.refusal(inv)
	if why != "" {
		return "", why, ""
	}
	switch inv.Command.ID {
	case "ls":
		return "", "", "shows the list of projects (no process runs: the classic ls prints it)"
	case "ps":
		return "", "", "shows the services of the project (no process runs: the classic ps prints them)"
	}
	return a.CLI(), "", ""
}

// paletteInner is the width of the content of the command line box.
func (m Model) paletteInner() int { return min(m.w-8, 92) }

// cliLines is the CLI as lines of the box: wrapped, never cut.
func (m Model) cliLines(cli string) []string {
	var out []string
	for _, l := range strings.Split(ansi.Wrap("$ "+cli, max(m.paletteInner()-4, 8), ""), "\n") {
		out = append(out, "  "+l)
	}
	return out
}

// previewFits says whether the whole CLI can be shown in the box next to the line being typed.
func (m Model) previewFits(cli string) bool {
	return 4+len(m.cliLines(cli)) <= m.h-4 // the line, a blank, a blank and "Runs", the CLI, in the box inside the border
}

// paletteBox is the overlay of the command line.
func (m Model) paletteBox(screenRows int) (out []string, x, y int) {
	th, p := m.th, m.pal
	inner := m.paletteInner()
	cli, problem, hint := m.preview(p.text)
	bottom := []string{""}
	switch {
	case problem != "":
		bottom = append(bottom, wrapLine(th.Style(theme.Error).Render(problem), inner-2)...)
	case cli != "":
		bottom = append(bottom, plain(th, theme.Muted, "Runs"))
		for _, l := range m.cliLines(cli) {
			bottom = append(bottom, plain(th, theme.Sub, l))
		}
	case hint != "":
		bottom = append(bottom, wrapLine(plain(th, theme.Muted, hint), inner-2)...)
	default:
		bottom = append(bottom, plain(th, theme.Muted, "a docker compose command, flags as on the command line"))
	}
	rows := m.suggestions(p.text)
	room := max(0, screenRows-4-2-len(bottom)) // what the box leaves to the suggestions
	n := min(maxSuggest, room)
	if len(rows) > n && n > 0 {
		n = min(n, room-1) // the line that says how many more
	}
	sel := min(p.sel, max(0, len(rows)-1))
	start := max(0, min(sel-n+1, len(rows)-n))
	if sel < start {
		start = sel
	}
	text := p.text
	if avail := inner - 5; ansi.StringWidth(text) > avail { // the end of the line is what is being typed
		text = ansi.TruncateLeft(text, ansi.StringWidth(text)-(avail-1), "…")
	}
	lines := []string{plain(th, theme.Accent, ":") + " " + text + plain(th, theme.Accent, caret(th)), ""}
	shown := rows[start:min(len(rows), start+n)]
	width := 0
	for _, s := range shown {
		width = max(width, ansi.StringWidth(s.label))
	}
	for i, s := range shown {
		mark := "  "
		if start+i == sel {
			mark = plain(th, theme.Accent, th.Cursor()+" ")
		}
		lines = append(lines, m.rowZone("c", start+i, mark+plain(th, s.tone, pad(s.label, width, false, nil))+"  "+plain(th, theme.Muted, s.detail)))
	}
	if len(rows) > len(shown) && n > 0 {
		lines = append(lines, plain(th, theme.Muted, fmt.Sprintf("  … %d more: keep typing", len(rows)-len(shown))))
	}
	if len(rows) == 0 && strings.TrimSpace(p.text) == "" {
		lines = append(lines, plain(th, theme.Muted, "no command"))
	}
	lines = append(lines, bottom...)
	h := min(len(lines)+2, screenRows-2)
	out = box(th, th.Header().Render("Command"), plain(th, theme.Muted, "enter / esc"), lines, inner+2, h, theme.Accent)
	return out, (m.w - inner - 2) / 2, max(0, min(2, screenRows-h))
}

// caret is the text cursor of the command line.
func caret(th theme.Theme) string {
	if th.ASCII {
		return "_"
	}
	return "▏"
}
