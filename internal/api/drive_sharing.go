package api

import (
	"context"
	"net/http"
)

// DriveParticipantsInput adds named internal users or teams without changing existing roles.
type DriveParticipantsInput struct {
	ParticipantIDs []string `json:"participantIds"`
	Role           string   `json:"role"`
}

// DriveParticipantsResult includes the subtree sharing summary.
type DriveParticipantsResult struct {
	AccessView
	AlreadyParticipants []AccessParticipant `json:"alreadyParticipants"`
	DescendantsAffected int                 `json:"descendantsAffected"`
}

// DriveGeneralAccessInput controls workspace access to a Drive item.
type DriveGeneralAccessInput struct {
	Access string `json:"access"`
	Role   string `json:"role,omitempty"`
}

// DrivePublicLinkResult includes the number of items whose link was revoked.
type DrivePublicLinkResult struct {
	AccessView
	ItemsRevoked int `json:"itemsRevoked"`
}

// DriveOfficeInput creates a blank Office, Markdown, or PDF file.
type DriveOfficeInput struct {
	Name     string `json:"name"`
	Type     string `json:"type"`
	ParentID string `json:"parentId,omitempty"`
	Disk     string `json:"disk,omitempty"`
}

// DriveAbortResult reports whether a pending upload was aborted.
type DriveAbortResult struct {
	Aborted bool `json:"aborted"`
}

func (c *Client) DriveAccess(ctx context.Context, fileID string) (*AccessView, error) {
	var out AccessView
	if err := c.do(ctx, http.MethodGet, "/drive/files/"+fileID+"/access", nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) DriveAddParticipants(ctx context.Context, fileID string, input *DriveParticipantsInput) (*DriveParticipantsResult, error) {
	var out DriveParticipantsResult
	if err := c.do(ctx, http.MethodPost, "/drive/files/"+fileID+"/participants", input, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) DriveSetParticipantRole(ctx context.Context, fileID, participantID, role string) (*AccessView, error) {
	var out AccessView
	if err := c.do(ctx, http.MethodPatch, "/drive/files/"+fileID+"/participant/"+participantID, struct {
		Role string `json:"role"`
	}{role}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) DriveRemoveParticipant(ctx context.Context, fileID, participantID string, removeWithForeignContent bool) (*AccessView, error) {
	path := "/drive/files/" + fileID + "/participant/" + participantID
	if removeWithForeignContent {
		path += "?force=true"
	}
	var out AccessView
	if err := c.do(ctx, http.MethodDelete, path, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) DriveSetGeneralAccess(ctx context.Context, fileID string, input *DriveGeneralAccessInput) (*AccessView, error) {
	var out AccessView
	if err := c.do(ctx, http.MethodPut, "/drive/files/"+fileID+"/general-access", input, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) DriveEnablePublicLink(ctx context.Context, fileID string) (*AccessView, error) {
	var out AccessView
	if err := c.do(ctx, http.MethodPut, "/drive/files/"+fileID+"/public-link", nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) DriveRevokePublicLink(ctx context.Context, fileID string, includeDescendants bool) (*DrivePublicLinkResult, error) {
	var out DrivePublicLinkResult
	if err := c.do(ctx, http.MethodDelete, "/drive/files/"+fileID+"/public-link", struct {
		IncludeDescendants bool `json:"includeDescendants,omitempty"`
	}{includeDescendants}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) DriveCreateOffice(ctx context.Context, input *DriveOfficeInput) (*DriveFile, error) {
	var out DriveFile
	if err := c.do(ctx, http.MethodPost, "/drive/files/office", input, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) DriveMultipartAbort(ctx context.Context, fileID string) (*DriveAbortResult, error) {
	var out DriveAbortResult
	if err := c.do(ctx, http.MethodPost, "/drive/files/upload/multipart/abort", struct {
		FileID string `json:"fileId"`
	}{fileID}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}
