# Phase 4.85 output review (devto-pp-cli)
Status: WARN (5 warnings, 0 errors). All fixed:
- digest/unanswered silent on unsynced tags: added stderr note per requested tag with no synced articles (warnUnsyncedTags).
- unanswered human rows lacked comments: human line now prints comments; JSON already carries `comments` and `synced_at`.
- image-only comments rendered "text": "": htmlToText now emits `[image: <url>]`.
- dev.to code-block toolbar text ("Enter/Exit fullscreen mode") leaked into comment text: stripped.
Decision: agent decision under overnight batch authorization (2026-12-05), lane policy rev 2.
