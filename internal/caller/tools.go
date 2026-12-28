package caller

import "os"

// Tool is a coding tool that runs copera for a person.
type Tool struct {
	Name string
	// Marker is a variable the tool sets for the commands it runs.
	Marker string
	// SessionID is a variable with the ID of the tool's session, if it has one.
	SessionID string
	// Process is the tool's program name, for a tool without a marker.
	Process string
}

// Tools lists the markers that were checked at the source on 2026-12-26. A tool
// can start another one, and the inner one inherits the outer one's variables:
// Claude Code starts the others most often, so it is asked last.
var Tools = []Tool{
	// Session ID in the environment of every command:
	// github.com/openai/codex codex-rs/protocol/src/shell_environment.rs and
	// codex-rs/core/src/exec_env.rs (the docs do not list it).
	{Name: "Codex", Marker: "CODEX_SESSION_ID", SessionID: "CODEX_SESSION_ID"},
	// "it sets the GEMINI_CLI=1 environment variable in the subprocess's
	// environment": gemini-cli docs/tools/shell.md. No session ID for commands.
	{Name: "Gemini CLI", Marker: "GEMINI_CLI"},
	// "PI_CODING_AGENT=true is Pi-specific and lets child processes detect that
	// they run inside Pi": pi docs/environment-variables.md.
	{Name: "Pi", Marker: "PI_CODING_AGENT", SessionID: "PI_SESSION_ID"},
	// github.com/anomalyco/opencode packages/core/src/tool/plugin/shell.ts sets
	// both for every command (the docs do not list them).
	{Name: "OpenCode", Marker: "OPENCODE", SessionID: "OPENCODE_SESSION_ID"},
	// Hooks get GROK_SESSION_ID: docs.grok.com/build/features/hooks. Commands
	// get no documented marker, so those are known by the program "grok".
	{Name: "Grok Build", Marker: "GROK_SESSION_ID", SessionID: "GROK_SESSION_ID", Process: "grok"},
	// "Use the CURSOR_AGENT environment variable in your shell config to
	// detect": cursor.com/docs/agent/tools/terminal.
	{Name: "Cursor", Marker: "CURSOR_AGENT"},
	// CLAUDECODE is "set to 1 in subprocesses Claude Code spawns", and the
	// session ID "matches the session_id field in the hook JSON input":
	// code.claude.com/docs/en/env-vars.
	{Name: "Claude Code", Marker: "CLAUDECODE", SessionID: "CLAUDE_CODE_SESSION_ID"},
}

var unknownTool = Tool{Name: "Copera CLI"}

// Detect finds the tool that runs this command.
func Detect() *Tool {
	for i := range Tools {
		if os.Getenv(Tools[i].Marker) != "" {
			return &Tools[i]
		}
	}
	for _, process := range ancestors() {
		for i := range Tools {
			if Tools[i].Process != "" && Tools[i].Process == process.name {
				return &Tools[i]
			}
		}
	}
	return &unknownTool
}

func (t *Tool) session() string {
	if t.SessionID == "" {
		return ""
	}
	return os.Getenv(t.SessionID)
}
