//go:build e2e

package sdk

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/docker/cli/cli/command"
	"github.com/moby/moby/client"
	"gotest.tools/v3/assert"

	cc "github.com/docker/compose/v5/internal/tui/composeclient"
	"github.com/docker/compose/v5/pkg/api"
	"github.com/docker/compose/v5/pkg/compose"
)

// TestPreviewChangesNothingOnTheRealEngine is the guard of a trap: the preview is a dry-run `up`, and a dry run
// that is not dry creates the whole stack. It needs a Docker daemon and busybox:1.37.
func TestPreviewChangesNothingOnTheRealEngine(t *testing.T) {
	dockerCLI, err := command.NewDockerCli()
	assert.NilError(t, err)
	assert.NilError(t, dockerCLI.Initialize(clientOptions()))
	name := fmt.Sprintf("tuipreview%d", time.Now().UnixNano()%1_000_000)
	c, err := New(Config{
		NewService: func(extra ...compose.Option) (api.Compose, error) {
			return compose.NewComposeService(dockerCLI, extra...)
		},
		Engine: dockerCLI.Client(),
	})
	assert.NilError(t, err)

	dir := t.TempDir()
	write(t, filepath.Join(dir, "compose.yaml"), "name: "+name+"\nservices:\n  a:\n    image: busybox:1.37\n    command: sleep 300\n  b:\n    image: busybox:1.37\n    command: sleep 300\n")
	p, err := c.OpenPath(t.Context(), cc.OpenTarget{Dir: dir})
	assert.NilError(t, err)
	assert.Assert(t, p.LoadErr == nil, "%+v", p.LoadErr)
	t.Cleanup(func() {
		_ = c.run(context.WithoutCancel(t.Context()), cc.Action{Verb: cc.VerbDown, Project: name, Volumes: true}, &opProcessor{out: make(chan cc.OpEvent, 64)})
	})

	// only `a` runs; `b` is what the preview must say it would create, without creating it
	assert.NilError(t, c.run(t.Context(), cc.Action{Verb: cc.VerbUp, Project: name, Services: []string{"a"}}, &opProcessor{out: make(chan cc.OpEvent, 64)}))
	items, err := c.Preview(t.Context(), name)
	assert.NilError(t, err)
	changes := map[string]cc.Change{}
	for _, it := range items {
		changes[it.Service] = it.Change
	}
	assert.Equal(t, changes["a"], cc.Unchanged)
	assert.Equal(t, changes["b"], cc.Create)

	res, err := dockerCLI.Client().ContainerList(t.Context(), client.ContainerListOptions{All: true, Filters: make(client.Filters).Add("label", "com.docker.compose.project="+name)})
	assert.NilError(t, err)
	assert.Equal(t, len(res.Items), 1, "the preview must not create b")
}

// TestOperationsAreDryUnderAGlobalDryRun guards the other half of the same trap: with `docker compose --dry-run tui`
// the operations the TUI starts must not touch the engine either (the screen says DRY-RUN).
func TestOperationsAreDryUnderAGlobalDryRun(t *testing.T) {
	dockerCLI, err := command.NewDockerCli()
	assert.NilError(t, err)
	assert.NilError(t, dockerCLI.Initialize(clientOptions()))
	name := fmt.Sprintf("tuidry%d", time.Now().UnixNano()%1_000_000)
	c, err := New(Config{
		NewService: func(extra ...compose.Option) (api.Compose, error) {
			return compose.NewComposeService(dockerCLI, append([]compose.Option{compose.WithDryRun}, extra...)...)
		},
		Engine: dockerCLI.Client(),
		DryRun: true,
	})
	assert.NilError(t, err)
	dir := t.TempDir()
	write(t, filepath.Join(dir, "compose.yaml"), "name: "+name+"\nservices:\n  a:\n    image: busybox:1.37\n    command: sleep 300\n")
	_, err = c.OpenPath(t.Context(), cc.OpenTarget{Dir: dir})
	assert.NilError(t, err)
	op := func(a cc.Action) error { return c.run(t.Context(), a, &opProcessor{out: make(chan cc.OpEvent, 64)}) }
	assert.NilError(t, op(cc.Action{Verb: cc.VerbUp, Project: name}))
	_ = op(cc.Action{Verb: cc.VerbStart, Project: name})
	_ = op(cc.Action{Verb: cc.VerbStop, Project: name})
	assert.NilError(t, op(cc.Action{Verb: cc.VerbDown, Project: name, Volumes: true}))

	res, err := dockerCLI.Client().ContainerList(t.Context(), client.ContainerListOptions{All: true, Filters: make(client.Filters).Add("label", "com.docker.compose.project="+name)})
	assert.NilError(t, err)
	assert.Equal(t, len(res.Items), 0, "a dry run creates nothing")
}
