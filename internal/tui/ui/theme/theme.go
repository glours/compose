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
	"fmt"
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
	Sub
	Faint
	Border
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
	// Completed is a run-to-completion service that ended well; Inactive one the active profiles leave out.
	Completed
	Inactive
)

// Theme resolves tokens and glyphs for one terminal.
type Theme struct {
	// Dark is the terminal background; true until the terminal answers.
	Dark bool
	// NoColor drops every colour; bold, faint and reverse video remain.
	NoColor bool
	// ASCII selects the ASCII glyph set.
	ASCII bool
	// Dim blends every colour towards the background: the screen behind a modal.
	Dim bool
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

// Palette is the set of colours of one theme: the tokens of the design system.
// Hex values are downsampled by Lip Gloss to what the terminal supports.
type Palette struct {
	Bg, Panel, Fg, Sub, Muted, Faint, Border, Accent, OnAccent, FocusBg color.Color
	OK, Warn, Err, ErrBg, WarnBg, OKBg, KeyBg                           color.Color
	Svc                                                                 [8]color.Color
}

func hex(s string) color.Color { return lipgloss.Color(s) }

//nolint:dupl // two palettes have the same shape by design
var darkPalette = Palette{
	Bg: hex("#0D1117"), Panel: hex("#161B22"), Fg: hex("#E6EDF3"), Sub: hex("#A3AEBB"), Muted: hex("#6E7681"),
	Faint: hex("#30363D"), Border: hex("#30363D"), Accent: hex("#4C8DFF"), OnAccent: hex("#FFFFFF"), FocusBg: hex("#172540"),
	OK: hex("#56D364"), Warn: hex("#E3B341"), Err: hex("#FF7B72"),
	ErrBg: hex("#3A1D21"), WarnBg: hex("#3A2E12"), OKBg: hex("#12321C"), KeyBg: hex("#262C36"),
	Svc: [8]color.Color{hex("#79C0FF"), hex("#F778BA"), hex("#D2A8FF"), hex("#56D4DD"), hex("#FFA657"), hex("#A5D6A7"), hex("#FFD580"), hex("#B4A7FF")},
}

//nolint:dupl // two palettes have the same shape by design
var lightPalette = Palette{
	Bg: hex("#FFFFFF"), Panel: hex("#F6F8FA"), Fg: hex("#1F2328"), Sub: hex("#4B5563"), Muted: hex("#8C959F"),
	Faint: hex("#D8DEE4"), Border: hex("#D0D7DE"), Accent: hex("#1D63ED"), OnAccent: hex("#FFFFFF"), FocusBg: hex("#E3EDFF"),
	OK: hex("#1A7F37"), Warn: hex("#9A6700"), Err: hex("#CF222E"),
	ErrBg: hex("#FFEBE9"), WarnBg: hex("#FFF8C5"), OKBg: hex("#DAFBE1"), KeyBg: hex("#EAEEF2"),
	Svc: [8]color.Color{hex("#0969DA"), hex("#BF3989"), hex("#8250DF"), hex("#1B7C83"), hex("#BC4C00"), hex("#2F7D32"), hex("#9A6700"), hex("#6639BA")},
}

// P is the palette of the theme: light or dark, and blended towards the
// background when Dim is set (the screen behind a modal).
func (t Theme) P() Palette {
	p := lightPalette
	if t.Dark {
		p = darkPalette
	}
	if !t.Dim {
		return p
	}
	k := 0.62
	if !t.Dark {
		k = 0.70
	}
	mix := func(c color.Color) color.Color { return blend(c, p.Bg, k) }
	d := p
	d.Fg, d.Sub, d.Muted, d.Faint, d.Border = mix(p.Fg), mix(p.Sub), mix(p.Muted), mix(p.Faint), mix(p.Border)
	d.Accent, d.OnAccent, d.FocusBg, d.OK, d.Warn, d.Err = mix(p.Accent), mix(p.OnAccent), mix(p.FocusBg), mix(p.OK), mix(p.Warn), mix(p.Err)
	d.ErrBg, d.WarnBg, d.OKBg, d.KeyBg = mix(p.ErrBg), mix(p.WarnBg), mix(p.OKBg), mix(p.KeyBg)
	for i := range d.Svc {
		d.Svc[i] = mix(p.Svc[i])
	}
	return d
}

func blend(a, b color.Color, k float64) color.Color {
	ar, ag, ab, _ := a.RGBA()
	br, bg, bb, _ := b.RGBA()
	f := func(x, y uint32) uint8 { return uint8(float64(x>>8)*(1-k) + float64(y>>8)*k + 0.5) }
	return hex(fmt.Sprintf("#%02X%02X%02X", f(ar, br), f(ag, bg), f(ab, bb)))
}

// Color is the colour of a role, nil when there is none (no colour mode, or
// the terminal's own foreground for Plain).
func (t Theme) Color(tok Token) color.Color {
	if t.NoColor {
		return nil
	}
	p := t.P()
	switch tok {
	case OK:
		return p.OK
	case Warn:
		return p.Warn
	case Error:
		return p.Err
	case Muted:
		return p.Muted
	case Accent:
		return p.Accent
	case Sub:
		return p.Sub
	case Faint:
		return p.Faint
	case Border:
		return p.Border
	}
	if t.Dim {
		return p.Fg
	}
	return nil
}

// Fill is the background of a tone, nil when there is none.
func (t Theme) Fill(tok Token) color.Color {
	if t.NoColor {
		return nil
	}
	p := t.P()
	switch tok {
	case OK:
		return p.OKBg
	case Warn:
		return p.WarnBg
	case Error:
		return p.ErrBg
	case Accent:
		return p.Accent
	case Muted, Sub:
		return p.KeyBg
	}
	return nil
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
	if c := t.Color(tok); c != nil {
		s = s.Foreground(c)
	}
	return s
}

// Header is the style of table headers and titles.
func (t Theme) Header() lipgloss.Style { return t.Style(Plain).Bold(true) }

// SelectedRow is the style of the row under the cursor: bold with a subtle
// background, applied under the cell colours (a reverse bar would hide them).
func (t Theme) SelectedRow() lipgloss.Style {
	s := lipgloss.NewStyle().Bold(true)
	if t.NoColor {
		return s
	}
	return s.Background(t.P().FocusBg)
}

// Keycap is the style of a key in the footer and the help.
func (t Theme) Keycap() lipgloss.Style {
	s := t.Style(Plain).Bold(true)
	if t.NoColor {
		return s
	}
	return s.Background(t.P().KeyBg).Foreground(t.P().Fg)
}

// Pill is the style of a badge of the given tone: a coloured surface with bold text.
func (t Theme) Pill(tok Token) lipgloss.Style {
	s := lipgloss.NewStyle().Bold(true)
	if t.NoColor {
		return s
	}
	p := t.P()
	switch tok {
	case Accent:
		return s.Background(p.Accent).Foreground(p.OnAccent)
	case OK:
		return s.Background(p.OKBg).Foreground(p.OK)
	case Warn:
		return s.Background(p.WarnBg).Foreground(p.Warn)
	case Error:
		return s.Background(p.ErrBg).Foreground(p.Err)
	}
	return s.Background(p.KeyBg).Foreground(p.Sub)
}

// Cursor is the gutter marker of the selected row.
func (t Theme) Cursor() string {
	if t.ASCII {
		return ">"
	}
	return "▸"
}

// ServiceHue is the stable colour of the n-th service in log prefixes and tables.
func (t Theme) ServiceHue(n int) lipgloss.Style {
	if t.NoColor {
		return lipgloss.NewStyle()
	}
	return lipgloss.NewStyle().Foreground(t.P().Svc[((n%8)+8)%8])
}

// Symbols are the glyphs of the chrome; each has an ASCII fallback.
type Symbols struct {
	Logo, Sep, Crumb, Ellipsis, Dash, Rule string
	// Border is top-left, top-right, bottom-left, bottom-right, horizontal, vertical.
	Border [6]string
}

// Sym is the glyph set of the theme.
func (t Theme) Sym() Symbols {
	if t.ASCII {
		return Symbols{"*", "|", " > ", "...", "-", "-", [6]string{"+", "+", "+", "+", "-", "|"}}
	}
	return Symbols{"◆", "│", " › ", "…", "╌", "─", [6]string{"╭", "╮", "╰", "╯", "─", "│"}}
}

// Glyph is the glyph of a status.
func (t Theme) Glyph(k Kind) string {
	utf := [...]string{"·", "✔", "●", "◔", "↻", "✗", "■", "‖", "✓", "○"}
	ascii := [...]string{".", "+", "*", "~", "@", "x", "#", "=", "v", "-"}
	if t.ASCII {
		return ascii[k]
	}
	return utf[k]
}

// Token is the colour role of a status.
func (k Kind) Token() Token {
	switch k {
	case Healthy, Running, Completed:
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
