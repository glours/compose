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
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/docker/compose/v5/internal/tui/ui/theme"
)

// homeRel shortens a path under home to ~/…; "/Users/glours2" is not under "/Users/glours".
func homeRel(p, home string) string {
	if home == "" {
		return p
	}
	eq := func(a, b string) bool { return a == b || (runtime.GOOS == "windows" && strings.EqualFold(a, b)) }
	sep := string(filepath.Separator)
	hl := len(home)
	switch {
	case eq(p, home):
		return "~"
	case len(p) > hl && strings.HasSuffix(home, sep) && eq(p[:hl], home):
		return "~" + sep + p[hl:]
	case len(p) > hl && eq(p[:hl], home) && p[hl] == filepath.Separator:
		return "~" + p[hl:]
	}
	return p
}

// splitFiles splits compose files in their common directory (shortened with ~)
// and the names relative to it.
func splitFiles(files []string, home string) (dir string, names []string) {
	if len(files) == 0 {
		return "", nil
	}
	common := strings.Split(filepath.Dir(files[0]), string(filepath.Separator))
	for _, f := range files[1:] {
		parts := strings.Split(filepath.Dir(f), string(filepath.Separator))
		n := 0
		for n < len(common) && n < len(parts) && common[n] == parts[n] {
			n++
		}
		common = common[:n]
	}
	dir = strings.Join(common, string(filepath.Separator))
	if dir == "" && len(common) == 1 {
		dir = string(filepath.Separator)
	}
	for _, f := range files {
		rel, err := filepath.Rel(dir, f)
		if err != nil {
			rel = f
		}
		names = append(names, rel)
	}
	return homeRel(dir, home), names
}

// filesSummary lists the file names, or the first one and a count when they do not fit.
func filesSummary(names []string, width int) string {
	if len(names) == 0 {
		return "-"
	}
	all := strings.Join(names, ", ")
	if ansi.StringWidth(all) <= width || len(names) == 1 {
		return all
	}
	return names[0] + " +" + strconv.Itoa(len(names)-1)
}

// ellipsizePath cuts the middle of a path to fit width, keeping the head and as
// many trailing elements as fit.
func ellipsizePath(p string, width int) string {
	if ansi.StringWidth(p) <= width {
		return p
	}
	sep := string(filepath.Separator)
	elems := strings.Split(p, sep)
	head := elems[0]
	if head == "" {
		head = sep // absolute path
	} else {
		head += sep
	}
	for k := 1; k < len(elems)-1; k++ {
		if cand := head + "…" + sep + strings.Join(elems[k:], sep); ansi.StringWidth(cand) <= width {
			return cand
		}
	}
	return ansi.TruncateLeft(p, ansi.StringWidth(p)-width+1, "…")
}

var stateCount = regexp.MustCompile(`([a-z]+)\((\d+)\)`)

// stackState reads the status the SDK formats as "running(2), exited(1)".
func stackState(status string) (theme.Kind, string) {
	if status == "" {
		return theme.NotCreated, "not created"
	}
	matches := stateCount.FindAllStringSubmatch(status, -1)
	if len(matches) == 0 {
		return theme.Stopped, status
	}
	counts := map[string]string{}
	var parts []string
	for _, m := range matches {
		counts[m[1]] = m[2]
		parts = append(parts, m[1]+" "+m[2])
	}
	text := strings.Join(parts, " · ")
	switch _, running := counts["running"]; {
	case counts["restarting"] != "":
		return theme.Restarting, text
	case running && len(counts) == 1:
		return theme.Running, text
	case running:
		return theme.Starting, text // partly running
	case counts["paused"] != "" && len(counts) == 1:
		return theme.Paused, text
	default:
		return theme.Stopped, text
	}
}
