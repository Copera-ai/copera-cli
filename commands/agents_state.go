package commands

import (
	"context"

	"github.com/copera/copera-cli/internal/api"
)

// Read just the sections in the folder. Export requests the full blueprint.
type agentState struct {
	profile                  api.Agent
	owner                    string
	instructions             api.AgentInstructions
	skills, memories, traits []api.AgentBrainItem
	knowledge                api.AgentKnowledgeSources
	model                    api.AgentModel
	speed                    api.AgentSpeed
	budget                   api.AgentBudget
	brain                    api.AgentBrainSettings
	hours                    api.AgentHours
	access                   map[string]bool
	members                  api.AgentMembers
	computers                []api.AgentComputer
	routines                 []api.AgentRoutine
}

func readAgentState(ctx context.Context, c *api.Client, id, user string, f *agentFolder, prune bool) (agentState, error) {
	var state agentState
	if id == "" {
		state.owner = user
		return state, nil
	}
	profile, err := c.Agent(ctx, id)
	if err != nil {
		return state, err
	}
	state.profile = *profile
	if profile.OwnerUserID != nil {
		state.owner = *profile.OwnerUserID
	} else if profile.CreatedByUserID != nil {
		state.owner = *profile.CreatedByUserID
	}
	all := f == nil
	if all {
		f = &agentFolder{}
	}
	m := f.manifest
	if all || f.instructions != "" {
		instructions, err := c.AgentInstructions(ctx, id)
		if err != nil {
			return state, err
		}
		state.instructions = *instructions
	}
	for _, part := range []struct {
		key    string
		needed bool
		target *[]api.AgentBrainItem
	}{
		{"PERSONALITY", len(m.Traits) > 0, &state.traits},
		{"SKILLS", prune || len(f.skills) > 0, &state.skills},
		{"LONG", prune || len(f.memories) > 0, &state.memories},
	} {
		if all || part.needed {
			items, err := c.AgentBrainItems(ctx, id, part.key)
			if err != nil {
				return state, err
			}
			*part.target = items.Items
		}
	}
	if all || prune || len(f.knowledge) > 0 {
		k, err := c.AgentKnowledge(ctx, id, true)
		if err != nil {
			return state, err
		}
		state.knowledge = k.AgentKnowledgeSources
	}
	if all || m.Settings.Model != nil {
		model, err := c.AgentModel(ctx, id)
		if err != nil {
			return state, err
		}
		state.model = *model
	}
	if all || m.Settings.Speed != "" {
		speed, err := c.AgentSpeed(ctx, id)
		if err != nil {
			return state, err
		}
		state.speed = *speed
	}
	if all || m.Settings.Budget != nil {
		budget, err := c.AgentBudget(ctx, id)
		if err != nil {
			return state, err
		}
		state.budget = *budget
	}
	if all || m.Settings.Brain != nil {
		brain, err := c.AgentBrain(ctx, id)
		if err != nil {
			return state, err
		}
		state.brain = brain.Settings
	}
	if all || m.Settings.WorkingHours != nil {
		hours, err := c.AgentHours(ctx, id)
		if err != nil {
			return state, err
		}
		state.hours = *hours
	}
	if state.owner != "" && state.owner == user && (all || len(m.Settings.Access) > 0) {
		access, err := c.AgentAccess(ctx, id)
		if err != nil {
			return state, err
		}
		state.access = map[string]bool{}
		for _, area := range access.Areas {
			state.access[area.Key] = area.Enabled
		}
	}
	if all || len(m.Members) > 0 {
		members, err := c.AgentMembers(ctx, id)
		if err != nil {
			return state, err
		}
		state.members = *members
	}
	if len(m.Computers) > 0 {
		computers, err := c.AgentComputers(ctx, id)
		if err != nil {
			return state, err
		}
		state.computers = computers.Computers
	}
	if all || len(f.routines) > 0 {
		routines, err := c.AgentRoutines(ctx, id)
		if err != nil {
			return state, err
		}
		state.routines = routines.Routines
	}
	return state, nil
}
