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

func TestParseWebHook_DiscussionAnswerChooser(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		eventType string
		action    string
	}{
		{"discussion", "answered"},
		{"discussion", "edited"},
		{"discussion", "locked"},
		{"discussion_comment", "created"},
	} {
		t.Run(tt.eventType+"/"+tt.action, func(t *testing.T) {
			t.Parallel()
			payload := []byte(`{"action":"` + tt.action + `","discussion":{"number":1,"answer_chosen_by":{"login":"octocat","id":42}}}`)
			got, err := ParseWebHook(tt.eventType, payload)
			if err != nil {
				t.Fatal(err)
			}
			discussion := &Discussion{
				Number:             Ptr(1),
				AnswerChosenBy:     Ptr("octocat"),
				AnswerChosenByUser: &User{Login: Ptr("octocat"), ID: Ptr(int64(42))},
			}
			var want any = &DiscussionEvent{Action: Ptr(tt.action), Discussion: discussion}
			if tt.eventType == "discussion_comment" {
				want = &DiscussionCommentEvent{Action: Ptr(tt.action), Discussion: discussion}
			}
			if diff := cmp.Diff(want, got); diff != "" {
				t.Errorf("ParseWebHook mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestDiscussion_AnswerChooserJSON(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name, input, output string
		wantLogin           string
		wantUser            *User
	}{
		{"object", `{"answer_chosen_by":{"login":"octocat","id":42}}`, `{"answer_chosen_by":{"login":"octocat","id":42}}`, "octocat", &User{Login: Ptr("octocat"), ID: Ptr(int64(42))}},
		{"legacy string", `{"answer_chosen_by":"octocat"}`, `{"answer_chosen_by":"octocat"}`, "octocat", nil},
		{"null", `{"answer_chosen_by":null}`, `{}`, "", nil},
		{"omitted", `{}`, `{}`, "", nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var got Discussion
			if err := json.Unmarshal([]byte(tt.input), &got); err != nil {
				t.Fatal(err)
			}
			if diff := cmp.Diff(tt.wantUser, got.GetAnswerChosenByUser()); diff != "" {
				t.Errorf("GetAnswerChosenByUser mismatch (-want +got):\n%s", diff)
			}
			if login := got.GetAnswerChosenBy(); login != tt.wantLogin {
				t.Errorf("GetAnswerChosenBy() = %q, want %q", login, tt.wantLogin)
			}
			data, err := json.Marshal(got)
			if err != nil {
				t.Fatal(err)
			}
			if string(data) != tt.output {
				t.Errorf("json.Marshal = %s, want %s", data, tt.output)
			}
		})
	}

	for _, invalid := range []string{`42`, `[]`, `true`, `{"id":"42"}`} {
		var got Discussion
		if err := json.Unmarshal([]byte(`{"answer_chosen_by":`+invalid+`}`), &got); err == nil {
			t.Errorf("Unmarshaling answer_chosen_by %s succeeded, want an error", invalid)
		}
	}
}
