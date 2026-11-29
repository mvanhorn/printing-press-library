package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"time"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/social-and-messaging/reddit/internal/store"
)

// The transcendence commands (triage, rapsheet, mod-audit, queue-age,
// sub-digest, since, watch, bans expiring) read the local SQLite mirror that
// `sync` populates. Reddit wraps every item as {"kind":"t3","data":{...}}, and
// the generic syncer may store either that wrapper or the inner object. The
// helpers below normalize both so the commands do not depend on which shape
// landed in the mirror.

// openMirror opens the local mirror read-only. When the mirror does not exist
// yet it prints an actionable hint (naming the sync command), emits an empty
// JSON array for machine callers, and returns ok=false so the command can
// return nil — a missing mirror is an empty-cache state, not an error.
func openMirror(cmd *cobra.Command, flags *rootFlags, syncHint string) (*store.Store, bool) {
	dbPath := defaultDBPath("reddit-pp-cli")
	if _, err := os.Stat(dbPath); os.IsNotExist(err) {
		fmt.Fprintf(cmd.ErrOrStderr(),
			"no local mirror at %s\nrun: reddit-pp-cli %s\n", dbPath, syncHint)
		if flags.asJSON || flags.agent {
			fmt.Fprintln(cmd.OutOrStdout(), "[]")
		}
		return nil, false
	}
	db, err := store.OpenReadOnlyContext(cmd.Context(), dbPath)
	if err != nil {
		fmt.Fprintf(cmd.ErrOrStderr(), "opening mirror: %v\n", err)
		if flags.asJSON || flags.agent {
			fmt.Fprintln(cmd.OutOrStdout(), "[]")
		}
		return nil, false
	}
	return db, true
}

// mirrorThings returns the normalized (unwrapped) objects for a resource type
// from the mirror. Each returned map is the meaningful Reddit object with a
// "_kind" key carrying the thing kind (t1/t3/modaction/...) when present.
func mirrorThings(db *store.Store, resourceType string, limit int) []map[string]any {
	rows, err := db.List(resourceType, limit)
	if err != nil {
		return nil
	}
	out := make([]map[string]any, 0, len(rows))
	for _, raw := range rows {
		if m := unwrapThing(raw); m != nil {
			out = append(out, m)
		}
	}
	return out
}

// unwrapThing pulls the inner object out of Reddit's {kind, data} wrapper. It
// descends at most twice (some listings double-wrap) and preserves the kind.
func unwrapThing(raw json.RawMessage) map[string]any {
	var m map[string]any
	if json.Unmarshal(raw, &m) != nil || m == nil {
		return nil
	}
	kind := sVal(m, "kind")
	for i := 0; i < 2; i++ {
		d, ok := m["data"].(map[string]any)
		if !ok {
			break
		}
		// Only descend when the outer object is a bare {kind,data} wrapper;
		// stop once we reach an object that itself carries content fields.
		if _, hasAuthor := m["author"]; hasAuthor {
			break
		}
		if k := sVal(m, "kind"); k != "" {
			kind = k
		}
		m = d
	}
	if kind != "" {
		if _, exists := m["_kind"]; !exists {
			m["_kind"] = kind
		}
	}
	return m
}

// sVal reads a string field, tolerating nil and non-string JSON values.
func sVal(m map[string]any, key string) string {
	switch v := m[key].(type) {
	case string:
		return v
	case float64:
		return fmt.Sprintf("%v", v)
	case bool:
		if v {
			return "true"
		}
		return "false"
	default:
		return ""
	}
}

// fVal reads a numeric field (JSON numbers decode as float64).
func fVal(m map[string]any, key string) float64 {
	switch v := m[key].(type) {
	case float64:
		return v
	case int:
		return float64(v)
	case int64:
		return float64(v)
	default:
		return 0
	}
}

// thingKind returns the normalized kind (t1 comment, t3 link, ...).
func thingKind(m map[string]any) string {
	if k := sVal(m, "_kind"); k != "" {
		return k
	}
	return sVal(m, "kind")
}

// createdTime converts a Reddit created_utc epoch-seconds field to time.Time.
func createdTime(m map[string]any) (time.Time, bool) {
	sec := fVal(m, "created_utc")
	if sec <= 0 {
		return time.Time{}, false
	}
	return time.Unix(int64(sec), 0).UTC(), true
}

// ageHours returns whole hours since created_utc, or -1 when unknown.
func ageHours(m map[string]any) float64 {
	t, ok := createdTime(m)
	if !ok {
		return -1
	}
	return time.Since(t).Hours()
}

// emitMirror renders a view honoring --json/--agent/--select, falling back to
// pretty JSON. Transcendence output is inherently structured, so JSON is the
// default rather than a bespoke table.
func emitMirror(cmd *cobra.Command, flags *rootFlags, view any) error {
	if flags.asJSON || flags.agent || !isTerminal(cmd.OutOrStdout()) {
		return printJSONFiltered(cmd.OutOrStdout(), view, flags)
	}
	enc := json.NewEncoder(cmd.OutOrStdout())
	enc.SetIndent("", "  ")
	return enc.Encode(view)
}

// round1 rounds to one decimal place for readable hour/rate values.
func round1(f float64) float64 {
	if f < 0 {
		return f
	}
	return float64(int64(f*10+0.5)) / 10
}

// appendNote joins two note fragments with "; ", tolerating an empty first.
func appendNote(existing, add string) string {
	if existing == "" {
		return add
	}
	return existing + "; " + add
}
