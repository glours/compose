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

// Package logbuf holds the bounded buffer behind the log view.
package logbuf

// Ring keeps the last Cap items. It is not safe for concurrent use: the UI
// mutates it from Update only.
type Ring[T any] struct {
	items []T
	start int
	n     int
	// Total counts every item ever pushed, evicted ones included.
	Total int
}

// New returns a ring holding at most capacity items.
func New[T any](capacity int) *Ring[T] {
	if capacity < 1 {
		capacity = 1
	}
	return &Ring[T]{items: make([]T, capacity)}
}

// Cap is the maximum number of items kept.
func (r *Ring[T]) Cap() int { return len(r.items) }

// Len is the number of items currently kept.
func (r *Ring[T]) Len() int { return r.n }

// Push appends an item, evicting the oldest when full.
func (r *Ring[T]) Push(v T) {
	r.Total++
	if r.n < len(r.items) {
		r.items[(r.start+r.n)%len(r.items)] = v
		r.n++
		return
	}
	r.items[r.start] = v
	r.start = (r.start + 1) % len(r.items)
}

// At returns the i-th oldest item kept.
func (r *Ring[T]) At(i int) T {
	return r.items[(r.start+i)%len(r.items)]
}

// Window returns up to height items ending `fromEnd` items before the newest.
// It costs O(height), whatever the size of the buffer.
func (r *Ring[T]) Window(height, fromEnd int) []T {
	end := r.n - fromEnd
	if end < 0 {
		end = 0
	}
	begin := end - height
	if begin < 0 {
		begin = 0
	}
	out := make([]T, 0, end-begin)
	for i := begin; i < end; i++ {
		out = append(out, r.At(i))
	}
	return out
}

// Reset empties the ring.
func (r *Ring[T]) Reset() {
	clear(r.items)
	r.start, r.n, r.Total = 0, 0, 0
}
