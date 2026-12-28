package commands

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/copera/copera-cli/internal/caller"
	"github.com/copera/copera-cli/internal/exitcodes"
	"github.com/copera/copera-cli/internal/jsonedit"
	"github.com/spf13/cobra"
)

const (
	callBlockStart = "<!-- copera call: start -->"
	callBlockEnd   = "<!-- copera call: end -->"
	callHook       = "copera call hook"
	callAllowed    = "Bash(copera call *)"
)

// callInstructions tells the tool how to ring its person. The person decides
// when: a tool that rang after every task would soon be switched off.
//
//go:embed calls_setup.md
var callInstructions string

// callTool is what 'copera call' knows about one coding tool.
type callTool struct {
	name   string
	caller *caller.Tool

	// The stop hook: its event, how it says "go on", and how many seconds the
	// tool lets it run when its entry has no timeout.
	event     string
	decision  string
	hookLimit int
	hookEntry any

	config       connectTool
	instructions string
	settings     string
	allow        string // a rule in the settings that lets the command run
	rulePath     string // or a file of its own with that rule
	rule         string
	next         []string
}

type hookCommand struct {
	Name    string `json:"name,omitempty"`
	Type    string `json:"type"`
	Command string `json:"command"`
	Timeout int    `json:"timeout"`
}

type hookGroup struct {
	Hooks []hookCommand `json:"hooks"`
}

func hookEntry(name, command string, timeout int) hookGroup {
	return hookGroup{[]hookCommand{{Name: name, Type: "command", Command: command, Timeout: timeout}}}
}

func toolNamed(name string) *caller.Tool {
	for i := range caller.Tools {
		if caller.Tools[i].Name == name {
			return &caller.Tools[i]
		}
	}
	panic("unknown calling tool " + name)
}

// Checked on 2026-12-26 against the pages named at each tool.
var callTools = []*callTool{
	{
		// code.claude.com/docs/en/hooks (Stop, timeout in seconds, 600 by
		// default), /permissions (Bash rules) and /memory (user CLAUDE.md).
		name: "claude", caller: toolNamed("Claude Code"),
		event: "Stop", decision: "block", hookLimit: 600,
		hookEntry:    hookEntry("", callHook+" --format claude", 600),
		config:       connectTool{"claude", []string{"claude"}, ".claude", "CLAUDE_CONFIG_DIR"},
		instructions: "CLAUDE.md", settings: "settings.json", allow: callAllowed,
		next: []string{"Start a new Claude Code session and say: call me when you are done."},
	},
	{
		// developers.openai.com/codex/hooks (Stop, seconds, 600 by default, and
		// the review of new hooks), /rules (runs outside the sandbox, which has
		// no network) and /guides/agents-md.
		name: "codex", caller: toolNamed("Codex"),
		event: "Stop", decision: "block", hookLimit: 600,
		hookEntry:    hookEntry("", callHook+" --format codex", 600),
		config:       connectTool{"codex", []string{"codex"}, ".codex", "CODEX_HOME"},
		instructions: "AGENTS.md", settings: "hooks.json",
		rulePath: filepath.Join("rules", "copera-call.rules"),
		rule:     "# Written by copera call setup.\nprefix_rule(pattern=[\"copera\", \"call\"], decision=\"allow\")\n",
		next: []string{
			"Start a new Codex session and say: call me when you are done.",
			"For away, open /hooks in Codex once and trust the Copera hook. Codex skips it until then.",
		},
	},
	{
		// gemini-cli docs: hooks/reference.md (AfterAgent, milliseconds, 60000
		// by default), reference/policy-engine.md and cli/gemini-md.md.
		name: "gemini", caller: toolNamed("Gemini CLI"),
		event: "AfterAgent", decision: "deny", hookLimit: 60,
		hookEntry:    hookEntry("copera-call", callHook+" --format gemini --wait 590", 600_000),
		config:       connectTool{"gemini", []string{"gemini"}, ".gemini", "GEMINI_CLI_HOME"},
		instructions: "GEMINI.md", settings: "settings.json",
		rulePath: filepath.Join("policies", "copera-call.toml"),
		rule:     "# Written by copera call setup.\n[[rule]]\ntoolName = \"run_shell_command\"\ncommandPrefix = \"copera call\"\ndecision = \"allow\"\npriority = 100\n",
		next:     []string{"Start a new Gemini CLI session and say: call me when you are done."},
	},
}

func findCallTool(name string) (*callTool, error) {
	for _, tool := range callTools {
		if tool.name == name {
			return tool, nil
		}
	}
	return nil, fmt.Errorf("unknown tool %q; use claude, codex or gemini", name)
}

type callSetupFile struct {
	Path   string   `json:"path"`
	Action string   `json:"action"`
	Text   []string `json:"text,omitempty"` // what goes in, or out
	before []byte
	after  []byte // nil: no such file
}

func (f *callSetupFile) changes() bool { return !sameConnectFile(f.before, f.after) }

func newCallSetupCmd(cli *CLI) *cobra.Command {
	var yes, show, remove bool
	cmd := &cobra.Command{
		Use:   "setup claude|codex|gemini",
		Short: "Teach a coding tool to call you, or undo that",
		Long: `Teach a coding tool to call you. This writes, for your user:

  1. a short paragraph in the tool's instructions file
  2. the permission to run 'copera call' without asking
  3. a stop hook, which rings only while 'copera away on'

It shows everything first and asks. It changes nothing else in those files, and
a second run adds nothing.

--remove takes everything about Copera calls out again, also a hook or a
permission for 'copera call' that you edited or wrote yourself. It shows them
first, as they stand in your files, and asks.`,
		Args: callArgs(cobra.ExactArgs(1)),
		RunE: func(cmd *cobra.Command, args []string) error {
			tool, err := findCallTool(args[0])
			if err != nil {
				return callUsage(cli, "%v", err)
			}
			home, err := connectHome(cli.homeDir)
			if err != nil {
				return reportConnectError(cli, err)
			}
			return runCallSetup(cli, home, tool, yes, show, remove)
		},
	}
	cmd.Flags().BoolVar(&yes, "yes", false, "Write without asking")
	cmd.Flags().BoolVar(&show, "print", false, "Only show what would be written")
	cmd.Flags().BoolVar(&remove, "remove", false, "Take out everything setup wrote")
	return cmd
}

func runCallSetup(cli *CLI, home string, tool *callTool, yes, show, remove bool) error {
	files, problem := tool.plan(home, remove)
	result := struct {
		Tool  string          `json:"tool"`
		Done  bool            `json:"done"`
		Files []callSetupFile `json:"files"`
		Next  []string        `json:"next,omitempty"`
	}{Tool: tool.name, Files: files}
	asJSON := cli.Printer.IsExplicitJSON()

	pending := false
	line := cli.Printer.PrintLine
	if asJSON {
		line = func(text string) { cli.Printer.Info("%s", text) }
	}
	for _, file := range files {
		pending = pending || file.changes()
		line(fmt.Sprintf("%-10s %s", file.Action, file.Path))
		if file.Action == "unchanged" && !show {
			continue
		}
		for _, text := range file.Text {
			for _, row := range strings.Split(strings.TrimRight(text, "\n"), "\n") {
				line(strings.TrimRight("    "+row, " "))
			}
			line("")
		}
	}
	finish := func() error {
		if asJSON {
			return cli.Printer.PrintJSON(result)
		}
		for _, text := range result.Next {
			line(text)
		}
		return nil
	}
	if problem != nil {
		return reportConnectError(cli, problem)
	}
	if show {
		return finish()
	}
	question := "Write this?"
	if remove {
		question = "Take this out?"
	}
	if pending {
		ok, err := confirmConnectChange(cli, yes, question)
		if err != nil || !ok {
			return err
		}
		if err := applyCallSetup(home, files); err != nil {
			return reportConnectError(cli, err)
		}
	}
	result.Done = true
	switch {
	case remove && pending:
		result.Next = []string{"Copera calls are out of " + tool.caller.Name + "."}
	case remove:
		result.Next = []string{"There was nothing to take out."}
	default:
		result.Next = tool.nextSteps(cli, home)
	}
	return finish()
}

func (t *callTool) nextSteps(cli *CLI, home string) []string {
	var steps []string
	cli.configDir = home // as the call commands do
	if cfg, err := cli.LoadConfig(); err != nil || cfg.RequireToken() != nil {
		steps = append(steps, "Sign in first: copera auth login")
	}
	if _, err := exec.LookPath("copera"); err != nil {
		steps = append(steps, "Put copera on your PATH: "+t.caller.Name+" cannot find it.")
	}
	if !t.config.detected(home) {
		steps = append(steps, t.caller.Name+" was not found on this computer.")
	}
	steps = append(steps, t.next...)
	return append(steps, "To be rung whenever it stops, run: copera away on")
}

// ── The plan ────────────────────────────────────────────────────────────────

func (t *callTool) folder(home string) (string, error) {
	dir, err := t.config.configDir(home)
	if t.name == "gemini" && os.Getenv(t.config.override) != "" {
		dir = filepath.Join(dir, t.config.directory) // it names the folder above
	}
	return dir, err
}

// instructionFiles returns the file the tool reads, or with all set every file
// that setup may have written to.
func (t *callTool) instructionFiles(dir string, all bool) []string {
	files := []string{filepath.Join(dir, t.instructions)}
	if t.name == "codex" {
		// Codex reads this file instead of AGENTS.md when it is not empty.
		override := filepath.Join(dir, "AGENTS.override.md")
		if info, err := os.Stat(override); err == nil && info.Size() > 0 {
			if all {
				return append(files, override)
			}
			return []string{override}
		}
	}
	return files
}

// The person may have added flags, such as --profile.
var hookCall = regexp.MustCompile(`\bcopera\S*\s(.*\s)?call\s+hook\b`)

func (t *callTool) isHook(raw json.RawMessage) bool {
	var hook hookCommand
	return json.Unmarshal(raw, &hook) == nil && hookCall.MatchString(hook.Command)
}

func (t *callTool) isRule(raw json.RawMessage) bool {
	var rule string
	return json.Unmarshal(raw, &rule) == nil && rule == t.allow
}

func (t *callTool) hookPath() []string { return []string{"hooks", t.event, jsonedit.Each, "hooks"} }

// plan works out every change before anything is written. With a problem it
// still returns the files, so that they can be shown.
func (t *callTool) plan(home string, remove bool) ([]callSetupFile, error) {
	dir, err := t.folder(home)
	if err != nil {
		return nil, err
	}
	var files []callSetupFile
	var problem error
	add := func(name string, text []string, change func(file *callSetupFile) ([]byte, error)) {
		file := callSetupFile{Path: name, Text: text}
		path, err := realPath(name)
		if err == nil {
			file.Path = path
			file.before, err = readConnectFile(home, path)
		}
		if err == nil {
			file.after, err = change(&file)
		}
		// A file with nothing else in it goes away, unless a link points to it.
		if rest := string(bytes.TrimSpace(file.after)); remove && file.changes() && path == name && (rest == "" || rest == "{}") {
			file.after = nil
		}
		switch {
		case err != nil:
			file.Action = "problem"
			file.after = file.before
			if problem == nil {
				problem = exitcodes.New(exitcodes.Conflict, fmt.Errorf("nothing was written. %s: %w", file.Path, err))
			}
		case !file.changes():
			file.Action = "unchanged"
		case file.before == nil:
			file.Action = "new"
		case file.after == nil:
			file.Action = "delete"
		default:
			file.Action = "update"
		}
		files = append(files, file)
	}

	block := callBlockStart + "\n" + callInstructions + callBlockEnd + "\n"
	for _, name := range t.instructionFiles(dir, remove) {
		add(name, []string{block}, func(file *callSetupFile) ([]byte, error) {
			text := file.before
			if remove && t.sharesInstructions(home, file.Path) {
				return text, nil
			}
			after, err := changeBlock(text, block, remove)
			if remove && err == nil && len(after) < len(text) {
				// What goes out is what stands there, with the person's own edits.
				start, end := bytes.Index(text, []byte(callBlockStart)), bytes.Index(text, []byte(callBlockEnd))
				file.Text = []string{string(text[start : end+len(callBlockEnd)])}
			}
			return after, err
		})
	}

	shown := []string{"hooks." + t.event + ": " + pretty(t.hookEntry)}
	if t.allow != "" {
		shown = append([]string{"permissions.allow: " + pretty(t.allow)}, shown...)
	}
	add(filepath.Join(dir, t.settings), shown, func(file *callSetupFile) ([]byte, error) {
		if !remove {
			return t.addSettings(file.before)
		}
		after, removed, err := t.removeSettings(file.before)
		if len(removed) > 0 {
			file.Text = removed
		}
		return after, err
	})

	if t.rulePath != "" {
		add(filepath.Join(dir, t.rulePath), []string{t.rule}, func(file *callSetupFile) ([]byte, error) {
			text := file.before
			switch there := bytes.Contains(text, []byte(t.rule)); {
			case remove && there:
				// The person may have added rules of their own.
				return bytes.Replace(text, []byte(t.rule), []byte{}, 1), nil
			case remove || there:
				return text, nil
			case len(text) > 0 && !bytes.HasSuffix(text, []byte("\n")):
				text = append(text, '\n')
			}
			return append(text, t.rule...), nil
		})
	}
	return files, problem
}

// removeSettings also returns what it took out, as it stood in the file: the
// person may have edited it, or written it in the first place.
func (t *callTool) removeSettings(text []byte) (after []byte, removed []string, err error) {
	take := func(match func(json.RawMessage) bool, path ...string) error {
		name := strings.Join(path[:2], ".") + ": "
		after, err = jsonedit.Remove(after, func(raw json.RawMessage) bool {
			if !match(raw) {
				return false
			}
			removed = append(removed, name+string(raw))
			return true
		}, path...)
		return err
	}
	after = text
	if t.allow != "" {
		if err = take(t.isRule, "permissions", "allow"); err != nil {
			return nil, nil, plainJSON(err)
		}
	}
	if err = take(t.isHook, t.hookPath()...); err != nil {
		return nil, nil, plainJSON(err)
	}
	return after, removed, nil
}

func (t *callTool) addSettings(text []byte) ([]byte, error) {
	var err error
	if t.allow != "" && !jsonedit.Has(text, t.isRule, "permissions", "allow") {
		if text, err = jsonedit.Append(text, t.allow, "permissions", "allow"); err != nil {
			return nil, plainJSON(err)
		}
	}
	if !jsonedit.Has(text, t.isHook, t.hookPath()...) {
		if text, err = jsonedit.Append(text, t.hookEntry, "hooks", t.event); err != nil {
			return nil, plainJSON(err)
		}
	}
	if !json.Valid(text) {
		return nil, errors.New("the change would break this file")
	}
	return text, nil
}

func plainJSON(err error) error {
	if errors.Is(err, jsonedit.ErrNotPlain) {
		return errors.New("this is not plain JSON (a comment or a stray comma?), so it stays as it is. Fix it, or add the lines above yourself")
	}
	return err
}

// sharesInstructions reports whether another tool that is set up reads the same
// file, for example through a symlink from AGENTS.md to CLAUDE.md.
func (t *callTool) sharesInstructions(home, path string) bool {
	for _, other := range callTools {
		if other == t {
			continue
		}
		dir, err := other.folder(home)
		if err != nil {
			continue
		}
		if theirs, err := realPath(other.instructionFiles(dir, false)[0]); err != nil || theirs != path {
			continue
		}
		settings, err := os.ReadFile(filepath.Join(dir, other.settings))
		if err == nil && jsonedit.Has(settings, other.isHook, other.hookPath()...) {
			return true
		}
	}
	return false
}

// changeBlock puts the marked block at the end of the text, or takes it out. A
// block that is there stays as it is: the person may have made it their own.
func changeBlock(text []byte, block string, remove bool) ([]byte, error) {
	newline := "\n"
	if bytes.Contains(text, []byte("\r\n")) {
		newline = "\r\n"
		block = strings.ReplaceAll(block, "\n", newline)
	}
	start := bytes.Index(text, []byte(callBlockStart))
	end := bytes.Index(text, []byte(callBlockEnd))
	if (start < 0) != (end < 0) || end < start {
		return nil, errors.New("only one of the two copera call marks is there; delete that line and run this again")
	}
	if (start < 0) == remove {
		return text, nil
	}
	if !remove {
		before := string(text)
		if before != "" && !strings.HasSuffix(before, newline) {
			before += newline
		}
		if before != "" {
			before += newline
		}
		return []byte(before + block), nil
	}
	head, tail := text[:start], bytes.TrimPrefix(text[end+len(callBlockEnd):], []byte(newline))
	if bytes.HasSuffix(head, []byte(newline+newline)) {
		head = head[:len(head)-len(newline)]
	}
	return []byte(string(head) + string(tail)), nil
}

func pretty(value any) string {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return ""
	}
	return string(data)
}

// realPath follows symlinks, so that a linked dotfile stays a link.
func realPath(path string) (string, error) {
	real, err := filepath.EvalSymlinks(path)
	if err == nil {
		return real, nil
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	if _, err := os.Lstat(path); err == nil {
		return "", exitcodes.Newf(exitcodes.Conflict, "%s is a link to a file that does not exist", path)
	}
	if path == filepath.Dir(path) {
		return path, nil
	}
	dir, err := realPath(filepath.Dir(path))
	return filepath.Join(dir, filepath.Base(path)), err
}

// applyCallSetup writes the files, or puts all of them back when one fails.
func applyCallSetup(home string, files []callSetupFile) error {
	for i, file := range files {
		if !file.changes() {
			continue
		}
		if err := replaceConnectFile(home, file.Path, file.before, file.after); err != nil {
			for _, done := range files[:i] {
				if done.changes() {
					err = errors.Join(err, replaceConnectFile(home, done.Path, done.after, done.before))
				}
			}
			return err
		}
	}
	return nil
}
