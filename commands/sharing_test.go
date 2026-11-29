package commands_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/copera/copera-cli/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBoardChannelSharing(t *testing.T) {
	for _, domain := range []struct{ name, flag, path, participantKey string }{
		{"boards", "board", "/board/override", "participantIds"},
		{"channels", "channel", "/chat/channel/override", "participantUserIds"},
	} {
		t.Run(domain.name, func(t *testing.T) {
			access := `{"id":"override","ownerId":"owner","myRole":null,"canManageAccess":true,"generalAccess":{"access":"restricted","role":null},"participants":[{"id":"person","kind":"user","role":"viewer"}]}`
			srv := testutil.NewMockServer(t, testutil.MockRoutes{
				"GET " + domain.path + "/access": func(w http.ResponseWriter, r *http.Request) {
					w.Header().Set("Content-Type", "application/json")
					_, _ = w.Write([]byte(access))
				},
				"PATCH " + domain.path + "/participant/person": func(w http.ResponseWriter, r *http.Request) {
					var body map[string]string
					assert.NoError(t, json.NewDecoder(r.Body).Decode(&body))
					assert.Equal(t, map[string]string{"role": "viewer"}, body)
					_, _ = w.Write([]byte(access))
				},
				"POST " + domain.path + "/participants": func(w http.ResponseWriter, r *http.Request) {
					var body struct {
						Role               string   `json:"role"`
						ParticipantIDs     []string `json:"participantIds"`
						ParticipantUserIDs []string `json:"participantUserIds"`
					}
					assert.NoError(t, json.NewDecoder(r.Body).Decode(&body))
					assert.Equal(t, "viewer", body.Role)
					if domain.participantKey == "participantIds" {
						assert.Equal(t, []string{"person"}, body.ParticipantIDs)
					} else {
						assert.Equal(t, []string{"person"}, body.ParticipantUserIDs)
					}
					testutil.RespondJSON(w, http.StatusOK, struct {
						ChannelID          string   `json:"channelId"`
						BoardID            string   `json:"boardId"`
						ParticipantUserIDs []string `json:"participantUserIds"`
					}{"override", "override", []string{"person"}})
				},
			}.Handler())
			setupHome(t, srv.URL)
			for _, args := range [][]string{
				{domain.name, "access"},
				{domain.name, "participants", "set-role", "person", "--role", "viewer"},
				{domain.name, "participants", "add", "--participant", "person", "--role", "viewer"},
			} {
				args = append(args, "--"+domain.flag, "override", "--json")
				result := testutil.RunCommand(t, args, "")
				assert.Equal(t, 0, result.ExitCode, "%v: %s", args, result.Stderr)
				assert.True(t, json.Valid([]byte(result.Stdout)), result.Stdout)
			}
			result := testutil.RunCommand(t, []string{domain.name, "access", "--" + domain.flag, "override", "--output", "plain"}, "")
			assert.Equal(t, 0, result.ExitCode, result.Stderr)
			assert.Contains(t, result.Stdout, "owner")
			assert.Contains(t, result.Stdout, "person")
		})
	}
}

func TestBoardChannelSharingErrors(t *testing.T) {
	for _, domain := range []struct{ name, flag, path string }{{"boards", "board", "/board/override"}, {"channels", "channel", "/chat/channel/override"}} {
		t.Run(domain.name, func(t *testing.T) {
			srv := testutil.NewMockServer(t, testutil.MockRoutes{
				"GET " + domain.path + "/access": func(w http.ResponseWriter, r *http.Request) {
					testutil.RespondError(w, 403, "FORBIDDEN", "cannot manage")
				},
			}.Handler())
			setupHome(t, srv.URL)
			result := testutil.RunCommand(t, []string{domain.name, "access", "--" + domain.flag, "override", "--json"}, "")
			assert.Equal(t, 4, result.ExitCode)
			result = testutil.RunCommand(t, []string{domain.name, "participants", "set-role", "person", "--" + domain.flag, "override", "--json"}, "")
			assert.Equal(t, 2, result.ExitCode)
			assert.Contains(t, result.Stderr, "role")
		})
	}
}

func TestSharingNullRoleJSON(t *testing.T) {
	srv := testutil.NewMockServer(t, testutil.MockRoutes{"GET /chat/channel/override/access": func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"id":"override","myRole":null,"generalAccess":{"access":"restricted","role":null},"participants":[{"id":"person","kind":"user","role":null}]}`))
	}}.Handler())
	setupHome(t, srv.URL)
	result := testutil.RunCommand(t, []string{"channels", "access", "--channel", "override", "--json"}, "")
	require.Equal(t, 0, result.ExitCode, result.Stderr)
	assert.Contains(t, result.Stdout, `"myRole": null`)
	assert.Contains(t, result.Stdout, `"role": null`)
}
