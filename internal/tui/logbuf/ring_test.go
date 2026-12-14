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
	"testing"

	"gotest.tools/v3/assert"
)

func TestRingEvictsOldest(t *testing.T) {
	r := New[int](3)
	for i := 1; i <= 5; i++ {
		r.Push(i)
	}
	assert.Equal(t, r.Len(), 3)
	assert.Equal(t, r.Total, 5)
	assert.DeepEqual(t, r.Window(10, 0), []int{3, 4, 5})
}

func TestRingWindow(t *testing.T) {
	r := New[int](10)
	for i := range 10 {
		r.Push(i)
	}
	assert.DeepEqual(t, r.Window(3, 0), []int{7, 8, 9})
	assert.DeepEqual(t, r.Window(3, 2), []int{5, 6, 7})
	assert.DeepEqual(t, r.Window(3, 9), []int{0})
	assert.DeepEqual(t, r.Window(3, 50), []int{})
}

func BenchmarkWindow(b *testing.B) {
	r := New[int](20000)
	for i := range 20000 {
		r.Push(i)
	}
	for b.Loop() {
		_ = r.Window(40, 0)
	}
}
