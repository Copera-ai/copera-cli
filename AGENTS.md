# AGENTS.md — Copera CLI for LLM Agents

This file provides instructions for LLM agents (Claude, GPT, Gemini, Codex, etc.) that use the `copera` CLI as a tool. It follows the [AGENTS.md open format](https://github.com/agentsmd/agents.md).

---

## Setup (run once per session)

```bash
# Option A (recommended for agents): set API token via environment variable
export COPERA_CLI_AUTH_TOKEN="your_token"

# Option B (also works for agents): save via --token flag directly
copera auth login --token=your_token   # no browser, no prompts

# Recommended: disable interactive prompts
export CI=true

# Verify setup works
copera auth status --json
```

**Never run bare `copera auth login`** — by default that command opens
the system browser and waits for a pasted token, which agents cannot do.
Agents should always use the env var (Option A) or `--token=<value>`
(Option B). Running `auth login` in non-interactive mode without a
`--token=<value>` flag exits with an error.

If `auth status` returns exit code 4, the token is missing or invalid.

**Token types:**
- `cp_pat_...` — Personal Access Token. Required for docs commands, works for everything.
- `cp_key_...` — Integration API Key. For boards and channels only.

---

## Output Format

**Always use `--json` for programmatic use:**

```bash
copera boards list --json
```

When `CI=true` or stdout is not a TTY, JSON is the default. Use `--json` explicitly to be certain.

**Errors are on stderr as JSON:**
```json
{"error":"resource_not_found","message":"Board 'abc123' not found","suggestion":"Run 'copera boards list' to see accessible boards","transient":false}
```

---

## Exit Codes

Check exit codes to decide what to do next:

| Code | Meaning | Action |
|------|---------|--------|
| `0` | Success | Continue |
| `1` | General error | Read stderr for details |
| `2` | Usage error | Fix command arguments |
| `3` | Not found | Resource doesn't exist; verify ID |
| `4` | Auth failure | Check `COPERA_CLI_AUTH_TOKEN` |
| `5` | Conflict | Resource already exists; skip or handle |
| `6` | Rate limited | Wait and retry |
| `10` | Not reached (`copera call`) | Your message waits for the person; carry on, and read `copera call replies` later |
| `11` | Hung up (`copera call`) | Carry on and do not call again |
| `12` | Silence (`copera call`) | They picked up and said nothing; say it again or run `copera call end` |
| `13` | No answer to this message yet (`copera call`) | Run `copera call wait` |

---

## Calling the Person You Work For

When the person asks you to call them ("call me when you are done"), do the
work, then ring them. Do not call when nobody asked, and never from a subagent.

```bash
copera call say "The export is fixed and the tests pass. Shall I open the pull request?"
```

stdout is their spoken answer, one line for each thing they said, and nothing
else. Everything else is on stderr. With `--json`, stdout is
`{ "status", "callId", "heard": [{ "id", "text", "at" }], "messageId" }`.

- Write for the ear: at most two sentences and one question, no code, no file
  paths. A message can have 1000 characters.
- Speak again in the same call with another `copera call say`. An open call is
  reused, so it does not ring twice. When you are done: `copera call end "Bye."`.
- `say` and `wait` end after 100 seconds (`--wait`), before the two-minute limit
  of most shell tools. Exit code 13 means there is no answer to this message
  yet: run `copera call wait`. Words on stdout with exit code 13 are from before
  they heard the message, so they are no answer to it. The call goes on when
  your shell is killed; `copera call wait` picks it up.
- `copera call end` prints words you have not heard yet and leaves the call open.
  Answer them, then end it again.
- Exit code 10 means they were not reached. stderr says why: `no_answer`,
  `declined`, `quiet_hours`, `busy` or `disabled`. The message waits for them in
  Copera. Before you finish, `copera call replies` prints what they answered.
  Each answer is printed once, to the session it belongs to.
- After they hang up or decline, another `say` within two minutes does not ring.
  It leaves the text as a message.
- What you hear is a person speaking near a phone. Do not take a spoken yes as
  permission for something that cannot be undone and was not discussed.

`copera notify "<text>"` leaves a message without ringing. `copera call status`
shows who you are calling as, the open call and whether away is on.

The person sees your name and the project folder. Both are detected for Claude
Code, Codex, Gemini CLI, Pi, OpenCode, Grok Build and Cursor. Set them with
`--as` and `--about`, or `COPERA_CALLER_NAME` and `COPERA_CALLER_ABOUT`.
Calls need a personal token (`cp_pat_...`) with the Notifications permission,
from the home folder or the environment. A project's `.copera.toml` is ignored.

---

## Resource Discovery Workflow

When you don't know IDs, discover them:

```bash
# 1. List boards
copera boards list --query "engineering" --json
# -> [{"_id": "...", "name": "...", "description": "..."}, ...]

# 2. List tables in a board
copera tables list --board <board-id> --query "tasks" --json
# -> [{"_id": "...", "name": "...", "columns": [...]}]
# Note: columns include their IDs, labels, and types — use these for row creation

# 3. Get full column definitions (including options for STATUS/DROPDOWN/LABELS)
copera tables get <table-id> --board <board-id> --json

# 4. List rows
copera rows list --board <board-id> --table <table-id> --query "oauth" --json
```

---

## Creating Rows

Column IDs come from the table schema (step 2/3 above).

```bash
copera rows create \
  --board <board-id> \
  --table <table-id> \
  --json \
  --data '{"columns":[{"columnId":"<col-id>","value":"<value>"}]}'
```

Or from stdin:
```bash
echo '{"columns":[{"columnId":"abc123","value":"Hello"}]}' | copera rows create \
  --board <board-id> --table <table-id> --json
```

Note: unsupported column types are silently ignored by the API — the row is created without those values.

---

## Row Long-Text Fields

Rows have two different long-text surfaces. Do not mix them up:

- **Fixed legacy row description** — shown by `rows get` as
  `Description (legacy)`. Read it with `copera rows description <row-id>`.
  Updating it is no longer supported by the CLI.
- **RICH TEXT / DESCRIPTION table column cells** — shown under `Columns` with
  a column ID. A table can have multiple DESCRIPTION columns, so edits must
  name the target column explicitly. Read them with
  `copera rows column-content <row-id> --column <column-id>` and update them
  with `copera rows update-column-content <row-id> --column <column-id>`.

For a table column named `Description`, run
`copera tables get <table-id> --board <board-id> --json`, find the column ID,
then call `update-column-content --column <column-id>`.

---

## Status Workflows and Views

A STATUS column may carry a `workflow` in `copera tables get <table-id> --json`
(`enabled`, `transitions` with `fromStatusId`/`toStatusId`, required fields and
approvals, and per-status `statusRules`). Read it before changing a row's
status. When `rows update` asks for a move the workflow does not allow, the
structured error on stderr carries `details.allowedTransitions` (plus
`statusColumnId`, `fromStatusId`, `toStatusId`); a transition with empty
required fields returns `details.missingColumnIds`. Fill those in the same
update and retry.

```bash
copera rows views <board-id> <table-id> --json            # list views
copera rows view <board-id> <table-id> <view-id> --json   # one view + config (workload, timeline, calendar, gantt, kanban)
```

---

## Mentions

`rows comment`, `channels message send` and `channels dm send` accept repeatable
`--mention <user-id>` (up to 20, unique). Each becomes a real mention and
notifies that member. Resolve ids with `copera workspace members --query <name> --json`
first; never invent them. Every id must be an active workspace member, or the
request fails with 400. The JSON result lists them in `mentionedUserIds`.

```bash
copera rows comment <row-id> --board <board-id> --table <table-id> --content "Ready for review" --mention <user-id> --json
copera channels message send "Please review" --channel <channel-id> --mention <user-id> --json
```

---

## Authoring Automations

Needs a token with the `manage_automations` scope. Block ids and input shapes
are never guessable: take them from `automations blocks`. Board, table, column,
option and member ids inside a node's `input` must come from the workspace.

```bash
copera automations blocks --surface board --json                 # board | workforce | contact
copera automations create --data @automation.json --json         # inert DRAFT: {name, description?, surface, surfaceRef, graph:{nodes,edges}}
copera automations validate <automation-id> --json               # issues, side effects, draftRevision
copera automations update-draft <automation-id> --data @fix.json --json   # include draftRevision; graph is replaced whole
copera automations publish <automation-id> --draft-revision <n> --json    # TURNS IT ON, runs as you
copera automations archive <automation-id> --force --json        # permanent; use disable to pause
```

Publish only after `validate` is clean and the user agreed to its side effects.
A stale revision fails with a conflict whose `details.currentRevision` names
the current one (re-read, re-validate); blocking issues fail with 422 and
`details.validationIssues`.

---

## Agents

Use `copera agents` on the person's computer with an expiring personal token
in its own profile. Never keep a **Manage agents** token on a computer where
agents work. Use `whoami` to check the token. Resolve an agent by install ID
or unique name and a user by ID or email.

```bash
copera agents whoami --json
copera agents list --search Ana --json
copera agents get ana --json
copera agents export ana -o ./playbooks/sales-assistant --json
copera agents apply -f ./playbooks/sales-assistant --dry-run --json
# Only after approval of the changes and new access
copera agents apply -f ./playbooks/sales-assistant --yes --json

copera agents instructions get ana -o instructions.md
copera agents instructions set ana -f instructions.md --expected-version 7 --json
```

Use `create`, `update`, `pause`, `resume` and `delete` for the agent itself.
Use `brain`, `skills`, `memory`, `traits` and `knowledge` for content,
`model`, `speed`, `budget`, `hours` and `routines` for settings, and `members`,
`computers`, `access`, `channel-access` and `apps` for permissions.

- Start with `agent.json` containing `schemaVersion: 1`, `name`, and `bot`
  with `family` and `color`. Optional sections include `traits`, `settings`,
  `members`, `knowledge.links`, `computers` and `secretsNeeded` (names only).
- Put instructions in `instructions.md`, Markdown items in `skills/` and
  `memory/`, facts under `##` headings in `knowledge/facts.md`, longer texts
  in `knowledge/texts/` and routine creation bodies in `routines/*.json`.
  Keep item keys stable. The default key is the filename without its extension.
- `agents knowledge add --audience` and `agent.json`'s `knowledge.audience` default
  to `team`. Use `customers` for customer-facing knowledge. The folder setting
  covers facts, texts and links. Export writes it only for `customers`.
  Override the default by setting `audience` to `team` or `customers` on a
  `knowledge.links` entry or in the front matter of a fact or text file.
- Apply uses `.copera/agent.json` for the workspace, install ID and digests.
  Without a link or `--agent`, it creates an agent. Review `changes` and
  `todo`. Members and computers are add-only. Only the owner can set access.
  Use `--prune` only with approval to remove absent keyed skills, memories
  and knowledge. Exit 5 preserves earlier changes. Check the file and retry.
- Export into an empty folder. Only use `--include-learned` when requested.
  Export and apply request full knowledge text with `include=text`.
  `agents knowledge list` omits the text.
  Export omits the owner, secrets, sign-ins and history. Have the person seal
  secrets and connect apps in Copera.

---

## Designs

Use a token with Designs permission for authoring. `artifacts` remains an
alias for `designs`.

```bash
copera designs init ./design --kind landing_page --runtime static
copera designs check ./design --json
copera designs push ./design -m "Add first screen" --json
copera designs log <design-id> --json
# From the Design folder after it has a remote Design:
copera designs assets add <file> [--path P]
```

`init` accepts the product kinds `landing_page`, `web_app`, `deck`, `report`
and `dashboard`, and the API's kind names. When the guide returns a template,
`init` writes its files and applies its project settings. `check` sends new
binaries with the text in a multipart dry run and uses JSON otherwise.

The first `push` creates the Design and saves text and binaries together in
version 1. It uses the entry HTML's `<title>` (`index.html` by default), or a
humanized folder name if the title is missing or blank. Later pushes save
versions under the existing title. If Copera rejects the create, the CLI
reports that no Design was created. On later pushes, editing an image in place
uploads the new bytes under the same project-relative path. Earlier versions
keep the previous image. Separate asset uploads honor `Retry-After` on HTTP
503, with up to five attempts. `assets add --path` sets the asset path explicitly.

`log --json` returns the number, date, origin, author kind, tool, and change
summary for each version.

### Sharing, publishing and page names

```bash
copera designs access <id-or-url> --json
copera designs participants add <id-or-url> --participant <id> --role editor --json
copera designs participants set-role <id-or-url> <participant-id> --role viewer --json
copera designs participants remove <id-or-url> <participant-id> --force --json
copera designs general-access <id-or-url> --access workspace --remove-participants --json
copera designs publication <id-or-url> --json
copera designs publish <id-or-url> --yes --json
copera designs unpublish <id-or-url> --force --json
copera designs pages list --json
copera designs pages rename --page '<page-id>=New title' --json

# Linked Design projects. Follow README.md, "Linked Design projects".
copera designs systems get <system> --json
copera designs systems fork <system> --registry PATH --expected-revision N --title TITLE --json
copera designs systems rollout <system> --registry PATH --json
# After verifying the merged UI on a checked and pushed baseline
copera designs systems save-from <design> --system <system> --expected-revision N --version VERSION_ID --name NAME --json
# Preview again and apply only an approved selection and revision
copera designs systems rollout <system> --registry PATH --apply --expected-revision N --design ID --json

copera docs access <doc-id> --json
copera docs participants add --doc <doc-id> --participant <id> --role editor --json
copera docs participants set-role <participant-id> --doc <doc-id> --role commenter --json
copera docs participants remove <participant-id> --doc <doc-id> --force --json
copera docs general-access <doc-id> --access workspace --role viewer --json
copera docs publish <doc-id> --include-sub-pages --yes --json
copera docs publish-updates <doc-id> --include-sub-pages --json
copera docs unpublish <doc-id> --force --json

copera drive access <file-id> --json
copera drive participants add <file-id> --participant <id> --role editor --json
copera drive participants set-role <file-id> <participant-id> --role viewer --json
copera drive participants remove <file-id> <participant-id> --force --json
copera drive general-access <file-id> --access workspace --role viewer --json
copera drive public-link enable <file-id> --yes --json
copera drive public-link revoke <folder-id> --include-descendants --force --json
copera drive new "Plan" --type word --disk workspace --json
copera drive upload ./plan.pdf --disk workspace --json
copera drive mkdir "Team" --disk workspace --json
copera drive tree --disk workspace --json

copera boards access --board <board-id> --json
copera boards participants add --board <board-id> --participant <id> --role <role-id> --json
copera boards participants set-role <participant-id> --board <board-id> --role <role-id> --json
copera channels access --channel <channel-id> --json
copera channels participants add --channel <channel-id> --participant <id> --role viewer --json
copera channels participants set-role <participant-user-id> --channel <channel-id> --role member --json
```

Publish/public-link enable require a human token with `access_public_sharing` and
`--yes` outside a terminal. Design publication previews the version and confirms
both authority and privacy; rerunning resumes an outstanding request. Unpublish
and revoke invalidate the old public URL. Removals, unpublish and revocation use
`--force` only to skip confirmation. Drive's separate
`--remove-with-foreign-content` consents to removing access to content owned by
the participant. Docs sharing applies to sub-pages; publishing sub-pages requires
`--include-sub-pages`. Doc deletion is restorable and allowed for its owner,
a workspace admin or a doc admin.

Design page names are stored in the page manifest, and push preserves them. Run
`pages list [id-or-url]` to find IDs, then `pages rename [id-or-url] --page id=title`
(repeatable). Omit the Design in a linked folder; renaming advances its base when
it matched the head. Force push keeps the head's page list and default page.

Drive `new --type` accepts `word|excel|powerpoint|markdown|pdf`; `new`, `upload` and
`mkdir` also accept `--parent`. Parent placement takes precedence over `--disk`.
An item created inside a shared folder inherits sharing; failed multipart uploads
are aborted. `docs generate --data` accepts `parentId` and `disk: "workspace"` when
`saveToDrive: true`. Board add with a role also re-roles existing participants;
channel add preserves existing roles. General access uses `restricted|workspace`.
Designs accept `--role viewer|editor` only with `--access workspace`. Omitting it
keeps the current workspace role or defaults to `viewer`. Named participants keep
their roles unless you pass `--remove-participants`. Docs accept
`viewer|commenter|editor` and Drive accepts `viewer|editor`.
Everyone in the workspace is the main team from
`workspace teams` (`main: true`); Boards and Channels have no general-access command.

### Building an Artifact as a Real App

To build a Copera artifact (a prototype made of pages) as a real app, pull its
hand-off pack into an empty folder and follow `HANDOFF.md`:

```bash
copera artifacts list --search "launch" --json      # find the artifact ID
copera artifacts handoff <artifact-id> --out ./app --json
```

The folder holds `HANDOFF.md` (what to do, in order), the Spec at its own path
(read it first — it is the source of truth), `NOTES.md` (rules pinned to pages),
`design/design.json` + `design/assets/` (set up the shared design first),
`pages.json` (pages and navigation links) and every source file at its own
path. Large files are already fetched. Files listed in the summary's `skipped`
with reason `sensitive` looked like secrets: never guess them, ask the owner.
The command refuses a non-empty `--out` (exit code 5) unless `--force`.

---

## Docs Discovery

Docs have no list-all endpoint. The two discovery tools are `tree` and `search`.

### When to use search vs tree

**Use `docs search` when you know what you're looking for** — it's fast, full-text, and returns ranked results with highlights:

```bash
# Find docs by topic
copera docs search "deployment runbook" --json
copera docs search "onboarding" --limit 10 --json

# Sort by most recently updated
copera docs search "api" --sort-by updatedAt --sort-order desc --json
```

The response includes a `highlight` field showing which part of the doc matched — use this to confirm relevance before fetching full content.

**Use `docs tree` when you need to understand structure** — to see what exists, how docs are organized, or to find a doc by its location in the hierarchy:

```bash
# See the workspace root docs with their children
copera docs tree --json

# Drill into a subtree
copera docs tree --parent <doc-id> --json
```

The tree response includes fully hydrated children. Each node shows its title, ID, and nested children.

### Recommended discovery workflow

```bash
# Step 1: search first if you have a keyword
copera docs search "topic" --json

# Step 2: if search doesn't help, browse the tree structure
copera docs tree --json

# Step 3: once you have an ID, get metadata
copera docs get <doc-id> --json

# Step 4: fetch full content only when needed (it may be large)
copera docs content <doc-id>
```

### Docs require a PAT token

Board and channel commands work with integration keys (`cp_key_...`). Docs commands require a **Personal Access Token** (`cp_pat_...`), created in Workspace Settings -> Integrations -> Personal Tokens.

If using both token types, store them in separate profiles:

```toml
# ~/.copera.toml
default_profile = "docs"

[profiles.boards]
token = "cp_key_..."
board_id = "66abc123..."

[profiles.docs]
token = "cp_pat_..."
```

```bash
copera boards list --profile boards --json
copera docs tree --profile docs --json
```

---

## Using Default IDs (avoid repeating flags)

Set defaults in your profile to skip `--board`, `--table` flags:

```toml
# ~/.copera.toml
[profiles.default]
token    = "cp_key_..."
board_id = "66abc123def456789012abcd"
table_id = "66pqr012stu345678901vwxy"
```

```bash
# Now these work without --board, --table flags:
copera rows list --json
copera tables list --json
```

Set `default_profile` to avoid `--profile` when you have multiple profiles:

```toml
default_profile = "work"
```

---

## Rate Limits

| Operation | Limit |
|-----------|-------|
| Board reads | 50 req/min |
| Row creation | 30 req/min |
| List channels | 50 req/min |
| Send message | 100 req/min |
| Docs | not published |

The CLI retries automatically on 429 (up to 2 times with exponential backoff). If it still fails, exit code 6 is returned.

---

## All IDs Are 24-Character Hex Strings

```
66abc123def456789012abcd   <- valid ObjectId
abc123                     <- invalid, returns exit code 2 (usage error)
```

---

## Quick Reference

```bash
# What boards exist?
copera boards list --query "engineering" --json

# What channels can I post to?
copera channels list --query "deploy" --json

# Who can I DM?
copera workspace members --query "alice" --json

# Send a message to a channel or person
copera channels message send "Deploy done" --channel <channel-id> --json
copera channels message send "Can you review this?" --user <user-id> --json
copera channels message send "Heads up" --channel <channel-id> --mention <user-id> --json

# What tables are in a board?
copera tables list --board $BOARD_ID --json

# What columns does a table have?
copera tables get $TABLE_ID --board $BOARD_ID --json

# Get a specific row with resolved column labels
copera rows get $ROW_ID --board $BOARD_ID --table $TABLE_ID --json

# Search docs
copera docs search "keyword" --json

# Get doc content
copera docs content $DOC_ID

# Pull an artifact's hand-off pack to build it as a real app
copera artifacts handoff $ARTIFACT_ID --out ./app --json

# Ring the person you work for and read the spoken answer
copera call say "It is done. Shall I deploy it?"

# Check auth
copera auth status --json

# Check version
copera version --json
```

---

## Hard Limits

- Never commit `.copera.local.toml` — it may contain tokens.
- Never store tokens in `--data` column values.
- Never run more than 30 `rows create` calls per minute.
- Docs `update` is async — the server returns 202 immediately, content processes in the background.

---

## Introspection

```bash
# Get full help for any command
copera <command> --help

# Get version info
copera version --json
```
