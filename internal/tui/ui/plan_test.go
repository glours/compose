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
	"errors"
	"strings"
	"testing"
	"time"

	"gotest.tools/v3/assert"
	"gotest.tools/v3/golden"

	cc "github.com/docker/compose/v5/internal/tui/composeclient"
	"github.com/docker/compose/v5/internal/tui/composeclient/fake"
	"github.com/docker/compose/v5/internal/tui/ui/theme"
)

var changedPlan = []cc.PlanItem{
	{Service: "api", Container: "shop-api-1", Change: cc.Recreate},
	{Service: "web", Container: "shop-web-1", Change: cc.Recreate},
	{Service: "cache", Container: "shop-cache-1", Change: cc.Unchanged},
	{Service: "newsvc", Container: "shop-newsvc-1", Change: cc.Create},
}

func TestPreviewOnOpenTellsWhatUpWouldDo(t *testing.T) {
	f := fake.New()
	f.SetPlan(changedPlan, nil)
	h := newHarness(t, f, nil)
	h.loaded()
	h.until("plan", func(m Model) bool { return m.planFor == "shop" })
	assert.Equal(t, h.m.planSummary(), "up will recreate api, web · create newsvc")
	a := h.m.alertSpec()
	assert.Assert(t, a.on && a.tone == theme.Warn)
	h.resize(200, 50)
	screen := h.screen()
	for _, want := range []string{"config changed", "up will recreate api, web · create newsvc", "running → recreate"} {
		assert.Assert(t, strings.Contains(screen, want), "%q:\n%s", want, screen)
	}
	ch, ok := h.m.planChange("cache")
	assert.Assert(t, !ok || ch == cc.Unchanged)
}

func TestNothingToApplyShowsNothing(t *testing.T) {
	f := fake.New()
	f.SetPlan([]cc.PlanItem{{Service: "api", Container: "shop-api-1", Change: cc.Unchanged}}, nil)
	h := newHarness(t, f, nil)
	h.loaded()
	h.until("asked", func(Model) bool { return f.PreviewCalls() == 1 })
	h.until("answered", func(m Model) bool { return m.planFor == "shop" })
	assert.Equal(t, h.m.planSummary(), "")
	assert.Assert(t, !strings.Contains(h.screen(), "config changed"))

	e := fake.New()
	e.SetPlan(nil, errors.New("dry run failed"))
	he := newHarness(t, e, nil)
	he.loaded()
	he.until("asked", func(Model) bool { return e.PreviewCalls() == 1 })
	time.Sleep(20 * time.Millisecond)
	he.until("settled", func(Model) bool { return true })
	assert.Equal(t, he.m.planFor, "", "a preview that cannot be made says nothing")
}

func TestNoPreviewWithoutContainersOrModel(t *testing.T) {
	f := fake.New()
	f.SetContainers(nil)
	h := newHarness(t, f, nil)
	h.loaded()
	assert.Equal(t, f.PreviewCalls(), 0, "nothing runs: nothing to compare")

	g := fake.New()
	p := fake.ShopProject()
	p.LabelOnly = true
	g.SetProject(p)
	hg := newHarness(t, g, nil)
	hg.loaded()
	assert.Equal(t, g.PreviewCalls(), 0, "no model: nothing to compare to")
}

func TestPreviewFollowsReloadAndGoesWhenLeaving(t *testing.T) {
	f := fake.New()
	f.SetPlan(changedPlan, nil)
	h := newHarness(t, f, nil)
	h.loaded()
	h.until("plan", func(m Model) bool { return m.planFor == "shop" })
	f.SetPlan([]cc.PlanItem{{Service: "db", Container: "shop-db-1", Change: cc.Recreate}}, nil)
	h.press("ctrl+r")
	h.until("new plan", func(m Model) bool { return m.planSummary() == "up will recreate db" })
	h.press("esc")
	assert.Equal(t, h.m.planFor, "")
	late := previewMsg{gen: h.m.previewGen - 1, name: "shop", items: changedPlan}
	next, _ := h.m.Update(late)
	assert.Equal(t, next.(Model).planFor, "", "an answer for a view we left is dropped")
}

func TestApplyingTheChangesClearsThePlan(t *testing.T) {
	f := fake.New()
	f.SetPlan(changedPlan, nil)
	h := newHarness(t, f, nil)
	h.loaded()
	h.until("plan", func(m Model) bool { return m.planFor == "shop" })
	h.press("U")
	h.until("applied", func(m Model) bool { return m.runningOps() == 0 && m.planFor == "" })
	assert.Assert(t, !strings.Contains(h.screen(), "config changed"))
}

// J10: apply a changed compose file. Guarded by the per-journey limit, outside Σ (like J7).
func TestJourneyApplyAChangedFile(t *testing.T) {
	keys := []string{"ctrl+r", "U"}
	assert.Assert(t, len(keys) <= journeyMax)
	f := fake.New()
	h := newHarness(t, f, nil)
	h.loaded()
	f.SetPlan(changedPlan, nil) // the file was edited: the next preview sees it
	h.press(keys...)
	h.until("up issued", func(Model) bool { return len(f.Actions()) == 1 })
	assert.Equal(t, f.Actions()[0].CLI(), "docker compose -p shop up -d")
	assert.Equal(t, h.keys, len(keys))
}

func TestPlanGoldens(t *testing.T) {
	for _, sz := range sizes[:2] {
		t.Run(sz.name, func(t *testing.T) {
			f := fake.New()
			f.SetPlan(changedPlan, nil)
			h := newHarness(t, f, nil)
			h.loaded()
			h.until("plan", func(m Model) bool { return m.planFor == "shop" })
			h.resize(sz.w, sz.h)
			golden.Assert(t, h.screen(), "services-config-changed-"+sz.name+".golden")
		})
	}
}

func TestRerunOfACompletedOneShotIsNotAChange(t *testing.T) {
	f := fake.New()
	f.SetLab()
	f.SetPlan([]cc.PlanItem{{Service: "migrate", Container: "lab-migrate-1", Change: cc.Start}, {Service: "web", Container: "lab-web-1", Change: cc.Recreate}}, nil)
	h := newHarness(t, f, nil)
	h.loaded()
	h.until("inspected", func(m Model) bool { return len(m.details) > 0 && m.planFor == "lab" })
	assert.Equal(t, h.m.planSummary(), "up will recreate web")
	_, ok := h.m.planChange("migrate")
	assert.Assert(t, !ok)
}
