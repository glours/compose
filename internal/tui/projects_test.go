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
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"gotest.tools/v3/assert"

	"github.com/docker/compose/v5/internal/tui/client"
	"github.com/docker/compose/v5/internal/tui/client/fake"
)

func testHub(t *testing.T) *fake.Hub {
	t.Helper()
	p, cs := fake.Shop()
	return &fake.Hub{
		Dir: "/home/me/src",
		Projects: []client.ProjectInfo{
			{Name: "blog", Status: "running(2)", ConfigFiles: []string{"/home/me/blog/compose.yaml"}},
			{Name: "shop", Status: "running(8), exited(1)", ConfigFiles: []string{"/home/me/shop/compose.yaml", "/home/me/shop/compose.prod.yaml"}},
		},
		Dirs: map[string]client.Listing{
			"/home/me/src": {Dir: "/home/me/src", Entries: []client.Entry{{Name: "app", IsDir: true}, {Name: "docs", IsDir: true}}},
			"/home/me/src/app": {Dir: "/home/me/src/app", Entries: []client.Entry{
				{Name: "compose.yaml", IsCompose: true}, {Name: "docker-compose.prod.yml", IsCompose: true},
			}},
			"/home/me": {Dir: "/home/me", Entries: []client.Entry{{Name: "src", IsDir: true}}},
		},
		OpenFn: func(client.Target) (client.Client, error) {
			f := fake.New(p, cs)
			f.SetDetail(fake.ShopAPIDetail())
			return f, nil
		},
	}
}

// pickerModel is a model started outside any project.
func pickerModel(t *testing.T, w, h int, here *client.Target) (*Model, *fake.Hub) {
	t.Helper()
	hub := testHub(t)
	hub.Here = here
	sup := newSupervisor(t.Context())
	t.Cleanup(func() { sup.Stop(2e9) })
	m := New(nil, sup, Options{Hub: hub})
	send(m, tea.WindowSizeMsg{Width: w, Height: h}, tickMsg(t0))
	feed := func(cmd tea.Cmd) {}
	_ = feed
	list, _ := hub.List(t.Context())
	send(m, projectsMsg{list: list})
	if here != nil {
		send(m, hereMsg{target: *here, ok: true})
	}
	return m, hub
}

func TestStartsOnTheProjectListOutsideAProject(t *testing.T) {
	m, _ := pickerModel(t, 80, 24, nil)
	assert.Equal(t, m.screen, screenProjects)
	f := frame(m)
	for _, want := range []string{"Projects", "blog", "shop", "running(8), exited(1)", "Open a Compose file", "o open file", "? help"} {
		assert.Assert(t, strings.Contains(f, want), "%q missing:\n%s", want, f)
	}
	assert.Assert(t, !strings.Contains(f, "no configuration file"))
}

func TestProjectOfTheWorkingDirectoryComesFirst(t *testing.T) {
	m, hub := pickerModel(t, 80, 24, &client.Target{ConfigFiles: []string{"/home/me/src/compose.yaml"}, WorkingDir: "/home/me/src"})
	assert.Assert(t, strings.Contains(frame(m), "this directory"))
	cmd := press(m, "enter")
	assert.Assert(t, strings.Contains(frame(m), "opening /home/me/src/compose.yaml"))
	m.Update(cmd())
	assert.Equal(t, m.screen, screenDashboard)
	assert.DeepEqual(t, hub.Opened()[0].ConfigFiles, []string{"/home/me/src/compose.yaml"})
}

func TestOpenAnEngineProject(t *testing.T) {
	m, hub := pickerModel(t, 80, 24, nil)
	press(m, "j")
	cmd := press(m, "enter")
	_, next := m.Update(cmd())
	assert.Equal(t, m.screen, screenDashboard)
	assert.Assert(t, m.c != nil)
	assert.Assert(t, next != nil, "the new project starts with a ping")
	assert.Equal(t, hub.Opened()[0].Name, "shop")
	assert.Equal(t, len(hub.Opened()[0].ConfigFiles), 2)
	assert.Equal(t, m.project.Name, "shop")
	assert.Assert(t, strings.Contains(frame(m), "connecting"))
}

func TestOpenFailureStaysOnTheList(t *testing.T) {
	m, hub := pickerModel(t, 80, 24, nil)
	hub.OpenFn = func(client.Target) (client.Client, error) { return nil, errors.New("bad compose file:\nline 3") }
	m.Update(press(m, "enter")())
	assert.Equal(t, m.screen, screenProjects)
	assert.Assert(t, strings.Contains(frame(m), "cannot open project blog: bad compose file: line 3"))
}

func TestBrowseAndOpenAComposeFile(t *testing.T) {
	m, hub := pickerModel(t, 80, 24, nil)
	cmd := press(m, "o")
	assert.Equal(t, m.screen, screenBrowser)
	m.Update(cmd())
	f := frame(m)
	assert.Assert(t, strings.Contains(f, "/home/me/src") && strings.Contains(f, "app/") && strings.Contains(f, "bksp parent"), f)
	m.Update(press(m, "enter")()) // into app/
	assert.Assert(t, strings.Contains(frame(m), "compose.yaml") && strings.Contains(frame(m), "Compose file"))
	// up and back down
	m.Update(press(m, "backspace")())
	assert.Equal(t, m.proj.listing.Dir, "/home/me/src")
	m.Update(press(m, "enter")())
	cmd = press(m, "enter") // open compose.yaml
	assert.Equal(t, m.screen, screenProjects)
	m.Update(cmd())
	assert.Equal(t, m.screen, screenDashboard)
	assert.DeepEqual(t, hub.Opened()[0], client.Target{ConfigFiles: []string{"/home/me/src/app/compose.yaml"}, WorkingDir: "/home/me/src/app"})
}

func TestBrowserErrorsAndEscape(t *testing.T) {
	m, _ := pickerModel(t, 80, 24, nil)
	m.Update(press(m, "o")())
	press(m, "~") // start dir
	m.Update(press(m, "backspace")())
	m.Update(press(m, "backspace")()) // /home/me then /home: unknown to the fake
	assert.Assert(t, strings.Contains(frame(m), "no such directory"))
	press(m, "esc")
	assert.Equal(t, m.screen, screenProjects)
}

func TestSwitchProjectFromTheDashboard(t *testing.T) {
	m, _ := shopModel(t, 80, 24)
	assert.Assert(t, press(m, "P") == nil, "no hub: nothing to switch to")
	assert.Equal(t, m.screen, screenDashboard)

	hub := testHub(t)
	m.hub = hub
	press(m, "P")
	assert.Equal(t, m.screen, screenProjects)
	assert.Assert(t, strings.Contains(frame(m), "esc back"))
	send(m, projectsMsg{list: hub.Projects})
	press(m, "esc")
	assert.Equal(t, m.screen, screenDashboard)

	// opening another project drops the state of the first and ignores the
	// late messages of its streams
	oldGen := m.evGen
	press(m, "P")
	send(m, projectsMsg{list: hub.Projects})
	m.Update(press(m, "enter")())
	assert.Equal(t, m.screen, screenDashboard)
	assert.Assert(t, m.evGen > oldGen)
	assert.Equal(t, len(m.containers), 0)
	assert.Assert(t, !m.loaded)
	send(m, eventsMsg{gen: oldGen, batch: []client.Event{{ContainerID: "x", Service: "api", Action: "start"}}})
	assert.Equal(t, len(m.containers), 0)
}

func TestHelpListsTheKeysOfTheScreen(t *testing.T) {
	m, _ := shopModel(t, 80, 24)
	press(m, "?")
	f := frame(m)
	for _, want := range []string{"Services", "Actions", "mark a service", "restart the marked", "down: stop and remove", "watch", "any key closes"} {
		assert.Assert(t, strings.Contains(f, want), "%q missing:\n%s", want, f)
	}
	press(m, "x") // any key closes it, and is consumed
	assert.Assert(t, !strings.Contains(frame(m), "any key closes"))
	assert.Assert(t, !m.showHelp)

	p, _ := pickerModel(t, 80, 24, nil)
	press(p, "?")
	assert.Assert(t, strings.Contains(frame(p), "Projects") && strings.Contains(frame(p), "browse the file system"))
}

// TestEveryScreenShowsItsKeys is the discoverability rule: the footer of every
// screen names the keys that work there.
func TestEveryScreenShowsItsKeys(t *testing.T) {
	check := func(name string, m *Model, wants ...string) {
		t.Helper()
		last := strings.Split(frame(m), "\n")
		footer := last[len(last)-1]
		for _, w := range wants {
			assert.Assert(t, strings.Contains(footer, w), "%s: %q missing from the footer %q", name, w, footer)
		}
	}
	d, _ := shopModel(t, 80, 24)
	check("dashboard", d, "move", "mark", "U up", "r restart", "D down", "? help")
	press(d, "enter")
	check("logs focus", d, "follow", "esc back", "? help")
	press(d, "esc", "!")
	check("health", d, "l logs", "tabs")
	press(d, "D")
	check("dialog", d, "y confirm", "esc cancel")

	p, hub := pickerModel(t, 80, 24, nil)
	check("projects", p, "move", "open file", "refresh", "? help", "q quit")
	m := p
	m.Update(press(m, "o")())
	_ = hub
	check("browser", m, "parent", "esc back", "? help")
}

// TestSwitchEndsTheFirstSessionAndDropsItsLateAnswers covers the session
// boundary: the project the TUI started on is stopped like any other, and the
// answers still in flight for it cannot touch the new one.
func TestSwitchEndsTheFirstSessionAndDropsItsLateAnswers(t *testing.T) {
	m, _ := shopModel(t, 80, 24)
	hub := testHub(t)
	m.hub = hub
	m.engineLost, m.pingBusy = true, true
	old, oldSess := m.sup, m.sess
	press(m, "P")
	send(m, projectsMsg{list: hub.Projects})
	cmd := press(m, "enter")
	_, cmd = m.Update(cmd())
	assert.Equal(t, m.screen, screenDashboard)
	assert.Assert(t, m.sess > oldSess)
	assert.Assert(t, !m.engineLost && !m.pingBusy, "the new session starts with a clean engine state")
	assert.Assert(t, old != m.sup)
	stopSession(t, cmd)
	assert.Assert(t, old.ctx.Err() != nil, "the first session is stopped")

	// late answers of the previous session: a cancelled probe is not an
	// outage, its containers and inspections are not ours
	send(m, pingMsg{sess: oldSess, err: context.Canceled, at: t0}, psMsg{sess: oldSess, cs: []client.Container{{ID: "x", Service: "api"}}, at: t0},
		inspectMsg{sess: oldSess, id: "x", err: context.Canceled, at: t0})
	assert.Equal(t, m.phase, phaseLoading)
	assert.Equal(t, len(m.containers), 0)
	assert.Equal(t, len(m.detailErr), 0)
}

// stopSession runs the commands of a batch, which includes the one stopping
// the previous session.
func stopSession(t *testing.T, cmd tea.Cmd) {
	t.Helper()
	batch, ok := cmd().(tea.BatchMsg)
	assert.Assert(t, ok, "the switch returns a batch")
	for _, c := range batch {
		if c != nil {
			c()
		}
	}
}

func TestSwitchIsRefusedWhileAnOperationRuns(t *testing.T) {
	m, _ := shopModel(t, 80, 24)
	m.hub = testHub(t)
	press(m, "r")
	m.Update(opStartedMsg{id: 1, p: newPump[client.OpEvent](1), at: t0})
	press(m, "P")
	send(m, projectsMsg{list: m.hub.(*fake.Hub).Projects})
	cmd := press(m, "enter")
	assert.Assert(t, cmd == nil)
	assert.Assert(t, strings.Contains(frame(m), "still running"), frame(m))
	assert.Equal(t, m.screen, screenProjects)
}

func TestAProjectOpenedAfterGoingBackIsIgnored(t *testing.T) {
	m, hub := shopModel(t, 80, 24)
	_ = hub
	h := testHub(t)
	m.hub = h
	press(m, "P")
	send(m, projectsMsg{list: h.Projects})
	cmd := press(m, "enter")
	press(m, "esc")
	sess := m.sess
	m.Update(cmd())
	assert.Equal(t, m.sess, sess, "the user went back: the late open does not move the screen")
	assert.Equal(t, m.screen, screenDashboard)
}

func TestHelpIsNotOpenedOnTheEngineDownScreen(t *testing.T) {
	m, _ := shopModel(t, 80, 24)
	m.phase = phaseEngineDown
	press(m, "?")
	assert.Assert(t, !m.showHelp)
}

func TestAMultiLineNoticeKeepsTheFrame(t *testing.T) {
	sup := newSupervisor(t.Context())
	t.Cleanup(func() { sup.Stop(time.Second) })
	m := New(nil, sup, Options{Hub: testHub(t), Notice: "yaml: line 3:\n  while parsing \x1b[31ma block\x1b[0m mapping\n  did not find expected key"})
	send(m, tea.WindowSizeMsg{Width: 80, Height: 24}, projectsMsg{list: nil})
	f := frame(m)
	assert.Equal(t, len(strings.Split(f, "\n")), 24)
	assert.Assert(t, strings.Contains(f, "while parsing a block mapping"), f)
	assert.Assert(t, !strings.Contains(f, "\x1b[31m"))
}

func TestHealthDetailsAreAskedAgainAfterADeath(t *testing.T) {
	m, _ := shopModel(t, 80, 24)
	id := m.focusContainer().ID
	m.details[id] = client.Detail{}
	send(m, eventsMsg{gen: m.evGen, batch: []client.Event{{Time: t0, Service: m.focusContainer().Service, ContainerID: id, Action: "die", Attrs: map[string]string{"exitCode": "1"}}}})
	_, ok := m.details[id]
	assert.Assert(t, !ok, "the cached inspection predates the death")
}

func TestOpeningFromTheBrowserIsRefusedWhileAnOperationRuns(t *testing.T) {
	m, _ := shopModel(t, 80, 24)
	m.hub = testHub(t)
	press(m, "r")
	m.Update(opStartedMsg{id: 1, p: newPump[client.OpEvent](1), at: t0})
	press(m, "P", "o")
	send(m, listingMsg{listing: client.Listing{Dir: "/home/me", Entries: []client.Entry{{Name: "compose.yaml"}}}})
	assert.Equal(t, m.screen, screenBrowser)
	assert.Assert(t, press(m, "enter") == nil)
	assert.Equal(t, m.screen, screenProjects)
	assert.Assert(t, strings.Contains(frame(m), "still running"), frame(m))
}

func TestTwoDownsDoNotQueue(t *testing.T) {
	m, f := shopModel(t, 80, 24)
	f.OpScript("down", []client.OpEvent{{Resource: "Container shop-api-1", Text: "Stopping"}}, 0, nil)
	for range 2 {
		open := press(m, "D")
		m.Update(open().(armMsg))
		cmd := press(m, "y")
		if cmd != nil {
			step(m, cmd)
		}
	}
	n := 0
	for _, o := range m.ops {
		if o.verb == "down" {
			n++
		}
	}
	assert.Equal(t, n, 1)
}

func TestOverlayKeepsTheFrameWithWideRunesBehindIt(t *testing.T) {
	for w := 80; w <= 96; w++ {
		m, _ := shopModel(t, w, 24)
		var lines []client.LogLine
		for range 40 {
			lines = append(lines, client.LogLine{Service: "api", Container: "api-1", Text: strings.Repeat("世界a", 40)})
		}
		send(m, logsMsg{gen: m.logGen, batch: lines})
		press(m, "?")
		for i, l := range strings.Split(frame(m), "\n") {
			assert.Equal(t, lipgloss.Width(l), w, "help, width %d line %d", w, i)
		}
		press(m, "x", "D")
		for i, l := range strings.Split(frame(m), "\n") {
			assert.Equal(t, lipgloss.Width(l), w, "dialog, width %d line %d", w, i)
		}
	}
}

func TestNothingIsConfirmedBlindOnATooSmallScreen(t *testing.T) {
	m, f := shopModel(t, 100, 30)
	open := press(m, "D")
	m.Update(open().(armMsg))
	send(m, tea.WindowSizeMsg{Width: 70, Height: 20})
	assert.Assert(t, m.dialog == nil, "the dialog closes with the screen it was on")
	assert.Assert(t, press(m, "y") == nil)
	press(m, "D", "y")
	assert.Equal(t, len(f.Calls()), 0)
	assert.Assert(t, press(m, "q") != nil, "quit still works")
}

func TestProjectsHelpDescribesRefresh(t *testing.T) {
	p, _ := pickerModel(t, 80, 24, nil)
	press(p, "?")
	f := frame(p)
	assert.Assert(t, strings.Contains(f, "reload the list of projects"), f)
	assert.Assert(t, !strings.Contains(f, "restart the marked"), f)
	assert.Assert(t, !strings.Contains(f, "go back"), "no dashboard to go back to")
}
