// Copyright 2026 Josselin and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source auto

package cli

import (
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/huntapi/internal/cliutil"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/huntapi/internal/config"
)

// noAuthSetupHint is the message preflight and spend show when no key is set.
const noAuthSetupHint = "no API key set; export HUNTAPI_API_KEY or run 'huntapi-pp-cli auth set-token'"

type preflightItem struct {
	URL           string  `json:"url"`
	Decision      string  `json:"decision"`
	Reason        string  `json:"reason,omitempty"`
	Title         string  `json:"title,omitempty"`
	Channel       string  `json:"channel,omitempty"`
	Duration      float64 `json:"duration,omitempty"`
	Filesize      int64   `json:"filesize,omitempty"`
	FilesizeHuman string  `json:"filesize_human,omitempty"`
	Extractor     string  `json:"extractor,omitempty"`
	JobID         string  `json:"job_id,omitempty"`
	Cached        bool    `json:"cached"`
}

type fetchFailure struct {
	URL   string `json:"url"`
	Error string `json:"error"`
}

type preflightVerdict struct {
	CreditsNeeded    int    `json:"credits_needed"`
	CreditsRemaining *int64 `json:"credits_remaining"`
	Fits             *bool  `json:"fits"`
	RenewalDate      string `json:"renewal_date,omitempty"`
}

type preflightOutput struct {
	Kept          []preflightItem  `json:"kept"`
	Dropped       []preflightItem  `json:"dropped"`
	FetchFailures []fetchFailure   `json:"fetch_failures"`
	Verdict       preflightVerdict `json:"verdict"`
}

const metadataCacheTTL = 7 * 24 * time.Hour

func newNovelPreflightCmd(flags *rootFlags) *cobra.Command {
	var flagMaxDuration, flagMaxSize, flagOut string
	var flagQuality, flagFormat, flagDownloadType string
	var flagRefresh, flagAudio bool
	var flagConcurrency int

	cmd := &cobra.Command{
		Use:   "preflight <file|-|url...>",
		Short: "Check a list of URLs for free and drop unavailable, too long, too big or already downloaded ones before paying",
		Long: `Read one URL per line (a file, or - for stdin; or pass the URLs themselves
as arguments) and check each with the free
metadata endpoint (0 credits; answers are cached locally for 7 days). URLs that
are unavailable, longer than --max-duration, larger than --max-size or already
downloaded are dropped. Already downloaded means a completed job in local
history with the same --audio, --download-type, --quality and --format and no
clip limit, so a URL that 'batch' would download again is kept.
--data-source local uses only cached metadata and skips the balance; live
always asks HuntAPI again. The verdict compares the credits the
kept URLs need with your live balance. --out writes the kept URLs, ready for
'batch'.

Use this command to filter a URL list and check credits before spending them.
Do NOT use it to inspect one URL; use 'media' instead. Do NOT use it to perform
downloads; use 'batch' instead.`,
		Example: `  huntapi-pp-cli preflight urls.txt --max-duration 3600 --out kept.txt --agent
  cat urls.txt | huntapi-pp-cli preflight - --max-size 500MB --json
  huntapi-pp-cli preflight 'https://www.youtube.com/watch?v=Z5YP8kznWZs' 'https://youtu.be/Z5YP8kznWZs' --json`,
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "auto",
			"pp:happy-args":  "url=https://www.youtube.com/watch?v=Z5YP8kznWZs;--max-duration=3600",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "preflight")
			}
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if len(args) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("preflight takes a URL list file, - for stdin, or URLs"))
			}
			maxDur, err := parseSecondsFlag("max-duration", flagMaxDuration)
			if err != nil {
				return err
			}
			maxSize, err := parseSizeFlag("max-size", flagMaxSize)
			if err != nil {
				return err
			}
			if flagConcurrency < 1 || flagConcurrency > 10 {
				return usageErr(fmt.Errorf("--concurrency must be between 1 and 10"))
			}
			var urls []string
			if looksLikeURL(args[0]) {
				urls, err = readURLList("-", strings.NewReader(strings.Join(args, "\n")))
			} else if len(args) == 1 {
				urls, err = readURLList(args[0], cmd.InOrStdin())
			} else {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("pass one URL list file, or URLs starting with http:// or https://"))
			}
			if err != nil {
				return err
			}
			if cliutil.IsDogfoodEnv() && len(urls) > 5 {
				urls = urls[:5]
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx, cancel := jobCtx(cmd, flags)
			defer cancel()
			stderr := &syncWriter{w: cmd.ErrOrStderr()}
			db := openHuntStoreForWrite(ctx, stderr)
			if db != nil {
				defer db.Close()
			}
			noKey := false
			if cfg, lErr := config.Load(flags.configPath); lErr == nil && strings.TrimSpace(cfg.HuntapiApiKey) == "" {
				noKey = true
			}
			opts := downloadOptions{Audio: flagAudio, DownloadType: flagDownloadType, Quality: flagQuality, Format: flagFormat}
			kind, optsKey := opts.kind(), opts.key()
			localOnly := flags.dataSource == "local"
			refresh := flagRefresh || flags.dataSource == "live"
			if localOnly && flagRefresh {
				return usageErr(fmt.Errorf("--refresh and --data-source local contradict each other"))
			}

			items := make([]preflightItem, len(urls))
			failures := make([]*fetchFailure, len(urls))
			sem := make(chan struct{}, flagConcurrency)
			var wg sync.WaitGroup
			// fetched counts metadata requests; authFailed counts the ones the
			// API refused for auth (401/403), so a run where every request was
			// refused fails loudly instead of looking like "nothing kept".
			var authMu sync.Mutex
			fetched, authFailed := 0, 0
			var firstAuthErr error
			for i, u := range urls {
				canon := canonicalMediaURL(u)
				item := preflightItem{URL: u}
				if prior, ok, _ := findReusableJob(ctx, db, canon, kind, optsKey); ok && prior.Status == "CompletedJob" {
					item.Decision, item.Reason, item.JobID, item.Title = "dropped", "already_downloaded", prior.ID, prior.Title
					items[i] = item
					continue
				}
				if !refresh {
					if m, ok, _ := getHuntMetadata(ctx, db, canon); ok {
						if t, perr := time.Parse(time.RFC3339, m.FetchedAt); localOnly || (perr == nil && time.Since(t) < metadataCacheTTL) {
							items[i] = judgePreflight(item, m, true, maxDur, maxSize)
							continue
						}
					}
				}
				if localOnly {
					items[i] = preflightItem{URL: u, Decision: "unknown", Reason: "not_cached"}
					failures[i] = &fetchFailure{URL: u, Error: "no cached metadata (--data-source local)"}
					continue
				}
				fetched++
				wg.Add(1)
				go func(i int, u string, item preflightItem) {
					defer wg.Done()
					sem <- struct{}{}
					defer func() { <-sem }()
					m, ferr := fetchMetadata(ctx, c, u)
					if ferr != nil {
						if isAPIRefusal(ferr) {
							m = huntMetadata{Query: u, CanonicalURL: canonicalMediaURL(u), Available: false, Error: apiErrorText(ferr)}
							if uErr := upsertHuntMetadata(ctx, db, m); uErr != nil {
								warnf(stderr, "%v", uErr)
							}
						} else {
							if st := httpStatusOf(ferr); st == 401 || st == 403 {
								authMu.Lock()
								authFailed++
								if firstAuthErr == nil {
									firstAuthErr = ferr
								}
								authMu.Unlock()
							}
							failures[i] = &fetchFailure{URL: u, Error: apiErrorText(ferr)}
							items[i] = preflightItem{URL: u, Decision: "unknown", Reason: "fetch_failed"}
							return
						}
					}
					if ferr == nil {
						if uErr := upsertHuntMetadata(ctx, db, m); uErr != nil {
							warnf(stderr, "%v", uErr)
						}
					}
					items[i] = judgePreflight(item, m, false, maxDur, maxSize)
				}(i, u, item)
			}
			wg.Wait()
			if fetched > 0 && authFailed == fetched {
				if noKey {
					return authErr(fmt.Errorf("preflight could not check any URL: %s", noAuthSetupHint))
				}
				return classifyAPIErrorOnly(fmt.Errorf("preflight could not check any URL: %w", firstAuthErr))
			}

			out := preflightOutput{Kept: make([]preflightItem, 0), Dropped: make([]preflightItem, 0), FetchFailures: make([]fetchFailure, 0)}
			for i, it := range items {
				switch it.Decision {
				case "kept":
					out.Kept = append(out.Kept, it)
				case "dropped":
					out.Dropped = append(out.Dropped, it)
				}
				if failures[i] != nil {
					out.FetchFailures = append(out.FetchFailures, *failures[i])
				}
			}
			out.Verdict.CreditsNeeded = len(out.Kept)
			if localOnly {
				warnf(stderr, "--data-source local: credit balance not checked")
			} else if noKey {
				warnf(stderr, "could not read the credit balance: %s", noAuthSetupHint)
			} else if usage, uErr := fetchUsage(ctx, c, db); uErr == nil {
				rem := usage.Remaining
				fits := rem >= int64(len(out.Kept))
				out.Verdict.CreditsRemaining, out.Verdict.Fits, out.Verdict.RenewalDate = &rem, &fits, usage.RenewalDate
			} else {
				warnf(stderr, "could not read the credit balance: %s", apiErrorText(uErr))
			}

			if flagOut != "" {
				var b strings.Builder
				for _, it := range out.Kept {
					b.WriteString(it.URL + "\n")
				}
				if err := os.WriteFile(flagOut, []byte(b.String()), 0o600); err != nil {
					return fmt.Errorf("writing %s: %w", flagOut, err)
				}
			}

			if wantsHumanTable(cmd.OutOrStdout(), flags) {
				line := fmt.Sprintf("%d kept, %d dropped, %d unchecked; %d credits needed", len(out.Kept), len(out.Dropped), len(out.FetchFailures), out.Verdict.CreditsNeeded)
				if out.Verdict.CreditsRemaining != nil {
					line += fmt.Sprintf(", %d remaining", *out.Verdict.CreditsRemaining)
					if !*out.Verdict.Fits {
						line += " (not enough credits)"
					}
				}
				fmt.Fprintln(stderr, line)
			}
			rows := make([]map[string]any, 0, len(items))
			for _, it := range items {
				rows = append(rows, toRow(it, "decision", "reason", "title", "duration", "filesize_human", "url"))
			}
			return emitResult(cmd, flags, out, rows, "no URLs in the list")
		},
	}
	cmd.Flags().StringVar(&flagMaxDuration, "max-duration", "", "Drop media longer than this: seconds (3600) or a duration (1h)")
	cmd.Flags().StringVar(&flagMaxSize, "max-size", "", "Drop media larger than this: bytes or a size such as 500MB or 2GB")
	cmd.Flags().StringVar(&flagOut, "out", "", "Write the kept URLs, one per line, to this file (input for 'batch')")
	cmd.Flags().BoolVar(&flagRefresh, "refresh", false, "Ignore cached metadata and ask HuntAPI again (still free)")
	cmd.Flags().BoolVar(&flagAudio, "audio", false, "Check 'already downloaded' against audio downloads instead of video")
	cmd.Flags().StringVar(&flagQuality, "quality", "", "Quality the next batch will use, for the 'already downloaded' check (best by default)")
	cmd.Flags().StringVar(&flagFormat, "format", "", "Format the next batch will use, for the 'already downloaded' check (mp4, or mp3 with --audio)")
	cmd.Flags().StringVar(&flagDownloadType, "download-type", "", "Download type the next batch will use: audio_video, audio or video")
	cmd.Flags().IntVar(&flagConcurrency, "concurrency", 4, "How many metadata requests run at the same time (1-10)")
	return cmd
}

func judgePreflight(item preflightItem, m huntMetadata, cached bool, maxDur float64, maxSize int64) preflightItem {
	item.Cached = cached
	item.Title, item.Channel, item.Duration = m.Title, m.Channel, m.Duration
	item.Filesize, item.FilesizeHuman, item.Extractor = m.Filesize, firstNonEmpty(m.FilesizeHuman, humanBytes(m.Filesize)), m.Extractor
	switch {
	case !m.Available:
		item.Decision, item.Reason = "dropped", "unavailable: "+firstNonEmpty(m.Error, "no metadata")
	case maxDur > 0 && m.Duration > maxDur:
		item.Decision, item.Reason = "dropped", fmt.Sprintf("too_long: %.0fs > %.0fs", m.Duration, maxDur)
	case maxSize > 0 && m.Filesize > maxSize:
		item.Decision, item.Reason = "dropped", fmt.Sprintf("too_big: %s > %s", humanBytes(m.Filesize), humanBytes(maxSize))
	default:
		item.Decision = "kept"
	}
	return item
}
