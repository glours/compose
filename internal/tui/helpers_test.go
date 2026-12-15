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
	"errors"
	"fmt"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"go.uber.org/goleak"

	"github.com/docker/compose/v5/internal/tui/client"
	"github.com/docker/compose/v5/internal/tui/client/fake"
)

var t0 = time.Date(2026, 12, 14, 14, 2, 31, 0, time.UTC)

func keyMsg(s string) tea.KeyPressMsg {
	switch s {
	case "space":
		return tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}
	case "enter":
		return tea.KeyPressMsg{Code: tea.KeyEnter}
	case "esc":
		return tea.KeyPressMsg{Code: tea.KeyEscape}
	case "backspace":
		return tea.KeyPressMsg{Code: tea.KeyBackspace}
	case "tab":
		return tea.KeyPressMsg{Code: tea.KeyTab}
	case "ctrl+c":
		return tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}
	}
	r := []rune(s)[0]
	return tea.KeyPressMsg{Code: r, Text: s}
}

// shopModel returns a dashboard model on the fixture at the given size,
// with a handful of log lines.
func shopModel(t *testing.T, w, h int) (*Model, *fake.Fake) {
	t.Helper()
	return shopModelOpts(t, w, h, Options{})
}

func shopModelOpts(t *testing.T, w, h int, o Options) (*Model, *fake.Fake) {
	t.Helper()
	p, cs := fake.Shop()
	f := fake.New(p, cs)
	f.SetDetail(fake.ShopAPIDetail())
	sup := newSupervisor(t.Context())
	t.Cleanup(func() { sup.Stop(time.Second) })
	m := New(f, sup, o)
	send(m, tea.WindowSizeMsg{Width: w, Height: h}, tickMsg(t0), pingMsg{at: t0}, psMsg{cs: cs, at: t0})
	var lines []client.LogLine
	for i, l := range []struct{ svc, ctr, txt string }{
		{"api", "api-1", "INFO  http: GET /orders/9912 200 14ms"},
		{"db", "db-1", "LOG:  duration: 3.812 ms  statement: SELECT * FROM orders WHERE id=$1"},
		{"worker", "worker-2", "job=4410 sending confirmation email"},
		{"worker", "worker-1", "job=4411 picked from queue=emails"},
		{"api", "api-1", "ERROR pool: timeout acquiring connection (max=10, waited=5s)"},
		{"web", "web-1", "listening on :3000"},
	} {
		_ = i
		lines = append(lines, client.LogLine{Service: l.svc, Container: l.ctr, Text: l.txt})
	}
	send(m, logsMsg{gen: 1, batch: lines})
	return m, f
}

// labModel returns a dashboard model on the lab fixture: jobs, a crash loop,
// an inactive profile, an orphan and a one-off container.
func labModel(t *testing.T, w, h int) (*Model, *fake.Fake) {
	t.Helper()
	p, cs := fake.Lab()
	return labModelOn(t, w, h, p, cs)
}

// labStoppedModel is the lab after `docker compose stop`.
func labStoppedModel(t *testing.T, w, h int) (*Model, *fake.Fake) {
	t.Helper()
	p, cs := fake.LabStopped()
	return labModelOn(t, w, h, p, cs)
}

func labModelOn(t *testing.T, w, h int, p client.Project, cs []client.Container) (*Model, *fake.Fake) {
	t.Helper()
	f := fake.New(p, cs)
	sup := newSupervisor(t.Context())
	t.Cleanup(func() { sup.Stop(time.Second) })
	m := New(f, sup, Options{})
	send(m, tea.WindowSizeMsg{Width: w, Height: h}, tickMsg(t0), pingMsg{at: t0}, psMsg{cs: cs, at: t0})
	return m, f
}

// send feeds messages through Update, discarding commands.
func send(m *Model, msgs ...tea.Msg) {
	for _, msg := range msgs {
		m.Update(msg)
	}
}

// press feeds key presses and returns the commands issued by the last one.
func press(m *Model, keys ...string) tea.Cmd {
	var cmd tea.Cmd
	for _, k := range keys {
		_, cmd = m.Update(keyMsg(k))
	}
	return cmd
}

// frame is the screen as plain text.
func frame(m *Model) string { return ansi.Strip(m.View().Content) }

func rowOf(m *Model, name string) row {
	for _, r := range m.rows {
		if r.Name == name {
			return r
		}
	}
	panic(fmt.Sprint("no row ", name))
}

var errTest = errors.New("cannot connect to the Docker daemon at unix:///var/run/docker.sock")

// verifyNoLeaks fails the test when goroutines outlive it. teatest's own
// signal goroutine never exits, so it is ignored.
func verifyNoLeaks(t *testing.T) {
	t.Helper()
	goleak.VerifyNone(t, goleak.IgnoreAnyFunction("github.com/charmbracelet/x/exp/teatest/v2.NewTestModel.func2"))
}

// step runs one command and feeds its message back to the model, returning
// the next command.
func step(m *Model, cmd tea.Cmd) tea.Cmd {
	if cmd == nil {
		return nil
	}
	_, next := m.Update(cmd())
	return next
}

// waitCalls returns the calls of the fake once there are at least n of them:
// operations run in goroutines of their own.
func waitCalls(t *testing.T, f *fake.Fake, n int) []string { //nolint:unparam // n is 1 today; callers state what they wait for
	t.Helper()
	for range 200 {
		if c := f.Calls(); len(c) >= n {
			return c
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("calls: %v", f.Calls())
	return nil
}

func windowSize(w, h int) tea.Msg { return tea.WindowSizeMsg{Width: w, Height: h} }
