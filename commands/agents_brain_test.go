package commands_test

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/copera/copera-cli/internal/testutil"
	"github.com/stretchr/testify/require"
)

func TestAgentsBrain(t *testing.T) {
	const item = "65abc123def456789012abcd"
	const target = agentID + " " + item
	const changed = `{"id":"` + item + `"}`
	const restored = `{"id":"` + item + `","key":"report"}`
	const skill = "---\nname: Report\nwhen: Mondays\nkey: report\n---\n\n1. Check sales\n\n## Notes\n\nInternal\n"
	const memory = "---\ntitle: Hours\nkey: hours\n---\n\nOpen weekdays\n"
	const settings = `{"dreamHour":0,"askBeforeNewSkills":false}`
	const overview = `{"counts":{"instructions":0,"knowledge":0,"long":0,"today":0,"personality":0,"skills":1},"settings":` + settings + `,"limits":{"longMemories":1,"todayNotes":1,"skills":1,"traits":1,"title":1,"body":1,"skillName":1,"skillWhen":1,"skillSteps":1,"skillStep":1,"skillNotes":1,"traitTitle":1,"traitText":1}}`
	const skillItem = `{"id":"` + item + `","part":"SKILLS","title":"Report","name":"Report","when":"Mondays","steps":["Check sales"],"key":"report","version":1,"writtenBy":"person","updatedAt":"2026-01-01T00:00:00Z"}`
	const knowledge = `{"installId":"` + agentID + `","sources":[],"limits":{"sources":10,"facts":2,"pinnedFacts":1}}`
	dir := t.TempDir()
	skillPath, memoryPath := filepath.Join(dir, "skill.md"), filepath.Join(dir, "memory.md")
	require.NoError(t, os.WriteFile(skillPath, []byte(skill), 0600))
	require.NoError(t, os.WriteFile(memoryPath, []byte(memory), 0600))
	runAgentCases(t, []agentCase{
		{"brain get " + agentID, "GET", "/brain", "", overview, ""},
		{"brain set " + agentID + " --dream-hour 0 --ask-before-new-skills=false", "PATCH", "/brain/settings", settings, settings, ""},
		{"memory list " + agentID, "GET", "/brain/items?part=LONG", "", `{"items":[]}`, ""},
		{"memory add " + agentID + " -f " + memoryPath, "POST", "/memories", `{"title":"Hours","key":"hours","body":"Open weekdays"}`, changed, ""},
		{"memory update " + target + " -f " + memoryPath, "PATCH", "/memories/" + item, `{"title":"Hours","body":"Open weekdays"}`, changed, ""},
		{"memory remove " + target + " --force", "DELETE", "/memories/" + item, "", changed, ""},
		{"memory restore " + target, "POST", "/memories/" + item + "/restore", "", restored, ""},
		{"skills list " + agentID, "GET", "/brain/items?part=SKILLS", "", `{"items":[` + skillItem + `]}`, ""},
		{"skills get " + target, "GET", "/brain/items?part=SKILLS", "", skillItem, ""},
		{"skills add " + agentID + " -f " + skillPath + " --key summary", "POST", "/skills", `{"name":"Report","when":"Mondays","steps":["Check sales"],"notes":"Internal","key":"summary"}`, changed, ""},
		{"skills update " + target + " -f " + skillPath, "PATCH", "/skills/" + item, `{"name":"Report","when":"Mondays","steps":["Check sales"],"notes":"Internal"}`, changed, ""},
		{"skills remove " + target + " --force", "DELETE", "/skills/" + item, "", changed, ""},
		{"skills restore " + target, "POST", "/skills/" + item + "/restore", "", restored, ""},
		{"skills restore " + target + " --version 2", "POST", "/skills/" + item + "/versions/2/restore", "", restored, ""},
		{"skills versions " + target, "GET", "/skills/" + item + "/versions", "", `{"key":"report","versions":[]}`, ""},
		{"traits list " + agentID, "GET", "/brain/items?part=PERSONALITY", "", `{"items":[]}`, ""},
		{"traits add " + agentID + " --title Tone --text Brief", "POST", "/traits", `{"title":"Tone","text":"Brief"}`, changed, ""},
		{"traits update " + target + " --text Friendly", "PATCH", "/traits/" + item, `{"text":"Friendly"}`, changed, ""},
		{"traits remove " + target + " --force", "DELETE", "/traits/" + item, "", changed, ""},
		{"knowledge list " + agentID, "GET", "/knowledge", "", knowledge, ""},
		{"knowledge add " + agentID + " --fact Open --key hours", "POST", "/knowledge", `{"audience":"team","items":[{"kind":"fact","text":"Open","key":"hours"}]}`, `{"sources":[]}`, ""},
		{"knowledge add " + agentID + " --fact Open --audience customers", "POST", "/knowledge", `{"audience":"customers","items":[{"kind":"fact","text":"Open"}]}`, `{"sources":[]}`, ""},
		{"knowledge update " + target + " --text -f -", "PATCH", "/knowledge/" + item, `{"text":"Closed"}`, changed, "Closed"},
		{"knowledge remove " + target + " --force", "DELETE", "/knowledge/" + item, "", changed, ""},
		{"knowledge refresh " + target, "POST", "/knowledge/" + item + "/refresh", "", changed, ""},
	})
}

func TestAgentsRestoreWithoutKey(t *testing.T) {
	srv := testutil.NewMockServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"id":"`+agentUser+`","key":null}`)
	}))
	setupHome(t, srv.URL)
	res := testutil.RunCommand(t, []string{"agents", "memory", "restore", agentID, agentUser, "--output", "plain"}, "")
	require.Zero(t, res.ExitCode)
	require.Contains(t, res.Stdout, "key was dropped")
}
