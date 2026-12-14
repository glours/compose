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
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"go.uber.org/goleak"

	cc "github.com/docker/compose/v5/internal/tui/composeclient"
	"github.com/docker/compose/v5/internal/tui/composeclient/fake"
	"github.com/docker/compose/v5/internal/tui/ui/theme"
)

func browseOpts(o *Options) { o.Home, o.StartDir = "/src", "/src/shop" } // the virtual tree of the fake: no browser

func TestMain(m *testing.M) {
	// teatest parks a goroutine waiting for SIGINT that it never releases.
	goleak.VerifyTestMain(m, goleak.IgnoreAnyFunction("github.com/charmbracelet/x/exp/teatest/v2.NewTestModel.func2"))
}

// harness drives the model like the Bubble Tea runtime does, headlessly: Cmds
// run in goroutines and their messages are fed back to Update.
type harness struct {
	t      *testing.T
	m      Model
	msgs   chan tea.Msg
	fake   *fake.Client
	keys   int
	cancel context.CancelFunc
	wg     sync.WaitGroup
	// root is the real directory the browser's virtual "/" stands for (see newBrowseHarness).
	root string
}

func testOptions(ctx context.Context, c cc.ComposeClient) Options {
	return Options{
		Context:         ctx,
		Client:          c,
		Theme:           theme.Theme{Dark: true},
		EventInterval:   5 * time.Millisecond,
		LogInterval:     5 * time.Millisecond,
		RefreshDebounce: 5 * time.Millisecond,
		RetryDelay:      20 * time.Millisecond,
		ArmDelay:        60 * time.Millisecond,
		StampInterval:   -1, // the file watch is off unless a test wants it
	}
}

func newHarness(t *testing.T, f *fake.Client, mutate func(*Options)) *harness {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	opts := testOptions(ctx, f)
	if mutate != nil {
		mutate(&opts)
	}
	h := &harness{t: t, m: New(opts), msgs: make(chan tea.Msg, 256), fake: f, cancel: cancel}
	t.Cleanup(func() {
		cancel()
		h.m.Shutdown()
		h.wg.Wait()
	})
	h.resize(80, 24)
	h.run(h.m.Init())
	return h
}

func (h *harness) run(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	h.wg.Add(1)
	go func() {
		defer h.wg.Done()
		msg := cmd()
		if msg == nil {
			return
		}
		if batch, ok := msg.(tea.BatchMsg); ok {
			for _, c := range batch {
				h.run(c)
			}
			return
		}
		select {
		case h.msgs <- msg:
		case <-h.t.Context().Done():
		}
	}()
}

func (h *harness) send(msg tea.Msg) {
	next, cmd := h.m.Update(msg)
	h.m = next.(Model)
	h.run(cmd)
}

func (h *harness) resize(w, hh int) { h.send(tea.WindowSizeMsg{Width: w, Height: hh}) }

var named = map[string]tea.KeyPressMsg{
	"enter":     {Code: tea.KeyEnter},
	"esc":       {Code: tea.KeyEscape},
	"backspace": {Code: tea.KeyBackspace},
	"left":      {Code: tea.KeyLeft},
	"space":     {Code: tea.KeySpace, Text: " "},
	"up":        {Code: tea.KeyUp},
	"down":      {Code: tea.KeyDown},
}

// press sends one keystroke and counts it.
func (h *harness) press(keys ...string) {
	for _, k := range keys {
		h.keys++
		kp, ok := named[k]
		if !ok && strings.HasPrefix(k, "ctrl+") && len(k) == len("ctrl+x") {
			kp, ok = tea.KeyPressMsg{Code: rune(k[len(k)-1]), Mod: tea.ModCtrl}, true
		}
		if !ok {
			kp = tea.KeyPressMsg{Code: rune(k[0]), Text: k}
		}
		h.send(kp)
	}
}

// until feeds messages to the model until cond holds.
func (h *harness) until(what string, cond func(Model) bool) {
	h.t.Helper()
	deadline := time.After(3 * time.Second)
	for !cond(h.m) {
		select {
		case msg := <-h.msgs:
			h.send(msg)
		case <-deadline:
			h.t.Fatalf("timeout waiting for %s\n%s", what, h.screen())
		}
	}
}

func (h *harness) screen() string {
	s := ansi.Strip(h.m.View().Content)
	if h.root != "" {
		s = strings.ReplaceAll(s, h.root, "") // the temporary directory is not part of what a golden says
	}
	return s
}

// listLoaded waits for the projects list to be complete.
func (h *harness) listLoaded() {
	h.until("projects loaded", func(m Model) bool { return m.stacksLoaded && m.cwdResolved && m.engine.checked })
}

// loaded opens the working directory's project, like the user does with one
// enter, and waits for its services; that key is not counted.
func (h *harness) loaded() {
	h.listLoaded()
	h.send(named["enter"])
	h.until("services loaded", func(m Model) bool { return m.loaded && m.hasProject })
}
