# Compose SDK gaps found while building the Deck

Compose is treated as a black box: nothing in `pkg/compose`, `pkg/api`,
`internal/*` (other than `internal/tui`) or existing commands was modified.
Everything missing is listed here with the UX it blocks and the workaround
in use. The ids G1–G13 come from `UX_PROPOSALS.md` §1.10; G14 and later were
found during implementation.

| Id | Missing | Blocks (Deck) | Workaround | Status |
|----|---------|---------------|------------|--------|
| G1 | No stats API (CPU/MEM) | CPU/MEM columns, Stats tab | Engine `ContainerStats` via `dockerCli.Client()`, math copied from `cmd/compose/stats_projects.go` | not done (backlog I11) |
| G2 | No health-probe log, `OOMKilled`, `State.Error` | Health tab (J2) | Engine `ContainerInspect` on demand | in use (`Inspect`, Health tab) |
| G3 | Watch reports free text through `LogTo`; no structured events; rebuilds emit bare `On()` | Watch lane (J5) | Parse the `#watch` lines (`sdk.parseWatch`), pinned by `TestParseWatch` | in use |
| G4 | `EventProcessor.On` carries no operation identity | per-operation progress | One `api.Compose` per operation, each with its own processor (`sdk.Client.Restart`) | in use |
| G5 | Following `Logs` returns by itself when no container is left (empty project, recreate of the last service) | continuous log view | The model re-arms the stream with a backoff (`streamEndedMsg` → `retryMsg`), `since` = end of the previous stream | in use |
| G6 | stdout and stderr are merged before the `LogConsumer` | colouring stderr | none, accepted | accepted |
| G7 | The default prompt, `Remove`, `Wait` and dry-run write to `os.Stdout`; `logrus` writes to stderr from many call sites | screen corruption | `WithPrompt` (always refuses), `WithStreams(io.Discard, io.Discard, empty)`, `logrus.SetOutput` into an in-app buffer flushed to stderr on exit (`tui.CaptureLogrus`) | in use |
| G8 | CLI preprocessing for `up` lives in `cmd/compose` (`createOptions.Apply`, `upOptions.apply`, `applyPlatforms`, `--build` as pull policy) | exact `up -d` parity (J1) | mirror the CLI defaults (recreate diverged, inherit, builds with deps); `applyPlatforms` and `--scale`/`--pull` are not mirrored | in use, partial |
| G9 | `Up` rejects `Watch` without `Attach`; cancelling an attached `Up` stops the stack | detached up + watch (J5) | detached `Up`, then `Watch()` in its own context; `W` again cancels only that context | in use |
| G10 | `Events` does not reconnect | resilience | re-subscribe with `Since` = last event seen (`model.lastEvent`) | in use |
| G11 | No networks listing | Resources panel | Engine `NetworkList` with the project label | planned |
| G12 | Project resolution helpers are unexported in `cmd/compose` | same `-f`/`-p`/`.env` behaviour | the adapter `cmd/compose/tui.go` lives in package `compose` and calls `projectOrName` | in use |
| G13 | No engine connectivity helper | engine-lost state | Engine `Ping` through `dockerCli.Client()` | in use |
| G14 | The log consumer gets only the short container name (`worker-1`): no service, no container ID | per-service colour and filter of the log stream | derive the service by trimming `-<n>`. Wrong when a service name itself ends in `-<digits>` (e.g. a service called `db-1`) | in use |
| G15 | The CLI's `--ansi`/`NO_COLOR`/progress setup is applied in `RootCommand`'s pre-run on `backendOptions`; its event processor writes to the terminal | clean screen | the adapter appends its own `WithEventProcessor` after the CLI's options (later options win) | in use |
| G16 | `docker/cli` stream wrappers (`dockerCli.In()/Out()`) do not satisfy Bubble Tea's file interface (raw mode, size) | terminal setup | the adapter passes `os.Stdin`/`os.Stdout`; TTY checks still use the CLI's streams | in use |
| G17 | `docker compose watch` takes a per-project pidfile lock (`internal/locker`) so two watchers cannot run; the SDK does not | `W` while another `docker compose watch` runs | none: both watch the same files. Not taken to stay out of `internal/*` | open |
| G18 | `List` returns `ConfigFiles` as one comma-separated string | project list | split on `,` (breaks on a path containing a comma) | in use |
| G19 | No SDK call tells whether a project's Compose files still exist or whether a service has a healthcheck/depends_on without loading the model | label-only projects (opened from the engine list on another machine) show no dependencies, no healthcheck hints | label-only mode; the Health tab asks the engine | accepted |
