// Copyright 2026 GargantuaX and contributors. Licensed under Apache-2.0. See LICENSE.
// Shared helpers for the hand-written Yir job commands (shop, run, wait,
// upload, download, ledger).

package cli

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/mvanhorn/printing-press-library/library/ai/yir/internal/client"
	"github.com/mvanhorn/printing-press-library/library/ai/yir/internal/cliutil"
	"github.com/mvanhorn/printing-press-library/library/ai/yir/internal/config"
	"github.com/mvanhorn/printing-press-library/library/ai/yir/internal/store"
)

// yirJobResource is the local store resource_type for jobs recorded by
// run, wait and download. The gateway has no list-jobs endpoint, so this
// table is the only history the CLI can show.
const yirJobResource = "job"

// yirStatusWaitSeconds stays under the default 60s request timeout while
// using most of the gateway's 30-second long-poll window.
const yirStatusWaitSeconds = 30

// yirOperation describes one media type: the batch-quote operation name and
// the per-type quote and submit paths.
type yirOperation struct {
	Type       string
	Operation  string
	QuotePath  string
	SubmitPath string
}

var yirAudioOperations = map[string]bool{
	"generate_music":        true,
	"generate_sound_effect": true,
	"generate_speech":       true,
}

// yirResolveOperation maps --type (and the optional --operation for audio)
// to the gateway paths.
func yirResolveOperation(mediaType, operation string) (yirOperation, error) {
	operation = strings.TrimSpace(operation)
	switch strings.ToLower(strings.TrimSpace(mediaType)) {
	case "image":
		return yirFixedOperation("image", "generate_image", operation)
	case "video":
		return yirFixedOperation("video", "generate_video", operation)
	case "3d":
		return yirFixedOperation("3d", "generate_3d", operation)
	case "audio":
		if operation == "" {
			operation = "generate_music"
		}
		if !yirAudioOperations[operation] {
			return yirOperation{}, fmt.Errorf("--operation %q is not an audio operation; use generate_music, generate_sound_effect or generate_speech", operation)
		}
		return yirOperation{Type: "audio", Operation: operation, QuotePath: "/v1/audio/quotes", SubmitPath: "/v1/audio/generations"}, nil
	case "":
		return yirOperation{}, fmt.Errorf("--type is required: image, video, audio or 3d")
	default:
		return yirOperation{}, fmt.Errorf("--type %q is not supported; use image, video, audio or 3d", mediaType)
	}
}

func yirFixedOperation(kind, op, requested string) (yirOperation, error) {
	if requested != "" && requested != op {
		return yirOperation{}, fmt.Errorf("--operation %q does not match --type %s (expected %s)", requested, kind, op)
	}
	plural := kind
	if kind == "image" || kind == "video" {
		plural = kind + "s"
	}
	return yirOperation{
		Type:       kind,
		Operation:  op,
		QuotePath:  "/v1/" + plural + "/quotes",
		SubmitPath: "/v1/" + plural + "/generations",
	}, nil
}

// yirParseParams merges --params-json with repeated --param key=value pairs.
// A value that parses as JSON (numbers, booleans, arrays) keeps that type;
// anything else is sent as a string, so aspect_ratio=16:9 stays "16:9".
func yirParseParams(pairs []string, paramsJSON string) (map[string]any, error) {
	params := map[string]any{}
	if strings.TrimSpace(paramsJSON) != "" {
		if err := json.Unmarshal([]byte(paramsJSON), &params); err != nil {
			return nil, fmt.Errorf("--params-json must be a JSON object: %w", err)
		}
		if params == nil {
			params = map[string]any{}
		}
	}
	for _, pair := range pairs {
		key, value, ok := strings.Cut(pair, "=")
		key = strings.TrimSpace(key)
		if !ok || key == "" {
			return nil, fmt.Errorf("--param %q must look like key=value", pair)
		}
		var typed any
		if err := json.Unmarshal([]byte(value), &typed); err == nil {
			params[key] = typed
		} else {
			params[key] = value
		}
	}
	return params, nil
}

// yirBuildRequest builds a standard generation or quote body. --input-json
// replaces the text input for reference, first-frame or multiview requests.
func yirBuildRequest(model, prompt, inputJSON string, params map[string]any) (map[string]any, error) {
	var input map[string]any
	if strings.TrimSpace(inputJSON) != "" {
		if err := json.Unmarshal([]byte(inputJSON), &input); err != nil || input == nil {
			return nil, fmt.Errorf("--input-json must be a JSON object such as {\"type\":\"reference\",\"prompt\":\"...\",\"references\":[...]}")
		}
	} else {
		if strings.TrimSpace(prompt) == "" {
			return nil, fmt.Errorf("--prompt is required (or pass --input-json)")
		}
		input = map[string]any{"type": "text", "prompt": prompt}
	}
	if params == nil {
		params = map[string]any{}
	}
	return map[string]any{"model": model, "input": input, "parameters": params}, nil
}

// yirMaxCostFromQuote rounds a quoted amount up to the 6 decimal places the
// max_cost field accepts, so the cap never lands below the quote.
func yirMaxCostFromQuote(amount string) (string, error) {
	amount = strings.TrimSpace(amount)
	r, ok := new(big.Rat).SetString(amount)
	if !ok || r.Sign() < 0 {
		return "", fmt.Errorf("quoted amount %q is not a decimal", amount)
	}
	scaled := new(big.Rat).Mul(r, big.NewRat(1_000_000, 1))
	micros := new(big.Int).Quo(scaled.Num(), scaled.Denom())
	if new(big.Rat).SetInt(micros).Cmp(scaled) < 0 {
		micros.Add(micros, big.NewInt(1))
	}
	whole := new(big.Int).Quo(micros, big.NewInt(1_000_000))
	frac := new(big.Int).Rem(micros, big.NewInt(1_000_000))
	out := whole.String()
	if frac.Sign() > 0 {
		out += "." + strings.TrimRight(fmt.Sprintf("%06d", frac.Int64()), "0")
	}
	return out, nil
}

// yirDefaultHeadroomPercent is the margin run adds over the quote when no
// --max-cost is given. The gateway skips routes whose estimate exceeds
// max_cost, so a cap equal to the quote leaves no room for fallback.
const yirDefaultHeadroomPercent = 25

// yirMaxCostWithHeadroom returns the quote plus percent, rounded up to 6
// decimals.
func yirMaxCostWithHeadroom(amount string, percent int) (string, error) {
	r, ok := new(big.Rat).SetString(strings.TrimSpace(amount))
	if !ok || r.Sign() < 0 {
		return "", fmt.Errorf("quoted amount %q is not a decimal", amount)
	}
	if percent < 0 {
		return "", fmt.Errorf("headroom %d%% must not be negative", percent)
	}
	r.Mul(r, big.NewRat(int64(100+percent), 100))
	return yirMaxCostFromQuote(r.FloatString(12))
}

var yirMaxCostPattern = func(s string) bool {
	whole, frac, hasFrac := strings.Cut(s, ".")
	if whole == "" || len(whole) > 13 || strings.Trim(whole, "0123456789") != "" {
		return false
	}
	if hasFrac && (frac == "" || len(frac) > 6 || strings.Trim(frac, "0123456789") != "") {
		return false
	}
	return true
}

// yirWriteDryRunPlan ends a --dry-run whose inputs validated: it prints the
// requests that would be sent, so the preview shows the real body.
func yirWriteDryRunPlan(w io.Writer, flags *rootFlags, action string, requests []map[string]any) error {
	would := fmt.Sprintf("send %d request(s) for %s; nothing sent", len(requests), action)
	if flags != nil && flags.asJSON {
		return writeEncodedJSON(w, map[string]any{"dry_run": true, "success": true, "action": action, "would": would, "requests": requests}, "", "")
	}
	body, err := json.MarshalIndent(requests, "", "  ")
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(w, "dry-run: would %s\n%s\n", would, body)
	return err
}

// yirNewIdempotencyKey returns a random key for one logical submit.
func yirNewIdempotencyKey() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("yir-pp-cli-%d", time.Now().UnixNano())
	}
	return "yir-pp-cli-" + hex.EncodeToString(b[:])
}

type yirJobView struct {
	ID            string `json:"id"`
	Status        string `json:"status"`
	Model         string `json:"model"`
	FinalProvider string `json:"final_provider"`
	CreatedAt     int64  `json:"created_at"`
	CompletedAt   int64  `json:"completed_at"`
	Error         *struct {
		Code      string `json:"code"`
		Message   string `json:"message"`
		Retryable bool   `json:"retryable"`
	} `json:"error"`
	Result *struct {
		Availability string          `json:"availability"`
		Files        []yirResultFile `json:"files"`
	} `json:"result"`
	Billing *struct {
		Status            string `json:"status"`
		TotalChargedByYir string `json:"total_charged_by_yir"`
	} `json:"billing"`
}

type yirResultFile struct {
	URL       string `json:"url"`
	MediaType string `json:"media_type"`
	Width     int    `json:"width,omitempty"`
	Height    int    `json:"height,omitempty"`
	ExpiresAt int64  `json:"expires_at"`
}

func yirParseJob(raw json.RawMessage) (yirJobView, error) {
	var job yirJobView
	if err := json.Unmarshal(raw, &job); err != nil {
		return job, fmt.Errorf("parsing job: %w", err)
	}
	if job.ID == "" || job.Status == "" {
		return job, fmt.Errorf("parsing job: response has no id or status")
	}
	return job, nil
}

func yirTerminal(status string) bool {
	return status == "succeeded" || status == "failed" || status == "cancelled"
}

func yirJobPath(id string) string {
	return "/v1/jobs/" + url.PathEscape(id)
}

// yirWaitJob long-polls the status projection until the job is terminal,
// then reads the full snapshot once.
func yirWaitJob(ctx context.Context, c *client.Client, id string, maxWait time.Duration, progress io.Writer) (json.RawMessage, error) {
	if cliutil.IsVerifyEnv() && maxWait > 5*time.Second {
		// The verifier's mock never finishes a job.
		maxWait = 5 * time.Second
	}
	// Each long-poll must end before the client's own --timeout.
	maxPoll := yirStatusWaitSeconds
	if c.HTTPClient != nil && c.HTTPClient.Timeout > 0 {
		maxPoll = int((c.HTTPClient.Timeout - 5*time.Second) / time.Second)
		if maxPoll > yirStatusWaitSeconds {
			maxPoll = yirStatusWaitSeconds
		}
		if maxPoll < 0 {
			maxPoll = 0
		}
	}
	deadline := time.Now().Add(maxWait)
	last := ""
	for {
		remaining := time.Until(deadline)
		if remaining <= 0 {
			return nil, &cliError{code: 5, err: fmt.Errorf("job %s still %s after %s; run 'yir-pp-cli wait %s' again or check it with 'yir-pp-cli job get %s'", id, last, maxWait, id, id)}
		}
		wait := maxPoll
		if secs := int(remaining / time.Second); secs < wait {
			wait = secs
		}
		data, err := c.GetNoCache(ctx, yirJobPath(id)+"/status", map[string]string{"wait": strconv.Itoa(wait)})
		if err != nil {
			return nil, err
		}
		var status struct {
			Status string `json:"status"`
		}
		if err := json.Unmarshal(data, &status); err != nil || status.Status == "" {
			return nil, fmt.Errorf("parsing job status: unexpected response")
		}
		if status.Status != last && progress != nil {
			fmt.Fprintf(progress, "job %s: %s\n", id, status.Status)
		}
		last = status.Status
		if yirTerminal(status.Status) {
			break
		}
		if wait == 0 {
			// No server-side wait this round: pause briefly instead of
			// polling in a tight loop.
			pause := 2 * time.Second
			if remaining < pause {
				pause = remaining
			}
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(pause):
			}
		}
	}
	return c.GetNoCache(ctx, yirJobPath(id), nil)
}

// yirJobOutcomeErr turns a failed or cancelled job into a typed exit (5)
// after the snapshot has been printed.
func yirJobOutcomeErr(job yirJobView) error {
	switch job.Status {
	case "succeeded":
		return nil
	case "failed":
		code, msg := "unknown", "no reason given"
		if job.Error != nil {
			code, msg = job.Error.Code, job.Error.Message
		}
		return &cliError{code: 5, err: fmt.Errorf("job %s failed: %s: %s", job.ID, code, msg)}
	case "cancelled":
		return &cliError{code: 5, err: fmt.Errorf("job %s was cancelled", job.ID)}
	default:
		return nil
	}
}

// yirRecordJob merges the latest job snapshot and local facts (quoted amount,
// saved paths, idempotency key) into the local store. Recording is best
// effort: a store failure is reported on stderr and never fails the command.
func yirRecordJob(ctx context.Context, raw json.RawMessage, local map[string]any, warn io.Writer) {
	// YIR_NO_LOCAL_DATA=1 promises that no API data is written locally.
	if cliutil.IsVerifyEnv() || localDataDisabled() {
		return
	}
	if err := yirRecordJobErr(ctx, defaultDBPath("yir-pp-cli"), raw, local); err != nil && warn != nil {
		fmt.Fprintf(warn, "warning: job not recorded in the local ledger: %v\n", err)
	}
}

func yirRecordJobErr(ctx context.Context, dbPath string, raw json.RawMessage, local map[string]any) error {
	snapshot := map[string]any{}
	if err := json.Unmarshal(raw, &snapshot); err != nil {
		return err
	}
	id, _ := snapshot["id"].(string)
	if id == "" {
		return errors.New("job has no id")
	}
	db, err := store.OpenWithContext(ctx, dbPath)
	if err != nil {
		return err
	}
	defer db.Close()
	merged := map[string]any{}
	if existing, err := db.Get(yirJobResource, id); err == nil {
		_ = json.Unmarshal(existing, &merged)
	}
	localMerged, _ := merged["_local"].(map[string]any)
	if localMerged == nil {
		localMerged = map[string]any{}
	}
	for k, v := range snapshot {
		merged[k] = v
	}
	for k, v := range local {
		if v != nil && v != "" {
			localMerged[k] = v
		}
	}
	localMerged["recorded_at"] = time.Now().UTC().Format(time.RFC3339)
	merged["_local"] = localMerged
	data, err := json.Marshal(merged)
	if err != nil {
		return err
	}
	return db.Upsert(yirJobResource, id, data)
}

// yirSavedFile is one result file written to disk.
type yirSavedFile struct {
	Path      string `json:"path"`
	MediaType string `json:"media_type"`
	Bytes     int64  `json:"bytes"`
	Width     int    `json:"width,omitempty"`
	Height    int    `json:"height,omitempty"`
}

var yirExtensions = map[string]string{
	"image/png":         "png",
	"image/jpeg":        "jpg",
	"image/webp":        "webp",
	"image/gif":         "gif",
	"image/svg+xml":     "svg",
	"video/mp4":         "mp4",
	"video/webm":        "webm",
	"audio/mpeg":        "mp3",
	"audio/wav":         "wav",
	"audio/x-wav":       "wav",
	"audio/flac":        "flac",
	"model/gltf-binary": "glb",
}

func yirFileExtension(mediaType, rawURL string) string {
	base, _, _ := mime.ParseMediaType(mediaType)
	if ext, ok := yirExtensions[strings.ToLower(base)]; ok {
		return ext
	}
	if u, err := url.Parse(rawURL); err == nil {
		if ext := strings.TrimPrefix(path.Ext(u.Path), "."); ext != "" && len(ext) <= 5 && strings.Trim(strings.ToLower(ext), "abcdefghijklmnopqrstuvwxyz0123456789") == "" {
			return strings.ToLower(ext)
		}
	}
	return "bin"
}

// yirDownloadResults saves every result file of a succeeded job under outDir
// as <job-id>-<n>.<ext> and writes <job-id>.json next to them. Signed URLs
// are fetched without the gateway key.
func yirDownloadResults(ctx context.Context, flags *rootFlags, job yirJobView, outDir string) ([]yirSavedFile, string, error) {
	saved := make([]yirSavedFile, 0)
	if job.Result != nil && job.Result.Availability == "expired" {
		return saved, "", fmt.Errorf("the result files of job %s have expired and can no longer be downloaded", job.ID)
	}
	if job.Result == nil || len(job.Result.Files) == 0 {
		return saved, "", fmt.Errorf("job %s has no result files", job.ID)
	}
	cfg, err := config.Load(flags.configPath)
	if err != nil {
		return saved, "", configErr(err)
	}
	flags.applyTLSFlags(cfg)
	httpClient, err := client.NewPlainHTTPClient(15*time.Minute, cfg)
	if err != nil {
		return saved, "", configErr(err)
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil { // #nosec G301 -- user-chosen --out directory for generated media files, not private state.
		return saved, "", fmt.Errorf("creating %s: %w", outDir, err)
	}
	for i, file := range job.Result.Files {
		name := fmt.Sprintf("%s-%d.%s", job.ID, i+1, yirFileExtension(file.MediaType, file.URL))
		dest, err := safeJoinUnder(outDir, name)
		if err != nil {
			return saved, "", err
		}
		n, err := yirFetchToFile(ctx, httpClient, file.URL, dest)
		if err != nil {
			return saved, "", fmt.Errorf("downloading result %d of job %s: %w (signed URLs are short-lived; rerun 'yir-pp-cli download %s')", i+1, job.ID, err, job.ID)
		}
		saved = append(saved, yirSavedFile{Path: dest, MediaType: file.MediaType, Bytes: n, Width: file.Width, Height: file.Height})
	}
	sidecar := map[string]any{
		"job_id":         job.ID,
		"model":          job.Model,
		"status":         job.Status,
		"final_provider": job.FinalProvider,
		"files":          saved,
		"saved_at":       time.Now().UTC().Format(time.RFC3339),
	}
	if job.Billing != nil {
		sidecar["charged_usd"] = job.Billing.TotalChargedByYir
		sidecar["billing_status"] = job.Billing.Status
	}
	body, err := json.MarshalIndent(sidecar, "", "  ")
	if err != nil {
		return saved, "", err
	}
	sidecarName := job.ID + ".json"
	if err := writeDownloadUnder(outDir, sidecarName, append(body, '\n')); err != nil {
		return saved, "", err
	}
	sidecarPath, _ := safeJoinUnder(outDir, sidecarName)
	return saved, sidecarPath, nil
}

func yirFetchToFile(ctx context.Context, httpClient *http.Client, rawURL, dest string) (int64, error) {
	u, err := url.Parse(rawURL)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return 0, errors.New("result URL is not an https URL")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return 0, err
	}
	req, err = client.PrepareRequest(httpClient, req)
	if err != nil {
		return 0, err
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return 0, ctx.Err()
		}
		// Transport errors can echo the signed URL; keep it out of output.
		return 0, errors.New("transport error")
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
		return 0, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	dir := filepath.Dir(dest)
	tmp, err := os.CreateTemp(dir, downloadTempPattern)
	if err != nil {
		return 0, err
	}
	tmpName := tmp.Name()
	committed := false
	defer func() {
		_ = tmp.Close()
		if !committed {
			_ = os.Remove(tmpName)
		}
	}()
	// Result files are the user's outputs, not secrets.
	if err := tmp.Chmod(0o644); err != nil {
		return 0, err
	}
	n, err := io.Copy(tmp, resp.Body)
	if err != nil {
		return 0, err
	}
	if err := tmp.Close(); err != nil {
		return 0, err
	}
	if err := os.Rename(tmpName, dest); err != nil {
		return 0, err
	}
	committed = true
	return n, nil
}

// yirJobSummary is the compact view printed by run and download.
func yirJobSummary(job yirJobView) map[string]any {
	out := map[string]any{
		"job_id":         job.ID,
		"status":         job.Status,
		"model":          job.Model,
		"final_provider": job.FinalProvider,
	}
	if job.Billing != nil {
		out["charged_usd"] = job.Billing.TotalChargedByYir
		out["billing_status"] = job.Billing.Status
	}
	if job.Error != nil {
		out["error_code"] = job.Error.Code
		out["error_message"] = job.Error.Message
	}
	return out
}

// yirAPIError prints the typed API error envelope and returns the exit code.
func yirAPIError(w io.Writer, err error, flags *rootFlags) error {
	var cerr *cliError
	if errors.As(err, &cerr) {
		return err
	}
	return classifyAPIError(w, err, flags)
}

// yirSubmitAPIError reports a failed billable submit. Unlike classifyAPIError
// it never turns a 409 into a successful no-op under --idempotent: a key
// conflict created no job or file.
func yirSubmitAPIError(w io.Writer, err error, flags *rootFlags) error {
	var typed *cliError
	if errors.As(err, &typed) {
		return err
	}
	classified := classifyAPIErrorOnly(err)
	writeAPIErrorEnvelope(w, flags, classified, ExitCode(classified))
	return classified
}

// yirDurationValue converts a --parameters-duration value for the video
// commands. The contract types duration as an integer number of seconds or the
// string "auto", so a numeric value must go out as a JSON integer.
func yirDurationValue(v string) any {
	if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
		return n
	}
	return v
}

// yirMaxWait parses a --max-wait value such as 10m or 1h.
func yirMaxWait(value string) (time.Duration, error) {
	d, err := cliutil.ParseDurationLoose(value)
	if err != nil || d <= 0 {
		return 0, fmt.Errorf("--max-wait %q must be a positive duration such as 90s, 10m or 1h", value)
	}
	return d, nil
}
