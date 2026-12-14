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

package tui

import (
	"bytes"
	"testing"

	"github.com/sirupsen/logrus"
	"gotest.tools/v3/assert"
)

func TestCaptureLogrus(t *testing.T) {
	prev := logrus.StandardLogger().Out
	c := CaptureLogrus(2)
	logrus.Warn("one")
	logrus.Warn("two")
	logrus.Warn("three")
	assert.Equal(t, len(c.Lines()), 2)
	var out bytes.Buffer
	c.Restore(&out)
	assert.Equal(t, logrus.StandardLogger().Out, prev)
	assert.Assert(t, bytes.Contains(out.Bytes(), []byte("three")))
	assert.Assert(t, !bytes.Contains(out.Bytes(), []byte("one")))
}
