/*
   Copyright 2020 Docker Compose CLI authors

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

package utils

import (
	"strings"
	"testing"

	"gotest.tools/v3/assert"
)

//nolint:errcheck
func TestSplitWriter(t *testing.T) {
	var lines []string
	w := GetWriter(func(line string) {
		lines = append(lines, line)
	})
	w.Write([]byte("h"))
	w.Write([]byte("e"))
	w.Write([]byte("l"))
	w.Write([]byte("l"))
	w.Write([]byte("o"))
	w.Write([]byte("\n"))
	w.Write([]byte("world!\n"))
	assert.DeepEqual(t, lines, []string{"hello", "world!"})
}

func collect(chunks ...string) []string {
	var lines []string
	w := GetWriter(func(line string) {
		lines = append(lines, line)
	})
	for _, c := range chunks {
		_, _ = w.Write([]byte(c))
	}
	_ = w.Close()
	return lines
}

func TestSplitWriterLines(t *testing.T) {
	tests := []struct {
		name   string
		chunks []string
		want   []string
	}{
		{name: "several lines in one write", chunks: []string{"a\nb\nc\n"}, want: []string{"a", "b", "c"}},
		{name: "empty lines", chunks: []string{"a\n\nb\n"}, want: []string{"a", "", "b"}},
		{name: "line across writes", chunks: []string{"ab", "cd", "ef\ngh", "\n"}, want: []string{"abcdef", "gh"}},
		{name: "carriage return is kept", chunks: []string{"abc\r\n"}, want: []string{"abc\r"}},
		{name: "CRLF across writes", chunks: []string{"a\r", "\nb\r\n"}, want: []string{"a\r", "b\r"}},
		{name: "carriage returns without newline", chunks: []string{"10%\r", "20%\r", "30%\r"}, want: []string{"10%\r20%\r30%\r"}},
		{name: "close flushes the last line", chunks: []string{"a\nb"}, want: []string{"a", "b"}},
		{name: "nothing written", chunks: nil, want: nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.DeepEqual(t, collect(tt.chunks...), tt.want)
		})
	}
}

func TestSplitWriterLineSizeLimit(t *testing.T) {
	full := strings.Repeat("x", maxLineSize)
	tests := []struct {
		name string
		data string
		want []string
	}{
		{name: "line of the limit size", data: full + "\n", want: []string{full}},
		{name: "line one byte over", data: full + "y\n", want: []string{full, "y"}},
		{name: "line over the limit", data: full + "0123456789\nz\n", want: []string{full, "0123456789", "z"}},
		{name: "two limits and a newline", data: full + full + "\n", want: []string{full, full}},
		{name: "no newline at all", data: full + "tail", want: []string{full, "tail"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.DeepEqual(t, collect(tt.data), tt.want)

			var bytewise []string
			for i := range len(tt.data) {
				bytewise = append(bytewise, tt.data[i:i+1])
			}
			assert.DeepEqual(t, collect(bytewise...), tt.want)

			assert.DeepEqual(t, collect(tt.data[:100], tt.data[100:]), tt.want)
		})
	}
}

func TestSplitWriterBufferIsBounded(t *testing.T) {
	w := GetWriter(func(string) {}).(*splitWriter)
	for range 4 * maxLineSize {
		_, err := w.Write([]byte("5%\r"))
		assert.NilError(t, err)
		assert.Assert(t, w.buffer.Len() <= maxLineSize)
	}
}

func BenchmarkSplitWriterLongLine(b *testing.B) {
	chunk := []byte(strings.Repeat("x", 4096))
	w := GetWriter(func(string) {})
	for b.Loop() {
		_, _ = w.Write(chunk)
	}
}
