package commands

import (
	"fmt"
	"os"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/copera/copera-cli/internal/api"
	"github.com/spf13/cobra"
)

func newDesignPagesCmd(cli *CLI) *cobra.Command {
	group := &cobra.Command{Use: "pages", Short: "List and rename the pages of a Design"}
	list := &cobra.Command{Use: "list [id|url]", Short: "Show page IDs, names, surfaces and entrypoints", Args: cobra.MaximumNArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		id, err := designCollaborationID(cmd, args, "")
		if err != nil {
			return designUsageError(cli, err)
		}
		client, _, err := requireAPIClient(cli)
		if err != nil {
			return err
		}
		remote, err := client.ArtifactGet(cmd.Context(), id)
		if err != nil {
			return apiError(cli, err)
		}
		type pageRow struct {
			ID         string `json:"id"`
			Title      string `json:"title"`
			Surface    string `json:"surface"`
			Entrypoint string `json:"entrypoint"`
			Default    bool   `json:"default"`
		}
		rows := make([]pageRow, 0, len(remote.CurrentVersion.AuthoringManifest.Pages))
		for _, p := range remote.CurrentVersion.AuthoringManifest.Pages {
			rows = append(rows, pageRow{p.ID, p.Title, p.Surface, p.Entrypoint, p.ID == remote.CurrentVersion.AuthoringManifest.DefaultPageID})
		}
		if cli.Printer.IsJSON() {
			return cli.Printer.PrintJSON(rows)
		}
		for _, p := range rows {
			marker := ""
			if p.Default {
				marker = " (default)"
			}
			cli.Printer.PrintLine(fmt.Sprintf("%s: %s — %s, %s%s", designsTerminalLine(p.ID), designsTerminalLine(p.Title), designsTerminalLine(p.Surface), designsTerminalLine(p.Entrypoint), marker))
		}
		return nil
	}}
	var pages []string
	rename := &cobra.Command{Use: "rename [id|url]", Short: "Rename one or more pages in one new Design version", Long: "Rename stored page names. Push preserves these names; it does not derive them from HTML titles. On older static Designs this version can also complete missing pages. Defaults to the Design linked to the current folder.", Args: cobra.MaximumNArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		id, err := designCollaborationID(cmd, args, "")
		if err != nil {
			return designUsageError(cli, err)
		}
		if len(pages) < 1 || len(pages) > 50 {
			return designUsageError(cli, fmt.Errorf("pass 1–50 --page page-id=title values"))
		}
		input := api.ArtifactRenamePagesInput{Tool: designTool(), ChangeSummary: "Rename Design pages"}
		seen := make(map[string]bool)
		for _, p := range pages {
			pageID, title, ok := strings.Cut(p, "=")
			if !ok || !designCollaborationPageID.MatchString(pageID) || strings.TrimSpace(title) == "" || !utf8.ValidString(title) || len(utf16.Encode([]rune(title))) > 240 {
				return designUsageError(cli, fmt.Errorf("--page must be page-id=title with a title of 1–240 UTF-16 code units"))
			}
			if seen[pageID] {
				return designUsageError(cli, fmt.Errorf("page %q was given more than once", pageID))
			}
			seen[pageID] = true
			input.Pages = append(input.Pages, api.ArtifactPageRename{PageID: pageID, Title: title})
		}
		client, _, err := requireAPIClient(cli)
		if err != nil {
			return err
		}
		remote, err := client.ArtifactGet(cmd.Context(), id)
		if err != nil {
			return apiError(cli, err)
		}
		input.BaseVersionID = remote.CurrentVersion.ID
		input.ExpectedHeadRevision = remote.HeadRevision
		input.IdempotencyKey, err = designPushKey(id, input)
		if err != nil {
			return err
		}
		var root *os.Root
		var linked *designState
		candidate, openErr := openDesignDir(".", false)
		if openErr == nil {
			state, stateErr := loadDesignState(candidate)
			if stateErr == nil && state.ID == id && state.BaseVersionID == input.BaseVersionID {
				root, linked = candidate, state
			} else {
				candidate.Close()
			}
		}
		if root != nil {
			defer root.Close()
		}
		result, err := client.ArtifactRenamePages(cmd.Context(), id, input)
		if err != nil {
			return apiError(cli, err)
		}
		if linked != nil {
			version, err := client.ArtifactVersionGet(cmd.Context(), id, result.Version.ID)
			if err != nil {
				return apiError(cli, fmt.Errorf("pages renamed in version %s; run designs pull to advance the local folder: %w", result.Version.ID, err))
			}
			release, err := lockDesignState(root, true)
			if err != nil {
				return apiError(cli, err)
			}
			defer release()
			current, err := loadDesignState(root)
			if err != nil {
				return apiError(cli, err)
			}
			if current.ID == id && current.BaseVersionID == input.BaseVersionID && current.HeadRevision == linked.HeadRevision {
				current.BaseVersionID = result.Version.ID
				current.HeadRevision = result.HeadRevision
				current.Manifest.Pages = version.AuthoringManifest.Pages
				current.Manifest.DefaultPageID = version.AuthoringManifest.DefaultPageID
				current.LastCheck = nil
				if err := writeDesignStateLocked(root, current); err != nil {
					return apiError(cli, fmt.Errorf("pages renamed in version %s, but could not advance the local folder: %w", result.Version.ID, err))
				}
			}
		}
		if cli.Printer.IsJSON() {
			return cli.Printer.PrintJSON(result)
		}
		cli.Printer.PrintLine(fmt.Sprintf("Renamed pages in Design version %d (%s).", result.Version.Version, result.Outcome))
		return nil
	}}
	rename.Flags().StringArrayVar(&pages, "page", nil, "page-id=title (repeatable)")
	group.AddCommand(list, rename)
	return group
}
