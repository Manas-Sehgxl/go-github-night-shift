// Copyright 2026 The go-github AUTHORS. All rights reserved.
//
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package github

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestIteratorReuse_Page(t *testing.T) {
	t.Parallel()
	client, mux, _ := setup(t)
	mux.HandleFunc("/repos/o/r/pulls", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("page") == "3" {
			testFormValues(t, r, values{"page": "3", "state": "closed"})
			w.Header().Set("Link", `<https://api.github.com/?page=4>; rel="next"`)
			fmt.Fprint(w, `[{"number":3}]`)
			return
		}
		testFormValues(t, r, values{"page": "4", "state": "closed"})
		fmt.Fprint(w, `[{"number":4}]`)
	})

	initial := PullRequestListOptions{State: "closed", ListOptions: ListOptions{Page: 3}}
	opts := initial
	seq := client.PullRequests.ListIter(t.Context(), "o", "r", &opts)
	for i := range 2 {
		var got []int
		for pr, err := range seq {
			if err != nil {
				t.Fatal(err)
			}
			got = append(got, pr.GetNumber())
			if i == 0 && pr.GetNumber() == 4 {
				break // Stopping on a later page must not affect the next traversal.
			}
		}
		if diff := cmp.Diff([]int{3, 4}, got); diff != "" {
			t.Errorf("traversal %d mismatch (-want +got):\n%s", i+1, diff)
		}
	}
	if diff := cmp.Diff(initial, opts); diff != "" {
		t.Errorf("options mutated (-want +got):\n%s", diff)
	}
}

func TestIteratorReuse_Cursor(t *testing.T) {
	t.Parallel()
	client, mux, _ := setup(t)
	mux.HandleFunc("/repos/o/r/actions/concurrency_groups", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("after") == "start" {
			w.Header().Set("Link", `<https://api.github.com/?after=next>; rel="next"`)
			fmt.Fprint(w, `{"concurrency_groups":[{"group_name":"first"}]}`)
			return
		}
		testFormValues(t, r, values{"after": "next"})
		fmt.Fprint(w, `{"concurrency_groups":[{"group_name":"second"}]}`)
	})

	opts := &ListCursorOptions{After: "start"}
	seq := client.Actions.ListConcurrencyGroupsIter(t.Context(), "o", "r", opts)
	for i := range 2 {
		var got []string
		for group, err := range seq {
			if err != nil {
				t.Fatal(err)
			}
			got = append(got, group.GroupName)
		}
		if diff := cmp.Diff([]string{"first", "second"}, got); diff != "" {
			t.Errorf("traversal %d mismatch (-want +got):\n%s", i+1, diff)
		}
	}
	if opts.After != "start" {
		t.Errorf("opts.After = %q, want start", opts.After)
	}
}

func TestIteratorReuse_BranchRules(t *testing.T) {
	t.Parallel()
	client, mux, _ := setup(t)
	mux.HandleFunc("/repos/o/r/rules/branches/b", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("page") == "" {
			w.Header().Set("Link", `<https://api.github.com/?page=2>; rel="next"`)
		} else {
			testFormValues(t, r, values{"page": "2"})
		}
		fmt.Fprint(w, `[{"type":"creation"}]`)
	})

	seq := client.Repositories.ListRulesForBranchIter(t.Context(), "o", "r", "b", nil)
	for i := range 2 {
		var count int
		for _, err := range seq {
			if err != nil {
				t.Fatal(err)
			}
			count++
		}
		if count != 2 {
			t.Errorf("traversal %d returned %d rules, want 2", i+1, count)
		}
	}
}
