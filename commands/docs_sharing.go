package commands

import (
	"fmt"
	"strings"

	"github.com/copera/copera-cli/internal/api"
	"github.com/spf13/cobra"
)

func newDocsAccessCmd(cli *CLI) *cobra.Command {
	return &cobra.Command{
		Use: "access [doc-id]", Short: "Show document access", Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, cfg, err := requireAPIClient(cli)
			if err != nil {
				return err
			}
			id, err := resolveID(args, "", cfg.DocID, "document ID")
			if err != nil {
				return publicInputError(cli, err.Error())
			}
			result, err := client.DocAccess(cmd.Context(), id)
			if err != nil {
				return apiError(cli, err)
			}
			return printAccessView(cli, result)
		},
	}
}

func newDocsParticipantsCmd(cli *CLI) *cobra.Command {
	cmd := &cobra.Command{Use: "participants", Short: "Manage document participants (applies to all sub-pages)"}
	cmd.AddCommand(newDocsParticipantsAddCmd(cli), newDocsParticipantsSetRoleCmd(cli), newDocsParticipantsRemoveCmd(cli))
	return cmd
}

func newDocsParticipantsAddCmd(cli *CLI) *cobra.Command {
	var doc, role string
	var participants []string
	cmd := &cobra.Command{
		Use: "add", Short: "Add document participants and apply to all sub-pages", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			client, cfg, err := requireAPIClient(cli)
			if err != nil {
				return err
			}
			id, err := resolveID(nil, doc, cfg.DocID, "document ID (--doc or config doc_id)")
			if err != nil {
				return publicInputError(cli, err.Error())
			}
			if len(participants) == 0 || len(participants) > 50 {
				return publicInputError(cli, "provide 1–50 --participant IDs")
			}
			if role != "viewer" && role != "commenter" && role != "editor" {
				return publicInputError(cli, "--role must be viewer, commenter, or editor")
			}
			result, err := client.DocAddParticipants(cmd.Context(), id, &api.DocParticipantsInput{ParticipantIDs: participants, Role: role})
			if err != nil {
				return apiError(cli, err)
			}
			if cli.Printer.IsJSON() {
				return cli.Printer.PrintJSON(result)
			}
			if err := printAccessView(cli, &result.AccessView); err != nil {
				return err
			}
			for _, p := range result.AlreadyParticipants {
				cli.Printer.PrintLine(fmt.Sprintf("Already a participant: %s", p.ID))
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&doc, "doc", "", "Document ID (defaults to profile doc_id)")
	cmd.Flags().StringSliceVar(&participants, "participant", nil, "User or team ID (repeatable)")
	cmd.Flags().StringVar(&role, "role", "", "viewer, commenter, or editor")
	return cmd
}

func newDocsParticipantsSetRoleCmd(cli *CLI) *cobra.Command {
	var doc, role string
	cmd := &cobra.Command{
		Use: "set-role <participant-id>", Short: "Set a document participant's role on all sub-pages", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, cfg, err := requireAPIClient(cli)
			if err != nil {
				return err
			}
			id, err := resolveID(nil, doc, cfg.DocID, "document ID (--doc or config doc_id)")
			if err != nil {
				return publicInputError(cli, err.Error())
			}
			if role != "viewer" && role != "commenter" && role != "editor" {
				return publicInputError(cli, "--role must be viewer, commenter, or editor")
			}
			result, err := client.DocSetParticipantRole(cmd.Context(), id, args[0], role)
			if err != nil {
				return apiError(cli, err)
			}
			return printAccessView(cli, result)
		},
	}
	cmd.Flags().StringVar(&doc, "doc", "", "Document ID (defaults to profile doc_id)")
	cmd.Flags().StringVar(&role, "role", "", "viewer, commenter, or editor")
	return cmd
}

func newDocsParticipantsRemoveCmd(cli *CLI) *cobra.Command {
	var doc string
	var force bool
	cmd := &cobra.Command{
		Use: "remove <participant-id>", Short: "Remove a document participant from all sub-pages", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, cfg, err := requireAPIClient(cli)
			if err != nil {
				return err
			}
			id, err := resolveID(nil, doc, cfg.DocID, "document ID (--doc or config doc_id)")
			if err != nil {
				return publicInputError(cli, err.Error())
			}
			proceed, err := confirmDestructive(cli, force, fmt.Sprintf("Remove participant %s from document %s and all sub-pages? [y/N]: ", args[0], id))
			if err != nil {
				return err
			}
			if !proceed {
				return nil
			}
			result, err := client.DocRemoveParticipant(cmd.Context(), id, args[0])
			if err != nil {
				return apiError(cli, err)
			}
			if cli.Printer.IsJSON() {
				return cli.Printer.PrintJSON(result)
			}
			if err := printAccessView(cli, &result.AccessView); err != nil {
				return err
			}
			if len(result.StillHasAccessVia) > 0 {
				cli.Printer.PrintLine("Still has access via teams: " + strings.Join(result.StillHasAccessVia, ", "))
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&doc, "doc", "", "Document ID (defaults to profile doc_id)")
	cmd.Flags().BoolVar(&force, "force", false, "Skip confirmation prompt")
	return cmd
}

func newDocsGeneralAccessCmd(cli *CLI) *cobra.Command {
	var access, role string
	cmd := &cobra.Command{
		Use: "general-access [doc-id]", Short: "Set document general access on all sub-pages", Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, cfg, err := requireAPIClient(cli)
			if err != nil {
				return err
			}
			id, err := resolveID(args, "", cfg.DocID, "document ID")
			if err != nil {
				return publicInputError(cli, err.Error())
			}
			if access != "restricted" && access != "workspace" {
				return publicInputError(cli, "--access must be restricted or workspace")
			}
			if role != "" && role != "viewer" && role != "commenter" && role != "editor" {
				return publicInputError(cli, "--role must be viewer, commenter, or editor")
			}
			if access == "workspace" && role == "" {
				return publicInputError(cli, "--role is required with --access workspace")
			}
			result, err := client.DocSetGeneralAccess(cmd.Context(), id, &api.DocGeneralAccessInput{Access: access, Role: role})
			if err != nil {
				return apiError(cli, err)
			}
			return printAccessView(cli, result)
		},
	}
	cmd.Flags().StringVar(&access, "access", "", "restricted or workspace")
	cmd.Flags().StringVar(&role, "role", "", "viewer, commenter, or editor (required for workspace)")
	return cmd
}

func newDocsPublishCmd(cli *CLI) *cobra.Command {
	var includeSubPages, yes bool
	cmd := &cobra.Command{
		Use: "publish [doc-id]", Short: "Publish a document publicly", Args: cobra.MaximumNArgs(1),
		Long: "Publish a document publicly. Requires a human token with access_public_sharing. Use --include-sub-pages to consent to publishing every sub-page.",
		RunE: func(cmd *cobra.Command, args []string) error {
			client, cfg, err := requireAPIClient(cli)
			if err != nil {
				return err
			}
			id, err := resolveID(args, "", cfg.DocID, "document ID")
			if err != nil {
				return publicInputError(cli, err.Error())
			}
			if err := confirmPublicSharing(cli, yes, "Publish this document publicly?"); err != nil {
				return err
			}
			result, err := client.DocPublish(cmd.Context(), id, &api.DocPublishInput{IncludeSubPages: includeSubPages})
			if err != nil {
				return apiError(cli, err)
			}
			return printAccessView(cli, result)
		},
	}
	cmd.Flags().BoolVar(&includeSubPages, "include-sub-pages", false, "Include every sub-page in publication")
	cmd.Flags().BoolVar(&yes, "yes", false, "Confirm public publication without prompting")
	return cmd
}

func newDocsUnpublishCmd(cli *CLI) *cobra.Command {
	var force bool
	cmd := &cobra.Command{
		Use: "unpublish [doc-id]", Short: "Unpublish a document and its sub-pages", Args: cobra.MaximumNArgs(1),
		Long: "Unpublish a document and its sub-pages. The old public URL cannot be restored. Requires a human token.",
		RunE: func(cmd *cobra.Command, args []string) error {
			client, cfg, err := requireAPIClient(cli)
			if err != nil {
				return err
			}
			id, err := resolveID(args, "", cfg.DocID, "document ID")
			if err != nil {
				return publicInputError(cli, err.Error())
			}
			proceed, err := confirmDestructive(cli, force, "Unpublish this document and its sub-pages? The old URL cannot be restored. [y/N]: ")
			if err != nil {
				return err
			}
			if !proceed {
				return nil
			}
			result, err := client.DocUnpublish(cmd.Context(), id)
			if err != nil {
				return apiError(cli, err)
			}
			return printAccessView(cli, result)
		},
	}
	cmd.Flags().BoolVar(&force, "force", false, "Skip confirmation prompt")
	return cmd
}

func newDocsPublishUpdatesCmd(cli *CLI) *cobra.Command {
	var includeSubPages bool
	cmd := &cobra.Command{
		Use: "publish-updates [doc-id]", Short: "Publish updates to an already-public document", Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, cfg, err := requireAPIClient(cli)
			if err != nil {
				return err
			}
			id, err := resolveID(args, "", cfg.DocID, "document ID")
			if err != nil {
				return publicInputError(cli, err.Error())
			}
			result, err := client.DocPublishUpdates(cmd.Context(), id, &api.DocPublishInput{IncludeSubPages: includeSubPages})
			if err != nil {
				return apiError(cli, err)
			}
			return printAccessView(cli, result)
		},
	}
	cmd.Flags().BoolVar(&includeSubPages, "include-sub-pages", false, "Also publish updates to every sub-page")
	return cmd
}
