# Copera CLI — Architecture Overview

> Version: 0.1 (draft)
> Date: 2026-03-23

---

## Purpose

`copera` is a command-line interface for the [Copera](https://copera.ai) platform. It wraps the [public REST API](https://developers.copera.ai/) to allow users and automated agents to manage boards, tables, rows, docs, and messaging from a terminal.

---

## Design Goals

| Goal | Description |
|------|-------------|
| **Human-friendly** | Colored tables, helpful prompts, clear error messages |
| **Agent-friendly** | JSON output, structured errors, exit codes, non-interactive mode, pipe support |
| **Simple config** | Config lives at multiple levels; overridable per-project and per-profile |
| **Composable** | Plays well with `jq`, `xargs`, shell scripts, and LLM tool-use pipelines |
| **Extensible** | New API endpoints slot in without restructuring |

---

## System Context

```
┌─────────────────────────────────────────────────────┐
│                   User / LLM Agent                   │
└──────────────────────┬──────────────────────────────┘
                       │ stdin / args / flags
                       ▼
┌─────────────────────────────────────────────────────┐
│                   copera CLI                         │
│  ┌──────────┐  ┌──────────┐  ┌────────────────────┐ │
│  │ commands │→ │  config  │→ │    api client      │ │
│  └──────────┘  └──────────┘  └────────┬───────────┘ │
│  ┌──────────┐  ┌──────────┐           │             │
│  │  output  │  │  cache   │           │             │
│  └──────────┘  └──────────┘           │             │
└───────────────────────────────────────┼─────────────┘
                                        ▼
                         ┌──────────────────────────┐
                         │  Copera REST API          │
                         │  api.copera.ai/public/v1  │
                         └──────────────────────────┘
```

---

## Internal Package Map

### `internal/api`
Typed HTTP client for the Copera API. Each resource group has its own file.

```
client.go     — base HTTP client, auth header injection, retry, rate-limit handling
boards.go     — ListBoards, GetBoard, ListTables, GetTable, ListRows, GetRow, CreateRow
chat.go       — SendMessage
docs.go       — stub (API not yet public)
types.go      — shared response types (Board, Table, Row, Column, Message…)
errors.go     — typed API error + HTTP status mapping to CLI exit codes
```

Responsibilities:
- Inject `Authorization: Bearer <token>` on every request.
- Parse `x-ratelimit-*` headers; surface rate-limit info to caller.
- Retry on 429 with `Retry-After` delay (max 3 attempts).
- Deserialize API errors into `APIError{Code, Message}` struct.
- Map HTTP status codes to CLI exit codes (see ADR-003).

### `internal/config`
Multi-level configuration loader built on Viper.

```
config.go     — Config struct, Load(), Defaults(), Validate()
levels.go     — file path resolution for each config level
profile.go    — profile management (list, create, select)
```

Config file resolution order (highest wins):
1. `COPERA_CLI_AUTH_TOKEN` env var (token only)
2. `--token` / `--profile` CLI flags
3. `.copera.local.toml` (CWD)
4. `.copera.toml` (CWD)
5. `~/.copera.toml`

Within each file, the active profile (`[profiles.<name>]`) is selected via `COPERA_PROFILE` env var or `--profile` flag (default: `"default"`). Each profile holds its own `token`, `board_id`, `table_id`, `row_id`, `channel_id`.

Full schema documented in `config.example.toml`.

### `internal/auth`
Auth token resolution and secure storage.

```
auth.go       — Resolve() returns token from highest-priority source
store.go      — read/write token to config file at chosen level
types.go      — auth types and token resolution result
```

### `internal/output`
Output formatting and TTY detection.

```
output.go     — Printer struct; TTY detection; route to formatter
json.go       — JSON / NDJSON renderer
table.go      — table renderer (go-pretty)
plain.go      — plain text (one value per line, for scripts)
errors.go     — structured JSON error emitter to stderr
```

Rule: commands never call `fmt.Print` directly — they call `output.Printer` methods.

### `internal/cache`
Disk cache for docs content (and future heavy GET responses).

```
cache.go      — Get/Set/Invalidate keyed by resource ID + hash
```

Default location: `$TMPDIR/copera-cli/` (configurable via `cache.dir`).
TTL configurable via `cache.ttl` (default: 1 hour).

---

## Command Layer (`commands/`)

Each file maps to a command group and follows this structure:
1. Define `cobra.Command` with `Use`, `Short`, `Long`, and `Example` fields.
2. Bind flags; validate required args.
3. Resolve config/defaults (board ID, channel ID, etc.).
4. Call `internal/api` function.
5. Pass result to `internal/output.Printer`.

```
root.go       — root command, global flags (--token, --profile, --output, --json, --quiet, --no-input)
auth.go       — auth login|status|logout
connect.go    — connect [<tool>|--list], disconnect <tool>
calls.go      — call say|wait|end|replies|status, notify, away (calls_session.go: the call itself, calls_hook.go: stop hook, calls_setup.go: setup)
docs.go       — docs tree|list|search|get|update
send.go       — send message
boards.go     — boards list|get  (alias: bases)
tables.go     — tables list|get
rows.go       — rows list|get|create|update|delete
config.go     — config set|get|list
version.go    — version (--json)
schema.go     — schema <command>
```

### Design authoring

- `designs init <dir> --adopt --kind K [--title T] [--entry FILE]` scans an existing
  static project and writes only local metadata and guide files in `.copera/`.
  It declines the default Design system and reports the files it will publish.
  Adoption reports the storage scopes, namespace, and files with storage
  references, followed by the commands to vendor supported outside links and
  push. A separate check is optional because push checks the project.
  The saved adoption flag skips hidden paths and rejects new credential-shaped
  files on subsequent status, diff, check, and push scans.
  It uses the kind guide if the `existing-app` topic request fails.
- `designs vendor --all [dir]` shares the single-URL downloader and rewrites
  supported source references to project-relative vendor files. Each run
  processes up to 32 distinct URLs and 20 MiB, and reports failed downloads
  without discarding successful ones. It recommends another run after either
  limit stops a download.
- `designs check [dir]` renders a dry run. `designs push [dir] -m SUMMARY`
  saves a version and returns the Design app URL as `appUrl` in JSON.
  Preview mode also returns its preview link as `url`. Check and push with `--wait`
  report screenshots by page under `.copera/shots/`, using
  `<page>-<width>-<scheme>.webp` with `light` as the default scheme. The report
  includes the route and omitted page IDs when the API supplies them. Only
  the first push accepts `--title`.
- `designs guide --topic TOPIC` forwards the topic to the API. Known topics
  include `existing-app`, `narration`, `live-runtime`, and
  `design-system-from-codebase`.

### Sharing and publication commands

Designs, Docs and Drive provide `access`, `participants add|set-role|remove` and
`general-access`. Designs accept `--role viewer|editor` only with `--access workspace`.
The CLI omits an unspecified role so the server keeps the current workspace role
or defaults to `viewer`. Named participants retain their roles unless removed
with `--remove-participants`. Boards and Channels provide `access` and `participants set-role`,
with optional `--role` on participant add. Commands use the API's access view and
normal client exit-code mapping; `--json` preserves nullable roles. Resource
permissions still apply; public publishing and links additionally require a human
token with `access_public_sharing`. Public operations prompt in a terminal or
require `--yes`. New removals, unpublishing and public-link revocation use
`confirmDestructive` with `--force` to skip confirmation. Drive's
`--remove-with-foreign-content` separately sends the API's foreign-content consent.

`designs publication|publish|unpublish` use preview and two affirmations before
publishing, resume outstanding requests and return the public URL. Docs provide
`publish`, `publish-updates` and `unpublish`, with `--include-sub-pages` on publish
and updates. Drive provides `public-link enable|revoke` (`--include-descendants`
for folder revocation) and `new --type word|excel|powerpoint|markdown|pdf`.
`new`, `upload`, `mkdir` and `tree` support `--disk workspace`; parent placement
wins when supplied. Upload failure attempts multipart abort. Document generation
accepts `parentId`/`disk` through its body with `saveToDrive: true`.

Design page names come from the stored page manifest, and a push preserves them.
`designs pages list [id|url]` shows each page's ID, title, surface, entrypoint and
default marker. `designs pages rename [id|url] --page id=title` accepts several
pages in one version. When a linked folder was based on the head, renaming moves
its base version, head revision and cached pages forward. `push --force` uses the
head's page list and default page rather than cached names.

### Self-update

`copera update` verifies the downloaded release archive against its published
checksum. Linux can replace a writable executable in a protected parent
directory. The staged runner rechecks the executable's SHA-256, reports the
backup path, and ignores interrupt signals during replacement and recovery.
On macOS, a protected parent directory requires a terminal for elevation.
JSON reports the completed result.

---

## Auth Flow

```
User runs: copera boards list

1. Check COPERA_CLI_AUTH_TOKEN env var
   → found: use it
   → not found: continue

2. Check --token flag
   → found: use it
   → not found: continue

3. Load config (multi-level)
   → found auth.token: use it
   → not found: emit error

   {
     "error": "auth_required",
     "message": "No API token found",
     "suggestion": "Run 'copera auth login' or set COPERA_CLI_AUTH_TOKEN",
     "transient": false
   }
   exit 4
```

---

## Output Format Decision Tree

```
Is --json flag set?
  YES → emit JSON to stdout
  NO  →
    Is --output <format> set?
      YES → use that format
      NO  →
        Is stdout a TTY?
          YES → emit human table with color
          NO  → emit JSON (agent-safe default)
```

---

## Config Hierarchy Diagram

```
Priority (high → low)
─────────────────────────────────────────────────────
  COPERA_CLI_AUTH_TOKEN     ← env var (token only)
  --token flag              ← per-invocation override
  .copera.local.toml        ← project-local secret (git-ignored)
  .copera.toml              ← project config (safe to commit, no tokens)
  ~/.copera.toml            ← personal config with all profiles
─────────────────────────────────────────────────────
Active profile: COPERA_PROFILE env var or --profile flag (default: "default")
Each profile holds: token, board_id, table_id, row_id, channel_id
─────────────────────────────────────────────────────
```

---

## Error Strategy

All errors emitted to **stderr** as JSON:

```json
{
  "error": "resource_not_found",
  "message": "Board '66abc123...' not found or not accessible",
  "suggestion": "Run 'copera boards list' to see accessible boards",
  "transient": false,
  "code": 3
}
```

Exit codes:
| Code | Meaning |
|------|---------|
| 0 | Success |
| 1 | General / unknown error |
| 2 | Usage error (bad flags, missing args) |
| 3 | Resource not found |
| 4 | Auth failure / permission denied |
| 5 | Conflict (resource exists) |
| 6 | Rate limit exceeded |
| 10–13 | How a `copera call` went: not reached, hung up, silence, still pending |

---

## Pipe & Stdin Support

Commands that accept content accept stdin via `-` as argument:

```bash
# Update doc from file
copera docs update <id> --content-file content.md

# Update doc from pipe
cat content.md | copera docs update <id>

# Send message from pipe
echo "Deploy complete" | copera send message --channel <id>

# Combine with jq
copera boards list --json | jq '.[].name'
```

---

## Caching

Docs content is cached to avoid redundant API calls:
- Cache key: `<resource-type>/<id>/<etag-or-hash>`
- Default TTL: 1 hour
- Location: `$TMPDIR/copera-cli/` or `cache.dir` from config
- `--no-cache` flag bypasses read; `--refresh-cache` forces refresh
- Cache is invalidated on successful update

---

## Future Extensibility

New API resources slot in with minimal changes:
1. Add types to `internal/api/types.go`
2. Add API calls to `internal/api/<resource>.go`
3. Add commands to `commands/<resource>.go`
4. Register in `commands/root.go`

The output, config, auth, and cache layers are shared infrastructure — new commands get them for free.
