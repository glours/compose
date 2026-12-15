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

// Package sdk implements client.Client on top of the public Compose SDK
// (pkg/api). It is the only place of the TUI that knows about pkg/api.
package sdk

import (
	"context"
	"errors"
	"io"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/compose-spec/compose-go/v2/types"
	"github.com/moby/moby/api/types/container"

	"github.com/docker/compose/v5/internal/tui/client"
	"github.com/docker/compose/v5/pkg/api"
)

// Config wires the client to a Compose backend.
type Config struct {
	// Project is the loaded model; nil in label-only mode.
	Project *types.Project
	// Name is the project name.
	Name string
	// NewBackend returns a Compose service reporting its progress to ep.
	// Every mutating operation gets its own (gap G4: events carry no
	// operation identity), and it must not write to stdout or stderr.
	NewBackend func(ep api.EventProcessor) (api.Compose, error)
	// Ping checks the engine.
	Ping func(ctx context.Context) error
	// Context and Host describe the engine endpoint.
	Context, Host string
	// ConfigFiles are shown in the header.
	ConfigFiles []string
	// Inspect asks the engine about one container (gap G2).
	Inspect func(ctx context.Context, id string) (container.InspectResponse, error)
	// LoadProject loads the full model, with the environment of the services
	// resolved, as `up` does (gap G8). Nil in label-only mode.
	LoadProject func(ctx context.Context) (*types.Project, error)
}

// Client is the SDK-backed client.Client.
type Client struct {
	cfg  Config
	once sync.Once
	read api.Compose
	err  error
}

var _ client.Client = (*Client)(nil)

// New returns a Client for cfg.
func New(cfg Config) *Client { return &Client{cfg: cfg} }

// nopProcessor ignores progress: the read-only calls never report any.
type nopProcessor struct{}

func (nopProcessor) Start(context.Context, string) {}
func (nopProcessor) On(...api.Resource)            {}
func (nopProcessor) Done(string, bool)             {}

func (c *Client) reader() (api.Compose, error) {
	c.once.Do(func() { c.read, c.err = c.cfg.NewBackend(nopProcessor{}) })
	return c.read, c.err
}

// Project implements client.Client.
func (c *Client) Project() client.Project {
	p := client.Project{
		Name:        c.cfg.Name,
		LabelOnly:   c.cfg.Project == nil,
		Context:     c.cfg.Context,
		Host:        c.cfg.Host,
		ConfigFiles: c.cfg.ConfigFiles,
	}
	if c.cfg.Project == nil {
		return p
	}
	p.WorkingDir = c.cfg.Project.WorkingDir
	for _, v := range c.cfg.Project.Volumes {
		if !bool(v.External) {
			p.Volumes = append(p.Volumes, v.Name)
		}
	}
	slices.Sort(p.Volumes)
	enabled := c.cfg.Project.ServiceNames()
	all := slices.Clone(enabled)
	for name := range c.cfg.Project.DisabledServices {
		all = append(all, name)
	}
	slices.Sort(all)
	for _, name := range all {
		s, ok := c.cfg.Project.Services[name]
		if !ok {
			s = c.cfg.Project.DisabledServices[name]
		}
		var deps []string
		for dep := range s.DependsOn {
			deps = append(deps, dep)
		}
		slices.Sort(deps)
		p.Services = append(p.Services, client.ServiceSpec{
			Name:        name,
			Replicas:    s.GetScale(),
			Healthcheck: s.HealthCheck != nil && !s.HealthCheck.Disable,
			DependsOn:   deps,
			Job:         isJob(c.cfg.Project, s),
			Restart:     s.Restart,
			Profiles:    slices.Clone(s.Profiles),
			Inactive:    !slices.Contains(enabled, name),
			Image:       api.GetImageNameOrDefault(s, c.cfg.Project.Name),
			Build:       s.Build != nil,
		})
	}
	return p
}

// isJob tells whether a service runs to completion (gap G24: Compose has no
// such notion for services). It is a job when another service waits for it to
// complete successfully, or when its restart policy, written explicitly, is
// "no" or "on-failure" (the loader folds deploy.restart_policy into restart).
func isJob(p *types.Project, s types.ServiceConfig) bool {
	policy, _, _ := strings.Cut(s.Restart, ":")
	if policy == types.RestartPolicyNo || policy == types.RestartPolicyOnFailure {
		return true
	}
	for _, other := range p.Services {
		if dep, ok := other.DependsOn[s.Name]; ok && dep.Condition == types.ServiceConditionCompletedSuccessfully {
			return true
		}
	}
	return false
}

// Ping implements client.Client.
func (c *Client) Ping(ctx context.Context) error {
	if c.cfg.Ping == nil {
		return nil
	}
	return c.cfg.Ping(ctx)
}

// Ps implements client.Client.
func (c *Client) Ps(ctx context.Context) ([]client.Container, error) {
	b, err := c.reader()
	if err != nil {
		return nil, err
	}
	list, err := b.Ps(ctx, c.cfg.Name, api.PsOptions{Project: c.cfg.Project, All: true})
	if err != nil {
		return nil, err
	}
	out := make([]client.Container, 0, len(list))
	for _, s := range list {
		out = append(out, convertContainer(s))
	}
	return out, nil
}

func convertContainer(s api.ContainerSummary) client.Container {
	n := 0
	if v, ok := s.Labels[api.ContainerNumberLabel]; ok {
		n = atoi(v)
	}
	health := string(s.Health)
	if health == "none" {
		health = ""
	}
	ct := client.Container{
		ID:       s.ID,
		Name:     s.Name,
		Service:  s.Service,
		Number:   n,
		OneOff:   s.Labels[api.OneoffLabel] == "True",
		State:    string(s.State),
		Health:   health,
		ExitCode: s.ExitCode,
		Created:  time.Unix(s.Created, 0),
	}
	for _, p := range s.Publishers {
		if p.PublishedPort > 0 {
			ct.Ports = append(ct.Ports, client.Port{Host: p.PublishedPort, Container: p.TargetPort, Protocol: p.Protocol})
		}
	}
	return ct
}

func atoi(s string) int {
	n := 0
	for _, r := range s {
		if r < '0' || r > '9' {
			return 0
		}
		n = n*10 + int(r-'0')
	}
	return n
}

// Events implements client.Client.
func (c *Client) Events(ctx context.Context, since time.Time, sink func(client.Event)) error {
	b, err := c.reader()
	if err != nil {
		return err
	}
	opts := api.EventsOptions{
		Consumer: func(e api.Event) error {
			sink(client.Event{
				Time:          e.Timestamp,
				Service:       e.Service,
				ContainerID:   e.Container,
				ContainerName: e.Attributes["name"],
				Action:        e.Status,
				Attrs:         e.Attributes,
			})
			return nil
		},
	}
	if !since.IsZero() {
		opts.Since = since.Format(time.RFC3339Nano)
	}
	return b.Events(ctx, c.cfg.Name, opts)
}

// logConsumer adapts api.LogConsumer. stdout and stderr arrive merged
// (gap G6), and the consumer only gets the short container name (gap G14).
type logConsumer struct{ sink func(client.LogLine) }

var numberSuffix = regexp.MustCompile(`-\d+$`)

func (l logConsumer) line(name, text string, kind client.LogKind) {
	l.sink(client.LogLine{
		Service:   numberSuffix.ReplaceAllString(name, ""),
		Container: name,
		Text:      strings.TrimRight(text, "\r\n"),
		Kind:      kind,
	})
}

func (l logConsumer) Log(name, message string)    { l.line(name, message, client.LogOut) }
func (l logConsumer) Err(name, message string)    { l.line(name, message, client.LogOut) }
func (l logConsumer) Status(name, message string) { l.line(name, message, client.LogStatus) }

// Logs implements client.Client.
func (c *Client) Logs(ctx context.Context, q client.LogQuery, sink func(client.LogLine)) error {
	b, err := c.reader()
	if err != nil {
		return err
	}
	opts := api.LogOptions{Project: c.cfg.Project, Services: q.Services, Tail: q.Tail, Follow: q.Follow}
	if !q.Since.IsZero() {
		opts.Since = q.Since.Format(time.RFC3339Nano)
	}
	return b.Logs(ctx, c.cfg.Name, logConsumer{sink: sink}, opts)
}

// recorder turns the progress of one operation into client.OpEvents.
type recorder struct{ sink func(client.OpEvent) }

func (recorder) Start(context.Context, string) {}
func (recorder) Done(string, bool)             {}

func (r recorder) On(events ...api.Resource) {
	for _, e := range events {
		st := client.OpWorking
		switch e.Status {
		case api.Done:
			st = client.OpDone
		case api.Warning:
			st = client.OpWarning
		case api.Error:
			st = client.OpError
		case api.Working:
		}
		r.sink(client.OpEvent{Resource: e.ID, Text: e.Text, Detail: e.Details, Parent: e.ParentID, Percent: e.Percent, Status: st})
	}
}

// Restart implements client.Client. It uses a backend of its own so that
// the progress events are those of this operation only.
func (c *Client) Restart(ctx context.Context, services []string, sink func(client.OpEvent)) error {
	b, err := c.cfg.NewBackend(recorder{sink: sink})
	if err != nil {
		return err
	}
	project := c.cfg.Project
	if project != nil && len(services) > 0 {
		if project, err = project.WithServicesEnabled(services...); err != nil {
			return err
		}
	}
	return b.Restart(ctx, c.cfg.Name, api.RestartOptions{Services: slices.Clone(services), Project: project})
}

// Stop implements client.Client like `docker compose stop [services]`.
func (c *Client) Stop(ctx context.Context, services []string, sink func(client.OpEvent)) error {
	b, err := c.cfg.NewBackend(recorder{sink: sink})
	if err != nil {
		return err
	}
	project := c.cfg.Project
	if project != nil && len(services) > 0 {
		if project, err = project.WithServicesEnabled(services...); err != nil {
			return err
		}
	}
	return b.Stop(ctx, c.cfg.Name, api.StopOptions{Project: project, Services: slices.Clone(services)})
}

// Start implements client.Client like `docker compose start [services]`. The
// engine starts existing containers only (gap G27).
func (c *Client) Start(ctx context.Context, services []string, sink func(client.OpEvent)) error {
	b, err := c.cfg.NewBackend(recorder{sink: sink})
	if err != nil {
		return err
	}
	project := c.cfg.Project
	if project != nil && len(services) > 0 {
		if project, err = project.WithServicesEnabled(services...); err != nil { // a profile may be off
			return err
		}
		if project, err = project.WithSelectedServices(services); err != nil {
			return err
		}
	}
	// Start ignores Services: the narrowed project says which; AttachTo only
	// matters without a project (label-only mode)
	return b.Start(ctx, c.cfg.Name, api.StartOptions{Project: project, AttachTo: slices.Clone(services)})
}

// Up implements client.Client with the defaults of `docker compose up -d`:
// diverged services recreated, builds included (gap G8). Services narrow it
// to them and their dependencies, as `docker compose up -d <services>` does.
func (c *Client) Up(ctx context.Context, services []string, sink func(client.OpEvent)) error {
	if c.cfg.LoadProject == nil || c.cfg.Project == nil {
		return errors.New("up needs a compose file (label-only mode)")
	}
	project, err := c.cfg.LoadProject(ctx)
	if err != nil {
		return err
	}
	if len(services) > 0 {
		if project, err = project.WithServicesEnabled(services...); err != nil {
			return err
		}
		if project, err = project.WithSelectedServices(services); err != nil {
			return err
		}
	}
	b, err := c.cfg.NewBackend(recorder{sink: sink})
	if err != nil {
		return err
	}
	build := &api.BuildOptions{Services: project.ServiceNames(), Deps: true, Progress: "plain", Out: io.Discard}
	return b.Up(ctx, project, api.UpOptions{
		Create: api.CreateOptions{
			Build:                build,
			Recreate:             api.RecreateDiverged,
			RecreateDependencies: api.RecreateDiverged,
			Inherit:              true,
			Services:             slices.Clone(services),
		},
		Start: api.StartOptions{Project: project},
	})
}

// Down implements client.Client.
func (c *Client) Down(ctx context.Context, req client.DownRequest, sink func(client.OpEvent)) error {
	b, err := c.cfg.NewBackend(recorder{sink: sink})
	if err != nil {
		return err
	}
	return b.Down(ctx, c.cfg.Name, api.DownOptions{
		Project:       c.cfg.Project,
		Volumes:       req.Volumes,
		RemoveOrphans: req.RemoveOrphans,
		Images:        api.ImagePruneMode(req.Images),
	})
}

// Inspect implements client.Client.
func (c *Client) Inspect(ctx context.Context, id string) (client.Detail, error) {
	if c.cfg.Inspect == nil {
		return client.Detail{ID: id}, errors.New("inspect is not available")
	}
	r, err := c.cfg.Inspect(ctx, id)
	if err != nil {
		return client.Detail{}, err
	}
	return convertDetail(r), nil
}

func convertDetail(r container.InspectResponse) client.Detail {
	d := client.Detail{ID: r.ID, RestartCount: r.RestartCount}
	if s := r.State; s != nil {
		d.OOMKilled, d.ExitCode, d.Error = s.OOMKilled, s.ExitCode, s.Error
		d.StartedAt, _ = time.Parse(time.RFC3339Nano, s.StartedAt)
		if h := s.Health; h != nil {
			d.Health, d.FailingStreak = string(h.Status), h.FailingStreak
			for _, p := range h.Log {
				if p != nil {
					d.Probes = append(d.Probes, client.ProbeResult{Start: p.Start, ExitCode: p.ExitCode, Output: p.Output})
				}
			}
		}
	}
	if r.Config != nil && r.Config.Healthcheck != nil {
		h := r.Config.Healthcheck
		d.Test, d.Interval, d.Timeout, d.StartPeriod, d.Retries = h.Test, h.Interval, h.Timeout, h.StartPeriod, h.Retries
	}
	return d
}

var (
	quotedNames  = regexp.MustCompile(`"([^"]+)"`)
	syncMessage  = regexp.MustCompile(`^Syncing service "[^"]+" after `)
	rebuildStart = regexp.MustCompile(`^Rebuilding service\(s\) `)
	builtMessage = regexp.MustCompile(`^service\(s\) .* successfully built$`)
	restartedMsg = regexp.MustCompile(`^service\(s\) .* restarted$`)
)

// parseWatch classifies a line of the watcher's free text (gap G3). It is
// brittle by nature: the formats are pinned by TestParseWatch.
func parseWatch(text string, isErr bool) client.WatchEvent {
	e := client.WatchEvent{Text: strings.TrimSpace(text)}
	for _, m := range quotedNames.FindAllStringSubmatch(text, -1) {
		e.Services = append(e.Services, m[1])
	}
	switch {
	case isErr || strings.HasPrefix(text, "Build failed") || strings.HasPrefix(text, "Failed to"):
		e.Kind = client.WatchFailed
	case text == "Watch enabled":
		e.Kind = client.WatchEnabled
	case strings.HasPrefix(text, "Watch disabled"):
		e.Kind = client.WatchDisabled
	case syncMessage.MatchString(text):
		e.Kind = client.WatchSync
	case rebuildStart.MatchString(text):
		e.Kind = client.WatchRebuild
	case builtMessage.MatchString(text):
		e.Kind = client.WatchBuilt
	case restartedMsg.MatchString(text):
		e.Kind = client.WatchRestarted
	}
	return e
}

// watchConsumer receives what the watcher logs.
type watchConsumer struct{ sink func(client.WatchEvent) }

func (w watchConsumer) Log(_, message string)    { w.sink(parseWatch(message, false)) }
func (w watchConsumer) Err(_, message string)    { w.sink(parseWatch(message, true)) }
func (w watchConsumer) Status(_, message string) { w.sink(parseWatch(message, false)) }

// Watch implements client.Client like `docker compose watch`: up first (the
// services that build and develop are rebuilt), then watch, in the caller's
// context so that cancelling it ends the watch without touching the stack
// (gap G9).
func (c *Client) Watch(ctx context.Context, sink func(client.WatchEvent)) error {
	if c.cfg.LoadProject == nil || c.cfg.Project == nil {
		return errors.New("watch needs a compose file (label-only mode)")
	}
	project, err := c.cfg.LoadProject(ctx)
	if err != nil {
		return err
	}
	b, err := c.cfg.NewBackend(recorder{sink: func(e client.OpEvent) {
		if e.Text != "" {
			sink(client.WatchEvent{Kind: client.WatchStarting, Text: e.Resource + " " + e.Text})
		}
	}})
	if err != nil {
		return err
	}
	for name, s := range project.Services {
		if s.Build != nil && s.Develop != nil {
			s.PullPolicy = types.PullPolicyBuild
			project.Services[name] = s
		}
	}
	build := api.BuildOptions{Progress: "plain", Out: io.Discard}
	err = b.Up(ctx, project, api.UpOptions{
		Create: api.CreateOptions{Build: &build, Recreate: api.RecreateDiverged, RecreateDependencies: api.RecreateNever, Inherit: true},
		Start:  api.StartOptions{Project: project},
	})
	if err != nil {
		return err
	}
	return b.Watch(ctx, project, api.WatchOptions{Build: &build, LogTo: watchConsumer{sink: sink}, Prune: true})
}

// HubConfig wires a Hub to Compose.
type HubConfig struct {
	// NewBackend returns a Compose service (progress is not reported).
	NewBackend func(ep api.EventProcessor) (api.Compose, error)
	// Open builds the client of a project: the adapter owns project resolution.
	Open func(ctx context.Context, t client.Target) (client.Client, error)
	// Dir is the directory the TUI was started in.
	Dir string
}

// Hub implements client.Hub: the engine's projects through the SDK, the
// local disk for the browser.
type Hub struct {
	client.LocalFS
	cfg HubConfig
}

var _ client.Hub = (*Hub)(nil)

// NewHub returns a Hub for cfg.
func NewHub(cfg HubConfig) *Hub { return &Hub{cfg: cfg} }

// List implements client.Hub.
func (h *Hub) List(ctx context.Context) ([]client.ProjectInfo, error) {
	b, err := h.cfg.NewBackend(nopProcessor{})
	if err != nil {
		return nil, err
	}
	stacks, err := b.List(ctx, api.ListOptions{All: true})
	if err != nil {
		return nil, err
	}
	out := make([]client.ProjectInfo, 0, len(stacks))
	for _, s := range stacks {
		info := client.ProjectInfo{Name: s.Name, Status: s.Status}
		for _, f := range strings.Split(s.ConfigFiles, ",") {
			if f = strings.TrimSpace(f); f != "" {
				info.ConfigFiles = append(info.ConfigFiles, f)
			}
		}
		out = append(out, info)
	}
	slices.SortFunc(out, func(a, b client.ProjectInfo) int { return strings.Compare(a.Name, b.Name) })
	return out, nil
}

// Open implements client.Hub.
func (h *Hub) Open(ctx context.Context, t client.Target) (client.Client, error) {
	return h.cfg.Open(ctx, t)
}

// Cwd implements client.Hub.
func (h *Hub) Cwd() string { return h.cfg.Dir }
