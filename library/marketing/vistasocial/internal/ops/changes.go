package ops

import (
	"sort"

	"github.com/mvanhorn/printing-press-library/library/marketing/vistasocial/internal/snapshots"
)

func Changes(history []snapshots.Snapshot, limit int) Result {
	if len(history) < 2 {
		return Empty("no_compatible_baseline; retain two snapshots with identical operation, filters and projection")
	}
	ordered := append([]snapshots.Snapshot{}, history...)
	sort.SliceStable(ordered, func(i, j int) bool { return ordered[i].ID > ordered[j].ID })
	after := &ordered[0]
	var before *snapshots.Snapshot
	for i := 1; i < len(ordered); i++ {
		if snapshots.Compatible(*after, ordered[i]) && scopesMatch(after, &ordered[i]) {
			before = &ordered[i]
			break
		}
	}
	if before == nil {
		return Empty("no_compatible_baseline; filters, projection or account scope changed")
	}
	r := begin("no_observed_changes", before, after)
	oldRows, newRows := indexRows(before), indexRows(after)
	for _, id := range sortedKeys(newRows) {
		n := newRows[id]
		old, exists := oldRows[id]
		if !exists {
			kind := "first_observed"
			if before.Complete {
				kind = "added_to_scope"
			}
			r.Results = append(r.Results, map[string]any{"id": id, "change": kind, "after": n})
			continue
		}
		fields := map[string]any{}
		keys := map[string]bool{}
		for k := range old {
			keys[k] = true
		}
		for k := range n {
			keys[k] = true
		}
		for _, k := range sortedKeys(keys) {
			a, aok := old[k]
			b, bok := n[k]
			if aok != bok || !stringEqual(a, b) {
				change := map[string]any{"before_present": aok, "after_present": bok}
				if aok {
					change["before"] = a
				}
				if bok {
					change["after"] = b
				}
				fields[k] = change
			}
		}
		if len(fields) > 0 {
			r.Results = append(r.Results, map[string]any{"id": id, "change": "modified", "fields": fields})
		}
	}
	if before.Complete && after.Complete {
		for _, id := range sortedKeys(oldRows) {
			if _, ok := newRows[id]; !ok {
				r.Results = append(r.Results, map[string]any{"id": id, "change": "left_scope", "before": oldRows[id]})
			}
		}
	}
	r.Meta["before_snapshot_id"] = before.ID
	r.Meta["after_snapshot_id"] = after.ID
	r.Meta["departures_suppressed"] = !before.Complete || !after.Complete
	if len(r.Results) > 0 {
		r.Meta["reason"] = "observed_snapshot_differences; left_scope never proves deletion"
	}
	return finish(r, limit)
}

func indexRows(s *snapshots.Snapshot) map[string]map[string]any {
	out := map[string]map[string]any{}
	for _, row := range uniqueRows(s) {
		out[snapshots.StableID(row)] = row
	}
	return out
}
