package commands

import (
	"fmt"
	"strings"

	"github.com/copera/copera-cli/internal/exitcodes"
	"github.com/spf13/cobra"
)

// maxMentionUserIDs mirrors the Public API limit on mentionUserIds.
const maxMentionUserIDs = 20

const mentionHelp = `Mentions:
  --mention <user-id> (repeatable, up to 20) turns each workspace member into a
  real mention and notifies them. Resolve ids with 'copera workspace members'
  first; never invent them. Every id must be an active workspace member or the
  request fails with 400. An inline [@Name](copera://mentionUser/<user-id>)
  link in the text also works and is not duplicated.`

func addMentionFlag(cmd *cobra.Command, target *[]string) {
	cmd.Flags().StringArrayVar(target, "mention", nil, "Workspace member user ID to mention and notify (repeatable, max 20)")
}

// mentionUserIDs trims, rejects empty or duplicate ids and enforces the API
// limit before any request is made.
func mentionUserIDs(cli *CLI, raw []string) ([]string, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	seen := make(map[string]struct{}, len(raw))
	ids := make([]string, 0, len(raw))
	for _, value := range raw {
		id := strings.TrimSpace(value)
		if id == "" {
			return nil, mentionInputError(cli, fmt.Errorf("--mention needs a user ID"))
		}
		if _, dup := seen[id]; dup {
			return nil, mentionInputError(cli, fmt.Errorf("--mention %s is repeated", id))
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	if len(ids) > maxMentionUserIDs {
		return nil, mentionInputError(cli, fmt.Errorf("at most %d --mention values are allowed", maxMentionUserIDs))
	}
	return ids, nil
}

func mentionInputError(cli *CLI, err error) error {
	cli.Printer.PrintError("input_error", err.Error(),
		"Pass each workspace member's user ID once with --mention <user-id> (up to 20)", false)
	return exitcodes.New(exitcodes.Usage, err)
}

func printMentioned(cli *CLI, ids []string) {
	if len(ids) > 0 {
		cli.Printer.Info("Mentioned: %s", strings.Join(ids, ", "))
	}
}
