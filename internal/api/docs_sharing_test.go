package api

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDocSharingClient(t *testing.T) {
	ctx := context.Background()
	cases := []struct {
		name, method, path, body, response string
		call                               func(*Client) error
	}{
		{"access", "GET", "/docs/doc1/access", "", `{"id":"doc1","myRole":"admin","generalAccess":{"access":"restricted","role":null},"participants":[],"public":{"enabled":false},"subPageCount":2}`, func(c *Client) error {
			result, err := c.DocAccess(ctx, "doc1")
			if err == nil {
				assert.Equal(t, "doc1", result.ID)
				assert.Equal(t, "admin", *result.MyRole)
				require.NotNil(t, result.SubPageCount)
				assert.Equal(t, 2, *result.SubPageCount)
			}
			return err
		}},
		{"add", "POST", "/docs/doc1/participants", `{"participantIds":["user1","team1"],"role":"commenter"}`, `{"id":"doc1","alreadyParticipants":[{"id":"user1","kind":"user","role":"editor"}]}`, func(c *Client) error {
			result, err := c.DocAddParticipants(ctx, "doc1", &DocParticipantsInput{ParticipantIDs: []string{"user1", "team1"}, Role: "commenter"})
			if err == nil {
				require.Len(t, result.AlreadyParticipants, 1)
				assert.Equal(t, "editor", *result.AlreadyParticipants[0].Role)
			}
			return err
		}},
		{"set-role", "PATCH", "/docs/doc1/participant/user1", `{"role":"viewer"}`, `{"id":"doc1"}`, func(c *Client) error { _, err := c.DocSetParticipantRole(ctx, "doc1", "user1", "viewer"); return err }},
		{"remove", "DELETE", "/docs/doc1/participant/user1", "", `{"id":"doc1","stillHasAccessVia":["team1"]}`, func(c *Client) error {
			result, err := c.DocRemoveParticipant(ctx, "doc1", "user1")
			if err == nil {
				assert.Equal(t, []string{"team1"}, result.StillHasAccessVia)
			}
			return err
		}},
		{"general-access", "PUT", "/docs/doc1/general-access", `{"access":"workspace","role":"editor"}`, `{"id":"doc1"}`, func(c *Client) error {
			_, err := c.DocSetGeneralAccess(ctx, "doc1", &DocGeneralAccessInput{Access: "workspace", Role: "editor"})
			return err
		}},
		{"publish", "POST", "/docs/doc1/publish", `{"includeSubPages":true}`, `{"id":"doc1","public":{"enabled":true,"url":"https://copera.ai/p/doc1"}}`, func(c *Client) error {
			result, err := c.DocPublish(ctx, "doc1", &DocPublishInput{IncludeSubPages: true})
			if err == nil {
				require.NotNil(t, result.Public)
				assert.Equal(t, "https://copera.ai/p/doc1", result.Public.URL)
			}
			return err
		}},
		{"unpublish", "POST", "/docs/doc1/unpublish", "", `{"id":"doc1"}`, func(c *Client) error { _, err := c.DocUnpublish(ctx, "doc1"); return err }},
		{"updates", "POST", "/docs/doc1/publish/updates", `{"includeSubPages":true}`, `{"id":"doc1"}`, func(c *Client) error {
			_, err := c.DocPublishUpdates(ctx, "doc1", &DocPublishInput{IncludeSubPages: true})
			return err
		}},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			calls := 0
			client, cleanup := testClient(func(w http.ResponseWriter, r *http.Request) {
				calls++
				assert.Equal(t, tt.method, r.Method)
				assert.Equal(t, tt.path, r.URL.Path)
				if tt.body != "" {
					var body json.RawMessage
					require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
					assert.JSONEq(t, tt.body, string(body))
				}
				w.Header().Set("Content-Type", "application/json")
				_, err := w.Write([]byte(tt.response))
				require.NoError(t, err)
			})
			defer cleanup()
			require.NoError(t, tt.call(client))
			assert.Equal(t, 1, calls)
		})
	}
}
