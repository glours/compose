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
	"fmt"
	"slices"
	"strings"
)

// CoverageMarkdown renders the matrix of verbs.go as docs/tui/COVERAGE.md.
func CoverageMarkdown() string {
	verbs := slices.Clone(Verbs)
	slices.SortFunc(verbs, func(a, b Verb) int { return strings.Compare(a.Path, b.Path) })

	var sb strings.Builder
	sb.WriteString("# Compose CLI coverage of the Deck\n\n")
	sb.WriteString("<!-- Generated from internal/tui/client/verbs_table.go by TestCoverageDoc: do not edit.\n")
	sb.WriteString("     Regenerate with: TUI_UPDATE_DOCS=1 go test ./internal/tui/client -run TestCoverageDoc -->\n\n")
	sb.WriteString("Every command and every non-hidden flag of the `docker compose` CLI, with how the Deck runs it.\n")
	sb.WriteString("`cmd/compose/tui_test.go` walks the real command tree and fails when a command or a flag is\n")
	sb.WriteString("missing here, so this matrix follows Compose.\n\n")
	sb.WriteString("* **via**: `sdk` = the public Compose SDK (native progress and results); `cli` = the `docker compose`\n")
	sb.WriteString("  binary run in the background and captured (no SDK call, or the CLI preprocesses what we would copy);\n")
	sb.WriteString("  `handoff` = the TUI suspends and the binary runs on the real terminal (interactive); `n/a` = no sense in a TUI.\n")
	sb.WriteString("* **status**: `covered`, `partial` (the verb runs, some flags do not yet), `todo`, `n/a` (justified).\n")
	sb.WriteString("* The exact command line is shown by the Deck before anything runs (palette, forms, dialogs, activity).\n\n")

	vTodo, fTodo := Todo()
	counts := map[string]int{}
	flagCounts := map[FlagStatus]int{}
	for _, v := range verbs {
		counts[v.Status()]++
		for _, f := range v.Flags {
			flagCounts[v.FlagStatus(f.Name)]++
		}
	}
	fmt.Fprintf(&sb, "**Summary**: %d commands: %d covered, %d partial, %d todo, %d n/a. %d flags: %d covered, %d todo, %d n/a.\n\n",
		len(verbs), counts["covered"], counts["partial"], vTodo, counts["n/a"],
		flagCounts[FlagCovered]+flagCounts[FlagTodo]+flagCounts[FlagNotApp], flagCounts[FlagCovered], fTodo, flagCounts[FlagNotApp])

	sb.WriteString("## Commands\n\n| command | status | via | key | journey | exact command line | note |\n|---|---|---|---|---|---|---|\n")
	for _, v := range verbs {
		path := "docker compose " + v.Path
		if v.Path == "" {
			path = "docker compose (global flags)"
		}
		fmt.Fprintf(&sb, "| `%s` | %s | %s | %s | %s | %s | %s |\n", strings.TrimSpace(path), v.Status(), v.Via, code(v.Key), v.Journey, code(v.CLI), v.Note)
	}
	sb.WriteString("\nNot commands of the project: ")
	var names []string
	for n := range NotCommands {
		names = append(names, n)
	}
	slices.Sort(names)
	for i, n := range names {
		if i > 0 {
			sb.WriteString("; ")
		}
		fmt.Fprintf(&sb, "`%s` (%s)", n, NotCommands[n])
	}
	sb.WriteString(".\n\n## Flags\n")
	for _, v := range verbs {
		if len(v.Flags) == 0 {
			continue
		}
		title := "docker compose " + v.Path
		if v.Path == "" {
			title = "global flags"
		}
		fmt.Fprintf(&sb, "\n### %s\n\n| flag | kind | status | via | note |\n|---|---|---|---|---|\n", strings.TrimSpace(title))
		flags := slices.Clone(v.Flags)
		slices.SortFunc(flags, func(a, b FlagSpec) int { return strings.Compare(a.Name, b.Name) })
		for _, f := range flags {
			kind := string(f.Kind)
			if f.Kind == Choice {
				kind += " " + strings.Join(f.Choices, "/")
			}
			note := v.FlagNA[f.Name]
			switch f.Danger {
			case DangerCaution:
				note = strings.TrimSpace("asks to confirm. " + note)
			case DangerData:
				note = strings.TrimSpace("destroys data: red form, armed delay. " + note)
			case DangerNone:
			}
			fmt.Fprintf(&sb, "| `--%s` | %s | %s | %s | %s |\n", f.Name, kind, v.FlagStatus(f.Name), v.ViaOf(f.Name), note)
		}
	}
	return sb.String()
}

func code(s string) string {
	if s == "" {
		return ""
	}
	return "`" + strings.ReplaceAll(s, "|", "\\|") + "`"
}
