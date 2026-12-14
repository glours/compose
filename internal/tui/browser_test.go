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
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"gotest.tools/v3/assert"

	"github.com/docker/compose/v5/internal/tui/client"
	"github.com/docker/compose/v5/internal/tui/client/fake"
)

// diskHub is a hub on the real disk: the file picker reads it, so a test of
// the browser needs real directories.
type diskHub struct{ *fake.Hub }

func (diskHub) Browse(ctx context.Context, dir string) (client.Listing, error) {
	return client.LocalFS{}.Browse(ctx, dir)
}

func (diskHub) Discover(ctx context.Context, dir string) (client.Target, bool) {
	return client.LocalFS{}.Discover(ctx, dir)
}

func (diskHub) Roots() []string { return client.LocalFS{}.Roots() }

// tree is a small disk: a working directory with two Compose files, a project
// beside it, a project far away and a home directory.
type tree struct{ root, home, src, app, blog, web string }

func makeTree(t *testing.T) tree {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	assert.NilError(t, err)
	tr := tree{root: root, home: filepath.Join(root, "home", "me")}
	tr.src, tr.app, tr.blog, tr.web = filepath.Join(tr.home, "src"), filepath.Join(tr.home, "src", "app"), filepath.Join(tr.home, "blog"), filepath.Join(root, "srv", "apps", "web")
	for _, d := range []string{tr.app, filepath.Join(tr.src, "docs"), filepath.Join(tr.src, ".hidden"), tr.blog, tr.web} {
		assert.NilError(t, os.MkdirAll(d, 0o755))
	}
	for _, f := range []string{
		filepath.Join(tr.app, "compose.yaml"), filepath.Join(tr.app, "docker-compose.prod.yml"), filepath.Join(tr.app, "notes.txt"),
		filepath.Join(tr.blog, "compose.yaml"), filepath.Join(tr.web, "compose.yaml"),
	} {
		assert.NilError(t, os.WriteFile(f, []byte("services: {}\n"), 0o644))
	}
	return tr
}

// browserModel is a model on the project list of a hub whose working
// directory is tr.src.
func browserModel(t *testing.T, tr tree, w, h int) (*Model, *fake.Hub) {
	t.Helper()
	fh := &fake.Hub{
		Dir: tr.src, HomeDir: tr.home,
		Projects: []client.ProjectInfo{{Name: "blog", Status: "running(2)", ConfigFiles: []string{filepath.Join(tr.blog, "compose.yaml")}}},
	}
	p, cs := fake.Shop()
	fh.OpenFn = func(client.Target) (client.Client, error) {
		f := fake.New(p, cs)
		f.SetDetail(fake.ShopAPIDetail())
		return f, nil
	}
	sup := newSupervisor(t.Context())
	t.Cleanup(func() { sup.Stop(2e9) })
	m := New(nil, sup, Options{Hub: diskHub{fh}})
	send(m, tea.WindowSizeMsg{Width: w, Height: h}, tickMsg(t0), projectsMsg{list: fh.Projects})
	return m, fh
}

// drive runs the commands of the model, and the ones they lead to.
func drive(m *Model, cmd tea.Cmd) {
	for range 10 {
		if cmd == nil {
			return
		}
		cmd = step(m, cmd)
	}
}

// nav presses keys one at a time, running what each one starts.
func nav(m *Model, keys ...string) {
	for _, k := range keys {
		drive(m, press(m, k))
	}
}

func typeText(m *Model, s string) {
	for _, r := range s {
		press(m, string(r))
	}
}

// highlight moves the cursor of the picker to the entry called name.
func highlight(t *testing.T, m *Model, name string) {
	t.Helper()
	nav(m, "g")
	for range 200 {
		if filepath.Base(m.proj.fp.HighlightedPath()) == name {
			return
		}
		nav(m, "j")
	}
	t.Fatalf("%s not found in %s", name, frame(m))
}

func TestBrowseAndOpenAComposeFile(t *testing.T) {
	tr := makeTree(t)
	m, fh := browserModel(t, tr, 100, 30)
	drive(m, press(m, "o"))
	assert.Equal(t, m.screen, screenBrowser)
	f := frame(m)
	for _, want := range []string{tr.src, "app", "docs", "bksp parent"} {
		assert.Assert(t, strings.Contains(f, want), "%q missing from %s", want, f)
	}
	assert.Assert(t, !strings.Contains(f, ".hidden"), "hidden directories are not listed")
	highlight(t, m, "app")
	nav(m, "enter") // into app/
	assert.Equal(t, m.proj.fp.CurrentDirectory, tr.app)
	assert.Assert(t, strings.Contains(frame(m), "compose.yaml") && strings.Contains(frame(m), "docker-compose.prod.yml"))
	highlight(t, m, "compose.yaml")
	assert.Assert(t, strings.Contains(frame(m), "Compose file"), "the note says it is a Compose file")
	drive(m, press(m, "enter"))
	assert.Equal(t, m.screen, screenDashboard)
	assert.DeepEqual(t, fh.Opened()[0], client.Target{ConfigFiles: []string{filepath.Join(tr.app, "compose.yaml")}, WorkingDir: tr.app})
}

func TestTheBrowserReachesAnyDirectoryOfTheDisk(t *testing.T) {
	tr := makeTree(t)
	m, fh := browserModel(t, tr, 100, 30)
	drive(m, press(m, "o"))

	// above the start directory, up to the root of the disk
	seen := map[string]bool{}
	for range 64 {
		cd := m.proj.fp.CurrentDirectory
		seen[cd] = true
		if filepath.Dir(cd) == cd {
			break
		}
		nav(m, "backspace")
	}
	root := m.proj.fp.CurrentDirectory
	assert.Equal(t, filepath.Dir(root), root, "the walk ends at the root")
	for _, d := range []string{tr.src, tr.home, filepath.Join(tr.root, "home"), tr.root} {
		assert.Assert(t, seen[d], "%s was not crossed: %v", d, seen)
	}
	assert.Assert(t, strings.Contains(frame(m), filepath.Base(strings.Split(strings.TrimPrefix(tr.root, root), string(filepath.Separator))[0])), "the root lists the way down")

	// above the root: the places
	nav(m, "backspace")
	assert.Assert(t, m.proj.inPlaces)
	f := frame(m)
	for _, want := range []string{"places", "start directory", "home", "root", "project blog"} {
		assert.Assert(t, strings.Contains(f, want), "%q missing from %s", want, f)
	}
	for m.proj.places[m.proj.pcursor].Name != "project blog" {
		nav(m, "j")
	}
	nav(m, "enter")
	assert.Equal(t, m.proj.fp.CurrentDirectory, tr.blog)
	assert.Assert(t, !m.proj.inPlaces)

	// home, then the places again with tab, and back
	nav(m, "~")
	assert.Equal(t, m.proj.fp.CurrentDirectory, tr.home)
	nav(m, "tab")
	assert.Assert(t, m.proj.inPlaces)
	nav(m, "tab")
	assert.Assert(t, !m.proj.inPlaces)

	// any path can be typed, and q is a letter there
	press(m, "/")
	assert.Assert(t, m.proj.typing)
	press(m, "ctrl+u")
	typeText(m, tr.web)
	assert.Assert(t, strings.Contains(frame(m), "go to "+tr.web))
	assert.Assert(t, press(m, "q") == nil && m.proj.typing, "q types, it does not quit")
	press(m, "backspace")
	drive(m, press(m, "enter"))
	assert.Equal(t, m.proj.fp.CurrentDirectory, tr.web)
	assert.Assert(t, !m.proj.typing)
	drive(m, press(m, "enter")) // compose.yaml is under the cursor
	assert.DeepEqual(t, fh.Opened()[0], client.Target{ConfigFiles: []string{filepath.Join(tr.web, "compose.yaml")}, WorkingDir: tr.web})
}

func TestTypedPathsAreResolved(t *testing.T) {
	tr := makeTree(t)
	m, fh := browserModel(t, tr, 100, 30)
	drive(m, press(m, "o"))
	goTo := func(s string) {
		t.Helper()
		press(m, "/")
		press(m, "ctrl+u")
		typeText(m, s)
		drive(m, press(m, "enter"))
	}
	goTo("~/src/app")
	assert.Equal(t, m.proj.fp.CurrentDirectory, tr.app)
	goTo("..")
	assert.Equal(t, m.proj.fp.CurrentDirectory, tr.src)
	goTo("/nowhere/at/all")
	assert.Equal(t, m.proj.fp.CurrentDirectory, tr.src, "a wrong path leaves the browser where it was")
	assert.Assert(t, strings.Contains(frame(m), "no such file or directory"), frame(m))

	press(m, "/")
	typeText(m, "abc")
	press(m, "esc")
	assert.Assert(t, !m.proj.typing && m.screen == screenBrowser, "esc cancels the prompt, not the browser")
	press(m, "/")
	assert.Assert(t, press(m, "ctrl+c") != nil, "ctrl+c still quits")
	m.proj.typing = false

	goTo(filepath.Join(tr.web, "compose.yaml")) // a file: opened
	assert.Equal(t, m.screen, screenDashboard)
	assert.DeepEqual(t, fh.Opened()[0].ConfigFiles, []string{filepath.Join(tr.web, "compose.yaml")})
}

func TestTheBrowserOpensTheComposeFileOfADirectory(t *testing.T) {
	tr := makeTree(t)
	m, fh := browserModel(t, tr, 100, 30)
	drive(m, press(m, "o"))
	drive(m, press(m, "o")) // src has none
	assert.Equal(t, m.screen, screenBrowser)
	assert.Assert(t, strings.Contains(frame(m), "no Compose file in "+tr.src), frame(m))
	nav(m, "/")
	press(m, "ctrl+u")
	typeText(m, tr.blog)
	nav(m, "enter")
	drive(m, press(m, "o"))
	assert.Equal(t, m.screen, screenDashboard)
	assert.DeepEqual(t, fh.Opened()[0].ConfigFiles, []string{filepath.Join(tr.blog, "compose.yaml")})
}

func TestTheBrowserTogglesHiddenFilesAndRefusesOtherFiles(t *testing.T) {
	tr := makeTree(t)
	m, _ := browserModel(t, tr, 100, 30)
	drive(m, press(m, "o"))
	assert.Assert(t, !strings.Contains(frame(m), ".hidden"))
	nav(m, ".")
	assert.Assert(t, strings.Contains(frame(m), ".hidden"), frame(m))
	nav(m, ".")
	assert.Assert(t, !strings.Contains(frame(m), ".hidden"))

	highlight(t, m, "app")
	nav(m, "enter")
	highlight(t, m, "notes.txt")
	nav(m, "enter")
	assert.Equal(t, m.screen, screenBrowser)
	assert.Assert(t, strings.Contains(frame(m), "notes.txt is not a YAML file"), frame(m))
}

func TestAnUnreadableDirectoryIsReportedAndLeftAlone(t *testing.T) {
	if os.Getuid() == 0 || runtime.GOOS == "windows" {
		t.Skip("permissions do not stop root, and are not enforced like this on Windows")
	}
	tr := makeTree(t)
	locked := filepath.Join(tr.src, "locked")
	assert.NilError(t, os.Mkdir(locked, 0o000))
	t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })
	m, _ := browserModel(t, tr, 100, 30)
	drive(m, press(m, "o"))
	highlight(t, m, "locked")
	nav(m, "enter")
	assert.Equal(t, m.proj.fp.CurrentDirectory, tr.src, "the picker is back where it was")
	assert.Assert(t, strings.Contains(frame(m), "cannot open "), frame(m))
	assert.Assert(t, strings.Contains(frame(m), "app"), "the listing is the one of the start directory")
}

func TestTypedAheadKeysDoNotBreakThePicker(t *testing.T) {
	tr := makeTree(t)
	m, _ := browserModel(t, tr, 100, 30)
	drive(m, press(m, "o"))
	highlight(t, m, "app")
	nav(m, "enter") // app/ has 3 entries, src/ has 2
	// keys arrive before the listing of src/ replaces the one of app/: the
	// cursor goes past the end of the shorter one
	cmd := press(m, "backspace")
	press(m, "j", "j", "j")
	drive(m, cmd)
	assert.Equal(t, m.proj.fp.CurrentDirectory, tr.src)
	press(m, "enter", "l", "right")
	assert.Assert(t, strings.Contains(frame(m), "Open a Compose file"), "still alive: no index out of range")
}

func TestOpeningFromTheBrowserIsRefusedWhileAnOperationRuns(t *testing.T) {
	tr := makeTree(t)
	m, _ := shopModel(t, 100, 30)
	fh := &fake.Hub{Dir: tr.app}
	m.hub = diskHub{fh}
	press(m, "r")
	m.Update(opStartedMsg{id: 1, p: newPump[client.OpEvent](1), at: t0})
	drive(m, press(m, "P"))
	drive(m, press(m, "o"))
	assert.Equal(t, m.screen, screenBrowser)
	highlight(t, m, "compose.yaml")
	assert.Assert(t, press(m, "enter") == nil)
	assert.Equal(t, m.screen, screenProjects)
	assert.Assert(t, strings.Contains(frame(m), "still running"), frame(m))
}

func TestBrowserFramesAreAlwaysTheSizeOfTheTerminal(t *testing.T) {
	tr := makeTree(t)
	assert.NilError(t, os.MkdirAll(filepath.Join(tr.src, "日本語のディレクトリ🙂"), 0o755))
	assert.NilError(t, os.MkdirAll(filepath.Join(tr.src, strings.Repeat("long-", 40)), 0o755))
	for _, sz := range [][2]int{{80, 24}, {120, 30}, {200, 50}, {97, 31}} {
		for _, keys := range [][]string{{"o"}, {"o", "tab"}, {"o", "/"}, {"o", "j", "j", "j"}, {"o", "G"}, {"o", "?"}} {
			m, _ := browserModel(t, tr, sz[0], sz[1])
			for _, k := range keys {
				drive(m, press(m, k))
			}
			assertFrameFits(t, m, sz, false, strings.Join(keys, " "))
		}
	}
}

func TestNamesFromTheDiskCannotInjectEscapeSequences(t *testing.T) {
	tr := makeTree(t)
	for _, name := range []string{"\x1b[2Jclear.yaml", "x\x1b]0;PWNED\x07y.yaml", "cr\rx.yaml", "tab\tx.yaml"} {
		assert.NilError(t, os.WriteFile(filepath.Join(tr.src, name), nil, 0o644))
	}
	assert.NilError(t, os.Mkdir(tr.src+string(filepath.Separator)+"d\x1b[31mir", 0o755))
	m, _ := browserModel(t, tr, 100, 30)
	drive(m, press(m, "o"))
	for _, k := range []string{"g", "j", "j", "j", "j", "j", "j"} {
		drive(m, press(m, k))
		content := m.View().Content
		for _, mm := range sgrSeq.ReplaceAllString(content, "") {
			assert.Assert(t, mm == '\n' || mm >= 0x20 && mm != 0x7f, "control character %q in the frame after %s", mm, k)
		}
	}
	assertFrameFits(t, m, [2]int{100, 30}, false, "hostile names")
}

func TestTheBrowserSurvivesAResizeWithTheCursorDeepInAListing(t *testing.T) {
	tr := makeTree(t)
	for i := range 40 {
		assert.NilError(t, os.WriteFile(filepath.Join(tr.web, fmt.Sprintf("f%02d.yaml", i)), nil, 0o644))
	}
	m, _ := browserModel(t, tr, 100, 40)
	drive(m, press(m, "o"))
	nav(m, "/")
	press(m, "ctrl+u")
	typeText(m, tr.web)
	nav(m, "enter")
	highlight(t, m, "f30.yaml")
	for _, h := range []int{15, 40, 24, 50} {
		for _, cmd := range []tea.Cmd{send2(m, tea.WindowSizeMsg{Width: 100, Height: h})} {
			drive(m, cmd)
		}
		assertFrameFits(t, m, [2]int{100, h}, false, "resize")
		if h >= 24 {
			assert.Assert(t, strings.Contains(frame(m), "Open a Compose file") && strings.Contains(frame(m), "f00.yaml"), frame(m))
		}
	}
	assert.Equal(t, m.proj.fp.CurrentDirectory, tr.web)
}

// send2 sends a message and returns the command it leads to.
func send2(m *Model, msg tea.Msg) tea.Cmd {
	_, cmd := m.Update(msg)
	return cmd
}

func TestOneLineDropsEveryControlCharacter(t *testing.T) {
	assert.Equal(t, oneLine("a\u009b2Jb\u009d0;x\u0007"), "a2Jb0;x")
	assert.Equal(t, oneLine("tab\there\nnext\x1b[31m!"), "tab here next!")
	assert.Equal(t, oneLine("日本語🙂"), "日本語🙂")
}

func TestAHostileDirectoryNameDoesNotReachTheTitle(t *testing.T) {
	tr := makeTree(t)
	dir := tr.src + string(filepath.Separator) + "evil\u009b2J\u009d0;x"
	assert.NilError(t, os.Mkdir(dir, 0o755))
	m, _ := browserModel(t, tr, 200, 30) // wide: the title is not cut before the name
	drive(m, press(m, "o"))
	highlight(t, m, filepath.Base(dir))
	nav(m, "enter")
	assert.Equal(t, m.proj.fp.CurrentDirectory, dir)
	for _, r := range sgrSeq.ReplaceAllString(m.View().Content, "") {
		assert.Assert(t, r == '\n' || r >= 0x20 && (r < 0x7f || r >= 0xa0), "control character %q in the frame", r)
	}
}
