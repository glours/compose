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

package ui

import (
	"time"

	cc "github.com/docker/compose/v5/internal/tui/composeclient"
	"github.com/docker/compose/v5/internal/tui/stream"
)

// Messages. Every stream message carries the generation of its subscription:
// a message from a superseded subscription is dropped.

type (
	engineMsg struct {
		info cc.EngineInfo
		err  error
	}
	projectMsg struct {
		project cc.Project
		err     error
	}
	stacksMsg struct {
		stacks []cc.Stack
		err    error
	}
	openedMsg struct {
		project cc.Project
		err     error
	}
	containersMsg struct {
		seq        uint64
		project    string
		containers []cc.Container
		err        error
	}
	refreshDueMsg  struct{}
	retryMsg       struct{}
	eventsStartMsg struct {
		gen  int
		out  <-chan stream.Batch[cc.Event]
		errc <-chan error
	}
	eventsBatchMsg struct {
		gen   int
		batch stream.Batch[cc.Event]
		out   <-chan stream.Batch[cc.Event]
		errc  <-chan error
	}
	eventsEndedMsg struct {
		gen int
		err error
	}
	logsStartMsg struct {
		gen  int
		out  <-chan stream.Batch[cc.LogLine]
		errc <-chan error
	}
	logsBatchMsg struct {
		gen   int
		batch stream.Batch[cc.LogLine]
		out   <-chan stream.Batch[cc.LogLine]
		errc  <-chan error
	}
	logsEndedMsg struct {
		gen int
		err error
	}
	opStartMsg struct {
		id      int
		started time.Time
		ch      <-chan cc.OpEvent
	}
	opProgressMsg struct {
		id      int
		started time.Time
		ev      cc.OpEvent
		ch      <-chan cc.OpEvent
	}
	opDoneMsg struct {
		id      int
		err     error
		elapsed time.Duration
	}
)

// dirMsg is the answer to a ReadDir; gen drops the answers of directories we have left.
type dirMsg struct {
	gen       int
	path      string
	raw       []cc.RawEntry
	truncated bool
	err       error
}

// pathOpenedMsg is the answer to an OpenPath.
type pathOpenedMsg struct {
	seq     uint64
	target  cc.OpenTarget
	project cc.Project
	err     error
}
