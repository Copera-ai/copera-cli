package commands

import (
	"context"
	"fmt"

	"github.com/copera/copera-cli/internal/api"
	"github.com/copera/copera-cli/internal/exitcodes"
	"github.com/spf13/cobra"
)

func validateDriveDisk(cli *CLI, disk string) error {
	if disk != "" && disk != "workspace" {
		cli.Printer.PrintError("invalid_flag", "disk must be workspace (omit for My Disk)", "", false)
		return exitcodes.Newf(exitcodes.Usage, "invalid disk")
	}
	return nil
}

func validateDriveRole(cli *CLI, role string) error {
	if role != "viewer" && role != "editor" {
		cli.Printer.PrintError("invalid_flag", "role must be viewer or editor", "Use --role viewer|editor", false)
		return exitcodes.Newf(exitcodes.Usage, "invalid role")
	}
	return nil
}

func newDriveAccessCmd(cli *CLI) *cobra.Command {
	return &cobra.Command{Use: "access <file-id>", Short: "Show who can access a Drive file or folder", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		client, _, err := requireAPIClient(cli)
		if err != nil {
			return err
		}
		out, err := client.DriveAccess(context.Background(), args[0])
		if err != nil {
			return apiError(cli, err)
		}
		return printAccessView(cli, out)
	}}
}

func newDriveParticipantsCmd(cli *CLI) *cobra.Command {
	cmd := &cobra.Command{Use: "participants", Short: "Manage Drive file and folder participants"}
	cmd.AddCommand(newDriveParticipantsAddCmd(cli), newDriveParticipantsRoleCmd(cli), newDriveParticipantsRemoveCmd(cli))
	return cmd
}

func newDriveParticipantsAddCmd(cli *CLI) *cobra.Command {
	var participants []string
	var role string
	cmd := &cobra.Command{Use: "add <file-id>", Short: "Add internal users or teams to a Drive item and its descendants", Long: "Add internal users or teams with a role. Existing participants keep their current roles. Changes apply to descendants.", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		if err := validateDriveRole(cli, role); err != nil {
			return err
		}
		if len(participants) == 0 || len(participants) > 50 {
			cli.Printer.PrintError("invalid_input", "provide 1 to 50 participants", "Use --participant <id> (repeatable)", false)
			return exitcodes.Newf(exitcodes.Usage, "provide 1 to 50 participants")
		}
		client, _, err := requireAPIClient(cli)
		if err != nil {
			return err
		}
		out, err := client.DriveAddParticipants(context.Background(), args[0], &api.DriveParticipantsInput{ParticipantIDs: participants, Role: role})
		if err != nil {
			return apiError(cli, err)
		}
		if cli.Printer.IsJSON() {
			return cli.Printer.PrintJSON(out)
		}
		if err := printAccessView(cli, &out.AccessView); err != nil {
			return err
		}
		cli.Printer.PrintLine(fmt.Sprintf("Descendants affected: %d", out.DescendantsAffected))
		return nil
	}}
	cmd.Flags().StringSliceVar(&participants, "participant", nil, "Internal user or team ID (repeatable)")
	cmd.Flags().StringVar(&role, "role", "", "Role: viewer|editor")
	return cmd
}

func newDriveParticipantsRoleCmd(cli *CLI) *cobra.Command {
	var role string
	cmd := &cobra.Command{Use: "set-role <file-id> <participant-id>", Short: "Change a Drive participant's role, including descendants", Args: cobra.ExactArgs(2), RunE: func(cmd *cobra.Command, args []string) error {
		if err := validateDriveRole(cli, role); err != nil {
			return err
		}
		client, _, err := requireAPIClient(cli)
		if err != nil {
			return err
		}
		out, err := client.DriveSetParticipantRole(context.Background(), args[0], args[1], role)
		if err != nil {
			return apiError(cli, err)
		}
		return printAccessView(cli, out)
	}}
	cmd.Flags().StringVar(&role, "role", "", "Role: viewer|editor")
	return cmd
}

func newDriveParticipantsRemoveCmd(cli *CLI) *cobra.Command {
	var force, foreign bool
	cmd := &cobra.Command{Use: "remove <file-id> <participant-id>", Short: "Remove a participant from a Drive item and its descendants", Args: cobra.ExactArgs(2), RunE: func(cmd *cobra.Command, args []string) error {
		client, _, err := requireAPIClient(cli)
		if err != nil {
			return err
		}
		proceed, err := confirmDestructive(cli, force, fmt.Sprintf("Remove participant %s from Drive item %s and its descendants? [y/N]: ", args[1], args[0]))
		if err != nil {
			return err
		}
		if !proceed {
			return nil
		}
		out, err := client.DriveRemoveParticipant(context.Background(), args[0], args[1], foreign)
		if err != nil {
			return apiError(cli, err)
		}
		return printAccessView(cli, out)
	}}
	cmd.Flags().BoolVar(&force, "force", false, "Skip confirmation prompt")
	cmd.Flags().BoolVar(&foreign, "remove-with-foreign-content", false, "Remove access even when the participant owns content inside the folder")
	return cmd
}

func newDriveGeneralAccessCmd(cli *CLI) *cobra.Command {
	var access, role string
	cmd := &cobra.Command{Use: "general-access <file-id>", Short: "Set restricted or workspace access for a Drive item", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		if access != "restricted" && access != "workspace" {
			cli.Printer.PrintError("invalid_flag", "access must be restricted or workspace", "Use --access restricted|workspace", false)
			return exitcodes.Newf(exitcodes.Usage, "invalid access")
		}
		if access == "workspace" || role != "" {
			if err := validateDriveRole(cli, role); err != nil {
				return err
			}
		}
		client, _, err := requireAPIClient(cli)
		if err != nil {
			return err
		}
		out, err := client.DriveSetGeneralAccess(context.Background(), args[0], &api.DriveGeneralAccessInput{Access: access, Role: role})
		if err != nil {
			return apiError(cli, err)
		}
		return printAccessView(cli, out)
	}}
	cmd.Flags().StringVar(&access, "access", "", "Access: restricted|workspace")
	cmd.Flags().StringVar(&role, "role", "", "Workspace role: viewer|editor")
	return cmd
}

func newDrivePublicLinkCmd(cli *CLI) *cobra.Command {
	cmd := &cobra.Command{Use: "public-link", Short: "Enable or revoke public Drive file links"}
	var yes bool
	enable := &cobra.Command{Use: "enable <file-id>", Short: "Make a file public and print its URL", Long: "Enable a public link for a file. Requires a human credential with access_public_sharing. Folders are not supported.", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		client, _, err := requireAPIClient(cli)
		if err != nil {
			return err
		}
		if err := confirmPublicSharing(cli, yes, "Make this file public to anyone with the link?"); err != nil {
			return err
		}
		out, err := client.DriveEnablePublicLink(context.Background(), args[0])
		if err != nil {
			return apiError(cli, err)
		}
		return printAccessView(cli, out)
	}}
	enable.Flags().BoolVar(&yes, "yes", false, "Confirm making the file public")
	var force, include bool
	revoke := &cobra.Command{Use: "revoke <file-id>", Short: "Revoke a public link permanently", Long: "Revoke a public link. Its old URL cannot be restored. For a folder, --include-descendants is required.", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		client, _, err := requireAPIClient(cli)
		if err != nil {
			return err
		}
		proceed, err := confirmDestructive(cli, force, "Permanently revoke the public link? The old URL cannot be restored. [y/N]: ")
		if err != nil {
			return err
		}
		if !proceed {
			return nil
		}
		out, err := client.DriveRevokePublicLink(context.Background(), args[0], include)
		if err != nil {
			return apiError(cli, err)
		}
		if cli.Printer.IsJSON() {
			return cli.Printer.PrintJSON(out)
		}
		if err := printAccessView(cli, &out.AccessView); err != nil {
			return err
		}
		cli.Printer.PrintLine(fmt.Sprintf("Items revoked: %d", out.ItemsRevoked))
		return nil
	}}
	revoke.Flags().BoolVar(&force, "force", false, "Skip confirmation prompt")
	revoke.Flags().BoolVar(&include, "include-descendants", false, "Also revoke public links on all descendants")
	cmd.AddCommand(enable, revoke)
	return cmd
}

func newDriveNewCmd(cli *CLI) *cobra.Command {
	var kind, parent, disk string
	cmd := &cobra.Command{Use: "new <name>", Short: "Create a blank Office, Markdown, or PDF file", Long: "Create a blank file. A file created inside a shared folder inherits its sharing.", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		switch kind {
		case "word", "excel", "powerpoint", "markdown", "pdf":
		default:
			cli.Printer.PrintError("invalid_flag", "type must be word, excel, powerpoint, markdown, or pdf", "Use --type <type>", false)
			return exitcodes.Newf(exitcodes.Usage, "invalid file type")
		}
		if err := validateDriveDisk(cli, disk); err != nil {
			return err
		}
		client, _, err := requireAPIClient(cli)
		if err != nil {
			return err
		}
		out, err := client.DriveCreateOffice(context.Background(), &api.DriveOfficeInput{Name: args[0], Type: kind, ParentID: parent, Disk: disk})
		if err != nil {
			return apiError(cli, err)
		}
		if cli.Printer.IsJSON() {
			return cli.Printer.PrintJSON(out)
		}
		cli.Printer.PrintLine(fmt.Sprintf("ID: %s", out.ID))
		cli.Printer.PrintLine(fmt.Sprintf("Name: %s", out.Name))
		cli.Printer.PrintLine(fmt.Sprintf("Public: %t", out.IsPublic))
		cli.Printer.PrintLine(fmt.Sprintf("Shared with: %d", out.SharedWith))
		return nil
	}}
	cmd.Flags().StringVar(&kind, "type", "", "File type: word|excel|powerpoint|markdown|pdf")
	cmd.Flags().StringVar(&parent, "parent", "", "Parent folder ID")
	cmd.Flags().StringVar(&disk, "disk", "", "Disk: workspace (omit for My Disk)")
	return cmd
}
