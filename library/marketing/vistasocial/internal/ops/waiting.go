package ops

import (
	"sort"
	"time"

	"github.com/mvanhorn/printing-press-library/library/marketing/vistasocial/internal/snapshots"
)

type WaitingOptions struct {
	WindowOptions
	Now       time.Time
	OlderThan time.Duration
}

func Waiting(inbox, profiles *snapshots.Snapshot, o WaitingOptions) (Result, error) {
	_, start, end, err := dateWindow(o.WindowOptions)
	if err != nil {
		return Empty("invalid_window"), err
	}
	r := begin("no_matching_observed_records", inbox, profiles)
	if inbox == nil {
		r.Meta["reason"] = "no_unanswered_snapshot; capture inboxSearch with has_replies=false"
		return r, nil
	}
	if !scopesMatch(inbox, profiles) {
		return Empty("auth_scope_mismatch"), nil
	}
	unanswered, ok := inbox.Scope["has_replies"].(bool)
	if !ok || unanswered {
		r.Meta["reason"] = "snapshot_does_not_establish_unanswered; require has_replies=false"
		r.Meta["complete"] = false
		return r, nil
	}
	if own, _ := inbox.Scope["own"].(bool); own {
		r.Meta["reason"] = "snapshot_is_outbound; require inbound own=false"
		r.Meta["complete"] = false
		return r, nil
	}
	if o.Now.IsZero() {
		o.Now = time.Now()
	}
	names := profileRows(profiles)
	invalid := 0
	for _, row := range uniqueRows(inbox) {
		if !selected(o.ProfileIDs, row) {
			continue
		}
		if replies, _ := row["has_replies"].(bool); replies {
			invalid++
			continue
		}
		if own, _ := row["own"].(bool); own {
			invalid++
			continue
		}
		t, ok := at(row["received"])
		if !ok || t.After(o.Now) {
			invalid++
			continue
		}
		age := o.Now.Sub(t)
		if age < o.OlderThan || !inside(t, start, end) {
			continue
		}
		out := copyFields(row, "inbox_id", "conversation_id", "profile_id", "message", "message_truncated", "url", "vista_url", "network", "type", "received", "seen", "acknowledged", "starred")
		out["id"] = snapshots.StableID(row)
		out["profile_name"] = Text(names[Text(row["profile_id"])]["name"])
		out["age_seconds"] = int64(age.Seconds())
		out["unanswered_evidence"] = "snapshot_scope.has_replies=false"
		r.Results = append(r.Results, out)
	}
	sort.Slice(r.Results, func(i, j int) bool {
		a, b := r.Results[i]["age_seconds"].(int64), r.Results[j]["age_seconds"].(int64)
		if a == b {
			return Text(r.Results[i]["id"]) < Text(r.Results[j]["id"])
		}
		return a > b
	})
	r.Meta["as_of"] = o.Now.UTC()
	complete := inbox.Complete && WaitingScopeCovers(inbox, o) && invalid == 0
	r.Meta["complete"] = complete
	r.Meta["invalid_rows"] = invalid
	if !complete {
		r.Meta["reason"] = "partial_unanswered_scope; not a complete backlog count"
	}
	return finish(r, o.Limit), nil
}
