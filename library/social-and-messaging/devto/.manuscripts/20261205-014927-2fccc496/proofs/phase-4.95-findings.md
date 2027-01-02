# Phase 4.95 local code review (devto-pp-cli)
Reviewer lenses: correctness, security, maintainability. go vet clean, tests pass.
Fixed (round 1):
1. medium/security: untrusted dev.to text printed raw to TTY. Human output of read, thread, digest, unanswered, tag-pulse, org-pulse, author now goes through humanWriter (cliutil.EscapeTerminalStream when stdout is a terminal).
2. medium: author --data-source auto did not fall back to synced rows when the live article scan failed after a successful profile call. Now falls back on non-404 errors unless --data-source live.
3. medium: reactions_per_hour divided sync-time reactions by hours until now. Now measured from publish to synced_at when available (test added).
4. low: parseArticleRef was case-sensitive and accepted non-dev.to hosts. Lowercased prefix check, host must be dev.to/www.dev.to, else usage error (tests added).
5. low: page-cap note could claim a cap when history was exactly full. Wording changed to "older posts may exist / may be missing".
6. low: tag-pulse accepted negative --days and its note ignored the window. Added usage error and window-aware note.
Also gofmt'd generator file internal/cli/which.go (comment alignment only).
Round 2: not needed; no remaining findings above nit.
Decision: agent decision under overnight batch authorization (2026-12-05), lane policy rev 2.
