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
	"slices"
	"time"

	cc "github.com/docker/compose/v5/internal/tui/composeclient"
)

type script struct {
	events []cc.OpEvent
	err    error
}

// ScriptOp scripts what the next Run of a verb reports (its events, then err as the final
// error) instead of the default events; the containers still change state like the real thing.
func (c *Client) ScriptOp(verb cc.Verb, events []cc.OpEvent, err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.scripts == nil {
		c.scripts = map[cc.Verb]script{}
	}
	c.scripts[verb] = script{events: events, err: err}
}

// PromptAnswers are the answers given to the questions of the operations, in order.
func (c *Client) PromptAnswers() []bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.answers)
}

// Run implements ComposeClient.
func (c *Client) Run(ctx context.Context, a cc.Action) <-chan cc.OpEvent {
	c.mu.Lock()
	c.actions = append(c.actions, a)
	sc, scripted := c.scripts[a.Verb]
	delete(c.scripts, a.Verb)
	c.mu.Unlock()
	out := make(chan cc.OpEvent, 64)
	go func() {
		defer close(out)
		if a.Verb == cc.VerbRun {
			c.runOnce(ctx, a, out)
			return
		}
		targets := c.targets(a)
		if !scripted {
			for _, t := range targets {
				out <- cc.OpEvent{Resource: "Container " + t.name, Text: workingText(a.Verb, t.exists)}
			}
		}
		select {
		case <-time.After(c.OpDelay):
		case <-ctx.Done():
			out <- cc.OpEvent{Done: true, Err: ctx.Err()}
			return
		}
		done := c.apply(a, targets)
		if scripted {
			done = sc.events
		}
		for _, e := range done {
			if e.Prompt != nil { // a question: the operation waits for the answer
				reply := make(chan bool, 1)
				p := *e.Prompt
				p.Reply = reply
				e.Prompt = &p
				out <- e
				select {
				case v := <-reply:
					c.mu.Lock()
					c.answers = append(c.answers, v)
					c.mu.Unlock()
				case <-ctx.Done():
					out <- cc.OpEvent{Done: true, Err: ctx.Err()}
					return
				}
				continue
			}
			out <- e
		}
		c.mu.Lock()
		err := c.opErr
		c.mu.Unlock()
		if scripted && sc.err != nil {
			err = sc.err
		}
		out <- cc.OpEvent{Done: true, Err: err}
	}()
	return out
}

type target struct {
	name, service string
	exists        bool
}

// targets are the containers an action concerns: those of the services named, or of every service.
func (c *Client) targets(a cc.Action) []target {
	c.mu.Lock()
	defer c.mu.Unlock()
	var out []target
	seen := map[string]bool{}
	for _, ct := range c.containers {
		if ct.OneOff || (len(a.Services) > 0 && !slices.Contains(a.Services, ct.Service)) {
			continue
		}
		out = append(out, target{name: ct.Name, service: ct.Service, exists: true})
		seen[ct.Service] = true
	}
	if a.Verb == cc.VerbUp {
		for _, s := range c.project.Services {
			if !seen[s.Name] && (len(a.Services) == 0 || slices.Contains(a.Services, s.Name)) {
				out = append(out, target{name: fmt.Sprintf("%s-%s-1", c.project.Name, s.Name), service: s.Name})
			}
		}
	}
	return out
}

func workingText(v cc.Verb, exists bool) string {
	switch {
	case v == cc.VerbStop:
		return "Stopping"
	case v == cc.VerbStart:
		return "Starting"
	case v == cc.VerbRestart:
		return "Restarting"
	case v == cc.VerbDown:
		return "Stopping"
	case exists:
		return "Running"
	}
	return "Creating"
}

// apply changes the containers like the real operation and returns its final events.
func (c *Client) apply(a cc.Action, targets []target) []cc.OpEvent {
	c.mu.Lock()
	defer c.mu.Unlock()
	var evs []cc.OpEvent
	for _, t := range targets {
		res := "Container " + t.name
		i := slices.IndexFunc(c.containers, func(ct cc.Container) bool { return ct.Name == t.name })
		switch a.Verb {
		case cc.VerbStop:
			if i >= 0 {
				c.containers[i].State, c.containers[i].Health, c.containers[i].ExitCode = cc.StateExited, cc.HealthNone, 0
			}
			evs = append(evs, cc.OpEvent{Resource: res, Text: "Stopped", Status: cc.OpDone})
		case cc.VerbDown:
			if i >= 0 {
				c.containers = slices.Delete(c.containers, i, i+1)
			}
			evs = append(evs, cc.OpEvent{Resource: res, Text: "Removed", Status: cc.OpDone})
		case cc.VerbUp:
			if i >= 0 && a.ForceRecreate {
				c.containers[i].State, c.containers[i].ExitCode = cc.StateRunning, 0
				evs = append(evs, cc.OpEvent{Resource: res, Text: "Recreated", Status: cc.OpDone})
				continue
			}
			if i < 0 {
				c.containers = append(c.containers, cc.Container{
					ID: "id-" + t.name, Name: t.name, Project: c.project.Name, Service: t.service, State: cc.StateRunning, Image: c.project.Name + "-" + t.service,
				})
				evs = append(evs, cc.OpEvent{Resource: res, Text: "Created", Status: cc.OpDone}, cc.OpEvent{Resource: res, Text: "Started", Status: cc.OpDone})
				continue
			}
			if c.containers[i].State != cc.StateRunning {
				c.containers[i].State = cc.StateRunning
				evs = append(evs, cc.OpEvent{Resource: res, Text: "Started", Status: cc.OpDone})
				continue
			}
			evs = append(evs, cc.OpEvent{Resource: res, Text: "Running", Status: cc.OpDone})
		default: // start, restart
			if i >= 0 {
				c.containers[i].State = cc.StateRunning
			}
			evs = append(evs, cc.OpEvent{Resource: res, Text: "Started", Status: cc.OpDone})
		}
	}
	return evs
}

// SetRunExit sets the exit code of the next runs of a job or service.
func (c *Client) SetRunExit(service string, code int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.runExit == nil {
		c.runExit = map[string]int{}
	}
	c.runExit[service] = code
}

// runOnce is `docker compose run <service>`: a one-off container that prints, ends and stays.
func (c *Client) runOnce(ctx context.Context, a cc.Action, out chan<- cc.OpEvent) {
	svc := ""
	if len(a.Services) > 0 {
		svc = a.Services[0]
	}
	c.mu.Lock()
	code := c.runExit[svc]
	c.runs++
	name := fmt.Sprintf("%s-%s-run-%04d", c.project.Name, svc, c.runs)
	c.mu.Unlock()
	out <- cc.OpEvent{Resource: "Container " + name, Text: "Creating", Status: cc.OpWorking}
	select {
	case <-time.After(c.OpDelay):
	case <-ctx.Done():
		out <- cc.OpEvent{Done: true, Err: ctx.Err()}
		return
	}
	out <- cc.OpEvent{Resource: "output", Text: "running " + svc}
	c.mu.Lock()
	c.containers = append(c.containers, cc.Container{
		ID: "id-" + name, Name: name, Project: c.project.Name, Service: svc, OneOff: true, State: cc.StateExited, ExitCode: code,
		Image: "busybox:1.37", Created: time.Now(),
	})
	opErr := c.opErr
	c.mu.Unlock()
	var err error
	if code != 0 {
		err = fmt.Errorf("%s exited with code %d", svc, code)
	}
	if opErr != nil {
		err = opErr
	}
	out <- cc.OpEvent{Done: true, Err: err}
}
