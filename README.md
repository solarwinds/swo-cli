# Command-line client for SolarWinds Observability

Standalone command line tool to retrieve and search recent app
server logs from [SolarWinds Observability](https://www.solarwinds.com/solarwinds-platform).

## Quick Start

Download the latest release from the [Releases](https://github.com/solarwinds/swo-cli/releases) page.

Releases after v1.3.9 publish an SPDX SBOM next to each zip (`<zip>.sbom.json`) and a signed build provenance attestation for every file. Verify a download with the [GitHub CLI](https://cli.github.com/):

```bash
gh attestation verify swo-cli_linux_amd64.zip --repo solarwinds/swo-cli
```

Retrieve the full-access token from SolarWinds Observability and configure it using environment variables (recommended):

```bash
read -s -p "SWO_API_TOKEN:" SWO_API_TOKEN
export SWO_API_TOKEN # export it for child processes
export SWO_API_URL="https://api.na-01.cloud.solarwinds.com"
```

Alternatively, you can add it to a config file `~/.swo-cli.yml`:

```bash
read -s -p "token:" token
echo "token: $token" > ~/.swo-cli.yml
echo "api-url: https://api.na-01.cloud.solarwinds.com" >> ~/.swo-cli.yml
chmod 600 ~/.swo-cli.yml
```

From a command line, navigate into the folder, and execute commands 
against the `swo` application:
   - Windows: `.\swo.exe --help`
   - macOS/Linux: `./swo --help`

## Configuration

Retrieve your token from SolarWinds Observability (`Settings` -> `
API Tokens` -> `Create API Token` -> `Full Access`).

### Environment Variables (Recommended)

The preferred and most secure way to configure the SWO CLI is using environment variables:

- `SWO_API_TOKEN` - Your SolarWinds Observability API token
- `SWO_API_URL` - The API URL (defaults to https://api.na-01.cloud.solarwinds.com)

### Configuration File (Alternative)

The CLI reads a single config file: `~/.swo-cli.yml` by default, or the file
given with the global `-c` option, e.g. `swo -c /path/to/swo-cli-home.yml logs get`.
A leading `~/` expands to your home directory.

- A missing or unreadable config file is ignored.
- Config files in the current working directory (`./.swo-cli.yaml`, `./.swo-cli.yml`)
  are never read. If one exists and `-c` is not given, the CLI prints a warning
  to stderr; pass `-c ./.swo-cli.yaml` to use it.

Example file:

```text
token: 123456789012345678901234567890ab
api-url: https://api.na-01.cloud.solarwinds.com
```

The file contains your API token, so it must be owned by you and readable only
by you (`chmod 600 ~/.swo-cli.yml`). On macOS/Linux the CLI prints a warning to
stderr when the config file is readable or writable by group or other users.
A file others can write is especially dangerous: they can change `api-url` and
receive your token.

### Command Line Flags

`--api-url` and `--api-token` override all other sources. Avoid `--api-token`:
its value is visible to other users in the process list and is stored in your
shell history. Use `SWO_API_TOKEN` or the config file instead.

### Configuration Precedence

Each value (`token`, `api-url`) is resolved independently, first match wins:

1. Command line flags (`--api-token`, `--api-url`)
2. Environment variables (`SWO_API_TOKEN`, `SWO_API_URL`)
3. Config file (`-c <path>`, or `~/.swo-cli.yml` when `-c` is not given)
4. Built-in default for the API URL (`https://api.na-01.cloud.solarwinds.com`); there is no default token

The default config file is only read when the token or the API URL is not set by
a flag or environment variable; a file passed with `-c` is always read.

### API URL Requirements

The API URL must use `https://`; the CLI refuses to send your token over plain
HTTP. The only exception is `http://` to a loopback address (`localhost`,
`127.0.0.0/8`, `[::1]`), intended for local testing.

### User-Agent

Every API request identifies the CLI with the header
`User-Agent: swo-cli/<version> (<os>/<arch>)`, e.g. `swo-cli/v2.1.0 (darwin/arm64)`.
Proxies and firewall rules can match on the `swo-cli/` prefix. The header
contains no hostname, user name, token or config path.

## Usage & Examples

```bash
$ swo --help
NAME:
   swo - SolarWinds Observability Command-Line Interface

USAGE:
   swo [global options] command [command options]

VERSION:
   v2.1.0

COMMANDS:
   logs           SolarWinds Observability logs
   entities       Retrieve and manage entities from SolarWinds Observability
   install-skill  Install the swo agent skill for Claude Code, Codex, Cursor and other agents
   help, h        Shows a list of commands or help for one command

GLOBAL OPTIONS:
   --api-url value           URL of the SWO API (must be https://) (default: "https://api.na-01.cloud.solarwinds.com")
   --api-token value         API token (not recommended: visible in process list and shell history; prefer the SWO_API_TOKEN env var or the config file)
   --config value, -c value  path to config (default: "~/.swo-cli.yml")
   --verbose                 enable verbose output (shows API URLs and debug info) (default: false)
   --help, -h                show help
   --version, -v             print the version
```

### Searching logs

`swo logs get [flags] [query]` prints logs that match the query, oldest first.

| Flag | Description |
|------|-------------|
| `--min-time` | Earliest time to search from (default: `1 hour ago`). See [Time zones](#time-zones). |
| `--max-time` | Latest time to search to. |
| `--entity-id` | Only logs of one entity, e.g. a log group (`g-<id>`) or a host entity ID. |
| `--system`, `-s` | Only logs from this host name. |
| `--group`, `-g` | Group name to search. |
| `--limit` | Stop after printing this many results. Must be positive. Default: no limit. |
| `--json`, `-j` | Print one JSON object per line. |
| `--follow`, `-f` | Live tailing, see [Live tailing](#live-tailing). |

Without `--limit`, `swo logs get` fetches every page of results. With
`--limit N`, it stops after N results, in both text and `--json` output. When
it stops early, it prints `output limited to N results; more may be available`
on stderr, so a script can report "at least N" matches:

```bash
swo logs get --min-time '1 hour ago' --limit 500 --json error
```

### Count, pivot, and summarize

To count the number of matches, pipe to `wc -l`. For example, count how
many logs contained `Failure` in the last minute:

```bash
swo logs get --min-time '1 minute ago' Failure | wc -l
42
```

Output only the program/file name (which is output as field 5):

```bash
swo logs get --min-time '1 minute ago' | cut -f 5 -d ' '
passenger.log:
sshd:
app/web.2:
```

Count by source/system name (field 4):

```bash
swo logs get --min-time '1 minute ago' | cut -f 4 -d ' ' | sort | uniq -c
98 www42
39 acmedb-core01
2 fastly
```

For sum, mean, and statistics, see
[datamash](http://www.gnu.org/software/datamash/) and [one-liners](https://www.gnu.org/software/datamash/alternatives/).

### Colors

ANSI color codes are retained, so log messages which are already colorized
will automatically render in color on ANSI-capable terminals.

For content-based colorization, pipe through [lnav]. Install `lnav` from your
preferred package repository, such as `brew install lnav` or
`apt-get install lnav`, then:

```bash
swo logs get | lnav
swo logs get --min-time "1 hour ago" error | lnav
```

### Redirecting output

Since output is line-buffered, pipes and output redirection will automatically
work:

```bash
swo logs get | less
swo logs get --min-time '2016-01-15 10:00:00' > logs.txt
```

If you frequently pipe output to a certain command, create a function which
accepts optional arguments, invokes `swo` with any arguments, and pipes
output to that command. For example, this `swocolor` function will pipe to `lnav`:

```bash
function swocolor() { swo logs get -f "$@" | lnav; }
```

Add the `function` line to your `~/.bashrc`. It can be invoked with search
parameters:

```bash
swocolor 1.2.3 Failure
```

### Live tailing

`swo logs get -f` follows new log messages as they arrive. It cannot be
combined with `--max-time` or `--limit`; use `--min-time` to choose where
tailing starts.

### Negation-only queries

Unix shells handle arguments beginning with hyphens (`-`) differently
([why](http://unix.stackexchange.com/questions/11376/what-does-double-dash-mean)).
Usually this is moot because most searches start with a positive match.
To search only for log messages without a given string, use `--`. For
example, to search for `-whatever`, run:

```bash
swo logs get -- -whatever
```

### Time zones

Times are interpreted in the client itself, which means it uses the time
zone that your local PC is set to. Log timestamps are also output in the
same local PC time zone.

When providing absolute times, append `UTC` to provide the input time in
UTC. For example, regardless of the local PC time zone, this will show
messages beginning from 1 PM UTC:

```bash
swo logs get --min-time "2024-04-27 13:00:00 UTC"
```

A date without a time, such as `2026-12-03`, means midnight at the start of
that day in the local time zone; `2026-12-03 UTC` means midnight UTC.

Output timestamps will still be in the local PC time zone.

### Quoted phrases

Because the Unix shell parses and strips one set of quotes around a
phrase, to search for a phrase, wrap the string in both single-quotes
and double-quotes. For example:

```bash
swo logs get '"Connection reset by peer"'
```

Use one set of double-quotes and one set of single-quotes. The order
does not matter as long as the pairs are consistent.

Note that many phrases are unique enough that searching for the
words yields the same results as searching for the quoted phrase. As a
result, quoting strings twice is often not actually necessary. For
example, these two searches are likely to yield the same log messages,
even though one is for 4 words (AND) while the other is for a phrase:

```bash
swo logs get Connection reset by peer
swo logs get '"Connection reset by peer"'
```

### Multiple API tokens

To use multiple API tokens (such as for separate home and work SolarWinds Observability
accounts), keep one config file per account and select it with `-c`, for
example via shell aliases:

```bash
echo "alias swo1='swo -c /path/to/swo-cli-home.yml'" >> ~/.bashrc
echo "alias swo2='swo -c /path/to/swo-cli-work.yml'" >> ~/.bashrc
swo1 logs get Failure
```

`SWO_API_URL` and `SWO_API_TOKEN` override values from the `-c` file, so unset
them when switching accounts this way.

### Entities

```bash
swo entities list-types
swo entities list --type Service --name checkout
swo entities get --id e-1234567890
swo entities update --id e-1234567890 --tag env=prod --tag 'owners=alice,bob' --remove-tag deprecated
```

`entities update` sends only the given tags; other tags are left as they are.
`entities get` can lag a few seconds behind updates.

- `--tag key=value` (short form `-t`) sets a tag. The value may contain commas
  and `=`. Setting the same key twice with different values is an error.
- `--remove-tag key` removes a tag. Removing a tag that is not set is not an
  error.
- `--json` prints `{"status":"success","id":"..."}`.

## Use With AI Agents

[`skills/swo/SKILL.md`](skills/swo/SKILL.md) is an agent skill that teaches
coding agents to search logs and look up entities with `swo`: bounded time
ranges, `--limit`, `--json` output, the search syntax and common workflows.

To install it:

1. Install `swo` and make sure it is on your `PATH` (`swo --version`).
2. Run `swo install-skill`. It writes the skill bundled with your `swo` version to
   your home directory, for all projects, and prints each folder it wrote:
   - Claude Code: `~/.claude/skills/swo/SKILL.md`
   - Codex, Cursor, GitHub Copilot and other agents that read `.agents/skills`: `~/.agents/skills/swo/SKILL.md`

   | Flag | Meaning |
   |------|---------|
   | `--dir <path>` | Install under `<path>` instead of the home directory, e.g. `--dir .` for `./.claude/skills/swo/` and `./.agents/skills/swo/` in the current project; an empty path is an error |
   | `--dry-run` | Print what would be written without changing anything |
   | `--force` | Overwrite a `SKILL.md` you modified |

   Run it again after upgrading `swo` to update the skill; it prints `up to date`
   when nothing changed. It records what it wrote in `.swo-install.json` next to
   the skill. If you edited `SKILL.md`, or it was copied there by hand, it is
   left unchanged, the command says why and exits with status 1; pass `--force`
   to replace it. A hand-copied `SKILL.md` identical to the bundled one is
   recorded in `.swo-install.json` and reported `up to date`, so later upgrades
   update it without `--force`. No API token is needed.

   To install by hand instead, copy [`skills/swo/SKILL.md`](skills/swo/SKILL.md)
   to the same paths, in your home directory or in a project.
3. Configure the token as described in [Configuration](#configuration). Use a
   dedicated API token for the agent so you can revoke it on its own. Codex
   removes environment variables whose names contain `TOKEN` before it runs
   commands, so use the config file `~/.swo-cli.yml` there.
4. Start a new agent session and ask, for example, "any problematic logs in the
   last hour?".

## Development & Contribute

### Install & Test

1. Download repository: `$ git clone https://github.com/solarwinds/swo-cli.git`
2. Build the binary: `$ go build ./cmd/swo`
3. Test: `$ swo logs get test search string`

### Release

1. Bump `version` in `cmd/swo/main.go`
2. Bump tag on main branch
3. Push to upstream

### Testing:

1. Run all the tests with `go test -v -count=1 ./...`
2. Run go linter with `make lint`
  - You may try to fix the issues found by `make fix-lint`; see [AGENTS.md](AGENTS.md) for the exact commands CI runs
### Bug report:

1. See whether the issue has already been reported:
   http://github.com/solarwinds/swo-cli/issues/
2. If you don't find one, create an issue with a repro case.

### Enhancement or fix:

1. Fork the project:
   http://github.com/solarwinds/swo-cli
2. Make your changes with tests.
3. Commit the changes without changing the version/version.go file.
4. Send a pull request.

[Solarwinds]: https://my.na-01.cloud.solarwinds.com/
[lnav]: http://lnav.org/
[escape characters]: http://en.wikipedia.org/wiki/ANSI_escape_code#Colors
[Go]: https://go.dev/doc/install
