// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"path/filepath"
	"testing"
)

func TestPortalStoreSuffixFor(t *testing.T) {
	if got := portalStoreSuffixFor("https://public.opendatasoft.com/api/explore/v2.1/"); got != "" {
		t.Fatalf("default portal suffix = %q, want empty", got)
	}
	a := portalStoreSuffixFor("https://opendata.paris.fr/api/explore/v2.1")
	b := portalStoreSuffixFor("https://data.opendatasoft.com/api/explore/v2.1")
	if a == "" || b == "" || a == b {
		t.Fatalf("portal suffixes must be distinct and non-empty: %q %q", a, b)
	}
	if a != portalStoreSuffixFor("HTTPS://opendata.paris.fr/api/explore/v2.1/") {
		t.Fatal("suffix should ignore case and trailing slash")
	}
}

func TestDefaultDBPathScopedByPortal(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("OPENDATASOFT_CONFIG", filepath.Join(dir, "missing.toml"))
	t.Setenv("OPENDATASOFT_BASE_URL", "")
	defaultPath := defaultDBPathInDir(dir)
	if filepath.Base(defaultPath) != "data.db" {
		t.Fatalf("default portal path = %s", defaultPath)
	}
	t.Setenv("OPENDATASOFT_BASE_URL", "https://opendata.paris.fr/api/explore/v2.1")
	paris := defaultDBPathInDir(dir)
	if paris == defaultPath || filepath.Base(paris) != "data-"+portalStoreSuffixFor("https://opendata.paris.fr/api/explore/v2.1")+".db" {
		t.Fatalf("paris path = %s, default = %s", paris, defaultPath)
	}
}
