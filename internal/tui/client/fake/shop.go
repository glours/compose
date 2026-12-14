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
	"fmt"
	"time"

	"github.com/docker/compose/v5/internal/tui/client"
)

// ShopServices are the eight services of the evaluation fixture, in display
// order.
func ShopServices() []client.ServiceSpec {
	return []client.ServiceSpec{
		{Name: "api", Replicas: 1, Healthcheck: true, DependsOn: []string{"cache", "db"}},
		{Name: "cache", Replicas: 1, Healthcheck: true},
		{Name: "db", Replicas: 1, Healthcheck: true},
		{Name: "mail", Replicas: 1},
		{Name: "proxy", Replicas: 1, Healthcheck: true},
		{Name: "queue", Replicas: 1, Healthcheck: true},
		{Name: "web", Replicas: 1, Healthcheck: true},
		{Name: "worker", Replicas: 2},
	}
}

// Shop returns the fixture project with its containers: api unhealthy,
// worker with two replicas, everything else healthy or running.
func Shop() (client.Project, []client.Container) {
	p := client.Project{
		Name:        "shop",
		Services:    ShopServices(),
		ConfigFiles: []string{"compose.yaml"},
		WorkingDir:  "/src/shop",
		Volumes:     []string{"shop_dbdata", "shop_queuedata", "shop_cachedata"},
		Context:     "default",
		Host:        "unix:///var/run/docker.sock",
	}
	created := time.Date(2026, 12, 14, 14, 0, 0, 0, time.UTC)
	var cs []client.Container
	for _, s := range p.Services {
		for n := 1; n <= s.Replicas; n++ {
			c := client.Container{
				ID:      fmt.Sprintf("%s%d-id", s.Name, n),
				Name:    fmt.Sprintf("shop-%s-%d", s.Name, n),
				Service: s.Name,
				Number:  n,
				State:   "running",
				Created: created,
			}
			if s.Healthcheck {
				c.Health = "healthy"
			}
			switch s.Name {
			case "api":
				c.Health = "unhealthy"
				c.Ports = []client.Port{{Host: 8080, Container: 8080, Protocol: "tcp"}}
			case "mail":
				c.Ports = []client.Port{{Host: 8025, Container: 8025, Protocol: "tcp"}}
			case "proxy":
				c.Ports = []client.Port{{Host: 80, Container: 80, Protocol: "tcp"}, {Host: 443, Container: 443, Protocol: "tcp"}}
			case "queue":
				c.Ports = []client.Port{{Host: 15672, Container: 15672, Protocol: "tcp"}}
			case "web":
				c.Ports = []client.Port{{Host: 3000, Container: 3000, Protocol: "tcp"}}
			}
			cs = append(cs, c)
		}
	}
	return p, cs
}

// ShopAPIDetail is what the engine says about the unhealthy api container.
func ShopAPIDetail() client.Detail {
	at := time.Date(2026, 12, 14, 14, 2, 21, 0, time.UTC)
	return client.Detail{
		ID:            "api1-id",
		Health:        "unhealthy",
		FailingStreak: 3,
		Test:          []string{"CMD", "curl", "-fsS", "http://localhost:8080/health"},
		Interval:      10 * time.Second,
		Timeout:       3 * time.Second,
		StartPeriod:   20 * time.Second,
		Retries:       3,
		Probes: []client.ProbeResult{
			{Start: at.Add(-30 * time.Second), ExitCode: 0, Output: `{"status":"ok"}`},
			{Start: at.Add(-20 * time.Second), ExitCode: 22, Output: "curl: (22) The requested URL returned error: 503"},
			{Start: at.Add(-10 * time.Second), ExitCode: 22, Output: "curl: (22) The requested URL returned error: 503"},
			{Start: at, ExitCode: 22, Output: "curl: (22) The requested URL returned error: 503"},
		},
	}
}
