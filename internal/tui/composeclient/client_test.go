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
	"testing"

	"gotest.tools/v3/assert"
)

func TestActionCLI(t *testing.T) {
	tests := []struct {
		name string
		a    Action
		want string
	}{
		{"restart one", Action{Verb: VerbRestart, Project: "shop", Services: []string{"worker"}}, "docker compose -p shop restart worker"},
		{"restart several", Action{Verb: VerbRestart, Project: "shop", Services: []string{"api", "db"}}, "docker compose -p shop restart api db"},
		{"no project", Action{Verb: VerbRestart}, "docker compose restart"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.a.CLI(), tt.want)
		})
	}
}

func TestActionCLIWithFlagsAndArgs(t *testing.T) {
	a := Action{Verb: VerbRestart, Project: "shop", Services: []string{"api"}, Flags: []FlagValue{{"timeout", "5", false}, {"no-deps", "true", true}, {"quiet", "false", true}}}
	assert.Equal(t, a.CLI(), "docker compose -p shop restart --timeout 5 --no-deps api")
	a = Action{Verb: "exec", Project: "shop", Services: []string{"api"}, Args: []string{"sh", "-c", "echo 'hi'"}}
	assert.Equal(t, a.CLI(), `docker compose -p shop exec api sh -c 'echo '\''hi'\'''`)
	a = Action{Verb: VerbLogs, Project: "shop", Flags: []FlagValue{{"since", "true", false}, {"tail", "", false}}}
	assert.Equal(t, a.CLI(), "docker compose -p shop logs --since true --tail ''", "a text flag is never a switch")
	a = Action{Flags: []FlagValue{{"timeout", "5", false}, {"timeout", "7", false}}}
	v, ok := a.Flag("timeout")
	assert.Assert(t, ok && v == "7", "the last one wins, like the CLI")
	v, ok = a.Flag("x")
	assert.Assert(t, !ok && v == "")
}
