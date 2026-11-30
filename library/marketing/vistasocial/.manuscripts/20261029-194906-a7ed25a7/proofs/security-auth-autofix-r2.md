# Security auth autofix — round 2

Completed assigned changes in `internal/vista/auth.go`, `auth_test.go`, `runtime.go`, `runtime_test.go` only. No bridge, reserved, or snapshot-owner source edited.

- Request-bound credential locking now uses existing TryWithFileLock with a cancelable 5ms retry. The callback checks cancellation again after acquisition; cancellation never leaves queued work to execute after return. Background Save/Clear/legacy migration retain blocking serialization.
- Login's short generation-read stage uses the token/network budget, and its final generation/save stage uses the existing token-exchange context. Browser consent keeps its independent callback deadline.
- ScopeKey reads an already-established SessionID without taking the refresh lock. Atomic credential replacement makes that read safe; only a legacy credential missing SessionID needs the migration lock.
- Runtime pins the OAuth login SessionID. A token rotation inside the same login is allowed, while replacement by a different login is refused before using or refreshing that login's token. This also prevents MCP initialization/capability calls in one Runtime from silently switching accounts.

Validation PASS:

```sh
GOTOOLCHAIN=go1.26.10 go test -race ./internal/vista -count=1 -timeout=60s
GOTOOLCHAIN=go1.26.10 go test -race -overlay "$RUN/proofs/security-r2-scratch/overlay.json" ./internal/vista -run '^TestReviewRefreshLockHonorsContext$' -count=1 -timeout=30s
GOTOOLCHAIN=go1.26.10 go test -race ./internal/cli -run 'TestVistaOAuth(Login|Status|Doctor|AgentContext)|TestVistaLogin' -count=1 -timeout=60s
GOTOOLCHAIN=go1.26.10 go build ./cmd/...
```

Latest elapsed: full vista race 3.156s, original round-2 lock repro now passing 1.410s, CLI auth race 1.507s; command build passed. New tests cover refresh/login cancellation while the lock remains held, no deferred credential mutation, ScopeKey fast reads during a held refresh lock, and runtime identity pinning with valid rotation. All data is synthetic; lock tests need no HTTP and no account was contacted.

Integration note sent to root: snapshot authScope/path can be captured before a newly constructed Runtime observes a replacement login. Rechecking the current scope against the planned authScope before snapshot save belongs to the snapshot owner, and complements this Runtime guard. No claim of root's entire merged fix readiness is made here.
