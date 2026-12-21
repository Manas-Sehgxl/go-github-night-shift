// Copyright 2026 The go-github AUTHORS. All rights reserved.
//
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package github

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestRepositoriesService_FileMutationPathEscaping(t *testing.T) {
	t.Parallel()

	const path = "docs: draft/中#?%-%2F.md"
	const wantPath = "/repos/o/r/contents/" + path
	const wantRequestURI = "/repos/o/r/contents/docs:%20draft/%E4%B8%AD%23%3F%25-%252F.md"

	for _, tt := range []struct {
		name   string
		method string
		call   func(*RepositoriesService, context.Context, string, string, string, *RepositoryContentFileOptions) (*RepositoryContentResponse, *Response, error)
	}{
		{"CreateFile", http.MethodPut, (*RepositoriesService).CreateFile},
		{"UpdateFile", http.MethodPut, (*RepositoriesService).UpdateFile},
		{"DeleteFile", http.MethodDelete, (*RepositoriesService).DeleteFile},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			client := mustNewClient(t, WithTransport(roundTripperFunc(func(r *http.Request) (*http.Response, error) {
				testMethod(t, r, tt.method)
				if got := r.URL.Path; got != wantPath {
					t.Errorf("URL path = %q, want %q", got, wantPath)
				}
				if got := r.URL.RequestURI(); got != wantRequestURI {
					t.Errorf("request URI = %q, want %q", got, wantRequestURI)
				}
				if r.URL.Fragment != "" {
					t.Errorf("URL fragment = %q, want empty", r.URL.Fragment)
				}
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{}`))}, nil
			})))

			if _, _, err := tt.call(client.Repositories, t.Context(), "o", "r", path, &RepositoryContentFileOptions{}); err != nil {
				t.Fatalf("Repositories.%s returned error: %v", tt.name, err)
			}
		})
	}
}
