# Changelog

This file is maintained by printing-press-library release automation. Do not hand-edit release sections in normal PRs.

## 2027.1.1 - 2027-01-02

- feat(peloton): add opt-in class scheduling (#2751).

## 2026.9.15 - 2026-09-22

- docs(peloton): document five upstream field-semantics quirks (#2039).

## 2026.9.14 - 2026-09-21

- feat(peloton): default workouts_list's user_id to a live profile lookup (#2033).

## 2026.9.13 - 2026-09-21

- fix(peloton): fall back to bootstrap on dead refresh_token, stop masking 4xx/5xx (#2031).

## 2026.9.12 - 2026-09-20

- fix(peloton): reject resuming a paginated cursor at a different limit (#2030).

## 2026.9.11 - 2026-09-20

- fix(peloton): recover next_cursor when select drops show_next/page (#2029).

## 2026.9.10 - 2026-09-20

- fix(peloton): only exempt select-named fields from FirstPageOnlyFields strip (#2025).

## 2026.9.9 - 2026-09-13

- fix(peloton): response bloat, resumable pagination, and sync warning visibility (#1991).

## 2026.9.8 - 2026-09-12

- fix(peloton): leftover from #1986 — companion binary diagnostic (#1989).

## 2026.9.7 - 2026-09-12

- fix(peloton): leftover from #1981 — live endpoint select/verbose strip (#1988).

## 2026.9.6 - 2026-09-12

- fix(peloton): workflow status --json/--agent returns a structured envelope (#1983).

## 2026.9.5 - 2026-09-12

- fix(peloton): declare classes_search/classes_catalog filter params (#1980).

## 2026.9.4 - 2026-09-12

- fix(peloton): add store_total and resume_cursor to sync_complete (#1985).

## 2026.9.3 - 2026-09-12

- fix(peloton): mark workouts as a critical sync resource (#1982).

## 2026.9.2 - 2026-09-12

- fix(peloton): add --limit to offline classes search (#1984).

## 2026.9.1 - 2026-09-11

- fix: fail closed on ambiguous fleet write retries (#1978).

## 2026.8.4 - 2026-08-22

- test(peloton): add live-round-14 turn-bit regression test (#1780).

## 2026.8.3 - 2026-08-21

- feat(peloton): add classes_detail dependent sync, and the bugs found building it (#1774).

## 2026.8.2 - 2026-08-21

- fix(peloton): repair auth, offline/sync store gaps, and add bounded/resumable dependent sync (#1773).

## 2026.8.1 - 2026-08-17

- fix(catalog): align Go fallback docs with toolchain floor (#1735).

## 2026.7.1 - 2026-07-18

- Baseline release metadata added for this published CLI.
