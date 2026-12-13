package commands

import (
	"encoding/json"
	"fmt"

	"github.com/copera/copera-cli/internal/api"
	"github.com/spf13/cobra"
)

func addAgentOpsCommands(parent *cobra.Command, cli *CLI) {
	access := &cobra.Command{Use: "access", Short: "Manage the owner's access switches"}
	access.AddCommand(agentCommand(cli, "get <agent>", "List access areas", 1, func(cmd *cobra.Command, c *api.Client, args []string) error {
		out, err := c.AgentAccess(cmd.Context(), args[0])
		return agentResult(cli, out, err)
	}))
	channel := &cobra.Command{Use: "channel-access", Short: "Manage owner access in a channel"}
	for _, group := range []*cobra.Command{access, channel} {
		target := "<area>"
		if group == channel {
			target = "<channel>"
		}
		group.AddCommand(agentCommand(cli, "set <agent> "+target+" on|off", "Turn owner access on or off", 3, func(cmd *cobra.Command, c *api.Client, args []string) error {
			if args[2] != "on" && args[2] != "off" {
				return agentUsage(cli, fmt.Errorf("specify on or off"))
			}
			enabled := args[2] == "on"
			if group == channel {
				out, err := c.SetAgentChannelAccess(cmd.Context(), args[0], args[1], api.AgentChannelAccess{AnswersWithOwnerAccess: enabled})
				return agentResult(cli, out, err)
			}
			out, err := c.SetAgentAccess(cmd.Context(), args[0], args[1], api.AgentAccessInput{Enabled: enabled})
			return agentResult(cli, out, err)
		}))
	}
	apps := &cobra.Command{Use: "apps", Short: "Manage workspace connections"}
	for _, action := range []string{"allow", "deny"} {
		apps.AddCommand(agentCommand(cli, action+" <agent> <connection>", "Change access to a workspace connection", 2, func(cmd *cobra.Command, c *api.Client, args []string) error {
			out, err := c.SetAgentConnection(cmd.Context(), args[0], args[1], api.AgentConnectionInput{Allowed: action == "allow"})
			return agentResult(cli, out, err)
		}))
	}
	parent.AddCommand(access, channel, apps, newAgentComputersCmd(cli), newAgentRoutinesCmd(cli), newAgentHoursCmd(cli))
}

func newAgentComputersCmd(cli *CLI) *cobra.Command {
	computers := &cobra.Command{Use: "computers", Short: "Manage the agent's computers"}
	list := agentCommand(cli, "list <agent>", "List joined computers", 1, func(cmd *cobra.Command, c *api.Client, args []string) error {
		out, err := c.AgentComputers(cmd.Context(), args[0])
		return agentResult(cli, out, err)
	})
	available := agentCommand(cli, "available <agent>", "List computers the agent can join", 1, func(cmd *cobra.Command, c *api.Client, args []string) error {
		out, err := c.AgentAvailableComputers(cmd.Context(), args[0])
		return agentResult(cli, out, err)
	})
	var yes bool
	add := agentCommand(cli, "add <agent> <computer>", "Join a computer by compute channel ID", 2, func(cmd *cobra.Command, c *api.Client, args []string) error {
		var prompt string
		if !yes && agentInteractive(cli) {
			available, err := c.AgentAvailableComputers(cmd.Context(), args[0])
			if err != nil {
				return agentError(cli, err)
			}
			for _, computer := range available.Computers {
				if computer.ComputeChannelID == args[1] {
					prompt = fmt.Sprintf("Allow this agent to work on computer %q (%s)?", computer.Name, args[1])
					break
				}
			}
			if prompt == "" {
				return agentUsage(cli, fmt.Errorf("computer %s is unavailable", args[1]))
			}
		}
		ok, err := confirmAgentYes(cli, yes, prompt)
		if err != nil || !ok {
			return err
		}
		out, err := c.AddAgentComputer(cmd.Context(), args[0], args[1], api.AgentComputerInput{Acknowledge: true})
		return agentResult(cli, out, err)
	})
	add.Flags().BoolVar(&yes, "yes", false, "Confirm access to this computer")
	remove := agentCommand(cli, "remove <agent> <computer>", "Leave a computer by compute channel ID", 2, func(cmd *cobra.Command, c *api.Client, args []string) error {
		out, err := c.RemoveAgentComputer(cmd.Context(), args[0], args[1])
		return agentResult(cli, out, err)
	})
	computers.AddCommand(list, available, add, remove)
	return computers
}

func agentRoutineCreateInput(input api.AgentRoutineInput) (api.AgentRoutineCreateInput, error) {
	if input.Status != "" || input.ResumeAt != nil {
		return api.AgentRoutineCreateInput{}, fmt.Errorf("status and resumeAt are only allowed on routine updates")
	}
	return api.AgentRoutineCreateInput{
		Name: input.Name, Goal: input.Goal, ScheduleKind: input.ScheduleKind,
		AgentScheduleFields: input.AgentScheduleFields, AgentRoutineOptions: input.AgentRoutineOptions,
		DeliverToChannelID: input.DeliverToChannelID, RunAt: input.RunAt,
	}, nil
}

func newAgentRoutinesCmd(cli *CLI) *cobra.Command {
	routines := &cobra.Command{Use: "routines", Short: "Manage and run agent routines"}
	routines.AddCommand(agentCommand(cli, "list <agent>", "List routines", 1, func(cmd *cobra.Command, c *api.Client, args []string) error {
		out, err := c.AgentRoutines(cmd.Context(), args[0])
		return agentResult(cli, out, err)
	}))
	for _, action := range []string{"create", "update"} {
		var file string
		use, argc := "create <agent>", 1
		if action == "update" {
			use, argc = "update <agent> <routine>", 2
		}
		edit := agentCommand(cli, use, "Read a routine from JSON", argc, func(cmd *cobra.Command, c *api.Client, args []string) error {
			data, err := readAgentFile(cli, file)
			if err != nil {
				return agentUsage(cli, err)
			}
			var input api.AgentRoutineInput
			if err := json.Unmarshal(data, &input); err != nil {
				return agentUsage(cli, err)
			}
			if action == "create" {
				if input.Name == "" || input.Goal == "" || input.ScheduleKind == "" {
					return agentUsage(cli, fmt.Errorf("routine requires name, goal and scheduleKind"))
				}
				create, err := agentRoutineCreateInput(input)
				if err != nil {
					return agentUsage(cli, err)
				}
				out, err := c.CreateAgentRoutine(cmd.Context(), args[0], create)
				return agentResult(cli, out, err)
			}
			out, err := c.UpdateAgentRoutine(cmd.Context(), args[0], args[1], input)
			return agentResult(cli, out, err)
		})
		edit.Flags().StringVarP(&file, "file", "f", "", "Routine JSON file (default stdin)")
		routines.AddCommand(edit)
	}
	routines.AddCommand(
		agentCommand(cli, "run <agent> <routine>", "Queue a routine run", 2, func(cmd *cobra.Command, c *api.Client, args []string) error {
			out, err := c.RunAgentRoutine(cmd.Context(), args[0], args[1])
			return agentResult(cli, out, err)
		}),
		agentCommand(cli, "pause <agent> <routine>", "Pause a routine", 2, func(cmd *cobra.Command, c *api.Client, args []string) error {
			out, err := c.PauseAgentRoutine(cmd.Context(), args[0], args[1])
			return agentResult(cli, out, err)
		}),
		agentCommand(cli, "resume <agent> <routine>", "Resume a routine", 2, func(cmd *cobra.Command, c *api.Client, args []string) error {
			out, err := c.ResumeAgentRoutine(cmd.Context(), args[0], args[1])
			return agentResult(cli, out, err)
		}),
		agentCommand(cli, "delete <agent> <routine>", "Delete a routine", 2, func(cmd *cobra.Command, c *api.Client, args []string) error {
			out, err := c.DeleteAgentRoutine(cmd.Context(), args[0], args[1])
			return agentResult(cli, out, err)
		}),
	)
	return routines
}

func newAgentHoursCmd(cli *CLI) *cobra.Command {
	hours := &cobra.Command{Use: "hours", Short: "Manage working hours and days off"}
	get := agentCommand(cli, "get <agent>", "Show working hours", 1, func(cmd *cobra.Command, c *api.Client, args []string) error {
		out, err := c.AgentHours(cmd.Context(), args[0])
		return agentResult(cli, out, err)
	})
	var file string
	set := agentCommand(cli, "set <agent>", "Set hours or select a workspace calendar", 1, func(cmd *cobra.Command, c *api.Client, args []string) error {
		data, err := readAgentFile(cli, file)
		if err != nil {
			return agentUsage(cli, err)
		}
		var input api.AgentHoursInput
		if err := json.Unmarshal(data, &input); err != nil {
			return agentUsage(cli, err)
		}
		if (input.Hours != nil) == (input.CalendarID != "") {
			return agentUsage(cli, fmt.Errorf("specify either hours or calendarId"))
		}
		out, err := c.SetAgentHours(cmd.Context(), args[0], input)
		return agentResult(cli, out, err)
	})
	set.Flags().StringVarP(&file, "file", "f", "", "JSON file containing hours (timezone, days, start, end) or calendarId (default stdin)")
	clear := agentCommand(cli, "clear <agent>", "Clear working hours", 1, func(cmd *cobra.Command, c *api.Client, args []string) error {
		out, err := c.ClearAgentHours(cmd.Context(), args[0])
		return agentResult(cli, out, err)
	})
	var dates api.AgentDaysOffInput
	daysOff := agentCommand(cli, "days-off <agent>", "Add or remove days off", 1, func(cmd *cobra.Command, c *api.Client, args []string) error {
		if len(dates.Add)+len(dates.Remove) == 0 {
			return agentUsage(cli, fmt.Errorf("specify --add or --remove"))
		}
		out, err := c.SetAgentDaysOff(cmd.Context(), args[0], dates)
		return agentResult(cli, out, err)
	})
	daysOff.Flags().StringSliceVar(&dates.Add, "add", nil, "Add a day off (YYYY-MM-DD, repeatable)")
	daysOff.Flags().StringSliceVar(&dates.Remove, "remove", nil, "Remove a day off (YYYY-MM-DD, repeatable)")
	hours.AddCommand(get, set, clear, daysOff)
	return hours
}
