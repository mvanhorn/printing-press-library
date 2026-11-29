package client

import (
	"net/url"
	"testing"
)

func TestRedditFormBody(t *testing.T) {
	enc, ok := redditFormBody(map[string]any{
		"id":   "t3_abc",
		"dir":  1,    // int stays 1, not 1.0
		"spam": true, // bool -> "true"
		"num":  2.0,  // whole float -> "2"
	})
	if !ok {
		t.Fatal("expected map body to be form-encoded")
	}
	v, err := url.ParseQuery(string(enc))
	if err != nil {
		t.Fatalf("form body did not parse: %v", err)
	}
	for k, want := range map[string]string{"id": "t3_abc", "dir": "1", "spam": "true", "num": "2"} {
		if got := v.Get(k); got != want {
			t.Errorf("%s = %q, want %q", k, got, want)
		}
	}
}

func TestRedditFormBodyRejectsNonMap(t *testing.T) {
	if _, ok := redditFormBody([]string{"not", "a", "map"}); ok {
		t.Fatal("non-map body must fall back to JSON (ok=false)")
	}
}
