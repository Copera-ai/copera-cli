# Copera CLI

`copera` is the official command-line interface for [Copera](https://copera.ai).
Use it to work with boards, tables, rows, docs, drive files, channels, and
workspace data from your terminal or from scripts.

## Install

### macOS / Linux

Run this in your terminal:

```bash
curl -fsSL https://cli.copera.ai/install.sh | bash
```

To install a specific version:

```bash
VERSION=0.1.0 curl -fsSL https://cli.copera.ai/install.sh | bash
```

By default, the installer writes to `/usr/local/bin/copera`. If that directory
requires elevated permissions, the script will ask for `sudo`.

### Windows

Open **PowerShell** and run this command. You do not need to run PowerShell as
Administrator; this installs `copera.exe` for your current Windows user.

```powershell
irm https://cli.copera.ai/install.ps1 | iex
```

Close and reopen PowerShell, then verify the install:

```powershell
copera version
```

To install a specific version:

```powershell
$env:VERSION = "0.1.0"; irm https://cli.copera.ai/install.ps1 | iex
```

### Manual Windows Install

If you prefer to download the archive yourself:

1. Download the Windows AMD64 zip for the version you want from the Copera CLI CDN.
2. Extract `copera.exe`.
3. Move it to a directory on your `PATH`, such as `%LOCALAPPDATA%\Microsoft\WindowsApps`.
4. Open a new PowerShell window and run `copera version`.

### From Source

```bash
go install github.com/copera/copera-cli/cmd/copera@latest
```

## Update

```bash
copera update
```

Use `copera update --version 1.2.0` to install a specific version, or
`copera update --force` to skip confirmation in a terminal. Noninteractive
updates run without a prompt. JSON output reports `current`, `target` and
`action` (`updated` or `up_to_date`). Linux can update a writable executable
in a protected directory and prints the backup path before replacement.
On macOS, updating in a protected directory requires running the command in a
terminal. The noninteractive error gives the exact command when elevation is needed.

### Unreleased

- Say "call me when you are done" to Claude Code, Codex or Gemini CLI and Copera rings you: `copera call setup claude`. See [Calls from your coding tools](#calls-from-your-coding-tools).
- Update an existing Design system from a pinned version with `systems save-from --system --expected-revision`. Use `systems fork` for the entire project and `systems rollout` to [preview and apply changes to linked drafts](#linked-design-projects).

### What's new in 0.22.0

- Author automations from the terminal: `automations blocks --surface`, `create`, `update-draft`, `validate`, `publish --draft-revision` and `archive`. Authoring needs a token with the `manage_automations` scope; `publish` turns the automation on and `archive` is permanent, so it asks for confirmation (or `--force`).
- `tables get --json` and `tables list --json` now return every column field the API sends, including STATUS column `workflow` (transitions, status rules, approvals), `dateReminderConfig`, `votingOptions`, `autoNumberOptions` and DURATION `numberOptions`. The human output of `tables get` adds a one-line workflow summary under STATUS columns.
- `rows view <board-id> <table-id> <view-id>` returns one view with its type-specific `config` (workload, timeline, calendar, gantt, kanban).
- Mention workspace members with repeatable `--mention <user-id>` on `rows comment`, `channels message send` and `channels dm send` (up to 20). Members are notified, and the JSON output lists them in `mentionedUserIds`; channel sends also report the new `messageId`.
- API errors keep their machine-readable details in the structured error's `details`: `validationIssues` and `currentRevision` for automation drafts, and `statusColumnId`, `fromStatusId`, `toStatusId`, `allowedTransitions` and `missingColumnIds` when a status workflow refuses a row update.

### What's new in 0.19.0

- Publish an existing static app with `designs init --adopt` and `designs push --wait`. Adoption lists the files to publish, skips hidden paths, refuses credential files, and recommends `designs vendor --all` when it finds supported outside links. Bulk vendoring keeps successful downloads and reports skips.
- Set the Design title on init or first push, or let Copera CLI infer it from the entry page and matching page titles.
- Every push mode prints the Design link. Check and push with `--wait` save screenshots for every page returned by the API.
- Request an authoring guide with `designs guide --topic`. Adoption uses the kind guide if the topic request fails.
- Self-update verifies the release checksum and completes in noninteractive and JSON mode.

### What's new in 0.18.2

- `copera designs vendor` accepts Google Fonts URLs copied directly from Google, including semicolon-separated axis values and multiple families.
- The first `copera designs push` names the Design from the entry HTML's `<title>` or a humanized folder name. Later pushes save versions under the existing title.
- `copera designs check` and `copera designs push` send vendored CSS and JavaScript within the source size limit as source files and keep WOFF2 fonts as assets.

### What's new in 0.18.1

- `copera update` no longer fails with "Text file busy" when it needs administrator rights.

## First Setup

For most people, the easiest authentication flow is:

```bash
copera auth login
```

The CLI prints a Copera URL, opens your browser when possible, then asks you to
paste the generated token back into the terminal. The printed URL is always
available, so the same flow works from WSL, SSH, and other terminals where the
browser may not open automatically.

If you already have a token:

```bash
copera auth login --token=cp_pat_xxx
```

For CI, scripts, and LLM agents, prefer an environment variable:

```bash
export COPERA_CLI_AUTH_TOKEN="cp_pat_xxx"
```

On Windows PowerShell:

```powershell
$env:COPERA_CLI_AUTH_TOKEN = "cp_pat_xxx"
```

## Try It

```bash
copera auth status
copera boards list
copera docs tree
copera search "onboarding"
```

Use `--json` whenever you want machine-readable output:

```bash
copera boards list --json
```

## Authentication Details

### Token Types

- Personal Access Token (`cp_pat_...`): required for docs, drive,
  notifications, and workspace-user commands; works for all supported commands.
- Integration API Key (`cp_key_...`): works for boards and channels only.

Docs and drive operations require a Personal Access Token with the appropriate
workspace permissions.

### Login Modes

| Command | Use it when |
|---|---|
| `copera auth login` | You want the guided browser flow. |
| `copera auth login --token=<value>` | You already have a token and want to save it directly. |
| `copera auth login --token` | You already have a token and want a masked paste prompt without opening a browser. |

### Token Resolution Order

The CLI loads credentials in this order:

| Priority | Source | Example |
|---|---|---|
| 1 | Environment variable | `COPERA_CLI_AUTH_TOKEN=cp_pat_xxx` |
| 2 | `--token` flag | `copera boards list --token cp_pat_xxx` |
| 3 | `.copera.local.toml` in the current directory | Project-local, git-ignored token |
| 4 | `.copera.toml` in the current directory | Shared project defaults |
| 5 | `~/.copera.toml` | User-level fallback |

More details are available in the
[Copera authentication guide](https://developers.copera.ai/guides/authentication).

## Common Commands

Run `copera <command> --help` for the full list of flags and examples.

### Auth

```bash
copera auth login
copera auth status
copera auth whoami
copera auth logout
```

### Connect a coding tool

```bash
copera connect [--list]
copera connect <tool> [--yes] [--dry-run]
copera disconnect <tool> [--yes]
```

Connect installs the user-level `copera-designs` and `copera-agents` skills for `claude-code`
(or `claude`), `codex`, `cursor`, or `opencode`. Codex, Cursor, and OpenCode
share both skill files. Codex also gets a dedicated `rules/copera.rules` file.
Writes are limited to those files and the ownership record at
`~/.copera/connect.json`, all separate from the tools' settings files.
Disconnect removes tracked files whose contents still match the record, keeping
the shared skills until the last tool disconnects.

### Calls from your coding tools

```bash
copera call setup claude        # or codex, gemini; shows what it writes, then asks
copera call setup claude --print
copera call setup claude --remove
```

Then start a new session, give it work and say "call me when you are done".
Copera rings you, reads the message to you and gives your spoken answer to the
tool. If you do not pick up, the message waits for you in the CLI chat, and the
tool gets the answer you type there.

Setup writes a short paragraph into the tool's instructions file, the
permission to run `copera call` without asking, and a stop hook. It leaves the
rest of those files as they are. Codex skips the hook until you trust it once
under `/hooks`. For any other tool that can run a command, copy the paragraph
that `--print` shows into its instructions file.

```bash
copera away on                  # ring me whenever one of these tools stops
copera away off                 # ring me only when I ask for it (default)
copera away status
```

The commands the tools use:

```bash
copera call say "<text>" [--reason TEXT] [--wait 100]   # ring, speak, print the answer
copera call wait [--wait 100]                           # keep listening
copera call end ["<goodbye>"]
copera call replies [--wait 0]                          # answers you gave later
copera call status
copera call hook --format claude|codex|gemini           # the stop hook
copera notify "<text>"                                  # a message, no ring
```

stdout carries only your words. The exit code says how it went:

| Code | Meaning |
|---|---|
| `0` | You answered, or the call ended. |
| `10` | Not reached: `no_answer`, `declined`, `quiet_hours`, `busy` or `disabled`. The message waits for you. |
| `11` | You hung up. |
| `12` | You picked up and said nothing. |
| `13` | No answer to this message yet: it still rings, or you are thinking. The tool runs `copera call wait`. |

Calls need a personal token with the Notifications permission. They only ever
ring the owner of that token. It comes from your home folder or
`COPERA_CLI_AUTH_TOKEN`: the call commands ignore the `.copera.toml` of a
project, because tools run them without asking you. To switch them off, open AI Settings, Voice in
Copera and turn off "Outside tools (Copera CLI)".

### Agents

Use a personal token with **Manage agents** on your own computer. Prefer an
expiring token in a separate profile. Never keep it on a computer where agents
work. Run `copera agents whoami` to check access. An agent can be an install ID
or an unambiguous name. A user can be an ID or email address.

```bash
copera agents list --search Ana
copera agents create --name "Ana" --bot visor:mint --budget 10%
copera agents export ana -o ./playbooks/sales-assistant

# Edit the folder, preview the changes, then confirm access.
copera agents apply -f ./playbooks/sales-assistant --dry-run
copera agents apply -f ./playbooks/sales-assistant --yes

# For an instructions-only edit, use the version you read.
copera agents instructions get ana -o instructions.md
copera agents instructions set ana -f instructions.md --expected-version 7
```

| Task | Commands under `copera agents` |
|---|---|
| Manage an agent | `whoami`, `list`, `get`, `create`, `update`, `pause`, `resume`, `delete` |
| Edit what it knows | `instructions`, `brain`, `skills`, `memory`, `traits`, `knowledge` |
| Set work preferences | `model`, `speed`, `budget`, `hours`, `routines` |
| Manage access | `members`, `access`, `channel-access`, `computers`, `apps` |

To start from scratch, create a folder containing `agent.json` with at least
the following fields. The budget is a share of weekly workspace AI usage.

```json
{
  "schemaVersion": 1,
  "name": "Ana",
  "bot": {"family": "visor", "color": "mint"},
  "settings": {"budget": {"weekly": "10%", "onLimit": "pause"}},
  "secretsNeeded": ["CRM API key"]
}
```

Add `instructions.md`, `skills/*.md`, `memory/*.md`, `knowledge/facts.md`,
`knowledge/texts/*.md` and `routines/*.json` as needed. Skills use front matter
with `name`, `when` and optional `key`, followed by numbered steps and optional
`## Notes`. Memories use `title` and optional `key` above the body. The filename
without its extension supplies a missing key. Give each fact a `##` heading
and put its `key` and `pinned: true` between `---` lines below the heading.
Each routine file contains a routine creation request.

`agents knowledge add` defaults to `--audience team`. Use `--audience customers`
for customer-facing knowledge. In `agent.json`, `knowledge.audience` applies to
facts, texts and links and defaults to `team`. Export writes it for `customers`.
To override the folder default, set `audience` to `team` or `customers` on a link
in `agent.json` or in the front matter of a fact or text file.

An unlinked folder creates an agent unless you specify `--agent <name-or-id>`.
The CLI saves the workspace, install ID and file digests in `.copera/agent.json`.
Apply adds members and computers only after confirmation. Review the reach
preview before using `--yes`. Use `--prune` to remove absent keyed skills,
memories and knowledge. On conflict, review the named file and rerun apply.

Export needs an empty directory unless you pass `--force`. Export and apply
request full knowledge text with `include=text`. `agents knowledge list` omits it.
Export includes person-written skills and memories by default. Add `--include-learned` for
readable learned items. Members use email addresses. Linked sources stay
references. Secrets, app sign-ins, history, computer state and the owner stay
out of the folder. Seal secrets and connect apps in Copera.

### Boards and Tables

```bash
copera boards list
copera boards list --query "roadmap"
copera boards get <board-id>
copera boards create --name "Q3 Roadmap"
copera boards create --name "CRM" \
  --column '{"label":"Contact","type":"CONTACT"}' \
  --column '{"label":"Follow up","type":"DATE","format":"DATE_ISO"}'
copera boards update <board-id> --name "Q4 Roadmap"
copera boards delete <board-id> --force
copera boards access --board <board-id>
copera boards participants add --board <board-id> --participant <user-id> --role <role-id>
copera boards participants set-role <participant-id> --board <board-id> --role <role-id>
copera boards participants remove <participant-id> --board <board-id>

copera tables list --board <board-id>
copera tables list --board <board-id> --query "tasks"
copera tables get <table-id> --board <board-id>          # STATUS columns show a workflow summary
copera tables get <table-id> --board <board-id> --json   # full column config, including workflow
copera tables export <table-id> --board <board-id> --view <view-id> --format CSV -o out.csv
copera tables create --board <board-id> --name "Tasks"
copera tables update <table-id> --board <board-id> --name "Backlog"
copera tables delete <table-id> --board <board-id> --force
copera tables columns add --board <board-id> --table <table-id> --label "Status" --type STATUS --option "Open" --option "Done"
copera tables columns update <column-id> --board <board-id> --table <table-id> --label "State"
```

`copera bases` is an alias for `copera boards`. Run `copera <command> --help`
for the exact flags each write command accepts.

### Rows

```bash
copera rows list --board <board-id> --table <table-id>
copera rows list --board <board-id> --table <table-id> --query "oauth"
copera rows list --board <board-id> --table <table-id> --offset 0 --limit 100
copera rows list --board <board-id> --table <table-id> --include description,richText,comments --comments-limit 20 --json
copera rows query --data @query.json
copera rows aggregate <board-id> <table-id> --data @aggregation.json
copera rows bulk <board-id> <table-id> --data @operations.json
copera rows views <board-id> <table-id>
copera rows view <board-id> <table-id> <view-id>          # one view with its type-specific config
copera rows get <row-id> --board <board-id> --table <table-id>
copera rows get --row 42 --board <board-id> --table <table-id>   # look up by visible Row#
copera rows create --board <board-id> --table <table-id> --data '{"columns":[{"columnId":"<column-id>","value":"Hello"}]}'
copera rows update <row-id> --board <board-id> --table <table-id> --data '{"columns":[{"columnId":"<column-id>","value":"Updated"}]}'
copera rows delete <row-id> --board <board-id> --table <table-id> --force

# Fixed legacy row description, shown by rows get as "Description (legacy)"
copera rows description <row-id> --board <board-id> --table <table-id>

# RICH TEXT / DESCRIPTION table column cells (modern long-text columns)
copera rows column-content <row-id> --board <board-id> --table <table-id> --column <column-id>
copera rows update-column-content <row-id> --board <board-id> --table <table-id> --column <column-id> --content "# Notes"

copera rows comment <row-id> --board <board-id> --table <table-id> --content "Looks good"
copera rows comment <row-id> --board <board-id> --table <table-id> --content "Ready for review" --mention <user-id>
copera rows activities <row-id> --board <board-id> --table <table-id> --json
copera rows comments <row-id> --board <board-id> --table <table-id>

# Manage attachments on FILE columns, and download from comments
copera rows attachments download <row-id> --board <board-id> --table <table-id> --column <column-id> --file <file-id> -o ./contract.pdf
copera rows attachments upload <row-id> ./contract.pdf --board <board-id> --table <table-id> --column <column-id>
copera rows attachments delete <row-id> --board <board-id> --table <table-id> --column <column-id> --file <file-id> --force
copera rows comments attachments download <row-id> --board <board-id> --table <table-id> --comment <comment-id> --file <file-id> -o ./contract.pdf

# Authenticate a row using identifier and password columns
copera rows authenticate --board <board-id> --table <table-id> \
  --identifier-column <column-id> --identifier-value "user@example.com" \
  --password-column <column-id> --password-value "secret"
```

`rows list --include` fetches any comma-separated subset of `description`,
`richText`, and `comments` in the row list instead of separate requests.
`--comments-limit` accepts 1–100 comments per row (server default: 20).
With `--include`, JSON output uses the `{rows, total, offset, limit, hasMore}`
envelope. The CLI fetches all matching rows in pages of up to 100, starting
at `--offset` if given; specify `--limit` (1–100) to fetch only one page.
Table output adds a count of returned comments when `comments` is included.
The API limits these included row requests to 20 per minute.

You can also pipe JSON or text into commands that accept stdin:

```bash
echo '{"columns":[{"columnId":"<column-id>","value":"Hello"}]}' | copera rows create --board <board-id> --table <table-id>
echo "Looks good" | copera rows comment <row-id> --board <board-id> --table <table-id>
echo "# Notes" | copera rows update-column-content <row-id> --board <board-id> --table <table-id> --column <column-id>
```

Rows have two separate long-text surfaces:

- Fixed legacy row description: use `rows description` to read it. Updating it is no longer supported by the CLI.
- RICH TEXT / DESCRIPTION table column cells: tables can have multiple DESCRIPTION columns, so use `rows column-content --column <column-id>` and `rows update-column-content --column <column-id>`.

For a table column named `Description`, run
`copera tables get <table-id> --board <board-id> --json` to find the column ID,
then use `rows update-column-content --column <column-id>`.

A STATUS column may have a `workflow` (see `tables get --json`). When a
`rows update` asks for a status move the workflow does not allow, the
structured error's `details` carry `statusColumnId`, `fromStatusId`,
`toStatusId` and `allowedTransitions`; a transition with empty required fields
returns the `missingColumnIds` to fill in.

### Docs

Docs commands require a Personal Access Token.

```bash
copera docs tree
copera docs tree --parent <doc-id>
copera docs search "keyword"
copera docs get <doc-id>
copera docs content <doc-id>
copera docs create --title "New Doc" --content "Initial content"
copera docs update <doc-id> --content "Replacement content"
copera docs update <doc-id> --operation append --content "More content"
copera docs metadata <doc-id> --title "New title"
copera docs delete <doc-id> --force
copera docs generate --data @document.json
copera docs access <doc-id>
copera docs participants add --doc <doc-id> --participant <user-or-team-id> --role editor
copera docs participants set-role <participant-id> --doc <doc-id> --role commenter
copera docs participants remove <participant-id> --doc <doc-id> --force
copera docs general-access <doc-id> --access workspace --role viewer
copera docs publish <doc-id> --include-sub-pages --yes
copera docs publish-updates <doc-id> --include-sub-pages
copera docs unpublish <doc-id> --force
```

Docs sharing changes apply to sub-pages. Publishing a tree requires
`--include-sub-pages`; deletion is a restorable soft delete available to the owner,
a workspace admin or a doc admin. Generation accepts `parentId` and `disk: "workspace"`
in its JSON body with `saveToDrive: true`.

### Drive

Drive commands require a Personal Access Token with drive access.

```bash
copera drive tree
copera drive tree --parent <folder-id>
copera drive search "quarterly report"
copera drive get <file-id>
copera drive download <file-id> -o report.pdf
copera drive upload ./report.pdf --parent <folder-id>
copera drive upload ./project/ --parent <folder-id>
copera drive mkdir "New Folder"
copera drive tree --disk workspace
copera drive upload ./report.pdf --disk workspace
copera drive mkdir "Team Folder" --disk workspace
copera drive new "Plan" --type word --parent <folder-id>
copera drive new "Budget" --type excel --disk workspace
copera drive access <file-id>
copera drive participants add <file-id> --participant <user-or-team-id> --role editor
copera drive participants set-role <file-id> <participant-id> --role viewer
copera drive participants remove <file-id> <participant-id> --force
copera drive general-access <file-id> --access workspace --role viewer
copera drive public-link enable <file-id> --yes
copera drive public-link revoke <file-id> --force
copera drive public-link revoke <folder-id> --include-descendants --force
```

Uploads support multipart transfer, configurable chunk size, concurrent part
uploads, progress output in interactive terminals, and recursive directory
upload. Failed multipart uploads are aborted. `drive new --type` accepts `word`,
`excel`, `powerpoint`, `markdown`, and `pdf`. A parent folder determines placement
when both `--parent` and `--disk workspace` are given. Files created in a shared
folder inherit sharing. Drive participant removal uses a separate
`--remove-with-foreign-content` to consent to removing access to content owned by
the participant; `--force` only skips the prompt.

### Designs

```bash
copera designs access <id|url>
copera designs participants add <id|url> --participant <user-or-team-id> --role viewer
copera designs participants set-role <id|url> <participant-id> --role editor
copera designs participants remove <id|url> <participant-id> --force
copera designs general-access <id|url> --access workspace --role editor
copera designs publication <id|url>
copera designs publish <id|url> --yes
copera designs unpublish <id|url> --force
copera designs pages list [id|url]
copera designs pages rename [id|url] --page '<page-id>=New title' --page '<other-page-id>=Other title'
```

With `--access workspace`, `--role editor` lets every internal workspace member
edit the Design and ask AI to change it. Use `--role viewer` for view-only access.
Omitting `--role` keeps the current workspace role or defaults to `viewer`.
Named participants keep their own roles unless you pass `--remove-participants`.

Public publishing and links require a human token with `access_public_sharing`
in addition to the resource permission. `publish` and `public-link enable` prompt in a terminal;
`--yes` explicitly confirms non-interactive publishing. Design publishing shows
its preview, asks for authority and privacy affirmations, and can resume an
existing publication request. It prints the public URL. Unpublishing and revoking
links invalidate the old URL; new removals, unpublish commands and link revocation
require `--force` when prompts are disabled. All commands support `--json`.

Design page names come from the stored page manifest; pushing keeps those names.
Use `pages list` to find the page IDs, then `pages rename` to rename one or several
pages in one version. In a linked folder the Design ID can be omitted. A rename
advances the folder's base when it matched the head, and `push --force` keeps the
head's page names and default page.

#### What's new in 0.18.0

- Build Designs in a local folder, preview changes, and save new versions. Pin web libraries and fonts, reuse a recent check when nothing changed, and wait for a preview with `designs push --wait-for-preview`.
- Export and import Design systems, choose a default, and apply a saved revision to an existing Design.
- Start a signed-in review page with `designs init <dir> --template review`. Read, edit, and watch Design records with `designs data`. Use the revision returned by the API when updating a record, including public submissions.
- Generate images and narration, transcribe audio, and link selected board rows, meeting notes, chats, docs, or Drive files to a Design.
- Read, reply to, resolve, and watch for Design comments. Use `designs ask` to request a change from Copera AI. Project capability settings travel with Designs when you pull, check, or push them.

`artifacts` is an alias for `designs`. The original read commands require a
Personal Access Token with Drive access. The authoring commands require a
token with Designs permission.

```bash
copera designs list --scope shared --search "launch"
copera designs get <id>
copera designs open <id|url>
copera designs versions <id>
copera designs log <id|url> [--json]
copera designs guide [--kind K] [--runtime static|react]
copera designs guide --topic TOPIC
copera designs init <dir> --kind K [--title T] [--runtime static|react] [--system NAME_OR_ID | --no-system] [--kit none|shadcn]
copera designs init <dir> --adopt --kind K [--title T] [--entry FILE]
copera designs vendor <url> [--dir DIR] [--path P]
copera designs vendor --all [dir]
copera designs pull <id|url> [dir] [--version N]
copera designs status [dir]
copera designs diff [dir]
copera designs check [dir]
copera designs push [dir] -m SUMMARY [--title T] [--wait] [--no-check] [--force]
copera designs screenshot [dir|id] [--page P] [--viewport W] -o FILE
copera designs assets add <file> [--path P]
copera designs export <id> -o FILE.zip
copera designs import FILE.zip [--workspace W]
copera designs rename <id> <title>
copera designs trash <id>
copera designs restore <id> --version N
copera designs fork <id> [--plain] [--version VERSION_ID] [--title TITLE] [--out DIR]
copera designs shadcn setup <id> --setup TEXT
copera designs shadcn setup <id> --setup-file FILE
copera designs source <id> --path src/App.tsx --output plain > App.tsx
copera designs design <id> --version <version-id> --json
copera designs starters
copera designs handoff <id> --out ./my-app
```

With `import --workspace`, the CLI verifies that the active token belongs to
the named workspace. Select a workspace's token with `--profile`.
`screenshot --viewport` selects a width already rendered by the build.

`init --help` lists the kinds `website`, `web_app`, `report`, `dashboard`,
`tool`, `visualization`, `document`, `presentation`, and the aliases
`landing_page` and `deck`.
When the guide offers a template for the selected kind and runtime, `init`
writes the template files and uses its project settings.

`guide --topic` asks the server for a standalone guide. Known topics are
`existing-app`, `narration`, `live-runtime`, and `design-system-from-codebase`.

A new Design uses your personal Design system default, then the workspace
default. Use `--system` to select a system by ID or name, or `--no-system` to
start without a saved system. A workspace lock requires the workspace default.
New installs are brand-only unless you select `--kit shadcn` for a React
Design with an available kit. To change a pinned brand, edit its system folder
and push a new revision. Existing Designs can apply it with explicit refresh.

```bash
copera designs systems list
copera designs systems get <id>
copera designs systems pull <id> <dir> [--expected-revision N]
copera designs systems push <dir> --name NAME
copera designs systems push <dir>
copera designs systems push <dir> --system ID --expected-revision N [--name NAME]
copera designs systems save-from <design> --name NAME [--version VERSION_ID]
copera designs systems save-from <design> --name NAME --version VERSION_ID --system ID --expected-revision N
copera designs systems fork <system> --registry PATH [--title TITLE] [--expected-revision N]
copera designs systems rollout <system> --registry PATH [--design ID ... | --all] [--apply --expected-revision N]
copera designs systems defaults
copera designs systems set-default <id-or-none> [--scope personal|workspace] [--lock | --unlock]
copera designs systems export <id> -o FILE [--format package|shadcn|tokens|guidance] [--expected-revision N]
copera designs systems import FILE --name NAME [--format package|shadcn|tokens|guidance]
copera designs systems refresh <design> --expected-system-revision N
```

A folder starts with `DESIGN.md`, `tokens.json` and `tokens.css`. A pull adds a
file manifest with content digests and tracks the remote revision separately
in `.copera/design-system.json`. Push uses the tracked revision and leaves the
folder intact on a conflict. Exported packages are ZIP files with the complete
brand and optional kit. You can import one using another account's profile.
Use `systems refresh` from a Design's local folder to merge an updated install
with its local edits. `fork --plain` creates an editable private React copy
without managed shadcn ownership.

`vendor` saves exact-version cdnjs or jsDelivr npm JavaScript, CSS and JSON,
or a Google Fonts stylesheet and its WOFF2 files, in an initialized Design.
Quote a Google Fonts stylesheet URL as copied, including axis values such as
`Inter:wght@400;600`, repeated `family` parameters, and `display=swap`.
Use the printed local paths in your HTML or CSS. The command prints each path
and its SHA-256, and refuses to overwrite a file with different bytes.
`vendor --all` downloads each supported URL once, rewrites HTML stylesheet
and script references and CSS imports, including inline styles, to relative
paths, and updates matching preloads. It removes connection hints for those
hosts. Each run handles up to 32 distinct URLs and 20 MiB of downloads.
If either limit stops a run, the next command it prints is `vendor --all`.
It lists failed downloads, imports in downloaded CSS, and references in
files managed by a Design system as skipped. When at least one URL succeeds,
it saves and rewrites the successful downloads.

`check` uses multipart for local binaries that still need uploading and
JSON otherwise. It saves returned screenshots under `.copera/shots/` as
`<page>-<width>-<scheme>.webp`, using `light` when the server omits the scheme.
It lists them by page, with the route when available. The first `push` creates
the Design and saves text and binaries together in version 1. The title
comes from `push --title`, then `init --title`, then a leading or trailing part
of the entry page's title. The part must occur on the same side of another
distinct page title whose opposite part differs. More matches win, with ties
favoring the leading part. Fallbacks are the full entry title and a humanized
folder name.
The CLI collapses whitespace in explicit titles and applies the API's
240-character title limit.
Use `designs rename` to change a saved Design's title.

Every push mode prints the Design's app URL, returned as `appUrl` in JSON.
With `--wait-for-preview`, JSON also returns the preview link as `url`.
With `--wait`, push also reports the build and the paths to its screenshots
under `.copera/shots/`, using the same filenames as `check`.
If Copera rejects the create, the CLI reports that no Design was created.
On later pushes, editing an image in place uploads the new bytes at the same
project-relative path. Earlier versions keep the previous image. Separate
asset uploads honor `Retry-After` on HTTP 503, with up to five attempts.
Use `assets add --path` to choose the asset's path explicitly.

`log` shows the version number, date, origin, author kind, tool, and change
summary in the table and in JSON.

For `designs data`, pass the revision as read to `--if-revision`. Public submissions use a 22-character token.

`copera designs handoff` pulls everything a coding agent (or you) needs to
build the artifact as a real app into one folder:

```
my-app/
├── HANDOFF.md            next steps, the artifact URL, how to build
├── SPEC.md               the Spec, at its own path (the source of truth)
├── NOTES.md              notes grouped by page, Spec notes first
├── pages.json            pages and the navigation links between them
├── design/
│   ├── design.json       shared design digest, paths and asset metadata
│   └── assets/           logos, fonts and images
└── src/...               every source file at its own path
```

Files too large to inline are fetched page by page until the end and checked
against their digest. Files that look like they hold a key or password are
never fetched and are reported as skipped. Every path is validated before
anything is written, so a pack can never write outside the folder. `--out`
defaults to `./<slug-of-title>`; a non-empty folder is refused (exit code 5)
unless `--force`. `--version` pins a version; `--max-inline-bytes` (default and
maximum 1048576) sets how much source the server inlines. With `--json` the
command prints a summary: `dir`, `filesWritten`, `fetched`, `skipped`
(`{path, reason}`), `truncated` and `warnings`.

#### Linked Design projects

Use a workspace personal access token with Designs permission (`access_designs`).
Drive-only access cannot save systems or make linked forks.

Use a source-backed system when the starting point includes screens, fixtures,
interactions and shared components. Save a checked draft once. Keep the returned
system ID and the absolute path of one **trusted local registry per system**
outside the Design folder and temporary worktrees. Store it where subsequent
sessions using this workspace can read it. It holds IDs, source revisions and an
in-flight fork request, never source code or a token. Only linked forks recorded
in that file are eligible for rollout. The server still checks access.

```bash
copera designs systems save-from "$BASE" --name "$NAME" --version "$VERSION_ID" --json
copera designs systems get "$SYSTEM" --json
copera designs systems fork "$SYSTEM" --registry "$REGISTRY" --expected-revision "$REV" --title "Feature exploration" --json
copera designs pull "$FORK_ID" ./exploration --json
```

Fork creates a new private Design at the saved source version even when the base
has a newer draft. A completed fork command always creates a new Design on the
next invocation. If interrupted, inspect the registry. Repeat the same request
for an unfinished fork to reuse its idempotency key. If the system moved, first
reconcile the recorded request. Remove a leftover `.lock` only after confirming
there is no active writer. Keep a backup of the registry and remove a consumer
entry to opt it out when no command is running.

After a product PR merges, skip the update if no user-visible change shipped.
Read the current system and pull its source into a clean folder. Verify the source
head and account for any other draft edits. Reproduce the merged behavior, check
the affected screens and review the diff. Use the exact verified version ID and
the previously read revision for promotion. On conflict, inspect the new head
or system revision before retrying.

```bash
copera designs systems get "$SYSTEM" --json
copera designs pull "$BASE" ./baseline --json
# Update the screens and interactions in ./baseline
copera designs diff ./baseline --json
copera designs check ./baseline --json
copera designs push ./baseline -m "Match merged PR $PR" --wait --json
copera designs systems save-from "$BASE" --name "$NAME" --version "$VERIFIED_VERSION" --system "$SYSTEM" --expected-revision "$REV" --json
copera designs systems rollout "$SYSTEM" --registry "$REGISTRY" --json
# Only after reviewing the preview and approving this revision and selection
copera designs systems rollout "$SYSTEM" --registry "$REGISTRY" --apply --expected-revision "$APPROVED_REV" --design "$FORK_ID" --json
```

Preview makes no writes. It lists installed revisions, observed draft IDs, local
edits and paths grouped by brand, component or screen. Repeat `--design` or
replace it with `--all`. Apply recomputes the preview, checks the pinned system
and sends only changed text files with the observed draft ID and head revision.
Disjoint line edits merge. A conflicting file skips the whole consumer.
Structural changes to the manifest, assets, runtime or capabilities, deleted
source files, package-only revisions and unsupported inventories need manual
review. Limits are 256 files, 1 MiB per file, 5 MiB total text, and 4,096
newlines per file for a three-way merge.

Each successful draft is recorded separately. Review `consumers[]` even on
exit 5. Fix conflicts, preview and retry. Already merged changes are recognized
without another push. Verify the resulting build separately. No public link,
publication or workspace default changes. For rollback, map the reported
pre-update `draftVersionId` to a version number with `designs versions`, then
use `designs restore <id> --version N` to create a new head. Reconcile the local
registry before further rollout after a manual rollback.

#### Publish a folder you already have

```bash
copera designs init ./app --adopt --kind web_app
# Run this step when adoption reports vendorable outside links.
copera designs vendor --all ./app
copera designs push --wait -m "Publish existing app" ./app
```

Adoption uses an existing static project without changing any existing files.
It writes its state and guide under `.copera/` and declines the workspace's
default Design system. It requires `.copera/`
to be absent or empty. Adoption and subsequent status, diff, check, and push
skip hidden project files and directories at every depth. Adoption reports up
to 20 hidden paths and the count of any others, excluding top-level metadata
directories. It refuses reserved build configuration, `node_modules`,
credential-shaped names, and paths with unsupported characters, showing up to
40 refusals and the count of any others. Later scans refuse new files with
credential-shaped names.
It uses `index.html` or the only top-level HTML page. Set `--entry` to choose a
different page. It groups publishable paths by file type and outside links by
URL. Plain output shows up to 40 publishable paths, and JSON lists them all.
Adoption reports the declared Copera SDK storage scopes, namespace, and files
where it found a storage reference under `storage` in JSON. It also reports
when it defaults to `local`.
The plain `Next:` list and JSON `nextSteps` show the commands in order. JSON
also returns the first command as `nextCommand`. A separate `check` is optional
because `push` runs it.

### Channels

```bash
copera channels list
copera channels list --query "deploy"
copera channels list --kind dm --participant <user-id>
copera channels create "deploys" --description "Deploy notifications" --participant <user-id>
copera channels archive <channel-id> --force
copera channels unarchive <channel-id>

copera channels message send "Hello" --channel <channel-id>
copera channels message send "Hello" --user <user-id>
echo "Deploy done" | copera channels message send --channel <channel-id>
copera channels message send "Please review" --channel <channel-id> --mention <user-id>

copera channels access --channel <channel-id>
copera channels participants add --channel <channel-id> --participant <user-id> --role viewer
copera channels participants set-role <participant-user-id> --channel <channel-id> --role member
copera channels participants remove <participant-user-id> --channel <channel-id> --force

copera channels dm send "Hi there" --user <user-id>
copera channels dm send "Looping in Ana" --user <user-id> --mention <other-user-id>
```

`--mention <user-id>` is repeatable (up to 20) on `rows comment`,
`channels message send` and `channels dm send`. Each id becomes a real mention
and notifies that member; take ids from `copera workspace members`. Every id
must be an active workspace member, or the request fails with 400. Writing
`[@Name](copera://mentionUser/<user-id>)` in the text also works.

Board `--role` on add can change existing participants' roles. Channel add keeps
existing roles; use `set-role` to change them (`member` or `viewer`). Everyone in
the workspace is the main team returned by `workspace teams` with `main: true`.

### Workspace

```bash
copera workspace info
copera workspace me                       # the authenticated user's identity
copera workspace members
copera workspace members --query "jane"
copera workspace teams
copera workspace team create --name "Design" --participant <user-id>
```

### Tempo, Agenda, Inbox, Automations, and Bookings

```bash
copera tempo calendars list                 # `time` is an alias
copera tempo calendars create --field name="Focus"
copera tempo shelf create --data '{"title":"Prepare review"}'
copera tempo shelf schedule <item-id> --data @schedule.json

copera agenda events list --query-param from=2026-09-01T00:00:00Z
copera agenda events create --data @event.json
copera agenda events respond <event-id> --field status=ACCEPTED

copera inbox list
copera inbox threads list <inbox-id> --query-param page=1
copera inbox send --data @message.json
copera inbox attachments upload <inbox-id> --file ./contract.pdf
copera inbox delete <inbox-id> --data @email-ids.json --force

copera omni channels list
copera omni conversations list <channel-id> --query-param filter=MINE
copera omni conversations get <conversation-id>
copera omni messages list <conversation-id>
copera omni reply <conversation-id> --field text="On it!"
copera omni whatsapp send <channel-id> --field phoneNumber=+5511999990000 --field text="Hello"
copera omni whatsapp start <channel-id> --field phoneNumber=+5511999990000

copera automations list
copera automations get <automation-id> --query-param includeGraph=true
copera automations run <automation-id> --data @trigger.json
copera automations retry <run-id>

# Author an automation (token scope: manage_automations)
copera automations blocks --surface board            # board, workforce or contact
copera automations create --data @automation.json    # {name, description?, surface, surfaceRef, graph:{nodes,edges}}
copera automations validate <automation-id>
copera automations update-draft <automation-id> --data @fix.json   # include draftRevision; send the whole graph
copera automations publish <automation-id> --draft-revision 3      # turns it on
copera automations archive <automation-id> --force                 # permanent

copera bookings list
copera bookings list --status CONFIRMED --from 2026-01-01T00:00:00Z
copera bookings get <booking-id>
copera bookings cancel <booking-id> --field reason="Customer request" --force
copera booking-types list
copera booking-types create --data @booking-type.json
copera booking-host profile get
copera booking-host schedules create --data @schedule.json
copera booking-host links create <booking-type-id> --field maxUses=1

copera meeting-notes list
copera meeting-notes list --query "standup"
copera meeting-notes get <note-id>
copera meeting-notes get <note-id> --transcript
```

Newer structured commands accept `--data '{...}'`, `--data @file.json`, or
`--data -` for stdin. Repeatable `--field key=value` flags override top-level
JSON fields, and `--query-param key=value` adds URL query parameters. Destructive
commands require interactive confirmation or `--force`.

Automation drafts do nothing until `publish`, which turns the automation on
with no approval step: it then runs by itself as the token user. Validate
first. A stale `draftRevision` is refused with a conflict whose `details`
name the `currentRevision`; a draft with blocking issues is refused with 422
and its `validationIssues`. `archive` stops the automation for good; use
`disable` to pause it instead.

Inbox requires a Personal Access Token with `access_inbox`, and Omni requires
`access_omni`; both are deliberately available through REST and the CLI, not
through hosted MCP. `copera omni whatsapp send` finds the open conversation for
the number (reopening a closed one, or starting a new outbound thread) before
delivering the text.

### Exports

```bash
copera exports job <job-id>
copera exports result-set --data '{"resultSetId":"<id>","format":"CSV"}'
```

### Search and Notifications

```bash
copera search "contract"
copera search "contract" --type document --type driveContent

copera notifications list
copera notifications read <notification-id>
copera notifications unread <notification-id>
copera notifications delete <notification-id> --force
```

### Cache and Utilities

```bash
copera cache status
copera cache clean

copera version
copera version --json
copera completion bash
copera completion zsh
copera completion fish
```

## Configuration

Profiles group a token and default resource IDs together. Create
`~/.copera.toml` when you want to avoid repeating flags such as `--board` and
`--table`.

```toml
default_profile = "work"

[profiles.default]
token = "cp_pat_abc123..."
board_id = "66abc123def456789012abcd"

[profiles.work]
token = "cp_key_xyz789..."
board_id = "66ghi789jkl012345678mnop"
table_id = "66pqr012stu345678901vwxy"

[output]
format = "auto" # auto | json | table | plain

[cache]
ttl = "1h"
```

Switch profiles with `--profile` or `COPERA_PROFILE`:

```bash
copera boards list --profile work
COPERA_PROFILE=work copera boards list
```

For shared project defaults, commit `.copera.toml` without tokens:

```toml
[profiles.default]
board_id = "66abc123def456789012abcd"
table_id = "66pqr012stu345678901vwxy"
```

For local secrets, use `.copera.local.toml` and keep it out of git:

```toml
[profiles.default]
token = "cp_pat_xxx"
```

## Machine-Readable Output

The CLI is designed to work well in scripts and agent workflows:

- When stdout is not a TTY, output defaults to JSON.
- `--json` forces JSON output.
- `--output` accepts `auto`, `json`, `table`, or `plain`.
- `--quiet` / `-q` suppresses informational messages.
- Errors are emitted on stderr as structured JSON.
- Exit codes are stable: `0=ok`, `1=error`, `2=usage`, `3=not found`,
  `4=auth`, `5=conflict`, `6=rate limited`. `copera call` adds
  [`10` to `13`](#calls-from-your-coding-tools).
- `--no-input` and `CI=true` disable interactive prompts.

Example structured error:

```json
{"error":"resource_not_found","message":"Board 'abc123' not found","suggestion":"Run 'copera boards list' to see accessible boards","transient":false}
```

## Environment Variables

| Variable | Description |
|---|---|
| `COPERA_CLI_AUTH_TOKEN` | API token; overrides config files. |
| `COPERA_PROFILE` | Active config profile name. |
| `COPERA_NO_UPDATE_CHECK` | Set to `1` to disable background version checks. |
| `COPERA_SANDBOX` | Set to `1` to use the dev API. |
| `COPERA_CALLER_NAME`, `COPERA_CALLER_ABOUT`, `COPERA_CALLER_SESSION` | Who `copera call` says is calling, about what, and the ID that groups the commands of one session. |
| `CI` | Set to `true` to disable prompts and update checks. |
| `NO_COLOR` | Disable ANSI color output. |

## Related

- [Copera Developer Docs](https://developers.copera.ai/)
- [AGENTS.md](./AGENTS.md) for LLM agents using this CLI
