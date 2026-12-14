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

package logbuf

import (
	"strconv"
	"strings"
	"testing"

	"gotest.tools/v3/assert"

	"github.com/docker/compose/v5/internal/tui/client"
)

func line(svc, text string) client.LogLine { return client.LogLine{Service: svc, Text: text} }

func texts(ls []Line) string {
	var s []string
	for _, l := range ls {
		s = append(s, l.Text)
	}
	return strings.Join(s, ",")
}

func TestCapPerService(t *testing.T) {
	b := New(3)
	for i := range 10 {
		b.Append(line("noisy", "n"+strconv.Itoa(i)))
	}
	b.Append(line("quiet", "q0"))
	assert.Equal(t, b.Len(nil), 4)
	assert.Equal(t, b.Dropped(), uint64(7))
	assert.Equal(t, texts(b.Tail(nil, 10, 0)), "n7,n8,n9,q0")
}

func TestMergeOrder(t *testing.T) {
	b := New(10)
	for _, s := range []string{"a", "b", "a", "c", "b"} {
		b.Append(line(s, s+strconv.FormatUint(b.seq, 10)))
	}
	assert.Equal(t, texts(b.Tail(nil, 10, 0)), "a0,b1,a2,c3,b4")
	assert.Equal(t, texts(b.Tail(nil, 2, 0)), "c3,b4")
}

func TestFilter(t *testing.T) {
	b := New(10)
	b.Append(line("a", "a0"))
	b.Append(line("b", "b0"))
	b.Append(line("c", "c0"))
	f := map[string]bool{"a": true, "c": true}
	assert.Equal(t, texts(b.Tail(f, 10, 0)), "a0,c0")
	assert.Equal(t, b.Len(f), 2)
}

func TestTruncate(t *testing.T) {
	b := New(2)
	b.Append(line("a", strings.Repeat("é", MaxLineBytes)))
	got := b.Tail(nil, 1, 0)[0].Text
	assert.Assert(t, len(got) <= MaxLineBytes+len("…"))
	assert.Assert(t, strings.HasSuffix(got, "…"))
}

func TestScrollBounds(t *testing.T) {
	b := New(10)
	for i := range 5 {
		b.Append(line("a", strconv.Itoa(i)))
	}
	assert.Equal(t, texts(b.Tail(nil, 2, 1)), "2,3")
	assert.Equal(t, texts(b.Tail(nil, 10, 3)), "0,1")
	assert.Equal(t, len(b.Tail(nil, 3, 9)), 0)
	assert.Equal(t, len(b.Tail(nil, 0, 0)), 0)
}

func BenchmarkAppend(b *testing.B) {
	buf := New(2000)
	l := line("worker", "job=4410 sending confirmation email")
	b.ReportAllocs()
	for b.Loop() {
		buf.Append(l)
	}
}

func TestSanitize(t *testing.T) {
	b := New(2)
	b.Append(line("a", "\x1b[31mred\x1b[0m\tindented"))
	b.Append(line("a", "progress 10%\rprogress 100%\r\n"))
	b.Append(line("a", "bell\x07 and\nnewline"))
	assert.Equal(t, texts(b.Tail(nil, 3, 0)), "progress 100%,bell andnewline")
	b2 := New(2)
	b2.Append(line("a", "\x1b[31mred\x1b[0m\tindented"))
	assert.Equal(t, texts(b2.Tail(nil, 1, 0)), "red    indented")
}
