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

package compose

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/compose-spec/compose-go/v2/cli"
	"github.com/compose-spec/compose-go/v2/errdefs"
	"github.com/compose-spec/compose-go/v2/types"
	"github.com/docker/cli/cli/command"
	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/client"
	"github.com/spf13/cobra"

	"github.com/docker/compose/v5/internal/tui"
	tuiclient "github.com/docker/compose/v5/internal/tui/client"
	"github.com/docker/compose/v5/internal/tui/client/sdk"
	"github.com/docker/compose/v5/pkg/api"
	"github.com/docker/compose/v5/pkg/compose"
)

// tuiCommand is the only link between the Compose CLI and internal/tui: it
// resolves the project like every other command, builds the SDK-backed
// client and hands over to the TUI.
func tuiCommand(p *ProjectOptions, dockerCli command.Cli, backendOptions *BackendOptions) *cobra.Command {
	var readOnly bool
	cmd := &cobra.Command{
		Use:   "tui",
		Short: "Interactive terminal UI for the project (experimental)",
		Args:  cobra.NoArgs,
		RunE: AdaptCmd(func(ctx context.Context, cmd *cobra.Command, _ []string) error {
			return runTUI(ctx, cmd, dockerCli, backendOptions, p, readOnly)
		}),
	}
	cmd.Flags().BoolVar(&readOnly, "read-only", false, "Hide and disable every action that changes the project")
	return cmd
}

func runTUI(ctx context.Context, cmd *cobra.Command, dockerCli command.Cli, backendOptions *BackendOptions, p *ProjectOptions, readOnly bool) error {
	if err := tui.CheckTTY(dockerCli.In().IsTerminal(), dockerCli.Out().IsTerminal()); err != nil {
		return err
	}
	composeCmd, err := findComposeCommand(cmd)
	if err != nil {
		return err
	}
	ansi, err := composeCmd.Flags().GetString("ansi")
	if err != nil {
		return err
	}
	// the deprecated --no-ansi is not honoured: use --ansi never or NO_COLOR
	ansi, err = resolveAnsiMode(cmd, ansi, false)
	if err != nil {
		return err
	}

	hub := sdk.NewHub(sdk.HubConfig{
		NewBackend: func(ep api.EventProcessor) (api.Compose, error) { return newTUIBackend(dockerCli, backendOptions, ep) },
		Open: func(ctx context.Context, t tuiclient.Target) (tuiclient.Client, error) {
			po := targetOptions(p, t)
			project, name, err := po.projectOrName(ctx, dockerCli)
			if err != nil {
				return nil, err
			}
			if project == nil && name == "" {
				return nil, errors.New("no project name")
			}
			return newTUIClient(dockerCli, backendOptions, po, project, name), nil
		},
		Dir: workingDir(),
	})

	// Like every command, tui opens the project of the current directory (or
	// of -f / -p). Where there is none, it starts on the list of the engine's
	// projects instead of failing.
	var c tuiclient.Client
	var notice string
	project, name, err := p.projectOrName(ctx, dockerCli)
	switch {
	case err == nil:
		c = newTUIClient(dockerCli, backendOptions, p, project, name)
	case p.explicitFile() || p.ProjectName != "":
		return err
	case errdefs.IsNotFoundError(err):
		// no compose file here: nothing to explain, the list says it
	default:
		notice = "the Compose file of this directory cannot be loaded: " + err.Error()
	}

	capture := tui.CaptureLogrus(200)
	defer capture.Restore(dockerCli.Err())
	return tui.Run(ctx, c, tui.Options{
		// Bubble Tea needs the real terminal files (raw mode, size), which the
		// CLI's stream wrappers don't expose.
		In:       os.Stdin,
		Out:      os.Stdout,
		NoColor:  ansi == "never" || os.Getenv("NO_COLOR") != "",
		ASCII:    !utf8Locale(),
		Hub:      hub,
		Notice:   notice,
		ReadOnly: readOnly,
	})
}

// newTUIBackend builds a Compose service that cannot write to the screen the
// TUI owns: no prompt, no stream, and the progress display of the CLI is
// replaced by the processor of the operation (gaps G7, G15).
func newTUIBackend(dockerCli command.Cli, backendOptions *BackendOptions, ep api.EventProcessor) (api.Compose, error) {
	opts := slices.Clone(backendOptions.Options)
	opts = append(opts,
		compose.WithEventProcessor(ep),
		compose.WithPrompt(func(context.Context, string, bool) (bool, error) {
			return false, errors.New("confirmation is not available in the TUI")
		}),
		compose.WithStreams(io.Discard, io.Discard, strings.NewReader("")),
	)
	return compose.NewComposeService(dockerCli, opts...)
}

func newTUIClient(dockerCli command.Cli, backendOptions *BackendOptions, p *ProjectOptions, project *types.Project, name string) tuiclient.Client {
	return sdk.New(sdk.Config{
		Project: project,
		Name:    name,
		NewBackend: func(ep api.EventProcessor) (api.Compose, error) {
			return newTUIBackend(dockerCli, backendOptions, ep)
		},
		Ping: func(ctx context.Context) error {
			_, err := dockerCli.Client().Ping(ctx, client.PingOptions{})
			return err
		},
		Inspect: func(ctx context.Context, id string) (container.InspectResponse, error) {
			r, err := dockerCli.Client().ContainerInspect(ctx, id, client.ContainerInspectOptions{})
			return r.Container, err
		},
		LoadProject: func(ctx context.Context) (*types.Project, error) {
			// the same load as `up` (gap G8): full model, environment resolved
			backend, err := compose.NewComposeService(dockerCli)
			if err != nil {
				return nil, err
			}
			full, _, err := p.ToProject(ctx, dockerCli, backend, nil, skipUnsupportedAttributesWarning, cli.WithoutEnvironmentResolution)
			if err != nil {
				return nil, err
			}
			return full.WithServicesEnvironmentResolved(true)
		},
		Context: dockerCli.CurrentContext(),
		Host:    dockerCli.DockerEndpoint().Host,
	})
}

// targetOptions are the project options that open t: its Compose files when
// they exist here (the working directory's default file is discovered, so
// that overrides are merged as usual), else its name alone (label-only).
func targetOptions(base *ProjectOptions, t tuiclient.Target) *ProjectOptions {
	po := &ProjectOptions{ProjectName: t.Name, Profiles: base.Profiles, EnvFiles: base.EnvFiles, Compatibility: base.Compatibility, Offline: base.Offline, All: base.All}
	if len(t.ConfigFiles) == 0 {
		return po
	}
	for _, f := range t.ConfigFiles {
		if _, err := os.Stat(f); err != nil {
			return po // files of another machine: the containers' labels are all there is
		}
	}
	if len(t.ConfigFiles) == 1 && t.WorkingDir == workingDir() && isDiscoveredIn(t.WorkingDir, t.ConfigFiles[0]) {
		return po // discovered in the working directory, like any command
	}
	po.ConfigPaths = t.ConfigFiles
	return po
}

// isDiscoveredIn reports whether file is the one Compose picks by itself in
// dir: the first existing default name, not just any of them.
func isDiscoveredIn(dir, file string) bool {
	for _, n := range tuiclient.ComposeFileNames {
		if st, err := os.Stat(filepath.Join(dir, n)); err == nil && !st.IsDir() {
			return filepath.Base(file) == n
		}
	}
	return false
}

func workingDir() string {
	wd, _ := os.Getwd()
	return wd
}

// utf8Locale reports whether the environment announces a UTF-8 locale.
// Windows terminals are assumed to handle UTF-8.
func utf8Locale() bool {
	if os.PathSeparator == '\\' {
		return true
	}
	for _, k := range []string{"LC_ALL", "LC_CTYPE", "LANG"} {
		if v := os.Getenv(k); v != "" {
			v = strings.ToLower(v)
			return strings.Contains(v, "utf-8") || strings.Contains(v, "utf8")
		}
	}
	return false
}
