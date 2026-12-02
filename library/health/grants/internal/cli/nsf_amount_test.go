package cli

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"reflect"
	"strings"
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

// selectNSFAwards filters by amount before it cuts to rows, keeping the rank
// order: an unknown-amount award that ranks first must not take the only row
// once a bound is set, and must keep its row when no bound is set.
func TestSelectNSFAwards(t *testing.T) {
	ranked := []sources.NSFAward{
		{ID: "zero", FundsObligated: "0"},
		{ID: "in", FundsObligated: "75000"},
		{ID: "over", FundsObligated: "150000"},
		{ID: "in2", FundsObligated: "100000"},
	}
	cases := []struct {
		name     string
		rows     int
		min, max int64
		want     []string
	}{
		{"max only, rows 1", 1, 0, 100000, []string{"in"}},
		{"max only, rows 2", 2, 0, 100000, []string{"in", "in2"}},
		{"min only, rows 1", 1, 50000, 0, []string{"in"}},
		{"both bounds, rows 0 keeps all in range", 0, 50000, 100000, []string{"in", "in2"}},
		{"no bounds, rows 1", 1, 0, 0, []string{"zero"}},
		{"no bounds, rows 3", 3, 0, 0, []string{"zero", "in", "over"}},
		{"no bounds, rows 0 keeps all", 0, 0, 0, []string{"zero", "in", "over", "in2"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := []string{}
			for _, a := range selectNSFAwards(ranked, c.rows, c.min, c.max) {
				got = append(got, a.ID)
			}
			if !reflect.DeepEqual(got, c.want) {
				t.Errorf("selectNSFAwards(rows %d, %d, %d) = %v, want %v", c.rows, c.min, c.max, got, c.want)
			}
		})
	}
}

// nsfRoundTrip lets a test answer the NSF API in-process. sources' client has
// no Transport of its own, so it sends through http.DefaultTransport.
type nsfRoundTrip func(*http.Request) (*http.Response, error)

func (f nsfRoundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// nsfZeroOutranksPositive is one short page (so paging stops after it): a
// title match whose amount is unknown ("0") outranks an in-range award that
// matches only in the abstract.
const nsfZeroOutranksPositive = `{"response":{"award":[
{"id":"Z0","title":"Quantum Sensing Network","fundsObligatedAmt":"0","abstractText":"quantum sensing"},
{"id":"P1","title":"Laboratory Instrumentation","fundsObligatedAmt":"75000","abstractText":"a quantum detector"}]}}`

// runNSFFake runs cmdNSF with --json against a fake NSF API that answers every
// request with body, and returns the exit code, the decoded output and the
// query of every request sent.
func runNSFFake(t *testing.T, body string, args ...string) (int, map[string]any, []url.Values) {
	t.Helper()
	var queries []url.Values
	previousTransport := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = previousTransport })
	http.DefaultTransport = nsfRoundTrip(func(req *http.Request) (*http.Response, error) {
		queries = append(queries, req.URL.Query())
		return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header),
			Body: io.NopCloser(strings.NewReader(body)), Request: req}, nil
	})

	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	previousStdout := os.Stdout
	os.Stdout = w
	done := make(chan []byte)
	go func() {
		raw, _ := io.ReadAll(r)
		done <- raw
	}()
	code := cmdNSF(args)
	os.Stdout = previousStdout
	w.Close()
	raw := <-done

	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("decode --json output %q: %v", raw, err)
	}
	return code, out, queries
}

func nsfOutputIDs(t *testing.T, out map[string]any) []string {
	t.Helper()
	ids := []string{}
	awards, _ := out["awards"].([]any)
	for _, a := range awards {
		award, _ := a.(map[string]any)
		id, _ := award["id"].(string)
		ids = append(ids, id)
	}
	return ids
}

// Greptile P1 on #2510: with a bound set, an award of unknown amount must be
// dropped before the cut to --rows. Otherwise a zero-amount title match takes
// the only row, the amount filter removes it afterwards, and the command shows
// nothing although an in-range match was fetched.
func TestNSFCommandDropsUnknownAmountBeforeRowCut(t *testing.T) {
	code, out, queries := runNSFFake(t, nsfZeroOutranksPositive,
		"--max-amount", "100000", "--rows", "1", "--json", "quantum")
	if code != 0 {
		t.Fatalf("exit code = %d, want 0", code)
	}
	if got, want := nsfOutputIDs(t, out), []string{"P1"}; !reflect.DeepEqual(got, want) {
		t.Errorf("awards = %v, want %v (in-range match lost to an unknown-amount award)", got, want)
	}
	if got := out["shown"]; got != float64(1) {
		t.Errorf("shown = %v, want 1", got)
	}
	// The pool is fetched as before: one request, the bound sent to the API.
	if len(queries) != 1 || queries[0].Get("fundsObligatedAmtTo") != "100000" {
		t.Errorf("requests = %v, want one with fundsObligatedAmtTo=100000", queries)
	}
	// The relevance counts still describe the fetched pool, not the rows.
	if rel, _ := out["relevance"].(map[string]any); rel["matched"] != float64(2) {
		t.Errorf("relevance.matched = %v, want 2", rel["matched"])
	}
}

// Without a bound nothing is filtered: the unknown-amount award keeps its rank,
// so --rows 1 shows it, exactly as before the fix.
func TestNSFCommandKeepsUnknownAmountWithoutBounds(t *testing.T) {
	for _, c := range []struct {
		rows string
		want []string
	}{
		{"1", []string{"Z0"}},
		{"2", []string{"Z0", "P1"}},
	} {
		code, out, queries := runNSFFake(t, nsfZeroOutranksPositive, "--rows", c.rows, "--json", "quantum")
		if code != 0 {
			t.Fatalf("rows %s: exit code = %d, want 0", c.rows, code)
		}
		if got := nsfOutputIDs(t, out); !reflect.DeepEqual(got, c.want) {
			t.Errorf("rows %s: awards = %v, want %v", c.rows, got, c.want)
		}
		if len(queries) != 1 || queries[0].Has("fundsObligatedAmtTo") || queries[0].Has("fundsObligatedAmtFrom") {
			t.Errorf("rows %s: requests = %v, want one with no amount parameter", c.rows, queries)
		}
	}
}
