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

// Package fake is a deterministic, in-memory ComposeClient: the `shop` fixture of
// the UX proposals, with test-controlled event and log streams.
package fake

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"time"

	cc "github.com/docker/compose/v5/internal/tui/composeclient"
)

// Client is the fake. Its exported fields may be set before use.
type Client struct {
	// OpDelay is the time a Run takes before it completes; set it before use.
	OpDelay time.Duration

	mu         sync.Mutex
	pingErr    error
	projectErr error
	opErr      error
	project    cc.Project
	stacks     []cc.Stack
	containers []cc.Container
	events     []*sub[cc.Event]
	logs       []*logSub
	logReqs    []cc.LogRequest
	history    []cc.LogLine
	actions    []cc.Action
	psCalls    int
	openCalls  int

	tree         map[string]Node
	readDirCalls int
	realFS       bool
	scripts      map[cc.Verb]script
	answers      []bool
	details      map[string]cc.ContainerDetail
	inspectCalls int
	stampGen     int
	runExit      map[string]int
	runs         int
	plan         []cc.PlanItem
	planErr      error
	previewCalls int
	stampCalls   int
	opened       []cc.OpenTarget
}

type sub[T any] struct {
	ch   chan T
	errc chan error
}

type logSub struct {
	sub[cc.LogLine]
	services []string
}

// New returns a fake populated with the shop fixture.
func New() *Client {
	c := &Client{}
	c.project = ShopProject()
	c.containers = ShopContainers()
	c.tree = DefaultTree()
	c.stacks = []cc.Stack{
		{Name: "blog", Status: "running(2)", ConfigFiles: []string{"/src/blog/compose.yaml"}},
		{Name: "infra", Status: "running(5)", ConfigFiles: []string{"/src/infra/compose.yaml"}},
		{Name: "legacy", Status: "exited(2)", ConfigFiles: []string{"/src/legacy/compose.yaml"}},
		{Name: "shop", Status: "running(9)", ConfigFiles: []string{"/src/shop/compose.yaml"}},
	}
	return c
}

// ShopProject is the model of the fixture project.
func ShopProject() cc.Project {
	svc := func(name string, repl int, health, watch bool, ports ...string) cc.ServiceSpec {
		return cc.ServiceSpec{Name: name, Replicas: repl, HasHealthcheck: health, HasWatch: watch, Ports: ports}
	}
	return cc.Project{
		Name:        "shop",
		ConfigFiles: []string{"/src/shop/compose.yaml"},
		WorkingDir:  "/src/shop",
		Services: []cc.ServiceSpec{
			svc("api", 1, true, true, "8080→8080"),
			svc("cache", 1, true, false),
			svc("db", 1, true, false),
			svc("mail", 1, false, false, "8025→8025"),
			svc("proxy", 1, true, false, "80", "443"),
			svc("queue", 1, true, false, "15672→15672"),
			svc("web", 1, true, true, "3000→3000"),
			svc("worker", 2, false, false),
		},
	}
}

// ShopContainers is the running state of the fixture: api is unhealthy.
func ShopContainers() []cc.Container {
	mk := func(svc string, n int, health string, ports ...string) cc.Container {
		return cc.Container{
			ID: fmt.Sprintf("id-%s-%d", svc, n), Name: fmt.Sprintf("shop-%s-%d", svc, n), Project: "shop", Service: svc,
			State: cc.StateRunning, Health: health, Ports: ports, Image: "shop-" + svc,
		}
	}
	return []cc.Container{
		mk("api", 1, cc.HealthUnhealthy, "8080→8080"),
		mk("cache", 1, cc.HealthHealthy),
		mk("db", 1, cc.HealthHealthy),
		mk("mail", 1, cc.HealthNone, "8025→8025"),
		mk("proxy", 1, cc.HealthHealthy, "80", "443"),
		mk("queue", 1, cc.HealthHealthy, "15672→15672"),
		mk("web", 1, cc.HealthHealthy, "3000→3000"),
		mk("worker", 1, cc.HealthNone),
		mk("worker", 2, cc.HealthNone),
	}
}

// SetPingErr makes Ping fail (engine down); nil heals it.
func (c *Client) SetPingErr(err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.pingErr = err
}

// SetProjectErr makes CurrentProject fail, e.g. with composeclient.ErrNoProject.
func (c *Client) SetProjectErr(err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.projectErr = err
}

// SetOpErr makes every Run fail with err.
func (c *Client) SetOpErr(err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.opErr = err
}

// SetContainers replaces the container list returned by Containers.
func (c *Client) SetContainers(cs []cc.Container) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.containers = slices.Clone(cs)
}

// SetProject replaces the project model.
func (c *Client) SetProject(p cc.Project) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.project = p
}

// Actions returns the actions run so far.
func (c *Client) Actions() []cc.Action {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.actions)
}

// PsCalls is the number of Containers calls so far.
func (c *Client) PsCalls() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.psCalls
}

// Emit delivers an event to every open Events stream.
func (c *Client) Emit(e cc.Event) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, s := range c.events {
		select {
		case s.ch <- e:
		default:
		}
	}
}

// EndEvents ends every open Events stream with err.
func (c *Client) EndEvents(err error) {
	c.mu.Lock()
	subs := c.events
	c.events = nil
	c.mu.Unlock()
	for _, s := range subs {
		s.errc <- err
		close(s.errc)
		close(s.ch)
	}
}

// AddLog appends a line to the history and delivers it to open Logs streams.
func (c *Client) AddLog(l cc.LogLine) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.history = append(c.history, l)
	for _, s := range c.logs {
		if len(s.services) == 0 || slices.Contains(s.services, l.Service) {
			select {
			case s.ch <- l:
			default:
			}
		}
	}
}

// OpenEventStreams is the number of Events streams currently open.
func (c *Client) OpenEventStreams() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.events)
}

// Ping implements ComposeClient.
func (c *Client) Ping(context.Context) (cc.EngineInfo, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.pingErr != nil {
		return cc.EngineInfo{}, c.pingErr
	}
	return cc.EngineInfo{Context: "desktop-linux", Host: "unix:///var/run/docker.sock", Version: "29.0"}, nil
}

// CurrentProject implements ComposeClient.
func (c *Client) CurrentProject(context.Context) (cc.Project, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.projectErr != nil {
		return cc.Project{}, c.projectErr
	}
	return c.project, nil
}

// Projects implements ComposeClient.
func (c *Client) Projects(context.Context) ([]cc.Stack, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.stacks), nil
}

// OpenProject implements ComposeClient.
func (c *Client) OpenProject(_ context.Context, s cc.Stack) (cc.Project, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.openCalls++
	if s.Name == c.project.Name {
		return c.project, nil
	}
	return cc.Project{Name: s.Name, ConfigFiles: s.ConfigFiles, LabelOnly: true, FileMissing: true}, nil
}

// Containers implements ComposeClient.
func (c *Client) Containers(_ context.Context, project string) ([]cc.Container, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.psCalls++
	var out []cc.Container
	for _, ct := range c.containers {
		if project == cc.AllProjects || ct.Project == project {
			out = append(out, ct)
		}
	}
	return out, nil
}

// Events implements ComposeClient.
func (c *Client) Events(ctx context.Context, _ string, _ time.Time) (<-chan cc.Event, <-chan error) {
	s := &sub[cc.Event]{ch: make(chan cc.Event, 4096), errc: make(chan error, 1)}
	c.mu.Lock()
	c.events = append(c.events, s)
	c.mu.Unlock()
	go func() {
		<-ctx.Done()
		c.mu.Lock()
		defer c.mu.Unlock()
		if i := slices.Index(c.events, s); i >= 0 {
			c.events = slices.Delete(c.events, i, i+1)
			close(s.errc)
			close(s.ch)
		}
	}()
	return s.ch, s.errc
}

// LogRequests are the log requests received, in order.
func (c *Client) LogRequests() []cc.LogRequest {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.logReqs)
}

// Logs implements ComposeClient.
func (c *Client) Logs(ctx context.Context, _ string, req cc.LogRequest) (<-chan cc.LogLine, <-chan error) {
	c.mu.Lock()
	c.logReqs = append(c.logReqs, req)
	c.mu.Unlock()
	for _, ct := range req.Containers { // the runs of a job: its lines are tagged with the job's name
		req.Services = append(req.Services, ct.Service)
	}
	s := &logSub{services: req.Services}
	s.ch = make(chan cc.LogLine, 4096)
	s.errc = make(chan error, 1)
	c.mu.Lock()
	for _, l := range c.history {
		if len(req.Services) == 0 || slices.Contains(req.Services, l.Service) {
			s.ch <- l
		}
	}
	if req.Follow {
		c.logs = append(c.logs, s)
	}
	c.mu.Unlock()
	if !req.Follow {
		close(s.ch)
		close(s.errc)
		return s.ch, s.errc
	}
	go func() {
		<-ctx.Done()
		c.mu.Lock()
		defer c.mu.Unlock()
		if i := slices.Index(c.logs, s); i >= 0 {
			c.logs = slices.Delete(c.logs, i, i+1)
			close(s.errc)
			close(s.ch)
		}
	}()
	return s.ch, s.errc
}

// OpenProjectCalls is the number of OpenProject calls.
func (c *Client) OpenProjectCalls() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.openCalls
}

// SetStacks replaces the projects the engine knows.
func (c *Client) SetStacks(s []cc.Stack) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.stacks = slices.Clone(s)
}

// SetLongPaths replaces the projects with ones that have long paths under /Users/glours.
func (c *Client) SetLongPaths() {
	c.SetStacks([]cc.Stack{
		{Name: "avatars", Status: "exited(3)", ConfigFiles: []string{"/Users/glours/sources/avatars/compose.yaml", "/Users/glours/sources/avatars/compose.override.yaml"}},
		{Name: "payments", Status: "running(2), exited(1)", ConfigFiles: []string{"/Users/glours/sources/very/deeply/nested/monorepo/services/payments/deploy/compose.yaml"}},
		{Name: "split", Status: "running(4)", ConfigFiles: []string{
			"/Users/glours/work/a/compose.yaml", "/Users/glours/work/b/override.yaml", "/Users/glours/work/c/extra.yaml", "/Users/glours/work/d/more.yaml",
		}},
	})
}

// SetEmpty makes the engine know no project and the working directory hold none.
func (c *Client) SetEmpty() {
	c.SetStacks(nil)
	c.SetProjectErr(cc.ErrNoProject)
}
