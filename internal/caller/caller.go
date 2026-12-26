// Package caller answers two questions for a command that rings a person: which
// tool is calling, and which call does it have open. Every command is a new
// process, so the second answer lives in a small file per session.
package caller

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/copera/copera-cli/internal/api"
)

// SessionEnv names the variable that pins the session for a script.
const SessionEnv = "COPERA_CALLER_SESSION"

// Flags are what the person or tool said about itself on the command line.
type Flags struct {
	As      string
	About   string
	Session string
}

// Open says who is calling from dir and loads what this session remembers.
// Flags win over COPERA_CALLER_* variables, and those over what was detected.
// tool is the tool that is known to call (from a hook), or nil to detect it. An
// empty dir is the working directory.
func Open(flags Flags, tool *Tool, dir string) (api.Caller, *State) {
	if tool == nil {
		tool = Detect()
	}
	if dir == "" {
		dir, _ = os.Getwd()
	}
	project := projectDir(dir)
	name := firstOf(flags.As, os.Getenv("COPERA_CALLER_NAME"), tool.Name)
	who := api.Caller{
		Name:  cut(name, 100),
		Key:   toolKey(name),
		About: cut(firstOf(flags.About, os.Getenv("COPERA_CALLER_ABOUT"), folderName(project)), 160),
	}
	session := firstOf(flags.Session, os.Getenv(SessionEnv), tool.session())
	state := loadState(cut(session, 256), project)
	who.Session = state.Session
	return who, state
}

func firstOf(values ...string) string {
	for _, value := range values {
		if value = strings.Join(strings.Fields(value), " "); value != "" {
			return value
		}
	}
	return ""
}

func cut(text string, limit int) string {
	if runes := []rune(text); len(runes) > limit {
		return string(runes[:limit])
	}
	return text
}

var notInKey = regexp.MustCompile(`[^a-z0-9]+`)

// toolKey picks the icon and groups the replies. It follows the server's rule
// for a caller without a key, so both sides name the same tool the same way.
func toolKey(name string) string {
	key := cut(strings.Trim(notInKey.ReplaceAllString(strings.ToLower(name), "_"), "_"), 64)
	return firstOf(key, "cli")
}

// projectDir is the top folder of the Git checkout around dir, or dir itself.
func projectDir(dir string) string {
	for at := dir; ; at = filepath.Dir(at) {
		if _, err := os.Lstat(filepath.Join(at, ".git")); err == nil {
			return at
		}
		if at == filepath.Dir(at) {
			return dir
		}
	}
}

func folderName(dir string) string {
	if dir == "" || dir == filepath.Dir(dir) {
		return ""
	}
	return filepath.Base(dir)
}
