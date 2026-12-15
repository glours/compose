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

// Package fake is a scriptable in-memory client.Client for tests and demos.
package fake

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/docker/compose/v5/internal/tui/client"
)

// Fake implements client.Client. All methods are safe for concurrent use.
type Fake struct {
	mu         sync.Mutex
	project    client.Project
	containers []client.Container
	pingErr    error
	events     chan client.Event
	logs       chan client.LogLine
	calls      []string
	restart    []client.OpEvent
	restartErr error
	restartDly time.Duration
	ops        map[string]opScript
	details    map[string]client.Detail
	watch      chan client.WatchEvent
}

type opScript struct {
	events []client.OpEvent
	delay  time.Duration
	err    error
}

var _ client.Client = (*Fake)(nil)

// New returns a Fake serving project and containers.
func New(p client.Project, cs []client.Container) *Fake {
	return &Fake{
		project:    p,
		containers: slices.Clone(cs),
		events:     make(chan client.Event, 1024),
		logs:       make(chan client.LogLine, 4096),
		watch:      make(chan client.WatchEvent, 256),
	}
}

// Project implements client.Client.
func (f *Fake) Project() client.Project { return f.project }

// Ping implements client.Client.
func (f *Fake) Ping(context.Context) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, "ping")
	return f.pingErr
}

// SetPingErr makes Ping fail with err (nil: succeed).
func (f *Fake) SetPingErr(err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.pingErr = err
}

// Ps implements client.Client.
func (f *Fake) Ps(context.Context) ([]client.Container, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, "ps")
	return slices.Clone(f.containers), nil
}

// SetPs replaces the containers served by Ps.
func (f *Fake) SetPs(cs []client.Container) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.containers = slices.Clone(cs)
}

// Emit queues an event for the Events stream. It drops the event when the
// buffer is full, so a test can never block on it.
func (f *Fake) Emit(e client.Event) {
	select {
	case f.events <- e:
	default:
	}
}

// Log queues a line for the Logs stream (dropped when the buffer is full).
func (f *Fake) Log(l client.LogLine) {
	select {
	case f.logs <- l:
	default:
	}
}

// Events implements client.Client.
func (f *Fake) Events(ctx context.Context, _ time.Time, sink func(client.Event)) error {
	f.record("events")
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case e := <-f.events:
			sink(e)
		}
	}
}

// Logs implements client.Client.
func (f *Fake) Logs(ctx context.Context, q client.LogQuery, sink func(client.LogLine)) error {
	f.record("logs")
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case l := <-f.logs:
			if len(q.Services) == 0 || slices.Contains(q.Services, l.Service) {
				sink(l)
			}
		}
	}
}

// RestartScript sets the events a Restart replays, spaced by delay, and the
// error it ends with.
func (f *Fake) RestartScript(events []client.OpEvent, delay time.Duration, err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.restart, f.restartDly, f.restartErr = events, delay, err
}

// Restart implements client.Client.
func (f *Fake) Restart(ctx context.Context, services []string, sink func(client.OpEvent)) error {
	f.mu.Lock()
	f.calls = append(f.calls, fmt.Sprintf("restart %v", services))
	script, delay, err := slices.Clone(f.restart), f.restartDly, f.restartErr
	f.mu.Unlock()
	return replay(ctx, script, delay, err, sink)
}

// OpScript sets what the operation named op ("up", "down") replays.
func (f *Fake) OpScript(op string, events []client.OpEvent, delay time.Duration, err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.ops == nil {
		f.ops = map[string]opScript{}
	}
	f.ops[op] = opScript{events: events, delay: delay, err: err}
}

func (f *Fake) runOp(ctx context.Context, name, call string, sink func(client.OpEvent)) error {
	f.mu.Lock()
	f.calls = append(f.calls, call)
	s := f.ops[name]
	f.mu.Unlock()
	return replay(ctx, s.events, s.delay, s.err, sink)
}

// Up implements client.Client.
func (f *Fake) Up(ctx context.Context, services []string, sink func(client.OpEvent)) error {
	return f.runOp(ctx, "up", callOf("up", services), sink)
}

// Stop implements client.Client.
func (f *Fake) Stop(ctx context.Context, services []string, sink func(client.OpEvent)) error {
	return f.runOp(ctx, "stop", callOf("stop", services), sink)
}

// Start implements client.Client.
func (f *Fake) Start(ctx context.Context, services []string, sink func(client.OpEvent)) error {
	return f.runOp(ctx, "start", callOf("start", services), sink)
}

// callOf records "up" for the whole project and "up [a b]" for services.
func callOf(verb string, services []string) string {
	if len(services) == 0 {
		return verb
	}
	return fmt.Sprintf("%s %v", verb, services)
}

// Down implements client.Client.
func (f *Fake) Down(ctx context.Context, req client.DownRequest, sink func(client.OpEvent)) error {
	return f.runOp(ctx, "down", fmt.Sprintf("down %+v", req), sink)
}

func replay(ctx context.Context, script []client.OpEvent, delay time.Duration, err error, sink func(client.OpEvent)) error {
	for _, e := range script {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(delay):
		}
		sink(e)
	}
	return err
}

// Calls returns the calls received so far, in order.
func (f *Fake) Calls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.calls)
}

func (f *Fake) record(call string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, call)
}

// SetDetail sets what Inspect returns for a container.
func (f *Fake) SetDetail(d client.Detail) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.details == nil {
		f.details = map[string]client.Detail{}
	}
	f.details[d.ID] = d
}

// Inspect implements client.Client.
func (f *Fake) Inspect(_ context.Context, id string) (client.Detail, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, "inspect "+id)
	if d, ok := f.details[id]; ok {
		return d, nil
	}
	return client.Detail{ID: id}, nil
}

// EmitWatch queues an event for the Watch stream.
func (f *Fake) EmitWatch(e client.WatchEvent) {
	select {
	case f.watch <- e:
	default:
	}
}

// Watch implements client.Client.
func (f *Fake) Watch(ctx context.Context, sink func(client.WatchEvent)) error {
	f.record("watch")
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case e := <-f.watch:
			sink(e)
		}
	}
}
