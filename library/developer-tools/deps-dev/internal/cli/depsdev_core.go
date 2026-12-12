// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-authored shared helpers for the deps.dev novel commands.

package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/mvanhorn/printing-press-library/library/developer-tools/deps-dev/internal/client"
	"github.com/mvanhorn/printing-press-library/library/developer-tools/deps-dev/internal/store"

	"github.com/spf13/cobra"
)

// depsSystems lists the package systems deps.dev v3 accepts.
var depsSystems = []string{"npm", "pypi", "go", "maven", "cargo", "nuget", "rubygems"}

// graphSystems lists systems with resolved dependency graphs.
var graphSystems = map[string]bool{"npm": true, "pypi": true, "maven": true, "cargo": true}

func normSystem(s string) (string, error) {
	v := strings.ToLower(strings.TrimSpace(s))
	for _, ok := range depsSystems {
		if v == ok {
			return v, nil
		}
	}
	return "", usageErr(fmt.Errorf("unknown system %q: use one of %s", s, strings.Join(depsSystems, ", ")))
}

func requireGraphSystem(system string) error {
	if !graphSystems[system] {
		return usageErr(fmt.Errorf("resolved dependency graphs are only available for npm, pypi, maven and cargo (got %s); use 'versions requirements' instead", system))
	}
	return nil
}

type depsVersionKey struct {
	System  string `json:"system"`
	Name    string `json:"name"`
	Version string `json:"version"`
}

func (k depsVersionKey) String() string { return k.Name + "@" + k.Version }

type depsPackageVersion struct {
	VersionKey   depsVersionKey `json:"versionKey"`
	PublishedAt  string         `json:"publishedAt"`
	IsDefault    bool           `json:"isDefault"`
	IsDeprecated bool           `json:"isDeprecated"`
}

type depsPackage struct {
	Versions []depsPackageVersion `json:"versions"`
}

type depsVersion struct {
	VersionKey    depsVersionKey `json:"versionKey"`
	PublishedAt   string         `json:"publishedAt"`
	IsDefault     bool           `json:"isDefault"`
	IsDeprecated  bool           `json:"isDeprecated"`
	DeprecatedWhy string         `json:"deprecatedReason"`
	Licenses      []string       `json:"licenses"`
	AdvisoryKeys  []struct {
		ID string `json:"id"`
	} `json:"advisoryKeys"`
	Links []struct {
		Label string `json:"label"`
		URL   string `json:"url"`
	} `json:"links"`
	SlsaProvenances []json.RawMessage `json:"slsaProvenances"`
	Attestations    []json.RawMessage `json:"attestations"`
	RelatedProjects []struct {
		ProjectKey struct {
			ID string `json:"id"`
		} `json:"projectKey"`
		RelationType string `json:"relationType"`
	} `json:"relatedProjects"`
}

func (v depsVersion) advisoryIDs() []string {
	out := make([]string, 0, len(v.AdvisoryKeys))
	for _, a := range v.AdvisoryKeys {
		out = append(out, a.ID)
	}
	return out
}

func (v depsVersion) sourceProject() string {
	for _, p := range v.RelatedProjects {
		if p.RelationType == "SOURCE_REPO" && p.ProjectKey.ID != "" {
			return p.ProjectKey.ID
		}
	}
	for _, p := range v.RelatedProjects {
		if p.ProjectKey.ID != "" {
			return p.ProjectKey.ID
		}
	}
	return ""
}

type depsGraph struct {
	Nodes []struct {
		VersionKey depsVersionKey `json:"versionKey"`
		Relation   string         `json:"relation"`
		Errors     []string       `json:"errors"`
	} `json:"nodes"`
	Edges []struct {
		FromNode    int    `json:"fromNode"`
		ToNode      int    `json:"toNode"`
		Requirement string `json:"requirement"`
	} `json:"edges"`
	Error string `json:"error"`
}

// paths returns, for every node index, the chain of package names from the
// root (node 0) to that node via a breadth-first walk.
func (g depsGraph) paths() map[int][]string {
	adj := map[int][]int{}
	for _, e := range g.Edges {
		if e.FromNode < 0 || e.FromNode >= len(g.Nodes) || e.ToNode < 0 || e.ToNode >= len(g.Nodes) {
			continue
		}
		adj[e.FromNode] = append(adj[e.FromNode], e.ToNode)
	}
	parent := map[int]int{0: -1}
	queue := []int{0}
	for len(queue) > 0 {
		n := queue[0]
		queue = queue[1:]
		for _, m := range adj[n] {
			if _, seen := parent[m]; !seen {
				parent[m] = n
				queue = append(queue, m)
			}
		}
	}
	out := map[int][]string{}
	for i := range g.Nodes {
		if _, ok := parent[i]; !ok {
			continue
		}
		chain := []string{}
		for cur := i; cur != -1; cur = parent[cur] {
			chain = append([]string{g.Nodes[cur].VersionKey.Name}, chain...)
		}
		out[i] = chain
	}
	return out
}

type depsAdvisory struct {
	AdvisoryKey struct {
		ID string `json:"id"`
	} `json:"advisoryKey"`
	URL         string   `json:"url"`
	Title       string   `json:"title"`
	Aliases     []string `json:"aliases"`
	Cvss3Score  float64  `json:"cvss3Score"`
	Cvss3Vector string   `json:"cvss3Vector"`
}

type depsScorecardCheck struct {
	Name          string `json:"name"`
	Score         int    `json:"score"`
	Reason        string `json:"reason"`
	Documentation struct {
		ShortDescription string `json:"shortDescription"`
		URL              string `json:"url"`
	} `json:"documentation"`
}

type depsProject struct {
	ProjectKey struct {
		ID string `json:"id"`
	} `json:"projectKey"`
	OpenIssuesCount int    `json:"openIssuesCount"`
	StarsCount      int    `json:"starsCount"`
	ForksCount      int    `json:"forksCount"`
	License         string `json:"license"`
	Description     string `json:"description"`
	Homepage        string `json:"homepage"`
	Scorecard       *struct {
		Date         string               `json:"date"`
		OverallScore float64              `json:"overallScore"`
		Checks       []depsScorecardCheck `json:"checks"`
	} `json:"scorecard"`
}

func packagePath(system, name string) string {
	p := replacePathParam("/v3/systems/{system}/packages/{name}", "system", system)
	return replacePathParam(p, "name", name)
}

func versionPath(system, name, version string) string {
	return packagePath(system, name) + replacePathParam("/versions/{version}", "version", version)
}

func projectPath(id string) string {
	return replacePathParam("/v3/projects/{id}", "id", id)
}

func advisoryPath(id string) string {
	return replacePathParam("/v3/advisories/{id}", "id", id)
}

func depsGet(ctx context.Context, c *client.Client, path string, params map[string]string, out any) error {
	data, err := c.Get(ctx, path, params)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("decoding %s: %w", path, err)
	}
	return nil
}

func isNotFound(err error) bool {
	var apiErr *client.APIError
	return errors.As(err, &apiErr) && apiErr.StatusCode == 404
}

// wrapLookupErr maps a 404 to the not-found exit code and other failures to
// the API exit code, naming what was being fetched.
func wrapLookupErr(what string, err error) error {
	if isNotFound(err) {
		return notFoundErr(fmt.Errorf("%s not found on deps.dev", what))
	}
	return apiErr(fmt.Errorf("fetching %s: %w", what, err))
}

// splitNameVersion splits "name@version" on the last '@' that is not the
// leading scope marker of an npm scoped package.
func splitNameVersion(s string) (string, string) {
	i := strings.LastIndex(s, "@")
	if i <= 0 {
		return s, ""
	}
	return s[:i], s[i+1:]
}

// defaultVersion returns the package's default version, falling back to the
// most recently published non-deprecated version.
func defaultVersion(pkg depsPackage) string {
	for _, v := range pkg.Versions {
		if v.IsDefault {
			return v.VersionKey.Version
		}
	}
	latest := ""
	latestAt := ""
	for _, v := range pkg.Versions {
		if v.IsDeprecated {
			continue
		}
		if v.PublishedAt > latestAt {
			latestAt = v.PublishedAt
			latest = v.VersionKey.Version
		}
	}
	return latest
}

func resolveVersion(ctx context.Context, c *client.Client, system, name, version string) (string, error) {
	if version != "" {
		return version, nil
	}
	var pkg depsPackage
	if err := depsGet(ctx, c, packagePath(system, name), nil, &pkg); err != nil {
		return "", wrapLookupErr(fmt.Sprintf("package %s/%s", system, name), err)
	}
	v := defaultVersion(pkg)
	if v == "" {
		return "", notFoundErr(fmt.Errorf("package %s/%s has no versions", system, name))
	}
	return v, nil
}

type fetchFailure struct {
	Key   string `json:"key"`
	Error string `json:"error"`
}

// fetchVersions fetches version detail for every key with bounded
// concurrency. Failures are returned separately, never as zero-valued rows.
func fetchVersions(ctx context.Context, c *client.Client, keys []depsVersionKey, workers int) (map[string]depsVersion, []fetchFailure) {
	if workers < 1 {
		workers = 1
	}
	out := make(map[string]depsVersion, len(keys))
	failures := make([]fetchFailure, 0)
	var mu sync.Mutex
	sem := make(chan struct{}, workers)
	var wg sync.WaitGroup
	for _, k := range keys {
		wg.Add(1)
		go func(k depsVersionKey) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				mu.Lock()
				failures = append(failures, fetchFailure{Key: k.String(), Error: ctx.Err().Error()})
				mu.Unlock()
				return
			}
			var v depsVersion
			sys := strings.ToLower(k.System)
			err := depsGet(ctx, c, versionPath(sys, k.Name, k.Version), nil, &v)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				failures = append(failures, fetchFailure{Key: k.String(), Error: err.Error()})
				return
			}
			out[k.String()] = v
		}(k)
	}
	wg.Wait()
	sort.Slice(failures, func(i, j int) bool { return failures[i].Key < failures[j].Key })
	return out, failures
}

func fetchAdvisories(ctx context.Context, c *client.Client, ids []string, workers int) (map[string]depsAdvisory, []fetchFailure) {
	out := make(map[string]depsAdvisory, len(ids))
	failures := make([]fetchFailure, 0)
	var mu sync.Mutex
	sem := make(chan struct{}, max(workers, 1))
	var wg sync.WaitGroup
	for _, id := range ids {
		wg.Add(1)
		go func(id string) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				mu.Lock()
				failures = append(failures, fetchFailure{Key: id, Error: ctx.Err().Error()})
				mu.Unlock()
				return
			}
			var a depsAdvisory
			err := depsGet(ctx, c, advisoryPath(id), nil, &a)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				failures = append(failures, fetchFailure{Key: id, Error: err.Error()})
				return
			}
			out[id] = a
		}(id)
	}
	wg.Wait()
	sort.Slice(failures, func(i, j int) bool { return failures[i].Key < failures[j].Key })
	return out, failures
}

// warnFailures prints a partial-failure note naming the real denominator.
func warnFailures(w interface{ Write([]byte) (int, error) }, what string, failed, total int) {
	if failed == 0 {
		return
	}
	fmt.Fprintf(w, "warning: %d of %d %s fetches failed; results cover the remaining %d (see fetch_failures)\n", failed, total, what, total-failed)
}

// sanitizeText removes control characters (including ESC, so no ANSI escape
// sequences) from remote strings before they reach a terminal. Newlines and
// tabs are kept.
func sanitizeText(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' {
			return r
		}
		if r < 0x20 || r == 0x7f || (r >= 0x80 && r < 0xa0) {
			return -1
		}
		return r
	}, s)
}

// sanitizeRows applies sanitizeText to every string cell of a human table.
func sanitizeRows(rows []map[string]any) []map[string]any {
	for _, row := range rows {
		for k, v := range row {
			if s, ok := v.(string); ok {
				row[k] = sanitizeText(s)
			}
		}
	}
	return rows
}

func clampWorkers(n int) int {
	if n < 1 {
		return 1
	}
	if n > 16 {
		return 16
	}
	return n
}

// fanoutRateLimit is the request ceiling fan-out commands use when the user
// did not pass --rate-limit. deps.dev documents no rate limit; the generic
// auto limiter starts at 2 req/s, which makes a 70-node graph walk take
// half a minute. 10 req/s stays polite while keeping audits interactive.
const fanoutRateLimit = 10.0

// newFanoutClient builds a client for commands that issue many lookups.
func newFanoutClient(cmd *cobra.Command, flags *rootFlags) (*client.Client, error) {
	if f := cmd.Flags().Lookup("rate-limit"); f != nil && !f.Changed {
		saved := flags.rateLimit
		flags.rateLimit = fanoutRateLimit
		defer func() { flags.rateLimit = saved }()
	}
	return flags.newClient()
}

// exitErr returns a non-error control-flow exit with the given code.
func exitErr(code int, err error) error { return &cliError{code: code, err: err} }

// cachedGraphNode is one dependency node persisted for the offline 'affected' command.
type cachedGraphNode struct {
	Name       string   `json:"name"`
	Version    string   `json:"version"`
	Relation   string   `json:"relation"`
	Path       []string `json:"path"`
	Advisories []string `json:"advisories"`
	// Unchecked is true when the node's version lookup failed during audit,
	// so an empty advisory list does not mean the node is clean.
	Unchecked bool `json:"unchecked,omitempty"`
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

type cachedGraph struct {
	System      string            `json:"system"`
	Name        string            `json:"name"`
	Version     string            `json:"version"`
	FetchedAt   string            `json:"fetched_at"`
	Nodes       []cachedGraphNode `json:"nodes"`
	GraphErrors []fetchFailure    `json:"graph_errors,omitempty"`
}

const graphResourceType = "dep_graphs"
const advisoryResourceType = "advisories"

// cacheGraph stores an audited graph (with per-node advisory ids) and any
// advisory records so 'affected' can answer offline. Best-effort: a store
// failure is reported on stderr and never fails the live command.
func cacheGraph(ctx context.Context, stderr interface{ Write([]byte) (int, error) }, g cachedGraph, advisories map[string]depsAdvisory) {
	if localDataDisabled() {
		return
	}
	dbPath := defaultDBPath("deps-dev-pp-cli")
	if err := os.MkdirAll(dirOf(dbPath), 0o700); err != nil {
		fmt.Fprintf(stderr, "warning: local cache unavailable: %v\n", err)
		return
	}
	db, err := store.OpenWithContext(ctx, dbPath)
	if err != nil {
		fmt.Fprintf(stderr, "warning: local cache unavailable: %v\n", err)
		return
	}
	defer db.Close()
	g.FetchedAt = time.Now().UTC().Format(time.RFC3339)
	data, err := json.Marshal(g)
	if err != nil {
		return
	}
	id := strings.ToLower(g.System) + "/" + g.Name + "@" + g.Version
	if err := db.Upsert(graphResourceType, id, data); err != nil {
		fmt.Fprintf(stderr, "warning: caching graph failed: %v\n", err)
		return
	}
	for aid, a := range advisories {
		ad, err := json.Marshal(a)
		if err != nil {
			continue
		}
		if err := db.Upsert(advisoryResourceType, aid, ad); err != nil {
			fmt.Fprintf(stderr, "warning: caching advisory %s failed: %v\n", aid, err)
		}
	}
}

func dirOf(p string) string {
	i := strings.LastIndexAny(p, `/\`)
	if i <= 0 {
		return "."
	}
	return p[:i]
}

// graphResolutionErrors collects top-level and per-node resolution errors
// reported by deps.dev on a :dependencies response.
func graphResolutionErrors(system, name, version string, g depsGraph) []fetchFailure {
	errs := make([]fetchFailure, 0)
	rootKey := fmt.Sprintf("%s/%s@%s", system, name, version)
	if msg := strings.TrimSpace(g.Error); msg != "" {
		errs = append(errs, fetchFailure{Key: rootKey, Error: msg})
	}
	for _, n := range g.Nodes {
		nodeKey := n.VersionKey.String()
		if n.VersionKey.Name == "" && n.VersionKey.Version == "" {
			nodeKey = rootKey
		}
		for _, e := range n.Errors {
			if msg := strings.TrimSpace(e); msg != "" {
				errs = append(errs, fetchFailure{Key: nodeKey, Error: msg})
			}
		}
	}
	return errs
}

// fetchGraph fetches a version's resolved dependency graph and extracts any
// top-level or per-node resolution errors. An empty graph with a resolution
// error fails immediately; a partial graph returns its errors so callers can
// warn, record them in reports, and fail strict gates.
func fetchGraph(ctx context.Context, c *client.Client, system, name, version string) (depsGraph, []fetchFailure, error) {
	var g depsGraph
	if err := depsGet(ctx, c, versionPath(system, name, version)+":dependencies", nil, &g); err != nil {
		return g, nil, wrapLookupErr(fmt.Sprintf("dependency graph for %s/%s@%s", system, name, version), err)
	}
	graphErrs := graphResolutionErrors(system, name, version, g)
	if len(g.Nodes) == 0 && len(graphErrs) > 0 {
		return g, graphErrs, apiErr(fmt.Errorf("deps.dev could not resolve %s/%s@%s: %s", system, name, version, graphErrs[0].Error))
	}
	return g, graphErrs, nil
}

func warnGraphErrors(w interface{ Write([]byte) (int, error) }, errs []fetchFailure) {
	if len(errs) == 0 {
		return
	}
	fmt.Fprintf(w, "warning: dependency graph resolution reported %d error(s); results may omit unresolved dependencies (see graph_errors): %s\n", len(errs), sanitizeText(errs[0].Error))
}

func incompleteGateErr(gate string, graphErrs, fetchFailures int) error {
	switch {
	case graphErrs > 0 && fetchFailures > 0:
		return fmt.Errorf("%s incomplete: %d graph resolution error(s) and %d lookup failure(s) (see graph_errors and fetch_failures)", gate, graphErrs, fetchFailures)
	case graphErrs > 0:
		return fmt.Errorf("%s incomplete: %d graph resolution error(s) (see graph_errors)", gate, graphErrs)
	default:
		return fmt.Errorf("%s incomplete: %d lookup failure(s) (see fetch_failures)", gate, fetchFailures)
	}
}

// loadGraph fetches the resolved graph and the per-node version details.
func loadGraph(ctx context.Context, c *client.Client, system, name, version string, workers int) (depsGraph, map[string]depsVersion, []fetchFailure, []fetchFailure, error) {
	g, graphErrs, err := fetchGraph(ctx, c, system, name, version)
	if err != nil {
		return g, nil, graphErrs, nil, err
	}
	keys := make([]depsVersionKey, 0, len(g.Nodes))
	for _, n := range g.Nodes {
		keys = append(keys, n.VersionKey)
	}
	versions, failures := fetchVersions(ctx, c, keys, workers)
	return g, versions, graphErrs, failures, nil
}
