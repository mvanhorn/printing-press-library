# Phase 4.85 output review: gitlab-pp-cli

status: WARN (6 warnings, 0 errors), 7/7 novel commands sampled live. All 6 fixed in place:

1. latest_tag took GitLab's update-order head (v19.4.6 while v19.6.2 existed). Fixed: latestTag reads 20 recent tags and picks the highest stable, non-namespaced version.
2. projects brief latest_release picked by publish date. Fixed: highest version among the 20 newest releases.
3. releases diff listed v17.5.x backports for a v17.5.0..v17.6.0 range. Fixed: excluded by default, --include-backports restores them; releases_filter explains the rule.
4. releases_in_range was in publish-date order. Fixed: sorted by version, highest first, then capped by --max-releases.
5. groups pulse dropped dormant projects past --limit silently. Fixed: stderr note plus more_projects_not_scanned=true.
6. median_wall_minutes unrounded. Fixed: rounded to 0.1.
