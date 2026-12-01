package cli

// pp:data-source local

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/mvanhorn/printing-press-library/library/marketing/vistasocial/internal/cliutil"
	"github.com/mvanhorn/printing-press-library/library/marketing/vistasocial/internal/store"
	"github.com/mvanhorn/printing-press-library/library/marketing/vistasocial/internal/vista"
	"github.com/spf13/cobra"
)

func init() {
	registerNovelCommand(func(root *cobra.Command, flags *rootFlags) {
		root.AddCommand(newVistaSearch(flags), newVistaQuery(flags))
	})
}

// vistaDefaultDBPath partitions OAuth login sessions without storing tokens or
// personal account identifiers in filenames. Refreshes retain the same scope.
func vistaDefaultDBPath(configPath string) (string, error) {
	scope, err := vista.ScopeKey(configPath)
	if err != nil {
		credentialPath, pathErr := vista.CredentialPath(configPath)
		if pathErr != nil {
			return "", pathErr
		}
		if _, statErr := os.Stat(credentialPath); os.IsNotExist(statErr) {
			return defaultDBPath("vistasocial-pp-cli"), nil
		}
		return "", err
	}
	dir, err := cliutil.DataDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "data-"+scope+".db"), nil
}

func hintIfUnsynced(cmd *cobra.Command, db *store.Store, resource string) bool {
	var count int
	err := db.DB().QueryRowContext(cmd.Context(), "SELECT COUNT(*) FROM resources WHERE (? = '' OR resource_type=?)", resource, resource).Scan(&count)
	if err != nil || count == 0 {
		fmt.Fprintln(cmd.ErrOrStderr(), "No matching local records; run 'sync --resources <operation> --param <field>=<value>' first. An empty mirror does not establish that the account has no matching records.")
		return true
	}
	return false
}

func hintIfStale(cmd *cobra.Command, db *store.Store, resource string, maxAge time.Duration) {
	if maxAge <= 0 {
		return
	}
	var raw sql.NullString
	if err := db.DB().QueryRowContext(cmd.Context(), "SELECT MAX(synced_at) FROM resources WHERE (? = '' OR resource_type=?)", resource, resource).Scan(&raw); err != nil || !raw.Valid {
		return
	}
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02 15:04:05", "2006-01-02T15:04:05Z07:00"} {
		if t, err := time.Parse(layout, raw.String); err == nil {
			if time.Since(t) > maxAge {
				fmt.Fprintf(cmd.ErrOrStderr(), "Local records were last fetched at %s; sync before relying on current account state.\n", t.Format(time.RFC3339))
			}
			return
		}
	}
}

func newVistaSearch(flags *rootFlags) *cobra.Command {
	var path, kind string
	var limit int
	cmd := &cobra.Command{Use: "search [text]", Short: "Search the local mirror without making network calls", Example: "  vistasocial-pp-cli search 'campaign' --type posts --limit 20 --agent", Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "local", "pp:happy-args": "text=campaign", "pp:no-error-path-probe": "true"}, RunE: func(cmd *cobra.Command, args []string) error {
		if dryRunOK(flags) {
			return writeDryRun(cmd.OutOrStdout(), flags, "search")
		}
		if len(args) != 1 || strings.TrimSpace(args[0]) == "" {
			return usageErr(fmt.Errorf("provide one nonempty search text"))
		}
		if limit < 1 || limit > 1000 {
			return usageErr(fmt.Errorf("--limit must be between 1 and 1000"))
		}
		if path == "" {
			var err error
			path, err = vistaDefaultDBPath(flags.configPath)
			if err != nil {
				return configErr(err)
			}
		}
		if _, err := os.Stat(path); os.IsNotExist(err) {
			fmt.Fprintln(cmd.ErrOrStderr(), "No local mirror; run sync before searching.")
			return flags.printJSON(cmd, []any{})
		}
		db, err := store.OpenReadOnlyContext(cmd.Context(), path)
		if err != nil {
			return err
		}
		defer db.Close()
		if !hintIfUnsynced(cmd, db, kind) {
			hintIfStale(cmd, db, kind, flags.maxAge)
		}
		kinds := []string{}
		if kind != "" {
			kinds = append(kinds, kind)
		}
		rows, err := db.SearchContext(cmd.Context(), args[0], limit, kinds...)
		if err != nil {
			return err
		}
		if rows == nil {
			rows = make([]json.RawMessage, 0)
		}
		return flags.printJSON(cmd, rows)
	}}
	cmd.Flags().StringVar(&path, "db", "", "Read this SQLite mirror; defaults to the active authentication scope")
	cmd.Flags().StringVar(&kind, "type", "", "Restrict search to a single mirrored resource type")
	cmd.Flags().IntVar(&limit, "limit", 20, "Maximum local matching records to return, from 1 to 1000")
	return cmd
}

func vistaReadSQL(query string) error {
	q := strings.TrimSpace(query)
	q = strings.TrimSuffix(q, ";")
	if strings.Contains(q, ";") {
		return fmt.Errorf("provide one read-only SQL statement")
	}
	fields := strings.Fields(q)
	if len(fields) == 0 {
		return fmt.Errorf("provide a SQL SELECT, WITH or EXPLAIN statement")
	}
	switch strings.ToUpper(fields[0]) {
	case "SELECT", "WITH", "EXPLAIN":
		return nil
	default:
		return fmt.Errorf("only SELECT, WITH and EXPLAIN are allowed; the database is opened read-only")
	}
}

func newVistaQuery(flags *rootFlags) *cobra.Command {
	var path string
	var limit int
	cmd := &cobra.Command{Use: "query [sql]", Short: "Run one read-only SQL query against the local mirror", Example: "  vistasocial-pp-cli query 'SELECT resource_type, COUNT(*) AS count FROM resources GROUP BY resource_type' --agent", Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "local", "pp:happy-args": "sql=SELECT COUNT(*) AS count FROM resources"}, RunE: func(cmd *cobra.Command, args []string) error {
		if dryRunOK(flags) {
			return writeDryRun(cmd.OutOrStdout(), flags, "query")
		}
		if len(args) != 1 {
			return usageErr(fmt.Errorf("provide one quoted SQL statement"))
		}
		if err := vistaReadSQL(args[0]); err != nil {
			return usageErr(err)
		}
		if limit < 1 || limit > 10000 {
			return usageErr(fmt.Errorf("--limit must be between 1 and 10000"))
		}
		if path == "" {
			var err error
			path, err = vistaDefaultDBPath(flags.configPath)
			if err != nil {
				return configErr(err)
			}
		}
		if _, err := os.Stat(path); os.IsNotExist(err) {
			fmt.Fprintln(cmd.ErrOrStderr(), "No local mirror; run sync before querying.")
			return flags.printJSON(cmd, []any{})
		}
		db, err := store.OpenReadOnlyContext(cmd.Context(), path)
		if err != nil {
			return err
		}
		defer db.Close()
		if !hintIfUnsynced(cmd, db, "") {
			hintIfStale(cmd, db, "", flags.maxAge)
		}
		rs, err := db.DB().QueryContext(cmd.Context(), args[0])
		if err != nil {
			return usageErr(err)
		}
		defer rs.Close()
		cols, err := rs.Columns()
		if err != nil {
			return err
		}
		out := make([]map[string]any, 0)
		for rs.Next() {
			if len(out) >= limit {
				fmt.Fprintln(cmd.ErrOrStderr(), "Result truncated at --limit; increase it explicitly if needed.")
				break
			}
			values := make([]any, len(cols))
			dest := make([]any, len(cols))
			for i := range values {
				dest[i] = &values[i]
			}
			if err := rs.Scan(dest...); err != nil {
				return err
			}
			row := map[string]any{}
			for i, k := range cols {
				if b, ok := values[i].([]byte); ok {
					row[k] = string(b)
				} else {
					row[k] = values[i]
				}
			}
			out = append(out, row)
		}
		if err := rs.Err(); err != nil {
			return err
		}
		return flags.printJSON(cmd, out)
	}}
	cmd.Flags().StringVar(&path, "db", "", "Read this SQLite mirror; defaults to the active authentication scope")
	cmd.Flags().IntVar(&limit, "limit", 1000, "Maximum SQL result rows to return, from 1 to 10000")
	return cmd
}
