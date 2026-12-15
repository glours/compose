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

package tui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp/cmpopts"
	"gotest.tools/v3/assert"

	"github.com/docker/compose/v5/internal/tui/client"
)

// lastCmdline is the CLI equivalent of the latest operation.
func lastCmdline(m *Model) string {
	for i := len(m.activity) - 1; i >= 0; i-- {
		if m.activity[i].Cmd != "" {
			return m.activity[i].Cmd
		}
	}
	return ""
}

func TestStopAndStartCmdlines(t *testing.T) {
	m, f := shopModel(t, 120, 40)
	cmd := press(m, "space", "j", "space", "s")
	assert.Equal(t, lastCmdline(m), "docker compose stop api cache")
	assert.Equal(t, rowOf(m, "api").Detail, "stopping")
	assert.Equal(t, rowOf(m, "api").State, client.Starting, "stopping is not trouble")
	step(m, cmd)
	waitCalls(t, f, 1)
	assert.DeepEqual(t, f.Calls()[0], "stop [api cache]")
}

func TestStartOfAServiceWithoutContainerUsesUp(t *testing.T) {
	m, f := labModel(t, 120, 40)
	press(m, "j", "j") // debug: inactive profile, no container
	assert.Equal(t, m.selected(), "debug")
	cmd := press(m, "S")
	assert.Equal(t, lastCmdline(m), "docker compose up -d debug")
	step(m, cmd)
	waitCalls(t, f, 1)
	assert.DeepEqual(t, f.Calls()[0], "up [debug]")
}

func TestStartOfExistingContainersUsesStart(t *testing.T) {
	m, f := labStoppedModel(t, 120, 40)
	cmd := press(m, "S") // app
	assert.Equal(t, lastCmdline(m), "docker compose start app")
	step(m, cmd)
	waitCalls(t, f, 1)
	assert.DeepEqual(t, f.Calls()[0], "start [app]")
}

func TestStartOfARunningServiceSaysSo(t *testing.T) {
	m, f := shopModel(t, 120, 40)
	assert.Assert(t, press(m, "S") == nil)
	assert.Assert(t, strings.Contains(frame(m), "already running"), frame(m))
	assert.Equal(t, len(f.Calls()), 0)
}

func TestDialogStopInstead(t *testing.T) {
	m, f := shopModel(t, 80, 24)
	press(m, "D")
	assert.Assert(t, strings.Contains(frame(m), "stop only"), frame(m))
	assert.Assert(t, press(m, "s") == nil && m.dialog != nil, "not armed yet: a typed-ahead key does nothing")
	m.Update(armMsg{seq: m.dialog.seq})
	cmd := press(m, "s")
	assert.Assert(t, m.dialog == nil)
	assert.Equal(t, lastCmdline(m), "docker compose stop")
	step(m, cmd)
	waitCalls(t, f, 1)
	assert.DeepEqual(t, f.Calls()[0], "stop")
}

func TestOneOperationAtATime(t *testing.T) {
	m, f := shopModel(t, 80, 24)
	cmd := press(m, "r")
	assert.Assert(t, cmd != nil)
	step(m, cmd)
	for _, k := range []string{"r", "U", "s"} {
		assert.Assert(t, press(m, k) == nil, k)
		assert.Assert(t, strings.Contains(frame(m), "wait: restart is running"), "%s:\n%s", k, frame(m))
	}
	press(m, "D")
	m.Update(armMsg{seq: m.dialog.seq})
	assert.Assert(t, press(m, "y") == nil)
	assert.Equal(t, len(m.ops), 1)
	assert.Equal(t, len(f.Calls()), 1)
	assert.Assert(t, strings.HasPrefix(f.Calls()[0], "restart"))
}

func TestWatchWaitsForARunningOperation(t *testing.T) {
	m, _ := shopModel(t, 80, 24)
	step(m, press(m, "r"))
	assert.Assert(t, press(m, "W") == nil)
	assert.Assert(t, !m.watching)
	assert.Assert(t, strings.Contains(frame(m), "wait: restart is running"), frame(m))
}

func TestReadOnlyHidesAndRefusesStopAndStart(t *testing.T) {
	m, _ := shopModelOpts(t, 80, 24, Options{ReadOnly: true})
	assert.Assert(t, press(m, "s") == nil && press(m, "S") == nil)
	assert.Assert(t, !strings.Contains(frame(m), "s stop") && !strings.Contains(frame(m), "S start"))
	assert.Equal(t, len(m.ops), 0)
}

func TestReadOnlyExplainsBeforeAnythingElse(t *testing.T) {
	m, _ := shopModelOpts(t, 80, 24, Options{ReadOnly: true})
	assert.Assert(t, press(m, "S") == nil)
	assert.Assert(t, strings.Contains(frame(m), "read-only"), frame(m))
}

func TestStopOfAServiceWithoutContainerIsRefused(t *testing.T) {
	m, f := labModel(t, 120, 40)
	press(m, "j", "j", "j") // ghost: never created
	assert.Equal(t, m.selected(), "ghost")
	assert.Assert(t, press(m, "s") == nil)
	assert.Assert(t, strings.Contains(frame(m), "no container to stop"), frame(m))
	assert.Equal(t, len(f.Calls()), 0)
}

// TestFooterAlwaysShowsCmdsAndQuit: whatever the state and the width, the two
// keys that get a lost user out (the palette, which lists help, and quit) stay
// on the footer.
func TestFooterAlwaysShowsCmdsAndQuit(t *testing.T) {
	cases := map[string]func(t *testing.T) *Model{
		"shop":    func(t *testing.T) *Model { m, _ := shopModel(t, 80, 24); return m },
		"lab":     func(t *testing.T) *Model { m, _ := labModel(t, 80, 24); return m },
		"stopped": func(t *testing.T) *Model { m, _ := labStoppedModel(t, 80, 24); return m },
	}
	for name, build := range cases {
		t.Run(name, func(t *testing.T) {
			m := build(t)
			for range len(m.rows) {
				for _, k := range []string{"", "space", "!"} {
					if k != "" {
						press(m, k)
					}
					lines := strings.Split(frame(m), "\n")
					footer := lines[len(lines)-1]
					assert.Assert(t, strings.Contains(footer, ": cmds") && strings.Contains(footer, "q quit"), "%q on %s:\n%s", k, m.selected(), frame(m))
					press(m, "esc")
				}
				press(m, "j")
			}
		})
	}
}

func TestUpSummaryCountsTheStrongestOutcomePerContainer(t *testing.T) {
	m, _ := shopModel(t, 120, 40)
	o := &op{id: 1, verb: "up"}
	done := func(res, text string) {
		m.noteProgress(o, client.OpEvent{Resource: res, Text: text, Status: client.OpDone})
	}
	done("Container shop-api-1", "Created")
	done("Container shop-api-1", "Started")
	done("Container shop-db-1", "Recreated")
	done("Container shop-db-1", "Started")
	done("Container shop-web-1", "Running")
	done("Container shop-cache-1", "Running")
	done("Container shop-mail-1", "Started")
	done("Network shop_default", "Created") // not a container
	assert.Equal(t, m.outcomeSummary(o), "1 recreated · 1 created · 1 started · 2 unchanged")
}

func TestRunningDoesNotOverwriteARowText(t *testing.T) {
	m, _ := shopModel(t, 120, 40)
	m.noteProgress(&op{id: 1}, client.OpEvent{Resource: "Container shop-web-1", Text: "Running", Status: client.OpDone})
	assert.Equal(t, m.notes["web"], "")
}

var sortStrings = cmpopts.SortSlices(func(a, b string) bool { return a < b })

func TestImageResourceMapsToTheServicesThatUseIt(t *testing.T) {
	m, _ := labModel(t, 120, 40)
	assert.DeepEqual(t, m.servicesOfResource("Image alpine:3.20"), []string{"debug", "migrate", "seed", "crash"}, sortStrings)
	assert.DeepEqual(t, m.servicesOfResource("Image lab-app"), []string{"app"})
	assert.DeepEqual(t, m.servicesOfResource("Container lab-web-1"), []string{"web"})
	assert.Equal(t, len(m.servicesOfResource("Network lab_default")), 0)
}

func TestPullPercentAggregatesTheLayers(t *testing.T) {
	m, _ := labModel(t, 120, 40)
	o := &op{id: 1, verb: "up"}
	layer := func(id string, pct int) {
		m.noteProgress(o, client.OpEvent{Resource: id, Parent: "Image example.invalid/ghost:1", Percent: pct})
	}
	layer("a", 100)
	layer("b", 0)
	assert.Equal(t, m.notes["ghost"], "Pulling 50%")
	layer("b", 100)
	assert.Equal(t, m.notes["ghost"], "Pulling 100%")
	// bounded: a flood of layers is not tracked beyond the cap
	for i := range 200 {
		layer(fmt.Sprint("l", i), 10)
	}
	assert.Assert(t, len(o.layers["Image example.invalid/ghost:1"]) <= maxLayers)
}

func TestErrorEventFailsTheServiceOfTheImage(t *testing.T) {
	m, _ := labModel(t, 120, 40)
	o := &op{id: 1, verb: "up"}
	m.noteProgress(o, client.OpEvent{Resource: "Image example.invalid/ghost:1", Text: "Error", Detail: "no such host", Status: client.OpError})
	m.rebuild()
	r := rowOf(m, "ghost")
	assert.Equal(t, r.State, client.Failed)
	assert.Equal(t, r.Detail, "pull failed")
	assert.Assert(t, r.State.Problem())
	// other services are untouched
	assert.Equal(t, rowOf(m, "web").State, client.Healthy)
}

func TestBuildFailureBlamesWhatWasStillBuilding(t *testing.T) {
	m, _ := labModel(t, 120, 40)
	o := &op{id: 7, verb: "up"}
	m.ops[7] = o
	m.noteProgress(o, client.OpEvent{Resource: "Image lab-app", Text: "Building"})
	m.Update(opDoneMsg{id: 7, at: t0, err: errors.New("Dockerfile:2\n\n------\n > [2/2] RUN exit 2:\n------\nfailed to solve: process did not complete successfully: exit code: 2")})
	// the app container exists and runs: the failure shows on the card, not the row state
	assert.Equal(t, m.failures["app"].kind, "build")
	press(m, "]") // the Health tab of app
	f := frame(m)
	assert.Assert(t, strings.Contains(f, "failed to solve"), f)
	assert.DeepEqual(t, errorLines(m.failures["app"].msg, 2), []string{"> [2/2] RUN exit 2:", "failed to solve: process did not complete successfully: exit code: 2"})
}

func TestCancelledOperationBlamesNobody(t *testing.T) {
	m, _ := labModel(t, 120, 40)
	o := &op{id: 7, verb: "up"}
	m.ops[7] = o
	m.noteProgress(o, client.OpEvent{Resource: "Image lab-app", Text: "Building"})
	m.Update(opDoneMsg{id: 7, at: t0, err: context.Canceled})
	assert.Equal(t, len(m.failures), 0)
}

func TestAFailedStopDoesNotBlameStartingAnything(t *testing.T) {
	m, _ := shopModel(t, 80, 24)
	o := &op{id: 3, verb: "stop"}
	m.ops[3] = o
	m.noteProgress(o, client.OpEvent{Resource: "Container shop-web-1", Text: "Stopping"})
	m.Update(opDoneMsg{id: 3, at: t0, err: errTest})
	assert.Equal(t, len(m.failures), 0)
}

func TestPortConflictLeavesAStartFailure(t *testing.T) {
	m, _ := labModel(t, 120, 40)
	send(m, psMsg{cs: []client.Container{{ID: "web1-id", Name: "lab-web-1", Service: "web", State: "created"}}, at: t0})
	assert.Equal(t, rowOf(m, "web").State, client.Created)
	o := &op{id: 1, verb: "up"}
	m.noteProgress(o, client.OpEvent{Resource: "Container lab-web-1", Text: "Error response from daemon: Bind for 0.0.0.0:18080 failed: port is already allocated", Status: client.OpError})
	m.rebuild()
	assert.Equal(t, rowOf(m, "web").State, client.Failed)
	assert.Equal(t, rowOf(m, "web").Detail, "start failed")
}

func TestAFailureIsForgottenWhenTheServiceIsRetriedOrRuns(t *testing.T) {
	m, _ := labModel(t, 120, 40)
	m.failures["ghost"] = failure{kind: "pull", msg: "no such host"}
	m.failures["web"] = failure{kind: "start", msg: "old"}
	m.rebuild()
	assert.Equal(t, len(m.failures), 1, "web runs, its failure is history")
	cmd := m.start([]string{"ghost"}) // a failed pull left no container: `start` would find nothing
	assert.Equal(t, len(m.failures), 0)
	assert.Equal(t, lastCmdline(m), "docker compose up -d ghost")
	step(m, cmd)
}

func TestRetryOfAFailedPullGoesThroughUp(t *testing.T) {
	m, f := labModel(t, 120, 40)
	m.failures["ghost"] = failure{kind: "pull", msg: "no such host"}
	m.rebuild()
	assert.Equal(t, rowOf(m, "ghost").State, client.Failed)
	step(m, m.start([]string{"ghost"}))
	waitCalls(t, f, 1)
	assert.DeepEqual(t, f.Calls()[0], "up [ghost]")
}
