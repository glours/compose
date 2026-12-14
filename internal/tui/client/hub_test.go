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
	"runtime"
	"slices"
	"testing"

	"gotest.tools/v3/assert"
)

func TestIsComposeFile(t *testing.T) {
	for _, n := range []string{"compose.yaml", "compose.yml", "docker-compose.yml", "docker-compose.prod.yaml", "compose.override.yml"} {
		assert.Assert(t, IsComposeFile(n), n)
	}
	for _, n := range []string{"compose", "app.yaml", "compose.json", "docker-compose", "composer.yaml", "values.yml"} {
		assert.Assert(t, !IsComposeFile(n), n)
	}
}

func TestLocalFSBrowseAndDiscover(t *testing.T) {
	dir := t.TempDir()
	for _, d := range []string{"zeta", "alpha", ".hidden"} {
		assert.NilError(t, os.Mkdir(filepath.Join(dir, d), 0o755))
	}
	for _, f := range []string{"compose.yaml", "notes.txt", "docker-compose.prod.yml"} {
		assert.NilError(t, os.WriteFile(filepath.Join(dir, f), nil, 0o644))
	}
	l, err := LocalFS{}.Browse(t.Context(), dir)
	assert.NilError(t, err)
	var names []string
	for _, e := range l.Entries {
		names = append(names, e.Name)
	}
	assert.DeepEqual(t, names, []string{"alpha", "zeta", "compose.yaml", "docker-compose.prod.yml"})
	assert.Assert(t, l.Entries[0].IsDir && l.Entries[2].IsCompose)

	target, ok := LocalFS{}.Discover(t.Context(), dir)
	assert.Assert(t, ok)
	assert.DeepEqual(t, target.ConfigFiles, []string{filepath.Join(dir, "compose.yaml")})
	_, ok = LocalFS{}.Discover(t.Context(), filepath.Join(dir, "alpha"))
	assert.Assert(t, !ok)

	_, err = LocalFS{}.Browse(t.Context(), filepath.Join(dir, "missing"))
	assert.Assert(t, err != nil)
}

func TestLocalFSBrowseAFileShowsItsDirectory(t *testing.T) {
	dir := t.TempDir()
	assert.NilError(t, os.WriteFile(filepath.Join(dir, "compose.yaml"), nil, 0o644))
	l, err := LocalFS{}.Browse(t.Context(), filepath.Join(dir, "compose.yaml"))
	assert.NilError(t, err)
	assert.Equal(t, l.Dir, dir)
	assert.Equal(t, l.Focus, "compose.yaml")
}

// The browser walks up with filepath.Dir: it ends at the root of the disk,
// whatever the directory it started in.
func TestLocalFSReachesTheRoot(t *testing.T) {
	dir := t.TempDir()
	for range 64 {
		l, err := LocalFS{}.Browse(t.Context(), dir)
		assert.NilError(t, err)
		parent := filepath.Dir(l.Dir)
		if parent == l.Dir {
			assert.Assert(t, len(LocalFS{}.Roots()) > 0)
			assert.Assert(t, slices.Contains(LocalFS{}.Roots(), l.Dir) || runtime.GOOS == "windows", l.Dir)
			return
		}
		dir = parent
	}
	t.Fatal("no root above " + dir)
}
