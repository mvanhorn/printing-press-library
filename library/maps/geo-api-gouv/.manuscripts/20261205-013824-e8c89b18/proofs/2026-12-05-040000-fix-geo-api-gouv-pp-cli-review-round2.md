# Greptile review round 2 fix (geo-api-gouv-pp-cli)

Finding (summary): a filtered sync could make valid INSEE codes appear unknown.

Cause: syncParamIsGlobalScope returned false, so user sync params (--param, --global-param, --resource-param) never entered the checkpoint scope key. A sync filtered to one département recorded scope_key '' with last_attempt_complete = 1, which audit-codes treated as a complete mirror.

Fix: every user-supplied sync param now keys the checkpoint. A filtered sync records a non-empty scope key, which geoMirrorComplete rejects, so audit-codes reports codes it cannot see as unverified. Spec-default sync params are not user params, so an unfiltered sync keeps the unscoped key and stays complete. --max-pages already records an incomplete attempt when it cuts a real continuation; /communes has no pagination, so one page is the full set.

Tests: TestSyncUserParamsScopeTheCheckpoint; TestFilteredSyncLeavesAuditUnverified runs the real sync command with --param codeDepartement=35 against a fake server, then audit-codes 35238 75056: 35238 current, 75056 unverified. The test fails with the old return false. go test: 1429 passed.

Live: sync --resources communes,communes-associees-deleguees --param codeDepartement=35, then audit-codes 35238 75056 gives current / unverified. After an unfiltered sync in the same home: sync_state scope '' complete for both, and 35238 current, 75056 current, 01120 merged, 99999 unknown.
