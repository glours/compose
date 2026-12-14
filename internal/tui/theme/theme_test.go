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
	"os"
	"path/filepath"
	"testing"

	"gotest.tools/v3/assert"

	"github.com/docker/compose/v5/internal/tui/client"
)

func TestEveryStateHasGlyphAndStyle(t *testing.T) {
	for _, ascii := range []bool{false, true} {
		s := New(Options{Dark: true, ASCII: ascii})
		for st := client.NotCreated; st <= client.Failed; st++ {
			assert.Assert(t, s.Glyph(st) != "", "state %v ascii=%v", st, ascii)
			_ = s.ForState(st).Render("x")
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
			}
			return true
		})
		return nil
	})
	assert.NilError(t, err)
}
