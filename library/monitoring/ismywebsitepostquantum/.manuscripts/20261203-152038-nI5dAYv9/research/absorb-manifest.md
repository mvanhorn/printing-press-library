# Scope for ismywebsitepostquantum-pp-cli

| Feature | Evidence | Implementation |
| --- | --- | --- |
| Read a public report by domain and return the upstream JSON | Official GET route and live HTTP 200 | Spec |
| Identify hosted cache misses and provide the upstream scan URL | Official GET route and live HTTP 403 | Go |
| Compare two reports for the same domain without network access | Scan timestamps and distinct TLS, traffic and certificate fields in upstream schema | Go |
| Optional local-instance support for fresh results | The same documented GET route accepts fresh probes outside Vercel | Existing base URL configuration and live test against a pinned upstream instance |

The feature review retained the four rows above. The report already contains certificate details and a scan timestamp. Offline comparison should display both scan timestamps, distinguish missing values from zero or null, and require a shared domain. Local-instance support is optional scope and uses the same GET command.

Approved by Bobe on 2026-12-03, including local-instance support.
