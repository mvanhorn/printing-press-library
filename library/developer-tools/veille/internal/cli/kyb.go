// Copyright 2026 Josselin and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live
// pp:client-call

package cli

import (
	"fmt"
	"strings"
	"unicode"

	"github.com/spf13/cobra"
	"golang.org/x/text/unicode/norm"
)

// legalForms are company-form tokens ignored when comparing names.
var legalForms = map[string]bool{
	"sa": true, "sas": true, "sca": true, "scs": true, "se": true, "sasu": true, "sarl": true, "eurl": true, "sci": true, "snc": true, "scop": true, "selarl": true,
	"gmbh": true, "ag": true, "kg": true, "ug": true, "ohg": true, "ev": true, "co": true, "kgaa": true, "mbh": true,
	"ltd": true, "limited": true, "plc": true, "llp": true, "llc": true, "inc": true, "corp": true, "corporation": true, "company": true,
	"bv": true, "nv": true, "vof": true, "srl": true, "spa": true, "sl": true, "slu": true, "sp": true, "zoo": true, "oy": true,
	"ab": true, "as": true, "aps": true, "asa": true, "sro": true, "kft": true, "zrt": true, "the": true, "et": true, "and": true, "de": true,
}

// companyTokens lowercases, strips accents and punctuation and drops legal
// forms, so "ACME S.A.S." and "Acme" compare equal.
func companyTokens(s string) []string {
	decomposed := norm.NFD.String(strings.ToLower(s))
	var b strings.Builder
	for _, r := range decomposed {
		switch {
		case unicode.Is(unicode.Mn, r):
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(r)
		case r == '.':
		default:
			b.WriteRune(' ')
		}
	}
	out := make([]string, 0)
	for _, t := range strings.Fields(b.String()) {
		if !legalForms[t] {
			out = append(out, t)
		}
	}
	return out
}

// nameMatch compares the name on file with the VIES company name: match,
// partial, mismatch, or "" when either side is missing.
func nameMatch(onFile, registered string) (string, float64) {
	a, b := companyTokens(onFile), companyTokens(registered)
	if len(a) == 0 || len(b) == 0 {
		return "", 0
	}
	set := map[string]bool{}
	for _, t := range b {
		set[t] = true
	}
	common := 0
	for _, t := range a {
		if set[t] {
			common++
		}
	}
	score := float64(common) / float64(min(len(a), len(b)))
	switch {
	case score >= 0.6:
		return "match", score
	case score > 0:
		return "partial", score
	}
	return "mismatch", score
}

type kybSupplier struct {
	Row         int      `json:"row"`
	Source      string   `json:"source,omitempty"`
	Name        string   `json:"name,omitempty"`
	VAT         string   `json:"vat,omitempty"`
	VATValid    *bool    `json:"vat_valid,omitempty"`
	CompanyName string   `json:"company_name,omitempty"`
	CompanyAddr string   `json:"company_address,omitempty"`
	VATCountry  string   `json:"vat_country,omitempty"`
	NameMatch   string   `json:"name_match,omitempty"`
	IBAN        string   `json:"iban,omitempty"`
	IBANValid   *bool    `json:"iban_valid,omitempty"`
	BIC         string   `json:"bic,omitempty"`
	BankName    string   `json:"bank_name,omitempty"`
	IBANCountry string   `json:"iban_country,omitempty"`
	SEPA        *bool    `json:"in_sepa_zone,omitempty"`
	Status      string   `json:"status"` // ok, review, fail or not_run
	Reasons     []string `json:"reasons"`
	Credits     int      `json:"credits"`
	Reused      int      `json:"reused_checks"`
	vatResult   *checkResult
	ibanResult  *checkResult
}

// assessSupplier fills a supplier's fields and status from its checks.
func assessSupplier(s *kybSupplier) {
	fail := make([]string, 0)
	review := make([]string, 0)
	if r := s.vatResult; r != nil {
		s.VAT = r.Input
		switch {
		case r.Skipped != "":
			fail = append(fail, "VAT: "+r.Skipped)
		case !r.OK:
			review = append(review, "VAT check failed: "+r.Error)
		default:
			m := r.object()
			s.VATValid = r.Valid
			s.CompanyName = strings.TrimSpace(jsonString(m, "company_name"))
			s.CompanyAddr = strings.TrimSpace(jsonString(m, "company_address"))
			s.VATCountry = strings.ToUpper(jsonString(m, "country_code"))
			if r.Valid != nil && !*r.Valid {
				fail = append(fail, "VAT number not valid in VIES")
			}
			if s.CompanyName == "---" {
				s.CompanyName = ""
			}
			if s.Name != "" && s.CompanyName != "" && (r.Valid == nil || *r.Valid) {
				var score float64
				s.NameMatch, score = nameMatch(s.Name, s.CompanyName)
				switch s.NameMatch {
				case "mismatch":
					review = append(review, fmt.Sprintf("name on file %q does not match VIES name %q", s.Name, s.CompanyName))
				case "partial":
					review = append(review, fmt.Sprintf("name on file %q only partly matches VIES name %q (%.0f%%)", s.Name, s.CompanyName, score*100))
				}
			}
		}
	}
	if r := s.ibanResult; r != nil {
		s.IBAN = r.Input
		switch {
		case r.Skipped != "":
			fail = append(fail, "IBAN: "+r.Skipped)
		case !r.OK:
			review = append(review, "IBAN check failed: "+r.Error)
		default:
			m := r.object()
			s.IBANValid = r.Valid
			s.BIC = jsonString(m, "bic")
			s.BankName = jsonString(m, "bank_name")
			s.IBANCountry = strings.ToUpper(jsonString(m, "country_code"))
			if b, ok := boolAt(m, "in_sepa_zone"); ok {
				s.SEPA = &b
				if !b {
					review = append(review, "IBAN outside the SEPA zone")
				}
			}
			if r.Valid != nil && !*r.Valid {
				fail = append(fail, "IBAN not valid")
			}
		}
	}
	if s.VATCountry != "" && s.IBANCountry != "" && vatCountryToISO(s.VATCountry) != s.IBANCountry {
		review = append(review, fmt.Sprintf("bank account in %s, VAT number from %s", s.IBANCountry, s.VATCountry))
	}
	switch {
	case len(fail) > 0:
		s.Status, s.Reasons = "fail", append(fail, review...)
	case len(review) > 0:
		s.Status, s.Reasons = "review", review
	default:
		s.Status, s.Reasons = "ok", []string{}
	}
}

// vatCountryToISO maps VIES prefixes that differ from ISO 3166 (Greece EL,
// Northern Ireland XI).
func vatCountryToISO(cc string) string {
	switch cc {
	case "EL":
		return "GR"
	case "XI":
		return "GB"
	}
	return cc
}

type kybView struct {
	Suppliers     int            `json:"suppliers"`
	OK            int            `json:"ok"`
	Review        int            `json:"review"`
	Fail          int            `json:"fail"`
	NotRun        int            `json:"not_run,omitempty"`
	Credits       int            `json:"credits"`
	Reused        int            `json:"reused_checks"`
	StoppedBy     string         `json:"stopped_by,omitempty"`
	Results       []kybSupplier  `json:"results"`
	FetchFailures []fetchFailure `json:"fetch_failures,omitempty"`
}

func newNovelKybCmd(flags *rootFlags) *cobra.Command {
	var flagVATCol, flagIBANCol, flagNameCol string
	var flagVATs, flagIBANs, flagNames []string
	var fo fanOutFlags

	cmd := &cobra.Command{
		Use:   "kyb [file...]",
		Short: "Verify a vendor file of VAT numbers and IBANs: VIES validity, company-name match and bank-country consistency per supplier",
		Long: `Use this command for a vendor file of VAT numbers and IBANs being checked for
onboarding or invoicing. Do NOT use this command to re-verify suppliers
already in the local store; use 'recheck' instead.

Each supplier row gets a status:
  fail    VAT number not valid in VIES, IBAN not valid, or malformed values
  review  name on file differs from the VIES company name, bank account in
          another country than the VAT number, IBAN outside SEPA, or a check
          that failed
  ok      everything consistent
Rows come from CSV/TSV files (columns guessed from vat/iban/name-like
headers, or set with --vat-column, --iban-column, --name-column) and from
--vat/--iban/--name, paired by position. Each VAT and IBAN check costs 1
credit; the same value is checked once per run, and answers stored within
--reuse-within are reused for free.`,
		Example: strings.Trim(`
  veille-pp-cli kyb --vat IE6388047V --iban IE29AIBK93115212345678 --max-credits 2 --json
  veille-pp-cli kyb vendors.csv --vat-column vat --iban-column iban --name-column supplier --json
  veille-pp-cli kyb vendors.csv --csv > vendors-checked.csv`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":      "true",
			"pp:data-source":     "live",
			"pp:happy-args":      "--vat=IE6388047V;--iban=IE29AIBK93115212345678;--max-credits=2",
			"pp:live-happy-path": "true",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && !hasChangedLocalFlags(cmd) && !flags.dryRun {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "kyb")
			}
			if err := fo.prepare(cmd, flags); err != nil {
				return err
			}
			suppliers := make([]*kybSupplier, 0)
			vatIn := map[*kybSupplier]string{}
			ibanIn := map[*kybSupplier]string{}
			for _, f := range args {
				t, err := readTable(cmd, f, true)
				if err != nil {
					return err
				}
				if !t.IsCSV {
					return usageErr(fmt.Errorf("%s: kyb reads a CSV/TSV file with a header (vat, iban, name columns)", t.Source))
				}
				vi, err := findColumn(t.Header, flagVATCol, "vat")
				if err != nil {
					return err
				}
				ii, err := findColumn(t.Header, flagIBANCol, "iban")
				if err != nil {
					return err
				}
				ni, err := findColumn(t.Header, flagNameCol, "name")
				if err != nil {
					return err
				}
				if vi < 0 && ii < 0 {
					return usageErr(fmt.Errorf("%s: no VAT or IBAN column found; pass --vat-column and/or --iban-column (header: %s)", t.Source, strings.Join(t.Header, ", ")))
				}
				cell := func(row []string, i int) string {
					if i < 0 || i >= len(row) {
						return ""
					}
					return strings.TrimSpace(row[i])
				}
				for n, row := range t.Rows {
					s := &kybSupplier{Row: t.Lines[n], Source: t.Source, Name: cell(row, ni)}
					vatIn[s], ibanIn[s] = cell(row, vi), cell(row, ii)
					if vatIn[s] == "" && ibanIn[s] == "" {
						continue
					}
					suppliers = append(suppliers, s)
				}
			}
			for i := 0; i < max(len(flagVATs), len(flagIBANs)); i++ {
				s := &kybSupplier{Row: i + 1, Source: "flags"}
				if i < len(flagVATs) {
					vatIn[s] = flagVATs[i]
				}
				if i < len(flagIBANs) {
					ibanIn[s] = flagIBANs[i]
				}
				if i < len(flagNames) {
					s.Name = flagNames[i]
				}
				suppliers = append(suppliers, s)
			}
			if len(suppliers) == 0 {
				return usageErr(fmt.Errorf("no suppliers to check: pass a CSV file or --vat/--iban"))
			}
			if err := checkInputCount(len(suppliers)); err != nil {
				return err
			}
			// One call per distinct value.
			type key struct{ kind, value string }
			jobs := make([]checkJob, 0)
			index := map[key]int{}
			vals := map[string][]inputValue{"vat": {}, "iban": {}}
			for _, s := range suppliers {
				for _, kind := range []string{"vat", "iban"} {
					raw := vatIn[s]
					if kind == "iban" {
						raw = ibanIn[s]
					}
					if raw == "" {
						continue
					}
					k := key{kind, normalizeInput(kind, raw)}
					if _, ok := index[k]; !ok {
						index[k] = len(jobs)
						jobs = append(jobs, checkJob{Kind: kind, Value: k.value})
						vals[kind] = append(vals[kind], inputValue{Value: raw})
					}
				}
			}
			estimate := planCost(cmd.Context(), "vat", vals["vat"], nil, fo.reuse).Credits + planCost(cmd.Context(), "iban", vals["iban"], nil, fo.reuse).Credits
			if err := fo.checkEstimate(estimate, "checking these suppliers"); err != nil {
				return err
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx, cancel := workCtx(cmd, flags)
			defer cancel()
			run := runChecks(ctx, c, jobs, fo.Concurrency, fo.cap, fo.reuse, "kyb")
			view := kybView{Results: make([]kybSupplier, 0, len(suppliers)), StoppedBy: run.StoppedBy}
			answered := 0
			for i, r := range run.Results {
				if !run.Ran[i] {
					continue
				}
				if r.OK {
					answered++
				}
				view.Credits += r.Credits
				if r.Reused {
					view.Reused++
				}
				if r.Error != "" && r.fatal == nil {
					view.FetchFailures = append(view.FetchFailures, fetchFailure{Input: r.Input, Error: r.Error})
				}
			}
			answer := func(kind, raw string) (*checkResult, bool) {
				if raw == "" {
					return nil, true
				}
				i := index[key{kind, normalizeInput(kind, raw)}]
				if !run.answered(i) {
					return nil, false
				}
				return &run.Results[i], true
			}
			for _, s := range suppliers {
				var vatOK, ibanOK bool
				s.vatResult, vatOK = answer("vat", vatIn[s])
				s.ibanResult, ibanOK = answer("iban", ibanIn[s])
				if !vatOK || !ibanOK {
					s.VAT, s.IBAN = vatIn[s], ibanIn[s]
					s.Status, s.Reasons = "not_run", []string{"not checked: " + firstNonEmpty(run.StoppedBy, "run stopped")}
					view.NotRun++
					view.Results = append(view.Results, *s)
					continue
				}
				for _, r := range []*checkResult{s.vatResult, s.ibanResult} {
					if r != nil {
						s.Credits += r.Credits
						s.Reused += boolInt(r.Reused)
					}
				}
				assessSupplier(s)
				switch s.Status {
				case "ok":
					view.OK++
				case "review":
					view.Review++
				default:
					view.Fail++
				}
				view.Results = append(view.Results, *s)
			}
			view.Suppliers = len(view.Results)
			rows := make([]map[string]any, 0, len(view.Results))
			for _, s := range view.Results {
				rows = append(rows, map[string]any{"source": s.Source, "row": s.Row, "name": s.Name, "status": s.Status, "vat": s.VAT, "company_name": s.CompanyName,
					"name_match": s.NameMatch, "iban": s.IBAN, "bic": s.BIC, "bank_name": s.BankName, "reasons": strings.Join(s.Reasons, "; ")})
			}
			if err := emitResult(cmd, flags, view, rows, []string{"source", "row", "name", "status", "vat", "company_name", "name_match", "iban", "bic", "bank_name", "reasons"}, "no suppliers were checked"); err != nil {
				return err
			}
			if err := run.err(); err != nil {
				return err
			}
			if answered == 0 && len(view.FetchFailures) > 0 {
				return allFailedErr(view.FetchFailures)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&flagVATCol, "vat-column", "", "CSV column holding VAT numbers (default: a vat-like header)")
	cmd.Flags().StringVar(&flagIBANCol, "iban-column", "", "CSV column holding IBANs (default: an iban-like header)")
	cmd.Flags().StringVar(&flagNameCol, "name-column", "", "CSV column holding the supplier name to compare with VIES (default: a name-like header)")
	cmd.Flags().StringArrayVar(&flagVATs, "vat", nil, "A VAT number to check (repeatable; paired by position with --iban and --name)")
	cmd.Flags().StringArrayVar(&flagIBANs, "iban", nil, "An IBAN to check (repeatable)")
	cmd.Flags().StringArrayVar(&flagNames, "name", nil, "The supplier name on file for the matching --vat (repeatable)")
	addFanOutFlags(cmd, &fo, "7d")
	return cmd
}
