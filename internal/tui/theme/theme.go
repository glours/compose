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

// Package theme holds the design tokens of the TUI: colour roles, glyphs and
// the styles derived from them. It is the only place that builds colours.
package theme

import (
	"hash/fnv"

	"charm.land/lipgloss/v2"

	"github.com/docker/compose/v5/internal/tui/client"
)

// Options select the variant of the theme.
type Options struct {
	Dark bool
	// ASCII selects the ASCII glyph set (non-UTF-8 locales).
	ASCII bool
}

// Styles is the set of styles used by the views. Colour is dropped by the
// renderer (NO_COLOR, 16 colours...), the glyphs and the attributes below
// (bold, reverse, faint) are what remains.
type Styles struct {
	OK, Warn, Error, Muted, Accent lipgloss.Style
	Header                         lipgloss.Style
	Selected                       lipgloss.Style
	Border, BorderFocus            lipgloss.Style
	Services                       [8]lipgloss.Style
	ASCII                          bool
}

var hues = [8][2]string{ // dark, light
	{"#5fd7ff", "#0087af"},
	{"#d7af5f", "#875f00"},
	{"#af87ff", "#5f00af"},
	{"#ff87af", "#af005f"},
	{"#5fd787", "#00875f"},
	{"#ffaf5f", "#af5f00"},
	{"#87afff", "#0000af"},
	{"#d787d7", "#870087"},
}

// New builds the styles for o.
func New(o Options) Styles {
	ld := lipgloss.LightDark(o.Dark)
	fg := func(dark, light string) lipgloss.Style {
		return lipgloss.NewStyle().Foreground(ld(lipgloss.Color(light), lipgloss.Color(dark)))
	}
	s := Styles{
		OK:          fg("#5fd75f", "#008700"),
		Warn:        fg("#ffaf00", "#af5f00"),
		Error:       fg("#ff5f5f", "#d70000").Bold(true),
		Muted:       lipgloss.NewStyle().Faint(true),
		Accent:      fg("#5fafff", "#0050af").Bold(true),
		Header:      lipgloss.NewStyle().Bold(true),
		Selected:    lipgloss.NewStyle().Reverse(true),
		Border:      lipgloss.NewStyle().Faint(true),
		BorderFocus: fg("#5fafff", "#0050af").Bold(true),
		ASCII:       o.ASCII,
	}
	for i, h := range hues {
		s.Services[i] = fg(h[0], h[1])
	}
	return s
}

// ForState returns the style of a state's glyph.
func (s Styles) ForState(st client.State) lipgloss.Style {
	switch st {
	case client.Healthy, client.Running:
		return s.OK
	case client.Starting, client.Restarting:
		return s.Warn
	case client.Unhealthy, client.Failed:
		return s.Error
	default:
		return s.Muted
	}
}

// Glyph returns the glyph of a state.
func (s Styles) Glyph(st client.State) string {
	if s.ASCII {
		return asciiGlyphs[st]
	}
	return unicodeGlyphs[st]
}

// ServiceStyle returns a stable style for a service by its position.
func (s Styles) ServiceStyle(index int) lipgloss.Style {
	if index < 0 {
		index = 0
	}
	return s.Services[index%len(s.Services)]
}

// HashIndex gives a stable index for a name, for services not in the model.
func HashIndex(name string) int {
	h := fnv.New32a()
	_, _ = h.Write([]byte(name))
	return int(h.Sum32() % 8)
}

var unicodeGlyphs = map[client.State]string{
	client.Healthy:    "✔",
	client.Running:    "●",
	client.Starting:   "◔",
	client.Restarting: "↻",
	client.Unhealthy:  "✗",
	client.Failed:     "✗",
	client.Stopped:    "■",
	client.Paused:     "‖",
	client.NotCreated: "·",
}

var asciiGlyphs = map[client.State]string{
	client.Healthy:    "+",
	client.Running:    "*",
	client.Starting:   "~",
	client.Restarting: "@",
	client.Unhealthy:  "x",
	client.Failed:     "x",
	client.Stopped:    "#",
	client.Paused:     "=",
	client.NotCreated: ".",
}
