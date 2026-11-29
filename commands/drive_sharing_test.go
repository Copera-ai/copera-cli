package commands_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/copera/copera-cli/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const driveAccessJSON = `{"id":"file1","ownerId":"owner","myRole":"owner","canManageAccess":true,"generalAccess":{"access":"restricted","role":null},"participants":[],"public":{"enabled":true,"url":"https://copera.ai/public/file1"},"alreadyParticipants":[],"descendantsAffected":2,"itemsRevoked":3}`

func TestDriveSharingCommands(t *testing.T) {
	tests := []struct {
		name               string
		args               []string
		route, body, query string
	}{
		{"access", []string{"access", "file1"}, "GET /drive/files/file1/access", "", ""},
		{"add", []string{"participants", "add", "file1", "--participant", "user1", "--participant", "team1", "--role", "editor"}, "POST /drive/files/file1/participants", `{"participantIds":["user1","team1"],"role":"editor"}`, ""},
		{"role", []string{"participants", "set-role", "file1", "user1", "--role", "viewer"}, "PATCH /drive/files/file1/participant/user1", `{"role":"viewer"}`, ""},
		{"remove", []string{"participants", "remove", "file1", "user1", "--force"}, "DELETE /drive/files/file1/participant/user1", "", ""},
		{"remove foreign", []string{"participants", "remove", "file1", "user1", "--force", "--remove-with-foreign-content"}, "DELETE /drive/files/file1/participant/user1", "", "force=true"},
		{"general", []string{"general-access", "file1", "--access", "workspace", "--role", "editor"}, "PUT /drive/files/file1/general-access", `{"access":"workspace","role":"editor"}`, ""},
		{"enable", []string{"public-link", "enable", "file1", "--yes"}, "PUT /drive/files/file1/public-link", "", ""},
		{"revoke", []string{"public-link", "revoke", "file1", "--force", "--include-descendants"}, "DELETE /drive/files/file1/public-link", `{"includeDescendants":true}`, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			called := false
			srv := testutil.NewMockServer(t, testutil.MockRoutes{tt.route: func(w http.ResponseWriter, r *http.Request) {
				called = true
				assert.Equal(t, tt.query, r.URL.RawQuery)
				if tt.body != "" {
					var body json.RawMessage
					require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
					assert.JSONEq(t, tt.body, string(body))
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(driveAccessJSON))
			}}.Handler())
			setupHome(t, srv.URL)
			res := testutil.RunCommand(t, append(append([]string{"drive"}, tt.args...), "--json"), "")
			assert.Equal(t, 0, res.ExitCode, res.Stderr)
			assert.True(t, called)
			assert.Contains(t, res.Stdout, `"id": "file1"`)
			if tt.name == "add" {
				assert.Contains(t, res.Stdout, `"descendantsAffected": 2`)
			}
			if tt.name == "revoke" {
				assert.Contains(t, res.Stdout, `"itemsRevoked": 3`)
			}
		})
	}
}

func TestDriveSharingConfirmation(t *testing.T) {
	for _, args := range [][]string{
		{"participants", "remove", "file1", "user1"},
		{"participants", "remove", "file1", "user1", "--remove-with-foreign-content"},
		{"public-link", "enable", "file1"},
		{"public-link", "revoke", "file1"},
	} {
		t.Run(args[0]+args[1], func(t *testing.T) {
			srv := testutil.NewMockServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { t.Error("must not call API without confirmation") }))
			setupHome(t, srv.URL)
			res := testutil.RunCommand(t, append(append([]string{"drive"}, args...), "--json", "--no-input"), "")
			assert.Equal(t, 2, res.ExitCode, res.Stderr)
			assert.Contains(t, res.Stderr, "confirmation")
		})
	}
}

func TestDriveSharingHumanAndError(t *testing.T) {
	srv := testutil.NewMockServer(t, testutil.MockRoutes{
		"GET /drive/files/file1/access": func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(driveAccessJSON)) },
		"GET /drive/files/denied/access": func(w http.ResponseWriter, r *http.Request) {
			testutil.RespondError(w, http.StatusForbidden, "FORBIDDEN", "cannot manage")
		},
	}.Handler())
	setupHome(t, srv.URL)
	res := testutil.RunCommand(t, []string{"drive", "access", "file1", "--output", "table"}, "")
	assert.Equal(t, 0, res.ExitCode, res.Stderr)
	assert.Contains(t, res.Stdout, "file1")
	assert.Contains(t, res.Stdout, "https://copera.ai/public/file1")
	res = testutil.RunCommand(t, []string{"drive", "access", "denied", "--json"}, "")
	assert.Equal(t, 4, res.ExitCode, res.Stderr)
}

func TestDriveWorkspacePlacement(t *testing.T) {
	for _, kind := range []string{"word", "excel", "powerpoint", "markdown", "pdf"} {
		t.Run(kind, func(t *testing.T) {
			srv := testutil.NewMockServer(t, testutil.MockRoutes{"POST /drive/files/office": func(w http.ResponseWriter, r *http.Request) {
				var body map[string]string
				require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
				assert.Equal(t, map[string]string{"name": "Report", "type": kind, "parentId": "parent1", "disk": "workspace"}, body)
				_, _ = w.Write([]byte(`{"_id":"new1","name":"Report","type":"file","disk":"workspace","isPublic":false,"sharedWith":4}`))
			}}.Handler())
			setupHome(t, srv.URL)
			res := testutil.RunCommand(t, []string{"drive", "new", "Report", "--type", kind, "--parent", "parent1", "--disk", "workspace", "--json"}, "")
			assert.Equal(t, 0, res.ExitCode, res.Stderr)
			assert.Contains(t, res.Stdout, `"sharedWith": 4`)
		})
	}
	t.Run("tree and mkdir", func(t *testing.T) {
		srv := testutil.NewMockServer(t, testutil.MockRoutes{
			"GET /drive/tree": func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, "workspace", r.URL.Query().Get("disk"))
				_, _ = w.Write([]byte(`{"root":[],"totalItems":0,"truncated":false}`))
			},
			"POST /drive/folders": func(w http.ResponseWriter, r *http.Request) {
				var body map[string]string
				require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
				assert.Equal(t, "workspace", body["disk"])
				_, _ = w.Write([]byte(`{"_id":"folder1","name":"Reports","type":"folder","isPublic":false,"sharedWith":4}`))
			},
		}.Handler())
		setupHome(t, srv.URL)
		for _, args := range [][]string{{"drive", "tree", "--disk", "workspace", "--json"}, {"drive", "mkdir", "Reports", "--disk", "workspace", "--json"}} {
			res := testutil.RunCommand(t, args, "")
			assert.Equal(t, 0, res.ExitCode, res.Stderr)
		}
	})
}

func TestDriveUploadAbort(t *testing.T) {
	for _, stage := range []string{"presigned", "parts", "finalize", "abort failure", "success"} {
		t.Run(stage, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "file.txt")
			require.NoError(t, os.WriteFile(path, []byte("hello"), 0600))
			aborted := false
			srv := testutil.NewMockServer(t, testutil.MockRoutes{
				"POST /drive/files/upload/multipart/start": func(w http.ResponseWriter, r *http.Request) {
					var body map[string]json.RawMessage
					require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
					assert.JSONEq(t, `"workspace"`, string(body["disk"]))
					_, _ = w.Write([]byte(`{"fileId":"pending1","uploadId":"upload1","fileKey":"key1"}`))
				},
				"POST /drive/files/upload/multipart/presigned-urls": func(w http.ResponseWriter, r *http.Request) {
					if stage == "presigned" {
						testutil.RespondError(w, 400, "INVALID", "failed presigned")
						return
					}
					_, _ = fmt.Fprintf(w, `{"parts":[{"signedUrl":"http://%s/part","PartNumber":1}]}`, r.Host)
				},
				"PUT /part": func(w http.ResponseWriter, r *http.Request) {
					if stage == "parts" {
						w.WriteHeader(400)
						return
					}
					w.Header().Set("ETag", `"etag"`)
					w.WriteHeader(200)
				},
				"POST /drive/files/upload/multipart/finalize": func(w http.ResponseWriter, r *http.Request) {
					if stage == "finalize" || stage == "abort failure" {
						testutil.RespondError(w, 400, "INVALID", "failed finalize")
						return
					}
					_, _ = w.Write([]byte(`{"_id":"complete1","name":"file.txt","type":"file"}`))
				},
				"POST /drive/files/upload/multipart/abort": func(w http.ResponseWriter, r *http.Request) {
					aborted = true
					if stage == "abort failure" {
						testutil.RespondError(w, 403, "FORBIDDEN", "failed cleanup")
						return
					}
					var body map[string]string
					require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
					assert.Equal(t, map[string]string{"fileId": "pending1"}, body)
					_, _ = w.Write([]byte(`{"aborted":true}`))
				},
			}.Handler())
			setupHome(t, srv.URL)
			res := testutil.RunCommand(t, []string{"drive", "upload", path, "--disk", "workspace", "--json"}, "")
			if stage == "success" {
				assert.Equal(t, 0, res.ExitCode, res.Stderr)
				assert.False(t, aborted)
			} else {
				assert.NotEqual(t, 0, res.ExitCode)
				assert.True(t, aborted, "pending upload must be aborted after %s failure", stage)
				if stage == "abort failure" {
					assert.Equal(t, 1, res.ExitCode, "original upload failure must keep its exit code")
					assert.Contains(t, res.Stderr, "upload_abort_failed")
					assert.Contains(t, res.Stderr, "failed finalize")
				}
			}
		})
	}
}
