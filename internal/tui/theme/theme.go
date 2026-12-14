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

// Package theme holds the design tokens of the TUI: the colour palette, the
// glyphs and the pens that paint text with them. It is the only place that
// builds colours.
//
// Text is painted with a [Pen]: one pen per surface (the plain terminal
// background, a selected row, a banner...), each segment going through the pen
// of the surface it is drawn on so that no segment leaves a hole in a filled
// area. Segments are flat, never nested.
package theme

import (
	"hash/fnv"
	"image/color"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/docker/compose/v5/internal/tui/client"
)

// Options select the variant of the theme.
type Options struct {
	Dark bool
	// ASCII selects the ASCII glyph set (non-UTF-8 locales).
	ASCII bool
	// NoColor drops every colour: bold, faint and reverse remain, with the
	// glyphs, to carry the meaning.
	NoColor bool
}

// Palette is the set of semantic colour tokens.
type Palette struct {
	Bg, Panel, Fg, Sub, Muted, Faint, Border, Accent, OnAccent, FocusBg color.Color
	OK, Warn, Err, ErrBg, WarnBg, OKBg, KeyBg                           color.Color
	Svc                                                                 [8]color.Color
}

func c(s string) color.Color { return lipgloss.Color(s) }

// The tokens of both variants, in the order of [fromHex]: Bg, Panel, Fg, Sub,
// Muted, Faint, Border, Accent, OnAccent, FocusBg, OK, Warn, Err, ErrBg,
// WarnBg, OKBg, KeyBg, then the eight service hues.
var (
	darkHex = []string{
		"#0D1117", "#161B22", "#E6EDF3", "#A3AEBB", "#6E7681", "#30363D", "#30363D", "#4C8DFF", "#FFFFFF", "#172540",
		"#56D364", "#E3B341", "#FF7B72", "#3A1D21", "#3A2E12", "#12321C", "#262C36",
		"#79C0FF", "#F778BA", "#D2A8FF", "#56D4DD", "#FFA657", "#A5D6A7", "#FFD580", "#B4A7FF",
	}
	lightHex = []string{
		"#FFFFFF", "#F6F8FA", "#1F2328", "#4B5563", "#8C959F", "#D8DEE4", "#D0D7DE", "#1D63ED", "#FFFFFF", "#E3EDFF",
		"#1A7F37", "#9A6700", "#CF222E", "#FFEBE9", "#FFF8C5", "#DAFBE1", "#EAEEF2",
		"#0969DA", "#BF3989", "#8250DF", "#1B7C83", "#BC4C00", "#2F7D32", "#9A6700", "#6639BA",
	}
)

// NewPalette returns the palette of the dark or of the light variant.
func NewPalette(dark bool) Palette {
	if dark {
		return fromHex(darkHex)
	}
	return fromHex(lightHex)
}

func fromHex(h []string) Palette {
	p := Palette{
		Bg: c(h[0]), Panel: c(h[1]), Fg: c(h[2]), Sub: c(h[3]), Muted: c(h[4]), Faint: c(h[5]), Border: c(h[6]), Accent: c(h[7]),
		OnAccent: c(h[8]), FocusBg: c(h[9]), OK: c(h[10]), Warn: c(h[11]), Err: c(h[12]), ErrBg: c(h[13]), WarnBg: c(h[14]), OKBg: c(h[15]), KeyBg: c(h[16]),
	}
	for i := range p.Svc {
		p.Svc[i] = c(h[17+i])
	}
	return p
}

// dimmed blends every token towards the background, to paint what is behind a modal.
func (p Palette) dimmed(dark bool) Palette {
	k := 0.62
	if !dark {
		k = 0.70
	}
	mix := func(x color.Color) color.Color { return blend(x, p.Bg, k) }
	d := p
	d.Panel, d.Fg, d.Sub, d.Muted, d.Faint, d.Border = mix(p.Panel), mix(p.Fg), mix(p.Sub), mix(p.Muted), mix(p.Faint), mix(p.Border)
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
	return color.RGBA{R: f(ar, br), G: f(ag, bg), B: f(ab, bb), A: 0xff}
}

// Role is what a piece of text means: it picks the foreground colour.
type Role uint8

// The roles.
const (
	Fg Role = iota
	Sub
	Muted
	Faint
	Border
	Accent
	OnAccent
	OK
	Warn
	Err
	numRoles
)

// Surface is what text is drawn on: it picks the background colour.
type Surface uint8

// The surfaces.
const (
	Plain      Surface = iota // the terminal's own background
	Focus                     // the selected row
	Raised                    // modals and chips
	Key                       // keycaps
	Danger                    // problem banners, destructive actions
	Caution                   // warnings
	Good                      // success
	AccentFill                // the active tab, the primary button
	numSurfaces
)

const gradientSteps = 64

// Styles is the theme: its pens, glyphs and tables. It is cheap to copy.
type Styles struct {
	ASCII, NoColor bool
	Dark           bool
	P              Palette
	pens           [numSurfaces]Pen
	grad           [gradientSteps]string
	dim            *Styles
}

// New builds the theme for o.
func New(o Options) Styles {
	s := build(o, NewPalette(o.Dark), false)
	d := build(o, NewPalette(o.Dark).dimmed(o.Dark), true)
	s.dim = &d
	return s
}

func build(o Options, p Palette, faint bool) Styles {
	s := Styles{ASCII: o.ASCII, NoColor: o.NoColor, Dark: o.Dark, P: p}
	for sf := Plain; sf < numSurfaces; sf++ {
		s.pens[sf] = s.newPen(sf, faint)
	}
	grad := lipgloss.Blend1D(gradientSteps, p.Accent, p.Svc[2])
	for i, g := range grad {
		s.grad[i] = ansi.NewStyle().ForegroundColor(g).String()
	}
	return s
}

// Dimmed is the theme of what is behind a modal.
func (s Styles) Dimmed() Styles {
	if s.dim == nil {
		return s
	}
	return *s.dim
}

// On returns the pen of a surface.
func (s Styles) On(sf Surface) Pen { return s.pens[sf] }

// Plain is the pen of the terminal background.
func (s Styles) Plain() Pen { return s.pens[Plain] }

// Pen paints text on one surface. Its zero value paints nothing.
type Pen struct {
	pre    [numRoles][2]string // by role, then bold
	svc    [8]string           // bold hues
	sp     string              // paints a space
	noCol  bool
	ascii  bool
	filled bool
}

func (s Styles) newPen(sf Surface, faintAll bool) Pen {
	p := s.P
	var bg color.Color
	reverse := false
	switch sf {
	case Focus:
		bg, reverse = p.FocusBg, true
	case Raised:
		bg = p.Panel
	case Key:
		bg, reverse = p.KeyBg, true
	case Danger:
		bg = p.ErrBg
	case Caution:
		bg = p.WarnBg
	case Good:
		bg = p.OKBg
	case AccentFill:
		bg, reverse = p.Accent, true
	case Plain:
	}
	fg := [numRoles]color.Color{p.Fg, p.Sub, p.Muted, p.Faint, p.Border, p.Accent, p.OnAccent, p.OK, p.Warn, p.Err}
	mk := func(col color.Color, bold, faint bool) string {
		st := ansi.NewStyle()
		switch {
		case s.NoColor:
			if reverse {
				st = st.Reverse(true)
			}
			if faint || faintAll {
				st = st.Faint()
			}
		default:
			st = st.ForegroundColor(col)
			if bg != nil {
				st = st.BackgroundColor(bg)
			}
		}
		if bold {
			st = st.Bold()
		}
		if len(st) == 0 {
			return ""
		}
		return st.String()
	}
	pen := Pen{noCol: s.NoColor, ascii: s.ASCII, filled: bg != nil}
	for r := Fg; r < numRoles; r++ {
		faint := r == Muted || r == Faint || r == Border
		pen.pre[r] = [2]string{mk(fg[r], false, faint), mk(fg[r], true, faint)}
	}
	for i := range pen.svc {
		pen.svc[i] = mk(p.Svc[i], true, false)
	}
	pen.sp = pen.pre[Fg][0]
	return pen
}

func paint(pre, s string) string {
	if s == "" {
		return ""
	}
	if pre == "" {
		return s
	}
	return pre + s + ansi.ResetStyle
}

// Text paints s with the role.
func (p Pen) Text(r Role, s string) string { return paint(p.pre[r][0], s) }

// Bold paints s in bold with the role.
func (p Pen) Bold(r Role, s string) string { return paint(p.pre[r][1], s) }

// Svc paints s in the bold hue of a service.
func (p Pen) Svc(i int, s string) string {
	if i < 0 {
		i = 0
	}
	return paint(p.svc[i%len(p.svc)], s)
}

// Sp returns n painted spaces.
func (p Pen) Sp(n int) string {
	if n <= 0 {
		return ""
	}
	return paint(p.sp, strings.Repeat(" ", n))
}

// Pad crops or pads s to exactly w cells; the padding is painted.
func (p Pen) Pad(s string, w int) string {
	if w <= 0 {
		return ""
	}
	n := ansi.StringWidth(s)
	if n > w {
		s = ansi.Truncate(s, w, "")
		n = ansi.StringWidth(s)
	}
	return s + p.Sp(w-n)
}

// Filled tells whether the surface has a background.
func (p Pen) Filled() bool { return p.filled }

// State paints s with the role of a state.
func (p Pen) State(st client.State, s string) string { return p.Text(StateRole(st), s) }

// StateRole is the role of a state's glyph.
func StateRole(st client.State) Role {
	switch st {
	case client.Healthy, client.Running:
		return OK
	case client.Starting, client.Restarting:
		return Warn
	case client.Unhealthy, client.Failed:
		return Err
	default:
		return Muted
	}
}

// Box holds the characters and the role of a panel border.
type Box struct {
	H, V, TL, TR, BL, BR string
	Role                 Role
	Bold                 bool
}

// Box returns the border of a panel: rounded, the accent colour when focused
// (heavy without colour, doubled horizontals in ASCII), the error colour when
// it frames something destructive.
func (s Styles) Box(focus, danger bool) Box {
	b := Box{H: "─", V: "│", TL: "╭", TR: "╮", BL: "╰", BR: "╯", Role: Border}
	if s.ASCII {
		b = Box{H: "-", V: "|", TL: "+", TR: "+", BL: "+", BR: "+", Role: Border}
	}
	switch {
	case danger:
		b.Role, b.Bold = Err, true
	case focus:
		b.Role, b.Bold = Accent, true
	}
	if focus || danger {
		switch {
		case s.ASCII:
			b.H = "="
		case s.NoColor:
			b.H, b.V, b.TL, b.TR, b.BL, b.BR = "━", "┃", "┏", "┓", "┗", "┛"
		}
	}
	return b
}

// Bar draws a progress bar of w cells.
func (s Styles) Bar(frac float64, w int) string {
	if w <= 0 {
		return ""
	}
	frac = min(max(frac, 0), 1)
	filled := int(frac*float64(w) + 0.5)
	done, head, rest := "━", "╺", "━"
	switch {
	case s.ASCII:
		done, head, rest = "#", "-", "-"
	case s.NoColor:
		rest = "─"
	}
	pen := s.Plain()
	var sb strings.Builder
	for i := range w {
		switch {
		case i < filled:
			if s.NoColor {
				sb.WriteString(done)
			} else {
				sb.WriteString(paint(s.grad[i*(gradientSteps-1)/max(w-1, 1)], done))
			}
		case i == filled:
			sb.WriteString(pen.Text(Faint, head))
		default:
			sb.WriteString(pen.Text(Faint, rest))
		}
	}
	return sb.String()
}

// Tab draws a tab label: a chip when active (brackets without colour).
func (s Styles) Tab(label string, active bool) string {
	switch {
	case active && s.NoColor:
		return s.pens[AccentFill].Bold(Fg, "["+label+"]")
	case active:
		return s.pens[AccentFill].Bold(OnAccent, " "+label+" ")
	default:
		return s.pens[Plain].Text(Sub, " "+label+" ")
	}
}

// Keycap draws a key as a cap.
func (s Styles) Keycap(k string) string {
	return s.pens[Key].Bold(Fg, " "+k+" ")
}

// Glyph returns the glyph of a state.
func (s Styles) Glyph(st client.State) string {
	if s.ASCII {
		return asciiGlyphs[st]
	}
	return unicodeGlyphs[st]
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
