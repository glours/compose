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

package sdk

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/compose-spec/compose-go/v2/cli"
	"github.com/docker/cli/cli/command"
	"gotest.tools/v3/assert"

	cc "github.com/docker/compose/v5/internal/tui/composeclient"
	"github.com/docker/compose/v5/pkg/api"
	"github.com/docker/compose/v5/pkg/compose"
)

// loader builds a client whose api.Compose can load projects: no engine is needed for that.
func loaderClient(t *testing.T) *Client {
	t.Helper()
	dockerCLI, err := command.NewDockerCli()
	assert.NilError(t, err)
	c, err := New(Config{NewService: func(extra ...compose.Option) (api.Compose, error) {
		return compose.NewComposeService(dockerCLI, extra...)
	}})
	assert.NilError(t, err)
	return c
}

func write(t *testing.T, path, content string) {
	t.Helper()
	assert.NilError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	assert.NilError(t, os.WriteFile(path, []byte(content), 0o600))
}

const web = "services:\n  web:\n    image: nginx:${TAG:-latest}\n"

func TestFileNamesMatchComposeGo(t *testing.T) {
	assert.DeepEqual(t, cc.ComposeFileNames, cli.DefaultFileNames)
	assert.DeepEqual(t, cc.OverrideFileNames, cli.DefaultOverrideFileNames)
}

func TestReadDir(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "sub", "x.txt"), "")
	write(t, filepath.Join(root, "compose.yaml"), web)
	if err := os.Symlink(filepath.Join(root, "sub"), filepath.Join(root, "link")); err == nil {
		assert.NilError(t, os.Symlink(filepath.Join(root, "nowhere"), filepath.Join(root, "dangling")))
	}
	c := &Client{}
	raw, truncated, err := c.ReadDir(t.Context(), root)
	assert.NilError(t, err)
	assert.Assert(t, !truncated)
	d := cc.BuildDir(root, raw, false, false)
	byName := map[string]cc.DirEntry{}
	for _, e := range d.Entries {
		byName[e.Name] = e
	}
	assert.Equal(t, byName["sub"].Kind, cc.EntryDir)
	assert.Equal(t, byName["compose.yaml"].Kind, cc.EntryCompose)
	if runtime.GOOS != "windows" {
		assert.Assert(t, byName["link"].Symlink && byName["link"].Kind == cc.EntryDir && !byName["link"].Broken)
		assert.Assert(t, byName["dangling"].Broken)
	}
}

func TestReadDirErrors(t *testing.T) {
	c := &Client{}
	_, _, err := c.ReadDir(t.Context(), filepath.Join(t.TempDir(), "gone"))
	assert.ErrorContains(t, err, "no such file")
	assert.Assert(t, !strings.Contains(err.Error(), "open "), "the path is not repeated: %v", err)

	if runtime.GOOS != "windows" && os.Geteuid() != 0 {
		denied := filepath.Join(t.TempDir(), "denied")
		assert.NilError(t, os.Mkdir(denied, 0o000))
		t.Cleanup(func() { _ = os.Chmod(denied, 0o700) })
		_, _, err = c.ReadDir(t.Context(), denied)
		assert.ErrorContains(t, err, "permission denied")
	}
}

func TestOpenPathLoadsTheDotEnvOfTheDirectory(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "blog")
	write(t, filepath.Join(dir, "compose.yaml"), web)
	write(t, filepath.Join(dir, ".env"), "TAG=1.27\n")
	c := loaderClient(t)
	p, err := c.OpenPath(t.Context(), cc.OpenTarget{Dir: dir})
	assert.NilError(t, err)
	assert.Equal(t, c.model("blog").Services["web"].Image, "nginx:1.27", "the .env of the directory is applied")
	assert.Equal(t, p.Name, "blog")
	assert.DeepEqual(t, p.ConfigFiles, []string{filepath.Join(dir, "compose.yaml")})
	assert.Equal(t, len(p.Services), 1)
	assert.Equal(t, p.Services[0].Name, "web")
}

func TestOpenPathIgnoresTheProjectNameOfTheEnvironment(t *testing.T) {
	t.Setenv("COMPOSE_PROJECT_NAME", "shop")
	t.Setenv("COMPOSE_PROFILES", "debug")
	dir := filepath.Join(t.TempDir(), "blog")
	write(t, filepath.Join(dir, "compose.yaml"), web)
	p, err := loaderClient(t).OpenPath(t.Context(), cc.OpenTarget{Dir: dir})
	assert.NilError(t, err)
	assert.Equal(t, p.Name, "blog", "the name of the working directory's project must not leak")
	assert.Equal(t, len(p.Warnings), 1, "%v", p.Warnings)
	assert.Assert(t, strings.Contains(p.Warnings[0], "COMPOSE_PROFILES"))
}

func TestOpenPathNamePrecedence(t *testing.T) {
	root := t.TempDir()
	named := filepath.Join(root, "dirname")
	write(t, filepath.Join(named, "compose.yaml"), "name: from-yaml\n"+web)
	p, err := loaderClient(t).OpenPath(t.Context(), cc.OpenTarget{Dir: named})
	assert.NilError(t, err)
	assert.Equal(t, p.Name, "from-yaml")

	write(t, filepath.Join(named, ".env"), "COMPOSE_PROJECT_NAME=from-dotenv\n")
	p, err = loaderClient(t).OpenPath(t.Context(), cc.OpenTarget{Dir: named})
	assert.NilError(t, err)
	assert.Equal(t, p.Name, "from-dotenv", "the .env of the directory beats the yaml name, as in the CLI")
}

func TestOpenPathNeverWalksUp(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "compose.yaml"), web)
	child := filepath.Join(root, "empty")
	assert.NilError(t, os.Mkdir(child, 0o755))
	_, err := loaderClient(t).OpenPath(t.Context(), cc.OpenTarget{Dir: child})
	assert.ErrorContains(t, err, "no compose file in")
}

func TestOpenPathExplicitFile(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "blog")
	write(t, filepath.Join(dir, "custom.yaml"), web)
	p, err := loaderClient(t).OpenPath(t.Context(), cc.OpenTarget{Files: []string{filepath.Join(dir, "custom.yaml")}})
	assert.NilError(t, err)
	assert.Equal(t, p.Name, "blog")
	assert.Equal(t, p.WorkingDir, dir)
}

// TestReadDirWalksUpToTheRoot: nothing stops the browser at the directory it started in.
func TestReadDirWalksUpToTheRoot(t *testing.T) {
	c := loaderClient(t)
	dir := filepath.Join(t.TempDir(), "a", "b")
	write(t, filepath.Join(dir, "x"), "")
	steps := 0
	for {
		raw, truncated, err := c.ReadDir(t.Context(), dir)
		assert.NilError(t, err, dir)
		d := cc.BuildDir(dir, raw, true, truncated)
		if d.Parent == "" {
			break
		}
		assert.Assert(t, len(d.Parent) < len(dir), "%s -> %s climbs", dir, d.Parent)
		dir = d.Parent
		steps++
	}
	assert.Equal(t, dir, filepath.VolumeName(dir)+string(filepath.Separator), "the walk ends at the root of the disk")
	assert.Assert(t, steps >= 3)
}
