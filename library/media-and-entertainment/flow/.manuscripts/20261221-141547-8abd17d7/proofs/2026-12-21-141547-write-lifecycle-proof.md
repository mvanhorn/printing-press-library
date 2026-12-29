# Write lifecycle proof: projects create (flow-pp-cli)

Approved by the operator: create exactly one empty test project named `pp-dogfood-test` (free, no credits). The CLI has no project delete, so the operator removes it on the Flow site.

Sandbox: the operator's own Flow account, using an isolated FLOW_HOME (temporary directory) and the captured session config. The project id is not recorded here.

| # | Command | Exit | Result |
|---|---|---|---|
| 1 | `flow-pp-cli projects create --title pp-dogfood-test --dry-run --agent --no-learn` | 0 | `success: true, dry_run: true`, no request sent, credential masked |
| 2 | `flow-pp-cli projects create --title pp-dogfood-test --agent --no-learn` | 0 | returned `title: pp-dogfood-test` and a new project id |
| 3 | `flow-pp-cli projects get <new id> --agent --no-learn` | 0 | `title: pp-dogfood-test`, id equals the created id (read-back passes) |
| 4 | `flow-pp-cli projects list --agent --no-learn` | 0 | exactly 1 project titled `pp-dogfood-test` |

Cleanup: the CLI cannot delete projects (Flow exposes no delete RPC the CLI wraps). The operator was told the empty project remains until it is deleted on the Flow site. The temporary FLOW_HOME was removed.

Not exercised live: `media trash` / `media restore` (the account holds no media to use as a fixture), and generation (never submitted by the CLI).
