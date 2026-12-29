// Copyright 2026 github-actionsbot and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/flow/internal/flowrpc"
)

// testCatalog mirrors the shape of a live HTrJv reply (made-up subset).
func testCatalog() []flowrpc.Model {
	return []flowrpc.Model{
		{Name: "Omni 1.2 Flash", Family: "macaron_cookie", Kind: "video", Available: true, Variants: []flowrpc.Variant{
			{Key: "macaron_cookie_t2v_8s", DurationSec: 8, CostByTier: map[string]int{"1": 24, "2": 24, "3": 24}},
			{Key: "macaron_cookie_i2v_8s", DurationSec: 8, CostByTier: map[string]int{"1": 24, "2": 24, "3": 24}},
			{Key: "macaron_cookie_t2v_8s_360p", DurationSec: 8, CostByTier: map[string]int{"1": 8, "2": 8, "3": 8}},
			{Key: "macaron_cookie_t2v_15s", DurationSec: 15, CostByTier: map[string]int{"2": 60, "3": 60}},
			{Key: "macaron_cookie_t2v_4s", DurationSec: 4, CostByTier: map[string]int{"1": 12, "2": 12, "3": 12}},
			{Key: "macaron_cookie_r2v_4s", DurationSec: 4, CostByTier: map[string]int{"1": 12, "2": 12, "3": 12}},
		}},
		{Name: "Veo 3.1 - Lite", Family: "veo_3_1_lite", Kind: "video", Available: true, Variants: []flowrpc.Variant{
			{Key: "veo_3_1_t2v_lite", DurationSec: 8, CostByTier: map[string]int{"1": 10, "2": 10, "3": 5}},
			{Key: "veo_3_1_i2v_lite", DurationSec: 8, CostByTier: map[string]int{"1": 10, "2": 10, "3": 5}},
			{Key: "veo_3_1_t2v_lite_4s", DurationSec: 4, CostByTier: map[string]int{"3": 5}},
		}},
		{Name: "Veo 3.1 - Upsampler 4K", Family: "veo_3_1_upsampler_4k", Kind: "video", Available: true, Variants: []flowrpc.Variant{
			{Key: "veo_3_1_upsampler_4k", DurationSec: 60, CostByTier: map[string]int{"3": 50}},
		}},
		{Name: "🍌 Nano Banana 3", Family: "paper_volcano", Kind: "image", Available: true, Variants: []flowrpc.Variant{
			{Key: "BELUGA_THINKING_MED", CostByTier: map[string]int{"1": 0, "2": 0, "3": 0}},
		}},
		{Name: "🍌 Nano Banana Pro", Family: "nano_banana_pro", Kind: "image", Available: false, RetiresOn: "2026-12-22", Variants: []flowrpc.Variant{
			{Key: "GEM_PIX_2", CostByTier: map[string]int{"3": 0}},
		}},
		{Name: "Nano Banana 2 Lite", Family: "harbor_seal", Kind: "image", Available: true, Variants: []flowrpc.Variant{
			{Key: "HARBOR_SEAL", CostByTier: map[string]int{"1": 0}},
		}},
		{Name: "2K", Family: "upsample_2k", Kind: "image", Available: true, Variants: []flowrpc.Variant{
			{Key: "GEM_PIX_2_UPSAMPLE_2K", CostByTier: map[string]int{"1": 0, "2": 0, "3": 0}},
		}},
	}
}

func testEntitlements() entitlementSet {
	return newEntitlementSet([]entitlementRow{
		{Feature: "macaron_cookie", Enabled: true},
		{Feature: "veo_3_1_lite", Enabled: true},
		{Feature: "paper_volcano", Enabled: true},
		{Feature: "harbor_seal", Enabled: true},
		{Feature: "upsample_2k", Enabled: true},
	})
}

var testNow = time.Date(2026, 12, 21, 18, 0, 0, 0, time.UTC)

func TestNormalizeTier(t *testing.T) {
	cases := []struct {
		in, want string
		err      bool
	}{{"", "max", false}, {"max", "max", false}, {"MAX", "max", false}, {"1", "1", false}, {"3", "3", false}, {"4", "", true}, {"pro", "", true}}
	for _, c := range cases {
		got, err := normalizeTier(c.in)
		if (err != nil) != c.err || got != c.want {
			t.Errorf("normalizeTier(%q) = %q, %v; want %q, err=%v", c.in, got, err, c.want, c.err)
		}
	}
}

func TestVariantCost(t *testing.T) {
	v := flowrpc.Variant{Key: "veo_3_1_t2v_lite", CostByTier: map[string]int{"1": 10, "2": 10, "3": 5}}
	cases := []struct {
		tier     string
		cost     int
		tierUsed string
		ok       bool
	}{{"max", 10, "2", true}, {"3", 5, "3", true}, {"1", 10, "1", true}}
	for _, c := range cases {
		cost, used, ok := variantCost(v, c.tier)
		if cost != c.cost || used != c.tierUsed || ok != c.ok {
			t.Errorf("variantCost(tier %s) = %d,%s,%v; want %d,%s,%v", c.tier, cost, used, ok, c.cost, c.tierUsed, c.ok)
		}
	}
	only3 := flowrpc.Variant{Key: "x", CostByTier: map[string]int{"3": 50}}
	if _, _, ok := variantCost(only3, "1"); ok {
		t.Error("variant offered only on tier 3 must not be offered on tier 1")
	}
	if _, _, ok := variantCost(flowrpc.Variant{Key: "y", CostByTier: map[string]int{}}, "max"); ok {
		t.Error("variant with no tiers must not be offered")
	}
}

func TestClipsAffordable(t *testing.T) {
	cases := []struct{ balance, cost, want int }{{50, 24, 2}, {50, 10, 5}, {9, 10, 0}, {0, 10, 0}, {50, 0, -1}}
	for _, c := range cases {
		if got := clipsAffordable(c.balance, c.cost); got != c.want {
			t.Errorf("clipsAffordable(%d,%d) = %d, want %d", c.balance, c.cost, got, c.want)
		}
	}
}

func TestResolveVariant(t *testing.T) {
	cat := newPriceCatalog(testCatalog())
	cases := []struct {
		name, model string
		dur         int
		tier        string
		status      string
		variant     string
		cost        int
		noteHas     string
	}{
		{"exact key", "macaron_cookie_t2v_8s", 8, "max", resResolved, "macaron_cookie_t2v_8s", 24, ""},
		{"exact key duration mismatch", "macaron_cookie_t2v_8s", 6, "max", resResolved, "macaron_cookie_t2v_8s", 24, "asks for 6s"},
		{"family key narrows to t2v", "veo_3_1_lite", 8, "max", resResolved, "veo_3_1_t2v_lite", 10, ""},
		{"family by display name", "Veo 3.1 Lite", 8, "3", resResolved, "veo_3_1_t2v_lite", 5, ""},
		{"same price variants collapse", "macaron_cookie", 4, "max", resResolved, "macaron_cookie_t2v_4s", 12, ""},
		{"720p vs 360p is ambiguous", "macaron_cookie", 8, "max", resAmbiguousVariant, "", 0, "8-24"},
		{"duration not offered", "veo_3_1_lite", 5, "max", resDurationNotOffered, "", 0, "offered: 4s, 8s"},
		{"variant not on tier", "macaron_cookie_t2v_15s", 15, "1", resNotOnTier, "", 0, "tiers 2, 3"},
		{"family not on tier", "veo_3_1_lite", 4, "1", resNotOnTier, "", 0, "tier 1"},
		{"unknown model", "sora_2", 8, "max", resUnknownModel, "", 0, "not in the live catalog"},
		{"ambiguous model name", "lite", 8, "max", resAmbiguousModel, "", 0, "matches 2"},
		{"emoji name match", "nano banana 3", 0, "max", resResolved, "BELUGA_THINKING_MED", 0, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := cat.resolveVariant(c.model, c.dur, c.tier)
			if r.Status != c.status {
				t.Fatalf("status = %s (%s), want %s", r.Status, r.Note, c.status)
			}
			if c.variant != "" && (r.Variant == nil || r.Variant.Key != c.variant) {
				t.Fatalf("variant = %+v, want %s", r.Variant, c.variant)
			}
			if c.status == resResolved && r.UnitCost != c.cost {
				t.Fatalf("cost = %d, want %d", r.UnitCost, c.cost)
			}
			if c.noteHas != "" && !strings.Contains(r.Note, c.noteHas) {
				t.Fatalf("note %q missing %q", r.Note, c.noteHas)
			}
		})
	}
	amb := cat.resolveVariant("macaron_cookie", 8, "max")
	if amb.CostMin != 8 || amb.CostMax != 24 || len(amb.Candidates) != 2 {
		t.Fatalf("ambiguous candidates = %v range %d-%d, want 2 candidates 8-24", amb.Candidates, amb.CostMin, amb.CostMax)
	}
}

func TestRetirementState(t *testing.T) {
	cases := []struct {
		date, want string
	}{{"", ""}, {"2026-12-21", "retired"}, {"2026-12-01", "retired"}, {"2026-12-22", "retiring_soon"}, {"2027-03-01", ""}, {"bogus", ""}}
	for _, c := range cases {
		m := &flowrpc.Model{RetiresOn: c.date}
		if got := retirementState(m, testNow, 7*24*time.Hour); got != c.want {
			t.Errorf("retirementState(%q) = %q, want %q", c.date, got, c.want)
		}
	}
}

func TestBuildRunway(t *testing.T) {
	rows, free := buildRunway(50, testCatalog(), testEntitlements(), runwayOptions{Tier: "max"})
	byKey := map[string]runwayRow{}
	for _, r := range rows {
		if r.Family == "veo_3_1_upsampler_4k" {
			t.Fatalf("not-entitled family listed without --all: %+v", r)
		}
		byKey[r.Variants[0]] = r
	}
	omni8 := byKey["macaron_cookie_t2v_8s"]
	if omni8.Clips != 2 || omni8.Seconds != 16 || omni8.Leftover != 2 || omni8.Cost != 24 {
		t.Fatalf("omni 8s row = %+v, want 2 clips, 16 s, 2 left", omni8)
	}
	if len(omni8.Variants) != 2 {
		t.Fatalf("t2v and i2v at the same price should fold into one row, got %v", omni8.Variants)
	}
	if r := byKey["macaron_cookie_t2v_8s_360p"]; r.Resolution != "360p" || r.Clips != 6 || r.Seconds != 48 {
		t.Fatalf("omni 8s 360p row = %+v, want 6 clips", r)
	}
	if r := byKey["veo_3_1_t2v_lite"]; r.Clips != 5 || r.Tier != "2" {
		t.Fatalf("veo lite row = %+v, want 5 clips at tier 2 (max)", r)
	}
	if strings.Join(free, ",") != "Nano Banana 2 Lite,🍌 Nano Banana 3" {
		t.Fatalf("free models = %v", free)
	}
	// Tier 1 drops variants not offered on it.
	rows1, _ := buildRunway(50, testCatalog(), testEntitlements(), runwayOptions{Tier: "1"})
	for _, r := range rows1 {
		if r.DurationSec == 15 || r.Variants[0] == "veo_3_1_t2v_lite_4s" {
			t.Fatalf("tier 1 runway lists a tier-2/3-only variant: %+v", r)
		}
	}
	// --all includes the not-entitled family, marked.
	all, _ := buildRunway(50, testCatalog(), testEntitlements(), runwayOptions{Tier: "max", All: true})
	found := false
	for _, r := range all {
		if r.Family == "veo_3_1_upsampler_4k" {
			found = r.Entitled == "no" && r.Clips == 1
		}
	}
	if !found {
		t.Fatal("--all should list the upsampler as not entitled with 1 clip")
	}
	// Filter that matches nothing yields empty, not everything.
	none, nfree := buildRunway(50, testCatalog(), testEntitlements(), runwayOptions{Tier: "max", ModelFilter: "sora"})
	if len(none) != 0 || len(nfree) != 0 {
		t.Fatalf("filter sora returned %v %v", none, nfree)
	}
	// Zero balance: zero clips, no negative leftovers.
	zero, _ := buildRunway(0, testCatalog(), testEntitlements(), runwayOptions{Tier: "max"})
	for _, r := range zero {
		if r.Clips != 0 || r.Leftover != 0 {
			t.Fatalf("zero balance row = %+v", r)
		}
	}
}

func TestEstimateQueue(t *testing.T) {
	cat := newPriceCatalog(testCatalog())
	items := []QueueItem{
		{ID: "a", Kind: "video", Model: "macaron_cookie_t2v_8s", DurationSec: 8, Count: 1},
		{ID: "b", Kind: "video", Model: "veo_3_1_lite", DurationSec: 8, Count: 2},
		{ID: "c", Kind: "video", Model: "macaron_cookie", DurationSec: 8, Count: 1},
		{ID: "d", Kind: "image", Model: "Nano Banana Pro", Count: 1},
		{ID: "e", Kind: "video", Model: "veo_3_1_upsampler_4k", DurationSec: 60, Count: 1},
		{ID: "f", Kind: "video", Model: "sora_2", Count: 1},
	}
	out, sum := estimateQueue(items, cat, testEntitlements(), 50, "max", testNow)
	if len(out) != 6 {
		t.Fatalf("got %d items", len(out))
	}
	codes := func(e estimateItem) string {
		var s []string
		for _, f := range e.Findings {
			s = append(s, f.Code)
		}
		return strings.Join(s, ",")
	}
	if *out[0].Cost != 24 || *out[1].Cost != 20 || out[1].Running != 44 {
		t.Fatalf("costs a=%d b=%d running=%d", *out[0].Cost, *out[1].Cost, out[1].Running)
	}
	if out[2].Cost != nil || !strings.Contains(codes(out[2]), resAmbiguousVariant) || out[2].CostRange[1] != 24 {
		t.Fatalf("item c should be ambiguous with upper 24: %+v", out[2])
	}
	if c := codes(out[3]); !strings.Contains(c, "retiring_soon") || !strings.Contains(c, "unavailable") || !strings.Contains(c, "not_entitled") {
		t.Fatalf("item d findings = %s", c)
	}
	if c := codes(out[4]); !strings.Contains(c, "not_entitled") || !strings.Contains(c, "over_budget") {
		t.Fatalf("item e findings = %s", c)
	}
	if out[5].Valid || !strings.Contains(codes(out[5]), resUnknownModel) {
		t.Fatalf("item f = %+v", out[5])
	}
	if sum.TotalCredits != 94 || sum.TotalUpperBound != 118 || sum.UnpricedItems != 2 {
		t.Fatalf("summary = %+v, want total 94, upper 118, 2 unpriced", sum)
	}
	if sum.Affordable == nil || *sum.Affordable || len(sum.ItemsOverBudget) != 1 || sum.ItemsOverBudget[0] != "e" || sum.RemainingAfter != -44 {
		t.Fatalf("budget summary = %+v", sum)
	}
	if sum.InvalidItems != 4 {
		t.Fatalf("invalid items = %d, want 4 (c, d, e, f)", sum.InvalidItems)
	}

	// Entitlements unreadable: warning, not error.
	out2, _ := estimateQueue(items[:1], cat, entitlementSet{}, 50, "max", testNow)
	if !out2[0].Valid || !strings.Contains(codes(out2[0]), "entitlement_unknown") {
		t.Fatalf("unknown entitlements = %+v", out2[0])
	}
	// Empty queue: zero totals, affordable.
	out3, sum3 := estimateQueue(nil, cat, testEntitlements(), 50, "max", testNow)
	if len(out3) != 0 || sum3.TotalCredits != 0 || sum3.Affordable == nil || !*sum3.Affordable || sum3.ItemsOverBudget == nil {
		t.Fatalf("empty queue = %+v %+v", out3, sum3)
	}
}

func TestMediaCost(t *testing.T) {
	cat := newPriceCatalog(testCatalog())
	cases := []struct {
		model, kind, tier string
		cost              int
		priced            bool
	}{
		{"veo_3_1_t2v_lite", "video", "3", 5, true},
		{"veo_3_1_t2v_lite", "video", "max", 10, true},
		{"", "image", "max", 0, true},
		{"", "video", "max", 0, false},
		{"retired_key", "video", "max", 0, false},
	}
	for _, c := range cases {
		cost, ok := mediaCost(cat, c.model, c.kind, c.tier)
		if cost != c.cost || ok != c.priced {
			t.Errorf("mediaCost(%q,%q,%q) = %d,%v want %d,%v", c.model, c.kind, c.tier, cost, ok, c.cost, c.priced)
		}
	}
	if _, ok := mediaCost(nil, "veo_3_1_t2v_lite", "video", "max"); ok {
		t.Error("nil catalog must leave records unpriced")
	}
}

// C6: an unpriced item never lets the queue read as "fits".
func TestEstimateQueueUnpricedIsNeverAffordable(t *testing.T) {
	cat := newPriceCatalog(testCatalog())
	items := []QueueItem{
		{ID: "a", Kind: "video", Model: "macaron_cookie_t2v_8s", DurationSec: 8, Count: 1},
		{ID: "b", Kind: "video", Model: "sora_2", Count: 1},
	}
	_, sum := estimateQueue(items, cat, testEntitlements(), 1000, "max", testNow)
	if sum.Affordable != nil || sum.AffordableUpper != nil || !strings.Contains(sum.AffordableReason, "could not be priced") {
		t.Fatalf("unpriced queue = affordable %v upper %v reason %q, want unknown", sum.Affordable, sum.AffordableUpper, sum.AffordableReason)
	}
	b, _ := json.Marshal(sum)
	if !strings.Contains(string(b), `"affordable":null`) {
		t.Fatalf("JSON must say affordable null: %s", b)
	}
	// Priced items alone over the balance: a definite no even with unpriced items.
	_, sum = estimateQueue(items, cat, testEntitlements(), 10, "max", testNow)
	if sum.Affordable == nil || *sum.Affordable {
		t.Fatalf("over budget = %v, want false", sum.Affordable)
	}
}

// L1: an item with no model has no price and no range, so the upper bound
// is unknown: affordable_at_upper_bound must be null, not true.
func TestEstimateQueueEmptyModelLeavesUpperBoundUnknown(t *testing.T) {
	cat := newPriceCatalog(testCatalog())
	items := []QueueItem{
		{ID: "a", Kind: "video", Model: "macaron_cookie_t2v_8s", DurationSec: 8, Count: 1},
		{ID: "b", Kind: "video", Model: "", Count: 1},
	}
	_, sum := estimateQueue(items, cat, testEntitlements(), 1000, "max", testNow)
	if sum.AffordableUpper != nil {
		t.Fatalf("affordable_at_upper_bound = %v, want null with a model-less item", *sum.AffordableUpper)
	}
	b, _ := json.Marshal(sum)
	if !strings.Contains(string(b), `"affordable_at_upper_bound":null`) {
		t.Fatalf("JSON must say affordable_at_upper_bound null: %s", b)
	}
	// Round 3: the model-less item is counted invalid and carries the
	// running total so far.
	out, sum := estimateQueue(items, cat, testEntitlements(), 1000, "max", testNow)
	if sum.InvalidItems != 1 || out[1].Valid || out[0].Cost == nil || out[1].Running != *out[0].Cost || out[1].Running == 0 {
		t.Fatalf("invalid_items %d, item b valid %v running %d (item a cost %v)", sum.InvalidItems, out[1].Valid, out[1].Running, out[0].Cost)
	}
}
