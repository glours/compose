# Gaps: what the TUI needs from Compose and does not get

Compose is treated as a black box (no change to `pkg/compose`, `pkg/api` or
`internal/*` other than `internal/tui`). Each gap lists what is missing, which UX
feature it blocks, and the workaround used.

| Id | Missing | Blocks | Workaround |
|----|---------|--------|------------|
| G1 | No stats API (CPU/MEM) | CPU/MEM columns, sort by cpu/mem | Engine `ContainerStats`, math copied from `cmd/compose/stats_projects.go` (unexported) |
| G2 | No health-probe log, `OOMKilled`, `State.Error` | "Why is it unhealthy?" (J2) | Engine `ContainerInspect` on demand |
| G3 | `Watch` reports free text through `LogTo`; no structured events or per-service state | Watch view | Parse `#watch` lines; pinned by tests (brittle) |
| G4 | `EventProcessor.On` carries no operation identity | Per-operation progress | One `api.Compose` per operation |
| G5 | Following `Logs` returns when no tracked container is left | Continuous logs across recreate | Re-arm loop driven by events |
| G6 | stdout and stderr are merged before the `LogConsumer` | Colouring stderr lines | None, accepted |
| G7 | Default prompt, `Remove`, `Wait`, dry-run write to `os.Stdout`; `logrus` writes to stderr from many call sites | Screen corruption | `WithPrompt`, `WithStreams`, `logrus.SetOutput` to a sink |
| G8 | CLI-layer `up` preprocessing lives in `cmd/compose` | Exact `up -d` parity | Mirror CLI defaults (`Inherit`, `Recreate: diverged`, `Build{Deps}`) |
| G9 | `Up` rejects `Watch` without `Attach`; cancelling an attached `Up` stops the stack | Detached up + watch | Detached `Up`, then `Watch` in its own context |
| G10 | `Events` does not reconnect | Resilience | Re-subscribe with `Since` |
| G11 | No network listing | Resources view | Engine `NetworkList` |
| G12 | Project-resolution helpers unexported in `cmd/compose` | Same `-f/-p/.env` behaviour | Adapter file in package `compose` |
| G13 | No engine-connectivity helper | Engine-lost state | Engine `Ping` |
| G14 | `api.Stack` has no working dir / env files | Opening another project exactly like its own CLI | Config files from `Stack.ConfigFiles`; project directory = directory of the first file; label-only fallback |
| G15 | No SDK helper for the ANSI mode / TTY of the CLI | `--ansi never` | Adapter reads the root flags |
| G16 | `ContainerSummary` has no restart count | RST column, crash-loop detection | `ContainerInspect` on demand (iteration), `↻` from the state meanwhile |
| G17 | `ContainerSummary` has no started-at / uptime | AGE column | `Created` only |
| G18 | `LoadProject` always merges the process environment (`WithOsEnv`). `COMPOSE_PROJECT_NAME`, `COMPOSE_FILE` and `COMPOSE_PROFILES` from the shell, or copied from the working directory's `.env` by the CLI pre-run, apply to every other project that is loaded, and the environment name beats the `name:` of the file | Opening a browsed project exactly like `cd dir && docker compose` | Explicit `ConfigPaths` and `WorkingDir`; the name is resolved with compose-go (`cli.NewProjectOptions` without `WithOsEnv`: `.env` of the directory, then `name:`, then the directory name) and passed as `ProjectName`; other inherited `COMPOSE_*` variables are reported as a warning (residual: `COMPOSE_FILE`/`COMPOSE_PROFILES` set in the target's own `.env` are not honoured). Pinned by sdk tests |
| G19 | No SDK API for compose-file discovery: which files `docker compose` picks in a directory (and that it walks up to the parents) | The browser's "is this a project directory" and opening a directory | File-name lists mirrored in `composeclient` and compared with compose-go's `cli.DefaultFileNames` in a test; a directory without its own candidate is never opened (no walk-up) |
| G20 | `api.Stack.Status` is a formatted string (`running(2), exited(1)`), with no per-state counts or service count | The status glyph and the details of the projects list | The string is parsed (`stackState`), pinned by tests, with the raw text as fallback |
| G24 | `api.Resource` events are keyed by resource id ("Container shop-api-1", "Image busybox:1.37"), not by service, and carry no operation identity | Per-service progress of up / pull / build | Map containers to services by name (`<project>-<service>-<n>`), images by the model's image name; folded per operation in `ui/ops.go` |
| G22 | Load errors are plain strings: YAML syntax errors carry a line but no file, schema errors a path, interpolation errors a model path; nothing says which of several files is at fault | A clear "file:line — reason" for an invalid compose file | `ParseLoadError` reads the text (pinned by tests); with several files an unnamed error is shown without a file |
| G26 | No API lists the files a loaded model depends on (`include`, `extends`, `env_file`) | Detecting that the model on screen is stale | `Stamp` watches the compose files and the project's `.env` only |
| G23 | Operation errors are plain strings from the daemon, BuildKit or the SDK, with no type or code | Telling a port conflict, a missing image, an auth failure or a failed build apart | `classifyOpError` matches the text (pinned against real messages in `ui/testdata/errors`); unknown errors keep their first line |
| G21 | No plan / diff API: which containers an `up` would recreate depends on a config hash that is internal (`internal/confighash`). `WithDryRun` + `WithStreams` silently stops being dry (`NewComposeService` re-wraps the original CLI for the streams) | "Config changed: up will recreate X" | A dry-run `up` with the events collected, built without streams, guarded by an e2e test; costs one more Compose initialisation per preview |
| G25 | Preparing a job to be run (profile, dependencies, `manual: false` check) is CLI-only (`materializeManualJob` in `cmd/compose`) | `t` on a job | The adapter file passes the CLI's function to the sdk (`Config.PrepareJob`) |
| G27 | The logs API does not select the containers of one-off / job runs | Logs of a job's last run | The engine's `ContainerLogs` for the containers asked (`LogRequest.Containers`), demultiplexed unless the container has a TTY |
| G28 | No public helper runs a child `docker compose` against the same endpoint and project (`shellout.go` is unexported) | Hand-off (`exec`, `run -it`, `attach`) and the read-only commands run as the classic command | The adapter re-implements the endpoint/environment handling (`DOCKER_CONTEXT` or `DOCKER_HOST`, the plugin env var removed) and injects `Config.Self` |
| G29 | The output formatting and flag preprocessing of `ps`, `config`, `images`, `top`, `port`, `stats`, `publish`, `commit`, `cp`, `watch` live in `cmd/compose`, not in `pkg/api` | Showing exactly what the CLI prints, and every flag, without re-implementing them | The classic command runs as a child process (`self`/`view`) and its output is shown as is |
| G30 | No per-project stats stream in the API (extends G1) | CPU/MEM columns for 50+ containers | Engine `ContainerStats` for the visible running rows only, bounded concurrency |
