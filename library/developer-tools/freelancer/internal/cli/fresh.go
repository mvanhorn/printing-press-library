// Copyright 2026 fellowship-dev and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written commands: fresh, find, project, bids. Preserved across reprints.

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/developer-tools/freelancer/internal/client"
	"github.com/mvanhorn/printing-press-library/library/developer-tools/freelancer/internal/cliutil"
)

const (
	activeProjectsPath = "/projects/0.1/projects/active/"
	projectPath        = "/projects/0.1/projects/{project_id}/"
	projectBidsPath    = "/projects/0.1/projects/{project_id}/bids/"
	projectURLPrefix   = "https://www.freelancer.com/projects/"
	// The API returns at most 100 projects per call.
	activePageSize = 100
	// A polite floor for --follow; the API allows 200 calls a minute.
	minFollowInterval = 20 * time.Second
)

// --- wire shapes (only the fields these commands read) ---

type flCurrency struct {
	Code         string  `json:"code"`
	ExchangeRate float64 `json:"exchange_rate"`
}

type flBudget struct {
	Minimum *float64 `json:"minimum"`
	Maximum *float64 `json:"maximum"`
}

type flBidStats struct {
	BidCount int      `json:"bid_count"`
	BidAvg   *float64 `json:"bid_avg"`
}

type flUpgrades struct {
	Featured  bool `json:"featured"`
	Sealed    bool `json:"sealed"`
	Urgent    bool `json:"urgent"`
	NDA       bool `json:"NDA"`
	PFOnly    bool `json:"pf_only"`
	Qualified bool `json:"qualified"`
	Recruiter bool `json:"recruiter"`
}

type flOwnerInfo struct {
	City    string `json:"city"`
	Country struct {
		Name string `json:"name"`
		Code string `json:"code"`
	} `json:"country"`
	Reputation struct {
		EntireHistory struct {
			Overall float64 `json:"overall"`
			Reviews int     `json:"reviews"`
		} `json:"entire_history"`
	} `json:"reputation"`
	Status struct {
		PaymentVerified bool `json:"payment_verified"`
		DepositMade     bool `json:"deposit_made"`
		EmailVerified   bool `json:"email_verified"`
		PhoneVerified   bool `json:"phone_verified"`
	} `json:"status"`
	RegistrationDate int64 `json:"registration_date"`
}

type flJob struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

type flProject struct {
	ID                 int64             `json:"id"`
	Title              string            `json:"title"`
	SeoURL             string            `json:"seo_url"`
	Type               string            `json:"type"`
	Status             string            `json:"status"`
	FrontendStatus     string            `json:"frontend_project_status"`
	Language           string            `json:"language"`
	Description        string            `json:"description"`
	PreviewDescription string            `json:"preview_description"`
	TimeSubmitted      int64             `json:"time_submitted"`
	BidPeriod          int               `json:"bidperiod"`
	HireMe             bool              `json:"hireme"`
	Local              bool              `json:"local"`
	Currency           flCurrency        `json:"currency"`
	Budget             flBudget          `json:"budget"`
	BidStats           flBidStats        `json:"bid_stats"`
	Upgrades           flUpgrades        `json:"upgrades"`
	OwnerInfo          *flOwnerInfo      `json:"owner_info"`
	Jobs               []flJob           `json:"jobs"`
	Qualifications     []json.RawMessage `json:"qualifications"`
}

type flEnvelope struct {
	Status  string          `json:"status"`
	Message string          `json:"message"`
	Result  json.RawMessage `json:"result"`
}

// --- output shapes ---

type postingView struct {
	ID               int64    `json:"id"`
	Title            string   `json:"title"`
	URL              string   `json:"url"`
	AgeMinutes       int      `json:"age_minutes"`
	PostedAt         string   `json:"posted_at"`
	Type             string   `json:"type"`
	Currency         string   `json:"currency"`
	BudgetMin        *float64 `json:"budget_min"`
	BudgetMax        *float64 `json:"budget_max"`
	BudgetMaxUSD     *float64 `json:"budget_max_usd"`
	BidCount         int      `json:"bid_count"`
	BidAvg           *float64 `json:"bid_avg"`
	BidAvgUSD        *float64 `json:"bid_avg_usd"`
	ShareOfAvgUSD    *float64 `json:"share_of_avg_usd,omitempty"`
	PaymentVerified  *bool    `json:"payment_verified"`
	EmployerCountry  string   `json:"employer_country"`
	EmployerReviews  *int     `json:"employer_reviews"`
	EmployerRating   *float64 `json:"employer_rating"`
	PreferredOnly    bool     `json:"preferred_freelancers_only"`
	Sealed           bool     `json:"sealed"`
	NDA              bool     `json:"nda"`
	QualificationReq bool     `json:"qualification_required"`
	Language         string   `json:"language"`
	Skills           []string `json:"skills"`
	Description      string   `json:"description,omitempty"`
	Pass             *bool    `json:"pass,omitempty"`
	Failed           []string `json:"failed,omitempty"`
}

// passRule is the filter a caller applies to fresh postings. Zero values
// switch a check off.
type passRule struct {
	Type            string  `json:"type,omitempty"`
	MaxBudgetUSD    float64 `json:"max_budget_usd,omitempty"`
	MinBudgetUSD    float64 `json:"min_budget_usd,omitempty"`
	AvgShare        float64 `json:"avg_share,omitempty"`
	ShareMinUSD     float64 `json:"share_min_usd,omitempty"`
	ShareMaxUSD     float64 `json:"share_max_usd,omitempty"`
	MaxBids         int     `json:"max_bids,omitempty"`
	PaymentVerified bool    `json:"payment_verified,omitempty"`
	OpenToAll       bool    `json:"open_to_all,omitempty"`
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }

func toUSD(amount *float64, cur flCurrency) *float64 {
	if amount == nil {
		return nil
	}
	rate := cur.ExchangeRate
	if rate <= 0 {
		if strings.EqualFold(cur.Code, "USD") {
			rate = 1
		} else {
			return nil
		}
	}
	v := round2(*amount * rate)
	return &v
}

func viewOf(p flProject, now time.Time, withDescription bool) postingView {
	v := postingView{
		ID:               p.ID,
		Title:            p.Title,
		URL:              projectURLPrefix + p.SeoURL,
		AgeMinutes:       int(now.Sub(time.Unix(p.TimeSubmitted, 0)).Minutes()),
		PostedAt:         time.Unix(p.TimeSubmitted, 0).UTC().Format(time.RFC3339),
		Type:             p.Type,
		Currency:         p.Currency.Code,
		BudgetMin:        p.Budget.Minimum,
		BudgetMax:        p.Budget.Maximum,
		BudgetMaxUSD:     toUSD(p.Budget.Maximum, p.Currency),
		BidCount:         p.BidStats.BidCount,
		PreferredOnly:    p.Upgrades.PFOnly,
		Sealed:           p.Upgrades.Sealed,
		NDA:              p.Upgrades.NDA,
		QualificationReq: p.Upgrades.Qualified || len(p.Qualifications) > 0,
		Language:         p.Language,
		Skills:           []string{},
	}
	if p.SeoURL == "" {
		v.URL = projectURLPrefix + strconv.FormatInt(p.ID, 10)
	}
	if p.BidStats.BidCount > 0 && p.BidStats.BidAvg != nil {
		avg := round2(*p.BidStats.BidAvg)
		v.BidAvg = &avg
		v.BidAvgUSD = toUSD(p.BidStats.BidAvg, p.Currency)
	}
	if o := p.OwnerInfo; o != nil {
		pv := o.Status.PaymentVerified
		v.PaymentVerified = &pv
		v.EmployerCountry = o.Country.Name
		reviews := o.Reputation.EntireHistory.Reviews
		v.EmployerReviews = &reviews
		rating := round2(o.Reputation.EntireHistory.Overall)
		v.EmployerRating = &rating
	}
	for _, j := range p.Jobs {
		v.Skills = append(v.Skills, j.Name)
	}
	if withDescription {
		v.Description = p.Description
		if v.Description == "" {
			v.Description = p.PreviewDescription
		}
	}
	return v
}

// evaluate applies the rule and returns the names of the checks that failed.
// A check that cannot be decided from the data counts as failed, so a pass
// never rests on a missing figure.
func (r passRule) evaluate(v *postingView) []string {
	failed := []string{}
	if r.Type != "" && v.Type != r.Type {
		failed = append(failed, "type")
	}
	if r.MaxBudgetUSD > 0 && (v.BudgetMaxUSD == nil || *v.BudgetMaxUSD > r.MaxBudgetUSD) {
		failed = append(failed, "max_budget_usd")
	}
	if r.MinBudgetUSD > 0 && (v.BudgetMaxUSD == nil || *v.BudgetMaxUSD < r.MinBudgetUSD) {
		failed = append(failed, "min_budget_usd")
	}
	if r.AvgShare > 0 {
		if v.BidAvgUSD == nil {
			failed = append(failed, "avg_share_no_bids_yet")
		} else {
			share := round2(*v.BidAvgUSD * r.AvgShare)
			v.ShareOfAvgUSD = &share
			if r.ShareMinUSD > 0 && share < r.ShareMinUSD {
				failed = append(failed, "share_min_usd")
			}
			if r.ShareMaxUSD > 0 && share > r.ShareMaxUSD {
				failed = append(failed, "share_max_usd")
			}
		}
	}
	if r.MaxBids > 0 && v.BidCount > r.MaxBids {
		failed = append(failed, "max_bids")
	}
	if r.PaymentVerified && (v.PaymentVerified == nil || !*v.PaymentVerified) {
		failed = append(failed, "payment_verified")
	}
	if r.OpenToAll && (v.PreferredOnly || v.QualificationReq) {
		failed = append(failed, "open_to_all")
	}
	return failed
}

func (r passRule) active() bool { return r != passRule{} }

func decodeResult(raw json.RawMessage, into any) error {
	var env flEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return fmt.Errorf("decoding Freelancer response: %w", err)
	}
	if env.Status == "" && len(env.Result) == 0 && cliutil.IsVerifyEnv() {
		// The press's mock server does not speak Freelancer's envelope.
		// Under verification an unrecognised body reads as an empty result.
		return nil
	}
	if env.Status != "" && env.Status != "success" {
		return fmt.Errorf("Freelancer API answered %q: %s", env.Status, env.Message)
	}
	if len(env.Result) == 0 {
		return fmt.Errorf("Freelancer response has no result")
	}
	return json.Unmarshal(env.Result, into)
}

type searchOpts struct {
	query     string
	skills    string
	languages string
	countries string
	typ       string
	minutes   int
	limit     int
	rule      passRule
	explain   bool
	describe  bool
}

type searchReport struct {
	GeneratedAt   string        `json:"generated_at"`
	WindowMinutes int           `json:"window_minutes,omitempty"`
	Rule          *passRule     `json:"rule,omitempty"`
	Fetched       int           `json:"fetched"`
	Matched       int           `json:"matched"`
	Projects      []postingView `json:"projects"`
}

// fetchPostings reads open projects newest first, stops at the window or the
// limit, and applies the rule.
func fetchPostings(ctx context.Context, c *client.Client, o searchOpts, now time.Time) (*searchReport, error) {
	path := activeProjectsPath
	if o.typ != "" {
		path = appendArrayQueryParam(path, "project_types[]", o.typ, "form", true)
	}
	if o.skills != "" {
		path = appendArrayQueryParam(path, "jobs[]", o.skills, "form", true)
	}
	if o.languages != "" {
		path = appendArrayQueryParam(path, "languages[]", o.languages, "form", true)
	}
	if o.countries != "" {
		path = appendArrayQueryParam(path, "countries[]", o.countries, "form", true)
	}
	params := map[string]string{
		"sort_field":      "time_submitted",
		"compact":         "true",
		"job_details":     "true",
		"upgrade_details": "true",
		"owner_info":      "true",
	}
	if o.describe {
		params["full_description"] = "true"
	}
	if o.query != "" {
		params["query"] = o.query
	}
	var cutoff int64
	if o.minutes > 0 {
		cutoff = now.Add(-time.Duration(o.minutes) * time.Minute).Unix()
		params["from_time"] = strconv.FormatInt(cutoff, 10)
	}
	limit := o.limit
	if limit <= 0 {
		limit = activePageSize
	}
	report := &searchReport{
		GeneratedAt:   now.UTC().Format(time.RFC3339),
		WindowMinutes: o.minutes,
		Projects:      []postingView{},
	}
	if o.rule.active() {
		rule := o.rule
		report.Rule = &rule
	}
	seen := map[int64]bool{}
	for offset := 0; report.Fetched < limit; offset += activePageSize {
		page := activePageSize
		if remaining := limit - report.Fetched; remaining < page {
			page = remaining
		}
		params["limit"] = strconv.Itoa(page)
		params["offset"] = strconv.Itoa(offset)
		raw, err := c.GetNoCache(ctx, path, params)
		if err != nil {
			return nil, err
		}
		var result struct {
			Projects []flProject `json:"projects"`
		}
		if err := decodeResult(raw, &result); err != nil {
			return nil, err
		}
		for _, p := range result.Projects {
			if seen[p.ID] || (cutoff > 0 && p.TimeSubmitted < cutoff) {
				continue
			}
			seen[p.ID] = true
			report.Fetched++
			v := viewOf(p, now, o.describe)
			failed := o.rule.evaluate(&v)
			if o.rule.active() && o.explain {
				pass := len(failed) == 0
				v.Pass = &pass
				v.Failed = failed
			}
			if len(failed) == 0 {
				report.Matched++
			}
			if len(failed) == 0 || o.explain {
				report.Projects = append(report.Projects, v)
			}
		}
		if len(result.Projects) < page {
			break
		}
	}
	sort.SliceStable(report.Projects, func(i, j int) bool {
		return report.Projects[i].AgeMinutes < report.Projects[j].AgeMinutes
	})
	return report, nil
}

func addSearchFlags(cmd *cobra.Command, o *searchOpts) {
	f := cmd.Flags()
	f.StringVar(&o.query, "query", "", "Free-text search over title and description")
	f.StringVar(&o.skills, "skills", "", "Skill ids, comma separated (look them up with: projects search-jobs --query NAME)")
	f.StringVar(&o.languages, "languages", "", "Posting languages, comma separated, for example en,es,de")
	f.StringVar(&o.countries, "countries", "", "Employer country codes, comma separated")
	f.StringVar(&o.typ, "type", "", "Project type: fixed or hourly (default: both)")
	f.IntVar(&o.limit, "limit", activePageSize, "Most postings to read before filtering")
	f.Float64Var(&o.rule.MaxBudgetUSD, "max-budget-usd", 0, "Pass only when the budget maximum, in USD, is at or under this")
	f.Float64Var(&o.rule.MinBudgetUSD, "min-budget-usd", 0, "Pass only when the budget maximum, in USD, is at or over this")
	f.Float64Var(&o.rule.AvgShare, "avg-share", 0, "Share of the average bid to price at, for example 0.65; adds share_of_avg_usd")
	f.Float64Var(&o.rule.ShareMinUSD, "share-min-usd", 0, "With --avg-share: pass only when that share is at or over this many USD")
	f.Float64Var(&o.rule.ShareMaxUSD, "share-max-usd", 0, "With --avg-share: pass only when that share is at or under this many USD")
	f.IntVar(&o.rule.MaxBids, "max-bids", 0, "Pass only when the bid count is at or under this (default: ignored)")
	f.BoolVar(&o.rule.PaymentVerified, "payment-verified", false, "Pass only employers with a verified payment method")
	f.BoolVar(&o.rule.OpenToAll, "open-to-all", false, "Pass only postings anyone may bid on (not Preferred Freelancers only, no qualification)")
	f.BoolVar(&o.explain, "explain", false, "Also return postings that fail, each with pass and the failed checks")
	f.BoolVar(&o.describe, "description", false, "Include each posting's full description")
}

func (o *searchOpts) validate() error {
	if o.typ != "" && o.typ != "fixed" && o.typ != "hourly" {
		return fmt.Errorf("invalid --type %q: use fixed or hourly", o.typ)
	}
	if o.minutes < 0 || o.limit < 0 {
		return fmt.Errorf("--minutes and --limit must not be negative")
	}
	if (o.rule.ShareMinUSD > 0 || o.rule.ShareMaxUSD > 0) && o.rule.AvgShare <= 0 {
		return fmt.Errorf("--share-min-usd and --share-max-usd need --avg-share")
	}
	o.rule.Type = o.typ
	return nil
}

func emitJSON(cmd *cobra.Command, flags *rootFlags, v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return printOutputWithFlags(cmd.OutOrStdout(), data, flags)
}

// pp:data-source live
func newNovelFreshCmd(flags *rootFlags) *cobra.Command {
	o := &searchOpts{}
	var follow bool
	var interval time.Duration
	cmd := &cobra.Command{
		Use:   "fresh",
		Short: "Postings from the last N minutes that pass a rule, newest first",
		Long: `Read open projects posted in the last N minutes, newest first, and keep the
ones that pass the rule you give. One call to the API per 100 postings.

Each posting carries its age in minutes, budget and average bid in the posting's
currency and in USD, the bid count, whether the employer's payment is verified,
the employer's country and whether only Preferred Freelancers may bid.

With --follow the command keeps polling and prints each newly passing posting
once, one JSON object per line, until interrupted.`,
		Example: `  # Everything posted in the last hour
  freelancer-pp-cli fresh --minutes 60 --json

  # A pass rule: under 25 minutes old, fixed price, budget up to 750 USD,
  # 0.65 of the average bid between 60 and 250 USD, payment verified
  freelancer-pp-cli fresh --minutes 25 --type fixed --max-budget-usd 750 \
    --avg-share 0.65 --share-min-usd 60 --share-max-usd 250 --payment-verified --json

  # Why did postings fail the rule?
  freelancer-pp-cli fresh --minutes 25 --type fixed --payment-verified --explain --json`,
		Args:        cobra.NoArgs,
		Annotations: map[string]string{"pp:data-source": "live", "pp:method": "GET", "pp:path": activeProjectsPath, "mcp:read-only": "true"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := o.validate(); err != nil {
				return usageErr(err)
			}
			if o.minutes == 0 {
				return usageErr(fmt.Errorf("--minutes must be 1 or more; use find for a search without a time window"))
			}
			if follow && interval < minFollowInterval {
				return usageErr(fmt.Errorf("--interval must be %s or more", minFollowInterval))
			}
			if flags.dryRun {
				return writeDryRun(cmd.OutOrStdout(), flags, "GET "+activeProjectsPath)
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			if !follow {
				report, err := fetchPostings(cmd.Context(), c, *o, time.Now())
				if err != nil {
					return classifyAPIError(cmd.OutOrStdout(), err, flags)
				}
				return emitJSON(cmd, flags, report)
			}
			printed := map[int64]bool{}
			enc := json.NewEncoder(cmd.OutOrStdout())
			for {
				report, err := fetchPostings(cmd.Context(), c, *o, time.Now())
				if err != nil {
					return classifyAPIError(cmd.OutOrStdout(), err, flags)
				}
				for _, p := range report.Projects {
					if printed[p.ID] || (p.Pass != nil && !*p.Pass) {
						continue
					}
					printed[p.ID] = true
					if err := enc.Encode(p); err != nil {
						return err
					}
				}
				select {
				case <-cmd.Context().Done():
					return nil
				case <-time.After(interval):
				}
			}
		},
	}
	addSearchFlags(cmd, o)
	cmd.Flags().IntVar(&o.minutes, "minutes", 25, "Only postings submitted in the last N minutes")
	cmd.Flags().BoolVar(&follow, "follow", false, "Keep polling and print each newly passing posting once, as JSON lines")
	cmd.Flags().DurationVar(&interval, "interval", time.Minute, "With --follow: time between polls (20s or more)")
	return cmd
}
