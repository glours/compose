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

// Package composeclient is the only view the TUI has of Compose. It is made of
// plain domain types and one interface, so that every screen can be tested
// against the in-memory fake without a daemon.
package composeclient

import (
	"context"
	"errors"
	"strings"
	"time"
)

// ErrNoProject is returned by CurrentProject when the working directory holds
// no Compose project and none was named: the TUI then opens on the projects view.
var ErrNoProject = errors.New("no compose project found")

// AllProjects, used as a project name, asks for every Compose project of the engine.
const AllProjects = ""

// Container states, as the engine reports them.
const (
	StateCreated    = "created"
	StateRunning    = "running"
	StatePaused     = "paused"
	StateRestarting = "restarting"
	StateExited     = "exited"
	StateDead       = "dead"
	StateRemoving   = "removing"
)

// Health states, as the engine reports them. Empty means no healthcheck.
const (
	HealthNone      = ""
	HealthStarting  = "starting"
	HealthHealthy   = "healthy"
	HealthUnhealthy = "unhealthy"
)

// ComposeClient is everything the TUI asks of Compose.
type ComposeClient interface {
	// Ping reports on the engine; an error means it is unreachable.
	Ping(ctx context.Context) (EngineInfo, error)
	// CurrentProject resolves the project of the working directory, like any
	// other command. It returns ErrNoProject when there is none.
	CurrentProject(ctx context.Context) (Project, error)
	// Projects lists the projects known to the engine.
	Projects(ctx context.Context) ([]Stack, error)
	// OpenProject loads another project from its recorded configuration files.
	// When they are gone it returns a label-only project (Project.FileMissing).
	OpenProject(ctx context.Context, s Stack) (Project, error)
	// ReadDir lists a directory for the file browser: at most MaxScan entries
	// are read, and truncated says there were more. It does not sort.
	ReadDir(ctx context.Context, path string) (entries []RawEntry, truncated bool, err error)
	// OpenPath loads the project of a directory (default discovery) or of
	// explicit compose files, the way `cd dir && docker compose` would.
	OpenPath(ctx context.Context, t OpenTarget) (Project, error)
	// Containers lists the containers (one-offs included) of a project.
	Containers(ctx context.Context, project string) ([]Container, error)
	// Events streams container events from since (zero: now). The channels are
	// closed when ctx is done or the stream ends; a terminal error, if any, is
	// sent on the second one first.
	Events(ctx context.Context, project string, since time.Time) (<-chan Event, <-chan error)
	// Logs streams log lines under the same channel contract as Events.
	Logs(ctx context.Context, project string, req LogRequest) (<-chan LogLine, <-chan error)
	// Stamp is a fingerprint of the files a project is loaded from (the compose files, the project's
	// .env): when it changes, the model on screen may be stale.
	Stamp(ctx context.Context, p Project) (string, error)
	// Preview says what an `up` of the project would do to its containers, without doing it (gap G21:
	// no plan API, so it is a dry-run `up`).
	Preview(ctx context.Context, project string) ([]PlanItem, error)
	// Inspect reads what the engine knows about one container and the listing does not (gaps G2, G16, G17).
	Inspect(ctx context.Context, id string) (ContainerDetail, error)
	// Run performs a mutation. Progress is streamed; the channel is closed after
	// a final OpEvent with Done set.
	Run(ctx context.Context, a Action) <-chan OpEvent
}

// EngineInfo describes the engine the TUI is connected to.
type EngineInfo struct {
	Context string
	Host    string
	Version string
	Desktop bool
}

// Stack is a project known to the engine.
type Stack struct {
	Name        string
	Status      string
	ConfigFiles []string
}

// ServiceSpec is a service as the Compose model declares it.
type ServiceSpec struct {
	Name           string
	Replicas       int
	HasHealthcheck bool
	HasWatch       bool
	Ports          []string
	DependsOn      []string
	// Image is the image the service runs (named, or the one Compose builds it to); HasBuild says it is built.
	Image    string
	HasBuild bool
	// Restart is the restart policy as written ("", "no", "always"…).
	Restart string
	// Profiles are the profiles the service belongs to; empty means it always runs.
	Profiles []string
	// OneShot marks a service meant to run to completion: it does not restart and something
	// depends on it with service_completed_successfully.
	OneShot bool
}

// Project is the Compose model the TUI works on.
type Project struct {
	Name        string
	ConfigFiles []string
	WorkingDir  string
	Services    []ServiceSpec
	// Inactive are the services the active profiles leave out: not created, startable by naming them.
	Inactive []ServiceSpec
	// LoadErr is why the compose files cannot be loaded; the project is then label-only.
	LoadErr *LoadError
	// Jobs are the `jobs:` of the file: run to completion, by hand or on a schedule.
	Jobs []JobSpec
	// LabelOnly means there is no model: services come from the containers.
	LabelOnly bool
	// FileMissing means the model was recorded on containers but its files are gone.
	FileMissing bool
	// Warnings are things the user should know about how the project was loaded.
	Warnings []string
}

// Container is a container of a project.
type Container struct {
	ID       string
	Name     string
	Project  string
	Service  string
	OneOff   bool
	State    string
	Health   string
	ExitCode int
	Image    string
	Ports    []string
	Created  time.Time
}

// Event is a container event of a project.
type Event struct {
	Time        time.Time
	Service     string
	ContainerID string
	Name        string
	// Action is the raw engine action, e.g. "die" or "health_status: unhealthy".
	Action   string
	ExitCode int
}

// JobSpec is a job of the compose file.
type JobSpec struct {
	Name string
	// ManualDisabled is `triggers.manual: false`: the job runs on its schedule only.
	ManualDisabled bool
	// Schedules are the cron expressions of its triggers.
	Schedules []string
	Image     string
	HasBuild  bool
}

// LogRequest selects the logs to stream.
type LogRequest struct {
	// Containers, when set, are streamed from the engine whatever they are (the runs of a job are not part of
	// the services' logs: gap G27); Services is then ignored.
	Containers []Container
	Services   []string
	// Tail is the number of lines to start from; 0 means the default (200), -1 all of them.
	Tail   int
	Follow bool
	// Since and Until are as the CLI takes them (a timestamp or a duration such as 10m); Index selects one replica
	// (1-based, 0 all); Timestamps prefixes the lines with the time.
	Since, Until string
	Index        int
	Timestamps   bool
}

// LogLine is one line of a container's logs.
type LogLine struct {
	Time      time.Time
	Container string
	Service   string
	Text      string
}

// Verb is a mutation of a project.
type Verb string

// The verbs the TUI knows.
const (
	VerbRestart Verb = "restart"
	VerbUp      Verb = "up"
	VerbStart   Verb = "start"
	VerbStop    Verb = "stop"
	VerbDown    Verb = "down"
	// VerbRun runs a job, or a service once, like `docker compose run`: a one-off container whose run is kept.
	VerbRun Verb = "run"
	// VerbLogs is not a mutation: it names the command of the command line that opens the logs.
	VerbLogs Verb = "logs"
)

// Action is a mutation to perform.
type Action struct {
	Verb     Verb
	Project  string
	Services []string
	// Volumes and RemoveOrphans are the options of down.
	Volumes, RemoveOrphans bool
	// Build and Pull are the options of up: Build is "" (build what is missing), BuildAlways (--build) or
	// BuildNever (--no-build); Pull is "" (when missing) or PullAlways (--pull always).
	Build, Pull string
	// ForceRecreate recreates the containers of the services (up --force-recreate): how a one-shot service runs again.
	ForceRecreate bool
	// Flags are the flags typed or chosen in a form, in the order of the command line; Args are the words after the
	// services (a command to run, a path). The CLI shown is built from all of them.
	Flags []FlagValue
	Args  []string
}

// FlagValue is a flag of the CLI. A switch (Switch) is on when Value is "true"; any other flag takes Value as its text,
// whatever it says.
type FlagValue struct {
	Name, Value string
	Switch      bool
}

// Flag returns the value of a flag and whether it was given.
func (a Action) Flag(name string) (string, bool) {
	for i := len(a.Flags) - 1; i >= 0; i-- { // the last one wins, like the CLI
		if a.Flags[i].Name == name {
			return a.Flags[i].Value, true
		}
	}
	return "", false
}

// The values of Action.Build and Action.Pull.
const (
	BuildAlways = "always"
	BuildNever  = "never"
	PullAlways  = "always"
)

// CLI renders the exact command line equivalent to the action.
func (a Action) CLI() string {
	parts := []string{"docker compose"}
	if a.Project != "" {
		parts = append(parts, "-p", a.Project)
	}
	parts = append(parts, string(a.Verb))
	switch {
	case a.Verb == VerbUp:
		parts = append(parts, "-d") // always detached: the TUI never attaches (gap G9)
		switch a.Build {
		case BuildAlways:
			parts = append(parts, "--build")
		case BuildNever:
			parts = append(parts, "--no-build")
		}
		if a.Pull == PullAlways {
			parts = append(parts, "--pull", "always")
		}
		if a.ForceRecreate {
			parts = append(parts, "--force-recreate")
		}
	case a.Verb == VerbRun:
		parts = append(parts, "-T") // no terminal: the output goes to the logs of the run
	case a.Verb == VerbDown && a.Volumes:
		parts = append(parts, "--volumes")
	}
	if a.Verb == VerbDown && a.RemoveOrphans {
		parts = append(parts, "--remove-orphans")
	}
	for _, f := range a.Flags {
		switch {
		case !f.Switch:
			parts = append(parts, "--"+f.Name, quote(f.Value))
		case f.Value != "false":
			parts = append(parts, "--"+f.Name)
		}
	}
	parts = append(parts, a.Services...)
	for _, w := range a.Args {
		parts = append(parts, quote(w))
	}
	return strings.Join(parts, " ")
}

// Prompt is a yes/no question Compose asks during an operation.
type Prompt struct {
	Message string
	Default bool
	// Reply takes the answer; the operation blocks until it comes (or is cancelled).
	Reply chan<- bool
}

// OpStatus is the state of one resource of an operation.
type OpStatus int

// The states of a resource, as the SDK reports them.
const (
	OpWorking OpStatus = iota
	OpDone
	OpWarning
	OpError
)

// OpEvent reports the progress of an Action.
type OpEvent struct {
	Resource string
	Text     string
	Failed   bool
	// Status, Percent and Parent come from the SDK: a layer being pulled has its image as Parent.
	Status  OpStatus
	Percent int
	Parent  string
	// Prompt is a question of Compose to the user (a volume to recreate, say): the operation waits for the answer.
	Prompt *Prompt
	// Done marks the final event; Err is set when the action failed.
	Done bool
	Err  error
}

// ResourceKind is what an operation's resource is.
type ResourceKind int

// The kinds of resource the SDK reports on.
const (
	ResourceOther ResourceKind = iota
	ResourceContainer
	ResourceImage
	ResourceNetwork
	ResourceVolume
)

// ClassifyResource splits the SDK's resource id ("Container shop-api-1",
// "Image busybox:1.37") into its kind and name (gap G24: it carries no service).
func ClassifyResource(id string) (ResourceKind, string) {
	kind, name, ok := strings.Cut(id, " ")
	if !ok {
		return ResourceOther, id
	}
	switch kind {
	case "Container":
		return ResourceContainer, name
	case "Image":
		return ResourceImage, name
	case "Network":
		return ResourceNetwork, name
	case "Volume":
		return ResourceVolume, name
	}
	return ResourceOther, id
}

// ContainerDetail is what an inspect adds to the listing of a container.
type ContainerDetail struct {
	StartedAt, FinishedAt time.Time
	RestartCount          int
	OOMKilled             bool
	// Error is the engine's reason a container could not start or died.
	Error string
}

// Duration is how long the container ran (zero while it runs or when it never started).
func (d ContainerDetail) Duration() time.Duration {
	if d.StartedAt.IsZero() || d.FinishedAt.IsZero() || d.FinishedAt.Before(d.StartedAt) {
		return 0
	}
	return d.FinishedAt.Sub(d.StartedAt)
}

// Change is what an `up` would do to a container.
type Change int

// The changes a preview reports.
const (
	Unchanged Change = iota
	Recreate
	Create
	Start
)

// PlanItem is what an `up` would do to one container.
type PlanItem struct {
	Service, Container string
	Change             Change
}

// quote shell-quotes a word only when it needs it, so that the CLI shown can be pasted.
func quote(s string) string {
	if s != "" && !strings.ContainsAny(s, " \t\"'\\$&;|<>*?()`~{}[]#!") {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
