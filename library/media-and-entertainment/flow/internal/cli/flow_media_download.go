// Copyright 2026 github-actionsbot and contributors. Licensed under Apache-2.0. See LICENSE.

// pp:data-source live

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/flow/internal/client"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/flow/internal/cliutil"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/flow/internal/flowrpc"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/flow/internal/store"

	"github.com/spf13/cobra"
)

// `media download` saves finished Flow media to disk. Every item gets a
// fresh signed URL from as29s (the bare [workflow_id] form, which carries the
// original mp4), then a plain GET with no cookies at all: the signed
// flow-content.google URLs carry their own authorization. Only https URLs on
// Flow's media host are fetched. Files land at
// <out>/<project>/<workflow_id>.<ext>, written through a temp file and a
// rename, and a file already on disk with the expected size is skipped, so a
// re-run resumes where the last one stopped.

const (
	// defaultDownloadItemTimeout bounds one item when root --timeout is not set.
	defaultDownloadItemTimeout = 15 * time.Minute
	// downloadSizeSlack is allowed above a known size before the item fails.
	downloadSizeSlack = 1 << 20
	// downloadUnknownSizeCap caps an item whose size Flow did not report.
	downloadUnknownSizeCap = 4 << 30
	// downloadHeaderTimeout bounds the wait for the media host's headers.
	downloadHeaderTimeout = 60 * time.Second
)

// mediaTarget is one item the download plans to fetch.
type mediaTarget struct {
	WorkflowID string
	ProjectID  string
	Kind       string
	Status     string
	SizeBytes  int64
	Archived   bool
}

// mediaDownloadItem is the per-item result.
type mediaDownloadItem struct {
	WorkflowID string `json:"workflow_id"`
	ProjectID  string `json:"project_id,omitempty"`
	Kind       string `json:"kind,omitempty"`
	Result     string `json:"result"` // downloaded, skipped or failed
	Path       string `json:"path,omitempty"`
	Bytes      int64  `json:"bytes,omitempty"`
	Reason     string `json:"reason,omitempty"`
}

type mediaFetchFailure struct {
	ID    string `json:"id"`
	Error string `json:"error"`
}

type mediaDownloadView struct {
	Out           string              `json:"out"`
	Source        string              `json:"source"`
	Requested     int                 `json:"requested"`
	Downloaded    int                 `json:"downloaded"`
	Skipped       int                 `json:"skipped"`
	Failed        int                 `json:"failed"`
	Bytes         int64               `json:"bytes"`
	Items         []mediaDownloadItem `json:"items"`
	FetchFailures []mediaFetchFailure `json:"fetch_failures"`
	Note          string              `json:"note,omitempty"`
}

func newFlowMediaDownloadCmd(flags *rootFlags) *cobra.Command {
	var project string
	var all bool
	var out string
	var limit int
	var kind string
	var dbPath string

	cmd := &cobra.Command{
		Use:   "download [workflow_id...]",
		Short: "Download finished images and videos to disk (bulk, resumable)",
		Long: `Download finished Flow media to <out>/<project>/<workflow_id>.<mp4|jpg|png>.

Pick the items with workflow ids as arguments, --project (every finished item
of one project, listed live), or --all (every finished item in the local store
across projects; run 'sync' first). Each item gets a fresh signed URL, so
expired links are not a problem. Files already on disk with the expected size
are skipped, so re-running resumes an interrupted download. Videos must start
with an MP4 'ftyp' box or the item fails. Trashed media is never downloaded.`,
		Example: strings.Trim(`
  flow-pp-cli media download --all --out ./flow
  flow-pp-cli media download --project 3f2a9c1e-5b7d-4e8f-a012-6c4d8e9f0b21 --kind video --out ./clips
  flow-pp-cli media download 7c1e2d3f-4a5b-4c6d-8e7f-9a0b1c2d3e4f --out ./clips --json`, "\n"),
		// No mcp:local-write: this writes files at a caller-chosen path, so
		// MCP hosts must prompt and read-only MCP mode must not expose it.
		Annotations: map[string]string{
			"pp:data-source": "live",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "media download")
			}
			sources := 0
			if len(args) > 0 {
				sources++
			}
			if project != "" {
				sources++
			}
			if all {
				sources++
			}
			if sources != 1 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("give exactly one of: workflow ids as arguments, --project <uuid>, or --all"))
			}
			if kind != "" && kind != "image" && kind != "video" {
				return usageErr(fmt.Errorf("--kind must be image or video, got %q", kind))
			}
			if limit < 0 {
				return usageErr(fmt.Errorf("--limit must be 0 (no limit) or positive"))
			}
			for _, a := range args {
				if !flowrpc.IsUUID(a) {
					return usageErr(fmt.Errorf("workflow id %q is not a Flow id (expected a UUID)", a))
				}
			}
			if project != "" && !flowrpc.IsUUID(project) {
				return usageErr(fmt.Errorf("--project %q is not a Flow project id (expected a UUID)", project))
			}
			if out == "" {
				out = "."
			}

			if dbPath != "" {
				setFlowRecorderDBPath(dbPath)
				defer setFlowRecorderDBPath("")
			}
			view := mediaDownloadView{Out: out, Items: make([]mediaDownloadItem, 0), FetchFailures: make([]mediaFetchFailure, 0)}
			var targets []mediaTarget
			var c *client.Client
			switch {
			case all:
				view.Source = "local store"
				if dbPath == "" {
					dbPath = defaultDBPath("flow-pp-cli")
				}
				if _, statErr := os.Stat(dbPath); os.IsNotExist(statErr) {
					fmt.Fprintf(cmd.ErrOrStderr(), "no local mirror at %s\nrun: flow-pp-cli sync --db %s\n", dbPath, dbPath)
					view.Note = "no local store yet; run 'flow-pp-cli sync' to mirror projects and media first"
					return printMediaDownload(cmd, flags, view)
				}
				var err error
				targets, err = loadFinishedMediaTargets(cmd.Context(), dbPath)
				if err != nil {
					return err
				}
			case project != "":
				view.Source = "live project listing"
				var err error
				c, err = flags.newClient()
				if err != nil {
					return err
				}
				c.NoCache = true
				var listing []flowrpc.Media
				if err := flowRPC(cmd.Context(), c, "Zzl0ze", map[string]string{"project_id": project}, &listing); err != nil {
					return classifyAPIError(cmd.OutOrStdout(), err, flags)
				}
				for _, m := range listing {
					if t, ok := finishedTarget(m); ok {
						targets = append(targets, t)
					}
				}
			default:
				view.Source = "arguments"
				// as29s does not carry the trash flag; the last listing in the
				// local store does.
				trashed := storedArchivedIDs(cmd.Context(), firstNonEmpty(dbPath, defaultDBPath("flow-pp-cli")), args)
				for _, a := range args {
					targets = append(targets, mediaTarget{WorkflowID: a, Archived: trashed[a]})
				}
			}
			targets = filterMediaTargets(targets, kind, limit)
			view.Requested = len(targets)
			if len(targets) == 0 {
				if view.Note == "" {
					view.Note = "no finished media matched; trashed and unfinished items are skipped"
				}
				return printMediaDownload(cmd, flags, view)
			}
			if cliutil.IsVerifyEnv() {
				// Verify mocks the API; never dial the media host or write files.
				for _, t := range targets {
					view.Items = append(view.Items, mediaDownloadItem{WorkflowID: t.WorkflowID, ProjectID: t.ProjectID, Kind: t.Kind, Result: "skipped", Reason: "verify environment: download not performed"})
					view.Skipped++
				}
				return printMediaDownload(cmd, flags, view)
			}
			if c == nil {
				var err error
				c, err = flags.newClient()
				if err != nil {
					return err
				}
				c.NoCache = true
			}
			perItem := defaultDownloadItemTimeout
			if flags.timeoutExplicit && flags.timeout > 0 {
				perItem = flags.timeout
			}
			dl := &mediaDownloader{
				out:     out,
				http:    newMediaDownloadClient(),
				timeout: perItem,
				status:  func(ctx context.Context, id string) (flowrpc.Media, error) { return fetchMediaStatus(ctx, c, id) },
			}
			var stopErr, firstStopErr error
			for i, t := range targets {
				if stopErr != nil {
					item := mediaDownloadItem{WorkflowID: t.WorkflowID, ProjectID: t.ProjectID, Kind: t.Kind, Result: "failed", Reason: "not attempted: " + stopErr.Error()}
					view.Items = append(view.Items, item)
					continue
				}
				item, err := dl.download(cmd.Context(), t)
				view.Items = append(view.Items, item)
				if err != nil && isRunStoppingError(err) {
					firstStopErr = err
					stopErr = fmt.Errorf("stopped after item %d: %v", i+1, flowFirstLine(err.Error()))
				}
				if !wantsMachineOutput(flags) && humanFriendly {
					fmt.Fprintf(cmd.ErrOrStderr(), "[%d/%d] %s %s %s\n", i+1, len(targets), item.Result, sanitizeTerm(item.WorkflowID), sanitizeTerm(item.Reason))
				}
			}
			for _, it := range view.Items {
				switch it.Result {
				case "downloaded":
					view.Downloaded++
					view.Bytes += it.Bytes
				case "skipped":
					view.Skipped++
				default:
					view.Failed++
					view.FetchFailures = append(view.FetchFailures, mediaFetchFailure{ID: it.WorkflowID, Error: it.Reason})
				}
			}
			if view.Failed > 0 {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: %d of %d downloads failed; %d downloaded, %d already on disk\n", view.Failed, view.Requested, view.Downloaded, view.Skipped)
			}
			if err := printMediaDownload(cmd, flags, view); err != nil {
				return err
			}
			if firstStopErr != nil {
				// The original error keeps its type, so the exit code is the
				// typed one (auth, rate limit), not a generic API error.
				return classifyAPIErrorOnly(firstStopErr)
			}
			if view.Failed > 0 && view.Downloaded+view.Skipped == 0 {
				return apiErr(fmt.Errorf("all %d downloads failed", view.Failed))
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&project, "project", "", "Download every finished item of this project (UUID), listed live")
	cmd.Flags().BoolVar(&all, "all", false, "Download every finished item in the local store, across projects (run 'sync' first)")
	cmd.Flags().StringVar(&out, "out", ".", "Directory to save into; files go to <out>/<project>/<workflow_id>.<ext>")
	cmd.Flags().IntVar(&limit, "limit", 0, "Download at most this many items (0 = no limit)")
	cmd.Flags().StringVar(&kind, "kind", "", "Only this kind: image or video")
	cmd.Flags().StringVar(&dbPath, "db", "", "SQLite database path for --all (default: the CLI's local store)")
	return cmd
}

func init() {
	registerNovelCommand(func(root *cobra.Command, flags *rootFlags) {
		mediaCmd, _, err := root.Find([]string{"media"})
		if err == nil && mediaCmd != nil && mediaCmd != root {
			addNovelCommandIfAbsent(mediaCmd, newFlowMediaDownloadCmd(flags))
		}
	})
}

func printMediaDownload(cmd *cobra.Command, flags *rootFlags, view mediaDownloadView) error {
	if !wantsHumanTable(cmd.OutOrStdout(), flags) {
		return printJSONFiltered(cmd.OutOrStdout(), view, flags)
	}
	w := cmd.OutOrStdout()
	if view.Requested == 0 {
		fmt.Fprintln(w, "Nothing to download.")
		if view.Note != "" {
			fmt.Fprintln(w, sanitizeTerm(view.Note))
		}
		return nil
	}
	for _, it := range view.Items {
		switch it.Result {
		case "failed":
			fmt.Fprintf(w, "failed      %s  %s\n", sanitizeTerm(it.WorkflowID), sanitizeTerm(it.Reason))
		case "skipped":
			fmt.Fprintf(w, "skipped     %s  %s\n", sanitizeTerm(it.WorkflowID), sanitizeTerm(firstNonEmpty(it.Path, it.Reason)))
		default:
			fmt.Fprintf(w, "downloaded  %s  %s (%d bytes)\n", sanitizeTerm(it.WorkflowID), sanitizeTerm(it.Path), it.Bytes)
		}
	}
	fmt.Fprintf(w, "\n%d downloaded, %d skipped, %d failed into %s\n", view.Downloaded, view.Skipped, view.Failed, sanitizeTerm(view.Out))
	return nil
}

// finishedTarget keeps listing entries that can be downloaded: not trashed,
// and done (videos) or carrying no status at all (image records have none).
func finishedTarget(m flowrpc.Media) (mediaTarget, bool) {
	if isArchived(m) || !mediaFinished(m) {
		return mediaTarget{}, false
	}
	id := mediaKey(m)
	if !flowrpc.IsUUID(id) {
		return mediaTarget{}, false
	}
	return mediaTarget{WorkflowID: id, ProjectID: m.ProjectID, Kind: m.Kind, Status: m.Status, SizeBytes: m.SizeBytes}, true
}

func filterMediaTargets(in []mediaTarget, kind string, limit int) []mediaTarget {
	out := make([]mediaTarget, 0, len(in))
	seen := map[string]bool{}
	for _, t := range in {
		if seen[t.WorkflowID] {
			continue
		}
		if kind != "" && t.Kind != "" && t.Kind != kind {
			continue
		}
		seen[t.WorkflowID] = true
		out = append(out, t)
		if limit > 0 && len(out) >= limit {
			break
		}
	}
	return out
}

// loadFinishedMediaTargets reads every finished, untrashed media row of the
// local store, newest first.
func loadFinishedMediaTargets(ctx context.Context, dbPath string) ([]mediaTarget, error) {
	s, err := store.OpenReadOnlyContext(ctx, dbPath)
	if err != nil {
		return nil, fmt.Errorf("opening local store %s: %w", dbPath, err)
	}
	defer s.Close()
	rows, err := s.DB().QueryContext(ctx, `SELECT data FROM media ORDER BY created_at DESC, id`)
	if err != nil {
		return nil, fmt.Errorf("reading media from %s: %w", dbPath, err)
	}
	var raws [][]byte
	for rows.Next() {
		var b []byte
		if err := rows.Scan(&b); err != nil {
			_ = rows.Close()
			return nil, err
		}
		raws = append(raws, b)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	_ = rows.Close()
	out := make([]mediaTarget, 0, len(raws))
	for _, b := range raws {
		var m flowrpc.Media
		if json.Unmarshal(b, &m) != nil {
			continue
		}
		if t, ok := finishedTarget(m); ok {
			out = append(out, t)
		}
	}
	return out, nil
}

// mediaFinished reports a record that can be downloaded: a done video, or
// an image record (which carries no status).
func mediaFinished(m flowrpc.Media) bool {
	return m.Status == "done" || (m.Kind == "image" && m.Status == "")
}

// storedArchivedIDs returns which of ids the local store last saw as trashed.
func storedArchivedIDs(ctx context.Context, dbPath string, ids []string) map[string]bool {
	out := map[string]bool{}
	if _, err := os.Stat(dbPath); err != nil {
		return out
	}
	s, err := store.OpenReadOnlyContext(ctx, dbPath)
	if err != nil {
		return out
	}
	defer s.Close()
	want := map[string]bool{}
	for _, id := range ids {
		want[id] = true
	}
	media, err := loadLocalMedia(s, mediaFilter{})
	if err != nil {
		return out
	}
	for _, m := range media {
		if isArchived(m) && (want[m.ID] || want[m.WorkflowID]) {
			out[mediaKey(m)], out[m.ID] = true, true
		}
	}
	return out
}

func fetchMediaStatus(ctx context.Context, c *client.Client, id string) (flowrpc.Media, error) {
	var m flowrpc.Media
	err := flowRPC(ctx, c, "as29s", map[string]string{"workflow_id": id}, &m)
	return m, err
}

// isRunStoppingError reports errors that make every following item fail the
// same way: a signed-out session or Flow throttling the account.
func isRunStoppingError(err error) bool {
	if isRateLimited(err) {
		return true
	}
	var ae *client.APIError
	return errors.As(err, &ae) && (ae.StatusCode == http.StatusUnauthorized || ae.StatusCode == http.StatusForbidden)
}

type mediaDownloader struct {
	out     string
	http    *http.Client
	timeout time.Duration // per item, status call and transfer together
	status  func(ctx context.Context, workflowID string) (flowrpc.Media, error)
}

// mediaURLAllowed is the download allowlist: https on flow-content.google
// under /video/ or /image/, or a googleusercontent.com poster. A variable
// so tests can point it at a local server.
var mediaURLAllowed = func(u *url.URL) bool {
	return flowrpc.MediaURLKind(u.String()) != "" || flowrpc.IsPosterURL(u.String())
}

// newMediaDownloadClient is a cookie-less client on a plain transport clone
// with a response-header timeout; redirects must stay on the allowlist.
func newMediaDownloadClient() *http.Client {
	var tr *http.Transport
	if dt, ok := http.DefaultTransport.(*http.Transport); ok {
		tr = dt.Clone()
	} else {
		tr = &http.Transport{Proxy: http.ProxyFromEnvironment}
	}
	tr.ResponseHeaderTimeout = downloadHeaderTimeout
	return &http.Client{
		Transport: tr,
		Jar:       nil,
		CheckRedirect: func(r *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return errors.New("too many redirects")
			}
			if !mediaURLAllowed(r.URL) {
				return fmt.Errorf("refusing redirect to %s", r.URL.Hostname())
			}
			r.Header.Del("Cookie")
			return nil
		},
	}
}

// downloadCause is a transport error with any URL (a signed bearer link)
// left out: the underlying cause only.
func downloadCause(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		return ue.Err
	}
	return err
}

var mediaExts = []string{"mp4", "jpg", "png", "webp", "gif"}

// existingMediaFile returns a file for this item already on disk with the
// given size (any known extension), or "".
func existingMediaFile(dir, id string, size int64) string {
	if size <= 0 {
		return ""
	}
	for _, ext := range mediaExts {
		p := filepath.Join(dir, id+"."+ext)
		if st, err := os.Stat(p); err == nil && st.Mode().IsRegular() && st.Size() == size {
			return p
		}
	}
	return ""
}

// mediaProjectDir is <out>/<project>. The project id comes from Flow, so
// only a real UUID is used as a path segment.
func mediaProjectDir(out, project string) string {
	if !flowrpc.IsUUID(project) {
		project = "unknown-project"
	}
	return filepath.Join(out, project)
}

// insideDir reports whether path stays under dir.
func insideDir(dir, path string) bool {
	rel, err := filepath.Rel(dir, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

// download fetches one item. A non-nil error is also recorded in the item;
// it is returned so the caller can stop the run on auth or throttling.
func (d *mediaDownloader) download(parent context.Context, t mediaTarget) (mediaDownloadItem, error) {
	item := mediaDownloadItem{WorkflowID: t.WorkflowID, ProjectID: t.ProjectID, Kind: t.Kind}
	ctx := parent
	if d.timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(parent, d.timeout)
		defer cancel()
	}
	fail := func(err error) (mediaDownloadItem, error) {
		item.Result = "failed"
		item.Reason = flowFirstLine(err.Error())
		return item, err
	}
	// Resume without any network call when the listing told us the size.
	if t.Archived {
		return fail(fmt.Errorf("media is in the trash; restore it first"))
	}
	if p := existingMediaFile(mediaProjectDir(d.out, t.ProjectID), t.WorkflowID, t.SizeBytes); p != "" && t.ProjectID != "" {
		item.Result, item.Path, item.Bytes, item.Reason = "skipped", p, t.SizeBytes, "already on disk"
		return item, nil
	}
	m, err := d.status(ctx, t.WorkflowID)
	if err != nil {
		return fail(err)
	}
	item.ProjectID = firstNonEmpty(m.ProjectID, t.ProjectID)
	item.Kind = firstNonEmpty(m.Kind, t.Kind)
	if isArchived(m) {
		return fail(fmt.Errorf("media is in the trash; restore it first"))
	}
	if m.Status != "" && m.Status != "done" {
		return fail(fmt.Errorf("not finished (status %s)", m.Status))
	}
	src := m.ImageURL
	if item.Kind == "video" {
		src = m.VideoURL
	}
	if src == "" {
		src = firstNonEmpty(m.VideoURL, m.ImageURL)
	}
	if src == "" {
		return fail(fmt.Errorf("flow returned no download URL for this item"))
	}
	dir := mediaProjectDir(d.out, item.ProjectID)
	if p := existingMediaFile(dir, t.WorkflowID, m.SizeBytes); p != "" {
		item.Result, item.Path, item.Bytes, item.Reason = "skipped", p, m.SizeBytes, "already on disk"
		return item, nil
	}
	size := m.SizeBytes
	if size <= 0 {
		size = t.SizeBytes
	}
	limit := int64(downloadUnknownSizeCap)
	if size > 0 {
		limit = size + downloadSizeSlack
	}
	path, n, skipped, err := d.fetch(ctx, src, dir, t.WorkflowID, item.Kind, limit)
	if err != nil {
		return fail(err)
	}
	item.Path, item.Bytes = path, n
	if skipped {
		item.Result, item.Reason = "skipped", "already on disk"
	} else {
		item.Result = "downloaded"
	}
	return item, nil
}

// fetch GETs src and writes it to dir/<id>.<ext>. It returns skipped=true
// when a file of the announced Content-Length is already there. Errors name
// the media host and the cause, never the signed URL.
func (d *mediaDownloader) fetch(ctx context.Context, src, dir, id, kind string, limit int64) (string, int64, bool, error) {
	u, err := url.Parse(src)
	if err != nil || !mediaURLAllowed(u) {
		host := ""
		if u != nil {
			host = u.Hostname()
		}
		return "", 0, false, fmt.Errorf("refusing download URL on host %q: not an https Flow media URL", host)
	}
	host := u.Hostname()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, src, nil)
	if err != nil {
		return "", 0, false, fmt.Errorf("building the request for %s: %v", host, downloadCause(err))
	}
	hc := *d.http
	hc.Jar = nil // signed media URLs need no cookies; never send any
	resp, err := hc.Do(req)
	if err != nil {
		return "", 0, false, fmt.Errorf("downloading from %s: %v", host, downloadCause(err))
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		hint := ""
		if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusGone {
			hint = " (signed URL refused; re-run to mint a fresh one)"
		}
		return "", 0, false, fmt.Errorf("download from %s answered HTTP %d%s", host, resp.StatusCode, hint)
	}
	if resp.ContentLength > limit {
		return "", 0, false, fmt.Errorf("download from %s announces %d bytes, more than the %d-byte cap", host, resp.ContentLength, limit)
	}
	if p := existingMediaFile(dir, id, resp.ContentLength); p != "" {
		return p, resp.ContentLength, true, nil
	}
	head := make([]byte, 512)
	nHead, err := io.ReadFull(resp.Body, head)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return "", 0, false, fmt.Errorf("reading download from %s: %v", host, downloadCause(err))
	}
	head = head[:nHead]
	ext := mediaExtension(head, resp.Header.Get("Content-Type"))
	if kind == "video" && !hasFtypBox(head) {
		return "", 0, false, fmt.Errorf("not an MP4: no 'ftyp' box at bytes 4-8 (content-type %q)", resp.Header.Get("Content-Type"))
	}
	if ext == "" {
		return "", 0, false, fmt.Errorf("unrecognized media type (content-type %q)", resp.Header.Get("Content-Type"))
	}
	final := filepath.Join(dir, id+"."+ext)
	if !insideDir(d.out, final) {
		return "", 0, false, fmt.Errorf("refusing to write outside %s", d.out)
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return "", 0, false, err
	}
	tmp, err := os.CreateTemp(dir, "."+id+".part-*")
	if err != nil {
		return "", 0, false, err
	}
	tmpName := tmp.Name()
	cleanup := func() { _ = tmp.Close(); _ = os.Remove(tmpName) }
	n, err := io.Copy(tmp, io.LimitReader(io.MultiReader(bytes.NewReader(head), resp.Body), limit+1))
	if err != nil {
		cleanup()
		return "", 0, false, fmt.Errorf("download from %s interrupted after %d bytes: %v", host, n, downloadCause(err))
	}
	if n > limit {
		cleanup()
		return "", 0, false, fmt.Errorf("download from %s is larger than the %d-byte cap", host, limit)
	}
	if resp.ContentLength > 0 && n != resp.ContentLength {
		cleanup()
		return "", 0, false, fmt.Errorf("download truncated: got %d of %d bytes", n, resp.ContentLength)
	}
	if err := tmp.Chmod(0o644); err != nil {
		cleanup()
		return "", 0, false, err
	}
	if err := tmp.Sync(); err != nil {
		cleanup()
		return "", 0, false, err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return "", 0, false, err
	}
	if err := os.Rename(tmpName, final); err != nil {
		_ = os.Remove(tmpName)
		return "", 0, false, err
	}
	return final, n, false, nil
}

// hasFtypBox reports an ISO-BMFF (MP4) file: "ftyp" at bytes 4-8.
func hasFtypBox(head []byte) bool {
	return len(head) >= 8 && string(head[4:8]) == "ftyp"
}

// mediaExtension picks the file extension from magic bytes, falling back to
// the Content-Type header.
func mediaExtension(head []byte, contentType string) string {
	switch {
	case hasFtypBox(head):
		return "mp4"
	case len(head) >= 3 && head[0] == 0xFF && head[1] == 0xD8 && head[2] == 0xFF:
		return "jpg"
	case len(head) >= 8 && bytes.Equal(head[:8], []byte("\x89PNG\r\n\x1a\n")):
		return "png"
	case len(head) >= 12 && string(head[:4]) == "RIFF" && string(head[8:12]) == "WEBP":
		return "webp"
	case len(head) >= 6 && (string(head[:6]) == "GIF87a" || string(head[:6]) == "GIF89a"):
		return "gif"
	}
	ct := strings.ToLower(strings.TrimSpace(strings.SplitN(contentType, ";", 2)[0]))
	switch ct {
	case "video/mp4":
		return "mp4"
	case "image/jpeg", "image/jpg":
		return "jpg"
	case "image/png":
		return "png"
	case "image/webp":
		return "webp"
	case "image/gif":
		return "gif"
	}
	return ""
}

func flowFirstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}
