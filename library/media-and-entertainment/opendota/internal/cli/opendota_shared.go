// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written shared helpers for the OpenDota novel commands.

package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/opendota/internal/client"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/opendota/internal/store"
)

// heroInfo is the subset of /heroes that the novel commands need.
type heroInfo struct {
	ID        int    `json:"id"`
	Name      string `json:"name"`
	Localized string `json:"localized_name"`
}

// heroAliases maps common community shorthand to the localized hero name.
var heroAliases = map[string]string{
	"am": "Anti-Mage", "antimage": "Anti-Mage", "sf": "Shadow Fiend", "cm": "Crystal Maiden",
	"qop": "Queen of Pain", "od": "Outworld Destroyer", "pa": "Phantom Assassin",
	"wk": "Wraith King", "void": "Faceless Void", "fv": "Faceless Void", "np": "Nature's Prophet",
	"furion": "Nature's Prophet", "ta": "Templar Assassin", "wr": "Windranger", "bs": "Bloodseeker",
	"sk": "Sand King", "es": "Earthshaker", "ss": "Shadow Shaman", "aa": "Ancient Apparition",
	"ck": "Chaos Knight", "dk": "Dragon Knight", "pl": "Phantom Lancer", "ls": "Lifestealer",
	"tb": "Terrorblade", "ww": "Winter Wyvern", "kotl": "Keeper of the Light", "veno": "Venomancer",
}

// termSafe strips control characters from remote strings before they reach a terminal.
func termSafe(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, s)
}

// numFieldOK reads a JSON number (or numeric string) from a decoded object,
// returning (val, true) only when the key is present and parses as a number.
func numFieldOK(obj map[string]any, key string) (float64, bool) {
	switch v := obj[key].(type) {
	case float64:
		return v, true
	case json.Number:
		f, err := v.Float64()
		return f, err == nil
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
		return f, err == nil
	}
	return 0, false
}

// numField reads a JSON number (or numeric string) from a decoded object.
func numField(obj map[string]any, key string) float64 {
	v, _ := numFieldOK(obj, key)
	return v
}

// boolField reads a JSON boolean from obj, returning (val, true) only when present and boolean.
func boolField(obj map[string]any, key string) (bool, bool) {
	v, ok := obj[key].(bool)
	return v, ok
}

// openStoreForLiveFallback opens the local store for read-only reference lookups
// (such as hero name tables) unless --data-source live forbids store reads.
func openStoreForLiveFallback(ctx context.Context, flags *rootFlags) *store.Store {
	if flags != nil && flags.dataSource == "live" {
		return nil
	}
	db, _ := openStoreForRead(ctx, "opendota-pp-cli")
	return db
}

func strField(obj map[string]any, key string) string {
	if s, ok := obj[key].(string); ok {
		return termSafe(s)
	}
	return ""
}

// localResourceRows returns the decoded JSON rows synced for resourceType.
// db may be nil (no local mirror yet); that returns no rows.
func localResourceRows(ctx context.Context, db *store.Store, resourceType string) ([]map[string]any, error) {
	if db == nil {
		return nil, nil
	}
	rows, err := db.DB().QueryContext(ctx, `SELECT data FROM resources WHERE resource_type = ?`, resourceType)
	if err != nil {
		return nil, fmt.Errorf("reading local %s: %w", resourceType, err)
	}
	defer func() { _ = rows.Close() }()
	var raw []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, err
		}
		raw = append(raw, s)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := make([]map[string]any, 0, len(raw))
	for _, s := range raw {
		var obj map[string]any
		if json.Unmarshal([]byte(s), &obj) == nil {
			out = append(out, obj)
		}
	}
	return out, nil
}

// liveArray fetches a JSON array endpoint.
func liveArray(ctx context.Context, c *client.Client, path string, params map[string]string) ([]map[string]any, error) {
	data, err := c.Get(ctx, path, params)
	if err != nil {
		return nil, err
	}
	var out []map[string]any
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, fmt.Errorf("decoding %s: %w", path, err)
	}
	return out, nil
}

func liveObject(ctx context.Context, c *client.Client, path string, params map[string]string) (map[string]any, error) {
	data, err := c.Get(ctx, path, params)
	if err != nil {
		return nil, err
	}
	var out map[string]any
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, fmt.Errorf("decoding %s: %w", path, err)
	}
	return out, nil
}

// loadHeroRows returns hero rows for resourceType ("heroes" or "hero-stats"),
// preferring the local mirror and falling back to one live call when the
// mirror has none and a client is available.
func loadHeroRows(ctx context.Context, db *store.Store, c *client.Client, resourceType, livePath string) ([]map[string]any, string, error) {
	rows, err := localResourceRows(ctx, db, resourceType)
	if err != nil {
		return nil, "", err
	}
	if len(rows) > 0 {
		return rows, "local", nil
	}
	if c == nil {
		return nil, "local", nil
	}
	rows, err = liveArray(ctx, c, livePath, nil)
	if err != nil {
		return nil, "", err
	}
	return rows, "live", nil
}

// heroIndex builds an id -> heroInfo map from /heroes or /heroStats rows.
func heroIndex(rows []map[string]any) map[int]heroInfo {
	idx := make(map[int]heroInfo, len(rows))
	for _, r := range rows {
		id := int(numField(r, "id"))
		if id == 0 {
			continue
		}
		idx[id] = heroInfo{ID: id, Name: strField(r, "name"), Localized: strField(r, "localized_name")}
	}
	return idx
}

func heroName(idx map[int]heroInfo, id int) string {
	if h, ok := idx[id]; ok && h.Localized != "" {
		return h.Localized
	}
	return fmt.Sprintf("hero %d", id)
}

func normHero(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.TrimPrefix(s, "npc_dota_hero_")
	return strings.NewReplacer(" ", "", "_", "", "-", "", "'", "").Replace(s)
}

// resolveHero turns a hero id, localized name, internal name, or common alias into an id.
func resolveHero(idx map[int]heroInfo, input string) (int, error) {
	in := strings.TrimSpace(input)
	if in == "" {
		return 0, fmt.Errorf("empty hero name")
	}
	if n, err := strconv.Atoi(in); err == nil {
		if _, ok := idx[n]; ok || len(idx) == 0 {
			return n, nil
		}
		return 0, fmt.Errorf("unknown hero id %d", n)
	}
	if alias, ok := heroAliases[strings.ToLower(in)]; ok {
		in = alias
	}
	want := normHero(in)
	ids := make([]int, 0, len(idx))
	for id := range idx {
		ids = append(ids, id)
	}
	sort.Ints(ids)
	for _, id := range ids {
		h := idx[id]
		if normHero(h.Localized) == want || normHero(h.Name) == want {
			return id, nil
		}
	}
	var prefix []int
	for _, id := range ids {
		if strings.HasPrefix(normHero(idx[id].Localized), want) {
			prefix = append(prefix, id)
		}
	}
	if len(prefix) == 1 {
		return prefix[0], nil
	}
	if len(prefix) > 1 {
		names := make([]string, 0, len(prefix))
		for _, id := range prefix {
			names = append(names, idx[id].Localized)
		}
		return 0, fmt.Errorf("hero %q is ambiguous: %s", input, strings.Join(names, ", "))
	}
	return 0, fmt.Errorf("unknown hero %q (use a hero name like \"Pudge\" or a numeric id)", input)
}

// errNoPlayer marks a player search that returned no hits.
var errNoPlayer = errors.New("no player found")

// resolvePlayer returns an account id from a numeric id or a persona-name search.
func resolvePlayer(ctx context.Context, c *client.Client, input string) (int64, string, error) {
	in := strings.TrimSpace(input)
	if n, err := strconv.ParseInt(in, 10, 64); err == nil && n > 0 {
		return n, "", nil
	}
	results, err := liveArray(ctx, c, "/search", map[string]string{"q": in})
	if err != nil {
		return 0, "", fmt.Errorf("searching players for %q: %w", in, err)
	}
	if len(results) == 0 {
		return 0, "", fmt.Errorf("%w matching %q", errNoPlayer, in)
	}
	return int64(numField(results[0], "account_id")), strField(results[0], "personaname"), nil
}

// bracketRate returns (picks, wins) for a rank bracket 1-8, or all brackets when bracket is 0.
func bracketRate(row map[string]any, bracket int) (float64, float64) {
	if bracket >= 1 && bracket <= 8 {
		return numField(row, fmt.Sprintf("%d_pick", bracket)), numField(row, fmt.Sprintf("%d_win", bracket))
	}
	var p, w float64
	for b := 1; b <= 8; b++ {
		p += numField(row, fmt.Sprintf("%d_pick", b))
		w += numField(row, fmt.Sprintf("%d_win", b))
	}
	return p, w
}

func ratio(num, den float64) float64 {
	if den <= 0 {
		return 0
	}
	return math.Round(num/den*10000) / 10000
}

// wrapNovelAPIErrors maps raw client errors from a live novel command to the
// structured exit codes (404 -> 3, 429 -> 7, other API failures -> 5).
func wrapNovelAPIErrors(cmd *cobra.Command) {
	run := cmd.RunE
	cmd.RunE = func(c *cobra.Command, args []string) error {
		return classifyAPIErrorOnly(run(c, args))
	}
}

// rankTierLabel converts OpenDota rank_tier (e.g. 54) into a medal name.
func rankTierLabel(tier int) string {
	medals := []string{"", "Herald", "Guardian", "Crusader", "Archon", "Legend", "Ancient", "Divine", "Immortal"}
	m := tier / 10
	if m < 1 || m >= len(medals) {
		return ""
	}
	if m == 8 {
		return "Immortal"
	}
	return fmt.Sprintf("%s %d", medals[m], tier%10)
}
