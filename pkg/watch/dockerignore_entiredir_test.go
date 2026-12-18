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

package watch

import (
	"path/filepath"
	"runtime"
	"testing"

	"gotest.tools/v3/assert"
)

// MatchesEntireDir lets a caller leave a directory alone. Whenever it says yes,
// every path below the directory has to be ignored too: an exclusion that may
// re-include something underneath must therefore make it say no.
func TestDockerPathMatcherMatchesEntireDir(t *testing.T) {
	const root = "/repo"
	tests := []struct {
		name     string
		patterns []string
		dir      string
		want     bool
		unix     bool // the backslash is an escape only where it is not a separator
	}{
		{name: "plain directory", patterns: []string{"node_modules"}, dir: "node_modules", want: true},
		{name: "trailing slash", patterns: []string{"node_modules/"}, dir: "node_modules", want: true},
		{name: "nested directory matched at any depth", patterns: []string{"**/node_modules"}, dir: "a/node_modules", want: true},
		{name: "directory below a matching one", patterns: []string{"node_modules"}, dir: "node_modules/pkg", want: true},
		{name: "directory that does not match", patterns: []string{"node_modules"}, dir: "src", want: false},
		{name: "literal exclusion below", patterns: []string{"node_modules", "!node_modules/keep"}, dir: "node_modules", want: false},
		{name: "literal exclusion elsewhere", patterns: []string{"node_modules", "!src/keep"}, dir: "node_modules", want: true},
		{name: "wildcard exclusion at any depth", patterns: []string{"node_modules", "!**/keep.txt"}, dir: "node_modules", want: false},
		{name: "wildcard exclusion one level down", patterns: []string{"node_modules", "!*/keep.txt"}, dir: "node_modules", want: false},
		{name: "wildcard exclusion in the middle", patterns: []string{"node_modules", "!node_modules/*/keep"}, dir: "node_modules", want: false},
		{name: "wildcard exclusion below the directory", patterns: []string{"node_modules", "!node_modules/pkg/*.js"}, dir: "node_modules", want: false},
		{name: "wildcard exclusion on a sibling", patterns: []string{"node_modules", "!src/*.go"}, dir: "node_modules", want: true},
		{name: "exclusion deeper than the directory", patterns: []string{"node_modules", "!node_modules/pkg/keep"}, dir: "node_modules/other", want: true},
		{name: "exclusion of the directory itself", patterns: []string{"node_modules", "!node_modules"}, dir: "node_modules", want: false},
		{name: "allow-list pattern", patterns: []string{"*", "!src"}, dir: "src", want: false},
		{name: "escaped directory name", patterns: []string{`node\_modules`}, dir: "node_modules", want: true, unix: true},
		{name: "escaped directory with unrelated exclusion", patterns: []string{`node\_modules`, "!src/keep"}, dir: "node_modules", want: true, unix: true},
		{name: "escaped directory with exclusion below", patterns: []string{`app/\(group\)`, `!app/\(group\)/keep.txt`}, dir: "app/(group)", want: false, unix: true},
		{name: "escaped directory with wildcard exclusion below", patterns: []string{`node\_modules`, `!node\_modules/*e*`}, dir: "node_modules", want: false, unix: true},
		// A known limit, on the safe side: the directory itself is not matched.
		{name: "contents only pattern", patterns: []string{"node_modules/**"}, dir: "node_modules", want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.unix && runtime.GOOS == "windows" {
				t.Skip("backslash is a path separator")
			}
			m, err := NewDockerPatternMatcher(root, tt.patterns)
			assert.NilError(t, err)
			dir := filepath.Join(root, tt.dir)

			got, err := m.MatchesEntireDir(dir)

			assert.NilError(t, err)
			assert.Equal(t, got, tt.want)
			if got {
				for _, below := range []string{"keep", "keep.txt", "x/keep", "x/keep.txt", "a/b/c.js"} {
					ignored, err := m.Matches(filepath.Join(dir, below))
					assert.NilError(t, err)
					assert.Assert(t, ignored, "%s is below a directory reported entirely ignored", below)
				}
			}
		})
	}
}

func TestDockerPathMatcherMatchesEntireDirOutsideRoot(t *testing.T) {
	m, err := NewDockerPatternMatcher("/", []string{"**/.git"})
	assert.NilError(t, err)

	for dir, want := range map[string]bool{"/work/project/.git": true, "/work/.git/objects": true, "/work/.github": false} {
		got, err := m.MatchesEntireDir(dir)
		assert.NilError(t, err)
		assert.Equal(t, got, want, dir)
	}
}

func TestMayMatchUnder(t *testing.T) {
	tests := []struct {
		name    string
		root    string
		dir     string
		pattern string
		want    bool
	}{
		{name: "literal below", root: "/repo", dir: "/repo/a", pattern: "/repo/a/keep", want: true},
		{name: "literal sibling", root: "/repo", dir: "/repo/a", pattern: "/repo/b/keep", want: false},
		{name: "wildcard below", root: "/repo", dir: "/repo/a", pattern: "/repo/a/*.go", want: true},
		{name: "wildcard at the root", root: "/repo", dir: "/repo/a", pattern: "/repo/*.go", want: true},
		{name: "root holding other characters", root: "/my repo+1", dir: "/my repo+1/a", pattern: "/my repo+1/b/keep", want: false},
		{name: "pattern outside the root", root: "/repo", dir: "/repo/a", pattern: "/other dir/keep", want: true},
		{name: "character that is compared as is", root: "/repo", dir: "/repo/a", pattern: "/repo/b_1.x-y/keep", want: false},
		{name: "bracket", root: "/repo", dir: "/repo/a", pattern: "/repo/b/[kK]eep", want: false},
		{name: "space below the root", root: "/repo", dir: "/repo/a", pattern: "/repo/b c/keep", want: true},
		{name: "parenthesis below the root", root: "/repo", dir: "/repo/a", pattern: "/repo/b(c)/keep", want: true},
		{name: "non-ASCII below the root", root: "/repo", dir: "/repo/a", pattern: "/repo/é/keep", want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if runtime.GOOS == "windows" {
				t.Skip("patterns are written with forward slashes")
			}
			assert.Equal(t, mayMatchUnder(tt.root, tt.dir, tt.pattern), tt.want)
		})
	}

	t.Run("escape", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("backslash is a path separator")
		}
		assert.Assert(t, mayMatchUnder("/repo", "/repo/a", `/repo/b\_c/keep`))
	})
}
