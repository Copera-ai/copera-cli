package commands

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"time"
	"unicode/utf8"

	"github.com/copera/copera-cli/internal/api"
	"github.com/copera/copera-cli/internal/caller"
	"github.com/copera/copera-cli/internal/exitcodes"
)

const (
	// callWaitDefault ends before the two minutes most coding tools give a
	// shell command.
	callWaitDefault = 100
	callWaitMax     = 3600
	// callGrace is what a command may take on top of its wait, for a slow
	// connection. After that it gives up, so a terminal never hangs.
	callGrace = 15 * time.Second
	// callRetryPause is the pause after a wait that failed or came back early.
	callRetryPause = time.Second

	// callSilence is how long the server lets a person think. It keeps reporting
	// an older silence until the new message was spoken.
	callSilence = 45 * time.Second
	// callIdle is when the server gives up on a tool that says and asks nothing.
	// For that long, a person who hung up is not rung again.
	callIdle = 2 * time.Minute
	// callHearing is the least time between a message and an answer to it.
	callHearing = 3 * time.Second
	// callGoodbye is how long the server may take to hang up, on top of speaking.
	callGoodbye = 5 * time.Second
)

// speakTime is about how long it takes to say the text.
func speakTime(text string) time.Duration {
	return time.Duration(utf8.RuneCountInString(text)) * 80 * time.Millisecond
}

// callSession is one command's view of the call: who calls and what is open.
type callSession struct {
	cli    *CLI
	client *api.Client
	who    api.Caller
	state  *caller.State
}

// callClient reads the person's own config and never that of the folder they
// are in. Setup lets tools run these commands without asking, and a cloned
// project must not decide where the token goes.
func callClient(cli *CLI) (*api.Client, error) {
	home, err := connectHome(cli.homeDir)
	if err != nil {
		return nil, reportConnectError(cli, err)
	}
	cli.configDir = home
	client, _, err := requireAPIClient(cli)
	return client, err
}

func openCallSession(cli *CLI, who *caller.Flags) (*callSession, error) {
	client, err := callClient(cli)
	if err != nil {
		return nil, err
	}
	identity, state := caller.Open(*who, nil, "")
	return &callSession{cli: cli, client: client, who: identity, state: state}, nil
}

// ask speaks and waits for the answer. early means that the words in the call
// are no answer to the text: the person said them before they could hear it.
// With an error, the call can still hold words, and those come only once.
func (s *callSession) ask(ctx context.Context, text, reason string, deadline time.Time) (call *api.Call, early bool, err error) {
	call, err = s.say(ctx, text, reason)
	if err != nil || len(call.Heard) > 0 {
		return call, true, err
	}
	said, talking := time.Now(), call.Status == "answered"
	if call, err = s.listen(ctx, call, deadline); err != nil {
		return nil, false, err
	}
	if call.Status == "ended" && len(call.Heard) == 0 {
		// Nobody knows whether they still heard it.
		_, err = s.client.CallMessage(ctx, s.who, text)
	}
	return call, talking && time.Since(said) < callHearing, err
}

// say speaks in the open call or rings.
func (s *callSession) say(ctx context.Context, text, reason string) (*api.Call, error) {
	call, delivered, err := s.sayInLastCall(ctx, text)
	if err != nil {
		return call, err
	}
	if !delivered {
		earlier := call.Heard
		if call, err = s.client.CallStart(ctx, api.CallStartInput{Say: text, Caller: s.who, Reason: reason}); err != nil {
			return &api.Call{Status: "ended", Heard: earlier}, err
		}
		call.Heard = append(earlier, call.Heard...)
	}
	s.state.Spoke = true
	s.state.SilentFrom = time.Now().Add(callSilence + speakTime(text))
	s.dropOldSilence(call)
	// Saved before the wait: when the terminal is killed now, 'call wait'
	// still finds the call.
	s.remember(call)
	return call, nil
}

// sayInLastCall goes on with the call of the last command. When that one is
// over, the text is not delivered and a new call should ring. A person who just
// hung up is not rung again: the text waits for them as a message.
func (s *callSession) sayInLastCall(ctx context.Context, text string) (call *api.Call, delivered bool, err error) {
	call = &api.Call{}
	switch {
	case s.state.CallID != "" && time.Since(s.state.SavedAt) < callIdle:
		if call, err = s.client.CallSay(ctx, s.state.CallID, text); err != nil {
			if s.forgetMissing(err) {
				err = nil
			}
			return &api.Call{}, false, err
		}
	case s.state.CallID == "" && time.Since(s.state.ClosedAt) < callIdle:
		call.Status = s.state.ClosedAs
	}
	if call.Status == "hung_up" || call.Status == "declined" {
		_, err = s.client.CallMessage(ctx, s.who, text)
		return call, true, err
	}
	return call, call.Open(), nil
}

// hangUp ends the call and returns it with what the person said meanwhile. The
// server says the goodbye first, and the person can still talk until then. Its
// status is "ended" from the start of the goodbye, so only time tells when it is
// over. Until then the call stays saved: after a lost connection, the next
// command still gets their last words.
func (s *callSession) hangUp(ctx context.Context, goodbye string) (*api.Call, error) {
	call := &api.Call{CallID: s.state.CallID}
	var err error
	if call.Status, err = s.client.CallEnd(ctx, call.CallID, goodbye); err != nil {
		return nil, err
	}
	deadline := time.Now().Add(callGoodbye + speakTime(goodbye))
	for call.Status == "ended" && len(call.Heard) == 0 && time.Now().Before(deadline) {
		asked := time.Now()
		last, err := s.client.CallPoll(ctx, call.CallID, pollSeconds(deadline))
		if err != nil {
			if s.forgetMissing(err) {
				break
			}
			if !callRetryable(ctx, err) || time.Until(deadline) < callRetryPause {
				return nil, err
			}
		} else if call.Heard = last.Heard; last.Status == "hung_up" {
			break
		}
		if len(call.Heard) == 0 {
			pauseAfter(ctx, asked, deadline)
		}
	}
	s.remember(call)
	return call, nil
}

// dropOldSilence corrects a silence that cannot be about the last message: the
// person had no time to think about it yet.
func (s *callSession) dropOldSilence(call *api.Call) {
	if call.Status == "silence" && time.Now().Before(s.state.SilentFrom) {
		call.Status = "answered"
	}
}

// listen waits until the person spoke, the call came to a result or the
// deadline passed. A call without a status yet is asked about at least once. A
// lost connection only costs a retry while there is time.
func (s *callSession) listen(ctx context.Context, call *api.Call, deadline time.Time) (*api.Call, error) {
	for call.Status == "" || (call.Waiting() && len(call.Heard) == 0) {
		seconds := pollSeconds(deadline)
		if seconds == 0 && call.Status != "" {
			break
		}
		asked := time.Now()
		next, err := s.client.CallPoll(ctx, call.CallID, seconds)
		if err == nil {
			call = next
			s.dropOldSilence(call)
		} else if !callRetryable(ctx, err) || time.Until(deadline) < callRetryPause {
			return nil, err
		}
		if err != nil || (call.Waiting() && len(call.Heard) == 0) {
			pauseAfter(ctx, asked, deadline)
		}
	}
	return call, nil
}

// replies waits for answers from the CLI chat. With own set it asks only for
// the answers to this session: another session of the same tool may work in
// the same project, and it needs its own.
func (s *callSession) replies(ctx context.Context, deadline time.Time, own bool) ([]api.CallReply, error) {
	from := s.who
	if own {
		from = api.Caller{Session: s.who.Session}
	}
	for {
		seconds := pollSeconds(deadline)
		asked := time.Now()
		replies, err := s.client.CallReplies(ctx, from, seconds)
		if err != nil && (!callRetryable(ctx, err) || time.Until(deadline) < callRetryPause) {
			return nil, err
		}
		if len(replies) > 0 || seconds == 0 {
			return replies, nil
		}
		pauseAfter(ctx, asked, deadline)
	}
}

// pollSeconds is how long the next request may wait.
func pollSeconds(deadline time.Time) int {
	seconds := int(math.Round(time.Until(deadline).Seconds()))
	return min(max(seconds, 0), api.CallPollSeconds)
}

// pauseAfter keeps a request that came back at once from being repeated at once.
func pauseAfter(ctx context.Context, asked, deadline time.Time) {
	if time.Since(asked) >= callRetryPause {
		return
	}
	select {
	case <-ctx.Done():
	case <-time.After(min(callRetryPause, time.Until(deadline))):
	}
}

func (s *callSession) remember(call *api.Call) {
	if call.CallID == "" {
		return
	}
	if err := s.state.Remember(call.CallID, call.Status, call.Open()); err != nil && call.Open() {
		s.cli.Printer.Info("Could not save the open call (%v), so 'copera call wait' will not find it.", err)
	}
}

// forgetMissing drops a call the server does not know any more.
func (s *callSession) forgetMissing(err error) bool {
	var apiErr *api.APIError
	if !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusNotFound {
		return false
	}
	s.remember(&api.Call{CallID: s.state.CallID, Status: "ended"})
	return true
}

// ── Results ─────────────────────────────────────────────────────────────────

type callOutcome struct {
	code    int
	message string
	next    string
}

const (
	callLeft    = " Your message is waiting for them in Copera."
	callReplies = "Carry on with what you can. Run 'copera call replies' later to read the answer."
	callWait    = "Run 'copera call wait'."
)

// callOutcomes says what a status means when the person said nothing.
var callOutcomes = map[string]callOutcome{
	"ended":       {exitcodes.OK, "The call is over, and they said nothing more. Your message is in Copera.", ""},
	"cancelled":   {exitcodes.OK, "The call was cancelled.", ""},
	"no_answer":   {exitcodes.NotReached, "They did not pick up." + callLeft, callReplies},
	"declined":    {exitcodes.NotReached, "They declined the call." + callLeft, callReplies},
	"quiet_hours": {exitcodes.NotReached, "They have quiet hours now, so nothing rang." + callLeft, callReplies},
	"busy":        {exitcodes.NotReached, "They are in another call, so nothing rang." + callLeft, callReplies},
	"disabled": {exitcodes.NotReached, "Calls from tools are switched off in Copera, so nothing rang." + callLeft,
		"They can switch them on in Copera: AI Settings, Voice, Outside tools (Copera CLI)."},
	"hung_up":  {exitcodes.HungUp, "They hung up." + callLeft, "Carry on and do not call again."},
	"silence":  {exitcodes.Silence, "They picked up and said nothing.", "Say it again with 'copera call say', or hang up with 'copera call end'."},
	"queued":   {exitcodes.Pending, "They are on the phone with another tool. Your call is next in line.", callWait},
	"ringing":  {exitcodes.Pending, "It is still ringing.", callWait},
	"answered": {exitcodes.Pending, "They picked up and have not answered yet.", callWait},
}

// report prints the person's words, or says why there are none, and turns the
// result into the exit code. Early words are no answer to the last message, so
// their exit code is not 0: a "yes" to the question before must not pass for a
// "yes" to this one.
func (s *callSession) report(call *api.Call, early bool) error {
	s.remember(call)
	if err := s.printCall(call); err != nil {
		return err
	}
	printer := s.cli.Printer
	outcome, known := callOutcomes[call.Status]
	switch {
	case len(call.Heard) > 0 && !early:
		if !call.Open() {
			printer.Info("The call is over now.")
		}
		return nil
	case len(call.Heard) > 0 && call.Open():
		outcome = callOutcome{exitcodes.Pending, "They said this before they heard your new message, and have not answered that yet.", callWait}
	case !known:
		outcome = callOutcome{exitcodes.Error, fmt.Sprintf("This version does not know the call status %q.", call.Status), "Run 'copera update'."}
	case outcome.code == exitcodes.OK:
		printer.Info("%s", outcome.message)
		return nil
	}
	printer.PrintError(call.Status, outcome.message, outcome.next, outcome.code == exitcodes.Pending)
	return exitcodes.New(outcome.code, errors.New(outcome.message))
}

func (s *callSession) printCall(call *api.Call) error {
	printer := s.cli.Printer
	if printer.IsExplicitJSON() {
		if call.Heard == nil {
			call.Heard = []api.CallHeard{}
		}
		return printer.PrintJSON(call)
	}
	for _, heard := range call.Heard {
		printer.PrintLine(oneLine(heard.Text))
	}
	return nil
}
