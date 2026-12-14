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
	"io"
	"sync"

	"github.com/sirupsen/logrus"
)

// LogCapture redirects logrus away from the terminal while the TUI owns the
// screen (74 call sites of the library log to stderr, gap G7), keeping the
// last lines so that they can be printed after exit.
type LogCapture struct {
	mu    sync.Mutex
	lines []string
	max   int
	prev  io.Writer
	buf   []byte
}

// CaptureLogrus starts capturing logrus output, keeping up to maxLines lines.
func CaptureLogrus(maxLines int) *LogCapture {
	c := &LogCapture{max: maxLines, prev: logrus.StandardLogger().Out}
	logrus.SetOutput(c)
	return c
}

// Write implements io.Writer.
func (c *LogCapture) Write(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.buf = append(c.buf, p...)
	for {
		i := indexByte(c.buf, '\n')
		if i < 0 {
			break
		}
		c.lines = append(c.lines, string(c.buf[:i]))
		c.buf = c.buf[i+1:]
		if len(c.lines) > c.max {
			c.lines = c.lines[1:]
		}
	}
	return len(p), nil
}

func indexByte(b []byte, c byte) int {
	for i, x := range b {
		if x == c {
			return i
		}
	}
	return -1
}

// Lines returns the captured lines.
func (c *LogCapture) Lines() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]string(nil), c.lines...)
}

// Restore puts logrus back on its previous output and writes the captured
// lines to w (typically stderr), so that nothing is lost.
func (c *LogCapture) Restore(w io.Writer) {
	logrus.SetOutput(c.prev)
	for _, l := range c.Lines() {
		_, _ = io.WriteString(w, l+"\n")
	}
}
