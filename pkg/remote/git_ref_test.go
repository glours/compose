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

package remote

import (
	"os/exec"
	"strings"
	"testing"

	gitutil "github.com/moby/buildkit/frontend/dockerfile/dfgitutil"
	"gotest.tools/v3/assert"
)

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	args = append([]string{"-c", "user.name=test", "-c", "user.email=test@example.com"}, args...)
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	assert.NilError(t, err, string(out))
	return strings.TrimSpace(string(out))
}

// refsRepository has refs whose names end with the name of others.
type refsRepository struct {
	path string
	c1   string // the first commit
	c2   string // the second commit, on main
	tag  string // the tag object of the annotated tag v1
}

func newRefsRepository(t *testing.T) refsRepository {
	t.Helper()
	repo, c1 := newGitRepository(t)
	git(t, repo, "branch", "-M", "main")
	git(t, repo, "commit", "-q", "--allow-empty", "-m", "second")
	c2 := git(t, repo, "rev-parse", "HEAD")
	git(t, repo, "branch", "a/main", c1)
	git(t, repo, "tag", "a/v1", c1)
	git(t, repo, "tag", "-a", "-m", "v1", "v1", c2)
	git(t, repo, "branch", "dup", c2)
	git(t, repo, "tag", "dup", c1)
	git(t, repo, "branch", "x/only", c1)
	return refsRepository{path: repo, c1: c1, c2: c2, tag: git(t, repo, "rev-parse", "v1")}
}

func TestResolveGitRefSelectsTheNamedRef(t *testing.T) {
	r := newRefsRepository(t)
	tests := []struct {
		ref     string
		want    string
		wantErr string
	}{
		{ref: "main", want: r.c2},
		{ref: "a/main", want: r.c1},
		{ref: "v1", want: r.tag},
		{ref: "a/v1", want: r.c1},
		{ref: "dup", want: r.c2},
		{ref: "tags/dup", want: r.c1},
		{ref: "heads/dup", want: r.c2},
		{ref: "refs/tags/dup", want: r.c1},
		{ref: "refs/heads/main", want: r.c2},
		{ref: "HEAD", want: r.c2},
		{ref: r.c1, want: r.c1},
		{ref: "only", wantErr: "does not contain ref"},
		{ref: "--heads", wantErr: "does not contain ref"},
	}
	for _, tt := range tests {
		t.Run(tt.ref, func(t *testing.T) {
			ref := &gitutil.GitRef{Remote: r.path, Ref: tt.ref}

			err := gitRemoteLoader{}.resolveGitRef(t.Context(), "repo", ref)

			if tt.wantErr != "" {
				assert.ErrorContains(t, err, tt.wantErr)
				return
			}
			assert.NilError(t, err)
			assert.Equal(t, ref.Ref, tt.want)
		})
	}
}

func TestResolveGitRefVerifiesChecksum(t *testing.T) {
	r := newRefsRepository(t)
	tests := []struct {
		name     string
		ref      string
		checksum string
		wantErr  string
	}{
		{name: "full commit", ref: "main", checksum: r.c2},
		{name: "abbreviated commit", ref: "main", checksum: r.c2[:7]},
		{name: "upper case", ref: "main", checksum: strings.ToUpper(r.c2)},
		{name: "other commit", ref: "main", checksum: r.c1, wantErr: "does not match"},
		{name: "commit of an annotated tag", ref: "v1", checksum: r.c2},
		{name: "object of an annotated tag", ref: "v1", checksum: r.tag},
		{name: "other commit than the tag", ref: "v1", checksum: r.c1, wantErr: "does not match"},
		{name: "full commit as ref", ref: r.c1, checksum: r.c1},
		{name: "other commit than the ref", ref: r.c1, checksum: r.c2, wantErr: "does not match"},
		{name: "not hexadecimal", ref: "main", checksum: "xyz", wantErr: "invalid checksum"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ref := &gitutil.GitRef{Remote: r.path, Ref: tt.ref, Checksum: tt.checksum}

			err := gitRemoteLoader{}.resolveGitRef(t.Context(), "repo", ref)

			if tt.wantErr != "" {
				assert.ErrorContains(t, err, tt.wantErr)
				return
			}
			assert.NilError(t, err)
		})
	}
}

func TestGitLoaderRejectsUnsupportedQuery(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	loader := NewGitRemoteLoader(nil, true)
	for query, name := range map[string]string{
		"keep-git-dir=1":    "keep-git-dir",
		"submodules=false":  "submodules",
		"mtime=commit":      "mtime",
		"fetch-by-commit=1": "fetch-by-commit",
	} {
		t.Run(name, func(t *testing.T) {
			_, err := loader.Load(t.Context(), "https://example.invalid/repo.git?"+query+"#main")
			assert.ErrorContains(t, err, `"`+name+`" query parameter`)
		})
	}
}
