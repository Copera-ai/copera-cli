package api

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

const (
	// CallPollSeconds is the longest wait the server accepts in one request.
	CallPollSeconds = 55
	// CallSayLimit and CallMessageLimit are the server's limits, in characters.
	CallSayLimit     = 1000
	CallReasonLimit  = 120
	CallMessageLimit = 4000

	// callTimeout leaves a full long-poll the time to answer; the usual client
	// gives up after 30 seconds.
	callTimeout = 70 * time.Second
)

// Caller is the tool that calls, as the person sees it on the ringing screen.
type Caller struct {
	Name    string `json:"name"`
	Key     string `json:"key,omitempty"`
	About   string `json:"about,omitempty"`
	Session string `json:"session,omitempty"`
}

// CallHeard is one thing the person said. The server hands out each one once.
type CallHeard struct {
	ID   string `json:"id"`
	Text string `json:"text"`
	At   string `json:"at"`
}

// Call is the state of a call after a request or a wait.
type Call struct {
	Status    string      `json:"status"`
	CallID    string      `json:"callId"`
	Heard     []CallHeard `json:"heard"`
	MessageID string      `json:"messageId,omitempty"`
}

// Waiting reports whether an answer can still come without saying more.
func (c *Call) Waiting() bool {
	return c.Status == "queued" || c.Status == "ringing" || c.Status == "answered"
}

// Open reports whether the person can still be spoken to in this call.
func (c *Call) Open() bool { return c.Waiting() || c.Status == "silence" }

// CallStartInput is the body for POST /calls.
type CallStartInput struct {
	Say    string `json:"say"`
	Caller Caller `json:"caller"`
	Reason string `json:"reason,omitempty"`
}

// CallReply is an answer the person gave later, in the CLI chat.
type CallReply struct {
	ID        string `json:"id"`
	Text      string `json:"text"`
	At        string `json:"at"`
	InReplyTo struct {
		MessageID string `json:"messageId"`
		Text      string `json:"text"`
	} `json:"inReplyTo"`
}

// CallStart rings the token's owner. When this caller has an open call, the
// server speaks in that one instead, so it never rings twice.
//
// It does not wait: the caller learns the call ID at once and can come back
// for the answer even when its terminal is killed.
func (c *Client) CallStart(ctx context.Context, input CallStartInput) (*Call, error) {
	return callRequest[Call](ctx, c, http.MethodPost, "/calls/", input)
}

// CallSay speaks in a call. When the call is over it only returns how it ended:
// the text is not delivered, and nothing rings.
func (c *Client) CallSay(ctx context.Context, callID, text string) (*Call, error) {
	body := struct {
		Text string `json:"text"`
	}{text}
	return callRequest[Call](ctx, c, http.MethodPost, "/calls/"+url.PathEscape(callID)+"/say", body)
}

// CallPoll waits up to waitSeconds for new words or the end of the call.
func (c *Client) CallPoll(ctx context.Context, callID string, waitSeconds int) (*Call, error) {
	return callRequest[Call](ctx, c, http.MethodGet, "/calls/"+url.PathEscape(callID)+"?wait="+strconv.Itoa(waitSeconds), nil)
}

// CallEnd hangs up, or cancels a call that still rings. It returns the status.
func (c *Client) CallEnd(ctx context.Context, callID, goodbye string) (string, error) {
	body := struct {
		Say string `json:"say,omitempty"`
	}{goodbye}
	call, err := callRequest[Call](ctx, c, http.MethodPost, "/calls/"+url.PathEscape(callID)+"/end", body)
	if err != nil {
		return "", err
	}
	return call.Status, nil
}

// CallReplies collects answers from the CLI chat. Each is handed out once. With
// a session and a key, the server looks for the session's answers first and
// then for any of the same tool and project.
func (c *Client) CallReplies(ctx context.Context, caller Caller, waitSeconds int) ([]CallReply, error) {
	query := url.Values{"wait": {strconv.Itoa(waitSeconds)}}
	for name, value := range map[string]string{"key": caller.Key, "about": caller.About, "session": caller.Session} {
		if value != "" {
			query.Set(name, value)
		}
	}
	page, err := callRequest[struct {
		Replies []CallReply `json:"replies"`
	}](ctx, c, http.MethodGet, "/calls/replies?"+query.Encode(), nil)
	if err != nil {
		return nil, err
	}
	return page.Replies, nil
}

// CallMessage leaves a message in the CLI chat without ringing.
func (c *Client) CallMessage(ctx context.Context, caller Caller, text string) (string, error) {
	body := struct {
		Text   string `json:"text"`
		Caller Caller `json:"caller"`
	}{text, caller}
	sent, err := callRequest[struct {
		MessageID string `json:"messageId"`
	}](ctx, c, http.MethodPost, "/calls/messages", body)
	if err != nil {
		return "", err
	}
	return sent.MessageID, nil
}

type callAway struct {
	Away bool `json:"away"`
}

// CallAway reads whether the person is away.
func (c *Client) CallAway(ctx context.Context) (bool, error) {
	state, err := callRequest[callAway](ctx, c, http.MethodGet, "/calls/away", nil)
	return err == nil && state.Away, err
}

// CallSetAway switches away on or off and returns the new state.
func (c *Client) CallSetAway(ctx context.Context, away bool) (bool, error) {
	state, err := callRequest[callAway](ctx, c, http.MethodPut, "/calls/away", callAway{away})
	return err == nil && state.Away, err
}

// callRequest sends one request, with the long timeout and without the usual
// retries: those can wait minutes, and a call command must end on time.
func callRequest[T any](ctx context.Context, c *Client, method, path string, body any) (*T, error) {
	httpClient := *c.httpClient
	httpClient.Timeout = max(httpClient.Timeout, callTimeout)
	slow := *c
	slow.httpClient = &httpClient
	out := new(T)
	if err := slow.doOnce(ctx, method, path, body, out, 0); err != nil {
		return nil, err
	}
	return out, nil
}
