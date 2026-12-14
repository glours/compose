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

package fake

import (
	"context"
	"fmt"
	"time"

	cc "github.com/docker/compose/v5/internal/tui/composeclient"
)

// LabProject is the model of internal/tui/testdata/lab, with its profiles left out.
func LabProject() cc.Project {
	return cc.Project{
		Name: "lab", ConfigFiles: []string{"/src/lab/compose.yaml"}, WorkingDir: "/src/lab",
		Services: []cc.ServiceSpec{
			{Name: "api", Replicas: 1, DependsOn: []string{"migrate"}, Image: "busybox:1.37"},
			{Name: "built", Replicas: 1, HasBuild: true, Image: "lab-built"},
			{Name: "migrate", Replicas: 1, Restart: "no", OneShot: true, Image: "busybox:1.37"},
			{Name: "pulled", Replicas: 1, Image: "busybox:1.36"},
			{Name: "web", Replicas: 1, DependsOn: []string{"api"}, Image: "busybox:1.37"},
		},
		Jobs: []cc.JobSpec{
			{Name: "frozen", ManualDisabled: true, Schedules: []string{"*/5 * * * *"}, Image: "busybox:1.37"},
			{Name: "nightly", Schedules: []string{"0 3 * * *"}, Image: "busybox:1.37"},
			{Name: "seed", Image: "busybox:1.37"},
		},
		Inactive: []cc.ServiceSpec{
			{Name: "crashy", Profiles: []string{"crash"}, Restart: "always", Image: "busybox:1.37"},
			{Name: "debug", Profiles: []string{"debug"}, Image: "busybox:1.37"},
			{Name: "portclash", Profiles: []string{"clash"}, Ports: []string{"18080→80"}, Image: "busybox:1.37"},
		},
	}
}

// LabContainers is a lab in the middle of its life: the migration is done, a one-off run of it
// failed, web is up, built was never created, and a container of a removed service is left over.
func LabContainers() []cc.Container {
	mk := func(svc string, n int, state string, exit int) cc.Container {
		return cc.Container{
			ID: "id-" + svc + "-" + string(rune('0'+n)), Name: "lab-" + svc + "-" + string(rune('0'+n)), Project: "lab", Service: svc,
			State: state, ExitCode: exit, Image: "busybox:1.37",
		}
	}
	run := mk("migrate", 2, cc.StateExited, 3)
	run.Name, run.OneOff = "lab-migrate-run-4f2a", true
	jobRun := func(job string, code int, created time.Time) cc.Container {
		c := mk(job, 1, cc.StateExited, code)
		c.ID, c.Name, c.OneOff, c.Created = "id-"+job+"-run", "lab-"+job+"-run-aa11", true, created
		return c
	}
	base := time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)
	return []cc.Container{
		mk("api", 1, cc.StateRunning, 0), mk("web", 1, cc.StateRunning, 0), mk("pulled", 1, cc.StateRunning, 0),
		mk("migrate", 1, cc.StateExited, 0), run, mk("old", 1, cc.StateRunning, 0),
		jobRun("seed", 0, base), jobRun("nightly", 2, base.Add(time.Hour)),
	}
}

// SetLab turns the fake into the lab project (current project and engine listing).
func (c *Client) SetLab() {
	c.SetProject(LabProject())
	c.SetContainers(LabContainers())
	c.SetStacks([]cc.Stack{{Name: "lab", Status: "running(3), exited(2)", ConfigFiles: []string{"/src/lab/compose.yaml"}}})
	base := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	c.SetDetail("id-migrate-1", cc.ContainerDetail{StartedAt: base, FinishedAt: base.Add(2100 * time.Millisecond)})
	c.SetDetail("id-seed-run", cc.ContainerDetail{StartedAt: base, FinishedAt: base.Add(12 * time.Second)})
}

// SetDetail sets what Inspect answers for a container.
func (c *Client) SetDetail(id string, d cc.ContainerDetail) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.details == nil {
		c.details = map[string]cc.ContainerDetail{}
	}
	c.details[id] = d
}

// InspectCalls is the number of Inspect calls.
func (c *Client) InspectCalls() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.inspectCalls
}

// Inspect implements ComposeClient.
func (c *Client) Inspect(_ context.Context, id string) (cc.ContainerDetail, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.inspectCalls++
	return c.details[id], nil
}

// Touch changes the stamp of the project's files, like saving them would.
func (c *Client) Touch() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.stampGen++
}

// StampCalls is the number of Stamp calls.
func (c *Client) StampCalls() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.stampCalls
}

// Stamp implements ComposeClient: it only changes with Touch.
func (c *Client) Stamp(context.Context, cc.Project) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.stampCalls++
	return fmt.Sprintf("stamp-%d", c.stampGen), nil
}

// SetInvalid makes the current project a project whose files cannot be loaded.
func (c *Client) SetInvalid(le cc.LoadError) {
	p := ShopProject()
	p.Services, p.LabelOnly, p.LoadErr = nil, true, &le
	c.SetProject(p)
}

// SetPlan sets what Preview answers.
func (c *Client) SetPlan(items []cc.PlanItem, err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.plan, c.planErr = items, err
}

// PreviewCalls is the number of Preview calls.
func (c *Client) PreviewCalls() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.previewCalls
}

// Preview implements ComposeClient.
func (c *Client) Preview(context.Context, string) ([]cc.PlanItem, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.previewCalls++
	return append([]cc.PlanItem(nil), c.plan...), c.planErr
}
