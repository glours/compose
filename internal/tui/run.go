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

// Package tui is the interactive terminal UI of `docker compose tui`: a k9s-style
// resource browser. The cobra adapter lives in cmd/compose/tui.go.
package tui

import (
	"context"
	"errors"
	"io"
	"os"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/sirupsen/logrus"

	cc "github.com/docker/compose/v5/internal/tui/composeclient"
	"github.com/docker/compose/v5/internal/tui/ui"
	"github.com/docker/compose/v5/internal/tui/ui/theme"
)

// NonTTYMessage is what the command says when it is not attached to a terminal.
const NonTTYMessage = `docker compose tui needs an interactive terminal; use "docker compose ps", "logs -f" or "events --json" in scripts`

// ErrNotInteractive is returned by Run when stdin or stdout is not a terminal.
var ErrNotInteractive = errors.New(NonTTYMessage)

// Options configures Run.
type Options struct {
	Client cc.ComposeClient
	// Interactive is whether stdin and stdout are both terminals.
	Interactive bool
	// NoColor drops every colour (--ansi never, NO_COLOR).
	NoColor  bool
	ReadOnly bool
	DryRun   bool
	// In and Out override the terminal streams; used by tests.
	In  io.Reader
	Out io.Writer
}

// Run shows the TUI until the user quits or ctx is cancelled.
func Run(ctx context.Context, opts Options) error {
	if !opts.Interactive {
		return ErrNotInteractive
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	// The Compose library logs to stderr from many places; on an alternate
	// screen that would tear the display (gap G7). Drop it while we run.
	prev := logrus.StandardLogger().Out
	logrus.SetOutput(io.Discard)
	defer logrus.SetOutput(prev)

	th := theme.Default()
	th.NoColor = th.NoColor || opts.NoColor
	home, _ := os.UserHomeDir()
	wd, _ := os.Getwd()
	model := ui.New(ui.Options{Context: ctx, Client: opts.Client, Theme: th, ReadOnly: opts.ReadOnly, DryRun: opts.DryRun, Home: home, StartDir: wd})

	progOpts := []tea.ProgramOption{tea.WithContext(ctx)}
	if opts.In != nil {
		progOpts = append(progOpts, tea.WithInput(opts.In))
	}
	if opts.Out != nil {
		progOpts = append(progOpts, tea.WithOutput(opts.Out))
	}
	if th.NoColor {
		progOpts = append(progOpts, tea.WithColorProfile(colorprofile.Ascii))
	}
	final, err := tea.NewProgram(model, progOpts...).Run()
	if m, ok := final.(ui.Model); ok {
		m.Shutdown()
	}
	model.Shutdown()
	if errors.Is(err, context.Canceled) || errors.Is(err, tea.ErrProgramKilled) || errors.Is(err, tea.ErrInterrupted) {
		return nil
	}
	return err
}
