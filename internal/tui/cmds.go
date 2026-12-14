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
	"context"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/docker/compose/v5/internal/tui/client"
)

// Every side effect of the TUI is a tea.Cmd built here. Goroutines are only
// started through the supervisor, from inside a Cmd.

func (m *Model) pingCmd() tea.Cmd {
	if m.c == nil {
		return nil
	}
	c, parent, sess := m.c, m.sup.ctx, m.sess
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(parent, pingTimeout)
		defer cancel()
		err := c.Ping(ctx)
		return pingMsg{sess: sess, err: err, at: time.Now()}
	}
}

func (m *Model) psCmd() tea.Cmd {
	if m.c == nil {
		return nil
	}
	c, ctx, sess := m.c, m.sup.ctx, m.sess
	return func() tea.Msg {
		cs, err := c.Ps(ctx)
		return psMsg{sess: sess, cs: cs, err: err, at: time.Now()}
	}
}

// pingTimeout bounds a probe: a hanging endpoint is an unreachable engine.
const pingTimeout = 3 * time.Second

func tickCmd() tea.Cmd {
	return tea.Tick(time.Second, func(t time.Time) tea.Msg { return tickMsg(t) })
}

func (m *Model) startEvents(gen int, since time.Time) tea.Cmd {
	c, sup := m.c, m.sup
	return func() tea.Msg {
		p := newPump[client.Event](pumpCap)
		ctx, cancel := context.WithCancel(sup.ctx)
		p.cancel = cancel
		sup.Go(func(context.Context) {
			defer cancel()
			p.finish(c.Events(ctx, since, p.push))
		})
		return eventsStartedMsg{gen: gen, p: p}
	}
}

func (m *Model) startLogs(gen int, tail string, since time.Time) tea.Cmd {
	c, sup := m.c, m.sup
	return func() tea.Msg {
		p := newPump[client.LogLine](pumpCap)
		ctx, cancel := context.WithCancel(sup.ctx)
		p.cancel = cancel
		sup.Go(func(context.Context) {
			defer cancel()
			p.finish(c.Logs(ctx, client.LogQuery{Tail: tail, Since: since, Follow: true}, p.push))
		})
		return logsStartedMsg{gen: gen, p: p}
	}
}

// startOp runs a long operation in a goroutine of its own and returns its
// progress pump.
func (m *Model) startOp(id int, run func(ctx context.Context, sink func(client.OpEvent)) error) tea.Cmd {
	sup := m.sup
	return func() tea.Msg {
		p := newPump[client.OpEvent](256)
		ctx, cancel := context.WithCancel(sup.ctx)
		p.cancel = cancel
		sup.Go(func(context.Context) {
			defer cancel()
			p.finish(run(ctx, p.push))
		})
		return opStartedMsg{id: id, p: p, at: time.Now()}
	}
}

func (m *Model) nextEvents(gen int, p *pump[client.Event]) tea.Cmd {
	return nextStream(m.sup, p, eventsInterval, kindEvents, gen, func(b []client.Event, d int) tea.Msg {
		return eventsMsg{gen: gen, p: p, batch: b, dropped: d}
	})
}

func (m *Model) nextLogs(gen int, p *pump[client.LogLine]) tea.Cmd {
	return nextStream(m.sup, p, logsInterval, kindLogs, gen, func(b []client.LogLine, d int) tea.Msg {
		return logsMsg{gen: gen, p: p, batch: b, dropped: d}
	})
}

func nextStream[T any](sup *supervisor, p *pump[T], interval time.Duration, kind streamKind, gen int, batch func([]T, int) tea.Msg) tea.Cmd {
	return p.next(sup.ctx, interval, batch,
		func(err error) tea.Msg { return streamEndedMsg{kind: kind, gen: gen, err: err, at: time.Now()} })
}

func (m *Model) nextOp(id int, p *pump[client.OpEvent]) tea.Cmd {
	return p.next(m.sup.ctx, opsInterval,
		func(b []client.OpEvent, _ int) tea.Msg { return opProgressMsg{id: id, p: p, events: b} },
		func(err error) tea.Msg { return opDoneMsg{id: id, err: err, at: time.Now()} })
}

func retryAfter(d time.Duration, msg tea.Msg) tea.Cmd {
	return tea.Tick(d, func(time.Time) tea.Msg { return msg })
}
