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

package sdk

import (
	"context"
	"testing"

	"github.com/compose-spec/compose-go/v2/types"
	"gotest.tools/v3/assert"

	cc "github.com/docker/compose/v5/internal/tui/composeclient"
	"github.com/docker/compose/v5/pkg/api"
	"github.com/docker/compose/v5/pkg/compose"
)

// recorder is an api.Compose that remembers the options of the operations.
type recorder struct {
	api.Compose
	up    *api.UpOptions
	upFor *types.Project
	start *api.StartOptions
	stop  *api.StopOptions
}

func (r *recorder) Up(_ context.Context, p *types.Project, o api.UpOptions) error {
	r.up, r.upFor = &o, p
	return nil
}

func (r *recorder) Start(_ context.Context, _ string, o api.StartOptions) error {
	r.start = &o
	return nil
}

func (r *recorder) Stop(_ context.Context, _ string, o api.StopOptions) error {
	r.stop = &o
	return nil
}

func opsClient(t *testing.T, rec *recorder) *Client {
	t.Helper()
	c := &Client{cfg: Config{NewService: func(...compose.Option) (api.Compose, error) { return rec, nil }}, models: map[string]*types.Project{}}
	c.models["shop"] = &types.Project{Name: "shop", Services: types.Services{
		"api": {Name: "api", WorkloadSpec: types.WorkloadSpec{DependsOn: types.DependsOnConfig{"db": {Condition: types.ServiceConditionStarted}}}},
		"db":  {Name: "db"}, "web": {Name: "web", WorkloadSpec: types.WorkloadSpec{Build: &types.BuildConfig{Context: "."}}},
	}}
	return c
}

func drain(ch <-chan cc.OpEvent) error {
	var err error
	for ev := range ch {
		if ev.Done {
			err = ev.Err
		}
	}
	return err
}

func TestUpIsDetachedWithTheCLIDefaults(t *testing.T) {
	rec := &recorder{}
	c := opsClient(t, rec)
	assert.NilError(t, drain(c.Run(t.Context(), cc.Action{Verb: cc.VerbUp, Project: "shop"})))
	o := rec.up
	assert.Assert(t, o != nil)
	assert.Assert(t, o.Start.Attach == nil, "never attached (gap G9)")
	assert.Equal(t, o.Create.Recreate, api.RecreateDiverged)
	assert.Equal(t, o.Create.RecreateDependencies, api.RecreateDiverged)
	assert.Assert(t, o.Create.Inherit, "anonymous volumes are kept, like the CLI")
	assert.Assert(t, o.Create.Build != nil && o.Create.Build.Deps)
	assert.Equal(t, len(rec.upFor.Services), 3)
}

func TestUpOfAServiceNarrowsTheProjectToItAndItsDependencies(t *testing.T) {
	rec := &recorder{}
	c := opsClient(t, rec)
	assert.NilError(t, drain(c.Run(t.Context(), cc.Action{Verb: cc.VerbUp, Project: "shop", Services: []string{"api"}})))
	assert.DeepEqual(t, rec.up.Create.Services, []string{"api"})
	assert.DeepEqual(t, rec.upFor.ServiceNames(), []string{"api", "db"})
}

func TestUpWithoutAModelSaysSo(t *testing.T) {
	rec := &recorder{}
	c := opsClient(t, rec)
	err := drain(c.Run(t.Context(), cc.Action{Verb: cc.VerbUp, Project: "unknown"}))
	assert.ErrorContains(t, err, "up needs the compose file")
	assert.Assert(t, rec.up == nil)
}

func TestStartAndStopCarryTheServices(t *testing.T) {
	rec := &recorder{}
	c := opsClient(t, rec)
	assert.NilError(t, drain(c.Run(t.Context(), cc.Action{Verb: cc.VerbStop, Project: "shop", Services: []string{"web"}})))
	assert.DeepEqual(t, rec.stop.Services, []string{"web"})
	assert.NilError(t, drain(c.Run(t.Context(), cc.Action{Verb: cc.VerbStart, Project: "other", Services: []string{"x"}})))
	assert.DeepEqual(t, rec.start.Services, []string{"x"})
	assert.Assert(t, rec.start.Project == nil, "a project we hold no model of is started from its labels")
}

func TestUpBuildAndPullOptions(t *testing.T) {
	for _, tt := range []struct {
		name       string
		a          cc.Action
		wantBuild  bool
		webPolicy  string
		dbPolicy   string
		cachedKept bool
	}{
		{"default builds what is missing", cc.Action{Verb: cc.VerbUp, Project: "shop"}, true, "", "", true},
		{"--build: the services that have a build section", cc.Action{Verb: cc.VerbUp, Project: "shop", Build: cc.BuildAlways}, true, types.PullPolicyBuild, "", true},
		{"--no-build", cc.Action{Verb: cc.VerbUp, Project: "shop", Build: cc.BuildNever}, false, "", "", true},
		{"--pull always", cc.Action{Verb: cc.VerbUp, Project: "shop", Pull: cc.PullAlways}, true, types.PullPolicyAlways, types.PullPolicyAlways, true},
		{"--build --pull always", cc.Action{Verb: cc.VerbUp, Project: "shop", Build: cc.BuildAlways, Pull: cc.PullAlways}, true, types.PullPolicyBuild, types.PullPolicyAlways, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			rec := &recorder{}
			c := opsClient(t, rec)
			assert.NilError(t, drain(c.Run(t.Context(), tt.a)))
			assert.Equal(t, rec.up.Create.Build != nil, tt.wantBuild)
			assert.Equal(t, rec.upFor.Services["web"].PullPolicy, tt.webPolicy)
			assert.Equal(t, rec.upFor.Services["db"].PullPolicy, tt.dbPolicy)
			assert.Equal(t, c.models["shop"].Services["web"].PullPolicy, "", "the cached model is never touched")
		})
	}
}

func TestUpOfMarkedServicesBuildsOnlyThem(t *testing.T) {
	rec := &recorder{}
	c := opsClient(t, rec)
	assert.NilError(t, drain(c.Run(t.Context(), cc.Action{Verb: cc.VerbUp, Project: "shop", Services: []string{"db"}, Build: cc.BuildAlways})))
	assert.DeepEqual(t, rec.upFor.ServiceNames(), []string{"db"})
	assert.DeepEqual(t, rec.up.Create.Build.Services, []string{"db"})
}

func TestDryRunWordsBecomeChanges(t *testing.T) {
	col := &planCollector{seen: map[string]string{}}
	say := func(container string, words ...string) {
		for _, w := range words {
			col.On(api.Resource{ID: "Container " + container, Text: w})
		}
	}
	say("shop-api-1", "Recreate", "Recreated", "Starting", "Started")
	say("shop-db-1", "Running")
	say("shop-web-1", "Creating", "Created", "Starting", "Started")
	say("shop-web-2", "Starting", "Started")
	col.On(api.Resource{ID: "Network shop_default", Text: "Created"}) // not a container: ignored
	c := opsClient(t, &recorder{})
	got := col.items(c.models["shop"], "shop")
	assert.DeepEqual(t, got, []cc.PlanItem{
		{Service: "api", Container: "shop-api-1", Change: cc.Recreate},
		{Service: "db", Container: "shop-db-1", Change: cc.Unchanged},
		{Service: "web", Container: "shop-web-1", Change: cc.Create},
		{Service: "web", Container: "shop-web-2", Change: cc.Start},
	})
}
