// Copyright 2026 Josselin and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

// Shared HuntAPI workflow pieces for the novel commands: URL canonicalization,
// submit, job polling, file save, and the client hook that records every
// download, job, metadata and usage response into the local store.

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/huntapi/internal/client"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/huntapi/internal/cliutil"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/huntapi/internal/store"
)

// Terminal job statuses, as documented by the official SDKs.
var huntTerminalStatuses = map[string]bool{
	"CompletedJob": true,
	"Error":        true,
	"NotFound":     true,
	"BadRequest":   true,
}

func isTerminalStatus(s string) bool { return huntTerminalStatuses[s] }

// ---------------------------------------------------------------------------
// URL canonicalization

var trackingParams = map[string]bool{
	"si": true, "feature": true, "fbclid": true, "gclid": true, "igsh": true, "igshid": true,
	"ref": true, "ref_src": true, "ref_url": true, "s": true, "share": true, "share_id": true,
	"is_from_webapp": true, "sender_device": true, "pp": true, "app": true,
}

var youtubeIDRe = regexp.MustCompile(`^[A-Za-z0-9_-]{6,}$`)

// canonicalMediaURL normalizes a media URL so the same video submitted as
// youtu.be/ID, youtube.com/shorts/ID or watch?v=ID&si=... maps to one key.
// Unparseable input is returned trimmed, so it still works as a key.
func canonicalMediaURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		if !strings.Contains(raw, "://") {
			if u2, err2 := url.Parse("https://" + raw); err2 == nil && u2.Host != "" && strings.Contains(u2.Host, ".") {
				u = u2
			} else {
				return raw
			}
		} else {
			return raw
		}
	}
	host := strings.ToLower(u.Hostname())
	for _, p := range []string{"www.", "m.", "mobile.", "music."} {
		host = strings.TrimPrefix(host, p)
	}
	segs := strings.Split(strings.Trim(u.Path, "/"), "/")
	switch host {
	case "youtu.be":
		if len(segs) > 0 && youtubeIDRe.MatchString(segs[0]) {
			return "https://youtube.com/watch?v=" + segs[0]
		}
	case "youtube.com":
		if v := u.Query().Get("v"); v != "" {
			return "https://youtube.com/watch?v=" + v
		}
		if len(segs) >= 2 && (segs[0] == "shorts" || segs[0] == "live" || segs[0] == "embed" || segs[0] == "v") && youtubeIDRe.MatchString(segs[1]) {
			return "https://youtube.com/watch?v=" + segs[1]
		}
	case "twitter.com":
		host = "x.com"
	}
	q := u.Query()
	for k := range q {
		lk := strings.ToLower(k)
		if strings.HasPrefix(lk, "utm_") || trackingParams[lk] {
			q.Del(k)
		}
	}
	p := strings.TrimSuffix(u.EscapedPath(), "/")
	out := "https://" + host + p
	if enc := q.Encode(); enc != "" {
		out += "?" + enc
	}
	return out
}

// readURLList reads one URL per line from a file path or "-" for stdin.
// Blank lines and lines starting with # are skipped; duplicates (by
// canonical URL) keep their first occurrence.
func readURLList(src string, stdin io.Reader) ([]string, error) {
	var r io.Reader
	if src == "-" {
		r = stdin
	} else {
		// The MCP server runs commands as its own account, so a tool call
		// must not choose a local file to read. MCP callers pass URLs.
		if cliutil.IsMCPChildEnv() {
			return nil, usageErr(fmt.Errorf("reading a local URL list is not available through MCP; pass the URLs themselves as arguments"))
		}
		f, err := os.Open(filepath.Clean(src))
		if err != nil {
			return nil, usageErr(fmt.Errorf("reading URL list %q: %w", src, err))
		}
		defer f.Close()
		r = f
	}
	seen := map[string]bool{}
	out := make([]string, 0)
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key := canonicalMediaURL(line)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, line)
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("reading URL list: %w", err)
	}
	return out, nil
}

// ---------------------------------------------------------------------------
// JSON field helpers

func jsonString(m map[string]any, key string) string {
	switch v := m[key].(type) {
	case string:
		return v
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case json.Number:
		return v.String()
	}
	return ""
}

func jsonFloat(m map[string]any, key string) float64 {
	switch v := m[key].(type) {
	case float64:
		return v
	case string:
		f, _ := strconv.ParseFloat(v, 64)
		return f
	}
	return 0
}

func jsonMap(m map[string]any, key string) map[string]any {
	if v, ok := m[key].(map[string]any); ok {
		return v
	}
	return nil
}

func decodeArgs(raw string) jsonArgs {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	var m map[string]any
	if json.Unmarshal([]byte(raw), &m) != nil {
		return nil
	}
	return redactArgs(m)
}

// redactArgs drops the webhook secret from download arguments before they
// are stored or printed.
func redactArgs(m map[string]any) map[string]any {
	if m == nil {
		return nil
	}
	delete(m, "webhook_authorization")
	return m
}

// redactArgsJSON is redactArgs for a raw JSON body.
func redactArgsJSON(raw []byte) string {
	var m map[string]any
	if json.Unmarshal(raw, &m) != nil {
		return ""
	}
	out, _ := json.Marshal(redactArgs(m))
	return string(out)
}

// endpointKind maps "/api/video/download" or "/v1/audio/download" to video/audio.
func endpointKind(p string) string {
	switch {
	case strings.Contains(p, "/audio/"):
		return "audio"
	case strings.Contains(p, "/video/"):
		return "video"
	}
	return ""
}

// jobFromAPI converts a GET /v1/jobs/{id} payload into a hunt_jobs row.
func jobFromAPI(data json.RawMessage) (huntJob, error) {
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		return huntJob{}, fmt.Errorf("parsing job response: %w", err)
	}
	if inner := jsonMap(m, "results"); inner != nil && inner["id"] != nil {
		m = inner
	}
	j := huntJob{
		ID:          jsonString(m, "id"),
		Endpoint:    endpointKind(jsonString(m, "endpoint")),
		Status:      jsonString(m, "status"),
		Progress:    int(jsonFloat(m, "progress")),
		CreatedAt:   jsonString(m, "created_at"),
		CompletedAt: jsonString(m, "completed_at"),
	}
	if b, ok := m["success"].(bool); ok {
		j.Success = &b
	}
	if args := jsonMap(m, "args"); args != nil {
		j.Query = jsonString(args, "query")
		j.CanonicalURL = canonicalMediaURL(j.Query)
		args = redactArgs(args)
		if raw, err := json.Marshal(args); err == nil {
			j.ArgsJSON = string(raw)
		}
		j.Args = args
	}
	if e := jsonString(m, "error"); e != "" {
		j.Error = e
	}
	switch res := m["result"].(type) {
	case map[string]any:
		j.ResponseURL = jsonString(res, "response")
		if e := jsonString(res, "error"); e != "" && j.Error == "" {
			j.Error = e
		}
		if meta := jsonMap(res, "metadata"); meta != nil {
			j.Title = jsonString(meta, "title")
			j.Channel = firstNonEmpty(jsonString(meta, "channel"), jsonString(meta, "uploader"))
			j.Duration = jsonFloat(meta, "duration")
			j.Extractor = jsonString(meta, "extractor")
		}
	case string:
		if j.Status != "CompletedJob" && j.Error == "" {
			j.Error = res
		}
	}
	if j.ID == "" {
		return j, fmt.Errorf("job response has no id")
	}
	return j, nil
}

// metadataFromAPI converts a GET /v1/media/metadata payload.
func metadataFromAPI(query string, data json.RawMessage) huntMetadata {
	m := huntMetadata{Query: query, CanonicalURL: canonicalMediaURL(query), Available: true, RawJSON: string(data)}
	var top map[string]any
	if json.Unmarshal(data, &top) != nil {
		return m
	}
	if inner := jsonMap(top, "results"); inner != nil {
		top = inner
	}
	if e := jsonString(top, "error"); e != "" {
		m.Available = false
		m.Error = e
		return m
	}
	meta := jsonMap(top, "metadata")
	if meta == nil {
		meta = top
	}
	m.Title = jsonString(meta, "title")
	m.Channel = firstNonEmpty(jsonString(meta, "channel"), jsonString(meta, "uploader"))
	m.Duration = jsonFloat(meta, "duration")
	m.Filesize = int64(jsonFloat(meta, "filesize"))
	if m.Filesize == 0 {
		m.Filesize = int64(jsonFloat(meta, "filesize_approx"))
	}
	m.FilesizeHuman = jsonString(meta, "filesize_human")
	m.Extractor = jsonString(meta, "extractor")
	m.UploadDate = jsonString(meta, "upload_date")
	return m
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

// ---------------------------------------------------------------------------
// API calls

// downloadOptions are the body fields shared by the video and audio endpoints.
type downloadOptions struct {
	Audio        bool
	DownloadType string
	Quality      string
	Format       string
	MaxDuration  float64
}

// key identifies what a download produces, with the API defaults filled in,
// so local reuse only returns a job submitted with the same options.
func (o downloadOptions) key() string {
	dt, q, f := o.DownloadType, o.Quality, o.Format
	if q == "" {
		q = "best"
	}
	if o.Audio {
		dt, f = firstNonEmpty(dt, "audio"), firstNonEmpty(f, "mp3")
	} else {
		dt, f = firstNonEmpty(dt, "audio_video"), firstNonEmpty(f, "mp4")
	}
	return fmt.Sprintf("%s|%s|%s|%s|%g", o.kind(), strings.ToLower(dt), strings.ToLower(q), strings.ToLower(f), o.MaxDuration)
}

func (o downloadOptions) kind() string {
	if o.Audio {
		return "audio"
	}
	return "video"
}

func (o downloadOptions) body(query string) map[string]any {
	b := map[string]any{"query": query}
	if o.DownloadType != "" {
		b["download_type"] = o.DownloadType
	}
	if o.MaxDuration > 0 {
		b["max_duration"] = o.MaxDuration
	}
	if o.Quality != "" {
		if o.Audio {
			b["audio_quality"] = o.Quality
		} else {
			b["video_quality"] = o.Quality
		}
	}
	if o.Format != "" {
		if o.Audio {
			b["audio_format"] = o.Format
		} else {
			b["video_format"] = o.Format
		}
	}
	return b
}

// errVerifySynthetic marks the mock verifier's no-op POST: nothing was
// submitted, so callers report a harness no-op instead of a failure.
var errVerifySynthetic = errors.New("verify harness: download not submitted")

// submitDownload POSTs a video or audio download and returns the job id.
func submitDownload(ctx context.Context, c *client.Client, query string, o downloadOptions) (string, error) {
	data, _, err := c.Post(ctx, "/v1/"+o.kind()+"/download", o.body(query))
	if err != nil {
		return "", err
	}
	if isVerifySynthetic(data) {
		return "", errVerifySynthetic
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		return "", fmt.Errorf("parsing download response: %w", err)
	}
	if e := jsonString(m, "error"); e != "" {
		return "", apiErr(fmt.Errorf("HuntAPI refused %s: %s", query, e))
	}
	id := firstNonEmpty(jsonString(m, "job_id"), jsonString(m, "id"))
	if id == "" {
		return "", apiErr(fmt.Errorf("download response for %s has no job_id", query))
	}
	return id, nil
}

// fetchJob reads one job without the response cache (job state changes).
func fetchJob(ctx context.Context, c *client.Client, id string) (huntJob, json.RawMessage, error) {
	data, err := c.GetNoCache(ctx, "/v1/jobs/"+url.PathEscape(id), nil)
	if err != nil {
		return huntJob{}, nil, err
	}
	j, err := jobFromAPI(data)
	if err != nil {
		return huntJob{}, data, err
	}
	return j, data, nil
}

// fetchMetadata reads free media metadata for one URL.
func fetchMetadata(ctx context.Context, c *client.Client, query string) (huntMetadata, error) {
	data, err := c.GetNoCache(ctx, "/v1/media/metadata", map[string]string{"query": query})
	if err != nil {
		return huntMetadata{}, err
	}
	return metadataFromAPI(query, data), nil
}

// usageInfo is the subset of GET /v1/usage the novel commands use.
type usageInfo struct {
	Remaining   int64
	TotalUsed   int64
	RenewalDate string
}

func parseUsage(data json.RawMessage) (usageInfo, error) {
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		return usageInfo{}, fmt.Errorf("parsing usage response: %w", err)
	}
	if inner := jsonMap(m, "results"); inner != nil {
		m = inner
	}
	u := usageInfo{
		Remaining:   int64(jsonFloat(m, "remaining")),
		TotalUsed:   int64(jsonFloat(m, "total_used")),
		RenewalDate: jsonString(m, "renewal_date"),
	}
	if _, ok := m["remaining"]; !ok {
		sub := jsonMap(m, "subscription")
		if sub == nil || sub["remaining"] == nil {
			return usageInfo{}, fmt.Errorf("usage response has no remaining balance")
		}
		u.Remaining = int64(jsonFloat(sub, "remaining"))
	}
	return u, nil
}

// fetchUsage reads the live balance and, when db is set, records a snapshot
// for spend's drift and runway.
func fetchUsage(ctx context.Context, c *client.Client, db *store.Store) (usageInfo, error) {
	data, err := c.GetNoCache(ctx, "/v1/usage", nil)
	if err != nil {
		return usageInfo{}, err
	}
	u, err := parseUsage(data)
	if err != nil {
		return u, err
	}
	if db != nil {
		_ = insertUsageSnapshot(ctx, db, huntUsageSnapshot{Remaining: u.Remaining, TotalUsed: u.TotalUsed, RenewalDate: u.RenewalDate}, string(data))
	}
	return u, nil
}

// isAPIRefusal reports whether err is an HTTP 4xx answer from HuntAPI (the
// API looked at the request and refused it), as opposed to a transport or
// 5xx failure that says nothing about the URL itself.
func isAPIRefusal(err error) bool {
	var apiE *client.APIError
	if errors.As(err, &apiE) {
		switch apiE.StatusCode {
		case 401, 402, 403, 429:
			return false
		}
		return apiE.StatusCode >= 400 && apiE.StatusCode < 500
	}
	return false
}

// httpStatusOf returns the HTTP status of an API error, or 0.
func httpStatusOf(err error) int {
	var apiE *client.APIError
	if errors.As(err, &apiE) {
		return apiE.StatusCode
	}
	return 0
}

// isOutOfCredits reports HuntAPI's 402 answer.
func isOutOfCredits(err error) bool { return httpStatusOf(err) == http.StatusPaymentRequired }

// apiErrorText returns the API's own error message when there is one.
func apiErrorText(err error) string {
	var apiE *client.APIError
	if errors.As(err, &apiE) {
		var m map[string]any
		if json.Unmarshal([]byte(apiE.Body), &m) == nil {
			if e := jsonString(m, "error"); e != "" {
				return e
			}
		}
		return fmt.Sprintf("HTTP %d", apiE.StatusCode)
	}
	return err.Error()
}

// ---------------------------------------------------------------------------
// Waiting

type waitOptions struct {
	Interval time.Duration
	Timeout  time.Duration
	Quiet    bool
}

// defaultPollInterval is the first wait between job polls (SDK default 3s).
var defaultPollInterval = 3 * time.Second

var errJobWaitTimeout = errors.New("job did not finish before the wait timeout")

// waitForJob polls until the job is terminal, backing off 1.5x up to 60s like
// the official SDKs. Progress goes to stderr. Each poll is recorded locally.
func waitForJob(ctx context.Context, c *client.Client, id string, o waitOptions, stderr io.Writer) (huntJob, error) {
	interval := o.Interval
	if interval <= 0 {
		interval = defaultPollInterval
	}
	timeout := o.Timeout
	if timeout <= 0 {
		timeout = 30 * time.Minute
	}
	started := time.Now()
	lastProgress := -1
	for {
		j, _, err := fetchJob(ctx, c, id)
		if err != nil {
			return huntJob{}, err
		}
		if !o.Quiet && stderr != nil && (j.Progress != lastProgress || isTerminalStatus(j.Status)) {
			fmt.Fprintf(stderr, "job %s: %s %d%%\n", id, firstNonEmpty(j.Status, "pending"), j.Progress)
			lastProgress = j.Progress
		}
		if isTerminalStatus(j.Status) {
			return j, nil
		}
		if time.Since(started)+interval > timeout {
			return j, errJobWaitTimeout
		}
		select {
		case <-ctx.Done():
			return j, ctx.Err()
		case <-time.After(interval):
		}
		interval = time.Duration(float64(interval) * 1.5)
		if interval > 60*time.Second {
			interval = 60 * time.Second
		}
	}
}

// jobOutcomeErr maps a terminal non-success status to a typed exit code.
func jobOutcomeErr(j huntJob) error {
	switch j.Status {
	case "CompletedJob":
		if j.Success != nil && !*j.Success {
			return apiErr(fmt.Errorf("job %s completed without a file: %s", j.ID, firstNonEmpty(j.Error, "no detail")))
		}
		return nil
	case "NotFound":
		return notFoundErr(fmt.Errorf("job %s: HuntAPI could not find the media: %s", j.ID, firstNonEmpty(j.Error, "not found")))
	case "BadRequest":
		return usageErr(fmt.Errorf("job %s: HuntAPI rejected the request: %s", j.ID, firstNonEmpty(j.Error, "bad request")))
	case "Error":
		return apiErr(fmt.Errorf("job %s failed: %s", j.ID, firstNonEmpty(j.Error, "no detail")))
	}
	return nil
}

// ---------------------------------------------------------------------------
// Saving files

var unsafeFileChars = regexp.MustCompile(`[^A-Za-z0-9._ -]+`)

var safeExtRe = regexp.MustCompile(`^\.(mp4|webm|mkv|mov|m4a|mp3|ogg|opus|wav|flac|aac|m4v|3gp)$`)

func isLoopbackHost(h string) bool {
	if h == "localhost" {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}

// redactURLError hides the signed query string of a file URL in error text.
func redactURLError(err error, full, shown string) string {
	return strings.ReplaceAll(err.Error(), full, shown)
}

func safeFileStem(title, fallback string) string {
	s := strings.TrimSpace(unsafeFileChars.ReplaceAllString(title, ""))
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > 80 {
		s = strings.TrimSpace(s[:80])
	}
	if s == "" {
		return fallback
	}
	return s
}

// savedFile describes a downloaded result file.
type savedFile struct {
	Path   string
	SHA256 string
	Bytes  int64
}

// saveJobFile streams the hosted result file of a completed job into dir.
// The name is "<title> [<job id prefix>].<ext>", so names stay readable and
// two videos with the same title never overwrite each other.
func saveJobFile(ctx context.Context, j huntJob, dir string) (savedFile, error) {
	if j.ResponseURL == "" {
		return savedFile{}, fmt.Errorf("job %s has no file URL to save", j.ID)
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return savedFile{}, fmt.Errorf("creating %s: %w", dir, err)
	}
	u, err := url.Parse(j.ResponseURL)
	if err != nil || u.Host == "" || !(u.Scheme == "https" || (u.Scheme == "http" && isLoopbackHost(u.Hostname()))) {
		return savedFile{}, fmt.Errorf("job %s: refusing to download a non-https file URL", j.ID)
	}
	shown := u.Scheme + "://" + u.Host + u.Path // never print signed query strings
	ext := strings.ToLower(path.Ext(u.Path))
	if !safeExtRe.MatchString(ext) {
		ext = ".bin"
	}
	short := unsafeFileChars.ReplaceAllString(j.ID, "")
	short = strings.NewReplacer(".", "", " ", "").Replace(short)
	if len(short) > 8 {
		short = short[len(short)-8:]
	}
	if short == "" {
		sum := sha256.Sum256([]byte(j.ID))
		short = hex.EncodeToString(sum[:4])
	}
	name := fmt.Sprintf("%s [%s]%s", safeFileStem(j.Title, "huntapi"), short, ext)
	dest := filepath.Join(dir, name)
	if rel, err := filepath.Rel(dir, dest); err != nil || strings.HasPrefix(rel, "..") || strings.ContainsRune(rel, filepath.Separator) {
		return savedFile{}, fmt.Errorf("job %s: unsafe file name %q", j.ID, name)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, j.ResponseURL, nil)
	if err != nil {
		return savedFile{}, err
	}
	hc := client.StreamingHTTPClient(nil, 60*time.Second)
	resp, err := hc.Do(req)
	if err != nil {
		return savedFile{}, fmt.Errorf("downloading %s: %s", shown, redactURLError(err, j.ResponseURL, shown))
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return savedFile{}, fmt.Errorf("downloading %s: HTTP %d", shown, resp.StatusCode)
	}
	tmp, err := os.CreateTemp(dir, ".huntapi-*.part")
	if err != nil {
		return savedFile{}, err
	}
	h := sha256.New()
	n, copyErr := io.Copy(io.MultiWriter(tmp, h), resp.Body)
	closeErr := tmp.Close()
	if copyErr != nil || closeErr != nil {
		_ = os.Remove(tmp.Name())
		if copyErr != nil {
			return savedFile{}, fmt.Errorf("writing %s: %s", dest, redactURLError(copyErr, j.ResponseURL, shown))
		}
		return savedFile{}, closeErr
	}
	if err := os.Rename(tmp.Name(), dest); err != nil {
		_ = os.Remove(tmp.Name())
		return savedFile{}, err
	}
	abs, _ := filepath.Abs(dest)
	return savedFile{Path: abs, SHA256: hex.EncodeToString(h.Sum(nil)), Bytes: n}, nil
}

// canDialMediaHost is false under the mock verifier, which must never reach
// a real host; file saves are skipped there and reported.
func canDialMediaHost() bool { return !cliutil.IsVerifyEnv() }

// ---------------------------------------------------------------------------
// Recording hook: every client built by this CLI records download submits,
// job polls, metadata reads and usage reads made by the generated endpoint
// commands (video, audio, huntapi-jobs, media, usage) into the local store,
// so they feed the same history the novel commands use. Novel commands write
// their own rows and mark their context with withNoRecord to skip the hook.

type noRecordKey struct{}

// withNoRecord marks ctx so the recording hook leaves its requests alone.
func withNoRecord(ctx context.Context) context.Context {
	return context.WithValue(ctx, noRecordKey{}, true)
}

func init() {
	registerClientHook(func(c *client.Client) error {
		if c == nil || c.HTTPClient == nil || localDataDisabled() || cliutil.IsVerifyEnv() || c.DryRun {
			return nil
		}
		base := c.HTTPClient.Transport
		if base == nil {
			base = http.DefaultTransport
		}
		if _, already := base.(*huntRecorder); already {
			return nil
		}
		c.HTTPClient.Transport = &huntRecorder{base: base}
		return nil
	})
}

const maxRecordedBody = 16 << 20

type huntRecorder struct{ base http.RoundTripper }

type readCloser struct {
	io.Reader
	io.Closer
}

func (r *huntRecorder) RoundTrip(req *http.Request) (*http.Response, error) {
	if skip, _ := req.Context().Value(noRecordKey{}).(bool); skip {
		return r.base.RoundTrip(req)
	}
	var reqBody []byte
	if req.Method == http.MethodPost && req.GetBody != nil {
		if rc, err := req.GetBody(); err == nil {
			reqBody, _ = io.ReadAll(io.LimitReader(rc, 1<<20))
			_ = rc.Close()
		}
	}
	resp, err := r.base.RoundTrip(req)
	if err != nil || resp == nil || resp.StatusCode < 200 || resp.StatusCode > 299 || resp.Body == nil {
		return resp, err
	}
	p := req.URL.Path
	interesting := (req.Method == http.MethodPost && (p == "/v1/video/download" || p == "/v1/audio/download")) ||
		(req.Method == http.MethodGet && (strings.HasPrefix(p, "/v1/jobs/") || p == "/v1/media/metadata" || p == "/v1/usage"))
	if !interesting {
		return resp, nil
	}
	body, readErr := io.ReadAll(io.LimitReader(resp.Body, maxRecordedBody+1))
	if readErr != nil {
		_ = resp.Body.Close()
		return nil, readErr
	}
	if len(body) > maxRecordedBody {
		// Too large to record: hand back the full stream untouched.
		resp.Body = readCloser{Reader: io.MultiReader(bytes.NewReader(body), resp.Body), Closer: resp.Body}
		return resp, nil
	}
	_ = resp.Body.Close()
	resp.Body = io.NopCloser(bytes.NewReader(body))
	recordHuntResponse(req.Context(), req.Method, p, req.URL.Query(), reqBody, body)
	return resp, nil
}

var (
	recorderStoresMu sync.Mutex
	recorderStores   = map[string]*store.Store{}
)

// recorderStore opens the local store once per database path for the life of
// the process, so recording a response does not re-run migrations each time.
func recorderStore(ctx context.Context) (*store.Store, error) {
	path := huntDBPath()
	recorderStoresMu.Lock()
	defer recorderStoresMu.Unlock()
	if db, ok := recorderStores[path]; ok {
		return db, nil
	}
	db, err := openHuntStore(ctx)
	if err != nil {
		return nil, err
	}
	recorderStores[path] = db
	return db, nil
}

// recordHuntResponse writes one API response into the local store. Failures
// are reported on stderr and never fail the command that made the call.
func recordHuntResponse(ctx context.Context, method, p string, query url.Values, reqBody, respBody []byte) {
	db, err := recorderStore(ctx)
	if err != nil {
		fmt.Fprintf(os.Stderr, "warning: local history unavailable: %v\n", err)
		return
	}
	var recErr error
	switch {
	case method == http.MethodPost:
		var resp, args map[string]any
		if json.Unmarshal(respBody, &resp) != nil {
			return
		}
		id := firstNonEmpty(jsonString(resp, "job_id"), jsonString(resp, "id"))
		if id == "" {
			return
		}
		_ = json.Unmarshal(reqBody, &args)
		q := jsonString(args, "query")
		recErr = upsertHuntJob(ctx, db, huntJob{
			ID: id, Endpoint: endpointKind(p), Query: q, CanonicalURL: canonicalMediaURL(q),
			ArgsJSON: redactArgsJSON(reqBody), Status: "Queued", SubmittedAt: nowUTC(),
		})
	case strings.HasPrefix(p, "/v1/jobs/"):
		if j, err := jobFromAPI(respBody); err == nil {
			recErr = upsertHuntJob(ctx, db, j)
		}
	case p == "/v1/media/metadata":
		q := query.Get("query")
		if q != "" && query.Get("fields") == "" {
			recErr = upsertHuntMetadata(ctx, db, metadataFromAPI(q, respBody))
		}
	case p == "/v1/usage":
		if u, err := parseUsage(respBody); err == nil {
			recErr = insertUsageSnapshot(ctx, db, huntUsageSnapshot{Remaining: u.Remaining, TotalUsed: u.TotalUsed, RenewalDate: u.RenewalDate}, string(respBody))
		}
	}
	if recErr != nil {
		fmt.Fprintf(os.Stderr, "warning: %v\n", recErr)
	}
}
