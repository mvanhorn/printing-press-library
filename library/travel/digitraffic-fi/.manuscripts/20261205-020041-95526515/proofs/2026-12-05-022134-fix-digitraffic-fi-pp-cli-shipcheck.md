# digitraffic-fi-pp-cli shipcheck

## Loop 1
- verify PASS (79/79), dogfood PASS, workflow-verify PASS, scorecard 92/100 A
- validate-narrative FAIL: recipe `board Tampere --late` ran against a stale staged binary (flag existed in source)
- verify-skill FAIL (14): Use strings like `vessel [mmsi, imo or name]` parsed as zero positional args
- Fix: single-word Use placeholders (`near [place]`, `vessel [vessel]`, `port [port]`, `disruptions [place]`); rebuilt

## Loop 2
Shipcheck Summary
=================
  LEG               RESULT  EXIT      ELAPSED
  verify            PASS    0         27.557s
  validate-narrative  PASS    0         1.018s
  dogfood           PASS    0         9.88s
  workflow-verify   PASS    0         61ms
  apify-audit       PASS    0         226ms
  verify-skill      PASS    0         17.217s
  scorecard         PASS    0         15.27s

Verdict: PASS (7/7 legs passed)

- verify pass rate: 100% (79/79) -> 100% (80/80)
- scorecard: 92/100 Grade A -> 92/100 Grade A
- Sample Output Probe: 7/7 novel commands pass against live API

## Behavioral spot checks (live)
- board Helsinki / board Kerava --to Helsinki: rows at station with delay minutes (R 9660 +10 min observed)
- train 27: stops, next stop, composition, position join
- road-weather near Oulu: nearest stations with air/road temp, road condition; cameras with image URLs (weathercam image host returns 200 image/jpeg)
- road 4: 31 forecast sections, 8 roadworks, cameras along the road
- vessel 230629000 / "viking grace": VIKING GRACE, AIS ETA decoded, position, port calls
- port FIHEL / Kokkola: arrivals, in port, departures
- disruptions Tampere --radius 30: 22 rail+road items sorted by distance

Verdict: ship

## Loop 3 (after phase 4.85 and 4.95 fixes)
- 7/7 legs PASS. Sample Output Probe 6/7: disruptions timed out at 10s. The rail feeds were fetched one after another with a wider trackwork window (6-9 s server time).

## Loop 4
- Fix: fetch every disruptions feed concurrently; trackwork uses state=ACTIVE (under 1 s). disruptions Tampere now takes about 4 s.
- 7/7 legs PASS, verify 100%, scorecard 92/100 Grade A, Sample Output Probe 7/7.

Verdict: ship
