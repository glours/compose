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

package client

import (
	"fmt"
	"strconv"
	"strings"
)

// State is the display state of a service or container, matching the status
// vocabulary of the design system.
type State int

// States, from the least to the most worrying (see severity).
const (
	NotCreated State = iota
	Created
	Stopped
	Completed
	Paused
	Running
	Healthy
	Starting
	Restarting
	Unhealthy
	Failed
)

func (s State) String() string {
	switch s {
	case Healthy:
		return "healthy"
	case Running:
		return "running"
	case Starting:
		return "starting"
	case Restarting:
		return "restarting"
	case Unhealthy:
		return "unhealthy"
	case Failed:
		return "failed"
	case Stopped:
		return "stopped"
	case Created:
		return "created"
	case Completed:
		return "done"
	case Paused:
		return "paused"
	default:
		return "not created"
	}
}

// Problem reports whether the state calls for the user's attention.
func (s State) Problem() bool { return s == Unhealthy || s == Failed || s == Restarting }

// severity ranks states for aggregation: the worst replica wins, and a
// stopped replica outranks running ones so that a partial outage is visible.
func (s State) severity() int {
	switch s {
	case Failed, Unhealthy:
		return 8
	case Restarting:
		return 7
	case Starting:
		return 6
	case Stopped:
		return 5
	case Created:
		return 5
	case Paused:
		return 4
	case Running:
		return 2
	case Healthy:
		return 1
	case Completed:
		return 1
	default:
		return 0
	}
}

// ContainerState maps one container of an ordinary service to its display
// state.
func ContainerState(c Container) State { return containerState(c, false) }

// containerState maps one container: job is true for a run-to-completion
// service, whose clean exit is the goal rather than a stop.
func containerState(c Container, job bool) State {
	switch c.State {
	case "running":
		switch c.Health {
		case "healthy":
			return Healthy
		case "unhealthy":
			return Unhealthy
		case "starting":
			return Starting
		default:
			return Running
		}
	case "restarting":
		return Restarting
	case "paused":
		return Paused
	case "created":
		return Created
	case "dead":
		return Failed
	case "exited":
		return exitedState(c.ExitCode, job)
	default:
		return Stopped
	}
}

// exitedState reads an exit code. 0 is a clean exit, 130 and 143 are the
// default signals of a stop (SIGINT, SIGTERM). 137 (SIGKILL) is also what
// `stop` yields after its timeout, but it is what the OOM killer sends too:
// the model decides (see the stopped-by-us set of the TUI model, gap G26).
func exitedState(code int, job bool) State {
	switch code {
	case 0:
		if job {
			return Completed
		}
		return Stopped
	case 130, 143:
		return Stopped
	default:
		return Failed
	}
}

// ServiceState aggregates the containers of a service (one-off containers
// are ignored). cs may contain containers of other services.
func ServiceState(spec ServiceSpec, cs []Container) State {
	state := NotCreated
	seen := false
	for _, c := range cs {
		if c.Service != spec.Name || c.OneOff {
			continue
		}
		s := containerState(c, spec.Job)
		if !seen || s.severity() > state.severity() {
			state = s
		}
		seen = true
	}
	return state
}

// Replicas counts the running and the existing replicas of a service.
func Replicas(spec ServiceSpec, cs []Container) (running, total int) {
	for _, c := range cs {
		if c.Service != spec.Name || c.OneOff {
			continue
		}
		total++
		if c.State == "running" {
			running++
		}
	}
	return running, total
}

// FormatPorts renders published ports compactly: "8080→80, 443" (with arrow "→").
func FormatPorts(ports []Port, arrow string) string {
	var parts []string
	seen := map[string]bool{}
	for _, p := range ports {
		if p.Host == 0 {
			continue
		}
		s := strconv.Itoa(p.Host)
		if p.Container != 0 && p.Container != p.Host {
			s = fmt.Sprintf("%d%s%d", p.Host, arrow, p.Container)
		}
		if !seen[s] {
			seen[s] = true
			parts = append(parts, s)
		}
	}
	return strings.Join(parts, ", ")
}
