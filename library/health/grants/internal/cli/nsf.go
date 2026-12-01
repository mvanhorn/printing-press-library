package cli

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/mvanhorn/printing-press-library/library/health/grants/internal/sources"
)

func cmdNSF(args []string) int {
	fs := flag.NewFlagSet("nsf", flag.ContinueOnError)
	minAmount := fs.Int64("min-amount", 0, "min. amount USD (applied by the NSF API, inclusive)")
	maxAmount := fs.Int64("max-amount", 0, "max. amount USD (applied by the NSF API, inclusive)")
	rows := fs.Int("rows", 15, "number of results (max 25)")
	asJSON := fs.Bool("json", false, "JSON output")
	pos, err := parseFlexible(fs, args)
	if err != nil {
		return 2
	}
	keyword := strings.Join(pos, " ")
	if keyword == "" {
		fmt.Fprintln(os.Stderr, "a keyword is required: grants-pp-cli nsf <keyword>")
		return 2
	}

	// rows 0: take the whole ranked list and cut it in selectNSFAwards, after
	// the amount filter, so a filtered-out award never takes one of the rows.
	awards, stats, err := sources.SearchNSFRange(keyword, 0, *minAmount, *maxAmount)
	if errors.Is(err, sources.ErrInvalidAmountRange) {
		fmt.Fprintln(os.Stderr, "--min-amount and --max-amount must be >= 0 and max >= min:", err)
		return 2
	}
	// A partial pool is not fatal — the awards already fetched are worth
	// showing — but it is still an error: the command keeps printing results
	// and warnings below and then exits non-zero, so a script checking $?
	// never mistakes an incomplete search for a completed one.
	partial := errors.Is(err, sources.ErrPartialPool)
	if err != nil && !partial {
		return fail(err)
	}

	// Paging stopped early on an upstream error, so the results below were
	// ranked from part of the intended pool. Reported before anything else:
	// the relevance counts and the "few awards match" advice further down are
	// both unreliable in this state, and a silent partial search would read as
	// a genuine shortage of matching awards.
	if stats.Partial() {
		fmt.Fprintf(os.Stderr,
			"  (warn: NSF returned an error after %d of %d pages; results are ranked from a partial pool and may be incomplete: %s)\n",
			stats.PagesFetched, stats.PagesPlanned, stats.PoolError)
	}

	awards = selectNSFAwards(awards, *rows, *minAmount, *maxAmount)

	if *asJSON {
		// incomplete/pages_* are top level on purpose: a JSON consumer must be
		// able to see that the search was cut short without reading stderr.
		if code := printJSON(map[string]any{
			"keyword":         keyword,
			"shown":           len(awards),
			"awards":          awards,
			"relevance":       stats,
			"incomplete":      partial,
			"pages_requested": stats.PagesPlanned,
			"pages_succeeded": stats.PagesFetched,
		}); code != 0 {
			return code
		}
		if partial {
			return 1
		}
		return 0
	}

	fmt.Printf("🔬 NSF %q — %d awarded grants shown\n", keyword, len(awards))
	for _, a := range awards {
		fmt.Printf("  %-9s %12s  %-10s→%-10s %-26s %s\n",
			a.ID, FormatMoney(sources.ParseMoney(a.FundsObligated)),
			a.StartDate, a.ExpDate, truncate(a.Awardee, 26), truncate(a.Title, 48))
	}
	if len(awards) == 0 {
		fmt.Println("  (no results)")
	}
	if *minAmount > 0 || *maxAmount > 0 {
		fmt.Printf("  amount range applied by the NSF API before ranking (inclusive): %s\n",
			nsfAmountRangeText(*minAmount, *maxAmount))
	}

	if stats.Partial() {
		fmt.Printf("  searched %d recent NSF awards from %d of %d pages; %d mention every word of your query, %d in the title\n",
			stats.Examined, stats.PagesFetched, stats.PagesPlanned, stats.Matched, stats.TitleMatched)
		fmt.Println("  the search was cut short by an upstream error, so these counts are a floor — retry for the full picture")
	} else {
		fmt.Printf("  searched %d recent NSF awards; %d mention every word of your query, %d in the title\n",
			stats.Examined, stats.Matched, stats.TitleMatched)
		// Only worth advising when the pool was complete. After a partial
		// fetch a low count says more about the failure than about the query.
		if stats.Matched < 10 {
			fmt.Println("  few awards use all of these words together — try fewer or broader words (e.g. one topic word instead of two)")
		}
	}
	if partial {
		return 1
	}
	return 0
}

// selectNSFAwards picks the rows to show from the full ranked list: the amount
// filter first, then the cut to rows, keeping the rank order. Cutting first
// would let an award of unknown amount that ranks high take a row and then be
// filtered away, hiding an in-range match. rows <= 0 keeps every award, as
// the ranking itself does.
func selectNSFAwards(ranked []sources.NSFAward, rows int, minAmount, maxAmount int64) []sources.NSFAward {
	selected := filterNSFAmount(ranked, minAmount, maxAmount)
	if rows > 0 && len(selected) > rows {
		selected = selected[:rows]
	}
	return selected
}

// filterNSFAmount keeps awards inside the inclusive [minAmount, maxAmount]
// range; a bound of 0 is unset. The NSF API already applies the range, so this
// is defence in depth against an award the API returns anyway. Once any bound
// is set, an award whose amount is unknown ("", "0", unparsable) is dropped:
// otherwise a maximum-only search would keep it as "0 <= max".
func filterNSFAmount(awards []sources.NSFAward, minAmount, maxAmount int64) []sources.NSFAward {
	if minAmount <= 0 && maxAmount <= 0 {
		return awards
	}
	var kept []sources.NSFAward
	for _, a := range awards {
		amount := sources.ParseMoney(a.FundsObligated)
		if amount <= 0 || amount < minAmount || (maxAmount > 0 && amount > maxAmount) {
			continue
		}
		kept = append(kept, a)
	}
	return kept
}

// nsfAmountRangeText describes the amount range for the text output.
func nsfAmountRangeText(minAmount, maxAmount int64) string {
	switch {
	case minAmount > 0 && maxAmount > 0:
		return FormatMoney(minAmount) + " to " + FormatMoney(maxAmount)
	case minAmount > 0:
		return "at least " + FormatMoney(minAmount)
	default:
		return "at most " + FormatMoney(maxAmount)
	}
}
