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
	"gotest.tools/v3/golden"

	cc "github.com/docker/compose/v5/internal/tui/composeclient"
	"github.com/docker/compose/v5/internal/tui/composeclient/fake"
)

func TestMarkWithSpaceDigitsAndAll(t *testing.T) {
	h := newHarness(t, fake.New(), nil)
	h.loaded()
	assert.DeepEqual(t, h.m.actionTargets(), []string{"api"}) // nothing marked: the row under the cursor
	h.press("space")
	assert.DeepEqual(t, h.m.marked(), []string{"api"})
	h.press("3", "8") // the third and the eighth row: db and worker
	assert.DeepEqual(t, h.m.marked(), []string{"api", "db", "worker"})
	h.resize(200, 50)
	assert.Assert(t, strings.Contains(h.screen(), "3 marked"), h.screen())
	assert.Assert(t, strings.Contains(h.screen(), "◆ api") && strings.Contains(h.screen(), "  cache"), h.screen())
	h.press("3") // again: unmarked
	assert.DeepEqual(t, h.m.marked(), []string{"api", "worker"})
	h.press("*")
	assert.Equal(t, len(h.m.marked()), 8)
	h.press("*")
	assert.Equal(t, len(h.m.marked()), 0)
	h.press("9") // there is no ninth row
	assert.Equal(t, len(h.m.marked()), 0)
}

func TestEscForgetsTheMarksBeforeGoingBack(t *testing.T) {
	h := newHarness(t, fake.New(), nil)
	h.loaded()
	h.press("space", "esc")
	assert.Equal(t, len(h.m.marks), 0)
	assert.Equal(t, h.m.view(), viewServices)
	h.press("esc")
	assert.Equal(t, h.m.view(), viewProjects)
}

func TestMarksFollowTheServicesNotTheRows(t *testing.T) {
	f := fake.New()
	h := newHarness(t, f, nil)
	h.loaded()
	h.press("1", "2") // api, cache
	cs := fake.ShopContainers()
	f.SetContainers(cs[1:]) // api is gone from the engine, the model still has it
	h.send(refreshDueMsg{})
	h.until("refreshed", func(m Model) bool { return len(m.containers) == len(cs)-1 })
	assert.DeepEqual(t, h.m.marked(), []string{"api", "cache"}) // the model still lists api
	h.press("esc", "esc", "enter")                              // another visit starts clean
	h.until("reloaded", func(m Model) bool { return m.loaded })
	assert.Equal(t, len(h.m.marks), 0)
}

func TestActionsApplyToTheMarkedServices(t *testing.T) {
	f := fake.New()
	h := newHarness(t, f, nil)
	h.loaded()
	h.press("1", "3", "s")
	h.until("stop", func(Model) bool { return len(f.Actions()) == 1 })
	assert.Equal(t, f.Actions()[0].CLI(), "docker compose -p shop stop api db")
	h.until("done", func(m Model) bool { return m.runningOps() == 0 })
	h.press("r")
	h.until("restart", func(Model) bool { return len(f.Actions()) == 2 })
	assert.Equal(t, f.Actions()[1].CLI(), "docker compose -p shop restart api db")
	h.until("done", func(m Model) bool { return m.runningOps() == 0 })
	h.press("u")
	h.until("up", func(Model) bool { return len(f.Actions()) == 3 })
	assert.Equal(t, f.Actions()[2].CLI(), "docker compose -p shop up -d api db")
	h.until("done", func(m Model) bool { return m.runningOps() == 0 })
	h.press("U") // the whole project, whatever is marked
	h.until("up all", func(Model) bool { return len(f.Actions()) == 4 })
	assert.Equal(t, f.Actions()[3].CLI(), "docker compose -p shop up -d")
}

// J3 of the grid: follow the logs of three services.
func TestJourneyLogsOfSeveralServices(t *testing.T) {
	keys := []string{"enter", "1", "3", "8", "l"}
	assert.Assert(t, len(keys) <= journeyMax)
	f := fake.New()
	f.AddLog(cc.LogLine{Container: "shop-api-1", Service: "api", Text: "from api"})
	f.AddLog(cc.LogLine{Container: "shop-db-1", Service: "db", Text: "from db"})
	f.AddLog(cc.LogLine{Container: "shop-cache-1", Service: "cache", Text: "not asked"})
	h := newHarness(t, f, nil)
	h.listLoaded()
	h.press(keys...)
	assert.Equal(t, h.m.view(), viewLogs)
	assert.DeepEqual(t, h.m.logs.targets, []string{"api", "db", "worker"})
	h.until("lines", func(m Model) bool { return m.logs.ring != nil && m.logs.ring.Len() == 2 })
	assert.Assert(t, strings.Contains(h.screen(), "logs · api, db, worker"), h.screen())
	assert.Assert(t, !strings.Contains(h.screen(), "not asked"))
	assert.Equal(t, h.keys, len(keys))
}

func TestBuildDialogOffersAllAndMarkedAndTheExactCommand(t *testing.T) {
	f := fake.New()
	h := newHarness(t, f, nil)
	h.loaded()
	h.press("b")
	assert.Assert(t, h.m.dlg != nil && h.m.dlg.up != nil)
	screen := h.screen()
	for _, want := range []string{"Up with options", "$ docker compose -p shop up -d --build api", "always (--build)"} {
		assert.Assert(t, strings.Contains(screen, want), "%q:\n%s", want, screen)
	}
	h.press("a") // every service
	assert.Assert(t, strings.Contains(h.screen(), "$ docker compose -p shop up -d --build\n") || strings.Contains(h.screen(), "up -d --build "), h.screen())
	assert.Assert(t, strings.Contains(h.screen(), "all 8 services"), h.screen())
	h.press("b") // never
	assert.Assert(t, strings.Contains(h.screen(), "--no-build"), h.screen())
	h.press("b") // only what is missing
	assert.Assert(t, !strings.Contains(h.screen(), "--build") && !strings.Contains(h.screen(), "--no-build"), h.screen())
	h.press("b", "p") // back to always, pull always
	assert.Assert(t, strings.Contains(h.screen(), "up -d --build --pull always"), h.screen())
	h.press("esc")
	assert.Equal(t, len(f.Actions()), 0, "cancelled: nothing ran")

	h.press("1", "5", "b") // a marked set
	assert.Assert(t, strings.Contains(h.screen(), "$ docker compose -p shop up -d --build api proxy"), h.screen())
	assert.Assert(t, strings.Contains(h.screen(), "api, proxy (2 marked)"), h.screen())
	h.press("y")
	h.until("ran", func(Model) bool { return len(f.Actions()) == 1 })
	a := f.Actions()[0]
	assert.Equal(t, a.CLI(), "docker compose -p shop up -d --build api proxy")
	assert.Equal(t, a.Build, cc.BuildAlways)
	assert.DeepEqual(t, a.Services, []string{"api", "proxy"})
}

func TestBuildDialogIsGated(t *testing.T) {
	ro := newHarness(t, fake.New(), func(o *Options) { o.ReadOnly = true })
	ro.loaded()
	ro.press("b")
	assert.Assert(t, ro.m.dlg == nil && strings.Contains(ro.m.flash.Text, "read-only"), ro.m.flash.Text)
	assert.Assert(t, !strings.Contains(strings.Join(ro.m.layout().footer, ""), "build"))

	f := fake.New()
	f.SetInvalid(yamlErr)
	iv := newHarness(t, f, nil)
	iv.listLoaded()
	iv.press("enter")
	iv.until("listed", func(m Model) bool { return m.loaded })
	iv.press("b")
	assert.Assert(t, iv.m.dlg == nil && strings.Contains(iv.m.flash.Text, "up needs a valid compose file"), iv.m.flash.Text)
}

func TestMarksAndBuildDialogGoldens(t *testing.T) {
	for _, sz := range sizes[:2] {
		t.Run(sz.name, func(t *testing.T) {
			h := newHarness(t, fake.New(), nil)
			h.loaded()
			h.resize(sz.w, sz.h)
			h.press("1", "3")
			golden.Assert(t, h.screen(), "services-marked-"+sz.name+".golden")
			h.press("b")
			golden.Assert(t, h.screen(), "dialog-up-options-"+sz.name+".golden")
		})
	}
}
