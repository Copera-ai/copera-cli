package caller

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// isolate hides the tool that runs these tests and gives them a temp folder.
func isolate(t *testing.T) {
	t.Helper()
	for _, name := range []string{"COPERA_CALLER_NAME", "COPERA_CALLER_ABOUT", SessionEnv} {
		t.Setenv(name, "")
	}
	for _, tool := range Tools {
		t.Setenv(tool.Marker, "")
		if tool.SessionID != "" {
			t.Setenv(tool.SessionID, "")
		}
	}
	t.Setenv("TMPDIR", t.TempDir())
}

func TestDetect(t *testing.T) {
	for _, tool := range Tools {
		t.Run(tool.Name, func(t *testing.T) {
			isolate(t)
			t.Setenv(tool.Marker, "1")
			assert.Equal(t, tool.Name, Detect().Name)
			// Started by Claude Code, a tool still is itself.
			t.Setenv("CLAUDECODE", "1")
			assert.Equal(t, tool.Name, Detect().Name)
		})
	}
}

func TestIdentityPrecedence(t *testing.T) {
	isolate(t)
	project := filepath.Join(t.TempDir(), "billing-service")
	dir := filepath.Join(project, "apps", "api")
	require.NoError(t, os.MkdirAll(dir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(project, ".git"), nil, 0o644)) // a worktree

	who, _ := Open(Flags{}, &unknownTool, dir)
	assert.Equal(t, "Copera CLI", who.Name)
	assert.Equal(t, "copera_cli", who.Key)
	assert.Equal(t, "billing-service", who.About)
	assert.NotEmpty(t, who.Session)

	t.Setenv("CLAUDECODE", "1")
	t.Setenv("CLAUDE_CODE_SESSION_ID", "from-claude")
	who, _ = Open(Flags{}, nil, dir)
	assert.Equal(t, "Claude Code", who.Name)
	assert.Equal(t, "claude_code", who.Key)
	assert.Equal(t, "from-claude", who.Session)

	t.Setenv("COPERA_CALLER_NAME", "Nightly  build")
	t.Setenv("COPERA_CALLER_ABOUT", "release")
	t.Setenv(SessionEnv, "from-env")
	who, _ = Open(Flags{}, nil, dir)
	assert.Equal(t, "Nightly build", who.Name)
	assert.Equal(t, "nightly_build", who.Key)
	assert.Equal(t, "release", who.About)
	assert.Equal(t, "from-env", who.Session)

	who, _ = Open(Flags{As: "日本", About: "docs", Session: "from-flag"}, nil, dir)
	assert.Equal(t, "日本", who.Name)
	assert.Equal(t, "cli", who.Key)
	assert.Equal(t, "docs", who.About)
	assert.Equal(t, "from-flag", who.Session)
}

func TestStateIsSharedByTheCommandsOfOneSession(t *testing.T) {
	isolate(t)
	project := t.TempDir()
	first := loadState("", project)
	require.NoError(t, first.Remember("call1", "ringing", true))
	assert.Equal(t, first.Session, loadState("", project).Session)
	assert.Equal(t, "call1", loadState("", project).CallID)

	assert.Empty(t, loadState("", t.TempDir()).CallID, "another project")
	assert.Empty(t, loadState("s", project).CallID, "another session")

	if runtime.GOOS != "windows" {
		info, err := os.Stat(first.path)
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	}

	require.NoError(t, first.Remember("call1", "ended", false))
	closed := loadState("", project)
	assert.Empty(t, closed.CallID)
	assert.WithinDuration(t, time.Now(), closed.ClosedAt, time.Minute)
}

func TestOldOrBrokenStateIsForgotten(t *testing.T) {
	isolate(t)
	state := loadState("s", "")
	require.NoError(t, state.Remember("call1", "ringing", true))
	require.NoError(t, os.WriteFile(state.path, []byte(`{"callId":"call1","savedAt":"2020-01-01T00:00:00Z"}`), 0o600))
	assert.Empty(t, loadState("s", "").CallID)
	require.NoError(t, os.WriteFile(state.path, []byte(`{"callId":`), 0o600))
	assert.Empty(t, loadState("s", "").CallID)
}

func TestStateOfSomebodyElseIsNotRead(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("every user has a temp folder of their own")
	}
	isolate(t)
	elsewhere := t.TempDir()
	planted := loadState("s", "")
	require.NoError(t, os.WriteFile(filepath.Join(elsewhere, filepath.Base(planted.path)),
		[]byte(`{"closedAs":"hung_up","closedAt":"`+time.Now().Format(time.RFC3339)+`","savedAt":"`+time.Now().Format(time.RFC3339)+`"}`), 0o600))
	require.NoError(t, os.Symlink(elsewhere, stateDir()))
	state := loadState("s", "")
	assert.Empty(t, state.ClosedAs)
	assert.ErrorContains(t, state.Remember("call1", "ringing", true), "belongs to somebody else")

	// The same file in a folder of our own counts.
	require.NoError(t, os.Remove(stateDir()))
	require.NoError(t, os.Rename(elsewhere, stateDir()))
	assert.Equal(t, "hung_up", loadState("s", "").ClosedAs)

	if os.Getuid() != 0 {
		root, err := os.Lstat("/")
		require.NoError(t, err)
		assert.False(t, ownedByUser(root))
	}
}

func TestOwnerOutlivesTheShell(t *testing.T) {
	chain := ancestors()
	require.NotEmpty(t, chain)
	assert.Equal(t, os.Getppid(), chain[0].pid)
	assert.Equal(t, owner(), owner())
}
