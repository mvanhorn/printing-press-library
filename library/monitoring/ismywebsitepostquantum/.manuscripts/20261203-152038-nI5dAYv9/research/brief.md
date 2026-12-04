# Is my website post-quantum? CLI

## API identity

The app evaluates HTTPS posture and returns separate TLS key exchange and certificate scores. The repository linked from the live homepage documents a JSON read at GET /api/check?domain=DOMAIN. The route and schema are pinned to https://github.com/rauchg/ismywebsitepostquantum/tree/53f1d38b17f7b0a13410f3a2403274453f230355.

## Reachability

On 2026-12-03 the hosted GET returned HTTP 200 JSON for vercel.com and cloudflare.com and HTTP 403 with a web-app instruction for example.com. Hosted fresh checks use BotID. The upstream route permits a fresh check on its own local, non-Vercel instance. Only complete results are cached by the service. The report contains the scan timestamp, TLS group and version, provider when known, certificate chain, scores and recommendations.

## Workflows

- Query one cached public report by domain and preserve the original JSON.
- Handle HTTP 403 with the corresponding upstream scan page.
- Compare TLS group, minimum protocol version, grade, and the traffic and certificate scores from two dated JSON files.
- Optional scope for fresh results from the terminal: point the documented GET at a local instance of the same upstream app.

## Ecosystem and data

The upstream web app owns the scoring rubric. No same-service CLI, SDK or MCP wrapper surfaced in exact-name search or in the Printing Press registry. testssl.sh directly inspects TLS and documents machine-readable output, but uses its own assessment. Users can retain timestamped JSON snapshots with shell redirection. The upstream provides no report listing or history cursor, so there is no syncable data feed.

## Product thesis

Get the upstream score into shell and JSON workflows and retain comparable evidence beyond the lifetime of the public cache.

## Users

These roles describe supported workflows, with no claim about the service's adoption. The upstream report's separate traffic and certificate sections serve the operator checking a CDN or load balancer change and the operator verifying certificate issuance or rotation. The documented JSON route serves a shell or CI operator retaining a dated result without re-entering values from the page. The app has no named accounts or first-party usage evidence for different user personas.
