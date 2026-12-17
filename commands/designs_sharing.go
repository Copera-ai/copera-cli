package commands

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/copera/copera-cli/internal/api"
	"github.com/spf13/cobra"
)

func newDesignAccessCmd(cli *CLI) *cobra.Command {
	return &cobra.Command{Use: "access <id|url>", Short: "Show who can access a Design", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		id, err := designID(args[0])
		if err != nil {
			return designUsageError(cli, err)
		}
		client, _, err := requireAPIClient(cli)
		if err != nil {
			return err
		}
		out, err := client.ArtifactAccess(cmd.Context(), id)
		if err != nil {
			return apiError(cli, err)
		}
		return printAccessView(cli, out)
	}}
}

func newDesignParticipantsCmd(cli *CLI) *cobra.Command {
	group := &cobra.Command{Use: "participants", Short: "Manage named people and teams on a Design"}
	var participants []string
	var addRole string
	add := &cobra.Command{Use: "add <id|url>", Short: "Add internal people or teams without changing existing participants", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		id, err := designID(args[0])
		if err != nil {
			return designUsageError(cli, err)
		}
		if len(participants) < 1 || len(participants) > 20 {
			return designUsageError(cli, fmt.Errorf("pass 1–20 --participant IDs"))
		}
		if addRole != "viewer" && addRole != "editor" {
			return designUsageError(cli, fmt.Errorf("--role must be viewer or editor"))
		}
		for _, p := range participants {
			if _, err := designCollaborationObjectID(p); err != nil {
				return designUsageError(cli, err)
			}
		}
		client, _, err := requireAPIClient(cli)
		if err != nil {
			return err
		}
		out, err := client.ArtifactAddParticipants(cmd.Context(), id, api.ArtifactParticipantsInput{ParticipantIDs: participants, Role: addRole})
		if err != nil {
			return apiError(cli, err)
		}
		if cli.Printer.IsJSON() {
			return cli.Printer.PrintJSON(out)
		}
		return printAccessView(cli, &out.AccessView)
	}}
	add.Flags().StringSliceVar(&participants, "participant", nil, "Internal person or team ID (repeatable)")
	add.Flags().StringVar(&addRole, "role", "", "viewer or editor")
	var role string
	set := &cobra.Command{Use: "set-role <id|url> <participant-id>", Short: "Change a Design participant's role", Args: cobra.ExactArgs(2), RunE: func(cmd *cobra.Command, args []string) error {
		id, err := designID(args[0])
		if err != nil {
			return designUsageError(cli, err)
		}
		participant, err := designCollaborationObjectID(args[1])
		if err != nil {
			return designUsageError(cli, err)
		}
		if role != "viewer" && role != "editor" {
			return designUsageError(cli, fmt.Errorf("--role must be viewer or editor"))
		}
		client, _, err := requireAPIClient(cli)
		if err != nil {
			return err
		}
		out, err := client.ArtifactSetParticipantRole(cmd.Context(), id, participant, api.ArtifactParticipantRoleInput{Role: role})
		if err != nil {
			return apiError(cli, err)
		}
		return printAccessView(cli, out)
	}}
	set.Flags().StringVar(&role, "role", "", "viewer or editor")
	var force bool
	remove := &cobra.Command{Use: "remove <id|url> <participant-id>", Short: "Remove a Design participant", Args: cobra.ExactArgs(2), RunE: func(cmd *cobra.Command, args []string) error {
		id, err := designID(args[0])
		if err != nil {
			return designUsageError(cli, err)
		}
		participant, err := designCollaborationObjectID(args[1])
		if err != nil {
			return designUsageError(cli, err)
		}
		proceed, err := confirmDestructive(cli, force, "Remove this participant? [y/N] ")
		if err != nil || !proceed {
			return err
		}
		client, _, err := requireAPIClient(cli)
		if err != nil {
			return err
		}
		out, err := client.ArtifactRemoveParticipant(cmd.Context(), id, participant)
		if err != nil {
			return apiError(cli, err)
		}
		return printAccessView(cli, out)
	}}
	remove.Flags().BoolVar(&force, "force", false, "Skip the confirmation prompt")
	group.AddCommand(add, set, remove)
	return group
}

func newDesignGeneralAccessCmd(cli *CLI) *cobra.Command {
	var access, role string
	var remove bool
	cmd := &cobra.Command{Use: "general-access <id|url>", Short: "Set restricted access, or share with everyone in the workspace as viewers or editors.", Long: "Set restricted access, or share with everyone in the workspace as viewers or editors. Named participants keep their own roles; --remove-participants removes them. This does not unpublish the Design.", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		id, err := designID(args[0])
		if err != nil {
			return designUsageError(cli, err)
		}
		if access != "restricted" && access != "workspace" {
			return designUsageError(cli, fmt.Errorf("--access must be restricted or workspace"))
		}
		if cmd.Flags().Changed("role") {
			if role != "viewer" && role != "editor" {
				return designUsageError(cli, fmt.Errorf("--role must be viewer or editor"))
			}
			if access != "workspace" {
				return designUsageError(cli, fmt.Errorf("--role requires --access workspace"))
			}
		}
		client, _, err := requireAPIClient(cli)
		if err != nil {
			return err
		}
		out, err := client.ArtifactGeneralAccess(cmd.Context(), id, api.ArtifactGeneralAccessInput{Access: access, Role: role, RemoveParticipants: remove})
		if err != nil {
			return apiError(cli, err)
		}
		return printAccessView(cli, out)
	}}
	cmd.Flags().StringVar(&access, "access", "", "restricted or workspace")
	cmd.Flags().StringVar(&role, "role", "", "viewer or editor; only with --access workspace; omitted keeps the current workspace role, or viewer")
	cmd.Flags().BoolVar(&remove, "remove-participants", false, "Remove named participants when setting workspace access")
	return cmd
}

func newDesignPublicationCmd(cli *CLI) *cobra.Command {
	return &cobra.Command{Use: "publication <id|url>", Short: "Show a Design's publication and public link", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		id, err := designID(args[0])
		if err != nil {
			return designUsageError(cli, err)
		}
		client, _, err := requireAPIClient(cli)
		if err != nil {
			return err
		}
		out, err := client.ArtifactPublication(cmd.Context(), id)
		if err != nil {
			return apiError(cli, err)
		}
		return printDesignPublication(cli, out)
	}}
}

func printDesignPublication(cli *CLI, out *api.ArtifactPublication) error {
	if cli.Printer.IsJSON() {
		return cli.Printer.PrintJSON(out)
	}
	cli.Printer.PrintLine(fmt.Sprintf("Published: %t", out.Published))
	cli.Printer.PrintLine(fmt.Sprintf("Publish revision: %d", out.PublishRevision))
	if out.CurrentPublication != nil {
		cli.Printer.PrintLine(fmt.Sprintf("Version: %d", out.CurrentPublication.Version))
	}
	if out.ActiveRequest != nil {
		cli.Printer.PrintLine(fmt.Sprintf("Request: %s (%s)", out.ActiveRequest.ID, designsTerminalLine(out.ActiveRequest.State)))
	}
	return printDesignPublicLink(cli, &out.PublicLink)
}

func printDesignPublicLink(cli *CLI, link *api.ArtifactPublicLink) error {
	if cli.Printer.IsJSON() {
		return cli.Printer.PrintJSON(link)
	}
	if link.Displayable && link.URL != nil {
		cli.Printer.PrintLine(designsTerminalLine(*link.URL))
	} else {
		cli.Printer.PrintLine("The public address cannot be displayed.")
	}
	return nil
}

func newDesignPublishCmd(cli *CLI) *cobra.Command {
	var version int
	var yes bool
	cmd := &cobra.Command{Use: "publish <id|url>", Short: "Review and publish a Design, then print its public URL", Long: "Review and publish a Design only when explicitly requested. Shows the safety preview and asks you to affirm authority to publish and review of private information. Non-interactive --yes publishes the preview it just fetched and affirms both statements. Requires a human token with Designs and access_public_sharing. Re-run with the same version to resume a pending publication.", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		id, err := designID(args[0])
		if err != nil {
			return designUsageError(cli, err)
		}
		if version < 0 {
			return designUsageError(cli, fmt.Errorf("--version must be positive"))
		}
		client, _, err := requireAPIClient(cli)
		if err != nil {
			return err
		}
		ctx := cmd.Context()
		remote, err := client.ArtifactGet(ctx, id)
		if err != nil {
			return apiError(cli, err)
		}
		selected, err := designVersion(ctx, client, &remote.Artifact, version)
		if err != nil {
			return apiError(cli, err)
		}
		preview, err := client.ArtifactPublishPreview(ctx, id, selected.ID)
		if err != nil {
			return apiError(cli, err)
		}
		previewJSON, err := json.MarshalIndent(preview, "", "  ")
		if err != nil {
			return err
		}
		fmt.Fprintf(cli.Printer.Err, "Publication preview:\n%s\n", previewJSON)
		fmt.Fprintln(cli.Printer.Err, "I confirm my authority to publish this content.")
		fmt.Fprintln(cli.Printer.Err, "I confirm I reviewed this content for privacy and sensitive information.")
		if !preview.Publishable {
			return apiError(cli, &api.APIError{StatusCode: http.StatusConflict, Code: "INVALID_STATE", Message: "publication blocked: " + strings.Join(preview.Blockers, ", ")})
		}
		if err := confirmPublicSharing(cli, yes, "Publish this preview and affirm both statements?"); err != nil {
			return err
		}
		return publishDesign(ctx, cli, client, id, preview)
	}}
	cmd.Flags().IntVar(&version, "version", 0, "Version number (default: current draft)")
	cmd.Flags().BoolVar(&yes, "yes", false, "Publish the preview just fetched and affirm authority and privacy review")
	return cmd
}

func publishDesign(ctx context.Context, cli *CLI, client *api.Client, id string, preview *api.ArtifactPublishPreview) error {
	status, err := client.ArtifactPublication(ctx, id)
	if err != nil {
		return apiError(cli, err)
	}
	if !status.Published || status.CurrentPublication == nil || status.CurrentPublication.VersionID != preview.VersionID {
		requestID := ""
		if status.ActiveRequest != nil {
			requestID = status.ActiveRequest.ID
		}
		if requestID == "" {
			input := api.ArtifactPublishInput{VersionID: preview.VersionID, ExpectedPublishRevision: preview.ExpectedPublishRevision, ReviewDigest: preview.ReviewDigest, SnapshotDigest: preview.SnapshotDigest, BuildDigest: preview.BuildDigest, OutputDigest: preview.OutputDigest, AuthorityConfirmed: true, PrivacyConfirmed: true}
			input.IdempotencyKey, err = designPushKey(id, input)
			if err != nil {
				return err
			}
			started, startErr := client.ArtifactPublish(ctx, id, input)
			if startErr != nil {
				var apiErr *api.APIError
				if errors.As(startErr, &apiErr) && apiErr.Reason == "publish_in_progress" {
					latest, getErr := client.ArtifactPublication(ctx, id)
					if getErr != nil {
						return apiError(cli, getErr)
					}
					if latest.Published && latest.CurrentPublication != nil && latest.CurrentPublication.VersionID == preview.VersionID {
						link := &latest.PublicLink
						if !link.Active {
							link, getErr = client.ArtifactPublicLink(ctx, id)
							if getErr != nil {
								return apiError(cli, getErr)
							}
						}
						return printDesignPublicLink(cli, link)
					}
					if latest.ActiveRequest != nil {
						requestID = latest.ActiveRequest.ID
					}
				}
				if requestID == "" {
					return designPublicationError(cli, startErr)
				}
			} else {
				requestID = started.ID
			}
		}
		if requestID == "" {
			return apiError(cli, fmt.Errorf("the API did not return a publication request ID"))
		}
		deadline := time.Now().Add(30 * time.Second)
		for {
			followed, err := client.ArtifactPublishRequest(ctx, id, requestID)
			if err != nil {
				return apiError(cli, err)
			}
			if followed.State == "published" {
				break
			}
			if followed.State == "failed" {
				return apiError(cli, &api.APIError{StatusCode: http.StatusConflict, Code: followed.FailureCode, Message: "Publication failed. Preview again and ask again before another publication."})
			}
			remaining := time.Until(deadline)
			if remaining <= 0 {
				out := struct {
					Status    string `json:"status"`
					RequestID string `json:"requestId"`
					NextStep  string `json:"nextStep"`
				}{"publishing", requestID, "Call again with the same version."}
				if cli.Printer.IsJSON() {
					return cli.Printer.PrintJSON(out)
				}
				cli.Printer.PrintLine("Still publishing. " + out.NextStep)
				return nil
			}
			delay := min(time.Second, remaining)
			timer := time.NewTimer(delay)
			select {
			case <-ctx.Done():
				timer.Stop()
				return apiError(cli, ctx.Err())
			case <-timer.C:
			}
		}
		status, err = client.ArtifactPublication(ctx, id)
		if err != nil {
			return apiError(cli, err)
		}
		if !status.Published || status.CurrentPublication == nil || status.CurrentPublication.VersionID != preview.VersionID {
			return apiError(cli, &api.APIError{StatusCode: http.StatusConflict, Code: "INVALID_STATE", Message: "A different version was published. Preview again and ask again."})
		}
	}
	link := &status.PublicLink
	if !link.Active {
		link, err = client.ArtifactPublicLink(ctx, id)
		if err != nil {
			return apiError(cli, err)
		}
	}
	return printDesignPublicLink(cli, link)
}

func designPublicationError(cli *CLI, err error) error {
	var apiErr *api.APIError
	if errors.As(err, &apiErr) && (apiErr.Code == "ARTIFACT_PUBLISH_REVIEW_STALE" || apiErr.Reason == "ARTIFACT_PUBLISH_REVIEW_STALE" || apiErr.Reason == "artifact_public_safety_changed") {
		copied := *apiErr
		copied.Message += " Preview again and ask again."
		return apiError(cli, &copied)
	}
	return apiError(cli, err)
}

func newDesignUnpublishCmd(cli *CLI) *cobra.Command {
	var force bool
	cmd := &cobra.Command{Use: "unpublish <id|url>", Short: "Unpublish a Design and invalidate its public URL", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		id, err := designID(args[0])
		if err != nil {
			return designUsageError(cli, err)
		}
		proceed, err := confirmDestructive(cli, force, "Unpublish this Design? The old public URL cannot be recovered. [y/N] ")
		if err != nil || !proceed {
			return err
		}
		client, _, err := requireAPIClient(cli)
		if err != nil {
			return err
		}
		out, err := client.ArtifactUnpublish(cmd.Context(), id)
		if err != nil {
			return apiError(cli, err)
		}
		return printDesignPublication(cli, out)
	}}
	cmd.Flags().BoolVar(&force, "force", false, "Skip the confirmation prompt")
	return cmd
}
