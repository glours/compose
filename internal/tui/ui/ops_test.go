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

	cc "github.com/docker/compose/v5/internal/tui/composeclient"
	"github.com/docker/compose/v5/internal/tui/composeclient/fake"
	"github.com/docker/compose/v5/internal/tui/ui/theme"
)

func TestActionCLI(t *testing.T) {
	for _, tt := range []struct {
		a    cc.Action
		want string
	}{
		{cc.Action{Verb: cc.VerbUp, Project: "shop"}, "docker compose -p shop up -d"},
		{cc.Action{Verb: cc.VerbUp, Project: "shop", Services: []string{"api"}}, "docker compose -p shop up -d api"},
		{cc.Action{Verb: cc.VerbStop, Project: "shop", Services: []string{"api", "db"}}, "docker compose -p shop stop api db"},
		{cc.Action{Verb: cc.VerbStart, Project: "shop"}, "docker compose -p shop start"},
		{cc.Action{Verb: cc.VerbRestart, Project: "shop", Services: []string{"worker"}}, "docker compose -p shop restart worker"},
	} {
		assert.Equal(t, tt.a.CLI(), tt.want)
	}
}

func TestClassifyResource(t *testing.T) {
	for id, want := range map[string]struct {
		kind cc.ResourceKind
		name string
	}{
		"Container shop-api-1": {cc.ResourceContainer, "shop-api-1"},
		"Image busybox:1.37":   {cc.ResourceImage, "busybox:1.37"},
		"Network shop_default": {cc.ResourceNetwork, "shop_default"},
		"Volume shop_data":     {cc.ResourceVolume, "shop_data"},
		"Compose":              {cc.ResourceOther, "Compose"},
		"Something unexpected": {cc.ResourceOther, "Something unexpected"},
	} {
		kind, name := cc.ClassifyResource(id)
		assert.Equal(t, kind, want.kind, id)
		assert.Equal(t, name, want.name, id)
	}
}

func TestUpConvergeSummaryTellsWhatChanged(t *testing.T) {
	f := fake.New()
	f.ScriptOp(cc.VerbUp, []cc.OpEvent{
		{Resource: "Container shop-api-1", Text: "Recreated", Status: cc.OpDone},
		{Resource: "Container shop-db-1", Text: "Running", Status: cc.OpDone},
		{Resource: "Container shop-cache-1", Text: "Running", Status: cc.OpDone},
		{Resource: "Container shop-newsvc-1", Text: "Created", Status: cc.OpDone},
		{Resource: "Container shop-newsvc-1", Text: "Started", Status: cc.OpDone},
	}, nil)
	h := newHarness(t, f, nil)
	h.loaded()
	h.press("U")
	h.until("done", func(m Model) bool { return m.runningOps() == 0 })
	for _, want := range []string{"up shop: 2 unchanged", "1 recreated (api)", "1 created (newsvc)"} {
		assert.Assert(t, strings.Contains(h.m.flash.Text, want), "%q in %q", want, h.m.flash.Text)
	}
	assert.Assert(t, strings.Contains(h.m.activity[len(h.m.activity)-1].Text, "1 recreated (api)"))
}

func TestOperationBadgeReplacesTheStateWhileItRuns(t *testing.T) {
	f := fake.New()
	f.OpDelay = 300 * 1e6 // 300ms
	h := newHarness(t, f, nil)
	h.loaded()
	h.resize(200, 50)
	h.press("G", "s") // stop worker
	assert.Equal(t, h.m.runningOps(), 1)
	h.until("stopping reported", func(m Model) bool { _, text, ok := m.opBadge("worker"); return ok && text == "Stopping" })
	assert.Assert(t, strings.Contains(h.screen(), "Stopping"), h.screen())
	assert.Assert(t, strings.Contains(h.screen(), "OPS 1"), h.screen())
	h.until("done", func(m Model) bool { return m.runningOps() == 0 })
	_, _, ok := h.m.opBadge("worker")
	assert.Assert(t, !ok, "the real state shows again")
}

func TestTwoOperationsKeepTheirOwnLabels(t *testing.T) {
	f := fake.New()
	f.OpDelay = 300 * 1e6
	h := newHarness(t, f, nil)
	h.loaded()
	h.press("s")
	h.press("j", "s")
	assert.Equal(t, h.m.runningOps(), 2)
	assert.Equal(t, h.m.ops[0].label(), "stop api")
	assert.Equal(t, h.m.ops[1].label(), "stop cache")
	h.until("both done", func(m Model) bool { return m.runningOps() == 0 })
	assert.Equal(t, len(f.Actions()), 2)
}

func TestMutatingVerbsAreGated(t *testing.T) {
	ro := newHarness(t, fake.New(), func(o *Options) { o.ReadOnly = true })
	ro.loaded()
	for _, k := range []string{"u", "U", "s", "S"} {
		ro.press(k)
		assert.Assert(t, strings.Contains(ro.m.flash.Text, "read-only"), "%s: %s", k, ro.m.flash.Text)
	}
	assert.Equal(t, len(ro.fake.Actions()), 0)
	foot := strings.Join(ro.m.layout().footer, "")
	assert.Assert(t, !strings.Contains(foot, "stop") && !strings.Contains(foot, "up"), "read-only hides the mutating keys: "+foot)

	f := fake.New()
	f.SetPingErr(assertErr("connection refused"))
	st := newHarness(t, f, nil)
	st.until("stale", func(m Model) bool { return m.stale })
	st.press("U")
	assert.Equal(t, len(f.Actions()), 0)
}

func TestUpNeedsTheComposeFile(t *testing.T) {
	f := fake.New()
	p := fake.ShopProject()
	p.LabelOnly = true
	f.SetProject(p)
	h := newHarness(t, f, nil)
	h.loaded()
	h.press("U")
	assert.Assert(t, strings.Contains(h.m.flash.Text, "up needs the compose file"), h.m.flash.Text)
	assert.Equal(t, len(f.Actions()), 0)

	h.press("s") // stop works from the labels
	h.until("stop issued", func(Model) bool { return len(f.Actions()) == 1 })
}

func TestProjectsListStartsAndStopsTheSelectedProject(t *testing.T) {
	f := fake.New()
	h := newHarness(t, f, nil)
	h.listLoaded()
	h.press("s")
	assert.Assert(t, strings.Contains(h.screen(), "stop…"), "the row says what is happening:\n"+h.screen())
	h.until("stop issued", func(Model) bool { return len(f.Actions()) == 1 })
	assert.Equal(t, f.Actions()[0].CLI(), "docker compose -p shop stop")
	h.until("done", func(m Model) bool { return m.runningOps() == 0 })
	h.press("j", "U") // blog has no loaded model: up needs the file
	assert.Assert(t, strings.Contains(h.m.flash.Text, "open blog first"), h.m.flash.Text)
}

func TestFakeUpCreatesWhatIsMissing(t *testing.T) {
	f := fake.New()
	f.SetContainers(nil)
	h := newHarness(t, f, nil)
	h.loaded()
	assert.Assert(t, h.m.serviceRows()[0].Kind == theme.NotCreated)
	h.press("u")
	h.until("created", func(m Model) bool { return m.runningOps() == 0 && m.serviceRows()[0].Kind == theme.Running })
}

func TestOperationFromTheListDoesNotListTheContainersOfNoProject(t *testing.T) {
	f := fake.New()
	h := newHarness(t, f, nil)
	h.listLoaded()
	before := f.PsCalls()
	h.press("s") // the list is shown: no project is open
	h.until("done", func(m Model) bool { return m.runningOps() == 0 })
	assert.Assert(t, !h.m.stale, "an operation on the list must not make the engine look down")
	assert.Equal(t, f.PsCalls(), before)
	assert.Assert(t, strings.Contains(h.m.flash.Text, "stop"), h.m.flash.Text)
}
