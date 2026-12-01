# Security auth autofix — round 1

Completed only the assigned files: `internal/vista/auth.go`, `internal/vista/auth_test.go`, `internal/cli/vista_auth.go`, `internal/cli/vista_auth_test.go`.

Credential changes now share a stable per-file interprocess lock through the existing cliutil lock helper. Refresh holds the lock across load, token rotation and atomic save. Logout waits for an in-flight refresh, invalidates pending browser logins, then removes the resulting credential. A private random generation sidecar changes on save/login/logout and remains stable during refresh. Login captures the generation before browser consent and verifies it before final save; it never holds the lock while waiting for the browser. Thus a login started before logout or a newer successful login cannot overwrite the latest state, including logout when the credential file was initially absent.

Login registration and code-exchange network calls use the smaller positive duration of the normal timeout flag and 25 seconds. Consent remains independently bounded by callback-timeout (default five minutes). No whole-login network deadline truncates browser consent. A constructor runner injection allows the command path to exercise only loopback mock endpoints in tests.

Regression coverage: subprocess refresh rotation emits exactly one refresh and both children obtain the new token; logout during blocked refresh leaves no credentials; pending login refuses to overwrite empty/existing logout or a newer login; default/1ms network budgets leave consent at five minutes; a stalled loopback registration exits under the 1ms network timeout. Existing state, S256, separate-phase timeout and credential-permission tests also pass.

Validation:

```sh
GOTOOLCHAIN=go1.26.10 go test -race ./internal/vista ./internal/cli -run 'Test(AuthorizeURI|Login|Credential|Register|Refresh|Scope|Logout|PendingLogin|VistaOAuth(Login|Status|Doctor|AgentContext)|VistaLogin)' -count=1 -timeout=60s
GOTOOLCHAIN=go1.26.10 go build ./cmd/...
```

Both PASS. Latest focused race run: vista 2.892s, cli 1.538s. An earlier broader CLI regex also selected the unrelated cache-wrapper type-assertion test; its failure was reported to the root reviewer owning the transport wrapper. No actual credentials read, no real network/account requests, no publishing, no reserved packages edited.

Follow-up fixture repair: stalled-registration mock uses an explicit stop channel and deferred stop/CloseClientConnections/Close, so server teardown cannot depend on whether net/http observes the peer cancellation. No fixed sleep in this fixture. Validation PASS: `GOTOOLCHAIN=go1.26.10 go test -race ./internal/cli -run TestVistaLogin -count=1 -timeout=30s` (1.452s), and full `GOTOOLCHAIN=go1.26.10 go test ./internal/cli -count=1 -timeout=90s` (16.794s).
