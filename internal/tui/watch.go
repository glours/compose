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
	"errors"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/docker/compose/v5/internal/tui/client"
)

const watchInterval = 100 * time.Millisecond

// toggleWatch starts or stops watching. Watching runs in a context of its
// own: stopping it never touches the containers (gap G9).
func (m *Model) toggleWatch() tea.Cmd {
	if m.watching {
		m.stopWatch()
		return nil
	}
	if m.project.LabelOnly {
		m.pushActivity(activity{At: m.now, Verb: "watch", Status: client.OpError, Text: "needs a compose file (label-only mode)"})
		return nil
	}
	if m.blocked("watch") {
		return nil
	}
	if o := m.anyOp(); o != nil { // watch brings the project up first: not while another operation runs
		m.pushActivity(activity{At: m.now, Verb: "watch", Status: client.OpWarning, Text: "wait: " + o.verb + " is running"})
		return nil
	}
	m.watching = true
	m.watchGen++
	m.pushActivity(activity{At: m.now, Verb: "watch", Status: client.OpWorking, Text: "starting", Cmd: "docker compose watch"})
	gen, c, sup := m.watchGen, m.c, m.sup
	return func() tea.Msg {
		p := newPump[client.WatchEvent](pumpCap)
		ctx, cancel := context.WithCancel(sup.ctx)
		p.cancel = cancel
		sup.Go(func(context.Context) {
			defer cancel()
			p.finish(c.Watch(ctx, p.push))
		})
		return watchStartedMsg{gen: gen, p: p}
	}
}

func (m *Model) stopWatch() {
	m.watching = false
	m.watchGen++ // the pending messages of the stopped watch are stale
	if m.watchPump != nil {
		m.watchPump.stop()
		m.watchPump = nil
	}
	clear(m.watchNotes)
	m.pushActivity(activity{At: m.now, Verb: "watch", Status: client.OpDone, Text: "stopped"})
	m.rebuild()
}

func (m *Model) nextWatch(gen int, p *pump[client.WatchEvent]) tea.Cmd {
	batch := func(events []client.WatchEvent, _ int) tea.Msg { return watchMsg{gen: gen, p: p, events: events} }
	ended := func(err error) tea.Msg { return watchEndedMsg{gen: gen, err: err, at: time.Now()} }
	return p.next(m.sup.ctx, watchInterval, batch, ended)
}

func (m *Model) onWatch(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case watchStartedMsg:
		if msg.gen != m.watchGen || !m.watching {
			msg.p.stop()
			return nil
		}
		m.watchPump = msg.p
		return m.nextWatch(msg.gen, msg.p)
	case watchMsg:
		if msg.gen != m.watchGen {
			return nil
		}
		for _, e := range msg.events {
			m.applyWatch(e)
		}
		m.rebuild()
		return m.nextWatch(msg.gen, msg.p)
	case watchEndedMsg:
		if msg.gen != m.watchGen {
			return nil
		}
		m.now = msg.at
		m.watching, m.watchPump = false, nil
		clear(m.watchNotes)
		if err := msg.err; err != nil && !errors.Is(err, context.Canceled) {
			m.pushActivity(activity{At: m.now, Verb: "watch", Status: client.OpError, Text: "stopped: " + err.Error()})
		} else {
			m.pushActivity(activity{At: m.now, Verb: "watch", Status: client.OpDone, Text: "stopped"})
		}
		m.rebuild()
	}
	return nil
}

// applyWatch records a watcher event as an activity entry and as a note on
// the rows of the services it concerns.
func (m *Model) applyWatch(e client.WatchEvent) {
	st := client.OpDone
	note := ""
	switch e.Kind {
	case client.WatchStarting:
		st = client.OpWorking
	case client.WatchSync:
		st, note = client.OpWorking, "syncing"
	case client.WatchRebuild:
		st, note = client.OpWorking, "rebuilding"
	case client.WatchFailed:
		st = client.OpError
	case client.WatchOther:
		st = client.OpWorking
	case client.WatchEnabled, client.WatchBuilt, client.WatchRestarted, client.WatchDisabled:
	}
	for _, s := range e.Services {
		if note != "" {
			m.watchNotes[s] = note
		} else {
			delete(m.watchNotes, s)
		}
	}
	m.pushActivity(activity{At: m.now, Verb: "watch", Status: st, Text: strings.TrimSpace(e.Text)})
}
