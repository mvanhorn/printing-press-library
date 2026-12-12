// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/maps/nominatim/internal/cliutil"
)

type freshnessView struct {
	BaseURL         string `json:"base_url"`
	Status          int    `json:"status"`
	Message         string `json:"message"`
	DataUpdated     string `json:"data_updated"`
	AgeSeconds      int64  `json:"age_seconds"`
	Age             string `json:"age"`
	MaxAge          string `json:"max_age"`
	Stale           bool   `json:"stale"`
	SoftwareVersion string `json:"software_version,omitempty"`
	DatabaseVersion string `json:"database_version,omitempty"`
}

// parseAgeDuration accepts Go durations plus day/week suffixes ("2d", "36h", "1w").
func parseAgeDuration(s string) (time.Duration, error) {
	d, err := cliutil.ParseDurationLoose(strings.TrimSpace(s))
	if err != nil || d <= 0 {
		return 0, fmt.Errorf("invalid duration %q: use forms like 48h, 2d or 1w", s)
	}
	return d, nil
}

func newNovelFreshnessCmd(flags *rootFlags) *cobra.Command {
	var flagMaxAge string

	cmd := &cobra.Command{
		Use:   "freshness",
		Short: "Check how old a Nominatim server's OSM data is and exit non-zero when it is older than your threshold.",
		Long: strings.Trim(`
Use this command to check whether a Nominatim instance's data is stale, with a
script-friendly exit code. Do NOT use it for raw server status fields; use
'status' instead.

Reads /status on the configured server (NOMINATIM_BASE_URL or the public
server), computes the age of data_updated and exits 1 when the age is above
--max-age, so cron or CI can alert on stalled replication.

Exit codes: 0 fresh, 1 stale (data older than --max-age, or a /status body
that reports a non-zero status). A server that answers /status with an HTTP
error exits with the usual API error code (5).
`, "\n"),
		Example: strings.Trim(`
  nominatim-pp-cli freshness
  nominatim-pp-cli freshness --max-age 2d --agent
`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "--max-age=30d", "pp:typed-exit-codes": "0,1"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "freshness")
			}
			maxAge, err := parseAgeDuration(flagMaxAge)
			if err != nil {
				return usageErr(err)
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			raw, err := c.GetNoCache(ctx, "/status", map[string]string{"format": "json"})
			if err != nil {
				return classifyAPIError(cmd.ErrOrStderr(), err, flags)
			}
			var st struct {
				Status          int    `json:"status"`
				Message         string `json:"message"`
				DataUpdated     string `json:"data_updated"`
				SoftwareVersion string `json:"software_version"`
				DatabaseVersion string `json:"database_version"`
			}
			if err := json.Unmarshal(raw, &st); err != nil {
				return fmt.Errorf("decoding /status response: %w", err)
			}
			if st.DataUpdated == "" {
				return apiErr(fmt.Errorf("server status %d (%s) did not report data_updated", st.Status, st.Message))
			}
			updated, err := time.Parse(time.RFC3339, st.DataUpdated)
			if err != nil {
				return apiErr(fmt.Errorf("parsing data_updated %q: %w", st.DataUpdated, err))
			}
			age := time.Since(updated)
			if age < 0 {
				age = 0
			}
			view := freshnessView{
				BaseURL: c.BaseURL, Status: st.Status, Message: st.Message, DataUpdated: st.DataUpdated,
				AgeSeconds: int64(age.Seconds()), Age: age.Round(time.Minute).String(), MaxAge: maxAge.String(),
				Stale: age > maxAge || st.Status != 0, SoftwareVersion: st.SoftwareVersion, DatabaseVersion: st.DatabaseVersion,
			}
			if err := printJSONFiltered(cmd.OutOrStdout(), view, flags); err != nil {
				return err
			}
			if view.Stale {
				// Monitoring jobs need the report most when the data is stale.
				if derr := deliverBeforeFailure(flags); derr != nil {
					return derr
				}
				return &cliError{code: 1, err: fmt.Errorf("data at %s is %s old (max %s, status %d)", c.BaseURL, view.Age, view.MaxAge, st.Status)}
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&flagMaxAge, "max-age", "48h", "Maximum acceptable data age (e.g. 48h, 2d, 90m); older data exits 1")
	return cmd
}
