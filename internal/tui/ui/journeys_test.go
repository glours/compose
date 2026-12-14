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
	"github.com/docker/compose/v5/internal/tui/ui/theme"
)

// A journey is a user task on the shop fixture, counted in keystrokes (UX_PROPOSALS §1.6):
// every key press is one, counting stops when the "done" condition is on screen.
type journey struct {
	name string
	keys []string
	// setup prepares the fake (a stopped stack, say) before the TUI starts.
	setup func(f *fake.Client)
	done  func(t *testing.T, h *harness)
}

const (
	journeyMax      = 6  // N: keystrokes per journey
	journeyTotalMax = 20 // N: keystrokes for all the journeys
)

// journeys are registered by the iteration that implements them.
var journeys = []journey{
	{
		name:  "J1 start the stack",
		keys:  []string{"U"},
		setup: func(f *fake.Client) { f.SetContainers(nil) },
		done: func(t *testing.T, h *harness) {
			assert.Assert(t, strings.Contains(h.m.flash.CLI, "$ docker compose -p shop up -d"), h.m.flash.CLI)
			h.until("up done", func(m Model) bool { return m.runningOps() == 0 })
			assert.Assert(t, strings.Contains(h.m.flash.Text, "8 created"), h.m.flash.Text)
		},
	},
	{
		name: "J3 logs of three services",
		keys: []string{"enter", "1", "3", "8", "l"},
		done: func(t *testing.T, h *harness) {
			assert.Equal(t, h.m.view(), viewLogs)
			assert.DeepEqual(t, h.m.logs.targets, []string{"api", "db", "worker"})
		},
	},
	{
		name: "J6 clean up",
		keys: []string{"ctrl+d", "y"},
		done: func(t *testing.T, h *harness) {
			h.until("down issued", func(m Model) bool { return strings.Contains(m.flash.CLI, "$ docker compose -p shop down") })
			assert.Assert(t, !strings.Contains(h.m.flash.CLI, "--volumes"), "volumes are kept by default: "+h.m.flash.CLI)
		},
	},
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
	keys: []string{"o", "backspace", "g", "j", "enter", "o"},
	done: func(t *testing.T, h *harness) {
		h.until("blog opened", func(m Model) bool { return m.hasProject && m.project.Name == "blog" && m.view() == viewServices })
	},
}

func TestJourneyBrowse(t *testing.T) {
	assert.Assert(t, len(browseJourney.keys) <= journeyMax, "J7 takes %d keystrokes", len(browseJourney.keys))
	h := newBrowseHarness(t)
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
			f := fake.New()
			if j.setup != nil {
				j.setup(f)
			}
			h := newHarness(t, f, nil)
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

// stopJourney is J8: stop one service. Guarded by the per-journey limit, outside Σ (like J7).
func TestJourneyStopOneService(t *testing.T) {
	keys := []string{"enter", "G", "s"}
	assert.Assert(t, len(keys) <= journeyMax)
	h := newHarness(t, fake.New(), nil)
	h.listLoaded()
	h.press(keys...)
	assert.Assert(t, strings.Contains(h.m.flash.CLI, "$ docker compose -p shop stop worker"), h.m.flash.CLI)
	h.until("stopped", func(m Model) bool {
		for _, r := range m.serviceRows() {
			if r.Name == "worker" {
				return m.runningOps() == 0 && r.Kind == theme.Stopped
			}
		}
		return false
	})
	assert.Equal(t, h.keys, len(keys))
}
