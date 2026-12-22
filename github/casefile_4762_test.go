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

func TestGetBranchReturnsUntypedErrorsAndSkipsRateLimit_4762(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	type call struct {
		resp  *github.Response
		err   error
		trips int
	}
	type outcome struct {
		setupErr             error
		panicVal             any
		first, control, last call
	}
	done := make(chan outcome, 1)
	go func() {
		var got outcome
		defer func() {
			got.panicVal = recover()
			done <- got
		}()

		trips := 0
		reset := strconv.FormatInt(time.Now().Add(time.Hour).Unix(), 10)
		transport := roundTripFunc(func(req *http.Request) (*http.Response, error) {
			path := req.URL.Path
			if req.Method != http.MethodGet || (path != "/repos/owner/repo/branches/main" && path != "/repos/owner/repo") {
				return nil, fmt.Errorf("unexpected request: %s %s", req.Method, path)
			}
			trips++
			header := make(http.Header)
			header.Set("X-RateLimit-Limit", "60")
			header.Set("X-RateLimit-Remaining", "0")
			header.Set("X-RateLimit-Reset", reset)
			return &http.Response{
				Status:     "403 Forbidden",
				StatusCode: http.StatusForbidden,
				Header:     header,
				Body:       io.NopCloser(strings.NewReader(`{"message":"API rate limit exceeded"}`)),
				Request:    req,
			}, nil
		})
		client, err := github.NewClient(github.WithTransport(transport), github.WithRateLimitRedirectionalEndpoints())
		if err != nil {
			got.setupErr = err
			return
		}

		_, got.first.resp, got.first.err = client.Repositories.GetBranch(ctx, "owner", "repo", "main", 0)
		got.first.trips = trips
		// If GetBranch didn't cache the limit, Get will receive and cache the same 403.
		_, got.control.resp, got.control.err = client.Repositories.Get(ctx, "owner", "repo")
		got.control.trips = trips
		_, got.last.resp, got.last.err = client.Repositories.GetBranch(ctx, "owner", "repo", "main", 0)
		got.last.trips = trips
	}()

	var got outcome
	select {
	case got = <-done:
	case <-ctx.Done():
		t.Fatalf("rate-limit scenario did not finish: %v", ctx.Err())
	}
	if got.panicVal != nil {
		t.Fatalf("rate-limit scenario panicked: %v", got.panicVal)
	}
	if got.setupErr != nil {
		t.Fatalf("create client: %v", got.setupErr)
	}
	if got.first.trips != 1 {
		t.Fatalf("first GetBranch made %d fixture requests, want 1: %v", got.first.trips, got.first.err)
	}
	var rateErr *github.RateLimitError
	if !errors.As(got.first.err, &rateErr) {
		if got.first.err != nil && got.first.err.Error() == "unexpected status code: 403 Forbidden" {
			t.Fatalf("CASEFILE_BUG: opted-in GetBranch returned a plain 403 error instead of *github.RateLimitError: %v", got.first.err)
		}
		t.Fatalf("first GetBranch returned an unexpected error: %T (%v)", got.first.err, got.first.err)
	}
	for _, c := range []struct {
		name string
		call call
	}{{"first GetBranch", got.first}, {"Repositories.Get control", got.control}, {"second GetBranch", got.last}} {
		if !errors.As(c.call.err, &rateErr) || rateErr == nil || c.call.resp == nil || c.call.resp.Response == nil || c.call.resp.StatusCode != http.StatusForbidden {
			t.Fatalf("%s did not return a rate-limited 403: %T (%v)", c.name, c.call.err, c.call.err)
		}
	}
	if got.control.trips > got.first.trips {
		t.Error("CASEFILE_BUG: opted-in GetBranch did not cache the exhausted rate limit; Repositories.Get reached the transport before reset")
	}
	if got.last.trips > got.control.trips {
		t.Error("CASEFILE_BUG: opted-in GetBranch reached the transport despite the client's cached exhausted rate limit")
	}
}
