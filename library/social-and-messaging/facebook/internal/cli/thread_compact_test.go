// Copyright 2026 fellowship-dev and contributors. Licensed under Apache-2.0.
package cli

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestThreadAgentEmptyComments(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"text":"post","comments":[],"attachments":[]}`)
	}))
	defer server.Close()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("PRINTING_PRESS_VERIFY", "1")
	t.Setenv("FACEBOOK_BASE_URL", server.URL)
	for _, selectText := range []bool{false, true} {
		args := []string{"posts", "thread", "--post", "group/123", "--agent"}
		if selectText {
			args = append(args, "--select", "text")
		}
		out, err := runProbe(t, t.TempDir(), args...)
		if err != nil {
			t.Fatal(err)
		}
		var result struct{ Results map[string]json.RawMessage }
		if err := json.Unmarshal(out, &result); err != nil {
			t.Fatal(err)
		}
		fields := result.Results
		if string(fields["text"]) != `"post"` || fields["attachments"] != nil ||
			(selectText && fields["comments"] != nil) || (!selectText && string(fields["comments"]) != "[]") {
			t.Fatalf("selectText=%v: %s", selectText, out)
		}
	}
}

func TestCompactThreadDoesNotInventComments(t *testing.T) {
	for _, data := range []string{`{"text":"post"}`, `{"text":"post","comments":null}`, `{"text":"post","comments":[{"text":"reply"}]}`} {
		raw := json.RawMessage(data)
		if !bytes.Equal(compactThread(raw), compactFields(raw, nil)) {
			t.Fatalf("unexpected change for %s", data)
		}
	}
}
