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

package tui

import (
	"time"

	"github.com/docker/compose/v5/internal/tui/client"
)

type streamKind int

const (
	kindEvents streamKind = iota
	kindLogs
)

func (k streamKind) String() string {
	if k == kindEvents {
		return "events"
	}
	return "logs"
}

// Messages produced by commands. Update never performs I/O: everything below
// is the result of a tea.Cmd.

type pingMsg struct {
	sess int
	err  error
	at   time.Time
}

type psMsg struct {
	sess int
	cs   []client.Container
	err  error
	at   time.Time
}

// psRequestMsg fires a debounced reconciliation after state-changing events.
type psRequestMsg struct{ sess int }

type eventsStartedMsg struct {
	gen int
	p   *pump[client.Event]
}

type logsStartedMsg struct {
	gen int
	p   *pump[client.LogLine]
}

type eventsMsg struct {
	gen     int
	p       *pump[client.Event]
	batch   []client.Event
	dropped int
}

type logsMsg struct {
	gen     int
	p       *pump[client.LogLine]
	batch   []client.LogLine
	dropped int
}

type streamEndedMsg struct {
	kind streamKind
	gen  int
	err  error
	at   time.Time
}

type retryMsg struct {
	kind streamKind
	gen  int
}

type retryPingMsg struct{ sess int }

type opStartedMsg struct {
	id int
	p  *pump[client.OpEvent]
	at time.Time
}

type opProgressMsg struct {
	id     int
	p      *pump[client.OpEvent]
	events []client.OpEvent
}

type opDoneMsg struct {
	id  int
	err error
	at  time.Time
}

type tickMsg time.Time

type inspectMsg struct {
	sess   int
	id     string
	detail client.Detail
	err    error
	at     time.Time
}

type watchStartedMsg struct {
	gen int
	p   *pump[client.WatchEvent]
}

type watchMsg struct {
	gen    int
	p      *pump[client.WatchEvent]
	events []client.WatchEvent
}

type watchEndedMsg struct {
	gen int
	err error
	at  time.Time
}
