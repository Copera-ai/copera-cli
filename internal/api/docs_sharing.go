package api

import (
	"context"
	"net/http"
)

// DocParticipantsInput adds named users or teams without changing existing roles.
type DocParticipantsInput struct {
	ParticipantIDs []string `json:"participantIds"`
	Role           string   `json:"role"`
}

// DocParticipantsResponse reports existing participants as well as the resulting access.
type DocParticipantsResponse struct {
	AccessView
	AlreadyParticipants []AccessParticipant `json:"alreadyParticipants"`
}

// DocRemoveParticipantResponse reports access retained through teams.
type DocRemoveParticipantResponse struct {
	AccessView
	StillHasAccessVia []string `json:"stillHasAccessVia"`
}

// DocGeneralAccessInput controls workspace access to a document and its sub-pages.
type DocGeneralAccessInput struct {
	Access string `json:"access"`
	Role   string `json:"role,omitempty"`
}

// DocPublishInput explicitly includes sub-pages when requested.
type DocPublishInput struct {
	IncludeSubPages bool `json:"includeSubPages,omitempty"`
}

func (c *Client) DocAccess(ctx context.Context, docID string) (*AccessView, error) {
	var result AccessView
	if err := c.do(ctx, http.MethodGet, "/docs/"+docID+"/access", nil, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

func (c *Client) DocAddParticipants(ctx context.Context, docID string, input *DocParticipantsInput) (*DocParticipantsResponse, error) {
	var result DocParticipantsResponse
	if err := c.do(ctx, http.MethodPost, "/docs/"+docID+"/participants", input, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

func (c *Client) DocSetParticipantRole(ctx context.Context, docID, participantID, role string) (*AccessView, error) {
	var result AccessView
	body := struct {
		Role string `json:"role"`
	}{Role: role}
	if err := c.do(ctx, http.MethodPatch, "/docs/"+docID+"/participant/"+participantID, body, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

func (c *Client) DocRemoveParticipant(ctx context.Context, docID, participantID string) (*DocRemoveParticipantResponse, error) {
	var result DocRemoveParticipantResponse
	if err := c.do(ctx, http.MethodDelete, "/docs/"+docID+"/participant/"+participantID, nil, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

func (c *Client) DocSetGeneralAccess(ctx context.Context, docID string, input *DocGeneralAccessInput) (*AccessView, error) {
	var result AccessView
	if err := c.do(ctx, http.MethodPut, "/docs/"+docID+"/general-access", input, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

func (c *Client) DocPublish(ctx context.Context, docID string, input *DocPublishInput) (*AccessView, error) {
	var result AccessView
	if err := c.do(ctx, http.MethodPost, "/docs/"+docID+"/publish", input, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

func (c *Client) DocUnpublish(ctx context.Context, docID string) (*AccessView, error) {
	var result AccessView
	if err := c.do(ctx, http.MethodPost, "/docs/"+docID+"/unpublish", nil, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

func (c *Client) DocPublishUpdates(ctx context.Context, docID string, input *DocPublishInput) (*AccessView, error) {
	var result AccessView
	if err := c.do(ctx, http.MethodPost, "/docs/"+docID+"/publish/updates", input, &result); err != nil {
		return nil, err
	}
	return &result, nil
}
