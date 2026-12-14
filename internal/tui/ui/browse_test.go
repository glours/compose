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
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"gotest.tools/v3/assert"
	"gotest.tools/v3/golden"

	cc "github.com/docker/compose/v5/internal/tui/composeclient"
	"github.com/docker/compose/v5/internal/tui/composeclient/fake"
)

// browseEnv writes the fake's file system to a temporary directory, because the
// file picker lists directories itself: "/src/shop" below stands for <root>/src/shop.
func browseEnv(t *testing.T) (root string, f *fake.Client, opts func(*Options)) {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	assert.NilError(t, err)
	tree := fake.DefaultTreeAt(root)
	assert.NilError(t, fake.WriteTree(tree))
	t.Cleanup(func() { _ = os.Chmod(filepath.Join(root, "src", "secret"), 0o755) }) // let TempDir clean up
	f = fake.New()
	f.SetTree(tree)
	f.UseRealFS()
	shop := filepath.Join(root, "src", "shop")
	p := fake.ShopProject()
	p.WorkingDir, p.ConfigFiles = shop, []string{filepath.Join(shop, "compose.yaml")}
	f.SetProject(p)
	return root, f, func(o *Options) { o.Home, o.StartDir = filepath.Join(root, "src"), filepath.Join(root, "src", "shop") }
}

// newBrowseHarness is a harness whose browser lists the temporary tree; the list of projects is loaded.
func newBrowseHarness(t *testing.T) *harness {
	t.Helper()
	root, f, opts := browseEnv(t)
	h := newHarness(t, f, opts)
	h.root = root
	h.listLoaded()
	return h
}

// real is the path a virtual one stands for.
func (h *harness) real(path string) string { return filepath.Join(h.root, path) }

// inDir waits until the browser shows the directory (virtual path) and its listing has arrived.
func (h *harness) inDir(path string) {
	h.t.Helper()
	want := h.real(path)
	h.until("in "+path, func(m Model) bool {
		b := m.browse
		return m.view() == viewBrowse && !b.loading && b.dir.Path == want && b.pk.CurrentDirectory == want && listed(b)
	})
}

// listed is whether the picker has the listing of its directory: until it arrives it still holds the previous one.
func listed(b browseState) bool {
	hl := b.pk.HighlightedPath()
	if hl == "" {
		return len(b.dir.Entries) == 0
	}
	_, err := os.Lstat(hl)
	return err == nil
}

// inRealDir is inDir for a real path (above the temporary tree).
func (h *harness) inRealDir(path string) {
	h.t.Helper()
	h.until("in "+path, func(m Model) bool {
		b := m.browse
		return m.view() == viewBrowse && !b.loading && b.dir.Path == path && b.pk.CurrentDirectory == path && listed(b)
	})
}

// goTo moves the picker's cursor onto the entry called name.
func (h *harness) goTo(name string) {
	h.t.Helper()
	h.press("g")
	for range 3000 {
		if filepath.Base(h.m.browse.pk.HighlightedPath()) == name {
			return
		}
		h.press("j")
	}
	h.t.Fatalf("no entry %q in %s", name, h.m.browse.pk.CurrentDirectory)
}

// browser opens the browser on the temporary tree, in /src/shop.
func browser(t *testing.T) *harness {
	t.Helper()
	h := newBrowseHarness(t)
	h.press("o")
	h.inDir("/src/shop")
	return h
}

func TestBrowseOpensOnTheWorkingDirectory(t *testing.T) {
	h := browser(t)
	screen := h.screen()
	assert.Assert(t, strings.Contains(screen, "open · ~/shop"), screen)
	assert.Assert(t, strings.Contains(screen, "open this directory"), screen)
	assert.Assert(t, strings.Contains(screen, "compose.yaml · .env"), screen)
	assert.Assert(t, strings.Contains(screen, "⌫  up") && strings.Contains(screen, "o  open dir"), "the footer says what the keys do:\n"+screen)
}

func TestBrowseReachesAnyDirectoryAboveTheStart(t *testing.T) {
	// the browser starts in <tmp>/src/shop; nothing keeps it under there, up to the root of the file system
	for _, up := range []string{"backspace", "ctrl+h", "h", "left"} {
		t.Run(up, func(t *testing.T) {
			h := browser(t)
			h.press(up)
			h.inDir("/src")
			h.press(up)
			h.inRealDir(h.root)
			for dir := h.root; filepath.Dir(dir) != dir; dir = filepath.Dir(dir) {
				h.press(up)
				h.inRealDir(filepath.Dir(dir))
			}
			root := string(filepath.Separator)
			assert.Equal(t, h.m.browse.dir.Path, filepath.VolumeName(h.m.browse.dir.Path)+root)
			h.press(up) // nothing above the root: no error, no move
			assert.Equal(t, h.m.browse.pk.CurrentDirectory, h.m.browse.dir.Path)
			assert.Equal(t, h.m.flash.Text, "")
		})
	}
}

func TestBrowseSlashGoesToTheRoot(t *testing.T) {
	h := browser(t)
	h.press("/")
	h.inRealDir(filepath.VolumeName(h.root) + string(filepath.Separator))
}

func TestBrowseHomeAndBack(t *testing.T) {
	h := browser(t)
	h.press("~")
	h.inDir("/src")
	h.press("esc")
	assert.Equal(t, h.m.view(), viewProjects)
	h.press("o")
	h.inDir("/src/shop")
}

func TestBrowseUsesTheKeysOfTheBindings(t *testing.T) {
	km := pickerKeyMap()
	assert.DeepEqual(t, km.Up.Keys(), bindingKeys(actUp))
	assert.DeepEqual(t, km.Down.Keys(), bindingKeys(actDown))
	assert.DeepEqual(t, km.Back.Keys(), bindingKeys(actParent))
	assert.DeepEqual(t, km.Open.Keys(), bindingKeys(actOpen))
	assert.DeepEqual(t, km.GoToTop.Keys(), bindingKeys(actTop))
	assert.DeepEqual(t, km.GoToLast.Keys(), bindingKeys(actBottom))
	assert.Assert(t, len(km.Back.Keys()) >= 4 && km.Back.Keys()[1] == "ctrl+h", "terminals that send ^H for Backspace go up too")
}

func TestBrowseHiddenToggle(t *testing.T) {
	h := newBrowseHarness(t)
	h.press("o")
	h.inDir("/src/shop")
	h.press("backspace")
	h.inDir("/src")
	h.goTo("blog")
	h.press("enter")
	h.inDir("/src/blog")
	assert.Assert(t, !strings.Contains(h.screen(), ".hidden"))
	h.press(".")
	h.until("hidden shown", func(Model) bool { return strings.Contains(h.screen(), ".hidden") })
	h.press(".")
	h.until("hidden gone", func(Model) bool { return !strings.Contains(h.screen(), ".hidden") })
}

func TestBrowseShowsWhatCannotBeOpened(t *testing.T) {
	h := browser(t)
	h.press("backspace")
	h.inDir("/src")
	screen := h.screen()
	assert.Assert(t, strings.Contains(screen, "link → ") && strings.Contains(screen, "dangling"), screen)
}

func TestBrowseStaysPutOnADeniedDirectory(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("permissions are not enforced here")
	}
	h := browser(t)
	h.press("backspace")
	h.inDir("/src")
	h.goTo("secret")
	h.press("enter")
	h.until("denied", func(m Model) bool { return strings.Contains(m.flash.Text, "permission denied") })
	assert.Assert(t, strings.Contains(h.m.flash.Text, "cannot open ~/secret"), h.m.flash.Text)
	h.inDir("/src") // the picker is brought back to the last directory we could read
}

func TestBrowseFastNavigationNeverShowsAnotherDirectorysFiles(t *testing.T) {
	h := browser(t)
	h.press("backspace")
	h.inDir("/src")
	h.goTo("blog")
	h.press("enter", "backspace", "enter") // answers of reads in flight, in any order; the last enter has no listing to open yet
	h.inDir("/src")
	hl := h.m.browse.pk.HighlightedPath()
	_, err := os.Lstat(hl)
	assert.NilError(t, err, "the listing belongs to %s: %s", h.m.browse.pk.CurrentDirectory, hl)
}

func TestBrowseDropsTheAnswerOfADirectoryWeLeft(t *testing.T) {
	h := browser(t)
	shop := h.real("/src/shop")
	next, _ := h.m.Update(dirMsg{gen: h.m.browse.gen - 1, path: h.real("/src/blog")})
	assert.Equal(t, next.(Model).browse.dir.Path, shop)
	next, _ = h.m.Update(pickerMsg{pgen: h.m.browse.pgen - 1})
	assert.Equal(t, next.(Model).browse.pk.CurrentDirectory, shop)
	h.press("esc")
	next, _ = h.m.Update(dirMsg{gen: h.m.browse.gen, path: h.real("/src/blog")})
	assert.Equal(t, next.(Model).browse.dir.Path, shop, "an answer after esc is dropped")
}

func TestBrowseOpensTheProjectOfADirectory(t *testing.T) {
	h := newBrowseHarness(t)
	f := h.fake
	h.press("o")
	h.inDir("/src/shop")
	h.press("backspace")
	h.inDir("/src")
	h.goTo("blog")
	h.press("enter")
	h.inDir("/src/blog")
	h.press("o") // the files Compose would pick in this directory
	h.until("opened", func(m Model) bool { return m.hasProject && m.project.Name == "blog" })
	assert.DeepEqual(t, f.Opened(), []cc.OpenTarget{{Dir: h.real("/src/blog")}})
	assert.DeepEqual(t, h.m.stack, []viewID{viewProjects, viewServices})
	assert.Assert(t, strings.Contains(h.screen(), "docker compose --project-directory ~/blog"), h.screen())
	h.press("esc")
	assert.Assert(t, strings.Contains(h.screen(), "blog (opened)"), h.screen())
	assert.Equal(t, h.m.projectRows()[h.m.projCur.Row].Stack.Name, "blog", "the cursor stays on the project that was opened")
}

func TestBrowseEnterOnTheDefaultComposeFileOpensTheDirectory(t *testing.T) {
	h := newBrowseHarness(t)
	h.press("o")
	h.inDir("/src/shop")
	h.goTo("compose.yaml")
	h.press("enter")
	h.until("opened", func(m Model) bool { return m.hasProject })
	assert.DeepEqual(t, h.fake.Opened(), []cc.OpenTarget{{Dir: h.real("/src/shop")}})
}

func TestBrowseOpensAnExplicitFile(t *testing.T) {
	h := newBrowseHarness(t)
	h.press("o")
	h.inDir("/src/shop")
	h.press("backspace")
	h.inDir("/src")
	h.goTo("blog")
	h.press("enter")
	h.inDir("/src/blog")
	h.goTo("custom.yaml")
	h.press("enter")
	h.until("opened", func(m Model) bool { return m.hasProject && m.project.Name == "blog" })
	file := h.real("/src/blog/custom.yaml")
	assert.DeepEqual(t, h.fake.Opened(), []cc.OpenTarget{{Dir: h.real("/src/blog"), Files: []string{file}}})
	assert.Assert(t, strings.Contains(h.screen(), "docker compose -f ~/blog/custom.yaml"), h.screen())
}

func TestBrowseNonDefaultComposeFileOpensThatFileOnly(t *testing.T) {
	h := newBrowseHarness(t)
	h.press("o")
	h.inDir("/src/shop")
	h.press("backspace")
	h.inDir("/src")
	h.goTo("blog")
	h.press("enter")
	h.inDir("/src/blog")
	h.goTo("docker-compose.yml")
	h.press("enter")
	h.until("opened", func(m Model) bool { return m.hasProject && m.project.Name == "blog" })
	assert.DeepEqual(t, h.fake.Opened(), []cc.OpenTarget{{Dir: h.real("/src/blog"), Files: []string{h.real("/src/blog/docker-compose.yml")}}})
}

func TestBrowseOtherFilesCannotBeOpened(t *testing.T) {
	h := newBrowseHarness(t)
	h.press("o")
	h.inDir("/src/shop")
	h.press("backspace")
	h.inDir("/src")
	h.goTo("blog")
	h.press("enter")
	h.inDir("/src/blog")
	h.goTo("notes.txt")
	h.press("enter")
	assert.Assert(t, strings.Contains(h.m.flash.Text, "notes.txt is not a YAML file"), h.m.flash.Text)
	assert.Equal(t, h.m.view(), viewBrowse)
	assert.Equal(t, len(h.fake.Opened()), 0)
}

func TestBrowseOpenDirWithoutComposeFile(t *testing.T) {
	h := browser(t)
	h.press("backspace")
	h.inDir("/src")
	h.press("o")
	assert.Assert(t, strings.Contains(h.m.flash.Text, "no Compose file in"), h.m.flash.Text)
	assert.Equal(t, len(h.fake.Opened()), 0)
}

func TestBrowseEmptyDirectory(t *testing.T) {
	h := browser(t)
	h.press("backspace")
	h.inDir("/src")
	h.goTo("empty")
	h.press("enter")
	h.inDir("/src/empty")
	assert.Assert(t, strings.Contains(h.screen(), "empty directory"), h.screen())
	assert.Assert(t, strings.Contains(h.screen(), "No Compose file in this directory"), h.screen())
}

func TestBrowseHugeDirectoryStaysUsable(t *testing.T) {
	h := browser(t)
	h.press("backspace")
	h.inDir("/src")
	h.goTo("big")
	h.press("enter")
	h.inDir("/src/big")
	h.press("G")
	assert.Assert(t, strings.Contains(h.screen(), "svc2299.yaml"), "the picker lists all 2300 files:\n"+h.screen())
	assert.Assert(t, h.m.browse.dir.Truncated || h.m.browse.truncated || len(h.m.browse.dir.Entries) <= cc.MaxEntries, "what compose sees stays bounded")
	assertFrame(t, h.m.View().Content, 80, 24, "huge directory")
}

func TestBrowseCursorStaysVisibleAcrossResize(t *testing.T) {
	h := browser(t)
	h.press("backspace")
	h.inDir("/src")
	h.goTo("shop")
	for _, sz := range [][2]int{{200, 50}, {80, 24}, {120, 30}, {80, 24}} {
		h.resize(sz[0], sz[1])
		assert.Assert(t, strings.Contains(h.screen(), "▸ shop"), "%v:\n%s", sz, h.screen())
		assertFrame(t, h.m.View().Content, sz[0], sz[1], "browser")
	}
}

func TestBrowseGoldens(t *testing.T) {
	for _, sz := range sizes {
		t.Run(sz.name, func(t *testing.T) {
			h := browser(t) // not /src: its symlink shows a path that depends on the temporary directory
			h.resize(sz.w, sz.h)
			if sz.w >= minWidth {
				h.until("listing", func(Model) bool { return strings.Contains(h.screen(), "compose.yaml") })
			}
			golden.Assert(t, h.screen(), "browse-"+sz.name+".golden")
		})
	}
}

func TestBrowseProjectDirectoryGolden(t *testing.T) {
	h := newBrowseHarness(t)
	h.press("o")
	h.inDir("/src/shop")
	h.press("backspace")
	h.inDir("/src")
	h.goTo("blog")
	h.press("enter")
	h.inDir("/src/blog")
	h.until("listing", func(Model) bool { return strings.Contains(h.screen(), "custom.yaml") })
	golden.Assert(t, h.screen(), "browse-blog-80x24.golden")
}

var _ = tea.KeyPressMsg{}

func TestBrowseOnlyTheSelectedRowHasTheSurface(t *testing.T) {
	h := browser(t)
	h.press("backspace")
	h.inDir("/src")
	bg := sgrBg(h.m.th.P().FocusBg)
	n := 0
	for _, l := range strings.Split(h.m.View().Content, "\n") {
		if strings.Contains(l, bg) {
			n++
		}
	}
	assert.Equal(t, n, 1, "one selected row")
}

func TestBrowseKeysWaitForTheListingAfterGoingBack(t *testing.T) {
	// the picker restores the cursor of the parent at once but still holds the child's files:
	// an open before the listing arrives must not index them (it used to crash the picker)
	h := browser(t)
	h.press("backspace")
	h.inDir("/src")
	h.goTo("shop")
	h.press("enter")
	h.inDir("/src/shop")
	h.press("backspace", "enter", "l", "right") // no message delivered in between
	h.inDir("/src")
	assert.Equal(t, h.m.browse.pk.CurrentDirectory, h.real("/src"), "the early opens are ignored")
}

func TestBrowseHiddenToggleWhileReadingKeepsTheTwoInStep(t *testing.T) {
	h := browser(t)
	h.press("backspace")
	h.inDir("/src")
	h.goTo("blog")
	h.press("enter", ".") // the read of blog is still on its way
	h.inDir("/src/blog")
	assert.Equal(t, h.m.browse.dir.Path, h.m.browse.pk.CurrentDirectory, "what compose sees is the directory on screen")
	h.press("o")
	h.until("opened", func(m Model) bool { return m.hasProject })
	assert.DeepEqual(t, h.fake.Opened(), []cc.OpenTarget{{Dir: h.real("/src/blog")}})
}

func TestBrowseOpenDirWaitsForTheDirectoryOnScreen(t *testing.T) {
	h := browser(t)
	h.press("backspace")
	h.inDir("/src")
	h.goTo("blog")
	h.press("enter", "o") // blog is not read yet: o must not open /src
	assert.Equal(t, len(h.fake.Opened()), 0)
	assert.Assert(t, strings.Contains(h.m.flash.Text, "still reading"), h.m.flash.Text)
}

func TestBrowseDoesNotLoopWhenTheLastReadableDirectoryVanishes(t *testing.T) {
	h := browser(t)
	assert.NilError(t, os.Chmod(h.real("/src/secret"), 0o755))
	assert.NilError(t, os.RemoveAll(h.real("/src"))) // the start directory and the home directory are gone
	h.press("~")
	h.until("settled", func(m Model) bool {
		return !m.browse.loading && m.browse.dir.Path != "" && m.browse.dir.Path == m.browse.pk.CurrentDirectory
	})
	assert.Equal(t, h.m.browse.dir.Path, h.root, "it climbs to the first directory that can be read")
	assert.Assert(t, h.fake.ReadDirCalls() < 20, "%d reads", h.fake.ReadDirCalls())
}

func TestBrowseCursorStaysVisibleWhenTheScreenShrinks(t *testing.T) {
	h := browser(t)
	h.press("backspace")
	h.inDir("/src")
	h.goTo("big")
	h.press("enter")
	h.inDir("/src/big")
	h.resize(200, 50)
	h.press("G")
	assert.Assert(t, strings.Contains(h.screen(), "▸ svc2299.yaml"), h.screen())
	h.resize(80, 24)
	assert.Assert(t, strings.Contains(h.screen(), "▸ svc2299.yaml"), "the cursor is still on screen after a shrink:\n"+h.screen())
	h.press("k")
	assert.Assert(t, strings.Contains(h.screen(), "▸ svc2298.yaml"), h.screen())
}

func TestBrowseCursorIsClampedWhenTheListingGetsShorter(t *testing.T) {
	h := browser(t)
	h.press("backspace")
	h.inDir("/src")
	h.goTo("blog")
	h.press("enter")
	h.inDir("/src/blog")
	h.press(".")
	h.until("hidden shown", func(Model) bool { return strings.Contains(h.screen(), ".hidden") })
	h.press("G")
	h.press(".")
	h.until("hidden gone", func(Model) bool {
		return !strings.Contains(h.screen(), ".hidden") && h.m.browse.pk.HighlightedPath() != ""
	})
	assert.Assert(t, strings.Contains(h.screen(), "▸ "), "a row has the cursor:\n"+h.screen())
}
