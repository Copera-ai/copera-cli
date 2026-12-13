package commands

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"net/http"
	"reflect"
	"slices"
	"strings"

	"github.com/copera/copera-cli/internal/api"
	"github.com/copera/copera-cli/internal/exitcodes"
	"github.com/spf13/cobra"
)

type agentChange struct {
	Section string `json:"section"`
	Action  string `json:"action"`
	File    string `json:"file"`
	run     func() error
}

type agentPlan struct {
	InstallID string        `json:"installId,omitempty"`
	Changes   []agentChange `json:"changes"`
	Todo      []string      `json:"todo"`
}

func (p *agentPlan) add(section, action, file string, run func() error) {
	p.Changes = append(p.Changes, agentChange{section, action, file, run})
}

func newAgentApplyCmd(cli *CLI) *cobra.Command {
	var dir, target string
	var dry, prune, yes bool
	cmd := agentCommand(cli, "apply", "Set up or update an agent from a folder", 0, func(cmd *cobra.Command, c *api.Client, _ []string) error {
		if dir == "" {
			return agentUsage(cli, fmt.Errorf("supply a folder with -f"))
		}
		root, err := openDesignDir(dir, false)
		if err != nil {
			return agentUsage(cli, err)
		}
		defer root.Close()
		folder, err := readAgentFolder(root)
		if err != nil {
			return agentUsage(cli, err)
		}
		ctx := cmd.Context()
		var link agentLink
		if target != "" {
			link.InstallID, err = resolveAgent(ctx, cli, c, target)
			if err != nil {
				return err
			}
		} else if data, err := readDesignFile(root, agentLinkFile); err == nil {
			if err := json.Unmarshal(data, &link); err != nil || link.Workspace == "" || link.InstallID == "" {
				return agentUsage(cli, fmt.Errorf("invalid %s", agentLinkFile))
			}
			if _, err := parsePublicObjectID(link.InstallID, "agent"); err != nil {
				return agentUsage(cli, err)
			}
		} else if !errors.Is(err, fs.ErrNotExist) {
			return agentUsage(cli, err)
		}
		who, err := c.AgentWhoami(ctx)
		if err != nil {
			return agentError(cli, err)
		}
		if link.Workspace != "" && link.Workspace != who.WorkspaceID {
			return agentUsage(cli, fmt.Errorf("%s belongs to another workspace", agentLinkFile))
		}
		link.Workspace = who.WorkspaceID
		plan := agentPlan{Changes: []agentChange{}, Todo: []string{}}
		m := folder.manifest
		profile := api.AgentProfileInput{Name: m.Name, Avatar: m.Bot, Description: m.Description, RoleLine: m.RoleLine}
		if link.InstallID == "" {
			if m.Bot == nil {
				return agentUsage(cli, fmt.Errorf("agent.json: bot is required to create an agent"))
			}
			plan.add("profile", "create", "agent.json", nil)
			if !dry {
				created, err := c.CreateAgent(ctx, api.AgentCreateInput{
					Name: m.Name, Avatar: *m.Bot, Description: m.Description, RoleLine: m.RoleLine,
					Audience: strings.ToUpper(m.Audience), RequestID: agentFolderRequestID(link.Workspace, m.Name),
				})
				if err != nil {
					return agentApplyError(cli, "agent.json", err)
				}
				link.InstallID = created.InstallID
				link.Files = map[string]string{}
				if err := link.save(root); err != nil {
					return agentError(cli, err)
				}
			}
		}
		id := link.InstallID
		plan.InstallID = id
		state, err := readAgentState(ctx, c, id, who.UserID, folder, prune)
		if err != nil {
			return agentError(cli, err)
		}
		if id != "" {
			if profile.Name == state.profile.Name {
				profile.Name = ""
			}
			if reflect.DeepEqual(profile.Avatar, state.profile.Avatar) {
				profile.Avatar = nil
			}
			if reflect.DeepEqual(profile.Description, state.profile.Description) ||
				(state.profile.Description == nil && profile.Description != nil && *profile.Description == "") {
				profile.Description = nil
			}
			if reflect.DeepEqual(profile.RoleLine, state.profile.RoleLine) {
				profile.RoleLine = nil
			}
			if profile != (api.AgentProfileInput{}) {
				plan.add("profile", "update", "agent.json", func() error { _, err := c.UpdateAgent(ctx, id, profile); return err })
			}
		}
		if folder.instructions != "" && (state.instructions.Instructions == nil || *state.instructions.Instructions != folder.instructions) {
			plan.add("instructions", "update", "instructions.md", func() error {
				_, err := c.SetAgentInstructions(ctx, id, api.AgentInstructionsInput{Instructions: folder.instructions, ExpectedVersion: &state.instructions.Version})
				return err
			})
		}
		plan.planItems(ctx, cli, c, folder, state, prune)
		if err := plan.planSettings(ctx, c, m.Settings, state, who.UserID); err != nil {
			return agentUsage(cli, fmt.Errorf("agent.json: %w", err))
		}
		if err := plan.planAdditions(ctx, cli, c, m, state, yes); err != nil {
			return err
		}
		if err := plan.planRoutines(ctx, c, folder, state); err != nil {
			return agentUsage(cli, err)
		}
		for _, name := range m.SecretsNeeded {
			plan.Todo = append(plan.Todo, "Seal "+name+" in the app.")
		}
		for _, name := range m.Omni {
			plan.Todo = append(plan.Todo, "Connect "+name+" in the app.")
		}
		if len(m.Omni) == 0 {
			plan.Todo = append(plan.Todo, "Connect any required apps in the app.")
		}
		if cli.Printer.IsJSON() {
			if err := cli.Printer.PrintJSON(plan); err != nil {
				return err
			}
		} else {
			if len(plan.Changes) == 0 {
				cli.Printer.PrintLine("No changes.")
			}
			for _, change := range plan.Changes {
				cli.Printer.PrintLine(fmt.Sprintf("- %s %s (%s)", change.Action, change.Section, change.File))
			}
		}
		if !dry {
			for _, change := range plan.Changes {
				if change.run == nil {
					continue
				}
				if err := change.run(); err != nil {
					if errors.Is(err, errAgentDeclined) {
						return nil
					}
					var exit *exitcodes.ExitError
					if errors.As(err, &exit) {
						return err
					}
					return agentApplyError(cli, change.File, err)
				}
			}
			link.Files = folder.files
			if err := link.save(root); err != nil {
				return agentError(cli, err)
			}
		}
		if !cli.Printer.IsJSON() {
			cli.Printer.PrintLine("To do")
			for _, task := range plan.Todo {
				cli.Printer.PrintLine("- " + task)
			}
		}
		return nil
	})
	cmd.Flags().StringVarP(&dir, "folder", "f", "", "Agent folder")
	cmd.Flags().StringVar(&target, "agent", "", "Existing agent name or ID")
	cmd.Flags().BoolVar(&dry, "dry-run", false, "Show the plan without making changes")
	cmd.Flags().BoolVar(&prune, "prune", false, "Remove absent keyed skills, memories and knowledge")
	cmd.Flags().BoolVar(&yes, "yes", false, "Confirm member and computer access")
	return cmd
}

func agentFolderRequestID(workspace, name string) string {
	sum := sha256.Sum256([]byte(workspace + "\x00" + name))
	sum[6] = sum[6]&0x0f | 0x40
	sum[8] = sum[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", sum[:4], sum[4:6], sum[6:8], sum[8:10], sum[10:16])
}

func agentApplyError(cli *CLI, file string, err error) error {
	var e *api.APIError
	if errors.As(err, &e) && e.StatusCode == http.StatusConflict {
		e.Message = file + ": " + e.Message + ". Review the file and run agents apply again."
	}
	return agentError(cli, err)
}

var errAgentDeclined = errors.New("access declined")

func (p *agentPlan) planAdditions(ctx context.Context, cli *CLI, c *api.Client, m agentManifest, state agentState, yes bool) error {
	id := p.InstallID
	existing := map[string]bool{state.owner: true}
	for _, member := range state.members.Members {
		existing[member.UserID] = true
	}
	var input api.AgentMembersInput
	for _, member := range m.Members {
		user, err := resolveAgentUser(ctx, cli, c, member.Email)
		if err != nil {
			return err
		}
		if existing[user] {
			continue
		}
		existing[user] = true
		person := api.AgentParticipant{UserID: user}
		input.Add = append(input.Add, person)
		if member.Role != "" {
			if member.Role != "admin" && member.Role != "member" {
				return agentUsage(cli, fmt.Errorf("agent.json: member role must be admin or member"))
			}
			input.Roles = append(input.Roles, api.AgentAssignment{AgentParticipant: person, Role: strings.ToUpper(member.Role)})
		}
	}
	if len(input.Add) > 0 {
		p.add("members", fmt.Sprintf("add %d", len(input.Add)), "agent.json", func() error {
			preview, err := c.PreviewAgentMembers(ctx, id, api.AgentMembersPreviewInput{Add: input.Add})
			if err != nil {
				return err
			}
			ok, err := confirmAgentReach(cli, preview, yes)
			if err != nil {
				return err
			}
			if !ok {
				return errAgentDeclined
			}
			input.AcknowledgedDiffHash = preview.DiffHash
			_, err = c.SetAgentMembers(ctx, id, input)
			return err
		})
	}
	joined := map[string]bool{}
	for _, computer := range state.computers {
		joined[computer.ComputeChannelID] = true
	}
	for _, computer := range m.Computers {
		if joined[computer] {
			continue
		}
		if _, err := parsePublicObjectID(computer, "computer"); err != nil {
			return agentUsage(cli, err)
		}
		joined[computer] = true
		p.add("computers", "add "+computer, "agent.json", func() error {
			available, err := c.AgentAvailableComputers(ctx, id)
			if err != nil {
				return err
			}
			for _, candidate := range available.Computers {
				if candidate.ComputeChannelID != computer {
					continue
				}
				msg := fmt.Sprintf("Allow this agent to work on computer %q (%s)?", candidate.Name, computer)
				if yes || !agentInteractive(cli) {
					fmt.Fprintln(cli.Printer.Err, msg)
				}
				ok, err := confirmAgentYes(cli, yes, msg)
				if err != nil {
					return err
				}
				if !ok {
					return errAgentDeclined
				}
				_, err = c.AddAgentComputer(ctx, id, computer, api.AgentComputerInput{Acknowledge: true})
				return err
			}
			return agentUsage(cli, fmt.Errorf("computer %s is unavailable", computer))
		})
	}
	return nil
}

func routineInput(r api.AgentRoutine) api.AgentRoutineInput {
	return api.AgentRoutineInput{Name: r.Name, Goal: r.Goal, ScheduleKind: r.Schedule.Kind, AgentScheduleFields: r.Schedule.AgentScheduleFields, AgentRoutineOptions: r.AgentRoutineOptions}
}

func (p *agentPlan) planRoutines(ctx context.Context, c *api.Client, f *agentFolder, state agentState) error {
	for _, file := range slices.Sorted(maps.Keys(f.routines)) {
		input := f.routines[file]
		index := slices.IndexFunc(state.routines, func(r api.AgentRoutine) bool { return r.Name == input.Name })
		if index < 0 {
			create, err := agentRoutineCreateInput(input)
			if err != nil {
				return fmt.Errorf("%s: %w", file, err)
			}
			p.add("routines", "create", file, func() error { _, err := c.CreateAgentRoutine(ctx, p.InstallID, create); return err })
			continue
		}
		r := state.routines[index]
		matches, err := agentRoutineMatches(r, input)
		if err != nil {
			return fmt.Errorf("%s: %w", file, err)
		}
		if !matches {
			p.add("routines", "update", file, func() error { _, err := c.UpdateAgentRoutine(ctx, p.InstallID, r.ID, input); return err })
		}
	}
	return nil
}

// A routine read includes defaults the creation file may omit. Overlay only
// the requested fields, including nested policy options, before comparing.
func agentRoutineMatches(r api.AgentRoutine, input api.AgentRoutineInput) (bool, error) {
	current := routineInput(r)
	if input.RunAt != nil && r.Trigger != nil {
		current.RunAt = r.Trigger.RunAt
	}
	if input.DeliverToChannelID != nil && r.Delivery != nil {
		current.DeliverToChannelID = r.Delivery.ChannelID
	}
	before, err := json.Marshal(current)
	if err != nil {
		return false, err
	}
	patch, err := json.Marshal(input)
	if err != nil {
		return false, err
	}
	if err := json.Unmarshal(patch, &current); err != nil {
		return false, err
	}
	after, err := json.Marshal(current)
	return bytes.Equal(before, after), err
}
