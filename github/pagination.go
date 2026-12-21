// Copyright 2026 The go-github AUTHORS. All rights reserved.
//
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package github

import "iter"

// copyIteratorOptions gives each traversal its own pagination state, without
// modifying the initial options (which may be nil).
func copyIteratorOptions[O any](initial *O) *O {
	if initial == nil {
		return new(O)
	}
	return new(*initial)
}

// paginate fetches one page at a time and advances only after all its items
// have been accepted. The options are copied when the sequence is traversed.
func paginate[O, T any](initial *O, fetch func(*O) ([]T, *Response, error), advance func(*O, *Response) bool) iter.Seq2[T, error] {
	return func(yield func(T, error) bool) {
		opts := copyIteratorOptions(initial)
		for {
			items, resp, err := fetch(opts)
			if err != nil {
				var zero T
				yield(zero, err)
				return
			}
			for _, item := range items {
				if !yield(item, nil) {
					return
				}
			}
			if !advance(opts, resp) {
				return
			}
		}
	}
}

func paginateWrapped[O, R, T any](initial *O, fetch func(*O) (*R, *Response, error), items func(*R) []T, advance func(*O, *Response) bool) iter.Seq2[T, error] {
	return paginate(initial, func(opts *O) ([]T, *Response, error) {
		result, resp, err := fetch(opts)
		if err != nil || result == nil {
			return nil, resp, err
		}
		return items(result), resp, nil
	}, advance)
}

func advancePage[T comparable](position *T, next T) bool {
	var zero T
	if next == zero {
		return false
	}
	*position = next
	return true
}

func advanceCursorPage(opts *ListCursorOptions, resp *Response) bool {
	if resp.After == "" && resp.NextPageToken == "" {
		return false
	}
	opts.After = resp.After
	opts.Page = resp.NextPageToken
	return true
}

func advanceMixedPage(cursor *ListCursorOptions, numbered *ListOptions, resp *Response) bool {
	if resp.After == "" && resp.NextPage == 0 {
		return false
	}
	cursor.After = resp.After
	numbered.Page = resp.NextPage
	return true
}
