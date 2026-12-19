// Copyright 2026 The go-github AUTHORS. All rights reserved.
//
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package github

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestParseWebHook_DiscussionAnswerChosenBy(t *testing.T) {
	t.Parallel()

	user := &User{Login: new("octocat"), ID: new(int64(1))}
	for _, tt := range []struct {
		name, messageType, action, answer string
		wantUser                          *User
		wantLogin                         string
	}{
		{"answered", "discussion", "answered", `,"answer_chosen_by":{"login":"octocat","id":1}`, user, "octocat"},
		{"edited", "discussion", "edited", `,"answer_chosen_by":{"login":"octocat","id":1}`, user, "octocat"},
		{"locked", "discussion", "locked", `,"answer_chosen_by":{"login":"octocat","id":1}`, user, "octocat"},
		{"comment", "discussion_comment", "created", `,"answer_chosen_by":{"login":"octocat","id":1}`, user, "octocat"},
		{"null", "discussion", "unanswered", `,"answer_chosen_by":null`, nil, ""},
		{"omitted", "discussion_comment", "created", "", nil, ""},
		{"legacy login", "discussion", "answered", `,"answer_chosen_by":"octocat"`, nil, "octocat"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			payload := fmt.Appendf(nil, `{"action":%q,"discussion":{"number":1%s}}`, tt.action, tt.answer)
			event, err := ParseWebHook(tt.messageType, payload)
			if err != nil {
				t.Fatalf("ParseWebHook: %v", err)
			}

			var discussion *Discussion
			switch event := event.(type) {
			case *DiscussionEvent:
				discussion = event.GetDiscussion()
			case *DiscussionCommentEvent:
				discussion = event.GetDiscussion()
			default:
				t.Fatalf("ParseWebHook returned unexpected event type %T", event)
			}
			if got := discussion.GetNumber(); got != 1 {
				t.Errorf("GetNumber() = %d, want 1", got)
			}
			if diff := cmp.Diff(tt.wantUser, discussion.GetAnswerChosenByUser()); diff != "" {
				t.Errorf("GetAnswerChosenByUser() mismatch (-want +got):\n%s", diff)
			}
			if got := discussion.GetAnswerChosenBy(); got != tt.wantLogin {
				t.Errorf("GetAnswerChosenBy() = %q, want %q", got, tt.wantLogin)
			}
		})
	}
}

func TestDiscussionAnswerChosenByJSON(t *testing.T) {
	t.Parallel()

	const user = `{"login":"octocat","id":1}`
	var discussion Discussion
	for _, step := range []struct{ input, wantAnswer string }{
		{`{"number":1,"answer_chosen_by":` + user + `}`, user},
		{`{"number":1}`, user},
		{`{"number":1,"answer_chosen_by":"octocat"}`, `"octocat"`},
		{`{"number":1,"answer_chosen_by":` + user + `}`, user},
		{`{"number":1,"answer_chosen_by":null}`, ""},
	} {
		if err := json.Unmarshal([]byte(step.input), &discussion); err != nil {
			t.Fatalf("json.Unmarshal(%s): %v", step.input, err)
		}
		data, err := json.Marshal(discussion)
		if err != nil {
			t.Fatalf("json.Marshal: %v", err)
		}
		var got struct {
			Answer json.RawMessage `json:"answer_chosen_by"`
		}
		if err := json.Unmarshal(data, &got); err != nil {
			t.Fatalf("json.Unmarshal(%s): %v", data, err)
		}
		if string(got.Answer) != step.wantAnswer {
			t.Errorf("after decoding %s, marshaled answer_chosen_by = %s, want %s", step.input, got.Answer, step.wantAnswer)
		}
	}

	for _, answer := range []string{`42`, `true`, `[]`, `{"id":"invalid"}`} {
		payload := `{"answer_chosen_by":` + answer + `}`
		if err := json.Unmarshal([]byte(payload), &discussion); err == nil {
			t.Errorf("json.Unmarshal(%s) succeeded, want an error", payload)
		}
	}
}
