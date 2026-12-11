package commands_test

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/copera/copera-cli/internal/output"
	"github.com/copera/copera-cli/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTempoCreateMergesDataAndFields(t *testing.T) {
	var body map[string]any
	srv := testutil.NewMockServer(t, testutil.MockRoutes{
		"POST /time/calendars": func(w http.ResponseWriter, r *http.Request) {
			require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
			testutil.RespondJSON(w, http.StatusOK, map[string]any{"id": "calendar1"})
		},
	}.Handler())
	setupHome(t, srv.URL)

	res := testutil.RunCommand(t, []string{
		"time", "calendars", "create", "--data", `{"name":"Old","timezone":"UTC"}`,
		"--field", "name=Focus", "--field", "roles={\"owner\":true}", "--json",
	}, "")
	require.Equal(t, 0, res.ExitCode, res.Stderr)
	assert.Equal(t, "Focus", body["name"])
	assert.Equal(t, "UTC", body["timezone"])
	assert.Equal(t, map[string]any{"owner": true}, body["roles"])
}

func TestStructuredCommandReadsDataFromFile(t *testing.T) {
	var body map[string]any
	srv := testutil.NewMockServer(t, testutil.MockRoutes{
		"POST /time/shelf-items": func(w http.ResponseWriter, r *http.Request) {
			require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
			testutil.RespondJSON(w, http.StatusOK, map[string]any{"id": "item1"})
		},
	}.Handler())
	setupHome(t, srv.URL)
	path := filepath.Join(t.TempDir(), "item.json")
	require.NoError(t, os.WriteFile(path, []byte(`{"title":"From file","color":"blue"}`), 0o600))

	res := testutil.RunCommand(t, []string{
		"tempo", "shelf", "create", "--data", "@" + path,
		"--field", "title=Overridden", "--json",
	}, "")
	require.Equal(t, 0, res.ExitCode, res.Stderr)
	assert.Equal(t, "Overridden", body["title"])
	assert.Equal(t, "blue", body["color"])
}

func TestAgendaCreateReadsBodyFromStdin(t *testing.T) {
	srv := testutil.NewMockServer(t, testutil.MockRoutes{
		"POST /agenda/events": func(w http.ResponseWriter, r *http.Request) {
			data, err := io.ReadAll(r.Body)
			require.NoError(t, err)
			assert.JSONEq(t, `{"title":"Planning","startDate":"2026-09-01T10:00:00Z","participants":[]}`, string(data))
			testutil.RespondJSON(w, http.StatusCreated, map[string]any{"id": "event1"})
		},
	}.Handler())
	setupHome(t, srv.URL)

	res := testutil.RunCommand(t, []string{"agenda", "events", "create", "--data", "-", "--json"},
		`{"title":"Planning","startDate":"2026-09-01T10:00:00Z","participants":[]}`)
	require.Equal(t, 0, res.ExitCode, res.Stderr)
}

func TestDestructiveEndpointRequiresForceWhenNonInteractive(t *testing.T) {
	called := false
	srv := testutil.NewMockServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		testutil.RespondJSON(w, http.StatusOK, map[string]any{"success": true})
	}))
	setupHome(t, srv.URL)

	res := testutil.RunCommand(t, []string{"agenda", "events", "delete", "event1", "--no-input", "--json"}, "")
	assert.Equal(t, 2, res.ExitCode)
	assert.Contains(t, res.Stderr, "confirmation_required")
	assert.False(t, called)
}

func TestBookingCancelWithForceCallsLifecycleEndpoint(t *testing.T) {
	srv := testutil.NewMockServer(t, testutil.MockRoutes{
		"POST /bookings/booking1/cancel": func(w http.ResponseWriter, r *http.Request) {
			testutil.RespondJSON(w, http.StatusOK, map[string]any{"status": "CANCELLED"})
		},
	}.Handler())
	setupHome(t, srv.URL)

	res := testutil.RunCommand(t, []string{"bookings", "cancel", "booking1", "--force", "--json"}, "")
	require.Equal(t, 0, res.ExitCode, res.Stderr)
	assert.Contains(t, res.Stdout, "CANCELLED")
}

func TestInboxAttachmentRejectsFilesOver25MiB(t *testing.T) {
	path := filepath.Join(t.TempDir(), "large.bin")
	require.NoError(t, os.WriteFile(path, nil, 0o600))
	require.NoError(t, os.Truncate(path, 25*1024*1024+1))
	setupHome(t, "http://127.0.0.1:1")

	res := testutil.RunCommand(t, []string{"inbox", "attachments", "upload", "inbox1", "--file", path, "--json"}, "")
	assert.Equal(t, 2, res.ExitCode)
	assert.Contains(t, res.Stderr, "exceeds 25 MiB")
}

func TestRowsListPaginationIsOptIn(t *testing.T) {
	srv := testutil.NewMockServer(t, testutil.MockRoutes{
		"GET /board/b1/table/t1/rows": func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, "5", r.URL.Query().Get("offset"))
			assert.Equal(t, "10", r.URL.Query().Get("limit"))
			testutil.RespondJSON(w, http.StatusOK, map[string]any{
				"rows": []any{}, "total": 12, "offset": 5, "limit": 10, "hasMore": false,
			})
		},
	}.Handler())
	setupHome(t, srv.URL)

	res := testutil.RunCommand(t, []string{"rows", "list", "--board", "b1", "--table", "t1", "--offset", "5", "--limit", "10", "--json"}, "")
	require.Equal(t, 0, res.ExitCode, res.Stderr)
	assert.Contains(t, res.Stdout, `"total": 12`)
}

func TestOmniWhatsAppSendMergesFieldsAndTargetsChannel(t *testing.T) {
	var body map[string]any
	srv := testutil.NewMockServer(t, testutil.MockRoutes{
		"POST /omni/channels/channel1/whatsapp/messages": func(w http.ResponseWriter, r *http.Request) {
			require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
			testutil.RespondJSON(w, http.StatusOK, map[string]any{
				"conversation": map[string]any{"id": "conv1"},
				"message":      map[string]any{"id": "msg1"},
				"created":      true,
				"reopened":     false,
			})
		},
	}.Handler())
	setupHome(t, srv.URL)

	res := testutil.RunCommand(t, []string{
		"omni", "whatsapp", "send", "channel1",
		"--field", "phoneNumber=+5511999990000", "--field", "text=Hello", "--json",
	}, "")
	require.Equal(t, 0, res.ExitCode, res.Stderr)
	assert.Equal(t, "+5511999990000", body["phoneNumber"])
	assert.Equal(t, "Hello", body["text"])

	var out map[string]any
	require.NoError(t, json.Unmarshal([]byte(res.Stdout), &out))
	assert.Equal(t, true, out["created"])
}

func TestOmniConversationsListForwardsFilterQuery(t *testing.T) {
	var gotFilter string
	srv := testutil.NewMockServer(t, testutil.MockRoutes{
		"GET /omni/channels/channel1/conversations": func(w http.ResponseWriter, r *http.Request) {
			gotFilter = r.URL.Query().Get("filter")
			testutil.RespondJSON(w, http.StatusOK, map[string]any{"conversations": []any{}, "nextCursor": nil, "hasMore": false})
		},
	}.Handler())
	setupHome(t, srv.URL)

	res := testutil.RunCommand(t, []string{"omni", "conversations", "list", "channel1", "--query-param", "filter=MINE", "--json"}, "")
	require.Equal(t, 0, res.ExitCode, res.Stderr)
	assert.Equal(t, "MINE", gotFilter)
}

func TestOmniWhoAnswersGetAndSet(t *testing.T) {
	var gotRevision any
	srv := testutil.NewMockServer(t, testutil.MockRoutes{
		"GET /omni/channels/channel1/who-answers": func(w http.ResponseWriter, r *http.Request) {
			testutil.RespondJSON(w, http.StatusOK, map[string]any{"revision": "r1"})
		},
		"PUT /omni/channels/channel1/who-answers": func(w http.ResponseWriter, r *http.Request) {
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			gotRevision = body["revision"]
			testutil.RespondJSON(w, http.StatusOK, map[string]any{"revision": "r2"})
		},
	}.Handler())
	setupHome(t, srv.URL)

	res := testutil.RunCommand(t, []string{"omni", "who-answers", "get", "channel1", "--json"}, "")
	require.Equal(t, 0, res.ExitCode, res.Stderr)
	assert.Contains(t, res.Stdout, "r1")

	res = testutil.RunCommand(t, []string{"omni", "who-answers", "set", "channel1", "--data", `{"revision":"r1"}`, "--json"}, "")
	require.Equal(t, 0, res.ExitCode, res.Stderr)
	assert.Equal(t, "r1", gotRevision)
}

func TestOmniAIAgentsAddAndRemove(t *testing.T) {
	var removed bool
	srv := testutil.NewMockServer(t, testutil.MockRoutes{
		"POST /omni/channels/channel1/ai-agent-members": func(w http.ResponseWriter, r *http.Request) {
			testutil.RespondJSON(w, http.StatusOK, map[string]any{"result": "REQUESTED"})
		},
		"DELETE /omni/channels/channel1/ai-agent-members/agent1": func(w http.ResponseWriter, r *http.Request) {
			removed = true
			testutil.RespondJSON(w, http.StatusOK, map[string]any{"undoToken": "u"})
		},
	}.Handler())
	setupHome(t, srv.URL)

	res := testutil.RunCommand(t, []string{"omni", "ai-agents", "add", "channel1", "--field", "agentInstallId=agent1", "--json"}, "")
	require.Equal(t, 0, res.ExitCode, res.Stderr)
	assert.Contains(t, res.Stdout, "REQUESTED")

	res = testutil.RunCommand(t, []string{"omni", "ai-agents", "remove", "channel1", "agent1", "--force", "--json"}, "")
	require.Equal(t, 0, res.ExitCode, res.Stderr)
	assert.True(t, removed)
}

func TestContactsLabelsRename(t *testing.T) {
	var body map[string]any
	srv := testutil.NewMockServer(t, testutil.MockRoutes{
		"PATCH /contacts/labels/name": func(w http.ResponseWriter, r *http.Request) {
			_ = json.NewDecoder(r.Body).Decode(&body)
			testutil.RespondJSON(w, http.StatusOK, map[string]any{"name": "Priority"})
		},
	}.Handler())
	setupHome(t, srv.URL)

	res := testutil.RunCommand(t, []string{"contacts", "labels", "rename", "--field", "from=VIP", "--field", "to=Priority", "--json"}, "")
	require.Equal(t, 0, res.ExitCode, res.Stderr)
	assert.Equal(t, "VIP", body["from"])
	assert.Equal(t, "Priority", body["to"])
}

func TestAutomationsBlocksPassesSurface(t *testing.T) {
	var surface string
	srv := testutil.NewMockServer(t, testutil.MockRoutes{
		"GET /automations/blocks": func(w http.ResponseWriter, r *http.Request) {
			surface = r.URL.Query().Get("surface")
			testutil.RespondJSON(w, http.StatusOK, map[string]any{"blocks": []any{map[string]any{"blockId": "board.row.created"}}})
		},
	}.Handler())
	setupHome(t, srv.URL)

	res := testutil.RunCommand(t, []string{"automations", "blocks", "--surface", "board", "--json"}, "")
	require.Equal(t, 0, res.ExitCode, res.Stderr)
	assert.Equal(t, "board", surface)
	assert.Contains(t, res.Stdout, "board.row.created")
}

func TestAutomationsBlocksRejectsUnknownSurface(t *testing.T) {
	called := false
	srv := testutil.NewMockServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { called = true }))
	setupHome(t, srv.URL)

	res := testutil.RunCommand(t, []string{"automations", "blocks", "--surface", "meeting", "--json"}, "")
	assert.Equal(t, 2, res.ExitCode)
	assert.Contains(t, res.Stderr, "board, workforce or contact")
	assert.False(t, called)
}

func TestAutomationsCreatePostsDraftGraph(t *testing.T) {
	var body map[string]any
	srv := testutil.NewMockServer(t, testutil.MockRoutes{
		"POST /automations/{$}": func(w http.ResponseWriter, r *http.Request) {
			require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
			testutil.RespondJSON(w, http.StatusCreated, map[string]any{"_id": "auto1", "draftVersion": map[string]any{"draftRevision": 1}})
		},
	}.Handler())
	setupHome(t, srv.URL)
	path := filepath.Join(t.TempDir(), "automation.json")
	require.NoError(t, os.WriteFile(path, []byte(`{"name":"Notify","surface":"board","surfaceRef":{"boardId":"b1"},"graph":{"nodes":[],"edges":[]}}`), 0o600))

	res := testutil.RunCommand(t, []string{"automations", "create", "--data", "@" + path, "--json"}, "")
	require.Equal(t, 0, res.ExitCode, res.Stderr)
	assert.Equal(t, "Notify", body["name"])
	assert.Equal(t, "board", body["surface"])
	assert.Equal(t, map[string]any{"boardId": "b1"}, body["surfaceRef"])
	assert.Equal(t, map[string]any{"nodes": []any{}, "edges": []any{}}, body["graph"])
	assert.Contains(t, res.Stdout, `"draftRevision": 1`)
}

func TestAutomationsUpdateDraftPatchesDraft(t *testing.T) {
	var body map[string]any
	srv := testutil.NewMockServer(t, testutil.MockRoutes{
		"PATCH /automations/auto1/draft": func(w http.ResponseWriter, r *http.Request) {
			require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
			testutil.RespondJSON(w, http.StatusOK, map[string]any{"_id": "auto1"})
		},
	}.Handler())
	setupHome(t, srv.URL)

	res := testutil.RunCommand(t, []string{"automations", "update-draft", "auto1", "--field", "draftRevision=2", "--field", "name=Renamed", "--json"}, "")
	require.Equal(t, 0, res.ExitCode, res.Stderr)
	assert.Equal(t, float64(2), body["draftRevision"])
	assert.Equal(t, "Renamed", body["name"])
}

func TestAutomationsUpdateDraftConflictReportsCurrentRevision(t *testing.T) {
	srv := testutil.NewMockServer(t, testutil.MockRoutes{
		"PATCH /automations/auto1/draft": func(w http.ResponseWriter, r *http.Request) {
			testutil.RespondJSON(w, http.StatusConflict, map[string]any{
				"error": "The draft changed", "code": "CONFLICT", "reason": "draft_revision_conflict", "currentRevision": 5,
			})
		},
	}.Handler())
	setupHome(t, srv.URL)

	res := testutil.RunCommand(t, []string{"automations", "update-draft", "auto1", "--data", `{"draftRevision":4}`, "--json"}, "")
	assert.NotEqual(t, 0, res.ExitCode)
	var reported output.StructuredError
	require.NoError(t, json.Unmarshal([]byte(res.Stderr), &reported))
	assert.JSONEq(t, `5`, string(reported.Details["currentRevision"]))
}

func TestAutomationsValidatePostsWithoutBody(t *testing.T) {
	srv := testutil.NewMockServer(t, testutil.MockRoutes{
		"POST /automations/auto1/validate": func(w http.ResponseWriter, r *http.Request) {
			data, err := io.ReadAll(r.Body)
			require.NoError(t, err)
			assert.Empty(t, data)
			testutil.RespondJSON(w, http.StatusOK, map[string]any{"valid": true, "draftRevision": 3})
		},
	}.Handler())
	setupHome(t, srv.URL)

	res := testutil.RunCommand(t, []string{"automations", "validate", "auto1", "--json"}, "")
	require.Equal(t, 0, res.ExitCode, res.Stderr)
	assert.Contains(t, res.Stdout, `"valid": true`)
}

func TestAutomationsPublishDraftRevisionFlag(t *testing.T) {
	var body map[string]any
	srv := testutil.NewMockServer(t, testutil.MockRoutes{
		"POST /automations/auto1/publish": func(w http.ResponseWriter, r *http.Request) {
			require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
			testutil.RespondJSON(w, http.StatusOK, map[string]any{"status": "enabled"})
		},
	}.Handler())
	setupHome(t, srv.URL)

	res := testutil.RunCommand(t, []string{"automations", "publish", "auto1", "--draft-version-id", "507f1f77bcf86cd799439011", "--draft-revision", "3", "--json"}, "")
	require.Equal(t, 0, res.ExitCode, res.Stderr)
	assert.Equal(t, map[string]any{"draftVersionId": "507f1f77bcf86cd799439011", "draftRevision": float64(3)}, body)
}

func TestAutomationsPublishDraftVersionIDStaysAStringWhenAllDigits(t *testing.T) {
	var body map[string]any
	srv := testutil.NewMockServer(t, testutil.MockRoutes{
		"POST /automations/auto1/publish": func(w http.ResponseWriter, r *http.Request) {
			require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
			testutil.RespondJSON(w, http.StatusOK, map[string]any{"status": "enabled"})
		},
	}.Handler())
	setupHome(t, srv.URL)

	res := testutil.RunCommand(t, []string{"automations", "publish", "auto1", "--draft-version-id", "123456789012345678901234", "--draft-revision", "0", "--json"}, "")
	require.Equal(t, 0, res.ExitCode, res.Stderr)
	assert.Equal(t, map[string]any{"draftVersionId": "123456789012345678901234", "draftRevision": float64(0)}, body)
}

func TestAutomationsPublishAcceptsData(t *testing.T) {
	var body map[string]any
	srv := testutil.NewMockServer(t, testutil.MockRoutes{
		"POST /automations/auto1/publish": func(w http.ResponseWriter, r *http.Request) {
			require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
			testutil.RespondJSON(w, http.StatusOK, map[string]any{"status": "enabled"})
		},
	}.Handler())
	setupHome(t, srv.URL)

	res := testutil.RunCommand(t, []string{"automations", "publish", "auto1", "--data", `{"draftVersionId":"507f1f77bcf86cd799439011","draftRevision":7}`, "--json"}, "")
	require.Equal(t, 0, res.ExitCode, res.Stderr)
	assert.Equal(t, float64(7), body["draftRevision"])
}

func TestAutomationsPublishValidationIssuesReachStructuredError(t *testing.T) {
	srv := testutil.NewMockServer(t, testutil.MockRoutes{
		"POST /automations/auto1/publish": func(w http.ResponseWriter, r *http.Request) {
			testutil.RespondJSON(w, http.StatusUnprocessableEntity, map[string]any{
				"error": "The draft has blocking issues", "code": "VALIDATION",
				"validationIssues": []any{map[string]any{"nodeId": "n1", "severity": "error", "message": "Pick a board"}},
			})
		},
	}.Handler())
	setupHome(t, srv.URL)

	res := testutil.RunCommand(t, []string{"automations", "publish", "auto1", "--draft-version-id", "507f1f77bcf86cd799439011", "--draft-revision", "3", "--json"}, "")
	assert.NotEqual(t, 0, res.ExitCode)
	var reported output.StructuredError
	require.NoError(t, json.Unmarshal([]byte(res.Stderr), &reported))
	assert.JSONEq(t, `[{"nodeId":"n1","severity":"error","message":"Pick a board"}]`, string(reported.Details["validationIssues"]))
}

func TestAutomationsArchiveIsDestructive(t *testing.T) {
	called := false
	srv := testutil.NewMockServer(t, testutil.MockRoutes{
		"DELETE /automations/auto1": func(w http.ResponseWriter, r *http.Request) {
			called = true
			testutil.RespondJSON(w, http.StatusOK, map[string]any{"status": "archived"})
		},
	}.Handler())
	setupHome(t, srv.URL)

	res := testutil.RunCommand(t, []string{"automations", "archive", "auto1", "--no-input", "--json"}, "")
	assert.Equal(t, 2, res.ExitCode)
	assert.Contains(t, res.Stderr, "confirmation_required")
	assert.False(t, called)

	res = testutil.RunCommand(t, []string{"automations", "archive", "auto1", "--force", "--json"}, "")
	require.Equal(t, 0, res.ExitCode, res.Stderr)
	assert.True(t, called)
	assert.Contains(t, res.Stdout, "archived")
}

func TestRowsViewGetsOneViewWithConfig(t *testing.T) {
	srv := testutil.NewMockServer(t, testutil.MockRoutes{
		"GET /board/b1/table/t1/views/v1": func(w http.ResponseWriter, r *http.Request) {
			testutil.RespondJSON(w, http.StatusOK, map[string]any{
				"_id": "v1", "type": "kanban", "config": map[string]any{"kanban": map[string]any{"groupByColumnId": "status"}},
			})
		},
	}.Handler())
	setupHome(t, srv.URL)

	res := testutil.RunCommand(t, []string{"rows", "view", "b1", "t1", "v1", "--json"}, "")
	require.Equal(t, 0, res.ExitCode, res.Stderr)
	var view map[string]any
	require.NoError(t, json.Unmarshal([]byte(res.Stdout), &view))
	assert.Equal(t, "v1", view["_id"])
	assert.Equal(t, map[string]any{"kanban": map[string]any{"groupByColumnId": "status"}}, view["config"])
}
