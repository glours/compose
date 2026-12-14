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

package composeclient

import (
	"path/filepath"
	"slices"
	"strings"
)

// ComposeFileNames and OverrideFileNames are the names `docker compose` looks
// for in a directory, in order of preference (compose-go's cli.DefaultFileNames
// and DefaultOverrideFileNames; the sdk package tests that they still match).
var (
	ComposeFileNames  = []string{"compose.yaml", "compose.yml", "docker-compose.yml", "docker-compose.yaml"}
	OverrideFileNames = []string{"compose.override.yml", "compose.override.yaml", "docker-compose.override.yml", "docker-compose.override.yaml"}
)

const (
	// MaxScan bounds the entries read from one directory.
	MaxScan = 20000
	// MaxEntries bounds the entries kept for display.
	MaxEntries = 2000
)

// RawEntry is a directory entry as the file system reports it.
type RawEntry struct {
	Name string
	// IsDir is true for directories and for symlinks that lead to one.
	IsDir   bool
	Symlink bool
	// Broken is a symlink whose target does not exist.
	Broken bool
}

// EntryKind classifies what the browser shows.
type EntryKind int

// The kinds of entry, in display order.
const (
	EntryDir EntryKind = iota
	EntryCompose
	EntryOverride
	EntryYAML
)

// DirEntry is a line of the browser.
type DirEntry struct {
	Name    string
	Kind    EntryKind
	Symlink bool
	Broken  bool
}

// Dir is a directory as the browser presents it.
type Dir struct {
	Path string
	// Parent is empty at a file system root.
	Parent  string
	Entries []DirEntry
	// Project holds the files `docker compose` would pick in this directory:
	// the first compose file and the first override. Empty means it is not a project directory.
	Project []string
	// Ignored are the other candidates the CLI would warn about.
	Ignored   []string
	HasDotEnv bool
	// Truncated means the directory has more entries than were read or kept.
	Truncated bool
}

// OpenTarget is what the user chose to open.
type OpenTarget struct {
	Dir string
	// Files are explicit compose files; empty means the default discovery in Dir.
	Files []string
}

// CLI renders the command line equivalent to opening the target; short may
// shorten the paths for display (nil keeps them).
func (t OpenTarget) CLI(short func(string) string) string {
	if short == nil {
		short = func(s string) string { return s }
	}
	if len(t.Files) == 0 {
		return "docker compose --project-directory " + short(t.Dir)
	}
	parts := []string{"docker compose"}
	for _, f := range t.Files {
		parts = append(parts, "-f", short(f))
	}
	return strings.Join(parts, " ")
}

// BuildDir turns raw entries into what the browser shows. It is pure: the file
// system is read by ComposeClient.ReadDir.
func BuildDir(path string, raw []RawEntry, showHidden, truncated bool) Dir {
	d := Dir{Path: path, Truncated: truncated}
	if parent := filepath.Dir(path); parent != path {
		d.Parent = parent
	}
	present := map[string]bool{}
	for _, e := range raw {
		if !e.IsDir {
			present[e.Name] = true
		}
		if e.Name == ".env" && !e.IsDir {
			d.HasDotEnv = true
		}
	}
	d.Project, d.Ignored = candidates(path, present)
	for _, e := range raw {
		if !showHidden && strings.HasPrefix(e.Name, ".") {
			continue
		}
		kind, ok := classify(e)
		if !ok {
			continue
		}
		d.Entries = append(d.Entries, DirEntry{Name: e.Name, Kind: kind, Symlink: e.Symlink, Broken: e.Broken})
	}
	slices.SortFunc(d.Entries, func(a, b DirEntry) int {
		if a.Kind != b.Kind {
			return int(a.Kind) - int(b.Kind)
		}
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	if len(d.Entries) > MaxEntries {
		d.Entries, d.Truncated = d.Entries[:MaxEntries], true
	}
	return d
}

func candidates(dir string, present map[string]bool) (project, ignored []string) {
	for _, names := range [][]string{ComposeFileNames, OverrideFileNames} {
		first := true
		for _, n := range names {
			switch {
			case !present[n]:
			case first:
				project, first = append(project, filepath.Join(dir, n)), false
			default:
				ignored = append(ignored, n)
			}
		}
	}
	return project, ignored
}

func classify(e RawEntry) (EntryKind, bool) {
	switch {
	case e.IsDir || e.Broken:
		return EntryDir, true
	case slices.Contains(ComposeFileNames, e.Name):
		return EntryCompose, true
	case slices.Contains(OverrideFileNames, e.Name):
		return EntryOverride, true
	case strings.HasSuffix(e.Name, ".yml"), strings.HasSuffix(e.Name, ".yaml"):
		return EntryYAML, true
	}
	return 0, false
}
