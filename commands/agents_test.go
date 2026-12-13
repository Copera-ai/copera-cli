package commands_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/copera/copera-cli/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const agentID = "64c000000000000000000001"
const agentUser = "64c000000000000000000002"
const agentBase = "/native-agents/"
const agentURL = agentBase + agentID

type agentCase struct {
	args, method, suffix, body, response, stdin string
}

func runAgentCases(t *testing.T, cases []agentCase) {
	t.Helper()
	for _, tc := range cases {
		t.Run(tc.args, func(t *testing.T) {
			args := strings.Fields(tc.args)
			path := agentURL + tc.suffix
			switch args[0] {
			case "whoami", "list", "create":
				path = agentBase + tc.suffix
			}
			srv := testutil.NewMockServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, tc.method, r.Method)
				assert.Equal(t, path, r.URL.RequestURI())
				data, err := io.ReadAll(r.Body)
				assert.NoError(t, err)
				if tc.body != "" {
					assert.JSONEq(t, tc.body, string(data))
				} else {
					assert.Empty(t, data)
				}
				if strings.HasPrefix(tc.args, "skills get ") {
					fmt.Fprintf(w, `{"items":[%s]}`, tc.response)
				} else {
					io.WriteString(w, tc.response)
				}
			}))
			setupHome(t, srv.URL)
			res := testutil.RunCommand(t, append([]string{"agents", "--json"}, args...), tc.stdin)
			require.Equal(t, 0, res.ExitCode, res.Stderr)
			assert.JSONEq(t, tc.response, res.Stdout)
		})
	}
}

func TestAgentsProfile(t *testing.T) {
	const request = "12345678-1234-4234-8234-123456789012"
	const agent = `{"id":"` + agentID + `","channelId":"` + agentUser + `","name":"Ana","avatar":null,"description":null,"roleLine":null,"status":"pending","audience":"PERSONAL","ownerUserId":null,"createdByUserId":null,"weeklyBudgetBasisPoints":null,"memberCount":1}`
	runAgentCases(t, []agentCase{
		{"whoami", "GET", "setup/whoami", "", `{"userId":"` + agentUser + `","workspaceId":"` + agentID + `","canCreateAgents":false}`, ""},
		{"list --search Ana", "GET", "?search=Ana", "", `{"nodes":[` + agent + `],"hasNextPage":false,"endCursor":null}`, ""},
		{"get " + agentID, "GET", "", "", agent, ""},
		{"create --name Ana --bot visor:mint --request-id " + request + " --audience public --member " + agentUser + " --budget 10% --description Sales --role Lead", "POST", "", `{"requestId":"` + request + `","name":"Ana","avatar":{"family":"visor","color":"mint"},"memberIds":["` + agentUser + `"],"audience":"PUBLIC","weeklyBudgetBasisPoints":1000,"description":"Sales","roleLine":"Lead"}`, `{"installId":"` + agentID + `","channelId":"` + agentUser + `","status":"pending","replayed":false}`, ""},
		{"update " + agentID + " --name Ann --description=", "PATCH", "", `{"name":"Ann","description":""}`, `{"installId":"` + agentID + `","name":"Ann"}`, ""},
		{"pause " + agentID, "POST", "/pause", "", `{"status":"paused"}`, ""},
		{"resume " + agentID, "POST", "/resume", "", `{"status":"active"}`, ""},
		{"delete " + agentID + " --force --discard-secrets", "DELETE", "?confirmDiscardSecrets=true", "", `{"installId":"` + agentID + `"}`, ""},
	})
}

func TestAgentsResolution(t *testing.T) {
	const first = `{"id":"` + agentID + `","name":"Ana"}`
	const other = `{"id":"` + agentUser + `","name":"ANA"}`
	for _, tc := range []struct {
		name, nodes string
		code        int
	}{
		{"one", first + `,{"name":"Anna"}`, 0}, {"several", first + "," + other, 2}, {"none", `{"name":"Anabel"}`, 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := testutil.NewMockServer(t, testutil.MockRoutes{
				"GET " + agentBase: func(w http.ResponseWriter, r *http.Request) {
					assert.Equal(t, "ana", r.URL.Query().Get("search"))
					fmt.Fprintf(w, `{"nodes":[%s]}`, tc.nodes)
				},
				"GET " + agentURL: func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, first) },
			}.Handler())
			setupHome(t, srv.URL)
			res := testutil.RunCommand(t, []string{"agents", "get", "ana"}, "")
			require.Equal(t, tc.code, res.ExitCode, res.Stderr)
			if tc.code == 0 {
				assert.Contains(t, res.Stdout, agentID)
			}
			if tc.code == 2 {
				for _, value := range []string{agentID, agentUser, "Ana", "ANA"} {
					assert.Contains(t, res.Stderr, value)
				}
			}
		})
	}
}

func TestAgentsErrors(t *testing.T) {
	for _, tc := range []struct {
		args   string
		status int
		body   string
		code   int
		want   string
	}{
		{"knowledge add " + agentID + " --fact Open --audience public", 0, "", 2, "team"},
		{"knowledge add " + agentID + " --doc " + agentUser, 403, `{"code":"FORBIDDEN","cause":"missing_access_docs"}`, 4, "Add the access_docs permission to your token."},
		{"list", 400, `{"code":"INVALID","cause":"invalid_agent_cursor","message":"Invalid cursor"}`, 2, "Invalid cursor"},
		{"routines run " + agentID + " " + agentUser, 409, `{"reason":"paused","runningRunId":"run","resumeAt":"2026-12-14T08:00:00Z"}`, 5, "paused"},
		{"get", 0, "", 2, "<agent>"},
		{"delete " + agentID, 0, "", 2, "--force"},
		{"whoami", 403, `{"message":"Denied","code":"FORBIDDEN","cause":"agent_setup_credential_required"}`, 4, `The token needs the "Manage agents" permission (Settings → Personal tokens) and should not be kept on a computer where agents work.`},
		{"delete " + agentID + " --force", 409, `{"code":"INVALID_STATE","cause":"agent_has_vault_secrets","message":"Conflict"}`, 5, "--discard-secrets"},
	} {
		t.Run(tc.args, func(t *testing.T) {
			srv := testutil.NewMockServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if tc.status == 0 {
					t.Error("unexpected request")
					return
				}
				w.WriteHeader(tc.status)
				io.WriteString(w, tc.body)
			}))
			setupHome(t, srv.URL)
			res := testutil.RunCommand(t, strings.Fields("agents "+tc.args), "")
			assert.Equal(t, tc.code, res.ExitCode)
			var e struct {
				Message, Cause string
				Details        map[string]string
			}
			require.NoError(t, json.Unmarshal([]byte(res.Stderr), &e))
			assert.Contains(t, e.Message, tc.want)
			if tc.status != 0 {
				var body struct{ Cause string }
				require.NoError(t, json.Unmarshal([]byte(tc.body), &body))
				assert.Equal(t, body.Cause, e.Cause)
			}
			if strings.HasPrefix(tc.args, "routines run") {
				assert.Contains(t, e.Message, "2026-12-14T08:00:00Z")
				assert.Equal(t, "run", e.Details["runningRunId"])
				plain := testutil.RunCommand(t, strings.Fields("agents "+tc.args+" --output plain"), "")
				assert.Equal(t, e.Message, strings.TrimSpace(plain.Stderr))
			}
		})
	}
}
