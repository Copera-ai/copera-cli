package api

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBoardChannelSharingClient(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		name, method, path string
		call               func(*Client) (*AccessView, error)
	}{
		{"board access", "GET", "/board/board1/access", func(c *Client) (*AccessView, error) { return c.BoardAccess(ctx, "board1") }},
		{"board role", "PATCH", "/board/board1/participant/person1", func(c *Client) (*AccessView, error) {
			return c.BoardSetParticipantRole(ctx, "board1", "person1", "role1")
		}},
		{"channel access", "GET", "/chat/channel/channel1/access", func(c *Client) (*AccessView, error) { return c.ChannelAccess(ctx, "channel1") }},
		{"channel role", "PATCH", "/chat/channel/channel1/participant/person1", func(c *Client) (*AccessView, error) {
			return c.ChannelSetParticipantRole(ctx, "channel1", "person1", "role1")
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client, cleanup := testClient(func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, tc.method, r.Method)
				assert.Equal(t, tc.path, r.URL.Path)
				if tc.method == "PATCH" {
					var body map[string]string
					assert.NoError(t, json.NewDecoder(r.Body).Decode(&body))
					assert.Equal(t, map[string]string{"role": "role1"}, body)
				}
				_, _ = w.Write([]byte(`{"id":"item1","ownerId":"owner1","myRole":null,"canManageAccess":true,"generalAccess":{"access":"restricted","role":null},"participants":[{"id":"person1","kind":"user","role":null}]}`))
			})
			defer cleanup()
			result, err := tc.call(client)
			require.NoError(t, err)
			assert.Equal(t, "item1", result.ID)
			assert.Nil(t, result.MyRole)
			assert.Nil(t, result.GeneralAccess.Role)
			require.Len(t, result.Participants, 1)
			assert.Nil(t, result.Participants[0].Role)
		})
	}
}

func TestBoardChannelAddRoleClient(t *testing.T) {
	client, cleanup := testClient(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Role               string   `json:"role"`
			ParticipantIDs     []string `json:"participantIds"`
			ParticipantUserIDs []string `json:"participantUserIds"`
		}
		assert.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		assert.Equal(t, "viewer", body.Role)
		if r.URL.Path == "/board/b1/participants" {
			assert.Equal(t, []string{"person1"}, body.ParticipantIDs)
			_, _ = w.Write([]byte(`{"boardId":"b1","participantUserIds":["person1"],"updated":["person1"],"skipped":[{"participantId":"person2","reason":"not_added"}],"roleAssignments":[{"participantId":"person1","roleId":null}]}`))
		} else {
			assert.Equal(t, "/chat/channel/c1/participants", r.URL.Path)
			assert.Equal(t, []string{"person1"}, body.ParticipantUserIDs)
			_, _ = w.Write([]byte(`{"channelId":"c1","participantUserIds":["person1"],"alreadyParticipants":[{"id":"person1","kind":"user","role":"viewer"}]}`))
		}
	})
	defer cleanup()
	board, err := client.BoardAddParticipants(context.Background(), "b1", &AddParticipantsInput{ParticipantIDs: []string{"person1"}, Role: "viewer"})
	require.NoError(t, err)
	assert.Equal(t, []string{"person1"}, board.Updated)
	require.Len(t, board.RoleAssignments, 1)
	assert.Nil(t, board.RoleAssignments[0].RoleID)
	require.Len(t, board.Skipped, 1)
	assert.Equal(t, "not_added", board.Skipped[0].Reason)
	channel, err := client.ChannelAddParticipants(context.Background(), "c1", &ChannelParticipantsInput{ParticipantUserIDs: []string{"person1"}, Role: "viewer"})
	require.NoError(t, err)
	require.Len(t, channel.AlreadyParticipants, 1)
	assert.Equal(t, "viewer", *channel.AlreadyParticipants[0].Role)
}
