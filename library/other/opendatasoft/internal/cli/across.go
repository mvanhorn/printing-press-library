// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/other/opendatasoft/internal/client"
	"github.com/mvanhorn/printing-press-library/library/other/opendatasoft/internal/cliutil"
	"github.com/mvanhorn/printing-press-library/library/other/opendatasoft/internal/config"
)

type acrossRow struct {
	Portal       string `json:"portal"`
	DatasetID    string `json:"dataset_id"`
	Title        string `json:"title"`
	Publisher    string `json:"publisher,omitempty"`
	RecordsCount int64  `json:"records_count"`
	Modified     string `json:"modified,omitempty"`
}

type acrossPortalTotal struct {
	Portal     string `json:"portal"`
	TotalCount int64  `json:"total_count"`
}

type acrossFailure struct {
	Portal string `json:"portal"`
	Error  string `json:"error"`
}

type acrossView struct {
	Query         string              `json:"query"`
	Portals       []acrossPortalTotal `json:"portals"`
	Datasets      []acrossRow         `json:"datasets"`
	FetchFailures []acrossFailure     `json:"fetch_failures,omitempty"`
}

type acrossPortalResult struct {
	total int64
	rows  []acrossRow
}

// odsqlString quotes s as an ODSQL double-quoted string literal.
func odsqlString(s string) string {
	return `"` + strings.ReplaceAll(strings.ReplaceAll(s, `\`, `\\`), `"`, `\"`) + `"`
}

func newNovelAcrossCmd(flags *rootFlags) *cobra.Command {
	var flagPortals string
	var limit int

	cmd := &cobra.Command{
		Use:   "across [keywords]",
		Short: "Search several Opendatasoft portals at once and get one merged table with a portal column",
		Long: "Run the same full-text catalog search against several Opendatasoft portals in parallel and merge the results. " +
			"A portal that fails is reported under fetch_failures instead of aborting the run.\n\n" +
			"Use this command to search several portals in one call. " +
			"Do NOT use it for a single portal; use 'catalog get-datasets' instead.",
		Example: strings.Trim(`
  opendatasoft-pp-cli across --portals public.opendatasoft.com,opendata.paris.fr velo --agent
  opendatasoft-pp-cli across --portals public.opendatasoft.com,data.opendatasoft.com population --limit 5`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "keywords=population;--portals=public.opendatasoft.com,opendata.paris.fr;--limit=3",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "across")
			}
			query := strings.TrimSpace(strings.Join(args, " "))
			if query == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("keywords are required, e.g. 'across --portals a,b velo'"))
			}
			portals := make([]string, 0)
			seenPortal := map[string]bool{}
			for _, p := range strings.Split(flagPortals, ",") {
				if strings.TrimSpace(p) == "" {
					continue
				}
				base, err := normalizePortalBaseURL(p)
				if err != nil {
					return usageErr(err)
				}
				if seenPortal[base] {
					continue
				}
				seenPortal[base] = true
				portals = append(portals, base)
			}
			if len(portals) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("--portals is required: a comma-separated list of Opendatasoft portal domains"))
			}
			if limit <= 0 || limit > 100 {
				return usageErr(fmt.Errorf("--limit must be between 1 and 100"))
			}
			if cliutil.IsVerifyEnv() {
				return printJSONFiltered(cmd.OutOrStdout(), acrossView{Query: query, Portals: make([]acrossPortalTotal, 0), Datasets: make([]acrossRow, 0)}, flags)
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			cfg, err := config.Load(flags.configPath)
			if err != nil {
				return configErr(err)
			}
			flags.applyTLSFlags(cfg)
			hostOf := func(base string) string {
				return strings.TrimSuffix(strings.TrimPrefix(base, "https://"), "/api/explore/v2.1")
			}
			results, errs := cliutil.FanoutRun(ctx, portals, hostOf,
				func(ctx context.Context, base string) (acrossPortalResult, error) {
					pc := *cfg
					if hostOf(strings.TrimRight(cfg.BaseURL, "/")) != hostOf(base) {
						// Configured credentials, headers, and TLS overrides belong
						// to the configured portal; never send them to other hosts.
						pc.AuthHeaderVal = ""
						pc.Headers = nil
						pc.CACert = ""
						pc.TLSServerName = ""
					}
					pc.BaseURL = base
					c := client.New(&pc, flags.timeout, flags.rateLimit)
					if tlsErr := c.TLSConfigError(); tlsErr != nil {
						return acrossPortalResult{}, tlsErr
					}
					c.NoCache = flags.noCache
					data, err := c.Get(ctx, "/catalog/datasets", map[string]string{
						"where": "search(" + odsqlString(query) + ")",
						"limit": strconv.Itoa(limit),
					})
					if err != nil {
						return acrossPortalResult{}, err
					}
					var page struct {
						TotalCount int64             `json:"total_count"`
						Results    []json.RawMessage `json:"results"`
					}
					if err := json.Unmarshal(data, &page); err != nil {
						return acrossPortalResult{}, fmt.Errorf("decoding catalog page: %w", err)
					}
					res := acrossPortalResult{total: page.TotalCount, rows: make([]acrossRow, 0, len(page.Results))}
					for _, raw := range page.Results {
						ds, err := parseODSDataset(raw)
						if err != nil {
							continue
						}
						res.rows = append(res.rows, acrossRow{Portal: hostOf(base), DatasetID: ds.DatasetID, Title: ds.Title, Publisher: ds.Publisher, RecordsCount: ds.RecordsCount, Modified: ds.Modified})
					}
					return res, nil
				},
				cliutil.WithConcurrency(4),
			)
			view := acrossView{Query: query, Portals: make([]acrossPortalTotal, 0), Datasets: make([]acrossRow, 0)}
			for _, r := range results {
				view.Portals = append(view.Portals, acrossPortalTotal{Portal: r.Source, TotalCount: r.Value.total})
				view.Datasets = append(view.Datasets, r.Value.rows...)
			}
			for _, e := range errs {
				view.FetchFailures = append(view.FetchFailures, acrossFailure{Portal: e.Source, Error: e.Err.Error()})
			}
			if len(errs) > 0 {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: %d of %d portals failed; results cover the remaining %d\n", len(errs), len(portals), len(results))
			}
			if len(results) == 0 {
				_ = printJSONFilteredKeep(cmd.OutOrStdout(), view, flags, "publisher", "modified", "fetch_failures")
				return apiErr(fmt.Errorf("all %d portals failed", len(portals)))
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFilteredKeep(cmd.OutOrStdout(), view, flags, "publisher", "modified", "fetch_failures")
			}
			w := cmd.OutOrStdout()
			for _, p := range view.Portals {
				fmt.Fprintf(w, "%s: %d matching datasets\n", p.Portal, p.TotalCount)
			}
			if len(view.Datasets) == 0 {
				fmt.Fprintf(w, "No datasets matched %q.\n", query)
				return nil
			}
			fmt.Fprintln(w)
			items := make([]map[string]any, 0, len(view.Datasets))
			for _, r := range view.Datasets {
				items = append(items, map[string]any{"portal": r.Portal, "dataset_id": r.DatasetID, "records": r.RecordsCount, "title": r.Title})
			}
			return printAutoTable(w, items)
		},
	}
	cmd.Flags().StringVar(&flagPortals, "portals", "", "Comma-separated Opendatasoft portal domains, e.g. public.opendatasoft.com,opendata.paris.fr")
	cmd.Flags().IntVar(&limit, "limit", 10, "Maximum datasets to return per portal (1-100)")
	return cmd
}
