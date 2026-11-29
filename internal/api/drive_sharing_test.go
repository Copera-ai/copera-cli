package api

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDriveSharingClient(t *testing.T) {
	ctx := context.Background()
	tests := []struct {
		name, method, path, body, response string
		call                               func(*Client) error
	}{
		{"access", "GET", "/drive/files/file1/access", "", `{"id":"file1","canManageAccess":true}`, func(c *Client) error {
			v, e := c.DriveAccess(ctx, "file1")
			if e == nil {
				assert.Equal(t, "file1", v.ID)
			}
			return e
		}},
		{"add", "POST", "/drive/files/file1/participants", `{"participantIds":["user1"],"role":"editor"}`, `{"id":"file1","descendantsAffected":2,"alreadyParticipants":[{"id":"team1","kind":"team","role":"viewer"}]}`, func(c *Client) error {
			v, e := c.DriveAddParticipants(ctx, "file1", &DriveParticipantsInput{ParticipantIDs: []string{"user1"}, Role: "editor"})
			if e == nil {
				assert.Equal(t, 2, v.DescendantsAffected)
				assert.Len(t, v.AlreadyParticipants, 1)
			}
			return e
		}},
		{"role", "PATCH", "/drive/files/file1/participant/user1", `{"role":"viewer"}`, `{"id":"file1"}`, func(c *Client) error { _, e := c.DriveSetParticipantRole(ctx, "file1", "user1", "viewer"); return e }},
		{"remove", "DELETE", "/drive/files/file1/participant/user1", "", `{"id":"file1"}`, func(c *Client) error { _, e := c.DriveRemoveParticipant(ctx, "file1", "user1", false); return e }},
		{"remove foreign", "DELETE", "/drive/files/file1/participant/user1?force=true", "", `{"id":"file1"}`, func(c *Client) error { _, e := c.DriveRemoveParticipant(ctx, "file1", "user1", true); return e }},
		{"general", "PUT", "/drive/files/file1/general-access", `{"access":"workspace","role":"editor"}`, `{"id":"file1"}`, func(c *Client) error {
			_, e := c.DriveSetGeneralAccess(ctx, "file1", &DriveGeneralAccessInput{Access: "workspace", Role: "editor"})
			return e
		}},
		{"enable", "PUT", "/drive/files/file1/public-link", "", `{"id":"file1","public":{"enabled":true,"url":"https://copera.ai/public/file1"}}`, func(c *Client) error { _, e := c.DriveEnablePublicLink(ctx, "file1"); return e }},
		{"revoke", "DELETE", "/drive/files/file1/public-link", `{"includeDescendants":true}`, `{"id":"file1","itemsRevoked":3}`, func(c *Client) error {
			v, e := c.DriveRevokePublicLink(ctx, "file1", true)
			if e == nil {
				assert.Equal(t, 3, v.ItemsRevoked)
			}
			return e
		}},
		{"office", "POST", "/drive/files/office", `{"name":"Report","type":"word","parentId":"folder1","disk":"workspace"}`, `{"_id":"file1","name":"Report","disk":"workspace","isPublic":false,"sharedWith":2}`, func(c *Client) error {
			v, e := c.DriveCreateOffice(ctx, &DriveOfficeInput{Name: "Report", Type: "word", ParentID: "folder1", Disk: "workspace"})
			if e == nil {
				assert.Equal(t, "file1", v.ID)
				assert.Equal(t, 2, v.SharedWith)
				assert.Equal(t, "workspace", v.Disk)
			}
			return e
		}},
		{"abort", "POST", "/drive/files/upload/multipart/abort", `{"fileId":"pending1"}`, `{"aborted":true}`, func(c *Client) error {
			v, e := c.DriveMultipartAbort(ctx, "pending1")
			if e == nil {
				assert.True(t, v.Aborted)
			}
			return e
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client, cleanup := testClient(func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, tt.method, r.Method)
				assert.Equal(t, tt.path, r.URL.RequestURI())
				if tt.body != "" {
					var body json.RawMessage
					require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
					assert.JSONEq(t, tt.body, string(body))
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(tt.response))
			})
			defer cleanup()
			require.NoError(t, tt.call(client))
		})
	}
}

func TestDriveSharingClientAPIError(t *testing.T) {
	client, cleanup := testClient(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusConflict)
		_, _ = w.Write([]byte(`{"message":"foreign content","code":"INVALID_STATE","reason":"foreign_content"}`))
	})
	defer cleanup()
	_, err := client.DriveRemoveParticipant(context.Background(), "file1", "user1", false)
	var apiErr *APIError
	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, 5, apiErr.ExitCode())
}

func TestDrivePlacementClient(t *testing.T) {
	ctx := context.Background()
	client, cleanup := testClient(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/drive/tree":
			assert.Equal(t, "workspace", r.URL.Query().Get("disk"))
			assert.Equal(t, "folder1", r.URL.Query().Get("parentId"))
			_, _ = w.Write([]byte(`{"root":[],"totalItems":0}`))
		case "/drive/files/upload/multipart/start":
			var body MultipartStartRequest
			require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
			assert.Equal(t, "workspace", body.Disk)
			_, _ = w.Write([]byte(`{"fileId":"pending1","uploadId":"upload1","fileKey":"key1","isPublic":false,"parentIsPublic":true}`))
		case "/drive/folders":
			var body CreateFolderRequest
			require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
			assert.Equal(t, "workspace", body.Disk)
			_, _ = w.Write([]byte(`{"_id":"folder2","disk":"workspace","isPublic":false,"sharedWith":2}`))
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
	})
	defer cleanup()
	_, err := client.DriveTree(ctx, "folder1", 2, "workspace")
	require.NoError(t, err)
	start, err := client.DriveMultipartStart(ctx, &MultipartStartRequest{FileName: "Report", FileSize: 20, MimeType: "text/plain", Disk: "workspace"})
	require.NoError(t, err)
	assert.Equal(t, "pending1", start.FileID)
	assert.True(t, start.ParentIsPublic)
	folder, err := client.DriveFolderCreate(ctx, &CreateFolderRequest{Name: "Reports", Disk: "workspace"})
	require.NoError(t, err)
	assert.Equal(t, 2, folder.SharedWith)
}
