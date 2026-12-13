package api

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
)

type AgentBrainSettings struct {
	DreamHour          int  `json:"dreamHour"`
	AskBeforeNewSkills bool `json:"askBeforeNewSkills"`
}

type AgentBrainSettingsPatch struct {
	DreamHour          *int  `json:"dreamHour,omitempty"`
	AskBeforeNewSkills *bool `json:"askBeforeNewSkills,omitempty"`
}

type AgentBrain struct {
	Counts struct {
		Instructions int `json:"instructions"`
		Knowledge    int `json:"knowledge"`
		Long         int `json:"long"`
		Today        int `json:"today"`
		Personality  int `json:"personality"`
		Skills       int `json:"skills"`
	} `json:"counts"`
	Settings AgentBrainSettings `json:"settings"`
	Limits   struct {
		LongMemories int `json:"longMemories"`
		TodayNotes   int `json:"todayNotes"`
		Skills       int `json:"skills"`
		Traits       int `json:"traits"`
		Title        int `json:"title"`
		Body         int `json:"body"`
		SkillName    int `json:"skillName"`
		SkillWhen    int `json:"skillWhen"`
		SkillSteps   int `json:"skillSteps"`
		SkillStep    int `json:"skillStep"`
		SkillNotes   int `json:"skillNotes"`
		TraitTitle   int `json:"traitTitle"`
		TraitText    int `json:"traitText"`
	} `json:"limits"`
}

type AgentBrainID struct {
	ID string `json:"id"`
}

type AgentRestored struct {
	ID  string  `json:"id"`
	Key *string `json:"key"`
}

type AgentMemoryInput struct {
	Title string `json:"title"`
	Body  string `json:"body"`
	Key   string `json:"key,omitempty"`
}

type AgentMemoryPatch struct {
	Title string `json:"title,omitempty"`
	Body  string `json:"body,omitempty"`
}

type AgentTraitInput struct {
	Title string `json:"title"`
	Text  string `json:"text"`
}

type AgentTraitPatch struct {
	Title string `json:"title,omitempty"`
	Text  string `json:"text,omitempty"`
}

type AgentSkillInput struct {
	Name  string   `json:"name"`
	When  string   `json:"when"`
	Steps []string `json:"steps"`
	Notes *string  `json:"notes,omitempty"`
	Key   string   `json:"key,omitempty"`
}

type AgentSkillPatch struct {
	Name  string   `json:"name,omitempty"`
	When  string   `json:"when,omitempty"`
	Steps []string `json:"steps,omitempty"`
	Notes *string  `json:"notes,omitempty"`
}

type AgentBrainItem struct {
	ID    string `json:"id"`
	Part  string `json:"part"`
	Title string `json:"title"`
	Body  string `json:"body,omitempty"`
	Text  string `json:"text,omitempty"`
	AgentSkillPatch
	Key            string `json:"key,omitempty"`
	State          string `json:"state,omitempty"`
	Version        int    `json:"version,omitempty"`
	WrittenBy      string `json:"writtenBy"`
	UpdatedAt      string `json:"updatedAt"`
	ForgottenUntil string `json:"forgottenUntil,omitempty"`
}

type AgentBrainItems struct {
	Items []AgentBrainItem `json:"items"`
}

type AgentSkillVersions struct {
	Key      string `json:"key,omitempty"`
	Versions []struct {
		ID       string `json:"id"`
		Version  int    `json:"version"`
		Snapshot struct {
			AgentSkillPatch
			State string `json:"state"`
		} `json:"snapshot"`
		Change   string `json:"change"`
		By       string `json:"by"`
		ByUserID string `json:"byUserId,omitempty"`
		At       string `json:"at"`
	} `json:"versions"`
}

type AgentKnowledgeItem struct {
	Kind           string   `json:"kind"`
	Key            string   `json:"key,omitempty"`
	Title          string   `json:"title,omitempty"`
	Text           string   `json:"text,omitempty"`
	Pinned         *bool    `json:"pinned,omitempty"`
	DocumentID     string   `json:"documentId,omitempty"`
	DriveContentID string   `json:"driveContentId,omitempty"`
	BoardID        string   `json:"boardId,omitempty"`
	TableIDs       []string `json:"tableIds,omitempty"`
	ViewID         string   `json:"viewId,omitempty"`
	URL            string   `json:"url,omitempty"`
}

type AgentKnowledgeInput struct {
	Items    []AgentKnowledgeItem `json:"items"`
	Audience string               `json:"audience"`
}

type AgentKnowledgePatch struct {
	Title               string `json:"title,omitempty"`
	Text                string `json:"text,omitempty"`
	Audience            string `json:"audience,omitempty"`
	Pinned              *bool  `json:"pinned,omitempty"`
	ShowNameToCustomers *bool  `json:"showNameToCustomers,omitempty"`
}

type AgentKnowledgeSources struct {
	Sources []struct {
		ID string `json:"id"`
		AgentKnowledgeItem
		Audience            string `json:"audience"`
		ShowNameToCustomers bool   `json:"showNameToCustomers"`
		Status              string `json:"status"`
		AddedVia            string `json:"addedVia"`
		UpdatedAt           string `json:"updatedAt"`
	} `json:"sources"`
}

type AgentKnowledge struct {
	InstallID string `json:"installId"`
	AgentKnowledgeSources
	Limits struct {
		Sources     int `json:"sources"`
		Facts       int `json:"facts"`
		PinnedFacts int `json:"pinnedFacts"`
	} `json:"limits"`
}

func (c *Client) AgentBrain(ctx context.Context, id string) (*AgentBrain, error) {
	var out AgentBrain
	err := c.do(ctx, http.MethodGet, agentPath(id)+"/brain", nil, &out)
	return &out, err
}

func (c *Client) SetAgentBrain(ctx context.Context, id string, input AgentBrainSettingsPatch) (*AgentBrainSettings, error) {
	var out AgentBrainSettings
	err := c.do(ctx, http.MethodPatch, agentPath(id)+"/brain/settings", input, &out)
	return &out, err
}

func (c *Client) AgentBrainItems(ctx context.Context, id, part string) (*AgentBrainItems, error) {
	var out AgentBrainItems
	err := c.do(ctx, http.MethodGet, agentPath(id)+"/brain/items?part="+url.QueryEscape(part), nil, &out)
	return &out, err
}

func (c *Client) AddAgentMemory(ctx context.Context, id string, input AgentMemoryInput) (*AgentBrainID, error) {
	var out AgentBrainID
	err := c.do(ctx, http.MethodPost, agentPath(id)+"/memories", input, &out)
	return &out, err
}

func (c *Client) UpdateAgentMemory(ctx context.Context, id, item string, input AgentMemoryPatch) (*AgentBrainID, error) {
	var out AgentBrainID
	err := c.do(ctx, http.MethodPatch, agentPath(id)+"/memories/"+url.PathEscape(item), input, &out)
	return &out, err
}

func (c *Client) RemoveAgentMemory(ctx context.Context, id, item string) (*AgentBrainID, error) {
	var out AgentBrainID
	err := c.do(ctx, http.MethodDelete, agentPath(id)+"/memories/"+url.PathEscape(item), nil, &out)
	return &out, err
}

func (c *Client) RestoreAgentMemory(ctx context.Context, id, item string) (*AgentRestored, error) {
	var out AgentRestored
	err := c.do(ctx, http.MethodPost, agentPath(id)+"/memories/"+url.PathEscape(item)+"/restore", nil, &out)
	return &out, err
}

func (c *Client) AddAgentTrait(ctx context.Context, id string, input AgentTraitInput) (*AgentBrainID, error) {
	var out AgentBrainID
	err := c.do(ctx, http.MethodPost, agentPath(id)+"/traits", input, &out)
	return &out, err
}

func (c *Client) UpdateAgentTrait(ctx context.Context, id, item string, input AgentTraitPatch) (*AgentBrainID, error) {
	var out AgentBrainID
	err := c.do(ctx, http.MethodPatch, agentPath(id)+"/traits/"+url.PathEscape(item), input, &out)
	return &out, err
}

func (c *Client) RemoveAgentTrait(ctx context.Context, id, item string) (*AgentBrainID, error) {
	var out AgentBrainID
	err := c.do(ctx, http.MethodDelete, agentPath(id)+"/traits/"+url.PathEscape(item), nil, &out)
	return &out, err
}

func (c *Client) AddAgentSkill(ctx context.Context, id string, input AgentSkillInput) (*AgentBrainID, error) {
	var out AgentBrainID
	err := c.do(ctx, http.MethodPost, agentPath(id)+"/skills", input, &out)
	return &out, err
}

func (c *Client) UpdateAgentSkill(ctx context.Context, id, item string, input AgentSkillPatch) (*AgentBrainID, error) {
	var out AgentBrainID
	err := c.do(ctx, http.MethodPatch, agentPath(id)+"/skills/"+url.PathEscape(item), input, &out)
	return &out, err
}

func (c *Client) RemoveAgentSkill(ctx context.Context, id, item string) (*AgentBrainID, error) {
	var out AgentBrainID
	err := c.do(ctx, http.MethodDelete, agentPath(id)+"/skills/"+url.PathEscape(item), nil, &out)
	return &out, err
}

func (c *Client) RestoreAgentSkill(ctx context.Context, id, item string) (*AgentRestored, error) {
	var out AgentRestored
	err := c.do(ctx, http.MethodPost, agentPath(id)+"/skills/"+url.PathEscape(item)+"/restore", nil, &out)
	return &out, err
}

func (c *Client) AgentSkillVersions(ctx context.Context, id, item string) (*AgentSkillVersions, error) {
	var out AgentSkillVersions
	err := c.do(ctx, http.MethodGet, agentPath(id)+"/skills/"+url.PathEscape(item)+"/versions", nil, &out)
	return &out, err
}

func (c *Client) RestoreAgentSkillVersion(ctx context.Context, id, item string, version int) (*AgentRestored, error) {
	var out AgentRestored
	err := c.do(ctx, http.MethodPost, agentPath(id)+"/skills/"+url.PathEscape(item)+"/versions/"+strconv.Itoa(version)+"/restore", nil, &out)
	return &out, err
}

func (c *Client) AgentKnowledge(ctx context.Context, id string, includeText bool) (*AgentKnowledge, error) {
	var out AgentKnowledge
	path := agentPath(id) + "/knowledge"
	if includeText {
		path += "?include=text"
	}
	err := c.do(ctx, http.MethodGet, path, nil, &out)
	return &out, err
}

func (c *Client) AddAgentKnowledge(ctx context.Context, id string, input AgentKnowledgeInput) (*AgentKnowledgeSources, error) {
	var out AgentKnowledgeSources
	err := c.do(ctx, http.MethodPost, agentPath(id)+"/knowledge", input, &out)
	return &out, err
}

func (c *Client) UpdateAgentKnowledge(ctx context.Context, id, item string, input AgentKnowledgePatch) (*AgentBrainID, error) {
	var out AgentBrainID
	err := c.do(ctx, http.MethodPatch, agentPath(id)+"/knowledge/"+url.PathEscape(item), input, &out)
	return &out, err
}

func (c *Client) RemoveAgentKnowledge(ctx context.Context, id, item string) (*AgentBrainID, error) {
	var out AgentBrainID
	err := c.do(ctx, http.MethodDelete, agentPath(id)+"/knowledge/"+url.PathEscape(item), nil, &out)
	return &out, err
}

func (c *Client) RefreshAgentKnowledge(ctx context.Context, id, item string) (*AgentBrainID, error) {
	var out AgentBrainID
	err := c.do(ctx, http.MethodPost, agentPath(id)+"/knowledge/"+url.PathEscape(item)+"/refresh", nil, &out)
	return &out, err
}
