// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source local

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/mvanhorn/printing-press-library/library/food-and-dining/openbrewerydb/internal/store"

	"github.com/spf13/cobra"
)

type changeRow struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	City    string `json:"city"`
	State   string `json:"state_province"`
	Country string `json:"country"`
	Type    string `json:"brewery_type"`
	Was     string `json:"was,omitempty"`
	Detail  string `json:"detail,omitempty"`
}

type changesView struct {
	BaselineSavedAt string      `json:"baseline_saved_at,omitempty"`
	BaselineCount   int         `json:"baseline_count"`
	CurrentCount    int         `json:"current_count"`
	AddedCount      int         `json:"added_count"`
	RemovedCount    int         `json:"removed_count"`
	ClosedCount     int         `json:"closed_count"`
	TypeChangedCnt  int         `json:"type_changed_count"`
	MovedCount      int         `json:"moved_count"`
	Truncated       bool        `json:"truncated"`
	Added           []changeRow `json:"added"`
	Removed         []changeRow `json:"removed"`
	Closed          []changeRow `json:"closed"`
	TypeChanged     []changeRow `json:"type_changed"`
	Moved           []changeRow `json:"moved"`
	SavedBaseline   bool        `json:"saved_baseline"`
	Partial         bool        `json:"partial_mirror"`
	Note            string      `json:"note,omitempty"`
}

func toChangeRow(b brewery) changeRow {
	return changeRow{ID: b.ID, Name: b.Name, City: b.City, State: b.StateProvince, Country: b.Country, Type: b.BreweryType}
}

// diffBreweries compares a baseline snapshot with the current rows.
func diffBreweries(base, cur map[string]brewery, limit int) changesView {
	v := changesView{BaselineCount: len(base), CurrentCount: len(cur),
		Added: []changeRow{}, Removed: []changeRow{}, Closed: []changeRow{}, TypeChanged: []changeRow{}, Moved: []changeRow{}}
	add := func(list *[]changeRow, r changeRow) {
		if limit <= 0 || len(*list) < limit {
			*list = append(*list, r)
		} else {
			v.Truncated = true
		}
	}
	ids := make([]string, 0, len(cur))
	for id := range cur {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		c := cur[id]
		b, ok := base[id]
		if !ok {
			v.AddedCount++
			add(&v.Added, toChangeRow(c))
			continue
		}
		if c.BreweryType != b.BreweryType {
			r := toChangeRow(c)
			r.Was = b.BreweryType
			if c.BreweryType == "closed" {
				v.ClosedCount++
				add(&v.Closed, r)
			} else {
				v.TypeChangedCnt++
				add(&v.TypeChanged, r)
			}
		}
		// An address filled in where there was none is a geocode fill-in,
		// not a move, so only compare when both sides have a value.
		ca, ba := strOrEmpty(c.Address1), strOrEmpty(b.Address1)
		moved := (ca != "" && ba != "" && ca != ba) || (c.City != "" && b.City != "" && c.City != b.City)
		detail := ""
		if c.hasCoords() && b.hasCoords() {
			if d := haversineKm(*b.Latitude, *b.Longitude, *c.Latitude, *c.Longitude); d > 0.1 {
				moved = true
				detail = fmt.Sprintf("moved %.2f km", d)
			}
		}
		if moved {
			r := toChangeRow(c)
			var parts []string
			for _, part := range []string{strings.TrimSpace(strOrEmpty(b.Address1)), strings.TrimSpace(b.City)} {
				if part != "" {
					parts = append(parts, part)
				}
			}
			r.Was = strings.Join(parts, ", ")
			r.Detail = detail
			v.MovedCount++
			add(&v.Moved, r)
		}
	}
	rids := make([]string, 0)
	for id := range base {
		if _, ok := cur[id]; !ok {
			rids = append(rids, id)
		}
	}
	sort.Strings(rids)
	for _, id := range rids {
		v.RemovedCount++
		add(&v.Removed, toChangeRow(base[id]))
	}
	return v
}

// readBaseline loads the saved baseline. A missing table means no baseline.
func readBaseline(ctx context.Context, db *store.Store) (map[string]brewery, string, error) {
	out := map[string]brewery{}
	rows, err := db.DB().QueryContext(ctx, `SELECT data, saved_at FROM brewery_baseline`)
	if err != nil {
		if strings.Contains(err.Error(), "no such table") {
			return out, "", nil
		}
		return nil, "", fmt.Errorf("reading baseline: %w", err)
	}
	savedAt := ""
	for rows.Next() {
		var data, at string
		if err := rows.Scan(&data, &at); err != nil {
			_ = rows.Close()
			return nil, "", fmt.Errorf("scanning baseline: %w", err)
		}
		var b brewery
		if json.Unmarshal([]byte(data), &b) == nil && b.ID != "" {
			out[b.ID] = b
		}
		savedAt = at
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, "", err
	}
	if err := rows.Close(); err != nil {
		return nil, "", err
	}
	return out, savedAt, nil
}

func saveBaseline(ctx context.Context, cur []brewery) error {
	db, err := store.OpenWithContext(ctx, defaultDBPath("openbrewerydb-pp-cli"))
	if err != nil {
		return fmt.Errorf("opening local store for write: %w", err)
	}
	defer db.Close()
	tx, err := db.DB().BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM brewery_baseline`); err != nil {
		_ = tx.Rollback()
		return fmt.Errorf("clearing baseline: %w", err)
	}
	stmt, err := tx.PrepareContext(ctx, `INSERT INTO brewery_baseline (id, data, saved_at) VALUES (?, ?, ?)`)
	if err != nil {
		_ = tx.Rollback()
		return err
	}
	now := time.Now().UTC().Format(time.RFC3339)
	for _, b := range cur {
		data, _ := json.Marshal(b)
		if _, err := stmt.ExecContext(ctx, b.ID, string(data), now); err != nil {
			_ = stmt.Close()
			_ = tx.Rollback()
			return fmt.Errorf("writing baseline: %w", err)
		}
	}
	_ = stmt.Close()
	return tx.Commit()
}

func newNovelChangesCmd(flags *rootFlags) *cobra.Command {
	var save bool
	var limit int

	cmd := &cobra.Command{
		Use:   "changes",
		Short: "What was added, removed, closed or moved since your saved baseline sync.",
		Long: strings.Trim(`
Diffs the currently synced breweries against a saved baseline snapshot and lists
breweries that were added, removed, changed to closed, changed type, or moved
(address change or coordinates shifted by more than 100 m).

Workflow: 'sync --resources breweries --full', then 'changes --save-baseline'
once. After each later 'sync --resources breweries --full' (a full sync prunes
breweries removed upstream), run 'changes' to see what moved, then
'--save-baseline' again to roll the baseline forward. A baseline is only saved
from a completed full sync. --save-baseline writes only to the local store.`, "\n"),
		Example: strings.Trim(`
  openbrewerydb-pp-cli changes
  openbrewerydb-pp-cli changes --save-baseline
  openbrewerydb-pp-cli changes --limit 20 --agent --select added,closed`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":              "false",
			"mcp:read-only-unless-flags": "save-baseline",
			"pp:data-source":             "local",
			"pp:preview-happy-path":      "true",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if limit < 0 {
				return usageErr(fmt.Errorf("--limit must be 0 (no limit) or more"))
			}
			// Preview only after every input check, so --dry-run rejects what a real run would.
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "changes")
			}
			ctx := cmd.Context()
			rows, db, ok, err := loadLocalBreweries(ctx)
			if err != nil {
				return err
			}
			if !ok {
				noMirrorHint(cmd.ErrOrStderr())
				v := diffBreweries(nil, nil, limit)
				v.Note = "no local mirror; run: openbrewerydb-pp-cli sync --resources breweries --full"
				v.Partial = true
				return emitChanges(cmd, flags, v)
			}
			if !hintIfUnsynced(cmd, db, breweryResource) {
				hintIfStale(cmd, db, breweryResource, flags.maxAge)
			}
			partial := !mirrorComplete(ctx, db)
			base, savedAt, err := readBaseline(ctx, db)
			_ = db.Close()
			if err != nil {
				return err
			}
			cur := make(map[string]brewery, len(rows))
			for _, b := range rows {
				if b.ID != "" {
					cur[b.ID] = b
				}
			}
			var v changesView
			if savedAt == "" {
				v = diffBreweries(map[string]brewery{}, map[string]brewery{}, limit)
				v.CurrentCount = len(cur)
				v.Note = "no baseline saved yet; run 'openbrewerydb-pp-cli changes --save-baseline' after a full sync, then compare after the next 'sync --resources breweries --full'"
			} else {
				v = diffBreweries(base, cur, limit)
				v.BaselineSavedAt = savedAt
			}
			v.Partial = partial
			if partial && savedAt != "" {
				v.Note = "partial data: the last breweries sync did not complete, so added/removed counts compare a partial store; run 'sync --resources breweries --full' first"
			}
			if save {
				if partial {
					return usageErr(fmt.Errorf("refusing to save a baseline from an incomplete local store; run 'openbrewerydb-pp-cli sync --resources breweries --full' first"))
				}
				if len(rows) == 0 {
					return fmt.Errorf("refusing to save an empty baseline; run sync first")
				}
				if err := saveBaseline(ctx, rows); err != nil {
					return err
				}
				v.SavedBaseline = true
				if savedAt == "" {
					v.Note = fmt.Sprintf("baseline saved with %d breweries; run 'changes' after your next 'sync --resources breweries --full'", len(rows))
				}
			}
			return emitChanges(cmd, flags, v)
		},
	}
	cmd.Flags().BoolVar(&save, "save-baseline", false, "After reporting, save the current synced breweries as the new baseline (local store only)")
	cmd.Flags().IntVar(&limit, "limit", 50, "Maximum rows per change list (0 = no limit)")
	return cmd
}

func emitChanges(cmd *cobra.Command, flags *rootFlags, v changesView) error {
	if !wantsHumanTable(cmd.OutOrStdout(), flags) {
		return printJSONFiltered(cmd.OutOrStdout(), v, flags)
	}
	w := cmd.OutOrStdout()
	if v.Note != "" {
		fmt.Fprintln(w, v.Note)
	}
	fmt.Fprintf(w, "baseline %d (%s) -> current %d: +%d added, -%d removed, %d closed, %d type changes, %d moved\n",
		v.BaselineCount, v.BaselineSavedAt, v.CurrentCount, v.AddedCount, v.RemovedCount, v.ClosedCount, v.TypeChangedCnt, v.MovedCount)
	print := func(label string, rows []changeRow) {
		for _, r := range rows {
			fmt.Fprintf(w, "  %-8s %s (%s, %s) %s %s\n", label, r.Name, r.City, r.State, r.Was, r.Detail)
		}
	}
	print("added", v.Added)
	print("removed", v.Removed)
	print("closed", v.Closed)
	print("type", v.TypeChanged)
	print("moved", v.Moved)
	return nil
}
