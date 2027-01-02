# Phase 4.85 output review: WARN, 3 findings, all fixed
1. schedule density counted already-played games when /schedule/now started on yesterday: default now the local date and days before the start date are dropped (filterWeekFrom + test).
2. team next division_rank showed "A division #7": now uses divisionName ("Atlantic #7").
3. players form game log rows mixed goalie and skater fields in camelCase: now position-specific snake_case rows (logRowView + test).
