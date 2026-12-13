package commands_test

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/copera/copera-cli/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const folderProfile = `"name":"Ana","bot":{"family":"visor","color":"mint"}`
const folderOwner = "64c000000000000000000003"

func agentFolderServer(t *testing.T, reads map[string]string, write http.HandlerFunc) {
	t.Helper()
	srv := testutil.NewMockServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			if write == nil {
				t.Errorf("unexpected %s %s", r.Method, r.URL)
				w.WriteHeader(400)
				return
			}
			write(w, r)
			return
		}
		switch r.URL.Path {
		case agentBase + "setup/whoami":
			io.WriteString(w, `{"workspaceId":"ws","userId":"`+folderOwner+`","canCreateAgents":true}`)
		case agentURL:
			io.WriteString(w, `{"id":"`+agentID+`","name":"Ana","avatar":{"family":"visor","color":"mint"},"ownerUserId":"`+folderOwner+`","audience":"PERSONAL"}`)
		case "/workspace/members":
			io.WriteString(w, `{"members":[{"_id":"`+agentUser+`","email":"member@test.com"}]}`)
		default:
			value := reads[strings.TrimPrefix(r.URL.RequestURI(), agentURL)]
			if value == "" {
				value = "{}"
			}
			io.WriteString(w, value)
		}
	}))
	setupHome(t, srv.URL)
}

func TestAgentsApply(t *testing.T) {
	for _, tc := range []struct {
		name, extra, flags string
		code               int
		want               []string
	}{
		{"create and replay", "", "", 0, []string{"POST /native-agents/", "PUT /instructions"}},
		{"cleared description", `,"description":""`, "--agent " + agentID, 0, nil},
		{"dry run", "", "--dry-run", 0, nil},
		{"key then name", "", "--agent " + agentID, 0, []string{"PATCH /skills/one", "PATCH /skills/two"}},
		{"knowledge", `,"knowledge":{"audience":"customers","links":[{"kind":"doc","id":"ref","key":"doc"}]}`, "--agent " + agentID, 0, []string{"POST /knowledge", "PATCH /knowledge/k"}},
		{"prune keyed only", "", "--agent " + agentID + " --prune", 0, []string{"DELETE /skills/old", "DELETE /memories/old", "DELETE /knowledge/old"}},
		{"conflict", "", "--agent " + agentID, 5, []string{"PUT /instructions"}},
		{"typo", `,"settings":{"spede":"standard"}`, "", 2, nil},
		{"members", `,"members":[{"email":"member@test.com","role":"admin"}]`, "--agent " + agentID + " --no-input", 2, []string{"POST /members/preview"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			require.NoError(t, os.WriteFile(filepath.Join(dir, "agent.json"), []byte(`{"schemaVersion":1,`+folderProfile+tc.extra+`}`), 0600))
			reads := map[string]string{"/instructions": `{"instructions":"old","version":7}`}
			switch tc.name {
			case "create and replay", "dry run", "conflict":
				require.NoError(t, os.WriteFile(filepath.Join(dir, "instructions.md"), []byte("Hello"), 0600))
			case "key then name":
				require.NoError(t, os.Mkdir(filepath.Join(dir, "skills"), 0700))
				for key, name := range map[string]string{"first": "Other", "second": "Exact"} {
					require.NoError(t, os.WriteFile(filepath.Join(dir, "skills", key+".md"), []byte("---\nname: "+name+"\nwhen: Today\n---\n1. Read"), 0600))
				}
				reads["/brain/items?part=SKILLS"] = `{"items":[{"id":"two","key":"other","name":"Exact"},{"id":"three","key":"third","name":"Other"},{"id":"one","key":"first","name":"Old"}]}`
			case "knowledge":
				require.NoError(t, os.Mkdir(filepath.Join(dir, "knowledge"), 0700))
				require.NoError(t, os.WriteFile(filepath.Join(dir, "knowledge/facts.md"), []byte("## Hours\nOpen"), 0600))
				reads["/knowledge?include=text"] = `{"sources":[{"id":"k","key":"hours","kind":"fact","title":"Hours","text":"Open","audience":"team"}]}`
			case "prune keyed only":
				const items = `[{"id":"old","key":"old"},{"id":"unkeyed"},{"id":"learned","writtenBy":"agent"}]`
				reads["/brain/items?part=SKILLS"] = `{"items":` + items + `}`
				reads["/brain/items?part=LONG"] = `{"items":` + items + `}`
				reads["/knowledge?include=text"] = `{"sources":` + items + `}`
			}
			var writes []string
			agentFolderServer(t, reads, func(w http.ResponseWriter, r *http.Request) {
				route := r.Method + " " + strings.TrimPrefix(r.URL.Path, agentURL)
				writes = append(writes, route)
				body, _ := io.ReadAll(r.Body)
				switch route {
				case "POST /native-agents/":
					var input struct{ RequestID string }
					assert.NoError(t, json.Unmarshal(body, &input))
					assert.Regexp(t, "^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$", input.RequestID)
					io.WriteString(w, `{"installId":"`+agentID+`"}`)
				case "PUT /instructions":
					assert.JSONEq(t, `{"instructions":"Hello","expectedVersion":7}`, string(body))
					if tc.code == 5 {
						testutil.RespondError(w, 409, "CONFLICT", "stale")
						return
					}
					reads["/instructions"] = `{"instructions":"Hello","version":8}`
					io.WriteString(w, "{}")
				case "POST /knowledge":
					assert.JSONEq(t, `{"audience":"customers","items":[{"kind":"doc","documentId":"ref","key":"doc"}]}`, string(body))
					io.WriteString(w, "{}")
				case "PATCH /knowledge/k":
					assert.JSONEq(t, `{"audience":"customers"}`, string(body))
					io.WriteString(w, "{}")
				case "POST /members/preview":
					io.WriteString(w, `{"diff":{"items":[{"name":"Payroll"}]},"diffHash":"hash"}`)
				default:
					assert.NotContains(t, string(body), `"key"`)
					io.WriteString(w, "{}")
				}
			})
			args := append([]string{"agents", "apply", "-f", dir, "--json"}, strings.Fields(tc.flags)...)
			res := testutil.RunCommand(t, args, "")
			require.Equal(t, tc.code, res.ExitCode, res.Stderr)
			switch tc.name {
			case "create and replay":
				link := readFile(t, filepath.Join(dir, ".copera", "agent.json"))
				assert.Contains(t, link, agentID)
				assert.Contains(t, link, "instructions.md")
				res = testutil.RunCommand(t, args, "")
				require.Zero(t, res.ExitCode, res.Stderr)
				assert.Contains(t, res.Stdout, `"changes": []`)
			case "dry run":
				assert.Contains(t, res.Stdout, "instructions")
				assert.NoDirExists(t, filepath.Join(dir, ".copera"))
			case "conflict":
				assert.Contains(t, res.Stderr, "instructions.md")
			case "typo":
				assert.Contains(t, res.Stderr, "spede")
			case "members":
				assert.Contains(t, res.Stderr, "Payroll")
				assert.Contains(t, res.Stderr, "--yes")
			}
			assert.ElementsMatch(t, tc.want, writes)
		})
	}
}

func TestAgentsExport(t *testing.T) {
	const knowledge = `{"sources":[
		{"id":"k","kind":"fact","audience":"team","key":"hours","title":"Hours","text":"Open weekdays\n## Exceptions\nClosed on holidays","pinned":true},
		{"id":"t","kind":"text","audience":"team","key":"faq","title":"FAQ","text":"Answers"},
		{"id":"d","kind":"doc","audience":"team","documentId":"ref","key":"doc","text":"Private"},
		{"id":"a","kind":"text","audience":"customers","title":"About","text":"About us"},
		{"id":"b","kind":"fact","audience":"customers","key":"city","title":"City","text":"Paris","pinned":false},
		{"id":"c","kind":"doc","audience":"customers","key":"guide","documentId":"guide"},
		{"id":"e","kind":"url","audience":"customers","key":"site","url":"https://example.com"}
	]}`
	reads := map[string]string{
		"/instructions":                 `{"instructions":"Hello","version":2}`,
		"/brain/items?part=SKILLS":      `{"items":[{"writtenBy":"person","id":"s","key":"report","name":"Report","when":"Monday","steps":["Read"]},{"writtenBy":"agent","id":"a","name":"Learned","when":"Today","steps":["Read"]}]}`,
		"/brain/items?part=LONG":        `{"items":[{"writtenBy":"person","id":"m","title":"Hours","body":"Weekdays"},{"writtenBy":"agent","id":"b","title":"Learned","body":"Private"}]}`,
		"/brain/items?part=PERSONALITY": `{"items":[{"title":"Direct","text":"Be brief"}]}`,
		"/knowledge?include=text":       knowledge,
		"/members":                      `{"members":[{"userId":"` + folderOwner + `","role":"ADMIN"},{"userId":"` + agentUser + `","role":"MEMBER"}]}`,
		"/model":                        `{"level":"auto","effort":"high"}`,
		"/budget":                       `{"weeklyBasisPoints":1050,"onLimit":"ASK_ADMIN"}`,
		"/working-hours":                `{"status":"OK","timezone":"UTC","summary":"Mon to Fri 09:00 to 18:00"}`,
		"/access":                       `{"areas":[{"key":"access_boards","enabled":true}]}`,
		"/routines":                     `{"routines":[{"id":"r","name":"Report","goal":"Read","schedule":{"kind":"manual"}}]}`,
	}
	agentFolderServer(t, reads, nil)
	dir := t.TempDir()
	args := []string{"agents", "export", agentID, "-o", dir, "--json"}
	res := testutil.RunCommand(t, args, "")
	require.Zero(t, res.ExitCode, res.Stderr)
	manifest := readFile(t, filepath.Join(dir, "agent.json"))
	assert.Contains(t, manifest, `"audience": "customers"`)
	assert.Contains(t, manifest, `"audience": "team"`)
	facts := readFile(t, filepath.Join(dir, "knowledge", "facts.md"))
	assert.Contains(t, facts, "Open weekdays")
	assert.Contains(t, facts, "audience: team")
	assert.NotContains(t, facts, "audience: customers")
	assert.Contains(t, readFile(t, filepath.Join(dir, "knowledge/texts/faq.md")), "audience: team")
	assert.Contains(t, manifest, "member@test.com")
	assert.NotContains(t, manifest, folderOwner)
	assert.NotContains(t, manifest, "Private")
	assert.Contains(t, manifest, `"secretsNeeded": []`)
	for _, sub := range []string{"skills", "memory"} {
		files, err := os.ReadDir(filepath.Join(dir, sub))
		require.NoError(t, err)
		require.Len(t, files, 1)
		assert.NotContains(t, readFile(t, filepath.Join(dir, sub, files[0].Name())), "Learned")
	}
	res = testutil.RunCommand(t, []string{"agents", "apply", "-f", dir, "--dry-run", "--json"}, "")
	require.Zero(t, res.ExitCode, res.Stderr)
	assert.Contains(t, res.Stdout, `"changes": []`)
	assert.Equal(t, 5, testutil.RunCommand(t, args, "").ExitCode)
}

func TestAgentsApplyForgottenSkill(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "agent.json"), []byte(`{"schemaVersion":1,`+folderProfile+`}`), 0600))
	require.NoError(t, os.Mkdir(filepath.Join(dir, "skills"), 0700))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "skills", "report.md"), []byte("---\nname: Report\nwhen: Today\n---\n1. Read"), 0600))
	const path = "/skills/" + agentUser
	var writes []string
	agentFolderServer(t, nil, func(w http.ResponseWriter, r *http.Request) {
		route := r.Method + " " + strings.TrimPrefix(r.URL.Path, agentURL)
		writes = append(writes, route)
		switch route {
		case "POST /skills":
			w.WriteHeader(409)
			io.WriteString(w, `{"code":"ALREADY_EXISTS","cause":"brain_skill_name_forgotten","details":{"existingId":"`+agentUser+`"}}`)
		case "POST " + path + "/restore":
			io.WriteString(w, `{"id":"`+agentUser+`","key":null}`)
		case "PATCH " + path:
			body, err := io.ReadAll(r.Body)
			assert.NoError(t, err)
			assert.JSONEq(t, `{"name":"Report","when":"Today","steps":["Read"],"notes":""}`, string(body))
			io.WriteString(w, `{"id":"`+agentUser+`"}`)
		}
	})
	res := testutil.RunCommand(t, []string{"agents", "apply", "-f", dir, "--agent", agentID, "--json"}, "")
	require.Zero(t, res.ExitCode, res.Stderr)
	assert.Equal(t, []string{"POST /skills", "POST " + path + "/restore", "PATCH " + path}, writes)
	assert.Contains(t, res.Stderr, "key was dropped")
}
