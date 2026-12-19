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

type pullPages struct{}

func (pullPages) RoundTrip(req *http.Request) (*http.Response, error) {
	if err := req.Context().Err(); err != nil {
		return nil, err
	}
	if req.Method != http.MethodGet || req.URL.Path != "/repos/o/r/pulls" {
		return nil, fmt.Errorf("unexpected request: %s %s", req.Method, req.URL)
	}

	header := make(http.Header)
	var body string
	switch page := req.URL.Query().Get("page"); page {
	case "":
		header.Set("Link", `<https://api.github.com/repos/o/r/pulls?page=2>; rel="next"`)
		body = `[{"number":1}]`
	case "2":
		body = `[{"number":2}]`
	default:
		return nil, fmt.Errorf("unexpected page %q", page)
	}
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     header,
		Body:       io.NopCloser(strings.NewReader(body)),
		Request:    req,
	}, nil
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
		var got result
		defer func() {
			if p := recover(); p != nil {
				got.err = fmt.Errorf("pagination panicked: %v", p)
			}
			done <- got
		}()

		client, err := github.NewClient(github.WithTransport(pullPages{}))
		if err != nil {
			got.err = fmt.Errorf("create client: %w", err)
			return
		}
		seq := client.PullRequests.ListIter(ctx, "o", "r", nil)
		for i := range got.pages {
			if i == 2 {
				seq = client.PullRequests.ListIter(ctx, "o", "r", nil)
			}
			for pr, err := range seq {
				if err != nil {
					got.err = fmt.Errorf("traversal %d: %w", i+1, err)
					return
				}
				if len(got.pages[i]) == 2 {
					got.err = fmt.Errorf("traversal %d yielded more than two results", i+1)
					return
				}
				got.pages[i] = append(got.pages[i], pr.GetNumber())
			}
		}
	}()

	select {
	case <-ctx.Done():
		t.Fatalf("pagination did not complete: %v", ctx.Err())
	case got := <-done:
		if got.err != nil {
			t.Fatal(got.err)
		}
		first, second, fresh := got.pages[0], got.pages[1], got.pages[2]
		want := []int{1, 2}
		if !slices.Equal(first, want) || !slices.Equal(fresh, want) {
			t.Fatalf("first traversal = %v, fresh sequence = %v; want %v for both", first, fresh, want)
		}
		if slices.Equal(second, []int{2}) {
			t.Fatalf("CASEFILE_BUG: reusing the iterator skipped the first page: got %v, want %v (first traversal and fresh sequence both got %v)", second, want, first)
		}
		if !slices.Equal(second, want) {
			t.Fatalf("second traversal = %v, want %v", second, want)
		}
	}
}
