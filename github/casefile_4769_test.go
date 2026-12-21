// Copyright 2026 The go-github AUTHORS. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package github_test

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/google/go-github/v93/github"
)

func TestParseWebHookFailsOnDiscussionEventsOnceAnAnswer_4769(t *testing.T) {
	payload := []byte(`{"action":"answered","discussion":{"number":1,"answer_chosen_by":{"login":"octocat","id":1}}}`)
	type result struct {
		event      any
		err        error
		panicValue any
	}
	done := make(chan result, 1)
	go func() {
		var got result
		defer func() {
			got.panicValue = recover()
			done <- got
		}()
		got.event, got.err = github.ParseWebHook("discussion", payload)
	}()

	timer := time.NewTimer(5 * time.Second)
	defer timer.Stop()
	select {
	case got := <-done:
		if got.panicValue != nil {
			t.Fatalf("ParseWebHook panicked: %v", got.panicValue)
		}
		var typeErr *json.UnmarshalTypeError
		if got.event == nil && errors.As(got.err, &typeErr) &&
			typeErr.Field == "discussion.answer_chosen_by" && typeErr.Value == "object" &&
			typeErr.Type == reflect.TypeOf("") {
			t.Fatalf("CASEFILE_BUG: ParseWebHook returned a nil discussion event because it tried to decode the answer_chosen_by user object as a string: %v", got.err)
		}
		event, ok := got.event.(*github.DiscussionEvent)
		if got.err != nil || !ok || event == nil {
			t.Fatalf("ParseWebHook returned (%#v, %v); want a non-nil *github.DiscussionEvent and no error", got.event, got.err)
		}
	case <-timer.C:
		t.Fatal("ParseWebHook did not return within 5 seconds")
	}
}
