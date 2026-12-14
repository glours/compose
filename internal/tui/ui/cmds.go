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
	"strconv"
	"time"

	tea "charm.land/bubbletea/v2"

	cc "github.com/docker/compose/v5/internal/tui/composeclient"
	"github.com/docker/compose/v5/internal/tui/stream"
)

// The functions of this file build the tea.Cmds, the only place where the model
// reaches the outside world.

func pingCmd(c cc.ComposeClient, s *subs) tea.Cmd {
	return func() tea.Msg {
		info, err := c.Ping(s.root)
		return engineMsg{info: info, err: err}
	}
}

func projectCmd(c cc.ComposeClient, s *subs) tea.Cmd {
	return func() tea.Msg {
		p, err := c.CurrentProject(s.root)
		return projectMsg{project: p, err: err}
	}
}

func stacksCmd(c cc.ComposeClient, s *subs) tea.Cmd {
	return func() tea.Msg {
		st, err := c.Projects(s.root)
		return stacksMsg{stacks: st, err: err}
	}
}

func openCmd(c cc.ComposeClient, s *subs, st cc.Stack) tea.Cmd {
	return func() tea.Msg {
		p, err := c.OpenProject(s.root, st)
		return openedMsg{project: p, err: err}
	}
}

func containersCmd(c cc.ComposeClient, s *subs, project string) tea.Cmd {
	return func() tea.Msg {
		seq := s.next()
		cs, err := c.Containers(s.root, project)
		return containersMsg{seq: seq, project: project, containers: cs, err: err}
	}
}

func startEventsCmd(c cc.ComposeClient, s *subs, gen int, project string, since time.Time, interval time.Duration) tea.Cmd {
	return func() tea.Msg {
		ctx := s.start("events", gen)
		ch, errc := c.Events(ctx, project, since)
		return eventsStartMsg{gen: gen, out: stream.Batcher(ctx, ch, interval, 1000), errc: errc}
	}
}

func waitEventsCmd(gen int, out <-chan stream.Batch[cc.Event], errc <-chan error) tea.Cmd {
	return func() tea.Msg {
		b, ok := <-out
		if !ok {
			return eventsEndedMsg{gen: gen, err: drain(errc)}
		}
		return eventsBatchMsg{gen: gen, batch: b, out: out, errc: errc}
	}
}

func startLogsCmd(c cc.ComposeClient, s *subs, gen int, project string, req cc.LogRequest, interval time.Duration, maxBatch int) tea.Cmd {
	return func() tea.Msg {
		ctx := s.start("logs", gen)
		ch, errc := c.Logs(ctx, project, req)
		return logsStartMsg{gen: gen, out: stream.Batcher(ctx, ch, interval, maxBatch), errc: errc}
	}
}

func waitLogsCmd(gen int, out <-chan stream.Batch[cc.LogLine], errc <-chan error) tea.Cmd {
	return func() tea.Msg {
		b, ok := <-out
		if !ok {
			return logsEndedMsg{gen: gen, err: drain(errc)}
		}
		return logsBatchMsg{gen: gen, batch: b, out: out, errc: errc}
	}
}

func stopCmd(s *subs, key string, gen int) tea.Cmd {
	return func() tea.Msg {
		s.stop(key, gen)
		return nil
	}
}

func stopAllCmd(s *subs) tea.Cmd {
	return func() tea.Msg {
		s.stopAll()
		return nil
	}
}

func runCmd(c cc.ComposeClient, s *subs, id int, a cc.Action, now func() time.Time) tea.Cmd {
	return func() tea.Msg {
		ctx := s.start(opKey(id), 0)
		return opStartMsg{id: id, started: now(), ch: c.Run(ctx, a)}
	}
}

func waitOpCmd(id int, started time.Time, ch <-chan cc.OpEvent, now func() time.Time) tea.Cmd {
	return func() tea.Msg {
		ev, ok := <-ch
		if !ok {
			return opDoneMsg{id: id, elapsed: now().Sub(started)}
		}
		if ev.Done {
			return opDoneMsg{id: id, err: ev.Err, elapsed: now().Sub(started)}
		}
		return opProgressMsg{id: id, started: started, ev: ev, ch: ch}
	}
}

func opKey(id int) string { return "op-" + strconv.Itoa(id) }

func tickCmd(d time.Duration, msg tea.Msg) tea.Cmd {
	return tea.Tick(d, func(time.Time) tea.Msg { return msg })
}

func drain(errc <-chan error) error {
	select {
	case err := <-errc:
		return err
	default:
		return nil
	}
}

func readDirCmd(c cc.ComposeClient, s *subs, gen int, path string) tea.Cmd {
	return func() tea.Msg {
		raw, truncated, err := c.ReadDir(s.root, path)
		return dirMsg{gen: gen, path: path, raw: raw, truncated: truncated, err: err}
	}
}

func openPathCmd(c cc.ComposeClient, s *subs, seq uint64, t cc.OpenTarget) tea.Cmd {
	return func() tea.Msg {
		p, err := c.OpenPath(s.root, t)
		return pathOpenedMsg{seq: seq, target: t, project: p, err: err}
	}
}

func inspectCmd(c cc.ComposeClient, s *subs, id, key string) tea.Cmd {
	return func() tea.Msg {
		d, err := c.Inspect(s.root, id)
		return inspectMsg{id: id, key: key, detail: d, err: err}
	}
}
