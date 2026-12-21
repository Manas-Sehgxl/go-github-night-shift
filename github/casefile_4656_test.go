package github_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/go-github/v93/github"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestRateLimitRetryReplaysAConsumedRequestBody_4656(t *testing.T) {
	const (
		jsonBody = "{\"name\":\"casefile\"}\n"
		formBody = "name=casefile"
		limitMsg = "API rate limit exceeded"
	)
	for _, tc := range []struct {
		name, method, body string
		stream             bool
	}{
		{http.MethodPost, http.MethodPost, jsonBody, false},
		{http.MethodPut, http.MethodPut, jsonBody, false},
		{http.MethodPatch, http.MethodPatch, jsonBody, false},
		{"non-replayable", http.MethodPost, formBody, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			ctx = context.WithValue(ctx, github.SleepUntilPrimaryRateLimitResetWhenRateLimited, true)

			type attempt struct{ method, body string }
			type result struct {
				attempts []attempt
				response *github.Response
				err      error
				panicVal any
			}
			done := make(chan result, 1)
			go func() {
				var res result
				defer func() {
					res.panicVal = recover()
					done <- res
				}()
				transport := roundTripFunc(func(req *http.Request) (*http.Response, error) {
					var body []byte
					if req.Body != nil {
						defer req.Body.Close()
						var err error
						body, err = io.ReadAll(req.Body)
						if err != nil {
							return nil, fmt.Errorf("reading request body: %w", err)
						}
					}
					res.attempts = append(res.attempts, attempt{req.Method, string(body)})
					resp := &http.Response{
						StatusCode: http.StatusOK,
						Header:     make(http.Header),
						Body:       io.NopCloser(strings.NewReader(`{}`)),
						Request:    req,
					}
					if len(res.attempts) == 1 {
						resp.StatusCode = http.StatusForbidden
						resp.Header.Set(github.HeaderRateRemaining, "0")
						// An elapsed reset triggers the primary retry without a real sleep.
						resp.Header.Set(github.HeaderRateReset, strconv.FormatInt(time.Now().Add(-time.Minute).Unix(), 10))
						resp.Body = io.NopCloser(strings.NewReader(`{"message":"` + limitMsg + `"}`))
					}
					return resp, nil
				})
				client, err := github.NewClient(github.WithTransport(transport))
				if err != nil {
					res.err = fmt.Errorf("creating client: %w", err)
					return
				}
				var req *http.Request
				if tc.stream {
					req, err = client.NewFormRequest(ctx, "casefile", io.NopCloser(strings.NewReader(tc.body)))
				} else {
					req, err = client.NewRequest(ctx, tc.method, "casefile", map[string]string{"name": "casefile"})
				}
				if err != nil {
					res.err = fmt.Errorf("creating request: %w", err)
					return
				}
				if (req.GetBody == nil) != tc.stream {
					res.err = errors.New("request has unexpected replay capability")
					return
				}
				res.response, res.err = client.Do(req, nil)
			}()

			var res result
			select {
			case res = <-done:
			case <-ctx.Done():
				t.Fatalf("waiting for request to complete: %v", ctx.Err())
			}
			if res.panicVal != nil {
				t.Fatalf("request panicked: %v", res.panicVal)
			}
			want := attempt{tc.method, tc.body}
			if len(res.attempts) == 0 || res.attempts[0] != want {
				t.Fatalf("initial request: got %+v, want %+v (error: %v)", res.attempts, want, res.err)
			}
			if tc.stream {
				if len(res.attempts) > 1 {
					t.Fatalf("CASEFILE_BUG: retried a non-replayable POST after a primary rate limit; retry body = %q", res.attempts[1].body)
				}
				var limitErr *github.RateLimitError
				if !errors.As(res.err, &limitErr) || limitErr.Message != limitMsg || res.response == nil || res.response.StatusCode != http.StatusForbidden {
					t.Fatalf("expected the original 403 rate-limit error, got response %v, error %v", res.response, res.err)
				}
				return
			}
			if res.err != nil || res.response == nil || res.response.StatusCode != http.StatusOK {
				t.Fatalf("expected a successful retry, got response %v, error %v", res.response, res.err)
			}
			if len(res.attempts) != 2 || res.attempts[1].method != tc.method {
				t.Fatalf("expected two %s attempts, got %+v", tc.method, res.attempts)
			}
			if got := res.attempts[1].body; got != tc.body {
				t.Fatalf("CASEFILE_BUG: %s retry after a primary rate limit sent %q, want original body %q", tc.method, got, tc.body)
			}
		})
	}
}
