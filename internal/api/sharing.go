package api

import "context"

// AccessParticipant is a named user or team in a sharing response.
type AccessParticipant struct {
	ID   string  `json:"id"`
	Kind string  `json:"kind"`
	Role *string `json:"role"`
}

type GeneralAccess struct {
	Access string  `json:"access"`
	Role   *string `json:"role"`
	Locked bool    `json:"locked,omitempty"`
}

type PublicAccess struct {
	Enabled bool   `json:"enabled"`
	URL     string `json:"url,omitempty"`
}

// AccessView is the shared wire representation of an item's access.
// Roles are nullable for channels, including participants with no role flags.
type AccessView struct {
	ID              string              `json:"id"`
	OwnerID         string              `json:"ownerId"`
	MyRole          *string             `json:"myRole"`
	CanManageAccess bool                `json:"canManageAccess"`
	GeneralAccess   GeneralAccess       `json:"generalAccess"`
	Participants    []AccessParticipant `json:"participants"`
	Public          *PublicAccess       `json:"public,omitempty"`
	AccessRevision  *int                `json:"accessRevision,omitempty"`
	SubPageCount    *int                `json:"subPageCount,omitempty"`
}

func (c *Client) BoardAccess(ctx context.Context, boardID string) (*AccessView, error) {
	var result AccessView
	if err := c.do(ctx, "GET", "/board/"+boardID+"/access", nil, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

func (c *Client) BoardSetParticipantRole(ctx context.Context, boardID, participantID, role string) (*AccessView, error) {
	var result AccessView
	if err := c.do(ctx, "PATCH", "/board/"+boardID+"/participant/"+participantID, map[string]string{"role": role}, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

func (c *Client) ChannelAccess(ctx context.Context, channelID string) (*AccessView, error) {
	var result AccessView
	if err := c.do(ctx, "GET", "/chat/channel/"+channelID+"/access", nil, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

func (c *Client) ChannelSetParticipantRole(ctx context.Context, channelID, participantUserID, role string) (*AccessView, error) {
	var result AccessView
	if err := c.do(ctx, "PATCH", "/chat/channel/"+channelID+"/participant/"+participantUserID, map[string]string{"role": role}, &result); err != nil {
		return nil, err
	}
	return &result, nil
}
