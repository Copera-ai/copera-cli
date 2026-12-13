package commands_test

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/copera/copera-cli/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAgentsMembers(t *testing.T) {
	runAgentCases(t, []agentCase{
		{"members list " + agentID, "GET", "/members", "", `{"members":[{"userId":"` + agentUser + `","role":"ADMIN","isAgent":false}]}`, ""},
		{"members remove " + agentID + " --user " + agentUser + " --force", "PUT", "/members", `{"remove":[{"userId":"` + agentUser + `"}]}`, `{"applied":true}`, ""},
	})
}

func TestAgentsMembersAdd(t *testing.T) {
	const add = `"add":[{"userId":"` + agentUser + `"},{"teamId":"` + agentID + `"}]`
	for _, tc := range []struct {
		name, flags string
		code        int
	}{
		{"confirmed", "--yes", 0}, {"refused", "--no-input", 2}, {"changed", "--yes", 5},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := []string{}
			srv := testutil.NewMockServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls = append(calls, r.Method+" "+r.URL.Path)
				data, err := io.ReadAll(r.Body)
				assert.NoError(t, err)
				switch r.URL.Path {
				case "/workspace/members":
					assert.Equal(t, "ana@test.com", r.URL.Query().Get("q"))
					io.WriteString(w, `{"members":[{"_id":"`+agentID+`","email":"other@test.com"},{"_id":"`+agentUser+`","email":"Ana@test.com"}]}`)
				case agentURL + "/members/preview":
					assert.JSONEq(t, "{"+add+"}", string(data))
					io.WriteString(w, `{"diff":{"items":[{"name":"Payroll","kind":"board","via":"owner","gatedByFloor":false}],"truncated":false},"diffHash":"digest"}`)
				case agentURL + "/members":
					assert.JSONEq(t, `{`+add+`,"roles":[{"userId":"`+agentUser+`","role":"ADMIN"},{"teamId":"`+agentID+`","role":"ADMIN"}],"acknowledgedDiffHash":"digest"}`, string(data))
					if tc.code == 5 {
						w.WriteHeader(409)
						io.WriteString(w, `{"cause":"agent_access_diff_changed","code":"INVALID_STATE"}`)
						return
					}
					io.WriteString(w, `{"applied":true}`)
				default:
					t.Errorf("unexpected request %v", r.URL)
				}
			}))
			setupHome(t, srv.URL)
			res := testutil.RunCommand(t, strings.Fields("agents members add "+agentID+" --user ana@test.com --team "+agentID+" --role admin "+tc.flags), "yes\n")
			srv.Close()
			require.Equal(t, tc.code, res.ExitCode, res.Stderr)
			want := []string{"GET /workspace/members", "POST " + agentURL + "/members/preview"}
			if tc.code != 2 {
				want = append(want, "PUT "+agentURL+"/members")
			}
			assert.Equal(t, want, calls)
			assert.Contains(t, res.Stderr, "Payroll")
			switch tc.code {
			case 0:
				assert.JSONEq(t, `{"applied":true}`, res.Stdout)
			case 2:
				assert.True(t, json.Valid([]byte(res.Stderr)), res.Stderr)
				assert.Contains(t, res.Stderr, "--yes")
			case 5:
				assert.Contains(t, res.Stderr, "again")
			}
		})
	}
}
