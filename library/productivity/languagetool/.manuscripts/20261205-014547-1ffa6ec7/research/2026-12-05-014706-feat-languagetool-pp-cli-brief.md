# LanguageTool CLI Brief

## API Identity
- Domain: grammar, style, and spell checking for 30+ languages via the LanguageTool HTTP API (v2).
- Users: writers, docs teams, developers linting READMEs/docs in CI, agents proofreading generated text, non-native writers.
- Data profile: stateless request/response. `GET /v2/languages` (static list, ~45 entries: name, code, longCode). `POST /v2/check` (form-encoded text or `data` annotation JSON; returns `matches[]` with message, replacements, offset/length, context, sentence, rule{id, subId, description, issueType, category{id,name}}, plus detected language).
- Homepage: https://languagetool.org (official product site; API docs at https://languagetool.org/http-api/, swagger at https://languagetool.org/http-api/languagetool-swagger.json).
- Data sources: none (single service).
- Spec: official Swagger 2.0 (`languagetool-swagger.json`, v1.1.2). Host in spec is `api.languagetoolplus.com` (premium); free public host is `https://api.languagetool.org/v2`. Self-hosted servers expose the same `/v2` surface (commonly `http://localhost:8081/v2`).

## Reachability Risk
- Low. Live probes 2026-12-05: `GET https://api.languagetool.org/v2/languages` -> 200 JSON; `POST /v2/check` (text + language=en-US) -> 200 JSON with 4 grammar/spelling matches.
- Free-tier limits (https://dev.languagetool.org/public-http-api): 20 requests/IP/minute (peak), 75KB text/IP/minute, 20KB text per request; "only send POST requests" for check; no performance guarantees; heavy/automated use should go to a self-hosted instance. Swagger adds: 20,000 chars per request on free.
- Competitor issue scan (jeertmans/languagetool-rust for 403/blocked/rate limit): no open reachability reports.

## Top Workflows
1. Check a file (Markdown/README/docs) or stdin and print editor-style `file:line:col` diagnostics; nonzero exit for CI.
2. Check a snippet of agent-generated text and return JSON matches to apply suggestions.
3. List supported languages / find the right code (`en-US` vs `en-GB`, `de-DE` vs `de-CH`) before checking.
4. Filter or silence noise by rule id, category (TYPOS, GRAMMAR, PUNCTUATION, STYLE...) or issue type (misspelling, grammar, style).
5. Point at a self-hosted LanguageTool server for unlimited/private checking.

## Table Stakes
- `ltrs` (languagetool-rust, 207 stars): `ping`, `languages`, `check --text/--data/files`, `--hostname/--port` for custom server, `--language auto`, enabled/disabled rules and categories, `--picky` level, docker start/stop.
- language_tool_python (535 stars): check text, list matches, auto-correct (apply first replacement), local or remote server, language codes, enabled/disabled rules.
- Markdown/HTML awareness via `data` annotations (ltrs) so code blocks and markup are not flagged.

## Data Layer
- Primary entities: languages (cache for offline listing/validation), check runs and matches (local history so `stats` can summarize recurring rules across files and runs).
- Sync cursor: none (languages list is a full snapshot).
- FTS/search: languages by name/code; matches by rule/message.

## Product Thesis
- Name: languagetool-pp-cli
- Why it should exist: one Go binary that lints prose like code: files, globs, stdin, Markdown-aware, compiler-style output and exit codes for CI, automatic chunking and pacing to stay inside the free tier (20KB/request, 20 req/min), rule/category filtering, apply-suggestions to produce corrected text, and agent-friendly JSON. Works keyless against the public API or any self-hosted server via a configurable base URL. Premium-only features (username/apiKey, personal dictionary `/words*`) are deliberately dropped.

## Build Priorities
1. `languages` and `check` (text, file(s), stdin) against configurable base URL, keyless.
2. Chunking under 20KB + client-side pacing for 20 req/min; offsets remapped to line:col.
3. Filters: `--rule`, `--category`, `--issue-type`, `--disable-rules`, `--disable-categories`, `--enabled-only`, `--level picky`, `--mother-tongue`, `--preferred-variants`.
4. Markdown-aware mode (code fences/inline code as markup via `data` annotations).
5. `fix` (apply top suggestions, print corrected text or diff), `stats` (group matches by rule/category), `doctor`/ping.

## Output Formats Referenced
- SARIF 2.1.0 schema (report --format sarif): https://docs.oasis-open.org/sarif/sarif/v2.1.0/errata01/os/schemas/sarif-schema-2.1.0.json
- GitHub Actions workflow commands (report --format github): `::error file=,line=,col=::message`
