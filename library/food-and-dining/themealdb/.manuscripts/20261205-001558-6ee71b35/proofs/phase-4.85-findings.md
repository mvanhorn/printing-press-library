# Phase 4.85 output review
status: WARN (3 warnings)
1. duplicate meal rows in mirror -> fixed: loader dedupes by idMeal, skips summary/envelope rows; full sync replaces mirror.
2. pick --area Thai empty on partial mirror -> full a-z sync mirrors all 790 meals; verified.
3. shopping-list decimals -> fixed: kitchen fractions, single-source measure kept verbatim.
