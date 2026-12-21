package github_test

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/go-github/v93/github"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestReusingAPaginatedIteratorSkipsEarlierPages_4775(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	type result struct {
		pages [3][]int
		err   error
	}
	done := make(chan result, 1)
	go func() {
		var out result
		defer func() {
			if p := recover(); p != nil {
				out.err = fmt.Errorf("pagination panicked: %v", p)
			}
			done <- out
		}()

		requests := 0
		client, err := github.NewClient(github.WithTransport(roundTripFunc(func(req *http.Request) (*http.Response, error) {
			requests++
			if requests > 6 {
				return nil, fmt.Errorf("pagination exceeded six requests")
			}
			if req.Method != http.MethodGet || req.URL.Path != "/repos/o/r/pulls" {
				return nil, fmt.Errorf("unexpected request: %s %s", req.Method, req.URL)
			}
			header := make(http.Header)
			var body string
			switch req.URL.Query().Get("page") {
			case "":
				header.Set("Link", `<https://api.github.com/repos/o/r/pulls?page=2>; rel="next"`)
				body = `[{"number":1}]`
			case "2":
				body = `[{"number":2}]`
			default:
				return nil, fmt.Errorf("unexpected page query: %q", req.URL.RawQuery)
			}
			return &http.Response{StatusCode: http.StatusOK, Header: header, Body: io.NopCloser(strings.NewReader(body))}, nil
		})))
		if err != nil {
			out.err = fmt.Errorf("creating client: %w", err)
			return
		}

		seq := client.PullRequests.ListIter(ctx, "o", "r", nil)
		for i := range out.pages {
			if i == 2 {
				seq = client.PullRequests.ListIter(ctx, "o", "r", nil)
			}
			for pr, err := range seq {
				if err != nil {
					out.err = fmt.Errorf("traversal %d: %w", i+1, err)
					return
				}
				if pr == nil || len(out.pages[i]) == 2 {
					out.err = fmt.Errorf("traversal %d: unexpected pull request after %v: %v", i+1, out.pages[i], pr)
					return
				}
				out.pages[i] = append(out.pages[i], pr.GetNumber())
			}
		}
	}()

	select {
	case <-ctx.Done():
		t.Fatalf("pagination did not finish: %v", ctx.Err())
	case out := <-done:
		if out.err != nil {
			t.Fatal(out.err)
		}
		want := []int{1, 2}
		if !slices.Equal(out.pages[0], want) || !slices.Equal(out.pages[2], want) {
			t.Fatalf("first and fresh traversals got %v and %v; both want %v", out.pages[0], out.pages[2], want)
		}
		if slices.Equal(out.pages[1], []int{2}) {
			t.Fatalf("CASEFILE_BUG: reusing ListIter skipped page 1: second traversal got %v, want %v", out.pages[1], want)
		}
		if !slices.Equal(out.pages[1], want) {
			t.Fatalf("unexpected second traversal: got %v, want %v", out.pages[1], want)
		}
	}
}
