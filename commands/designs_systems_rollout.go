package commands

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"

	"github.com/copera/copera-cli/internal/api"
	"github.com/spf13/cobra"
)

type linkedResult struct {
	Design       string         `json:"designId"`
	Installed    int            `json:"installedRevision"`
	Base         string         `json:"installedSourceVersionId"`
	Head         string         `json:"draftVersionId,omitempty"`
	HeadRevision int            `json:"headRevision,omitempty"`
	Status       string         `json:"status"`
	Changes      []linkedChange `json:"changes,omitempty"`
	Local        []string       `json:"localChanges,omitempty"`
	Conflicts    []string       `json:"conflicts,omitempty"`
	Error        string         `json:"error,omitempty"`
	Result       string         `json:"resultVersionId,omitempty"`
	BuildState   string         `json:"buildState,omitempty"`
}
type linkedChange struct {
	Path   string `json:"path"`
	Area   string `json:"area"`
	Action string `json:"action"`
}
type rolloutReport struct {
	System string `json:"systemId"`
	Source string `json:"sourceArtifactId"`
	sourcePin
	DryRun    bool           `json:"dryRun"`
	Consumers []linkedResult `json:"consumers"`
}

func newDesignSystemRolloutCmd(cli *CLI) *cobra.Command {
	var filename string
	var ids []string
	var expected int
	var apply, all bool
	cmd := &cobra.Command{
		Use: "rollout <system>", Short: "Preview linked source drift or apply a revision to selected private drafts", Args: systemArgs(cli, cobra.ExactArgs(1)),
		RunE: func(cmd *cobra.Command, args []string) error {
			id := args[0]
			if err := systemID(id); err != nil {
				return systemUsage(cli, err)
			}
			if strings.TrimSpace(filename) == "" || all && len(ids) > 0 || cmd.Flags().Changed("expected-revision") && expected < 1 || apply && (expected < 1 || !all && len(ids) == 0) {
				return systemUsage(cli, fmt.Errorf("provide --registry PATH; --apply requires --expected-revision N and either --all or one or more --design ID"))
			}
			selected := map[string]bool{}
			for _, value := range ids {
				design, err := designID(value)
				if err != nil {
					return systemUsage(cli, err)
				}
				selected[design] = true
			}
			client, _, err := requireAPIClient(cli)
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			reg, pin, err := linkedSource(ctx, client, id, expected)
			if err != nil {
				return systemAPIError(cli, err)
			}
			release, err := openLinkedRegistry(filename, &reg, false, apply)
			if err != nil {
				return designError(cli, err)
			}
			defer release()
			for design := range selected {
				if !slices.ContainsFunc(reg.Consumers, func(c linkedConsumer) bool { return c.Design == design }) {
					return systemConflict(cli, "Design is not opted in: "+design)
				}
			}
			target, err := readLinkedVersion(ctx, client, reg.Source, pin.Version)
			if err != nil {
				return systemAPIError(cli, err)
			}
			report := rolloutReport{id, reg.Source, pin, !apply, []linkedResult{}}
			failed := false
			// Keep only the target and most recent base in memory across consumers.
			var base *linkedVersion
			for i, entry := range reg.Consumers {
				if len(selected) > 0 && !selected[entry.Design] {
					continue
				}
				row := linkedResult{Design: entry.Design, Installed: entry.Revision, Base: entry.Version, Status: "failed"}
				err := rolloutOne(ctx, client, &reg, pin, target, &base, entry, &row, apply)
				if err == nil && apply && row.Status != "current" {
					reg.Consumers[i].sourcePin = pin
					if err = reg.save(filename); err != nil {
						reg.Consumers[i] = entry
						row.Status = "registry_error"
						err = fmt.Errorf("retry to record the confirmed draft: %w", err)
					}
				}
				if err != nil {
					var apiErr *api.APIError
					if errors.As(err, &apiErr) && apiErr.StatusCode == 409 {
						row.Status = "conflict"
					}
					row.Error = err.Error()
					failed = true
				}
				report.Consumers = append(report.Consumers, row)
			}
			if cli.Printer.IsJSON() {
				if err := cli.Printer.PrintJSON(report); err != nil {
					return err
				}
			} else {
				cli.Printer.PrintLine(fmt.Sprintf("System %s revision %d, dry run: %t", id, pin.Revision, !apply))
				for _, row := range report.Consumers {
					cli.Printer.PrintLine(fmt.Sprintf("%s  revision %d  %s  %s", row.Design, row.Installed, row.Status, row.Error))
					for _, change := range row.Changes {
						cli.Printer.PrintLine(fmt.Sprintf("  %s %s %s", change.Action, change.Area, change.Path))
					}
				}
			}
			if failed {
				return systemConflict(cli, "one or more linked Designs require attention; inspect consumers before retrying")
			}
			return nil
		}}
	cmd.Flags().StringVar(&filename, "registry", "", "Local registry created by systems fork (required)")
	cmd.Flags().StringArrayVar(&ids, "design", nil, "Select an opted-in Design ID (repeatable)")
	cmd.Flags().BoolVar(&all, "all", false, "Select all registered Designs (default for previews)")
	cmd.Flags().BoolVar(&apply, "apply", false, "Push nonconflicting draft changes and record successful upgrades")
	cmd.Flags().IntVar(&expected, "expected-revision", 0, "Approved system revision (required with --apply)")
	return cmd
}

type linkedVersion struct {
	version *api.ArtifactVersion
	files   map[string]api.ArtifactFileRef
	data    map[string][]byte
	size    int64
}

const (
	linkedFileCount  = 256
	linkedTotalBytes = 5 << 20
)

func readLinkedVersion(ctx context.Context, c *api.Client, id, version string) (*linkedVersion, error) {
	v, err := c.ArtifactVersionGet(ctx, id, version)
	if err != nil {
		return nil, err
	}
	return indexLinkedVersion(v, id, version)
}
func indexLinkedVersion(v *api.ArtifactVersion, id, version string) (*linkedVersion, error) {
	if v.ID != version || v.ArtifactID != id || !validSystemHex(version, 24) || len(v.Files) == 0 || len(v.Files) > linkedFileCount || v.Entrypoint == "" || v.Runtime == "" || v.AuthoringManifest.SchemaVersion != 1 {
		return nil, fmt.Errorf("missing, unsupported or mismatched version inventory for %s", id)
	}
	if err := validateRemoteDesignVersion(v); err != nil {
		return nil, err
	}
	result := &linkedVersion{version: v, files: map[string]api.ArtifactFileRef{}, data: map[string][]byte{}}
	for _, f := range v.Files {
		result.size += f.UTF8Bytes
		if f.AgentConfig || f.MediaType == "" || !validSystemHex(f.ContentDigest, 64) || f.UTF8Bytes < 0 || f.UTF8Bytes > designSourceFileLimit || result.size > linkedTotalBytes {
			return nil, fmt.Errorf("invalid or oversized file inventory at %q", f.Path)
		}
		result.files[f.Path] = f
	}
	return result, nil
}

// Verify every slice against the immutable file inventory before merging.
// Never accept a redacted projection, an unexpected cursor or extra bytes.
func (v *linkedVersion) read(ctx context.Context, c *api.Client, name string) ([]byte, error) {
	if b, ok := v.data[name]; ok {
		return b, nil
	}
	f := v.files[name]
	var data []byte
	opts := api.ArtifactSourceOpts{}
	for range 256 {
		page, err := c.ArtifactSource(ctx, v.version.ArtifactID, v.version.ID, name, opts)
		if err != nil {
			return nil, err
		}
		if page.ArtifactID != v.version.ArtifactID || page.VersionID != v.version.ID || page.Path != name || page.StartOffset != int64(len(data)) || page.EndOffset != int64(len(data)+len(page.Text)) || page.EndOffset > f.UTF8Bytes || !page.EOF && page.Text == "" {
			return nil, fmt.Errorf("invalid source slice for %q", name)
		}
		data = append(data, page.Text...)
		if page.EOF {
			if int64(len(data)) != f.UTF8Bytes || sha256Hex(data) != f.ContentDigest {
				return nil, fmt.Errorf("source digest mismatch for %q", name)
			}
			v.data[name] = data
			return data, nil
		}
		opts = api.ArtifactSourceOpts{StartOffset: page.EndOffset}
		if page.NextCursor != nil && *page.NextCursor != "" {
			opts = api.ArtifactSourceOpts{Cursor: *page.NextCursor}
		}
	}
	return nil, fmt.Errorf("source slice limit exceeded for %q", name)
}

// Binary copies are assigned fresh IDs on the server for each private fork.
// The path, content digest and metadata must still match the pinned source.
func linkedStructure(m api.ArtifactManifest) api.ArtifactManifest {
	m.SharedDesign.Digest = ""
	m.Assets = slices.Clone(m.Assets)
	for i := range m.Assets {
		m.Assets[i].ID = ""
	}
	return m
}

func sameLinkedStructure(a, b *api.ArtifactVersion) bool {
	x, y := linkedStructure(a.AuthoringManifest), linkedStructure(b.AuthoringManifest)
	return a.Runtime == b.Runtime && a.Entrypoint == b.Entrypoint && reflect.DeepEqual(x, y) &&
		reflect.DeepEqual(a.ProjectCapabilities, b.ProjectCapabilities) && reflect.DeepEqual(a.MemberRuntimeDeclarations, b.MemberRuntimeDeclarations)
}

func rolloutOne(ctx context.Context, c *api.Client, reg *linkedRegistry, pin sourcePin, target *linkedVersion, cache **linkedVersion, entry linkedConsumer, row *linkedResult, apply bool) error {
	head, err := c.ArtifactGet(ctx, entry.Design)
	if err != nil {
		return err
	}
	if head.ID != entry.Design || head.HeadRevision < 1 || !head.CanEdit {
		return fmt.Errorf("missing editable draft for %s", entry.Design)
	}
	row.Head, row.HeadRevision = head.CurrentDraftVersionID, head.HeadRevision
	local, err := indexLinkedVersion(&head.CurrentVersion, entry.Design, row.Head)
	if err != nil {
		return err
	}
	if entry.Revision > pin.Revision || entry.Revision == pin.Revision && entry.Version != pin.Version {
		return fmt.Errorf("registry disagrees with the saved revision")
	}
	base := target
	if entry.Version != pin.Version {
		if *cache == nil || (*cache).version.ID != entry.Version {
			*cache, err = readLinkedVersion(ctx, c, reg.Source, entry.Version)
			if err != nil {
				return err
			}
		}
		base = *cache
	}
	for name, b := range base.files {
		if local.files[name] != b {
			row.Local = append(row.Local, name)
		}
	}
	for name := range local.files {
		if _, ok := base.files[name]; !ok {
			row.Local = append(row.Local, name)
		}
	}
	slices.Sort(row.Local)
	if entry.sourcePin == pin {
		row.Status = "current"
		return nil
	}
	if entry.Version == pin.Version || !sameLinkedStructure(base.version, target.version) || !sameLinkedStructure(base.version, local.version) {
		row.Status = "unsupported"
		return fmt.Errorf("package-only revision or structural source change requires manual review")
	}
	files, err := linkedPatch(ctx, c, base, local, target, row)
	if err != nil {
		return err
	}
	row.Status = "ready"
	if len(files) == 0 {
		row.Status = "already_merged"
		row.Result = row.Head
	}
	if !apply {
		return nil
	}
	row.Status = "failed"
	// Approval names an exact pin, even if the batch spans several minutes.
	current, err := c.ArtifactDesignSystem(ctx, reg.System)
	if err != nil {
		return err
	}
	if current.ID != reg.System || !current.Available || current.Revision != pin.Revision || !matchesSystemSource(current, reg.Source, pin.Version) {
		row.Status = "conflict"
		return fmt.Errorf("saved system changed during rollout")
	}
	if len(files) == 0 {
		// No push means no server-side head guard. Recheck the observed draft
		// before marking an already-merged revision as installed locally.
		check, err := c.ArtifactGet(ctx, entry.Design)
		if err != nil {
			return err
		}
		if check.ID != entry.Design || !check.CanEdit || check.CurrentDraftVersionID != row.Head || check.HeadRevision != row.HeadRevision {
			row.Status = "conflict"
			return fmt.Errorf("draft changed during rollout")
		}
		row.Status = "already_merged"
		return nil
	}
	input := api.ArtifactPushInput{
		BaseVersionID: row.Head, ExpectedHeadRevision: row.HeadRevision, Tool: designTool(),
		ChangeSummary: fmt.Sprintf("Sync Design system %s revision %d", reg.System, pin.Revision), Files: files,
	}
	input.IdempotencyKey, err = designPushKey(entry.Design, input)
	if err != nil {
		return err
	}
	pushed, err := c.ArtifactPush(ctx, entry.Design, input)
	if err != nil {
		return err
	}
	if pushed.ArtifactID != entry.Design || pushed.Version.ArtifactID != entry.Design || !validSystemHex(pushed.Version.ID, 24) || pushed.Version.ID == row.Head || pushed.HeadRevision <= row.HeadRevision || (pushed.Outcome != "created" && pushed.Outcome != "replayed") {
		return fmt.Errorf("server did not confirm a new draft; check the head before retrying")
	}
	if pushed.Outcome == "replayed" {
		check, err := c.ArtifactGet(ctx, entry.Design)
		if err != nil {
			return err
		}
		if check.ID != entry.Design || !check.CanEdit || check.CurrentDraftVersionID != pushed.Version.ID || check.HeadRevision != pushed.HeadRevision {
			row.Status = "conflict"
			return fmt.Errorf("replayed push no longer matches the current draft")
		}
	}
	row.Status = "applied"
	row.Result = pushed.Version.ID
	row.BuildState = pushed.BuildState
	return nil
}

func changeArea(name string, shared api.ArtifactSharedDesign) string {
	switch name {
	case shared.GuidancePath, shared.TokensPath, shared.AssetsPath, "tokens.css", "tokens.json", "DESIGN.md":
		return "brand"
	case shared.ComponentsPath:
		return "component"
	}
	if strings.HasPrefix(name, "shared/brand/") {
		return "brand"
	}
	if strings.HasPrefix(name, "shared/") || strings.HasPrefix(name, "components/") {
		return "component"
	}
	return "screen"
}

func linkedPatch(ctx context.Context, c *api.Client, base, local, target *linkedVersion, row *linkedResult) ([]api.ArtifactContentFile, error) {
	for name := range base.files {
		if _, ok := target.files[name]; !ok {
			row.Status = "unsupported"
			return nil, fmt.Errorf("deletion of %q requires manual review", name)
		}
	}
	total := local.size
	count := len(local.files)
	var files []api.ArtifactContentFile
	candidate := *local.version
	candidate.Files = slices.Clone(candidate.Files)
	for _, name := range slices.Sorted(maps.Keys(target.files)) {
		next := target.files[name]
		prior, exists := base.files[name]
		if next == prior {
			continue
		}
		ours, present := local.files[name]
		change := linkedChange{name, changeArea(name, target.version.AuthoringManifest.SharedDesign), "update"}
		if !exists {
			change.Action = "add"
		}
		if ours == next {
			change.Action = "already_merged"
		}
		row.Changes = append(row.Changes, change)
		if ours == next {
			continue
		}
		if exists != present || exists && (prior.MediaType != next.MediaType || ours.MediaType != prior.MediaType) {
			row.Conflicts = append(row.Conflicts, name)
			continue
		}
		text, err := target.read(ctx, c, name)
		if err != nil {
			return nil, err
		}
		if !exists {
			count++
			candidate.Files = append(candidate.Files, next)
		} else if ours != prior {
			before, err := base.read(ctx, c, name)
			if err != nil {
				return nil, err
			}
			edited, err := local.read(ctx, c, name)
			if err != nil {
				return nil, err
			}
			// Bound the quadratic worst case of the line matcher on repeated lines.
			if bytes.Count(before, []byte("\n")) > 4096 || bytes.Count(edited, []byte("\n")) > 4096 || bytes.Count(text, []byte("\n")) > 4096 {
				row.Conflicts = append(row.Conflicts, name)
				continue
			}
			merged, ok := mergeDesignText(before, edited, text)
			if !ok {
				row.Conflicts = append(row.Conflicts, name)
				continue
			}
			if bytes.Equal(edited, merged) {
				row.Changes[len(row.Changes)-1].Action = "already_merged"
				continue
			}
			text = merged
			row.Changes[len(row.Changes)-1].Action = "merge"
		}
		total += int64(len(text)) - ours.UTF8Bytes
		if len(text) > designSourceFileLimit {
			return nil, fmt.Errorf("merged file %q exceeds 1 MiB", name)
		}
		files = append(files, api.ArtifactContentFile{Path: name, MediaType: next.MediaType, Content: string(text)})
	}
	if len(row.Conflicts) > 0 {
		row.Status = "conflict"
		return nil, fmt.Errorf("manual merge needed for %s", strings.Join(row.Conflicts, ", "))
	}
	if count > linkedFileCount || total > linkedTotalBytes {
		return nil, fmt.Errorf("merged project exceeds source limits")
	}
	if err := validateRemoteDesignVersion(&candidate); err != nil {
		return nil, err
	}
	return files, nil
}
