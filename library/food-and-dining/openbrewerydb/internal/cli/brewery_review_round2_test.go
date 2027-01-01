// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/food-and-dining/openbrewerydb/internal/cliutil/testenv"
)

// gaps --field must not zero out the checks it did not select: the seeded
// brewery lacks phone, website and postal code, so those counts stay 1 even
// when only coords examples are requested.
func TestGapsFieldKeepsEveryCount(t *testing.T) {
	testenv.Isolate(t)
	seedLocalStore(t, true)

	out, err := runRoot(t, "gaps", "--field", "coords", "--json")
	if err != nil {
		t.Fatalf("gaps: %v\n%s", err, out)
	}
	var v gapsView
	if err := json.Unmarshal([]byte(out), &v); err != nil {
		t.Fatalf("decode %q: %v", out, err)
	}
	want := map[string]int{"coords": 0, "phone": 1, "website": 1, "postal": 1}
	for k, n := range want {
		if v.Missing[k] != n {
			t.Fatalf("missing[%s]=%d, want %d (all: %v)", k, v.Missing[k], n, v.Missing)
		}
	}
	if v.Field != "coords" || len(v.Examples) != 0 {
		t.Fatalf("field=%q examples=%v, want coords with no examples", v.Field, v.Examples)
	}
	if len(v.Groups) != 1 || v.Groups[0].Missing["phone"] != 1 {
		t.Fatalf("group counts must cover every check, got %+v", v.Groups)
	}

	out, err = runRoot(t, "gaps", "--field", "phone", "--json")
	if err != nil {
		t.Fatalf("gaps phone: %v\n%s", err, out)
	}
	v = gapsView{}
	if err := json.Unmarshal([]byte(out), &v); err != nil {
		t.Fatalf("decode %q: %v", out, err)
	}
	if len(v.Examples) != 1 || strings.Join(v.Examples[0].Gaps, ",") != "phone" {
		t.Fatalf("phone examples = %+v, want one row listing only phone", v.Examples)
	}
	if v.Missing["website"] != 1 {
		t.Fatalf("website count dropped under --field phone: %v", v.Missing)
	}
}

// --dry-run must reject the same bad inputs a real run rejects.
func TestDryRunValidatesInputs(t *testing.T) {
	cases := [][]string{
		{"near", "--dry-run", "--lat=45.5", "--lng=-122.6", "--radius", "nonsense"},
		{"near", "--dry-run", "--radius", "5km"},
		{"near", "--dry-run", "--lat=95", "--lng=0"},
		{"near", "--dry-run", "--lat=45.5", "--lng=-122.6", "--type", "bogus"},
		{"crawl", "--dry-run", "--lat=45.5", "--lng=-122.6", "--stops", "0"},
		{"crawl", "--dry-run", "--lat=45.5", "--lng=-122.6", "--type", "closed"},
		{"pick", "--dry-run", "--count", "0"},
		{"pick", "--dry-run", "--type", "bogus"},
		{"hotspots", "--dry-run", "--cell", "0.1km"},
		{"hotspots", "--dry-run", "--limit", "0"},
		{"gaps", "--dry-run", "--field", "bogus"},
		{"gaps", "--dry-run", "--group-by", "city"},
		{"changes", "--dry-run", "--limit", "-1"},
	}
	for _, args := range cases {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			testenv.Isolate(t)
			out, err := runRoot(t, args...)
			if err == nil {
				t.Fatalf("dry run accepted invalid input; output %q", out)
			}
			if strings.Contains(out, "would run") {
				t.Fatalf("dry run printed a preview for invalid input: %q", out)
			}
		})
	}
	// Valid input still previews without touching the network or store.
	testenv.Isolate(t)
	out, err := runRoot(t, "near", "--dry-run", "--lat=45.5", "--lng=-122.6", "--radius", "2mi")
	if err != nil || !strings.Contains(out, "dry-run") {
		t.Fatalf("valid near dry run: err=%v out=%q", err, out)
	}
}
