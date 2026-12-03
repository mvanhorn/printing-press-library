# Google Analytics 4 Printing Press CLI

`google-analytics-pp-cli` is an agent-first GA4 CLI for live analytics work. It covers the GA4 Data API, the GA4 Admin API discovery calls, and curated novel commands that answer the questions agents actually ask without stitching multiple raw API calls together.

Created by [@cathrynlavery](https://github.com/cathrynlavery) (Cathryn Lavery).
Contributors: [@cathrynlavery](https://github.com/cathrynlavery) (Cathryn Lavery).

## Install / build

```bash
PP_LIBRARY_REPO=/path/to/printing-press-library pp-sync build google-analytics-pp-cli
```

## Auth

Accepts either a Google **service-account JSON key** or an **ADC `authorized_user` JSON** (`client_id` + `client_secret` + `refresh_token`). Set `GOOGLE_ANALYTICS_ADC` or `GOOGLE_APPLICATION_CREDENTIALS`, pass `--credentials` explicitly, or save named accounts locally.

Save several credentials (service-account or ADC) once, then select one without another login:

```bash
google-analytics-pp-cli auth add bestself --from-credentials /path/to/bestself.json
google-analytics-pp-cli auth add littlemight --from-credentials /path/to/littlemight-adc.json
google-analytics-pp-cli auth accounts
google-analytics-pp-cli auth set-default bestself
google-analytics-pp-cli channels --account littlemight --property PROPERTY_ID --agent
google-analytics-pp-cli auth remove littlemight --yes
```

`auth login` is an alias for `auth add`: it imports a service-account key or ADC `authorized_user` JSON, with no browser consent. Keys are copied to `~/.config/google-analytics-pp-cli/<name>/credentials.json` with mode 0600. Each command automatically mints a fresh access token from the selected credential; tokens are never displayed or saved. Reads request `analytics.readonly`; Admin writes request `analytics.edit` and additionally require Editor or Administrator on the GA4 property (for `authorized_user` ADC, the original OAuth grant determines the effective scopes). Names use 1–63 lowercase letters, digits, dots, underscores or hyphens, starting with a letter or digit; consecutive dots are rejected. Existing accounts are never overwritten; switch defaults before removing the current named default. Removal deletes the saved copy only and does not revoke the key at Google.

Selection: `--account`, `GOOGLE_ANALYTICS_ACCOUNT`, saved default, then legacy `default` (`GOOGLE_ANALYTICS_ADC`, then `GOOGLE_APPLICATION_CREDENTIALS`, with leading `~/` expanded). Named accounts ignore ambient `GOOGLE_ANALYTICS_ADC` / `GOOGLE_APPLICATION_CREDENTIALS`. Without a named selection, `--credentials` still overrides environment variables; an explicit credential path bypasses the saved default and conflicts with account selectors. The reserved `default` account keeps existing external credential-path usage unchanged; it has no implicit local fallback. Use `auth set-default default` to return to that behavior. `doctor` and `agent-context` report `active_account` and `credential_kind` without exposing keys or tokens.

GA4 property resolution for data commands: `--property`, then `GA4_PROPERTY_ID`. The CLI does not hard-code the first authorized property or the second authorized property property IDs. For fleet health checks, pass explicit properties or set `GA4_PROPERTY_IDS`.

Important gotcha: Google Cloud API access is not GA4 property access. The service account must also be granted Viewer access inside each GA4 property. `health` / `doctor` distinguishes invalid credentials from property not shared / permission denied.

## Global agent flags

Every command inherits:

- `--agent` = `--json --compact --no-input --yes`
- `--json`
- `--compact`
- `--no-input`
- `--yes`
- `--property`
- `--credentials`
- `--timeout`

## Raw API wrappers

- `report` — GA4 Data API `runReport` (`--metrics`, `--dimensions`, `--start`, `--end`, `--filter`, `--order`, `--limit`)
- `pivot` — `runPivotReport`
- `batch` — `batchRunReports`
- `realtime` — `runRealtimeReport`
- `metadata` — list valid dimensions/metrics for a property
- `compatibility` — `checkCompatibility`
- `properties` — Admin API `accountSummaries.list`
- `property` — Admin API `properties.get`
- `streams` — Admin API `properties.dataStreams.list`

## Novel commands

- `channels` — sessions/users/conversions/revenue by default channel group.
- `sources` — source/medium acquisition breakdown with computed conversion rate.
- `top-pages` — landing pages by sessions, engagement, conversions, revenue.
- `events` / `conversions` — events or conversions over time with trend summary.
- `funnel` — v1alpha `runFunnelReport` for a named event sequence.
- `compare` — period-over-period metric deltas and percent changes.
- `whats-changed` — anomaly-style mover scan across key dimensions.
- `revenue` — ecommerce revenue, AOV, transactions by channel/source.
- `audience` / `cohort` — cheap audience and retention snapshots.
- `health` / `doctor` — token mint, Admin visibility, and per-property access grants.

## Admin write commands

Admin API resources support list, create, patch, archive, and delete operations (requiring `analytics.edit` plus Editor/Administrator access on the property). Destructive mutations (`delete` and `archive`) require an explicit typed `--yes` on the command line; `--agent` alone does not authorize destruction.

- `key-events` — `list`, `create`, `patch`, `delete`
- `custom-dimensions` — `list`, `create`, `archive`
- `custom-metrics` — `list`, `create`, `archive`
- `data-streams` — `list`, `get`, `create`, `patch`, `delete`
- `admin <GET|POST|PATCH|PUT|DELETE> <path>` — version-selectable escape hatch (`--api v1beta|v1alpha`, `--body`, `--update-mask`, `--no-paginate`)

## Examples

```bash
google-analytics-pp-cli agent-context --agent
google-analytics-pp-cli health --properties "$GA4_PROPERTY_IDS" --agent
google-analytics-pp-cli channels --property "$GA4_PROPERTY_ID" --start 28daysAgo --end yesterday --agent
google-analytics-pp-cli compare --property "$GA4_PROPERTY_ID" --metric sessions,totalRevenue --period wow --agent
google-analytics-pp-cli whats-changed --property "$GA4_PROPERTY_ID" --agent
google-analytics-pp-cli funnel --property "$GA4_PROPERTY_ID" --steps view_item,add_to_cart,begin_checkout,purchase --agent
google-analytics-pp-cli key-events list --property "$GA4_PROPERTY_ID" --agent
google-analytics-pp-cli admin GET "properties/$GA4_PROPERTY_ID/accessBindings" --api v1alpha --agent
```
