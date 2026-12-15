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
	"time"

	"github.com/compose-spec/compose-go/v2/types"
	"go.uber.org/goleak"
	"go.uber.org/mock/gomock"
	"gotest.tools/v3/assert"

	"github.com/docker/compose/v5/internal/tui/client"
	"github.com/docker/compose/v5/pkg/api"
	"github.com/docker/compose/v5/pkg/mocks"
)

func newClient(t *testing.T, project *types.Project, backends ...api.Compose) (*Client, *[]api.EventProcessor) {
	t.Helper()
	var eps []api.EventProcessor
	i := 0
	return New(Config{
		Project: project,
		Name:    "shop",
		NewBackend: func(ep api.EventProcessor) (api.Compose, error) {
			eps = append(eps, ep)
			b := backends[min(i, len(backends)-1)]
			i++
			return b, nil
		},
	}), &eps
}

func TestProjectSpecs(t *testing.T) {
	two := 2
	apiSvc := types.ServiceConfig{Name: "api"}
	apiSvc.HealthCheck = &types.HealthCheckConfig{Test: []string{"CMD", "true"}}
	p := &types.Project{Name: "shop", Services: types.Services{
		"worker": {Name: "worker", Scale: &two},
		"api":    apiSvc,
	}}
	c, _ := newClient(t, p, nil)
	got := c.Project()
	assert.Equal(t, got.LabelOnly, false)
	assert.DeepEqual(t, got.Services, []client.ServiceSpec{
		{Name: "api", Replicas: 1, Healthcheck: true, Image: "shop-api"},
		{Name: "worker", Replicas: 2, Image: "shop-worker"},
	})
	c, _ = newClient(t, nil, nil)
	assert.Assert(t, c.Project().LabelOnly)
}

func TestPsConversion(t *testing.T) {
	ctrl := gomock.NewController(t)
	b := mocks.NewMockCompose(ctrl)
	b.EXPECT().Ps(gomock.Any(), "shop", gomock.Any()).DoAndReturn(func(_ context.Context, _ string, o api.PsOptions) ([]api.ContainerSummary, error) {
		assert.Assert(t, o.All)
		return []api.ContainerSummary{{
			ID: "abc", Name: "shop-worker-2", Service: "worker", State: "running", Health: "none",
			Labels:     map[string]string{api.ContainerNumberLabel: "2", api.OneoffLabel: "False"},
			Publishers: api.PortPublishers{{PublishedPort: 8080, TargetPort: 80, Protocol: "tcp"}, {TargetPort: 9}},
		}, {ID: "def", Name: "shop-api-run-1", Service: "api", State: "exited", ExitCode: 3, Health: "unhealthy", Labels: map[string]string{api.OneoffLabel: "True"}}}, nil
	})
	c, _ := newClient(t, nil, b)
	got, err := c.Ps(t.Context())
	assert.NilError(t, err)
	assert.Equal(t, len(got), 2)
	assert.Equal(t, got[0].Number, 2)
	assert.Equal(t, got[0].Health, "")
	assert.Assert(t, !got[0].OneOff)
	assert.DeepEqual(t, got[0].Ports, []client.Port{{Host: 8080, Container: 80, Protocol: "tcp"}})
	assert.Assert(t, got[1].OneOff)
	assert.Equal(t, got[1].ExitCode, 3)
}

func TestEventsForward(t *testing.T) {
	ctrl := gomock.NewController(t)
	b := mocks.NewMockCompose(ctrl)
	ts := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	b.EXPECT().Events(gomock.Any(), "shop", gomock.Any()).DoAndReturn(func(_ context.Context, _ string, o api.EventsOptions) error {
		assert.Equal(t, o.Since, ts.Format(time.RFC3339Nano))
		return o.Consumer(api.Event{Timestamp: ts, Service: "api", Container: "c1", Status: "health_status: unhealthy", Attributes: map[string]string{"name": "shop-api-1"}})
	})
	c, _ := newClient(t, nil, b)
	var got []client.Event
	assert.NilError(t, c.Events(t.Context(), ts, func(e client.Event) { got = append(got, e) }))
	assert.Equal(t, len(got), 1)
	assert.Equal(t, got[0].ContainerName, "shop-api-1")
	assert.Equal(t, got[0].Action, "health_status: unhealthy")
}

func TestLogsConsumerMapping(t *testing.T) {
	ctrl := gomock.NewController(t)
	b := mocks.NewMockCompose(ctrl)
	b.EXPECT().Logs(gomock.Any(), "shop", gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, _ string, lc api.LogConsumer, o api.LogOptions) error {
		assert.Assert(t, o.Follow)
		assert.Equal(t, o.Tail, "200")
		lc.Log("my-svc-12", "hello\r\n")
		lc.Err("db-1", "oops\n")
		lc.Status("db-1", "exited")
		return nil
	})
	c, _ := newClient(t, nil, b)
	var got []client.LogLine
	assert.NilError(t, c.Logs(t.Context(), client.LogQuery{Tail: "200", Follow: true}, func(l client.LogLine) { got = append(got, l) }))
	assert.DeepEqual(t, got, []client.LogLine{
		{Service: "my-svc", Container: "my-svc-12", Text: "hello"},
		{Service: "db", Container: "db-1", Text: "oops"},
		{Service: "db", Container: "db-1", Text: "exited", Kind: client.LogStatus},
	})
}

func TestRestartUsesFreshBackendAndRecorder(t *testing.T) {
	ctrl := gomock.NewController(t)
	b1 := mocks.NewMockCompose(ctrl)
	p := &types.Project{Name: "shop", Services: types.Services{"worker": {Name: "worker"}, "api": {Name: "api"}}}
	b1.EXPECT().Restart(gomock.Any(), "shop", gomock.Any()).DoAndReturn(func(_ context.Context, _ string, o api.RestartOptions) error {
		assert.DeepEqual(t, o.Services, []string{"worker"})
		assert.Assert(t, o.Project != nil)
		return nil
	})
	c, eps := newClient(t, p, b1)
	var got []client.OpEvent
	assert.NilError(t, c.Restart(t.Context(), []string{"worker"}, func(e client.OpEvent) { got = append(got, e) }))
	assert.Equal(t, len(*eps), 1, "the read backend is not created until needed; restart has its own")
	(*eps)[0].On(api.Resource{ID: "Container shop-worker-1", Text: "Restarting", Status: api.Working}, api.Resource{ID: "Container shop-worker-1", Text: "Started", Status: api.Done})
	assert.Equal(t, len(got), 2)
	assert.Equal(t, got[1].Status, client.OpDone)
}

func TestStreamsReturnOnCancel(t *testing.T) {
	defer goleak.VerifyNone(t)
	ctrl := gomock.NewController(t)
	b := mocks.NewMockCompose(ctrl)
	b.EXPECT().Events(gomock.Any(), "shop", gomock.Any()).DoAndReturn(func(ctx context.Context, _ string, _ api.EventsOptions) error {
		<-ctx.Done()
		return ctx.Err()
	})
	c, _ := newClient(t, nil, b)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- c.Events(ctx, time.Time{}, func(client.Event) {}) }()
	cancel()
	assert.ErrorIs(t, <-done, context.Canceled)
}

// TestParseWatch pins the formats of the watcher's free text (gap G3). If
// Compose changes them, this test fails and the parser must follow.
func TestParseWatch(t *testing.T) {
	tests := []struct {
		text     string
		isErr    bool
		kind     client.WatchKind
		services []string
	}{
		{"Watch enabled", false, client.WatchEnabled, nil},
		{`Syncing service "web" after 3 changes were detected`, false, client.WatchSync, []string{"web"}},
		{`Syncing service "web" after changes were detected: /a, /b`, false, client.WatchSync, []string{"web"}},
		{`Rebuilding service(s) ["api" "web"] after changes were detected...`, false, client.WatchRebuild, []string{"api", "web"}},
		{`service(s) ["api"] successfully built`, false, client.WatchBuilt, []string{"api"}},
		{`service(s) ["api"] restarted`, false, client.WatchRestarted, []string{"api"}},
		{"Build failed. Error: boom", false, client.WatchFailed, nil},
		{"Failed to recreate and restart service(s) after update. Error: x", false, client.WatchFailed, nil},
		{"Watch disabled", false, client.WatchDisabled, nil},
		{"Watch disabled with errors: x", true, client.WatchFailed, nil},
		{"something else", false, client.WatchOther, nil},
	}
	for _, tt := range tests {
		t.Run(tt.text, func(t *testing.T) {
			got := parseWatch(tt.text, tt.isErr)
			assert.Equal(t, got.Kind, tt.kind)
			assert.DeepEqual(t, got.Services, tt.services)
		})
	}
}

func TestJobDetectionAndProfiles(t *testing.T) {
	dep := func(cond string) types.DependsOnConfig {
		return types.DependsOnConfig{"migrate": {Condition: cond, Required: true}}
	}
	web := types.ServiceConfig{Name: "web"}
	web.DependsOn = dep(types.ServiceConditionCompletedSuccessfully)
	healthy := types.ServiceConfig{Name: "healthy"}
	healthy.DependsOn = types.DependsOnConfig{"db": {Condition: types.ServiceConditionHealthy}}
	p := &types.Project{
		Name: "lab",
		Services: types.Services{
			"web":     web,
			"migrate": {Name: "migrate"},
			"seed":    {Name: "seed", Restart: "on-failure:2"},
			"backup":  {Name: "backup", Restart: "no"},
			"db":      {Name: "db", Restart: "always"},
			"plain":   {Name: "plain"},
			"healthy": healthy,
		},
		DisabledServices: types.Services{"debug": {Name: "debug", Profiles: []string{"debug"}}},
	}
	c, _ := newClient(t, p, nil)
	byName := map[string]client.ServiceSpec{}
	for _, s := range c.Project().Services {
		byName[s.Name] = s
	}
	for name, job := range map[string]bool{"migrate": true, "seed": true, "backup": true, "web": false, "db": false, "plain": false, "healthy": false} {
		assert.Equal(t, byName[name].Job, job, name)
	}
	assert.Assert(t, byName["debug"].Inactive)
	assert.DeepEqual(t, byName["debug"].Profiles, []string{"debug"})
	assert.Assert(t, !byName["web"].Inactive)
	assert.Equal(t, byName["seed"].Restart, "on-failure:2")
	assert.Equal(t, len(byName), 8)
}

func TestStopAndStartNarrowTheProject(t *testing.T) {
	ctrl := gomock.NewController(t)
	b := mocks.NewMockCompose(ctrl)
	p := &types.Project{Name: "shop", Services: types.Services{"api": {Name: "api"}, "db": {Name: "db"}}}
	b.EXPECT().Stop(gomock.Any(), "shop", gomock.Any()).DoAndReturn(func(_ context.Context, _ string, o api.StopOptions) error {
		assert.DeepEqual(t, o.Services, []string{"api"})
		assert.DeepEqual(t, o.Project.ServiceNames(), []string{"api", "db"}) // Services narrows, the model stays whole
		return nil
	})
	b.EXPECT().Start(gomock.Any(), "shop", gomock.Any()).DoAndReturn(func(_ context.Context, _ string, o api.StartOptions) error {
		assert.Assert(t, o.Project != nil && len(o.Project.Services) == 1)
		return nil
	})
	b.EXPECT().Stop(gomock.Any(), "shop", gomock.Any()).DoAndReturn(func(_ context.Context, _ string, o api.StopOptions) error {
		assert.Equal(t, len(o.Services), 0)
		assert.Equal(t, len(o.Project.Services), 2)
		return nil
	})
	c, _ := newClient(t, p, b)
	assert.NilError(t, c.Stop(t.Context(), []string{"api"}, func(client.OpEvent) {}))
	assert.NilError(t, c.Start(t.Context(), []string{"api"}, func(client.OpEvent) {}))
	assert.NilError(t, c.Stop(t.Context(), nil, func(client.OpEvent) {}))
}

func TestStartEnablesTheProfileOfAnInactiveService(t *testing.T) {
	ctrl := gomock.NewController(t)
	b := mocks.NewMockCompose(ctrl)
	p := &types.Project{
		Name:             "lab",
		Services:         types.Services{"web": {Name: "web"}},
		DisabledServices: types.Services{"debug": {Name: "debug", Profiles: []string{"debug"}}},
	}
	b.EXPECT().Start(gomock.Any(), "shop", gomock.Any()).DoAndReturn(func(_ context.Context, _ string, o api.StartOptions) error {
		assert.DeepEqual(t, o.Project.ServiceNames(), []string{"debug"})
		return nil
	})
	c, _ := newClient(t, p, b)
	assert.NilError(t, c.Start(t.Context(), []string{"debug"}, func(client.OpEvent) {}))
}

func TestUpNarrowsToTheServices(t *testing.T) {
	ctrl := gomock.NewController(t)
	b := mocks.NewMockCompose(ctrl)
	b.EXPECT().Up(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, p *types.Project, o api.UpOptions) error {
		assert.DeepEqual(t, p.ServiceNames(), []string{"api"})
		assert.DeepEqual(t, o.Create.Services, []string{"api"})
		return nil
	})
	full := func(context.Context) (*types.Project, error) {
		return &types.Project{Name: "shop", Services: types.Services{"api": {Name: "api"}, "db": {Name: "db"}}}, nil
	}
	loaded, _ := full(t.Context())
	c := New(Config{Project: loaded, Name: "shop", LoadProject: full, NewBackend: func(api.EventProcessor) (api.Compose, error) { return b, nil }})
	assert.NilError(t, c.Up(t.Context(), []string{"api"}, func(client.OpEvent) {}))
}

func TestRecorderKeepsDetailParentAndPercent(t *testing.T) {
	var got []client.OpEvent
	r := recorder{sink: func(e client.OpEvent) { got = append(got, e) }}
	r.On(
		api.Resource{ID: "881fc932939e", ParentID: "Image nginx:alpine", Text: "Downloading", Status: api.Working, Percent: 42},
		api.Resource{ID: "Image example.invalid/ghost:1", Text: "Error", Details: "no such host", Status: api.Error},
	)
	assert.DeepEqual(t, got, []client.OpEvent{
		{Resource: "881fc932939e", Parent: "Image nginx:alpine", Text: "Downloading", Percent: 42, Status: client.OpWorking},
		{Resource: "Image example.invalid/ghost:1", Text: "Error", Detail: "no such host", Status: client.OpError},
	})
}
