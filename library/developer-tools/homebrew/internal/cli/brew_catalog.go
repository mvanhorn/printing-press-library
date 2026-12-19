// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/developer-tools/homebrew/internal/client"
	"github.com/mvanhorn/printing-press-library/library/developer-tools/homebrew/internal/store"
)

// brewFormula is the subset of a Homebrew formula record the novel
// commands read. Field names follow formulae.brew.sh JSON.
type brewFormula struct {
	Name                          string   `json:"name"`
	FullName                      string   `json:"full_name"`
	Desc                          string   `json:"desc"`
	License                       string   `json:"license"`
	Homepage                      string   `json:"homepage"`
	Aliases                       []string `json:"aliases"`
	Oldnames                      []string `json:"oldnames"`
	VersionedFormulae             []string `json:"versioned_formulae"`
	Dependencies                  []string `json:"dependencies"`
	BuildDependencies             []string `json:"build_dependencies"`
	ConflictsWith                 []string `json:"conflicts_with"`
	KegOnly                       bool     `json:"keg_only"`
	Deprecated                    bool     `json:"deprecated"`
	DeprecationDate               string   `json:"deprecation_date"`
	DeprecationReason             string   `json:"deprecation_reason"`
	DeprecationReplacementFormula string   `json:"deprecation_replacement_formula"`
	DeprecationReplacementCask    string   `json:"deprecation_replacement_cask"`
	Disabled                      bool     `json:"disabled"`
	DisableDate                   string   `json:"disable_date"`
	DisableReason                 string   `json:"disable_reason"`
	DisableReplacementFormula     string   `json:"disable_replacement_formula"`
	DisableReplacementCask        string   `json:"disable_replacement_cask"`
	Versions                      struct {
		Stable string `json:"stable"`
		Bottle bool   `json:"bottle"`
	} `json:"versions"`
	Analytics map[string]map[string]map[string]int `json:"analytics"`
}

// brewCask is the subset of a Homebrew cask record the novel commands read.
type brewCask struct {
	Token                         string   `json:"token"`
	Name                          []string `json:"name"`
	Desc                          string   `json:"desc"`
	Homepage                      string   `json:"homepage"`
	Version                       string   `json:"version"`
	OldTokens                     []string `json:"old_tokens"`
	AutoUpdates                   *bool    `json:"auto_updates"`
	Deprecated                    bool     `json:"deprecated"`
	DeprecationDate               string   `json:"deprecation_date"`
	DeprecationReason             string   `json:"deprecation_reason"`
	DeprecationReplacementCask    string   `json:"deprecation_replacement_cask"`
	DeprecationReplacementFormula string   `json:"deprecation_replacement_formula"`
	Disabled                      bool     `json:"disabled"`
	DisableDate                   string   `json:"disable_date"`
	DisableReason                 string   `json:"disable_reason"`
	DisableReplacementCask        string   `json:"disable_replacement_cask"`
	DisableReplacementFormula     string   `json:"disable_replacement_formula"`
	ConflictsWith                 *struct {
		Cask    []string `json:"cask"`
		Formula []string `json:"formula"`
	} `json:"conflicts_with"`
	Analytics map[string]map[string]map[string]int `json:"analytics"`
}

// brewCatalog is the synced formula and cask catalog plus name indexes
// that resolve aliases, oldnames and old cask tokens to current names.
type brewCatalog struct {
	Formulae    map[string]*brewFormula
	Casks       map[string]*brewCask
	formulaKeys map[string]string // alias/oldname/full_name -> name
	caskKeys    map[string]string // old token / full token -> token
}

// loadBrewCatalog reads every synced formula and cask from the local
// store. Rows are drained before any other query runs.
func loadBrewCatalog(db *store.Store) (*brewCatalog, error) {
	cat := newBrewCatalog()
	var scanErr error
	if err := db.ListScan("formula", func(_ string, data json.RawMessage) bool {
		var f brewFormula
		if err := json.Unmarshal(data, &f); err != nil {
			scanErr = fmt.Errorf("decoding synced formula: %w", err)
			return false
		}
		if f.Name != "" {
			cat.Formulae[f.Name] = &f
		}
		return true
	}); err != nil {
		return nil, err
	}
	if scanErr != nil {
		return nil, scanErr
	}
	if err := db.ListScan("cask", func(_ string, data json.RawMessage) bool {
		var c brewCask
		if err := json.Unmarshal(data, &c); err != nil {
			scanErr = fmt.Errorf("decoding synced cask: %w", err)
			return false
		}
		if c.Token != "" {
			cat.Casks[c.Token] = &c
		}
		return true
	}); err != nil {
		return nil, err
	}
	if scanErr != nil {
		return nil, scanErr
	}
	cat.buildIndexes()
	return cat, nil
}

func newBrewCatalog() *brewCatalog {
	return &brewCatalog{
		Formulae:    map[string]*brewFormula{},
		Casks:       map[string]*brewCask{},
		formulaKeys: map[string]string{},
		caskKeys:    map[string]string{},
	}
}

// buildIndexes maps aliases, oldnames, full names and old cask tokens to
// current names. Current names always win over another entry's alias.
func (c *brewCatalog) buildIndexes() {
	for name, f := range c.Formulae {
		for _, k := range append(append([]string{f.FullName}, f.Aliases...), f.Oldnames...) {
			if k != "" && k != name {
				if _, taken := c.formulaKeys[k]; !taken {
					c.formulaKeys[k] = name
				}
			}
		}
	}
	for token, ck := range c.Casks {
		for _, k := range ck.OldTokens {
			if k != "" && k != token {
				if _, taken := c.caskKeys[k]; !taken {
					c.caskKeys[k] = token
				}
			}
		}
	}
}

// resolveFormula maps a user-typed name (current name, alias, oldname,
// homebrew/core/ prefixed) to the current formula name.
func (c *brewCatalog) resolveFormula(name string) (string, bool) {
	name = strings.TrimPrefix(strings.TrimSpace(name), "homebrew/core/")
	if _, ok := c.Formulae[name]; ok {
		return name, true
	}
	if cur, ok := c.formulaKeys[name]; ok {
		return cur, true
	}
	return "", false
}

// resolveCask maps a cask token or old token to the current token.
func (c *brewCatalog) resolveCask(token string) (string, bool) {
	token = strings.TrimPrefix(strings.TrimSpace(token), "homebrew/cask/")
	if _, ok := c.Casks[token]; ok {
		return token, true
	}
	if cur, ok := c.caskKeys[token]; ok {
		return cur, true
	}
	return "", false
}

// openSyncedCatalog returns the formula and/or cask catalogs the caller
// asks for.
// --data-source local reads only the synced store; live always downloads
// the catalogs from formulae.brew.sh into memory; auto (the default)
// uses the store when it has been synced and otherwise downloads, so the
// command works on a fresh machine without a prior sync.
func openSyncedCatalog(cmd *cobra.Command, flags *rootFlags, dbPath string, needFormulae, needCasks bool) (*brewCatalog, func(), error) {
	if !needFormulae && !needCasks {
		needFormulae = true
	}
	noop := func() {}
	mode := flags.dataSource
	if mode == "" {
		mode = "auto"
	}
	if mode != "live" {
		if dbPath == "" {
			dbPath = defaultDBPath("homebrew-pp-cli")
		}
		db, err := store.OpenWithContext(cmd.Context(), dbPath)
		if err != nil {
			if mode == "local" {
				return nil, nil, fmt.Errorf("opening local store: %w", err)
			}
		} else {
			// Every catalog the command needs must be synced before the
			// store is trusted; a formula-only sync must not make casks
			// look missing.
			required := make([]string, 0, 2)
			if needFormulae {
				required = append(required, "formula")
			}
			if needCasks {
				required = append(required, "cask")
			}
			missing := make([]string, 0, len(required))
			for _, r := range required {
				if state, err := readSyncHintState(db, r); err != nil || !state.hasState {
					missing = append(missing, r)
				}
			}
			if mode == "local" && len(missing) > 0 {
				_ = db.Close()
				return nil, nil, configErr(fmt.Errorf("local store has no synced %s catalog: run 'homebrew-pp-cli sync --resources %s' first, or use --data-source auto to download it", strings.Join(missing, " and "), strings.Join(missing, ",")))
			}
			if len(missing) == 0 {
				for _, r := range required {
					hintIfStale(cmd, db, r, flags.maxAge)
				}
				cat, err := loadBrewCatalog(db)
				_ = db.Close()
				if err != nil {
					return nil, nil, err
				}
				if len(cat.Formulae) == 0 && len(cat.Casks) == 0 {
					return nil, nil, configErr(fmt.Errorf("local catalog is empty: run 'homebrew-pp-cli sync' first, or use --data-source auto to download it"))
				}
				return cat, noop, nil
			}
			_ = db.Close()
		}
	}
	c, err := flags.newClient()
	if err != nil {
		return nil, nil, err
	}
	fmt.Fprintln(cmd.ErrOrStderr(), "hint: downloading the Homebrew catalog (run 'homebrew-pp-cli sync' once to reuse a local copy)")
	cat, err := fetchLiveCatalog(cmd.Context(), c, needFormulae, needCasks)
	if err != nil {
		return nil, nil, classifyAPIErrorOnly(err)
	}
	return cat, noop, nil
}

// fetchLiveCatalog downloads formula.json (and cask.json when asked) and
// builds the same name indexes as the synced store path.
func fetchLiveCatalog(ctx context.Context, c *client.Client, needFormulae, needCasks bool) (*brewCatalog, error) {
	cat := newBrewCatalog()
	if needFormulae {
		raw, err := c.Get(ctx, "/formula.json", nil)
		if err != nil {
			return nil, err
		}
		var formulae []*brewFormula
		if err := json.Unmarshal(raw, &formulae); err != nil {
			return nil, fmt.Errorf("decoding formula catalog: %w", err)
		}
		for _, f := range formulae {
			if f != nil && f.Name != "" {
				cat.Formulae[f.Name] = f
			}
		}
	}
	if needCasks {
		raw, err := c.Get(ctx, "/cask.json", nil)
		if err != nil {
			return nil, err
		}
		var casks []*brewCask
		if err := json.Unmarshal(raw, &casks); err != nil {
			return nil, fmt.Errorf("decoding cask catalog: %w", err)
		}
		for _, ck := range casks {
			if ck != nil && ck.Token != "" {
				cat.Casks[ck.Token] = ck
			}
		}
	}
	cat.buildIndexes()
	return cat, nil
}

// parseBrewCount parses analytics counts, which the API returns as
// strings with thousands separators ("526,704") or as numbers.
func parseBrewCount(v any) int {
	switch t := v.(type) {
	case float64:
		return int(t)
	case string:
		n, err := strconv.Atoi(strings.ReplaceAll(t, ",", ""))
		if err != nil {
			return 0
		}
		return n
	case json.Number:
		n, _ := t.Int64()
		return int(n)
	}
	return 0
}

// validBrewDays reports whether days is one of the published windows.
func validBrewDays(days string) bool {
	return days == "30d" || days == "90d" || days == "365d"
}

func brewDaysNumber(days string) float64 {
	switch days {
	case "30d":
		return 30
	case "90d":
		return 90
	case "365d":
		return 365
	}
	return 0
}

// fetchGroupedCounts fetches a grouped analytics file and returns counts
// keyed by formula name or cask token. Option variants such as
// "wget --HEAD" are excluded so the count matches the plain install.
// category is install, install-on-request, build-error or cask-install.
func fetchGroupedCounts(ctx context.Context, c *client.Client, category, days string) (map[string]int, error) {
	if !validBrewDays(days) {
		return nil, usageErr(fmt.Errorf("invalid window %q: use 30d, 90d or 365d", days))
	}
	path := fmt.Sprintf("/analytics/%s/homebrew-core/%s.json", category, days)
	itemKey := "formula"
	if category == "cask-install" {
		path = fmt.Sprintf("/analytics/cask-install/homebrew-cask/%s.json", days)
		itemKey = "cask"
	}
	raw, err := c.Get(ctx, path, nil)
	if err != nil {
		return nil, err
	}
	var doc struct {
		Formulae map[string][]map[string]any `json:"formulae"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("decoding %s analytics: %w", category, err)
	}
	out := make(map[string]int, len(doc.Formulae))
	for key, entries := range doc.Formulae {
		total := 0
		for _, e := range entries {
			name, _ := e[itemKey].(string)
			if name != "" && name != key {
				continue
			}
			total += parseBrewCount(e["count"])
		}
		out[key] = total
	}
	return out, nil
}

// brewSecurityFinding is one formula row from analytics/security/current.json.
type brewSecurityFinding struct {
	Formula  string `json:"formula"`
	Version  string `json:"version"`
	Open     int    `json:"open"`
	Patched  int    `json:"patched"`
	Fixed    int    `json:"fixed"`
	Critical int    `json:"critical"`
	High     int    `json:"high"`
}

// fetchSecurityFindings returns open security findings keyed by formula.
func fetchSecurityFindings(ctx context.Context, c *client.Client) (map[string]brewSecurityFinding, error) {
	raw, err := c.Get(ctx, "/analytics/security/current.json", nil)
	if err != nil {
		return nil, err
	}
	var doc struct {
		Available *bool                 `json:"available"`
		Formulae  []brewSecurityFinding `json:"formulae"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("decoding security findings: %w", err)
	}
	if doc.Available != nil && !*doc.Available {
		return nil, fmt.Errorf("the Homebrew security feed reports available=false")
	}
	out := make(map[string]brewSecurityFinding, len(doc.Formulae))
	for _, f := range doc.Formulae {
		out[f.Formula] = f
	}
	return out, nil
}

// analyticsCount reads one embedded analytics value, excluding option
// variants: analytics[category][window][name].
func analyticsCount(a map[string]map[string]map[string]int, category, window, name string) int {
	if a == nil {
		return 0
	}
	return a[category][window][name]
}

// transitiveDeps walks runtime dependencies (plus build deps when asked)
// breadth-first and returns each dependency with its depth.
func (c *brewCatalog) transitiveDeps(root string, includeBuild bool) []depNode {
	seen := map[string]bool{root: true}
	queue := []depNode{{Name: root, Depth: 0}}
	out := make([]depNode, 0)
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		f := c.Formulae[cur.Name]
		if f == nil {
			continue
		}
		deps := append([]string{}, f.Dependencies...)
		if includeBuild && cur.Depth == 0 {
			deps = append(deps, f.BuildDependencies...)
		}
		for _, d := range deps {
			if seen[d] {
				continue
			}
			seen[d] = true
			n := depNode{Name: d, Depth: cur.Depth + 1, Parent: cur.Name}
			out = append(out, n)
			queue = append(queue, n)
		}
	}
	return out
}

type depNode struct {
	Name   string `json:"name"`
	Depth  int    `json:"depth"`
	Parent string `json:"parent"`
}

// reverseIndex maps each formula to the formulae that list it as a
// runtime (and optionally build) dependency.
func (c *brewCatalog) reverseIndex(includeBuild bool) map[string][]string {
	idx := map[string][]string{}
	for name, f := range c.Formulae {
		deps := f.Dependencies
		if includeBuild {
			deps = append(append([]string{}, deps...), f.BuildDependencies...)
		}
		for _, d := range deps {
			idx[d] = append(idx[d], name)
		}
	}
	for k := range idx {
		sort.Strings(idx[k])
	}
	return idx
}

// transitiveDependents walks the reverse index breadth-first.
func (c *brewCatalog) transitiveDependents(root string, includeBuild bool, recursive bool) []depNode {
	idx := c.reverseIndex(includeBuild)
	seen := map[string]bool{root: true}
	queue := []depNode{{Name: root}}
	out := make([]depNode, 0)
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		if !recursive && cur.Depth >= 1 {
			continue
		}
		for _, d := range idx[cur.Name] {
			if seen[d] {
				continue
			}
			seen[d] = true
			n := depNode{Name: d, Depth: cur.Depth + 1, Parent: cur.Name}
			out = append(out, n)
			queue = append(queue, n)
		}
	}
	return out
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}
