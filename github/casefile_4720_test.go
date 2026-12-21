package github_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/google/go-github/v93/github"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestFileMutationMethodsDoNotEscapePaths_4720(t *testing.T) {
	const prefix = "/repos/o/r/contents/"
	const hashName = "docs/report#2026.md"
	const queryName = "docs/report?2026.md"
	const percentName = "docs/100%.md"

	for _, op := range []struct {
		name, method string
		call         func(*github.RepositoriesService, context.Context, string, string, string, *github.RepositoryContentFileOptions) (*github.RepositoryContentResponse, *github.Response, error)
	}{
		{"CreateFile", http.MethodPut, (*github.RepositoriesService).CreateFile},
		{"UpdateFile", http.MethodPut, (*github.RepositoriesService).UpdateFile},
		{"DeleteFile", http.MethodDelete, (*github.RepositoriesService).DeleteFile},
	} {
		for _, filename := range []string{hashName, queryName, percentName} {
			t.Run(op.name+"/"+strings.TrimPrefix(filename, "docs/"), func(t *testing.T) {
				ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
				defer cancel()

				// Capture the outbound request without opening a network connection.
				requests := make(chan *http.Request, 1)
				type result struct {
					setupErr, callErr error
					panicValue        any
				}
				done := make(chan result, 1)
				go func() {
					var res result
					defer func() {
						res.panicValue = recover()
						done <- res
					}()
					client, err := github.NewClient(github.WithTransport(roundTripFunc(func(req *http.Request) (*http.Response, error) {
						if req.Body != nil {
							defer req.Body.Close()
						}
						select {
						case requests <- req.Clone(ctx):
						default:
							return nil, errors.New("unexpected extra HTTP request")
						}
						return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{}`))}, nil
					})))
					if err != nil {
						res.setupErr = err
						return
					}
					message, sha := "test file mutation", "f5f369044773ff9c6383c087466d12adb6fa0828"
					opts := &github.RepositoryContentFileOptions{Message: &message}
					if op.name != "DeleteFile" {
						opts.Content = []byte("test")
					}
					if op.name != "CreateFile" {
						opts.SHA = &sha
					}
					_, _, res.callErr = op.call(client.Repositories, ctx, "o", "r", filename, opts)
				}()

				var res result
				select {
				case res = <-done:
				case <-ctx.Done():
					t.Fatalf("%s(%q) timed out: %v", op.name, filename, ctx.Err())
				}
				if res.panicValue != nil {
					t.Fatalf("%s(%q) panicked: %v", op.name, filename, res.panicValue)
				}
				if res.setupErr != nil {
					t.Fatalf("new client: %v", res.setupErr)
				}
				var req *http.Request
				select {
				case req = <-requests:
				default:
				}
				if res.callErr != nil {
					var parseErr *url.Error
					var escapeErr url.EscapeError
					if filename == percentName && req == nil && errors.As(res.callErr, &parseErr) &&
						parseErr.Op == "parse" && parseErr.URL == strings.TrimPrefix(prefix, "/")+filename &&
						errors.As(parseErr.Err, &escapeErr) && escapeErr == "%.m" {
						t.Fatalf("CASEFILE_BUG: %s rejected literal %% in %q before sending a request: %v", op.name, filename, res.callErr)
					}
					t.Fatalf("%s(%q) returned unexpected error: %v", op.name, filename, res.callErr)
				}
				if req == nil {
					t.Fatal("no HTTP request captured")
				}
				if req.Method != op.method {
					t.Fatalf("HTTP method = %q, want %q", req.Method, op.method)
				}

				u := req.URL
				wantPath := prefix + filename
				if u.Path == wantPath && u.RawQuery == "" && !u.ForceQuery && u.Fragment == "" {
					return
				}
				if u.Path == prefix+"docs/report" {
					switch {
					case filename == hashName && u.RawQuery == "" && !u.ForceQuery && (u.Fragment == "2026.md" || u.Fragment == ""):
						t.Fatalf("CASEFILE_BUG: %s treated # as a fragment delimiter: sent path %q, want %q", op.name, u.Path, wantPath)
					case filename == queryName && u.RawQuery == "2026.md" && u.Fragment == "":
						t.Fatalf("CASEFILE_BUG: %s moved part of the filename to query %q: sent path %q, want %q", op.name, u.RawQuery, u.Path, wantPath)
					}
				}
				t.Fatalf("unexpected URL %q; want path %q with no query or fragment", u, wantPath)
			})
		}
	}
}
