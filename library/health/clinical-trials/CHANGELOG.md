# Changelog

This file is maintained by printing-press-library release automation. Do not hand-edit release sections in normal PRs.

## 2026.12.4 - 2026-12-22

- test(clinical-trials): inject the RxNorm lookup into buildDrugProfile and cover it (#2694).

## 2026.12.3 - 2026-12-22

- test(clinical-trials): cover the single-study fetch contract of ctgovFetchOne and ctgovFetchTimeline (#2695).

## 2026.12.2 - 2026-12-22

- test(clinical-trials): cover the watch snapshot persistence contract (#2703).

## 2026.12.1 - 2026-12-18

- fix(clinical-trials): break group-by count ties by value so output order is stable (#2691).

## 2026.11.3 - 2026-11-27

- fix(clinical-trials): velocity trial counts come from the registry, not the sample (#2495).

## 2026.11.2 - 2026-11-26

- fix(clinical-trials): velocity compares equal windows of complete years (#2494).

## 2026.11.1 - 2026-11-26

- feat(clinical-trials): risk scores an ongoing trial past its estimated primary completion (#2493).

## 2026.10.4 - 2026-10-14

- fix(clinical-trials): keep digest and watch list keys present as [] (#2313).

## 2026.10.3 - 2026-10-14

- fix(clinical-trials): keep similar conditions key present (#2312).

## 2026.10.2 - 2026-10-13

- fix(clinical-trials): Trial list fields always marshal as [] (#2311).

## 2026.10.1 - 2026-10-11

- fix(clinical-trials): carry first_posted date on normalized trials (#2298).

## 2026.9.14 - 2026-09-20

- test(clinical-trials): guard the ctgov network failure paths (#2022).

## 2026.9.13 - 2026-09-19

- test(clinical-trials): guard counter.top limit and tie-break rules (#2017).

## 2026.9.12 - 2026-09-18

- fix(clinical-trials): round negative emerging growth half away from zero (#2011).

## 2026.9.11 - 2026-09-18

- test(clinical-trials): pin the emerging cohort cutoff year (#2010).

## 2026.9.10 - 2026-09-16

- clinical-trials: extract compare's trial summary into a callable helper (#2001).

## 2026.9.9 - 2026-09-16

- clinical-trials: extract emerging's sample analysis into a callable helper (#2002).

## 2026.9.8 - 2026-09-15

- clinical-trials: make report a testable view (#1999).

## 2026.9.7 - 2026-09-13

- clinical-trials: extract the phase tally into one testable helper (#1990).

## 2026.9.6 - 2026-09-11

- fix: fail closed on ambiguous fleet write retries (#1978).

## 2026.9.5 - 2026-09-10

- clinical-trials: the phase tally counts entries, not trials — say so (#1973).

## 2026.9.4 - 2026-09-09

- clinical-trials: count phaseless trials in every phase distribution (#1971).

## 2026.9.3 - 2026-09-07

- clinical-trials: always emit phase on digest, similar, enrollment-check (#1957).

## 2026.9.2 - 2026-09-04

- fix(clinical-trials): align the Go floor with its siblings and drop a dead toolchain line (#1924).

## 2026.9.1 - 2026-09-03

- fix(clinical-trials): score the registry's UNKNOWN status as an unknown state (#1906).

## 2026.8.1 - 2026-08-21

- Baseline release metadata added for this published CLI.
