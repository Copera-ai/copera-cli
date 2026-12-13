package commands_test

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/copera/copera-cli/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAgentsOpsComputerNeedsYes(t *testing.T) {
	srv := testutil.NewMockServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
	}))
	setupHome(t, srv.URL)
	res := testutil.RunCommand(t, []string{"agents", "computers", "add", "111111111111111111111111", "222222222222222222222222", "--no-input"}, "yes\n")
	assert.Equal(t, 2, res.ExitCode)
	assert.Contains(t, res.Stderr, "--yes")
}

func TestAgentsOps(t *testing.T) {
	const other = "222222222222222222222222"
	const pair = agentID + " " + other
	const access = `{"areas":[{"key":"access_boards","enabled":true}]}`
	const routine = `{"id":"` + other + `","name":"Digest","goal":"Read tasks","status":"active","schedule":{"kind":"manual"},"nextRunAt":null,"resumeAt":null,"pausedReason":null,"browserConsentNeeded":false}`
	const create = `{"name":"Digest","goal":"Read tasks","scheduleKind":"manual"}`
	const update = `{"resumeAt":null,"name":"Digest","dayOfWeek":0,"policy":{"notifyOwnerOnFailure":false}}`
	const hours = `{"installId":"` + agentID + `","status":"NONE","calendarId":null,"calendarName":null,"timezone":null,"summary":null,"daysOff":[],"offUntil":null,"shiftState":null,"closesAt":null,"nextWindowAt":null,"holidayName":null}`
	const setHours = `{"hours":{"timezone":"UTC","days":[1,2,3],"start":"09:00","end":"17:00"}}`
	file := filepath.Join(t.TempDir(), "routine.json")
	require.NoError(t, os.WriteFile(file, []byte(create), 0600))
	runAgentCases(t, []agentCase{
		{"access get " + agentID, "GET", "/access", "", access, ""},
		{"access set " + agentID + " access_boards on", "PUT", "/access/access_boards", `{"enabled":true}`, access, ""},
		{"channel-access set " + pair + " off", "PUT", "/channels/" + other + "/access", `{"answersWithOwnerAccess":false}`, `{"answersWithOwnerAccess":false}`, ""},
		{"computers list " + agentID, "GET", "/computers", "", `{"computers":[]}`, ""},
		{"computers available " + agentID, "GET", "/computers/available", "", `{"computers":[]}`, ""},
		{"computers add " + pair + " --yes", "PUT", "/computers/" + other, `{"acknowledge":true}`, `{"computeChannelId":"` + other + `","joined":true}`, ""},
		{"computers remove " + pair + " --force", "DELETE", "/computers/" + other, "", `{"computeChannelId":"` + other + `","joined":false}`, ""},
		{"routines list " + agentID, "GET", "/routines", "", `{"routines":[` + routine + `]}`, ""},
		{"routines create " + agentID + " -f " + file, "POST", "/routines", create, routine, ""},
		{"routines update " + pair, "PATCH", "/routines/" + other, update, routine, update},
		{"routines run " + pair, "POST", "/routines/" + other + "/run", "", `{"status":"started","runId":"` + other + `","installId":"` + agentID + `"}`, ""},
		{"routines pause " + pair, "POST", "/routines/" + other + "/pause", "", routine, ""},
		{"routines resume " + pair, "POST", "/routines/" + other + "/resume", "", routine, ""},
		{"routines delete " + pair + " --force", "DELETE", "/routines/" + other, "", `{"success":true}`, ""},
		{"hours get " + agentID, "GET", "/working-hours", "", hours, ""},
		{"hours set " + agentID, "PUT", "/working-hours", setHours, hours, setHours},
		{"hours clear " + agentID + " --force", "DELETE", "/working-hours", "", hours, ""},
		{"hours days-off " + agentID + " --add 2027-01-01 --remove 2027-01-02", "PUT", "/working-hours/days-off", `{"add":["2027-01-01"],"remove":["2027-01-02"]}`, hours, ""},
		{"apps allow " + pair, "PUT", "/apps/workspace-connections/" + other, `{"allowed":true}`, `{"connectionId":"` + other + `","allowed":true}`, ""},
		{"apps deny " + pair, "PUT", "/apps/workspace-connections/" + other, `{"allowed":false}`, `{"connectionId":"` + other + `","allowed":false}`, ""},
	})
}

func TestAgentsRoutineCreateRejectsUpdateFields(t *testing.T) {
	srv := testutil.NewMockServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
	}))
	setupHome(t, srv.URL)
	for _, field := range []string{`"status":"paused"`, `"resumeAt":null`} {
		input := `{"name":"Digest","goal":"Read tasks","scheduleKind":"manual",` + field + `}`
		res := testutil.RunCommand(t, []string{"agents", "routines", "create", agentID}, input)
		assert.Equal(t, 2, res.ExitCode)
	}
}
