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

// catalogSweepRate is the request ceiling (per second) for a catalog sweep
// when --rate-limit is left on auto. TheCocktailDB sends no rate-limit headers,
// so auto mode would stay at its 2/s start pace and a 36-letter sweep would take
// ~19s. 5/s keeps a full sweep near 10s and stays polite to a shared free API;
// an explicit --rate-limit always wins.
const catalogSweepRate = 5.0

// The sweep client bypasses the response cache: a refresh must see what the
// API returns now, or a retired drink (or a letter that is failing) would be
// masked by a cached page.
func newSweepClient(flags *rootFlags) (*client.Client, error) {
	var c *client.Client
	var err error
	if flags.rateLimit != client.RateLimitAuto {
		c, err = flags.newClient()
	} else {
		flags.rateLimit = catalogSweepRate
		c, err = flags.newClient()
		flags.rateLimit = client.RateLimitAuto
	}
	if err != nil {
		return nil, err
	}
	c.NoCache = true
	return c, nil
}

// catalogWorkers bounds concurrent letter requests during a catalog sweep.
const catalogWorkers = 4

// refreshCatalog sweeps the first-letter index and stores every full drink
// record locally. Under live dogfood it sweeps a few letters to fit the
// per-command time budget.
//
// Every catalog write goes through one store.CommitCatalog transaction, which
// is exclusive across processes, and every row is tagged with its sweep
// generation. A full sweep starts a new generation; letters that fail stay
// pending for that generation, the rows already stored are kept, and the next
// catalog use (or catalog refresh) retries them. A retry (retry=true) fetches
// only the pending letters of the generation it read at the start and commits
// against that generation: if a newer sweep started meanwhile, the retry writes
// nothing. Rows of older generations are pruned, and the sync time recorded,
// only in the commit that completes every letter of a generation.
func refreshCatalog(ctx context.Context, flags *rootFlags, db *store.Store, progress io.Writer, retry bool) (int, []string, error) {
	if localDataDisabled() {
		return 0, nil, usageErr(fmt.Errorf("local copies are disabled (%s=1), so the catalog cannot be stored; unset it to use catalog refresh, makeable, unlock, and pick", noLocalDataEnvVar))
	}
	commit := store.CatalogCommit{Mode: store.CatalogNewSweep}
	letters := []rune(catalogLetters)
	if retry {
		gen, pending, err := db.CatalogSweepState(ctx)
		if err != nil {
			return 0, nil, err
		}
		if pending == "" {
			return 0, nil, nil
		}
		commit = store.CatalogCommit{Mode: store.CatalogRetry, Gen: gen}
		letters = []rune(pending)
	} else if cliutil.IsDogfoodEnv() {
		commit.Mode = store.CatalogSample
		letters = []rune("mg")
	}
	c, err := newSweepClient(flags)
	if err != nil {
		return 0, nil, err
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
	failures := make([]string, 0)
	var done, failed strings.Builder
	for i, l := range letters {
		if results[i].err != nil {
			failures = append(failures, fmt.Sprintf("%c: %v", l, results[i].err))
			failed.WriteRune(l)
			continue
		}
		done.WriteRune(l)
		commit.Items = append(commit.Items, results[i].items...)
	}
	commit.Done, commit.Failed = done.String(), failed.String()
	if commit.Mode == store.CatalogSample && commit.Done == "" {
		return 0, failures, fmt.Errorf("catalog refresh failed for every letter: %s", strings.Join(failures, "; "))
	}
	// Commit on a context free of the sweep deadline: the fetched drinks and
	// the pending markers must land even when --timeout ran out mid-sweep.
	res, err := db.CommitCatalog(context.WithoutCancel(ctx), catalogResource, commit)
	if err != nil {
		return 0, failures, fmt.Errorf("storing drinks: %w", err)
	}
	if res.Superseded {
		if progress != nil {
			fmt.Fprintf(progress, "note: a newer catalog refresh started while retrying letters %q; kept its data and wrote nothing from this retry\n", string(letters))
		}
		return 0, failures, nil
	}
	if commit.Mode == store.CatalogSample && len(failures) == 0 {
		if err := db.SaveSyncState(catalogResource, "", res.Stored); err != nil {
			return res.Stored, failures, fmt.Errorf("saving sync state: %w", err)
		}
	}
	if len(failures) == 0 {
		return res.Stored, failures, nil
	}
	if ctx.Err() != nil {
		return res.Stored, failures, fmt.Errorf("catalog refresh interrupted after %d drinks; letters %q will be retried on next use (raise --timeout): %w", res.Stored, commit.Failed, ctx.Err())
	}
	if res.Stored == 0 {
		return 0, failures, fmt.Errorf("catalog refresh failed for every letter: %s", strings.Join(failures, "; "))
	}
	if progress != nil {
		fmt.Fprintf(progress, "warning: %d of %d letters failed (%s); kept %d fetched drinks, the failed letters will be retried on next use or with 'thecocktaildb-pp-cli catalog refresh'\n", len(failures), len(letters), commit.Failed, res.Stored)
	}
	return res.Stored, failures, nil
}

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

// catalogRetryBudget bounds the pending-letter retry inside makeable, unlock,
// and pick. It runs on its own context, separate from --timeout, so a slow
// retry cannot use up the command's deadline and the stored catalog stays
// usable either way. A variable so tests can shorten it.
var catalogRetryBudget = 15 * time.Second

// loadCatalog opens the local store and returns every synced drink plus the
// bar inventory. It fills the catalog on first use and retries letters that
// failed earlier. The bar is read before any network work, so a retry that
// outlasts --timeout cannot leave the caller with an expired context for its
// remaining local reads.
func loadCatalog(ctx context.Context, cmd *cobra.Command, flags *rootFlags, dbPath string) (*store.Store, []cocktail.Drink, []string, error) {
	path := catalogDBPath(dbPath)
	db, err := store.OpenWithContext(ctx, path)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("opening database: %w", err)
	}
	bar, err := barNames(ctx, db)
	if err != nil {
		_ = db.Close() // already returning the read error
		return nil, nil, nil, err
	}
	db, drinks, err := loadCatalogDrinks(ctx, cmd, flags, db)
	if err != nil {
		return nil, nil, nil, err
	}
	return db, drinks, bar, nil
}

// loadCatalogDrinks reads the stored catalog from an open store, filling or
// retrying it as needed. It closes db on error.
func loadCatalogDrinks(ctx context.Context, cmd *cobra.Command, flags *rootFlags, db *store.Store) (*store.Store, []cocktail.Drink, error) {
	drinks, err := readCatalog(ctx, db)
	if err != nil {
		_ = db.Close() // already returning the read error
		return nil, nil, err
	}
	if localDataDisabled() {
		// Read whatever catalog already exists, but never fill it.
		if len(drinks) == 0 {
			_ = db.Close() // returning the disabled-store error
			return nil, nil, usageErr(fmt.Errorf("no local catalog and local copies are disabled (%s=1); makeable, unlock, and pick need a stored catalog", noLocalDataEnvVar))
		}
		return db, drinks, nil
	}
	// Live lookups (drinks get/random/filter) can leave a few rows behind, so
	// decide on the parsed full recipes, whether a sweep ever completed, and
	// whether letters from an earlier sweep still need a retry.
	_, lastSynced, _, _ := db.GetSyncState(catalogResource)
	pending, err := db.CatalogPending(ctx)
	if err != nil {
		_ = db.Close() // returning the read error
		return nil, nil, err
	}
	switch {
	case lastSynced.IsZero() && len(drinks) < thinCatalogThreshold && pending == "":
		hintIfUnsynced(cmd, db, catalogResource)
		fmt.Fprintln(cmd.ErrOrStderr(), "local cocktail catalog has not been fetched yet; fetching it now (thecocktaildb-pp-cli catalog refresh)")
		if _, _, err := refreshCatalog(ctx, flags, db, cmd.ErrOrStderr(), false); err != nil {
			_ = db.Close() // returning the refresh error
			return nil, nil, err
		}
	case pending != "":
		fmt.Fprintf(cmd.ErrOrStderr(), "retrying catalog letters that failed last time: %s\n", pending)
		retryCtx, cancelRetry := context.WithTimeout(context.WithoutCancel(ctx), catalogRetryBudget)
		_, _, rerr := refreshCatalog(retryCtx, flags, db, cmd.ErrOrStderr(), true)
		cancelRetry()
		// Re-read on a context independent of --timeout so the fallback to the
		// stored rows works even when the command deadline has passed.
		fresh, readErr := readCatalog(context.WithoutCancel(ctx), db)
		if readErr == nil {
			drinks = fresh
		}
		if rerr != nil {
			if len(drinks) == 0 {
				_ = db.Close() // returning the refresh error
				return nil, nil, rerr
			}
			fmt.Fprintf(cmd.ErrOrStderr(), "warning: retry failed (%v); using the %d drinks already stored\n", rerr, len(drinks))
		}
		return db, drinks, nil
	default:
		hintIfStale(cmd, db, catalogResource, flags.maxAge)
		return db, drinks, nil
	}
	if drinks, err = readCatalog(ctx, db); err != nil {
		_ = db.Close() // returning the read error
		return nil, nil, err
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
automatically the first time; run it again to refresh. A refresh only replaces
the stored catalog after every letter succeeds; failed letters are kept as
pending and retried on the next use. Refused when THECOCKTAILDB_NO_LOCAL_DATA=1.`, "\n"),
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
			stored, failures, err := refreshCatalog(ctx, flags, db, cmd.ErrOrStderr(), false)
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
