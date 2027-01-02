package cli

import (
	"net/http"
	"testing"
)

func TestDigestLinks(t *testing.T) {
	result := digest([]map[string]any{{"url": "a"}, {"url": "a"}, {"url": nil}, {}})
	if result["duplicates"] != 1 || len(result["linked"].([]map[string]any)) != 1 || len(result["missingLink"].([]map[string]any)) != 2 {
		t.Fatal(result)
	}
}
func TestThreadRoute(t *testing.T) {
	req, _ := http.NewRequest("GET", "https://www.facebook.com/posts/thread?post=g%2F123", nil)
	args, err := browserArgs(req)
	if err != nil || len(args) != 4 || args[2] != "g/123" || args[3] != "--comments" {
		t.Fatal(args, err)
	}
	req.Method = "POST"
	if _, err := browserArgs(req); err == nil {
		t.Fatal("accepted write")
	}
}
