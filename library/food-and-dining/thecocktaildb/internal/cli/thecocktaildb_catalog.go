// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/mvanhorn/printing-press-library/library/food-and-dining/thecocktaildb/internal/client"
	"github.com/mvanhorn/printing-press-library/library/food-and-dining/thecocktaildb/internal/cliutil"
	"github.com/mvanhorn/printing-press-library/library/food-and-dining/thecocktaildb/internal/cocktail"
	"github.com/mvanhorn/printing-press-library/library/food-and-dining/thecocktaildb/internal/store"
	"github.com/spf13/cobra"
)

// catalogResource is the resource_type the letter sweep stores drinks under,
// so framework `search --type drinks` and `sql` see the same rows.
const catalogResource = "drinks"

// catalogLetters is the first-letter index TheCocktailDB exposes on the free key.
const catalogLetters = "abcdefghijklmnopqrstuvwxyz0123456789"

// TheCocktailDB answers "no match" with {"drinks":null} (search, lookup) or the
// legacy string {"drinks":"no data found"} (filter). Normalize both to an empty
// array so every command and MCP tool sees one shape.
var noDataBody = regexp.MustCompile(`^\s*\{\s*"(drinks|ingredients)"\s*:\s*(null|"no data found"|"None Found")\s*\}\s*$`)

type emptyResultTransport struct{ base http.RoundTripper }

func (t emptyResultTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := t.base.RoundTrip(req)
	if err != nil || resp == nil || resp.Body == nil || resp.StatusCode != http.StatusOK {
		return resp, err
	}
	const maxBody = 32 << 20
	body, readErr := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	_ = resp.Body.Close()
	if readErr != nil {
		return nil, readErr
	}
	if len(body) > maxBody {
		return nil, fmt.Errorf("response from %s exceeds %d bytes", req.URL.Path, maxBody)
	}
	if m := noDataBody.FindSubmatch(body); m != nil {
		body = []byte(fmt.Sprintf(`{"%s":[]}`, m[1]))
		resp.ContentLength = int64(len(body))
		resp.Header.Del("Content-Length")
	}
	resp.Body = io.NopCloser(bytes.NewReader(body))
	return resp, nil
}

func init() {
	registerClientHook(func(c *client.Client) error {
		if c == nil || c.HTTPClient == nil {
			return nil
		}
		base := c.HTTPClient.Transport
		if base == nil {
			base = http.DefaultTransport
		}
		if _, already := base.(emptyResultTransport); already {
			return nil
		}
		c.HTTPClient.Transport = emptyResultTransport{base: base}
		return nil
	})
	registerNovelCommand(func(root *cobra.Command, flags *rootFlags) {
		addNovelCommandIfAbsent(root, newCatalogCmd(flags))
	})
}

// drinksFromEnvelope pulls the drinks array out of a {"drinks":[...]} body.
func drinksFromEnvelope(data json.RawMessage) ([]json.RawMessage, error) {
	var env struct {
		Drinks json.RawMessage `json:"drinks"`
	}
	if err := json.Unmarshal(data, &env); err != nil {
		return nil, fmt.Errorf("decoding drinks envelope: %w", err)
	}
	items := make([]json.RawMessage, 0)
	if len(env.Drinks) == 0 || env.Drinks[0] != '[' {
		return items, nil
	}
	if err := json.Unmarshal(env.Drinks, &items); err != nil {
		return nil, fmt.Errorf("decoding drinks array: %w", err)
	}
	return items, nil
}

func parseDrinks(items []json.RawMessage) []cocktail.Drink {
	out := make([]cocktail.Drink, 0, len(items))
	for _, it := range items {
		if d, err := cocktail.ParseDrink(it); err == nil {
			out = append(out, d)
		}
	}
	return out
}

// resolveDrinkLive finds one drink by numeric ID or by name (exact name match
// preferred, else the first search hit).
func resolveDrinkLive(ctx context.Context, c *client.Client, query string) (cocktail.Drink, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return cocktail.Drink{}, usageErr(fmt.Errorf("a drink name or ID is required"))
	}
	isID := true
	for _, r := range query {
		if r < '0' || r > '9' {
			isID = false
			break
		}
	}
	var data json.RawMessage
	var err error
	if isID {
		data, err = c.Get(ctx, "/lookup.php", map[string]string{"i": query})
	} else {
		data, err = c.Get(ctx, "/search.php", map[string]string{"s": query})
	}
	if err != nil {
		return cocktail.Drink{}, fmt.Errorf("looking up %q: %w", query, err)
	}
	items, err := drinksFromEnvelope(data)
	if err != nil {
		return cocktail.Drink{}, err
	}
	drinks := parseDrinks(items)
	if isID && len(drinks) == 0 {
		// Some drinks have all-digit names ("252", "747"); fall back to name search.
		if data, err = c.Get(ctx, "/search.php", map[string]string{"s": query}); err != nil {
			return cocktail.Drink{}, fmt.Errorf("looking up %q: %w", query, err)
		}
		if items, err = drinksFromEnvelope(data); err != nil {
			return cocktail.Drink{}, err
		}
		drinks = parseDrinks(items)
	}
	if len(drinks) == 0 {
		return cocktail.Drink{}, notFoundErr(fmt.Errorf("no drink matches %q; try 'thecocktaildb-pp-cli drinks search --name %s'", query, query))
	}
	for _, d := range drinks {
		if strings.EqualFold(d.Name, query) {
			return d, nil
		}
	}
	return drinks[0], nil
}

func catalogDBPath(dbPath string) string {
	if dbPath != "" {
		return dbPath
	}
	return defaultDBPath("thecocktaildb-pp-cli")
}

// refreshCatalog sweeps the first-letter index and stores every full drink
// record locally. Under live dogfood it sweeps a few letters to fit the
// per-command time budget.
// catalogSweepRate is the request ceiling (per second) for a catalog sweep
// when --rate-limit is left on auto. TheCocktailDB sends no rate-limit headers,
// so auto mode would stay at its 2/s start pace and a 36-letter sweep would take
// ~19s. 5/s keeps a full sweep near 10s and stays polite to a shared free API;
// an explicit --rate-limit always wins.
const catalogSweepRate = 5.0

func newSweepClient(flags *rootFlags) (*client.Client, error) {
	if flags.rateLimit != client.RateLimitAuto {
		return flags.newClient()
	}
	flags.rateLimit = catalogSweepRate
	defer func() { flags.rateLimit = client.RateLimitAuto }()
	return flags.newClient()
}

// catalogWorkers bounds concurrent letter requests during a catalog sweep.
const catalogWorkers = 4

func refreshCatalog(ctx context.Context, flags *rootFlags, db *store.Store, progress io.Writer) (int, []string, error) {
	c, err := newSweepClient(flags)
	if err != nil {
		return 0, nil, err
	}
	letters := []rune(catalogLetters)
	if cliutil.IsDogfoodEnv() {
		letters = []rune("mg")
	}
	// Fetch letters with a small worker pool (the free API answers each letter
	// in well under a second; sequential sweeps took ~15s), then merge in
	// letter order so stored output is deterministic.
	type letterResult struct {
		items []json.RawMessage
		err   error
	}
	results := make([]letterResult, len(letters))
	sem := make(chan struct{}, catalogWorkers)
	var wg sync.WaitGroup
	for i, l := range letters {
		wg.Add(1)
		go func(i int, l rune) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			if ctx.Err() != nil {
				results[i].err = ctx.Err()
				return
			}
			data, err := c.Get(ctx, "/search.php", map[string]string{"f": string(l)})
			if err != nil {
				results[i].err = err
				return
			}
			results[i].items, results[i].err = drinksFromEnvelope(data)
		}(i, l)
	}
	wg.Wait()
	all := make([]json.RawMessage, 0, 512)
	failures := make([]string, 0)
	for i, l := range letters {
		if results[i].err != nil {
			failures = append(failures, fmt.Sprintf("%c: %v", l, results[i].err))
			continue
		}
		all = append(all, results[i].items...)
	}
	if ctx.Err() != nil {
		// Keep what was already fetched; a later refresh fills the rest.
		if len(all) > 0 {
			_, _, _ = db.UpsertBatch(catalogResource, all)
		}
		return 0, failures, fmt.Errorf("catalog refresh interrupted after %d drinks (raise --timeout): %w", len(all), ctx.Err())
	}
	if len(all) == 0 && len(failures) > 0 {
		return 0, failures, fmt.Errorf("catalog refresh failed for every letter: %s", strings.Join(failures, "; "))
	}
	if len(failures) == 0 && len(letters) == len(catalogLetters) {
		if err := db.ClearResourceType(ctx, catalogResource); err != nil {
			return 0, failures, err
		}
	}
	stored, _, err := db.UpsertBatch(catalogResource, all)
	if err != nil {
		return 0, failures, fmt.Errorf("storing drinks: %w", err)
	}
	if err := db.SaveSyncState(catalogResource, "", stored); err != nil {
		return stored, failures, fmt.Errorf("saving sync state: %w", err)
	}
	if progress != nil && len(failures) > 0 {
		fmt.Fprintf(progress, "warning: %d of %d letters failed: %s\n", len(failures), len(letters), strings.Join(failures, "; "))
	}
	return stored, failures, nil
}

// loadCatalog opens the local store and returns every synced drink. When the
// catalog is empty it refreshes it first (one sweep of the free letter index).
// thinCatalogThreshold is the drink count below which the local catalog is
// treated as incomplete; a full first-letter sweep holds about 440 drinks.
const thinCatalogThreshold = 300

// emptyResultNote explains an empty result, pointing at catalog refresh when
// the local catalog is too small to be trusted; otherwise it returns fallback.
func emptyResultNote(scanned int, fallback string) string {
	if scanned < thinCatalogThreshold {
		return fmt.Sprintf("the local catalog holds only %d drinks (a full sweep has about 440); run 'thecocktaildb-pp-cli catalog refresh' and retry", scanned)
	}
	return fallback
}

func loadCatalog(ctx context.Context, cmd *cobra.Command, flags *rootFlags, dbPath string) (*store.Store, []cocktail.Drink, error) {
	path := catalogDBPath(dbPath)
	db, err := store.OpenWithContext(ctx, path)
	if err != nil {
		return nil, nil, fmt.Errorf("opening database: %w", err)
	}
	drinks, err := readCatalog(ctx, db)
	if err != nil {
		_ = db.Close() // already returning the read error
		return nil, nil, err
	}
	// Live lookups (drinks get/random/filter) can leave a few rows behind, so
	// decide on the parsed full recipes and whether a sweep ever ran.
	_, lastSynced, _, _ := db.GetSyncState(catalogResource)
	if lastSynced.IsZero() && len(drinks) < thinCatalogThreshold {
		hintIfUnsynced(cmd, db, catalogResource)
		fmt.Fprintln(cmd.ErrOrStderr(), "local cocktail catalog has not been fetched yet; fetching it now (thecocktaildb-pp-cli catalog refresh)")
		if _, _, err := refreshCatalog(ctx, flags, db, cmd.ErrOrStderr()); err != nil {
			_ = db.Close() // already returning the read error
			return nil, nil, err
		}
		if drinks, err = readCatalog(ctx, db); err != nil {
			_ = db.Close() // already returning the read error
			return nil, nil, err
		}
	} else {
		hintIfStale(cmd, db, catalogResource, flags.maxAge)
	}
	return db, drinks, nil
}

// readCatalog parses stored drink rows into full recipes, keeping the most
// recently stored copy of each drink ID and skipping partial rows.
func readCatalog(ctx context.Context, db *store.Store) ([]cocktail.Drink, error) {
	rows, err := db.ListResourceData(ctx, catalogResource)
	if err != nil {
		return nil, err
	}
	byID := make(map[string]int, len(rows))
	drinks := make([]cocktail.Drink, 0, len(rows))
	for _, r := range rows {
		d, err := cocktail.ParseDrink(r)
		if err != nil || len(d.Ingredients) == 0 {
			continue
		}
		if i, ok := byID[d.ID]; ok && d.ID != "" {
			drinks[i] = d
			continue
		}
		byID[d.ID] = len(drinks)
		drinks = append(drinks, d)
	}
	return drinks, nil
}

// openBar opens the local store for bar reads and writes.
func openBar(ctx context.Context, dbPath string) (*store.Store, error) {
	db, err := store.OpenWithContext(ctx, catalogDBPath(dbPath))
	if err != nil {
		return nil, fmt.Errorf("opening database: %w", err)
	}
	return db, nil
}

func barNames(ctx context.Context, db *store.Store) ([]string, error) {
	items, err := db.ListBarItems(ctx)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(items))
	for _, it := range items {
		names = append(names, it.Name)
	}
	return names, nil
}

type catalogRefreshView struct {
	Stored   int      `json:"stored"`
	Failures []string `json:"failures"`
	DB       string   `json:"db"`
	At       string   `json:"refreshed_at"`
}

func newCatalogCmd(flags *rootFlags) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "catalog",
		Short: "Mirror TheCocktailDB drink catalog locally for makeable, unlock, pick, and search",
		Annotations: map[string]string{
			"pp:data-source": "live",
		},
	}
	var dbPath string
	refresh := &cobra.Command{
		Use:   "refresh",
		Short: "Fetch every drink reachable on the free key (first-letter sweep a-z, 0-9) into the local store",
		Long: strings.Trim(`
Fetch every drink TheCocktailDB's free test key exposes by sweeping the
first-letter index (a-z, 0-9) and store the full records locally. The free key
returns at most 25 drinks per letter, so the local catalog holds the few hundred
drinks reachable without a Premium key. makeable, unlock, and pick run this
automatically the first time; run it again to refresh.`, "\n"),
		Example: "  thecocktaildb-pp-cli catalog refresh",
		Annotations: map[string]string{
			"pp:data-source": "live",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "catalog refresh")
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			path := catalogDBPath(dbPath)
			db, err := store.OpenWithContext(ctx, path)
			if err != nil {
				return fmt.Errorf("opening database: %w", err)
			}
			defer db.Close()
			stored, failures, err := refreshCatalog(ctx, flags, db, cmd.ErrOrStderr())
			if err != nil {
				return err
			}
			view := catalogRefreshView{Stored: stored, Failures: failures, DB: path, At: time.Now().UTC().Format(time.RFC3339)}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), view, flags)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Stored %d drinks in %s\n", stored, path)
			return nil
		},
	}
	refresh.Flags().StringVar(&dbPath, "db", "", "Database path (default: the CLI's local store)")
	cmd.AddCommand(refresh)
	return cmd
}
