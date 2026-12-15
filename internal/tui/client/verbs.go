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

// This file is the inventory of the Compose CLI surface and how the Deck
// covers it. It is data only: docs/tui/COVERAGE.md is generated from it
// (see verbs_test.go) and cmd/compose/tui_test.go walks the real command tree
// to fail when a command or flag of Compose is missing here, so the matrix
// cannot drift from the CLI.

// Via says how the Deck runs a verb or a flag.
type Via string

// The ways a verb runs.
const (
	// ViaSDK goes through the public Compose SDK (pkg/api): the progress and
	// the result are native.
	ViaSDK Via = "sdk"
	// ViaCLI runs the docker compose binary in the background and captures
	// its output (gap G31: the SDK has no such call, or G35: the CLI does
	// preprocessing we would otherwise copy).
	ViaCLI Via = "cli"
	// ViaHandoff suspends the TUI and runs the binary on the real terminal
	// (tea.ExecProcess): interactive verbs (gap G30).
	ViaHandoff Via = "handoff"
	// ViaNA is a verb or flag that makes no sense in a TUI (justified).
	ViaNA Via = "n/a"
)

// Kind is the type of a flag, which decides the field of its form.
type Kind string

// Flag kinds.
const (
	Bool   Kind = "bool"
	Text   Kind = "text"
	Int    Kind = "int"
	List   Kind = "list" // repeatable
	Choice Kind = "choice"
)

// Danger ranks what a flag or a verb can destroy.
type Danger int

// Danger levels: none, caution (asks to confirm) and data (red, armed delay).
const (
	DangerNone Danger = iota
	DangerCaution
	DangerData
)

// FlagSpec is one flag of a command.
type FlagSpec struct {
	Name    string
	Kind    Kind
	Choices []string
	Danger  Danger
}

// Verb is one command of the Compose CLI.
type Verb struct {
	// Path is the command as typed after "docker compose" ("up", "bridge
	// convert"); "" is the root command, whose flags are the global ones.
	Path string
	// Via is how the Deck runs it by default.
	Via Via
	// Available is true when the Deck can run the verb today (flags aside).
	Available bool
	// Key is the key that runs it (a dashboard key or a palette letter).
	Key string
	// Letter is the accelerator of the verb in the command palette; it is the
	// dashboard key when there is one (same key, same verb).
	Letter string
	// Journey is the journey that exercises it.
	Journey string
	// CLI is the shape of the command line the Deck shows.
	CLI string
	// Danger is what the verb itself can destroy.
	Danger Danger
	// Note is a remark, or the reason of a ViaNA.
	Note string
	// Flags are the non-hidden flags of the command.
	Flags []FlagSpec
	// Done lists the flags the Deck supports today (by name).
	Done []string
	// FlagVia overrides Via for some flags.
	FlagVia map[Via][]string
	// FlagNA maps a flag to why it does not apply in a TUI.
	FlagNA map[string]string
}

// FlagStatus is the state of one flag in the matrix.
type FlagStatus string

// Flag statuses.
const (
	FlagCovered FlagStatus = "covered"
	FlagTodo    FlagStatus = "todo"
	FlagNotApp  FlagStatus = "n/a"
)

// FlagStatus tells whether the Deck supports a flag of the verb.
func (v Verb) FlagStatus(name string) FlagStatus {
	switch {
	case v.FlagNA[name] != "":
		return FlagNotApp
	case slices.Contains(v.Done, name):
		return FlagCovered
	default:
		return FlagTodo
	}
}

// ViaOf is how the Deck runs a flag.
func (v Verb) ViaOf(name string) Via {
	if v.FlagNA[name] != "" {
		return ViaNA
	}
	for via, names := range v.FlagVia {
		if slices.Contains(names, name) {
			return via
		}
	}
	return v.Via
}

// Status is the state of the whole verb: covered, partial (some flags to do),
// todo (not runnable yet) or n/a.
func (v Verb) Status() string {
	switch {
	case v.Via == ViaNA:
		return "n/a"
	case !v.Available:
		return "todo"
	}
	for _, f := range v.Flags {
		if v.FlagStatus(f.Name) == FlagTodo {
			return "partial"
		}
	}
	return "covered"
}

// FlagNames are the names of the flags, sorted.
func (v Verb) FlagNames() []string {
	out := make([]string, len(v.Flags))
	for i, f := range v.Flags {
		out[i] = f.Name
	}
	slices.Sort(out)
	return out
}

// readOnlyVerbs only read: they stay available in --read-only mode.
var readOnlyVerbs = map[string]bool{
	"alpha generate": true, "alpha viz": true, "bridge transformations list": true, "config": true, "events": true, "images": true,
	"logs": true, "ls": true, "port": true, "ps": true, "stats": true, "top": true, "version": true, "volumes": true,
}

// Mutates reports whether running the verb can change the project or the
// engine: --read-only hides it.
func (v Verb) Mutates() bool { return !readOnlyVerbs[v.Path] }

// Find returns the verb of a command path.
func Find(path string) (Verb, bool) {
	for _, v := range Verbs {
		if v.Path == path {
			return v, true
		}
	}
	return Verb{}, false
}

// Todo counts the flags and verbs that are not covered yet.
func Todo() (verbs, flags int) {
	for _, v := range Verbs {
		if s := v.Status(); s == "todo" {
			verbs++
		}
		if v.Via == ViaNA {
			continue
		}
		for _, f := range v.Flags {
			if v.FlagStatus(f.Name) == FlagTodo {
				flags++
			}
		}
	}
	return verbs, flags
}

// parseFlags reads "name:kind[!|!!]" tokens: kind is b (bool), t (text), i (int),
// l (list) or c=a|b|c (choice); ! marks a flag that asks to confirm, !! one that
// destroys data.
func parseFlags(parts ...string) []FlagSpec {
	var out []FlagSpec
	for _, tok := range strings.Fields(strings.Join(parts, " ")) {
		name, kind, ok := strings.Cut(tok, ":")
		if !ok {
			panic(fmt.Sprintf("verbs: bad flag %q", tok))
		}
		f := FlagSpec{Name: name}
		switch {
		case strings.HasSuffix(kind, "!!"):
			f.Danger, kind = DangerData, strings.TrimSuffix(kind, "!!")
		case strings.HasSuffix(kind, "!"):
			f.Danger, kind = DangerCaution, strings.TrimSuffix(kind, "!")
		}
		switch {
		case kind == "b":
			f.Kind = Bool
		case kind == "t":
			f.Kind = Text
		case kind == "i":
			f.Kind = Int
		case kind == "l":
			f.Kind = List
		case strings.HasPrefix(kind, "c="):
			f.Kind, f.Choices = Choice, strings.Split(strings.TrimPrefix(kind, "c="), "|")
		default:
			panic(fmt.Sprintf("verbs: bad kind %q", tok))
		}
		out = append(out, f)
	}
	return out
}
