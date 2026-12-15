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
	"testing"

	"gotest.tools/v3/assert"
)

func TestTokenize(t *testing.T) {
	for line, want := range map[string][]string{
		`restart api`:            {"restart", "api"},
		`  a   b `:               {"a", "b"},
		`exec api sh -c "ls -l"`: {"exec", "api", "sh", "-c", "ls -l"},
		`x 'a b'c "d"`:           {"x", "a bc", "d"},
		`--build-arg "K=V W" ''`: {"--build-arg", "K=V W", ""},
		``:                       nil,
	} {
		got, err := Tokenize(line)
		assert.NilError(t, err, line)
		assert.DeepEqual(t, got, want)
	}
	_, err := Tokenize(`a "b`)
	assert.ErrorContains(t, err, "unterminated")
}

func TestParse(t *testing.T) {
	inv, err := Parse("restart --timeout 5 -- api --weird")
	assert.NilError(t, err)
	assert.Equal(t, inv.Command.ID, "restart")
	assert.DeepEqual(t, inv.Flags, []FlagValue{{"timeout", "5", false}})
	assert.DeepEqual(t, inv.Args, []string{"api", "--weird"})

	inv, err = Parse("restart -t=3 --no-deps api db")
	assert.NilError(t, err)
	assert.DeepEqual(t, inv.Flags, []FlagValue{{"timeout", "3", false}, {"no-deps", "true", true}})
	assert.DeepEqual(t, inv.Args, []string{"api", "db"})

	inv, err = Parse("logs api --follow=false --tail 10")
	assert.NilError(t, err)
	assert.DeepEqual(t, inv.Flags, []FlagValue{{"tail", "10", false}}) // a switch given as false is not given

	_, err = Parse("bridge convert -o out")
	assert.ErrorContains(t, err, "not available yet", "its flags are still planned")
}

func TestParseErrors(t *testing.T) {
	for line, want := range map[string]string{
		"":                        "type a command",
		"nope":                    `unknown command "nope"`,
		"restart --timeout":       "--timeout needs a value",
		"restart --timeout x":     "needs a number",
		"restart --bogus":         "unknown flag --bogus for restart (try --no-deps, --timeout)",
		"pause --bogus":           "pause takes no flag in the TUI",
		"up -d":                   "not available in the TUI: the TUI always starts detached",
		"restart --no-deps=maybe": "is a switch",
		"restart --time 3":        "unknown flag --time",
	} {
		_, err := Parse(line)
		assert.ErrorContains(t, err, want, line)
	}
}

func TestLookupPrefersTheLongestCommand(t *testing.T) {
	c, rest, ok := Lookup([]string{"bridge", "transformations", "list", "x"})
	assert.Assert(t, ok)
	assert.Equal(t, c.ID, "bridge transformations list")
	assert.DeepEqual(t, rest, []string{"x"})
	_, _, ok = Lookup([]string{"bridge"})
	assert.Assert(t, !ok, "bridge alone is a group, not a command")
}

func TestMatchOrdersPrefixesFirstAndHidesWhatIsNotApplicable(t *testing.T) {
	var ids []string
	for _, c := range Match("p") {
		ids = append(ids, c.ID)
	}
	assert.Assert(t, len(ids) > 3)
	assert.Equal(t, ids[0][0], byte('p'))
	for _, id := range ids {
		assert.Assert(t, id != "tui" && id != "alpha dry-run")
	}
}
