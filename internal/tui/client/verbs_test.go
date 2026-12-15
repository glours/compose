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

package client

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"gotest.tools/v3/assert"
)

func TestVerbTableIsConsistent(t *testing.T) {
	seen := map[string]bool{}
	for _, v := range Verbs {
		assert.Assert(t, !seen[v.Path], "duplicate path %q", v.Path)
		seen[v.Path] = true
		names := v.FlagNames()
		assert.Equal(t, len(slices.Compact(slices.Clone(names))), len(names), "%q: duplicate flag", v.Path)
		for _, n := range v.Done {
			assert.Assert(t, slices.Contains(names, n), "%q: done flag %q is not a flag", v.Path, n)
			assert.Assert(t, v.FlagNA[n] == "", "%q: %q is both done and n/a", v.Path, n)
		}
		for n, why := range v.FlagNA {
			assert.Assert(t, slices.Contains(names, n), "%q: n/a flag %q is not a flag", v.Path, n)
			assert.Assert(t, why != "", "%q: %q needs a reason", v.Path, n)
		}
		for via, ns := range v.FlagVia {
			for _, n := range ns {
				assert.Assert(t, slices.Contains(names, n), "%q: %s flag %q is not a flag", v.Path, via, n)
			}
		}
		if v.Via == ViaNA {
			assert.Assert(t, v.Note != "", "%q: an n/a verb needs a reason", v.Path)
		} else {
			assert.Assert(t, v.Path == "" || v.CLI != "", "%q: the exact command line is missing", v.Path)
		}
		if v.Available {
			assert.Assert(t, v.Key != "" || v.Path == "", "%q: available without a key", v.Path)
		}
	}
	for _, n := range []string{"completion", "help"} {
		assert.Assert(t, NotCommands[n] != "")
	}
}

func TestParseFlags(t *testing.T) {
	fs := parseFlags("a:b pull:c=x|y volumes:b!! out:t! n:i l:l")
	assert.Equal(t, len(fs), 6)
	assert.DeepEqual(t, fs[1].Choices, []string{"x", "y"})
	assert.Equal(t, fs[2].Danger, DangerData)
	assert.Equal(t, fs[3].Danger, DangerCaution)
	assert.Equal(t, fs[5].Kind, List)
}

// TestCoverageDoc keeps docs/tui/COVERAGE.md equal to the table.
func TestCoverageDoc(t *testing.T) {
	path := filepath.Join("..", "..", "..", "docs", "tui", "COVERAGE.md")
	want := CoverageMarkdown()
	if os.Getenv("TUI_UPDATE_DOCS") != "" {
		assert.NilError(t, os.WriteFile(path, []byte(want), 0o644))
	}
	got, err := os.ReadFile(path)
	assert.NilError(t, err)
	assert.Equal(t, string(got), want, "regenerate with TUI_UPDATE_DOCS=1 go test ./internal/tui/client -run TestCoverageDoc")
}

// TestNoTodoLeft is the exit criterion of the coverage work: it logs the
// count until the matrix is complete, then fails if anything is left.
func TestNoTodoLeft(t *testing.T) {
	v, f := Todo()
	t.Logf("coverage todo: %d verbs, %d flags", v, f)
	if allowTodo {
		t.Skip("coverage work in progress")
	}
	assert.Equal(t, v+f, 0)
}

// allowTodo is switched off when every row is covered or justified.
const allowTodo = true
