// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/developer-tools/homebrew/internal/client"
	"github.com/mvanhorn/printing-press-library/library/developer-tools/homebrew/internal/store"
)

type compareRow struct {
	Query           string  `json:"query"`
	Name            string  `json:"name"`
	Kind            string  `json:"kind"`
	Found           bool    `json:"found"`
	Version         string  `json:"version,omitempty"`
	Desc            string  `json:"desc,omitempty"`
	License         string  `json:"license,omitempty"`
	Installs30d     int     `json:"installs_30d"`
	Installs90d     int     `json:"installs_90d"`
	Installs365d    int     `json:"installs_365d"`
	OnRequest30d    int     `json:"on_request_30d"`
	OnRequestRatio  float64 `json:"on_request_ratio"`
	BuildErrors30d  int     `json:"build_errors_30d"`
	BuildErrorRate  float64 `json:"build_error_rate"`
	RuntimeDeps     int     `json:"runtime_deps"`
	BuildDeps       int     `json:"build_deps"`
	KegOnly         bool    `json:"keg_only,omitempty"`
	AutoUpdates     *bool   `json:"auto_updates,omitempty"`
	Deprecated      bool    `json:"deprecated"`
	Disabled        bool    `json:"disabled"`
	Replacement     string  `json:"replacement,omitempty"`
	SecurityChecked bool    `json:"security_checked"`
	OpenFindings    *int    `json:"open_security_findings"`
	CriticalFinding *int    `json:"critical_findings"`
	HighFindings    *int    `json:"high_findings"`
	Homepage        string  `json:"homepage,omitempty"`
}

func newNovelCompareCmd(flags *rootFlags) *cobra.Command {
	var caskOnly bool
	cmd := &cobra.Command{
		Use:   "compare <name> [name...]",
		Short: "Pick between alternative packages with versions, installs, dependency weight",
		Long: "Compare formulae or casks side by side: version, license, installs over 30/90/365 days, " +
			"install-on-request ratio, build-error rate, dependency counts, deprecation and open security findings.\n\n" +
			"Use this command to choose between alternative packages side by side. Do NOT use this command to check a whole Brewfile for problems; use 'audit' instead.",
		Example:     "  homebrew-pp-cli compare ripgrep the_silver_searcher ack --agent",
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "name=ripgrep"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "compare")
			}
			if len(args) < 1 {
				return usageErr(fmt.Errorf("compare needs at least one package name, e.g. compare ripgrep the_silver_searcher"))
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			findings, secErr := fetchSecurityFindings(ctx, c)
			if secErr != nil {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: security findings unavailable: %v\n", secErr)
			}
			for _, q := range args {
				if !validBrewName(q) {
					return usageErr(fmt.Errorf("invalid package name %q: use a formula name or cask token such as ripgrep, openssl@3 or visual-studio-code", q))
				}
			}
			rows := make([]compareRow, 0, len(args))
			var cat *brewCatalog
			catTried := false
			for _, q := range args {
				row, err := compareOne(cmd, c, q, caskOnly, findings)
				if err != nil {
					return classifyAPIError(cmd.OutOrStdout(), err, flags)
				}
				if !row.Found {
					// The API has no alias endpoints; resolve aliases and
					// renames through the synced catalog when one exists.
					if !catTried {
						catTried = true
						cat = tryLoadCatalog(cmd)
					}
					if cat != nil {
						cur := ""
						if name, ok := cat.resolveFormula(q); ok && !caskOnly {
							cur = name
						} else if token, ok := cat.resolveCask(q); ok {
							cur = token
						}
						if cur != "" && cur != q {
							resolved, err := compareOne(cmd, c, cur, caskOnly, findings)
							if err != nil {
								return classifyAPIError(cmd.OutOrStdout(), err, flags)
							}
							resolved.Query = q
							row = resolved
						}
					}
					if !row.Found {
						fmt.Fprintf(cmd.ErrOrStderr(), "warning: %q is not a current formula or cask (aliases resolve only after 'homebrew-pp-cli sync'); try 'homebrew-pp-cli search %s'\n", q, q)
					}
				}
				rows = append(rows, row)
			}
			anyFound := false
			for _, r := range rows {
				anyFound = anyFound || r.Found
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				if err := printJSONFiltered(cmd.OutOrStdout(), rows, flags); err != nil {
					return err
				}
				if !anyFound {
					return notFoundErr(fmt.Errorf("none of the names is a current formula or cask"))
				}
				return nil
			}
			if !anyFound {
				return notFoundErr(fmt.Errorf("none of the names is a current formula or cask"))
			}
			table := make([]map[string]any, 0, len(rows))
			for _, r := range rows {
				status := "ok"
				switch {
				case !r.Found:
					status = "not found"
				case r.Disabled:
					status = "DISABLED"
				case r.Deprecated:
					status = "deprecated"
				}
				table = append(table, map[string]any{
					"name": r.Name, "kind": r.Kind, "version": r.Version,
					"installs_30d": r.Installs30d, "installs_365d": r.Installs365d,
					"on_request": fmt.Sprintf("%.0f%%", r.OnRequestRatio*100),
					"build_err":  fmt.Sprintf("%.2f%%", r.BuildErrorRate*100),
					"deps":       r.RuntimeDeps, "vulns": countCell(r.OpenFindings), "status": status,
				})
			}
			return printAutoTable(cmd.OutOrStdout(), table)
		},
	}
	cmd.Flags().BoolVar(&caskOnly, "cask", false, "Treat every name as a cask token (default: try formula first, then cask)")
	return cmd
}

func compareOne(cmd *cobra.Command, c *client.Client, q string, caskOnly bool, findings map[string]brewSecurityFinding) (compareRow, error) {
	ctx := cmd.Context()
	row := compareRow{Query: q, Name: q}
	name := strings.TrimSpace(q)
	if !caskOnly {
		raw, err := c.Get(ctx, "/formula/"+name+".json", nil)
		if err == nil {
			var f brewFormula
			if err := json.Unmarshal(raw, &f); err != nil {
				return row, fmt.Errorf("decoding formula %s: %w", name, err)
			}
			row.Name, row.Kind, row.Found = f.Name, "formula", true
			row.Version, row.Desc, row.License, row.Homepage = f.Versions.Stable, f.Desc, f.License, f.Homepage
			row.Installs30d = analyticsCount(f.Analytics, "install", "30d", f.Name)
			row.Installs90d = analyticsCount(f.Analytics, "install", "90d", f.Name)
			row.Installs365d = analyticsCount(f.Analytics, "install", "365d", f.Name)
			row.OnRequest30d = analyticsCount(f.Analytics, "install_on_request", "30d", f.Name)
			row.BuildErrors30d = analyticsCount(f.Analytics, "build_error", "30d", f.Name)
			if row.Installs30d > 0 {
				row.OnRequestRatio = round4(float64(row.OnRequest30d) / float64(row.Installs30d))
				row.BuildErrorRate = round4(float64(row.BuildErrors30d) / float64(row.Installs30d))
			}
			row.RuntimeDeps, row.BuildDeps, row.KegOnly = len(f.Dependencies), len(f.BuildDependencies), f.KegOnly
			row.Deprecated, row.Disabled = f.Deprecated, f.Disabled
			row.Replacement = firstNonEmpty(f.DisableReplacementFormula, f.DisableReplacementCask, f.DeprecationReplacementFormula, f.DeprecationReplacementCask)
			// findings is nil when the security feed failed or was
			// unavailable: leave the counts null and security_checked
			// false so an unchecked formula never looks clean.
			if findings != nil {
				s := findings[f.Name]
				row.SecurityChecked = true
				row.OpenFindings, row.CriticalFinding, row.HighFindings = intPtr(s.Open), intPtr(s.Critical), intPtr(s.High)
			}
			return row, nil
		}
		if !isBrewNotFound(err) {
			return row, err
		}
	}
	raw, err := c.Get(ctx, "/cask/"+name+".json", nil)
	if err != nil {
		if isBrewNotFound(err) {
			return row, nil
		}
		return row, err
	}
	var ck brewCask
	if err := json.Unmarshal(raw, &ck); err != nil {
		return row, fmt.Errorf("decoding cask %s: %w", name, err)
	}
	row.Name, row.Kind, row.Found = ck.Token, "cask", true
	row.Version, row.Desc, row.Homepage, row.AutoUpdates = ck.Version, ck.Desc, ck.Homepage, ck.AutoUpdates
	row.Installs30d = analyticsCount(ck.Analytics, "install", "30d", ck.Token)
	row.Installs90d = analyticsCount(ck.Analytics, "install", "90d", ck.Token)
	row.Installs365d = analyticsCount(ck.Analytics, "install", "365d", ck.Token)
	row.Deprecated, row.Disabled = ck.Deprecated, ck.Disabled
	row.Replacement = firstNonEmpty(ck.DisableReplacementCask, ck.DisableReplacementFormula, ck.DeprecationReplacementCask, ck.DeprecationReplacementFormula)
	return row, nil
}

// isBrewNotFound reports whether a client error is an HTTP 404.
func isBrewNotFound(err error) bool {
	var apiE *client.APIError
	if errors.As(err, &apiE) {
		return apiE.StatusCode == 404
	}
	return strings.Contains(err.Error(), "HTTP 404")
}

var brewNamePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9@+._-]*$`)

// validBrewName rejects names that would change the request path
// (slashes, "..", query characters) before they reach the API.
func validBrewName(name string) bool {
	return brewNamePattern.MatchString(name) && !strings.Contains(name, "..")
}

// tryLoadCatalog loads the synced catalog for alias resolution without
// failing the command when no store exists yet.
func tryLoadCatalog(cmd *cobra.Command) *brewCatalog {
	db, err := store.OpenReadOnlyContext(cmd.Context(), defaultDBPath("homebrew-pp-cli"))
	if err != nil {
		return nil
	}
	defer db.Close()
	cat, err := loadBrewCatalog(db)
	if err != nil || len(cat.Formulae)+len(cat.Casks) == 0 {
		return nil
	}
	return cat
}

func intPtr(v int) *int { return &v }

func round4(v float64) float64 {
	return float64(int(v*10000+0.5)) / 10000
}
