# Live validation on 2026-12-03

- Hosted check: the CLI returned the cached report for vercel.com, grade A, 90/100, observed at 21:18:18 UTC. A public cache miss for invalid.example produced the web scan link and exit code 5.
- Local scan: the original scanner at revision 53f1d38b17f7b0a13410f3a2403274453f230355 ran on loopback. The CLI returned a newly observed example.net report at 21:23:14 UTC. A repeat returned the same timestamp during the upstream cache window.
- Offline comparison: real full report inputs produced the expected domain and timestamps. Synthetic fixtures produced eight known changes, including zero to nonzero, null to a TLS group and a previously missing protocol version. Mismatched domains and compact reports were rejected with exit code 2.
- Full Printing Press live matrix: 74 checks passed, 76 skipped/unverified, zero failed. Both check and diff passed their happy path and JSON fidelity tests. Skipped framework checks and optional generic probes were not counted as passes. Hosted cache-miss, blank domain, and wrong-domain errors were directly verified.

The promoted binary passed public check and file diff again. Its example.org local scan succeeded after one upstream HTTP 502 and a built-in retry.
