package commands

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"slices"

	"github.com/copera/copera-cli/internal/api"
)

// A title fallback may find an item with a different, immutable key.
// Keep that item out of the prune list too.
type agentMatches struct {
	keys, titles map[string]int
	used         map[int]bool
}

func newAgentMatches() agentMatches {
	return agentMatches{map[string]int{}, map[string]int{}, map[int]bool{}}
}

func (m agentMatches) record(i int, key, title string) {
	if key != "" {
		m.keys[key] = i
	}
	if title != "" {
		m.titles[title] = i
	}
}

func (m agentMatches) reserve(key string) {
	if i, ok := m.keys[key]; ok {
		m.used[i] = true
	}
}

func (m agentMatches) find(key, title string) (int, bool) {
	i, ok := m.keys[key]
	if !ok {
		i, ok = m.titles[title]
		if ok && m.used[i] {
			return 0, false
		}
	}
	if ok {
		m.used[i] = true
	}
	return i, ok
}

func (p *agentPlan) planItems(ctx context.Context, cli *CLI, c *api.Client, f *agentFolder, state agentState, prune bool) {
	id := p.InstallID
	for _, trait := range f.manifest.Traits {
		i := slices.IndexFunc(state.traits, func(item api.AgentBrainItem) bool { return item.Title == trait.Title })
		if i < 0 {
			p.add("traits", "add", "agent.json", func() error { _, err := c.AddAgentTrait(ctx, id, trait); return err })
		} else if old := state.traits[i]; old.Text != trait.Text {
			p.add("traits", "update", "agent.json", func() error {
				_, err := c.UpdateAgentTrait(ctx, id, old.ID, api.AgentTraitPatch{Text: trait.Text})
				return err
			})
		}
	}
	skills := newAgentMatches()
	for i, item := range state.skills {
		skills.record(i, item.Key, cmp.Or(item.Name, item.Title))
	}
	for _, skill := range f.skills {
		skills.reserve(skill.Key)
	}
	for _, file := range slices.Sorted(maps.Keys(f.skills)) {
		s := f.skills[file]
		input := api.AgentSkillPatch{Name: s.Name, When: s.When, Steps: s.Steps}
		if s.Notes != "" {
			input.Notes = &s.Notes
		}
		i, ok := skills.find(s.Key, s.Name)
		if !ok {
			create := api.AgentSkillInput{Name: s.Name, When: s.When, Steps: s.Steps, Notes: input.Notes, Key: s.Key}
			p.add("skills", "add", file, func() error {
				_, err := c.AddAgentSkill(ctx, id, create)
				var conflict *api.APIError
				if !errors.As(err, &conflict) || conflict.StatusCode != http.StatusConflict || conflict.Cause != "brain_skill_name_forgotten" {
					return err
				}
				var existingID string
				if json.Unmarshal(conflict.Details["existingId"], &existingID) != nil {
					return err
				}
				if _, invalid := parsePublicObjectID(existingID, "skill"); invalid != nil {
					return err
				}
				restored, err := c.RestoreAgentSkill(ctx, id, existingID)
				if err != nil {
					return err
				}
				if restored.Key == nil {
					cli.Printer.Info("%s: %s", file, agentRestoreNoKey)
				}
				input.Notes = &s.Notes
				_, err = c.UpdateAgentSkill(ctx, id, existingID, input)
				return err
			})
			continue
		}
		old := state.skills[i]
		if old.Key == "" || old.WrittenBy == "agent" {
			continue
		}
		if cmp.Or(old.Name, old.Title) == s.Name {
			input.Name = ""
		}
		if old.When == s.When {
			input.When = ""
		}
		if slices.Equal(old.Steps, s.Steps) {
			input.Steps = nil
		}
		if old.Notes != nil && *old.Notes != s.Notes {
			input.Notes = &s.Notes
		} else if old.Notes != nil {
			input.Notes = nil
		}
		if input.Name != "" || input.When != "" || len(input.Steps) > 0 || input.Notes != nil {
			p.add("skills", "update", file, func() error { _, err := c.UpdateAgentSkill(ctx, id, old.ID, input); return err })
		}
	}
	memories := newAgentMatches()
	for i, item := range state.memories {
		memories.record(i, item.Key, item.Title)
	}
	for _, memory := range f.memories {
		memories.reserve(memory.Key)
	}
	for _, file := range slices.Sorted(maps.Keys(f.memories)) {
		m := f.memories[file]
		i, ok := memories.find(m.Key, m.Title)
		if !ok {
			input := api.AgentMemoryInput{Title: m.Title, Body: m.Body, Key: m.Key}
			p.add("memory", "add", file, func() error { _, err := c.AddAgentMemory(ctx, id, input); return err })
			continue
		}
		old := state.memories[i]
		if old.Key == "" || old.WrittenBy == "agent" {
			continue
		}
		var patch api.AgentMemoryPatch
		if m.Title != old.Title {
			patch.Title = m.Title
		}
		if m.Body != old.Body {
			patch.Body = m.Body
		}
		if patch != (api.AgentMemoryPatch{}) {
			p.add("memory", "update", file, func() error { _, err := c.UpdateAgentMemory(ctx, id, old.ID, patch); return err })
		}
	}
	sources := newAgentMatches()
	for i, item := range state.knowledge.Sources {
		sources.record(i, item.Key, agentSourceTitle(item.AgentKnowledgeItem))
	}
	for _, item := range f.knowledge {
		sources.reserve(item.Key)
	}
	audience := f.manifest.Knowledge.Audience
	for _, local := range f.knowledge {
		item := local.AgentKnowledgeItem
		i, ok := sources.find(item.Key, agentSourceTitle(item))
		if !ok {
			input := api.AgentKnowledgeInput{Audience: audience, Items: []api.AgentKnowledgeItem{item}}
			p.add("knowledge", "add", local.file, func() error { _, err := c.AddAgentKnowledge(ctx, id, input); return err })
			continue
		}
		old := state.knowledge.Sources[i]
		if old.Key == "" {
			continue
		}
		var patch api.AgentKnowledgePatch
		if old.Audience != audience {
			patch.Audience = audience
		}
		if item.Title != old.Title {
			patch.Title = item.Title
		}
		if item.Text != old.Text {
			patch.Text = item.Text
		}
		if item.Pinned != nil && (old.Pinned == nil || *old.Pinned != *item.Pinned) {
			patch.Pinned = item.Pinned
		}
		if patch != (api.AgentKnowledgePatch{}) {
			p.add("knowledge", "update", local.file, func() error { _, err := c.UpdateAgentKnowledge(ctx, id, old.ID, patch); return err })
		}
	}
	if !prune {
		return
	}
	for i, item := range state.skills {
		if item.Key != "" && !skills.used[i] && item.WrittenBy != "agent" {
			p.add("skills", "remove", "skills/"+item.Key+".md", func() error { _, err := c.RemoveAgentSkill(ctx, id, item.ID); return err })
		}
	}
	for i, item := range state.memories {
		if item.Key != "" && !memories.used[i] && item.WrittenBy != "agent" {
			p.add("memory", "remove", "memory/"+item.Key+".md", func() error { _, err := c.RemoveAgentMemory(ctx, id, item.ID); return err })
		}
	}
	for i, item := range state.knowledge.Sources {
		if item.Key != "" && !sources.used[i] {
			file := "agent.json"
			if item.Kind == "fact" {
				file = "knowledge/facts.md"
			} else if item.Kind == "text" {
				file = "knowledge/texts/" + item.Key + ".md"
			}
			p.add("knowledge", "remove "+item.Key, file, func() error { _, err := c.RemoveAgentKnowledge(ctx, id, item.ID); return err })
		}
	}
}

// Link titles are generated by Copera and aren't in the manifest.
func agentSourceTitle(item api.AgentKnowledgeItem) string {
	switch item.Kind {
	case "doc", "drive_file", "board", "url":
		return item.Kind + ":" + cmp.Or(item.DocumentID, item.DriveContentID, item.BoardID, item.URL)
	}
	return item.Title
}
