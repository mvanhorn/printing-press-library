# noaa-tides-pp-cli shipcheck

Run: 2026-12-05T12:18:01Z, printing-press 4.36.2

## Legs
Shipcheck Summary
=================
  LEG               RESULT  EXIT      ELAPSED
  verify            PASS    0         14.556s
  validate-narrative  PASS    0         608ms
  dogfood           PASS    0         7.466s
  workflow-verify   PASS    0         80ms
  apify-audit       PASS    0         130ms
  verify-skill      PASS    0         49.167s
  scorecard         PASS    0         8.927s

Verdict: PASS (7/7 legs passed)

## Scores
- Scorecard: 91/100 Grade A; live novel-output sample 6/6 pass.
- First shipcheck loop: validate-narrative FAIL against a stale staged binary (scorecard rebuilt it later in the same run); standalone validate-narrative and the second full shipcheck both PASS. No source change needed.

## Top blockers and fixes
- Before shipcheck: dogfood flagged missing pp:data-source annotations on novel files and 4 dead generated helpers; both fixed.

## Behavioral samples (live, 2026-12-05)
- tides near --lat 38.0 --lon -122.97 --date tomorrow: nearest Point Reyes-area station with hilo predictions.
- tides window 9414290 --below 0.5 --days 7: 7 windows, first 13:46-17:03 min -0.2 ft.
- currents slack SFB1201 --days 1: 4 windows with following flood/ebb; ACT0091 (subordinate) returns event-only slack instants.
- surge 9414290 2024-01-01..2024-02-15: 10,695 matched points across 2 chunks, max residual +2.627 ft at 2024-02-05 02:12.
- conditions 9414290: water level, wind, air temp, pressure, predicted and residual; water_temperature listed unavailable.
- flood outlook 9414290 --days 30: thresholds nws_minor 13.02 .. nos_major 15.89 ft STND, 16 highs within 1 ft.

## Verdict
ship
