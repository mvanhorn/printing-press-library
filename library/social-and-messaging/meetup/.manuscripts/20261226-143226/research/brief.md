# Meetup Public GraphQL API — Research Brief

## Target & Endpoint
- **Service:** Meetup.com (`https://www.meetup.com`)
- **Public GraphQL Endpoint:** `POST https://api.meetup.com/gql-ext`
- **Authentication:** None required (`auth_type: "none"`) for public read-only event and group discovery queries.
- **Why this CLI exists:** Meetup's official OAuth2 API requires a paid Meetup Pro subscription, while existing community MCP wrappers proxy traffic through third-party hosted gateways. `meetup-pp-cli` talks directly to `https://api.meetup.com/gql-ext` from one Go binary with local SQLite caching, drift detection, fake-online filtering, and `.ics` export.

## Verified GraphQL Operations

### 1. `eventSearch`
Queries public events by keyword, lat/lon, radius (miles), optional `eventType` (`PHYSICAL` / `ONLINE`), and RFC3339 date range (`startDateRange`, `endDateRange`).

**Request example:**
```json
{
  "query": "query ($filter: EventSearchFilter!, $first: Int) { eventSearch(filter: $filter, first: $first) { totalCount edges { node { id title description dateTime endTime eventUrl eventType status feeSettings { amount currency accepts } venues { name address city state country lat lon } group { id name urlname city country topicCategory { id name urlkey } } } } } }",
  "variables": {
    "filter": {
      "query": "founders",
      "lat": 13.0827,
      "lon": 80.2707,
      "radius": 25,
      "eventType": "PHYSICAL",
      "startDateRange": "2026-12-26T00:00:00+05:30",
      "endDateRange": "2027-01-16T23:59:59+05:30"
    },
    "first": 5
  }
}
```

**Observed response snippet (HTTP 200):**
```json
{
  "data": {
    "eventSearch": {
      "totalCount": 5,
      "edges": [
        {
          "node": {
            "id": "317929582",
            "title": "Founders Connect - Third Edition",
            "dateTime": "2027-01-08T18:30:00+05:30",
            "endTime": "2027-01-08T20:00:00+05:30",
            "eventUrl": "https://www.meetup.com/makers-tribe/events/317929582/",
            "eventType": "PHYSICAL",
            "status": "ACTIVE",
            "group": {
              "id": "31607356",
              "name": "Makers Tribe",
              "urlname": "makers-tribe",
              "city": "Chennai",
              "country": "in",
              "topicCategory": { "id": "405", "name": "Career & Business", "urlkey": "career-business" }
            }
          }
        }
      ]
    }
  }
}
```

### 2. `event(id: ID!)`
Returns full details for a single Meetup event by numeric ID (`317929582`), including full markdown `description`, `feeSettings`, `venues`, and `group`.

### 3. `groupSearch(filter: GroupSearchFilter!, first: Int)`
Searches public Meetup groups by keyword, coordinates, and radius. Verified against Chennai (`startup`), returning `Chennai-Startups`, `Startup-Agile-Group-Chennai`, `Chennai-Fundraising-Meetup`, `startup-founder-war-room-chennai-edition`, and `chennai-startup-idea-to-ipo`.

### 4. `groupByUrlname(urlname: String!)`
Returns group metadata plus upcoming (`status: ACTIVE`) or past (`status: PAST`) events. Verified against `makers-tribe`.

## API Quirks Handled by `meetup-pp-cli`
1. **Fake-`PHYSICAL` online events:** Organizers frequently create online Zoom/Meet events tagged `eventType: PHYSICAL` with `(Online)` in the title. `--in-person` applies `IsLikelyOnline` to catch both `eventType == ONLINE` and title/venue online markers.
2. **Fuzzy nearby backfill:** When a keyword has fewer than `limit` exact matches in a city, `eventSearch` backfills unrelated nearby events. `--strict` and `--category` filter out backfill noise client-side using event title, description, group name, and `group.topicCategory`.
3. **Cross-timezone timestamps:** Events from groups across regions carry different RFC3339 offsets. `agenda`, `watch`, and `local` parse timestamps as UTC instants before sorting.
4. **GraphQL error envelopes:** `doGraphQL` treats any non-empty `errors` array or `data: null` payload as an error rather than an empty result set.
5. **Shared data directory & cleanup:** Synced events live in `data-meetup.db` under `cliutil.DataDir()` (respecting `MEETUP_DATA_DIR`, `MEETUP_HOME`, and `--home`), matching `local-data purge`.
