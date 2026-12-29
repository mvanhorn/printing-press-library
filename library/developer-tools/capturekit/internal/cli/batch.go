// Copyright 2026 Josselin and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live
// pp:client-call

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/developer-tools/capturekit/internal/client"
	"github.com/mvanhorn/printing-press-library/library/developer-tools/capturekit/internal/cliutil"
	"github.com/mvanhorn/printing-press-library/library/developer-tools/capturekit/internal/store"
)

func init() {
	registerNovelCommand(func(root *cobra.Command, flags *rootFlags) {
		addNovelCommandIfAbsent(root, newBatchCmd(flags))
	})
}

// fetchFailure names one input that failed in a fan-out command.
type fetchFailure struct {
	Input string `json:"input"`
	Error string `json:"error"`
}

type batchItem struct {
	URL     string          `json:"url"`
	Key     string          `json:"key"` // hash of the full URL: tells signed variants apart
	OK      bool            `json:"ok"`
	Credits int             `json:"credits"`
	Reused  bool            `json:"reused"`
	Resumed bool            `json:"resumed,omitempty"`
	Skipped bool            `json:"skipped,omitempty"`
	File    string          `json:"file,omitempty"`
	Bytes   int64           `json:"bytes,omitempty"`
	SHA256  string          `json:"sha256,omitempty"`
	Error   string          `json:"error,omitempty"`
	Data    json.RawMessage `json:"data,omitempty"`
}

type batchView struct {
	Endpoint      string         `json:"endpoint"`
	Inputs        int            `json:"inputs"`
	Succeeded     int            `json:"succeeded"`
	Failed        int            `json:"failed"`
	Skipped       int            `json:"skipped"`
	Reused        int            `json:"reused"`
	Resumed       int            `json:"resumed"`
	Credits       int            `json:"credits"`
	Estimated     int            `json:"estimated_credits"`
	Dir           string         `json:"dir,omitempty"`
	Manifest      string         `json:"manifest,omitempty"`
	Results       []batchItem    `json:"results"`
	FetchFailures []fetchFailure `json:"fetch_failures,omitempty"`
}

// batchManifest is written to <dir>/manifest.json; a rerun with the same
// --dir skips inputs already done whose file is still there.
type batchManifest struct {
	Endpoint  string            `json:"endpoint"`
	Params    map[string]string `json:"params"`
	UpdatedAt string            `json:"updated_at"`
	Items     []batchItem       `json:"items"`
}

const maxBatchInputs = 5000

// batchEndpoints maps the batch verb to its API path.
var batchEndpoints = map[string]string{"capture": "/v1/capture", "content": "/v1/content", "analyze": "/v1/analyze"}

// docFileName names a content or analyze answer file.
func docFileName(pageURL, kind string) string {
	name := captureFileName(pageURL, map[string]string{}, "json")
	return strings.TrimSuffix(name, "_desktop.json") + "." + kind + ".json"
}

// findReusableDocument returns the newest document of kind for a URL within
// maxAge whose options match.
func findReusableDocument(ctx context.Context, db *store.Store, kind, pageURL string, opts map[string]string, maxAge time.Duration) (docRow, bool) {
	if db == nil || maxAge <= 0 || storeURL(pageURL) != canonicalURL(pageURL) {
		// A signed URL's stored key is redacted, so ?token=A and ?token=B
		// share it: never hand one the other's answer.
		return docRow{}, false
	}
	docs, err := recentDocuments(ctx, db, kind, pageURL, 5)
	if err != nil {
		return docRow{}, false
	}
	want := identityParams(opts)
	delete(want, "url")
	since := tsBefore(maxAge)
	for _, d := range docs {
		if d.At < since {
			break
		}
		if sameStringMap(d.Options, want) {
			return d, true
		}
	}
	return docRow{}, false
}

func sameStringMap(a, b map[string]string) bool {
	norm := func(m map[string]string) map[string]string {
		out := map[string]string{}
		for k, v := range m {
			if v != "" && !optionNoise[k] {
				out[k] = v
			}
		}
		return out
	}
	a, b = norm(a), norm(b)
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

// readBatchManifest returns the items of a manifest written for the same
// endpoint and parameters, keyed by URL; a manifest for another endpoint or
// other --param values is ignored (same reports whether it matched).
func readBatchManifest(p, endpoint string, params map[string]string) (items map[string]batchItem, same bool) {
	out := map[string]batchItem{}
	b, err := os.ReadFile(filepath.Clean(p))
	if err != nil {
		return out, false
	}
	var m batchManifest
	if json.Unmarshal(b, &m) != nil || m.Endpoint != endpoint || !sameStringMap(m.Params, params) {
		return out, false
	}
	for _, it := range m.Items {
		out[firstNonEmpty(it.Key, it.URL)] = it
	}
	return out, true
}

func newBatchCmd(flags *rootFlags) *cobra.Command {
	var flagFile, flagDir, flagReuse string
	var flagParams []string
	var flagConcurrency, flagMaxCredits int
	var flagNoData bool

	cmd := &cobra.Command{
		Use:   "batch <capture|content|analyze> [url...]",
		Short: "Capture, fetch or analyze many URLs with bounded concurrency, resume and a credit cap",
		Long: `Run capture, content or analyze once per URL, --concurrency at a time. URLs
come from the arguments, --file (one per line) or - for stdin; --param adds
the same API parameter to every call (format=pdf, device=ipad,
include_markdown=true...).

capture writes one file per URL into --dir (required) with names like
capturekit-dev_pricing-<hash>_ipad.png; content and analyze print each answer, and
also write <name>.content.json files when --dir is set. With --dir, a
manifest.json records every result, so rerunning the same batch skips URLs
already done. An identical capture or answer stored locally within
--reuse-within is reused for free.

Credits for the URLs that will be called are estimated first; --max-credits
refuses to start above the cap and stops once spend reaches it. A bad key,
rate limit or empty balance stops the batch.`,
		Example: strings.Trim(`
  capturekit-pp-cli batch capture https://capturekit.dev https://capturekit.dev/pricing --dir shots --param device=iphone_14_pro
  capturekit-pp-cli batch analyze --file prospects.txt --dir leads --max-credits 100 --json
  cat urls.txt | capturekit-pp-cli batch content - --param include_markdown=true --no-data`, "\n"),
		Annotations: map[string]string{
			"pp:data-source":  "live",
			"pp:happy-args":   "endpoint=content;url=https://capturekit.dev;--max-credits=1",
			"mcp:read-flags":  "file",
			"mcp:write-flags": "dir",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "batch")
			}
			if len(args) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("batch needs an endpoint (capture, content or analyze) and URLs"))
			}
			kind := strings.ToLower(strings.TrimSpace(args[0]))
			path, ok := batchEndpoints[kind]
			if !ok {
				return usageErr(fmt.Errorf("unknown batch endpoint %q: use capture, content or analyze", args[0]))
			}
			urls, err := readURLInputs(cmd, args[1:], flagFile)
			if err != nil {
				return err
			}
			if len(urls) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("no URLs: pass them after the endpoint, with --file, or - for stdin"))
			}
			if len(urls) > maxBatchInputs {
				return usageErr(fmt.Errorf("%d URLs: batch takes at most %d per run; split the list", len(urls), maxBatchInputs))
			}
			if kind == "capture" && flagDir == "" {
				return usageErr(fmt.Errorf("batch capture needs --dir for the image files"))
			}
			fixed, err := parseParamFlags(flagParams)
			if err != nil {
				return err
			}
			for _, k := range []string{"url", "is_async", "fields", "s3_url"} {
				if _, bad := fixed[k]; bad {
					return usageErr(fmt.Errorf("--param %s is not supported in batch", k))
				}
			}
			if flagConcurrency < 1 || flagConcurrency > 10 {
				return usageErr(fmt.Errorf("--concurrency must be between 1 and 10"))
			}
			if flagMaxCredits < 0 {
				return usageErr(fmt.Errorf("--max-credits must be 0 or more (0 means no cap)"))
			}
			maxAge, err := parseReuseWindow(flagReuse, flags.noCache)
			if err != nil {
				return err
			}
			if cliutil.IsDogfoodEnv() && len(urls) > 1 {
				urls = urls[:1]
			}
			paramsFor := func(u string) map[string]string {
				p := make(map[string]string, len(fixed)+1)
				for k, v := range fixed {
					p[k] = v
				}
				p["url"] = u
				return p
			}
			ctx, cancel := workCtx(cmd, flags)
			defer cancel()
			db := ckStore(ctx)
			view := batchView{Endpoint: path, Inputs: len(urls), Dir: flagDir, Results: make([]batchItem, len(urls))}
			prior := map[string]batchItem{}
			manifestPath := ""
			if flagDir != "" {
				manifestPath = filepath.Join(flagDir, "manifest.json")
				view.Manifest = manifestPath
				var same bool
				prior, same = readBatchManifest(manifestPath, path, identityParams(fixed))
				if !same {
					if _, statErr := os.Stat(manifestPath); statErr == nil {
						warnf(cmd.ErrOrStderr(), "%s was written for another endpoint or --param set; nothing is resumed and it will be replaced", manifestPath)
					}
				}
			}
			fileFor := func(u string) string {
				if flagDir == "" {
					return ""
				}
				if kind == "capture" {
					opts := canonicalCaptureOptions(paramsFor(u))
					return filepath.Join(flagDir, captureFileName(u, opts, extForContent("", captureFormat(opts))))
				}
				return filepath.Join(flagDir, docFileName(u, kind))
			}
			// Plan: resumed (manifest + file), reused (store), or called.
			reusable := func(u string) (any, bool) {
				if kind == "capture" {
					opts := canonicalCaptureOptions(paramsFor(u))
					if r, ok := findReusableCapture(ctx, db, captureOptionsHash(u, opts), maxAge); ok {
						return r, true
					}
					return nil, false
				}
				if d, ok := findReusableDocument(ctx, db, kind, u, paramsFor(u), maxAge); ok {
					return d, true
				}
				return nil, false
			}
			resumed := func(u string) (batchItem, bool) {
				it, ok := prior[urlKey(u)]
				if !ok || !it.OK {
					return it, false
				}
				if it.File != "" {
					if _, err := os.Stat(it.File); err != nil {
						return it, false
					}
				}
				return it, true
			}
			for _, u := range urls {
				if _, ok := resumed(u); ok {
					continue
				}
				if _, ok := reusable(u); ok {
					continue
				}
				view.Estimated++
			}
			if flagMaxCredits > 0 && view.Estimated > flagMaxCredits {
				return usageErr(fmt.Errorf("estimated %d credits (%d URLs at 1 credit, minus resumed and reused ones) is above --max-credits %d; raise the cap or trim the list",
					view.Estimated, len(urls), flagMaxCredits))
			}
			if view.Estimated > 0 {
				// Fail fast on a missing key before any work starts.
				if _, err := flags.newClient(); err != nil {
					return err
				}
			}
			// Built on first use: a capture planned as reusable can age out
			// or lose its file before its turn comes.
			getClient := sync.OnceValues(func() (*client.Client, error) { return flags.newClient() })
			var spentMu sync.Mutex
			spent := 0
			var fatalOnce sync.Once
			var fatal error
			runCtx, stop := context.WithCancel(ctx)
			defer stop()
			work := func(i int, u string) batchItem {
				if it, ok := resumed(u); ok {
					it.Resumed, it.Credits, it.Data = true, 0, nil
					return it
				}
				item := batchItem{URL: storeURL(u), Key: urlKey(u)}
				target := fileFor(u)
				if hit, ok := reusable(u); ok {
					item.OK, item.Reused = true, true
					switch r := hit.(type) {
					case captureRow:
						n, err := copyFile(r.BlobPath, target)
						if err != nil {
							item.OK, item.Error = false, err.Error()
							return item
						}
						item.File, item.Bytes, item.SHA256 = target, n, r.SHA256
						logReuse(runCtx, path, paramsFor(u), "batch", n)
					case docRow:
						if target != "" {
							if err := writeOutputFile(target, r.Body); err != nil {
								item.OK, item.Error = false, err.Error()
								return item
							}
							item.File = target
						}
						if !flagNoData {
							item.Data = r.Body
						}
						logReuse(runCtx, path, paramsFor(u), "batch", int64(len(r.Body)))
					}
					return item
				}
				spentMu.Lock()
				if flagMaxCredits > 0 && spent >= flagMaxCredits {
					spentMu.Unlock()
					item.Skipped, item.Error = true, "skipped: --max-credits reached"
					return item
				}
				spent++
				spentMu.Unlock()
				if runCtx.Err() != nil {
					item.Skipped, item.Error = true, "batch stopped before this URL"
					return item
				}
				c, callErr := getClient()
				if callErr != nil {
					spentMu.Lock()
					spent--
					spentMu.Unlock()
					item.Error = callErr.Error()
					fatalOnce.Do(func() { fatal = callErr; stop() })
					return item
				}
				if kind == "capture" {
					raw, ct, err := ckCaptureBytes(runCtx, c, paramsFor(u), "batch")
					callErr = err
					if err == nil {
						opts := canonicalCaptureOptions(paramsFor(u))
						target = filepath.Join(flagDir, captureFileName(u, opts, extForContent(ct, captureFormat(opts))))
						if werr := writeOutputFile(target, raw); werr != nil {
							item.Credits, item.Error = 1, werr.Error()
							return item
						}
						item.OK, item.Credits, item.File, item.Bytes, item.SHA256 = true, 1, target, int64(len(raw)), sha256Hex(raw)
					}
				} else {
					data, err := ckGetJSON(runCtx, c, path, paramsFor(u), "batch")
					callErr = err
					if err == nil {
						item.OK, item.Credits = true, 1
						if target != "" {
							if werr := writeOutputFile(target, data); werr != nil {
								item.OK, item.Error = false, werr.Error()
								return item
							}
							item.File = target
						}
						if !flagNoData {
							item.Data = data
						}
					}
				}
				if callErr != nil {
					spentMu.Lock()
					spent--
					spentMu.Unlock()
					item.Error = apiErrorText(callErr)
					if isFatalAPIError(callErr) {
						fatalOnce.Do(func() { fatal = callErr; stop() })
					}
				}
				return item
			}
			runPool(flagConcurrency, len(urls), func(i int) { view.Results[i] = work(i, urls[i]) })
			for _, r := range view.Results {
				view.Credits += r.Credits
				switch {
				case r.OK:
					view.Succeeded++
					if r.Reused {
						view.Reused++
					}
					if r.Resumed {
						view.Resumed++
					}
				case r.Skipped:
					view.Skipped++
				default:
					view.Failed++
					view.FetchFailures = append(view.FetchFailures, fetchFailure{Input: r.URL, Error: r.Error})
				}
			}
			if manifestPath != "" {
				// Keep earlier items this run did not touch, so a rerun on a
				// subset does not forget (and later pay again for) the rest.
				items := make([]batchItem, 0, len(prior)+len(view.Results))
				seen := map[string]bool{}
				for _, r := range view.Results {
					r.Data = nil
					r.Resumed = false
					items = append(items, r)
					seen[r.Key] = true
				}
				for _, u := range sortedKeys(prior) {
					if !seen[u] {
						items = append(items, prior[u])
					}
				}
				raw, _ := json.MarshalIndent(batchManifest{Endpoint: path, Params: identityParams(fixed), UpdatedAt: nowTS(), Items: items}, "", "  ")
				if err := writeOutputFile(manifestPath, raw); err != nil {
					warnf(cmd.ErrOrStderr(), "%v", err)
				}
			}
			if view.Failed+view.Skipped > 0 {
				warnf(cmd.ErrOrStderr(), "%d of %d URLs failed and %d were skipped; %d succeeded (%d credits spent)",
					view.Failed, view.Inputs, view.Skipped, view.Succeeded, view.Credits)
			}
			rows := make([]map[string]any, 0, len(view.Results))
			for _, r := range view.Results {
				rows = append(rows, map[string]any{"url": truncate(r.URL, 50), "ok": r.OK, "credits": r.Credits,
					"reused": r.Reused || r.Resumed, "file": r.File, "error": truncate(r.Error, 60)})
			}
			if err := emitResult(cmd, flags, view, rows, ""); err != nil {
				return err
			}
			if fatal != nil {
				return classifyAPIErrorOnly(fatal)
			}
			if view.Succeeded == 0 {
				return apiErr(fmt.Errorf("no URL succeeded"))
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&flagFile, "file", "", "File with one URL per line (# comments allowed)")
	cmd.Flags().StringVar(&flagDir, "dir", "", "Folder for capture files, answer files and manifest.json (required for capture)")
	cmd.Flags().StringArrayVar(&flagParams, "param", nil, "API parameter for every call, name=value (repeatable), e.g. device=ipad")
	cmd.Flags().IntVar(&flagConcurrency, "concurrency", 3, "Calls in flight at once (1-10)")
	cmd.Flags().IntVar(&flagMaxCredits, "max-credits", 0, "Refuse to start, and stop, above this many credits (0 = no cap)")
	cmd.Flags().StringVar(&flagReuse, "reuse-within", "24h", "Reuse an identical local capture or answer this recent (0 always calls)")
	cmd.Flags().BoolVar(&flagNoData, "no-data", false, "Leave content/analyze answers out of the output (status and files only)")
	return cmd
}
