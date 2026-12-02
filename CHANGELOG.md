# Changelog

## v0.16.0 - 2026-12-02

### Features

- **Full issue view.** `go-jira view GAIA-123` prints one issue as Markdown:
  core fields, description, epic/sprint, issue links, subtasks, and all
  comments. `--output json` returns the same data as a stable structured
  object for scripts and AI agents. Unlike the other data commands, `view`
  defaults to text output; an explicit `--output` flag or the
  `OUTPUT`/`INPUT_OUTPUT` env var still takes precedence. Description and
  comment bodies are Jira wiki markup, printed verbatim. `get` is unchanged.

### Internal

- Update the Go toolchain to 1.26.11 and bump `golang.org/x/oauth2`,
  `golang.org/x/sys`, `github.com/spf13/pflag`, and `github.com/appleboy/com`.
- Upgrade the Docker base image to Alpine 3.24 and apply package upgrades at
  build time.

## v0.15.1 - 2026-09-19

### Internal

- Raise the minimum Go version to 1.26.0 and update `golang.org/x/oauth2`,
  `golang.org/x/sys`, and `golang.org/x/text` dependencies.
- Test against Go 1.26 and 1.27 in CI, and use Go 1.26.6 for Docker builds.
- Update Hadolint to v3.5.0 and set its failure threshold to errors.

## v0.15.0 - 2026-08-02

### Features

- **Standalone issue transition commands.** Use `go-jira transition list
  --key GAIA-123` to inspect the transitions currently available for one issue,
  then `go-jira transition execute --key GAIA-123 --transition <ID-or-name>` to
  execute one after validating it against a fresh list. Exact IDs take
  precedence over case-insensitive exact names; `--resolution` remains optional,
  and both commands support JSON or text output. The existing batch-oriented
  `go-jira run --to-transition` interface remains unchanged.

### Changed

- **Stop reading the generic `BASE_URL` environment variable.** This is a
  breaking change for users who rely on `BASE_URL` for the Jira instance URL.
  Use `JIRA_BASE_URL` for local and `.env` configuration;
  `INPUT_BASE_URL` remains supported for GitHub/Gitea Actions, and the explicit
  `--base-url` flag remains the highest-priority setting. This prevents
  unrelated application configuration from changing the Jira target.

## v0.14.1 - 2026-07-17

### Internal

- Bump Go to 1.25.12 to pull in the stdlib fix for CVE-2026-39822, an
  `os.Root` symlink-following directory traversal flagged as HIGH on the
  release binary.
- Bump GitHub Actions to their latest versions: `actions/setup-go` from v6 to
  v7 and `actions/cache` from v5 to v6.

## v0.14.0 - 2026-06-19

### Features

- **`delete` subcommand.** Remove a Jira issue by key with `go-jira delete
  --key GAIA-123 --confirm`. Deletion requires the explicit `--confirm` flag,
  and `--delete-subtasks` additionally removes the issue's subtasks (defaulting
  to off rather than the SDK's hardcoded `deleteSubtasks=true`). Honors the
  shared `--output` flag for JSON results.

### Internal

- Bump `codecov/codecov-action` from 6 to 7.

## v0.13.0 - 2026-06-06

### Features

- **Token refresh broker for confidential clients.** A new `go-jira broker
  serve` command holds the OAuth client secret and performs the secret-bearing
  refresh on behalf of public PKCE clients. Set `JIRA_TOKEN_BROKER_URL` to route
  manual refresh, 401 auto-refresh, and `oauth-env` through it, keeping the
  secret confined to the broker environment. Concurrent refreshes of one token
  coalesce into a single upstream call via a short-lived in-memory cache, broker
  responses map to the existing OAuth error sentinels so CLI recovery hints stay
  intact, and `config show` reports `broker_url` with a redacted `broker_token`.

### Hardening

- Constant-time, length-independent caller-token check; `no-store` cache headers
  and read/write/idle timeouts on the broker server; reject a 200 refresh with an
  empty rotated token; and warn when `JIRA_TOKEN_BROKER_URL` uses cleartext HTTP.

### Internal

- Bump the go directive to 1.25.11 for stdlib CVE-2026-42504, refresh module
  dependencies, and add a Docker healthcheck plus a local Jira/PostgreSQL
  Compose stack for testing the CLI.

## v0.12.1 - 2026-06-05

### Fixes

- Point the auth-failure recovery hint at the token refresh and login ladder
  instead of the command that just failed, and classify an expired or revoked
  refresh token (`invalid_grant`) centrally so its hint sends users straight to
  `go-jira login`.
- Document the recovery steps in `whoami` help and `token` group help, and keep
  the OAuth recovery advice accurate for token and basic auth users.

## v0.12.0 - 2026-05-31

### Features

- **`version` subcommand.** Prints the version, commit, Go version, and
  platform, defaulting to human-readable text with an `--output json` option
  for agents.

### Fixes

- Convert ordered Markdown lists to Jira numbered lists instead of bullets, and
  emit valid Jira image markup instead of treating alt text as the filename.
- Stop rewriting email addresses as user mentions.
- Guard a nil-pointer panic when transitioning issues with missing fields, and
  error on an unknown resolution name instead of silently dropping it.
- Preserve the underlying error detail when concurrent issue operations fail,
  and stop scanning transitions after the first successful match.

### Internal

- Extract a shared goroutine/error-collection scaffold for the assignee,
  comment, and transition commands, and consolidate nil-safe issue summary and
  status accessors.

## v0.11.0 - 2026-05-26

### Features

- **One-line installer.** Added a `curl | bash` install script that downloads
  the right release binary for the host platform, with an authenticated version
  lookup and clearer messaging when the GitHub API rate limit is hit.

### Internal

- The `epics` command now lists board epics through the typed
  `Board.GetEpicsWithContext` library method instead of a hand-rolled request,
  dropping the bespoke envelope structs (bumps go-jira-lib to v1.16.4).

## v0.10.0 - 2026-05-26

### Changed

- **`--version` now prints only the semver string** (e.g. `v0.10.0`), dropping
  the `Version: ` prefix and `Commit: <sha>` suffix. This is a breaking change
  for scripts that parsed the old format: read the version token directly, and
  get the build commit from `go-jira schema` (the `commit` field).

### Features

- **Agent-friendly CLI surface.** New `schema` command exposes the full command
  and flag tree as JSON or text, every subcommand gained an Examples section,
  errors surface actionable hints (including "Did you mean" suggestions), and
  subcommands are grouped into named categories in the root help.
- **Structured errors and exit codes.** Failures exit with distinct codes per
  class (usage, auth, rate limit) and write a structured JSON error object to
  stderr, surfacing the HTTP status and `Retry-After` hint on rate limits.
- **Composable I/O.** Added a global `--quiet`/`-q` flag and `--no-color`
  (also honoring `NO_COLOR` and auto-disabling when stderr is not a terminal),
  plus `-` stdin support for `--ref`, `--comment`, `--description`, and `--jql`.
- **Time budgets.** Added a global `--timeout` flag (a persistent root flag
  inherited by every subcommand) so agents can cap how long any Jira operation
  runs, resolved through a shared per-command default.

### Internal

- Reject arguments containing control characters before any command runs while
  still allowing tab, newline, and carriage return for multi-line text flags.

## v0.9.0 - 2026-05-25

### Changed

- **Removed the OAuth client secret entirely.** go-jira is a public PKCE client,
  so no secret is needed for either interactive login or CI refresh-token
  injection (`oauth-env` mode). This is a breaking change: the
  `JIRA_OAUTH_CLIENT_SECRET` environment variable, the `--client-secret` flag,
  and the `DefaultOAuthClientSecret` build-time ldflag are gone. Drop them from
  your build, env, and CI configuration; nothing else about the OAuth flows
  changes.

## v0.8.0 - 2026-05-25

### Commands

- `go-jira` is invoked through subcommands. The Action behavior that transitions
  issues and posts comments lives under `go-jira run`; all action flags and
  `INPUT_*` environment variables are read there.

### Features

- **OAuth 2.0 support for Jira Data Center** (Authorization Code + PKCE for
  local login, refresh-token injection for CI/CD), built on
  `golang.org/x/oauth2`.
- New subcommands: `run`, `login`, `logout`, `whoami`,
  `token print|status|refresh`, and `config show`.
- Local token storage in the OS keyring, with an AES-256-GCM encrypted-file
  fallback (PBKDF2-HMAC-SHA256, 600k iterations).
- Automatic access-token refresh with rotation write-back, plus a single forced
  refresh + retry on a 401.
- Build-time embedding of a company-wide OAuth client via `-ldflags`
  (`DefaultOAuthClientID` / `DefaultOAuthClientSecret`); resolution order is
  env var > flag > embedded default.

### Internal

- Authentication refactored behind an `auth.Authenticator` strategy interface
  (`pkg/auth`) with `oauth-env > oauth-storage > bearer > basic` resolution.
- New packages: `pkg/auth`, `pkg/oauth`, `pkg/storage`.
