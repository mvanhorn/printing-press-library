# Phase 4.85 output review findings

status: WARN (2 warnings, both fixed in-session)
1. format-bugs: debt limit printed three identical "Debt Not Subject to Limit" rows. Fixed: category label now carries debt_catg_desc ("Debt Not Subject to Limit: Unamortized Discount (-)"). Re-verified live.
2. query-intent: fx rate substring match returned Niger+Nigeria for "niger". Fixed: exact country or full-label match is preferred before substring hits. Re-verified live (niger -> Niger-Cfa Franc, guinea -> Guinea-Franc).
Arithmetic, date snapping, formatting and currency-code checks passed.
