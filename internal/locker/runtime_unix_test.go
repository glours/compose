//go:build linux || openbsd || freebsd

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

package locker

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"gotest.tools/v3/assert"
)

func TestOsDependentRunDirIsAbsolute(t *testing.T) {
	uid := strconv.Itoa(os.Getuid())
	cwd := t.TempDir()
	assert.NilError(t, os.MkdirAll(filepath.Join(cwd, "run", "user", uid), 0o755))
	t.Chdir(cwd)
	home := t.TempDir()
	t.Setenv("HOME", home)

	got, err := osDependentRunDir()
	assert.NilError(t, err)

	want := filepath.Join(home, ".docker", "docker-compose")
	if _, err := os.Stat("/run/user/" + uid); err == nil {
		want = "/run/user/" + uid
	}
	assert.Equal(t, got, want)
	assert.Assert(t, filepath.IsAbs(got))
}
