package api

import (
	"context"
	"net/http"
	"net/url"
)

// Routine run refusals carry recovery fields at the top level.
func init() {
	errorDetailKeys = append(errorDetailKeys, "reason", "runningRunId", "resumeAt")
}

const agentsPath = "/native-agents/"

func agentPath(id string) string {
	return agentsPath + url.PathEscape(id)
}

type AgentIdentity struct {
	UserID          string `json:"userId"`
	WorkspaceID     string `json:"workspaceId"`
	CanCreateAgents bool   `json:"canCreateAgents"`
}

type AgentAvatar struct {
	Family string `json:"family"`
	Color  string `json:"color"`
}

type Agent struct {
	ID                      string       `json:"id"`
	ChannelID               string       `json:"channelId"`
	Name                    string       `json:"name"`
	Avatar                  *AgentAvatar `json:"avatar"`
	Description             *string      `json:"description"`
	RoleLine                *string      `json:"roleLine"`
	Status                  string       `json:"status"`
	Audience                string       `json:"audience"`
	OwnerUserID             *string      `json:"ownerUserId"`
	CreatedByUserID         *string      `json:"createdByUserId"`
	WeeklyBudgetBasisPoints *int         `json:"weeklyBudgetBasisPoints"`
	MemberCount             int          `json:"memberCount"`
}

type AgentPage struct {
	Nodes       []Agent `json:"nodes"`
	HasNextPage bool    `json:"hasNextPage"`
	EndCursor   *string `json:"endCursor"`
}

type AgentProfileInput struct {
	Name        string       `json:"name,omitempty"`
	Avatar      *AgentAvatar `json:"avatar,omitempty"`
	Description *string      `json:"description,omitempty"`
	RoleLine    *string      `json:"roleLine,omitempty"`
}

type AgentCreateInput struct {
	Name        string      `json:"name"`
	Avatar      AgentAvatar `json:"avatar"`
	Description *string     `json:"description,omitempty"`
	RoleLine    *string     `json:"roleLine,omitempty"`
	RequestID   string      `json:"requestId"`
	Audience    string      `json:"audience,omitempty"`
	MemberIDs   []string    `json:"memberIds,omitempty"`
	// Omit an unspecified budget, send null for an explicitly unlimited one.
	WeeklyBudgetBasisPoints **int `json:"weeklyBudgetBasisPoints,omitempty"`
}

type AgentCreated struct {
	InstallID string `json:"installId"`
	ChannelID string `json:"channelId"`
	Status    string `json:"status"`
	Replayed  bool   `json:"replayed"`
}

type AgentUpdated struct {
	InstallID string `json:"installId"`
	Name      string `json:"name"`
}

type AgentStatus struct {
	Status string `json:"status"`
}

type AgentDeleted struct {
	InstallID string `json:"installId"`
}

func (c *Client) AgentWhoami(ctx context.Context) (*AgentIdentity, error) {
	var result AgentIdentity
	err := c.do(ctx, http.MethodGet, agentsPath+"setup/whoami", nil, &result)
	return &result, err
}

func (c *Client) Agents(ctx context.Context, search, after string) (*AgentPage, error) {
	q := url.Values{}
	if search != "" {
		q.Set("search", search)
	}
	if after != "" {
		q.Set("after", after)
	}
	var result AgentPage
	err := c.do(ctx, http.MethodGet, withQuery(agentsPath, q), nil, &result)
	return &result, err
}

func (c *Client) Agent(ctx context.Context, id string) (*Agent, error) {
	var result Agent
	err := c.do(ctx, http.MethodGet, agentPath(id), nil, &result)
	return &result, err
}

func (c *Client) CreateAgent(ctx context.Context, input AgentCreateInput) (*AgentCreated, error) {
	var result AgentCreated
	err := c.do(ctx, http.MethodPost, agentsPath, input, &result)
	return &result, err
}

func (c *Client) UpdateAgent(ctx context.Context, id string, input AgentProfileInput) (*AgentUpdated, error) {
	var result AgentUpdated
	err := c.do(ctx, http.MethodPatch, agentPath(id), input, &result)
	return &result, err
}

func (c *Client) PauseAgent(ctx context.Context, id string) (*AgentStatus, error) {
	var result AgentStatus
	err := c.do(ctx, http.MethodPost, agentPath(id)+"/pause", nil, &result)
	return &result, err
}

func (c *Client) ResumeAgent(ctx context.Context, id string) (*AgentStatus, error) {
	var result AgentStatus
	err := c.do(ctx, http.MethodPost, agentPath(id)+"/resume", nil, &result)
	return &result, err
}

func (c *Client) DeleteAgent(ctx context.Context, id string, discardSecrets bool) (*AgentDeleted, error) {
	path := agentPath(id)
	if discardSecrets {
		path += "?confirmDiscardSecrets=true"
	}
	var result AgentDeleted
	err := c.do(ctx, http.MethodDelete, path, nil, &result)
	return &result, err
}
