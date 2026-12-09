// Copyright 2026 GargantuaX and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/ai/yir/internal/cliutil"
)

type yirSingleQuote struct {
	Model          string `json:"model"`
	ExpectedAmount string `json:"expected_amount"`
	Supply         struct {
		Available bool `json:"available"`
	} `json:"supply"`
}

func newNovelRunCmd(flags *rootFlags) *cobra.Command {
	var flagType string
	var flagOperation string
	var flagModel string
	var flagPrompt string
	var flagParams []string
	var flagParamsJSON string
	var flagInputJSON string
	var flagMaxCost string
	var flagHeadroom int
	var flagOut string
	var flagNoDownload bool
	var flagMaxWait string
	var flagIdempotencyKey string

	cmd := &cobra.Command{
		Use:   "run",
		Short: "Quote, submit with a spending cap taken from the quote, wait for the job and save the result files, in one command.",
		Long: strings.TrimSpace(`
Use this command to take one request all the way to downloaded files. It
quotes the request, submits it with max_cost set to the quote plus
--headroom (or your --max-cost), long-polls until the job is terminal, saves the result files
under --out with a JSON sidecar, and records quote and job in the local
ledger. Do NOT use it to compare models first; use 'shop' instead.

The headroom lets the gateway fall back to a pricier channel when the
cheapest one fails; you are charged what the serving channels bill, never
more than max_cost.

Submitting is billable. The Idempotency-Key and max_cost are printed on
stderr; after an interrupted call, rerun the same command with
--idempotency-key <key> --max-cost <cap> to resume the same job instead of
paying for a second one. When the job was created but waiting or downloading
failed, the job_id is still printed on stdout: use 'wait' or 'download'
rather than running again.

Exit codes: 0 succeeded, 2 usage error, 4 auth error, 5 quote, submit or job
failed (including a job still running when --max-wait ran out).`),
		Example: strings.Trim(`
  yir-pp-cli run --type image --model prodia/flux-fast-schnell --prompt "a red apple on a white table" --out ./yir-output --agent
  yir-pp-cli run --type image --model prodia/flux-fast-schnell --prompt "product shot of a ceramic mug" --param aspect_ratio=1:1 --out ./assets`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":       "false",
			"pp:data-source":      "live",
			"pp:live-happy-path":  "true",
			"pp:typed-exit-codes": "0,2,4,5",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			dryRun := dryRunOK(flags)
			if dryRun && requiredInputWaived() && strings.TrimSpace(flagModel) == "" {
				return writeDryRun(cmd.OutOrStdout(), flags, "run")
			}
			// A user's --dry-run still validates every input, then prints the
			// quote and submit requests instead of sending them.
			bad := func(err error) error {
				_ = cmd.Usage()
				return dryRunValidationErr(cmd, flags, usageErr(err))
			}
			op, err := yirResolveOperation(flagType, flagOperation)
			if err != nil {
				return bad(err)
			}
			model := strings.TrimSpace(flagModel)
			if model == "" {
				return bad(fmt.Errorf("--model is required (see 'yir-pp-cli models list', or rank candidates with 'yir-pp-cli shop')"))
			}
			if flagMaxCost != "" && !yirMaxCostPattern(flagMaxCost) {
				return bad(fmt.Errorf("--max-cost %q must be a USD amount with up to 6 decimals, such as 0.05", flagMaxCost))
			}
			if flagHeadroom < 0 || flagHeadroom > 1000 {
				return bad(fmt.Errorf("--headroom %d must be between 0 and 1000 (percent over the quote)", flagHeadroom))
			}
			limit, err := yirMaxWait(flagMaxWait)
			if err != nil {
				return bad(err)
			}
			params, err := yirParseParams(flagParams, flagParamsJSON)
			if err != nil {
				return bad(err)
			}
			body, err := yirBuildRequest(model, flagPrompt, flagInputJSON, params)
			if err != nil {
				return bad(err)
			}
			if dryRun {
				submit := map[string]any{}
				for k, v := range body {
					submit[k] = v
				}
				submit["max_cost"] = flagMaxCost
				if flagMaxCost == "" {
					submit["max_cost"] = fmt.Sprintf("<quoted expected_amount + %d%%>", flagHeadroom)
				}
				return yirWriteDryRunPlan(cmd.OutOrStdout(), flags, "run", []map[string]any{
					{"method": "POST", "path": op.QuotePath, "body": body},
					{"method": "POST", "path": op.SubmitPath, "headers": map[string]string{"Idempotency-Key": "<generated per run>"}, "body": submit},
				})
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			quoteRaw, _, err := c.PostQueryWithParams(cmd.Context(), op.QuotePath, nil, body)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			var quote yirSingleQuote
			if err := json.Unmarshal(quoteRaw, &quote); err != nil {
				return apiErr(fmt.Errorf("parsing quote: %w", err))
			}
			if !quote.Supply.Available {
				return apiErr(fmt.Errorf("no channel can run %s with these parameters right now; check 'yir-pp-cli models get' for supported values or pick another model", model))
			}
			maxCost := flagMaxCost
			if maxCost == "" {
				if quote.ExpectedAmount == "" {
					return apiErr(fmt.Errorf("the quote for %s has no amount (no reliable estimate for this input); pass --max-cost with the amount you accept", model))
				}
				if maxCost, err = yirMaxCostWithHeadroom(quote.ExpectedAmount, flagHeadroom); err != nil {
					return apiErr(err)
				}
			}
			body["max_cost"] = maxCost
			key := strings.TrimSpace(flagIdempotencyKey)
			if key == "" {
				key = yirNewIdempotencyKey()
			}
			fmt.Fprintf(cmd.ErrOrStderr(), "quoted $%s for %s; submitting with max_cost $%s. If interrupted, resume with: --idempotency-key %s --max-cost %s\n", dashIfEmpty(quote.ExpectedAmount), model, maxCost, key, maxCost)
			if cliutil.IsVerifyEnv() {
				// The verifier mocks the gateway; report the plan without a submit.
				return printJSONFiltered(cmd.OutOrStdout(), map[string]any{
					"model": model, "quoted_amount": quote.ExpectedAmount, "max_cost": maxCost, "idempotency_key": key, "submitted": false,
				}, flags)
			}
			submitRaw, _, err := c.PostWithHeaders(cmd.Context(), op.SubmitPath, body, map[string]string{"Idempotency-Key": key})
			if err != nil {
				return yirSubmitAPIError(cmd.OutOrStdout(), err, flags)
			}
			submitted, err := yirParseJob(submitRaw)
			if err != nil {
				return apiErr(err)
			}
			local := map[string]any{
				"quoted_amount":   quote.ExpectedAmount,
				"max_cost":        maxCost,
				"idempotency_key": key,
				"created_by":      "run",
				"type":            op.Type,
			}
			yirRecordJob(cmd.Context(), submitRaw, local, cmd.ErrOrStderr())
			// From here on the job exists: every error path still prints its
			// id so a caller waits or downloads instead of paying again.
			partial := func(status, field string, cause error) {
				_ = printJSONFilteredKeep(cmd.OutOrStdout(), map[string]any{
					"job_id": submitted.ID, "status": status, "model": model,
					"quoted_amount": quote.ExpectedAmount, "max_cost": maxCost,
					"idempotency_key": key, field: cause.Error(),
				}, flags, "job_id", "status", "idempotency_key", field)
			}
			ctx, cancel := context.WithTimeout(cmd.Context(), limit+flags.timeout)
			defer cancel()
			raw := json.RawMessage(submitRaw)
			if !yirTerminal(submitted.Status) {
				raw, err = yirWaitJob(ctx, c, submitted.ID, limit, cmd.ErrOrStderr())
				if err != nil {
					partial(submitted.Status, "wait_error", err)
					return yirAPIError(cmd.ErrOrStderr(), err, flags)
				}
			}
			job, err := yirParseJob(raw)
			if err != nil {
				return apiErr(err)
			}
			out := yirJobSummary(job)
			out["quoted_amount"] = quote.ExpectedAmount
			out["max_cost"] = maxCost
			out["idempotency_key"] = key
			files := make([]yirSavedFile, 0)
			if job.Status == "succeeded" && !flagNoDownload {
				dctx, dcancel := context.WithTimeout(cmd.Context(), 30*time.Minute)
				saved, sidecar, derr := yirDownloadResults(dctx, flags, job, flagOut)
				dcancel()
				if derr != nil {
					yirRecordJob(cmd.Context(), raw, nil, cmd.ErrOrStderr())
					partial(job.Status, "download_error", derr)
					return apiErr(fmt.Errorf("%w; retry with 'yir-pp-cli download %s'", derr, job.ID))
				}
				files = saved
				out["sidecar"] = sidecar
				paths := make([]string, 0, len(saved))
				for _, f := range saved {
					paths = append(paths, f.Path)
				}
				local["saved_files"] = paths
				local["sidecar"] = sidecar
			} else if job.Result != nil {
				out["result_urls"] = job.Result.Files
			}
			out["files"] = files
			yirRecordJob(cmd.Context(), raw, local, cmd.ErrOrStderr())
			if wantsHumanTable(cmd.OutOrStdout(), flags) {
				fmt.Fprintf(cmd.OutOrStdout(), "%s  %s  %s\n", job.ID, job.Status, job.Model)
				if job.FinalProvider != "" {
					fmt.Fprintf(cmd.OutOrStdout(), "served by: %s\n", job.FinalProvider)
				}
				if job.Billing != nil {
					fmt.Fprintf(cmd.OutOrStdout(), "quoted $%s, charged $%s (%s)\n", dashIfEmpty(quote.ExpectedAmount), job.Billing.TotalChargedByYir, job.Billing.Status)
				}
				for _, f := range files {
					fmt.Fprintf(cmd.OutOrStdout(), "saved %s\n", f.Path)
				}
				if len(files) == 0 && job.Result != nil {
					for _, f := range job.Result.Files {
						fmt.Fprintf(cmd.OutOrStdout(), "result %s\n", f.URL)
					}
				}
			} else if err := printJSONFilteredKeep(cmd.OutOrStdout(), out, flags, "job_id", "status", "model", "final_provider", "quoted_amount", "charged_usd", "files", "result_urls", "error_code"); err != nil {
				return err
			}
			return yirJobOutcomeErr(job)
		},
	}
	cmd.Flags().StringVar(&flagType, "type", "image", "Media type: image, video, audio or 3d")
	cmd.Flags().StringVar(&flagOperation, "operation", "", "Audio only: generate_music (default), generate_sound_effect or generate_speech")
	cmd.Flags().StringVar(&flagModel, "model", "", "Model ID or alias, such as prodia/flux-fast-schnell (see 'models list')")
	cmd.Flags().StringVar(&flagPrompt, "prompt", "", "Text prompt for a text-input request")
	cmd.Flags().StringArrayVar(&flagParams, "param", nil, "Model parameter as key=value, repeatable (aspect_ratio=16:9, duration=5)")
	cmd.Flags().StringVar(&flagParamsJSON, "params-json", "", "All parameters as one JSON object; --param entries override it")
	cmd.Flags().StringVar(&flagInputJSON, "input-json", "", "Full input object as JSON (reference images, first frame, uploaded file_ ids) instead of --prompt")
	cmd.Flags().StringVar(&flagMaxCost, "max-cost", "", "Cap the job's total charge in USD; defaults to the quote plus --headroom")
	cmd.Flags().IntVar(&flagHeadroom, "headroom", yirDefaultHeadroomPercent, "Percent added to the quote for the default max_cost, so the gateway can fall back to a pricier channel")
	cmd.Flags().StringVar(&flagOut, "out", "./yir-output", "Directory to save result files and the JSON sidecar into")
	cmd.Flags().BoolVar(&flagNoDownload, "no-download", false, "Print the signed result URLs instead of saving the files")
	cmd.Flags().StringVar(&flagMaxWait, "max-wait", "15m", "Stop waiting after this long (90s, 15m, 1h); the job keeps running on the gateway")
	cmd.Flags().StringVar(&flagIdempotencyKey, "idempotency-key", "", "Reuse the key of an interrupted run to resume the same job instead of paying twice")
	return cmd
}
