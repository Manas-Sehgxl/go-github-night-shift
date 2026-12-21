// Copyright 2026 The go-github AUTHORS. All rights reserved.
//
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package github_test

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/google/go-github/v93/github"
)

func TestIncludingAnEnterpriseTeamAsAReviewerFor_4457(t *testing.T) {
	const fixture = `{
		"id": 1,
		"name": "production",
		"protection_rules": [{
			"id": 2,
			"type": "required_reviewers",
			"reviewers": [{"type": %q, "reviewer": {"id": 3, "name": "Release Engineering", "slug": "release-engineering"}}]
		}]
	}`

	decode := func(kind string) (github.Environment, error) {
		t.Helper()
		type result struct {
			env        github.Environment
			err        error
			panicValue any
			completed  bool
		}
		done := make(chan result, 1)
		go func() {
			var r result
			defer func() {
				r.panicValue = recover()
				done <- r
			}()
			r.err = json.Unmarshal([]byte(fmt.Sprintf(fixture, kind)), &r.env)
			r.completed = true
		}()

		timer := time.NewTimer(5 * time.Second)
		defer timer.Stop()
		select {
		case r := <-done:
			if !r.completed {
				t.Fatalf("unmarshalling %q reviewer did not return normally (panic: %v)", kind, r.panicValue)
			}
			return r.env, r.err
		case <-timer.C:
			t.Fatalf("timed out unmarshalling %q reviewer", kind)
			return github.Environment{}, nil
		}
	}

	if _, err := decode("Team"); err != nil {
		t.Fatalf("control environment with a Team reviewer failed to unmarshal: %v", err)
	}

	env, err := decode("EnterpriseTeam")
	if err != nil {
		if err.Error() == "reviewer.Type is *string, not a string of 'User' or 'Team', unable to unmarshal" {
			t.Fatalf("CASEFILE_BUG: environment unmarshal rejects EnterpriseTeam as a required deployment reviewer: %v", err)
		}
		t.Fatalf("unexpected error unmarshalling environment with an EnterpriseTeam reviewer: %v", err)
	}
	if len(env.ProtectionRules) != 1 || env.ProtectionRules[0] == nil {
		t.Fatalf("expected one decoded protection rule, got %+v", env.ProtectionRules)
	}
	reviewers := env.ProtectionRules[0].Reviewers
	if len(reviewers) != 1 || reviewers[0] == nil || reviewers[0].Type == nil ||
		*reviewers[0].Type != "EnterpriseTeam" || reviewers[0].Reviewer == nil {
		t.Fatalf("expected one decoded EnterpriseTeam reviewer, got %+v", reviewers)
	}
}
