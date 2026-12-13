package commands_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/copera/copera-cli/internal/output"
	"github.com/copera/copera-cli/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAPIErrorTransientOutput(t *testing.T) {
	for _, tc := range []struct {
		name                   string
		status, exit           int
		retryAfter, suggestion string
		transient              bool
	}{
		{"rate limit", 429, 6, "0", "Copera is limiting requests; wait 0 seconds and retry", true},
		{"service unavailable", 503, 1, "17", "Copera is limiting requests; wait 17 seconds and retry", true},
		{"internal error without Retry-After", 500, 1, "", "Copera is limiting requests; wait 60 seconds and retry", true},
		{"not found", 404, 3, "", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := testutil.NewMockServer(t, testutil.MockRoutes{
				"POST /board": func(w http.ResponseWriter, r *http.Request) {
					w.Header().Set("Retry-After", tc.retryAfter)
					testutil.RespondError(w, tc.status, "MOCK_ERROR", "mock failure")
				},
			}.Handler())
			setupHome(t, server.URL)
			res := testutil.RunCommand(t, []string{"boards", "create", "--name", "Example", "--json"}, "")
			assert.Equal(t, tc.exit, res.ExitCode)
			var got output.StructuredError
			require.NoError(t, json.Unmarshal([]byte(res.Stderr), &got))
			assert.Equal(t, output.StructuredError{
				Error: "api_error", Message: "MOCK_ERROR: mock failure",
				Suggestion: tc.suggestion, Transient: tc.transient,
			}, got)
		})
	}
}

func TestAPIErrorCause(t *testing.T) {
	server := testutil.NewMockServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(409)
		w.Write([]byte(`{"message":"Already exists","cause":"duplicate","details":{"existingId":"abc"}}`))
	}))
	setupHome(t, server.URL)
	args := []string{"boards", "create", "--name", "Example"}
	res := testutil.RunCommand(t, append(args, "--json"), "")
	require.Equal(t, 5, res.ExitCode)
	assert.JSONEq(t, `{"error":"api_error","message":"Already exists","cause":"duplicate","details":{"existingId":"abc"},"transient":false}`, res.Stderr)
	res = testutil.RunCommand(t, append(args, "--output", "plain"), "")
	assert.Contains(t, res.Stderr, "Already exists (duplicate)")
}
