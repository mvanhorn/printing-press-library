package cli

import (
	"errors"
	"fmt"
	"net/http"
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
	boom := errors.New("upstream")
	// sizes[i] is the length of page i+1; -N means fail with HTTP status N.
	for _, tc := range []struct {
		name    string
		sizes   []int
		want    int
		wantErr bool
	}{
		{"short page then 500 is the end", []int{6, -http.StatusInternalServerError}, 6, false},
		{"full, short, then 500 is the end", []int{20, 3, -http.StatusInternalServerError}, 23, false},
		{"empty page still ends", []int{6, 0}, 6, false},
		{"500 on first page fails", []int{-http.StatusInternalServerError}, 0, true},
		{"500 after full page fails", []int{20, -http.StatusInternalServerError}, 0, true},
		{"401 after short page fails", []int{6, -http.StatusUnauthorized}, 0, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := collectHomeDepotOrderPages(20, 50, func(page int) ([]observedOrderSummary, int, error) {
				n := tc.sizes[page-1]
				if n < 0 {
					return nil, -n, boom
				}
				return pagingOrders(page, n), http.StatusOK, nil
			})
			if (err != nil) != tc.wantErr || len(got) != tc.want {
				t.Fatalf("got %d orders, err %v; want %d, error %v", len(got), err, tc.want, tc.wantErr)
			}
		})
	}
}

func TestHomeDepotTimezoneIsNeverLocal(t *testing.T) {
	if got := homeDepotTimezone(); got == "Local" || got == "" {
		t.Fatalf("timezone = %q", got)
	}
}
