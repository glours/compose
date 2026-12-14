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

// Package logbuf keeps a bounded, merged log history: one ring per service,
// so a chatty service cannot evict the lines of a quiet one.
package logbuf

import (
	"strings"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"

	"github.com/docker/compose/v5/internal/tui/client"
)

// Default limits.
const (
	DefaultPerService = 2000
	MaxLineBytes      = 4096
)

// Line is a stored log line.
type Line struct {
	Seq       uint64
	Service   string
	Container string
	Text      string
	Kind      client.LogKind
}

type ring struct {
	lines []Line
	start int
	n     int
}

func (r *ring) push(l Line, capacity int) (evicted bool) {
	if len(r.lines) < capacity {
		r.lines = append(r.lines, l)
		r.n++
		return false
	}
	if r.n < capacity {
		r.lines[(r.start+r.n)%capacity] = l
		r.n++
		return false
	}
	r.lines[r.start] = l
	r.start = (r.start + 1) % capacity
	return true
}

// back returns the i-th newest line (0 = newest).
func (r *ring) back(i int) Line {
	return r.lines[(r.start+r.n-1-i)%len(r.lines)]
}

// Buffer is a set of per-service rings. It is not safe for concurrent use:
// the TUI model is its single writer.
type Buffer struct {
	perService int
	rings      map[string]*ring
	seq        uint64
	dropped    uint64
}

// New returns a Buffer keeping perService lines for each service.
func New(perService int) *Buffer {
	if perService <= 0 {
		perService = DefaultPerService
	}
	return &Buffer{perService: perService, rings: map[string]*ring{}}
}

// Append stores a line, truncating it to MaxLineBytes.
func (b *Buffer) Append(l client.LogLine) {
	b.seq++
	r := b.rings[l.Service]
	if r == nil {
		r = &ring{}
		b.rings[l.Service] = r
	}
	if r.push(Line{Seq: b.seq, Service: l.Service, Container: l.Container, Text: truncate(sanitize(l.Text)), Kind: l.Kind}, b.perService) {
		b.dropped++
	}
}

// Dropped is the number of lines evicted by the caps so far.
func (b *Buffer) Dropped() uint64 { return b.dropped }

// Len counts the stored lines of the services in filter (nil: all).
func (b *Buffer) Len(filter map[string]bool) int {
	total := 0
	for svc, r := range b.rings {
		if filter == nil || filter[svc] {
			total += r.n
		}
	}
	return total
}

// Tail returns up to n lines of the services in filter (nil: all), in
// chronological order, skipping the skip newest ones.
func (b *Buffer) Tail(filter map[string]bool, n, skip int) []Line {
	if n <= 0 {
		return nil
	}
	var rs []*ring
	for svc, r := range b.rings {
		if (filter == nil || filter[svc]) && r.n > 0 {
			rs = append(rs, r)
		}
	}
	idx := make([]int, len(rs))
	out := make([]Line, 0, n)
	for len(out) < n+skip {
		best := -1
		var bestSeq uint64
		for i, r := range rs {
			if idx[i] >= r.n {
				continue
			}
			if s := r.back(idx[i]).Seq; best < 0 || s > bestSeq {
				best, bestSeq = i, s
			}
		}
		if best < 0 {
			break
		}
		out = append(out, rs[best].back(idx[best]))
		idx[best]++
	}
	if skip >= len(out) {
		return nil
	}
	out = out[skip:]
	// built newest first: reverse
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out
}

func truncate(s string) string {
	if len(s) <= MaxLineBytes {
		return s
	}
	cut := MaxLineBytes
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut] + "…"
}

// sanitize makes a line safe to draw inside a panel: escape sequences are
// dropped (they would corrupt the layout), a carriage return keeps only what
// follows it (progress bars), tabs become spaces and other control
// characters disappear.
func sanitize(s string) string {
	clean := true
	for i := 0; i < len(s); i++ {
		if s[i] < 0x20 || s[i] == 0x7f {
			clean = false
			break
		}
	}
	if clean {
		return s
	}
	s = ansi.Strip(s)
	s = strings.TrimRight(s, "\r\n")
	if i := strings.LastIndexByte(s, '\r'); i >= 0 {
		s = s[i+1:]
	}
	s = strings.ReplaceAll(s, "\t", "    ")
	return strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, s)
}
