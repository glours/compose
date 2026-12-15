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
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// FlagValue is a flag as typed. A switch has Switch set and Value "true" or "false"; any other flag has its text in
// Value, whatever it says (a text flag may well be "true" or empty).
type FlagValue struct {
	Name, Value string
	Switch      bool
}

// Invocation is a parsed command line: `restart --timeout 5 worker`.
type Invocation struct {
	Command Command
	Flags   []FlagValue
	// Args are the positional words: services, then whatever the command takes after them.
	Args []string
}

// maxInt bounds the numbers of the flags: a number of seconds must not overflow a duration.
const maxInt = 100_000_000

// Tokenize splits a line into words, honouring single and double quotes.
func Tokenize(line string) ([]string, error) {
	var out []string
	var cur strings.Builder
	var quote rune
	started := false
	for _, r := range line {
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
			} else {
				cur.WriteRune(r)
			}
		case r == '"' || r == '\'':
			quote, started = r, true
		case r == ' ' || r == '\t':
			if started || cur.Len() > 0 {
				out = append(out, cur.String())
				cur.Reset()
				started = false
			}
		default:
			cur.WriteRune(r)
		}
	}
	if quote != 0 {
		return nil, errors.New("unterminated quote")
	}
	if started || cur.Len() > 0 {
		out = append(out, cur.String())
	}
	return out, nil
}

// Lookup finds the command a line starts with (the longest id wins: "bridge convert" before "bridge") and returns the rest.
func Lookup(tokens []string) (Command, []string, bool) {
	best, n := Command{}, 0
	for _, c := range Commands {
		if c.ID == "(global)" {
			continue
		}
		words := strings.Fields(c.ID)
		if len(words) > n && len(tokens) >= len(words) && slices.Equal(tokens[:len(words)], words) {
			best, n = c, len(words)
		}
	}
	if n == 0 {
		return Command{}, tokens, false
	}
	return best, tokens[n:], true
}

// Flag finds a flag by its long or short name.
func (c Command) Flag(name string) (Flag, bool) {
	for _, f := range c.Flags {
		if f.Name == name || (f.Short != "" && f.Short == name) {
			return f, true
		}
	}
	return Flag{}, false
}

// Usable says whether a flag can be given in the TUI; the reason is why not.
func (c Command) Usable(f Flag) (ok bool, reason string) {
	switch c.FlagStatus(f) {
	case NotApplicable:
		return false, "--" + f.Name + " is not available in the TUI: " + f.Note
	case Planned:
		return false, "--" + f.Name + " is not available yet (" + firstNonEmpty(f.Iter, c.Iter) + ")"
	default:
		return true, ""
	}
}

// Parse reads a command line against the matrix. It validates the command, the flags and their values.
func Parse(line string) (Invocation, error) {
	tokens, err := Tokenize(line)
	if err != nil {
		return Invocation{}, err
	}
	if len(tokens) == 0 {
		return Invocation{}, errors.New("type a command")
	}
	cmd, rest, ok := Lookup(tokens)
	if !ok {
		return Invocation{}, fmt.Errorf("unknown command %q", tokens[0])
	}
	inv := Invocation{Command: cmd}
	for i := 0; i < len(rest); i++ {
		w := rest[i]
		switch {
		case w == "--":
			inv.Args = append(inv.Args, rest[i+1:]...)
			return inv, nil
		case strings.HasPrefix(w, "-") && len(w) > 1:
			fv, used, err := cmd.parseFlag(w, rest[i+1:])
			if err != nil {
				return Invocation{}, err
			}
			i += used
			if f, _ := cmd.Flag(fv.Name); f.Kind != List && slices.ContainsFunc(inv.Flags, func(o FlagValue) bool { return o.Name == fv.Name }) {
				return Invocation{}, fmt.Errorf("--%s is given twice", fv.Name)
			}
			if !fv.Switch || fv.Value != "false" { // a switch turned off is a switch not given
				inv.Flags = append(inv.Flags, fv)
			}
		default:
			inv.Args = append(inv.Args, w)
		}
	}
	return inv, nil
}

// parseFlag reads one flag at the head of words and says how many of the following words it took.
func (c Command) parseFlag(w string, next []string) (FlagValue, int, error) {
	name := strings.TrimLeft(w, "-")
	if strings.HasPrefix(w, "---") {
		return FlagValue{}, 0, c.unknownFlag(w)
	}
	value, hasValue := "", false
	if k := strings.IndexByte(name, '='); k >= 0 {
		name, value, hasValue = name[:k], name[k+1:], true
	}
	f, ok := c.Flag(name)
	if !ok || (strings.HasPrefix(w, "--") && f.Name != name) || (!strings.HasPrefix(w, "--") && len([]rune(name)) > 1) {
		return FlagValue{}, 0, c.unknownFlag(w)
	}
	if usable, why := c.Usable(f); !usable {
		return FlagValue{}, 0, errors.New(why)
	}
	used := 0
	if f.Kind == Bool {
		if !hasValue {
			value = "true"
		}
		if value != "true" && value != "false" {
			return FlagValue{}, 0, fmt.Errorf("--%s is a switch: true or false, not %q", f.Name, value)
		}
		return FlagValue{Name: f.Name, Value: value, Switch: true}, 0, nil
	}
	if !hasValue {
		if len(next) == 0 {
			return FlagValue{}, 0, fmt.Errorf("--%s needs a value", f.Name)
		}
		value, used = next[0], 1
	}
	if err := f.check(value); err != nil {
		return FlagValue{}, 0, err
	}
	return FlagValue{Name: f.Name, Value: value}, used, nil
}

func (f Flag) check(v string) error {
	switch f.Kind {
	case Int:
		n, err := strconv.Atoi(v)
		if err != nil {
			return fmt.Errorf("--%s needs a number, not %q", f.Name, v)
		}
		if strconv.Itoa(n) != v {
			return fmt.Errorf("--%s: write the number as %d, not %q", f.Name, n, v)
		}
		if n < 0 || n > maxInt {
			return fmt.Errorf("--%s takes a number from 0 to %d, not %d", f.Name, maxInt, n)
		}
	case Choice:
		if len(f.Choices) > 0 && !slices.Contains(f.Choices, "*") && !slices.Contains(f.Choices, v) {
			return fmt.Errorf("--%s is one of %s, not %q", f.Name, strings.Join(f.Choices, ", "), v)
		}
	case Bool, Text, List:
	}
	return nil
}

func (c Command) unknownFlag(w string) error {
	var usable []string
	for _, f := range c.Flags {
		if ok, _ := c.Usable(f); ok {
			usable = append(usable, "--"+f.Name)
		}
	}
	if len(usable) == 0 {
		return fmt.Errorf("%s takes no flag in the TUI (%s)", c.ID, w)
	}
	return fmt.Errorf("unknown flag %s for %s (try %s)", w, c.ID, strings.Join(usable, ", "))
}

// UsableFlags are the flags a command accepts in the TUI, in the reference's order.
func (c Command) UsableFlags() []Flag {
	var out []Flag
	for _, f := range c.Flags {
		if ok, _ := c.Usable(f); ok {
			out = append(out, f)
		}
	}
	return out
}

// Match lists the commands whose id contains the text; prefix matches come first.
func Match(text string) []Command {
	text = strings.ToLower(strings.TrimSpace(text))
	var pre, sub []Command
	for _, c := range Commands {
		if c.ID == "(global)" || c.Status == NotApplicable {
			continue
		}
		switch {
		case strings.HasPrefix(c.ID, text):
			pre = append(pre, c)
		case strings.Contains(c.ID, text):
			sub = append(sub, c)
		}
	}
	return append(pre, sub...)
}
