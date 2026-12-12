// Copyright 2026 Josselin and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live
// pp:client-call

package cli

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/commerce/asin/internal/client"
)

// targetRule is --target-rule: pN[:Dd] (N-th percentile of D days, default
// 90) or -X% (X% under the latest price).
type targetRule struct {
	Raw        string
	Percentile float64
	Days       int
	DiscountPc float64
}

var (
	pctRulePattern  = regexp.MustCompile(`^p(\d{1,2}(?:\.\d+)?)(?::(\d{1,3})d?)?$`)
	discRulePattern = regexp.MustCompile(`^-(\d{1,2}(?:\.\d+)?)%$`)
)

func parseTargetRule(s string) (*targetRule, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "" {
		return nil, nil
	}
	if m := pctRulePattern.FindStringSubmatch(s); m != nil {
		p, _ := strconv.ParseFloat(m[1], 64)
		d := 90
		if m[2] != "" {
			d, _ = strconv.Atoi(m[2])
		}
		if p <= 0 || p >= 100 || d < 1 || d > 730 {
			return nil, usageErr(fmt.Errorf("invalid --target-rule %q: percentile 1-99 and 1-730 days, such as p10:90d", s))
		}
		return &targetRule{Raw: s, Percentile: p, Days: d}, nil
	}
	if m := discRulePattern.FindStringSubmatch(s); m != nil {
		x, _ := strconv.ParseFloat(m[1], 64)
		if x <= 0 || x >= 100 {
			return nil, usageErr(fmt.Errorf("invalid --target-rule %q: the discount is 1-99%%, such as -10%%", s))
		}
		return &targetRule{Raw: s, DiscountPc: x, Days: 30}, nil
	}
	return nil, usageErr(fmt.Errorf("invalid --target-rule %q: use pN:Dd (such as p10:90d, the 10th percentile of 90 days) or -X%% (such as -10%%)", s))
}

// apply computes a target from a history answer; nil when it has no prices.
func (r *targetRule) apply(h historyDoc) *float64 {
	since := time.Now().AddDate(0, 0, -r.Days)
	prices := pricesSince(h.History, since)
	if r.DiscountPc > 0 {
		last, _ := h.lastKnownPrice()
		if last == nil {
			return nil
		}
		return f64(round2(*last * (1 - r.DiscountPc/100)))
	}
	if len(prices) == 0 {
		return nil
	}
	return f64(round2(quantile(prices, r.Percentile/100)))
}

// ruleTarget reads the free history of a product and applies the rule.
func ruleTarget(ctx context.Context, c *client.Client, r *targetRule, asin, market string) (*float64, error) {
	raw, err := c.Get(ctx, "/history", map[string]string{"asin": asin, "marketplace": market, "days": strconv.Itoa(r.Days)})
	if err != nil {
		return nil, err
	}
	var h historyDoc
	if err := json.Unmarshal(raw, &h); err != nil {
		return nil, fmt.Errorf("reading the history answer: %w", err)
	}
	return r.apply(h), nil
}

// readProductInputs collects references from args, "-" (stdin) and --file.
// Blank lines and lines starting with # are skipped; commas and whitespace
// separate references.
func readProductInputs(cmd *cobra.Command, args []string, file string) ([]string, error) {
	var out []string
	add := func(r io.Reader, name string) error {
		sc := bufio.NewScanner(io.LimitReader(r, 8<<20))
		sc.Buffer(make([]byte, 64*1024), 1<<20)
		for sc.Scan() {
			line := strings.TrimSpace(strings.TrimPrefix(sc.Text(), "\ufeff"))
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			for _, tok := range strings.FieldsFunc(line, func(r rune) bool { return r == ',' || r == ' ' || r == '\t' || r == ';' }) {
				out = append(out, strings.Trim(tok, `"'`))
			}
		}
		if err := sc.Err(); err != nil {
			return usageErr(fmt.Errorf("reading %s: %w", name, err))
		}
		return nil
	}
	for _, a := range args {
		if a == "-" {
			if err := add(cmd.InOrStdin(), "stdin"); err != nil {
				return nil, err
			}
			continue
		}
		out = append(out, strings.TrimSpace(a))
	}
	if file != "" {
		f, err := os.Open(filepath.Clean(file))
		if err != nil {
			return nil, usageErr(fmt.Errorf("opening --file: %w", err))
		}
		defer f.Close()
		if err := add(f, file); err != nil {
			return nil, err
		}
	}
	return out, nil
}

type watchAddItem struct {
	Input       string   `json:"input"`
	ASIN        string   `json:"asin,omitempty"`
	Marketplace string   `json:"marketplace"`
	Status      string   `json:"status"`
	ProductID   string   `json:"product_id,omitempty"`
	TargetPrice *float64 `json:"target_price,omitempty"`
	Error       string   `json:"error,omitempty"`
}

type watchAddView struct {
	Applied             bool           `json:"applied"`
	Items               []watchAddItem `json:"items"`
	New                 int            `json:"new"`
	AlreadyTracked      int            `json:"already_tracked"`
	Duplicates          int            `json:"duplicates"`
	Invalid             int            `json:"invalid"`
	Added               int            `json:"added"`
	Failed              int            `json:"failed"`
	FirstCheckCredits   int            `json:"first_check_credits"`
	MonthlyCreditsAdded float64        `json:"monthly_credits_added"`
	IntervalMinutes     int            `json:"interval_minutes"`
	MaxCredits          *int           `json:"max_credits,omitempty"`
	TargetRule          string         `json:"target_rule,omitempty"`
	Note                string         `json:"note,omitempty"`
}

// planWatchAdd classifies inputs against the local watchlist; nothing is
// sent.
func planWatchAdd(inputs []string, market string, tracked []productDoc, interval int) watchAddView {
	v := watchAddView{IntervalMinutes: interval, Items: []watchAddItem{}}
	have := map[string]string{}
	for _, p := range tracked {
		have[strings.ToUpper(p.ASIN)+"|"+p.Marketplace] = p.ProductID
	}
	seen := map[string]bool{}
	for _, in := range inputs {
		ref, err := parseProductRef(in, market)
		it := watchAddItem{Input: in, ASIN: ref.ASIN, Marketplace: ref.Marketplace}
		key := strings.ToUpper(ref.ASIN) + "|" + ref.Marketplace
		if ref.ShortLink {
			key = "short|" + in
		}
		switch {
		case err != nil:
			it.Status, it.Error = "invalid", strings.SplitN(err.Error(), "\n", 2)[0]
			v.Invalid++
		case seen[key]:
			it.Status = "duplicate"
			v.Duplicates++
		case have[key] != "":
			it.Status, it.ProductID = "already_tracked", have[key]
			v.AlreadyTracked++
		default:
			it.Status = "new"
			v.New++
		}
		seen[key] = true
		v.Items = append(v.Items, it)
	}
	v.FirstCheckCredits = v.New
	v.MonthlyCreditsAdded = round2(float64(v.New) * checksPerMonth(interval))
	return v
}

// stopCodes end a bulk run: every later call would fail the same way.
var stopCodes = map[string]bool{"api_limit": true, "insufficient_credits": true, "product_limit": true, "paid_option": true,
	"unauthorized": true, "email_not_verified": true, "rate_limited": true}

func newNovelWatchAddCmd(flags *rootFlags) *cobra.Command {
	var flagMarketplace, flagFile, flagTargetRule string
	var flagTarget float64
	var flagInterval, flagMaxCredits int
	var flagAlertOnDrop, flagApply, flagWait bool

	cmd := &cobra.Command{
		Use:   "add [asin-or-link...]",
		Short: "Add a list of ASINs or Amazon links in one go, skipping ones already tracked, with the credit cost shown first.",
		Long: `Use this command to add many products with dedup and a cost preview. Do NOT
use it for a single plain add; use 'products track' instead.

Takes ASINs, Amazon links and short links (amzn.to, a.co) as arguments, from
--file, or from stdin with "-". Without --apply it only prints the plan: which
inputs are new, already in the local watchlist, duplicated or invalid, and
the credits: 1 per new product for its first check plus its scheduled checks
per month at --interval-minutes. --apply adds the new ones with POST
/products, refusing when the first checks would exceed --max-credits.
--target sets one target price; --target-rule derives each product's target
from its free history: pN:Dd is the N-th percentile of D days (p10:90d), -X%
is X% under the latest price. Already-tracked products are left unchanged; a
bulk run stops at the first credit, quota or plan-limit error.`,
		Example: strings.Trim(`
  asin-pp-cli watch add B09DFCB66S B08N5WRWNW --target-rule p10:90d
  asin-pp-cli watch add --file asins.txt --marketplace de --max-credits 20 --apply
  cat links.txt | asin-pp-cli watch add - --interval-minutes 720 --json`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":         "false",
			"pp:data-source":        "live",
			"pp:preview-happy-path": "true",
			"pp:happy-args":         "product=B09DFCB66S;--target-rule=p10:90d;--max-credits=1",
			"mcp:read-flags":        "file",
			"pp:typed-exit-codes":   "0,2,4,5,7",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && !hasChangedLocalFlags(cmd) && !flags.dryRun {
				return cmd.Help()
			}
			// --dry-run prints the same offline plan as leaving out --apply;
			// with nothing to plan it falls back to the generic preview.
			if flags.dryRun {
				if len(args) == 0 && flagFile == "" {
					return writeDryRun(cmd.OutOrStdout(), flags, "watch add")
				}
				flagApply = false
			}
			market, err := normalizeMarketplace(flagMarketplace)
			if err != nil {
				return err
			}
			if !validInterval(flagInterval) {
				return usageErr(fmt.Errorf("invalid --interval-minutes %d: use 5, 30, 60, 360, 720 or 1440", flagInterval))
			}
			rule, err := parseTargetRule(flagTargetRule)
			if err != nil {
				return err
			}
			hasTarget := cmd.Flags().Changed("target")
			if hasTarget && rule != nil {
				return usageErr(fmt.Errorf("use --target or --target-rule, not both"))
			}
			if hasTarget && flagTarget <= 0 {
				return usageErr(fmt.Errorf("--target must be a positive price"))
			}
			inputs, err := readProductInputs(cmd, args, flagFile)
			if err != nil {
				return err
			}
			if len(inputs) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("give at least one ASIN or Amazon link (arguments, --file, or - for stdin)"))
			}
			var tracked []productDoc
			if db := asStoreIfPresent(cmd.Context()); db != nil {
				if tracked, err = localProducts(cmd.Context(), db); err != nil {
					return fmt.Errorf("reading the local watchlist: %w", err)
				}
			}
			v := planWatchAdd(inputs, market, tracked, flagInterval)
			if rule != nil {
				v.TargetRule = rule.Raw
			}
			if cmd.Flags().Changed("max-credits") {
				v.MaxCredits = &flagMaxCredits
			}
			for i := range v.Items {
				if v.Items[i].Status == "new" && hasTarget {
					v.Items[i].TargetPrice = f64(flagTarget)
				}
			}
			over := v.MaxCredits != nil && v.FirstCheckCredits > *v.MaxCredits
			if !flagApply {
				v.Note = fmt.Sprintf("preview only: %d new product(s), %d credit(s) for first checks and about %.0f a month; add --apply to track them",
					v.New, v.FirstCheckCredits, v.MonthlyCreditsAdded)
				if rule != nil {
					v.Note += "; targets are read from the free history on --apply"
				}
				if over {
					v.Note += fmt.Sprintf("; over --max-credits %d, so --apply would refuse", *v.MaxCredits)
				}
				return printWatchAdd(cmd, flags, v)
			}
			if over {
				_ = printWatchAdd(cmd, flags, v)
				return usageErr(fmt.Errorf("%d new product(s) need %d credit(s) for their first checks, over --max-credits %d; nothing was added", v.New, v.FirstCheckCredits, *v.MaxCredits))
			}
			v.Applied = true
			if v.New == 0 {
				v.Note = "nothing new to add"
				return printWatchAdd(cmd, flags, v)
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx, cancel := workContext(cmd, flags)
			defer cancel()
			var stopErr error
			for i := range v.Items {
				it := &v.Items[i]
				if it.Status != "new" {
					continue
				}
				if stopErr == nil && ctx.Err() != nil {
					stopErr = apiErr(fmt.Errorf("stopped: %w", ctx.Err()))
				}
				if stopErr != nil {
					it.Status = "not_attempted"
					continue
				}
				if rule != nil && it.ASIN != "" {
					t, err := ruleTarget(ctx, c, rule, it.ASIN, it.Marketplace)
					if err != nil {
						if bulkStop(err) {
							stopErr = classifyAPIErrorOnly(err)
							it.Status = "not_attempted"
							continue
						}
						fmt.Fprintf(cmd.ErrOrStderr(), "warning: no target for %s: %v\n", it.ASIN, strings.SplitN(err.Error(), "\n", 2)[0])
					}
					it.TargetPrice = t
				}
				body := map[string]any{"product": it.Input, "marketplace": it.Marketplace, "interval_minutes": flagInterval}
				if it.ASIN != "" {
					body["product"] = it.ASIN
				}
				if it.TargetPrice != nil {
					body["target_price"] = *it.TargetPrice
				}
				if cmd.Flags().Changed("alert-on-drop") {
					body["alert_on_drop"] = flagAlertOnDrop
				}
				if flagWait {
					body["wait"] = true
				}
				raw, status, err := c.Post(ctx, "/products", body)
				if err != nil {
					it.Status, it.Error = "failed", strings.SplitN(err.Error(), "\n", 2)[0]
					v.Failed++
					if bulkStop(err) || ctx.Err() != nil {
						stopErr = classifyAPIErrorOnly(err)
					}
					continue
				}
				var p productDoc
				_ = json.Unmarshal(raw, &p)
				it.ProductID, it.ASIN = p.ProductID, firstNonEmptyStr(p.ASIN, it.ASIN)
				if status == http.StatusOK {
					it.Status = "already_tracked"
					v.AlreadyTracked++
				} else {
					it.Status = "added"
					v.Added++
				}
			}
			var sts []string
			for _, it := range v.Items {
				sts = append(sts, it.Status)
			}
			v.Note = fmt.Sprintf("%d added, %d already tracked, %d failed", v.Added, v.AlreadyTracked, v.Failed)
			if n := countStatus(sts, "not_attempted"); n > 0 {
				v.Note += fmt.Sprintf(", %d not attempted", n)
			}
			if err := printWatchAdd(cmd, flags, v); err != nil {
				return err
			}
			if stopErr != nil {
				return stopErr
			}
			if v.Failed > 0 {
				return apiErr(fmt.Errorf("%d of %d new product(s) could not be added", v.Failed, v.New))
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&flagMarketplace, "marketplace", "com", "Amazon store for bare ASINs: com, co.uk, de, fr, it, es, ca, co.jp, com.br, com.mx or in")
	cmd.Flags().StringVar(&flagFile, "file", "", "Read ASINs and links from this file, one or more per line")
	cmd.Flags().Float64Var(&flagTarget, "target", 0, "Target price for every new product (email at or below it)")
	cmd.Flags().StringVar(&flagTargetRule, "target-rule", "", "Target from history: pN:Dd (N-th percentile of D days, such as p10:90d) or -X% (X% under the latest price)")
	cmd.Flags().IntVar(&flagInterval, "interval-minutes", 1440, "Minutes between checks: 5, 30, 60, 360, 720 or 1440 (faster than daily needs a plan or a pack)")
	cmd.Flags().BoolVar(&flagAlertOnDrop, "alert-on-drop", true, "Email when the price drops or the product is back in stock (sent only when set)")
	cmd.Flags().IntVar(&flagMaxCredits, "max-credits", 0, "Refuse --apply when the first checks would cost more credits than this")
	cmd.Flags().BoolVar(&flagApply, "apply", false, "Add the new products (without it, only the plan is printed)")
	cmd.Flags().BoolVar(&flagWait, "wait", false, "Wait for each first check to finish (up to 45 seconds each)")
	return cmd
}

func printWatchAdd(cmd *cobra.Command, flags *rootFlags, v watchAddView) error {
	if wantsHumanTable(cmd.OutOrStdout(), flags) && !flags.csv && v.Note != "" {
		fmt.Fprintln(cmd.OutOrStdout(), v.Note)
	}
	rows := make([]map[string]any, 0, len(v.Items))
	for _, it := range v.Items {
		rows = append(rows, map[string]any{"input": it.Input, "asin": it.ASIN, "marketplace": it.Marketplace, "status": it.Status,
			"target_price": nullable(it.TargetPrice), "product_id": it.ProductID, "error": it.Error})
	}
	return emitView(cmd, flags, v, rows, []string{"input", "asin", "marketplace", "status", "target_price", "product_id", "error"}, "")
}
