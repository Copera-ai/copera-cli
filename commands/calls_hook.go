package commands

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/copera/copera-cli/internal/api"
	"github.com/copera/copera-cli/internal/caller"
	"github.com/copera/copera-cli/internal/exitcodes"
	"github.com/spf13/cobra"
)

const (
	// hookMargin is left between this command and the tool's own limit.
	hookMargin = 10
	// hookCheckTime bounds the look for answers and for away, which happens on
	// every stop.
	hookCheckTime = 10 * time.Second
)

// hookPayload holds the fields of a stop hook that the three tools send:
// code.claude.com/docs/en/hooks#stop, developers.openai.com/codex/hooks#stop
// and AfterAgent in gemini-cli docs/hooks/reference.md.
type hookPayload struct {
	Event       string `json:"hook_event_name"`
	SessionID   string `json:"session_id"`
	Dir         string `json:"cwd"`
	AgentID     string `json:"agent_id"`
	LastMessage string `json:"last_assistant_message"`
	Response    string `json:"prompt_response"` // Gemini CLI
	Background  []struct {
		Type string `json:"type"`
	} `json:"background_tasks"` // Claude Code
}

// comesBack reports whether the tool only pauses until its own helpers finish.
func (p hookPayload) comesBack() bool {
	return slices.ContainsFunc(p.Background, func(task struct {
		Type string `json:"type"`
	}) bool {
		return task.Type == "subagent" || task.Type == "workflow"
	})
}

func newCallHookCmd(cli *CLI, who *caller.Flags) *cobra.Command {
	var format string
	var wait int
	cmd := &cobra.Command{
		Use:   "hook --format claude|codex|gemini",
		Short: "Stop hook of a coding tool: ring when away is on, and hand over answers",
		Long: `Runs as the stop hook of a coding tool. 'copera call setup' installs it.

It reads the hook's JSON from stdin. Answers the person gave in the CLI chat go
to the tool. When away is on, it rings with the tool's last message and hands
the spoken answer to the tool. Otherwise it ends at once and prints nothing.

It never fails: a problem is written to stderr, and the tool stops as usual.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			// No exit code 2 here, ever: all three tools read it as "go on".
			tool, err := findCallTool(format)
			if err != nil {
				return err
			}
			var payload hookPayload
			// Reads one JSON value, so an open stdin does not block.
			if err := json.NewDecoder(cli.Stdin).Decode(&payload); err != nil {
				return fmt.Errorf("this command reads a hook's JSON from stdin: %w", err)
			}
			if payload.AgentID != "" || (payload.Event != "" && payload.Event != tool.event) {
				return nil
			}
			if !cmd.Flags().Changed("wait") {
				wait = tool.hookLimit - hookMargin
			}
			ctx, cancel := context.WithTimeout(cmd.Context(), time.Duration(wait)*time.Second)
			defer cancel()
			if err := runCallHook(ctx, cli, *who, tool, payload); err != nil {
				cli.Printer.Info("copera call hook: %v", err)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&format, "format", "", "The tool whose hook this is: claude, codex or gemini")
	cmd.Flags().IntVar(&wait, "wait", 0, "Seconds this may take (default: the tool's hook limit minus 10)")
	return cmd
}

func runCallHook(ctx context.Context, cli *CLI, who caller.Flags, tool *callTool, payload hookPayload) error {
	client, err := callClient(cli)
	if err != nil {
		return err
	}
	if who.Session == "" && os.Getenv(caller.SessionEnv) == "" && tool.caller.SessionID != "" {
		// The commands of this tool see the same ID in their environment.
		who.Session = payload.SessionID
	}
	identity, state := caller.Open(who, tool.caller, payload.Dir)
	session := &callSession{cli: cli, client: client, who: identity, state: state}

	check, cancel := context.WithTimeout(ctx, hookCheckTime)
	defer cancel()
	replies, err := session.replies(check, time.Now(), true)
	if err != nil {
		return err
	}
	if len(replies) > 0 {
		return tool.goOn(cli, repliesText(replies))
	}
	away, err := client.CallAway(check)
	if err != nil || !away {
		return err
	}
	if payload.comesBack() {
		return nil
	}
	text := spokenMessage(payload)
	if state.CallID == "" && time.Since(state.ClosedAt) < callIdle {
		// They were just on the phone or just missed it, so this does not ring.
		if state.ClosedAs == "ended" || state.ClosedAs == "cancelled" {
			return nil // the tool said goodbye itself
		}
		_, err = client.CallMessage(ctx, identity, text)
		return err
	}

	deadline, _ := ctx.Deadline()
	// The last seconds are for hanging up.
	call, early, err := session.ask(ctx, text, "", deadline.Add(-2*callGoodbye))
	if call != nil && len(call.Heard) > 0 {
		session.remember(call)
		return tool.goOn(cli, answerText(call, early))
	}
	if err != nil {
		return err
	}
	session.remember(call)
	if call.Open() {
		// The tool stops now, so nobody would be left on this side of the line.
		last, err := session.hangUp(ctx, "")
		if err != nil {
			return err
		}
		if len(last.Heard) > 0 {
			return tool.goOn(cli, answerText(last, false))
		}
	}
	note := ""
	switch outcome := callOutcomes[call.Status]; {
	case call.Open():
		note = "You did not answer in time. The message is in Copera."
	case outcome.code == exitcodes.NotReached:
		note = toPerson.Replace(outcome.message)
	default:
		return nil // the person ended the call and knows
	}
	// Shown to the person when they come back to the terminal.
	return cli.Printer.PrintJSON(map[string]string{"systemMessage": "Copera: " + note})
}

// toPerson turns a message about the person into one for them.
var toPerson = strings.NewReplacer("They ", "You ", callLeft, " The message is waiting for you in Copera.")

// answerText hands the words to the tool. Early words are from before the person
// heard the tool's last message.
func answerText(call *api.Call, early bool) string {
	words := make([]string, len(call.Heard))
	for i, heard := range call.Heard {
		words[i] = oneLine(heard.Text)
	}
	text := "The user answered you on the phone, through Copera: \""
	if early {
		text = "Before the user heard your last message, they said on the phone, through Copera: \""
	}
	text += strings.Join(words, " ") + "\"\n\n"
	if call.Open() {
		return text + "They are still on the line and will hear your next final message, so keep it short and speakable. To hang up instead, run: copera call end \"<goodbye>\""
	}
	return text + "The call is over now. Do not call again about this."
}

func repliesText(replies []api.CallReply) string {
	var text strings.Builder
	text.WriteString("The user answered you in Copera:\n")
	for _, reply := range replies {
		if reply.InReplyTo.Text != "" {
			fmt.Fprintf(&text, "\nYour message: %s", truncateRunes(oneLine(reply.InReplyTo.Text), 300))
		}
		fmt.Fprintf(&text, "\nTheir answer: %s\n", oneLine(reply.Text))
	}
	return text.String()
}

// goOn prints the answer in the form that makes the tool continue with it.
func (t *callTool) goOn(cli *CLI, text string) error {
	return cli.Printer.PrintJSON(struct {
		Decision string `json:"decision"`
		Reason   string `json:"reason"`
	}{t.decision, text})
}

// ── From a written message to a spoken one ──────────────────────────────────

var (
	codeBlock  = regexp.MustCompile("(?s)```.*?(```|$)")
	tableRow   = regexp.MustCompile(`(?m)^\s*\|.*$`)
	linkTarget = regexp.MustCompile(`!?\[([^\]]*)\]\([^)]*\)`)
	lineMark   = regexp.MustCompile(`(?m)^\s*(?:#{1,6}|[-*+>])\s+`)
	emphasis   = strings.NewReplacer("**", "", "__", "", "`", "")
	sentence   = regexp.MustCompile(`[.!?:]\s+`)
)

// spokenMessage turns the tool's last message into something to listen to.
func spokenMessage(payload hookPayload) string {
	text := payload.LastMessage + payload.Response
	text = codeBlock.ReplaceAllString(text, " ")
	text = tableRow.ReplaceAllString(text, " ")
	text = linkTarget.ReplaceAllString(text, "$1")
	text = lineMark.ReplaceAllString(text, "")
	text = oneLine(emphasis.Replace(text))
	if text == "" {
		return "I have stopped and I am waiting for you."
	}
	return shorten(text, api.CallSayLimit)
}

// shorten keeps the start, which says what was done, and the end, which holds
// the question, and cuts between sentences.
func shorten(text string, limit int) string {
	if utf8.RuneCountInString(text) <= limit {
		return text
	}
	runes := []rune(text)
	head, tail := string(runes[:limit*6/10]), string(runes[len(runes)-limit*3/10:])
	if ends := sentence.FindAllStringIndex(head, -1); len(ends) > 0 {
		head = head[:ends[len(ends)-1][0]+1]
	}
	if start := sentence.FindStringIndex(tail); start != nil {
		tail = tail[start[1]:]
	}
	return head + " … " + tail
}
