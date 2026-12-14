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

package ui

import (
	"testing"

	"github.com/charmbracelet/x/ansi"
	"gotest.tools/v3/assert"

	"github.com/docker/compose/v5/internal/tui/ui/theme"
)

func TestHomeRel(t *testing.T) {
	for _, c := range []struct{ p, home, want string }{
		{"/Users/glours/src/a", "/Users/glours", "~/src/a"},
		{"/Users/glours", "/Users/glours", "~"},
		{"/Users/glours2/src", "/Users/glours", "/Users/glours2/src"},
		{"/srv/a", "/Users/glours", "/srv/a"},
		{"/srv/a", "", "/srv/a"},
	} {
		assert.Equal(t, homeRel(c.p, c.home), c.want)
	}
}

func TestSplitFiles(t *testing.T) {
	dir, names := splitFiles([]string{"/Users/glours/sources/avatars/compose.yaml", "/Users/glours/sources/avatars/compose.override.yaml"}, "/Users/glours")
	assert.Equal(t, dir, "~/sources/avatars")
	assert.DeepEqual(t, names, []string{"compose.yaml", "compose.override.yaml"})

	dir, names = splitFiles([]string{"/src/a/compose.yaml", "/src/b/override.yaml"}, "")
	assert.Equal(t, dir, "/src")
	assert.DeepEqual(t, names, []string{"a/compose.yaml", "b/override.yaml"})

	dir, names = splitFiles([]string{"/compose.yaml"}, "")
	assert.Equal(t, dir, "/")
	assert.DeepEqual(t, names, []string{"compose.yaml"})

	dir, names = splitFiles(nil, "")
	assert.Equal(t, dir, "")
	assert.Equal(t, len(names), 0)
}

func TestFilesSummary(t *testing.T) {
	two := []string{"compose.yaml", "compose.override.yaml"}
	assert.Equal(t, filesSummary(two, 40), "compose.yaml, compose.override.yaml")
	assert.Equal(t, filesSummary(two, 20), "compose.yaml +1")
	assert.Equal(t, filesSummary(nil, 20), "-")
}

func TestEllipsizePath(t *testing.T) {
	p := "~/sources/very/deeply/nested/monorepo/services/payments"
	for w := 12; w < len(p); w += 3 {
		got := ellipsizePath(p, w)
		assert.Assert(t, ansi.StringWidth(got) <= w, "%q is wider than %d", got, w)
	}
	assert.Equal(t, ellipsizePath(p, 30), "~/…/monorepo/services/payments")
	assert.Equal(t, ellipsizePath("/a/b", 10), "/a/b")
}

func TestStackState(t *testing.T) {
	for _, c := range []struct {
		in   string
		kind theme.Kind
		text string
	}{
		{"running(3)", theme.Running, "running 3"},
		{"running(2), exited(1)", theme.Starting, "running 2 · exited 1"},
		{"exited(3)", theme.Stopped, "exited 3"},
		{"restarting(1), running(1)", theme.Restarting, "restarting 1 · running 1"},
		{"paused(2)", theme.Paused, "paused 2"},
		{"", theme.NotCreated, "not created"},
		{"weird", theme.Stopped, "weird"},
	} {
		k, text := stackState(c.in)
		assert.Equal(t, k, c.kind, c.in)
		assert.Equal(t, text, c.text, c.in)
	}
}
