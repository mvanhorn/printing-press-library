// Copyright 2026 fellowship-dev and contributors. Licensed under Apache-2.0.
package cli

import (
	"strings"
	"testing"
)

func TestIndexProjection(t *testing.T) {
	data, err := indexPage([]byte(`{"jobs":[{"title":"A","url":"u","buyer":"private"}],"groups":[{"name":"B","url":"v","summary":"private"}]}`))
	if err != nil || strings.Contains(string(data), "private") || !strings.Contains(string(data), `"title":"B"`) {
		t.Fatal(string(data), err)
	}
	if _, err = indexPage([]byte(`{"jobs":[{"title":"no link"}]}`)); err == nil {
		t.Fatal("expected error")
	}
}
