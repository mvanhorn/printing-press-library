package ops

import (
	"time"

	"github.com/mvanhorn/printing-press-library/library/marketing/vistasocial/internal/snapshots"
)

// projectedFields establishes that selecting rows by a required field did not
// silently discard records because a snapshot projection omitted that field.
func projectedFields(s *snapshots.Snapshot, fields ...string) bool {
	if s == nil {
		return false
	}
	if len(s.Projection) > 0 {
		for _, field := range fields {
			if !member(s.Projection, field) {
				return false
			}
		}
	}
	if len(s.Rows) == 0 {
		return len(s.Projection) > 0
	}
	for _, row := range s.Rows {
		for _, field := range fields {
			if !nonempty(row[field]) {
				return false
			}
		}
	}
	return true
}

func profileScopeCovers(stored, requested []string) bool {
	if len(stored) == 0 {
		return true
	}
	// A bounded set cannot clear an unspecified account-wide profile request.
	if len(requested) == 0 {
		return false
	}
	for _, id := range requested {
		if !member(stored, id) {
			return false
		}
	}
	return true
}

// PostsScopeCovers is also used by CLI snapshot selection. Completeness of the
// fetch is separate: a matching partial capture remains useful observed data.
func PostsScopeCovers(s *snapshots.Snapshot, o WindowOptions) bool {
	if s == nil || !hasStatuses(s, []string{"SCHEDULED"}) || !projectedFields(s, "id", "profile_id", "status", "publish_at") {
		return false
	}
	if unexpectedScope(s.Scope, "profile_ids", "status", "dateFrom", "dateTo", "timezone", "response_mode", "include_profile", "include_insights", "include_media_urls", "include_full_message") {
		return false
	}
	if !profileScopeCovers(Strings(s.Scope["profile_ids"]), o.ProfileIDs) {
		return false
	}
	// An absent request bound asks about more than a bounded calendar snapshot.
	// Conversely, omitted API date bounds can have account-dependent defaults,
	// so only explicit bounds and timezone establish the requested calendar.
	if o.From == "" || o.To == "" || Text(s.Scope["dateFrom"]) == "" || Text(s.Scope["dateTo"]) == "" {
		return false
	}
	loc, start, end, err := dateWindow(o)
	if err != nil {
		return false
	}
	if Text(s.Scope["timezone"]) != loc.String() {
		return false
	}
	a, err := time.ParseInLocation("2006-01-02", Text(s.Scope["dateFrom"]), loc)
	if err != nil {
		return false
	}
	b, err := time.ParseInLocation("2006-01-02", Text(s.Scope["dateTo"]), loc)
	if err != nil {
		return false
	}
	b = b.AddDate(0, 0, 1)
	return !a.After(start) && !b.Before(end)
}

// WaitingScopeCovers proves the retained inbox selection contains the entire
// requested age/date/profile range, rather than only the observed matches.
func WaitingScopeCovers(s *snapshots.Snapshot, o WaitingOptions) bool {
	if s == nil || !projectedFields(s, "inbox_id", "profile_id", "received") {
		return false
	}
	unanswered, ok := s.Scope["has_replies"].(bool)
	if !ok || unanswered {
		return false
	}
	if own, _ := s.Scope["own"].(bool); own {
		return false
	}
	if unexpectedScope(s.Scope, "profile_id", "has_replies", "own", "received_after", "received_before", "full_text", "include_parent") {
		return false
	}
	if !profileScopeCovers(Strings(s.Scope["profile_id"]), o.ProfileIDs) {
		return false
	}
	_, start, end, err := dateWindow(o.WindowOptions)
	if err != nil {
		return false
	}
	now := o.Now
	if now.IsZero() {
		now = time.Now()
	}
	cutoff := now.Add(-o.OlderThan)
	if end.IsZero() || cutoff.Before(end) {
		end = cutoff
	}
	if raw := Text(s.Scope["received_after"]); raw != "" {
		a, ok := at(raw)
		if !ok || start.IsZero() || !a.Before(start) {
			return false
		}
	}
	if raw := Text(s.Scope["received_before"]); raw != "" {
		b, ok := at(raw)
		if !ok || !b.After(end) {
			return false
		}
	}
	return true
}
