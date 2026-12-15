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

package catalog

import (
	"fmt"
	"strings"
)

// Symbol is the one-character form of a status.
func (s Status) Symbol() string {
	switch s {
	case Covered:
		return "✔"
	case Partial:
		return "◐"
	case Planned:
		return "○"
	case NotApplicable:
		return "—"
	default:
		return "·"
	}
}

func (s Status) String() string {
	switch s {
	case Covered:
		return "covered"
	case Partial:
		return "partial"
	case Planned:
		return "planned"
	case NotApplicable:
		return "n/a"
	default:
		return "inherit"
	}
}

// Markdown renders the matrix: a summary, then one table per command.
func Markdown() string {
	var b strings.Builder
	b.WriteString("### Summary\n\n")
	b.WriteString("| Command | Status | Mechanism | Where | Flags ✔ | ◐ | ○ | — |\n|---|---|---|---|--:|--:|--:|--:|\n")
	var total [5]int
	for _, c := range Commands {
		n := c.Counts()
		for s, k := range n {
			total[s] += k
		}
		fmt.Fprintf(&b, "| [`%s`](#%s) | %s %s | %s | %s | %d | %d | %d | %d |\n",
			c.ID, anchor(c.ID), c.Effective().Symbol(), c.Effective(), c.Mech, cell(c.Where, c.Status), n[Covered], n[Partial], n[Planned], n[NotApplicable])
	}
	fmt.Fprintf(&b, "| **%d commands** | | | | **%d** | **%d** | **%d** | **%d** |\n\n", len(Commands), total[Covered], total[Partial], total[Planned], total[NotApplicable])
	b.WriteString("✔ covered · ◐ partial · ○ planned (iteration) · — not applicable in a TUI (the classic command is named)\n\n")
	for _, c := range Commands {
		title := "docker compose " + c.ID
		if c.ID == "(global)" {
			title = "Global flags"
		}
		fmt.Fprintf(&b, "### %s\n\n", title)
		fmt.Fprintf(&b, "%s **%s**", c.Effective().Symbol(), c.Effective())
		if c.Status == Planned {
			fmt.Fprintf(&b, " (%s)", c.Iter)
		}
		fmt.Fprintf(&b, " · mechanism `%s` · scope %s · risk %s", c.Mech, c.Scope, riskName(c.Risk))
		if c.Where != "" {
			fmt.Fprintf(&b, " · %s", cell(c.Where, c.Status))
		}
		if c.Journey != "" {
			fmt.Fprintf(&b, " · journey %s", c.Journey)
		}
		fmt.Fprintf(&b, "\n\nCLI shown: `%s`", c.CLI)
		if c.Note != "" {
			fmt.Fprintf(&b, "\n\n%s", c.Note)
		}
		b.WriteString("\n\n")
		if len(c.Flags) == 0 {
			continue
		}
		b.WriteString("| Flag | Type | Status | Note |\n|---|---|---|---|\n")
		for _, f := range c.Flags {
			s := c.FlagStatus(f)
			st := s.Symbol()
			note := f.Note
			if s == Planned {
				st += " " + firstNonEmpty(f.Iter, c.Iter)
			}
			if f.Destructive {
				note = strings.TrimSpace("destructive (red). " + note)
			}
			fmt.Fprintf(&b, "| `%s` | %s | %s | %s |\n", flagName(f), kindName(f), st, strings.ReplaceAll(note, "|", "\\|"))
		}
		b.WriteString("\n")
	}
	return b.String()
}

func cell(where string, s Status) string {
	if where == "" {
		return ""
	}
	if s == Planned {
		return "planned: " + where
	}
	return where
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func anchor(id string) string {
	if id == "(global)" {
		return "global-flags"
	}
	return strings.NewReplacer(" ", "-").Replace("docker-compose-" + id)
}

func riskName(r Risk) string {
	return [...]string{"read", "recoverable", "disruptive", "destructive"}[r]
}

func flagName(f Flag) string {
	if f.Short != "" {
		return "-" + f.Short + ", --" + f.Name
	}
	return "--" + f.Name
}

func kindName(f Flag) string {
	switch f.Kind {
	case Int:
		return "int"
	case Text:
		return "text"
	case List:
		return "list"
	case Choice:
		return strings.Join(f.Choices, "\\|")
	default:
		return "bool"
	}
}
