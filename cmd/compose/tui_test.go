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
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/docker/cli/cli/streams"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"go.uber.org/mock/gomock"
	"gotest.tools/v3/assert"

	tuiclient "github.com/docker/compose/v5/internal/tui/client"
	"github.com/docker/compose/v5/pkg/mocks"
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

// TestEveryCommandAndFlagIsCovered walks the real command tree: a command or a
// non-hidden flag of Compose that the coverage matrix of the TUI does not
// know about (docs/tui/COVERAGE.md, internal/tui/client/verbs_table.go) fails
// here, so that adding a flag to Compose forces a decision about the TUI.
func TestEveryCommandAndFlagIsCovered(t *testing.T) {
	cli := mocks.NewMockCli(gomock.NewController(t))
	out := streams.NewOut(io.Discard)
	cli.EXPECT().Out().Return(out).AnyTimes()
	cli.EXPECT().Err().Return(out).AnyTimes()
	root := RootCommand(cli, &BackendOptions{})

	seen := map[string]bool{}
	var walk func(c *cobra.Command, path string)
	walk = func(c *cobra.Command, path string) {
		seen[path] = true
		verb, ok := tuiclient.Find(path)
		assert.Assert(t, ok, "docker compose %s is not in internal/tui/client/verbs_table.go", path)
		known := map[string]bool{}
		for _, n := range verb.FlagNames() {
			known[n] = true
		}
		check := func(f *pflag.Flag) {
			if f.Hidden {
				return
			}
			assert.Assert(t, known[f.Name], "docker compose %s --%s is not in internal/tui/client/verbs_table.go", path, f.Name)
			delete(known, f.Name)
		}
		c.LocalNonPersistentFlags().VisitAll(check)
		if path == "" {
			c.PersistentFlags().VisitAll(check)
		}
		for name := range known {
			t.Errorf("docker compose %s: the matrix lists --%s, which Compose does not have", path, name)
		}
		for _, s := range c.Commands() {
			if _, skip := tuiclient.NotCommands[s.Name()]; skip {
				continue
			}
			walk(s, strings.TrimSpace(path+" "+s.Name()))
		}
	}
	walk(root, "")
	for _, v := range tuiclient.Verbs {
		assert.Assert(t, seen[v.Path], "the matrix lists docker compose %s, which Compose does not have", v.Path)
	}
}
