# CLAUDE.md — Copera CLI Project

This file gives Claude Code context for working on the `copera` CLI project.

---

## Project Layout

```
copera-cli/                     <- YOU ARE HERE (repo root = CLI project root)
├── .github/workflows/          <- CI (ci.yml) and release (release.yml) pipelines
├── cmd/copera/                 <- CLI entry point
├── commands/                   <- CLI subcommands + helpers.go (shared helpers)
├── internal/
│   ├── api/                    <- Typed API client (client.go, boards.go, docs.go)
│   ├── auth/                   <- Auth token resolution & storage
│   ├── build/                  <- Version info injected via ldflags
│   ├── cache/                  <- Cache layer with Store interface (ADR-005)
│   ├── caller/                 <- Which coding tool calls, and its open call (copera call)
│   ├── config/                 <- Multi-level config (ADR-002)
│   ├── exitcodes/              <- Exit code constants
│   ├── jsonedit/               <- Change one place in somebody else's JSON file, keep the other bytes
│   ├── output/                 <- Printer + Table (ADR-003)
│   ├── testutil/               <- Test helpers (mock server, config, RunCommand)
│   └── updater/                <- Auto-update: version check + self-replace
├── docs/
│   ├── ARCHITECTURE.md
│   └── decisions/              <- Architecture Decision Records (ADRs)
├── .goreleaser.yml             <- Cross-platform release builds
├── install.sh                  <- curl | bash installer
├── go.mod / go.sum
├── Makefile
├── PLAN.md                     <- Work plan and phase checklist
└── CLAUDE.md                   <- This file
```

---

## The CLI (repo root)

### What it is
A Go CLI named `copera` that wraps the [Copera public API](https://api.copera.ai/public/v1/).
Designed to be used by both **humans** (interactive, list/tree output) and **LLM agents** (JSON output, structured errors, non-interactive mode).

### Tech Stack
- **CLI framework**: `github.com/spf13/cobra`
- **Config**: `github.com/spf13/viper` (multi-level config, see ADR-002)
- **Config format**: TOML (`.copera.toml`, `.copera.local.toml`, profiles)
- **Table output**: `github.com/jedib0t/go-pretty/v6` (used only in `rows list`)
- **TTY detection**: `github.com/mattn/go-isatty`

### Key Patterns to Follow
1. **Output format**: Auto-detect TTY. JSON when piped. Human output when interactive. `--json` always forces JSON. `--output auto|json|table|plain`.
2. **Human output style**: Prefer metadata lists (`ID: ... / Name: ... / Updated: ...`) over tables for most commands. Tables are only for dense tabular data like `rows list`. Tree output uses `tree`-style connectors (`├──`, `└──`) for hierarchical data like `docs tree`.
3. **Errors**: Always emit structured JSON errors to stderr: `{"error":"type","message":"...","suggestion":"...","transient":false}`.
4. **Exit codes**: `0=ok, 1=fail, 2=usage, 3=not found, 4=auth, 5=conflict, 6=rate limit`; `copera call` adds `10=not reached, 11=hung up, 12=silence, 13=pending`.
5. **Non-interactive**: Never prompt if `--no-input`, `CI=true`, or stdout is not a TTY for destructive ops.
6. **Config hierarchy**: env var `COPERA_CLI_AUTH_TOKEN` > `--token` flag > `.copera.local.toml` > `.copera.toml` > `~/.copera.toml`.
7. **Profiles**: Each profile (`[profiles.name]`) holds its own `token`, `board_id`, `table_id`, `row_id`, `channel_id`, `doc_id`. Active profile resolution: `--profile` flag > `COPERA_PROFILE` env > `default_profile` config key > `"default"`.
8. **Default IDs**: Read from the active profile in config before requiring flags. Use `resolveID(args, flagValue, configDefault, name)` from `commands/helpers.go`.
9. **Pipe support**: Commands that accept content (`docs update`, `rows create`) must accept stdin when no flag provides the data.
10. **Caching**: Use the `Store` interface (ADR-005). Production uses `DiskStore`, tests use `MemStore`. Access cache through `newDocCache(cli, cfg)` or `newTableCache(cli, cfg)` helpers — never construct caches directly in commands.

### Implemented Commands
```
copera auth login|whoami|status|logout
copera connect [<tool>|--list] [--yes] [--dry-run]
copera disconnect <tool> [--yes]
copera boards list|get|create|update|delete|participants add|remove   (alias: bases)
copera tables list|get|export|create|update|delete|columns add|update
copera rows list|get|create|update|delete|description|column-content|update-column-content|authenticate|comment|comments|activities
copera rows query|aggregate|bulk|views|view
copera rows attachments download|upload|delete
copera rows comments attachments download
copera docs tree|search|get|content|update|metadata|create|delete
copera drive tree|search|get|download|upload|mkdir
copera designs list|get|open|versions|log|guide|init|pull|status|diff|check|push|screenshot
copera designs assets add
copera designs export|import|rename|trash|restore|fork
copera designs source|design|starters|handoff  (group alias: artifacts)
copera channels list|create|archive|unarchive
copera channels message send
copera channels participants add|remove
copera channels dm send
copera workspace info|me|members|teams|team create
copera bookings list|get
copera booking-types list
copera meeting-notes list|get
copera search <query>
copera omni channels list
copera omni conversations list|get
copera omni messages list
copera omni reply
copera omni whatsapp send|start
copera omni who-answers get|set|preview|coverage|ai-agents
copera omni ai-agents list|add|removal-impact|remove
copera contacts labels list|create|rename|recolor|delete
copera automations list|get|runs|run-get|run|retry|enable|disable
copera automations blocks|create|update-draft|validate|publish|archive
copera notifications list|read|unread|delete
copera call say|wait|end|replies|status|hook|setup
copera notify <text>
copera away on|off|status
copera cache status|clean
copera update [--version] [--force]
copera version
copera completion bash|zsh|fish
```

Notes:
- `rows get` accepts a `--row <number>` flag to look up a row by its visible Row# (alternative to the internal row ID).
- `copera call` prints only the person's words on stdout, also when piped; JSON needs an explicit `--json`. `call hook` must never exit with 2 (the coding tools read that as "go on") and never print anything but one JSON object. Call requests skip the client's retries, so that every command ends within `--wait` plus 15 seconds (`end`: plus the time to say the goodbye). They read the config from the home folder only (`callClient`), because setup lets tools run them without asking.
- The paragraph `call setup` installs is `commands/calls_setup.md`. Tool markers are in `internal/caller/tools.go`, hook formats in `commands/calls_setup.go`; check each vendor's docs before changing them.
- `auth whoami` shows the authenticated User/Email/User ID plus workspace, active profile, and token source.
- `rows comment`, `channels message send` and `channels dm send` take repeatable `--mention <user-id>` (max 20, unique) mapped to `mentionUserIds`; helpers live in `commands/mentions.go`.
- `api.Table` keeps the response bytes it was decoded from and re-encodes to them, so `tables get|list --json` never drops column fields without a Go struct (e.g. STATUS `workflow`). Do not build JSON output from re-encoded typed column structs.
- `api.APIError.Details` passes recovery fields from error bodies (`currentRevision`, `validationIssues`, `allowedTransitions`, `missingColumnIds`, `statusColumnId`, `fromStatusId`, `toStatusId`, `validOptions`) to the structured error's `details`; extend `errorDetailKeys` in `internal/api/client.go` for new ones.

### Not Yet Implemented
```
copera config set|get|list
copera schema <command>
```

---

## API Facts

- Base URL: `https://api.copera.ai/public/v1/`
- Auth: `Authorization: Bearer <token>`
- Token types: PAT (`cp_pat_`) for everything including docs; Integration key (`cp_key_`) for boards/channels only
- All IDs: 24-char hex ObjectId strings
- Rate limits: 50 req/min (board reads), 30 req/min (row create), 100 req/min (chat); docs not published
- Rate limit headers: `x-ratelimit-limit`, `x-ratelimit-remaining`, `x-ratelimit-reset`
- Error format: `{"error": "message", "code": "MACHINE_CODE"}`

### Board endpoints (prefix: `/board/`)
- `GET /board/list-boards` — list all boards (returns array)
- `GET /board/{boardId}` — get board
- `POST /board` — create board
- `PATCH /board/{boardId}` — update board
- `DELETE /board/{boardId}` — delete board
- `POST /board/{boardId}/participants` — add board participant
- `DELETE /board/{boardId}/participant/{participantId}` — remove board participant
- `GET /board/{boardId}/tables` — list tables (returns array with columns)
- `GET /board/{boardId}/table/{tableId}` — get table with columns
- `POST /board/{boardId}/table` — create table
- `PATCH /board/{boardId}/table/{tableId}` — update table
- `DELETE /board/{boardId}/table/{tableId}` — delete table
- `POST /board/{boardId}/table/{tableId}/column` — add column
- `PATCH /board/{boardId}/table/{tableId}/column/{columnId}` — update column
- `GET /board/{boardId}/table/{tableId}/rows` — list rows
- `GET /board/{boardId}/table/{tableId}/row/{rowId}` — get row
- `GET /board/{boardId}/table/{tableId}/row-number/{rowNumber}` — get row by visible Row#
- `POST /board/{boardId}/table/{tableId}/row` — create row
- `POST /board/{boardId}/table/{tableId}/row/{rowId}/comment` — create comment
- `GET /board/{boardId}/table/{tableId}/row/{rowId}/comments` — list comments (paginated)
- `GET /board/{boardId}/table/{tableId}/row/{rowId}/md` — get the fixed legacy row markdown description
- `POST /board/{boardId}/table/{tableId}/row/{rowId}/md` — legacy API endpoint for updating the fixed row description; not exposed by the CLI
- `GET /board/{boardId}/table/{tableId}/row/{rowId}/column/{columnId}/md` — get a RICH TEXT (DESCRIPTION) column cell's markdown content; returns `{content}` (empty string when unset)
- `POST /board/{boardId}/table/{tableId}/row/{rowId}/column/{columnId}/md` — update a RICH TEXT (DESCRIPTION) column cell (async, 202); body: `{operation, content}`
- `GET /board/{boardId}/table/{tableId}/row/{rowId}/column/{columnId}/file/{fileId}/download` — download a FILE column attachment
- `POST /board/{boardId}/table/{tableId}/row/{rowId}/column/{columnId}/file` — upload a file to a FILE column cell (multipart)
- `DELETE /board/{boardId}/table/{tableId}/row/{rowId}/column/{columnId}/file/{fileId}` — delete a FILE column attachment
- `GET /board/{boardId}/table/{tableId}/row/{rowId}/comment/{commentId}/file/{fileId}/download` — download a row comment attachment
- `POST /board/{boardId}/table/{tableId}/export` — render table view; body: `{boardId, viewId, format, ...}`; returns inline payload OR `asyncJob` for PDF/ZIP/large renders

Important for agents: the CLI no longer supports updating the fixed legacy row
description shown by `rows get` as `Description (legacy)`. A table can have
multiple columns named `Description` or type `DESCRIPTION`, so fetch the column
ID with `tables get --json` and update the intended cell with
`rows update-column-content <row-id> --column <column-id>`.

### Docs endpoints (prefix: `/docs/`)
- `GET /docs/tree?parentId=` — doc tree (children are fully hydrated `DocNode` objects)
- `GET /docs/search?q=&sortBy=&sortOrder=&limit=` — full-text search
- `GET /docs/{id}` — doc metadata
- `GET /docs/{id}/md` — markdown content
- `POST /docs/{id}/md` — update content (async, 202); body: `{operation, content}`
- `POST /docs/` — create doc; body: `{title, parent?, content?}`
- `PATCH /docs/{id}` — update properties; body: `{title?, icon?: {type, value}, cover?: {type, value}}`
- `DELETE /docs/{id}` — soft-delete

### Design read endpoints (prefix: `/artifacts/`)
- `GET /artifacts/?scope=mine|shared&search=&after=&limit=` — list artifacts (connection: `edges[].node`, `endCursor`, `hasNextPage`)
- `GET /artifacts/starters` — curated design starters
- `GET /artifacts/{id}` — metadata + `currentVersion` (manifest and file inventory)
- `GET /artifacts/{id}/versions?after=&limit=` — immutable versions
- `GET /artifacts/{id}/versions/{versionId}` — one version
- `GET /artifacts/{id}/versions/{versionId}/source?path=&cursor=|startOffset=` — bounded UTF-8 slice; follow `nextCursor` until `eof`. A credential-shaped file is refused (400)
- `GET /artifacts/{id}/versions/{versionId}/design` — shared design export
- `GET /artifacts/{id}/handoff?versionId=&maxInlineBytes=` — hand-off pack; `files[].omitted` / `spec.omitted` is `over_budget` (fetch via source) or `sensitive` (never fetch); `design.assets[].url` expires in ~5 minutes
- The read commands above need a PAT with Drive access. The authoring commands need Designs permission.

### Chat endpoints (prefix: `/chat/`)
- `GET /chat/channels` — list channels (paginated; supports kind/query filters)
- `POST /chat/channel/{channelId}/send-message` — send a message to a channel
- `POST /chat/channel` — create a channel
- `POST /chat/channel/{channelId}/participants` — add channel participant(s)
- `DELETE /chat/channel/{channelId}/participant/{participantUserId}` — remove channel participant
- `POST /chat/channel/{channelId}/archive` — archive a channel
- `POST /chat/channel/{channelId}/unarchive` — unarchive a channel
- `POST /chat/direct-message/send-message` — send a direct message to a user

### Workspace endpoints (prefix: `/workspace/`)
- `GET /workspace/info` — workspace metadata
- `GET /workspace/me` — the authenticated PAT user's identity (User/Email/User ID)
- `GET /workspace/members` — list workspace members (paginated)
- `GET /workspace/teams` — list teams (paginated)
- `POST /workspace/team` — create a team

### Bookings endpoints
- `GET /bookings` — list bookings (paginated)
- `GET /bookings/{id}` — get a booking
- `GET /booking-types` — list booking types

### Meeting-notes endpoints
- `GET /meeting-notes` — list meeting notes (paginated)
- `GET /meeting-notes/{noteId}` — get a meeting note

### Notifications endpoints (prefix: `/notifications/`)
- `GET /notifications/?after=&before=` — list notifications owned by the PAT user; returns `{notifications, unreadCount, count}`. Cursors are notification IDs (24-char ObjectId).
- `PATCH /notifications/{id}` — mark as read/unread; body: `{status: "read" | "unread"}`
- `DELETE /notifications/{id}` — delete; returns `{_id}`

### Calls endpoints (prefix: `/calls/`)
Personal token with the Notifications permission; a token rings only its owner.
- `POST /calls/` — ring, or speak in this caller's open call; body: `{say, caller: {name, key?, about?, session?}, reason?, wait?}`; returns `{callId, status, heard: [{id, text, at}], messageId?}`
- `POST /calls/{id}/say` — body: `{text, wait?}`; speaks in that call, and never rings: for a call that is over it only returns how it ended
- `GET /calls/{id}?wait=` — long-poll, at most 55 s; each `heard` item is returned once
- `POST /calls/{id}/end` — body: `{say?}`; returns `{status}`
- `GET /calls/replies?session=&key=&about=&wait=` — answers from the CLI chat, each returned once
- `POST /calls/messages` — body: `{text, caller}`; returns `{messageId}` (202)
- `GET /calls/away`, `PUT /calls/away` — `{away}`

### Key API quirks
- Docs tree: children are fully hydrated `DocNode` objects (not stubs). No `--depth` parameter needed.
- Docs search: `createdAt`/`updatedAt` are millisecond epoch strings, not RFC3339. `parents` is `[]SearchParent` (objects with `_id` and `title`), not string IDs.
- Row LINK columns: `value` is an array of foreign row IDs, `linkValue` is an array of display strings (index-matched). The table schema does not reference the target table.

---

## ADR Summary

| ADR | Decision |
|-----|----------|
| ADR-001 | Use Cobra + Viper for the new CLI (not raw `flag`) |
| ADR-002 | Cosmic-config-style 5-level config hierarchy |
| ADR-003 | Auto TTY detection; `--json`/`--output` flags |
| ADR-004 | Token-based auth (no type distinction); env var always wins |
| ADR-005 | File-based caching with Store abstraction; versioned temp dir; custom text format for table schemas |

See `docs/decisions/` for full records.

---

## Working on This Project

### Before starting a new feature
1. Read `PLAN.md` to understand current phase and what's been done.
2. Read the relevant ADR in `docs/decisions/` for the area you're changing.
3. Read existing code in the same package before writing new code.

### Code conventions
- Package names: lowercase, single word.
- Errors returned up the stack; only commands call `os.Exit`.
- All public API responses deserialized into typed structs in `internal/api/`.
- Config access only through `internal/config` package (never call `viper.Get` in commands directly).
- Use `internal/output` for all output — never `fmt.Print` directly in commands.
- Shared command helpers live in `commands/helpers.go`: `requireAPIClient`, `apiError`, `handleConfigErr`, `resolveID`, `newDocCache`, `newTableCache`, `truncate`.

### When adding a new command
1. Add types to `internal/api/` for the new endpoint.
2. Add the command file to `commands/`.
3. Register it in `commands/root.go` via `cmd.AddCommand(newXxxCmd(cli))`.
4. Add `--json` and `--output` flag support via `cli.Printer.IsJSON()` / `cli.Printer.PrintJSON()`.
5. For human output, prefer metadata list format (`cli.Printer.PrintLine(fmt.Sprintf("Label: %s", value))`).
6. Use `requireAPIClient(cli)` to get the API client and config.
7. Use `resolveID(args, flagValue, cfg.XxxID, "description")` for ID resolution.
8. Add a `commands/<name>_test.go` using `testutil.RunCommand`.
9. Update `PLAN.md` to check off the completed item.

### Testing

**Run tests:**
- `make test` — unit tests only (no network, no real tokens)
- `make test-integration` — integration tests (require `COPERA_CLI_AUTH_TOKEN`)

**Test infrastructure (`internal/testutil`):**
- `testutil.WriteTempConfigAt(t, path, tomlContent)` — writes a TOML config to a specific path, auto-cleanup
- `testutil.SetEnv(t, key, value)` — sets env var with auto-restore
- `testutil.NewMockServer(t, routes)` — wraps `httptest.NewServer`, returns URL to point config at
- `testutil.RunCommand(t, args, stdin)` — executes the root Cobra command with a fresh `MemStore` (no disk I/O), returns `Result{Stdout, Stderr, ExitCode}`
- `testutil.RunCommandWithStore(t, args, stdin, store)` — same but with a shared `cache.Store` for tests verifying cache behavior across multiple invocations

**Cache testing pattern:**
- Single-call tests: use `testutil.RunCommand` (each call gets its own `MemStore`)
- Multi-call cache tests: create `store := cache.NewMemStore()` and pass to `testutil.RunCommandWithStore` for both calls

**Rules:**
- Never hit the real API in unit tests — always use `testutil.NewMockServer`
- Never use real tokens in tests — use `"tok_test_fake"`
- Never read/write real files from disk during tests — use `MemStore` for caches, temp dirs for config
- Use `require.NoError` for setup, `assert.*` for behaviour checks
- Table-driven tests for anything with 3+ input variations

### Release

- **CI:** `.github/workflows/ci.yml` — tests + lint on push/PR to main
- **Release:** `.github/workflows/release.yml` — on tag push (`v*`): tests -> goreleaser -> upload to S3 CDN
- **CDN:** `https://cli.copera.ai` (CloudFront -> S3). All downloads go through CDN, not GitHub Releases.
- **Auto-update:** Background version check on every command (cached 24h, suppressed in JSON/CI/quiet). `copera update` for explicit self-update.
- **Install:** `curl -fsSL https://cli.copera.ai/install.sh | bash`

---

## AGENTS.md

There is a separate `AGENTS.md` at the repo root with agent-specific instructions for using the CLI once it's built.
