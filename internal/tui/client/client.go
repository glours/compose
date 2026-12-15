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

// Package client defines the narrow view of Compose that the TUI needs. It
// has no dependency on Compose internals or on pkg/api, so every screen can be
// exercised with the fake in the fake sub-package, without a daemon.
package client

import (
	"context"
	"time"
)

// Client is everything the TUI asks of Compose.
//
// The streaming methods block until the context is done or the stream
// fails, and deliver items through a callback that must not block.
type Client interface {
	// Project is a static snapshot of the project, resolved by the adapter.
	Project() Project
	// Ping reports whether the engine is reachable.
	Ping(ctx context.Context) error
	// Ps lists the project's containers, including stopped and one-off ones.
	Ps(ctx context.Context) ([]Container, error)
	// Events streams container events of the project from since (zero: now).
	Events(ctx context.Context, since time.Time, sink func(Event)) error
	// Logs streams log lines of the project's services.
	Logs(ctx context.Context, q LogQuery, sink func(LogLine)) error
	// Restart restarts services (nil: all) and blocks until it is done.
	Restart(ctx context.Context, services []string, sink func(OpEvent)) error
	// Inspect returns the engine's view of one container (gap G2).
	Inspect(ctx context.Context, containerID string) (Detail, error)
	// Watch brings the project up (detached) and then watches it: it blocks
	// until ctx is done or watching fails (gaps G3, G9).
	Watch(ctx context.Context, sink func(WatchEvent)) error
	// Up creates and starts the project, detached, with the defaults of
	// `docker compose up -d`; services narrows it (nil: all).
	Up(ctx context.Context, services []string, sink func(OpEvent)) error
	// Stop stops services (nil: all) without removing their containers.
	Stop(ctx context.Context, services []string, sink func(OpEvent)) error
	// Start starts the existing, stopped containers of services (nil: all).
	// It cannot create a container: use Up for a service that has none.
	Start(ctx context.Context, services []string, sink func(OpEvent)) error
	// Down stops and removes the project.
	Down(ctx context.Context, req DownRequest, sink func(OpEvent)) error
}

// DownRequest are the options of Down. Volumes and Images destroy data.
type DownRequest struct {
	Volumes       bool
	RemoveOrphans bool
	Images        string // "", "local" or "all"
}

// Project is the static description of the project shown by the TUI.
type Project struct {
	Name        string
	Services    []ServiceSpec
	ConfigFiles []string
	WorkingDir  string
	// Volumes are the named volumes of the model.
	Volumes []string
	// LabelOnly is true when no compose model could be loaded and the project
	// is known by its name (and the containers' labels) only.
	LabelOnly bool
	// Context and Host describe the engine endpoint, for the error screens.
	Context string
	Host    string
}

// ServiceSpec is what the model says about a service.
type ServiceSpec struct {
	Name        string
	Replicas    int
	Healthcheck bool
	DependsOn   []string
	// Job marks a run-to-completion service: another service waits for it to
	// complete, or its restart policy is "no" or "on-failure" (gap G24).
	Job bool
	// Restart is the restart policy of the service ("" when unset).
	Restart string
	// Profiles are the profiles of the service; Inactive is true when none of
	// them is enabled, so `up` does not start it.
	Profiles []string
	Inactive bool
	// Image is the image reference of the service and Build tells that it has
	// a build section: progress events are keyed by the image (gap G23).
	Image string
	Build bool
}

// ProbeResult is one run of a healthcheck.
type ProbeResult struct {
	Start    time.Time
	ExitCode int
	Output   string
}

// Detail is what the engine says about one container beyond Ps: the health
// probe log, the OOM flag and the restart count.
type Detail struct {
	ID            string
	Health        string
	FailingStreak int
	Test          []string
	Interval      time.Duration
	Timeout       time.Duration
	StartPeriod   time.Duration
	Retries       int
	Probes        []ProbeResult // oldest first
	RestartCount  int
	OOMKilled     bool
	ExitCode      int
	Error         string
	StartedAt     time.Time
}

// Port is a published port.
type Port struct {
	Host      int
	Container int
	Protocol  string
}

// Container is a project container as reported by the engine.
type Container struct {
	ID       string
	Name     string
	Service  string
	Number   int
	OneOff   bool
	State    string // engine state: running, exited, restarting, paused, created...
	Health   string // healthy, unhealthy, starting or empty
	ExitCode int
	Ports    []Port
	Created  time.Time
}

// Event is a container event.
type Event struct {
	Time          time.Time
	Service       string
	ContainerID   string
	ContainerName string
	Action        string // raw engine action: start, die, health_status: unhealthy...
	Attrs         map[string]string
}

// LogQuery selects the log lines to stream.
type LogQuery struct {
	Services []string // nil: all
	Tail     string   // "all" or a number; empty: engine default
	Since    time.Time
	Follow   bool
}

// LogKind distinguishes payload lines from status markers.
type LogKind int

const (
	// LogOut is a line written by a container.
	LogOut LogKind = iota
	// LogStatus is a marker such as "exited" or "recreated".
	LogStatus
)

// LogLine is one line of container output. stdout and stderr are merged
// upstream (gap G6).
type LogLine struct {
	Service   string
	Container string
	Text      string
	Kind      LogKind
}

// OpStatus is the state of one resource within an operation.
type OpStatus int

// Operation statuses.
const (
	OpWorking OpStatus = iota
	OpDone
	OpWarning
	OpError
)

// OpEvent reports progress of a running operation.
type OpEvent struct {
	Resource string
	Text     string
	// Detail is the long form of an error ("Error" in Text, the engine's
	// message here); Parent is the resource a layer belongs to and Percent its
	// progress, for image pulls.
	Detail  string
	Parent  string
	Percent int
	Status  OpStatus
	// Final is set on the last event, after the operation completed. Err is
	// the operation's error when it failed.
	Final bool
	Err   error
}

// WatchKind classifies what the watcher reports (gap G3: the SDK only
// gives free text, which the sdk package parses).
type WatchKind int

// Watch event kinds.
const (
	WatchOther WatchKind = iota
	WatchStarting
	WatchEnabled
	WatchSync
	WatchRebuild
	WatchBuilt
	WatchRestarted
	WatchFailed
	WatchDisabled
)

// WatchEvent is one thing the watcher did.
type WatchEvent struct {
	Kind     WatchKind
	Services []string
	Text     string
}
