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
	"crypto/rand"
	"encoding/hex"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// The mouse works on zones: what is drawn says what it does. A widget wraps the
// text it draws in a zone (m.zone), an invisible, zero-width marker pair that
// names an intent; a frame composed with zones on is scanned into rectangles,
// and a click is resolved against them. So a click can only land on what is on
// the screen, at the place it is on the screen, whatever the layout, the
// terminal size or the symbols (ASCII or not). Every intent resolves to the key
// that does the same thing (handleKey), so the keyboard's gates (read-only,
// engine unreachable, one heavy operation per project, the armed delay of a
// dialog) apply to the mouse without a second implementation.
//
// Zone ids: "k:<key>" press a key, "t:<i>:<key>" press it on the service i, "r:<list>:<i>" a row of a list, "g:<i>" the
// mark gutter of a service, "c:<depth>" a breadcrumb, "n" a box that swallows the click.
// A marker carries a random tag of the process, so no text that reaches a frame
// (a compose file, an image name, a path, a file name) can contain one; and the
// frame that is shown is cleaned of every escape sequence but colours (see
// onlyColours), so such text cannot reach the terminal either.
var zoneTag = func() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}()

const zoneEnd = "\x1b\\"

var (
	zonePrefix = "\x1b_z" + zoneTag
	zoneStart  = zonePrefix + "s"
	zoneStop   = zonePrefix + "e"
)

const (

	// wheelRows is how many rows a notch of the wheel moves.
	wheelRows = 3
	// doubleClick is the longest time between two clicks on the same thing.
	doubleClick = 400 * time.Millisecond
)

// zone wraps s in the marker pair of an intent; a frame without zones (the one that is shown) is untouched.
func (m Model) zone(id, s string) string {
	if !m.zones || s == "" || id == "" {
		return s
	}
	return zoneStart + id + zoneEnd + s + zoneStop + zoneEnd
}

// zoneFunc is m.zone as a value, for the widgets that are not methods; nil wraps nothing.
type zoneFunc func(id, s string) string

func (z zoneFunc) wrap(id, s string) string {
	if z == nil {
		return s
	}
	return z(id, s)
}

// rowZone is a zone on the row i of a list.
func (m Model) rowZone(list string, i int, s string) string {
	return m.zone("r:"+list+":"+strconv.Itoa(i), s)
}

// hit is a rectangle of the screen, one row high, that does something when clicked.
type hit struct {
	x, y, w int
	id      string
}

// scanZones returns the frame without its markers and the zones in it.
func scanZones(frame string) (string, []hit) {
	lines := strings.Split(frame, "\n")
	var hits []hit
	type opened struct {
		id string
		x  int
	}
	for y, line := range lines {
		var b strings.Builder
		var stack []opened
		x := 0
		for {
			i := strings.Index(line, zonePrefix)
			if i < 0 {
				b.WriteString(line)
				break
			}
			b.WriteString(line[:i])
			x += ansi.StringWidth(line[:i])
			rest := line[i+len(zonePrefix):]
			j := strings.Index(rest, zoneEnd)
			if j < 0 {
				break // a marker that does not end: what follows is not text
			}
			body := rest[:j]
			line = rest[j+len(zoneEnd):]
			switch {
			case strings.HasPrefix(body, "s"):
				stack = append(stack, opened{id: body[1:], x: x})
			case body == "e" && len(stack) > 0:
				o := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				if x > o.x {
					hits = append(hits, hit{x: o.x, y: y, w: x - o.x, id: o.id})
				}
			}
		}
		lines[y] = b.String()
	}
	return strings.Join(lines, "\n"), hits
}

// regions are the zones of the screen as it is drawn now.
func (m Model) regions() []hit {
	m.zones = true
	_, hits := scanZones(m.frame())
	return hits
}

// hitAt is the intent under a cell: the narrowest zone that holds it, the last drawn among equals.
func hitAt(hits []hit, x, y int) (string, bool) {
	best := -1
	for i, h := range hits {
		if h.y == y && x >= h.x && x < h.x+h.w && (best < 0 || h.w <= hits[best].w) {
			best = i
		}
	}
	if best < 0 {
		return "", false
	}
	return hits[best].id, true
}

// click is the last click, to tell a double click.
type click struct {
	id string
	at time.Time
}

// onMouse handles a mouse message: left clicks and the wheel act, the rest (motion, release, other buttons) is ignored.
func (m Model) onMouse(msg tea.MouseMsg) (Model, tea.Cmd) {
	if m.mouseOff || m.w < minWidth || m.h < minHeight {
		return m, nil
	}
	mouse := msg.Mouse()
	switch msg.(type) {
	case tea.MouseWheelMsg:
		switch mouse.Button {
		case tea.MouseWheelUp:
			return m.wheel("up")
		case tea.MouseWheelDown:
			return m.wheel("down")
		}
	case tea.MouseClickMsg:
		if mouse.Button == tea.MouseLeft {
			return m.clickAt(mouse.X, mouse.Y)
		}
	}
	return m, nil
}

// wheel scrolls the help, the suggestions, the list or the logs of the current screen, wherever the pointer is.
func (m Model) wheel(dir string) (Model, tea.Cmd) {
	if m.dlg != nil {
		return m, nil
	}
	var cmds []tea.Cmd
	for range wheelRows {
		next, cmd := m.handleKey(synthKey(dir))
		m = next
		cmds = append(cmds, cmd)
	}
	return m, tea.Batch(cmds...)
}

// clickAt resolves a click on a cell.
func (m Model) clickAt(x, y int) (Model, tea.Cmd) {
	id, ok := hitAt(m.regions(), x, y)
	now := m.opts.Clock()
	double := ok && id == m.lastClick.id && now.Sub(m.lastClick.at) <= doubleClick
	m.lastClick = click{id: id, at: now}
	if double {
		m.lastClick = click{} // a third click is a first one
	}
	if !ok || id == "n" {
		if !ok && (m.help || m.dlg != nil || m.pal != nil) { // a click outside the box closes it, like esc
			return m.handleKey(synthKey("esc"))
		}
		return m, nil
	}
	return m.resolve(id, double)
}

// resolve does what a zone says.
func (m Model) resolve(id string, double bool) (Model, tea.Cmd) {
	kind, arg, _ := strings.Cut(id, ":")
	switch kind {
	case "k":
		return m.handleKey(synthKey(arg))
	case "t": // a key of a banner about a service: on that service, not on whatever the cursor is on
		return m.clickBanner(arg)
	case "g": // the gutter of a service: select it and mark it
		i, err := strconv.Atoi(arg)
		if err != nil {
			return m, nil
		}
		m.svcCur = m.svcCur.moved(i-m.svcCur.Row, len(m.serviceRows()), m.tableHeight())
		return m.handleKey(synthKey("space"))
	case "c":
		d, err := strconv.Atoi(arg)
		if err != nil {
			return m, nil
		}
		return m.popTo(d)
	case "r":
		return m.clickRow(arg, double)
	}
	return m, nil
}

// clickBanner presses a key of the banner on the service it names.
func (m Model) clickBanner(arg string) (Model, tea.Cmd) {
	idx, key, _ := strings.Cut(arg, ":")
	i, err := strconv.Atoi(idx)
	rows := m.serviceRows()
	if err != nil || i < 0 || i >= len(rows) {
		return m, nil
	}
	if len(m.marks) > 0 { // the keys act on the marked services: this one is not what the button says
		return m.setFlash(flashWarn, "services are marked: the keys act on them, not on "+rows[i].Name+" (esc forgets the marks)", ""), nil
	}
	m.svcCur = m.svcCur.moved(i-m.svcCur.Row, len(rows), m.tableHeight())
	return m.handleKey(synthKey(key))
}

// popTo goes back, like esc, until the stack is d+1 views deep.
func (m Model) popTo(depth int) (Model, tea.Cmd) {
	var cmds []tea.Cmd
	for range 2*len(m.stack) + 1 { // esc first forgets the marks: bounded, never a loop
		if len(m.stack) <= depth+1 {
			break
		}
		next, cmd := m.handleKey(synthKey("esc"))
		m = next
		cmds = append(cmds, cmd)
	}
	return m, tea.Batch(cmds...)
}

// clickRow selects a row of a list; a double click does what the view does with its row.
func (m Model) clickRow(arg string, double bool) (Model, tea.Cmd) {
	list, idx, _ := strings.Cut(arg, ":")
	i, err := strconv.Atoi(idx)
	if err != nil || i < 0 {
		return m, nil
	}
	enter := "enter"
	switch list {
	case "p":
		m.projCur = m.projCur.moved(i-m.projCur.Row, len(m.projectRows()), m.tableHeight())
	case "s":
		m.svcCur = m.svcCur.moved(i-m.svcCur.Row, len(m.serviceRows()), m.tableHeight())
		enter = "l" // a service has no default key but its logs
	case "c": // a suggestion of the command line
		p := *m.pal
		p.sel = i
		m.pal = &p
	case "f":
		return m.clickPicker(i, double)
	default:
		return m, nil
	}
	if !double {
		return m, nil
	}
	return m.handleKey(synthKey(enter))
}

// clickPicker moves the file picker to the row i of its window with its own down and up keys.
func (m Model) clickPicker(i int, double bool) (Model, tea.Cmd) {
	if m.browse.waiting {
		return m, nil
	}
	cur := -1
	for l, line := range m.pickerLines(m.w, m.layout().tableRows(viewBrowse)) {
		if strings.HasPrefix(ansi.Strip(line), m.th.Cursor()) {
			cur = l
		}
	}
	if cur < 0 {
		return m, nil
	}
	var cmds []tea.Cmd
	step := "down"
	if i < cur {
		step = "up"
	}
	for range max(cur-i, i-cur) {
		m.key = synthKey(step)
		next, cmd := m.browseNav()
		m = next
		cmds = append(cmds, cmd)
	}
	if double {
		next, cmd := m.handleKey(synthKey("enter"))
		return next, tea.Batch(append(cmds, cmd)...)
	}
	return m, tea.Batch(cmds...)
}

// keyNames are the keys that are not one character.
var keyNames = map[string]rune{
	"enter": tea.KeyEnter, "esc": tea.KeyEscape, "tab": tea.KeyTab, "backspace": tea.KeyBackspace,
	"up": tea.KeyUp, "down": tea.KeyDown, "left": tea.KeyLeft, "right": tea.KeyRight,
	"pgup": tea.KeyPgUp, "pgdown": tea.KeyPgDown, "home": tea.KeyHome, "end": tea.KeyEnd,
}

// synthKey is the key press a name stands for (the names tea.KeyPressMsg.String() gives).
func synthKey(name string) tea.KeyPressMsg {
	if name == "space" {
		return tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}
	}
	if code, ok := keyNames[name]; ok {
		return tea.KeyPressMsg{Code: code}
	}
	if rest, ok := strings.CutPrefix(name, "ctrl+"); ok && utf8.RuneCountInString(rest) == 1 {
		r, _ := utf8.DecodeRuneInString(rest)
		return tea.KeyPressMsg{Code: r, Mod: tea.ModCtrl}
	}
	r, n := utf8.DecodeRuneInString(name)
	if n == len(name) && r != utf8.RuneError {
		return tea.KeyPressMsg{Code: r, Text: name}
	}
	return tea.KeyPressMsg{}
}

// capKey is the key a keycap of the footer presses.
func capKey(b binding) string {
	if len(b.Keys) > 0 {
		return b.Keys[0]
	}
	if b.Cap == "↑/↓" {
		return "down"
	}
	return b.Cap
}
