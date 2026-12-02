# go-jira

[![Lint and Testing](https://github.com/appleboy/go-jira/actions/workflows/testing.yml/badge.svg)](https://github.com/appleboy/go-jira/actions/workflows/testing.yml)
[![CodeQL](https://github.com/appleboy/go-jira/actions/workflows/codeql.yml/badge.svg)](https://github.com/appleboy/go-jira/actions/workflows/codeql.yml)
[![Trivy Security Scan](https://github.com/appleboy/go-jira/actions/workflows/trivy.yml/badge.svg)](https://github.com/appleboy/go-jira/actions/workflows/trivy.yml)
[![Docker Image](https://github.com/appleboy/go-jira/actions/workflows/docker.yml/badge.svg)](https://github.com/appleboy/go-jira/actions/workflows/docker.yml)

[繁體中文](./README.zh-tw.md) | [簡體中文](./README.zh-cn.md)

[Jira][1] integration with [GitHub][2] or [Gitea Action][3] for [JIRA Data Center][4].

- [Integrating Gitea with Jira Software Development Workflow][01]
- [Gitea 與 Jira 軟體開發流程整合][02]

[01]: https://blog.wu-boy.com/2025/01/git-software-development-guide-key-to-improving-team-collaboration-en/
[02]: https://blog.wu-boy.com/2025/03/gitea-integrate-with-jira-issue-tracking-flow-zh-tw/
[1]: https://www.atlassian.com/software/jira
[2]: https://docs.github.com/en/actions
[3]: https://docs.gitea.com/usage/actions/overview
[4]: https://www.atlassian.com/enterprise/data-center/jira

## Table of Contents

- [go-jira](#go-jira)
  - [Table of Contents](#table-of-contents)
  - [Motivation](#motivation)
  - [Installation](#installation)
  - [Configuration](#configuration)
    - [Authentication](#authentication)
    - [Environment Variables](#environment-variables)
    - [Usage](#usage)
      - [Transition issue status and set resolution](#transition-issue-status-and-set-resolution)
      - [Assign issue and add Markdown comment](#assign-issue-and-add-markdown-comment)
      - [Log in with OAuth (local development)](#log-in-with-oauth-local-development)
      - [Show version](#show-version)
      - [Use custom environment file](#use-custom-environment-file)
  - [Use in GitHub / Gitea Actions](#use-in-github--gitea-actions)
  - [Data subcommands](#data-subcommands)
    - [Issue transitions](#issue-transitions)
    - [Exit codes and error output](#exit-codes-and-error-output)
    - [Composability (pipes, quiet, color)](#composability-pipes-quiet-color)
  - [Schema introspection (for agents)](#schema-introspection-for-agents)
  - [OAuth 2.0](#oauth-20)
    - [Token refresh broker (confidential clients)](#token-refresh-broker-confidential-clients)

## Motivation

Since there isn't an official Jira API integration available for GitHub Actions, and considering that Jira offers both [Cloud][5] and [Data Center][6] versions with different API implementations, this project will initially focus on the [Data Center][6] API version. This will help those who have the enterprise version to automatically integrate Jira Issue status updates through CI/CD.

The goal of this project is to make it easy to integrate Jira with GitHub or Gitea Actions for Jira Data Center.

> **⚠️ Important Note**: This project currently **only supports Jira Data Center**. Jira Cloud is **not supported** at this time due to different API implementations between the two versions.

## Installation

**Install via script (prebuilt binary)** — no Go toolchain required. This
downloads the latest released binary for your OS/arch, verifies its SHA256
against the release `checksums.txt`, and installs it to `~/.go-jira/bin`:

```bash
curl -fsSL https://raw.githubusercontent.com/appleboy/go-jira/main/install.sh | bash
```

Override the defaults with environment variables, e.g. pin a version or change
the install directory:

```bash
curl -fsSL https://raw.githubusercontent.com/appleboy/go-jira/main/install.sh | VERSION=0.16.0 INSTALL_DIR=/usr/local/bin bash
```

Supported targets: macOS (amd64/arm64), Linux (amd64/arm64/armv5-7), Windows
(amd64), and FreeBSD (amd64).

The version lookup calls the GitHub API, which limits unauthenticated requests
to 60/hour per IP. Behind a shared NAT you may hit `rate limit exceeded` — set
`GITHUB_TOKEN` to raise the limit, or pin `VERSION` to skip the lookup entirely.

**Install with `go install`** (requires Go 1.25+). The binary lands in
`$(go env GOPATH)/bin` — make sure that directory is on your `PATH`:

```bash
go install github.com/appleboy/go-jira/cmd/go-jira@latest
```

Then run it directly:

```bash
go-jira --version
```

**Build from source:**

```bash
git clone https://github.com/appleboy/go-jira.git
cd go-jira
go install ./cmd/go-jira
```

**Run with Docker** — a published image is available at
`ghcr.io/appleboy/go-jira`; no local Go toolchain required:

```bash
docker run --rm ghcr.io/appleboy/go-jira:latest --version
```

> **Note**: the usage examples below invoke the tool with `go run ./cmd/go-jira`
> for convenience when working from a source checkout. If you installed the
> binary via `go install`, substitute `go-jira` for `go run ./cmd/go-jira` in
> every command.

## Configuration

> **Note**: `go-jira` is invoked through subcommands. The Action behavior that
> transitions issues and posts comments lives under `go-jira run`; see
> [Usage](#usage) below.

### Authentication

go-jira supports four authentication modes:

| Mode              | Best for                          | How to configure                               |
| ----------------- | --------------------------------- | ---------------------------------------------- |
| **Basic Auth**    | Legacy Jira or dev/test           | `JIRA_USERNAME` + `JIRA_PASSWORD`              |
| **Bearer / PAT**  | Recommended CI/CD default         | `JIRA_TOKEN` (a Personal Access Token)         |
| **OAuth (local)** | Interactive developer login       | `go-jira login`                                |
| **OAuth (CI/CD)** | Fine-grained scopes in automation | `JIRA_OAUTH_REFRESH_TOKEN` + rotation handling |

- **Skip SSL Verification**: Set `JIRA_INSECURE=true` (not recommended for production)

> **OAuth in CI/CD is more work than a PAT.** Jira DC rotates the refresh token
> on every refresh, so a CI run must write the new token back to its secret
> store. If you can't automate that, prefer a Personal Access Token
> (`JIRA_TOKEN`). See [docs/oauth-usage.md](docs/oauth-usage.md) for the full
> OAuth guide.

### Environment Variables

| Variable                        | Description                                                                                                                |
| ------------------------------- | -------------------------------------------------------------------------------------------------------------------------- |
| JIRA_BASE_URL                   | Jira instance base URL (e.g. `https://jira.example.com`)                                                                   |
| JIRA_USERNAME                   | Jira username (for basic auth)                                                                                             |
| JIRA_PASSWORD                   | Jira password (for basic auth)                                                                                             |
| JIRA_TOKEN                      | Jira API token (for token auth)                                                                                            |
| JIRA_INSECURE                   | Set to `true` to skip SSL certificate verification                                                                         |
| REF                             | Reference string (e.g. git ref/tag/commit message)                                                                         |
| ISSUE_FORMAT                    | Custom regex for issue key matching (optional)                                                                             |
| TRANSITION                      | Target status name for issue transition                                                                                    |
| RESOLUTION                      | Resolution name (e.g. `Fixed`, optional)                                                                                   |
| ASSIGNEE                        | Username to assign the issue to (optional)                                                                                 |
| COMMENT                         | Comment to add to the issue (optional)                                                                                     |
| MARKDOWN                        | Set to `true` to convert comment from Markdown to Jira format                                                              |
| DEBUG                           | Set to `true` to enable debug output                                                                                       |
| OUTPUT                          | Output format for the data subcommands: `json` (default) or `text`                                                         |
| EPIC_FIELD                      | Epic Link custom field ID used by `create`/`update`/`search` (default `customfield_10101`)                                 |
| SPRINT_FIELD                    | Sprint custom field ID used by `create`/`update`/`search` (default `customfield_10100`)                                    |
| JIRA_OAUTH_CLIENT_ID            | OAuth client ID (overrides the embedded default)                                                                           |
| JIRA_OAUTH_REFRESH_TOKEN        | Injected refresh token; triggers CI `oauth-env` mode                                                                       |
| JIRA_OAUTH_REFRESH_TOKEN_OUTPUT | File path to write the rotated refresh token                                                                               |
| JIRA_OAUTH_CALLBACK_PORT        | Local OAuth callback port (default `8765`)                                                                                 |
| JIRA_OAUTH_CALLBACK_CERT        | TLS cert file for an HTTPS login callback (with `JIRA_OAUTH_CALLBACK_KEY`)                                                 |
| JIRA_OAUTH_CALLBACK_KEY         | TLS key file for an HTTPS login callback (with `JIRA_OAUTH_CALLBACK_CERT`)                                                 |
| JIRA_OAUTH_CALLBACK_HTTPS       | `true` to serve the HTTPS callback with an auto-generated in-memory cert (no cert files; browser shows a one-time warning) |
| JIRA_MASTER_PASSWORD            | Master password for the encrypted file token store (when no keyring)                                                       |

`JIRA_BASE_URL` is the canonical variable for local use and `.env` files.
`INPUT_BASE_URL` remains supported for GitHub/Gitea Actions. The generic
`BASE_URL` variable is not read, preventing unrelated application settings from
changing the Jira target.

### Usage

The Action behavior runs under the `run` subcommand. All action flags and the
GitHub Actions `INPUT_*` environment variables are read by `go-jira run`.

#### Transition issue status and set resolution

```bash
export JIRA_BASE_URL="https://jira.example.com"
export JIRA_TOKEN="your_api_token"
export TRANSITION="Done"
export RESOLUTION="Fixed"
export REF="refs/tags/v1.0.0"
go run ./cmd/go-jira run
```

#### Assign issue and add Markdown comment

```bash
export ASSIGNEE="johndoe"
export COMMENT="## Issue fixed\n* Added tests\n* Improved performance"
export MARKDOWN="true"
go run ./cmd/go-jira run
```

#### Log in with OAuth (local development)

```bash
export JIRA_BASE_URL="https://jira.example.com"
go run ./cmd/go-jira login --client-id="$JIRA_OAUTH_CLIENT_ID"
# then run normally — the stored token is used automatically:
go run ./cmd/go-jira run --ref="ABC-123" --to-transition=Done
```

#### Show version

```bash
go run ./cmd/go-jira --version
```

#### Use custom environment file

```bash
go run ./cmd/go-jira run --env-file=custom.env
```

## Use in GitHub / Gitea Actions

go-jira ships as a published container image (`ghcr.io/appleboy/go-jira`), so a
workflow can run it directly. The example below transitions every issue key
found in the commit message to `Done` using a Personal Access Token — the
simplest auth mode for CI/CD.

```yaml
name: Update Jira on push
on:
  push:
    branches: [main]

jobs:
  update-jira:
    runs-on: ubuntu-latest
    steps:
      - name: Transition Jira issues
        env:
          JIRA_BASE_URL: https://jira.example.com
          JIRA_TOKEN: ${{ secrets.JIRA_TOKEN }}
        run: |
          docker run --rm -e JIRA_BASE_URL -e JIRA_TOKEN \
            ghcr.io/appleboy/go-jira:latest run \
              --ref="${{ github.event.head_commit.message }}" \
              --to-transition=Done \
              --resolution=Fixed
```

The same workflow runs on Gitea Actions — the syntax is compatible. For OAuth
in CI/CD (including refresh-token rotation), see the full example at
[`.github/workflows/example-oauth-ci.yml`](.github/workflows/example-oauth-ci.yml)
and [docs/oauth-usage.md](docs/oauth-usage.md).

## Data subcommands

Beyond `run`, go-jira exposes a set of issue/board subcommands for scripting and
automation. They share the same authentication (OAuth / Bearer / Basic), base
URL, and `.env` resolution as every other command, and print machine-readable
JSON to stdout by default. Pass `--output text` for a concise human-readable
summary; errors go to stderr with a non-zero exit code (see below).

### Issue transitions

The standalone `transition` commands operate on one issue at a time. First list
the transitions Jira currently makes available to your account for the issue,
then execute one by its ID or name:

```bash
# List the currently available transitions (JSON by default)
go-jira transition list --key GAIA-123

# Print one tab-separated ID / name / destination-status row per transition
go-jira transition list --key GAIA-123 --output text

# Execute by case-insensitive exact name
go-jira transition execute --key GAIA-123 --transition Done

# Execute by exact transition ID
go-jira transition execute --key GAIA-123 --transition 31

# Optionally set a resolution while executing the transition
go-jira transition execute --key GAIA-123 --transition Done --resolution Fixed
```

`execute` fetches the available transitions immediately before every change.
An exact ID match wins; otherwise the selector must case-insensitively match one
complete transition name. An unavailable selector fails without sending the
transition request, while duplicate names are rejected as ambiguous and must be
selected by ID.

Both leaf commands accept `--output json|text`. The default JSON result from
`list` contains the issue `key` and a `transitions` array whose entries expose
`id`, `name`, destination status (`to`), and Jira's transition-field metadata
(`fields`). Text output prints `ID<TAB>NAME<TAB>DESTINATION_STATUS`, one row per
transition. A successful `execute` JSON result reports
`status: "transitioned"`, the issue key, and the selected transition's ID, name,
and destination status; text output prints a concise line such as
`transitioned GAIA-123 via 31 (Done) -> Done`. Success is emitted only after Jira
accepts the transition. The optional `--resolution` flag is the only supported
transition-screen field.

The existing `go-jira run --to-transition` interface remains available for
extracting multiple issue keys from free-form text and preserves its existing
name-based batch behavior.

### Exit codes and error output

Every command exits with a distinct code per error class so scripts and agents
can branch without parsing stderr:

| Code | Meaning                                                 |
| ---- | ------------------------------------------------------- |
| `0`  | success                                                 |
| `1`  | generic runtime error                                   |
| `2`  | usage error (bad flags or arguments)                    |
| `3`  | authentication/authorization failure (HTTP `401`/`403`) |
| `4`  | rate limited (HTTP `429`)                               |

On failure a single structured JSON object is written to **stderr**. Rate-limit
and auth failures include the HTTP status, and rate-limit failures surface the
server's `Retry-After` hint (requests are not retried automatically):

```json
{
  "error": {
    "kind": "rate_limit",
    "message": "error searching issues: 429 Too Many Requests",
    "exit_code": 4,
    "status_code": 429,
    "retry_after": "30"
  }
}
```

| Command              | Purpose                                   | Key flags                                                                                                                |
| -------------------- | ----------------------------------------- | ------------------------------------------------------------------------------------------------------------------------ |
| `search`             | Run a JQL query                           | `--jql` (required), `--fields`, `--limit`                                                                                |
| `get`                | Fetch summary + status of one issue       | `--key` (required)                                                                                                       |
| `view`               | Full issue view (Markdown or JSON)        | `<ISSUE-KEY>` (positional), `--output` (default `text`)                                                                  |
| `create`             | Create a Task issue                       | `--project`, `--summary` (required), `--assignee`, `--description`, `--components`, `--labels`, `--epic`, `--sprint`     |
| `update`             | Partially update an issue's fields        | `--key` (required) + any of `--summary`, `--description`, `--assignee`, `--components`, `--labels`, `--epic`, `--sprint` |
| `sprints`            | List sprints for a board (Agile API)      | `--board-id` (required), `--state`, `--limit`                                                                            |
| `epics`              | List active epics for a board (Agile API) | `--board-id` (required), `--limit`                                                                                       |
| `boards`             | Discover boards for a project (Agile API) | `--project` (required), `--type`, `--limit`                                                                              |
| `link`               | Link two issues                           | `--from`, `--to` (required), `--link-type`                                                                               |
| `transition list`    | List transitions available for one issue  | `--key` (required), `--output`                                                                                           |
| `transition execute` | Transition one issue by ID or name        | `--key` (required), `--transition` (required), `--resolution`, `--output`                                                |

### Composability (pipes, quiet, color)

go-jira is built to drop into shell pipelines and agent toolchains:

- **stdout vs stderr** — results print to **stdout**; all diagnostics print to
  **stderr**, so `go-jira search ... > issues.json` captures only the JSON.
- **`--quiet` / `-q`** — suppress the informational stderr logs (the
  `authenticated`, `user account`, … lines), leaving only warnings, errors, and
  the result. Global flag, works on every subcommand.
- **`--no-color` / `NO_COLOR`** — disable ANSI color in the stderr logs. Color is
  also auto-disabled when stderr is not a terminal (per [no-color.org](https://no-color.org)).
- **`--timeout`** — cap how long an operation may run, e.g. `--timeout 30s` or
  `--timeout 2m`, so agents can enforce a time budget. `0` (the default) uses the
  per-command default. Available on every subcommand that talks to Jira.
- **control-character safety** — arguments containing control characters
  (ASCII < `0x20`, except tab/newline/carriage return) are rejected with exit
  code `2` before any command runs, preventing terminal-escape and log injection.
- **stdin input** — the free-text flags `--ref`, `--comment`, `--description`,
  and `--jql` accept `-` to read their value from stdin:

```bash
# Feed the latest commit message into the run command
git log -1 --format=%B | go-jira run --ref - --to-transition Done

# Pipe a Markdown body into a new issue's description
cat body.md | go-jira create --project GAIA --summary "New bug" --description -

# Quiet, machine-only output for scripting
go-jira --quiet search --jql "project = GAIA" > issues.json
```

```bash
export JIRA_BASE_URL="https://jira.example.com"
export JIRA_TOKEN="your_personal_access_token"

# Search (JSON to stdout)
go run ./cmd/go-jira search --jql "project = GAIA AND status = Open" --limit 10

# Human-readable summary
go run ./cmd/go-jira get --key GAIA-123 --output text

# Full issue (fields, description, links, subtasks, comments) as Markdown;
# add --output json for a stable structured object
go run ./cmd/go-jira view GAIA-123

# Create a Task, attaching it to an epic and a sprint
go run ./cmd/go-jira create --project GAIA --summary "Investigate flaky test" \
  --epic GAIA-42 --sprint 55 --labels ci,flaky

# Partial update — only the flags you pass are changed
go run ./cmd/go-jira update --key GAIA-123 \
  --summary "Reworded title" --assignee jdoe --labels triaged

# List active epics for a board
go run ./cmd/go-jira epics --board-id 10381

# Link two issues
go run ./cmd/go-jira link --from GAIA-1 --to GAIA-2 --link-type Blocks
```

The epic-link and sprint custom field IDs vary per Jira instance. They default
to `customfield_10101` / `customfield_10100`; override them with
`--epic-field` / `--sprint-field` (or `EPIC_FIELD` / `SPRINT_FIELD`).

## Schema introspection (for agents)

`go-jira schema` prints the full command and flag tree so an agent (or a
script) can discover the CLI surface without scraping `--help`. Use
`--output json` for a machine-readable description; the JSON also carries the
build `version` and `commit`:

```bash
# Machine-readable command/flag schema, including build metadata
go-jira schema --output json

# Human-readable tree of every command and its flags
go-jira schema --output text
```

For a quick build summary, `go-jira version` prints the version, commit, Go
version, and platform (human-readable by default; add `--output json` for the
machine form). `schema` remains the way to introspect the full command/flag
surface, and `--version` is intentionally a single semver token.

```bash
# Human-readable build info (version, commit, Go version, platform)
go-jira version

# Machine-readable build info
go-jira version --output json
```

## OAuth 2.0

go-jira supports the Jira Data Center OAuth 2.0 provider via the Authorization
Code + PKCE flow for local use and refresh-token injection for CI/CD.

Subcommands:

- `go-jira login` — interactive browser login; stores the token in your OS
  keyring (or an AES-256-GCM encrypted file when no keyring is available).
- `go-jira logout` — remove the stored token for a site.
- `go-jira whoami` — show the authenticated user and active auth mode.
- `go-jira token status|refresh|print` — inspect or refresh the stored token.
- `go-jira broker serve` — run the token refresh broker for confidential clients
  (holds the `client_secret` server-side; see below).
- `go-jira config show` — show resolved config and where each value came from.

### Token refresh broker (confidential clients)

**Why a broker is needed.** go-jira ships as a **public PKCE client**: login
needs no secret, so the published binary stays clean. But some Jira Data Center
OAuth applications are registered as **confidential clients** — and Jira DC then
**requires `client_secret` on the `grant_type=refresh_token` step** (login still
works without it; only refresh is rejected). A published binary can never embed
that secret — anyone could run `strings` on it and read it. The token refresh
broker resolves this: it holds the `client_secret` **server-side** and adds it to
the upstream refresh call on the CLI's behalf, so the secret never reaches the
client.

Set `JIRA_TOKEN_BROKER_URL` and go-jira routes **only the refresh step** through
`go-jira broker serve`. **Login is unchanged** — it stays a direct public PKCE
flow with no secret; the broker is involved on refresh only. When the env var is
unset, behaviour is **identical to today** (direct refresh) and the CLI **never**
holds the secret.

```mermaid
flowchart LR
    subgraph login["go-jira login — unchanged"]
        direction LR
        CLI1["CLI"] -->|"public PKCE, no secret"| J1["Jira DC"]
    end
    subgraph refresh["go-jira token refresh — via broker"]
        direction LR
        CLI2["CLI"] -->|"refresh_token + client_id"| B["broker<br/>(holds client_secret)"]
        B -->|"refresh_token + client_id + client_secret"| J2["Jira DC"]
        J2 -->|"rotated token pair"| B
        B -->|"new token pair"| CLI2
    end
```

The broker stores **no** tokens, coalesces concurrent refreshes of the same token
into a single upstream call (Jira DC invalidates the old refresh token on every
refresh, so naïve concurrent calls would race), and reads the secret only from
its environment (e.g. a Kubernetes Secret sourced from Vault). Run it as the
**same binary** — `go-jira broker serve` — behind an internal-only, TLS ingress;
the network is the primary access control, with an optional caller bearer token
(`JIRA_BROKER_TOKEN`) for defence in depth. See the
[broker section in the guide](docs/oauth-usage.md#6-token-refresh-broker-confidential-clients)
for the k8s + Vault deployment, the request-coalescing sequence diagram, the env
contract, and the full security model.

See **[docs/oauth-usage.md](docs/oauth-usage.md)** for full setup: registering
the client in Jira, scopes, storage backends, CI/CD refresh-token rotation, and
the token refresh broker.

[5]: https://developer.atlassian.com/cloud/jira/platform/
[6]: https://developer.atlassian.com/server/jira/platform/
