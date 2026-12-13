package commands

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/copera/copera-cli/internal/api"
	"github.com/copera/copera-cli/internal/exitcodes"
	"github.com/spf13/cobra"
)

func newAgentMembersCmd(cli *CLI) *cobra.Command {
	group := &cobra.Command{Use: "members", Short: "Manage agent members"}
	group.AddCommand(agentCommand(cli, "list <agent>", "List members and roles", 1, func(cmd *cobra.Command, c *api.Client, args []string) error {
		result, err := c.AgentMembers(cmd.Context(), args[0])
		return agentResult(cli, result, err)
	}))
	for _, action := range []string{"add", "remove"} {
		var users, teams []string
		var role string
		var yes bool
		edit := agentCommand(cli, action+" <agent>", "Change agent membership", 1, func(cmd *cobra.Command, c *api.Client, args []string) error {
			if len(users)+len(teams) == 0 {
				return agentUsage(cli, fmt.Errorf("specify a member with --user"))
			}
			if cmd.Flags().Changed("role") && role != "admin" && role != "member" {
				return agentUsage(cli, fmt.Errorf("--role must be admin or member"))
			}
			var people []api.AgentParticipant
			for _, user := range users {
				id, err := resolveAgentUser(cmd.Context(), cli, c, user)
				if err != nil {
					return err
				}
				people = append(people, api.AgentParticipant{UserID: id})
			}
			for _, team := range teams {
				id, err := parsePublicObjectID(team, "team")
				if err != nil {
					return agentUsage(cli, err)
				}
				people = append(people, api.AgentParticipant{TeamID: id})
			}
			if action == "remove" {
				result, err := c.SetAgentMembers(cmd.Context(), args[0], api.AgentMembersInput{Remove: people})
				return agentResult(cli, result, err)
			}
			preview, err := c.PreviewAgentMembers(cmd.Context(), args[0], api.AgentMembersPreviewInput{Add: people})
			if err != nil {
				return agentError(cli, err)
			}
			ok, err := confirmAgentReach(cli, preview, yes)
			if err != nil || !ok {
				return err
			}
			input := api.AgentMembersInput{Add: people, AcknowledgedDiffHash: preview.DiffHash}
			if role != "" {
				for _, person := range people {
					input.Roles = append(input.Roles, api.AgentAssignment{AgentParticipant: person, Role: strings.ToUpper(role)})
				}
			}
			result, err := c.SetAgentMembers(cmd.Context(), args[0], input)
			var e *api.APIError
			if errors.As(err, &e) && e.StatusCode == http.StatusConflict {
				e.Message = "Access changed since the preview. Run agents members add again to review the change."
			}
			return agentResult(cli, result, err)
		})
		edit.Flags().StringArrayVar(&users, "user", nil, "User ID or email (repeatable)")
		if action == "add" {
			edit.Flags().StringArrayVar(&teams, "team", nil, "Team ID (repeatable)")
			edit.Flags().StringVar(&role, "role", "", "Assign admin or member to each addition")
			edit.Flags().BoolVar(&yes, "yes", false, "Confirm the access shown by the preview")
		}
		group.AddCommand(edit)
	}
	return group
}

func confirmAgentReach(cli *CLI, preview *api.AgentMembersPreview, yes bool) (bool, error) {
	if preview.DiffHash == "" {
		return false, agentError(cli, fmt.Errorf("membership preview did not return a confirmation hash"))
	}
	if !yes && !agentInteractive(cli) {
		diff, err := json.Marshal(preview.Diff)
		if err != nil {
			return false, agentError(cli, err)
		}
		msg := "Review the new access and pass --yes to confirm."
		cli.Printer.PrintErrorWithDetails("confirmation_required", msg, "", false, "", map[string]json.RawMessage{"diff": diff})
		return false, exitcodes.New(exitcodes.Usage, errors.New(msg))
	}
	if cli.Printer.IsJSON() {
		if err := json.NewEncoder(cli.Printer.Err).Encode(preview.Diff); err != nil {
			return false, agentError(cli, err)
		}
	} else {
		printAgentReach(cli, preview)
	}
	return confirmAgentYes(cli, yes, "Add these members?")
}

func printAgentReach(cli *CLI, preview *api.AgentMembersPreview) {
	// Keep stdout available for the applied result and show access even with --quiet.
	fmt.Fprintf(cli.Printer.Err, "New access through the agent (%d items)\n", len(preview.Diff.Items))
	for _, item := range preview.Diff.Items {
		gated := ""
		if item.GatedByFloor {
			gated = " (subject to access restrictions)"
		}
		fmt.Fprintf(cli.Printer.Err, "  %s %q (%s) via %s%s\n", safeDesignCommentText(item.Kind), item.Name, safeDesignCommentText(item.ID), safeDesignCommentText(item.Via), gated)
	}
	if preview.Diff.Truncated {
		fmt.Fprintln(cli.Printer.Err, "Only part of the access list is shown.")
	}
}
