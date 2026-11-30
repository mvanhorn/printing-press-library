package cli

// pp:data-source live

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/mvanhorn/printing-press-library/library/marketing/vistasocial/internal/client"
	"github.com/mvanhorn/printing-press-library/library/marketing/vistasocial/internal/snapshots"
	"github.com/mvanhorn/printing-press-library/library/marketing/vistasocial/internal/vista"
	"github.com/spf13/cobra"
)

func init() {
	registerNovelCommand(func(root *cobra.Command, flags *rootFlags) {
		group := &cobra.Command{Use: "snapshot", Short: "Capture and inspect scoped historical Vista Social observations"}
		var dbPath string
		group.PersistentFlags().StringVar(&dbPath, "db", "", "SQLite mirror path; defaults to the normal Vista Social data directory")
		group.AddCommand(newVistaSnapshotCapture(flags, &dbPath), newVistaSnapshotList(flags, &dbPath), newVistaSnapshotShow(flags, &dbPath))
		root.AddCommand(group)
	})
}

type vistaCaptureResult struct {
	ID        int64          `json:"id"`
	Operation string         `json:"operation"`
	Observed  int            `json:"observed"`
	Complete  bool           `json:"complete"`
	Stored    int            `json:"mirrored"`
	Skipped   int            `json:"without_stable_id"`
	Meta      map[string]any `json:"meta"`
}

func vistaSnapshotDB(path string, flags *rootFlags) (string, error) {
	if path != "" {
		return path, nil
	}
	return vistaDefaultDBPath(flags.configPath)
}

func decodeVistaSnapshotInput(text string) (map[string]any, error) {
	var out map[string]any
	d := json.NewDecoder(strings.NewReader(text))
	d.UseNumber()
	if err := d.Decode(&out); err != nil {
		return nil, fmt.Errorf("--input must be a JSON object: %w", err)
	}
	if out == nil {
		return nil, errors.New("--input must be a JSON object, not null")
	}
	var extra any
	if err := d.Decode(&extra); err != io.EOF {
		return nil, errors.New("--input must contain exactly one JSON object")
	}
	return out, nil
}

func newVistaSnapshotCapture(flags *rootFlags, dbPath *string) *cobra.Command {
	var input string
	var maxPages int
	cmd := &cobra.Command{Use: "capture [operation]", Short: "Retain a bounded read with its exact filters, fields and completeness",
		Long:        "Capture only read-only operations. Pagination follows documented offset, page or cursor controls only when their request and response contracts provide evidence. Reaching --max-pages stays partial; a short page alone does not prove completeness.",
		Example:     "  vistasocial-pp-cli snapshot capture profilesSearch --input '{}' --max-pages 5 --agent\n  vistasocial-pp-cli snapshot capture inboxSearch --input '{\"profile_id\":[12345],\"has_replies\":false}' --agent",
		Annotations: map[string]string{"pp:data-source": "live", "mcp:local-write": "true", "mcp:read-flags": "input", "pp:happy-args": "operation=profilesSearch;--input={}"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "snapshot capture")
			}
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if len(args) != 1 {
				return usageErr(errors.New("provide exactly one operation, for example snapshot capture profilesSearch --input '{}'"))
			}
			op, ok := vista.Lookup(args[0])
			if !ok {
				return usageErr(fmt.Errorf("unknown operation %q; use api operations", args[0]))
			}
			if !op.ReadOnly {
				return usageErr(fmt.Errorf("operation %s modifies the account and cannot be captured", op.OperationID))
			}
			body, err := decodeVistaSnapshotInput(input)
			if err != nil {
				return usageErr(err)
			}
			if err := vista.ValidateInput(op, body); err != nil {
				return usageErr(err)
			}
			if maxPages < 1 || maxPages > 100 {
				return usageErr(errors.New("--max-pages must be between 1 and 100"))
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			authScope, err := vista.ScopeKey(flags.configPath)
			if err != nil {
				return configErr(err)
			}
			path, err := vistaSnapshotDB(*dbPath, flags)
			if err != nil {
				return configErr(err)
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			result, err := captureVistaSnapshot(ctx, c, op, body, maxPages, path, authScope)
			if err != nil {
				return err
			}
			return printJSONFiltered(cmd.OutOrStdout(), result, flags)
		}}
	cmd.Flags().StringVar(&input, "input", "{}", "Exact JSON request body accepted by the selected read operation")
	cmd.Flags().IntVar(&maxPages, "max-pages", 5, "Maximum documented pages to capture before marking results partial (1-100)")
	return cmd
}

func captureVistaSnapshot(ctx context.Context, c *client.Client, op vista.Operation, body map[string]any, maxPages int, dbPath, authScope string) (vistaCaptureResult, error) {
	result := vistaCaptureResult{Operation: op.OperationID}
	if err := validateVistaSnapshotClientScope(c, authScope); err != nil {
		return result, configErr(err)
	}
	// Observation timestamps must describe a fresh upstream read, not a
	// response previously cached by a regular endpoint command.
	c.NoCache = true
	snap, err := snapshots.Capture(ctx, op.OperationID, body, op.Schema, maxPages, func(ctx context.Context, request map[string]any) (json.RawMessage, error) {
		if err := vista.ValidateInput(op, request); err != nil {
			return nil, usageErr(err)
		}
		if err := validateVistaSnapshotClientScope(c, authScope); err != nil {
			return nil, configErr(err)
		}
		data, _, err := c.PostQueryWithParams(ctx, op.Path, nil, request)
		if err != nil {
			return nil, classifyAPIErrorOnly(err)
		}
		return data, nil
	})
	if err != nil {
		return result, err
	}
	// A login or REST credential change can occur after scope/path selection
	// or while the upstream read runs. Abort before opening any local database
	// rather than label the new account's observation with the old scope.
	if err := validateVistaSnapshotClientScope(c, authScope); err != nil {
		return result, configErr(err)
	}
	snap.Meta["auth_scope"] = authScope
	db, err := snapshots.Open(dbPath)
	if err != nil {
		return result, configErr(err)
	}
	defer db.Close()
	id, err := db.Save(ctx, snap)
	if err != nil {
		return result, configErr(err)
	}
	snap.ID = id
	stored, skipped, err := db.Mirror(ctx, vistaResourceType(op), snap)
	if err != nil {
		return result, configErr(fmt.Errorf("snapshot %d saved but mirror failed: %w", id, err))
	}
	result.ID = id
	result.Observed = len(snap.Rows)
	result.Complete = snap.Complete
	result.Stored = stored
	result.Skipped = skipped
	result.Meta = snap.Meta
	return result, nil
}

// vistaScopeForBoundClient accounts for immutable REST credentials already
// loaded into c.Config. Reloading the config alone would miss client A paired
// with a newly selected on-disk scope B. OAuth's runtime pins its login session;
// the current scope is checked again before each read and before persistence.
func vistaScopeForBoundClient(c *client.Client) (string, error) {
	if c == nil || c.Config == nil {
		return "", errors.New("snapshot capture requires a configured client")
	}
	if err := vista.ValidateAuthConfig(c.Config); err != nil {
		return "", err
	}
	if key := c.Config.AuthHeader(); key != "" {
		sum := sha256.Sum256([]byte(key))
		return "rest-" + hex.EncodeToString(sum[:16]), nil
	}
	return vista.ScopeKey(c.Config.Path)
}

func validateVistaSnapshotClientScope(c *client.Client, expected string) error {
	if expected == "" {
		return errors.New("snapshot capture requires an authentication scope")
	}
	bound, err := vistaScopeForBoundClient(c)
	if err != nil {
		return err
	}
	if bound != expected {
		return errors.New("snapshot client credentials differ from the selected authentication scope; retry with the current session")
	}
	current, err := vista.ScopeKey(c.Config.Path)
	if err != nil {
		return err
	}
	if current != expected {
		return errors.New("authentication changed during snapshot capture; retry with the current session")
	}
	return nil
}

func vistaResourceType(op vista.Operation) string {
	parts := strings.Split(strings.Trim(op.Path, "/"), "/")
	if len(parts) >= 3 {
		return strings.Join(parts[1:len(parts)-1], "_")
	}
	return op.OperationID
}

func newVistaSnapshotList(flags *rootFlags, dbPath *string) *cobra.Command {
	var operation string
	var limit int
	cmd := &cobra.Command{Use: "list", Short: "List retained snapshots with scope and completeness, newest first",
		Example:     "  vistasocial-pp-cli snapshot list --operation postsSearch --limit 10 --agent",
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "local"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "snapshot list")
			}
			if len(args) > 0 {
				return usageErr(errors.New("snapshot list takes flags only"))
			}
			if limit < 1 || limit > 1000 {
				return usageErr(errors.New("--limit must be between 1 and 1000"))
			}
			if operation != "" {
				if op, ok := vista.Lookup(operation); ok {
					operation = op.OperationID
				} else {
					return usageErr(fmt.Errorf("unknown operation %q", operation))
				}
			}
			path, err := vistaSnapshotDB(*dbPath, flags)
			if err != nil {
				return configErr(err)
			}
			if _, err := os.Stat(path); os.IsNotExist(err) {
				fmt.Fprintln(cmd.ErrOrStderr(), "no local snapshots; run snapshot capture profilesSearch --input '{}'")
				return printJSONFiltered(cmd.OutOrStdout(), make([]snapshots.Snapshot, 0), flags)
			}
			db, err := snapshots.OpenReadOnly(path)
			if err != nil {
				return configErr(err)
			}
			defer db.Close()
			rows, err := db.List(cmd.Context(), operation)
			if err != nil {
				return configErr(err)
			}
			if len(rows) > limit {
				rows = rows[:limit]
			}
			summaries := make([]map[string]any, 0, len(rows))
			for _, s := range rows {
				summaries = append(summaries, map[string]any{"id": s.ID, "operation": s.Operation, "scope": s.Scope, "projection": s.Projection, "fetched_at": s.FetchedAt, "complete": s.Complete, "observed": len(s.Rows), "meta": s.Meta})
			}
			return printJSONFiltered(cmd.OutOrStdout(), summaries, flags)
		}}
	cmd.Flags().StringVar(&operation, "operation", "", "Filter by exact operation ID or known API path")
	cmd.Flags().IntVar(&limit, "limit", 20, "Maximum retained snapshots to display, newest first (1-1000)")
	return cmd
}

func newVistaSnapshotShow(flags *rootFlags, dbPath *string) *cobra.Command {
	return &cobra.Command{Use: "show [id]", Short: "Read one retained observation and its original normalized rows",
		Example:     "  vistasocial-pp-cli snapshot show 1 --agent",
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "local", "pp:happy-args": "id=example-value"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "snapshot show")
			}
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if len(args) != 1 {
				return usageErr(errors.New("provide one positive snapshot ID from snapshot list"))
			}
			id, err := strconv.ParseInt(args[0], 10, 64)
			if err != nil || id <= 0 {
				return usageErr(errors.New("snapshot id must be a positive integer"))
			}
			path, err := vistaSnapshotDB(*dbPath, flags)
			if err != nil {
				return configErr(err)
			}
			if _, err := os.Stat(path); os.IsNotExist(err) {
				return notFoundErr(errors.New("no local snapshots; capture a read first"))
			}
			db, err := snapshots.OpenReadOnly(path)
			if err != nil {
				return configErr(err)
			}
			defer db.Close()
			s, err := db.Get(cmd.Context(), id)
			if errors.Is(err, sql.ErrNoRows) {
				return notFoundErr(fmt.Errorf("snapshot %d does not exist; use snapshot list", id))
			}
			if err != nil {
				return configErr(err)
			}
			return printJSONFiltered(cmd.OutOrStdout(), s, flags)
		}}
}
