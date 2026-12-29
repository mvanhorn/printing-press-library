// Copyright 2026 avanderheyde and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

// TestSearchEchoRequestsConcernColumns pins that get_qid is asked for the
// columns facilityConcern reads; ECHO's default set omits several of them.
func TestSearchEchoRequestsConcernColumns(t *testing.T) {
	var sent string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "get_qid") {
			sent = r.URL.Query().Get("qcolumns")
			fmt.Fprint(w, `{"Results":{"Facilities":[{"RegistryID":"1"}]}}`)
			return
		}
		fmt.Fprint(w, `{"Results":{"QueryID":"7","QueryRows":"1"}}`)
	}))
	defer server.Close()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("EPA_ECHO_BASE_URL", server.URL)

	flags := &rootFlags{noCache: true, timeout: 5 * time.Second}
	_, rows, err := searchEcho(context.Background(), flags, url.Values{"p_frs": {"1"}})
	if err != nil || len(rows) != 1 {
		t.Fatalf("rows=%v err=%v", rows, err)
	}
	if want := "1,2,3,4,5,6,19,36,37,38,43,45,57,63,64"; sent != want {
		t.Fatalf("qcolumns = %q, want %q", sent, want)
	}
}
