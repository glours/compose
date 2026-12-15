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

// Verbs is the matrix: every command of the Compose CLI and how the Deck
// covers it. Statuses are claims, kept honest by the tests: a verb is
// Available only when a key runs it, and Done lists what its form supports.
var Verbs = []Verb{
	{
		Path: "", Via: ViaSDK, Available: true, Note: "global flags, honoured for the whole session when given on the command line; dry-run is honoured but not yet shown on screen",
		CLI: "docker compose [-f FILE] [-p NAME] [--profile P] [--env-file F] [--project-directory D] [--dry-run] [--parallel N] [--ansi MODE] [--progress MODE] [--compatibility] [--all-resources]",
		Flags: parseFlags(
			"all-resources:b ansi:c=auto|never|always compatibility:b dry-run:b env-file:l file:l parallel:i profile:l ",
			"progress:c=auto|tty|plain|json|quiet project-directory:t project-name:t",
		),
		Done: []string{"file", "project-name", "profile", "env-file", "compatibility", "all-resources", "parallel", "dry-run", "ansi"},
		FlagNA: map[string]string{
			"progress": "the Deck draws its own progress (activity lanes, row texts); use docker compose --progress in a shell",
		},
	},
	{
		Path: "attach", Via: ViaHandoff, CLI: "docker compose attach [--index N] [--detach-keys K] [--no-stdin] [--sig-proxy=false] SERVICE",
		Flags: parseFlags("detach-keys:t index:i no-stdin:b sig-proxy:b"),
	},
	{
		Path: "bridge", Via: ViaNA, Note: "parent of bridge convert and bridge transformations; has no behaviour of its own",
	},
	{
		Path: "bridge convert", Via: ViaCLI, CLI: "docker compose bridge convert [-o DIR] [-t TRANSFORMATION] [--templates DIR] [-y]",
		Flags: parseFlags("output:t templates:t transformation:l yes:b"),
	},
	{
		Path: "bridge transformations", Via: ViaNA, Note: "parent of list and create",
	},
	{
		Path: "bridge transformations create", Via: ViaCLI, CLI: "docker compose bridge transformations create [-f IMAGE] PATH",
		Flags: parseFlags("from:t"),
	},
	{
		Path: "bridge transformations list", Via: ViaCLI, CLI: "docker compose bridge transformations list [--format F] [-q]",
		Flags: parseFlags("format:c=table|json quiet:b"),
	},
	{
		Path: "build", Via: ViaSDK, CLI: "docker compose build [--no-cache] [--pull] [--push] [--build-arg K=V] [--with-dependencies] [SERVICE...]",
		Flags:   parseFlags("build-arg:l builder:t check:b memory:t no-cache:b print:b provenance:t pull:b push:b! quiet:b sbom:t ssh:t with-dependencies:b"),
		FlagVia: map[Via][]string{ViaCLI: {"check", "print", "provenance", "sbom", "ssh", "memory", "builder"}},
	},
	{
		Path: "commit", Via: ViaSDK, CLI: "docker compose commit [-a AUTHOR] [-c CHANGE] [-m MSG] [--pause=false] [--index N] SERVICE [IMAGE]",
		Flags: parseFlags("author:t change:l index:i message:t pause:b"),
	},
	{
		Path: "config", Via: ViaCLI, Note: "no SDK call: the project is loaded by compose-go, the rest is the CLI",
		CLI: "docker compose config [--format F] [--services|--volumes|--networks|--profiles|--images|--models] [-o FILE]",
		Flags: parseFlags(
			"environment:b format:c=yaml|json hash:t images:b lock-image-digests:b models:b networks:b no-consistency:b ",
			"no-env-resolution:b no-interpolate:b no-normalize:b no-path-resolution:b output:t! profiles:b quiet:b ",
			"resolve-image-digests:b services:b variables:b volumes:b",
		),
		FlagVia: map[Via][]string{ViaCLI: {
			"environment", "hash", "lock-image-digests", "no-consistency", "no-env-resolution", "no-interpolate",
			"no-normalize", "no-path-resolution", "resolve-image-digests", "variables", "output", "quiet",
		}},
	},
	{
		Path: "cp", Via: ViaSDK, Danger: DangerCaution, CLI: "docker compose cp [-a] [-L] [--all] [--index N] SRC DEST",
		Flags: parseFlags("all:b archive:b follow-link:b index:i"),
	},
	{
		Path: "create", Via: ViaSDK, CLI: "docker compose create [--build|--no-build] [--pull P] [--force-recreate|--no-recreate] [--scale S=N] [SERVICE...]",
		Flags: parseFlags("build:b force-recreate:b! no-build:b no-recreate:b pull:c=always|missing|never|build quiet-pull:b remove-orphans:b! scale:l yes:b"),
	},
	{
		Path: "down", Via: ViaSDK, Available: true, Letter: "D", Key: "D", Journey: "J6", Danger: DangerData,
		CLI:   "docker compose down [--volumes] [--rmi local|all] [--remove-orphans] [-t N]",
		Flags: parseFlags("remove-orphans:b rmi:c=local|all!! timeout:i volumes:b!!"),
		Done:  []string{"remove-orphans", "rmi", "volumes"},
	},
	{
		Path: "events", Via: ViaSDK, CLI: "docker compose events [--json] [--since T] [--until T] [SERVICE...]",
		Flags: parseFlags("json:b since:t until:t"),
	},
	{
		Path: "exec", Via: ViaHandoff, Key: "", CLI: "docker compose exec [-u USER] [-w DIR] [-e K=V] [--index N] [--privileged] [-T] SERVICE COMMAND",
		Flags:   parseFlags("detach:b env:l index:i no-tty:b privileged:b user:t workdir:t"),
		FlagVia: map[Via][]string{ViaCLI: {"detach"}},
	},
	{
		Path: "export", Via: ViaSDK, Danger: DangerCaution, CLI: "docker compose export [--index N] -o FILE SERVICE",
		Flags: parseFlags("index:i output:t!"),
	},
	{
		Path: "images", Via: ViaSDK, CLI: "docker compose images [--format F] [-q] [SERVICE...]",
		Flags: parseFlags("format:t quiet:b"),
	},
	{
		Path: "kill", Via: ViaSDK, Danger: DangerCaution, CLI: "docker compose kill [-s SIGNAL] [--remove-orphans] [SERVICE...]",
		Flags: parseFlags("remove-orphans:b! signal:t"),
	},
	{
		Path: "logs", Via: ViaSDK, Available: true, Letter: "l", Key: "enter", Journey: "J3",
		CLI:   "docker compose logs [-f] [-n N] [--since T] [--until T] [-t] [--no-color] [--no-log-prefix] [--index N] [SERVICE...]",
		Flags: parseFlags("follow:b index:i no-color:b no-log-prefix:b since:t tail:t timestamps:b until:t"),
		Done:  []string{"follow", "tail"},
		Note:  "fixed value: tail is always 200, not selectable yet; the logs panel is the live, merged, filtered view; `docker compose logs -f` as a raw stream is a hand-off",
	},
	{
		Path: "ls", Via: ViaSDK, Available: true, Letter: "P", Key: "P", Journey: "H0", CLI: "docker compose ls [-a] [--filter F] [--format F] [-q]",
		Flags: parseFlags("all:b filter:l format:t quiet:b"),
		Done:  []string{"all"},
		Note:  "fixed value: the projects list always shows all (-a), not selectable",
	},
	{
		Path: "pause", Via: ViaSDK, CLI: "docker compose pause [SERVICE...]",
	},
	{
		Path: "port", Via: ViaSDK, CLI: "docker compose port [--protocol tcp|udp] [--index N] SERVICE PRIVATE_PORT",
		Flags: parseFlags("index:i protocol:c=tcp|udp"),
	},
	{
		Path: "ps", Via: ViaSDK, Available: true, Key: "panel", Journey: "J1", CLI: "docker compose ps [-a] [--filter F] [--format F] [--status S] [--services] [--orphans] [-q] [--no-trunc] [SERVICE...]",
		Flags: parseFlags("all:b filter:t format:t no-trunc:b orphans:b quiet:b services:b status:l"),
		Done:  []string{"all", "orphans"},
		Note:  "fixed values: the panel always lists all (-a) and orphans, not selectable; the services panel is a live ps -a",
	},
	{
		Path: "publish", Via: ViaSDK, Danger: DangerCaution, CLI: "docker compose publish [--app] [--oci-version V] [--resolve-image-digests] [--with-env] [-y] REPOSITORY",
		Flags: parseFlags("app:b oci-version:c=1.0|1.1 resolve-image-digests:b with-env:b yes:b"),
	},
	{
		Path: "pull", Via: ViaSDK, CLI: "docker compose pull [--policy P] [--ignore-pull-failures] [--ignore-buildable] [--include-deps] [-q] [SERVICE...]",
		Flags: parseFlags("ignore-buildable:b ignore-pull-failures:b include-deps:b policy:c=always|missing quiet:b"),
	},
	{
		Path: "push", Via: ViaSDK, Danger: DangerCaution, CLI: "docker compose push [--ignore-push-failures] [--include-deps] [-q] [SERVICE...]",
		Flags: parseFlags("ignore-missing:b include-deps:b quiet:b"),
	},
	{
		Path: "restart", Via: ViaSDK, Available: true, Letter: "r", Key: "r", Journey: "J4", CLI: "docker compose restart [-t N] [--no-deps] [SERVICE...]",
		Flags: parseFlags("no-deps:b timeout:i"),
	},
	{
		Path: "rm", Via: ViaSDK, Danger: DangerData, CLI: "docker compose rm [-s] [-f] [-v] [SERVICE...]",
		Flags: parseFlags("force:b! stop:b volumes:b!!"),
	},
	{
		Path: "run", Via: ViaHandoff, CLI: "docker compose run [--rm] [-d] [-e K=V] [-u USER] [-w DIR] [-v VOL] [-p PORT] [--entrypoint E] [--no-deps] SERVICE [COMMAND]",
		Flags: parseFlags(
			"build:b cap-add:l cap-drop:l detach:b entrypoint:t env-from-file:l env:l interactive:b label:l name:t no-deps:b ",
			"no-recreate:b no-tty:b publish:l pull:c=always|missing|never quiet-build:b quiet-pull:b quiet:b remove-orphans:b rm:b ",
			"service-ports:b use-aliases:b user:t volume:l workdir:t",
		),
		FlagVia: map[Via][]string{ViaCLI: {"detach"}},
	},
	{
		Path: "scale", Via: ViaSDK, CLI: "docker compose scale [--no-deps] SERVICE=NUM...",
		Flags: parseFlags("no-deps:b"),
	},
	{
		Path: "start", Via: ViaSDK, Available: true, Letter: "S", Key: "S", Journey: "J9", CLI: "docker compose start [--wait] [--wait-timeout N] [SERVICE...]",
		Flags: parseFlags("wait:b wait-timeout:i"),
	},
	{
		Path: "stats", Via: ViaHandoff, CLI: "docker compose stats [--no-stream] [--format F] [-a] [--no-trunc] [SERVICE...]",
		Flags:   parseFlags("aggregate:b all-projects:b all:b format:t no-stream:b no-trunc:b"),
		FlagVia: map[Via][]string{ViaCLI: {"no-stream", "format"}},
		Note:    "no SDK call (gap G1); the live view is a hand-off, `--no-stream` is captured",
	},
	{
		Path: "stop", Via: ViaSDK, Available: true, Letter: "s", Key: "s", Journey: "J8", CLI: "docker compose stop [-t N] [SERVICE...]",
		Flags: parseFlags("timeout:i"),
	},
	{
		Path: "top", Via: ViaSDK, CLI: "docker compose top [SERVICE...]",
	},
	{
		Path: "tui", Via: ViaNA, Note: "this is the TUI; `--read-only` is its own flag and is honoured",
		Flags:  parseFlags("read-only:b"),
		FlagNA: map[string]string{"read-only": "flag of the TUI itself: set at startup, shown as a READ-ONLY pill"},
	},
	{
		Path: "unpause", Via: ViaSDK, CLI: "docker compose unpause [SERVICE...]",
	},
	{
		Path: "up", Via: ViaSDK, Available: true, Letter: "U", Key: "U", Journey: "J1",
		CLI: "docker compose up -d [--build|--no-build] [--pull P] [--force-recreate|--no-recreate] [--remove-orphans] [--scale S=N] [--wait] [SERVICE...]",
		Flags: parseFlags(
			"abort-on-container-exit:b abort-on-container-failure:b always-recreate-deps:b attach-dependencies:b attach:l build:b ",
			"detach:b exit-code-from:t force-recreate:b! menu:b no-attach:l no-build:b no-color:b no-deps:b no-log-prefix:b ",
			"no-recreate:b no-start:b pull:c=always|missing|never|build quiet-build:b quiet-pull:b remove-orphans:b! ",
			"renew-anon-volumes:b!! scale:l timeout:i timestamps:b wait-timeout:i wait:b watch:b yes:b",
		),
		FlagVia: map[Via][]string{ViaHandoff: {
			"abort-on-container-exit", "abort-on-container-failure", "attach", "attach-dependencies", "exit-code-from", "menu", "no-attach", "no-color", "no-log-prefix", "timestamps",
		}},
		FlagNA: map[string]string{"detach": "the Deck always runs up detached; the attached mode is the hand-off of the flags below"},
	},
	{
		Path: "version", Via: ViaCLI, Note: "no SDK call: printed by the CLI",
		CLI:   "docker compose version [--short] [--format F]",
		Flags: parseFlags("format:c=pretty|json short:b"),
	},
	{
		Path: "volumes", Via: ViaSDK, CLI: "docker compose volumes [--format F] [-q] [SERVICE...]",
		Flags: parseFlags("format:t quiet:b"),
	},
	{
		Path: "wait", Via: ViaSDK, CLI: "docker compose wait [--down-project] SERVICE...",
		Flags: parseFlags("down-project:b!!"),
	},
	{
		Path: "watch", Via: ViaSDK, Available: true, Letter: "W", Key: "W", Journey: "J5", CLI: "docker compose watch [--no-up] [--prune] [--quiet] [SERVICE...]",
		Flags: parseFlags("no-up:b prune:b quiet:b"),
		Done:  []string{"prune"},
		Note:  "fixed value: prune is always on, not selectable yet",
	},
	{
		Path: "alpha", Via: ViaNA, Note: "experimental parent command (hidden in the CLI)",
	},
	{
		Path: "alpha generate", Via: ViaSDK, CLI: "docker compose alpha generate [--name N] [--project-dir D] [--format yaml|json] [CONTAINER...]",
		Flags: parseFlags("format:c=yaml|json name:t project-dir:t"),
	},
	{
		Path: "alpha viz", Via: ViaSDK, CLI: "docker compose alpha viz [--image] [--networks] [--ports] [--indentation-size N] [--spaces]",
		Flags: parseFlags("image:b indentation-size:i networks:b ports:b spaces:b"),
	},
}

// NotCommands are the entries of the CLI that are not commands of the project.
var NotCommands = map[string]string{
	"completion": "shell integration of the docker CLI: use docker compose completion in a shell",
	"help":       "the Deck has its own help (?) and the palette shows the exact command of every verb",
}
