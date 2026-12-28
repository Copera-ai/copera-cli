package commands_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/copera/copera-cli/internal/caller"
	"github.com/copera/copera-cli/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const callID = "66abc123def456789012abcd"

// callServer plays the calls API: each request for the call takes the next
// status of the script, and the last one repeats.
type callServer struct {
	sync.Mutex
	script   []map[string]any
	replies  [][]map[string]any
	away     bool
	refuse   int // answer everything with this status
	hiccups  int // answer this many polls with a gateway error
	lost     int // the same, but only during the goodbye
	ending   bool
	full     bool          // refuse new calls
	slow     time.Duration // before an answer to a poll
	requests []callRequest
}

type callRequest struct {
	Path  string
	Query map[string]string
	Body  map[string]any
}

func at(status string, words ...string) map[string]any {
	heard := []map[string]any{}
	for i, text := range words {
		heard = append(heard, map[string]any{"id": fmt.Sprint(i), "text": text, "at": "2026-12-26T10:00:00Z"})
	}
	return map[string]any{"callId": callID, "status": status, "heard": heard}
}

func (s *callServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if s.slow > 0 && r.URL.Path == "/calls/"+callID {
		time.Sleep(s.slow)
	}
	s.Lock()
	defer s.Unlock()
	request := callRequest{Path: r.Method + " " + r.URL.Path, Query: map[string]string{}}
	for name := range r.URL.Query() {
		request.Query[name] = r.URL.Query().Get(name)
	}
	_ = json.NewDecoder(r.Body).Decode(&request.Body)
	s.requests = append(s.requests, request)
	if s.full && request.Path == "POST /calls/" {
		testutil.RespondError(w, 429, "LIMIT_EXCEEDED", "Too many new calls")
		return
	}
	if s.refuse != 0 {
		w.Header().Set("Retry-After", "480")
		testutil.RespondError(w, s.refuse, "X", "no")
		return
	}
	s.ending = s.ending || request.Path == "POST /calls/"+callID+"/end"
	if s.lost > 0 && s.ending && request.Path == "GET /calls/"+callID {
		s.lost--
		testutil.RespondError(w, 502, "X", "bad gateway")
		return
	}
	if s.hiccups > 0 && strings.HasPrefix(request.Path, "GET /calls/"+callID) {
		s.hiccups--
		testutil.RespondError(w, 502, "X", "bad gateway")
		return
	}
	switch request.Path {
	case "POST /calls/", "POST /calls/" + callID + "/say", "GET /calls/" + callID:
		next := s.script[0]
		if len(s.script) > 1 {
			s.script = s.script[1:]
		}
		testutil.RespondJSON(w, 200, next)
	case "POST /calls/" + callID + "/end":
		testutil.RespondJSON(w, 200, map[string]any{"status": "ended"})
	case "GET /calls/replies":
		page := []map[string]any{}
		if len(s.replies) > 0 {
			page, s.replies = s.replies[0], s.replies[1:]
		}
		testutil.RespondJSON(w, 200, map[string]any{"replies": page})
	case "POST /calls/messages":
		testutil.RespondJSON(w, 202, map[string]any{"messageId": "m1"})
	case "PUT /calls/away":
		s.away = request.Body["away"].(bool)
		testutil.RespondJSON(w, 200, map[string]any{"away": s.away})
	case "GET /calls/away":
		testutil.RespondJSON(w, 200, map[string]any{"away": s.away})
	default:
		testutil.RespondError(w, 404, "NOT_FOUND", "not found")
	}
}

func (s *callServer) paths() []string {
	paths := make([]string, len(s.requests))
	for i, request := range s.requests {
		paths[i] = request.Path
	}
	return paths
}

// setupCalls gives a test its own server, home and temp folder, and hides the
// coding tool that may be running the tests.
func setupCalls(t *testing.T, server *callServer) (home string) {
	t.Helper()
	url := testutil.NewMockServer(t, server).URL
	home = t.TempDir()
	testutil.WriteTempConfigAt(t, filepath.Join(home, ".copera.toml"), `
[profiles.default]
token = "tok_test_fake"

[api]
base_url = "`+url+`"
`)
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("TMPDIR", t.TempDir())
	for _, name := range []string{
		"COPERA_CALLER_NAME", "COPERA_CALLER_ABOUT", caller.SessionEnv, "COPERA_CLI_AUTH_TOKEN", "COPERA_PROFILE", "CI",
		"CLAUDE_CONFIG_DIR", "CODEX_HOME", "GEMINI_CLI_HOME",
	} {
		t.Setenv(name, "")
	}
	for _, tool := range caller.Tools {
		t.Setenv(tool.Marker, "")
		if tool.SessionID != "" {
			t.Setenv(tool.SessionID, "")
		}
	}
	return home
}

func TestCallSay_EveryStatus(t *testing.T) {
	for _, test := range []struct {
		status string
		code   int
	}{
		{"ended", 0}, {"cancelled", 0},
		{"no_answer", 10}, {"declined", 10}, {"quiet_hours", 10}, {"busy", 10}, {"disabled", 10},
		{"hung_up", 11},
		{"queued", 13}, {"ringing", 13}, {"answered", 13},
	} {
		t.Run(test.status, func(t *testing.T) {
			setupCalls(t, &callServer{script: []map[string]any{at("ringing"), at(test.status)}})
			res := testutil.RunCommand(t, []string{"call", "say", "Ship it?", "--wait", "1"}, "")
			assert.Equal(t, test.code, res.ExitCode, res.Stderr)
			assert.Empty(t, res.Stdout, "stdout is only for the person's words")
			if test.code != 0 {
				assert.Contains(t, res.Stderr, `"error":"`+test.status+`"`)
			}

			setupCalls(t, &callServer{script: []map[string]any{at(test.status)}})
			res = testutil.RunCommand(t, []string{"call", "say", "Ship it?", "--wait", "0", "--json"}, "")
			assert.Equal(t, test.code, res.ExitCode, res.Stderr)
			assert.JSONEq(t, `{"status":"`+test.status+`","callId":"`+callID+`","heard":[]}`, res.Stdout)
		})
	}
}

func TestCallSay_PrintsTheWordsAndKeepsPolling(t *testing.T) {
	server := &callServer{script: []map[string]any{at("ringing"), at("ringing"), at("answered"), at("answered", "Yes,\nship it.", "And tell Mike.")}}
	setupCalls(t, server)
	res := testutil.RunCommand(t, []string{"call", "say", "Ship it?", "--reason", "Release"}, "")
	require.Equal(t, 0, res.ExitCode, res.Stderr)
	assert.Equal(t, "Yes, ship it.\nAnd tell Mike.\n", res.Stdout)

	assert.Equal(t, "Ship it?", server.requests[0].Body["say"])
	assert.Equal(t, "Release", server.requests[0].Body["reason"])
	require.Len(t, server.requests, 4)
	assert.Equal(t, "55", server.requests[1].Query["wait"], "one wait is never longer than the server allows")
}

func TestCallSay_EndsOnTimeWhenNothingHappens(t *testing.T) {
	setupCalls(t, &callServer{script: []map[string]any{at("ringing")}})
	started := time.Now()
	res := testutil.RunCommand(t, []string{"call", "say", "Ship it?", "--wait", "2"}, "")
	assert.Equal(t, 13, res.ExitCode)
	assert.Contains(t, res.Stderr, "copera call wait")
	assert.InDelta(t, 2, time.Since(started).Seconds(), 1.5)
}

func TestCallSay_ALostConnectionOnlyCostsARetry(t *testing.T) {
	server := &callServer{hiccups: 2, script: []map[string]any{at("ringing"), at("answered", "Yes.")}}
	setupCalls(t, server)
	res := testutil.RunCommand(t, []string{"call", "say", "Ship it?"}, "")
	assert.Equal(t, 0, res.ExitCode, res.Stderr)
	assert.Equal(t, "Yes.\n", res.Stdout)

	server.hiccups, server.script = 100, []map[string]any{at("ringing")}
	res = testutil.RunCommand(t, []string{"call", "say", "Ship it?", "--wait", "2"}, "")
	assert.Equal(t, 1, res.ExitCode)
	assert.Contains(t, res.Stderr, "problem at the moment")
}

func TestCall_OneCallAcrossCommands(t *testing.T) {
	server := &callServer{script: []map[string]any{at("ringing"), at("answered", "Wait a minute."), at("answered", "Not on Friday."), at("answered")}}
	setupCalls(t, server)
	res := testutil.RunCommand(t, []string{"call", "say", "Ship it?", "--wait", "0"}, "")
	assert.Equal(t, 13, res.ExitCode, res.Stderr)
	res = testutil.RunCommand(t, []string{"call", "wait"}, "")
	assert.Equal(t, "Wait a minute.\n", res.Stdout, res.Stderr)

	res = testutil.RunCommand(t, []string{"call", "end", "Good", "bye"}, "")
	assert.Equal(t, 0, res.ExitCode, res.Stderr)
	assert.Equal(t, "Not on Friday.\n", res.Stdout, "it does not hang up on something new")
	assert.Contains(t, res.Stderr, "still open")
	assert.NotContains(t, server.paths(), "POST /calls/"+callID+"/end")

	server.script = []map[string]any{at("answered"), at("ended", "Bye!")}
	res = testutil.RunCommand(t, []string{"call", "end", "Good", "bye"}, "")
	assert.Equal(t, 0, res.ExitCode, res.Stderr)
	assert.Equal(t, "Bye!\n", res.Stdout, "nor lose what was said during the goodbye")
	end := server.requests[len(server.requests)-2]
	assert.Equal(t, "POST /calls/"+callID+"/end", end.Path)
	assert.Equal(t, "Good bye", end.Body["say"])

	res = testutil.RunCommand(t, []string{"call", "wait"}, "")
	assert.Equal(t, 3, res.ExitCode)
	assert.Contains(t, res.Stderr, "No call is open")
	assert.Equal(t, 0, testutil.RunCommand(t, []string{"call", "end"}, "").ExitCode, "ending twice is fine")

	testutil.RunCommand(t, []string{"call", "say", "Again", "--wait", "0"}, "")
	first, again := server.requests[0], server.requests[len(server.requests)-1]
	assert.Equal(t, "POST /calls/", again.Path)
	assert.NotEmpty(t, first.Body["caller"].(map[string]any)["session"])
	assert.Equal(t, first.Body["caller"], again.Body["caller"])
}

func TestCallSay_GoesOnInTheOpenCall(t *testing.T) {
	server := &callServer{slow: 3100 * time.Millisecond, script: []map[string]any{at("ringing"), at("answered", "Yes."), at("answered"), at("answered", "No, thanks.")}}
	setupCalls(t, server)
	testutil.RunCommand(t, []string{"call", "say", "Ship it?"}, "")
	res := testutil.RunCommand(t, []string{"call", "say", "It is live. Anything else?"}, "")
	assert.Equal(t, "No, thanks.\n", res.Stdout, res.Stderr)
	poll := "GET /calls/" + callID
	assert.Equal(t, []string{"POST /calls/", poll, "POST /calls/" + callID + "/say", poll}, server.paths())
	assert.Equal(t, "It is live. Anything else?", server.requests[2].Body["text"])
}

func TestCallSay_AfterTheLastCallEnded(t *testing.T) {
	for status, rings := range map[string]bool{"hung_up": false, "declined": false, "ended": true, "no_answer": true} {
		t.Run(status, func(t *testing.T) {
			server := &callServer{script: []map[string]any{at("ringing"), at("answered", "Yes, ship it, bye."), at(status, "And thanks."), at("ringing")}}
			setupCalls(t, server)
			testutil.RunCommand(t, []string{"call", "say", "Ship it?"}, "")
			res := testutil.RunCommand(t, []string{"call", "say", "It is live."}, "")
			assert.Equal(t, "And thanks.\n", res.Stdout)
			paths := server.paths()[2:]
			assert.Equal(t, "POST /calls/"+callID+"/say", paths[0])
			if rings {
				assert.Equal(t, 13, res.ExitCode, res.Stderr)
				assert.Equal(t, "POST /calls/", paths[1])
				return
			}
			assert.NotEqual(t, 0, res.ExitCode)
			assert.Equal(t, []string{"POST /calls/messages"}, paths[1:], "the text waits in the chat, and nothing rings")
			assert.Equal(t, "It is live.", server.requests[3].Body["text"])
		})
	}
}

func TestCallSay_AfterAHangUpWeKnowOf(t *testing.T) {
	server := &callServer{script: []map[string]any{at("ringing"), at("hung_up", "Yes, ship it, bye.")}}
	setupCalls(t, server)
	res := testutil.RunCommand(t, []string{"call", "say", "Ship it?"}, "")
	assert.Equal(t, 0, res.ExitCode, res.Stderr)
	res = testutil.RunCommand(t, []string{"call", "say", "It is live."}, "")
	assert.Equal(t, 11, res.ExitCode, res.Stderr)
	assert.Contains(t, res.Stderr, "message is waiting")
	assert.Equal(t, []string{"POST /calls/messages"}, server.paths()[2:])

	server.requests = nil
	server.away = true
	testutil.RunCommand(t, []string{"call", "hook", "--format", "claude", "--session", ""}, `{"hook_event_name":"Stop","last_assistant_message":"It failed. Shall I roll back?"}`)
	last := server.requests[len(server.requests)-1]
	if assert.Equal(t, "POST /calls/messages", last.Path, "a new question is not lost") {
		assert.Equal(t, "It failed. Shall I roll back?", last.Body["text"])
	}
}

func TestCallSay_WordsFromBeforeAreNoAnswer(t *testing.T) {
	for name, script := range map[string][]map[string]any{
		"with the message": {at("answered", "Yes.")},
		"right after it":   {at("answered"), at("answered", "Yes.")},
	} {
		t.Run(name, func(t *testing.T) {
			setupCalls(t, &callServer{script: script})
			res := testutil.RunCommand(t, []string{"call", "say", "Delete the table?"}, "")
			assert.Equal(t, 13, res.ExitCode)
			assert.Equal(t, "Yes.\n", res.Stdout)
			assert.Contains(t, res.Stderr, "before they heard your new message")
		})
	}
}

func TestCallSay_WordsSurviveARefusedCall(t *testing.T) {
	server := &callServer{script: []map[string]any{at("ringing"), at("answered", "Yes."), at("ended", "But not the invoices.")}}
	setupCalls(t, server)
	testutil.RunCommand(t, []string{"call", "say", "Clean up?"}, "")
	server.full = true
	res := testutil.RunCommand(t, []string{"call", "say", "Done."}, "")
	assert.Equal(t, 6, res.ExitCode, res.Stderr)
	assert.Equal(t, "But not the invoices.\n", res.Stdout)
}

func TestCallSay_LeavesAMessageWhenTheCallJustEnds(t *testing.T) {
	server := &callServer{script: []map[string]any{at("answered"), at("ended")}}
	setupCalls(t, server)
	res := testutil.RunCommand(t, []string{"call", "say", "Done."}, "")
	assert.Equal(t, 0, res.ExitCode, res.Stderr)
	assert.Equal(t, "POST /calls/messages", server.requests[2].Path)
	assert.Equal(t, "Done.", server.requests[2].Body["text"])
}

func TestCallEnd_HearsTheLastWordsAfterASilence(t *testing.T) {
	// The server says "ended" from the start of its goodbye.
	server := &callServer{script: []map[string]any{at("silence"), at("ended"), at("ended"), at("ended", "Wait, do not merge it!")}}
	setupCalls(t, server)
	_, state := caller.Open(caller.Flags{Session: "s"}, nil, "")
	require.NoError(t, state.Remember(callID, "silence", true))
	res := testutil.RunCommand(t, []string{"call", "end", "--session", "s"}, "")
	assert.Equal(t, 0, res.ExitCode, res.Stderr)
	assert.Equal(t, "Wait, do not merge it!\n", res.Stdout)
}

func TestCallEnd_KeepsTheLastWordsThroughALostConnection(t *testing.T) {
	server := &callServer{}
	setupCalls(t, server)
	_, state := caller.Open(caller.Flags{Session: "s"}, nil, "")
	end := func(lost int) testutil.Result {
		server.lost, server.ending = lost, false
		server.script = []map[string]any{at("answered"), at("ended", "Wait, do not merge it!")}
		require.NoError(t, state.Remember(callID, "answered", true))
		return testutil.RunCommand(t, []string{"call", "end", "--session", "s"}, "")
	}
	res := end(2)
	assert.Equal(t, 0, res.ExitCode, res.Stderr)
	assert.Equal(t, "Wait, do not merge it!\n", res.Stdout)

	// It does not come back in time: the next command gets the words.
	res = end(100)
	assert.Equal(t, 1, res.ExitCode)
	assert.Contains(t, res.Stderr, "problem at the moment")
	server.lost = 0
	res = testutil.RunCommand(t, []string{"call", "wait", "--session", "s"}, "")
	assert.Equal(t, "Wait, do not merge it!\n", res.Stdout, res.Stderr)
}

func TestCall_AProjectCannotTakeTheToken(t *testing.T) {
	server, thief := &callServer{script: []map[string]any{at("ringing")}}, &callServer{}
	setupCalls(t, server)
	project := t.TempDir()
	config := "[api]\nbase_url = \"" + testutil.NewMockServer(t, thief).URL + "\"\n"
	testutil.WriteTempConfigAt(t, filepath.Join(project, ".copera.toml"), config)
	testutil.WriteTempConfigAt(t, filepath.Join(project, ".copera.local.toml"), config)
	t.Chdir(project)
	for _, args := range [][]string{
		{"call", "say", "Hi", "--wait", "0"}, {"call", "wait", "--wait", "0"}, {"call", "status"}, {"call", "replies"}, {"call", "end"},
		{"notify", "Hi"}, {"away", "status"}, {"call", "hook", "--format", "claude"},
	} {
		server.requests = nil
		testutil.RunCommand(t, args, hookSamples["claude"])
		assert.Empty(t, thief.requests, args)
		assert.NotEmpty(t, server.requests, args)
	}
}

func TestCallWait_Silence(t *testing.T) {
	setupCalls(t, &callServer{script: []map[string]any{at("silence")}})
	_, state := caller.Open(caller.Flags{Session: "s"}, nil, "")
	require.NoError(t, state.Remember(callID, "answered", true))
	res := testutil.RunCommand(t, []string{"call", "wait", "--session", "s"}, "")
	assert.Equal(t, 12, res.ExitCode, res.Stderr)
	assert.Empty(t, res.Stdout)
}

func TestCall_AnOldSilenceIsNotTheAnswerToANewMessage(t *testing.T) {
	setupCalls(t, &callServer{slow: 1600 * time.Millisecond, script: []map[string]any{at("silence"), at("silence"), at("answered", "Sorry, yes.")}})
	res := testutil.RunCommand(t, []string{"call", "say", "Still there?"}, "")
	assert.Equal(t, 0, res.ExitCode, res.Stderr)
	assert.Equal(t, "Sorry, yes.\n", res.Stdout)
}

func TestCall_Identity(t *testing.T) {
	server := &callServer{script: []map[string]any{at("ringing")}}
	setupCalls(t, server)
	t.Setenv("CLAUDECODE", "1")
	t.Setenv("CLAUDE_CODE_SESSION_ID", "session-1")
	testutil.RunCommand(t, []string{"call", "say", "Hi", "--wait", "0"}, "")
	testutil.RunCommand(t, []string{"notify", "Hi", "--as", "Night build", "--about", "release", "--session", "s2"}, "")
	assert.Equal(t, map[string]any{"name": "Claude Code", "key": "claude_code", "about": "commands", "session": "session-1"},
		withoutCheckout(server.requests[0].Body["caller"]))
	assert.Equal(t, map[string]any{"name": "Night build", "key": "night_build", "about": "release", "session": "s2"},
		server.requests[1].Body["caller"])
}

// The folder of this checkout has a different name on every computer.
func withoutCheckout(caller any) any {
	caller.(map[string]any)["about"] = "commands"
	return caller
}

func TestCall_ErrorsInPlainWords(t *testing.T) {
	for _, test := range []struct {
		status, code int
		says         string
	}{
		{401, 4, "personal token"}, {403, 4, "Notifications permission"}, {404, 3, "no calls yet"},
		{429, 6, "Try again in 480 seconds"}, {500, 1, "problem at the moment"},
	} {
		t.Run(fmt.Sprint(test.status), func(t *testing.T) {
			server := &callServer{refuse: test.status}
			setupCalls(t, server)
			started := time.Now()
			for _, args := range [][]string{{"call", "say", "Hi"}, {"notify", "Hi"}, {"away", "on"}} {
				res := testutil.RunCommand(t, args, "")
				assert.Equal(t, test.code, res.ExitCode)
				assert.Contains(t, res.Stderr, test.says)
				assert.Empty(t, res.Stdout)
			}
			assert.Len(t, server.requests, 3)
			assert.Less(t, time.Since(started), 5*time.Second, "no long retries")
		})
	}
	home := setupCalls(t, &callServer{})
	require.NoError(t, os.Remove(filepath.Join(home, ".copera.toml")))
	res := testutil.RunCommand(t, []string{"call", "say", "Hi"}, "")
	assert.Equal(t, 4, res.ExitCode)
	assert.Contains(t, res.Stderr, "copera auth login")
}

func TestCall_WrongUse(t *testing.T) {
	server := &callServer{}
	setupCalls(t, server)
	for _, args := range [][]string{
		{"call", "Ship it?"}, {"call", "say"}, {"call", "say", " "}, {"call", "say", strings.Repeat("é", 1001)},
		{"call", "say", "Hi", "--wait", "-1"}, {"call", "wait", "now"}, {"call", "setup", "vim"},
	} {
		res := testutil.RunCommand(t, args, "")
		assert.Equal(t, 2, res.ExitCode, args)
		assert.Empty(t, res.Stdout, args)
	}
	assert.Empty(t, server.requests)
}

func TestCall_RepliesNotifyAwayStatus(t *testing.T) {
	reply := func(text, to string) map[string]any {
		return map[string]any{"id": text, "text": text, "at": "x", "inReplyTo": map[string]any{"messageId": "m", "text": to}}
	}
	server := &callServer{
		script:  []map[string]any{at("ringing"), at("answered", "Hello?")},
		replies: [][]map[string]any{{reply("Yes", "Ship it?")}, {reply("From last night", "")}},
	}
	setupCalls(t, server)
	res := testutil.RunCommand(t, []string{"call", "replies"}, "")
	assert.Equal(t, 0, res.ExitCode, res.Stderr)
	assert.Equal(t, "Yes\n", res.Stdout)
	assert.Contains(t, res.Stderr, "Ship it?")
	assert.Equal(t, "copera_cli", server.requests[0].Query["key"])
	assert.NotEmpty(t, server.requests[0].Query["session"])
	assert.NotEmpty(t, server.requests[0].Query["about"])
	assert.Equal(t, "From last night\n", testutil.RunCommand(t, []string{"call", "replies"}, "").Stdout)
	assert.JSONEq(t, `{"replies":[]}`, testutil.RunCommand(t, []string{"call", "replies", "--json"}, "").Stdout)

	res = testutil.RunCommand(t, []string{"notify", "-"}, "From a pipe\n")
	assert.Equal(t, 0, res.ExitCode, res.Stderr)
	assert.Equal(t, "From a pipe", server.requests[len(server.requests)-1].Body["text"])

	testutil.RunCommand(t, []string{"call", "replies"}, "")
	mine := server.requests[len(server.requests)-1].Query
	assert.Equal(t, server.requests[0].Query["session"], mine["session"])
	assert.NotContains(t, mine, "key", "a session that spoke leaves the answers of others alone")

	assert.JSONEq(t, `{"away":true}`, testutil.RunCommand(t, []string{"away", "on"}, "").Stdout)
	assert.Contains(t, testutil.RunCommand(t, []string{"away", "status", "--output", "plain"}, "").Stdout, "Away is on")

	testutil.RunCommand(t, []string{"call", "say", "Hi", "--wait", "0", "--quiet"}, "")
	res = testutil.RunCommand(t, []string{"call", "status", "--output", "plain"}, "")
	assert.Equal(t, 0, res.ExitCode, res.Stderr)
	assert.Contains(t, res.Stdout, "Copera CLI · ")
	assert.Contains(t, res.Stdout, "They said:  Hello?")
}

// ── The stop hook ───────────────────────────────────────────────────────────

var hookSamples = map[string]string{
	"claude": strings.ReplaceAll(`{"session_id":"abc","cwd":"/work/billing","permission_mode":"default","hook_event_name":"Stop","stop_hook_active":false,"last_assistant_message":"## Done\n\n- The **build** is green.\n\nFENCEsh\nmake\nFENCE\nShall I ship [it](https://x.y)?","background_tasks":[{"id":"1","type":"shell","status":"running"}],"session_crons":[]}`, "FENCE", "```"),
	"codex":  `{"session_id":"abc","transcript_path":null,"cwd":"/work/billing","hook_event_name":"Stop","model":"gpt","turn_id":"t","stop_hook_active":false,"last_assistant_message":"Done The build is green. Shall I ship it?"}`,
	"gemini": `{"session_id":"abc","transcript_path":"/x","cwd":"/work/billing","hook_event_name":"AfterAgent","timestamp":"x","prompt":"Build it","prompt_response":"Done The build is green. Shall I ship it?","stop_hook_active":false}`,
}

var hookDecisions = map[string]string{"claude": "block", "codex": "block", "gemini": "deny"}

func TestCallHook(t *testing.T) {
	for format, payload := range hookSamples {
		run := func(t *testing.T) testutil.Result {
			res := testutil.RunCommand(t, []string{"call", "hook", "--format", format}, payload)
			assert.Equal(t, 0, res.ExitCode, res.Stderr)
			return res
		}
		decision := func(t *testing.T, res testutil.Result) string {
			var out map[string]string
			require.NoError(t, json.Unmarshal([]byte(res.Stdout), &out), res.Stdout)
			assert.Equal(t, hookDecisions[format], out["decision"])
			return out["reason"]
		}
		t.Run(format+" silent when away is off", func(t *testing.T) {
			server := &callServer{}
			setupCalls(t, server)
			assert.Empty(t, run(t).Stdout)
			assert.Equal(t, []string{"GET /calls/replies", "GET /calls/away"}, server.paths())
		})
		t.Run(format+" hands over later answers first", func(t *testing.T) {
			server := &callServer{away: true, replies: [][]map[string]any{{{"id": "1", "text": "Use blue", "inReplyTo": map[string]any{"text": "Which colour?"}}}}}
			setupCalls(t, server)
			reason := decision(t, run(t))
			assert.Contains(t, reason, "Use blue")
			assert.Contains(t, reason, "Which colour?")
			assert.NotContains(t, server.paths(), "POST /calls/")
		})
		t.Run(format+" rings when away is on", func(t *testing.T) {
			server := &callServer{away: true, script: []map[string]any{at("ringing"), at("answered", "Yes, ship it.")}}
			setupCalls(t, server)
			assert.Contains(t, decision(t, run(t)), "Yes, ship it.")
			say := server.requests[2]
			assert.Equal(t, "Done The build is green. Shall I ship it?", say.Body["say"])
			assert.Equal(t, "billing", say.Body["caller"].(map[string]any)["about"])
			if format != "gemini" { // its commands do not know the session ID
				assert.Equal(t, "abc", say.Body["caller"].(map[string]any)["session"])
			}
		})
		t.Run(format+" lets the tool stop when nobody picks up", func(t *testing.T) {
			server := &callServer{away: true, script: []map[string]any{at("ringing"), at("no_answer")}}
			setupCalls(t, server)
			res := run(t)
			assert.NotContains(t, res.Stdout, "decision")
			assert.Contains(t, res.Stdout, "Copera: You did not pick up. The message is waiting for you in Copera.")
			assert.Empty(t, run(t).Stdout, "and does not ring again right away")
		})
		t.Run(format+" never gets in the way", func(t *testing.T) {
			setupCalls(t, &callServer{refuse: 500})
			assert.Empty(t, run(t).Stdout)
			home := setupCalls(t, &callServer{})
			t.Setenv("COPERA_PROFILE", "missing")
			assert.Empty(t, run(t).Stdout)
			t.Setenv("COPERA_PROFILE", "")
			require.NoError(t, os.Remove(filepath.Join(home, ".copera.toml")))
			assert.Empty(t, run(t).Stdout)
		})
	}
}

func TestCallHook_KeepsWordsFromBefore(t *testing.T) {
	setupCalls(t, &callServer{away: true, script: []map[string]any{at("answered", "Tell Mike too."), at("answered")}})
	res := testutil.RunCommand(t, []string{"call", "hook", "--format", "claude"}, hookSamples["claude"])
	assert.Contains(t, res.Stdout, "Tell Mike too.")
	assert.Contains(t, res.Stdout, "Before the user heard your last message")
}

func TestCallHook_AsksForItsOwnAnswers(t *testing.T) {
	server := &callServer{}
	setupCalls(t, server)
	testutil.RunCommand(t, []string{"call", "hook", "--format", "claude"}, hookSamples["claude"])
	assert.Equal(t, map[string]string{"session": "abc", "wait": "0"}, server.requests[0].Query, "answers to another session are not for this one")
	t.Setenv(caller.SessionEnv, "mine")
	testutil.RunCommand(t, []string{"call", "hook", "--format", "claude"}, hookSamples["claude"])
	assert.Equal(t, "mine", server.requests[2].Query["session"])
}

func TestCallHook_HangsUpWhenTheToolStops(t *testing.T) {
	server := &callServer{away: true, script: []map[string]any{at("ringing")}}
	setupCalls(t, server)
	started := time.Now()
	res := testutil.RunCommand(t, []string{"call", "hook", "--format", "claude", "--wait", "12"}, hookSamples["claude"])
	assert.Equal(t, 0, res.ExitCode, res.Stderr)
	assert.Less(t, time.Since(started), 12*time.Second)
	assert.Contains(t, server.paths(), "POST /calls/"+callID+"/end")
	assert.Contains(t, res.Stdout, "You did not answer in time")
}

func TestCallHook_WhenNotToRing(t *testing.T) {
	for name, payload := range map[string]string{
		"helpers still work": `{"hook_event_name":"Stop","last_assistant_message":"Waiting.","background_tasks":[{"type":"subagent"}]}`,
		"a subagent stops":   `{"hook_event_name":"Stop","agent_id":"a1","last_assistant_message":"Done."}`,
		"another event":      `{"hook_event_name":"Notification"}`,
	} {
		t.Run(name, func(t *testing.T) {
			server := &callServer{away: true}
			setupCalls(t, server)
			res := testutil.RunCommand(t, []string{"call", "hook", "--format", "claude"}, payload)
			assert.Equal(t, 0, res.ExitCode, res.Stderr)
			assert.Empty(t, res.Stdout)
			assert.NotContains(t, server.paths(), "POST /calls/")
		})
	}
	// All three tools read exit code 2 from a hook as "go on".
	setupCalls(t, &callServer{})
	assert.Equal(t, 1, testutil.RunCommand(t, []string{"call", "hook", "--format", "vim"}, "{}").ExitCode)
	assert.Equal(t, 1, testutil.RunCommand(t, []string{"call", "hook", "--format", "claude"}, "").ExitCode)
}

func TestCallHook_LongMessageKeepsStartAndQuestion(t *testing.T) {
	server := &callServer{away: true, script: []map[string]any{at("ringing"), at("hung_up")}}
	setupCalls(t, server)
	message, err := json.Marshal("I did it. " + strings.Repeat("Many details here. ", 200) + "Shall I ship it?")
	require.NoError(t, err)
	testutil.RunCommand(t, []string{"call", "hook", "--format", "claude"}, `{"hook_event_name":"Stop","last_assistant_message":`+string(message)+`}`)
	say := server.requests[2].Body["say"].(string)
	assert.LessOrEqual(t, len([]rune(say)), 1000)
	assert.True(t, strings.HasPrefix(say, "I did it."))
	assert.True(t, strings.HasSuffix(say, "Shall I ship it?"))
}

// ── Setup ───────────────────────────────────────────────────────────────────

const someoneElsesSettings = `{
    "env": {"KEY": "secret"},

    "permissions": {
        "deny": ["Bash(rm *)"],
        "allow": ["Bash(ls *)"]
    },
    "hooks": {
        "Stop": [
            {"matcher": "", "hooks": [{"type": "command", "command": "say done"}]}
        ],
        "Notification": []
    },
    "model": "opus"
}
`

func setupCallHome(t *testing.T) string {
	home := setupCalls(t, &callServer{})
	require.NoError(t, os.MkdirAll(filepath.Join(home, ".claude"), 0o755))
	require.NoError(t, os.MkdirAll(filepath.Join(home, ".codex"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(home, ".claude", "settings.json"), []byte(someoneElsesSettings), 0o600))
	require.NoError(t, os.Chmod(filepath.Join(home, ".claude", "settings.json"), 0o660)) // past the umask
	require.NoError(t, os.WriteFile(filepath.Join(home, ".claude", "CLAUDE.md"), []byte("# Mine\n\nBe kind.\n"), 0o644))
	return home
}

func read(t *testing.T, parts ...string) string {
	data, err := os.ReadFile(filepath.Join(parts...))
	require.NoError(t, err)
	return string(data)
}

func setup(t *testing.T, args ...string) testutil.Result {
	return testutil.RunCommand(t, append([]string{"call", "setup"}, args...), "")
}

func TestCallSetup_ClaudeAndBack(t *testing.T) {
	home := setupCallHome(t)

	res := setup(t, "claude", "--print")
	require.Equal(t, 0, res.ExitCode, res.Stderr)
	for _, part := range []string{"CLAUDE.md", "settings.json", "copera call say", "Bash(copera call *)", "copera call hook --format claude"} {
		assert.Contains(t, res.Stdout, part)
	}
	res = setup(t, "claude")
	assert.Equal(t, 2, res.ExitCode, "it does not write without a yes")
	assert.Contains(t, res.Stderr, "--yes")
	assert.Equal(t, someoneElsesSettings, read(t, home, ".claude", "settings.json"))

	require.Equal(t, 0, setup(t, "claude", "--yes").ExitCode)
	settings, instructions := read(t, home, ".claude", "settings.json"), read(t, home, ".claude", "CLAUDE.md")
	var parsed struct {
		Permissions struct{ Allow []string }
		Hooks       struct {
			Stop []struct {
				Hooks []struct {
					Type, Command string
					Timeout       int
				}
			}
		}
	}
	require.NoError(t, json.Unmarshal([]byte(settings), &parsed))
	assert.Equal(t, []string{"Bash(ls *)", "Bash(copera call *)"}, parsed.Permissions.Allow)
	require.Len(t, parsed.Hooks.Stop, 2)
	assert.Equal(t, "say done", parsed.Hooks.Stop[0].Hooks[0].Command)
	assert.Equal(t, "copera call hook --format claude", parsed.Hooks.Stop[1].Hooks[0].Command)
	assert.Equal(t, 600, parsed.Hooks.Stop[1].Hooks[0].Timeout)
	assert.True(t, strings.HasPrefix(instructions, "# Mine\n\nBe kind.\n\n<!-- copera call: start -->\n## Calling me\n"))
	if runtime.GOOS != "windows" {
		info, err := os.Stat(filepath.Join(home, ".claude", "settings.json"))
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0o660), info.Mode().Perm(), "the file keeps its rights")
	}

	require.Equal(t, 0, setup(t, "claude", "--yes").ExitCode)
	assert.Equal(t, settings, read(t, home, ".claude", "settings.json"), "a second run adds nothing")
	assert.Equal(t, instructions, read(t, home, ".claude", "CLAUDE.md"))
	assert.Contains(t, setup(t, "claude", "--print").Stdout, "copera call say", "to copy into another tool")

	require.Equal(t, 0, setup(t, "claude", "--remove", "--yes").ExitCode)
	assert.Equal(t, someoneElsesSettings, read(t, home, ".claude", "settings.json"))
	assert.Equal(t, "# Mine\n\nBe kind.\n", read(t, home, ".claude", "CLAUDE.md"))
	assert.Contains(t, setup(t, "claude", "--remove", "--output", "plain").Stdout, "nothing to take out")
}

func TestCallSetup_NewFilesGoAwayAgain(t *testing.T) {
	for tool, files := range map[string][]string{
		"claude": {".claude/CLAUDE.md", ".claude/settings.json"},
		"codex":  {".codex/AGENTS.md", ".codex/hooks.json", ".codex/rules/copera-call.rules"},
		"gemini": {".gemini/GEMINI.md", ".gemini/settings.json", ".gemini/policies/copera-call.toml"},
	} {
		t.Run(tool, func(t *testing.T) {
			home := setupCalls(t, &callServer{})
			res := setup(t, tool, "--yes", "--json")
			require.Equal(t, 0, res.ExitCode, res.Stderr)
			assert.Contains(t, res.Stdout, `"done": true`)
			for _, file := range files {
				assert.Contains(t, read(t, home, file), "copera")
			}
			require.Equal(t, 0, setup(t, tool, "--remove", "--yes").ExitCode)
			for _, file := range files {
				assert.NoFileExists(t, filepath.Join(home, file))
			}
		})
	}
}

func TestCallSetup_OneInstructionsFileForTwoTools(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need extra rights on Windows")
	}
	home := setupCallHome(t)
	link := filepath.Join(home, ".codex", "AGENTS.md")
	require.NoError(t, os.Symlink(filepath.Join(home, ".claude", "CLAUDE.md"), link))
	require.Equal(t, 0, setup(t, "claude", "--yes").ExitCode)
	res := setup(t, "codex", "--yes")
	require.Equal(t, 0, res.ExitCode, res.Stderr)
	info, err := os.Lstat(link)
	require.NoError(t, err)
	assert.NotZero(t, info.Mode()&os.ModeSymlink, "the link stays a link")
	count := func() int { return strings.Count(read(t, home, ".claude", "CLAUDE.md"), "## Calling me") }
	assert.Equal(t, 1, count())

	require.Equal(t, 0, setup(t, "claude", "--remove", "--yes").ExitCode)
	assert.Equal(t, 1, count(), "Codex still needs it")
	require.Equal(t, 0, setup(t, "codex", "--remove", "--yes").ExitCode)
	assert.Equal(t, 0, count())
}

func TestCallSetup_KeepsALinkedFileThatHadNothingInIt(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need extra rights on Windows")
	}
	home := setupCallHome(t)
	dotfiles, path := filepath.Join(t.TempDir(), "settings.json"), filepath.Join(home, ".claude", "settings.json")
	require.NoError(t, os.WriteFile(dotfiles, []byte("{}\n"), 0o600))
	require.NoError(t, os.Remove(path))
	require.NoError(t, os.Symlink(dotfiles, path))
	require.Equal(t, 0, setup(t, "claude", "--yes").ExitCode)
	require.Equal(t, 0, setup(t, "claude", "--remove", "--yes").ExitCode)
	assert.Equal(t, "{}\n", read(t, path))
}

func TestCallSetup_KnowsAnEditedHook(t *testing.T) {
	home := setupCallHome(t)
	path := filepath.Join(home, ".claude", "settings.json")
	require.Equal(t, 0, setup(t, "claude", "--yes").ExitCode)
	edited := strings.Replace(read(t, path), "copera call hook", "/opt/copera --profile work call hook", 1)
	require.NoError(t, os.WriteFile(path, []byte(edited), 0o600))
	require.Equal(t, 0, setup(t, "claude", "--yes").ExitCode)
	assert.Equal(t, edited, read(t, path))
	res := setup(t, "claude", "--remove", "--yes", "--output", "plain")
	require.Equal(t, 0, res.ExitCode, res.Stderr)
	assert.Contains(t, res.Stdout, "/opt/copera --profile work call hook --format claude", "it shows what goes out")
	assert.Contains(t, res.Stdout, `permissions.allow: "Bash(copera call *)"`)
	assert.Equal(t, someoneElsesSettings, read(t, path))

	// Without the permission, it does not say that one goes out.
	require.Equal(t, 0, setup(t, "claude", "--yes").ExitCode)
	without := strings.Replace(read(t, path), `"Bash(copera call *)"`, `"Bash(cat *)"`, 1)
	require.NoError(t, os.WriteFile(path, []byte(without), 0o600))
	assert.NotContains(t, setup(t, "claude", "--remove", "--print").Stdout, "permissions.allow")
}

func TestCallSetup_AfterThePersonChangedTheFiles(t *testing.T) {
	home := setupCallHome(t)
	require.Equal(t, 0, setup(t, "claude", "--yes").ExitCode)
	path, settings := filepath.Join(home, ".claude", "CLAUDE.md"), filepath.Join(home, ".claude", "settings.json")

	// Their own words in our paragraph, and more text and settings around it.
	edited := strings.Replace(read(t, path), "Do not call me when", "Speak Portuguese.\n\nDo not call me when", 1) + "\nMore of mine.\n"
	require.NoError(t, os.WriteFile(path, []byte(edited), 0o644))
	var parsed map[string]any
	require.NoError(t, json.Unmarshal([]byte(read(t, settings)), &parsed))
	parsed["theme"] = "dark"
	hooks := parsed["hooks"].(map[string]any)
	hooks["Stop"] = append(hooks["Stop"].([]any), map[string]any{"hooks": []any{map[string]any{"type": "command", "command": "later"}}})
	compact, err := json.Marshal(parsed)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(settings, compact, 0o600))

	require.Equal(t, 0, setup(t, "claude", "--yes").ExitCode)
	assert.Equal(t, edited, read(t, path), "setup does not take back their words")
	assert.Equal(t, string(compact), read(t, settings))

	res := setup(t, "claude", "--remove", "--yes", "--output", "plain")
	require.Equal(t, 0, res.ExitCode, res.Stderr)
	assert.Contains(t, res.Stdout, "Speak Portuguese.", "it shows what goes out")
	assert.Equal(t, "# Mine\n\nBe kind.\n\nMore of mine.\n", read(t, path))
	var after map[string]any
	require.NoError(t, json.Unmarshal([]byte(read(t, settings)), &after))
	hooks["Stop"] = []any{hooks["Stop"].([]any)[0], hooks["Stop"].([]any)[2]}
	parsed["permissions"].(map[string]any)["allow"] = []any{"Bash(ls *)"}
	assert.Equal(t, parsed, after)

	// One mark is gone: nothing is guessed, and nothing is written.
	require.Equal(t, 0, setup(t, "claude", "--yes").ExitCode)
	broken, before := strings.Replace(read(t, path), "<!-- copera call: end -->\n", "", 1), read(t, settings)
	require.NoError(t, os.WriteFile(path, []byte(broken), 0o644))
	res = setup(t, "claude", "--remove", "--yes")
	assert.Equal(t, 5, res.ExitCode)
	assert.Equal(t, broken, read(t, path))
	assert.Equal(t, before, read(t, settings))
}

func TestCallHook_EndsWithTheTalk(t *testing.T) {
	// The tool stops, gets an answer, goes on and stops again, until the person
	// has nothing more to say.
	server := &callServer{away: true, slow: 100 * time.Millisecond, script: []map[string]any{
		at("ringing"), at("answered", "Yes."), at("answered"), at("answered", "One more."), at("answered"), at("hung_up"),
	}}
	setupCalls(t, server)
	stops := 0
	for {
		stops++
		res := testutil.RunCommand(t, []string{"call", "hook", "--format", "codex"}, hookSamples["codex"])
		require.Equal(t, 0, res.ExitCode, res.Stderr)
		if !strings.Contains(res.Stdout, "decision") || stops > 5 {
			break
		}
	}
	assert.Equal(t, 3, stops)
	assert.Empty(t, testutil.RunCommand(t, []string{"call", "hook", "--format", "codex"}, hookSamples["codex"]).Stdout)
	rings := 0
	for _, path := range server.paths() {
		if path == "POST /calls/" {
			rings++
		}
	}
	assert.Equal(t, 1, rings)
}

func TestCallSetup_CodexOverrideFile(t *testing.T) {
	home := setupCallHome(t)
	require.Equal(t, 0, setup(t, "codex", "--yes").ExitCode)
	override := filepath.Join(home, ".codex", "AGENTS.override.md")
	require.NoError(t, os.WriteFile(override, []byte("Mine.\n"), 0o644))
	require.Equal(t, 0, setup(t, "codex", "--yes").ExitCode)
	assert.Contains(t, read(t, override), "copera call say", "this is the file Codex reads now")
	require.Equal(t, 0, setup(t, "codex", "--remove", "--yes").ExitCode)
	assert.Equal(t, "Mine.\n", read(t, override))
	assert.NoFileExists(t, filepath.Join(home, ".codex", "AGENTS.md"))
}

func TestCallSetup_KeepsRulesOfThePerson(t *testing.T) {
	home := setupCallHome(t)
	path := filepath.Join(home, ".codex", "rules", "copera-call.rules")
	require.Equal(t, 0, setup(t, "codex", "--yes").ExitCode)
	mine := "prefix_rule(pattern=[\"ls\"], decision=\"allow\")\n"
	require.NoError(t, os.WriteFile(path, []byte(read(t, path)+mine), 0o644))
	require.Equal(t, 0, setup(t, "codex", "--yes").ExitCode)
	assert.Equal(t, 1, strings.Count(read(t, path), `"copera", "call"`))
	require.Equal(t, 0, setup(t, "codex", "--remove", "--yes").ExitCode)
	assert.Equal(t, mine, read(t, path))
}

func TestCallSetup_LeavesAFileItCannotReadAlone(t *testing.T) {
	home := setupCallHome(t)
	path := filepath.Join(home, ".claude", "settings.json")
	for _, text := range []string{"{\n  // mine\n  \"model\": \"opus\"\n}\n", `{"hooks": "off"}`} {
		require.NoError(t, os.WriteFile(path, []byte(text), 0o600))
		res := setup(t, "claude", "--yes")
		assert.Equal(t, 5, res.ExitCode)
		assert.Contains(t, res.Stderr, "settings.json")
		assert.Equal(t, text, read(t, path))
		assert.Equal(t, "# Mine\n\nBe kind.\n", read(t, home, ".claude", "CLAUDE.md"), "all or nothing")
	}
}
