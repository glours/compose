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
	"testing"
	"time"

	"github.com/compose-spec/compose-go/v2/types"
	"gotest.tools/v3/assert"

	cc "github.com/docker/compose/v5/internal/tui/composeclient"
	"github.com/docker/compose/v5/pkg/api"
)

func TestServiceOf(t *testing.T) {
	assert.Equal(t, serviceOf("shop", "shop-api-1"), "api")
	assert.Equal(t, serviceOf("shop", "shop-my-svc-12"), "my-svc")
	assert.Equal(t, serviceOf("shop", "shop_worker_2"), "worker")
	assert.Equal(t, serviceOf("shop", "other"), "other")
}

func TestConvertEvent(t *testing.T) {
	now := time.Now()
	got := convertEvent(api.Event{Timestamp: now, Service: "db", Container: "abc", Status: "die", Attributes: map[string]string{"name": "shop-db-1", "exitCode": "137"}})
	assert.DeepEqual(t, got, cc.Event{Time: now, Service: "db", ContainerID: "abc", Name: "shop-db-1", Action: "die", ExitCode: 137})
}

func TestConvertProject(t *testing.T) {
	two := 2
	p := &types.Project{
		Name:         "shop",
		WorkingDir:   "/src/shop",
		ComposeFiles: []string{"/src/shop/compose.yaml"},
		Services: types.Services{
			"worker": {Name: "worker", Scale: &two},
			"api": {
				Name:    "api",
				Develop: &types.DevelopConfig{Watch: []types.Trigger{{Path: "./api", Action: types.WatchActionSync}}},
				WorkloadSpec: types.WorkloadSpec{
					HealthCheck: &types.HealthCheckConfig{Test: types.HealthCheckTest{"CMD", "true"}},
					Ports:       []types.ServicePortConfig{{Published: "8080", Target: 8080}, {Target: 9000}},
					DependsOn:   types.DependsOnConfig{"db": {}},
				},
			},
		},
	}
	got := convertProject(p)
	assert.Equal(t, got.Name, "shop")
	assert.Equal(t, len(got.Services), 2)
	apiSvc, worker := got.Services[0], got.Services[1]
	assert.Equal(t, apiSvc.Name, "api")
	assert.Assert(t, apiSvc.HasHealthcheck && apiSvc.HasWatch)
	assert.DeepEqual(t, apiSvc.Ports, []string{"8080→8080", "9000"})
	assert.DeepEqual(t, apiSvc.DependsOn, []string{"db"})
	assert.Equal(t, worker.Replicas, 2)
}

func TestFormatPublishersDeduplicates(t *testing.T) {
	got := formatPublishers(api.PortPublishers{
		{URL: "0.0.0.0", TargetPort: 80, PublishedPort: 8080},
		{URL: "::", TargetPort: 80, PublishedPort: 8080},
		{TargetPort: 443},
	})
	assert.DeepEqual(t, got, []string{"8080→80", "443"})
}

func TestOpProcessorNeverBlocks(t *testing.T) {
	out := make(chan cc.OpEvent, 4)
	p := &opProcessor{out: out}
	for range 100 {
		p.On(api.Resource{ID: "Container x", Text: "Restarting"})
	}
	assert.Equal(t, len(out), 3, "one slot is kept for the final event")
}
