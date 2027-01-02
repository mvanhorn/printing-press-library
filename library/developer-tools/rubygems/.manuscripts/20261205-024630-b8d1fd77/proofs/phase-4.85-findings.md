# Phase 4.85 output review (status: WARN, all fixed)
- health first_released_at used the 2009 gemcutter import date for old gems: fixed, release time now prefers an earlier built_at (rails now reports 2004-10-25).
- blast-radius ranks only the first --max-scan dependents: disclosed in description, Long help, JSON note and human note.
- health median gap mixed maintenance-branch backports: fixed, gap now measured between successive new-highest non-prerelease releases (rails 34 days, nokogiri 25).
