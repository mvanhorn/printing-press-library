# Changelog

This file is maintained by printing-press-library release automation. Do not hand-edit release sections in normal PRs.

## 2026.12.3 - 2026-12-10

- fix(cli): return every row from Store.List for a non-positive limit (developer-tools) (#2658).

## 2026.12.2 - 2026-12-09

- fix(sec-edgar): default facts get/frame --taxonomy to us-gaap (#2652).

## 2026.12.1 - 2026-12-07

- fix(sec-edgar): accept compatible CIK inputs and restore validation (#2643).

## 2026.11.3 - 2026-11-12

- feat(sec-edgar): resolve tickers through EFTS when company_tickers.json is blocked (#2461).

## 2026.11.2 - 2026-11-12

- fix(sec-edgar): honor --csv and --plain on piped output (#2462).

## 2026.11.1 - 2026-11-09

- fix(sec-edgar): accept string CIK in companyfacts and frames (#2449).

## 2026.9.1 - 2026-09-11

- fix: fail closed on ambiguous fleet write retries (#1978).

## 2026.8.1 - 2026-08-17

- fix(catalog): align Go fallback docs with toolchain floor (#1735).

## 2026.7.1 - 2026-07-08

- fix(catalog): require Go 1.26.5 across published modules (#1467).

## 2026.6.3 - 2026-06-21

- fix(catalog): require Go 1.26.4 across published modules (#1308).

## 2026.6.2 - 2026-06-11

- feat(sec-edgar): add ownership command for DEF 14A beneficial-ownership extraction (#1105).

## 2026.6.1 - 2026-06-08

- Baseline release metadata added for this published CLI.
