# Phase 4.85 agentic output review

status: WARN (2 warnings, both fixed in-session)
1. pulse 1% liquidity came from 100 levels and understated deep books with no flag. Fixed: 500-level snapshot plus liquidity_is_lower_bound flag when the ladder does not reach 1%; help points to `book --bands 1`.
2. book default --limit 1000 repeated identical figures across wide bands. Fixed: without explicit --limit, book deepens once to 5000 levels when the widest band is not covered; remaining gaps keep truncated=true.
Other samples (movers, rules, candles) judged correct.
