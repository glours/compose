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
	"testing"
	"time"

	"gotest.tools/v3/assert"

	cc "github.com/docker/compose/v5/internal/tui/composeclient"
)

func TestOpenPathOfAnInvalidFileIsAProjectWithTheReason(t *testing.T) {
	c := loaderClient(t)
	for _, tt := range []struct {
		name, content string
		check         func(t *testing.T, le *cc.LoadError)
	}{
		{"yaml", "services:\n  a:\n    image: busybox\n   command: oops\n", func(t *testing.T, le *cc.LoadError) {
			assert.Equal(t, le.Line, 4)
			assert.Assert(t, len(le.Excerpt) > 0 && le.Excerpt[2].Mark, "%+v", le.Excerpt)
		}},
		{"schema", "services:\n  a:\n    imgae: busybox\n", func(t *testing.T, le *cc.LoadError) {
			assert.Equal(t, le.Path, "services.a.imgae")
			assert.Equal(t, le.Msg, "unknown property")
		}},
		{"interpolation", "services:\n  a:\n    image: busybox:${LAB_TAG_UNSET:?LAB_TAG_UNSET is required}\n", func(t *testing.T, le *cc.LoadError) {
			assert.Equal(t, le.Path, "services.a.image")
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			write(t, filepath.Join(dir, "compose.yaml"), tt.content)
			p, err := c.OpenPath(t.Context(), cc.OpenTarget{Dir: dir})
			assert.NilError(t, err, "an invalid file is opened, with its reason")
			assert.Assert(t, p.LoadErr != nil && p.LabelOnly, "%+v", p)
			assert.Equal(t, p.LoadErr.File, filepath.Join(dir, "compose.yaml"))
			assert.Equal(t, p.ConfigFiles[0], filepath.Join(dir, "compose.yaml"))
			tt.check(t, p.LoadErr)
		})
	}
}

func TestOpenProjectDistinguishesInvalidFromMissing(t *testing.T) {
	c := loaderClient(t)
	dir := t.TempDir()
	bad := filepath.Join(dir, "compose.yaml")
	write(t, bad, "services: [")
	p, err := c.OpenProject(t.Context(), cc.Stack{Name: "x", ConfigFiles: []string{bad}})
	assert.NilError(t, err)
	assert.Assert(t, p.LoadErr != nil && !p.FileMissing)
	p, err = c.OpenProject(t.Context(), cc.Stack{Name: "x", ConfigFiles: []string{filepath.Join(dir, "gone.yaml")}})
	assert.NilError(t, err)
	assert.Assert(t, p.LoadErr == nil && p.FileMissing && p.LabelOnly)
}

func TestStampChangesWithTheFilesAndTheEnvFile(t *testing.T) {
	c := loaderClient(t)
	dir := t.TempDir()
	f := filepath.Join(dir, "compose.yaml")
	write(t, f, web)
	p := cc.Project{ConfigFiles: []string{f}, WorkingDir: dir}
	a, err := c.Stamp(t.Context(), p)
	assert.NilError(t, err)
	b, _ := c.Stamp(t.Context(), p)
	assert.Equal(t, a, b, "nothing changed")
	write(t, filepath.Join(dir, ".env"), "TAG=1\n")
	b, _ = c.Stamp(t.Context(), p)
	assert.Assert(t, a != b, "a new .env is a change")
	write(t, f, web+"  # edited\n")
	assert.NilError(t, os.Chtimes(f, time.Now(), time.Now().Add(time.Hour)))
	cc2, _ := c.Stamp(t.Context(), p)
	assert.Assert(t, cc2 != b, "an edited file is a change")
	assert.NilError(t, os.Remove(f))
	gone, _ := c.Stamp(t.Context(), p)
	assert.Assert(t, gone != cc2, "a missing file is a change too")
}
