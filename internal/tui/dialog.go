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
		if m.running("down") {
			return nil
		}
		return m.down(req)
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

// dialogView renders the dialog as a box of at most w columns.
func (m *Model) dialogView(w int) []string {
	d := m.dialog
	width := min(w-4, 66)
	check := func(on bool) string {
		if on {
			return "[x]"
		}
		return "[ ]"
	}
	count := "its containers"
	if m.loaded {
		count = fmt.Sprintf("%d containers", len(m.containers))
	}
	vols := "none declared"
	if len(m.project.Volumes) > 0 {
		vols = strings.Join(m.project.Volumes, " "+m.dot()+" ")
	}
	imgs := "none"
	if d.images != "" {
		imgs = d.images
	}
	confirm := "[ Down y ]"
	if !d.armed {
		confirm = "[ Down y ] (armed in 1s)"
	}
	lines := []string{
		"",
		fmt.Sprintf(" Stops and removes %s and the project's networks.", count),
		"",
		fmt.Sprintf(" %s v  remove named volumes %s data cannot be recovered:", check(d.volumes), m.dot()),
		"        " + vols,
		fmt.Sprintf(" %s i  remove images: %s (none %s local %s all)", check(d.images != ""), imgs, m.pick("▸", ">"), m.pick("▸", ">")),
		fmt.Sprintf(" %s o  remove orphans", check(d.orphans)),
		"",
		" $ " + downCmdline(d.request()),
		"",
		"   [ Cancel esc ]    " + confirm,
	}
	title := "Down project \"" + m.trunc(oneLine(m.project.Name), 20) + "\""
	if d.destructive() {
		title += " " + m.dash() + " DESTROYS DATA"
	}
	style := m.th.BorderFocus
	if d.destructive() {
		style = m.th.Error
	}
	hz, vt, tl, tr, bl, br := "─", "│", "┌", "┐", "└", "┘"
	if m.opts.ASCII {
		hz, vt, tl, tr, bl, br = "-", "|", "+", "+", "+", "+"
	}
	inner := width - 2
	top := tl + hz + title + " "
	top += strings.Repeat(hz, max(inner+1-lipgloss.Width(top), 0)) + tr
	out := []string{style.Render(ansi.Truncate(top, width, ""))}
	for _, l := range lines {
		out = append(out, style.Render(vt)+padTo(ansi.Truncate(l, inner, ""), inner)+style.Render(vt))
	}
	out = append(out, style.Render(bl+strings.Repeat(hz, inner)+br))
	return out
}

func (m *Model) dash() string { return m.pick("—", "-") }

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
		frame[r] = padTo(ansi.Truncate(padTo(left, x)+b+right, w, ""), w)
	}
	return frame
}
