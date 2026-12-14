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

package composeclient

import (
	"fmt"
	"testing"

	"gotest.tools/v3/assert"
)

func names(es []DirEntry) []string {
	var out []string
	for _, e := range es {
		out = append(out, e.Name)
	}
	return out
}

func TestBuildDirSortsDirsFirstThenComposeFiles(t *testing.T) {
	d := BuildDir("/src/blog", []RawEntry{
		{Name: "zeta.yaml"},
		{Name: "notes.txt"},
		{Name: "docs", IsDir: true},
		{Name: "compose.override.yaml"},
		{Name: "Assets", IsDir: true},
		{Name: "compose.yaml"},
		{Name: "custom.yml"},
		{Name: ".git", IsDir: true},
	}, false, false)
	assert.DeepEqual(t, names(d.Entries), []string{"Assets", "docs", "compose.yaml", "compose.override.yaml", "custom.yml", "zeta.yaml"})
	assert.Equal(t, d.Parent, "/src")
	d = BuildDir("/src/blog", []RawEntry{{Name: ".git", IsDir: true}, {Name: "a", IsDir: true}}, true, false)
	assert.DeepEqual(t, names(d.Entries), []string{".git", "a"})
}

func TestBuildDirPicksWhatTheCLIWouldPick(t *testing.T) {
	d := BuildDir("/p", []RawEntry{
		{Name: "docker-compose.yml"},
		{Name: "compose.yml"},
		{Name: "compose.yaml"},
		{Name: "docker-compose.override.yml"},
		{Name: "compose.override.yaml"},
		{Name: ".env"},
	}, false, false)
	assert.DeepEqual(t, d.Project, []string{"/p/compose.yaml", "/p/compose.override.yaml"})
	assert.DeepEqual(t, d.Ignored, []string{"compose.yml", "docker-compose.yml", "docker-compose.override.yml"})
	assert.Assert(t, d.HasDotEnv)

	d = BuildDir("/p", []RawEntry{{Name: "compose.yaml", IsDir: true}, {Name: "custom.yaml"}}, false, false)
	assert.Equal(t, len(d.Project), 0, "a directory named compose.yaml is not a compose file")
	assert.Equal(t, len(d.Ignored), 0)
}

func TestBuildDirParentAtTheRoot(t *testing.T) {
	assert.Equal(t, BuildDir("/", nil, false, false).Parent, "")
	assert.Equal(t, BuildDir("/a", nil, false, false).Parent, "/")
}

func TestBuildDirIsBounded(t *testing.T) {
	var raw []RawEntry
	for i := range MaxEntries + 50 {
		raw = append(raw, RawEntry{Name: fmt.Sprintf("d%05d", i), IsDir: true})
	}
	d := BuildDir("/big", raw, false, false)
	assert.Equal(t, len(d.Entries), MaxEntries)
	assert.Assert(t, d.Truncated)
	assert.Assert(t, BuildDir("/big", nil, false, true).Truncated)
}

func TestBuildDirKeepsSymlinks(t *testing.T) {
	d := BuildDir("/src", []RawEntry{{Name: "link", IsDir: true, Symlink: true}, {Name: "dangling", Symlink: true, Broken: true, IsDir: true}}, false, false)
	assert.Equal(t, len(d.Entries), 2)
	assert.Assert(t, d.Entries[0].Broken && d.Entries[0].Name == "dangling")
	assert.Assert(t, d.Entries[1].Symlink && !d.Entries[1].Broken)
}

func TestOpenTargetCLI(t *testing.T) {
	short := func(s string) string { return "~" + s[len("/home/u"):] }
	assert.Equal(t, OpenTarget{Dir: "/home/u/blog"}.CLI(short), "docker compose --project-directory ~/blog")
	assert.Equal(t, OpenTarget{Dir: "/home/u/blog", Files: []string{"/home/u/blog/custom.yaml"}}.CLI(short), "docker compose -f ~/blog/custom.yaml")
	assert.Equal(t, OpenTarget{Dir: "/x"}.CLI(nil), "docker compose --project-directory /x")
}
