// Copyright 2026 github-actionsbot and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/flow/internal/flowrpc"
)

// Pricing math for the credit commands (credits runway, queue estimate,
// reconcile, spend). Everything here is pure: callers fetch the catalog
// (HTrJv), entitlements (yBhWQ) and balance (nzlxg) and pass them in.
//
// Prices come from the catalog's per-variant cost_by_tier map. Flow's
// per-second and "2x for seconds 11-15" rules are already folded into each
// variant's price (macaron_cookie_t2v_12s costs 42, not 12*3), so the math
// here never multiplies by seconds. The account's plan tier is not readable,
// so the default is the most expensive tier a variant is offered on: a
// conservative estimate that output labels as an assumption.

// tierMax is the --tier value meaning "most expensive offered tier".
const tierMax = "max"

// tierAssumptionNote is printed whenever the default tier is used.
const tierAssumptionNote = "your plan tier is not readable from Flow, so prices use the most expensive tier each variant is offered on (a conservative estimate); pass --tier 1, 2 or 3 to price one tier"

// normalizeTier validates a --tier value. "" and "max" mean the default.
func normalizeTier(t string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(t)) {
	case "", tierMax:
		return tierMax, nil
	case "1", "2", "3":
		return strings.TrimSpace(t), nil
	}
	return "", fmt.Errorf("--tier must be 1, 2, 3 or max (got %q)", t)
}

// variantCost returns a variant's price on tier. With tier "max" it returns
// the highest offered price and the tier it came from. ok is false when the
// variant is not offered on that tier (or on any tier).
func variantCost(v flowrpc.Variant, tier string) (cost int, tierUsed string, ok bool) {
	if tier != tierMax {
		c, found := v.CostByTier[tier]
		return c, tier, found
	}
	best := -1
	for t, c := range v.CostByTier {
		if c > best || (c == best && t > tierUsed) {
			best, tierUsed = c, t
		}
	}
	if best < 0 {
		return 0, "", false
	}
	return best, tierUsed, true
}

// clipsAffordable is how many generations of cost fit in balance. A free
// variant (cost 0) is reported as -1: unlimited by credits.
func clipsAffordable(balance, cost int) int {
	if cost <= 0 {
		return -1
	}
	if balance <= 0 {
		return 0
	}
	return balance / cost
}

// normName folds a model name or key for matching: lower case, letters and
// digits only ("🍌 Nano Banana 3" -> "nanobanana3", "veo_3_1_lite" -> "veo31lite").
func normName(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// priceCatalog indexes a model catalog for lookups.
type priceCatalog struct {
	Models    []flowrpc.Model
	byVariant map[string]int // variant key -> model index
}

func newPriceCatalog(models []flowrpc.Model) *priceCatalog {
	c := &priceCatalog{Models: models, byVariant: map[string]int{}}
	for i, m := range models {
		for _, v := range m.Variants {
			if v.Key != "" {
				c.byVariant[v.Key] = i
			}
		}
	}
	return c
}

// variant looks a variant up by its exact key.
func (c *priceCatalog) variant(key string) (*flowrpc.Model, *flowrpc.Variant, bool) {
	if c == nil {
		return nil, nil, false
	}
	i, ok := c.byVariant[key]
	if !ok {
		return nil, nil, false
	}
	m := &c.Models[i]
	for j := range m.Variants {
		if m.Variants[j].Key == key {
			return m, &m.Variants[j], true
		}
	}
	return nil, nil, false
}

// findModels returns the families matching a name or family key: exact
// (normalized) matches first; otherwise every family whose name or key
// contains the input.
func (c *priceCatalog) findModels(name string) []*flowrpc.Model {
	want := normName(name)
	if c == nil || want == "" {
		return nil
	}
	var exact, partial []*flowrpc.Model
	for i := range c.Models {
		m := &c.Models[i]
		n, f := normName(m.Name), normName(m.Family)
		switch {
		case n == want || f == want:
			exact = append(exact, m)
		case strings.Contains(n, want) || strings.Contains(f, want):
			partial = append(partial, m)
		}
	}
	if len(exact) > 0 {
		return exact
	}
	return partial
}

// Resolution statuses.
const (
	resResolved           = "resolved"
	resUnknownModel       = "unknown_model"
	resAmbiguousModel     = "ambiguous_model"
	resAmbiguousVariant   = "ambiguous_variant"
	resDurationNotOffered = "duration_not_offered"
	resNotOnTier          = "not_offered_on_tier"
)

// variantResolution is the outcome of mapping a queue item's model and
// duration to one billable variant.
type variantResolution struct {
	Status     string
	Model      *flowrpc.Model
	Variant    *flowrpc.Variant
	UnitCost   int
	TierUsed   string
	Candidates []string // variant keys or family names when not resolved
	CostMin    int
	CostMax    int
	Durations  []int // offered durations when the asked one is missing
	Note       string
}

// resolveVariant maps (model, duration, kind) to a variant priced on tier.
// model may be an exact variant key, a family key or a display name.
// A family is narrowed by duration, then to text-to-video variants (queue
// items are text prompts), then accepted when every remaining candidate has
// the same price; different prices (720p vs 360p) are ambiguous, never
// guessed.
func (c *priceCatalog) resolveVariant(model string, durationSec int, tier string) variantResolution {
	model = strings.TrimSpace(model)
	if m, v, ok := c.variant(model); ok {
		r := variantResolution{Model: m, Variant: v}
		cost, used, offered := variantCost(*v, tier)
		if !offered {
			r.Status = resNotOnTier
			r.Note = fmt.Sprintf("%s is not offered on tier %s (offered on tiers %s)", v.Key, tier, strings.Join(offeredTiers(*v), ", "))
			return r
		}
		r.Status, r.UnitCost, r.TierUsed = resResolved, cost, used
		if durationSec > 0 && v.DurationSec > 0 && durationSec != v.DurationSec {
			r.Note = fmt.Sprintf("item asks for %ds but %s is a %ds variant; priced as %ds", durationSec, v.Key, v.DurationSec, v.DurationSec)
		}
		return r
	}
	models := c.findModels(model)
	switch len(models) {
	case 0:
		return variantResolution{Status: resUnknownModel, Note: fmt.Sprintf("model %q is not in the live catalog (neither a variant key, family key nor model name)", model)}
	case 1:
	default:
		r := variantResolution{Status: resAmbiguousModel}
		for _, m := range models {
			r.Candidates = append(r.Candidates, fmt.Sprintf("%s (%s)", m.Name, m.Family))
		}
		r.Note = fmt.Sprintf("model %q matches %d catalog families; use a family key or variant key", model, len(models))
		return r
	}
	m := models[0]
	cands := make([]*flowrpc.Variant, 0, len(m.Variants))
	hasDurations := false
	for i := range m.Variants {
		if m.Variants[i].DurationSec > 0 {
			hasDurations = true
		}
	}
	for i := range m.Variants {
		v := &m.Variants[i]
		if durationSec > 0 && hasDurations && v.DurationSec != durationSec {
			continue
		}
		cands = append(cands, v)
	}
	if len(cands) == 0 {
		return variantResolution{Status: resDurationNotOffered, Model: m, Durations: offeredDurations(m),
			Note: fmt.Sprintf("%s does not offer %ds (offered: %s)", m.Name, durationSec, joinInts(offeredDurations(m), "s, ")+"s")}
	}
	if len(cands) > 1 {
		var t2v []*flowrpc.Variant
		for _, v := range cands {
			if strings.Contains(v.Key, "t2v") {
				t2v = append(t2v, v)
			}
		}
		if len(t2v) > 0 {
			cands = t2v
		}
	}
	type priced struct {
		v    *flowrpc.Variant
		cost int
		tier string
	}
	var ps []priced
	for _, v := range cands {
		if cost, used, ok := variantCost(*v, tier); ok {
			ps = append(ps, priced{v, cost, used})
		}
	}
	if len(ps) == 0 {
		keys := make([]string, 0, len(cands))
		for _, v := range cands {
			keys = append(keys, v.Key)
		}
		return variantResolution{Status: resNotOnTier, Model: m, Candidates: keys,
			Note: fmt.Sprintf("no %s variant for this duration is offered on tier %s", m.Name, tier)}
	}
	r := variantResolution{Model: m, CostMin: ps[0].cost, CostMax: ps[0].cost}
	for _, p := range ps {
		if p.cost < r.CostMin {
			r.CostMin = p.cost
		}
		if p.cost > r.CostMax {
			r.CostMax = p.cost
		}
	}
	if r.CostMin != r.CostMax {
		r.Status = resAmbiguousVariant
		sort.SliceStable(ps, func(i, j int) bool { return ps[i].cost > ps[j].cost })
		for _, p := range ps {
			r.Candidates = append(r.Candidates, fmt.Sprintf("%s (%d)", p.v.Key, p.cost))
		}
		r.Note = fmt.Sprintf("%s has %d variants for this item at different prices (%d-%d credits); set model to one of: %s", m.Name, len(ps), r.CostMin, r.CostMax, strings.Join(r.Candidates, ", "))
		return r
	}
	r.Status, r.Variant, r.UnitCost, r.TierUsed = resResolved, ps[0].v, ps[0].cost, ps[0].tier
	if len(ps) > 1 {
		r.Note = fmt.Sprintf("priced as %s; %d equivalent variants share this price", ps[0].v.Key, len(ps))
	}
	return r
}

func offeredTiers(v flowrpc.Variant) []string {
	out := make([]string, 0, len(v.CostByTier))
	for t := range v.CostByTier {
		out = append(out, t)
	}
	sort.Strings(out)
	if len(out) == 0 {
		return []string{"none"}
	}
	return out
}

func offeredDurations(m *flowrpc.Model) []int {
	seen := map[int]bool{}
	out := []int{}
	for _, v := range m.Variants {
		if v.DurationSec > 0 && !seen[v.DurationSec] {
			seen[v.DurationSec] = true
			out = append(out, v.DurationSec)
		}
	}
	sort.Ints(out)
	return out
}

func joinInts(xs []int, sep string) string {
	s := make([]string, len(xs))
	for i, x := range xs {
		s[i] = strconv.Itoa(x)
	}
	return strings.Join(s, sep)
}

// retirementState classifies a model's retirement date relative to now:
// "retired" (date reached), "retiring_soon" (within soon), or "".
func retirementState(m *flowrpc.Model, now time.Time, soon time.Duration) string {
	if m == nil || m.RetiresOn == "" {
		return ""
	}
	d, err := time.Parse("2006-01-02", m.RetiresOn)
	if err != nil {
		return ""
	}
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	switch {
	case !d.After(today):
		return "retired"
	case d.Sub(today) <= soon:
		return "retiring_soon"
	}
	return ""
}

// entitlementSet is the yBhWQ reply as family -> enabled. known is false
// when the entitlement read failed, so callers say "unknown", not "no".
type entitlementSet struct {
	known   bool
	enabled map[string]bool
}

func newEntitlementSet(rows []entitlementRow) entitlementSet {
	e := entitlementSet{known: true, enabled: map[string]bool{}}
	for _, r := range rows {
		e.enabled[r.Feature] = r.Enabled
	}
	return e
}

type entitlementRow struct {
	Feature string `json:"feature"`
	Enabled bool   `json:"enabled"`
}

// entitled answers for a model family: "yes", "no" or "unknown".
func (e entitlementSet) entitled(m *flowrpc.Model) string {
	if m == nil || !e.known {
		return "unknown"
	}
	if e.enabled[m.Family] {
		return "yes"
	}
	return "no"
}

// ---- credits runway ----

// runwayRow is one price point of one model: variants of the same family,
// duration and price are folded together (t2v/i2v/r2v usually share a price).
type runwayRow struct {
	Model       string   `json:"model"`
	Family      string   `json:"family"`
	Kind        string   `json:"kind"`
	DurationSec int      `json:"duration_s,omitempty"`
	Resolution  string   `json:"resolution,omitempty"`
	Cost        int      `json:"cost"`
	Tier        string   `json:"tier"`
	Clips       int      `json:"clips"`
	Affordable  bool     `json:"affordable"` // false when the balance buys no clip at this price
	Seconds     int      `json:"seconds,omitempty"`
	Leftover    int      `json:"leftover_credits"`
	Entitled    string   `json:"entitled"`
	Available   bool     `json:"available"`
	RetiresOn   string   `json:"retires_on,omitempty"`
	Variants    []string `json:"variants"`
}

// runwayOptions filters buildRunway.
type runwayOptions struct {
	Tier        string
	All         bool   // include unavailable and not-entitled families
	ModelFilter string // substring of name or family
}

// isUpscaler reports whether a catalog entry is an upscale step (the "2K"
// image upsample, the Veo upsamplers) rather than a generation model. The
// catalog lists them beside the models, but a free upscale is not a model the
// balance or the daily image quota "buys", so runway leaves them out of
// free_models.
func isUpscaler(m *flowrpc.Model) bool {
	for _, s := range []string{m.Family, m.Name} {
		s = strings.ToLower(s)
		if strings.Contains(s, "upsampl") || strings.Contains(s, "upscal") {
			return true
		}
	}
	return false
}

// buildRunway prices every paid variant the account can use against balance.
// It returns the rows plus the names of usable families that cost nothing
// (images draw on a daily image quota instead of credits).
func buildRunway(balance int, models []flowrpc.Model, ent entitlementSet, opts runwayOptions) (rows []runwayRow, free []string) {
	rows = make([]runwayRow, 0)
	free = make([]string, 0)
	filter := normName(opts.ModelFilter)
	for i := range models {
		m := &models[i]
		if filter != "" && !strings.Contains(normName(m.Name), filter) && !strings.Contains(normName(m.Family), filter) {
			continue
		}
		entitled := ent.entitled(m)
		if !opts.All && (!m.Available || entitled == "no") {
			continue
		}
		type key struct {
			dur, cost int
			res       string
		}
		groups := map[key]*runwayRow{}
		var order []key
		paid := false
		for _, v := range m.Variants {
			cost, used, ok := variantCost(v, opts.Tier)
			if !ok {
				continue
			}
			if cost <= 0 {
				continue
			}
			paid = true
			res := ""
			if strings.Contains(v.Key, "_360p") {
				res = "360p"
			}
			k := key{v.DurationSec, cost, res}
			g, exists := groups[k]
			if !exists {
				clips := clipsAffordable(balance, cost)
				g = &runwayRow{
					Model: m.Name, Family: m.Family, Kind: m.Kind, DurationSec: v.DurationSec,
					Resolution: res, Cost: cost, Tier: used, Clips: clips, Affordable: clips > 0,
					Seconds: clips * v.DurationSec, Leftover: balance - clips*cost,
					Entitled: entitled, Available: m.Available, RetiresOn: m.RetiresOn,
				}
				if balance <= 0 {
					g.Leftover = 0
				}
				groups[k] = g
				order = append(order, k)
			}
			g.Variants = append(g.Variants, v.Key)
		}
		for _, k := range order {
			rows = append(rows, *groups[k])
		}
		if !paid && len(m.Variants) > 0 && m.Available && entitled != "no" && !isUpscaler(m) {
			free = append(free, m.Name)
		}
	}
	sort.SliceStable(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		if a.Model != b.Model {
			return a.Model < b.Model
		}
		if a.Resolution != b.Resolution {
			return a.Resolution < b.Resolution
		}
		if a.DurationSec != b.DurationSec {
			return a.DurationSec < b.DurationSec
		}
		return a.Cost < b.Cost
	})
	sort.Strings(free)
	return rows, free
}

// ---- queue estimate ----

// estimateFinding is one problem with a queue item.
type estimateFinding struct {
	Code     string `json:"code"`
	Severity string `json:"severity"` // error: will not work as planned; warning: works but check it
	Message  string `json:"message"`
}

// estimateItem is one priced queue item.
type estimateItem struct {
	ID          string            `json:"id"`
	Model       string            `json:"model"`
	Variant     string            `json:"variant,omitempty"`
	Family      string            `json:"family,omitempty"`
	DurationSec int               `json:"duration_s,omitempty"`
	Count       int               `json:"count"`
	UnitCost    *int              `json:"unit_cost"`
	Cost        *int              `json:"cost"`
	Tier        string            `json:"tier,omitempty"`
	CostRange   []int             `json:"cost_range,omitempty"`
	Candidates  []string          `json:"candidates,omitempty"`
	Running     int               `json:"running_total"`
	OverBudget  bool              `json:"over_budget"`
	Valid       bool              `json:"valid"`
	Findings    []estimateFinding `json:"findings"`
}

// estimateSummary is the queue-level total.
type estimateSummary struct {
	Balance         int `json:"balance"`
	TotalCredits    int `json:"total_credits"`
	TotalUpperBound int `json:"total_credits_upper_bound"`
	UnpricedItems   int `json:"unpriced_items"`
	RemainingAfter  int `json:"remaining_after"`
	// Affordable is null (unknown) when any item could not be priced and
	// the priced items alone still fit: the unpriced ones may not.
	Affordable        *bool    `json:"affordable"`
	AffordableUpper   *bool    `json:"affordable_at_upper_bound"`
	AffordableReason  string   `json:"affordable_reason"`
	ItemsOverBudget   []string `json:"items_over_budget"`
	InvalidItems      int      `json:"invalid_items"`
	ItemsWithWarnings int      `json:"items_with_warnings"`
}

// estimateQueue prices items (already filtered to the ones being planned)
// in file order against balance. Unresolvable items are listed with findings
// and left out of total_credits; their highest candidate price counts toward
// total_credits_upper_bound.
func estimateQueue(items []QueueItem, cat *priceCatalog, ent entitlementSet, balance int, tier string, now time.Time) ([]estimateItem, estimateSummary) {
	out := make([]estimateItem, 0, len(items))
	sum := estimateSummary{Balance: balance, ItemsOverBudget: make([]string, 0)}
	running := 0
	unboundedItems := 0 // unpriced with no candidate price range either
	for _, it := range items {
		count := it.Count
		if count <= 0 {
			count = 1
		}
		e := estimateItem{ID: it.ID, Model: it.Model, DurationSec: it.DurationSec, Count: count, Findings: make([]estimateFinding, 0), Valid: true}
		add := func(code, sev, msg string) {
			e.Findings = append(e.Findings, estimateFinding{code, sev, msg})
			if sev == "error" {
				e.Valid = false
			}
		}
		if strings.TrimSpace(it.Model) == "" {
			add(resUnknownModel, "error", "item has no model")
			sum.UnpricedItems++
			unboundedItems++ // no price and no candidate range: the upper bound is unknown
			e.Running = running
			sum.InvalidItems++
			out = append(out, e)
			continue
		}
		r := cat.resolveVariant(it.Model, it.DurationSec, tier)
		if r.Model != nil {
			e.Family = r.Model.Family
		}
		switch r.Status {
		case resResolved:
			unit, cost := r.UnitCost, r.UnitCost*count
			e.Variant, e.UnitCost, e.Cost, e.Tier = r.Variant.Key, &unit, &cost, r.TierUsed
			if r.Note != "" {
				sev := "info"
				code := "priced_as"
				if strings.Contains(r.Note, "asks for") {
					sev, code = "warning", "duration_mismatch"
				}
				add(code, sev, r.Note)
			}
		default:
			add(r.Status, "error", r.Note)
			e.Candidates = r.Candidates
			if r.Status == resAmbiguousVariant {
				e.CostRange = []int{r.CostMin * count, r.CostMax * count}
			}
			if r.Status == resDurationNotOffered {
				e.Candidates = nil
			}
		}
		if m := r.Model; m != nil {
			switch retirementState(m, now, 7*24*time.Hour) {
			case "retired":
				add("retired", "error", fmt.Sprintf("%s retired on %s", m.Name, m.RetiresOn))
			case "retiring_soon":
				add("retiring_soon", "warning", fmt.Sprintf("%s retires on %s; hand this item off before then", m.Name, m.RetiresOn))
			}
			if !m.Available {
				add("unavailable", "error", fmt.Sprintf("the catalog marks %s as not available", m.Name))
			}
			switch ent.entitled(m) {
			case "no":
				add("not_entitled", "error", fmt.Sprintf("your plan's entitlements do not include %s (%s)", m.Name, m.Family))
			case "unknown":
				add("entitlement_unknown", "warning", "plan entitlements could not be read; access to this model is unchecked")
			}
			if it.Kind != "" && m.Kind != "" && !strings.EqualFold(it.Kind, m.Kind) {
				add("kind_mismatch", "warning", fmt.Sprintf("item kind is %s but %s makes %s", it.Kind, m.Name, m.Kind))
			}
		}
		if e.Cost != nil {
			running += *e.Cost
			sum.TotalCredits += *e.Cost
			sum.TotalUpperBound += *e.Cost
		} else {
			sum.UnpricedItems++
			if len(e.CostRange) == 2 {
				sum.TotalUpperBound += e.CostRange[1]
			} else {
				unboundedItems++
			}
		}
		e.Running = running
		if e.Cost != nil && running > balance {
			e.OverBudget = true
			sum.ItemsOverBudget = append(sum.ItemsOverBudget, e.ID)
			add("over_budget", "warning", fmt.Sprintf("running total %d exceeds the balance of %d", running, balance))
		}
		if !e.Valid {
			sum.InvalidItems++
		} else if hasSeverity(e.Findings, "warning") {
			sum.ItemsWithWarnings++
		}
		out = append(out, e)
	}
	sum.RemainingAfter = balance - sum.TotalCredits
	sum.Affordable, sum.AffordableUpper, sum.AffordableReason = affordability(sum, unboundedItems)
	return out, sum
}

// affordability answers "does the queue fit the balance?" without ever
// saying yes while an item is unpriced: then it is unknown (nil) unless the
// priced items alone already exceed the balance (a definite no).
func affordability(sum estimateSummary, unbounded int) (fits, fitsUpper *bool, reason string) {
	yes, no := true, false
	over := sum.TotalCredits > sum.Balance
	switch {
	case over:
		fits, reason = &no, fmt.Sprintf("priced items alone need %d credits, more than the balance of %d", sum.TotalCredits, sum.Balance)
	case sum.UnpricedItems > 0:
		reason = fmt.Sprintf("unknown: %d item(s) could not be priced (unknown model, duration not offered, or not offered on this tier), so the total is incomplete", sum.UnpricedItems)
	default:
		fits, reason = &yes, fmt.Sprintf("%d credits fit the balance of %d", sum.TotalCredits, sum.Balance)
	}
	switch {
	case sum.TotalUpperBound > sum.Balance:
		fitsUpper = &no
	case unbounded > 0:
		// an unpriced item with no candidate price: the upper bound is unknown
	default:
		fitsUpper = &yes
	}
	return fits, fitsUpper, reason
}

func hasSeverity(fs []estimateFinding, sev string) bool {
	for _, f := range fs {
		if f.Severity == sev {
			return true
		}
	}
	return false
}

// mediaCost prices one generation record by its model (variant) key.
// Records without a model (images) cost nothing in credits.
func mediaCost(cat *priceCatalog, model, kind, tier string) (cost int, priced bool) {
	if model == "" {
		if kind == "image" {
			return 0, true
		}
		return 0, false
	}
	_, v, ok := cat.variant(model)
	if !ok {
		return 0, false
	}
	c, _, ok := variantCost(*v, tier)
	return c, ok
}
