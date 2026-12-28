package caller

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// A call lasts an hour at most, and a process ID comes back sooner or later.
const stateLifetime = 24 * time.Hour

// State is what the commands of one tool session share.
type State struct {
	Session string `json:"session"`
	// CallID is the call that is still open, if any.
	CallID string `json:"callId,omitempty"`
	// ClosedAt and ClosedAs say when and how the last call ended.
	ClosedAt time.Time `json:"closedAt,omitzero"`
	ClosedAs string    `json:"closedAs,omitempty"`
	// SilentFrom is the earliest time a silence can be about the last message.
	SilentFrom time.Time `json:"silentFrom,omitzero"`
	// Spoke is set once this session called or left a message, so that answers
	// can be waiting for it.
	Spoke   bool      `json:"spoke,omitempty"`
	SavedAt time.Time `json:"savedAt"`

	path string
}

// loadState finds the state of a session. Without a session ID, the process
// that owns the commands and the project folder stand for the session.
func loadState(session, project string) *State {
	id := "session:" + session
	if session == "" {
		id = fmt.Sprintf("process:%d:%s", owner(), project)
	}
	sum := sha256.Sum256([]byte(id))
	state := &State{path: filepath.Join(stateDir(), hex.EncodeToString(sum[:12])+".json")}
	if ownDir(filepath.Dir(state.path)) {
		data, err := os.ReadFile(state.path)
		if err == nil && (json.Unmarshal(data, state) != nil || time.Since(state.SavedAt) > stateLifetime) {
			*state = State{path: state.path}
		}
	}
	if session != "" {
		state.Session = session
	} else if state.Session == "" {
		state.Session = "cli-" + rand.Text()
		_ = state.Save() // the next command should come from the same session
	}
	return state
}

// stateDir is per user, because the temp folder can be shared.
func stateDir() string {
	return filepath.Join(os.TempDir(), fmt.Sprintf("copera-calls-%d", os.Getuid()))
}

// ownDir reports whether dir is a folder of this user, and no link to one. In a
// shared temp folder, somebody else could have made it first.
func ownDir(dir string) bool {
	info, err := os.Lstat(dir)
	return err == nil && info.IsDir() && ownedByUser(info)
}

// Remember notes how the call stands, for the next command.
func (s *State) Remember(callID, status string, open bool) error {
	if open {
		s.CallID = callID
	} else {
		s.CallID = ""
		s.ClosedAt = time.Now()
		s.ClosedAs = status
	}
	return s.Save()
}

// Save writes the state for the next command.
func (s *State) Save() error {
	s.SavedAt = time.Now()
	data, err := json.Marshal(s)
	if err != nil {
		return err
	}
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if !ownDir(dir) {
		return fmt.Errorf("%s belongs to somebody else", dir)
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		return err
	}
	temp, err := os.CreateTemp(dir, ".state-*") // 0600
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	if _, err := temp.Write(data); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	return os.Rename(temp.Name(), s.path)
}
