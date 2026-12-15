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
	"fmt"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/exp/golden"

	"github.com/docker/compose/v5/internal/tui/client"
	"github.com/docker/compose/v5/internal/tui/client/fake"
)

func goldenFrame(t *testing.T, m *Model) {
	t.Helper()
	golden.RequireEqual(t, []byte(frame(m)))
}

func TestGoldenLoading80x24(t *testing.T) {
	p, cs := fake.Shop()
	m := New(fake.New(p, cs), newSupervisor(t.Context()), Options{})
	send(m, tea.WindowSizeMsg{Width: 80, Height: 24}, tickMsg(t0))
	goldenFrame(t, m)
}

func TestGoldenDashboard80x24(t *testing.T) {
	m, _ := shopModel(t, 80, 24)
	goldenFrame(t, m)
}

func TestGoldenDashboard200x50(t *testing.T) {
	m, _ := shopModel(t, 200, 50)
	goldenFrame(t, m)
}

func TestGoldenDashboard120x30(t *testing.T) {
	m, _ := shopModel(t, 120, 30)
	goldenFrame(t, m)
}

func TestGoldenResize(t *testing.T) {
	m, _ := shopModel(t, 200, 50)
	t.Run("small", func(t *testing.T) {
		send(m, tea.WindowSizeMsg{Width: 80, Height: 24})
		goldenFrame(t, m)
	})
	t.Run("back", func(t *testing.T) {
		send(m, tea.WindowSizeMsg{Width: 200, Height: 50})
		goldenFrame(t, m)
	})
}

func TestGoldenTooSmall(t *testing.T) {
	m, _ := shopModel(t, 79, 23)
	goldenFrame(t, m)
}

func TestGoldenEngineDown(t *testing.T) {
	p, cs := fake.Shop()
	m := New(fake.New(p, cs), newSupervisor(t.Context()), Options{})
	send(m, tea.WindowSizeMsg{Width: 80, Height: 24}, tickMsg(t0), pingMsg{err: errTest, at: t0})
	goldenFrame(t, m)
}

func TestGoldenMarkedAndRestarting(t *testing.T) {
	m, _ := shopModel(t, 80, 24)
	press(m, "space", "G", "j", "space", "r")
	send(m, eventsMsg{gen: 1, batch: []client.Event{{Time: t0, Service: "worker", ContainerID: "worker1-id", Action: "die", Attrs: map[string]string{"exitCode": "137"}}}})
	goldenFrame(t, m)
}

func TestGoldenASCII(t *testing.T) {
	m, _ := shopModelOpts(t, 80, 24, Options{ASCII: true})
	press(m, "space", "G", "r")
	for _, b := range []byte(frame(m)) {
		if b >= 0x80 {
			t.Fatalf("non-ASCII byte in the ASCII frame:\n%s", frame(m))
		}
	}
	goldenFrame(t, m)
}

func TestGoldenDownDialog(t *testing.T) {
	for _, sz := range [][2]int{{80, 24}, {200, 50}} {
		t.Run(fmt.Sprintf("%dx%d", sz[0], sz[1]), func(t *testing.T) {
			m, _ := shopModel(t, sz[0], sz[1])
			press(m, "D", "v", "o")
			goldenFrame(t, m)
		})
	}
}

func TestGoldenUpInProgress(t *testing.T) {
	m, f := shopModel(t, 80, 24)
	send(m, psMsg{at: t0})
	f.OpScript("up", []client.OpEvent{{Resource: "Container shop-db-1", Text: "Creating"}, {Resource: "Container shop-api-1", Text: "Starting"}}, 0, nil)
	cmd := press(m, "U")
	step(m, step(m, cmd))
	send(m, tickMsg(t0)) // the operation reports wall-clock times
	goldenFrame(t, m)
}

func TestGoldenHealthTab(t *testing.T) {
	for _, sz := range [][2]int{{80, 24}, {200, 50}} {
		t.Run(fmt.Sprintf("%dx%d", sz[0], sz[1]), func(t *testing.T) {
			m, _ := shopModel(t, sz[0], sz[1])
			step(m, press(m, "!"))
			send(m, tickMsg(t0))
			goldenFrame(t, m)
		})
	}
}

func TestGoldenWatchOn(t *testing.T) {
	m, f := shopModel(t, 80, 24)
	f.EmitWatch(client.WatchEvent{Kind: client.WatchSync, Services: []string{"api"}, Text: `Syncing service "api" after 2 changes were detected`})
	step(m, step(m, press(m, "W")))
	send(m, tickMsg(t0))
	goldenFrame(t, m)
}

func TestGoldenProjects(t *testing.T) {
	here := &client.Target{ConfigFiles: []string{"/home/me/src/compose.yaml"}, WorkingDir: "/home/me/src"}
	for _, sz := range [][2]int{{80, 24}, {200, 50}} {
		t.Run(fmt.Sprintf("%dx%d", sz[0], sz[1]), func(t *testing.T) {
			m, _ := pickerModel(t, sz[0], sz[1], here)
			goldenFrame(t, m)
		})
	}
	t.Run("empty", func(t *testing.T) {
		m, hub := pickerModel(t, 80, 24, nil)
		hub.Projects = nil
		send(m, projectsMsg{})
		goldenFrame(t, m)
	})
}

func TestGoldenBrowserPlacesAndPrompt(t *testing.T) {
	hub := testHub(t)
	hub.HomeDir, hub.RootDirs = "/home/me", []string{"/"}
	m := New(nil, newSupervisor(t.Context()), Options{Hub: hub})
	send(m, tea.WindowSizeMsg{Width: 100, Height: 24}, tickMsg(t0), projectsMsg{list: hub.Projects})
	drive(m, press(m, "o"))
	drive(m, press(m, "tab"))
	t.Run("places", func(t *testing.T) { goldenFrame(t, m) })
	press(m, "/")
	typeText(m, "/srv/ap")
	t.Run("prompt", func(t *testing.T) { goldenFrame(t, m) })
}

func TestGoldenHelp(t *testing.T) {
	m, _ := shopModel(t, 80, 24)
	press(m, "?")
	goldenFrame(t, m)
}

func TestGoldenNoticeOnTheProjectList(t *testing.T) {
	hub := testHub(t)
	m := New(nil, newSupervisor(t.Context()), Options{Hub: hub, Notice: "the Compose file of this directory cannot be loaded: yaml: line 3: mapping values are not allowed"})
	send(m, tea.WindowSizeMsg{Width: 80, Height: 24}, tickMsg(t0), projectsMsg{list: hub.Projects})
	goldenFrame(t, m)
}

func TestGoldenEngineLost(t *testing.T) {
	m, _ := shopModel(t, 80, 24)
	send(m, pingMsg{err: errTest, at: t0})
	goldenFrame(t, m)
}

func TestGoldenLab(t *testing.T) {
	for _, sz := range [][2]int{{80, 24}, {200, 50}} {
		t.Run(fmt.Sprintf("%dx%d", sz[0], sz[1]), func(t *testing.T) {
			m, _ := labModel(t, sz[0], sz[1])
			goldenFrame(t, m)
		})
	}
}

func TestGoldenLabStopped(t *testing.T) {
	for _, sz := range [][2]int{{80, 24}, {200, 50}} {
		t.Run(fmt.Sprintf("%dx%d", sz[0], sz[1]), func(t *testing.T) {
			m, _ := labStoppedModel(t, sz[0], sz[1])
			goldenFrame(t, m)
		})
	}
}

func TestGoldenPullFailed(t *testing.T) {
	for _, sz := range [][2]int{{80, 24}, {200, 50}} {
		t.Run(fmt.Sprintf("%dx%d", sz[0], sz[1]), func(t *testing.T) {
			m, _ := labModel(t, sz[0], sz[1])
			o := &op{id: 1, verb: "up"}
			m.noteProgress(o, client.OpEvent{
				Resource: "Image example.invalid/ghost:1", Text: "Error", Status: client.OpError,
				Detail: `failed to resolve reference "example.invalid/ghost:1": failed to do request: Head "https://example.invalid/v2/ghost/manifests/1": dial tcp: lookup example.invalid: no such host`,
			})
			m.rebuild()
			press(m, "j", "j", "j", "]") // ghost, Health tab
			goldenFrame(t, m)
		})
	}
}

func TestGoldenPulling(t *testing.T) {
	m, f := labModel(t, 80, 24)
	f.OpScript("up", []client.OpEvent{
		{Resource: "Image example.invalid/ghost:1", Text: "Pulling"},
		{Resource: "layer1", Parent: "Image example.invalid/ghost:1", Percent: 40},
	}, 0, nil)
	cmd := press(m, "U")
	step(m, step(m, cmd))
	send(m, tickMsg(t0))
	goldenFrame(t, m)
}
