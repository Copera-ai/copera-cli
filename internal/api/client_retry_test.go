package api_test

import (
	"bytes"
	"context"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"github.com/copera/copera-cli/internal/api"
	"github.com/copera/copera-cli/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestClientTransientRetries(t *testing.T) {
	for _, tc := range []struct {
		name        string
		method      string
		statuses    []int
		calls       int
		finalStatus int
	}{
		{"GET recovers on fifth retry", http.MethodGet, []int{429, 502, 503, 504, 429, 200}, 6, 200},
		{"429 exhausts retries", http.MethodGet, []int{429}, 6, 429},
		{"POST retries 429", http.MethodPost, []int{429, 200}, 2, 200},
		{"POST does not retry 503", http.MethodPost, []int{503, 200}, 1, 503},
		{"GET does not retry 500", http.MethodGet, []int{500, 200}, 1, 500},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			server := testutil.NewMockServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				i := int(calls.Add(1)) - 1
				if i%2 == 0 {
					w.Header().Set("Retry-After", "0")
				} else {
					w.Header().Set("Retry-After", time.Now().Add(-time.Minute).UTC().Format(http.TimeFormat))
				}
				testutil.RespondJSON(w, tc.statuses[min(i, len(tc.statuses)-1)], struct{}{})
			}))
			client := api.New(server.URL, "tok_test_fake", 0)
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			err := client.DoJSON(ctx, tc.method, "/", nil, nil)
			if tc.finalStatus == 200 {
				assert.NoError(t, err)
			} else {
				var apiErr *api.APIError
				if assert.ErrorAs(t, err, &apiErr) {
					assert.Equal(t, tc.finalStatus, apiErr.StatusCode)
				}
			}
			assert.EqualValues(t, tc.calls, calls.Load())
		})
	}
}

func TestClientRetryAfterWait(t *testing.T) {
	var calls atomic.Int32
	server := testutil.NewMockServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	client := api.New(server.URL, "tok_test_fake", 0)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	start := time.Now()
	require.NoError(t, client.DoJSON(ctx, http.MethodGet, "/", nil, nil))
	assert.GreaterOrEqual(t, time.Since(start), time.Second)
	assert.EqualValues(t, 2, calls.Load())
}

func TestClientRetryWaitCancellation(t *testing.T) {
	for _, tc := range []struct{ name, header, wait string }{
		{"fallback", "", "3s"},
		{"capped", "120", "1m0s"},
		{"HTTP date", time.Now().Add(120 * time.Second).UTC().Format(http.TimeFormat), "1m0s"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			server := testutil.NewMockServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				w.Header().Set("Retry-After", tc.header)
				w.WriteHeader(http.StatusTooManyRequests)
			}))
			client := api.New(server.URL, "tok_test_fake", 0)
			var verbose bytes.Buffer
			client.SetVerbose(&verbose)
			ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
			defer cancel()
			err := client.DoJSON(ctx, http.MethodGet, "/", nil, nil)
			assert.ErrorIs(t, err, context.DeadlineExceeded)
			assert.Contains(t, verbose.String(), "waiting "+tc.wait)
			assert.EqualValues(t, 1, calls.Load())
		})
	}
}
