// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package client

import "testing"

func TestNormalizeQueryValue(t *testing.T) {
	enc := "rwQ2JCEr5NOySyBsAj6fyPuZg4qMlh9w67U%2BmM6b2VE%3D"
	dec := "rwQ2JCEr5NOySyBsAj6fyPuZg4qMlh9w67U+mM6b2VE="
	if got := normalizeQueryValue("/deals", "id", enc); got != dec {
		t.Errorf("deals id = %q, want %q", got, dec)
	}
	if got := normalizeQueryValue("/deals", "id", dec); got != dec {
		t.Errorf("decoded deals id changed: %q", got)
	}
	if got := normalizeQueryValue("/games", "id", "a%2B"); got != "a%2B" {
		t.Errorf("non-deals path should be untouched: %q", got)
	}
	if got := normalizeQueryValue("/deals", "title", "100%25"); got != "100%25" {
		t.Errorf("non-id key should be untouched: %q", got)
	}
	if got := UnescapeDealID("bad%zz"); got != "bad%zz" {
		t.Errorf("invalid escape should be returned unchanged: %q", got)
	}
}
