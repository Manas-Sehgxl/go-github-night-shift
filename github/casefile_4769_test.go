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
	const payload = `{"action":"answered","discussion":{"number":1,"answer_chosen_by":{"login":"octocat","id":1}}}`

	type result struct {
		event      any
		err        error
		panicValue any
	}
	done := make(chan result, 1)
	go func() {
		var r result
		defer func() {
			r.panicValue = recover()
			done <- r
		}()
		r.event, r.err = github.ParseWebHook("discussion", []byte(payload))
	}()

	timer := time.NewTimer(5 * time.Second)
	defer timer.Stop()
	select {
	case r := <-done:
		if r.panicValue != nil {
			t.Fatalf("ParseWebHook panicked: %v", r.panicValue)
		}
		var typeErr *json.UnmarshalTypeError
		if r.event == nil && errors.As(r.err, &typeErr) &&
			typeErr.Field == "discussion.answer_chosen_by" && typeErr.Value == "object" && typeErr.Type == reflect.TypeOf("") {
			t.Fatalf("CASEFILE_BUG: ParseWebHook returned a nil discussion event for a valid answer_chosen_by user object: %v", r.err)
		}
		if r.err != nil {
			t.Fatalf("ParseWebHook returned an unexpected error: %v", r.err)
		}
		if event, ok := r.event.(*github.DiscussionEvent); !ok || event == nil {
			t.Fatalf("ParseWebHook returned %#v; want a non-nil *github.DiscussionEvent", r.event)
		}
	case <-timer.C:
		t.Fatal("ParseWebHook did not return within 5 seconds")
	}
}
