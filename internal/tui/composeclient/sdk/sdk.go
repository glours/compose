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

// Package sdk implements composeclient.ComposeClient on top of the public
// Compose SDK (pkg/api) and the Engine client the existing commands use. It
// never reaches into the Compose internals.
package sdk

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/compose-spec/compose-go/v2/cli"
	"github.com/compose-spec/compose-go/v2/errdefs"
	"github.com/compose-spec/compose-go/v2/loader"
	"github.com/compose-spec/compose-go/v2/types"
	"github.com/moby/moby/api/pkg/stdcopy"
	"github.com/moby/moby/client"

	cc "github.com/docker/compose/v5/internal/tui/composeclient"
	"github.com/docker/compose/v5/pkg/api"
	"github.com/docker/compose/v5/pkg/compose"
)

// Config is what the adapter (cmd/compose/tui.go) injects: internal/tui cannot
// import the CLI package, which owns project resolution.
type Config struct {
	// NewService builds an api.Compose with the CLI's backend options plus
	// extra, applied last so that they win.
	NewService func(extra ...compose.Option) (api.Compose, error)
	// Engine is the Engine API client.
	Engine client.APIClient
	// ResolveProject resolves the project of the working directory exactly as
	// the other commands do. The model may be nil (label-only fallback).
	ResolveProject func(ctx context.Context) (*types.Project, string, error)
	// PrepareJob makes a job runnable like a service (its profile, its dependencies): the CLI's own step of `run`,
	// which lives unexported in cmd/compose (gap G25), so the adapter hands it over. Nil: jobs cannot be run.
	PrepareJob func(project *types.Project, name string) (*types.Project, error)
	// DryRun is the global --dry-run: operations must stay dry (see run).
	DryRun bool
	// ConfigFiles are the files named on the command line (-f); empty means discovery in the working directory.
	ConfigFiles []string
	// ContextName and Host describe the Docker context in use.
	ContextName string
	Host        string
}

// Client is the SDK-backed ComposeClient.
type Client struct {
	cfg  Config
	read api.Compose

	mu     sync.Mutex
	models map[string]*types.Project
}

var _ cc.ComposeClient = (*Client)(nil)

// New returns a client with one long-lived api.Compose for the reads.
func New(cfg Config) (*Client, error) {
	read, err := cfg.NewService(quiet()...)
	if err != nil {
		return nil, err
	}
	return &Client{cfg: cfg, read: read, models: map[string]*types.Project{}}, nil
}

// quiet keeps an api.Compose from writing to the terminal: the default prompt
// and several operations print to stdout, and the CLI's progress display
// renders on stderr, which would corrupt the screen (gaps G4, G7).
func quiet(extra ...compose.Option) []compose.Option {
	return append([]compose.Option{
		compose.WithEventProcessor(noopProcessor{}),
		compose.WithStreams(io.Discard, io.Discard, strings.NewReader("")),
		compose.WithPrompt(func(context.Context, string, bool) (bool, error) { return false, nil }),
	}, extra...)
}

type noopProcessor struct{}

func (noopProcessor) Start(context.Context, string) {}
func (noopProcessor) On(...api.Resource)            {}
func (noopProcessor) Done(string, bool)             {}

// Ping implements cc.ComposeClient.
func (c *Client) Ping(ctx context.Context) (cc.EngineInfo, error) {
	if _, err := c.cfg.Engine.Ping(ctx, client.PingOptions{NegotiateAPIVersion: true}); err != nil {
		return cc.EngineInfo{}, err
	}
	info := cc.EngineInfo{Context: c.cfg.ContextName, Host: c.cfg.Host}
	if res, err := c.cfg.Engine.Info(ctx, client.InfoOptions{}); err == nil {
		info.Version = res.Info.ServerVersion
		info.Desktop = res.Info.OperatingSystem == "Docker Desktop"
	}
	return info, nil
}

// CurrentProject implements cc.ComposeClient.
func (c *Client) CurrentProject(ctx context.Context) (cc.Project, error) {
	model, name, err := c.cfg.ResolveProject(ctx)
	if err != nil {
		if errdefs.IsNotFoundError(err) {
			return cc.Project{}, cc.ErrNoProject
		}
		if p, ok := c.invalidCurrent(ctx, err); ok {
			return p, nil
		}
		return cc.Project{}, err
	}
	return c.remember(name, model), nil
}

func (c *Client) remember(name string, model *types.Project) cc.Project {
	if model == nil {
		return cc.Project{Name: name, LabelOnly: true}
	}
	c.mu.Lock()
	c.models[model.Name] = model
	c.mu.Unlock()
	return convertProject(model)
}

func (c *Client) model(name string) *types.Project {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.models[name]
}

func convertProject(p *types.Project) cc.Project {
	out := cc.Project{Name: p.Name, ConfigFiles: p.ComposeFiles, WorkingDir: p.WorkingDir}
	completes := map[string]bool{} // services something waits on to complete
	for _, s := range p.Services {
		for dep, cond := range s.DependsOn {
			if cond.Condition == types.ServiceConditionCompletedSuccessfully {
				completes[dep] = true
			}
		}
	}
	for _, name := range p.ServiceNames() {
		out.Services = append(out.Services, convertService(p, p.Services[name], completes))
	}
	for _, name := range slices.Sorted(maps.Keys(p.Jobs)) {
		out.Jobs = append(out.Jobs, convertJob(p, name, p.Jobs[name]))
	}
	disabled := make([]string, 0, len(p.DisabledServices))
	for name := range p.DisabledServices {
		disabled = append(disabled, name)
	}
	slices.Sort(disabled)
	for _, name := range disabled {
		out.Inactive = append(out.Inactive, convertService(p, p.DisabledServices[name], nil))
	}
	return out
}

func convertJob(p *types.Project, name string, j types.JobConfig) cc.JobSpec {
	spec := cc.JobSpec{Name: name, Image: j.Image, HasBuild: j.Build != nil, ManualDisabled: compose.ManualTriggerDisabled(j)}
	if spec.Image == "" {
		spec.Image = p.Name + "-" + name
	}
	if j.Triggers != nil {
		for _, s := range j.Triggers.Schedule {
			spec.Schedules = append(spec.Schedules, s.Cron)
		}
	}
	return spec
}

func convertService(p *types.Project, s types.ServiceConfig, completes map[string]bool) cc.ServiceSpec {
	spec := cc.ServiceSpec{
		Name:           s.Name,
		Replicas:       s.GetScale(),
		HasHealthcheck: s.HealthCheck != nil && !s.HealthCheck.Disable,
		HasWatch:       s.Develop != nil && len(s.Develop.Watch) > 0,
		Image:          api.GetImageNameOrDefault(s, p.Name),
		HasBuild:       s.Build != nil,
		Restart:        s.Restart,
		Profiles:       slices.Clone(s.Profiles),
	}
	spec.OneShot = completes[s.Name] && (s.Restart == "" || s.Restart == "no")
	for _, port := range s.Ports {
		spec.Ports = append(spec.Ports, formatPort(port.Published, int(port.Target)))
	}
	for dep := range s.DependsOn {
		spec.DependsOn = append(spec.DependsOn, dep)
	}
	slices.Sort(spec.DependsOn)
	return spec
}

// Inspect implements cc.ComposeClient.
func (c *Client) Inspect(ctx context.Context, id string) (cc.ContainerDetail, error) {
	res, err := c.cfg.Engine.ContainerInspect(ctx, id, client.ContainerInspectOptions{})
	if err != nil {
		return cc.ContainerDetail{}, err
	}
	ct := res.Container
	d := cc.ContainerDetail{RestartCount: ct.RestartCount}
	if ct.State != nil {
		d.OOMKilled, d.Error = ct.State.OOMKilled, ct.State.Error
		d.StartedAt, _ = time.Parse(time.RFC3339Nano, ct.State.StartedAt)
		d.FinishedAt, _ = time.Parse(time.RFC3339Nano, ct.State.FinishedAt)
	}
	return d, nil
}

func formatPort(published string, target int) string {
	if published == "" || published == "0" {
		return strconv.Itoa(target)
	}
	return fmt.Sprintf("%s→%d", published, target)
}

// Projects implements cc.ComposeClient.
func (c *Client) Projects(ctx context.Context) ([]cc.Stack, error) {
	stacks, err := c.read.List(ctx, api.ListOptions{All: true})
	if err != nil {
		return nil, err
	}
	out := make([]cc.Stack, 0, len(stacks))
	for _, s := range stacks {
		st := cc.Stack{Name: s.Name, Status: s.Status}
		if s.ConfigFiles != "" {
			st.ConfigFiles = strings.Split(s.ConfigFiles, ",")
		}
		out = append(out, st)
	}
	slices.SortFunc(out, func(a, b cc.Stack) int { return strings.Compare(a.Name, b.Name) })
	return out, nil
}

// OpenProject implements cc.ComposeClient. The files recorded on the containers
// are all the SDK offers (gap G14): the project directory is assumed to be the
// directory of the first one.
func (c *Client) OpenProject(ctx context.Context, s cc.Stack) (cc.Project, error) {
	if len(s.ConfigFiles) == 0 {
		return cc.Project{Name: s.Name, LabelOnly: true, FileMissing: true}, nil
	}
	model, err := c.read.LoadProject(ctx, api.ProjectLoadOptions{
		ProjectName: s.Name,
		ConfigPaths: s.ConfigFiles,
		WorkingDir:  filepath.Dir(s.ConfigFiles[0]),
	})
	if err != nil {
		if existing(s.ConfigFiles) { // there, but not loadable: say why
			return invalidProject(s.Name, s.ConfigFiles, filepath.Dir(s.ConfigFiles[0]), err), nil
		}
		return cc.Project{Name: s.Name, ConfigFiles: s.ConfigFiles, LabelOnly: true, FileMissing: true}, nil
	}
	return c.remember(s.Name, model), nil
}

// Containers implements cc.ComposeClient.
func (c *Client) Containers(ctx context.Context, project string) ([]cc.Container, error) {
	if project == cc.AllProjects {
		return nil, errors.New("listing all projects is not supported yet")
	}
	list, err := c.read.Ps(ctx, project, api.PsOptions{All: true})
	if err != nil {
		return nil, err
	}
	out := make([]cc.Container, 0, len(list))
	for _, s := range list {
		out = append(out, cc.Container{
			ID:       s.ID,
			Name:     s.Name,
			Project:  s.Project,
			Service:  s.Service,
			OneOff:   s.Labels[api.OneoffLabel] == "True",
			State:    string(s.State),
			Health:   string(s.Health),
			ExitCode: s.ExitCode,
			Image:    s.Image,
			Ports:    formatPublishers(s.Publishers),
			Created:  time.Unix(s.Created, 0),
		})
	}
	return out, nil
}

func formatPublishers(ps api.PortPublishers) []string {
	var out []string
	for _, p := range ps {
		s := formatPort(strconv.Itoa(p.PublishedPort), p.TargetPort)
		if !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	return out
}

// Events implements cc.ComposeClient.
func (c *Client) Events(ctx context.Context, project string, since time.Time) (<-chan cc.Event, <-chan error) {
	ch := make(chan cc.Event, 256)
	errc := make(chan error, 1)
	opts := api.EventsOptions{
		Consumer: func(e api.Event) error {
			select {
			case ch <- convertEvent(e):
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		},
	}
	if !since.IsZero() {
		opts.Since = since.Format(time.RFC3339Nano)
	}
	go func() {
		err := c.read.Events(ctx, project, opts)
		if err != nil && ctx.Err() == nil {
			errc <- err
		}
		close(errc)
		close(ch)
	}()
	return ch, errc
}

func convertEvent(e api.Event) cc.Event {
	code, _ := strconv.Atoi(e.Attributes["exitCode"])
	return cc.Event{
		Time:        e.Timestamp,
		Service:     e.Service,
		ContainerID: e.Container,
		Name:        e.Attributes["name"],
		Action:      e.Status,
		ExitCode:    code,
	}
}

// Logs implements cc.ComposeClient.
func (c *Client) Logs(ctx context.Context, project string, req cc.LogRequest) (<-chan cc.LogLine, <-chan error) {
	ch := make(chan cc.LogLine, 512)
	errc := make(chan error, 1)
	consumer := &logConsumer{ctx: ctx, project: project, out: ch}
	tail := strconv.Itoa(max(req.Tail, 0))
	switch {
	case req.Tail == 0:
		tail = "200"
	case req.Tail < 0:
		tail = "all"
	}
	go func() {
		var err error
		if len(req.Containers) > 0 {
			err = c.containerLogs(ctx, req, consumer)
		} else {
			err = c.read.Logs(ctx, project, consumer, api.LogOptions{
				Services:   req.Services,
				Tail:       tail,
				Follow:     req.Follow,
				Since:      req.Since,
				Until:      req.Until,
				Index:      req.Index,
				Timestamps: req.Timestamps,
			})
		}
		if err != nil && ctx.Err() == nil {
			errc <- err
		}
		close(errc)
		close(ch)
	}()
	return ch, errc
}

// logConsumer adapts the SDK callbacks, which run concurrently from one
// goroutine per container, to a channel. Sending stops when ctx is done.
type logConsumer struct {
	ctx     context.Context
	project string
	out     chan<- cc.LogLine
}

func (l *logConsumer) send(container, text string) {
	l.sendFrom(container, serviceOf(l.project, container), text)
}

func (l *logConsumer) sendFrom(container, service, text string) {
	line := cc.LogLine{Time: time.Now(), Container: container, Service: service, Text: strings.TrimRight(text, "\r\n")}
	select {
	case l.out <- line:
	case <-l.ctx.Done():
	}
}

func (l *logConsumer) Log(container, message string) { l.send(container, message) }
func (l *logConsumer) Err(container, message string) { l.send(container, message) }
func (l *logConsumer) Status(container, message string) {
	l.send(container, "── "+message+" ──")
}

// serviceOf extracts the service from "project-service-N" (or "project_service_N").
func serviceOf(project, container string) string {
	name := strings.TrimPrefix(strings.TrimPrefix(container, project+"-"), project+"_")
	if i := strings.LastIndexAny(name, "-_"); i > 0 {
		if _, err := strconv.Atoi(name[i+1:]); err == nil {
			return name[:i]
		}
	}
	return name
}

// Run implements cc.ComposeClient.
func (c *Client) Run(ctx context.Context, a cc.Action) <-chan cc.OpEvent {
	out := make(chan cc.OpEvent, 64)
	go func() {
		defer close(out)
		err := c.run(ctx, a, &opProcessor{out: out})
		done := cc.OpEvent{Done: true, Err: err}
		select {
		case out <- done: // the room kept for it
		default:
			select {
			case out <- done:
			case <-ctx.Done(): // nobody reads any more (the TUI quit)
			}
		}
	}()
	return out
}

func (c *Client) run(ctx context.Context, a cc.Action, proc *opProcessor) error {
	// One api.Compose per operation: EventProcessor.On has no operation
	// identity (gap G4).
	// Streams carry a job's output to the screen, but NewComposeService re-wraps the ORIGINAL docker CLI when any
	// stream is given (quiet() gives them), which silently throws away the dry-run client of a global --dry-run:
	// operations would run for real under a DRY-RUN badge. So a dry run gets no streams at all (guarded by e2e tests).
	var svc api.Compose
	var err error
	if c.cfg.DryRun {
		svc, err = c.cfg.NewService(compose.WithEventProcessor(proc), compose.WithPrompt(proc.prompt))
	} else {
		svc, err = c.cfg.NewService(quiet(compose.WithEventProcessor(proc), compose.WithPrompt(proc.prompt), compose.WithStreams(proc.lines(), proc.lines(), strings.NewReader("")))...)
	}
	if err != nil {
		return err
	}
	model := c.model(a.Project)
	if model != nil && len(a.Services) > 0 {
		if model, err = model.WithServicesEnabled(a.Services...); err != nil {
			return err
		}
	}
	switch a.Verb {
	case cc.VerbRestart:
		return svc.Restart(ctx, a.Project, api.RestartOptions{Project: model, Services: a.Services, Timeout: timeoutOf(a), NoDeps: flagOn(a, "no-deps")})
	case cc.VerbStart:
		return svc.Start(ctx, a.Project, api.StartOptions{
			Project: model, AttachTo: a.Services, Services: a.Services, Wait: flagOn(a, "wait"), WaitTimeout: seconds(a, "wait-timeout"),
		})
	case cc.VerbStop:
		return svc.Stop(ctx, a.Project, api.StopOptions{Project: model, Services: a.Services, Timeout: timeoutOf(a)})
	case cc.VerbUp:
		return upOptions(model, a).run(ctx, svc)
	case cc.VerbRun:
		return c.runJob(ctx, svc, model, a)
	case cc.VerbDown:
		return svc.Down(ctx, a.Project, api.DownOptions{Project: model, Volumes: a.Volumes, RemoveOrphans: a.RemoveOrphans})
	default:
		return fmt.Errorf("unsupported action %q", a.Verb)
	}
}

// flagOn is whether a switch of the action is on; flagSet whether a flag was given at all.
func flagOn(a cc.Action, name string) bool {
	v, ok := a.Flag(name)
	return ok && v != "false"
}

func flagSet(a cc.Action, name string) bool {
	_, ok := a.Flag(name)
	return ok
}

// seconds reads a number-of-seconds flag; 0 when it is absent or not a number (the parser validates it).
func seconds(a cc.Action, name string) time.Duration {
	v, _ := a.Flag(name)
	n, err := strconv.Atoi(v)
	if err != nil || n < 0 {
		return 0
	}
	return time.Duration(n) * time.Second
}

// timeoutOf is `--timeout`: unset keeps the container's own stop timeout, like the CLI (optionalTimeout).
func timeoutOf(a cc.Action) *time.Duration {
	if !flagSet(a, "timeout") {
		return nil
	}
	d := seconds(a, "timeout")
	return &d
}

// upRun is `docker compose up -d [services]` with the CLI's defaults (gap G8): detached (never
// attached: G9), diverged containers recreated, anonymous volumes kept, missing images built.
type upRun struct {
	model *types.Project
	a     cc.Action
	err   error
}

func upOptions(model *types.Project, a cc.Action) upRun {
	r := upRun{model: model, a: a}
	if model == nil {
		r.err = errors.New("up needs the compose file: this project is known from its containers only")
	}
	return r
}

// applyUpOptions does to a copy of the model what `up --build` and `up --pull always` do to the services
// in play (cmd/compose createOptions.Apply, G8): the cached model is never touched.
func applyUpOptions(model *types.Project, a cc.Action) (*types.Project, error) {
	if a.Build != cc.BuildAlways && a.Pull != cc.PullAlways {
		return model, nil
	}
	return model.WithServicesTransform(func(_ string, s types.ServiceConfig) (types.ServiceConfig, error) {
		if a.Pull == cc.PullAlways {
			s.PullPolicy = types.PullPolicyAlways
		}
		if a.Build == cc.BuildAlways && s.Build != nil {
			s.PullPolicy = types.PullPolicyBuild
		}
		return s, nil
	})
}

func (r upRun) run(ctx context.Context, svc api.Compose) error {
	if r.err != nil {
		return r.err
	}
	model := r.model
	if len(r.a.Services) > 0 {
		var err error
		if model, err = model.WithSelectedServices(r.a.Services); err != nil {
			return err
		}
	}
	model, err := applyUpOptions(model, r.a)
	if err != nil {
		return err
	}
	var build *api.BuildOptions
	if r.a.Build != cc.BuildNever {
		build = &api.BuildOptions{Services: model.ServiceNames(), Deps: true}
	}
	recreate := api.RecreateDiverged
	if r.a.ForceRecreate {
		recreate = api.RecreateForce
	}
	return svc.Up(ctx, model, api.UpOptions{
		Create: api.CreateOptions{
			Build:                build,
			Services:             r.a.Services,
			Recreate:             recreate,
			RecreateDependencies: api.RecreateDiverged,
			Inherit:              true,
		},
		Start: api.StartOptions{Project: model, Services: r.a.Services},
	})
}

// opProcessor turns the SDK's progress events into OpEvents. It never blocks the
// operation: when the consumer is slow, progress is dropped, and room is kept
// for the final event.
type opProcessor struct {
	out chan<- cc.OpEvent
}

func (p *opProcessor) Start(context.Context, string) {}
func (p *opProcessor) Done(string, bool)             {}

// prompt hands a question of Compose to the user through the operation's events and waits for the
// answer; cancelling the operation answers "no" by returning the context's error.
func (p *opProcessor) prompt(ctx context.Context, message string, def bool) (bool, error) {
	reply := make(chan bool, 1)
	select {
	case p.out <- cc.OpEvent{Prompt: &cc.Prompt{Message: message, Default: def, Reply: reply}}:
	case <-ctx.Done():
		return false, ctx.Err()
	}
	select {
	case v := <-reply:
		return v, nil
	case <-ctx.Done():
		return false, ctx.Err()
	}
}

func (p *opProcessor) On(events ...api.Resource) {
	for _, e := range events {
		if len(p.out) >= cap(p.out)-1 {
			return
		}
		p.out <- cc.OpEvent{
			Resource: e.ID, Text: strings.TrimSpace(e.Text + " " + e.Details), Failed: e.Status == api.Error,
			Status: cc.OpStatus(e.Status), Percent: e.Percent, Parent: e.ParentID,
		}
	}
}

// ReadDir implements cc.ComposeClient. It reads at most cc.MaxScan entries, in
// batches, so that a huge or slow directory neither blocks for long nor fills the memory.
func (c *Client) ReadDir(ctx context.Context, path string) ([]cc.RawEntry, bool, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, false, unwrapPathError(err)
	}
	defer f.Close() //nolint:errcheck // read-only
	var out []cc.RawEntry
	for {
		if err := ctx.Err(); err != nil {
			return nil, false, err
		}
		batch, err := f.ReadDir(512)
		for _, de := range batch {
			out = append(out, rawEntry(path, de))
		}
		switch {
		case errors.Is(err, io.EOF):
			return out, false, nil
		case err != nil:
			return out, false, unwrapPathError(err)
		case len(out) >= cc.MaxScan:
			return out, true, nil
		}
	}
}

func rawEntry(dir string, de fs.DirEntry) cc.RawEntry {
	e := cc.RawEntry{Name: de.Name(), IsDir: de.IsDir()}
	if de.Type()&fs.ModeSymlink != 0 {
		e.Symlink = true
		fi, err := os.Stat(filepath.Join(dir, de.Name()))
		e.IsDir, e.Broken = err == nil && fi.IsDir(), err != nil
	}
	return e
}

// unwrapPathError drops the "open /path:" prefix: the UI shows the path itself.
func unwrapPathError(err error) error {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return pe.Err
	}
	return err
}

// OpenPath implements cc.ComposeClient. The files are always explicit: the
// default discovery of the library walks up to the parent directories and would
// load an unrelated project (gap G19); and the name is resolved without the
// process environment, which would give every browsed project the name of the
// working directory's one (gap G18).
func (c *Client) OpenPath(ctx context.Context, t cc.OpenTarget) (cc.Project, error) {
	dir, files := t.Dir, t.Files
	if len(files) == 0 {
		files = cc.BuildDir(dir, candidateEntries(dir), true, false).Project
		if len(files) == 0 {
			return cc.Project{}, fmt.Errorf("no compose file in %s", dir)
		}
	} else {
		dir = filepath.Dir(files[0])
	}
	name := projectName(ctx, files, dir)
	model, err := c.read.LoadProject(ctx, api.ProjectLoadOptions{ProjectName: name, ConfigPaths: files, WorkingDir: dir})
	if err != nil {
		return invalidProject(name, files, dir, err), nil // opened all the same: the screen shows why it cannot load
	}
	p := c.remember(model.Name, model)
	for _, k := range inheritedComposeVars() {
		p.Warnings = append(p.Warnings, k+" is set in the environment and applies to this project")
	}
	return p, nil
}

// projectName resolves the name the project would have in dir, ignoring the
// process environment: COMPOSE_PROJECT_NAME of the directory's .env, then the
// `name:` of the files, then the directory name.
func projectName(ctx context.Context, files []string, dir string) string {
	opts, err := cli.NewProjectOptions(files, cli.WithWorkingDirectory(dir), cli.WithEnvFiles(), cli.WithDotEnv)
	if err == nil {
		var model map[string]any
		if model, err = opts.LoadModel(ctx); err == nil {
			if n, ok := model["name"].(string); ok && n != "" {
				return n
			}
		}
	}
	return loader.NormalizeProjectName(filepath.Base(dir))
}

// inheritedComposeVars are the variables of the process environment that still
// shape every project the library loads (COMPOSE_PROJECT_NAME is handled by projectName).
func inheritedComposeVars() []string {
	var out []string
	for _, k := range []string{"COMPOSE_FILE", "COMPOSE_PROFILES"} {
		if os.Getenv(k) != "" {
			out = append(out, k)
		}
	}
	return out
}

// candidateEntries stats the names `docker compose` looks for, instead of
// listing the directory: it is cheap, and a huge directory cannot hide them.
func candidateEntries(dir string) []cc.RawEntry {
	var out []cc.RawEntry
	for _, n := range append(slices.Clone(cc.ComposeFileNames), cc.OverrideFileNames...) {
		if fi, err := os.Stat(filepath.Join(dir, n)); err == nil && fi.Mode().IsRegular() {
			out = append(out, cc.RawEntry{Name: n})
		}
	}
	return out
}

// existing is whether every file is there.
func existing(files []string) bool {
	for _, f := range files {
		if _, err := os.Stat(f); err != nil {
			return false
		}
	}
	return len(files) > 0
}

// invalidProject is a project whose files exist and cannot be loaded: label-only, with the reason and the lines around it.
func invalidProject(name string, files []string, dir string, err error) cc.Project {
	le := cc.ParseLoadError(err, files)
	if le.Line > 0 && le.File != "" {
		if b, rerr := os.ReadFile(le.File); rerr == nil && len(b) < 1<<20 {
			le = le.WithExcerpt(string(b))
		}
	}
	return cc.Project{Name: name, ConfigFiles: files, WorkingDir: dir, LabelOnly: true, LoadErr: &le}
}

// invalidCurrent is the project of the working directory when its files are found but cannot be loaded.
func (c *Client) invalidCurrent(ctx context.Context, err error) (cc.Project, bool) {
	dir, derr := os.Getwd()
	if derr != nil {
		return cc.Project{}, false
	}
	files := c.cfg.ConfigFiles
	if len(files) == 0 {
		files = cc.BuildDir(dir, candidateEntries(dir), true, false).Project
	} else {
		files = absAll(files, dir)
	}
	if !existing(files) {
		return cc.Project{}, false
	}
	return invalidProject(projectName(ctx, files, filepath.Dir(files[0])), files, filepath.Dir(files[0]), err), true
}

func absAll(files []string, dir string) []string {
	out := make([]string, len(files))
	for i, f := range files {
		if filepath.IsAbs(f) {
			out[i] = f
			continue
		}
		out[i] = filepath.Join(dir, f)
	}
	return out
}

// Stamp implements cc.ComposeClient: size and modification time of the compose files and of the project's .env.
func (c *Client) Stamp(_ context.Context, p cc.Project) (string, error) {
	var b strings.Builder
	files := slices.Clone(p.ConfigFiles)
	if p.WorkingDir != "" {
		files = append(files, filepath.Join(p.WorkingDir, ".env"))
	}
	for _, f := range files {
		fi, err := os.Stat(f)
		if err != nil {
			fmt.Fprintf(&b, "%s:missing;", f)
			continue
		}
		fmt.Fprintf(&b, "%s:%d:%d;", f, fi.Size(), fi.ModTime().UnixNano())
	}
	return b.String(), nil
}

// planCollector remembers the words each container went through during a dry-run `up`.
type planCollector struct {
	mu   sync.Mutex
	seen map[string]string
	ord  []string
}

func (p *planCollector) Start(context.Context, string) {}
func (p *planCollector) Done(string, bool)             {}
func (p *planCollector) On(events ...api.Resource) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, e := range events {
		if kind, name := cc.ClassifyResource(e.ID); kind == cc.ResourceContainer {
			if _, ok := p.seen[name]; !ok {
				p.ord = append(p.ord, name)
			}
			p.seen[name] += "|" + strings.ToLower(e.Text)
		}
	}
}

// Preview implements cc.ComposeClient: an `up` in dry-run mode, which the engine client never lets change anything.
func (c *Client) Preview(ctx context.Context, project string) ([]cc.PlanItem, error) {
	model := c.model(project)
	if model == nil {
		return nil, errors.New("no model to preview")
	}
	col := &planCollector{seen: map[string]string{}}
	// No WithStreams here, unlike quiet(): NewComposeService re-wraps the ORIGINAL docker CLI when streams are
	// given, which silently throws away the dry-run client WithDryRun installed and turns the preview into a
	// real `up` (found on the real engine; guarded by the e2e test).
	svc, err := c.cfg.NewService(
		compose.WithDryRun,
		compose.WithEventProcessor(col),
		compose.WithPrompt(func(context.Context, string, bool) (bool, error) { return false, nil }),
	)
	if err != nil {
		return nil, err
	}
	if err := (upRun{model: model, a: cc.Action{Verb: cc.VerbUp, Project: project}}).run(ctx, svc); err != nil {
		return nil, err
	}
	return col.items(model, project), nil
}

// items are what the dry-run said about each container, as changes.
func (p *planCollector) items(model *types.Project, project string) []cc.PlanItem {
	p.mu.Lock()
	defer p.mu.Unlock()
	var out []cc.PlanItem
	for _, name := range p.ord {
		words := p.seen[name]
		change := cc.Unchanged
		switch {
		case strings.Contains(words, "|recreate"):
			change = cc.Recreate
		case strings.Contains(words, "|creat"):
			change = cc.Create
		case strings.Contains(words, "|start"):
			change = cc.Start
		}
		out = append(out, cc.PlanItem{Service: serviceOfContainer(model, project, name), Container: name, Change: change})
	}
	return out
}

// serviceOfContainer is the service of "<project>-<service>-<n>", by the model's service names.
func serviceOfContainer(model *types.Project, project, container string) string {
	best := ""
	for _, n := range model.ServiceNames() {
		if strings.HasPrefix(container, project+"-"+n+"-") && len(n) > len(best) {
			best = n
		}
	}
	if best == "" {
		return container
	}
	return best
}

// runJob runs a job, or a service once, the way `docker compose run -T` does: the engine's jobs API first for a
// declared job, a one-off container when it has none. The output goes to the operation's events; a non-zero exit
// code is the operation's error.
func (c *Client) runJob(ctx context.Context, svc api.Compose, model *types.Project, a cc.Action) error {
	if model == nil || len(a.Services) != 1 {
		return errors.New("run needs the compose file and one job or service")
	}
	name := a.Services[0]
	if c.cfg.PrepareJob != nil {
		var err error
		if model, err = c.cfg.PrepareJob(model, name); err != nil {
			return err
		}
	}
	opts := api.RunOptions{
		ProcessSpec: api.ProcessSpec{Service: name},
		CreateOptions: api.CreateOptions{
			Recreate: api.RecreateDiverged, RecreateDependencies: api.RecreateDiverged, Inherit: true,
			Build: &api.BuildOptions{Services: model.ServiceNames(), Deps: true},
		},
		Project: model,
	}
	if _, isJob := model.AllJobs()[name]; isJob {
		code, err := svc.RunJob(ctx, model, name, opts)
		if !errors.Is(err, api.ErrJobsNotSupported) {
			return exitError(name, code, err)
		}
	}
	code, err := svc.RunOneOffContainer(ctx, model, opts)
	return exitError(name, code, err)
}

func exitError(name string, code int, err error) error {
	switch {
	case err != nil:
		return err
	case code != 0:
		return fmt.Errorf("%s exited with code %d", name, code)
	}
	return nil
}

// lines is a writer that turns what a run prints into events, a line at a time.
func (p *opProcessor) lines() io.Writer { return &lineWriter{p: p} }

type lineWriter struct {
	p   *opProcessor
	buf []byte
}

func (w *lineWriter) Write(b []byte) (int, error) {
	w.buf = append(w.buf, b...)
	for {
		i := slices.Index(w.buf, '\n')
		if i < 0 {
			break
		}
		if len(w.p.out) < cap(w.p.out)-1 {
			w.p.out <- cc.OpEvent{Resource: "output", Text: strings.TrimRight(string(w.buf[:i]), "\r")}
		}
		w.buf = w.buf[i+1:]
	}
	if len(w.buf) > 1<<16 {
		w.buf = nil // a line that never ends is not worth the memory
	}
	return len(b), nil
}

// containerLogs streams the logs of given containers from the engine, whatever they are.
func (c *Client) containerLogs(ctx context.Context, req cc.LogRequest, consumer *logConsumer) error {
	tail := "200"
	switch {
	case req.Tail > 0:
		tail = strconv.Itoa(req.Tail)
	case req.Tail < 0:
		tail = "all"
	}
	var wg sync.WaitGroup
	var firstErr error
	var mu sync.Mutex
	for _, ct := range req.Containers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := c.streamContainer(ctx, ct, tail, req.Follow, consumer); err != nil {
				mu.Lock()
				firstErr = cmp.Or(firstErr, err)
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	return firstErr
}

func (c *Client) streamContainer(ctx context.Context, ct cc.Container, tail string, follow bool, consumer *logConsumer) error {
	info, err := c.cfg.Engine.ContainerInspect(ctx, ct.ID, client.ContainerInspectOptions{})
	if err != nil {
		return err
	}
	rc, err := c.cfg.Engine.ContainerLogs(ctx, ct.ID, client.ContainerLogsOptions{ShowStdout: true, ShowStderr: true, Tail: tail, Follow: follow})
	if err != nil {
		return err
	}
	defer rc.Close() //nolint:errcheck // read-only
	w := &containerLineWriter{consumer: consumer, name: strings.TrimPrefix(ct.Name, "/"), service: ct.Service}
	if info.Container.Config != nil && info.Container.Config.Tty {
		_, err = io.Copy(w, rc)
	} else {
		_, err = stdcopy.StdCopy(w, w, rc)
	}
	w.flush()
	if ctx.Err() != nil {
		return nil
	}
	return err
}

// containerLineWriter sends what a container prints to the consumer, a line at a time.
type containerLineWriter struct {
	consumer      *logConsumer
	name, service string
	buf           []byte
}

func (w *containerLineWriter) Write(b []byte) (int, error) {
	w.buf = append(w.buf, b...)
	for {
		i := slices.Index(w.buf, '\n')
		if i < 0 {
			break
		}
		w.consumer.sendFrom(w.name, w.service, string(w.buf[:i]))
		w.buf = w.buf[i+1:]
	}
	if len(w.buf) > 1<<16 { // a line that never ends: send what there is
		w.flush()
	}
	return len(b), nil
}

// flush sends the last line when the stream ends without a newline.
func (w *containerLineWriter) flush() {
	if len(w.buf) > 0 {
		w.consumer.sendFrom(w.name, w.service, string(w.buf))
		w.buf = nil
	}
}
