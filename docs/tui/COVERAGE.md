# Compose CLI coverage of the Deck

<!-- Generated from internal/tui/client/verbs_table.go by TestCoverageDoc: do not edit.
     Regenerate with: TUI_UPDATE_DOCS=1 go test ./internal/tui/client -run TestCoverageDoc -->

Every command and every non-hidden flag of the `docker compose` CLI, with how the Deck runs it.
`cmd/compose/tui_test.go` walks the real command tree and fails when a command or a flag is
missing here, so this matrix follows Compose.

* **via**: `sdk` = the public Compose SDK (native progress and results); `cli` = the `docker compose`
  binary run in the background and captured (no SDK call, or the CLI preprocesses what we would copy);
  `handoff` = the TUI suspends and the binary runs on the real terminal (interactive); `n/a` = no sense in a TUI.
* **status**: `covered`, `partial` (the verb runs, some flags do not yet), `todo`, `n/a` (justified).
* The exact command line is shown by the Deck before anything runs (palette, forms, dialogs, activity).

**Summary**: 44 commands: 0 covered, 10 partial, 30 todo, 4 n/a. 213 flags: 18 covered, 192 todo, 3 n/a.

## Commands

| command | status | via | key | journey | exact command line | note |
|---|---|---|---|---|---|---|
| `docker compose (global flags)` | partial | sdk |  |  | `docker compose [-f FILE] [-p NAME] [--profile P] [--env-file F] [--project-directory D] [--dry-run] [--parallel N] [--ansi MODE] [--progress MODE] [--compatibility] [--all-resources]` | global flags, honoured for the whole session when given on the command line; dry-run is honoured but not yet shown on screen |
| `docker compose alpha` | n/a | n/a |  |  |  | experimental parent command (hidden in the CLI) |
| `docker compose alpha generate` | todo | sdk |  |  | `docker compose alpha generate [--name N] [--project-dir D] [--format yaml\|json] [CONTAINER...]` |  |
| `docker compose alpha viz` | todo | sdk |  |  | `docker compose alpha viz [--image] [--networks] [--ports] [--indentation-size N] [--spaces]` |  |
| `docker compose attach` | todo | handoff |  |  | `docker compose attach [--index N] [--detach-keys K] [--no-stdin] [--sig-proxy=false] SERVICE` |  |
| `docker compose bridge` | n/a | n/a |  |  |  | parent of bridge convert and bridge transformations; has no behaviour of its own |
| `docker compose bridge convert` | todo | cli |  |  | `docker compose bridge convert [-o DIR] [-t TRANSFORMATION] [--templates DIR] [-y]` |  |
| `docker compose bridge transformations` | n/a | n/a |  |  |  | parent of list and create |
| `docker compose bridge transformations create` | todo | cli |  |  | `docker compose bridge transformations create [-f IMAGE] PATH` |  |
| `docker compose bridge transformations list` | todo | cli |  |  | `docker compose bridge transformations list [--format F] [-q]` |  |
| `docker compose build` | todo | sdk |  |  | `docker compose build [--no-cache] [--pull] [--push] [--build-arg K=V] [--with-dependencies] [SERVICE...]` |  |
| `docker compose commit` | todo | sdk |  |  | `docker compose commit [-a AUTHOR] [-c CHANGE] [-m MSG] [--pause=false] [--index N] SERVICE [IMAGE]` |  |
| `docker compose config` | todo | cli |  |  | `docker compose config [--format F] [--services\|--volumes\|--networks\|--profiles\|--images\|--models] [-o FILE]` | no SDK call: the project is loaded by compose-go, the rest is the CLI |
| `docker compose cp` | todo | sdk |  |  | `docker compose cp [-a] [-L] [--all] [--index N] SRC DEST` |  |
| `docker compose create` | todo | sdk |  |  | `docker compose create [--build\|--no-build] [--pull P] [--force-recreate\|--no-recreate] [--scale S=N] [SERVICE...]` |  |
| `docker compose down` | partial | sdk | `D` | J6 | `docker compose down [--volumes] [--rmi local\|all] [--remove-orphans] [-t N]` |  |
| `docker compose events` | todo | sdk |  |  | `docker compose events [--json] [--since T] [--until T] [SERVICE...]` |  |
| `docker compose exec` | todo | handoff |  |  | `docker compose exec [-u USER] [-w DIR] [-e K=V] [--index N] [--privileged] [-T] SERVICE COMMAND` |  |
| `docker compose export` | todo | sdk |  |  | `docker compose export [--index N] -o FILE SERVICE` |  |
| `docker compose images` | todo | sdk |  |  | `docker compose images [--format F] [-q] [SERVICE...]` |  |
| `docker compose kill` | todo | sdk |  |  | `docker compose kill [-s SIGNAL] [--remove-orphans] [SERVICE...]` |  |
| `docker compose logs` | partial | sdk | `enter` | J3 | `docker compose logs [-f] [-n N] [--since T] [--until T] [-t] [--no-color] [--no-log-prefix] [--index N] [SERVICE...]` | fixed value: tail is always 200, not selectable yet; the logs panel is the live, merged, filtered view; `docker compose logs -f` as a raw stream is a hand-off |
| `docker compose ls` | partial | sdk | `P` | H0 | `docker compose ls [-a] [--filter F] [--format F] [-q]` | fixed value: the projects list always shows all (-a), not selectable |
| `docker compose pause` | todo | sdk |  |  | `docker compose pause [SERVICE...]` |  |
| `docker compose port` | todo | sdk |  |  | `docker compose port [--protocol tcp\|udp] [--index N] SERVICE PRIVATE_PORT` |  |
| `docker compose ps` | partial | sdk | `panel` | J1 | `docker compose ps [-a] [--filter F] [--format F] [--status S] [--services] [--orphans] [-q] [--no-trunc] [SERVICE...]` | fixed values: the panel always lists all (-a) and orphans, not selectable; the services panel is a live ps -a |
| `docker compose publish` | todo | sdk |  |  | `docker compose publish [--app] [--oci-version V] [--resolve-image-digests] [--with-env] [-y] REPOSITORY` |  |
| `docker compose pull` | todo | sdk |  |  | `docker compose pull [--policy P] [--ignore-pull-failures] [--ignore-buildable] [--include-deps] [-q] [SERVICE...]` |  |
| `docker compose push` | todo | sdk |  |  | `docker compose push [--ignore-push-failures] [--include-deps] [-q] [SERVICE...]` |  |
| `docker compose restart` | partial | sdk | `r` | J4 | `docker compose restart [-t N] [--no-deps] [SERVICE...]` |  |
| `docker compose rm` | todo | sdk |  |  | `docker compose rm [-s] [-f] [-v] [SERVICE...]` |  |
| `docker compose run` | todo | handoff |  |  | `docker compose run [--rm] [-d] [-e K=V] [-u USER] [-w DIR] [-v VOL] [-p PORT] [--entrypoint E] [--no-deps] SERVICE [COMMAND]` |  |
| `docker compose scale` | todo | sdk |  |  | `docker compose scale [--no-deps] SERVICE=NUM...` |  |
| `docker compose start` | partial | sdk | `S` | J9 | `docker compose start [--wait] [--wait-timeout N] [SERVICE...]` |  |
| `docker compose stats` | todo | handoff |  |  | `docker compose stats [--no-stream] [--format F] [-a] [--no-trunc] [SERVICE...]` | no SDK call (gap G1); the live view is a hand-off, `--no-stream` is captured |
| `docker compose stop` | partial | sdk | `s` | J8 | `docker compose stop [-t N] [SERVICE...]` |  |
| `docker compose top` | todo | sdk |  |  | `docker compose top [SERVICE...]` |  |
| `docker compose tui` | n/a | n/a |  |  |  | this is the TUI; `--read-only` is its own flag and is honoured |
| `docker compose unpause` | todo | sdk |  |  | `docker compose unpause [SERVICE...]` |  |
| `docker compose up` | partial | sdk | `U` | J1 | `docker compose up -d [--build\|--no-build] [--pull P] [--force-recreate\|--no-recreate] [--remove-orphans] [--scale S=N] [--wait] [SERVICE...]` |  |
| `docker compose version` | todo | cli |  |  | `docker compose version [--short] [--format F]` | no SDK call: printed by the CLI |
| `docker compose volumes` | todo | sdk |  |  | `docker compose volumes [--format F] [-q] [SERVICE...]` |  |
| `docker compose wait` | todo | sdk |  |  | `docker compose wait [--down-project] SERVICE...` |  |
| `docker compose watch` | partial | sdk | `W` | J5 | `docker compose watch [--no-up] [--prune] [--quiet] [SERVICE...]` | fixed value: prune is always on, not selectable yet |

Not commands of the project: `completion` (shell integration of the docker CLI: use docker compose completion in a shell); `help` (the Deck has its own help (?) and the palette shows the exact command of every verb).

## Flags

### global flags

| flag | kind | status | via | note |
|---|---|---|---|---|
| `--all-resources` | bool | covered | sdk |  |
| `--ansi` | choice auto/never/always | covered | sdk |  |
| `--compatibility` | bool | covered | sdk |  |
| `--dry-run` | bool | covered | sdk |  |
| `--env-file` | list | covered | sdk |  |
| `--file` | list | covered | sdk |  |
| `--parallel` | int | covered | sdk |  |
| `--profile` | list | covered | sdk |  |
| `--progress` | choice auto/tty/plain/json/quiet | n/a | n/a | the Deck draws its own progress (activity lanes, row texts); use docker compose --progress in a shell |
| `--project-directory` | text | todo | sdk |  |
| `--project-name` | text | covered | sdk |  |

### docker compose alpha generate

| flag | kind | status | via | note |
|---|---|---|---|---|
| `--format` | choice yaml/json | todo | sdk |  |
| `--name` | text | todo | sdk |  |
| `--project-dir` | text | todo | sdk |  |

### docker compose alpha viz

| flag | kind | status | via | note |
|---|---|---|---|---|
| `--image` | bool | todo | sdk |  |
| `--indentation-size` | int | todo | sdk |  |
| `--networks` | bool | todo | sdk |  |
| `--ports` | bool | todo | sdk |  |
| `--spaces` | bool | todo | sdk |  |

### docker compose attach

| flag | kind | status | via | note |
|---|---|---|---|---|
| `--detach-keys` | text | todo | handoff |  |
| `--index` | int | todo | handoff |  |
| `--no-stdin` | bool | todo | handoff |  |
| `--sig-proxy` | bool | todo | handoff |  |

### docker compose bridge convert

| flag | kind | status | via | note |
|---|---|---|---|---|
| `--output` | text | todo | cli |  |
| `--templates` | text | todo | cli |  |
| `--transformation` | list | todo | cli |  |
| `--yes` | bool | todo | cli |  |

### docker compose bridge transformations create

| flag | kind | status | via | note |
|---|---|---|---|---|
| `--from` | text | todo | cli |  |

### docker compose bridge transformations list

| flag | kind | status | via | note |
|---|---|---|---|---|
| `--format` | choice table/json | todo | cli |  |
| `--quiet` | bool | todo | cli |  |

### docker compose build

| flag | kind | status | via | note |
|---|---|---|---|---|
| `--build-arg` | list | todo | sdk |  |
| `--builder` | text | todo | cli |  |
| `--check` | bool | todo | cli |  |
| `--memory` | text | todo | cli |  |
| `--no-cache` | bool | todo | sdk |  |
| `--print` | bool | todo | cli |  |
| `--provenance` | text | todo | cli |  |
| `--pull` | bool | todo | sdk |  |
| `--push` | bool | todo | sdk | asks to confirm. |
| `--quiet` | bool | todo | sdk |  |
| `--sbom` | text | todo | cli |  |
| `--ssh` | text | todo | cli |  |
| `--with-dependencies` | bool | todo | sdk |  |

### docker compose commit

| flag | kind | status | via | note |
|---|---|---|---|---|
| `--author` | text | todo | sdk |  |
| `--change` | list | todo | sdk |  |
| `--index` | int | todo | sdk |  |
| `--message` | text | todo | sdk |  |
| `--pause` | bool | todo | sdk |  |

### docker compose config

| flag | kind | status | via | note |
|---|---|---|---|---|
| `--environment` | bool | todo | cli |  |
| `--format` | choice yaml/json | todo | cli |  |
| `--hash` | text | todo | cli |  |
| `--images` | bool | todo | cli |  |
| `--lock-image-digests` | bool | todo | cli |  |
| `--models` | bool | todo | cli |  |
| `--networks` | bool | todo | cli |  |
| `--no-consistency` | bool | todo | cli |  |
| `--no-env-resolution` | bool | todo | cli |  |
| `--no-interpolate` | bool | todo | cli |  |
| `--no-normalize` | bool | todo | cli |  |
| `--no-path-resolution` | bool | todo | cli |  |
| `--output` | text | todo | cli | asks to confirm. |
| `--profiles` | bool | todo | cli |  |
| `--quiet` | bool | todo | cli |  |
| `--resolve-image-digests` | bool | todo | cli |  |
| `--services` | bool | todo | cli |  |
| `--variables` | bool | todo | cli |  |
| `--volumes` | bool | todo | cli |  |

### docker compose cp

| flag | kind | status | via | note |
|---|---|---|---|---|
| `--all` | bool | todo | sdk |  |
| `--archive` | bool | todo | sdk |  |
| `--follow-link` | bool | todo | sdk |  |
| `--index` | int | todo | sdk |  |

### docker compose create

| flag | kind | status | via | note |
|---|---|---|---|---|
| `--build` | bool | todo | sdk |  |
| `--force-recreate` | bool | todo | sdk | asks to confirm. |
| `--no-build` | bool | todo | sdk |  |
| `--no-recreate` | bool | todo | sdk |  |
| `--pull` | choice always/missing/never/build | todo | sdk |  |
| `--quiet-pull` | bool | todo | sdk |  |
| `--remove-orphans` | bool | todo | sdk | asks to confirm. |
| `--scale` | list | todo | sdk |  |
| `--yes` | bool | todo | sdk |  |

### docker compose down

| flag | kind | status | via | note |
|---|---|---|---|---|
| `--remove-orphans` | bool | covered | sdk |  |
| `--rmi` | choice local/all | covered | sdk | destroys data: red form, armed delay. |
| `--timeout` | int | todo | sdk |  |
| `--volumes` | bool | covered | sdk | destroys data: red form, armed delay. |

### docker compose events

| flag | kind | status | via | note |
|---|---|---|---|---|
| `--json` | bool | todo | sdk |  |
| `--since` | text | todo | sdk |  |
| `--until` | text | todo | sdk |  |

### docker compose exec

| flag | kind | status | via | note |
|---|---|---|---|---|
| `--detach` | bool | todo | cli |  |
| `--env` | list | todo | handoff |  |
| `--index` | int | todo | handoff |  |
| `--no-tty` | bool | todo | handoff |  |
| `--privileged` | bool | todo | handoff |  |
| `--user` | text | todo | handoff |  |
| `--workdir` | text | todo | handoff |  |

### docker compose export

| flag | kind | status | via | note |
|---|---|---|---|---|
| `--index` | int | todo | sdk |  |
| `--output` | text | todo | sdk | asks to confirm. |

### docker compose images

| flag | kind | status | via | note |
|---|---|---|---|---|
| `--format` | text | todo | sdk |  |
| `--quiet` | bool | todo | sdk |  |

### docker compose kill

| flag | kind | status | via | note |
|---|---|---|---|---|
| `--remove-orphans` | bool | todo | sdk | asks to confirm. |
| `--signal` | text | todo | sdk |  |

### docker compose logs

| flag | kind | status | via | note |
|---|---|---|---|---|
| `--follow` | bool | covered | sdk |  |
| `--index` | int | todo | sdk |  |
| `--no-color` | bool | todo | sdk |  |
| `--no-log-prefix` | bool | todo | sdk |  |
| `--since` | text | todo | sdk |  |
| `--tail` | text | covered | sdk |  |
| `--timestamps` | bool | todo | sdk |  |
| `--until` | text | todo | sdk |  |

### docker compose ls

| flag | kind | status | via | note |
|---|---|---|---|---|
| `--all` | bool | covered | sdk |  |
| `--filter` | list | todo | sdk |  |
| `--format` | text | todo | sdk |  |
| `--quiet` | bool | todo | sdk |  |

### docker compose port

| flag | kind | status | via | note |
|---|---|---|---|---|
| `--index` | int | todo | sdk |  |
| `--protocol` | choice tcp/udp | todo | sdk |  |

### docker compose ps

| flag | kind | status | via | note |
|---|---|---|---|---|
| `--all` | bool | covered | sdk |  |
| `--filter` | text | todo | sdk |  |
| `--format` | text | todo | sdk |  |
| `--no-trunc` | bool | todo | sdk |  |
| `--orphans` | bool | covered | sdk |  |
| `--quiet` | bool | todo | sdk |  |
| `--services` | bool | todo | sdk |  |
| `--status` | list | todo | sdk |  |

### docker compose publish

| flag | kind | status | via | note |
|---|---|---|---|---|
| `--app` | bool | todo | sdk |  |
| `--oci-version` | choice 1.0/1.1 | todo | sdk |  |
| `--resolve-image-digests` | bool | todo | sdk |  |
| `--with-env` | bool | todo | sdk |  |
| `--yes` | bool | todo | sdk |  |

### docker compose pull

| flag | kind | status | via | note |
|---|---|---|---|---|
| `--ignore-buildable` | bool | todo | sdk |  |
| `--ignore-pull-failures` | bool | todo | sdk |  |
| `--include-deps` | bool | todo | sdk |  |
| `--policy` | choice always/missing | todo | sdk |  |
| `--quiet` | bool | todo | sdk |  |

### docker compose push

| flag | kind | status | via | note |
|---|---|---|---|---|
| `--ignore-missing` | bool | todo | sdk |  |
| `--include-deps` | bool | todo | sdk |  |
| `--quiet` | bool | todo | sdk |  |

### docker compose restart

| flag | kind | status | via | note |
|---|---|---|---|---|
| `--no-deps` | bool | todo | sdk |  |
| `--timeout` | int | todo | sdk |  |

### docker compose rm

| flag | kind | status | via | note |
|---|---|---|---|---|
| `--force` | bool | todo | sdk | asks to confirm. |
| `--stop` | bool | todo | sdk |  |
| `--volumes` | bool | todo | sdk | destroys data: red form, armed delay. |

### docker compose run

| flag | kind | status | via | note |
|---|---|---|---|---|
| `--build` | bool | todo | handoff |  |
| `--cap-add` | list | todo | handoff |  |
| `--cap-drop` | list | todo | handoff |  |
| `--detach` | bool | todo | cli |  |
| `--entrypoint` | text | todo | handoff |  |
| `--env` | list | todo | handoff |  |
| `--env-from-file` | list | todo | handoff |  |
| `--interactive` | bool | todo | handoff |  |
| `--label` | list | todo | handoff |  |
| `--name` | text | todo | handoff |  |
| `--no-deps` | bool | todo | handoff |  |
| `--no-recreate` | bool | todo | handoff |  |
| `--no-tty` | bool | todo | handoff |  |
| `--publish` | list | todo | handoff |  |
| `--pull` | choice always/missing/never | todo | handoff |  |
| `--quiet` | bool | todo | handoff |  |
| `--quiet-build` | bool | todo | handoff |  |
| `--quiet-pull` | bool | todo | handoff |  |
| `--remove-orphans` | bool | todo | handoff |  |
| `--rm` | bool | todo | handoff |  |
| `--service-ports` | bool | todo | handoff |  |
| `--use-aliases` | bool | todo | handoff |  |
| `--user` | text | todo | handoff |  |
| `--volume` | list | todo | handoff |  |
| `--workdir` | text | todo | handoff |  |

### docker compose scale

| flag | kind | status | via | note |
|---|---|---|---|---|
| `--no-deps` | bool | todo | sdk |  |

### docker compose start

| flag | kind | status | via | note |
|---|---|---|---|---|
| `--wait` | bool | todo | sdk |  |
| `--wait-timeout` | int | todo | sdk |  |

### docker compose stats

| flag | kind | status | via | note |
|---|---|---|---|---|
| `--aggregate` | bool | todo | handoff |  |
| `--all` | bool | todo | handoff |  |
| `--all-projects` | bool | todo | handoff |  |
| `--format` | text | todo | cli |  |
| `--no-stream` | bool | todo | cli |  |
| `--no-trunc` | bool | todo | handoff |  |

### docker compose stop

| flag | kind | status | via | note |
|---|---|---|---|---|
| `--timeout` | int | todo | sdk |  |

### docker compose tui

| flag | kind | status | via | note |
|---|---|---|---|---|
| `--read-only` | bool | n/a | n/a | flag of the TUI itself: set at startup, shown as a READ-ONLY pill |

### docker compose up

| flag | kind | status | via | note |
|---|---|---|---|---|
| `--abort-on-container-exit` | bool | todo | handoff |  |
| `--abort-on-container-failure` | bool | todo | handoff |  |
| `--always-recreate-deps` | bool | todo | sdk |  |
| `--attach` | list | todo | handoff |  |
| `--attach-dependencies` | bool | todo | handoff |  |
| `--build` | bool | todo | sdk |  |
| `--detach` | bool | n/a | n/a | the Deck always runs up detached; the attached mode is the hand-off of the flags below |
| `--exit-code-from` | text | todo | handoff |  |
| `--force-recreate` | bool | todo | sdk | asks to confirm. |
| `--menu` | bool | todo | handoff |  |
| `--no-attach` | list | todo | handoff |  |
| `--no-build` | bool | todo | sdk |  |
| `--no-color` | bool | todo | handoff |  |
| `--no-deps` | bool | todo | sdk |  |
| `--no-log-prefix` | bool | todo | handoff |  |
| `--no-recreate` | bool | todo | sdk |  |
| `--no-start` | bool | todo | sdk |  |
| `--pull` | choice always/missing/never/build | todo | sdk |  |
| `--quiet-build` | bool | todo | sdk |  |
| `--quiet-pull` | bool | todo | sdk |  |
| `--remove-orphans` | bool | todo | sdk | asks to confirm. |
| `--renew-anon-volumes` | bool | todo | sdk | destroys data: red form, armed delay. |
| `--scale` | list | todo | sdk |  |
| `--timeout` | int | todo | sdk |  |
| `--timestamps` | bool | todo | handoff |  |
| `--wait` | bool | todo | sdk |  |
| `--wait-timeout` | int | todo | sdk |  |
| `--watch` | bool | todo | sdk |  |
| `--yes` | bool | todo | sdk |  |

### docker compose version

| flag | kind | status | via | note |
|---|---|---|---|---|
| `--format` | choice pretty/json | todo | cli |  |
| `--short` | bool | todo | cli |  |

### docker compose volumes

| flag | kind | status | via | note |
|---|---|---|---|---|
| `--format` | text | todo | sdk |  |
| `--quiet` | bool | todo | sdk |  |

### docker compose wait

| flag | kind | status | via | note |
|---|---|---|---|---|
| `--down-project` | bool | todo | sdk | destroys data: red form, armed delay. |

### docker compose watch

| flag | kind | status | via | note |
|---|---|---|---|---|
| `--no-up` | bool | todo | sdk |  |
| `--prune` | bool | covered | sdk |  |
| `--quiet` | bool | todo | sdk |  |
