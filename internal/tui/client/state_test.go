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
	"testing"

	"gotest.tools/v3/assert"
)

func TestContainerState(t *testing.T) {
	tests := []struct {
		name string
		c    Container
		want State
	}{
		{"healthy", Container{State: "running", Health: "healthy"}, Healthy},
		{"unhealthy", Container{State: "running", Health: "unhealthy"}, Unhealthy},
		{"health starting", Container{State: "running", Health: "starting"}, Starting},
		{"running without healthcheck", Container{State: "running"}, Running},
		{"restarting", Container{State: "restarting"}, Restarting},
		{"paused", Container{State: "paused"}, Paused},
		{"created", Container{State: "created"}, Starting},
		{"exited 0", Container{State: "exited"}, Stopped},
		{"exited 1", Container{State: "exited", ExitCode: 1}, Failed},
		{"dead", Container{State: "dead", ExitCode: 137}, Failed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, ContainerState(tt.c), tt.want)
		})
	}
}

func TestServiceState(t *testing.T) {
	spec := ServiceSpec{Name: "worker", Replicas: 2}
	run := func(n int) Container { return Container{Service: "worker", Number: n, State: "running"} }
	tests := []struct {
		name string
		cs   []Container
		want State
	}{
		{"no containers", nil, NotCreated},
		{"other service only", []Container{{Service: "api", State: "running"}}, NotCreated},
		{"one-off ignored", []Container{{Service: "worker", OneOff: true, State: "exited", ExitCode: 1}}, NotCreated},
		{"two running", []Container{run(1), run(2)}, Running},
		{"one stopped outranks running", []Container{run(1), {Service: "worker", State: "exited"}}, Stopped},
		{"failed outranks all", []Container{run(1), {Service: "worker", State: "exited", ExitCode: 2}}, Failed},
		{"restarting outranks starting", []Container{{Service: "worker", State: "restarting"}, {Service: "worker", State: "running", Health: "starting"}}, Restarting},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, ServiceState(spec, tt.cs), tt.want)
		})
	}
	r, n := Replicas(spec, []Container{run(1), {Service: "worker", State: "exited"}})
	assert.Equal(t, r, 1)
	assert.Equal(t, n, 2)
}

func TestFormatPorts(t *testing.T) {
	got := FormatPorts([]Port{{Host: 8080, Container: 80}, {Host: 8080, Container: 80}, {Host: 443, Container: 443}, {Container: 9}}, "→")
	assert.Equal(t, got, "8080→80, 443")
}
