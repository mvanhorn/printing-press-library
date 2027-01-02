# Phase 4.85 agentic output review

status: WARN (2 format warnings, both fixed)
- surge echoed begin/end as YYYYMMDD: now YYYY-MM-DD. Default time zone stays gmt (documented in --time-zone help) because lst_ldt repeats one hour of timestamps at the fall DST change, which would mis-join observed and predicted rows.
- currents slack reported units "feet, knots": now "knots" (or "cm/s" with --units metric).
No relevance, dropped-source or ranking findings. Live sample 6/6 pass.
