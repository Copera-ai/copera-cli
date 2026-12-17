package api

import (
	"context"
	"net/http"
	"net/url"
	"time"
)

// ArtifactParticipantsInput adds named internal people or teams without changing existing roles.
type ArtifactParticipantsInput struct {
	ParticipantIDs []string `json:"participantIds"`
	Role           string   `json:"role"`
}

type ArtifactParticipantsResult struct {
	AccessView
	AlreadyParticipants []AccessParticipant `json:"alreadyParticipants"`
}

type ArtifactParticipantRoleInput struct {
	Role string `json:"role"`
}

type ArtifactGeneralAccessInput struct {
	Access             string `json:"access"`
	Role               string `json:"role,omitempty"`
	RemoveParticipants bool   `json:"removeParticipants,omitempty"`
}

// ArtifactPublication is the current publication and any outstanding request.
type ArtifactPublication struct {
	ArtifactID         string                            `json:"artifactId"`
	PublishRevision    int                               `json:"publishRevision"`
	Published          bool                              `json:"published"`
	CurrentPublication *ArtifactCurrentPublication       `json:"currentPublication,omitempty"`
	ActiveRequest      *ArtifactActivePublicationRequest `json:"activeRequest,omitempty"`
	DraftHasChanges    bool                              `json:"draftHasChanges"`
	PublicLink         ArtifactPublicLink                `json:"publicLink"`
}

type ArtifactCurrentPublication struct {
	ID            string    `json:"id"`
	VersionID     string    `json:"versionId"`
	Version       int       `json:"version"`
	PublishedAt   time.Time `json:"publishedAt"`
	PublicRuntime *struct {
		DataCollections []string `json:"dataCollections"`
		AIEnabled       bool     `json:"aiEnabled"`
	} `json:"publicRuntime,omitempty"`
}

type ArtifactActivePublicationRequest struct {
	ID          string     `json:"id"`
	State       string     `json:"state"`
	RequestedAt time.Time  `json:"requestedAt"`
	FinishedAt  *time.Time `json:"finishedAt,omitempty"`
	FailureCode string     `json:"failureCode,omitempty"`
}

type ArtifactPublicLink struct {
	Active            bool    `json:"active"`
	Suspended         bool    `json:"suspended"`
	Displayable       bool    `json:"displayable"`
	PasswordProtected bool    `json:"passwordProtected"`
	LinkRevision      *int    `json:"linkRevision,omitempty"`
	URL               *string `json:"url"`
}

type ArtifactPublishFinding struct {
	Code     string `json:"code"`
	Path     string `json:"path"`
	PageID   string `json:"pageId,omitempty"`
	Blocking bool   `json:"blocking"`
}

type ArtifactPublishReviewSource struct {
	SourceID          string `json:"sourceId"`
	SafeLabel         string `json:"safeLabel"`
	PromotionRequired bool   `json:"promotionRequired"`
}

// ArtifactPublishPreview pins the exact version, build and safety review that will be published.
type ArtifactPublishPreview struct {
	ArtifactID              string                        `json:"artifactId"`
	VersionID               string                        `json:"versionId"`
	Version                 int                           `json:"version"`
	ExpectedPublishRevision int                           `json:"expectedPublishRevision"`
	ReviewDigest            string                        `json:"reviewDigest"`
	SnapshotDigest          string                        `json:"snapshotDigest"`
	BuildDigest             string                        `json:"buildDigest"`
	OutputDigest            string                        `json:"outputDigest"`
	Publishable             bool                          `json:"publishable"`
	Blockers                []string                      `json:"blockers"`
	Findings                []ArtifactPublishFinding      `json:"findings"`
	ReviewSources           []ArtifactPublishReviewSource `json:"reviewSources"`
}

// ArtifactPublishInput is deliberately limited to the reviewed publication and two affirmations.
type ArtifactPublishInput struct {
	VersionID               string `json:"versionId"`
	ExpectedPublishRevision int    `json:"expectedPublishRevision"`
	ReviewDigest            string `json:"reviewDigest"`
	SnapshotDigest          string `json:"snapshotDigest"`
	BuildDigest             string `json:"buildDigest"`
	OutputDigest            string `json:"outputDigest"`
	AuthorityConfirmed      bool   `json:"authorityConfirmed"`
	PrivacyConfirmed        bool   `json:"privacyConfirmed"`
	IdempotencyKey          string `json:"idempotencyKey"`
}

type ArtifactPublicationRequest struct {
	ID                      string     `json:"id"`
	ArtifactID              string     `json:"artifactId"`
	VersionID               string     `json:"versionId"`
	State                   string     `json:"state"`
	ExpectedPublishRevision int        `json:"expectedPublishRevision"`
	PublicationID           string     `json:"publicationId,omitempty"`
	FailureCode             string     `json:"failureCode,omitempty"`
	RequestedAt             time.Time  `json:"requestedAt"`
	FinishedAt              *time.Time `json:"finishedAt,omitempty"`
}

type ArtifactPageRename struct {
	PageID string `json:"pageId"`
	Title  string `json:"title"`
}

type ArtifactRenamePagesInput struct {
	Pages                []ArtifactPageRename `json:"pages"`
	BaseVersionID        string               `json:"baseVersionId"`
	ExpectedHeadRevision int                  `json:"expectedHeadRevision"`
	IdempotencyKey       string               `json:"idempotencyKey"`
	Tool                 string               `json:"tool,omitempty"`
	ChangeSummary        string               `json:"changeSummary,omitempty"`
}

func (c *Client) ArtifactAccess(ctx context.Context, id string) (*AccessView, error) {
	var out AccessView
	if err := c.do(ctx, http.MethodGet, artifactPath(id)+"/access", nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}
func (c *Client) ArtifactAddParticipants(ctx context.Context, id string, input ArtifactParticipantsInput) (*ArtifactParticipantsResult, error) {
	var out ArtifactParticipantsResult
	if err := c.do(ctx, http.MethodPost, artifactPath(id)+"/participants", input, &out); err != nil {
		return nil, err
	}
	return &out, nil
}
func (c *Client) ArtifactSetParticipantRole(ctx context.Context, id, participantID string, input ArtifactParticipantRoleInput) (*AccessView, error) {
	var out AccessView
	if err := c.do(ctx, http.MethodPatch, artifactPath(id)+"/participant/"+url.PathEscape(participantID), input, &out); err != nil {
		return nil, err
	}
	return &out, nil
}
func (c *Client) ArtifactRemoveParticipant(ctx context.Context, id, participantID string) (*AccessView, error) {
	var out AccessView
	if err := c.do(ctx, http.MethodDelete, artifactPath(id)+"/participant/"+url.PathEscape(participantID), nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}
func (c *Client) ArtifactGeneralAccess(ctx context.Context, id string, input ArtifactGeneralAccessInput) (*AccessView, error) {
	var out AccessView
	if err := c.do(ctx, http.MethodPut, artifactPath(id)+"/general-access", input, &out); err != nil {
		return nil, err
	}
	return &out, nil
}
func (c *Client) ArtifactPublication(ctx context.Context, id string) (*ArtifactPublication, error) {
	var out ArtifactPublication
	if err := c.do(ctx, http.MethodGet, artifactPath(id)+"/publication", nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}
func (c *Client) ArtifactPublishPreview(ctx context.Context, id, versionID string) (*ArtifactPublishPreview, error) {
	var out ArtifactPublishPreview
	query := url.Values{}
	if versionID != "" {
		query.Set("versionId", versionID)
	}
	if err := c.do(ctx, http.MethodGet, withQuery(artifactPath(id)+"/publish-preview", query), nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}
func (c *Client) ArtifactPublish(ctx context.Context, id string, input ArtifactPublishInput) (*ArtifactPublicationRequest, error) {
	var out ArtifactPublicationRequest
	if err := c.do(ctx, http.MethodPost, artifactPath(id)+"/publish", input, &out); err != nil {
		return nil, err
	}
	return &out, nil
}
func (c *Client) ArtifactPublishRequest(ctx context.Context, id, requestID string) (*ArtifactPublicationRequest, error) {
	var out ArtifactPublicationRequest
	if err := c.do(ctx, http.MethodGet, artifactPath(id)+"/publish-requests/"+url.PathEscape(requestID), nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}
func (c *Client) ArtifactPublicLink(ctx context.Context, id string) (*ArtifactPublicLink, error) {
	var out ArtifactPublicLink
	if err := c.do(ctx, http.MethodPost, artifactPath(id)+"/public-link", nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}
func (c *Client) ArtifactUnpublish(ctx context.Context, id string) (*ArtifactPublication, error) {
	var out ArtifactPublication
	if err := c.do(ctx, http.MethodPost, artifactPath(id)+"/unpublish", nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}
func (c *Client) ArtifactRenamePages(ctx context.Context, id string, input ArtifactRenamePagesInput) (*ArtifactPushResult, error) {
	var out ArtifactPushResult
	if err := c.do(ctx, http.MethodPatch, artifactPath(id)+"/pages", input, &out); err != nil {
		return nil, err
	}
	return &out, nil
}
