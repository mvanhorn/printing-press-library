// Copyright 2026 Josselin and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source local

package cli

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
)

type manifestRow struct {
	JobID        string  `json:"job_id"`
	URL          string  `json:"url"`
	CanonicalURL string  `json:"canonical_url"`
	Endpoint     string  `json:"endpoint"`
	Status       string  `json:"status"`
	Title        string  `json:"title"`
	Channel      string  `json:"channel"`
	Duration     float64 `json:"duration"`
	Extractor    string  `json:"extractor"`
	UploadDate   string  `json:"upload_date"`
	Filesize     int64   `json:"filesize"`
	ResponseURL  string  `json:"response_url"`
	LocalPath    string  `json:"local_path"`
	SHA256       string  `json:"sha256"`
	Bytes        int64   `json:"bytes"`
	CompletedAt  string  `json:"completed_at"`
}

var manifestColumns = []string{"job_id", "url", "canonical_url", "endpoint", "status", "title", "channel", "duration",
	"extractor", "upload_date", "filesize", "response_url", "local_path", "sha256", "bytes", "completed_at"}

// csvSafe stops spreadsheet apps from running a cell that starts like a formula.
func csvSafe(v string) string {
	if v != "" && strings.ContainsRune("=+-@\t\r", rune(v[0])) {
		return "'" + v
	}
	return v
}

func (r manifestRow) record() []string {
	return []string{csvSafe(r.JobID), csvSafe(r.URL), csvSafe(r.CanonicalURL), r.Endpoint, r.Status, csvSafe(r.Title), csvSafe(r.Channel),
		strconv.FormatFloat(r.Duration, 'f', -1, 64), r.Extractor, r.UploadDate, strconv.FormatInt(r.Filesize, 10),
		csvSafe(r.ResponseURL), csvSafe(r.LocalPath), r.SHA256, strconv.FormatInt(r.Bytes, 10), r.CompletedAt}
}

func newNovelManifestCmd(flags *rootFlags) *cobra.Command {
	var flagSince, flagFormat, flagStatus string
	var flagSavedOnly bool

	cmd := &cobra.Command{
		Use:   "manifest",
		Short: "Export one row per downloaded file with its source URL, title, channel, duration, local path and sha256.",
		Long: `Join local job history with cached metadata into one row per download: source
URL, title, channel, duration, platform, upload date, file size, hosted URL,
local path and sha256 of the saved file. Ready to ship next to a dataset or an
archive. Completed jobs only unless --status says otherwise.

Use this command to produce a file-to-metadata manifest of completed downloads.
Do NOT use it for raw job rows with every field; use 'history --json' instead.`,
		Example: `  huntapi-pp-cli manifest --since 7d --format jsonl
  huntapi-pp-cli manifest --saved-only --format csv > manifest.csv`,
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "local",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "manifest")
			}
			format := strings.ToLower(firstNonEmpty(flagFormat, "json"))
			if flags.csv {
				format = "csv"
			} else if flags.asJSON && format == "jsonl" {
				format = "json" // --json asks for one JSON document
			}
			switch format {
			case "json", "jsonl", "csv":
			default:
				return usageErr(fmt.Errorf("invalid --format %q: use json, jsonl or csv", flagFormat))
			}
			since, err := parseSinceFlag(flagSince)
			if err != nil {
				return err
			}
			statuses, err := normalizeStatuses(splitList(firstNonEmpty(flagStatus, "completed")))
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			rows := make([]manifestRow, 0)
			db, err := openHuntStoreIfPresent(ctx)
			if err != nil {
				return err
			}
			if db == nil {
				fmt.Fprintf(cmd.ErrOrStderr(), "no local history yet at %s\nrun: huntapi-pp-cli download <url> --save DIR to record downloads\n", huntDBPath())
			} else {
				defer db.Close()
				jobs, err := listHuntJobs(ctx, db, huntJobFilter{Statuses: statuses, Since: since})
				if err != nil {
					return err
				}
				for _, j := range jobs {
					if flagSavedOnly && j.LocalPath == "" {
						continue
					}
					r := manifestRow{JobID: j.ID, URL: j.Query, CanonicalURL: j.CanonicalURL, Endpoint: j.Endpoint, Status: j.Status,
						Title: j.Title, Channel: j.Channel, Duration: j.Duration, Extractor: j.Extractor, ResponseURL: j.ResponseURL,
						LocalPath: j.LocalPath, SHA256: j.SHA256, Bytes: j.Bytes, CompletedAt: j.CompletedAt}
					if m, ok, _ := getHuntMetadata(ctx, db, j.CanonicalURL); ok {
						r.Title = firstNonEmpty(r.Title, m.Title)
						r.Channel = firstNonEmpty(r.Channel, m.Channel)
						r.Extractor = firstNonEmpty(r.Extractor, m.Extractor)
						r.UploadDate = m.UploadDate
						r.Filesize = m.Filesize
						if r.Duration == 0 {
							r.Duration = m.Duration
						}
					}
					rows = append(rows, r)
				}
			}

			w := cmd.OutOrStdout()
			switch format {
			case "csv":
				cw := csv.NewWriter(w)
				_ = cw.Write(manifestColumns)
				for _, r := range rows {
					_ = cw.Write(r.record())
				}
				cw.Flush()
				return cw.Error()
			case "jsonl":
				if len(rows) == 0 && db != nil {
					fmt.Fprintln(cmd.ErrOrStderr(), "no downloads match")
				}
				enc := json.NewEncoder(w)
				for _, r := range rows {
					if err := enc.Encode(r); err != nil {
						return err
					}
				}
				return nil
			}
			table := make([]map[string]any, 0, len(rows))
			for _, r := range rows {
				table = append(table, toRow(r, "job_id", "title", "duration", "extractor", "local_path", "url"))
			}
			return emitResult(cmd, flags, rows, table, "no downloads match")
		},
	}
	cmd.Flags().StringVar(&flagSince, "since", "", "Only jobs submitted in this window: 7d, 2w or a date (2026-12-01)")
	cmd.Flags().StringVar(&flagFormat, "format", "json", "Output format: json, jsonl or csv")
	cmd.Flags().StringVar(&flagStatus, "status", "completed", "Statuses to include, comma-separated (completed, failed, pending or API statuses)")
	cmd.Flags().BoolVar(&flagSavedOnly, "saved-only", false, "Only downloads saved to disk (with local_path and sha256)")
	return cmd
}
