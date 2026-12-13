package commands

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/copera/copera-cli/internal/api"
	"github.com/spf13/cobra"
)

// Source pins refer to whole projects. They are separate from a brand package
// installation, which has its own server-managed refresh semantics.
type sourcePin struct {
	Revision int    `json:"revision"`
	Version  string `json:"sourceVersionId"`
}
type linkedConsumer struct {
	Design string `json:"designId"`
	sourcePin
}
type pendingFork struct {
	sourcePin
	Input api.ArtifactForkInput `json:"input"`
}
type linkedRegistry struct {
	Schema    int              `json:"schemaVersion"`
	Workspace string           `json:"workspaceId"`
	System    string           `json:"systemId"`
	Source    string           `json:"sourceArtifactId"`
	Consumers []linkedConsumer `json:"consumers"`
	Pending   *pendingFork     `json:"pendingFork,omitempty"`
}

func systemSource(s *api.ArtifactDesignSystem) (source, version string) {
	_ = json.Unmarshal(s.SourceArtifactID, &source)
	_ = json.Unmarshal(s.SourceVersionID, &version)
	return
}
func matchesSystemSource(s *api.ArtifactDesignSystem, source, version string) bool {
	id, v := systemSource(s)
	return id == source && v == version
}

func linkedSource(ctx context.Context, client *api.Client, id string, expected int) (linkedRegistry, sourcePin, error) {
	var reg linkedRegistry
	var pin sourcePin
	s, err := client.ArtifactDesignSystem(ctx, id)
	if err != nil {
		return reg, pin, err
	}
	source, version := systemSource(s)
	if s.ID != id || !s.Available || s.Revision < 1 || !validSystemHex(source, 24) || !validSystemHex(version, 24) {
		return reg, pin, fmt.Errorf("this system needs an available, version-pinned source Design")
	}
	if expected != 0 && s.Revision != expected {
		return reg, pin, &api.APIError{StatusCode: 409, Message: fmt.Sprintf("expected system revision %d, found %d", expected, s.Revision), CurrentRevision: s.Revision}
	}
	workspace, err := client.WorkspaceInfo(ctx)
	if err != nil {
		return reg, pin, err
	}
	if !validSystemHex(workspace.ID, 24) {
		return reg, pin, fmt.Errorf("invalid workspace ID")
	}
	return linkedRegistry{Schema: 1, Workspace: workspace.ID, System: id, Source: source, Consumers: []linkedConsumer{}}, sourcePin{s.Revision, version}, nil
}

// Serialize writers, including the entire read/merge/push sequence. A dry run
// only reads the last atomically replaced JSON file and never takes a lock.
func openLinkedRegistry(filename string, reg *linkedRegistry, create, write bool) (func(), error) {
	release := func() {}
	if write {
		lock := filename + ".lock"
		f, err := os.OpenFile(lock, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return nil, fmt.Errorf("cannot lock registry: %w", err)
		}
		_ = f.Close()
		release = func() { _ = os.Remove(lock) }
	}
	err := loadLinkedRegistry(filename, reg)
	if err == nil || create && errors.Is(err, fs.ErrNotExist) {
		return release, nil
	}
	release()
	return nil, err
}

const linkedRegistryLimit = 1 << 20

func loadLinkedRegistry(filename string, reg *linkedRegistry) error {
	data, err := readSystemExchangeFile(filename, linkedRegistryLimit)
	if err != nil {
		return err
	}
	var current linkedRegistry
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if d.Decode(&current) != nil || d.Decode(new(any)) != io.EOF || current.Schema != 1 || current.Workspace != reg.Workspace || current.Source != reg.Source || current.System != reg.System || current.Consumers == nil {
		return fmt.Errorf("invalid registry or different workspace, system or source")
	}
	seen := map[string]bool{reg.Source: true}
	for _, entry := range current.Consumers {
		if !validSystemHex(entry.Design, 24) || seen[entry.Design] || !validSystemHex(entry.Version, 24) || entry.Revision < 1 {
			return fmt.Errorf("invalid or duplicate registry consumer")
		}
		seen[entry.Design] = true
	}
	if p := current.Pending; p != nil && (p.Revision < 1 || !validSystemHex(p.Version, 24) || p.Version != p.Input.VersionID || !validSystemHex(p.Input.IdempotencyKey, 64) || p.Input.Plain || p.Input.Tool == "") {
		return fmt.Errorf("invalid pending fork")
	}
	*reg = current
	return nil
}

func (reg *linkedRegistry) save(filename string) error {
	data, err := json.MarshalIndent(reg, "", "  ")
	if err != nil {
		return err
	}
	if len(data)+1 > linkedRegistryLimit {
		return fmt.Errorf("registry exceeds 1 MiB")
	}
	root, err := openDesignDir(filepath.Dir(filename), false)
	if err != nil {
		return err
	}
	defer root.Close()
	mode := fs.FileMode(0600)
	return writeDesignContentWithMode(root, filepath.Base(filename), designFile{Data: append(data, '\n')}, &mode)
}

func newDesignSystemForkCmd(cli *CLI) *cobra.Command {
	var filename, title string
	var expected int
	cmd := &cobra.Command{
		Use: "fork <system>", Short: "Fork the complete pinned Design privately and record a local rollout opt-in", Args: systemArgs(cli, cobra.ExactArgs(1)),
		RunE: func(cmd *cobra.Command, args []string) error {
			id := args[0]
			title := strings.TrimSpace(title)
			if err := systemID(id); err != nil {
				return systemUsage(cli, err)
			}
			if strings.TrimSpace(filename) == "" || cmd.Flags().Changed("expected-revision") && expected < 1 {
				return systemUsage(cli, fmt.Errorf("provide --registry PATH and a positive revision if specified"))
			}
			if cmd.Flags().Changed("title") && (title == "" || !utf8.ValidString(title) || utf8.RuneCountInString(title) > 240) {
				return systemUsage(cli, fmt.Errorf("title must have 1 to 240 characters"))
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
			release, err := openLinkedRegistry(filename, &reg, true, true)
			if err != nil {
				return designError(cli, err)
			}
			defer release()
			if reg.Pending == nil {
				input := api.ArtifactForkInput{VersionID: pin.Version, Title: title, Tool: designTool()}
				input.IdempotencyKey, err = designPushKey(rand.Text()+id, input)
				if err != nil {
					return designError(cli, err)
				}
				reg.Pending = &pendingFork{pin, input}
				if err := reg.save(filename); err != nil {
					return designError(cli, err)
				}
			} else if reg.Pending.Input.Title != title || reg.Pending.sourcePin != pin {
				return systemConflict(cli, "unfinished fork in registry; reconcile it before starting another")
			}
			fork, err := client.ArtifactFork(ctx, reg.Source, reg.Pending.Input)
			if err != nil {
				return systemAPIError(cli, err)
			}
			if !validSystemHex(fork.ID, 24) || fork.ID == reg.Source || !validSystemHex(fork.CurrentDraftVersionID, 24) {
				return systemConflict(cli, "server did not return a new private Design and draft version")
			}
			for _, entry := range reg.Consumers {
				if entry.Design == fork.ID {
					return systemConflict(cli, "server returned an already linked Design")
				}
			}
			reg.Pending = nil
			reg.Consumers = append(reg.Consumers, linkedConsumer{fork.ID, pin})
			if err := reg.save(filename); err != nil {
				return designError(cli, fmt.Errorf("forked %s; retry the same command to finish registry update: %w", fork.ID, err))
			}
			if cli.Printer.IsJSON() {
				return cli.Printer.PrintJSON(struct {
					*api.ArtifactForkResult
					System string `json:"systemId"`
					Source string `json:"sourceArtifactId"`
					sourcePin
				}{fork, id, reg.Source, pin})
			}
			cli.Printer.PrintLine(fmt.Sprintf("Forked %s (%s) from system %s revision %d", fork.Title, fork.ID, id, pin.Revision))
			return nil
		}}
	cmd.Flags().StringVar(&filename, "registry", "", "Local JSON registry for this system (required, created on first fork)")
	cmd.Flags().IntVar(&expected, "expected-revision", 0, "Refuse any other saved revision")
	cmd.Flags().StringVar(&title, "title", "", "Name for the private Design")
	return cmd
}
