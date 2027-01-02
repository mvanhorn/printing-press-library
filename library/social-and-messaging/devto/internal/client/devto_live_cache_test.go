package client

import "testing"

func TestLiveDataPath(t *testing.T) {
	for path, want := range map[string]bool{
		"/api/articles/latest": true,
		"/api/comments":        true,
		"/api/comments/abc12":  true,
		"/api/articles":        false,
		"/api/tags":            false,
		"/api/users/1":         false,
	} {
		if got := liveDataPath(path); got != want {
			t.Errorf("liveDataPath(%q) = %v, want %v", path, got, want)
		}
	}
}
