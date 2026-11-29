package commands_test

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/copera/copera-cli/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDocsGeneratePlacement(t *testing.T) {
	const body = `{"format":"pdf","content":"Report","saveToDrive":true,"parentId":"folder1","disk":"workspace"}`
	const response = `{"driveSave":{"status":"saved","fileId":"file1","isPublic":false,"sharedWith":2}}`
	srv := testutil.NewMockServer(t, testutil.MockRoutes{"POST /documents/generate": func(w http.ResponseWriter, r *http.Request) {
		var got json.RawMessage
		require.NoError(t, json.NewDecoder(r.Body).Decode(&got))
		assert.JSONEq(t, body, string(got))
		_, _ = w.Write([]byte(response))
	}}.Handler())
	setupHome(t, srv.URL)
	result := testutil.RunCommand(t, []string{"docs", "generate", "--data", body, "--json"}, "")
	require.Equal(t, 0, result.ExitCode, result.Stderr)
	assert.JSONEq(t, response, result.Stdout)
}

const docAccessJSON = `{"id":"doc1","ownerId":"owner1","myRole":"admin","canManageAccess":true,"generalAccess":{"access":"restricted","role":null},"participants":[],"public":{"enabled":true,"url":"https://copera.ai/p/doc1"},"subPageCount":2}`

func TestDocsSharingCommands(t *testing.T) {
	cases := []struct {
		name   string
		args   []string
		method string
		path   string
		body   string
	}{
		{"access", []string{"access", "doc1"}, "GET", "/docs/doc1/access", ""},
		{"add", []string{"participants", "add", "--doc", "doc1", "--participant", "user1", "--participant", "team1", "--role", "editor"}, "POST", "/docs/doc1/participants", `{"participantIds":["user1","team1"],"role":"editor"}`},
		{"set-role", []string{"participants", "set-role", "user1", "--doc", "doc1", "--role", "commenter"}, "PATCH", "/docs/doc1/participant/user1", `{"role":"commenter"}`},
		{"remove", []string{"participants", "remove", "user1", "--doc", "doc1", "--force"}, "DELETE", "/docs/doc1/participant/user1", ""},
		{"general-access", []string{"general-access", "doc1", "--access", "workspace", "--role", "viewer"}, "PUT", "/docs/doc1/general-access", `{"access":"workspace","role":"viewer"}`},
		{"publish", []string{"publish", "doc1", "--yes", "--include-sub-pages"}, "POST", "/docs/doc1/publish", `{"includeSubPages":true}`},
		{"unpublish", []string{"unpublish", "doc1", "--force"}, "POST", "/docs/doc1/unpublish", ""},
		{"publish-updates", []string{"publish-updates", "doc1", "--include-sub-pages"}, "POST", "/docs/doc1/publish/updates", `{"includeSubPages":true}`},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			calls := 0
			response := docAccessJSON
			if tt.name == "add" {
				response = strings.TrimSuffix(response, "}") + `,"alreadyParticipants":[]}`
			}
			if tt.name == "remove" {
				response = strings.TrimSuffix(response, "}") + `,"stillHasAccessVia":[]}`
			}
			srv := testutil.NewMockServer(t, testutil.MockRoutes{tt.method + " " + tt.path: func(w http.ResponseWriter, r *http.Request) {
				calls++
				if tt.body != "" {
					var body json.RawMessage
					require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
					assert.JSONEq(t, tt.body, string(body))
				}
				w.Header().Set("Content-Type", "application/json")
				_, err := w.Write([]byte(response))
				require.NoError(t, err)
			}}.Handler())
			setupHome(t, srv.URL)
			args := append([]string{"docs"}, tt.args...)
			args = append(args, "--json")
			result := testutil.RunCommand(t, args, "")
			require.Equal(t, 0, result.ExitCode, result.Stderr)
			assert.JSONEq(t, response, result.Stdout)
			assert.Equal(t, 1, calls)
		})
	}
}

func TestDocsSharingConfirmations(t *testing.T) {
	for _, args := range [][]string{{"participants", "remove", "user1", "--doc", "doc1"}, {"unpublish", "doc1"}, {"publish", "doc1"}} {
		t.Run(args[0], func(t *testing.T) {
			calls := 0
			srv := testutil.NewMockServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls++; w.WriteHeader(http.StatusInternalServerError) }))
			setupHome(t, srv.URL)
			result := testutil.RunCommand(t, append(append([]string{"docs"}, args...), "--json", "--no-input"), "")
			assert.Equal(t, 2, result.ExitCode, result.Stderr)
			assert.Zero(t, calls)
		})
	}
}

func TestDocsSharingHumanAndErrors(t *testing.T) {
	cases := []struct {
		name   string
		status int
		exit   int
	}{{"human", 200, 0}, {"permission", 403, 4}, {"conflict", 409, 5}}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			srv := testutil.NewMockServer(t, testutil.MockRoutes{"GET /docs/doc1/access": func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tt.status)
				body := docAccessJSON
				if tt.status != 200 {
					body = `{"message":"sharing refused","code":"FORBIDDEN"}`
				}
				_, err := w.Write([]byte(body))
				require.NoError(t, err)
			}}.Handler())
			setupHome(t, srv.URL)
			result := testutil.RunCommand(t, []string{"docs", "access", "doc1", "--output", "table"}, "")
			assert.Equal(t, tt.exit, result.ExitCode, result.Stderr)
			if tt.exit == 0 {
				assert.Contains(t, result.Stdout, "doc1")
				assert.Contains(t, result.Stdout, "https://copera.ai/p/doc1")
			}
		})
	}
}

func TestDocsSharingValidation(t *testing.T) {
	cases := [][]string{
		{"access"},
		{"participants", "add", "--doc", "doc1", "--participant", "user1", "--role", "admin"},
		{"participants", "add", "--doc", "doc1", "--role", "viewer"},
		{"participants", "set-role", "user1", "--doc", "doc1", "--role", "admin"},
		{"general-access", "doc1", "--access", "workspace"},
		{"general-access", "doc1", "--access", "invalid"},
	}
	for _, args := range cases {
		t.Run(args[0], func(t *testing.T) {
			calls := 0
			srv := testutil.NewMockServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls++ }))
			setupHome(t, srv.URL)
			result := testutil.RunCommand(t, append(append([]string{"docs"}, args...), "--json"), "")
			assert.Equal(t, 2, result.ExitCode, result.Stderr)
			assert.Zero(t, calls)
		})
	}
}

func TestDocsSharingProfileDefaultsAndOverride(t *testing.T) {
	paths := []string{}
	srv := testutil.NewMockServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		_, err := w.Write([]byte(docAccessJSON))
		require.NoError(t, err)
	}))
	home := setupHome(t, srv.URL)
	testutil.WriteTempConfigAt(t, filepath.Join(home, ".copera.toml"), `[profiles.default]
token = "tok_test_fake"
doc_id = "default-doc"
[api]
base_url = "`+srv.URL+`"
`)
	result := testutil.RunCommand(t, []string{"docs", "access", "--json"}, "")
	require.Zero(t, result.ExitCode, result.Stderr)
	result = testutil.RunCommand(t, []string{"docs", "participants", "set-role", "user1", "--doc", "override-doc", "--role", "editor", "--json"}, "")
	require.Zero(t, result.ExitCode, result.Stderr)
	assert.Equal(t, []string{"/docs/default-doc/access", "/docs/override-doc/participant/user1"}, paths)
}

func TestDocsSharingMissingToken(t *testing.T) {
	home := t.TempDir()
	testutil.SetEnv(t, "HOME", home)
	testutil.SetEnv(t, "COPERA_CLI_AUTH_TOKEN", "")
	result := testutil.RunCommand(t, []string{"docs", "access", "doc1", "--json"}, "")
	assert.Equal(t, 4, result.ExitCode, result.Stderr)
}

func TestDocsDeleteDescribesAdminAndRestoration(t *testing.T) {
	result := testutil.RunCommand(t, []string{"docs", "delete", "--help"}, "")
	require.Zero(t, result.ExitCode, result.Stderr)
	assert.Contains(t, result.Stdout, "workspace admin")
	assert.Contains(t, result.Stdout, "document admin")
	assert.Contains(t, result.Stdout, "restored")
}
