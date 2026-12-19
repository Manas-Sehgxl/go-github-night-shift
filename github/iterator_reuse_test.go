// Copyright 2026 The go-github AUTHORS. All rights reserved.
//
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package github

import (
	"fmt"
	"iter"
	"net/http"
	"testing"
)

func TestPaginatedIteratorReuse(t *testing.T) {
	t.Parallel()

	t.Run("pull requests", func(t *testing.T) {
		client, mux, _ := setup(t)
		mux.HandleFunc("/repos/o/r/pulls", iteratorReusePages(t, "page", "", "2", `[{"number":1}]`, `[{"number":2}]`))
		checkIteratorReuse(t, client.PullRequests.ListIter(t.Context(), "o", "r", nil))
	})

	t.Run("cursor", func(t *testing.T) {
		client, mux, _ := setup(t)
		mux.HandleFunc("/repos/o/r/actions/concurrency_groups", iteratorReusePages(t, "after", "start", "next",
			`{"concurrency_groups":[{"group_name":"build"}]}`, `{"concurrency_groups":[{"group_name":"deploy"}]}`))
		opts := &ListCursorOptions{After: "start"}
		checkIteratorReuse(t, client.Actions.ListConcurrencyGroupsIter(t.Context(), "o", "r", opts))
		if opts.After != "start" {
			t.Errorf("caller options mutated: After = %q, want start", opts.After)
		}
	})

	t.Run("branch rules", func(t *testing.T) {
		client, mux, _ := setup(t)
		mux.HandleFunc("/repos/o/r/rules/branches/b", iteratorReusePages(t, "page", "3", "4", `[{"type":"creation"}]`, `[{"type":"deletion"}]`))
		checkIteratorReuse(t, client.Repositories.ListRulesForBranchIter(t.Context(), "o", "r", "b", &ListOptions{Page: 3}))
	})
}

func iteratorReusePages(t *testing.T, param, start, next, firstBody, secondBody string) http.HandlerFunc {
	t.Helper()
	return func(w http.ResponseWriter, r *http.Request) {
		testMethod(t, r, "GET")
		switch token := r.URL.Query().Get(param); token {
		case start:
			w.Header().Set("Link", fmt.Sprintf(`<https://api.github.com%s?%s=%s>; rel="next"`, r.URL.Path, param, next))
			fmt.Fprint(w, firstBody)
		case next:
			fmt.Fprint(w, secondBody)
		default:
			t.Errorf("unexpected %s %q", param, token)
			w.WriteHeader(http.StatusBadRequest)
		}
	}
}

func checkIteratorReuse[T any](t *testing.T, seq iter.Seq2[T, error]) {
	t.Helper()
	for traversal := range 2 {
		got := 0
		for _, err := range seq {
			if err != nil {
				t.Fatalf("traversal %d: %v", traversal+1, err)
			}
			got++
			if got > 2 {
				t.Fatalf("traversal %d: yielded more than two items", traversal+1)
			}
		}
		if got != 2 {
			t.Errorf("traversal %d: got %d items, want 2", traversal+1, got)
		}
	}
}
