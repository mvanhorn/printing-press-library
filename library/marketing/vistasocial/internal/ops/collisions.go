package ops

import (
	"sort"
	"time"

	"github.com/mvanhorn/printing-press-library/library/marketing/vistasocial/internal/snapshots"
)

func Collisions(posts *snapshots.Snapshot, o WindowOptions) (Result, error) {
	_, start, end, err := dateWindow(o)
	if err != nil {
		return Empty("invalid_window"), err
	}
	r := begin("no_matching_observed_records", posts)
	if posts == nil {
		r.Meta["reason"] = "no_posts_snapshot"
		return r, nil
	}
	groups := map[string][]map[string]any{}
	invalid := 0
	for _, row := range uniqueRows(posts) {
		if Text(row["status"]) != "SCHEDULED" || !selected(o.ProfileIDs, row) {
			continue
		}
		t, ok := at(row["publish_at"])
		if !ok || !nonempty(row["profile_id"]) {
			invalid++
			continue
		}
		if !inside(t, start, end) {
			continue
		}
		key := Text(row["profile_id"]) + "/" + t.UTC().Format(time.RFC3339Nano)
		groups[key] = append(groups[key], row)
	}
	for _, key := range sortedKeys(groups) {
		rows := groups[key]
		if len(rows) < 2 {
			continue
		}
		sort.Slice(rows, func(i, j int) bool { return snapshots.StableID(rows[i]) < snapshots.StableID(rows[j]) })
		ids := make([]string, 0, len(rows))
		for _, row := range rows {
			ids = append(ids, snapshots.StableID(row))
		}
		t, _ := at(rows[0]["publish_at"])
		r.Results = append(r.Results, map[string]any{"profile_id": Text(rows[0]["profile_id"]), "publish_at": t.UTC().Format(time.RFC3339Nano), "publication_ids": ids, "count": len(ids), "classification": "same_profile_same_instant_candidate"})
	}
	complete := posts.Complete && PostsScopeCovers(posts, o) && invalid == 0
	r.Meta["complete"] = complete
	r.Meta["invalid_rows"] = invalid
	if !complete {
		r.Meta["reason"] = "partial_scope; only observed collisions can be reported"
	}
	return finish(r, o.Limit), nil
}
