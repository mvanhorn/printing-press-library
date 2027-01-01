// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/maps/postcodes-io/internal/client"
)

// checkResult is one postcode's diagnosis.
type checkResult struct {
	Input           string   `json:"input"`
	Normalized      string   `json:"normalized"`
	Status          string   `json:"status"` // valid | terminated | unknown | malformed
	Reason          string   `json:"reason"`
	YearTerminated  int      `json:"year_terminated,omitempty"`
	MonthTerminated int      `json:"month_terminated,omitempty"`
	Suggestions     []string `json:"suggestions"`
}

type checkSummary struct {
	Total      int           `json:"total"`
	Valid      int           `json:"valid"`
	Terminated int           `json:"terminated"`
	Unknown    int           `json:"unknown"`
	Malformed  int           `json:"malformed"`
	Results    []checkResult `json:"results"`
}

func newNovelCheckCmd(flags *rootFlags) *cobra.Command {
	var flagFile string
	var flagColumn string
	var flagSuggest int
	var flagStrict bool

	cmd := &cobra.Command{
		Use:   "check [postcode...]",
		Short: "Explain why a postcode fails: malformed, unknown, or terminated (with date), plus likely valid alternatives.",
		Long: strings.Trim(`
Diagnose UK postcodes. Each input is classified as:
  valid       exists in the current ONS Postcode Directory
  terminated  was a real postcode but has been retired (year/month included)
  unknown     well-formed but not a known postcode
  malformed   does not match the UK postcode format
Terminated postcodes get the nearest live postcodes to their last known
location as suggestions; other non-valid input gets postcodes from the same
sector (or outward code).
The report always exits 0; pass --strict to exit 3 when any input is not valid
(useful in CI or import pipelines).

Use this command to explain why a postcode fails and what the user probably
meant. Do NOT use it for a bare true/false validity check; use
'postcodes validate' instead.`, "\n"),
		Example: strings.Trim(`
  postcodes-io-pp-cli check 'E1W 1UU' SW1A2AA --agent
  postcodes-io-pp-cli check --file failed-signups.csv --column postcode --json --select valid,terminated,unknown,malformed`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "postcode=SW1A2AA",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "check")
			}
			inputs := append([]string{}, args...)
			if flagFile != "" {
				list, err := readPostcodeList(flagFile, flagColumn)
				if err != nil {
					return err
				}
				inputs = append(inputs, list...)
			}
			if len(inputs) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("pass one or more postcodes or --file"))
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			summary := checkSummary{Total: len(inputs), Results: make([]checkResult, 0, len(inputs))}
			memo := map[string]checkResult{}
			for _, in := range inputs {
				key := in
				if isWellFormedPostcode(in) {
					key = normalizePostcode(in)
				}
				res, ok := memo[key]
				if !ok {
					var err error
					res, err = diagnosePostcode(cmd.Context(), c, in, flagSuggest)
					if err != nil {
						return classifyAPIError(cmd.OutOrStdout(), err, flags)
					}
					memo[key] = res
				}
				res.Input = in
				switch res.Status {
				case "valid":
					summary.Valid++
				case "terminated":
					summary.Terminated++
				case "unknown":
					summary.Unknown++
				case "malformed":
					summary.Malformed++
				}
				summary.Results = append(summary.Results, res)
			}
			if wantsHumanTable(cmd.OutOrStdout(), flags) {
				rows := make([]map[string]any, 0, len(summary.Results))
				for _, r := range summary.Results {
					rows = append(rows, map[string]any{
						"input":       r.Input,
						"status":      r.Status,
						"reason":      r.Reason,
						"suggestions": strings.Join(r.Suggestions, " "),
					})
				}
				if err := printAutoTable(cmd.OutOrStdout(), rows); err != nil {
					return err
				}
			} else if err := printJSONFiltered(cmd.OutOrStdout(), summary, flags); err != nil {
				return err
			}
			if bad := summary.Total - summary.Valid; flagStrict && bad > 0 {
				return notFoundErr(fmt.Errorf("%d of %d postcodes are not valid", bad, summary.Total))
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&flagFile, "file", "", "CSV or one-per-line file of postcodes to check (- for stdin)")
	cmd.Flags().StringVar(&flagColumn, "column", "postcode", "CSV header of the postcode column when --file is a CSV")
	cmd.Flags().BoolVar(&flagStrict, "strict", false, "Exit 3 when any postcode is not valid (after printing the report)")
	cmd.Flags().IntVar(&flagSuggest, "suggest", 5, "Max autocomplete suggestions per non-valid postcode (0 disables)")
	return cmd
}

// diagnosePostcode classifies one input via validate, terminated lookup and
// autocomplete. Only transport/API failures (not 404s) are returned as errors.
func diagnosePostcode(ctx context.Context, c *client.Client, input string, maxSuggest int) (checkResult, error) {
	norm := normalizePostcode(input)
	res := checkResult{Input: input, Normalized: norm, Suggestions: []string{}}
	compact := strings.ReplaceAll(norm, " ", "")
	outward := outwardCode(input)

	if !isWellFormedPostcode(input) {
		res.Status = "malformed"
		res.Normalized = compact
		res.Reason = "does not match the UK postcode format (e.g. SW1A 2AA)"
	} else {
		raw, _, err := getResult(ctx, c, "/postcodes/"+url.PathEscape(compact)+"/validate", nil)
		if err != nil {
			return res, err
		}
		if string(raw) == "true" {
			res.Status, res.Reason = "valid", "current postcode"
			return res, nil
		}
		term, notFound, err := getResult(ctx, c, "/terminated_postcodes/"+url.PathEscape(compact), nil)
		if err != nil {
			return res, err
		}
		if !notFound {
			var t struct {
				Year  int      `json:"year_terminated"`
				Month int      `json:"month_terminated"`
				Lat   *float64 `json:"latitude"`
				Lon   *float64 `json:"longitude"`
			}
			_ = json.Unmarshal(term, &t)
			if maxSuggest > 0 && t.Lat != nil && t.Lon != nil {
				near, _, err := getResult(ctx, c, "/postcodes", map[string]string{
					"lat": fmt.Sprint(*t.Lat), "lon": fmt.Sprint(*t.Lon),
					"limit": fmt.Sprint(maxSuggest), "radius": "2000",
				})
				if err != nil {
					return res, err
				}
				var recs []map[string]any
				if len(near) > 0 && json.Unmarshal(near, &recs) == nil {
					for _, r := range recs {
						res.Suggestions = append(res.Suggestions, fieldString(r, "postcode"))
					}
				}
			}
			res.Status = "terminated"
			res.YearTerminated, res.MonthTerminated = t.Year, t.Month
			res.Reason = fmt.Sprintf("postcode was terminated in %04d-%02d", t.Year, t.Month)
		} else {
			res.Status = "unknown"
			res.Reason = "well-formed but not a current or terminated postcode"
		}
	}

	if maxSuggest > 0 && outward != "" && len(res.Suggestions) == 0 {
		// Prefer the postcode sector (outward + first inward digit) so
		// suggestions share as much of the input as possible.
		prefix := outward
		if rest := strings.TrimPrefix(compact, outward); len(rest) > 0 && rest[0] >= '0' && rest[0] <= '9' {
			prefix = outward + rest[:1]
		}
		sugg, _, err := getResult(ctx, c, "/postcodes/"+url.PathEscape(prefix)+"/autocomplete", map[string]string{"limit": fmt.Sprint(maxSuggest)})
		if err != nil {
			return res, err
		}
		if len(sugg) == 0 && prefix != outward {
			sugg, _, err = getResult(ctx, c, "/postcodes/"+url.PathEscape(outward)+"/autocomplete", map[string]string{"limit": fmt.Sprint(maxSuggest)})
			if err != nil {
				return res, err
			}
		}
		var list []string
		if len(sugg) > 0 && json.Unmarshal(sugg, &list) == nil {
			res.Suggestions = list
		}
	}
	return res, nil
}
