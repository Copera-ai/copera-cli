package commands

import (
	"fmt"
	"os"
	"strings"

	"github.com/copera/copera-cli/internal/api"
	"github.com/copera/copera-cli/internal/exitcodes"
	"github.com/spf13/cobra"
)

func printAccessView(cli *CLI, view *api.AccessView) error {
	if cli.Printer.IsJSON() {
		return cli.Printer.PrintJSON(view)
	}
	cli.Printer.PrintLine(fmt.Sprintf("ID: %s", view.ID))
	cli.Printer.PrintLine(fmt.Sprintf("Owner: %s", view.OwnerID))
	if view.MyRole != nil {
		cli.Printer.PrintLine(fmt.Sprintf("My role: %s", *view.MyRole))
	}
	cli.Printer.PrintLine(fmt.Sprintf("Can manage access: %t", view.CanManageAccess))
	cli.Printer.PrintLine(fmt.Sprintf("General access: %s", view.GeneralAccess.Access))
	if view.GeneralAccess.Role != nil {
		cli.Printer.PrintLine(fmt.Sprintf("Workspace role: %s", *view.GeneralAccess.Role))
	}
	if view.GeneralAccess.Locked {
		cli.Printer.PrintLine("General access is locked.")
	}
	for _, participant := range view.Participants {
		role := "none"
		if participant.Role != nil {
			role = *participant.Role
		}
		cli.Printer.PrintLine(fmt.Sprintf("Participant: %s (%s), role: %s", participant.ID, participant.Kind, role))
	}
	if view.Public != nil {
		cli.Printer.PrintLine(fmt.Sprintf("Public: %t", view.Public.Enabled))
		if view.Public.URL != "" {
			cli.Printer.PrintLine(fmt.Sprintf("URL: %s", view.Public.URL))
		}
	}
	if view.AccessRevision != nil {
		cli.Printer.PrintLine(fmt.Sprintf("Access revision: %d", *view.AccessRevision))
	}
	if view.SubPageCount != nil {
		cli.Printer.PrintLine(fmt.Sprintf("Sub-pages: %d", *view.SubPageCount))
	}
	return nil
}

// Public sharing requires an explicit affirmation, even when output is piped.
func confirmPublicSharing(cli *CLI, yes bool, prompt string) error {
	if yes {
		return nil
	}
	input, ok := cli.Stdin.(*os.File)
	if cli.IsNonInteractive() || !ok || !stderrIsTTY(input) || !stderrIsTTY(cli.Printer.Out) {
		cli.Printer.PrintError("confirmation_required", "public sharing requires confirmation", "Re-run with --yes to confirm", false)
		return exitcodes.Newf(exitcodes.Usage, "confirmation required")
	}
	fmt.Fprint(cli.Printer.Err, prompt+" [y/N]: ")
	var answer string
	_, err := fmt.Fscanln(cli.Stdin, &answer)
	if err != nil || (strings.ToLower(strings.TrimSpace(answer)) != "y" && strings.ToLower(strings.TrimSpace(answer)) != "yes") {
		return exitcodes.Newf(exitcodes.Usage, "public sharing cancelled")
	}
	return nil
}

func newBoardsAccessCmd(cli *CLI) *cobra.Command {
	var board string
	cmd := &cobra.Command{Use: "access", Short: "Show board access", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, args []string) error {
		client, cfg, err := requireAPIClient(cli)
		if err != nil {
			return err
		}
		id, err := resolveID(nil, board, cfg.BoardID, "board ID (--board or config board_id)")
		if err != nil {
			return publicInputError(cli, err.Error())
		}
		view, err := client.BoardAccess(cmd.Context(), id)
		if err != nil {
			return apiError(cli, err)
		}
		return printAccessView(cli, view)
	}}
	cmd.Flags().StringVar(&board, "board", "", "Board ID")
	return cmd
}

func newBoardsParticipantsSetRoleCmd(cli *CLI) *cobra.Command {
	var board, role string
	cmd := &cobra.Command{Use: "set-role <participant-id>", Short: "Set a board participant's role", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		if strings.TrimSpace(role) == "" {
			return publicInputError(cli, "--role is required")
		}
		client, cfg, err := requireAPIClient(cli)
		if err != nil {
			return err
		}
		id, err := resolveID(nil, board, cfg.BoardID, "board ID (--board or config board_id)")
		if err != nil {
			return publicInputError(cli, err.Error())
		}
		view, err := client.BoardSetParticipantRole(cmd.Context(), id, args[0], role)
		if err != nil {
			return apiError(cli, err)
		}
		return printAccessView(cli, view)
	}}
	cmd.Flags().StringVar(&board, "board", "", "Board ID")
	cmd.Flags().StringVar(&role, "role", "", "Board role ID (required; admin roles are managed in the app)")
	return cmd
}

func newChannelsAccessCmd(cli *CLI) *cobra.Command {
	var channel string
	cmd := &cobra.Command{Use: "access", Short: "Show channel access", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, args []string) error {
		client, cfg, err := requireAPIClient(cli)
		if err != nil {
			return err
		}
		id, err := resolveID(nil, channel, cfg.ChannelID, "channel ID (--channel or config channel_id)")
		if err != nil {
			return publicInputError(cli, err.Error())
		}
		view, err := client.ChannelAccess(cmd.Context(), id)
		if err != nil {
			return apiError(cli, err)
		}
		return printAccessView(cli, view)
	}}
	cmd.Flags().StringVar(&channel, "channel", "", "Channel ID")
	return cmd
}

func newChannelParticipantsSetRoleCmd(cli *CLI) *cobra.Command {
	var channel, role string
	cmd := &cobra.Command{Use: "set-role <participant-user-id>", Short: "Set a channel participant's role", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		if role != "member" && role != "viewer" {
			return publicInputError(cli, "--role must be member or viewer")
		}
		client, cfg, err := requireAPIClient(cli)
		if err != nil {
			return err
		}
		id, err := resolveID(nil, channel, cfg.ChannelID, "channel ID (--channel or config channel_id)")
		if err != nil {
			return publicInputError(cli, err.Error())
		}
		view, err := client.ChannelSetParticipantRole(cmd.Context(), id, args[0], role)
		if err != nil {
			return apiError(cli, err)
		}
		return printAccessView(cli, view)
	}}
	cmd.Flags().StringVar(&channel, "channel", "", "Channel ID")
	cmd.Flags().StringVar(&role, "role", "", "Role: member or viewer (required)")
	return cmd
}
