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

package theme

import (
	"strings"
	"testing"

	"gotest.tools/v3/assert"
)

func TestClassify(t *testing.T) {
	tests := []struct {
		state, health string
		exit          int
		want          Kind
		utf, ascii    string
	}{
		{"running", "healthy", 0, Healthy, "✔", "+"},
		{"running", "", 0, Running, "●", "*"},
		{"running", "starting", 0, Starting, "◔", "~"},
		{"restarting", "", 0, Restarting, "↻", "@"},
		{"running", "unhealthy", 0, Failed, "✗", "x"},
		{"exited", "", 1, Failed, "✗", "x"},
		{"exited", "", 0, Stopped, "■", "#"},
		{"paused", "", 0, Paused, "‖", "="},
		{"", "", 0, NotCreated, "·", "."},
	}
	for _, tt := range tests {
		k := Classify(tt.state, tt.health, tt.exit)
		assert.Equal(t, k, tt.want, "%s/%s", tt.state, tt.health)
		assert.Equal(t, Theme{}.Glyph(k), tt.utf)
		assert.Equal(t, Theme{ASCII: true}.Glyph(k), tt.ascii)
	}
}

func TestNoColorEmitsNoEscapes(t *testing.T) {
	th := Theme{Dark: true, NoColor: true}
	for _, tok := range []Token{Plain, OK, Warn, Error, Muted, Accent} {
		out := th.Style(tok).Render("x")
		assert.Assert(t, !strings.Contains(out, "\x1b[3") && !strings.Contains(out, "\x1b[9"), "%q", out)
	}
	assert.Equal(t, th.ServiceHue(3).Render("x"), "x")
}

func TestLightDarkDiffer(t *testing.T) {
	dark := Theme{Dark: true}.Style(OK).Render("x")
	light := Theme{Dark: false}.Style(OK).Render("x")
	assert.Assert(t, dark != light)
}
