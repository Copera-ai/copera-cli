---
name: copera-agents
description: Use copera agents to set up or update a native Copera agent, edit an agent.json folder, or export an existing agent.
---

# Copera agents

Never keep a Manage-agents token on a computer where agents work. Use an expiring personal token in a separate profile on the person's own computer. Ask the person to sign in there. Never request a token or put credentials in the folder.

## Folder

- `agent.json` holds `schemaVersion` 1, the name, bot family and color, profile, traits, settings, members, knowledge links, computers and `secretsNeeded` (names only).
- `instructions.md` holds the instructions.
- `skills/*.md` has front matter with `name`, `when` and `key`, numbered steps and optional `## Notes`.
- `memory/*.md` has front matter with `title` and `key`, followed by the memory.
- `knowledge/facts.md` uses one `##` heading per fact. Put longer texts in `knowledge/texts/*.md`.
- `knowledge.audience` in `agent.json` applies to facts, texts and links. It defaults to `team`, as does `agents knowledge add --audience`. Use `customers` for customer-facing knowledge. Export writes the setting only for `customers`.
- To override the default, set `audience` to `team` or `customers` on a `knowledge.links` entry or in the front matter of a fact or text file.
- `routines/*.json` holds one routine creation request per file.
- The CLI maintains the workspace, install ID and file digests in `.copera/agent.json`.

## Workflow

1. Run `copera agents whoami` to check access. For an existing agent, run `copera agents export <agent> -o <dir>` into an empty folder. Export and apply request full knowledge text with `include=text`. `agents knowledge list` omits it. By default, export limits skills and memories to those written by people.
2. Edit the folder. Keep item keys stable. Run `copera agents apply -f <dir> --dry-run`. An unlinked folder creates an agent unless you specify `--agent <agent>`.
3. Review the plan with the person. Run `copera agents apply -f <dir>` and confirm member and computer access only after reviewing the reach preview. Use `--yes` only with their approval. Use `--prune` only if they request deletion of absent keyed items.
4. If a conflict stops the command, review the named file and retry. Check the final to-do list with the person so they can seal secrets, connect apps and finish owner-only access changes in Copera.
