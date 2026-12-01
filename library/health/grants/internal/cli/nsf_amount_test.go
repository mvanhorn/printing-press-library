package cli

import (
	"reflect"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/health/grants/internal/sources"
)

// filterNSFAmount is the local defence behind the NSF API's own range filter:
// an award outside the bounds is dropped even if the API returned it, both
// bounds are inclusive, and once any bound is set an award with an unknown
// amount is dropped too.
func TestFilterNSFAmount(t *testing.T) {
	var awards []sources.NSFAward
	for _, amount := range []string{"49999", "50000", "$75,000", "100000", "100001", "", "0", "n/a"} {
		awards = append(awards, sources.NSFAward{ID: "a" + amount, FundsObligated: amount})
	}
	cases := []struct {
		name     string
		min, max int64
		want     []string
	}{
		{"both bounds", 50000, 100000, []string{"a50000", "a$75,000", "a100000"}},
		{"min only", 50000, 0, []string{"a50000", "a$75,000", "a100000", "a100001"}},
		{"max only", 0, 100000, []string{"a49999", "a50000", "a$75,000", "a100000"}},
		{"no bounds keeps everything", 0, 0, []string{
			"a49999", "a50000", "a$75,000", "a100000", "a100001", "a", "a0", "an/a"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var got []string
			for _, a := range filterNSFAmount(awards, c.min, c.max) {
				got = append(got, a.ID)
			}
			if !reflect.DeepEqual(got, c.want) {
				t.Errorf("filterNSFAmount(%d, %d) = %v, want %v", c.min, c.max, got, c.want)
			}
		})
	}
}
