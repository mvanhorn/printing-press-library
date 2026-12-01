# Sources Lifecycle Live Verification Proof

Covers state-dependent commands: `sources readiness`, `sources reconcile`, and `sources wait`.

## Sandbox

- Authenticated personal Google Account with `https://www.googleapis.com/auth/notebook` OAuth scope and `notebook.googleapis.com` enabled on the approved quota project.
- Isolated CLI home directory (`--home <tempdir>`) and one operator-approved disposable test notebook created for this verification run.

## Commands Executed (Verbatim)

1. Create disposable test notebook (exit `0`):
   ```bash
   gemini-notebook-pp-cli --home "$tmp_home" notebooks create --display-name "Printing Press Verification (safe to delete)" --json
   ```
   Result: HTTP 200, returned `notebooks/<notebook-id>`.

2. Verify notebook read and patch (exit `0` each):
   ```bash
   gemini-notebook-pp-cli --home "$tmp_home" notebooks get "$nb_id" --json
   gemini-notebook-pp-cli --home "$tmp_home" notebooks patch "$nb_id" --display-name "Printing Press Verification (safe to delete)" --update-mask "display_name" --json
   ```
   Result: HTTP 200 for both commands.

3. Add public documentation URL source and wait for ingestion (exit `0` each):
   ```bash
   gemini-notebook-pp-cli --home "$tmp_home" sources create "$nb_id" --web-content-url "https://ai.google.dev/gemini-api/docs" --json
   gemini-notebook-pp-cli --home "$tmp_home" sources wait "$nb_id" "$src_id" --wait-timeout 90s --json
   ```
   Result: Source transitioned from `PROCESSING` to `ACTIVE` with `originalUrl: "https://ai.google.dev/gemini-api/docs"`.

4. Upload local plain-text fixture via raw upload and wait for ingestion (exit `0` each):
   ```bash
   gemini-notebook-pp-cli --home "$tmp_home" sources upload "$nb_id" --file "$work/testdata/notebook-reference.txt" --display-name "CLI Reference Smoke Test" --json
   gemini-notebook-pp-cli --home "$tmp_home" sources wait "$nb_id" "$up_id" --wait-timeout 90s --json
   ```
   Result: Uploaded source transitioned from `PROCESSING` to `ACTIVE` (`mimeType: "text/plain"`).

5. Verify `sources get` and `sources list` (exit `0` each):
   ```bash
   gemini-notebook-pp-cli --home "$tmp_home" sources get "$nb_id" "$src_id" --json
   gemini-notebook-pp-cli --home "$tmp_home" sources list "$nb_id" --json
   ```
   Result: Returned 2 active sources in the test notebook.

6. Verify `sources readiness` (exit `0`):
   ```bash
   gemini-notebook-pp-cli --home "$tmp_home" sources readiness "$nb_id" --json
   ```
   Result: `{"allReady": true, "counts": {"ACTIVE": 2, "DELETING": 0, "FAILED": 0, "PROCESSING": 0, "STATE_UNSPECIFIED": 0}, "total": 2}`.

7. Verify `sources reconcile` (exit `0`):
   ```bash
   gemini-notebook-pp-cli --home "$tmp_home" sources reconcile "$nb_id" --url "https://ai.google.dev/gemini-api/docs" --url "https://developers.google.com/notebook/docs" --json
   ```
   Result: `expectedCount: 2`, `matched: 1` (`https://ai.google.dev/gemini-api/docs`), `missing: 1` (`https://developers.google.com/notebook/docs`), `duplicates: []`, `sourcesWithoutURL: 1`.

8. Verify `notebooks inventory` (exit `0`):
   ```bash
   gemini-notebook-pp-cli --home "$tmp_home" notebooks inventory --ownership owned --json
   ```
   Result: Complete inventory returned the test notebook and both active sources.

## Cleanup

- Removed the temporary `--home` directory immediately on script exit.
- The Gemini Notebook v1 public preview API does not yet expose a notebook/source delete endpoint (documented on Google's roadmap); the single test notebook is clearly labeled `"Printing Press Verification (safe to delete)"` for manual removal in the Gemini Notebook web UI.
