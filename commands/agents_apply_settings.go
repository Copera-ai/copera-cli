package commands

import (
	"context"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"

	"github.com/copera/copera-cli/internal/api"
)

func (p *agentPlan) planSettings(ctx context.Context, c *api.Client, s agentFolderSettings, state agentState, user string) error {
	id := p.InstallID
	if s.Model != nil {
		model := *s.Model
		if model.Level == state.model.Level {
			model.Level = ""
		}
		if model.Effort == state.model.Effort {
			model.Effort = ""
		}
		if model != (api.AgentModel{}) {
			p.add("model", "set", "agent.json", func() error { _, err := c.SetAgentModel(ctx, id, model); return err })
		}
	}
	if s.Speed != "" {
		fast := s.Speed == "ultra-fast"
		if id == "" || fast != state.speed.UltraFast {
			p.add("speed", "set", "agent.json", func() error { _, err := c.SetAgentSpeed(ctx, id, api.AgentSpeedInput{UltraFast: fast}); return err })
		}
	}
	if s.Budget != nil {
		points, err := agentBudgetPoints(s.Budget.Weekly)
		if err != nil {
			return err
		}
		action := map[string]string{"pause": "PAUSE_AND_TELL", "ask-admin": "ASK_ADMIN"}[s.Budget.OnLimit]
		if action == "" {
			return fmt.Errorf("budget onLimit must be pause or ask-admin")
		}
		budget := api.AgentBudget{WeeklyBasisPoints: points, OnLimit: action}
		if !reflect.DeepEqual(budget, state.budget) {
			p.add("budget", "set", "agent.json", func() error { _, err := c.SetAgentBudget(ctx, id, budget); return err })
		}
	}
	if s.Brain != nil {
		brain := *s.Brain
		if id != "" && brain.DreamHour != nil && *brain.DreamHour == state.brain.DreamHour {
			brain.DreamHour = nil
		}
		if id != "" && brain.AskBeforeNewSkills != nil && *brain.AskBeforeNewSkills == state.brain.AskBeforeNewSkills {
			brain.AskBeforeNewSkills = nil
		}
		if brain != (api.AgentBrainSettingsPatch{}) {
			p.add("brain", "set", "agent.json", func() error { _, err := c.SetAgentBrain(ctx, id, brain); return err })
		}
	}
	if h := s.WorkingHours; h != nil {
		var input api.AgentHoursInput
		input.Hours = new(struct {
			Timezone string `json:"timezone"`
			Days     []int  `json:"days"`
			Start    string `json:"start"`
			End      string `json:"end"`
		})
		input.Hours.Start, input.Hours.End = h.From, h.To
		input.Hours.Timezone = "UTC"
		if state.hours.Timezone != nil {
			input.Hours.Timezone = *state.hours.Timezone
		}
		for _, day := range h.Days {
			n := slices.Index(agentWeekdays, day)
			if n < 0 {
				return fmt.Errorf("invalid working day %q", day)
			}
			input.Hours.Days = append(input.Hours.Days, n)
		}
		slices.Sort(input.Hours.Days)
		normalized := agentFolderHours{From: h.From, To: h.To}
		for _, day := range input.Hours.Days {
			normalized.Days = append(normalized.Days, agentWeekdays[day])
		}
		if !reflect.DeepEqual(&normalized, agentHoursFromSummary(state.hours)) {
			p.add("workingHours", "set", "agent.json", func() error { _, err := c.SetAgentHours(ctx, id, input); return err })
		}
	}
	for _, area := range slices.Sorted(maps.Keys(s.Access)) {
		enabled := s.Access[area]
		if state.owner == "" || state.owner != user {
			p.Todo = append(p.Todo, fmt.Sprintf("Access for the owner: set %s to %t.", area, enabled))
			continue
		}
		key := "access_" + area
		if _, ok := state.access[area]; ok || strings.HasPrefix(area, "access_") {
			key = area
		}
		if value, ok := state.access[key]; ok && value == enabled {
			continue
		}
		p.add("access", "set "+area, "agent.json", func() error {
			_, err := c.SetAgentAccess(ctx, id, key, api.AgentAccessInput{Enabled: enabled})
			return err
		})
	}
	return nil
}

var agentWeekdays = []string{"sun", "mon", "tue", "wed", "thu", "fri", "sat"}

// GET exposes the calendar as "Mon to Fri 09:00 to 18:00" or a list of days.
// Only a single shared window fits the blueprint.
func agentHoursFromSummary(hours api.AgentHours) *agentFolderHours {
	if hours.Summary == nil || strings.Contains(*hours.Summary, ";") {
		return nil
	}
	parts := strings.Fields(strings.ToLower(*hours.Summary))
	if len(parts) < 4 || parts[len(parts)-2] != "to" {
		return nil
	}
	h := &agentFolderHours{From: parts[len(parts)-3], To: parts[len(parts)-1]}
	days := parts[:len(parts)-3]
	if len(days) == 3 && days[1] == "to" {
		first, last := slices.Index(agentWeekdays, days[0]), slices.Index(agentWeekdays, days[2])
		if first < 0 || last < first {
			return nil
		}
		h.Days = agentWeekdays[first : last+1]
	} else {
		for _, day := range days {
			day = strings.TrimSuffix(day, ",")
			if !slices.Contains(agentWeekdays, day) {
				return nil
			}
			h.Days = append(h.Days, day)
		}
	}
	return h
}
