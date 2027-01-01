// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written novel command.
// pp:data-source live

package cli

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/wikimedia-pageviews/internal/cliutil"
)

type healthMonth struct {
	Month         string   `json:"month"`
	Pageviews     *int64   `json:"pageviews"`
	PageviewsMoM  *float64 `json:"pageviews_mom_pct"`
	UniqueDevices *int64   `json:"unique_devices"`
	ActiveEditors *int64   `json:"editors"`
	EditorsMoM    *float64 `json:"editors_mom_pct"`
	Edits         *int64   `json:"edits"`
	NewUsers      *int64   `json:"new_registered_users"`
}

type healthResult struct {
	Project string        `json:"project"`
	Months  []healthMonth `json:"months"`
	Notes   []string      `json:"notes"`
}

// monthKey normalizes AQS timestamps ("2026110100", "20261101",
// "2026-11-01T00:00:00.000Z") to "2026-11".
func monthKey(ts string) string {
	d := strings.NewReplacer("-", "", "T", "", ":", "").Replace(ts)
	if len(d) < 6 {
		return ""
	}
	return d[:4] + "-" + d[4:6]
}

// collectMonthly walks any AQS response and sums field by month for every
// object that carries a timestamp.
func collectMonthly(raw json.RawMessage, field string) map[string]int64 {
	out := map[string]int64{}
	var v any
	if json.Unmarshal(raw, &v) != nil {
		return out
	}
	var walk func(any)
	walk = func(n any) {
		switch t := n.(type) {
		case map[string]any:
			if ts, ok := t["timestamp"].(string); ok {
				if num, ok := t[field].(float64); ok {
					if k := monthKey(ts); k != "" {
						out[k] += int64(num)
					}
				}
			}
			for _, c := range t {
				walk(c)
			}
		case []any:
			for _, c := range t {
				walk(c)
			}
		}
	}
	walk(v)
	return out
}

func newNovelHealthReportCmd(flags *rootFlags) *cobra.Command {
	var project string
	var months int
	cmd := &cobra.Command{
		Use:         "health-report",
		Short:       "Monthly pageviews, unique devices, editors, edits, and new users for a project in one table",
		Long:        "Joins five AQS endpoints on month for the last --months complete months, one request at a time: pageviews (human agents), unique devices, editors (registered users on content pages), edits, and new registered users. Month-over-month change is shown for pageviews and editors. A metric the API has not loaded yet is null.",
		Example:     "  wikimedia-pageviews-pp-cli health-report --project en.wikipedia --months 6 --agent",
		Args:        cobra.NoArgs,
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if months < 1 || months > 60 {
				return usageErr(fmt.Errorf("--months must be between 1 and 60"))
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "health-report")
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			now := time.Now().UTC()
			endExcl := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
			start := endExcl.AddDate(0, -months, 0)
			lastDay := endExcl.AddDate(0, 0, -1)
			p := cliutil.EscapePathParam(project)
			s8, e8 := start.Format(aqsDay), lastDay.Format(aqsDay)
			type source struct{ name, path, field string }
			sources := []source{
				{"pageviews", "/metrics/pageviews/aggregate/" + p + "/all-access/user/monthly/" + s8 + "00/" + e8 + "00", "views"},
				{"unique_devices", "/metrics/unique-devices/" + p + "/all-sites/monthly/" + s8 + "/" + e8, "devices"},
				{"editors", "/metrics/editors/aggregate/" + p + "/user/content/all-activity-levels/monthly/" + s8 + "/" + endExcl.Format(aqsDay), "editors"},
				{"edits", "/metrics/edits/aggregate/" + p + "/all-editor-types/all-page-types/monthly/" + s8 + "/" + endExcl.Format(aqsDay), "edits"},
				{"new_registered_users", "/metrics/registered-users/new/" + p + "/monthly/" + s8 + "/" + endExcl.Format(aqsDay), "new_registered_users"},
			}
			data := map[string]map[string]int64{}
			res := healthResult{Project: project, Notes: []string{}}
			for _, s := range sources {
				raw, err := c.Get(cmd.Context(), s.path, nil)
				if err != nil {
					if isNotFound(err) {
						res.Notes = append(res.Notes, s.name+": no data returned (404)")
						data[s.name] = map[string]int64{}
						continue
					}
					return fmt.Errorf("%s: %w", s.name, err)
				}
				data[s.name] = collectMonthly(raw, s.field)
			}
			empty := 0
			for _, s := range sources {
				if len(data[s.name]) == 0 {
					empty++
				}
			}
			if empty == len(sources) {
				return notFoundErr(fmt.Errorf("no metrics for project %q in %s to %s (check the project domain, e.g. en.wikipedia)", project, start.Format("2006-01"), lastDay.Format("2006-01")))
			}
			get := func(name, k string) *int64 {
				if v, ok := data[name][k]; ok {
					return &v
				}
				return nil
			}
			var rows [][]string
			cell := func(v *int64) string {
				if v == nil {
					return "-"
				}
				return i64(*v)
			}
			for m := start; m.Before(endExcl); m = m.AddDate(0, 1, 0) {
				k := m.Format("2006-01")
				hm := healthMonth{Month: k, Pageviews: get("pageviews", k), UniqueDevices: get("unique_devices", k), ActiveEditors: get("editors", k), Edits: get("edits", k), NewUsers: get("new_registered_users", k)}
				if n := len(res.Months); n > 0 {
					prev := res.Months[n-1]
					if hm.Pageviews != nil && prev.Pageviews != nil {
						hm.PageviewsMoM = pctChange(*hm.Pageviews, *prev.Pageviews)
					}
					if hm.ActiveEditors != nil && prev.ActiveEditors != nil {
						hm.EditorsMoM = pctChange(*hm.ActiveEditors, *prev.ActiveEditors)
					}
				}
				res.Months = append(res.Months, hm)
				rows = append(rows, []string{k, cell(hm.Pageviews), fmtPct(hm.PageviewsMoM), cell(hm.UniqueDevices), cell(hm.ActiveEditors), fmtPct(hm.EditorsMoM), cell(hm.Edits), cell(hm.NewUsers)})
			}
			if err := emit(cmd, flags, res, []string{"MONTH", "PAGEVIEWS", "PV_MOM", "DEVICES", "EDITORS", "ED_MOM", "EDITS", "NEW_USERS"}, rows); err != nil {
				return err
			}
			if !wantJSON(cmd, flags) {
				for _, n := range res.Notes {
					fmt.Fprintln(cmd.ErrOrStderr(), "note: "+n)
				}
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&project, "project", "en.wikipedia", "Wikimedia project domain, e.g. en.wikipedia")
	cmd.Flags().IntVar(&months, "months", 6, "Number of complete months to report (1-60)")
	return cmd
}
