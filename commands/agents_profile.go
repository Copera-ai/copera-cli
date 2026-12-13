package commands

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/copera/copera-cli/internal/api"
	"github.com/spf13/cobra"
)

func addAgentProfileCommands(parent *cobra.Command, cli *CLI) {
	var search string
	list := agentCommand(cli, "list", "List agents you belong to", 0, func(cmd *cobra.Command, c *api.Client, args []string) error {
		page, err := c.Agents(cmd.Context(), search, "")
		return agentResult(cli, page, err)
	})
	list.Flags().StringVar(&search, "search", "", "Search agent names")

	var discard bool
	remove := agentCommand(cli, "delete <agent>", "Delete an agent", 1, func(cmd *cobra.Command, c *api.Client, args []string) error {
		result, err := c.DeleteAgent(cmd.Context(), args[0], discard)
		return agentResult(cli, result, err)
	})
	remove.Flags().BoolVar(&discard, "discard-secrets", false, "Also discard the agent's vault secrets")

	parent.AddCommand(list, remove, newAgentProfileCmd(cli, true), newAgentProfileCmd(cli, false),
		agentCommand(cli, "whoami", "Check your identity and permission to create agents", 0, func(cmd *cobra.Command, c *api.Client, args []string) error {
			result, err := c.AgentWhoami(cmd.Context())
			return agentResult(cli, result, err)
		}),
		agentCommand(cli, "get <agent>", "Show an agent's profile", 1, func(cmd *cobra.Command, c *api.Client, args []string) error {
			result, err := c.Agent(cmd.Context(), args[0])
			return agentResult(cli, result, err)
		}),
		agentCommand(cli, "pause <agent>", "Pause an agent", 1, func(cmd *cobra.Command, c *api.Client, args []string) error {
			result, err := c.PauseAgent(cmd.Context(), args[0])
			return agentResult(cli, result, err)
		}),
		agentCommand(cli, "resume <agent>", "Resume an agent", 1, func(cmd *cobra.Command, c *api.Client, args []string) error {
			result, err := c.ResumeAgent(cmd.Context(), args[0])
			return agentResult(cli, result, err)
		}),
	)
}

var agentRequestID = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
var agentBot = regexp.MustCompile(`^(visor|screen|lens|dome):(lilac|peach|mint|sky|sun|rose|aqua|orchid|amber|lime|periwinkle|coral)$`)

func newAgentProfileCmd(cli *CLI, create bool) *cobra.Command {
	use, short, argc := "update <agent>", "Edit an agent's profile", 1
	if create {
		use, short, argc = "create", "Create an agent with --name and --bot", 0
	}
	var name, bot, description, role, audience, weekly, requestID string
	var members []string
	cmd := agentCommand(cli, use, short, argc, func(cmd *cobra.Command, c *api.Client, args []string) error {
		flags := cmd.Flags()
		profile := api.AgentProfileInput{Name: strings.TrimSpace(name)}
		if (create || flags.Changed("name")) && (profile.Name == "" || utf8.RuneCountInString(profile.Name) > 32) {
			return agentUsage(cli, fmt.Errorf("--name must contain 1–32 characters"))
		}
		if create || flags.Changed("bot") {
			parts := agentBot.FindStringSubmatch(bot)
			if parts == nil {
				return agentUsage(cli, fmt.Errorf("--bot requires a valid family:color, e.g. visor:mint"))
			}
			profile.Avatar = &api.AgentAvatar{Family: parts[1], Color: parts[2]}
		}
		if flags.Changed("description") {
			profile.Description = &description
		}
		if flags.Changed("role") {
			profile.RoleLine = &role
		}
		if utf8.RuneCountInString(description) > 500 || utf8.RuneCountInString(role) > 80 {
			return agentUsage(cli, fmt.Errorf("--description allows 500 characters and --role allows 80"))
		}
		if !create {
			if profile == (api.AgentProfileInput{}) {
				return agentUsage(cli, fmt.Errorf("pass --name, --bot, --description or --role"))
			}
			result, err := c.UpdateAgent(cmd.Context(), args[0], profile)
			return agentResult(cli, result, err)
		}
		if flags.Changed("audience") && audience != "public" && audience != "personal" {
			return agentUsage(cli, fmt.Errorf("--audience must be personal or public"))
		}
		if !flags.Changed("request-id") {
			requestID, _ = designCollaborationKey("", false)
		}
		if !agentRequestID.MatchString(requestID) {
			return agentUsage(cli, fmt.Errorf("--request-id must be a lowercase UUID v4"))
		}
		input := api.AgentCreateInput{
			Name: profile.Name, Avatar: *profile.Avatar, Description: profile.Description, RoleLine: profile.RoleLine,
			RequestID: requestID, Audience: strings.ToUpper(audience),
		}
		if flags.Changed("budget") {
			points, err := agentBudgetPoints(weekly)
			if err != nil {
				return agentUsage(cli, err)
			}
			input.WeeklyBudgetBasisPoints = &points
		}
		for _, member := range members {
			id, err := resolveAgentUser(cmd.Context(), cli, c, member)
			if err != nil {
				return err
			}
			input.MemberIDs = append(input.MemberIDs, id)
		}
		result, err := c.CreateAgent(cmd.Context(), input)
		return agentResult(cli, result, err)
	})
	f := cmd.Flags()
	f.StringVar(&name, "name", "", "Agent name")
	f.StringVar(&bot, "bot", "", "Bot family:color, e.g. visor:mint")
	f.StringVar(&description, "description", "", "Profile description")
	f.StringVar(&role, "role", "", "Profile role line")
	if create {
		f.StringArrayVar(&members, "member", nil, "Initial member ID or email (repeatable)")
		f.StringVar(&audience, "audience", "", "personal or public")
		f.StringVar(&weekly, "budget", "", "Weekly workspace usage share, e.g. 10% or none")
		f.StringVar(&requestID, "request-id", "", "Reuse a UUID v4 to retry creation (default new UUID)")
	}
	return cmd
}
