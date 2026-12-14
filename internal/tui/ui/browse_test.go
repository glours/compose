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
	"strings"
	"testing"

	"gotest.tools/v3/assert"
	"gotest.tools/v3/golden"

	cc "github.com/docker/compose/v5/internal/tui/composeclient"
	"github.com/docker/compose/v5/internal/tui/composeclient/fake"
)

func browseOpts(o *Options) { o.Home, o.StartDir = "/src", "/src/shop" }

func (h *harness) inDir(path string) {
	h.t.Helper()
	h.until("in "+path, func(m Model) bool { return m.view() == viewBrowse && !m.browse.loading && m.browse.dir.Path == path })
}

// goTo moves the cursor onto the entry called name.
func (h *harness) goTo(name string) {
	h.t.Helper()
	h.press("g")
	for range 3000 {
		rows := h.m.browse.rows()
		if h.m.browse.cur.Row < len(rows) && rows[h.m.browse.cur.Row].Entry.Name == name {
			return
		}
		h.press("j")
	}
	h.t.Fatalf("no entry %q in %s", name, h.m.browse.dir.Path)
}

// browser opens the browser on the fake tree.
func browser(t *testing.T) *harness {
	t.Helper()
	h := newHarness(t, fake.New(), browseOpts)
	h.listLoaded()
	h.press("o")
	h.inDir("/src/shop")
	return h
}

func TestBrowseOpensOnTheWorkingDirectory(t *testing.T) {
	h := browser(t)
	screen := h.screen()
	assert.Assert(t, strings.Contains(screen, "open(~/shop)[3]"), screen)
	assert.Assert(t, strings.Contains(screen, "▶ open this directory"), screen)
	assert.Assert(t, strings.Contains(screen, "compose.yaml · .env"), screen)
	assert.Assert(t, h.m.browse.rows()[h.m.browse.cur.Row].This, "the directory of a project is preselected")
	assert.Assert(t, strings.Contains(screen, "⌫  up"), "the footer says how to go up:\n"+screen)
}

func TestBrowseGoesUpAndPreselectsTheDirectoryWeCameFrom(t *testing.T) {
	h := browser(t)
	h.press("backspace")
	h.inDir("/src")
	rows := h.m.browse.rows()
	assert.Equal(t, rows[h.m.browse.cur.Row].Entry.Name, "shop")
	h.press("left")
	h.inDir("/")
	assert.Equal(t, h.m.browse.dir.Parent, "")
	h.press("backspace") // at the root: nothing happens
	assert.Equal(t, h.m.browse.dir.Path, "/")
}

func TestBrowseHiddenToggleNeedsNoRead(t *testing.T) {
	f := fake.New()
	h := newHarness(t, f, browseOpts)
	h.listLoaded()
	h.press("o")
	h.inDir("/src/shop")
	h.press("backspace")
	h.inDir("/src")
	h.goTo("blog")
	h.press("enter")
	h.inDir("/src/blog")
	assert.Assert(t, !strings.Contains(h.screen(), ".hidden/"))
	reads := f.ReadDirCalls()
	h.press(".")
	assert.Assert(t, strings.Contains(h.screen(), ".hidden/"), h.screen())
	assert.Equal(t, f.ReadDirCalls(), reads)
	h.press(".")
	assert.Assert(t, !strings.Contains(h.screen(), ".hidden/"))
}

func TestBrowseShowsWhatCannotBeOpenedAndStaysPut(t *testing.T) {
	h := browser(t)
	h.press("backspace")
	h.inDir("/src")
	screen := h.screen()
	assert.Assert(t, strings.Contains(screen, "link@") && strings.Contains(screen, "dangling/") && strings.Contains(screen, "broken link"), screen)
	h.goTo("secret")
	h.press("enter")
	h.until("denied", func(m Model) bool { return strings.Contains(m.flash.Text, "permission denied") })
	assert.Assert(t, strings.Contains(h.m.flash.Text, "cannot open ~/secret"), h.m.flash.Text)
	assert.Equal(t, h.m.browse.dir.Path, "/src", "we stay where we were")
}

func TestBrowseDropsTheAnswerOfADirectoryWeLeft(t *testing.T) {
	h := browser(t)
	next, _ := h.m.Update(dirMsg{gen: h.m.browse.gen - 1, path: "/src/blog"})
	assert.Equal(t, next.(Model).browse.dir.Path, "/src/shop")
	h.press("esc")
	next, _ = h.m.Update(dirMsg{gen: h.m.browse.gen, path: "/src/blog"})
	assert.Equal(t, next.(Model).browse.dir.Path, "/src/shop", "an answer after esc is dropped")
}

func TestBrowseOpensTheProjectOfADirectory(t *testing.T) {
	f := fake.New()
	h := newHarness(t, f, browseOpts)
	h.listLoaded()
	h.press("o")
	h.inDir("/src/shop")
	h.press("backspace")
	h.inDir("/src")
	h.goTo("blog")
	h.press("enter")
	h.inDir("/src/blog")
	h.press("enter") // the "open this directory" row
	h.until("opened", func(m Model) bool { return m.hasProject && m.project.Name == "blog" })
	assert.DeepEqual(t, f.Opened(), []cc.OpenTarget{{Dir: "/src/blog"}})
	assert.DeepEqual(t, h.m.stack, []viewID{viewProjects, viewServices})
	assert.Assert(t, strings.Contains(h.screen(), "docker compose --project-directory ~/blog"), h.screen())
	h.press("esc")
	assert.Assert(t, strings.Contains(h.screen(), "blog (opened)"), h.screen())
	assert.Equal(t, h.m.projectRows()[h.m.projCur.Row].Stack.Name, "blog", "the cursor stays on the project that was opened")
}

func TestBrowseOpensAnExplicitFile(t *testing.T) {
	f := fake.New()
	h := newHarness(t, f, browseOpts)
	h.listLoaded()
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
	assert.DeepEqual(t, f.Opened(), []cc.OpenTarget{{Dir: "/src/blog", Files: []string{"/src/blog/custom.yaml"}}})
	assert.Assert(t, strings.Contains(h.screen(), "docker compose -f ~/blog/custom.yaml"), h.screen())
}

func TestBrowseEmptyDirectoryHasNothingToOpen(t *testing.T) {
	h := browser(t)
	h.press("backspace")
	h.inDir("/src")
	h.goTo("empty")
	h.press("enter")
	h.inDir("/src/empty")
	assert.Equal(t, len(h.m.browse.rows()), 0)
	assert.Assert(t, strings.Contains(h.screen(), "empty directory"), h.screen())
}

func TestBrowseHomeAndBack(t *testing.T) {
	h := browser(t)
	h.press("~")
	h.inDir("/src")
	h.press("esc")
	assert.Equal(t, h.m.view(), viewProjects)
	assert.Assert(t, !strings.Contains(h.screen(), "open this directory"))
}

func TestBrowseFromServicesStartsInTheProjectDirectory(t *testing.T) {
	h := newHarness(t, fake.New(), func(o *Options) { o.Home, o.StartDir = "/src", "/src/elsewhere" })
	h.loaded()
	h.press("o")
	h.inDir("/src/shop")
	h.press("esc")
	assert.Equal(t, h.m.view(), viewServices)
}

func TestBrowseClimbsWhenTheStartDirectoryIsGone(t *testing.T) {
	f := fake.New()
	f.SetProjectErr(cc.ErrNoProject)
	h := newHarness(t, f, func(o *Options) { o.Home, o.StartDir = "/src", "/src/secret/gone" })
	h.listLoaded()
	h.press("o")
	h.inDir("/src")
}

func TestBrowseWorksInReadOnlyMode(t *testing.T) {
	f := fake.New()
	h := newHarness(t, f, func(o *Options) { browseOpts(o); o.ReadOnly = true })
	h.listLoaded()
	h.press("o")
	h.inDir("/src/shop")
	h.press("enter")
	h.until("opened", func(m Model) bool { return m.hasProject && m.project.Name == "shop" })
	assert.Equal(t, len(f.Opened()), 1)
}

func TestBrowseBigDirectoryIsCut(t *testing.T) {
	h := browser(t)
	h.press("backspace")
	h.inDir("/src")
	h.goTo("big")
	h.press("enter")
	h.inDir("/src/big")
	assert.Equal(t, len(h.m.browse.dir.Entries), cc.MaxEntries)
	assert.Assert(t, strings.Contains(h.screen(), "list cut at 2000 entries"), h.screen())
	h.press("G")
	assert.Assert(t, strings.Contains(h.screen(), "svc"), h.screen())
}

func TestBrowseGoldens(t *testing.T) {
	for _, sz := range sizes {
		t.Run(sz.name, func(t *testing.T) {
			h := browser(t)
			h.press("backspace")
			h.inDir("/src")
			h.resize(sz.w, sz.h)
			golden.Assert(t, h.screen(), "browse-"+sz.name+".golden")
		})
	}
}

func TestBrowseProjectDirectoryGolden(t *testing.T) {
	h := newHarness(t, fake.New(), browseOpts)
	h.listLoaded()
	h.press("o")
	h.inDir("/src/shop")
	h.press("backspace")
	h.inDir("/src")
	h.goTo("blog")
	h.press("enter")
	h.inDir("/src/blog")
	golden.Assert(t, h.screen(), "browse-blog-80x24.golden")
}

func TestBrowseReopenedBrowserIgnoresTheAnswerOfTheFirstOne(t *testing.T) {
	h := browser(t)
	first := h.m.browse.gen
	h.press("esc")
	h.press("o")
	h.inDir("/src/shop")
	assert.Assert(t, h.m.browse.gen > first, "the numbering survives the reopening")
	next, _ := h.m.Update(dirMsg{gen: first, path: "/src/blog"})
	assert.Equal(t, next.(Model).browse.dir.Path, "/src/shop")
	next, _ = h.m.Update(dirMsg{gen: h.m.browse.gen, path: "/src/blog"})
	assert.Equal(t, next.(Model).browse.dir.Path, "/src/shop", "an answer for another directory than the one asked is dropped")
}

func TestBrowseLateOpenAnswerDoesNotHijackNavigation(t *testing.T) {
	h := browser(t)
	h.press("enter") // opens shop: the request is in flight
	seq := h.m.openSeq
	h.press("esc") // the user changes their mind
	assert.Equal(t, h.m.view(), viewProjects)
	next, _ := h.m.Update(pathOpenedMsg{seq: seq, project: cc.Project{Name: "late"}})
	assert.Equal(t, next.(Model).view(), viewProjects)
	assert.Assert(t, !next.(Model).hasProject || next.(Model).project.Name != "late")
}

func TestBrowseNonDefaultComposeFileOpensThatFileOnly(t *testing.T) {
	f := fake.New()
	h := newHarness(t, f, browseOpts)
	h.listLoaded()
	h.press("o")
	h.inDir("/src/shop")
	h.press("backspace")
	h.inDir("/src")
	h.goTo("blog")
	h.press("enter")
	h.inDir("/src/blog")
	assert.Assert(t, strings.Contains(h.screen(), "not the default"), h.screen())
	h.goTo("docker-compose.yml")
	h.press("enter")
	h.until("opened", func(m Model) bool { return m.hasProject && m.project.Name == "blog" })
	assert.DeepEqual(t, f.Opened(), []cc.OpenTarget{{Dir: "/src/blog", Files: []string{"/src/blog/docker-compose.yml"}}})
}

func TestBrowseEscClearsThePendingOpeningFlash(t *testing.T) {
	h := browser(t)
	h.press("enter")
	assert.Assert(t, strings.HasPrefix(h.m.flash.Text, "opening "), h.m.flash.Text)
	h.press("esc")
	assert.Equal(t, h.m.flash.Text, "")
}
