package commands

import (
	"fmt"
	"os"
	"regexp"
	"slices"
	"strconv"
	"unicode/utf8"

	"github.com/copera/copera-cli/internal/api"
	"github.com/spf13/cobra"
)

func addAgentSettingsCommands(parent *cobra.Command, cli *CLI) {
	model := &cobra.Command{Use: "model", Short: "Manage thinking settings"}
	var input api.AgentModel
	setModel := agentCommand(cli, "set <agent>", "Set model level or effort", 1, func(cmd *cobra.Command, c *api.Client, args []string) error {
		if input.Level == "" && input.Effort == "" {
			return agentUsage(cli, fmt.Errorf("pass --level or --effort"))
		}
		if cmd.Flags().Changed("level") && !slices.Contains([]string{"auto", "faster", "smarter"}, input.Level) {
			return agentUsage(cli, fmt.Errorf("--level must be auto, faster or smarter"))
		}
		if cmd.Flags().Changed("effort") && !slices.Contains([]string{"auto", "low", "medium", "high"}, input.Effort) {
			return agentUsage(cli, fmt.Errorf("--effort must be auto, low, medium or high"))
		}
		result, err := c.SetAgentModel(cmd.Context(), args[0], input)
		return agentResult(cli, result, err)
	})
	setModel.Flags().StringVar(&input.Level, "level", "", "auto, faster or smarter")
	setModel.Flags().StringVar(&input.Effort, "effort", "", "auto, low, medium or high")
	model.AddCommand(setModel, agentCommand(cli, "get <agent>", "Show thinking settings", 1, func(cmd *cobra.Command, c *api.Client, args []string) error {
		result, err := c.AgentModel(cmd.Context(), args[0])
		return agentResult(cli, result, err)
	}))

	speed := &cobra.Command{Use: "speed", Short: "Manage response speed"}
	speed.AddCommand(
		agentCommand(cli, "get <agent>", "Show speed and availability", 1, func(cmd *cobra.Command, c *api.Client, args []string) error {
			result, err := c.AgentSpeed(cmd.Context(), args[0])
			return agentResult(cli, result, err)
		}),
		agentCommand(cli, "set <agent> standard|ultra-fast", "Set response speed", 2, func(cmd *cobra.Command, c *api.Client, args []string) error {
			if args[1] != "standard" && args[1] != "ultra-fast" {
				return agentUsage(cli, fmt.Errorf("choose standard or ultra-fast"))
			}
			result, err := c.SetAgentSpeed(cmd.Context(), args[0], api.AgentSpeedInput{UltraFast: args[1] == "ultra-fast"})
			return agentResult(cli, result, err)
		}),
	)

	budget := &cobra.Command{Use: "budget", Short: "Manage the weekly workspace usage share"}
	var weekly, onLimit string
	setBudget := agentCommand(cli, "set <agent>", "Set the weekly budget and limit action", 1, func(cmd *cobra.Command, c *api.Client, args []string) error {
		points, err := agentBudgetPoints(weekly)
		if err != nil {
			return agentUsage(cli, err)
		}
		action := map[string]string{"pause": "PAUSE_AND_TELL", "ask-admin": "ASK_ADMIN"}[onLimit]
		if action == "" {
			return agentUsage(cli, fmt.Errorf("--on-limit must be pause or ask-admin"))
		}
		result, err := c.SetAgentBudget(cmd.Context(), args[0], api.AgentBudget{WeeklyBasisPoints: points, OnLimit: action})
		return agentResult(cli, result, err)
	})
	setBudget.Flags().StringVar(&weekly, "weekly", "", "0.5% to 100% in 0.5% increments, or none")
	setBudget.Flags().StringVar(&onLimit, "on-limit", "", "pause or ask-admin")
	budget.AddCommand(setBudget, agentCommand(cli, "get <agent>", "Show weekly budget and limit action", 1, func(cmd *cobra.Command, c *api.Client, args []string) error {
		result, err := c.AgentBudget(cmd.Context(), args[0])
		return agentResult(cli, result, err)
	}))
	parent.AddCommand(newAgentInstructionsCmd(cli), model, speed, budget)
}

var agentPercent = regexp.MustCompile(`^([0-9]{1,3})(?:\.([05])0?)?%$`)

func agentBudgetPoints(value string) (*int, error) {
	if value == "none" {
		return nil, nil
	}
	if parts := agentPercent.FindStringSubmatch(value); parts != nil {
		whole, _ := strconv.Atoi(parts[1])
		points := whole * 100
		if parts[2] == "5" {
			points += 50
		}
		if points >= 50 && points <= 10000 {
			return &points, nil
		}
	}
	return nil, fmt.Errorf("weekly budget must be 0.5%% to 100%% in 0.5%% increments, or none")
}

func newAgentInstructionsCmd(cli *CLI) *cobra.Command {
	group := &cobra.Command{Use: "instructions", Short: "Read and version agent instructions"}
	var outputFile, file string
	get := agentCommand(cli, "get <agent>", "Read current instructions", 1, func(cmd *cobra.Command, c *api.Client, args []string) error {
		result, err := c.AgentInstructions(cmd.Context(), args[0])
		if err != nil || outputFile == "" {
			return agentResult(cli, result, err)
		}
		var data []byte
		if result.Instructions != nil {
			data = []byte(*result.Instructions)
		}
		if err := os.WriteFile(outputFile, data, 0600); err != nil {
			return agentError(cli, err)
		}
		return nil
	})
	get.Flags().StringVarP(&outputFile, "output-file", "o", "", "Write the instruction text to a file")
	var expected int
	set := agentCommand(cli, "set <agent>", "Replace instructions from a file or stdin", 1, func(cmd *cobra.Command, c *api.Client, args []string) error {
		data, err := readAgentFile(cli, file)
		if err != nil {
			return agentUsage(cli, err)
		}
		if len(data) == 0 || !utf8.Valid(data) || utf8.RuneCount(data) > 32000 {
			return agentUsage(cli, fmt.Errorf("instructions must contain 1–32,000 UTF-8 characters"))
		}
		input := api.AgentInstructionsInput{Instructions: string(data)}
		if cmd.Flags().Changed("expected-version") {
			if expected < 0 {
				return agentUsage(cli, fmt.Errorf("--expected-version must be non-negative"))
			}
			input.ExpectedVersion = &expected
		}
		result, err := c.SetAgentInstructions(cmd.Context(), args[0], input)
		return agentResult(cli, result, err)
	})
	set.Flags().StringVarP(&file, "file", "f", "", "Instructions file (default stdin)")
	set.Flags().IntVar(&expected, "expected-version", 0, "Only replace this version")
	var version int
	restore := agentCommand(cli, "restore <agent>", "Restore an instruction version", 1, func(cmd *cobra.Command, c *api.Client, args []string) error {
		if version < 1 {
			return agentUsage(cli, fmt.Errorf("--version must be positive"))
		}
		result, err := c.RestoreAgentInstructions(cmd.Context(), args[0], api.AgentRestoreInput{Version: version})
		return agentResult(cli, result, err)
	})
	restore.Flags().IntVar(&version, "version", 0, "Instruction version to restore")
	group.AddCommand(get, set, restore, agentCommand(cli, "history <agent>", "Show instruction history", 1, func(cmd *cobra.Command, c *api.Client, args []string) error {
		result, err := c.AgentInstructionsHistory(cmd.Context(), args[0])
		return agentResult(cli, result, err)
	}))
	return group
}
