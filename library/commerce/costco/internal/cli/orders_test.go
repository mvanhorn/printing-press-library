package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mvanhorn/printing-press-library/library/commerce/costco/internal/store"
)

// fakeCostco answers the three queries sync sends, in the shapes Costco
// returns them: getOnlineOrders as an array holding one page, at most ten
// orders per page whatever pageSize asks for, a numeric warehouseNumber, and
// no orders at all for a warehouse other than 847. Order N0 is the newest and
// the only one under the membership the receipts carry. mode "fail" answers the
// orders query with an error, "short" with an empty second page.
func fakeCostco(t *testing.T, orders int, mode string) *rootFlags {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Query     string `json:"query"`
			Variables struct {
				PageNumber      int      `json:"pageNumber"`
				PageSize        int      `json:"pageSize"`
				WarehouseNumber string   `json:"warehouseNumber"`
				OrderNumbers    []string `json:"orderNumbers"`
			} `json:"variables"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decoding request: %v", err)
		}
		switch {
		case strings.Contains(body.Query, "receiptsWithCounts"):
			fmt.Fprint(w, `{"data":{"receiptsWithCounts":{"receipts":[{"documentType":"WarehouseReceiptDetail","membershipNumber":"M1","transactionDate":"2025-01-10","transactionBarcode":"BC1","total":10,"itemArray":[{"itemNumber":"1","itemDescription01":"EGGS","amount":10}]}]}}}`)
		case strings.Contains(body.Query, "getOrderDetails"):
			membership := "M-earlier"
			if len(body.Variables.OrderNumbers) == 1 && body.Variables.OrderNumbers[0] == "N0" {
				membership = "M1"
			}
			fmt.Fprintf(w, `{"data":{"getOrderDetails":{"membershipNumber":%q}}}`, membership)
		case mode == "fail":
			fmt.Fprint(w, `{"errors":[{"message":"orders unavailable"}]}`)
		default:
			total := orders
			if body.Variables.WarehouseNumber != "847" {
				total = 0
			}
			size := min(body.Variables.PageSize, 10)
			page := []string{}
			for i := (body.Variables.PageNumber - 1) * size; i < min(body.Variables.PageNumber*size, total); i++ {
				if mode == "short" && body.Variables.PageNumber > 1 {
					break
				}
				page = append(page, fmt.Sprintf(`{"orderHeaderId":"H%d","orderedDate":"2025-05-%02dT09:00:00.5","sourceOrderNumber":"N%d","orderTotal":104.5,"warehouseNumber":847,"status":"Delivered","orderLineItems":[{"itemId":"5","itemNumber":"77","itemDescription":"Garden Hose","price":89.99,"quantity":1,"status":"Delivered","deliveryDate":"2025-07-02T00:00:00"},{"itemId":"6","itemNumber":"78","itemDescription":"Hose Reel","price":20,"quantity":2,"status":"Cancelled","deliveryDate":null}]}`, i, 28-i, i))
			}
			fmt.Fprintf(w, `{"data":{"getOnlineOrders":[{"pageNumber":%d,"pageSize":%d,"totalNumberOfRecords":%d,"bcOrders":[%s]}]}}`, body.Variables.PageNumber, body.Variables.PageSize, total, strings.Join(page, ","))
		}
	}))
	t.Cleanup(srv.Close)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("COSTCO_ID_TOKEN", "test-token")
	cfg := filepath.Join(home, "config.toml")
	if err := os.WriteFile(cfg, []byte(fmt.Sprintf("base_url = %q\n", srv.URL)), 0o600); err != nil {
		t.Fatal(err)
	}
	return &rootFlags{configPath: cfg, timeout: 30 * time.Second, asJSON: true}
}

func TestOrdersFetchesEveryPageWithoutAWarehouseFlag(t *testing.T) {
	for _, size := range []string{"10", "50"} {
		cmd := newOrdersCmd(fakeCostco(t, 23, ""))
		var out bytes.Buffer
		cmd.SetOut(&out)
		cmd.SetArgs([]string{"--page-size", size})
		if err := cmd.Execute(); err != nil {
			t.Fatalf("page size %s: %v", size, err)
		}
		var rows []orderSummary
		if err := json.Unmarshal(out.Bytes(), &rows); err != nil {
			t.Fatalf("decoding %s: %v", out.String(), err)
		}
		if len(rows) != 23 {
			t.Fatalf("page size %s: got %d orders, want 23", size, len(rows))
		}
	}
}

func TestOrdersForAnotherWarehouseIsEmpty(t *testing.T) {
	cmd := newOrdersCmd(fakeCostco(t, 23, ""))
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetArgs([]string{"--warehouse", "8"})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(out.String()); got != "[]" {
		t.Fatalf("got %s, want []", got)
	}
}

func TestOrdersFailsWhenAPageGoesMissing(t *testing.T) {
	cmd := newOrdersCmd(fakeCostco(t, 23, "short"))
	cmd.SetOut(&bytes.Buffer{})
	cmd.SetErr(&bytes.Buffer{})
	if err := cmd.Execute(); err == nil || !strings.Contains(err.Error(), "10 of 23") {
		t.Fatalf("err = %v, want an incomplete-history error", err)
	}
}

func TestOrdersWarnsWhenMaxPagesTruncates(t *testing.T) {
	cmd := newOrdersCmd(fakeCostco(t, 23, ""))
	var out, errOut bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errOut)
	cmd.SetArgs([]string{"--max-pages", "2"})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(errOut.String(), "more may exist") {
		t.Fatalf("no truncation warning, stderr = %q", errOut.String())
	}
}

func TestSyncArchivesOnlineOrders(t *testing.T) {
	flags := fakeCostco(t, 23, "")
	db := filepath.Join(t.TempDir(), "archive.db")
	for range 2 { // the second run must update, never duplicate
		cmd := newSyncCmd(flags)
		cmd.SetOut(&bytes.Buffer{})
		cmd.SetArgs([]string{"--db", db})
		if err := cmd.Execute(); err != nil {
			t.Fatal(err)
		}
	}
	st, err := store.OpenReadOnly(context.Background(), db)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	rows, err := st.QueryJSON(context.Background(), `SELECT o.membership_number m, o.order_date d, o.status s, o.total t, i.description item, i.status line, i.delivery_date del, i.unit_price p, i.quantity q FROM orders o JOIN order_items i ON i.order_number = o.order_number ORDER BY o.order_date DESC, i.item_number`, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 46 {
		t.Fatalf("got %d order lines, want 46", len(rows))
	}
	for _, r := range rows {
		if r["m"] != "M1" {
			t.Fatalf("every order belongs under the newest order's membership, got %v", r)
		}
	}
	got, _ := json.Marshal(rows[:2])
	want := `[{"d":"2025-05-28","del":"2025-07-02","item":"Garden Hose","line":"Delivered","m":"M1","p":89.99,"q":1,"s":"Delivered","t":104.5},{"d":"2025-05-28","del":"","item":"Hose Reel","line":"Cancelled","m":"M1","p":20,"q":2,"s":"Delivered","t":104.5}]`
	if string(got) != want {
		t.Fatalf("lines = %s\nwant    %s", got, want)
	}
}

func TestSyncSucceedsWithoutOnlineOrders(t *testing.T) {
	flags := fakeCostco(t, 0, "")
	var out bytes.Buffer
	cmd := newSyncCmd(flags)
	cmd.SetOut(&out)
	cmd.SetArgs([]string{"--db", filepath.Join(t.TempDir(), "archive.db")})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	var got struct {
		Fetched int            `json:"fetched"`
		Orders  map[string]int `json:"orders"`
	}
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if fetched, ok := got.Orders["fetched"]; got.Fetched != 1 || !ok || fetched != 0 {
		t.Fatalf("sync output = %s, want 1 receipt and 0 orders", out.String())
	}
}

func TestSyncKeepsReceiptsWhenOrdersFail(t *testing.T) {
	flags := fakeCostco(t, 0, "fail")
	db := filepath.Join(t.TempDir(), "archive.db")
	cmd := newSyncCmd(flags)
	cmd.SetOut(&bytes.Buffer{})
	cmd.SetErr(&bytes.Buffer{})
	cmd.SetArgs([]string{"--db", db})
	if err := cmd.Execute(); err == nil || !strings.Contains(err.Error(), "orders unavailable") {
		t.Fatalf("err = %v, want the orders failure", err)
	}
	st, err := store.OpenReadOnly(context.Background(), db)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if n, err := st.Count(context.Background()); err != nil || n != 1 {
		t.Fatalf("receipts = %d err = %v, want 1", n, err)
	}
}
