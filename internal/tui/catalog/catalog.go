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

// Package catalog is the coverage matrix of the Compose CLI in the TUI: which commands
// and flags are reachable, how, and what is deliberately left to the classic CLI.
// It knows nothing of the UI, so any front end can reuse it.
package catalog

import "slices"

// Status says how a command or a flag is reached from the TUI.
type Status int

// The statuses. The zero value means "same as the command".
const (
	Inherit Status = iota
	Planned
	Covered
	Partial
	NotApplicable
)

// Mechanism is how the TUI runs a command.
type Mechanism string

// The mechanisms of the TUI.
const (
	Launch  Mechanism = "launch"  // a flag of the program itself
	Sdk     Mechanism = "sdk"     // pkg/api in process
	View    Mechanism = "view"    // read-only output of the classic command in the output viewer
	Self    Mechanism = "self"    // the classic command as a child process
	Handoff Mechanism = "handoff" // the terminal is handed to the classic command
	None    Mechanism = "none"
)

// Risk grades what a command can lose; the UI maps it to a confirmation and a colour.
type Risk int

// The risks, from harmless to irreversible.
const (
	Read Risk = iota
	Recoverable
	Disruptive
	Destructive
)

// Kind is the type of a flag's value.
type Kind int

// The kinds of flag.
const (
	Bool Kind = iota
	Int
	Text
	Choice
	List
)

// Flag is one flag of a command.
type Flag struct {
	Name, Short string
	Kind        Kind
	Choices     []string
	Default     string
	// Status is Inherit when the flag follows its command.
	Status Status
	// Iter is the iteration that covers a Planned flag.
	Iter string
	// Note explains a Partial or NotApplicable flag; for the latter it names the classic command.
	Note string
	// Destructive marks a flag that loses data when set (shown red).
	Destructive bool
}

// Command is one command of the CLI, or the global flags.
type Command struct {
	ID    string
	Mech  Mechanism
	Scope string
	Risk  Risk
	// Status is the status of the bare command; Iter the iteration that covers it while Planned.
	Status Status
	Iter   string
	// Where is where it lives in the TUI (views and keys, or the command line).
	Where   string
	Journey string
	// CLI is an example of the exact command line the TUI shows.
	CLI   string
	Note  string
	Flags []Flag
}

// Complete is set when the last iteration is done: from then on no row may stay Planned.
const Complete = false

// FlagStatus is the effective status of a flag.
func (c Command) FlagStatus(f Flag) Status {
	if f.Status == Inherit {
		return c.Status
	}
	return f.Status
}

// Effective is the status of a command as a whole: a covered command with planned flags is partial.
func (c Command) Effective() Status {
	if c.Status != Covered {
		return c.Status
	}
	for _, f := range c.Flags {
		if s := c.FlagStatus(f); s == Planned || s == Partial {
			return Partial
		}
	}
	return Covered
}

// Counts returns how many flags of the command are in each status.
func (c Command) Counts() map[Status]int {
	n := map[Status]int{}
	for _, f := range c.Flags {
		n[c.FlagStatus(f)]++
	}
	return n
}

// Find returns the command with the given id.
func Find(id string) (Command, bool) {
	i := slices.IndexFunc(Commands, func(c Command) bool { return c.ID == id })
	if i < 0 {
		return Command{}, false
	}
	return Commands[i], true
}
