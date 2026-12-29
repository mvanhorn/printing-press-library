# Changelog

This file is maintained by printing-press-library release automation. Do not hand-edit release sections in normal PRs.

## 2026.12.1 - 2026-12-10

- fix(cli): return every row from Store.List for a non-positive limit (payments, project-management) (#2664).

## 2026.11.2 - 2026-11-20

- fix(linear): accept agent-guessed command forms and print every --agent failure (#2476).

## 2026.11.1 - 2026-11-04

- feat(linear): add formal issue relation commands (#2426).

## 2026.10.1 - 2026-10-01

- Stop Linear imports when the cleanup ledger fails (#2125).

## 2026.9.2 - 2026-09-14

- fix(linear): leftover from #1037 — GraphQL-aware import (issueCreate) (#1998).

## 2026.9.1 - 2026-09-11

- fix: fail closed on ambiguous fleet write retries (#1978).

## 2026.8.6 - 2026-08-22

- fix(linear): preserve and verify issue labels (#1782).

## 2026.8.5 - 2026-08-21

- feat(linear): rebase --label-name issue writes from #1411 (#1779).

## 2026.8.4 - 2026-08-17

- feat(linear): sync prunes upstream deletions and supports incremental crawls (#1693).

## 2026.8.3 - 2026-08-17

- feat(linear): user-definable state groups with a single resolver (#1692).

## 2026.8.2 - 2026-08-17

- fix(catalog): align Go fallback docs with toolchain floor (#1735).

## 2026.8.1 - 2026-08-17

- fix(linear): issues list --state active wrongly includes duplicate-closed issues (#1691).

## 2026.7.4 - 2026-07-14

- fix(linear): support reliable agent issue reads (#1500).

## 2026.7.3 - 2026-07-08

- feat: registry hygiene follow-ups (pp-first descriptions, expanded MCP validation, --validate for skills, npm publish auto-trigger) (#675).

## 2026.7.2 - 2026-07-08

- fix(catalog): require Go 1.26.5 across published modules (#1467).

## 2026.7.1 - 2026-07-06

- feat(linear): add project-updates create and list commands (#1403).

## 2026.6.6 - 2026-06-24

- feat(linear): resolve portfolio names for issue writes (#1317).

## 2026.6.5 - 2026-06-22

- fix(linear): require Go 1.26.4 for vuln-clean builds (#1297).

## 2026.6.4 - 2026-06-21

- feat(linear): support issue parent linking (#1284).

## 2026.6.3 - 2026-06-20

- fix(linear): refresh issues search before duplicate checks (#1293).

## 2026.6.2 - 2026-06-16

- fix(linear): harden agent read and write flows (#1128).

## 2026.6.1 - 2026-06-08

- Baseline release metadata added for this published CLI.
