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

// Package theme is the single token set of the TUI: colours, glyphs, and the
// status vocabulary. Colour is never the only signal: every state has a glyph.
package theme

import (
	"image/color"
	"os"
	"strings"

	"charm.land/lipgloss/v2"
)

// Token is a semantic colour role.
type Token int

// The colour roles.
const (
	Plain Token = iota
	OK
	Warn
	Error
	Muted
	Accent
)

// Kind is a status of a service or container.
type Kind int

// The status vocabulary (UX_PROPOSALS §1.8).
const (
	NotCreated Kind = iota
	Healthy
	Running
	Starting
	Restarting
	Failed
	Stopped
	Paused
)

// Theme resolves tokens and glyphs for one terminal.
type Theme struct {
	// Dark is the terminal background; true until the terminal answers.
	Dark bool
	// NoColor drops every colour; bold, faint and reverse video remain.
	NoColor bool
	// ASCII selects the ASCII glyph set.
	ASCII bool
}

// Default is the theme assumed before the terminal answers: dark, UTF-8 when
// the locale says so, NO_COLOR honoured.
func Default() Theme {
	noColor := os.Getenv("NO_COLOR") != ""
	return Theme{Dark: true, NoColor: noColor, ASCII: !utf8Locale()}
}

func utf8Locale() bool {
	for _, k := range []string{"LC_ALL", "LC_CTYPE", "LANG"} {
		if v := os.Getenv(k); v != "" {
			v = strings.ToUpper(v)
			return strings.Contains(v, "UTF-8") || strings.Contains(v, "UTF8")
		}
	}
	// Windows terminals and macOS default to UTF-8.
	return true
}

func (t Theme) pick(light, dark string) color.Color {
	return lipgloss.LightDark(t.Dark)(lipgloss.Color(light), lipgloss.Color(dark))
}

// Style returns the style of a colour role.
func (t Theme) Style(tok Token) lipgloss.Style {
	s := lipgloss.NewStyle()
	if t.NoColor {
		if tok == Muted {
			return s.Faint(true)
		}
		return s
	}
	switch tok {
	case OK:
		return s.Foreground(t.pick("2", "10"))
	case Warn:
		return s.Foreground(t.pick("3", "11"))
	case Error:
		return s.Foreground(t.pick("1", "9"))
	case Muted:
		return s.Foreground(t.pick("245", "244")).Faint(false)
	case Accent:
		return s.Foreground(t.pick("4", "14"))
	default:
		return s
	}
}

// Header is the style of table headers and titles.
func (t Theme) Header() lipgloss.Style { return lipgloss.NewStyle().Bold(true) }

// Selected is the style of the row under the cursor.
func (t Theme) Selected() lipgloss.Style { return lipgloss.NewStyle().Reverse(true) }

// SelectedRow is the style of the row under the cursor: bold with a subtle
// background, applied under the cell colours (a reverse bar would hide them).
func (t Theme) SelectedRow() lipgloss.Style {
	s := lipgloss.NewStyle().Bold(true)
	if t.NoColor {
		return s
	}
	return s.Background(t.pick("254", "237"))
}

// Keycap is the style of a key in the footer and the help.
func (t Theme) Keycap() lipgloss.Style {
	s := lipgloss.NewStyle().Bold(true)
	if t.NoColor {
		return s
	}
	return s.Foreground(t.pick("4", "14")).Background(t.pick("254", "238"))
}

// Cursor is the gutter marker of the selected row.
func (t Theme) Cursor() string {
	if t.ASCII {
		return ">"
	}
	return "▸"
}

// ServiceHue is the stable colour of the n-th service in log prefixes.
func (t Theme) ServiceHue(n int) lipgloss.Style {
	if t.NoColor {
		return lipgloss.NewStyle()
	}
	hues := [8][2]string{{"1", "9"}, {"2", "10"}, {"3", "11"}, {"4", "12"}, {"5", "13"}, {"6", "14"}, {"130", "208"}, {"90", "177"}}
	h := hues[((n%8)+8)%8]
	return lipgloss.NewStyle().Foreground(t.pick(h[0], h[1]))
}

// Glyph is the glyph of a status.
func (t Theme) Glyph(k Kind) string {
	utf := [...]string{"·", "✔", "●", "◔", "↻", "✗", "■", "‖"}
	ascii := [...]string{".", "+", "*", "~", "@", "x", "#", "="}
	if t.ASCII {
		return ascii[k]
	}
	return utf[k]
}

// Token is the colour role of a status.
func (k Kind) Token() Token {
	switch k {
	case Healthy, Running:
		return OK
	case Starting, Restarting:
		return Warn
	case Failed:
		return Error
	default:
		return Muted
	}
}

// Classify maps what the engine reports to a status.
func Classify(state, health string, exitCode int) Kind {
	switch state {
	case "":
		return NotCreated
	case "paused":
		return Paused
	case "restarting":
		return Restarting
	case "dead":
		return Failed
	case "exited":
		if exitCode != 0 {
			return Failed
		}
		return Stopped
	case "created", "removing":
		return Stopped
	}
	switch health {
	case "unhealthy":
		return Failed
	case "starting":
		return Starting
	case "healthy":
		return Healthy
	}
	return Running
}

// Mark renders a status as glyph in its colour.
func (t Theme) Mark(k Kind) string { return t.Style(k.Token()).Render(t.Glyph(k)) }
