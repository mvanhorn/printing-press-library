Manifest transcendence rows: 5 planned, 5 built. Phase 3 will not pass until all 5 ship.

# ebi-ena-pp-cli build log

Built:
- Generated endpoint surface from the official ENA Portal OpenAPI (cleaned to GET-only, read-only): records search/count, fields returnable/searchable, results, relations get/taxon, links, filereport get/count, vocab, accession-types.
- Client patch: every GET sends format=json unless a format is given (ENA defaults to TSV). Recorded in .printing-press-patches.
- Store patch: per-resource ID columns (resultId, columnId, value, accessionType, accession, run_accession) plus ENA accession fallbacks so rows cache; records is parameter-keyed.
- Novel (all hand-code, pp:data-source live): runs-for, fields check, tally, resolve, audit. Unit tests in ena_novel_test.go.

Deferred / dropped (agent decision under overnight batch authorization, lane policy rev 2):
- POST /files (download-script generator), GET /doc (PDF), POST duplicates of search/count: dropped, out of scope (no downloads).
- basicAuth (private submitter data): dropped, keyless only.

Skipped body fields: none (GET only).

Generator limitations found:
- Operation-level format=json default in spec is not sent unless the flag is changed; APIs whose default response is TSV need a client patch.
- novel feature "fields check" warning "maps to generated command path; skipping novel stub" although a stub was still emitted.
