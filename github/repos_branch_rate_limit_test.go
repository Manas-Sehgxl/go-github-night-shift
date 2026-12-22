// Copyright 2026 The go-github AUTHORS. All rights reserved.
//
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package github

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestRepositoriesService_GetBranch_RateLimitFromSuccess(t *testing.T) {
	t.Parallel()

	for _, respectRateLimits := range []bool{false, true} {
		t.Run(fmt.Sprintf("respectRateLimits=%t", respectRateLimits), func(t *testing.T) {
			t.Parallel()
			trips := 0
			transport := roundTripperFunc(func(req *http.Request) (*http.Response, error) {
				trips++
				return &http.Response{
					StatusCode: http.StatusOK,
					Header: http.Header{
						HeaderRateLimit:     {"60"},
						HeaderRateRemaining: {"0"},
						HeaderRateReset:     {strconv.FormatInt(time.Now().Add(time.Hour).Unix(), 10)},
					},
					Body:    io.NopCloser(strings.NewReader(`{"name":"main"}`)),
					Request: req,
				}, nil
			})
			opts := []ClientOptionsFunc{WithTransport(transport)}
			if respectRateLimits {
				opts = append(opts, WithRateLimitRedirectionalEndpoints())
			}
			client, err := NewClient(opts...)
			if err != nil {
				t.Fatal(err)
			}

			if branch, _, err := client.Repositories.GetBranch(t.Context(), "o", "r", "main", 0); err != nil || branch.GetName() != "main" {
				t.Fatalf("first GetBranch = %v, %v; want branch main", branch, err)
			}

			branch, resp, err := client.Repositories.GetBranch(t.Context(), "o", "r", "main", 0)
			if respectRateLimits {
				if _, ok := errors.AsType[*RateLimitError](err); !ok || branch != nil || resp == nil || resp.StatusCode != http.StatusForbidden || trips != 1 {
					t.Fatalf("second GetBranch = %v, %v, %v after %d trips; want cached rate limit after one trip", branch, resp, err, trips)
				}
			} else if err != nil || branch.GetName() != "main" || trips != 2 {
				t.Fatalf("second GetBranch = %v, %v after %d trips; want branch main after two trips", branch, err, trips)
			}
		})
	}
}

func TestRepositoriesService_GetBranch_WithRateLimitRedirects(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name         string
		status       int
		maxRedirects int
		wantStatus   int
	}{
		{"follow 301", http.StatusMovedPermanently, 1, http.StatusOK},
		{"stop at limit", http.StatusMovedPermanently, 0, http.StatusMovedPermanently},
		{"reject 302", http.StatusFound, 1, http.StatusFound},
		{"not found", http.StatusNotFound, 1, http.StatusNotFound},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			client, mux, _ := setup(t)
			client.rateLimitRedirectionalEndpoints = true
			mux.HandleFunc("/repos/o/r/branches/main", func(w http.ResponseWriter, r *http.Request) {
				testMethod(t, r, "GET")
				w.Header().Set("Location", baseURLPath+"/repos/o/r/branches/renamed")
				w.WriteHeader(tt.status)
				fmt.Fprint(w, `{"name":"not a successful branch response"}`)
			})
			mux.HandleFunc("/repos/o/r/branches/renamed", func(w http.ResponseWriter, r *http.Request) {
				testMethod(t, r, "GET")
				fmt.Fprint(w, `{"name":"renamed"}`)
			})

			branch, resp, err := client.Repositories.GetBranch(t.Context(), "o", "r", "main", tt.maxRedirects)
			if resp == nil || resp.StatusCode != tt.wantStatus {
				t.Fatalf("GetBranch returned response %v and error %v, want status %d", resp, err, tt.wantStatus)
			}
			if tt.wantStatus == http.StatusOK {
				if err != nil || branch.GetName() != "renamed" {
					t.Fatalf("GetBranch = %v, %v; want branch renamed", branch, err)
				}
			} else if branch != nil || err == nil {
				t.Fatalf("GetBranch = %v, %v; want nil branch and an error", branch, err)
			}
			if tt.wantStatus == http.StatusNotFound {
				if _, ok := errors.AsType[*ErrorResponse](err); !ok {
					t.Errorf("GetBranch error = %T, want *ErrorResponse", err)
				}
			}
		})
	}
}
