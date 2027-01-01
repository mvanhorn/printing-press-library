# Phase 17 local code review (ban-adresse)
Review path: direct subagent dispatch (read-only), then fixes applied in-session.
1. error: small /search/csv chunks lost UTF-8 (SÃ©gur, not-found). Fix: UTF-8 BOM prefixed to every chunk, stripped on read. Test: TestGeocodeCSVChunkedMergesInOrder asserts BOM on all 3 chunks and accented round-trip.
2. warning: semicolon CSVs rejected. Fix: delimiter detection (; , tab |) kept when writing chunks. Test covers ';'.
3. warning: triage defaulted --address-column to first column. Fix: street_fallback check only when --address-column is set.
4. warning: line numbers wrong with quoted newlines. Fix: csvTable.Lines from csv.Reader.FieldPos; triage and dedupe use lineOf. Test: TestReadCSVTableLinesWithQuotedNewline.
5. warning: stale bucket files under --out-dir. Fix: all buckets written, header-only when empty.
6. warning: dedupe --chunk-size <= 0 silently defaulted. Fix: usage error exit 2, same as batch geocode.
7. warning: whitespace list flag failed with exit 1. Fix: normalizeListFlag returns [] (zero multipart parts).
8. warning: no geocodeCSVChunked test. Fix: httptest-backed test, 5 rows / chunk size 2 / 3 chunks / order preserved.
go build, go vet, go test ./internal/...: pass.
