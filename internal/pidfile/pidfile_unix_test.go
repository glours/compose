//go:build !windows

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

package pidfile

import (
	"os"
	"path/filepath"
	"testing"

	"gotest.tools/v3/assert"
)

func TestWriteDoesNotFollowSymlink(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target")
	assert.NilError(t, os.WriteFile(target, []byte("content"), 0o644))
	link := filepath.Join(dir, "link.pid")
	assert.NilError(t, os.Symlink(target, link))

	err := Write(link, os.Getpid())

	assert.Assert(t, err != nil)
	got, err := os.ReadFile(target)
	assert.NilError(t, err)
	assert.Equal(t, string(got), "content")
}

func TestWriteDoesNotFollowDanglingSymlink(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target")
	link := filepath.Join(dir, "link.pid")
	assert.NilError(t, os.Symlink(target, link))

	assert.Assert(t, Write(link, os.Getpid()) != nil)

	_, err := os.Lstat(target)
	assert.Assert(t, os.IsNotExist(err))
}

func TestWriteReplacesStaleFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "p.pid")
	assert.NilError(t, os.WriteFile(path, []byte("a much longer stale content"), 0o644))

	assert.NilError(t, Write(path, os.Getpid()))

	pid, err := Read(path)
	assert.NilError(t, err)
	assert.Equal(t, pid, os.Getpid())
}
