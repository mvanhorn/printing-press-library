// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestQGSplitIDs(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "ids.txt")
	if err := os.WriteFile(f, []byte("# hits\nP38398\n\nQ00987 P04637\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name string
		args []string
		file string
		want []string
	}{
		{"args", []string{"P04637", "P38398"}, "", []string{"P04637", "P38398"}},
		{"comma and dedupe", []string{"P04637,P38398", "P04637"}, "", []string{"P04637", "P38398"}},
		{"file merged after args", []string{"P04637"}, f, []string{"P04637", "P38398", "Q00987"}},
	}
	for _, tc := range cases {
		got, err := qgSplitIDs(tc.args, tc.file)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if !reflect.DeepEqual(got, tc.want) {
			t.Fatalf("%s: got %v want %v", tc.name, got, tc.want)
		}
	}
	if _, err := qgSplitIDs(nil, filepath.Join(dir, "missing.txt")); err == nil {
		t.Fatal("missing --file should error")
	}
}

func TestQGGeneKeyAndUnique(t *testing.T) {
	for in, want := range map[string]string{"UniProtKB:P04637": "P04637", "P04637": "P04637", "ComplexPortal:CPX-1": "CPX-1"} {
		if got := qgGeneKey(in); got != want {
			t.Fatalf("qgGeneKey(%q)=%q want %q", in, got, want)
		}
	}
	if got := qgUnique([]string{"GO:2", "", "GO:1", "GO:2"}); !reflect.DeepEqual(got, []string{"GO:1", "GO:2"}) {
		t.Fatalf("qgUnique=%v", got)
	}
}

func TestQGGenericSlimIsWellFormed(t *testing.T) {
	if len(qgGenericSlim) < 100 {
		t.Fatalf("goslim_generic list too short: %d", len(qgGenericSlim))
	}
	seen := map[string]bool{}
	for _, id := range qgGenericSlim {
		if len(id) != 10 || id[:3] != "GO:" || seen[id] {
			t.Fatalf("bad or duplicate slim id %q", id)
		}
		seen[id] = true
	}
}
