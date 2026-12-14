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

package composeclient

import (
	"errors"
	"testing"

	"gotest.tools/v3/assert"
)

func TestParseLoadError(t *testing.T) {
	one := []string{"/p/compose.yaml"}
	two := []string{"/p/compose.yaml", "/p/override.yaml"}
	type tc struct {
		name, err string
		files     []string
		want      LoadError
		str       string
	}
	cases := []tc{
		{
			name: "yaml syntax", err: "yaml: line 4: did not find expected key", files: one,
			want: LoadError{File: "/p/compose.yaml", Line: 4, Msg: "did not find expected key"}, str: "/p/compose.yaml:4: did not find expected key",
		},
		{
			name: "yaml range", err: "go-yaml load error: did not find expected key at L2.C3-L4.C4", files: one,
			want: LoadError{File: "/p/compose.yaml", Line: 2, Col: 3, Msg: "did not find expected key at L2.C3-L4.C4"},
			str:  "/p/compose.yaml:2:3: did not find expected key at L2.C3-L4.C4",
		},
		{
			name: "yaml, several files", err: "yaml: line 7: mapping values are not allowed in this context", files: two,
			want: LoadError{Line: 7, Msg: "mapping values are not allowed in this context"}, str: "mapping values are not allowed in this context",
		},
		{
			name: "schema", err: "validating /p/bad.yaml: services.a.imgae false schema", files: one,
			want: LoadError{File: "/p/bad.yaml", Path: "services.a.imgae", Msg: "unknown property"}, str: "/p/bad.yaml: services.a.imgae: unknown property",
		},
		{
			name: "schema type", err: "validating /p/bad.yaml: services.a.ports must be a list", files: one,
			want: LoadError{File: "/p/bad.yaml", Path: "services.a.ports", Msg: "must be a list"}, str: "/p/bad.yaml: services.a.ports: must be a list",
		},
		{
			name: "interpolation", err: "error while interpolating services.a.image: required variable TAG is missing a value: TAG is required", files: one,
			want: LoadError{File: "/p/compose.yaml", Path: "services.a.image", Msg: "required variable TAG is missing a value: TAG is required"},
			str:  "/p/compose.yaml: services.a.image: required variable TAG is missing a value: TAG is required",
		},
		{
			name: "reference", err: `service "a" depends on undefined service "nope"`, files: one,
			want: LoadError{File: "/p/compose.yaml", Msg: `service "a" depends on undefined service "nope"`},
			str:  `/p/compose.yaml: service "a" depends on undefined service "nope"`,
		},
		{name: "unknown, several files", err: "something else\nsecond line", files: two, want: LoadError{Msg: "something else"}, str: "something else"},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			got := ParseLoadError(errors.New(tt.err), tt.files)
			assert.DeepEqual(t, got, tt.want)
			assert.Equal(t, got.String(), tt.str)
		})
	}
	assert.DeepEqual(t, ParseLoadError(nil, nil), LoadError{})
}

func TestExcerptMarksTheLine(t *testing.T) {
	e := LoadError{Line: 4}.WithExcerpt("services:\n  a:\n    image: x\n   command: oops\n")
	assert.Equal(t, len(e.Excerpt), 4, "two lines before, the line, and what follows")
	assert.Equal(t, e.Excerpt[0].N, 2)
	assert.Assert(t, e.Excerpt[2].Mark && e.Excerpt[2].N == 4 && e.Excerpt[2].Text == "   command: oops")
	assert.Equal(t, len(LoadError{}.WithExcerpt("a\nb").Excerpt), 0, "no line, no excerpt")
	assert.Equal(t, len(LoadError{Line: 99}.WithExcerpt("a\nb").Excerpt), 0, "a line past the end shows nothing")
}

func TestErrInvalidCarriesTheLoadError(t *testing.T) {
	le, ok := AsLoadError(ErrInvalid{LoadError{Line: 2, Msg: "x"}})
	assert.Assert(t, ok && le.Line == 2)
	_, ok = AsLoadError(errors.New("other"))
	assert.Assert(t, !ok)
}
