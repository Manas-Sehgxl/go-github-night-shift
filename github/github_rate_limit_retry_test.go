// Copyright 2026 The go-github AUTHORS. All rights reserved.
//
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package github

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func TestDo_rateLimit_retryBody(t *testing.T) {
	t.Parallel()

	const jsonBody = "{\"name\":\"test\"}\n"
	const formBody = "name=test"
	replayErr := errors.New("body no longer available")
	for _, tt := range []struct {
		name, method, body string
		stream, failReplay bool
		wantAttempts       int
	}{
		{name: "POST", method: http.MethodPost, body: jsonBody, wantAttempts: 2},
		{name: "PUT", method: http.MethodPut, body: jsonBody, wantAttempts: 2},
		{name: "PATCH", method: http.MethodPatch, body: jsonBody, wantAttempts: 2},
		{name: "NoBody", method: http.MethodPost, wantAttempts: 2},
		{name: "stream", method: http.MethodPost, body: formBody, stream: true, wantAttempts: 1},
		{name: "GetBody error", method: http.MethodPost, body: jsonBody, failReplay: true, wantAttempts: 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				start := time.Now()
				attempts := 0
				client := mustNewClient(t, WithTransport(roundTripperFunc(func(req *http.Request) (*http.Response, error) {
					attempts++
					if req.Method != tt.method {
						t.Errorf("attempt %d method = %q, want %q", attempts, req.Method, tt.method)
					}
					body, err := io.ReadAll(req.Body)
					req.Body.Close()
					if err != nil {
						return nil, err
					}
					if got := string(body); got != tt.body {
						t.Errorf("attempt %d body = %q, want %q", attempts, got, tt.body)
					}
					resp := &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Request: req, Body: http.NoBody}
					if attempts == 1 {
						resp.StatusCode = http.StatusForbidden
						resp.Header.Set(HeaderRateRemaining, "0")
						resp.Header.Set(HeaderRateReset, fmt.Sprint(start.Add(time.Minute).Unix()))
						resp.Body = io.NopCloser(strings.NewReader(`{"message":"API rate limit exceeded"}`))
					}
					return resp, nil
				})))

				ctx := context.WithValue(t.Context(), SleepUntilPrimaryRateLimitResetWhenRateLimited, true)
				var req *http.Request
				var err error
				switch {
				case tt.stream:
					req, err = client.NewFormRequest(ctx, ".", io.NopCloser(strings.NewReader(tt.body)))
				case tt.body == "":
					req, err = client.NewRequest(ctx, tt.method, ".", nil, func(req *http.Request) { req.Body = http.NoBody })
				default:
					req, err = client.NewRequest(ctx, tt.method, ".", map[string]string{"name": "test"})
				}
				if err != nil {
					t.Fatal(err)
				}
				if tt.failReplay {
					req.GetBody = func() (io.ReadCloser, error) { return nil, replayErr }
				}

				resp, err := client.Do(req, nil)
				if attempts != tt.wantAttempts {
					t.Errorf("Do made %d attempts, want %d", attempts, tt.wantAttempts)
				}
				switch {
				case tt.stream:
					var limitErr *RateLimitError
					if !errors.As(err, &limitErr) || resp == nil || limitErr.Response != resp.Response {
						t.Fatalf("Do = (%v, %v), want original rate-limit response and error", resp, err)
					}
					if elapsed := time.Since(start); elapsed != 0 {
						t.Errorf("Do waited %v for a non-replayable body, want no wait", elapsed)
					}
				case tt.failReplay:
					if !errors.Is(err, replayErr) || resp == nil || resp.StatusCode != http.StatusForbidden {
						t.Fatalf("Do = (%v, %v), want 403 response and %v", resp, err, replayErr)
					}
				default:
					if err != nil || resp == nil || resp.StatusCode != http.StatusOK {
						t.Fatalf("Do = (%v, %v), want 200 response and no error", resp, err)
					}
				}
			})
		})
	}
}
