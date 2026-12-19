// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source local

package cli

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/productivity/languagetool/internal/lt"
)

func newNovelReportCmd(flags *rootFlags) *cobra.Command {
	var format, run string
	cmd := &cobra.Command{
		Use:   "report",
		Short: "Render the last check run as GitHub annotations, SARIF, JUnit or checkstyle.",
		Long: strings.Trim(`
Use this command to convert an already-stored check run into a CI-native report
format. Do NOT use it to run a new check; use check (or changed / baseline diff)
first, then report.

Formats: github (::error/::warning workflow commands), sarif (2.1.0 for code
scanning), junit, checkstyle, lint (file:line:col). Spelling and grammar
matches are errors; style and other issue types are warnings.`, "\n"),
		Example: strings.Trim(`
  languagetool-pp-cli report --format github
  languagetool-pp-cli report --format sarif --run 12 > languagetool.sarif`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "local"},
		RunE: func(cmd *cobra.Command, args []string) error {
			valid := false
			for _, f := range lt.ReportFormats {
				if f == strings.ToLower(format) {
					valid = true
				}
			}
			if !valid {
				return usageErr(fmt.Errorf("--format must be one of %s", strings.Join(lt.ReportFormats, ", ")))
			}
			var runID int64
			if run != "" && run != "last" {
				var parseErr error
				runID, parseErr = strconv.ParseInt(run, 10, 64)
				if parseErr != nil || runID <= 0 {
					return usageErr(fmt.Errorf("--run must be 'last' or a positive run id, got %q", run))
				}
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "report")
			}
			dbPath := defaultDBPath("languagetool-pp-cli")
			if _, statErr := os.Stat(dbPath); os.IsNotExist(statErr) {
				fmt.Fprintf(cmd.ErrOrStderr(), "no local history at %s\nrun: languagetool-pp-cli check <file> first\n", dbPath)
				if wantsMachineOutput(flags) {
					return printJSONFiltered(cmd.OutOrStdout(), map[string]any{"run_id": 0, "format": format, "matches": 0, "report": ""}, flags)
				}
				return nil
			}
			st, err := openLTStore(cmd.Context())
			if err != nil {
				return err
			}
			defer st.Close()
			id := runID
			if id == 0 {
				id, err = lt.LatestRunID(cmd.Context(), st.DB())
				if err != nil {
					return storeErr(err)
				}
			}
			if id == 0 {
				fmt.Fprintln(cmd.ErrOrStderr(), "no stored check runs yet; run 'languagetool-pp-cli check <file>' first")
				if wantsMachineOutput(flags) {
					return printJSONFiltered(cmd.OutOrStdout(), map[string]any{"run_id": 0, "format": format, "matches": 0, "report": ""}, flags)
				}
				return nil
			}
			info, err := lt.GetRun(cmd.Context(), st.DB(), id)
			if errors.Is(err, lt.ErrRunNotFound) {
				return notFoundErr(err)
			}
			if err != nil {
				return storeErr(err)
			}
			diags, err := lt.RunDiags(cmd.Context(), st.DB(), id)
			if err != nil {
				return storeErr(err)
			}
			text, err := lt.Render(format, diags)
			if err != nil {
				return usageErr(err)
			}
			if wantsMachineOutput(flags) {
				return printJSONFiltered(cmd.OutOrStdout(), map[string]any{"run_id": info.ID, "run": info, "format": format, "matches": len(diags), "report": text}, flags)
			}
			fmt.Fprint(cmd.OutOrStdout(), text)
			return nil
		},
	}
	cmd.Flags().StringVar(&format, "format", "github", "Output format: github, sarif, junit, checkstyle or lint")
	cmd.Flags().StringVar(&run, "run", "last", "Stored run id to render, or 'last'")
	return cmd
}
