package ops

import (
	"sort"
	"time"

	"github.com/mvanhorn/printing-press-library/library/marketing/vistasocial/internal/snapshots"
)

func Readiness(posts, profiles *snapshots.Snapshot, o WindowOptions, now time.Time) (Result, error) {
	_, start, end, err := dateWindow(o)
	if err != nil {
		return Empty("invalid_window"), err
	}
	if !scopesMatch(posts, profiles) {
		return Empty("auth_scope_mismatch"), nil
	}
	r := begin("no_matching_observed_records", posts, profiles)
	if posts == nil {
		r.Meta["reason"] = "no_posts_snapshot"
		return r, nil
	}
	if now.IsZero() {
		now = time.Now()
	}
	names := profileRows(profiles)
	invalid, checked, unknown := 0, 0, 0
	for _, row := range uniqueRows(posts) {
		if Text(row["status"]) != "SCHEDULED" || !selected(o.ProfileIDs, row) {
			continue
		}
		t, ok := at(row["publish_at"])
		if !ok {
			invalid++
			continue
		}
		if !t.After(now) || !inside(t, start, end) {
			continue
		}
		checked++
		profile := names[Text(row["profile_id"])]
		state := health(Text(profile["status"]))
		if state == "ok" {
			continue
		}
		if state == "unknown" {
			unknown++
		}
		out := copyFields(row, "id", "profile_id", "profile_name", "publish_at", "timezone", "internal_link", "published_link", "publication_group_id")
		out["profile_status"] = state
		out["reported_status"] = Text(profile["status"])
		out["status_detail"] = Text(profile["status_detail"])
		out["profile_name"] = Text(profile["name"])
		out["classification"] = "observed_delivery_exposure"
		r.Results = append(r.Results, out)
	}
	sort.Slice(r.Results, func(i, j int) bool {
		a, _ := at(r.Results[i]["publish_at"])
		b, _ := at(r.Results[j]["publish_at"])
		if a.Equal(b) {
			return Text(r.Results[i]["id"]) < Text(r.Results[j]["id"])
		}
		return a.Before(b)
	})
	complete := posts.Complete && PostsScopeCovers(posts, o) && profiles != nil && profiles.Complete && projectedFields(profiles, "id", "status") && unknown == 0 && invalid == 0
	r.Meta["as_of"] = now.UTC()
	r.Meta["checked_future_scheduled"] = checked
	r.Meta["unknown_profile_states"] = unknown
	r.Meta["invalid_timestamps"] = invalid
	r.Meta["complete"] = complete
	if !complete {
		r.Meta["reason"] = "partial_or_unknown_scope; only observed exposures are reported"
	}
	return finish(r, o.Limit), nil
}
