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

package theme

import (
	"go/ast"
	"go/parser"
	"go/token"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"gotest.tools/v3/assert"

	"github.com/docker/compose/v5/internal/tui/client"
)

func TestEveryStateHasGlyphAndStyle(t *testing.T) {
	for _, ascii := range []bool{false, true} {
		s := New(Options{Dark: true, ASCII: ascii})
		for st := client.NotCreated; st <= client.Failed; st++ {
			assert.Assert(t, s.Glyph(st) != "", "state %v ascii=%v", st, ascii)
			_ = s.Plain().State(st, "x")
		}
	}
}

func TestASCIIGlyphsAreASCII(t *testing.T) {
	for st, g := range asciiGlyphs {
		for _, r := range g {
			assert.Assert(t, r < 128, "state %v glyph %q", st, g)
		}
	}
}

func TestEveryTokenIsSetInBothVariants(t *testing.T) {
	for _, dark := range []bool{true, false} {
		p := NewPalette(dark)
		for i, c := range []color.Color{p.Bg, p.Panel, p.Fg, p.Sub, p.Muted, p.Faint, p.Border, p.Accent, p.OnAccent, p.FocusBg, p.OK, p.Warn, p.Err, p.ErrBg, p.WarnBg, p.OKBg, p.KeyBg} {
			assert.Assert(t, c != nil, "token %d dark=%v", i, dark)
		}
		for i, c := range p.Svc {
			assert.Assert(t, c != nil, "service hue %d dark=%v", i, dark)
		}
	}
}

func TestDimmedIsCloserToTheBackground(t *testing.T) {
	s := New(Options{Dark: true})
	assert.Assert(t, s.On(Plain).Text(Fg, "x") != s.Dimmed().On(Plain).Text(Fg, "x"))
	assert.Equal(t, s.Dimmed().Dimmed().On(Plain).Text(Fg, "x"), s.Dimmed().On(Plain).Text(Fg, "x"))

	// the distance to the background shrinks to what is left after the blend
	dist := func(a, b color.Color) float64 {
		ar, ag, ab, _ := a.RGBA()
		br, bg, bb, _ := b.RGBA()
		d := func(x, y uint32) float64 { return math.Abs(float64(x>>8) - float64(y>>8)) }
		return d(ar, br) + d(ag, bg) + d(ab, bb)
	}
	for _, dark := range []bool{true, false} {
		p := NewPalette(dark)
		d := p.dimmed(dark)
		k := 0.62
		if !dark {
			k = 0.70
		}
		for name, pair := range map[string][2]color.Color{"fg": {p.Fg, d.Fg}, "err": {p.Err, d.Err}, "accent": {p.Accent, d.Accent}, "ok": {p.OK, d.OK}} {
			before, after := dist(pair[0], p.Bg), dist(pair[1], p.Bg)
			assert.Assert(t, after < before, "dark=%v %s moved away from the background", dark, name)
			assert.Assert(t, math.Abs(after-before*(1-k)) <= 4, "dark=%v %s: %v -> %v, want about %v", dark, name, before, after, before*(1-k))
		}
	}
}

func TestNoColorKeepsAttributesOnly(t *testing.T) {
	s := New(Options{Dark: true, NoColor: true})
	for sf := Plain; sf < numSurfaces; sf++ {
		for r := Fg; r < numRoles; r++ {
			out := s.On(sf).Bold(r, "x")
			assert.Assert(t, !strings.Contains(out, "38;") && !strings.Contains(out, "48;"), "surface %d role %d: %q", sf, r, out)
		}
	}
	assert.Assert(t, strings.Contains(s.On(Focus).Text(Fg, "x"), "7"), "a selection is reversed")
	assert.Assert(t, strings.Contains(s.On(Plain).Text(Muted, "x"), "2"), "muted text is faint")
	assert.Equal(t, s.Box(true, false).TL, "┏")
}

func TestASCIIChromeIsASCII(t *testing.T) {
	s := New(Options{Dark: true, ASCII: true})
	for _, focus := range []bool{false, true} {
		b := s.Box(focus, !focus)
		for _, c := range b.H + b.V + b.TL + b.TR + b.BL + b.BR {
			assert.Assert(t, c < 128, "%q", c)
		}
	}
	for _, f := range []float64{0, 0.4, 1} {
		for _, c := range ansi.Strip(s.Bar(f, 12)) {
			assert.Assert(t, c < 128, "%q", c)
		}
		assert.Equal(t, ansi.StringWidth(s.Bar(f, 12)), 12)
	}
	assert.Equal(t, ansi.StringWidth(New(Options{}).Bar(0.5, 9)), 9)
}

// TestNoColorOutsideTheme enforces that colours are only built in this package.
func TestNoColorOutsideTheme(t *testing.T) {
	root := ".."
	fset := token.NewFileSet()
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Ext(path) != ".go" || filepath.Base(filepath.Dir(path)) == "theme" {
			return err
		}
		f, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		ast.Inspect(f, func(n ast.Node) bool {
			if sel, ok := n.(*ast.SelectorExpr); ok {
				if id, ok := sel.X.(*ast.Ident); ok && id.Name == "lipgloss" && sel.Sel.Name == "Color" {
					t.Errorf("%s: lipgloss.Color used outside theme", path)
				}
				switch sel.Sel.Name { // tests may compute the colours they expect
				case "Foreground", "Background", "BorderForeground", "ForegroundColor", "BackgroundColor":
					if !strings.HasSuffix(path, "_test.go") {
						t.Errorf("%s: %s used outside theme", path, sel.Sel.Name)
					}
				}
			}
			return true
		})
		return nil
	})
	assert.NilError(t, err)
}
