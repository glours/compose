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
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/docker/compose/v5/internal/tui/client"
	"github.com/docker/compose/v5/internal/tui/theme"
)

// armDelay is how long a confirmation ignores the confirm key after it opens
// and after a data-destroying option (volumes, images) is switched on, so that typed-ahead
// keys cannot confirm it. Every dialog also opens disarmed for that long.
const armDelay = time.Second

// confirmDialog asks for confirmation of a disruptive action. It prints the
// exact CLI equivalent and keeps data-destroying options opt-in.
type confirmDialog struct {
	seq     int // identifies the arming timer
	armed   bool
	volumes bool
	images  string // "", "local", "all"
	orphans bool
}

func (d *confirmDialog) destructive() bool { return d.volumes || d.images != "" }

func (d *confirmDialog) request() client.DownRequest {
	return client.DownRequest{Volumes: d.volumes, Images: d.images, RemoveOrphans: d.orphans}
}

type armMsg struct{ seq int }

// openDown opens the confirmation of `down`.
func (m *Model) openDown() tea.Cmd {
	if m.blocked("down") {
		return nil
	}
	m.dialogSeq++
	m.dialog = &confirmDialog{}
	return m.disarm() // typed-ahead keys never reach the confirmation
}

// disarm makes the dialog ignore the confirm key for armDelay.
func (m *Model) disarm() tea.Cmd {
	m.dialogSeq++
	m.dialog.seq, m.dialog.armed = m.dialogSeq, false
	seq := m.dialog.seq
	return tea.Tick(armDelay, func(time.Time) tea.Msg { return armMsg{seq: seq} })
}

func (m *Model) onArm(msg armMsg) {
	if m.dialog != nil && m.dialog.seq == msg.seq {
		m.dialog.armed = true
	}
}

// onDialogKey handles the keys of the confirmation dialog, which swallows all
// of them.
func (m *Model) onDialogKey(msg tea.KeyPressMsg) tea.Cmd {
	d := m.dialog
	k := m.keys
	switch {
	case key.Matches(msg, k.Cancel):
		m.dialog = nil
	case key.Matches(msg, k.Confirm):
		if !d.armed {
			return nil
		}
		req := d.request()
		m.dialog = nil
		return m.down(req)
	case key.Matches(msg, k.StopOnly):
		if !d.armed {
			return nil
		}
		m.dialog = nil
		return m.stop(nil)
	case key.Matches(msg, k.Volumes):
		d.volumes = !d.volumes
		return m.rearm()
	case key.Matches(msg, k.Images):
		d.images = map[string]string{"": "local", "local": "all", "all": ""}[d.images]
		return m.rearm()
	case key.Matches(msg, k.Orphans):
		d.orphans = !d.orphans
	}
	return nil
}

// rearm disarms the dialog when a destructive option is on.
func (m *Model) rearm() tea.Cmd {
	if m.dialog.destructive() {
		return m.disarm()
	}
	return nil // a non-destructive dialog keeps waiting for its timer
}

// dialogView renders the dialog as a panel of at most w columns.
func (m *Model) dialogView(w int) []string {
	d := m.dialog
	width := min(w-4, 66)
	pen := m.th.On(theme.Raised)
	destructive := d.destructive()
	check := func(on, risky bool) string {
		role := theme.Muted
		switch {
		case on && risky:
			role = theme.Err
		case on:
			role = theme.Accent
		}
		if on {
			return pen.Bold(role, "[x]")
		}
		return pen.Text(role, "[ ]")
	}
	opt := func(k string) string { return m.th.Keycap(k) + pen.Sp(1) }
	count := "its containers"
	if m.loaded {
		count = fmt.Sprintf("%d containers", len(m.containers))
	}
	volRole := theme.Sub
	if d.volumes {
		volRole = theme.Err
	}
	imgs := "none"
	if d.images != "" {
		imgs = d.images
	}
	imgRole := theme.Sub
	if d.images != "" {
		imgRole = theme.Err
	}
	cancel := m.th.On(theme.Key).Bold(theme.Fg, "[ Cancel esc ]")
	var confirm string
	switch {
	case !d.armed:
		confirm = m.th.On(theme.Key).Text(theme.Muted, "[ Down y ]") + pen.Text(theme.Muted, " (armed in 1s)")
	case destructive:
		confirm = m.th.On(theme.Danger).Bold(theme.Err, "[ Down y ]")
	default:
		confirm = m.th.On(theme.AccentFill).Bold(theme.OnAccent, "[ Down y ]")
	}
	lines := []string{
		"",
		pen.Text(theme.Fg, fmt.Sprintf("Stops and removes %s and the project's networks.", count)),
		"",
		check(d.volumes, true) + pen.Sp(1) + opt("v") + pen.Text(theme.Fg, "remove named volumes ") + pen.Text(theme.Muted, m.dot()+" ") + pen.Text(volRole, "data cannot be recovered:"),
		pen.Sp(8) + m.volumeList(width-12, volRole),
		check(d.images != "", true) + pen.Sp(1) + opt("i") + pen.Text(theme.Fg, "remove images: ") + pen.Bold(imgRole, imgs) +
			pen.Text(theme.Muted, fmt.Sprintf(" (none %s local %s all)", m.pick("▸", ">"), m.pick("▸", ">"))),
		check(d.orphans, false) + pen.Sp(1) + opt("o") + pen.Text(theme.Fg, "remove orphans"),
		pen.Sp(4) + opt("s") + pen.Text(theme.Fg, "stop only") + pen.Text(theme.Muted, " "+m.dot()+" keeps containers and data"),
		"",
		m.th.On(theme.Key).Text(theme.Sub, " $ "+downCmdline(d.request())+" "),
		"",
		pen.Sp(1) + cancel + pen.Sp(4) + confirm,
	}
	spec := panelSpec{
		title: pen.Bold(theme.Fg, "Down project \""+m.trunc(oneLine(m.project.Name), 20)+"\""),
		lines: lines, w: width, h: len(lines) + 2, pad: 1, focus: !destructive, danger: destructive, surface: theme.Raised,
	}
	if destructive {
		spec.right = m.th.On(theme.Danger).Bold(theme.Err, " DESTROYS DATA ")
	}
	return strings.Split(m.panel(spec), "\n")
}

// volumeList names the volumes `down --volumes` would remove, as many as fit
// followed by how many more there are.
func (m *Model) volumeList(w int, role theme.Role) string {
	pen := m.th.On(theme.Raised)
	vols := m.project.Volumes
	if len(vols) == 0 {
		return pen.Text(theme.Muted, "none declared")
	}
	sep := " " + m.dot() + " "
	var out []string
	used := 0
	for i, v := range vols {
		room := 0 // what the separator and the "+N more" that may follow need
		if i < len(vols)-1 {
			room = plainWidth(sep) + plainWidth(fmt.Sprintf(" +%d more", len(vols)-i-1))
		}
		if i == 0 {
			v = m.trunc(oneLine(v), w-room)
		}
		need := plainWidth(v) + room
		if i > 0 && used+need > w {
			return strings.Join(out, pen.Text(theme.Muted, sep)) + pen.Text(theme.Muted, fmt.Sprintf(" +%d more", len(vols)-i))
		}
		out = append(out, pen.Text(role, v))
		used += plainWidth(v) + plainWidth(sep)
	}
	return strings.Join(out, pen.Text(theme.Muted, sep))
}

// overlay draws box lines over the middle of the frame lines.
func overlay(frame []string, box []string, w int) []string {
	if len(box) == 0 {
		return frame
	}
	bw := lipgloss.Width(box[0])
	x := max((w-bw)/2, 0)
	y := max((len(frame)-len(box))/2, 0)
	for i, b := range box {
		r := y + i
		if r >= len(frame) {
			break
		}
		left := ansi.Truncate(frame[r], x, "")
		right := ansi.TruncateLeft(frame[r], x+bw, "")
		// a wide rune cut by the box edge must not widen the line
		frame[r] = padTo(ansi.Truncate(padTo(left, x)+ansi.ResetStyle+b+ansi.ResetStyle+right, w, ""), w)
	}
	return frame
}
