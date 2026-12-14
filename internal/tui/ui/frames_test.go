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
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"gotest.tools/v3/assert"

	cc "github.com/docker/compose/v5/internal/tui/composeclient"
	"github.com/docker/compose/v5/internal/tui/composeclient/fake"
	"github.com/docker/compose/v5/internal/tui/ui/theme"
)

var shopLogs = []cc.LogLine{
	{Container: "shop-api-1", Service: "api", Text: "INFO starting shop-api v0.14.2 env=dev"},
	{Container: "shop-db-1", Service: "db", Text: "LOG checkpoint starting: time"},
	{Container: "shop-api-1", Service: "api", Text: "ERROR amqp: dial tcp queue:5672: connect: connection refused (retry 1/∞ in 2s)"},
	{Container: "shop-proxy-1", Service: "proxy", Text: `INF GET /api/products 200 14ms router=api@docker`},
	{Container: "shop-worker-1", Service: "worker", Text: "warn worker[2] job 8812 retrying: upstream api returned 503"},
	{Container: "shop-api-1", Service: "api", Text: "WARN http: GET /health 503 5001ms — dependency amqp not ready"},
	{Container: "shop-queue-1", Service: "queue", Text: "info Server startup complete; 14 plugins started."},
}

// TestWriteFrames writes the styled frames of the main screens, for the
// screenshots of the documentation: TUI_FRAMES_DIR=/tmp/frames go test -run TestWriteFrames.
func TestWriteFrames(t *testing.T) {
	dir := os.Getenv("TUI_FRAMES_DIR")
	if dir == "" {
		t.Skip("TUI_FRAMES_DIR is not set")
	}
	assert.NilError(t, os.MkdirAll(dir, 0o755))
	for _, dark := range []bool{true, false} {
		for _, sz := range []struct{ w, h int }{{80, 24}, {120, 30}, {200, 50}} {
			for _, scr := range []string{"projects", "services", "logs", "help", "browse", "empty"} {
				h := frameScenario(t, scr)
				h.m.th.Dark = dark
				h.resize(sz.w, sz.h)
				if scr == "help" {
					h.send(tea.KeyPressMsg{Code: '?', Text: "?"})
				}
				name := "light"
				if dark {
					name = "dark"
				}
				file := filepath.Join(dir, fmt.Sprintf("%s-%s-%dx%d.ansi", scr, name, sz.w, sz.h))
				assert.NilError(t, os.WriteFile(file, []byte(h.m.View().Content), 0o644))
			}
		}
	}
}

// frameScenario brings a harness to the screen of the documentation.
func frameScenario(t *testing.T, scr string) *harness {
	f := fake.New()
	for _, l := range shopLogs {
		f.AddLog(l)
	}
	if scr == "empty" {
		f.SetEmpty()
	}
	h := newHarness(t, f, browseOpts)
	if scr == "browse" {
		h = newBrowseHarness(t)
	}
	h.listLoaded()
	switch scr {
	case "services", "logs", "help":
		h.send(named["enter"])
		h.until("services", func(m Model) bool { return m.loaded })
		now := time.Date(2026, 1, 1, 14, 6, 7, 0, time.UTC)
		h.m = h.m.withActivity(
			activityEntry{At: now, Kind: theme.Failed, Subject: "api", Text: "became unhealthy"},
			activityEntry{At: now.Add(6 * time.Second), Kind: theme.Running, Subject: "worker", Text: "started"},
			activityEntry{At: now.Add(15 * time.Second), Kind: theme.Healthy, Subject: "operation", Text: "restart db done in 2.1s"},
		)
		if scr == "logs" {
			h.press("l")
			h.until("logs", func(m Model) bool { return m.logs.ring != nil && m.logs.ring.Len() >= 3 })
		}
	case "browse":
		h.press("o")
		h.inDir("/src/shop")
	}
	return h
}
