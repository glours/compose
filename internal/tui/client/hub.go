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

package client

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Hub gives access to the projects of the engine and to the file system,
// before any project is open: it is what `docker compose tui` shows when run
// outside a Compose project, and what `P` shows from a dashboard.
type Hub interface {
	// List returns the projects known to the engine.
	List(ctx context.Context) ([]ProjectInfo, error)
	// Open builds the client of a project.
	Open(ctx context.Context, t Target) (Client, error)
	// Browse lists a directory for the file browser.
	Browse(ctx context.Context, dir string) (Listing, error)
	// Discover returns the Compose file of dir, if there is one.
	Discover(ctx context.Context, dir string) (Target, bool)
	// Cwd is the directory the browser starts in.
	Cwd() string
}

// ProjectInfo is a project listed by the engine.
type ProjectInfo struct {
	Name        string
	Status      string // e.g. "running(3), exited(1)"
	ConfigFiles []string
}

// Target designates a project to open: by its compose files, by its name
// (label-only), or both.
type Target struct {
	Name        string
	ConfigFiles []string
	WorkingDir  string
}

// Entry is one line of the file browser.
type Entry struct {
	Name      string
	IsDir     bool
	IsCompose bool // a Compose file
}

// Listing is a directory for the file browser.
type Listing struct {
	Dir     string
	Entries []Entry // directories first, then Compose files
}

// ComposeFileNames are the names Compose looks for, in order of preference.
var ComposeFileNames = []string{"compose.yaml", "compose.yml", "docker-compose.yml", "docker-compose.yaml"}

// IsComposeFile reports whether name looks like a Compose file: one of the
// default names, or an override such as compose.override.yaml or
// docker-compose.prod.yml.
func IsComposeFile(name string) bool {
	ext := filepath.Ext(name)
	if ext != ".yaml" && ext != ".yml" {
		return false
	}
	base := strings.TrimSuffix(name, ext)
	return base == "compose" || base == "docker-compose" ||
		strings.HasPrefix(base, "compose.") || strings.HasPrefix(base, "docker-compose.")
}

// LocalFS implements the file-system half of a Hub on the local disk.
type LocalFS struct{}

// Browse lists dir: sub-directories (hidden ones excluded) and Compose files.
func (LocalFS) Browse(_ context.Context, dir string) (Listing, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return Listing{}, err
	}
	des, err := os.ReadDir(abs)
	if err != nil {
		return Listing{Dir: abs}, err
	}
	l := Listing{Dir: abs}
	for _, de := range des {
		name := de.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		isDir := de.IsDir()
		if !isDir && de.Type()&os.ModeSymlink != 0 { // a link to a directory
			if st, err := os.Stat(filepath.Join(abs, name)); err == nil && st.IsDir() {
				isDir = true
			}
		}
		switch {
		case isDir:
			l.Entries = append(l.Entries, Entry{Name: name, IsDir: true})
		case IsComposeFile(name):
			l.Entries = append(l.Entries, Entry{Name: name, IsCompose: true})
		}
	}
	sort.SliceStable(l.Entries, func(i, j int) bool {
		a, b := l.Entries[i], l.Entries[j]
		if a.IsDir != b.IsDir {
			return a.IsDir
		}
		return a.Name < b.Name
	})
	return l, nil
}

// Discover finds the default Compose file of dir.
func (LocalFS) Discover(_ context.Context, dir string) (Target, bool) {
	for _, n := range ComposeFileNames {
		p := filepath.Join(dir, n)
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return Target{ConfigFiles: []string{p}, WorkingDir: dir}, true
		}
	}
	return Target{}, false
}
