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
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// ExcerptLine is a line of a compose file shown around an error.
type ExcerptLine struct {
	N    int
	Text string
	// Mark is the line of the error.
	Mark bool
}

// LoadError is a compose file that cannot be loaded, told in a way a screen can show (gap G22:
// the SDK returns plain errors, so the position and the file are read from their text).
type LoadError struct {
	// File is the file at fault; empty when the error does not say and several files were given.
	File string
	// Line and Col are 1-based, 0 when unknown.
	Line, Col int
	// Path is the place in the model ("services.a.image"), empty when unknown.
	Path string
	// Msg is the reason, in a sentence.
	Msg     string
	Excerpt []ExcerptLine
}

// Where is "file:line:col" as far as it is known.
func (e LoadError) Where() string {
	where := e.File
	if where == "" {
		return ""
	}
	if e.Line > 0 {
		where += ":" + strconv.Itoa(e.Line)
		if e.Col > 0 {
			where += ":" + strconv.Itoa(e.Col)
		}
	}
	return where
}

// String is the error on one line.
func (e LoadError) String() string {
	var parts []string
	if w := e.Where(); w != "" {
		parts = append(parts, w)
	}
	if e.Path != "" && !strings.Contains(e.Msg, e.Path) {
		parts = append(parts, e.Path)
	}
	parts = append(parts, e.Msg)
	return strings.Join(parts, ": ")
}

var (
	yamlLine    = regexp.MustCompile(`(?:yaml: )?line (\d+)(?:: |, column (\d+): )?`)
	yamlRange   = regexp.MustCompile(`at L(\d+)\.C(\d+)`)
	schemaError = regexp.MustCompile(`^validating (.+?): (\S+) (.*)$`)
	interpolate = regexp.MustCompile(`^error while interpolating (\S+): (.*)$`)
)

// ParseLoadError reads what the SDK says about a file it cannot load. files are the files that
// were loaded: with one of them, an error that names no file is about it.
func ParseLoadError(err error, files []string) LoadError {
	if err == nil {
		return LoadError{}
	}
	msg := firstLineOf(err.Error())
	out := LoadError{Msg: msg}
	if len(files) == 1 {
		out.File = files[0]
	}
	switch {
	case schemaError.MatchString(msg):
		m := schemaError.FindStringSubmatch(msg)
		out.File, out.Path, out.Msg = m[1], m[2], m[3]
		if strings.HasSuffix(out.Msg, "false schema") || strings.Contains(out.Msg, "not allowed") {
			out.Msg = "unknown property"
		}
	case interpolate.MatchString(msg):
		m := interpolate.FindStringSubmatch(msg)
		out.Path, out.Msg = m[1], m[2]
	case yamlRange.MatchString(msg):
		m := yamlRange.FindStringSubmatch(msg)
		out.Line, _ = strconv.Atoi(m[1])
		out.Col, _ = strconv.Atoi(m[2])
		out.Msg = strings.TrimSpace(msg[strings.LastIndex(msg, ":")+1:])
	case yamlLine.MatchString(msg):
		m := yamlLine.FindStringSubmatch(msg)
		out.Line, _ = strconv.Atoi(m[1])
		if m[2] != "" {
			out.Col, _ = strconv.Atoi(m[2])
		}
		out.Msg = strings.TrimSpace(yamlLine.ReplaceAllString(msg, ""))
		out.Msg = strings.TrimPrefix(out.Msg, "yaml:")
		out.Msg = strings.TrimSpace(out.Msg)
	}
	if out.Msg == "" {
		out.Msg = msg
	}
	return out
}

func firstLineOf(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

// WithExcerpt returns the error with the lines around its line, read from content.
func (e LoadError) WithExcerpt(content string) LoadError {
	if e.Line <= 0 {
		return e
	}
	lines := strings.Split(content, "\n")
	for n := max(1, e.Line-2); n <= min(len(lines), e.Line+2); n++ {
		e.Excerpt = append(e.Excerpt, ExcerptLine{N: n, Text: strings.TrimRight(lines[n-1], "\r"), Mark: n == e.Line})
	}
	return e
}

// ErrInvalid is the error a load returns, wrapping the LoadError, for the callers that only want an error.
type ErrInvalid struct{ LoadError }

func (e ErrInvalid) Error() string { return fmt.Sprintf("invalid compose file: %s", e.LoadError) }

// AsLoadError is the LoadError carried by err, if any.
func AsLoadError(err error) (LoadError, bool) {
	var inv ErrInvalid
	if errors.As(err, &inv) {
		return inv.LoadError, true
	}
	return LoadError{}, false
}
