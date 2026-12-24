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
