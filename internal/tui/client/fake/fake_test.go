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

package fake_test

import (
	"context"
	"testing"
	"time"

	"go.uber.org/goleak"
	"gotest.tools/v3/assert"

	"github.com/docker/compose/v5/internal/tui/client"
	"github.com/docker/compose/v5/internal/tui/client/fake"
)

func TestStreamsStopOnCancel(t *testing.T) {
	defer goleak.VerifyNone(t)
	p, cs := fake.Shop()
	f := fake.New(p, cs)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 2)
	got := make(chan client.Event, 1)
	go func() { done <- f.Events(ctx, time.Time{}, func(e client.Event) { got <- e }) }()
	go func() { done <- f.Logs(ctx, client.LogQuery{Follow: true}, func(client.LogLine) {}) }()
	f.Emit(client.Event{Action: "start"})
	assert.Equal(t, (<-got).Action, "start")
	cancel()
	assert.ErrorIs(t, <-done, context.Canceled)
	assert.ErrorIs(t, <-done, context.Canceled)
}

func TestShopFixture(t *testing.T) {
	p, cs := fake.Shop()
	assert.Equal(t, len(p.Services), 8)
	assert.Equal(t, len(cs), 9)
	assert.Equal(t, client.ServiceState(p.Services[0], cs), client.Unhealthy)
	assert.Equal(t, client.ServiceState(p.Services[7], cs), client.Running)
}
