package commands

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"os"
	"slices"
	"strings"

	"github.com/copera/copera-cli/internal/api"
	"github.com/copera/copera-cli/internal/exitcodes"
	"github.com/copera/copera-cli/internal/output"
	"github.com/spf13/cobra"
)

func newAgentsCmd(cli *CLI) *cobra.Command {
	group := &cobra.Command{Use: "agents", Short: "Set up native agents with a personal token"}
	group.SetFlagErrorFunc(func(cmd *cobra.Command, err error) error {
		// Flag parsing precedes the root command's printer setup.
		cli.Printer = output.New(output.FormatJSON, cmd.OutOrStdout(), cmd.ErrOrStderr(), cli.flags.quiet)
		return agentUsage(cli, err)
	})
	addAgentProfileCommands(group, cli)
	addAgentSettingsCommands(group, cli)
	group.AddCommand(newAgentMembersCmd(cli))
	group.AddCommand(newAgentApplyCmd(cli), newAgentExportCmd(cli))
	addAgentBrainCommands(group, cli)
	addAgentOpsCommands(group, cli)
	return group
}

func agentCommand(cli *CLI, use, short string, argc int, run func(*cobra.Command, *api.Client, []string) error) *cobra.Command {
	cmd := &cobra.Command{Use: use, Short: short}
	var force bool
	destructive := cmd.Name() == "delete" || cmd.Name() == "remove" || cmd.Name() == "clear"
	if destructive {
		cmd.Flags().BoolVar(&force, "force", false, "Skip confirmation")
	}
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		if len(args) != argc {
			return agentUsage(cli, fmt.Errorf("usage: %s", cmd.UseLine()))
		}
		if destructive && !force && !agentInteractive(cli) {
			return agentUsage(cli, fmt.Errorf("confirmation required, pass --force to proceed non-interactively"))
		}
		c, _, err := requireAPIClient(cli)
		if err != nil {
			return err
		}
		if argc > 1 && cmd.Parent().Name() != "access" && cmd.Parent().Name() != "speed" {
			args[1], err = parsePublicObjectID(args[1], cmd.Parent().Name())
			if err != nil {
				return agentUsage(cli, err)
			}
		}
		if argc > 0 {
			args[0], err = resolveAgent(cmd.Context(), cli, c, args[0])
			if err != nil {
				return err
			}
		}
		if destructive && !force {
			// Keep the prompt off stdout when a person requests JSON.
			promptCLI := *cli
			promptCLI.Printer = output.New(output.FormatPlain, cli.Printer.Err, cli.Printer.Err, cli.flags.quiet)
			ok, err := confirmDestructive(&promptCLI, force, fmt.Sprintf("Proceed with %s %s? [y/N]: ", cmd.CommandPath(), strings.Join(args, " ")))
			if err != nil || !ok {
				return err
			}
		}
		return run(cmd, c, args)
	}
	return cmd
}

func agentInteractive(cli *CLI) bool {
	stdin, ok := cli.Stdin.(*os.File)
	return !cli.IsNonInteractive() && ok && stderrIsTTY(stdin) && stderrIsTTY(cli.Printer.Out)
}

func confirmAgentYes(cli *CLI, yes bool, prompt string) (bool, error) {
	if yes {
		return true, nil
	}
	if !agentInteractive(cli) {
		return false, agentUsage(cli, fmt.Errorf("review the change and pass --yes to confirm"))
	}
	fmt.Fprint(cli.Printer.Err, prompt+" [y/N]: ")
	var answer string
	fmt.Fscanln(cli.Stdin, &answer)
	return strings.EqualFold(answer, "y") || strings.EqualFold(answer, "yes"), nil
}

func readAgentFile(cli *CLI, filename string) ([]byte, error) {
	if filename != "" && filename != "-" {
		return os.ReadFile(filename)
	}
	if stdin, ok := cli.Stdin.(*os.File); filename == "" && ok && stderrIsTTY(stdin) {
		return nil, fmt.Errorf("supply a file or pipe content on stdin")
	}
	return io.ReadAll(cli.Stdin)
}

func resolveAgent(ctx context.Context, cli *CLI, c *api.Client, value string) (string, error) {
	if id, err := parsePublicObjectID(value, "agent"); err == nil {
		return id, nil
	}
	var matches []string
	var id, after string
	for {
		page, err := c.Agents(ctx, value, after)
		if err != nil {
			return "", agentError(cli, err)
		}
		for _, a := range page.Nodes {
			if strings.EqualFold(a.Name, value) {
				id = a.ID
				matches = append(matches, a.ID+" "+a.Name)
			}
		}
		if !page.HasNextPage || page.EndCursor == nil || *page.EndCursor == after {
			break
		}
		after = *page.EndCursor
	}
	switch len(matches) {
	case 0:
		return "", agentNotFound(cli, "agent", value)
	case 1:
		return id, nil
	default:
		return "", agentUsage(cli, fmt.Errorf("multiple agents match %q, use an ID: %s", value, strings.Join(matches, ", ")))
	}
}

func resolveAgentUser(ctx context.Context, cli *CLI, c *api.Client, value string) (string, error) {
	if id, err := parsePublicObjectID(value, "user"); err == nil {
		return id, nil
	}
	if !strings.Contains(value, "@") {
		return "", agentUsage(cli, fmt.Errorf("expected a user ID or email address"))
	}
	opts := api.MemberListOpts{Query: value}
	for {
		page, err := c.WorkspaceMembers(ctx, opts)
		if err != nil {
			return "", agentError(cli, err)
		}
		for _, member := range page.Members {
			if strings.EqualFold(member.Email, value) {
				return member.ID, nil
			}
		}
		opts.Offset += len(page.Members)
		if len(page.Members) == 0 || opts.Offset >= page.Total {
			return "", agentNotFound(cli, "user", value)
		}
	}
}

func agentNotFound(cli *CLI, kind, value string) error {
	err := fmt.Errorf("%s %q not found", kind, value)
	cli.Printer.PrintError("resource_not_found", err.Error(), "", false)
	return exitcodes.New(exitcodes.NotFound, err)
}

func agentUsage(cli *CLI, err error) error {
	cli.Printer.PrintError("invalid_input", err.Error(), "", false)
	return exitcodes.New(exitcodes.Usage, err)
}

func agentError(cli *CLI, err error) error {
	var e *api.APIError
	if !errors.As(err, &e) {
		return apiError(cli, err)
	}
	cause := e.Cause
	switch {
	case e.StatusCode == http.StatusForbidden && (cause == "agent_setup_credential_required" || e.Code == "agent_setup_credential_required" || e.Message == "Agent setup requires a personal token with manage_agents"):
		cli.Printer.PrintErrorWithDetails("agent_setup_credential_required", `The token needs the "Manage agents" permission (Settings → Personal tokens) and should not be kept on a computer where agents work.`, "", false, cause, e.Details)
		return exitcodes.New(exitcodes.AuthFailure, err)
	case e.StatusCode == http.StatusForbidden && (cause == "missing_access_docs" || cause == "missing_access_drive" || cause == "missing_access_boards"):
		e.Code = ""
		e.Message = "Add the " + strings.TrimPrefix(cause, "missing_") + " permission to your token."
	case e.StatusCode == http.StatusConflict && (e.Code == "agent_has_vault_secrets" || cause == "agent_has_vault_secrets"):
		e.Message = "Move the secrets in the app or pass --discard-secrets to delete them."
	case e.StatusCode == http.StatusConflict && e.Reason != "":
		e.Message += ": " + e.Reason
		var resumeAt string
		if json.Unmarshal(e.Details["resumeAt"], &resumeAt) == nil && resumeAt != "" {
			e.Message += ". May run again at " + resumeAt + "."
		}
	case e.StatusCode == http.StatusBadRequest && e.Code == "NOT_FOUND":
		e.StatusCode = http.StatusNotFound
	case e.StatusCode == http.StatusBadRequest:
		cli.Printer.PrintErrorWithDetails("invalid_input", e.Error(), "", false, cause, e.Details)
		return exitcodes.New(exitcodes.Usage, err)
	}
	return apiError(cli, err)
}

func agentResult(cli *CLI, result interface{}, err error) error {
	if err != nil {
		return agentError(cli, err)
	}
	if restored, ok := result.(*api.AgentRestored); ok && restored.Key == nil {
		if cli.Printer.IsJSON() {
			cli.Printer.Info(agentRestoreNoKey)
		} else {
			cli.Printer.PrintLine(agentRestoreNoKey)
		}
	}
	if cli.Printer.IsJSON() {
		return cli.Printer.PrintJSON(result)
	}
	data, err := json.Marshal(result)
	if err != nil {
		return agentError(cli, err)
	}
	return printAgentFields(cli, data, "")
}

// Use the same field names as JSON, grouping nested records under their parent.
func printAgentFields(cli *CLI, data json.RawMessage, indent string) error {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return agentError(cli, err)
	}
	for _, name := range slices.Sorted(maps.Keys(fields)) {
		raw := fields[name]
		label := indent + name + ":"
		switch raw[0] {
		case '{':
			cli.Printer.PrintLine(label)
			if err := printAgentFields(cli, raw, indent+"  "); err != nil {
				return err
			}
		case '[':
			var items []json.RawMessage
			if err := json.Unmarshal(raw, &items); err != nil {
				return agentError(cli, err)
			}
			cli.Printer.PrintLine(fmt.Sprintf("%s %d", label, len(items)))
			for i, item := range items {
				if item[0] == '{' {
					if i > 0 {
						cli.Printer.PrintLine("")
					}
					if err := printAgentFields(cli, item, indent+"  "); err != nil {
						return err
					}
				} else {
					cli.Printer.PrintLine(fmt.Sprintf("%s  %d. %s", indent, i+1, agentValue(item)))
				}
			}
		default:
			cli.Printer.PrintLine(label + " " + agentValue(raw))
		}
	}
	return nil
}

func agentValue(raw json.RawMessage) string {
	if raw[0] == '"' {
		var s string
		if json.Unmarshal(raw, &s) == nil {
			return s
		}
	}
	return string(raw)
}
