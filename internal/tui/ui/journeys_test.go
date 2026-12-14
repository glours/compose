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

package ui

import (
	"strings"
	"testing"

	"gotest.tools/v3/assert"

	"github.com/docker/compose/v5/internal/tui/composeclient/fake"
)

// A journey is a user task on the shop fixture, counted in keystrokes (UX_PROPOSALS §1.6):
// every key press is one, counting stops when the "done" condition is on screen.
type journey struct {
	name string
	keys []string
	done func(t *testing.T, h *harness)
}

const (
	journeyMax      = 6  // N: keystrokes per journey
	journeyTotalMax = 20 // N: keystrokes for all the journeys
)

// journeys are registered by the iteration that implements them.
var journeys = []journey{
	{
		name: "J4 restart worker",
		keys: []string{"enter", "G", "r"},
		done: func(t *testing.T, h *harness) {
			h.until("restart issued with progress visible", func(m Model) bool { return strings.Contains(m.flash.Text, "restart worker") })
			assert.Assert(t, strings.Contains(h.screen(), "$ docker compose -p shop restart worker"), h.screen())
		},
	},
}

// browseJourney is J7: open a project that sits next to the working directory.
// It is guarded by the per-journey limit but is not part of the Σ budget.
var browseJourney = journey{
	name: "J7 open a sibling project",
	keys: []string{"o", "backspace", "g", "j", "enter", "enter"},
	done: func(t *testing.T, h *harness) {
		h.until("blog opened", func(m Model) bool { return m.hasProject && m.project.Name == "blog" && m.view() == viewServices })
	},
}

func TestJourneyBrowse(t *testing.T) {
	assert.Assert(t, len(browseJourney.keys) <= journeyMax, "J7 takes %d keystrokes", len(browseJourney.keys))
	h := newHarness(t, fake.New(), browseOpts)
	h.listLoaded()
	h.press("o")
	h.inDir("/src/shop") // a human waits for the screen between keys; the count is unaffected
	h.press("backspace")
	h.inDir("/src")
	h.press(browseJourney.keys[2:5]...)
	h.inDir("/src/blog")
	h.press(browseJourney.keys[5:]...)
	browseJourney.done(t, h)
	assert.Equal(t, h.keys, len(browseJourney.keys))
}

func TestJourneys(t *testing.T) {
	for _, j := range journeys {
		t.Run(j.name, func(t *testing.T) {
			assert.Assert(t, len(j.keys) <= journeyMax, "%s takes %d keystrokes, budget is %d", j.name, len(j.keys), journeyMax)
			h := newHarness(t, fake.New(), nil)
			h.listLoaded()
			h.press(j.keys...)
			j.done(t, h)
			assert.Equal(t, h.keys, len(j.keys))
		})
	}
}

func TestJourneyBudget(t *testing.T) {
	total := 0
	for _, j := range journeys {
		total += len(j.keys)
	}
	assert.Assert(t, total <= journeyTotalMax, "journeys take %d keystrokes, budget is %d", total, journeyTotalMax)
}
