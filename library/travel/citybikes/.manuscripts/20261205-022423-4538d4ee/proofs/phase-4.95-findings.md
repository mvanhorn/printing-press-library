# Phase 4.95 local code review: citybikes-pp-cli

Review path: direct subagent dispatch (one code reviewer over the hand-written files). Findings were autofixed in place.
Decision record: agent decision under overnight batch authorization (2026-12-05), lane policy rev 2.

## Findings and resolution
- P1 snapshots written under CITYBIKES_NO_LOCAL_DATA=1: fixed (localDataDisabled guard), covered by TestRecordStationSnapshots.
- P1 network id interpolated into the URL unescaped: fixed. validNetworkID (^[A-Za-z0-9_.-]+$, usage error exit 2) plus replacePathParam; TestValidNetworkID.
- P2 summary staleness used the feed timestamp only: now uses extra.last_updated (epoch s, epoch ms, numeric string, or timestamp), falling back to the feed timestamp.
- P2 nearest/trip suggested offline stations: offline/closed/not-renting stations are skipped.
- P2 summary counted zero-capacity and offline stations as empty/full: excluded; new offline_stations field.
- P2 auto catalog freshness: decision kept local-first for auto (the catalog changes rarely; the API allows ~300 req/h), with the stale-sync stderr hint now printed by every catalog consumer (networks find, nearest, trip). --data-source live forces a fresh call.
- P3 local-only miss now exits 3 (not found) instead of 0; real store errors are returned instead of swallowed.
- P3 snapshot write uses its own 5s deadline detached from the read's cancellation and writes warnings to cmd stderr.
- P3 stations without a timestamp are no longer recorded with the capture time.
- P3 snapshots older than 90 days are pruned in the same transaction.
- P3 history: boundCtx, consistent human output when the table or store is missing, points/by_hour always arrays, median_empty_slots null when no dock data.
- P3 KM columns render one decimal (networks find, nearest note).
- P3 double store open in networks find removed (hint moved into the catalog loader).
- P3 nearest: vehicles only with --min 1, --ebike with --dock rejected, --limit help says 0 means all.
- P3 extra positional args rejected with exit 2 on all hand-written commands.
- P3 tests: "+01:00Z" timestamps normalize; dead null branch in flexString removed; new tests for id validation, station online/last_updated, snapshot recording.

## Verification
gofmt clean, go vet clean, go test ./... pass, both binaries build.

## Retro candidates (generator)
- Generated nil-check boilerplate makes it easy to forget path escaping in hand-written endpoints; a typed path helper in the novel-command template would prevent it.

## Greptile round 1 (PR 2563)
- P1 fixed: fetchNetworkDetail uses GetNoCache so live station counts bypass the 5-minute response cache.
- P2 fixed: history pushes --limit into SQL (LIMIT ?) when --by-hour is off.
- Re-ran publish live gate after the fix: see phase5-acceptance.json.
