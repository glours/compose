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

package compose

import (
	"os"
	"path/filepath"
	"testing"

	"gotest.tools/v3/assert"

	tuiclient "github.com/docker/compose/v5/internal/tui/client"
)

func TestTargetOptionsKeepsTheFileTheUserPicked(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []string{"compose.yaml", "docker-compose.yml"} {
		assert.NilError(t, os.WriteFile(filepath.Join(dir, n), []byte("services: {}\n"), 0o600))
	}
	t.Chdir(dir)
	base := &ProjectOptions{Profiles: []string{"p"}}

	preferred := targetOptions(base, tuiclient.Target{ConfigFiles: []string{filepath.Join(dir, "compose.yaml")}, WorkingDir: dir})
	assert.Equal(t, len(preferred.ConfigPaths), 0, "the default file is discovered like any command does")
	assert.DeepEqual(t, preferred.Profiles, []string{"p"})

	other := targetOptions(base, tuiclient.Target{ConfigFiles: []string{filepath.Join(dir, "docker-compose.yml")}, WorkingDir: dir})
	assert.DeepEqual(t, other.ConfigPaths, []string{filepath.Join(dir, "docker-compose.yml")})

	gone := targetOptions(base, tuiclient.Target{Name: "x", ConfigFiles: []string{"/elsewhere/compose.yaml"}})
	assert.Equal(t, gone.ProjectName, "x")
	assert.Equal(t, len(gone.ConfigPaths), 0, "files of another machine: label-only")
}
