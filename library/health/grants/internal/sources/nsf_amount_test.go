package sources

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"sort"
	"strings"
	"testing"
)

// nsfFullPageFake answers every NSF request with a full page of 25 matching
// awards, so the search requests all nsfPoolPages pages, and records each
// request's query. metadata is the raw "metadata" object put into each page's
// response, or "" to leave it out.
func nsfFullPageFake(t *testing.T, metadata func(page int) string) *[]url.Values {
	t.Helper()
	previousClient := client
	t.Cleanup(func() { client = previousClient })
	var queries []url.Values
	client = &http.Client{Transport: nsfRoundTripFunc(func(req *http.Request) (*http.Response, error) {
		page := len(queries)
		queries = append(queries, req.URL.Query())
		awards := make([]string, 0, nsfPageSize)
		for i := 0; i < nsfPageSize; i++ {
			awards = append(awards, fmt.Sprintf(
				`{"id":"p%d-%d","title":"Quantum Study %d-%d","fundsObligatedAmt":"75000","abstractText":"quantum"}`,
				page, i, page, i))
		}
		body := `{"response":{"award":[` + strings.Join(awards, ",") + `]`
		if metadata != nil {
			if m := metadata(page); m != "" {
				body += `,"metadata":` + m
			}
		}
		body += `}}`
		return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header),
			Body: io.NopCloser(strings.NewReader(body)), Request: req}, nil
	})}
	return &queries
}

func nsfQueryKeys(q url.Values) []string {
	keys := make([]string, 0, len(q))
	for k := range q {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

const nsfTestPrintFields = "id,title,fundsObligatedAmt,awardeeName,startDate,expDate,abstractText,piFirstName,piLastName"

// checkNSFPages asserts the request sequence every search shares: six pages,
// 1-based offsets 1, 26, 51, ..., and the parameters sent before the amount
// range existed. extra lists the amount parameters each page must also carry.
func checkNSFPages(t *testing.T, queries []url.Values, extra map[string]string) {
	t.Helper()
	if len(queries) != nsfPoolPages {
		t.Fatalf("requests = %d, want %d (the fake returns full pages)", len(queries), nsfPoolPages)
	}
	wantKeys := []string{"keyword", "offset", "printFields", "rpp"}
	for k := range extra {
		wantKeys = append(wantKeys, k)
	}
	sort.Strings(wantKeys)
	for page, q := range queries {
		if got := nsfQueryKeys(q); !reflect.DeepEqual(got, wantKeys) {
			t.Errorf("page %d query keys = %v, want %v", page+1, got, wantKeys)
		}
		want := map[string]string{
			"keyword":     "quantum",
			"rpp":         "25",
			"offset":      fmt.Sprint(page*25 + 1),
			"printFields": nsfTestPrintFields,
		}
		for k, v := range extra {
			want[k] = v
		}
		for k, v := range want {
			if got := q[k]; len(got) != 1 || got[0] != v {
				t.Errorf("page %d %s = %v, want [%s]", page+1, k, got, v)
			}
		}
	}
}

// SearchNSF must keep sending exactly the requests it sent before the amount
// range was added: no fundsObligatedAmt* parameter at all.
func TestSearchNSFSendsNoAmountParameters(t *testing.T) {
	queries := nsfFullPageFake(t, nil)
	if _, _, err := SearchNSF("quantum", 5); err != nil {
		t.Fatalf("SearchNSF: %v", err)
	}
	checkNSFPages(t, *queries, nil)
}

func TestSearchNSFRangeSendsBothBoundsOnEveryPage(t *testing.T) {
	queries := nsfFullPageFake(t, nil)
	if _, _, err := SearchNSFRange("quantum", 5, 50000, 100000); err != nil {
		t.Fatalf("SearchNSFRange: %v", err)
	}
	checkNSFPages(t, *queries, map[string]string{
		"fundsObligatedAmtFrom": "50000",
		"fundsObligatedAmtTo":   "100000",
	})
}

func TestSearchNSFRangeSendsOnlyTheBoundThatIsSet(t *testing.T) {
	cases := []struct {
		name     string
		min, max int64
		extra    map[string]string
	}{
		{"min only", 50000, 0, map[string]string{"fundsObligatedAmtFrom": "50000"}},
		{"max only", 0, 100000, map[string]string{"fundsObligatedAmtTo": "100000"}},
		{"equal bounds", 75000, 75000, map[string]string{
			"fundsObligatedAmtFrom": "75000", "fundsObligatedAmtTo": "75000"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			queries := nsfFullPageFake(t, nil)
			if _, _, err := SearchNSFRange("quantum", 5, c.min, c.max); err != nil {
				t.Fatalf("SearchNSFRange: %v", err)
			}
			checkNSFPages(t, *queries, c.extra)
		})
	}
}

func TestSearchNSFRangeRejectsInvalidRangeBeforeRequest(t *testing.T) {
	cases := []struct {
		name     string
		min, max int64
	}{
		{"max below min", 100000, 50000},
		{"negative min", -1, 0},
		{"negative max", 0, -1},
		{"negative min with max", -5, 100},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			queries := nsfFullPageFake(t, nil)
			awards, _, err := SearchNSFRange("quantum", 5, c.min, c.max)
			if !errors.Is(err, ErrInvalidAmountRange) {
				t.Fatalf("err = %v, want ErrInvalidAmountRange", err)
			}
			if !strings.Contains(err.Error(), fmt.Sprint(c.min)) || !strings.Contains(err.Error(), fmt.Sprint(c.max)) {
				t.Errorf("err = %q, want both bounds %d and %d in the message", err, c.min, c.max)
			}
			if len(*queries) != 0 || len(awards) != 0 {
				t.Errorf("requests = %d, awards = %d, want 0 and 0", len(*queries), len(awards))
			}
		})
	}
}

// api_total_count comes from the FIRST page only and is omitted when the
// response carries no metadata, so the --json shape is unchanged then.
func TestSearchNSFRangeDecodesAPITotalCount(t *testing.T) {
	t.Run("first page metadata", func(t *testing.T) {
		nsfFullPageFake(t, func(page int) string {
			if page == 0 {
				return `{"offset":1,"rpp":25,"totalCount":2184}`
			}
			return `{"offset":26,"rpp":25,"totalCount":9999}`
		})
		_, stats, err := SearchNSFRange("quantum", 5, 50000, 100000)
		if err != nil {
			t.Fatalf("SearchNSFRange: %v", err)
		}
		if stats.APITotalCount != 2184 {
			t.Errorf("APITotalCount = %d, want 2184 (first page)", stats.APITotalCount)
		}
		out, _ := json.Marshal(stats)
		if !strings.Contains(string(out), `"api_total_count":2184`) {
			t.Errorf("stats JSON = %s, want api_total_count 2184", out)
		}
	})
	t.Run("no metadata", func(t *testing.T) {
		nsfFullPageFake(t, nil)
		_, stats, err := SearchNSFRange("quantum", 5, 50000, 100000)
		if err != nil {
			t.Fatalf("SearchNSFRange: %v", err)
		}
		if stats.APITotalCount != 0 {
			t.Errorf("APITotalCount = %d, want 0", stats.APITotalCount)
		}
		out, _ := json.Marshal(stats)
		if strings.Contains(string(out), "api_total_count") {
			t.Errorf("stats JSON = %s, want no api_total_count", out)
		}
	})
}
