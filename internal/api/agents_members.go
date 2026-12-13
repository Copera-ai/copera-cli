package api

import (
	"context"
	"net/http"
)

type AgentParticipant struct {
	UserID string `json:"userId,omitempty"`
	TeamID string `json:"teamId,omitempty"`
}

type AgentAssignment struct {
	AgentParticipant
	Role string `json:"role"`
}

type AgentMembers struct {
	Members []struct {
		AgentAssignment
		IsAgent bool `json:"isAgent"`
	} `json:"members"`
}

type AgentMembersPreviewInput struct {
	Add []AgentParticipant `json:"add"`
}

type AgentMembersPreview struct {
	Diff struct {
		Items []struct {
			Kind         string `json:"kind"`
			ID           string `json:"id"`
			Name         string `json:"name"`
			Via          string `json:"via"`
			GatedByFloor bool   `json:"gatedByFloor"`
		} `json:"items"`
		Truncated bool `json:"truncated"`
	} `json:"diff"`
	DiffHash string `json:"diffHash"`
}

type AgentMembersInput struct {
	Add                  []AgentParticipant `json:"add,omitempty"`
	Remove               []AgentParticipant `json:"remove,omitempty"`
	Roles                []AgentAssignment  `json:"roles,omitempty"`
	AcknowledgedDiffHash string             `json:"acknowledgedDiffHash,omitempty"`
}

type AgentMembersResult struct {
	Applied bool `json:"applied"`
}

func (c *Client) AgentMembers(ctx context.Context, id string) (*AgentMembers, error) {
	var result AgentMembers
	err := c.do(ctx, http.MethodGet, agentPath(id)+"/members", nil, &result)
	return &result, err
}

func (c *Client) PreviewAgentMembers(ctx context.Context, id string, input AgentMembersPreviewInput) (*AgentMembersPreview, error) {
	var result AgentMembersPreview
	err := c.do(ctx, http.MethodPost, agentPath(id)+"/members/preview", input, &result)
	return &result, err
}

func (c *Client) SetAgentMembers(ctx context.Context, id string, input AgentMembersInput) (*AgentMembersResult, error) {
	var result AgentMembersResult
	err := c.do(ctx, http.MethodPut, agentPath(id)+"/members", input, &result)
	return &result, err
}
