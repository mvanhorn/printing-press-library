# Review round 1 fixes: bluesky-pp-cli

Greptile (3/5) raised four findings. All are fixed:

1. fresh race: the seen-set read and write now run in one transaction. The store opens with `_txlock=immediate`, so concurrent runs of the same query serialize. graph diff got the same treatment for its snapshot load and save. Verified: two concurrent `fresh atproto` runs followed by `--peek` return 0 new posts.
2. Dropped profile batches: fetchProfiles retries a failed getProfiles batch once. `starterpack members` and `post amplifiers` set `complete: false` and add a note when a profile fetch still fails. amplifiers now decides completeness after the profile fetch.
3. Link cards: `activity` now counts domains from `app.bsky.embed.external` (alone or inside recordWithMedia), once per post together with link facets. A new unit test covers it.
4. Terminal notes: `post amplifiers` and `starterpack members` print their partial-result notes in table output as well as JSON.

After the fixes, go vet and go test pass. Full live dogfood with live happy paths for fresh and graph diff passed 163/163, and phase5-acceptance.json was refreshed for the new source.
