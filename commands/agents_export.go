package commands

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"

	"github.com/copera/copera-cli/internal/agentfile"
	"github.com/copera/copera-cli/internal/api"
	"github.com/spf13/cobra"
)

func newAgentExportCmd(cli *CLI) *cobra.Command {
	var dir string
	var learned, force bool
	cmd := agentCommand(cli, "export <agent>", "Write an agent blueprint to a folder", 1, func(cmd *cobra.Command, c *api.Client, args []string) error {
		if dir == "" {
			return agentUsage(cli, fmt.Errorf("supply an output folder with -o"))
		}
		if err := checkHandoffOutDir(cli, dir, force); err != nil {
			return err
		}
		ctx := cmd.Context()
		who, err := c.AgentWhoami(ctx)
		if err != nil {
			return agentError(cli, err)
		}
		state, err := readAgentState(ctx, c, args[0], who.UserID, nil, false)
		if err != nil {
			return agentError(cli, err)
		}
		members, err := state.exportMembers(ctx, c)
		if err != nil {
			return agentError(cli, err)
		}
		files, err := state.exportFiles(members, learned)
		if err != nil {
			return agentError(cli, err)
		}
		root, err := openDesignDir(dir, true)
		if err != nil {
			return agentUsage(cli, err)
		}
		defer root.Close()
		link := agentLink{Workspace: who.WorkspaceID, InstallID: args[0], Files: map[string]string{}}
		for _, name := range slices.Sorted(maps.Keys(files)) {
			data := files[name]
			if err := writeDesignContentWithMode(root, name, designFile{Data: data}, new(os.FileMode(0600))); err != nil {
				return agentError(cli, err)
			}
			link.Files[name] = sha256Hex(data)
		}
		if err := link.save(root); err != nil {
			return agentError(cli, err)
		}
		if cli.Printer.IsJSON() {
			return cli.Printer.PrintJSON(link)
		}
		cli.Printer.PrintLine(fmt.Sprintf("Exported %d files to %s", len(files), dir))
		return nil
	})
	cmd.Flags().StringVarP(&dir, "out", "o", "", "Output folder")
	cmd.Flags().BoolVar(&learned, "include-learned", false, "Include readable skills and memories written by the agent")
	cmd.Flags().BoolVar(&force, "force", false, "Write into a non-empty folder")
	return cmd
}

func (state agentState) exportMembers(ctx context.Context, c *api.Client) ([]agentFolderMember, error) {
	roles := map[string]string{}
	for _, member := range state.members.Members {
		if member.UserID != "" && !member.IsAgent && member.UserID != state.owner {
			roles[member.UserID] = strings.ToLower(member.Role)
		}
	}
	var members []agentFolderMember
	opts := api.MemberListOpts{Limit: 500}
	for len(roles) > 0 {
		page, err := c.WorkspaceMembers(ctx, opts)
		if err != nil {
			return nil, err
		}
		for _, person := range page.Members {
			if role, ok := roles[person.ID]; ok && person.Email != "" {
				members = append(members, agentFolderMember{person.Email, role})
				delete(roles, person.ID)
			}
		}
		opts.Offset += len(page.Members)
		if len(page.Members) == 0 || opts.Offset >= page.Total {
			break
		}
	}
	if len(roles) > 0 {
		return nil, fmt.Errorf("could not resolve email addresses for %d agent members", len(roles))
	}
	return members, nil
}

func (state agentState) exportFiles(members []agentFolderMember, learned bool) (map[string][]byte, error) {
	profile := state.profile
	m := agentManifest{SchemaVersion: 1, Name: profile.Name, Bot: profile.Avatar, Description: profile.Description, RoleLine: profile.RoleLine, Audience: strings.ToLower(profile.Audience), Members: members, SecretsNeeded: []string{}}
	s := &m.Settings
	s.Model = &state.model
	s.Speed = "standard"
	if state.speed.UltraFast {
		s.Speed = "ultra-fast"
	}
	s.Budget = &agentFolderBudget{Weekly: "none", OnLimit: "pause"}
	if state.budget.OnLimit == "ASK_ADMIN" {
		s.Budget.OnLimit = "ask-admin"
	}
	if points := state.budget.WeeklyBasisPoints; points != nil {
		s.Budget.Weekly = fmt.Sprintf("%g%%", float64(*points)/100)
	}
	s.Brain = &api.AgentBrainSettingsPatch{DreamHour: &state.brain.DreamHour, AskBeforeNewSkills: &state.brain.AskBeforeNewSkills}
	s.WorkingHours = agentHoursFromSummary(state.hours)
	s.Access = map[string]bool{}
	for area, enabled := range state.access {
		s.Access[strings.TrimPrefix(area, "access_")] = enabled
	}
	for _, trait := range state.traits {
		m.Traits = append(m.Traits, api.AgentTraitInput{Title: trait.Title, Text: trait.Text})
	}
	files := map[string][]byte{}
	if state.instructions.Instructions != nil {
		files["instructions.md"] = []byte(*state.instructions.Instructions)
	}
	filename := func(dir, key, title, id, ext string) string {
		stem := cmp.Or(key, agentFileStem(title))
		if strings.ContainsAny(stem, "/\\") {
			stem = agentFileStem(stem)
		}
		name := dir + "/" + stem + ext
		if _, exists := files[name]; exists {
			name = dir + "/" + stem + "-" + agentFileStem(id) + ext
		}
		return name
	}
	for _, item := range state.skills {
		if !learned && item.WrittenBy != "person" {
			continue
		}
		skill := agentfile.Skill{Name: cmp.Or(item.Name, item.Title), Key: item.Key, When: item.When, Steps: item.Steps}
		if item.Notes != nil {
			skill.Notes = *item.Notes
		}
		data, err := agentfile.WriteSkill(skill)
		if err != nil {
			return nil, err
		}
		files[filename("skills", item.Key, skill.Name, item.ID, ".md")] = data
	}
	for _, item := range state.memories {
		if !learned && item.WrittenBy != "person" {
			continue
		}
		data, err := agentfile.WriteMemory(agentfile.Memory{Title: item.Title, Key: item.Key, Body: item.Body})
		if err != nil {
			return nil, err
		}
		files[filename("memory", item.Key, item.Title, item.ID, ".md")] = data
	}
	customers := 0
	for _, item := range state.knowledge.Sources {
		if item.Audience == "customers" {
			customers++
		}
	}
	if customers > len(state.knowledge.Sources)/2 {
		m.Knowledge.Audience = "customers"
	}
	var facts strings.Builder
	for _, item := range state.knowledge.Sources {
		audience := item.Audience
		if audience == cmp.Or(m.Knowledge.Audience, "team") {
			audience = ""
		}
		switch item.Kind {
		case "fact":
			fmt.Fprintf(&facts, "## %s\n---\n", item.Title)
			if item.Key != "" {
				fmt.Fprintf(&facts, "key: %s\n", item.Key)
			}
			if audience != "" {
				fmt.Fprintf(&facts, "audience: %s\n", audience)
			}
			body := strings.ReplaceAll("\n"+item.Text, "\n## ", "\n\\## ")
			fmt.Fprintf(&facts, "pinned: %t\n---\n%s\n\n", item.Pinned != nil && *item.Pinned, body)
		case "text":
			data, err := agentfile.WriteKnowledgeText(agentfile.Memory{Title: item.Title, Key: item.Key, Body: item.Text}, audience)
			if err != nil {
				return nil, err
			}
			files[filename("knowledge/texts", item.Key, item.Title, item.ID, ".md")] = data
		case "doc", "drive_file", "board", "url":
			m.Knowledge.Links = append(m.Knowledge.Links, agentFolderLink{Key: item.Key, Kind: item.Kind, Audience: audience, ID: cmp.Or(item.DocumentID, item.DriveContentID, item.BoardID), URL: item.URL, TableIDs: item.TableIDs, ViewID: item.ViewID})
		}
	}
	if facts.Len() > 0 {
		files["knowledge/facts.md"] = []byte(facts.String())
	}
	for _, r := range state.routines {
		data, err := json.MarshalIndent(routineInput(r), "", "  ")
		if err != nil {
			return nil, err
		}
		files[filename("routines", "", r.Name, r.ID, ".json")] = append(data, '\n')
	}
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return nil, err
	}
	files["agent.json"] = append(data, '\n')
	return files, nil
}
