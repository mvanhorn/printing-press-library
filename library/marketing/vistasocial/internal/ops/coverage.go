package ops

import (
	"fmt"
	"time"

	"github.com/mvanhorn/printing-press-library/library/marketing/vistasocial/internal/snapshots"
)

type CoverageOptions struct {
	WindowOptions
	Minimum  int
	Statuses []string
}

// Coverage never interprets a bounded absence as proof of a publishing gap.
func Coverage(posts, profiles *snapshots.Snapshot, o CoverageOptions) (Result, error) {
	if o.From == "" || o.To == "" || o.Timezone == "" {
		return Empty("required_window"), fmt.Errorf("--from, --to and --timezone are required")
	}
	if o.Minimum < 1 {
		return Empty("invalid_target"), fmt.Errorf("--minimum must be at least 1")
	}
	loc, start, end, err := dateWindow(o.WindowOptions)
	if err != nil {
		return Empty("invalid_window"), err
	}
	days := 0
	for day := start; day.Before(end); day = day.AddDate(0, 0, 1) {
		days++
		if days > 366 {
			return Empty("window_too_large"), fmt.Errorf("--from/--to window must not exceed 366 days")
		}
	}
	if len(o.Statuses) == 0 {
		o.Statuses = []string{"SCHEDULED"}
	}
	for _, status := range o.Statuses {
		if !member([]string{"SCHEDULED", "IN_REVIEW", "APPROVED", "REVIEW", "DRAFT", "REJECTED", "FAILED", "PUBLISHED", "REMINDER_SENT", "REMINDER_REJECTED", "REMINDER_PUBLISHED", "PROCESSING", "DELETED"}, status) {
			return Empty("invalid_status"), fmt.Errorf("--status contains unsupported publication status %q", status)
		}
	}
	if !scopesMatch(posts, profiles) {
		return Empty("auth_scope_mismatch"), nil
	}
	r := begin("no_matching_observed_records", posts, profiles)
	ids := sourceProfiles(posts, profiles, o.ProfileIDs)
	if len(ids) == 0 {
		r.Meta["reason"] = "no_profile_scope; capture profilesSearch or postsSearch with profile_ids"
		return r, nil
	}
	complete := coverageComplete(posts, ids, o, loc)
	counts := map[string]int{}
	invalid := 0
	for _, row := range uniqueRows(posts) {
		if !member(ids, Text(row["profile_id"])) || !member(o.Statuses, Text(row["status"])) {
			continue
		}
		t, ok := at(row["publish_at"])
		if !ok {
			invalid++
			continue
		}
		if inside(t, start, end) {
			counts[Text(row["profile_id"])+"/"+t.In(loc).Format("2006-01-02")]++
		}
	}
	if invalid > 0 {
		complete = false
	}
	names := profileRows(profiles)
	for _, id := range ids {
		for day := start; day.Before(end); day = day.AddDate(0, 0, 1) {
			date := day.Format("2006-01-02")
			count := counts[id+"/"+date]
			state := "unknown"
			if count >= o.Minimum {
				state = "observed_target_met"
			} else if complete {
				state = "below_target"
			}
			r.Results = append(r.Results, map[string]any{"profile_id": id, "profile_name": Text(names[id]["name"]), "date": date, "timezone": loc.String(), "observed": count, "minimum": o.Minimum, "state": state})
		}
	}
	r.Meta["complete"] = complete
	r.Meta["invalid_timestamps"] = invalid
	r.Meta["statuses"] = o.Statuses
	if !complete {
		r.Meta["reason"] = "partial_or_incompatible_scope; below-target cells remain unknown"
	} else {
		r.Meta["reason"] = "explicit_target_grid"
	}
	return finish(r, o.Limit), nil
}

func coverageComplete(s *snapshots.Snapshot, ids []string, o CoverageOptions, loc *time.Location) bool {
	if s == nil || !s.Complete || !hasStatuses(s, o.Statuses) || !projectedFields(s, "id", "profile_id", "status", "publish_at") {
		return false
	}
	if unexpectedScope(s.Scope, "profile_ids", "status", "dateFrom", "dateTo", "timezone", "response_mode", "include_profile", "include_insights", "include_media_urls", "include_full_message") {
		return false
	}
	if Text(s.Scope["dateFrom"]) == "" || Text(s.Scope["dateFrom"]) > o.From || Text(s.Scope["dateTo"]) < o.To {
		return false
	}
	if Text(s.Scope["timezone"]) != loc.String() {
		return false
	}
	stored := Strings(s.Scope["profile_ids"])
	for _, id := range ids {
		if !member(stored, id) {
			return false
		}
	}
	return true
}
