# Changelog

This file is maintained by printing-press-library release automation. Do not hand-edit release sections in normal PRs.

## 2026.12.8 - 2026-12-28

- fix(scientific-consensus): keep notices and replies out of the consensus score (#2724).

## 2026.12.7 - 2026-12-27

- fix(scientific-consensus): do not read an open-question title as a finding (#2722).

## 2026.12.6 - 2026-12-26

- fix(scientific-consensus): read the stance from the reported findings (#2709).

## 2026.12.5 - 2026-12-26

- fix(scientific-consensus): keep the conclusion when an abstract is clipped (#2708).

## 2026.12.4 - 2026-12-23

- chore(scientific-consensus): bump golang.org/x/net to v0.64.0 (#2704).

## 2026.12.3 - 2026-12-09

- feat(scientific-consensus): five-word negation window for baseline stance (#2648).

## 2026.12.2 - 2026-12-08

- fix(scientific-consensus): baseline stance skips negated support cues (#2645).

## 2026.12.1 - 2026-12-05

- chore(scientific-consensus): bump excelize to v2.11.1 (x/net v0.62.0) (#2526).

## 2026.11.1 - 2026-11-12

- fix(cli): scientific-consensus retraction marker accepts a spaced dash (#2465).

## 2026.10.6 - 2026-10-30

- feat(scientific-consensus): LLM claim split for the relevance gate (#2411).

## 2026.10.5 - 2026-10-23

- fix(scientific-consensus): mark truncated abstracts (#2355).

## 2026.10.4 - 2026-10-23

- fix(scientific-consensus): bump excelize for GO-2026-6684 / GO-2026-6688 (#2356).

## 2026.10.3 - 2026-10-16

- fix(scientific-consensus): PICOTokens skips subordinate-clause and empty-side verb matches (#2324).

## 2026.10.2 - 2026-10-16

- scientific-consensus: pin heuristic stance misreads on refuting abstracts (#2325).

## 2026.10.1 - 2026-10-10

- fix(scientific-consensus): exclude same-title, same-year twins of retracted works from the score (#2297).

## 2026.9.4 - 2026-09-17

- test(scientific-consensus): guard every retraction marker rule (#2008).

## 2026.9.3 - 2026-09-12

- scientific-consensus: cap the abstract the design heuristics read (#1987).

## 2026.9.2 - 2026-09-11

- fix: fail closed on ambiguous fleet write retries (#1978).

## 2026.9.1 - 2026-09-08

- scientific-consensus: guard five untested edges of the controversies command (#1964).

## 2026.8.13 - 2026-08-30

- feat(scientific-consensus): give the pyramid's example a DOI and a year (#1859).

## 2026.8.12 - 2026-08-30

- fix(scientific-consensus): raise claimStemLen to 6 so common prefixes stop matching (#1857).

## 2026.8.11 - 2026-08-30

- fix(scientific-consensus): make each gap finding name the sample it read (#1861).

## 2026.8.10 - 2026-08-30

- fix(scientific-consensus): count inconclusive works in controversies (#1873).

## 2026.8.9 - 2026-08-28

- feat(scientific-consensus): refutation override and PICO relevance gate (#1760).

## 2026.8.8 - 2026-08-28

- feat(scientific-consensus): wire retraction exclusion into the live path (#1841).

## 2026.8.7 - 2026-08-26

- feat(scientific-consensus): carry authors and journal into study briefs (#1822).

## 2026.8.6 - 2026-08-22

- feat(scientific-consensus): low-evidence guard and dispersion-aware confidence (#1763).

## 2026.8.5 - 2026-08-21

- feat(scientific-consensus): add DeepSeek provider, pin sampling temperature to 0 (#1758).

## 2026.8.4 - 2026-08-21

- fix(scientific-consensus): let a stronger heuristic outrank a generic review pubtype (#1770).

## 2026.8.3 - 2026-08-18

- feat(scientific-consensus): add scientific-consensus (#1309).

## 2026.8.2 - 2026-08-17

- fix(cli): remove redundant toolchain directives (#1737).

## 2026.8.1 - 2026-08-17

- Baseline release metadata added for this published CLI.
