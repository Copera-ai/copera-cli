package commands

import (
	"cmp"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/copera/copera-cli/internal/agentfile"
	"github.com/copera/copera-cli/internal/api"
	"github.com/spf13/cobra"
)

const agentRestoreNoKey = "Restored without a key. Any previously assigned key was dropped."

func addAgentBrainCommands(parent *cobra.Command, cli *CLI) {
	brain := &cobra.Command{Use: "brain", Short: "Inspect the agent's brain and change its settings"}
	memory := &cobra.Command{Use: "memory", Short: "Manage long-term memories"}
	skills := &cobra.Command{Use: "skills", Short: "Manage skills and their versions"}
	traits := &cobra.Command{Use: "traits", Short: "Manage personality traits"}
	knowledge := &cobra.Command{Use: "knowledge", Short: "Manage knowledge sources"}
	parent.AddCommand(brain, memory, skills, traits, knowledge)

	var hour int
	var ask bool
	set := agentCommand(cli, "set <agent>", "Change brain settings", 1, func(cmd *cobra.Command, c *api.Client, args []string) error {
		var patch api.AgentBrainSettingsPatch
		if cmd.Flags().Changed("dream-hour") {
			if hour < 0 || hour > 23 {
				return agentUsage(cli, fmt.Errorf("--dream-hour must be 0–23"))
			}
			patch.DreamHour = &hour
		}
		if cmd.Flags().Changed("ask-before-new-skills") {
			patch.AskBeforeNewSkills = &ask
		}
		if patch.DreamHour == nil && patch.AskBeforeNewSkills == nil {
			return agentUsage(cli, fmt.Errorf("pass --dream-hour or --ask-before-new-skills"))
		}
		out, err := c.SetAgentBrain(cmd.Context(), args[0], patch)
		return agentResult(cli, out, err)
	})
	set.Flags().IntVar(&hour, "dream-hour", 0, "Hour for dreaming (0–23)")
	set.Flags().BoolVar(&ask, "ask-before-new-skills", false, "Ask before learning new skills")
	brain.AddCommand(set, agentCommand(cli, "get <agent>", "Show counts, settings and limits", 1, func(cmd *cobra.Command, c *api.Client, args []string) error {
		out, err := c.AgentBrain(cmd.Context(), args[0])
		return agentResult(cli, out, err)
	}))

	for group, part := range map[*cobra.Command]string{memory: "LONG", skills: "SKILLS", traits: "PERSONALITY"} {
		group.AddCommand(agentCommand(cli, "list <agent>", "List brain items", 1, func(cmd *cobra.Command, c *api.Client, args []string) error {
			out, err := c.AgentBrainItems(cmd.Context(), args[0], part)
			return agentResult(cli, out, err)
		}))
	}
	for use, argc := range map[string]int{"add <agent>": 1, "update <agent> <id>": 2} {
		memory.AddCommand(agentMemoryWriteCmd(cli, use, argc))
		skills.AddCommand(agentSkillWriteCmd(cli, use, argc))
		traits.AddCommand(agentTraitWriteCmd(cli, use, argc))
		knowledge.AddCommand(agentKnowledgeWriteCmd(cli, use, argc))
	}

	memory.AddCommand(
		agentCommand(cli, "remove <agent> <id>", "Forget a memory", 2, func(cmd *cobra.Command, c *api.Client, args []string) error {
			out, err := c.RemoveAgentMemory(cmd.Context(), args[0], args[1])
			return agentResult(cli, out, err)
		}),
		agentCommand(cli, "restore <agent> <id>", "Restore a forgotten memory", 2, func(cmd *cobra.Command, c *api.Client, args []string) error {
			out, err := c.RestoreAgentMemory(cmd.Context(), args[0], args[1])
			return agentResult(cli, out, err)
		}),
	)
	traits.AddCommand(agentCommand(cli, "remove <agent> <id>", "Remove a trait", 2, func(cmd *cobra.Command, c *api.Client, args []string) error {
		out, err := c.RemoveAgentTrait(cmd.Context(), args[0], args[1])
		return agentResult(cli, out, err)
	}))
	var version int
	restore := agentCommand(cli, "restore <agent> <id>", "Restore a forgotten skill or an earlier version", 2, func(cmd *cobra.Command, c *api.Client, args []string) error {
		if cmd.Flags().Changed("version") {
			if version < 1 {
				return agentUsage(cli, fmt.Errorf("--version must be positive"))
			}
			out, err := c.RestoreAgentSkillVersion(cmd.Context(), args[0], args[1], version)
			return agentResult(cli, out, err)
		}
		out, err := c.RestoreAgentSkill(cmd.Context(), args[0], args[1])
		return agentResult(cli, out, err)
	})
	restore.Flags().IntVar(&version, "version", 0, "Restore this version")
	skills.AddCommand(restore,
		agentCommand(cli, "get <agent> <id>", "Read one skill", 2, func(cmd *cobra.Command, c *api.Client, args []string) error {
			// There is no single-skill read route.
			items, err := c.AgentBrainItems(cmd.Context(), args[0], "SKILLS")
			if err != nil {
				return agentError(cli, err)
			}
			for _, item := range items.Items {
				if item.ID == args[1] {
					return agentResult(cli, &item, nil)
				}
			}
			return agentError(cli, &api.APIError{StatusCode: http.StatusNotFound, Message: fmt.Sprintf("Skill %s not found", args[1])})
		}),
		agentCommand(cli, "remove <agent> <id>", "Forget a skill", 2, func(cmd *cobra.Command, c *api.Client, args []string) error {
			out, err := c.RemoveAgentSkill(cmd.Context(), args[0], args[1])
			return agentResult(cli, out, err)
		}),
		agentCommand(cli, "versions <agent> <id>", "List skill versions", 2, func(cmd *cobra.Command, c *api.Client, args []string) error {
			out, err := c.AgentSkillVersions(cmd.Context(), args[0], args[1])
			return agentResult(cli, out, err)
		}),
	)
	knowledge.AddCommand(
		agentCommand(cli, "list <agent>", "List knowledge sources", 1, func(cmd *cobra.Command, c *api.Client, args []string) error {
			out, err := c.AgentKnowledge(cmd.Context(), args[0], false)
			return agentResult(cli, out, err)
		}),
		agentCommand(cli, "remove <agent> <id>", "Remove a knowledge source", 2, func(cmd *cobra.Command, c *api.Client, args []string) error {
			out, err := c.RemoveAgentKnowledge(cmd.Context(), args[0], args[1])
			return agentResult(cli, out, err)
		}),
		agentCommand(cli, "refresh <agent> <id>", "Refresh a knowledge source", 2, func(cmd *cobra.Command, c *api.Client, args []string) error {
			out, err := c.RefreshAgentKnowledge(cmd.Context(), args[0], args[1])
			return agentResult(cli, out, err)
		}),
	)
}

func agentMemoryWriteCmd(cli *CLI, use string, argc int) *cobra.Command {
	edit := argc == 2
	var input api.AgentMemoryInput
	var file string
	cmd := agentCommand(cli, use, "Write a memory from Markdown or flags", argc, func(cmd *cobra.Command, c *api.Client, args []string) error {
		if cmd.Flags().Changed("title") || cmd.Flags().Changed("body") {
			if cmd.Flags().Changed("file") {
				return agentUsage(cli, fmt.Errorf("use either --file or --title and --body"))
			}
			if !edit && !cmd.Flags().Changed("body") {
				data, err := readAgentFile(cli, "")
				if err != nil {
					return agentUsage(cli, err)
				}
				input.Body = string(data)
			}
		} else {
			data, err := readAgentFile(cli, file)
			if err != nil {
				return agentUsage(cli, err)
			}
			m, err := agentfile.ParseMemory(data)
			if err != nil {
				return agentUsage(cli, err)
			}
			input.Title, input.Body = m.Title, m.Body
			if !edit {
				input.Key = cmp.Or(input.Key, m.Key)
			}
		}
		if edit {
			if input.Title == "" && input.Body == "" {
				return agentUsage(cli, fmt.Errorf("pass --title or --body"))
			}
			out, err := c.UpdateAgentMemory(cmd.Context(), args[0], args[1], api.AgentMemoryPatch{Title: input.Title, Body: input.Body})
			return agentResult(cli, out, err)
		}
		if input.Title == "" || input.Body == "" {
			return agentUsage(cli, fmt.Errorf("pass --title and --body"))
		}
		out, err := c.AddAgentMemory(cmd.Context(), args[0], input)
		return agentResult(cli, out, err)
	})
	cmd.Flags().StringVarP(&file, "file", "f", "", "Memory Markdown file (default stdin)")
	cmd.Flags().StringVar(&input.Title, "title", "", "Memory title")
	cmd.Flags().StringVar(&input.Body, "body", "", "Memory body")
	if !edit {
		cmd.Flags().StringVar(&input.Key, "key", "", "Stable memory key")
	}
	return cmd
}

func agentSkillWriteCmd(cli *CLI, use string, argc int) *cobra.Command {
	edit := argc == 2
	var file, key string
	cmd := agentCommand(cli, use, "Write a skill from Markdown", argc, func(cmd *cobra.Command, c *api.Client, args []string) error {
		data, err := readAgentFile(cli, file)
		if err != nil {
			return agentUsage(cli, err)
		}
		s, err := agentfile.ParseSkill(data)
		if err != nil {
			return agentUsage(cli, err)
		}
		input := api.AgentSkillInput{Name: s.Name, When: s.When, Steps: s.Steps}
		if s.Notes != "" {
			input.Notes = &s.Notes
		}
		if edit {
			patch := api.AgentSkillPatch{Name: input.Name, When: input.When, Steps: input.Steps, Notes: input.Notes}
			out, err := c.UpdateAgentSkill(cmd.Context(), args[0], args[1], patch)
			return agentResult(cli, out, err)
		}
		input.Key = cmp.Or(key, s.Key)
		out, err := c.AddAgentSkill(cmd.Context(), args[0], input)
		return agentResult(cli, out, err)
	})
	cmd.Flags().StringVarP(&file, "file", "f", "", "Skill Markdown file (default stdin)")
	if !edit {
		cmd.Flags().StringVar(&key, "key", "", "Stable skill key")
	}
	return cmd
}

func agentTraitWriteCmd(cli *CLI, use string, argc int) *cobra.Command {
	edit := argc == 2
	var input api.AgentTraitInput
	cmd := agentCommand(cli, use, "Write a personality trait", argc, func(cmd *cobra.Command, c *api.Client, args []string) error {
		if !cmd.Flags().Changed("text") && (!edit || input.Title == "") {
			data, err := readAgentFile(cli, "")
			if err != nil {
				return agentUsage(cli, err)
			}
			input.Text = string(data)
		}
		if edit {
			if input.Title == "" && input.Text == "" {
				return agentUsage(cli, fmt.Errorf("pass --title or --text"))
			}
			out, err := c.UpdateAgentTrait(cmd.Context(), args[0], args[1], api.AgentTraitPatch(input))
			return agentResult(cli, out, err)
		}
		if input.Title == "" || input.Text == "" {
			return agentUsage(cli, fmt.Errorf("pass --title and --text"))
		}
		out, err := c.AddAgentTrait(cmd.Context(), args[0], input)
		return agentResult(cli, out, err)
	})
	cmd.Flags().StringVar(&input.Title, "title", "", "Trait title")
	cmd.Flags().StringVar(&input.Text, "text", "", "Trait text (default stdin)")
	return cmd
}

func agentKnowledgeWriteCmd(cli *CLI, use string, argc int) *cobra.Command {
	edit := argc == 2
	var item api.AgentKnowledgeItem
	var file, audience string
	var text bool
	cmd := agentCommand(cli, use, "Write a knowledge source", argc, func(cmd *cobra.Command, c *api.Client, args []string) error {
		if !edit && audience != "team" && audience != "customers" {
			return agentUsage(cli, fmt.Errorf("--audience must be team or customers"))
		}
		if file != "" && !text {
			return agentUsage(cli, fmt.Errorf("use --text with --file"))
		}
		for _, flag := range []string{"fact", "text", "doc", "drive-file", "board", "url"} {
			if cmd.Flags().Changed(flag) && (flag != "text" || text) {
				if item.Kind != "" {
					return agentUsage(cli, fmt.Errorf("choose one knowledge source"))
				}
				item.Kind = strings.ReplaceAll(flag, "-", "_")
			}
		}
		if text {
			if !edit && item.Title == "" {
				if file == "" || file == "-" {
					return agentUsage(cli, fmt.Errorf("pass --title when adding text from stdin"))
				}
				item.Title = strings.TrimSuffix(filepath.Base(file), filepath.Ext(file))
			}
			data, err := readAgentFile(cli, file)
			if err != nil {
				return agentUsage(cli, err)
			}
			item.Text = string(data)
		}
		if edit {
			if item.Title == "" && item.Text == "" {
				return agentUsage(cli, fmt.Errorf("supply --title, --fact or --text"))
			}
			patch := api.AgentKnowledgePatch{Title: item.Title, Text: item.Text}
			out, err := c.UpdateAgentKnowledge(cmd.Context(), args[0], args[1], patch)
			return agentResult(cli, out, err)
		}
		if item.Kind == "" {
			return agentUsage(cli, fmt.Errorf("supply --fact, --text, --doc, --drive-file, --board or --url"))
		}
		if (item.Kind == "board") != (len(item.TableIDs) > 0) || len(item.TableIDs) > 20 {
			return agentUsage(cli, fmt.Errorf("use --board with 1–20 --table values"))
		}
		if item.Kind == "doc" && item.Title != "" {
			return agentUsage(cli, fmt.Errorf("--doc cannot be combined with --title"))
		}
		input := api.AgentKnowledgeInput{Audience: audience, Items: []api.AgentKnowledgeItem{item}}
		out, err := c.AddAgentKnowledge(cmd.Context(), args[0], input)
		return agentResult(cli, out, err)
	})
	cmd.Flags().StringVar(&item.Title, "title", "", "Source title (defaults to the file name when adding text)")
	cmd.Flags().StringVar(&item.Text, "fact", "", "Fact to remember")
	cmd.Flags().BoolVar(&text, "text", false, "Read text from a file or stdin")
	cmd.Flags().StringVarP(&file, "file", "f", "", "File for --text (default stdin)")
	if !edit {
		cmd.Flags().StringVar(&audience, "audience", "team", "Knowledge audience (team or customers)")
		cmd.Flags().StringVar(&item.Key, "key", "", "Stable source key")
		cmd.Flags().StringVar(&item.DocumentID, "doc", "", "Document ID")
		cmd.Flags().StringVar(&item.DriveContentID, "drive-file", "", "Drive file ID")
		cmd.Flags().StringVar(&item.BoardID, "board", "", "Board ID")
		cmd.Flags().StringArrayVar(&item.TableIDs, "table", nil, "Table ID (repeat for each table)")
		cmd.Flags().StringVar(&item.URL, "url", "", "Source URL")
	}
	return cmd
}
