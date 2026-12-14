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
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	cc "github.com/docker/compose/v5/internal/tui/composeclient"
	"github.com/docker/compose/v5/internal/tui/logbuf"
)

// handleData applies the results of Cmds and the stream messages.
func (m Model) handleData(msg tea.Msg) (Model, tea.Cmd) {
	switch msg := msg.(type) {
	case engineMsg:
		return m.onEngine(msg)
	case projectMsg:
		return m.onProject(msg)
	case stacksMsg:
		return m.onStacks(msg)
	case openedMsg:
		return m.onOpened(msg)
	case containersMsg:
		return m.onContainers(msg)
	case dirMsg:
		return m.onDir(msg)
	case pickerMsg:
		return m.onPicker(msg)
	case stampTickMsg:
		return m.onStampTick()
	case stampMsg:
		return m.onStamp(msg)
	case reloadedMsg:
		return m.onReloaded(msg)
	case previewMsg:
		return m.onPreview(msg), nil
	case inspectMsg:
		return m.onInspect(msg), nil
	case pathOpenedMsg:
		return m.onPathOpened(msg)
	case refreshDueMsg:
		m.psPending = false
		return m, containersCmd(m.client, m.subs, m.project.Name)
	case retryMsg:
		m.retrying = false
		if !m.stale {
			return m, nil
		}
		return m, pingCmd(m.client, m.subs)
	case eventsStartMsg:
		if msg.gen != m.eventsGen {
			return m, nil
		}
		return m, waitEventsCmd(msg.gen, msg.out, msg.errc)
	case eventsBatchMsg:
		return m.onEvents(msg)
	case eventsEndedMsg:
		return m.onEventsEnded(msg)
	case logsStartMsg:
		if msg.gen != m.logsGen {
			return m, nil
		}
		return m, waitLogsCmd(msg.gen, msg.out, msg.errc)
	case logsBatchMsg:
		return m.onLogs(msg)
	case logsEndedMsg:
		if msg.gen == m.logsGen {
			m.logs.ended = true
			if msg.err != nil {
				m = m.setFlash(flashError, "logs stopped: "+msg.err.Error(), "")
			}
		}
		return m, nil
	case opStartMsg:
		return m, waitOpCmd(msg.id, msg.started, msg.ch, m.opts.Clock)
	case opProgressMsg:
		return m.onOpProgress(msg)
	case armMsg:
		return m, nil // the screen is drawn again: the dialog may be armed now
	case opDoneMsg:
		return m.onOpDone(msg)
	}
	return m, nil
}

func (m Model) onEngine(msg engineMsg) (Model, tea.Cmd) {
	if msg.err != nil {
		m.engine.checked = true
		return m.markStale(msg.err)
	}
	m.engine = engineState{checked: true, info: msg.info}
	if !m.stale {
		return m, nil
	}
	// back: re-subscribe from the last event we saw, and reconcile.
	m.stale, m.retrying = false, false
	m = m.setFlash(flashOK, "engine reachable again", "")
	if !m.hasProject {
		return m, tea.Batch(projectCmd(m.client, m.subs), stacksCmd(m.client, m.subs))
	}
	m.eventsGen++
	return m, tea.Batch(
		stacksCmd(m.client, m.subs),
		startEventsCmd(m.client, m.subs, m.eventsGen, m.project.Name, m.lastEventAt, m.opts.EventInterval),
		containersCmd(m.client, m.subs, m.project.Name),
	)
}

// markStale records that the engine cannot be reached and schedules a retry.
func (m Model) markStale(err error) (Model, tea.Cmd) {
	m.stale = true
	m.staleCause = firstLine(err.Error())
	m = m.setFlash(flashError, "engine unreachable — retrying: "+m.staleCause, "")
	if m.retrying {
		return m, nil
	}
	m.retrying = true
	return m, m.retryLater()
}

func (m Model) retryLater() tea.Cmd {
	return tickCmd(m.opts.RetryDelay, retryMsg{})
}

func (m Model) onProject(msg projectMsg) (Model, tea.Cmd) {
	m.cwdResolved = true
	switch {
	case errors.Is(msg.err, cc.ErrNoProject):
		m.cwd = nil
	case msg.err != nil:
		m.cwd = nil
		return m.setFlash(flashError, "cannot load project: "+firstLine(msg.err.Error()), ""), nil
	default:
		p := msg.project
		m.cwd = &p
		return m, stampCmd(m.client, m.subs, p) // the baseline of its files, at load time
	}
	return m, nil
}

func (m Model) openProject(p cc.Project) (Model, tea.Cmd) {
	m.project, m.hasProject = p, true
	m.containers, m.loaded = nil, false
	m.activity = nil
	m.marks = nil
	m.svcCur = cursor{}
	m.eventsGen++
	if m.view() != viewServices {
		m.stack = append(slices.Clone(m.stack), viewServices)
	}
	if p.FileMissing {
		m = m.setFlash(flashWarn, "compose file not found — label-only mode", "")
	}
	return m, tea.Batch(
		containersCmd(m.client, m.subs, p.Name),
		startEventsCmd(m.client, m.subs, m.eventsGen, p.Name, time.Time{}, m.opts.EventInterval),
		stampCmd(m.client, m.subs, p), // the baseline of the files, taken when they were loaded
	)
}

func (m Model) onStacks(msg stacksMsg) (Model, tea.Cmd) {
	if msg.err != nil {
		return m.markStale(msg.err)
	}
	m.stacks, m.stacksLoaded = msg.stacks, true
	return m, nil
}

func (m Model) onOpened(msg openedMsg) (Model, tea.Cmd) {
	if msg.err != nil {
		return m.setFlash(flashError, "cannot open project: "+firstLine(msg.err.Error()), ""), nil
	}
	stamps := make(map[string]string, len(m.stamps))
	for k, v := range m.stamps {
		if k != msg.project.Name {
			stamps[k] = v // freshly loaded: what is on disk now is the baseline
		}
	}
	m.stamps = stamps
	return m.openProject(msg.project)
}

func (m Model) onContainers(msg containersMsg) (Model, tea.Cmd) {
	if msg.project != m.project.Name || msg.seq < m.containersSeq {
		return m, nil // another project, or an answer overtaken by a newer one
	}
	if msg.err != nil {
		return m.markStale(msg.err)
	}
	first := !m.loaded
	m.containersSeq = msg.seq
	m.containers, m.loaded = msg.containers, true
	m = m.pruneMarks()
	m, inspect := m.inspectCmds()
	if first && m.view() == viewServices { // what is on screen against what the files say now
		var preview tea.Cmd
		m, preview = m.startPreview()
		return m, tea.Batch(inspect, preview)
	}
	return m, inspect
}

func (m Model) onEvents(msg eventsBatchMsg) (Model, tea.Cmd) {
	if msg.gen != m.eventsGen {
		return m, nil
	}
	cmds := []tea.Cmd{waitEventsCmd(msg.gen, msg.out, msg.errc)}
	if len(msg.batch.Items) > 0 {
		m.containers = applyEvents(m.containers, msg.batch.Items)
		for _, e := range msg.batch.Items {
			if a, ok := m.eventActivity(e); ok {
				m = m.withActivity(a)
			}
		}
		m.lastEventAt = msg.batch.Items[len(msg.batch.Items)-1].Time
		if !m.psPending {
			m.psPending = true
			cmds = append(cmds, tickCmd(m.opts.RefreshDebounce, refreshDueMsg{}))
		}
	}
	return m, tea.Batch(cmds...)
}

func (m Model) onEventsEnded(msg eventsEndedMsg) (Model, tea.Cmd) {
	if msg.gen != m.eventsGen {
		return m, nil
	}
	err := msg.err
	if err == nil {
		err = errors.New("event stream closed")
	}
	return m.markStale(err)
}

func (m Model) onLogs(msg logsBatchMsg) (Model, tea.Cmd) {
	if msg.gen != m.logsGen || m.logs.ring == nil {
		return m, nil
	}
	if msg.batch.Dropped > 0 {
		m.logs.ring.Push(logEntry{Marker: true, Text: fmt.Sprintf("… %d lines dropped (display could not keep up)", msg.batch.Dropped)})
	}
	for _, l := range msg.batch.Items {
		m.logs.ring.Push(logEntry{Service: l.Service, Container: l.Container, Text: sanitize(l.Text)})
	}
	if m.logs.fromEnd > 0 {
		m.logs.fromEnd += len(msg.batch.Items) // keep the viewport still while scrolled back
	}
	return m, waitLogsCmd(msg.gen, msg.out, msg.errc)
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

// newLogs resets the log view state for new targets.
func (m Model) newLogs(targets []string) Model {
	m.logs = logsState{ring: logbuf.New[logEntry](m.opts.LogCap), targets: targets, follow: true}
	m.logsGen++
	return m
}
