// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mvanhorn/printing-press-library/library/health/who-gho/internal/client"
	"github.com/mvanhorn/printing-press-library/library/health/who-gho/internal/cliutil/testenv"
	"github.com/mvanhorn/printing-press-library/library/health/who-gho/internal/config"
)

// Changes of 0.004 and 0.001 both round to 0.00; ordering must still use the
// unrounded values so the true biggest mover wins --top.
func TestComputeMoversSortsOnUnroundedChange(t *testing.T) {
	rows := []ghoFact{
		fact("AAA", 2010, "", 10), fact("AAA", 2020, "", 10.001),
		fact("ZZZ", 2010, "", 10), fact("ZZZ", 2020, "", 10.004),
	}
	out := computeMovers(rows, 2010, 2020, 0, false)
	if len(out) != 2 || out[0].Country != "ZZZ" {
		t.Fatalf("by change: want ZZZ first, got %+v", out)
	}
	if out[0].Change != 0 || out[1].Change != 0 {
		t.Fatalf("display values should stay rounded, got %v and %v", out[0].Change, out[1].Change)
	}
	out = computeMovers(rows, 2010, 2020, 0, true)
	if out[0].Country != "ZZZ" {
		t.Fatalf("by pct: want ZZZ first, got %+v", out)
	}
}

func TestComputeSexGapsSortsOnUnroundedGap(t *testing.T) {
	rows := []ghoFact{
		fact("AAA", 2020, "SEX_MLE", 50.001), fact("AAA", 2020, "SEX_FMLE", 50),
		fact("ZZZ", 2020, "SEX_MLE", 50.004), fact("ZZZ", 2020, "SEX_FMLE", 50),
	}
	out, _ := computeSexGaps(rows)
	if len(out) != 2 || out[0].Country != "ZZZ" {
		t.Fatalf("want ZZZ first, got %+v", out)
	}
}

func factPage(n int) string {
	var b strings.Builder
	b.WriteString(`{"value":[`)
	for i := 0; i < n; i++ {
		if i > 0 {
			b.WriteByte(',')
		}
		fmt.Fprintf(&b, `{"SpatialDimType":"COUNTRY","SpatialDim":"C%04d","TimeDim":2020,"NumericValue":1,"Value":"1"}`, i)
	}
	b.WriteString(`]}`)
	return b.String()
}

// When the request that checks for rows past --max-rows fails, describe must
// report partial coverage instead of truncated=false.
func TestScanIndicatorRowsMarksFailedOverflowCheckAsTruncated(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("$skip") != "" {
			http.Error(w, `{"error":"bad request"}`, http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, factPage(ghoMaxTop))
	}))
	defer srv.Close()
	c := client.New(&config.Config{BaseURL: srv.URL}, 5*time.Second, 0)
	c.NoCache = true
	rows, truncated, unconfirmed, err := scanIndicatorRows(context.Background(), c, "TEST_1", ghoMaxTop)
	if err != nil {
		t.Fatalf("scan error: %v", err)
	}
	if len(rows) != ghoMaxTop || !truncated || unconfirmed == nil {
		t.Fatalf("rows=%d truncated=%v unconfirmed=%v; want %d, true, non-nil", len(rows), truncated, unconfirmed, ghoMaxTop)
	}
}

func TestScanIndicatorRowsCompleteTableNotTruncated(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Query().Get("$skip") != "" {
			fmt.Fprint(w, `{"value":[]}`)
			return
		}
		fmt.Fprint(w, factPage(ghoMaxTop))
	}))
	defer srv.Close()
	c := client.New(&config.Config{BaseURL: srv.URL}, 5*time.Second, 0)
	c.NoCache = true
	_, truncated, unconfirmed, err := scanIndicatorRows(context.Background(), c, "TEST_1", ghoMaxTop)
	if err != nil || truncated || unconfirmed != nil {
		t.Fatalf("truncated=%v unconfirmed=%v err=%v; want false, nil, nil", truncated, unconfirmed, err)
	}
}

// facts --sex on an indicator without a sex split must return the same usage
// error as rank/compare, not an empty result.
func TestFactsSexOnUnsplitIndicatorIsUsageError(t *testing.T) {
	testenv.Isolate(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.Contains(r.URL.Query().Get("$filter"), "SEX") {
			fmt.Fprint(w, `{"value":[]}`)
			return
		}
		fmt.Fprint(w, `{"value":[{"SpatialDimType":"COUNTRY","SpatialDim":"USA","TimeDim":2020,"Dim1Type":"AGEGROUP","Dim1":"AGE15","NumericValue":1,"Value":"1"}]}`)
	}))
	defer srv.Close()
	t.Setenv("WHO_GHO_BASE_URL", srv.URL)
	cmd := RootCmd()
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs([]string{"facts", "TEST_1", "--sex", "female", "--no-cache", "--json"})
	err := cmd.Execute()
	var ce *cliError
	if !errors.As(err, &ce) || ce.code != 2 || !strings.Contains(err.Error(), "not disaggregated by sex") {
		t.Fatalf("want usage error about sex split, got %v\n%s", err, out.String())
	}
}

func TestFactsSexOnSplitIndicatorFilters(t *testing.T) {
	testenv.Isolate(t)
	var sawDim1 bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.Contains(r.URL.Query().Get("$filter"), "Dim1 eq 'SEX_FMLE'") {
			sawDim1 = true
		}
		fmt.Fprint(w, `{"value":[{"SpatialDimType":"COUNTRY","SpatialDim":"USA","TimeDim":2020,"Dim1Type":"SEX","Dim1":"SEX_FMLE","NumericValue":80,"Value":"80"}]}`)
	}))
	defer srv.Close()
	t.Setenv("WHO_GHO_BASE_URL", srv.URL)
	cmd := RootCmd()
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs([]string{"facts", "TEST_1", "--sex", "female", "--no-cache", "--json"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("facts --sex on split indicator: %v\n%s", err, out.String())
	}
	if !sawDim1 || !strings.Contains(out.String(), "SEX_FMLE") {
		t.Fatalf("expected Dim1 filter and SEX_FMLE row, got:\n%s", out.String())
	}
}
