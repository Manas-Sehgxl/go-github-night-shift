// Copyright 2026 The go-github AUTHORS. All rights reserved.
//
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package github

import (
	"encoding/json"
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestRequiredReviewer_UnmarshalJSON_EnterpriseTeam(t *testing.T) {
	t.Parallel()

	t.Run("valid", func(t *testing.T) {
		t.Parallel()
		data := []byte(`{"type":"EnterpriseTeam","reviewer":{"id":3,"name":"Release Engineering","slug":"release-engineering","group_id":"release"}}`)
		var got RequiredReviewer
		if err := json.Unmarshal(data, &got); err != nil {
			t.Fatalf("json.Unmarshal returned error: %v", err)
		}

		want := RequiredReviewer{
			Type: new("EnterpriseTeam"),
			Reviewer: &EnterpriseTeam{
				ID:      3,
				Name:    "Release Engineering",
				Slug:    "release-engineering",
				GroupID: "release",
			},
		}
		if diff := cmp.Diff(want, got); diff != "" {
			t.Errorf("json.Unmarshal mismatch (-want +got):\n%s", diff)
		}
	})

	t.Run("invalid ID", func(t *testing.T) {
		t.Parallel()
		data := []byte(`{"type":"EnterpriseTeam","reviewer":{"id":"not an integer"}}`)
		var got RequiredReviewer
		if err := json.Unmarshal(data, &got); err == nil {
			t.Fatal("json.Unmarshal succeeded with a non-integer reviewer ID")
		}
		want := RequiredReviewer{Type: new("EnterpriseTeam")}
		if diff := cmp.Diff(want, got); diff != "" {
			t.Errorf("json.Unmarshal mismatch (-want +got):\n%s", diff)
		}
	})
}
