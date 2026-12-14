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
	"image/color"
	"os"
	"path/filepath"
	"testing"

	tea "charm.land/bubbletea/v2"
	"gotest.tools/v3/assert"

	"github.com/docker/compose/v5/internal/tui/client"
)

// TestShots writes the raw frames (with their colours) of the main screens to
// the directory in TUI_SHOTS, for docs/tui/tapes/shots.sh to turn into PNGs.
// It is skipped otherwise.
func TestShots(t *testing.T) {
	dir := os.Getenv("TUI_SHOTS")
	if dir == "" {
		t.Skip("set TUI_SHOTS=<dir> to dump coloured frames")
	}
	assert.NilError(t, os.MkdirAll(dir, 0o755))
	here := &client.Target{ConfigFiles: []string{"/home/me/src/compose.yaml"}, WorkingDir: "/home/me/src"}
	screens := []struct {
		name string
		w, h int
		make func(t *testing.T, w, h int, dark bool) *Model
	}{
		{"dashboard", 200, 50, dashShot(nil)},
		{"dashboard", 120, 30, dashShot(nil)},
		{"dashboard", 80, 24, dashShot(nil)},
		{"health", 120, 30, dashShot([]string{"!"})},
		{"health", 80, 24, dashShot([]string{"!"})},
		{"down", 120, 30, dashShot([]string{"D", "v"})},
		{"help", 120, 30, dashShot([]string{"?"})},
		{"projects", 200, 50, func(t *testing.T, w, h int, dark bool) *Model {
			m, _ := pickerModel(t, w, h, here)
			setDark(m, dark)
			return m
		}},
		{"browser", 120, 30, func(t *testing.T, w, h int, dark bool) *Model {
			fixtures, err := filepath.Abs("../e2e/fixtures")
			assert.NilError(t, err)
			hub := testHub(t)
			hub.Dir = fixtures
			m := New(nil, newSupervisor(t.Context()), Options{Hub: diskHub{hub}})
			send(m, tea.WindowSizeMsg{Width: w, Height: h}, tickMsg(t0), projectsMsg{list: hub.Projects})
			setDark(m, dark)
			drive(m, press(m, "o"))
			drive(m, press(m, "j"))
			return m
		}},
	}
	for _, s := range screens {
		for _, dark := range []bool{true, false} {
			mode := map[bool]string{true: "dark", false: "light"}[dark]
			m := s.make(t, s.w, s.h, dark)
			name := fmt.Sprintf("%s-%s-%dx%d.ansi", s.name, mode, s.w, s.h)
			assert.NilError(t, os.WriteFile(filepath.Join(dir, name), []byte(m.View().Content), 0o644))
		}
	}
}

func setDark(m *Model, dark bool) {
	if !dark {
		m.Update(tea.BackgroundColorMsg{Color: color.White})
	}
}

// dashShot is the shop fixture with a busy log, an operation in progress and
// then the given keys.
func dashShot(keys []string) func(t *testing.T, w, h int, dark bool) *Model {
	return func(t *testing.T, w, h int, dark bool) *Model {
		m, f := shopModel(t, w, h)
		setDark(m, dark)
		var lines []client.LogLine
		for range 3 {
			for _, l := range shotLogs {
				lines = append(lines, client.LogLine{Service: l.svc, Container: l.ctr, Text: l.txt})
			}
		}
		send(m, logsMsg{gen: 1, batch: lines})
		f.OpScript("up", []client.OpEvent{{Resource: "Container shop-db-1", Text: "Creating"}, {Resource: "Container shop-api-1", Text: "Starting"}}, 0, nil)
		cmd := press(m, "U")
		step(m, step(m, cmd))
		send(m, tickMsg(t0))
		step(m, press(m, keys...)) // the Health tab inspects the container
		send(m, tickMsg(t0))
		return m
	}
}

var shotLogs = []struct{ svc, ctr, txt string }{
	{"api", "api-1", "INFO  starting shop-api v0.14.2 env=dev"},
	{"db", "db-1", "LOG:  checkpoint starting: time"},
	{"worker", "worker-1", "info worker polling jobs queue=default concurrency=8"},
	{"api", "api-1", "ERROR amqp: dial tcp queue:5672: connect: connection refused (retry 1/∞ in 2s)"},
	{"proxy", "proxy-1", "INFO GET /api/products 200 14ms router=api@docker"},
	{"web", "web-1", "listening on :3000"},
	{"worker", "worker-2", "warn job 8812 retrying: upstream api returned 503"},
	{"api", "api-1", "WARN http: GET /health 503 5001ms — dependency amqp not ready"},
	{"mail", "mail-1", "INF [smtp] message 1f3a from orders@shop.test to lea@example.com (4.2 kB)"},
	{"db", "db-1", "LOG:  duration: 3.812 ms  statement: SELECT * FROM orders WHERE id=$1"},
	{"proxy", "proxy-1", "INFO GET /api/cart 503 5003ms router=api@docker"},
	{"api", "api-1", "ERROR pool: timeout acquiring connection (max=10, waited=5s)"},
	{"queue", "queue-1", "info Ready to start client connection listeners"},
	{"worker", "worker-1", "info job 8810 done in 412ms (thumbnails: 6)"},
}
