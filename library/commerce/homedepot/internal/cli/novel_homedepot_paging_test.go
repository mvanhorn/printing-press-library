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
	const fail = -1 // the request fails
	type page struct{ size, number, rows, count int }
	for _, tc := range []struct {
		name    string
		pages   []page // the exact requests expected, with their answers
		want    int
		wantErr bool
	}{
		{"short page confirmed as the last", []page{{20, 1, 17, 17}, {1, 18, 0, 17}}, 17, false},
		{"full then short", []page{{20, 1, 20, 23}, {20, 2, 3, 23}, {1, 24, 0, 23}}, 23, false},
		{"full last page then empty page with the total", []page{{20, 1, 20, 40}, {20, 2, 20, 40}, {20, 3, 0, 40}}, 40, false},
		{"no orders", []page{{20, 1, 0, 0}}, 0, false},
		{"per-page counts", []page{{20, 1, 20, 20}, {20, 2, 3, 3}, {1, 24, 0, 0}}, 23, false},
		{"short page with a matching per-page count is not the last", []page{{20, 1, 6, 6}, {1, 7, 1, 1}, {20, 2, 4, 4}, {1, 11, 0, 0}}, 10, false},
		{"more orders after a short page, then failure", []page{{20, 1, 6, 6}, {1, 7, 1, 1}, {20, 2, fail, 0}}, 0, true},
		{"confirmation fails", []page{{20, 1, 6, 6}, {1, 7, fail, 0}}, 0, true},
		{"first page empty with a positive count", []page{{20, 1, 0, 1}}, 0, true},
		{"empty page before the total", []page{{20, 1, 20, 45}, {20, 2, 0, 45}}, 0, true},
		{"failure on first page", []page{{20, 1, fail, 0}}, 0, true},
		{"failure after full page", []page{{20, 1, 20, 23}, {20, 2, fail, 0}}, 0, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			got, err := collectHomeDepotOrderPages(20, 50, func(size, number int) ([]observedOrderSummary, int, error) {
				if calls >= len(tc.pages) {
					t.Fatalf("unexpected request for page %d of size %d", number, size)
				}
				p := tc.pages[calls]
				calls++
				if size != p.size || number != p.number {
					t.Fatalf("request %d was page %d of size %d; want page %d of size %d", calls, number, size, p.number, p.size)
				}
				if p.rows == fail {
					return nil, 0, errors.New("upstream")
				}
				return pagingOrders(number, p.rows), p.count, nil
			})
			if (err != nil) != tc.wantErr || len(got) != tc.want {
				t.Fatalf("got %d orders, err %v; want %d, error %v", len(got), err, tc.want, tc.wantErr)
			}
			if calls != len(tc.pages) {
				t.Fatalf("made %d requests, want %d", calls, len(tc.pages))
			}
		})
	}
}

func TestHomeDepotTimezoneIsNeverLocal(t *testing.T) {
	if got := homeDepotTimezone(); got == "Local" || got == "" {
		t.Fatalf("timezone = %q", got)
	}
}
