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

package fake

import (
	"time"

	"github.com/docker/compose/v5/internal/tui/client"
)

// LabServices are the services of the "lab" fixture, the odd cases of a real
// project: a service that waits for a job, jobs that succeed and fail, a crash
// loop, a service behind an inactive profile, one whose image cannot be pulled.
func LabServices() []client.ServiceSpec {
	return []client.ServiceSpec{
		{Name: "app", Replicas: 1, Build: true, Image: "lab-app"},
		{Name: "crash", Replicas: 1, Restart: "always", Image: "alpine:3.20"},
		{Name: "debug", Replicas: 1, Profiles: []string{"debug"}, Inactive: true, Image: "alpine:3.20"},
		{Name: "ghost", Replicas: 1, Image: "example.invalid/ghost:1"},
		{Name: "migrate", Replicas: 1, Job: true, Restart: "no", Image: "alpine:3.20"},
		{Name: "seed", Replicas: 1, Job: true, Restart: "on-failure:2", Image: "alpine:3.20"},
		{Name: "web", Replicas: 1, Healthcheck: true, DependsOn: []string{"migrate"}, Image: "nginx:alpine"},
	}
}

// Lab returns the "lab" project and its containers: web healthy once migrate
// completed, seed failed, crash restarting, plus an orphan of a service that
// left the file and a one-off container of web.
func Lab() (client.Project, []client.Container) {
	p := client.Project{
		Name:        "lab",
		Services:    LabServices(),
		ConfigFiles: []string{"compose.yaml"},
		WorkingDir:  "/src/lab",
		Context:     "default",
		Host:        "unix:///var/run/docker.sock",
	}
	created := time.Date(2026, 12, 14, 14, 0, 0, 0, time.UTC)
	c := func(svc, state string, code int) client.Container {
		return client.Container{ID: svc + "1-id", Name: "lab-" + svc + "-1", Service: svc, Number: 1, State: state, ExitCode: code, Created: created}
	}
	web := c("web", "running", 0)
	web.Health = "healthy"
	web.Ports = []client.Port{{Host: 18080, Container: 80, Protocol: "tcp"}}
	oneOff := client.Container{ID: "run-id", Name: "lab-web-run-1a2b", Service: "web", OneOff: true, State: "exited", Created: created}
	return p, []client.Container{
		c("app", "running", 0),
		c("crash", "restarting", 1),
		c("migrate", "exited", 0),
		c("seed", "exited", 3),
		web,
		c("legacy", "running", 0),
		oneOff,
	}
}

// LabStopped is the lab project after `docker compose stop`: every container
// exited by signal or cleanly.
func LabStopped() (client.Project, []client.Container) {
	p, cs := Lab()
	var out []client.Container
	for _, c := range cs {
		switch c.Service {
		case "legacy", "crash":
			continue // not part of a clean stop of the lab
		case "app":
			c.State, c.ExitCode = "exited", 143
		case "seed":
			c.ExitCode = 0
		case "web":
			c.State, c.ExitCode, c.Health, c.Ports = "exited", 0, "", nil
		}
		out = append(out, c)
	}
	return p, out
}
