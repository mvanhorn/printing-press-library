// Copyright 2026 GargantuaX and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"encoding/json"
	"fmt"
	"math"
	"math/big"
	"sort"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"
)

const yirShopMaxModels = 20

// yirShopRow is one ranked candidate. Rows without a quote keep the error
// code so an agent can tell "no supply" from "bad parameters".
type yirShopRow struct {
	Rank                  int      `json:"rank"`
	Model                 string   `json:"model"`
	ExpectedAmount        string   `json:"expected_amount"`
	Available             bool     `json:"available"`
	OfficialAmount        string   `json:"official_amount,omitempty"`
	PriceDiffPercentMin   *float64 `json:"price_difference_percent_min,omitempty"`
	PriceDiffPercentMax   *float64 `json:"price_difference_percent_max,omitempty"`
	Parameters            any      `json:"parameters,omitempty"`
	ErrorCode             string   `json:"error_code,omitempty"`
	ErrorMessage          string   `json:"error_message,omitempty"`
	expectedRat           *big.Rat `json:"-"`
	originalIndex         int      `json:"-"`
	hasQuoteWithoutAmount bool     `json:"-"`
}

type yirBatchQuote struct {
	Data []struct {
		Index int `json:"index"`
		Quote *struct {
			Model          string `json:"model"`
			ExpectedAmount string `json:"expected_amount"`
			Supply         struct {
				Available bool `json:"available"`
			} `json:"supply"`
			Official *struct {
				Kind   string `json:"kind"`
				Amount any    `json:"amount"`
			} `json:"official"`
			PriceDifferencePercent *struct {
				Min float64 `json:"min"`
				Max float64 `json:"max"`
			} `json:"price_difference_percent"`
			Parameters any `json:"parameters"`
		} `json:"quote"`
		Error *struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	} `json:"data"`
}

func newNovelShopCmd(flags *rootFlags) *cobra.Command {
	var flagType string
	var flagOperation string
	var flagPrompt string
	var flagModels string
	var flagParams []string
	var flagParamsJSON string
	var flagInputJSON string

	cmd := &cobra.Command{
		Use:   "shop",
		Short: "Price one prompt across up to 20 candidate models in a single live batch quote, cheapest first",
		Long: strings.TrimSpace(`
Use this command to rank candidate models by live quote for one identical
request. It swaps each model into the same request, sends one free
POST /v1/quotes (no job is created, nothing is charged) and sorts the answers
by expected_amount, with the official reference price next to each when the
catalog has one. Do NOT use it to price different requests against one model;
use 'quotes' instead.

Rows that cannot be quoted come last with the gateway's error code, for
example a model that does not accept the given parameters.`),
		Example: strings.Trim(`
  yir-pp-cli shop --type image --prompt "a red apple on a white table" --models prodia/flux-fast-schnell,alibaba/z-image-turbo,openai/gpt-image-2 --agent
  yir-pp-cli shop --type video --prompt "waves at dusk" --models bytedance/seedance-2.0,google/veo-3.1-generate-001 --param duration=5`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":       "true",
			"pp:data-source":      "live",
			"pp:typed-exit-codes": "0,2,4,5",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			dryRun := dryRunOK(flags)
			models := yirSplitModels(flagModels)
			if dryRun && requiredInputWaived() && len(models) == 0 {
				return writeDryRun(cmd.OutOrStdout(), flags, "shop")
			}
			bad := func(err error) error {
				_ = cmd.Usage()
				return dryRunValidationErr(cmd, flags, usageErr(err))
			}
			op, err := yirResolveOperation(flagType, flagOperation)
			if err != nil {
				return bad(err)
			}
			if len(models) == 0 {
				return bad(fmt.Errorf("--models is required: a comma-separated list such as prodia/flux-fast-schnell,openai/gpt-image-2"))
			}
			if len(models) > yirShopMaxModels {
				return bad(fmt.Errorf("--models has %d entries; one batch quote takes at most %d", len(models), yirShopMaxModels))
			}
			params, err := yirParseParams(flagParams, flagParamsJSON)
			if err != nil {
				return bad(err)
			}
			requests := make([]map[string]any, 0, len(models))
			for _, model := range models {
				body, err := yirBuildRequest(model, flagPrompt, flagInputJSON, params)
				if err != nil {
					return bad(err)
				}
				requests = append(requests, map[string]any{"operation": op.Operation, "request": body})
			}
			if dryRun {
				return yirWriteDryRunPlan(cmd.OutOrStdout(), flags, "shop", []map[string]any{
					{"method": "POST", "path": "/v1/quotes", "body": map[string]any{"requests": requests}},
				})
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			// Quotes are free reads that ride POST; PostQuery skips the mutation gate.
			data, _, err := c.PostQueryWithParams(cmd.Context(), "/v1/quotes", nil, map[string]any{"requests": requests})
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			rows, err := yirRankQuotes(data, models)
			if err != nil {
				return apiErr(err)
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFilteredKeep(cmd.OutOrStdout(), rows, flags, "rank", "model", "expected_amount", "available", "official_amount", "price_difference_percent_min", "price_difference_percent_max", "error_code")
			}
			tw := tabwriter.NewWriter(cmd.OutOrStdout(), 2, 4, 2, ' ', 0)
			fmt.Fprintln(tw, "RANK\tMODEL\tEXPECTED USD\tOFFICIAL USD\tNOTE")
			for _, r := range rows {
				note := ""
				switch {
				case r.ErrorCode != "":
					note = r.ErrorCode
				case !r.Available:
					note = "no matching supply"
				case r.ExpectedAmount == "":
					note = "no pre-generation estimate"
				case r.PriceDiffPercentMin != nil:
					note = fmt.Sprintf("%+.0f%% vs official", *r.PriceDiffPercentMin)
				}
				rank := "-"
				if r.Rank > 0 {
					rank = fmt.Sprint(r.Rank)
				}
				fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n", rank, r.Model, dashIfEmpty(r.ExpectedAmount), dashIfEmpty(r.OfficialAmount), note)
			}
			return tw.Flush()
		},
	}
	cmd.Flags().StringVar(&flagType, "type", "image", "Media type to price: image, video, audio or 3d")
	cmd.Flags().StringVar(&flagOperation, "operation", "", "Audio only: generate_music (default), generate_sound_effect or generate_speech")
	cmd.Flags().StringVar(&flagPrompt, "prompt", "", "Prompt sent unchanged to every candidate model")
	cmd.Flags().StringVar(&flagModels, "models", "", "Comma-separated model IDs to compare, up to 20 (see 'models list')")
	cmd.Flags().StringArrayVar(&flagParams, "param", nil, "Model parameter as key=value, repeatable (aspect_ratio=16:9, duration=5)")
	cmd.Flags().StringVar(&flagParamsJSON, "params-json", "", "All parameters as one JSON object; --param entries override it")
	cmd.Flags().StringVar(&flagInputJSON, "input-json", "", "Full input object as JSON, for reference or first-frame requests, instead of --prompt")
	return cmd
}

func yirSplitModels(raw string) []string {
	seen := map[string]bool{}
	out := make([]string, 0)
	for _, m := range strings.Split(raw, ",") {
		m = strings.TrimSpace(m)
		if m == "" || seen[m] {
			continue
		}
		seen[m] = true
		out = append(out, m)
	}
	return out
}

// yirRankQuotes orders quotes by expected_amount ascending. Quotes without an
// amount follow, then entries the gateway rejected; ties keep request order.
func yirRankQuotes(data []byte, models []string) ([]yirShopRow, error) {
	var batch yirBatchQuote
	if err := json.Unmarshal(data, &batch); err != nil {
		return nil, fmt.Errorf("parsing batch quote: %w", err)
	}
	rows := make([]yirShopRow, 0, len(batch.Data))
	for _, item := range batch.Data {
		row := yirShopRow{originalIndex: item.Index}
		if item.Index >= 0 && item.Index < len(models) {
			row.Model = models[item.Index]
		}
		switch {
		case item.Quote != nil:
			q := item.Quote
			if q.Model != "" {
				row.Model = q.Model
			}
			row.Available = q.Supply.Available
			row.ExpectedAmount = q.ExpectedAmount
			row.Parameters = q.Parameters
			if q.Official != nil && q.Official.Kind != "unavailable" {
				if s, ok := q.Official.Amount.(string); ok {
					row.OfficialAmount = s
				}
			}
			if q.PriceDifferencePercent != nil {
				lo := math.Round(q.PriceDifferencePercent.Min*100) / 100
				hi := math.Round(q.PriceDifferencePercent.Max*100) / 100
				row.PriceDiffPercentMin, row.PriceDiffPercentMax = &lo, &hi
			}
			if r, ok := new(big.Rat).SetString(q.ExpectedAmount); ok && q.ExpectedAmount != "" && q.Supply.Available {
				row.expectedRat = r
			} else {
				row.hasQuoteWithoutAmount = true
			}
		case item.Error != nil:
			row.ErrorCode = item.Error.Code
			row.ErrorMessage = item.Error.Message
		default:
			row.ErrorCode = "missing_quote"
		}
		rows = append(rows, row)
	}
	sort.SliceStable(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		ga, gb := yirShopGroup(a), yirShopGroup(b)
		if ga != gb {
			return ga < gb
		}
		if ga == 0 {
			if c := a.expectedRat.Cmp(b.expectedRat); c != 0 {
				return c < 0
			}
		}
		return a.originalIndex < b.originalIndex
	})
	rank := 0
	for i := range rows {
		if rows[i].expectedRat != nil {
			rank++
			rows[i].Rank = rank
		}
	}
	return rows, nil
}

func yirShopGroup(r yirShopRow) int {
	switch {
	case r.expectedRat != nil:
		return 0
	case r.hasQuoteWithoutAmount:
		return 1
	default:
		return 2
	}
}

func dashIfEmpty(s string) string {
	if s == "" {
		return "-"
	}
	return s
}
