# Meetup Public GraphQL API — Research Brief

- **Target:** Meetup.com (`https://api.meetup.com/gql-ext`)
- **Auth:** None required for public read-only GraphQL queries (`eventSearch`, `event`, `groupSearch`, `groupByUrlname`)
- **Why this CLI exists:** Meetup's official OAuth API requires a paid Meetup Pro subscription, while existing MCP bridges proxy through third-party hosted gateways. `meetup-pp-cli` talks directly to Meetup's public GraphQL endpoint from a single Go binary, filters out online/Zoom events mistakenly tagged `PHYSICAL`, caches events in local SQLite for offline search and drift tracking (`sync` / `watch`), and exports `.ics` calendars.
