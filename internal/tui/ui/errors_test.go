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
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gotest.tools/v3/assert"
)

func TestClassifyOpErrorOnRealMessages(t *testing.T) {
	for file, want := range map[string]struct {
		kind errKind
		hint string
	}{
		"registry-unreachable.txt": {errRegistry, "cannot reach the registry localhost:5999"},
		"port-conflict.txt":        {errPort, "port 18080 is already in use"},
		"build-failed.txt":         {errBuild, "the build failed"},
		"denied.txt":               {errAuth, "docker login"},
		"pull-access-denied.txt":   {errMissingImage, "does not exist"},
		"manifest-unknown.txt":     {errMissingImage, "image busybox:9.99 does not exist"},
		"disk-full.txt":            {errDisk, "the disk is full"},
	} {
		b, err := os.ReadFile(filepath.Join("testdata", "errors", file))
		assert.NilError(t, err)
		kind, hint := classifyOpError(strings.TrimSpace(string(b)))
		assert.Equal(t, kind, want.kind, file)
		assert.Assert(t, strings.Contains(hint, want.hint), "%s: %q", file, hint)
	}
	kind, hint := classifyOpError("something nobody has seen")
	assert.Assert(t, kind == errGeneric && hint == "")
}
