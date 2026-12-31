# Phase 4.95 local code review
Reviewer: general-purpose subagent over the 10 hand-written files. 3 errors, 2 warnings, 6 nits; all fixed in place:
- term check --cleaned wrote to stderr (cmd.Println) -> stdout.
- short last page re-fetched rows when --max not a multiple of 200 -> constant limit, trim after append.
- term check not_found matched "400"/"404" in error text (could swallow 5xx for GO:0004000) -> errors.As *client.APIError status.
- gene slim counted NOT-qualified rows -> skipped.
- term lineage --relations not query-escaped -> url.QueryEscape.
- nits: term no longer listed as its own ancestor; truncation notes for profile/shared/slim; --max<0, empty --go-usage, empty --slim-ids rejected; human "No results." for empty lineage; gene evidence documents NOT handling.
