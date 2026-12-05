// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-authored novel command: diff the product catalog against the last snapshot.
// pp:data-source live

package cli

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/payments/coinbase-exchange/internal/store"
)

type listingChange struct {
	ProductID string `json:"product_id"`
	Field     string `json:"field"`
	From      string `json:"from"`
	To        string `json:"to"`
}

type listingsView struct {
	Baseline           bool            `json:"baseline"`
	ComparedAt         string          `json:"compared_at"`
	PreviousSnapshotAt string          `json:"previous_snapshot_at,omitempty"`
	TotalProducts      int             `json:"total_products"`
	Added              []string        `json:"added"`
	Removed            []string        `json:"removed"`
	Changed            []listingChange `json:"changed"`
	Saved              bool            `json:"saved"`
	Note               string          `json:"note,omitempty"`
}

// listingFields are the catalog fields whose changes matter for routing.
func listingFields(p productMeta) map[string]string {
	return map[string]string{
		"status":           p.Status,
		"trading_disabled": fmt.Sprint(p.TradingDisabled),
		"cancel_only":      fmt.Sprint(p.CancelOnly),
		"post_only":        fmt.Sprint(p.PostOnly),
		"limit_only":       fmt.Sprint(p.LimitOnly),
		"auction_mode":     fmt.Sprint(p.AuctionMode),
		"min_market_funds": p.MinMarketFunds,
	}
}

// diffListings compares two catalogs keyed by product ID.
func diffListings(prev, cur map[string]productMeta) ([]string, []string, []listingChange) {
	added, removed := make([]string, 0), make([]string, 0)
	changed := make([]listingChange, 0)
	for _, id := range sortedKeys(cur) {
		old, ok := prev[id]
		if !ok {
			added = append(added, id)
			continue
		}
		of, nf := listingFields(old), listingFields(cur[id])
		for _, k := range sortedKeys(nf) {
			if of[k] != nf[k] {
				changed = append(changed, listingChange{ProductID: id, Field: k, From: of[k], To: nf[k]})
			}
		}
	}
	for _, id := range sortedKeys(prev) {
		if _, ok := cur[id]; !ok {
			removed = append(removed, id)
		}
	}
	return added, removed, changed
}

func loadLatestSnapshot(ctx context.Context, db *sql.DB) (string, map[string]productMeta, error) {
	var takenAt sql.NullString
	if err := db.QueryRowContext(ctx, `SELECT MAX(taken_at) FROM cbx_product_snapshots`).Scan(&takenAt); err != nil {
		return "", nil, err
	}
	out := map[string]productMeta{}
	if !takenAt.Valid {
		return "", out, nil
	}
	rows, err := db.QueryContext(ctx, `SELECT data FROM cbx_product_snapshots WHERE taken_at = ?`, takenAt.String)
	if err != nil {
		return "", nil, err
	}
	raws := make([]string, 0)
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			_ = rows.Close()
			return "", nil, err
		}
		raws = append(raws, s)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return "", nil, err
	}
	_ = rows.Close()
	for _, s := range raws {
		var p productMeta
		if json.Unmarshal([]byte(s), &p) == nil && p.ID != "" {
			out[p.ID] = p
		}
	}
	return takenAt.String, out, nil
}

func saveSnapshot(ctx context.Context, db *sql.DB, takenAt string, products []productMeta) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for _, p := range products {
		b, err := json.Marshal(p)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT OR REPLACE INTO cbx_product_snapshots (taken_at, product_id, data) VALUES (?, ?, ?)`, takenAt, p.ID, string(b)); err != nil {
			return err
		}
	}
	// Keep the latest 30 snapshots so the table stays small.
	if _, err := tx.ExecContext(ctx, `DELETE FROM cbx_product_snapshots WHERE taken_at NOT IN (SELECT DISTINCT taken_at FROM cbx_product_snapshots ORDER BY taken_at DESC LIMIT 30)`); err != nil {
		return err
	}
	return tx.Commit()
}

func newNovelListingsCmd(flags *rootFlags) *cobra.Command {
	var flagNoSave bool
	var dbPath string

	cmd := &cobra.Command{
		Use:   "listings",
		Short: "Show pairs added, removed, or changed (status, cancel-only, min funds) since the last check",
		Long: `Fetch the live product catalog and diff it against the last snapshot stored
locally: new pairs, removed pairs, and changes to status, trading_disabled,
cancel_only, post_only, limit_only, auction_mode and min_market_funds. The new
catalog is saved as the next snapshot unless --no-save is set. The first run
records a baseline and reports no changes.`,
		Example: strings.Trim(`
  coinbase-exchange-pp-cli listings --agent
  coinbase-exchange-pp-cli listings --no-save`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "listings diff")
			}
			if localDataDisabled() && !flagNoSave {
				return fmt.Errorf("listings snapshot saving is disabled while %s=1: pass --no-save to compare without writing local data", noLocalDataEnvVar)
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			products, _, err := fetchProducts(ctx, flags, true)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			if len(products) == 0 {
				return apiErr(fmt.Errorf("the Exchange returned an empty product catalog; not diffing or saving it"))
			}
			if dbPath == "" {
				dbPath = defaultDBPath("coinbase-exchange-pp-cli")
			}
			var prevAt string
			prev := map[string]productMeta{}
			var db *store.Store
			if flagNoSave {
				if _, statErr := os.Stat(dbPath); statErr == nil {
					db, err = store.OpenWithContext(ctx, dbPath)
					if err != nil {
						return fmt.Errorf("opening local store: %w", err)
					}
					defer db.Close()
					exists, err := tableExists(ctx, db.DB(), "cbx_product_snapshots")
					if err != nil {
						return err
					}
					if exists {
						prevAt, prev, err = loadLatestSnapshot(ctx, db.DB())
						if err != nil {
							return fmt.Errorf("reading last snapshot: %w", err)
						}
					}
				} else if !os.IsNotExist(statErr) {
					return fmt.Errorf("checking local store: %w", statErr)
				}
			} else {
				db, err = store.OpenWithContext(ctx, dbPath)
				if err != nil {
					return fmt.Errorf("opening local store: %w", err)
				}
				defer db.Close()
				if err := ensureSnapshotTable(ctx, db.DB()); err != nil {
					return err
				}
				prevAt, prev, err = loadLatestSnapshot(ctx, db.DB())
				if err != nil {
					return fmt.Errorf("reading last snapshot: %w", err)
				}
			}
			cur := map[string]productMeta{}
			for _, p := range products {
				cur[p.ID] = p
			}
			now := time.Now().UTC().Format("2006-01-02T15:04:05.000000000Z07:00")
			view := listingsView{ComparedAt: now, PreviousSnapshotAt: prevAt, TotalProducts: len(cur), Added: make([]string, 0), Removed: make([]string, 0), Changed: make([]listingChange, 0)}
			if len(prev) == 0 {
				view.Baseline = true
				view.Note = "first snapshot recorded as baseline; run again later to see changes"
			} else {
				view.Added, view.Removed, view.Changed = diffListings(prev, cur)
			}
			if !flagNoSave {
				if err := saveSnapshot(ctx, db.DB(), now, products); err != nil {
					return fmt.Errorf("saving snapshot: %w", err)
				}
				view.Saved = true
			} else if view.Baseline {
				view.Note = "no previous snapshot and --no-save set; nothing to compare"
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), view, flags)
			}
			w := cmd.OutOrStdout()
			if view.Baseline {
				fmt.Fprintf(w, "%s (%d products)\n", view.Note, view.TotalProducts)
				return nil
			}
			fmt.Fprintf(w, "compared %d products against snapshot %s\n", view.TotalProducts, sanitizeText(prevAt))
			fmt.Fprintf(w, "added: %d  removed: %d  changed fields: %d\n", len(view.Added), len(view.Removed), len(view.Changed))
			for _, id := range view.Added {
				fmt.Fprintf(w, "+ %s\n", sanitizeText(id))
			}
			for _, id := range view.Removed {
				fmt.Fprintf(w, "- %s\n", sanitizeText(id))
			}
			if len(view.Changed) > 0 {
				return printAutoTable(w, toRowMaps(view.Changed))
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&flagNoSave, "no-save", false, "Compare without recording the current catalog as the new snapshot")
	cmd.Flags().StringVar(&dbPath, "db", "", "SQLite database file path (default: resolved data directory data.db)")
	return cmd
}
