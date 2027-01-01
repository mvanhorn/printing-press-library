# LanguageTool CLI Absorb Manifest

Accepted under overnight batch authorization (2026-12-05), lane policy rev 2: agent decision, not a human review. Scope limits: read-only commands only; premium/credential features dropped (not stubbed).

Sources: jeertmans/languagetool-rust (ltrs, Rust, 207 stars), caderek/gramma (JS, 279), jxmorris12/language_tool_python (Python, 535), Findus23/pyLanguagetool (Python, 147), twilio-labs/languagetool-cli (TS, 10), community MCP servers (@dpesch/languagetool-mcp-server needs paid plan; mcp-grammar-checker single check_grammar tool).

### Absorbed (match or beat everything that exists)
| # | Feature | Best Source | Our Implementation | Added Value |
|---|---------|-----------|-------------------|-------------|
| 1 | List supported languages | ltrs languages / pyLanguagetool -s | languagetool-pp-cli languages | --json/--select, local cache + search by name/code |
| 2 | Check a text string | ltrs check --text / gramma listen -p | languagetool-pp-cli check --text | agent JSON, typed exit codes |
| 3 | Check files (one or many) | gramma check / ltrs check FILES / twilio languagetool-cli | languagetool-pp-cli check <files...> | globs, per-file line:col, CI exit code |
| 4 | Check stdin | pyLanguagetool - / languagetool-node | (behavior in languagetool-pp-cli check) reads stdin when no text/file given | pipe-friendly |
| 5 | Language auto-detect and explicit language | ltrs --language auto | (behavior in languagetool-pp-cli check) --language auto default | prints detected language |
| 6 | Enable/disable rules and categories, enabled-only | gramma -d/-e, ltrs --disabled-rules | (behavior in languagetool-pp-cli check) --enable-rules/--disable-rules/--enable-categories/--disable-categories/--enabled-only | |
| 7 | Picky level, mother tongue, preferred variants | ltrs --level / pyLanguagetool | (behavior in languagetool-pp-cli check) --level, --mother-tongue, --preferred-variants | |
| 8 | Custom server URL (self-hosted) | ltrs --hostname --port / gramma server | (behavior in languagetool-pp-cli check) --base-url / LANGUAGETOOL_BASE_URL | works for every command |
| 9 | Server ping / health | ltrs ping | languagetool-pp-cli doctor | reports base URL, reachability, version |
| 10 | Markdown-aware checking (skip code) | ltrs --data annotations / twilio markdown linter | (behavior in languagetool-pp-cli check) --markdown builds `data` annotation | code fences and inline code ignored |
| 11 | Apply suggestions / auto-correct | language_tool_python correct() / gramma interactive | languagetool-pp-cli fix | non-interactive, prints corrected text or diff |
| 12 | Raw check via `data` annotation JSON | ltrs --data | (behavior in languagetool-pp-cli check) --data <json> | |
Dropped (premium/credential-only): /words, /words/add, /words/delete personal dictionary; username/apiKey premium auth; gramma docker/server install and git commit hook (out of API scope).

### Transcendence (only possible with our approach)
| # | Feature | Command | Buildability | Score | Why Only We Can Do This | Long Description |
|---|---------|---------|--------------|-------|------------------------|------------------|
| 1 | Local word list (free personal dictionary) | words add/list/remove | hand-code | 9 | Local SQLite list filters misspelling matches client-side; replaces premium /words* for keyless users | none |
| 2 | Recurring-rule stats | stats --by rule\|category\|issue-type\|file | hand-code | 8 | Aggregates stored matches across runs; API is stateless | Use this command to see which LanguageTool rules, categories, issue types or files produce the most matches across stored check runs. Do NOT use it for generic store row counts or command usage; use the built-in analytics instead. |
| 3 | Baseline gating | baseline save / baseline diff | hand-code | 7 | Fingerprints stored locally so CI fails only on new matches | Use this command to adopt prose linting on existing files by failing only on matches that are new since a saved snapshot. Do NOT use it to restrict checking to lines changed in a git diff; use changed instead. |
| 4 | CI report export | report --format github\|sarif\|junit\|checkstyle | hand-code | 7 | Renders stored runs into CI-native formats | Use this command to convert an already-stored check run into a CI-native report format. Do NOT use it to run a new check; use check (or changed / baseline diff) first, then report. |
| 5 | Free-tier budget planner | budget <files...> | hand-code | 7 | Same chunker as check, computed offline against documented free-tier limits | none |
| 6 | Changed-lines check | changed --base origin/main | hand-code | 6 | Maps LT offsets onto git diff hunks | Use this command to check only the lines touched in a git diff, typically on a PR. Do NOT use it to suppress known issues across whole files; use baseline diff instead. |

Hand-code commitment: 6 novel (words, stats, baseline, report, budget, changed) plus absorbed hand-code: check (files/stdin/markdown/chunking/pacing/line:col), fix.
Stubs: none.
Dropped: /words, /words/add, /words/delete (premium), username/apiKey, docker/server install, git commit hook.
Killed candidates: see 2026-12-05-014706-novel-features-brainstorm.md.
