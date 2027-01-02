# osv-pp-cli build log

## Built
- Generated endpoints: vulns (GET /v1/vulns/{id}), query (POST /v1/query, --commit/--version/--package-*), querybatch (POST /v1/querybatch), v1experimental determine-version and ubuntu binary-to-source. All POSTs marked x-pp-mutation:false so MCP gets readOnlyHint.
- Hand-built: scan (absorbed row 5), fixes, gate, diff, exposed, bump-check.
- Shared engine (internal/cli/osv_audit.go, osv_deps.go, osv_scan.go): safe lockfile parsers (package-lock v1/v2/v3, npm-shrinkwrap, go.sum, requirements*.txt exact pins, Cargo.lock) with 64 MiB size cap, regular-file check and 50k dependency cap; purl list input; querybatch in 1000-query chunks following next_page_token only for queries that returned one (20-round cap); bounded-concurrency hydration with fetch_failures; CVSS v3 base score; ecosystem-tolerant version compare.
- Unit tests: osv_audit_test.go (version compare, CVSS, parsers, purl, fixed version).

## Live checks run
- scan of package-lock/requirements/Cargo.lock/go.sum fixtures: real findings (lodash, minimist, django, requests, smallvec, time, golang.org/x/net).
- fixes lodash 4.17.15 -> 4.18.0 (GHSA-r5fr-rjxr-66jc fixed in 4.18.0, verified against raw API).
- gate exit 1 on lodash@4.17.15 --fail-on high; exit 2 on bad --fail-on.
- exposed CVE-2021-23337 matches GHSA-35jh-r3h4-6jhm via aliases.

## Deferred
- None of the approved rows. importfindings experimental endpoint dropped (internal OSV tooling, not in manifest).

## Generator notes
- dogfood novel-host check flags the OSV ecosystem name "crates.io" as an unverified host; resolved by listing https://crates.io in documented-urls.txt.
