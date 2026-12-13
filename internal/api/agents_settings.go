package api

import (
	"context"
	"net/http"
)

type AgentInstructions struct {
	Instructions    *string `json:"instructions"`
	Version         int     `json:"version"`
	UpdatedAt       *string `json:"updatedAt"`
	UpdatedByUserID *string `json:"updatedByUserId"`
}

type AgentInstructionsInput struct {
	Instructions    string `json:"instructions"`
	ExpectedVersion *int   `json:"expectedVersion,omitempty"`
}

type AgentInstructionsHistory struct {
	Nodes       []AgentInstructions `json:"nodes"`
	HasNextPage bool                `json:"hasNextPage"`
	EndCursor   *string             `json:"endCursor"`
}

type AgentRestoreInput struct {
	Version         int  `json:"version"`
	ExpectedVersion *int `json:"expectedVersion,omitempty"`
}

type AgentModel struct {
	Level  string `json:"level,omitempty"`
	Effort string `json:"effort,omitempty"`
}

type AgentSpeedInput struct {
	UltraFast bool `json:"ultraFast"`
}

type AgentSpeed struct {
	AgentSpeedInput
	Available bool `json:"available"`
}

type AgentBudget struct {
	WeeklyBasisPoints *int   `json:"weeklyBasisPoints"`
	OnLimit           string `json:"onLimit"`
}

func (c *Client) AgentInstructions(ctx context.Context, id string) (*AgentInstructions, error) {
	var result AgentInstructions
	err := c.do(ctx, http.MethodGet, agentPath(id)+"/instructions", nil, &result)
	return &result, err
}

func (c *Client) SetAgentInstructions(ctx context.Context, id string, input AgentInstructionsInput) (*AgentInstructions, error) {
	var result AgentInstructions
	err := c.do(ctx, http.MethodPut, agentPath(id)+"/instructions", input, &result)
	return &result, err
}

func (c *Client) AgentInstructionsHistory(ctx context.Context, id string) (*AgentInstructionsHistory, error) {
	var result AgentInstructionsHistory
	err := c.do(ctx, http.MethodGet, agentPath(id)+"/instructions/history", nil, &result)
	return &result, err
}

func (c *Client) RestoreAgentInstructions(ctx context.Context, id string, input AgentRestoreInput) (*AgentInstructions, error) {
	var result AgentInstructions
	err := c.do(ctx, http.MethodPost, agentPath(id)+"/instructions/restore", input, &result)
	return &result, err
}

func (c *Client) AgentModel(ctx context.Context, id string) (*AgentModel, error) {
	var result AgentModel
	err := c.do(ctx, http.MethodGet, agentPath(id)+"/model", nil, &result)
	return &result, err
}

func (c *Client) SetAgentModel(ctx context.Context, id string, input AgentModel) (*AgentModel, error) {
	var result AgentModel
	err := c.do(ctx, http.MethodPatch, agentPath(id)+"/model", input, &result)
	return &result, err
}

func (c *Client) AgentSpeed(ctx context.Context, id string) (*AgentSpeed, error) {
	var result AgentSpeed
	err := c.do(ctx, http.MethodGet, agentPath(id)+"/speed", nil, &result)
	return &result, err
}

func (c *Client) SetAgentSpeed(ctx context.Context, id string, input AgentSpeedInput) (*AgentSpeed, error) {
	var result AgentSpeed
	err := c.do(ctx, http.MethodPut, agentPath(id)+"/speed", input, &result)
	return &result, err
}

func (c *Client) AgentBudget(ctx context.Context, id string) (*AgentBudget, error) {
	var result AgentBudget
	err := c.do(ctx, http.MethodGet, agentPath(id)+"/budget", nil, &result)
	return &result, err
}

func (c *Client) SetAgentBudget(ctx context.Context, id string, input AgentBudget) (*AgentBudget, error) {
	var result AgentBudget
	err := c.do(ctx, http.MethodPut, agentPath(id)+"/budget", input, &result)
	return &result, err
}
