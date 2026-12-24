// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"

	"github.com/spf13/cobra"
)

type versionCheckRow struct {
	Accession     string `json:"accession"`
	Status        string `json:"status"`
	ModelID       string `json:"model_id,omitempty"`
	Pinned        *int   `json:"pinned"`
	LatestVersion *int   `json:"latest_version,omitempty"`
	AllVersions   []int  `json:"all_versions,omitempty"`
	PinnedCifFile string `json:"pinned_cif_file,omitempty"`
	LatestCifURL  string `json:"latest_cif_url,omitempty"`
	Error         string `json:"error,omitempty"`
}

// versionCheckKeepFields are the row fields --agent/--compact must keep; the
// version details and pinned file names are absent on missing/error rows.
var versionCheckKeepFields = []string{"accession", "status", "model_id", "pinned", "latest_version", "all_versions", "pinned_cif_file", "latest_cif_url", "error"}

type versionCheckResult struct {
	Pinned        *int              `json:"pinned"`
	Results       []versionCheckRow `json:"results"`
	Current       int               `json:"current"`
	Behind        int               `json:"behind"`
	Missing       int               `json:"missing"`
	Other         int               `json:"other"`
	FetchFailures []versionCheckRow `json:"fetch_failures"`
}

// classifyVersion compares a pinned version with a model's published versions.
func classifyVersion(pinned *int, latest *int, all []int) string {
	if latest == nil {
		return "unknown"
	}
	if pinned == nil {
		return "current"
	}
	if *pinned == *latest {
		return "current"
	}
	if *pinned > *latest {
		return "pin_ahead"
	}
	for _, v := range all {
		if v == *pinned {
			return "behind"
		}
	}
	return "pin_unpublished"
}

func versionedCifName(modelID string, v int) string {
	return fmt.Sprintf("%s-model_v%d.cif", modelID, v)
}

func newNovelVersionCheckCmd(flags *rootFlags) *cobra.Command {
	var pin, file string
	cmd := &cobra.Command{
		Use:   "version-check [accession...]",
		Short: "See which accessions in a set have a newer model version than the one you pinned, and get the version-correct file names.",
		Long: "Compare each accession's latest AlphaFold model version with --pin (the version your results were built on).\n" +
			"Use this command to detect model-version changes across an accession set. Do NOT use it to fetch models or URLs; use 'batch' or 'files' instead.",
		Example: strings.Trim(`
  alphafold-db-pp-cli version-check P00520 Q5VSL9 --pin 4 --agent
  alphafold-db-pp-cli version-check --file genes.txt --pin 4 --csv`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "a=P00520;b=Q5VSL9;--pin=4"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "version-check")
			}
			var pinned *int
			if strings.TrimSpace(pin) != "" {
				v, err := strconv.Atoi(strings.TrimPrefix(strings.ToLower(strings.TrimSpace(pin)), "v"))
				if err != nil || v < 1 {
					return usageErr(fmt.Errorf("--pin must be a model version number like 4 or v4"))
				}
				pinned = &v
			}
			accs, err := readAccessionList(args, file, os.Stdin)
			if err != nil {
				return usageErr(err)
			}
			if len(accs) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("at least one accession (or --file) is required"))
			}
			for _, a := range accs {
				if _, err := normalizeQualifier(a); err != nil {
					return usageErr(err)
				}
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			rows := make([]versionCheckRow, len(accs))
			var wg sync.WaitGroup
			sem := make(chan struct{}, 4)
			for i, acc := range accs {
				wg.Add(1)
				go func(i int, acc string) {
					defer wg.Done()
					sem <- struct{}{}
					defer func() { <-sem }()
					row := versionCheckRow{Accession: acc, Pinned: pinned}
					preds, err := fetchPredictions(cmd.Context(), c, acc)
					switch {
					case err != nil:
						row.Status = "error"
						row.Error = err.Error()
					case len(preds) == 0:
						row.Status = "missing"
					default:
						p, _ := canonicalPrediction(preds, acc)
						row.ModelID = p.id()
						row.LatestVersion = p.LatestVersion
						row.AllVersions = p.AllVersions
						row.LatestCifURL = p.CifURL
						row.Status = classifyVersion(pinned, p.LatestVersion, p.AllVersions)
						if pinned != nil && (row.Status == "current" || row.Status == "behind") {
							row.PinnedCifFile = versionedCifName(p.id(), *pinned)
						}
					}
					rows[i] = row
				}(i, acc)
			}
			wg.Wait()
			res := versionCheckResult{Pinned: pinned, Results: make([]versionCheckRow, 0, len(rows)), FetchFailures: make([]versionCheckRow, 0)}
			for _, r := range rows {
				switch r.Status {
				case "error":
					res.FetchFailures = append(res.FetchFailures, r)
					continue
				case "current":
					res.Current++
				case "behind", "pin_unpublished":
					res.Behind++
				case "missing":
					res.Missing++
				default:
					res.Other++
				}
				res.Results = append(res.Results, r)
			}
			if n := len(res.FetchFailures); n > 0 {
				if n == len(accs) {
					return apiErr(fmt.Errorf("all %d lookups failed; first error: %s", n, res.FetchFailures[0].Error))
				}
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: %d of %d lookups failed; counts cover the remaining %d accessions\n", n, len(accs), len(accs)-n)
			}
			if flags.csv {
				// CSV keeps failed rows (status "error" with the error text) so callers can retry them.
				return printJSONFilteredKeep(cmd.OutOrStdout(), append(append([]versionCheckRow{}, res.Results...), res.FetchFailures...), flags, versionCheckKeepFields...)
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFilteredKeep(cmd.OutOrStdout(), res, flags, versionCheckKeepFields...)
			}
			table := make([][]string, 0, len(res.Results))
			for _, r := range res.Results {
				table = append(table, []string{r.Accession, r.Status, r.ModelID, intPtrString(r.Pinned), intPtrString(r.LatestVersion)})
			}
			if err := flags.printTable(cmd, []string{"ACCESSION", "STATUS", "MODEL", "PINNED", "LATEST"}, table); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "\n%d current, %d behind, %d missing, %d failed\n", res.Current, res.Behind, res.Missing, len(res.FetchFailures))
			return nil
		},
	}
	cmd.Flags().StringVar(&pin, "pin", "", "Model version your results were built on (for example 4); without it every found model reports current")
	cmd.Flags().StringVar(&file, "file", "", "Read accessions from a file (one per line, CSV/TSV, or FASTA headers); '-' reads stdin")
	return cmd
}
