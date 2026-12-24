# Phase 14/15: SKILL review and README audit (adsb-lol)

Agent decision under overnight batch authorization (2026-12-05), lane policy rev 2.

Fixed:
- `airport mock-value` placeholders replaced with `airport KJFK` (spec example plus doc sed).
- README not-found hint no longer points at a nonexistent `list` command (helpers.go patch + docs).
- SKILL dry-run claim now matches real dry-run output shape.
- Truncated markdown links stripped from spec descriptions.
- CRUD "Manage X resources" headings reworded for a read-only API.
- Deprecated /v2/squawk replaced by /v2/sqk; spec typos fixed (longitude, aircraft).
- SKILL troubleshooting covers negative coordinates (`--` separator).
- Credentials/"per credential" wording removed (keyless CLI); AGENTS.md mutate wording fixed.
- README gains ODbL "Data license and attribution" section and a "Not for:" line.

Accepted: marketing copy tone in generated headline sections is template-owned.
