package cli

import (
	"errors"
	"fmt"
	"testing"
)

func pagingOrders(page, n int) []observedOrderSummary {
	out := make([]observedOrderSummary, n)
	for i := range out {
		out[i] = observedOrderSummary{OrderOrigin: "online", OrderNumber: fmt.Sprintf("W%d-%d", page, i)}
	}
	return out
}

func TestHomeDepotOrderPaging(t *testing.T) {
	const fail = -1 // the request for this page fails
	type page struct{ rows, count int }
	for _, tc := range []struct {
		name    string
		pages   []page // fetching past the end of this list fails the test
		want    int
		wantErr bool
	}{
		{"short page with the total ends without another request", []page{{17, 17}}, 17, false},
		{"full then short", []page{{20, 23}, {3, 23}}, 23, false},
		{"full last page then empty page with the total", []page{{20, 40}, {20, 40}, {0, 40}}, 40, false},
		{"no orders", []page{{0, 0}}, 0, false},
		{"per-page counts scan to an empty page", []page{{20, 20}, {3, 3}, {0, 0}}, 23, false},
		{"first page empty with a positive count fails", []page{{0, 1}}, 0, true},
		{"empty page before the total fails", []page{{20, 45}, {0, 45}}, 0, true},
		{"short page below the total then failure fails", []page{{20, 45}, {5, 45}, {fail, 0}}, 0, true},
		{"failure on first page fails", []page{{fail, 0}}, 0, true},
		{"failure after full page fails", []page{{20, 23}, {fail, 0}}, 0, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fetched := 0
			got, err := collectHomeDepotOrderPages(20, 50, func(n int) ([]observedOrderSummary, int, error) {
				if n > len(tc.pages) {
					t.Fatalf("requested page %d after the end", n)
				}
				fetched = n
				p := tc.pages[n-1]
				if p.rows == fail {
					return nil, 0, errors.New("upstream")
				}
				return pagingOrders(n, p.rows), p.count, nil
			})
			if (err != nil) != tc.wantErr || len(got) != tc.want {
				t.Fatalf("got %d orders, err %v; want %d, error %v", len(got), err, tc.want, tc.wantErr)
			}
			if fetched != len(tc.pages) {
				t.Fatalf("fetched %d pages, want %d", fetched, len(tc.pages))
			}
		})
	}
}

func TestHomeDepotTimezoneIsNeverLocal(t *testing.T) {
	if got := homeDepotTimezone(); got == "Local" || got == "" {
		t.Fatalf("timezone = %q", got)
	}
}
