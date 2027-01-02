# adsb-lol-pp-cli build log
- Generated from the official adsb.lol OpenAPI 3.1 (pruned: routeset POST returned empty, data-links WebSocket, /0/my redirect, duplicate alias paths). Novel command `profile` renamed `whois` because it shadowed the framework `profile` command.
- Hand-built all 6 approved transcendence commands: emergencies, near-airport, notable, whois, flight-legs, seen. All resolve via --help; dogfood novel_features_check planned=6 found=6.
- Shared helpers: adsb_aircraft.go (decode, dbFlags, haversine, remote-string sanitizing), adsb_trace.go (readsb trace decode, summary, leg split). Unit tests in adsb_helpers_test.go.
- Patch: response cache TTL 5m -> 15s (live positions). Recorded in .printing-press-patches/.
- Sync resources military/ladd/pia keyed by hex (x-resource-id), so store IDs are ICAO hex.
- Known generator limitation: generated positional endpoints (aircraft point/closest) cannot take a bare negative coordinate; pflag parses "-73.78" as a shorthand flag. Documented `--` usage in README troubleshooting; novel `notable` uses float --lat/--lon flags.
- Optional x-api-key is not wired by the generator for this spec (auth_type none); README describes keyless use only.
