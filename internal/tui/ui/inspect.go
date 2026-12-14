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
	"slices"
	"strconv"

	tea "charm.land/bubbletea/v2"

	cc "github.com/docker/compose/v5/internal/tui/composeclient"
)

// maxInspect bounds the containers inspected after one refresh: only the ones whose listing
// is not enough (they ended, or keep restarting), never the whole project.
const maxInspect = 8

// detailEntry is an inspect with the state it was made for.
type detailEntry struct {
	key    string
	detail cc.ContainerDetail
}

type inspectMsg struct {
	id, key string
	detail  cc.ContainerDetail
	err     error
}

func detailKey(c cc.Container) string { return c.State + "|" + strconv.Itoa(c.ExitCode) }

// detailOf is what the engine said about the container when it was in this state, if we asked.
func (m Model) detailOf(c cc.Container) cc.ContainerDetail {
	if e, ok := m.details[c.ID]; ok && e.key == detailKey(c) {
		return e.detail
	}
	return cc.ContainerDetail{}
}

// wantsInspect is whether the listing says too little about a container: it ended or keeps restarting.
func wantsInspect(c cc.Container) bool {
	return c.State == cc.StateExited || c.State == cc.StateRestarting || c.State == cc.StateDead
}

// inspectCmds asks about the containers that need it and are not known in their current state.
// A restarting container is asked again at every refresh: its restart count moves.
func (m Model) inspectCmds() (Model, tea.Cmd) {
	var cmds []tea.Cmd
	asked := 0
	pending := slices.Clone(m.inspecting)
	for _, c := range m.containers {
		if !wantsInspect(c) || asked >= maxInspect {
			continue
		}
		key := detailKey(c)
		if e, ok := m.details[c.ID]; ok && e.key == key && c.State != cc.StateRestarting {
			continue
		}
		if slices.Contains(pending, c.ID+"|"+key) {
			continue
		}
		pending = append(pending, c.ID+"|"+key)
		cmds = append(cmds, inspectCmd(m.client, m.subs, c.ID, key))
		asked++
	}
	m.inspecting = pending
	// forget what is gone: the cache follows the listing
	live := map[string]bool{}
	for _, c := range m.containers {
		live[c.ID] = true
	}
	for id := range m.details {
		if !live[id] {
			details := make(map[string]detailEntry, len(m.details))
			for k, v := range m.details {
				if live[k] {
					details[k] = v
				}
			}
			m.details = details
			break
		}
	}
	return m, tea.Batch(cmds...)
}

func (m Model) onInspect(msg inspectMsg) Model {
	m.inspecting = slices.DeleteFunc(slices.Clone(m.inspecting), func(s string) bool { return s == msg.id+"|"+msg.key })
	if msg.err != nil {
		return m
	}
	details := make(map[string]detailEntry, len(m.details)+1)
	for k, v := range m.details {
		details[k] = v
	}
	details[msg.id] = detailEntry{key: msg.key, detail: msg.detail}
	m.details = details
	return m
}
