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
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"

	"github.com/docker/compose/v5/internal/tui/client"
)

// NonTTYMessage is what the command prints when it cannot draw a screen.
const NonTTYMessage = `docker compose tui needs an interactive terminal; use "docker compose ps", "logs -f" or "events --json" in scripts`

// CheckTTY returns an error when stdin or stdout is not a terminal.
func CheckTTY(stdinIsTTY, stdoutIsTTY bool) error {
	if stdinIsTTY && stdoutIsTTY {
		return nil
	}
	return errors.New(NonTTYMessage)
}

// Run shows the Deck until the user quits or ctx is cancelled. It waits (up
// to three seconds) for every goroutine it started before returning.
func Run(ctx context.Context, c client.Client, o Options) error {
	sup := newSupervisor(ctx)
	defer sup.Stop(3 * time.Second)

	opts := []tea.ProgramOption{tea.WithContext(sup.ctx), tea.WithInput(o.In), tea.WithOutput(o.Out)}
	if o.NoColor {
		opts = append(opts, tea.WithColorProfile(colorprofile.Ascii))
	}
	_, err := tea.NewProgram(New(c, sup, o), opts...).Run()
	if errors.Is(err, tea.ErrProgramKilled) && ctx.Err() != nil {
		return nil
	}
	return err
}
