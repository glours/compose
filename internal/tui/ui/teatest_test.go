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
	"bytes"
	"io"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/exp/teatest/v2"
	"gotest.tools/v3/assert"

	cc "github.com/docker/compose/v5/internal/tui/composeclient"
	"github.com/docker/compose/v5/internal/tui/composeclient/fake"
)

// program runs the real tea.Program on a headless terminal.
type program struct {
	t   *testing.T
	tm  *teatest.TestModel
	out bytes.Buffer
}

func startProgram(t *testing.T, f *fake.Client) *program {
	t.Helper()
	opts := testOptions(t.Context(), f)
	tm := teatest.NewTestModel(t, New(opts),
		teatest.WithInitialTermSize(80, 24),
		teatest.WithProgramOptions(tea.WithColorProfile(colorprofile.Ascii)))
	return &program{t: t, tm: tm}
}

// waitFor reads the terminal output until it contains want (ANSI stripped).
func (p *program) waitFor(want string) {
	p.t.Helper()
	teatest.WaitFor(p.t, readerFunc(func(b []byte) (int, error) {
		n, err := p.tm.Output().Read(b)
		p.out.Write(b[:n])
		return n, err
	}), func([]byte) bool {
		return strings.Contains(ansi.Strip(p.out.String()), want)
	}, teatest.WithDuration(5*time.Second))
}

type readerFunc func([]byte) (int, error)

func (r readerFunc) Read(b []byte) (int, error) { return r(b) }

func (p *program) key(s string) {
	kp, ok := named[s]
	if !ok {
		kp = tea.KeyPressMsg{Code: rune(s[0]), Text: s}
	}
	p.tm.Send(kp)
}

func TestProgramRestartJourney(t *testing.T) {
	f := fake.New()
	p := startProgram(t, f)
	p.waitFor("(cwd)")
	p.key("enter")
	p.waitFor("services(shop)[8]")
	p.key("G")
	p.key("r")
	p.waitFor("restart worker done in")
	assert.DeepEqual(t, f.Actions(), []cc.Action{{Verb: cc.VerbRestart, Project: "shop", Services: []string{"worker"}}})
	p.key("q")
	final := p.tm.FinalModel(t, teatest.WithFinalTimeout(5*time.Second)).(Model)
	assert.Assert(t, final.quitting)
	_, err := io.ReadAll(p.tm.FinalOutput(t))
	assert.NilError(t, err)
}

func TestProgramResize(t *testing.T) {
	p := startProgram(t, fake.New())
	p.waitFor("(cwd)")
	p.key("enter")
	p.waitFor("services(shop)[8]")
	p.tm.Send(tea.WindowSizeMsg{Width: 60, Height: 20})
	p.waitFor("terminal too small (needs 80×24, have 60×20)")
	p.tm.Send(tea.WindowSizeMsg{Width: 200, Height: 50})
	p.waitFor("IMAGE")
	p.key("q")
	p.tm.WaitFinished(t, teatest.WithFinalTimeout(5*time.Second))
}

func TestProgramLeavesNoGoroutines(t *testing.T) {
	// goleak runs for the whole package (TestMain); this test makes a program
	// open every kind of stream before quitting.
	f := fake.New()
	f.AddLog(cc.LogLine{Container: "shop-api-1", Service: "api", Text: "hello"})
	p := startProgram(t, f)
	p.waitFor("(cwd)")
	p.key("enter")
	p.waitFor("services(shop)[8]")
	p.key("l")
	p.waitFor("hello")
	p.key("esc")
	p.key("r")
	p.waitFor("done in")
	p.key("q")
	p.tm.WaitFinished(t, teatest.WithFinalTimeout(5*time.Second))
}

func TestProgramBrowseAndOpen(t *testing.T) {
	f := fake.New()
	p := startProgram(t, f)
	p.waitFor("(cwd)")
	p.key("o")
	p.waitFor("open this directory")
	p.tm.Send(tea.WindowSizeMsg{Width: 200, Height: 50})
	p.tm.Send(tea.WindowSizeMsg{Width: 79, Height: 24})
	p.waitFor("terminal too small (needs 80×24, have 79×24)")
	p.tm.Send(tea.WindowSizeMsg{Width: 80, Height: 24})
	p.key("backspace")
	p.waitFor("broken link")
	p.key("?")
	p.waitFor("Keys — open a project")
	p.key("esc")
	for _, k := range []string{"g", "j", "enter"} { // blog
		p.key(k)
	}
	p.waitFor("override")
	p.key("enter")
	p.waitFor("web")
	p.key("q")
	p.tm.WaitFinished(t, teatest.WithFinalTimeout(5*time.Second))
	assert.DeepEqual(t, f.Opened(), []cc.OpenTarget{{Dir: "/src/blog"}})
}
