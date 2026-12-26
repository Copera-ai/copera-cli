package commands

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/copera/copera-cli/internal/api"
	"github.com/copera/copera-cli/internal/caller"
	"github.com/copera/copera-cli/internal/exitcodes"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

func newCallCmd(cli *CLI) *cobra.Command {
	who := &caller.Flags{}
	cmd := &cobra.Command{
		Use:   "call",
		Short: "Ring yourself from a coding tool and get the spoken answer",
		Long: `Ring the person who owns the token, in Copera, and get their spoken answer.

  copera call say "The build is done. Shall I deploy it?"

stdout carries only the words of the person. Everything else is on stderr.
With --json, stdout carries { status, callId, heard, messageId }.

Exit codes:
  0   the person answered, or the call ended
  10  not reached: no answer, declined, quiet hours, busy or switched off;
      the message waits for them in Copera
  11  the person hung up
  12  the person picked up and said nothing
  13  no answer to this message yet: run 'copera call wait'

Calls need a personal token (cp_pat_...) with the Notifications permission. The
token comes from your home folder or the environment: these commands ignore the
.copera.toml of a project.`,
		Example: `  copera call setup claude
  copera call say "Tests are green. Shall I open the pull request?"
  copera call end "Thank you, bye."`,
		Args: cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				return cmd.Help()
			}
			// Help on stdout would look like the person's words.
			return callUsage(cli, "unknown command %q; to speak, use: copera call say \"...\"", args[0])
		},
	}
	addCallerFlags(cmd.PersistentFlags(), who)
	cmd.AddCommand(
		newCallSayCmd(cli, who),
		newCallWaitCmd(cli, who),
		newCallEndCmd(cli, who),
		newCallRepliesCmd(cli, who),
		newCallStatusCmd(cli, who),
		newCallHookCmd(cli, who),
		newCallSetupCmd(cli),
	)
	return cmd
}

func addCallerFlags(flags *pflag.FlagSet, who *caller.Flags) {
	flags.StringVar(&who.As, "as", "", "Name shown on the ringing screen (default: the coding tool that runs this)")
	flags.StringVar(&who.About, "about", "", "What the call is about (default: the project folder)")
	flags.StringVar(&who.Session, "session", "", "ID that groups the commands of one session (default: the tool's session)")
}

func addWaitFlag(cmd *cobra.Command, wait *int, value int) {
	cmd.Flags().IntVar(wait, "wait", value, "Seconds to wait for an answer")
}

// ── call say ────────────────────────────────────────────────────────────────

func newCallSayCmd(cli *CLI, who *caller.Flags) *cobra.Command {
	var reason string
	var wait int
	cmd := &cobra.Command{
		Use:   "say <text>",
		Short: "Ring the person, or speak in the open call, and print the answer",
		Long: `Ring the person, or speak in the call that is already open, and print the answer.

Pass - as the text to read it from stdin.`,
		Args: callArgs(cobra.MinimumNArgs(1)),
		RunE: func(cmd *cobra.Command, args []string) error {
			text, err := callText(cli, args, api.CallSayLimit)
			if err != nil {
				return err
			}
			if utf8.RuneCountInString(reason) > api.CallReasonLimit {
				return callUsage(cli, "--reason can have at most %d characters", api.CallReasonLimit)
			}
			if err := checkWait(cli, wait); err != nil {
				return err
			}
			session, err := openCallSession(cli, who)
			if err != nil {
				return err
			}
			deadline := time.Now().Add(time.Duration(wait) * time.Second)
			ctx, cancel := context.WithDeadline(cmd.Context(), deadline.Add(callGrace))
			defer cancel()

			call, early, err := session.ask(ctx, text, reason, deadline)
			if err != nil {
				if call != nil && len(call.Heard) > 0 {
					_ = session.printCall(call)
				}
				return callError(cli, err)
			}
			return session.report(call, early)
		},
	}
	cmd.Flags().StringVar(&reason, "reason", "", "Short line on the ringing screen (default: the first sentence)")
	addWaitFlag(cmd, &wait, callWaitDefault)
	return cmd
}

// ── call wait ───────────────────────────────────────────────────────────────

func newCallWaitCmd(cli *CLI, who *caller.Flags) *cobra.Command {
	var wait int
	cmd := &cobra.Command{
		Use:   "wait",
		Short: "Keep listening in the open call and print what the person says",
		Args:  callArgs(cobra.NoArgs),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := checkWait(cli, wait); err != nil {
				return err
			}
			session, err := openCallSession(cli, who)
			if err != nil {
				return err
			}
			if session.state.CallID == "" {
				cli.Printer.PrintError("no_call", "No call is open from here.",
					"Start one with 'copera call say \"...\"'. Read answers that came later with 'copera call replies'.", false)
				return exitcodes.Newf(exitcodes.NotFound, "no call is open")
			}
			deadline := time.Now().Add(time.Duration(wait) * time.Second)
			ctx, cancel := context.WithDeadline(cmd.Context(), deadline.Add(callGrace))
			defer cancel()
			call, err := session.listen(ctx, &api.Call{CallID: session.state.CallID}, deadline)
			if err != nil {
				session.forgetMissing(err)
				return callError(cli, err)
			}
			return session.report(call, false)
		},
	}
	addWaitFlag(cmd, &wait, callWaitDefault)
	return cmd
}

// ── call end ────────────────────────────────────────────────────────────────

func newCallEndCmd(cli *CLI, who *caller.Flags) *cobra.Command {
	return &cobra.Command{
		Use:   "end [goodbye]",
		Short: "Say goodbye and hang up, or stop the ringing",
		Long: `Say goodbye and hang up, or stop the ringing.

When the person said something you have not heard yet, this prints it and leaves
the call open, so that you can answer.`,
		Args: callArgs(cobra.ArbitraryArgs),
		RunE: func(cmd *cobra.Command, args []string) error {
			goodbye := ""
			if len(args) > 0 {
				var err error
				if goodbye, err = callText(cli, args, api.CallSayLimit); err != nil {
					return err
				}
			}
			session, err := openCallSession(cli, who)
			if err != nil {
				return err
			}
			if session.state.CallID == "" {
				cli.Printer.Info("No call is open.")
				return session.printCall(&api.Call{Status: "none"})
			}
			ctx, cancel := context.WithTimeout(cmd.Context(), callGoodbye+speakTime(goodbye)+callGrace)
			defer cancel()
			call, err := session.client.CallPoll(ctx, session.state.CallID, 0)
			if err == nil && call.Open() && len(call.Heard) > 0 {
				session.remember(call)
				cli.Printer.Info("They said this before you hung up, so the call is still open. Answer it, or run 'copera call end' again.")
				return session.printCall(call)
			}
			if err == nil && call.Open() {
				call, err = session.hangUp(ctx, goodbye)
			}
			if err != nil {
				session.forgetMissing(err)
				return callError(cli, err)
			}
			session.remember(call)
			cli.Printer.Info("The call is over.")
			return session.printCall(call)
		},
	}
}

// ── call replies ────────────────────────────────────────────────────────────

func newCallRepliesCmd(cli *CLI, who *caller.Flags) *cobra.Command {
	var wait int
	cmd := &cobra.Command{
		Use:   "replies",
		Short: "Print the answers the person gave later, in the CLI chat",
		Long: `Print the answers the person gave after a call they missed or a message you left.

Each answer is handed out once. After this session called or left a message, it
gets only its own answers. Before that, it gets those of earlier sessions of the
same tool in the same project.`,
		Args: callArgs(cobra.NoArgs),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := checkWait(cli, wait); err != nil {
				return err
			}
			session, err := openCallSession(cli, who)
			if err != nil {
				return err
			}
			deadline := time.Now().Add(time.Duration(wait) * time.Second)
			ctx, cancel := context.WithDeadline(cmd.Context(), deadline.Add(callGrace))
			defer cancel()
			replies, err := session.replies(ctx, deadline, session.state.Spoke)
			if err != nil {
				return callError(cli, err)
			}
			if cli.Printer.IsExplicitJSON() {
				return cli.Printer.PrintJSON(struct {
					Replies []api.CallReply `json:"replies"`
				}{append([]api.CallReply{}, replies...)})
			}
			if len(replies) == 0 {
				cli.Printer.Info("No new answers.")
			}
			for _, reply := range replies {
				if reply.InReplyTo.Text != "" {
					cli.Printer.Info("To your message: %s", truncateRunes(oneLine(reply.InReplyTo.Text), 160))
				}
				cli.Printer.PrintLine(oneLine(reply.Text))
			}
			return nil
		},
	}
	addWaitFlag(cmd, &wait, 0)
	return cmd
}

// ── call status ─────────────────────────────────────────────────────────────

func newCallStatusCmd(cli *CLI, who *caller.Flags) *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Show who is calling, the open call and whether away is on",
		Args:  callArgs(cobra.NoArgs),
		RunE: func(cmd *cobra.Command, args []string) error {
			session, err := openCallSession(cli, who)
			if err != nil {
				return err
			}
			ctx, cancel := context.WithTimeout(cmd.Context(), callGrace)
			defer cancel()
			result := struct {
				Caller api.Caller `json:"caller"`
				Call   *api.Call  `json:"call"`
				Away   bool       `json:"away"`
			}{Caller: session.who}
			if result.Away, err = session.client.CallAway(ctx); err != nil {
				return callError(cli, err)
			}
			if id := session.state.CallID; id != "" {
				// The server hands out words once, so this shows them too.
				result.Call, err = session.client.CallPoll(ctx, id, 0)
				if err != nil && !session.forgetMissing(err) {
					return callError(cli, err)
				}
				if err == nil {
					session.remember(result.Call)
				}
			}
			if cli.Printer.IsJSON() {
				return cli.Printer.PrintJSON(result)
			}
			from := result.Caller.Name
			if result.Caller.About != "" {
				from += " · " + result.Caller.About
			}
			cli.Printer.PrintLine("Calling as: " + from)
			if result.Call == nil {
				cli.Printer.PrintLine("Call:       none")
			} else {
				cli.Printer.PrintLine(fmt.Sprintf("Call:       %s (%s)", result.Call.Status, result.Call.CallID))
				for _, heard := range result.Call.Heard {
					cli.Printer.PrintLine("They said:  " + oneLine(heard.Text))
				}
			}
			cli.Printer.PrintLine("Away:       " + onOff(result.Away))
			return nil
		},
	}
}

// ── notify ──────────────────────────────────────────────────────────────────

func newNotifyCmd(cli *CLI) *cobra.Command {
	who := &caller.Flags{}
	cmd := &cobra.Command{
		Use:   "notify <text>",
		Short: "Leave yourself a message in Copera, without ringing",
		Long: `Leave the person who owns the token a message in their CLI chat, without ringing.

Read the answer later with 'copera call replies'. Pass - to read the text from stdin.`,
		Args: callArgs(cobra.MinimumNArgs(1)),
		RunE: func(cmd *cobra.Command, args []string) error {
			text, err := callText(cli, args, api.CallMessageLimit)
			if err != nil {
				return err
			}
			session, err := openCallSession(cli, who)
			if err != nil {
				return err
			}
			ctx, cancel := context.WithTimeout(cmd.Context(), callGrace)
			defer cancel()
			id, err := session.client.CallMessage(ctx, session.who, text)
			if err != nil {
				return callError(cli, err)
			}
			session.state.Spoke = true
			_ = session.state.Save()
			if cli.Printer.IsJSON() {
				return cli.Printer.PrintJSON(map[string]string{"messageId": id})
			}
			cli.Printer.Info("The message is in Copera.")
			return nil
		},
	}
	addCallerFlags(cmd.Flags(), who)
	return cmd
}

// ── away ────────────────────────────────────────────────────────────────────

func newAwayCmd(cli *CLI) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "away",
		Short: "Let your coding tools ring you whenever they stop",
		Long:  `While away is on, every tool set up with 'copera call setup' rings you when it stops.`,
	}
	run := func(set *bool) func(*cobra.Command, []string) error {
		return func(cmd *cobra.Command, args []string) error {
			client, err := callClient(cli)
			if err != nil {
				return err
			}
			ctx, cancel := context.WithTimeout(cmd.Context(), callGrace)
			defer cancel()
			var away bool
			if set == nil {
				away, err = client.CallAway(ctx)
			} else {
				away, err = client.CallSetAway(ctx, *set)
			}
			if err != nil {
				return callError(cli, err)
			}
			if cli.Printer.IsJSON() {
				return cli.Printer.PrintJSON(map[string]bool{"away": away})
			}
			if away {
				cli.Printer.PrintLine("Away is on. Tools you set up with 'copera call setup' ring you when they stop.")
			} else {
				cli.Printer.PrintLine("Away is off. Tools ring you only when you ask them to.")
			}
			return nil
		}
	}
	on, off := true, false
	cmd.AddCommand(
		&cobra.Command{Use: "on", Short: "Ring me whenever a tool stops", Args: callArgs(cobra.NoArgs), RunE: run(&on)},
		&cobra.Command{Use: "off", Short: "Ring me only when I ask for it", Args: callArgs(cobra.NoArgs), RunE: run(&off)},
		&cobra.Command{Use: "status", Short: "Show whether away is on", Args: callArgs(cobra.NoArgs), RunE: run(nil)},
	)
	return cmd
}

// ── Errors and input ────────────────────────────────────────────────────────

func callRetryable(ctx context.Context, err error) bool {
	var apiErr *api.APIError
	if errors.As(err, &apiErr) {
		return apiErr.StatusCode == http.StatusTooManyRequests || apiErr.StatusCode >= 500
	}
	return ctx.Err() == nil
}

// callError says in plain words why Copera could not call.
func callError(cli *CLI, err error) error {
	var apiErr *api.APIError
	if !errors.As(err, &apiErr) {
		message := "Could not reach Copera."
		if errors.Is(err, context.DeadlineExceeded) || os.IsTimeout(err) {
			message = "Copera did not answer in time."
		}
		cli.Printer.PrintErrorWithDetails("no_connection", message, "Check the connection and run the command again.", true, err.Error(), nil)
		return exitcodes.New(exitcodes.Error, err)
	}
	kind, message, next, transient := "", "", "", false
	switch status := apiErr.StatusCode; {
	case status == http.StatusUnauthorized:
		kind = "not_logged_in"
		message = "Copera did not accept this token."
		next = "Calls need your own personal token (cp_pat_...), not an integration key. Run 'copera auth login'."
	case status == http.StatusForbidden:
		kind = "not_allowed"
		message = "This token may not call you."
		next = "Make a personal token with the Notifications permission: run 'copera auth login'."
	case status == http.StatusNotFound:
		kind = "not_found"
		message = "Copera does not know this call, or this server has no calls yet."
		next = "Start a new one with 'copera call say \"...\"'."
	case status == http.StatusTooManyRequests:
		kind = "too_many_calls"
		message = "Too many calls or messages in a short time."
		next = "Try again in a minute."
		if apiErr.HasRetryAfter || apiErr.RetryAfterSeconds > 0 {
			next = fmt.Sprintf("Try again in %d seconds.", max(apiErr.RetryAfterSeconds, 1))
		}
		transient = true
	case status >= 500:
		kind = "server_error"
		message = "Copera has a problem at the moment."
		next = "Try again in a minute."
		transient = true
	default:
		return apiError(cli, err)
	}
	cli.Printer.PrintErrorWithDetails(kind, message, next, transient, apiErr.Error(), nil)
	return exitcodes.New(apiErr.ExitCode(), err)
}

func callUsage(cli *CLI, format string, args ...any) error {
	err := exitcodes.Newf(exitcodes.Usage, format, args...)
	cli.Printer.PrintError("invalid_input", err.Error(), "", false)
	return err
}

func callArgs(check cobra.PositionalArgs) cobra.PositionalArgs {
	return func(cmd *cobra.Command, args []string) error {
		if err := check(cmd, args); err != nil {
			return exitcodes.New(exitcodes.Usage, err)
		}
		return nil
	}
}

func checkWait(cli *CLI, wait int) error {
	if wait < 0 || wait > callWaitMax {
		return callUsage(cli, "--wait must be between 0 and %d seconds", callWaitMax)
	}
	return nil
}

func callText(cli *CLI, args []string, limit int) (string, error) {
	text := strings.Join(args, " ")
	if text == "-" {
		data, err := io.ReadAll(io.LimitReader(cli.Stdin, 1<<20))
		if err != nil {
			return "", callUsage(cli, "could not read stdin: %v", err)
		}
		text = string(data)
	}
	text = strings.TrimSpace(text)
	if text == "" {
		return "", callUsage(cli, "the text is empty")
	}
	if length := utf8.RuneCountInString(text); length > limit {
		return "", callUsage(cli, "the text has %d characters; at most %d fit, so make it shorter", length, limit)
	}
	return text, nil
}

func oneLine(text string) string { return strings.Join(strings.Fields(text), " ") }

func truncateRunes(text string, limit int) string {
	if runes := []rune(text); len(runes) > limit {
		return string(runes[:limit-1]) + "…"
	}
	return text
}

func onOff(on bool) string {
	if on {
		return "on"
	}
	return "off"
}
