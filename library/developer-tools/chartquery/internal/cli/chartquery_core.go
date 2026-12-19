// Copyright 2026 Josselin and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

// Shared ChartQuery pieces for the hand-written commands: the local store
// and its tables, the per-endpoint credit table, the canonical request hash,
// the blob folder of stored renders, the share ledger, the recording
// transport that logs every billable call (typed endpoint commands, novel
// commands and MCP tools), render helpers, job polling and error hints.

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/developer-tools/chartquery/internal/client"
	"github.com/mvanhorn/printing-press-library/library/developer-tools/chartquery/internal/cliutil"
	"github.com/mvanhorn/printing-press-library/library/developer-tools/chartquery/internal/platform"
	"github.com/mvanhorn/printing-press-library/library/developer-tools/chartquery/internal/store"
)

const cqStoreName = "chartquery-pp-cli"

// tsLayout is fixed width, so text order is time order in SQLite.
const tsLayout = "2006-01-02T15:04:05.000000000Z"

func tsOf(t time.Time) string         { return t.UTC().Format(tsLayout) }
func nowTS() string                   { return tsOf(time.Now()) }
func tsBefore(d time.Duration) string { return tsOf(time.Now().Add(-d)) }

// displayTS renders a stored fixed-width timestamp as RFC 3339 in whole
// seconds for output; values that do not parse are returned unchanged.
func displayTS(s string) string {
	if t, ok := parseTS(s); ok {
		return t.UTC().Format(time.RFC3339)
	}
	return s
}
func cqDBPath() string { return defaultDBPath(cqStoreName) }

func parseTS(s string) (time.Time, bool) {
	t, err := time.Parse(tsLayout, s)
	if err != nil {
		t, err = time.Parse(time.RFC3339Nano, s)
	}
	return t, err == nil
}

// ---------------------------------------------------------------------------
// Local store

var (
	cqStoreMu   sync.Mutex
	cqStores    = map[string]*store.Store{}
	cqStoreErrs = map[string]error{}
)

// cqStore returns the process-wide local store with the ChartQuery tables,
// opened once per database path. It returns nil when local data is
// disabled, under the mock verifier, or when the store cannot be opened
// (reported once on stderr). Callers treat nil as "no local history".
func cqStore(ctx context.Context) *store.Store {
	if localDataDisabled() || cliutil.IsVerifyEnv() {
		return nil
	}
	path := cqDBPath()
	cqStoreMu.Lock()
	defer cqStoreMu.Unlock()
	if db, ok := cqStores[path]; ok {
		return db
	}
	if _, failed := cqStoreErrs[path]; failed {
		return nil
	}
	db, err := store.OpenWithContext(context.WithoutCancel(ctx), path)
	if err == nil {
		if err = db.EnsureChartQueryTables(context.WithoutCancel(ctx)); err != nil {
			_ = db.Close()
		}
	}
	if err != nil {
		if !strings.Contains(strings.ToLower(err.Error()), "locked") {
			cqStoreErrs[path] = err
		}
		fmt.Fprintf(os.Stderr, "warning: local history unavailable: %v\n", err)
		return nil
	}
	cqStores[path] = db
	return db
}

// cqStoreIfPresent is cqStore for read-only commands: it returns nil
// without creating a database when none exists yet.
func cqStoreIfPresent(ctx context.Context) *store.Store {
	if localDataDisabled() || cliutil.IsVerifyEnv() {
		return nil
	}
	if _, err := os.Stat(cqDBPath()); err != nil {
		return nil
	}
	return cqStore(ctx)
}

// ---------------------------------------------------------------------------
// Endpoints and credits

type cqEndpoint struct {
	Kind    string
	Credits int
	Binary  bool // answers with an image (or JSON when share=true)
}

// cqEndpoints are the billable endpoints with their published credit prices.
// usage, stats, jobs and the public render/view links are free.
var cqEndpoints = map[string]cqEndpoint{
	"/v1/chart":          {"chart", 5, true},
	"/v1/chart/ai":       {"chart", 10, true},
	"/v1/diagram":        {"diagram", 5, true},
	"/v1/diagram/ai":     {"diagram", 10, true},
	"/v1/qrcode":         {"qrcode", 3, true},
	"/v1/barcode":        {"barcode", 3, true},
	"/v1/label":          {"label", 3, true},
	"/v1/label/compile":  {"label", 3, false},
	"/v1/label/convert":  {"label", 5, false},
	"/v1/label/parse":    {"label", 1, false},
	"/v1/label/validate": {"label", 1, false},
}

// creditsForPath is the published per-call price of an API path.
func creditsForPath(p string) int { return cqEndpoints[p].Credits }

// kindForPath maps an API path to chart, diagram, qrcode, barcode or label.
func kindForPath(p string) string {
	if e, ok := cqEndpoints[p]; ok {
		return e.Kind
	}
	p = strings.TrimPrefix(p, "/v1/")
	for _, k := range []string{"chart", "diagram", "qrcode", "barcode", "label"} {
		if p == k || strings.HasPrefix(p, k+"/") {
			return k
		}
	}
	return ""
}

// ---------------------------------------------------------------------------
// Canonical request hash and stored renders

// canonicalJSON re-encodes a JSON body with sorted object keys, so two
// requests that differ only in key order or spacing share one hash.
func canonicalJSON(body []byte) string {
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) == 0 {
		return ""
	}
	var v any
	if err := json.Unmarshal(trimmed, &v); err != nil {
		return string(trimmed)
	}
	out, err := json.Marshal(v)
	if err != nil {
		return string(trimmed)
	}
	return string(out)
}

// renderHash is the sha256 of method, path, sorted query and canonical body.
func renderHash(method, path string, query url.Values, body []byte) string {
	h := sha256.New()
	fmt.Fprintf(h, "%s %s?%s\n%s", strings.ToUpper(method), path, query.Encode(), canonicalJSON(body))
	return hex.EncodeToString(h.Sum(nil))
}

// renderHashFor hashes a request novel code is about to send through the
// generated client (POST, no query parameters, JSON-encoded body).
func renderHashFor(path string, body any) string {
	b, _ := json.Marshal(body)
	return renderHash(http.MethodPost, path, nil, b)
}

func sha256Hex(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

// extForContent picks a file extension from a content type, sniffing the
// bytes when the type is missing or generic.
func extForContent(ct string, b []byte) string {
	mt := strings.ToLower(strings.TrimSpace(ct))
	if i := strings.IndexByte(mt, ';'); i >= 0 {
		mt = strings.TrimSpace(mt[:i])
	}
	switch mt {
	case "image/png":
		return "png"
	case "image/svg+xml":
		return "svg"
	case "image/jpeg", "image/jpg":
		return "jpg"
	case "application/pdf":
		return "pdf"
	case "image/webp":
		return "webp"
	case "image/gif":
		return "gif"
	}
	switch {
	case bytes.HasPrefix(b, []byte("\x89PNG")):
		return "png"
	case bytes.HasPrefix(b, []byte("\xFF\xD8\xFF")):
		return "jpg"
	case bytes.HasPrefix(b, []byte("%PDF")):
		return "pdf"
	case bytes.HasPrefix(b, []byte("GIF8")):
		return "gif"
	case len(b) > 12 && string(b[0:4]) == "RIFF" && string(b[8:12]) == "WEBP":
		return "webp"
	}
	head := strings.ToLower(string(b[:min(len(b), 512)]))
	if strings.Contains(head, "<svg") {
		return "svg"
	}
	return "bin"
}

// isImageExt reports a rendered-image extension (not JSON or text).
func isImageExt(ext string) bool {
	switch ext {
	case "png", "svg", "jpg", "pdf", "webp", "gif":
		return true
	}
	return false
}

func blobDir() string { return filepath.Join(filepath.Dir(cqDBPath()), "renders") }

// writeBlob stores bytes in the blob folder beside the database as
// <sha256>.<ext> and returns the path.
func writeBlob(sum, ext string, body []byte) (string, error) {
	dir := blobDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("creating render store: %w", err)
	}
	p := filepath.Join(dir, sum+"."+ext)
	if st, err := os.Stat(p); err == nil && st.Size() == int64(len(body)) {
		return p, nil
	}
	// A unique temp file per writer: parallel batch/build workers can store
	// the same blob at once, and a shared "<p>.tmp" would race on rename.
	f, err := os.CreateTemp(dir, sum+".*.tmp")
	if err != nil {
		return "", fmt.Errorf("writing render store: %w", err)
	}
	tmp := f.Name()
	_, werr := f.Write(body)
	if cerr := f.Close(); werr == nil {
		werr = cerr
	}
	if werr != nil {
		_ = os.Remove(tmp)
		return "", fmt.Errorf("writing render store: %w", werr)
	}
	if err := os.Rename(tmp, p); err != nil {
		_ = os.Remove(tmp)
		return "", fmt.Errorf("writing render store: %w", err)
	}
	return p, nil
}

type renderRow struct {
	Hash        string `json:"hash"`
	Kind        string `json:"kind"`
	RequestJSON string `json:"request_json,omitempty"`
	Format      string `json:"format"`
	Path        string `json:"path"`
	SHA256      string `json:"sha256"`
	Bytes       int64  `json:"bytes"`
	Credits     int    `json:"credits"`
	CreatedAt   string `json:"created_at"`
}

// saveRender stores a received image under its request hash.
func saveRender(ctx context.Context, db *store.Store, hash, kind, requestJSON, ext string, body []byte, credits int) (renderRow, error) {
	sum := sha256Hex(body)
	p, err := writeBlob(sum, ext, body)
	if err != nil {
		return renderRow{}, err
	}
	row := renderRow{Hash: hash, Kind: kind, RequestJSON: requestJSON, Format: ext, Path: p, SHA256: sum, Bytes: int64(len(body)), Credits: credits, CreatedAt: nowTS()}
	_, err = db.DB().ExecContext(ctx, `INSERT INTO cq_renders (hash, kind, request_json, format, path, sha256, bytes, credits, created_at)
		VALUES (?,?,?,?,?,?,?,?,?)
		ON CONFLICT(hash) DO UPDATE SET kind=excluded.kind, request_json=excluded.request_json, format=excluded.format,
			path=excluded.path, sha256=excluded.sha256, bytes=excluded.bytes, credits=excluded.credits, created_at=excluded.created_at`,
		row.Hash, row.Kind, row.RequestJSON, row.Format, row.Path, row.SHA256, row.Bytes, row.Credits, row.CreatedAt)
	if err != nil {
		return row, fmt.Errorf("recording render locally: %w", err)
	}
	return row, nil
}

// findRender returns a stored render whose blob is still intact.
func findRender(ctx context.Context, db *store.Store, hash string) (renderRow, []byte, bool) {
	if db == nil || hash == "" {
		return renderRow{}, nil, false
	}
	var r renderRow
	err := db.DB().QueryRowContext(ctx, `SELECT hash, COALESCE(kind,''), COALESCE(request_json,''), COALESCE(format,''), COALESCE(path,''),
		COALESCE(sha256,''), COALESCE(bytes,0), COALESCE(credits,0), COALESCE(created_at,'') FROM cq_renders WHERE hash = ?`, hash).
		Scan(&r.Hash, &r.Kind, &r.RequestJSON, &r.Format, &r.Path, &r.SHA256, &r.Bytes, &r.Credits, &r.CreatedAt)
	if err != nil {
		return renderRow{}, nil, false
	}
	b, err := os.ReadFile(r.Path)
	if err != nil || sha256Hex(b) != r.SHA256 {
		return renderRow{}, nil, false
	}
	return r, b, true
}

// ---------------------------------------------------------------------------
// Ledger

type ledgerRow struct {
	Endpoint string
	Method   string
	Kind     string
	Credits  int
	Reused   bool
	Command  string
	Status   int
}

func insertLedger(ctx context.Context, db *store.Store, r ledgerRow) {
	if db == nil {
		return
	}
	reused := 0
	if r.Reused {
		reused = 1
	}
	if r.Kind == "" {
		r.Kind = kindForPath(r.Endpoint)
	}
	if _, err := db.DB().ExecContext(context.WithoutCancel(ctx), `INSERT INTO cq_ledger (at, endpoint, method, kind, credits, reused, command, status)
		VALUES (?,?,?,?,?,?,?,?)`, nowTS(), r.Endpoint, strings.ToUpper(r.Method), r.Kind, r.Credits, reused, r.Command, r.Status); err != nil {
		fmt.Fprintf(os.Stderr, "warning: recording call locally: %v\n", err)
	}
}

// logReuse records a render served from the local store (0 credits).
func logReuse(ctx context.Context, endpoint, command string) {
	insertLedger(ctx, cqStore(ctx), ledgerRow{Endpoint: endpoint, Method: http.MethodPost, Reused: true, Command: command, Status: 200})
}

// ---------------------------------------------------------------------------
// Shares

type shareRow struct {
	ID          string `json:"id"`
	Kind        string `json:"kind"`
	ViewURL     string `json:"view_url"`
	RenderURL   string `json:"render_url"`
	EmbedURL    string `json:"embed_url"`
	RequestHash string `json:"request_hash,omitempty"`
	CreatedAt   string `json:"created_at"`
	ExpiresAt   string `json:"expires_at"`
}

func (s shareRow) expired(now time.Time) bool {
	t, ok := parseTS(s.ExpiresAt)
	return ok && !t.After(now)
}

var expiresInPattern = regexp.MustCompile(`(?i)^\s*(\d+(?:\.\d+)?)\s*(second|sec|s|minute|min|m|hour|hr|h|day|d|week|w)s?\s*$`)

// parseExpiresIn reads the API's expires_in ("3 days"); 72h when unknown.
func parseExpiresIn(v any) time.Duration {
	if f, ok := anyFloat(v); ok && f > 0 {
		return time.Duration(f) * time.Second
	}
	s := strings.TrimSpace(anyString(v))
	if m := expiresInPattern.FindStringSubmatch(s); m != nil {
		n, _ := strconv.ParseFloat(m[1], 64)
		unit := time.Second
		switch strings.ToLower(m[2]) {
		case "minute", "min", "m":
			unit = time.Minute
		case "hour", "hr", "h":
			unit = time.Hour
		case "day", "d":
			unit = 24 * time.Hour
		case "week", "w":
			unit = 7 * 24 * time.Hour
		}
		return time.Duration(n * float64(unit))
	}
	if d, err := cliutil.ParseDurationLoose(s); err == nil && d > 0 {
		return d
	}
	return 72 * time.Hour
}

// shareFromBody reads a share=true answer; ok is false for other JSON.
func shareFromBody(kind, hash string, body []byte) (shareRow, bool) {
	m, err := decodeObject(body)
	if err != nil {
		return shareRow{}, false
	}
	if d, ok := m["data"].(map[string]any); ok && jsonString(m, "id") == "" {
		m = d
	}
	id := jsonString(m, "id")
	view, render, embed := jsonString(m, "view_url"), jsonString(m, "render_url"), jsonString(m, "embed_url")
	if id == "" || (view == "" && render == "" && embed == "") {
		return shareRow{}, false
	}
	now := time.Now()
	return shareRow{ID: id, Kind: kind, ViewURL: view, RenderURL: render, EmbedURL: embed, RequestHash: hash,
		CreatedAt: tsOf(now), ExpiresAt: tsOf(now.Add(parseExpiresIn(m["expires_in"])))}, true
}

func insertShare(ctx context.Context, db *store.Store, s shareRow) error {
	if db == nil {
		return nil
	}
	_, err := db.DB().ExecContext(context.WithoutCancel(ctx), `INSERT INTO cq_shares (id, kind, view_url, render_url, embed_url, request_hash, created_at, expires_at)
		VALUES (?,?,?,?,?,?,?,?)
		ON CONFLICT(id) DO UPDATE SET kind=excluded.kind, view_url=excluded.view_url, render_url=excluded.render_url,
			embed_url=excluded.embed_url, request_hash=excluded.request_hash, created_at=excluded.created_at, expires_at=excluded.expires_at`,
		s.ID, s.Kind, s.ViewURL, s.RenderURL, s.EmbedURL, s.RequestHash, s.CreatedAt, s.ExpiresAt)
	if err != nil {
		return fmt.Errorf("recording share locally: %w", err)
	}
	return nil
}

// listShares returns shares newest first, optionally of one kind.
func listShares(ctx context.Context, db *store.Store, kind string) ([]shareRow, error) {
	out := make([]shareRow, 0)
	if db == nil {
		return out, nil
	}
	q := `SELECT id, COALESCE(kind,''), COALESCE(view_url,''), COALESCE(render_url,''), COALESCE(embed_url,''),
		COALESCE(request_hash,''), COALESCE(created_at,''), COALESCE(expires_at,'') FROM cq_shares`
	var args []any
	if kind != "" {
		q += ` WHERE kind = ?`
		args = append(args, kind)
	}
	q += ` ORDER BY created_at DESC, id`
	rows, err := db.DB().QueryContext(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("reading shares: %w", err)
	}
	for rows.Next() {
		var s shareRow
		if err := rows.Scan(&s.ID, &s.Kind, &s.ViewURL, &s.RenderURL, &s.EmbedURL, &s.RequestHash, &s.CreatedAt, &s.ExpiresAt); err != nil {
			_ = rows.Close()
			return nil, fmt.Errorf("reading shares: %w", err)
		}
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, fmt.Errorf("reading shares: %w", err)
	}
	return out, rows.Close()
}

// ---------------------------------------------------------------------------
// Recording transport: every client this CLI builds (typed endpoint
// commands, hand-written commands and MCP tools) logs its billable calls in
// cq_ledger, stores received images in cq_renders (blob folder beside the
// database) and records share=true answers in cq_shares. It also turns
// ChartQuery's 401 "Rate limit exceeded" into a 429 so the client's backoff
// retries it.

type commandKey struct{}

// withCommand tags ctx with the command name stored on ledger rows.
func withCommand(ctx context.Context, name string) context.Context {
	return context.WithValue(ctx, commandKey{}, name)
}

func commandOf(ctx context.Context, p string) string {
	if c, _ := ctx.Value(commandKey{}).(string); c != "" {
		return c
	}
	return strings.TrimPrefix(p, "/v1/")
}

func init() {
	registerClientHook(func(c *client.Client) error {
		if c == nil || c.HTTPClient == nil || cliutil.IsVerifyEnv() || c.DryRun {
			return nil
		}
		base := c.HTTPClient.Transport
		if base == nil {
			base = http.DefaultTransport
		}
		if _, already := base.(*cqRecorder); already {
			return nil
		}
		c.HTTPClient.Transport = &cqRecorder{base: base}
		return nil
	})
}

// maxRecordedBody bounds what the transport buffers to record; a larger
// answer streams through untouched and is only counted.
const maxRecordedBody = 64 << 20

type cqRecorder struct{ base http.RoundTripper }

// isTransientRateLimit reports ChartQuery's rate limit, which it answers
// with 401 "Rate limit exceeded" instead of 429.
func isTransientRateLimit(status int, body []byte) bool {
	if status != http.StatusUnauthorized {
		return false
	}
	e := strings.ToLower(apiBodyError(body))
	return strings.Contains(e, "rate limit") && !strings.Contains(e, "quota")
}

func (r *cqRecorder) RoundTrip(req *http.Request) (*http.Response, error) {
	p := req.URL.Path
	if !strings.HasPrefix(p, "/v1/") {
		return r.base.RoundTrip(req)
	}
	var reqBody []byte
	if req.Body != nil && req.GetBody != nil {
		if rc, err := req.GetBody(); err == nil {
			reqBody, _ = io.ReadAll(io.LimitReader(rc, maxRecordedBody))
			_ = rc.Close()
		}
	}
	resp, err := r.base.RoundTrip(req)
	if err != nil || resp == nil || resp.Body == nil {
		return resp, err
	}
	body, readErr := io.ReadAll(io.LimitReader(resp.Body, maxRecordedBody+1))
	if readErr != nil {
		_ = resp.Body.Close()
		return nil, readErr
	}
	if len(body) > maxRecordedBody {
		resp.Body = readCloser{io.MultiReader(bytes.NewReader(body), resp.Body), resp.Body}
		if creditsForPath(p) > 0 && resp.StatusCode < 300 {
			r.ledger(req, ledgerRow{Endpoint: p, Method: req.Method, Credits: creditsForPath(p), Status: resp.StatusCode})
		}
		return resp, nil
	}
	_ = resp.Body.Close()
	resp.Body = io.NopCloser(bytes.NewReader(body))
	if isTransientRateLimit(resp.StatusCode, body) {
		resp.StatusCode = http.StatusTooManyRequests
		resp.Status = "429 Too Many Requests"
		return resp, nil
	}
	ep, billable := cqEndpoints[p]
	if !billable {
		return resp, nil
	}
	ok2xx := resp.StatusCode >= 200 && resp.StatusCode <= 299
	row := ledgerRow{Endpoint: p, Method: req.Method, Kind: ep.Kind, Status: resp.StatusCode}
	ct := resp.Header.Get("Content-Type")
	isJSON := strings.Contains(strings.ToLower(ct), "json") || (len(bytes.TrimSpace(body)) > 0 && bytes.TrimSpace(body)[0] == '{')
	bodyErr := ""
	if isJSON {
		bodyErr = apiBodyError(body)
	}
	if ok2xx && bodyErr == "" {
		row.Credits = ep.Credits
	}
	r.ledger(req, row)
	if !ok2xx || bodyErr != "" || !ep.Binary || req.URL.Query().Get("is_async") == "true" {
		return resp, nil
	}
	ctx := context.WithoutCancel(req.Context())
	db := cqStore(ctx)
	if db == nil {
		return resp, nil
	}
	hash := renderHash(req.Method, p, req.URL.Query(), reqBody)
	if isJSON {
		if s, ok := shareFromBody(ep.Kind, hash, body); ok {
			if err := insertShare(ctx, db, s); err != nil {
				fmt.Fprintf(os.Stderr, "warning: %v\n", err)
			}
		}
		return resp, nil
	}
	ext := extForContent(ct, body)
	if !isImageExt(ext) {
		return resp, nil
	}
	if _, err := saveRender(ctx, db, hash, ep.Kind, canonicalJSON(reqBody), ext, body, ep.Credits); err != nil {
		fmt.Fprintf(os.Stderr, "warning: %v\n", err)
	}
	return resp, nil
}

type readCloser struct {
	io.Reader
	io.Closer
}

func (r *cqRecorder) ledger(req *http.Request, row ledgerRow) {
	ctx := context.WithoutCancel(req.Context())
	row.Command = commandOf(req.Context(), row.Endpoint)
	insertLedger(ctx, cqStore(ctx), row)
}

// Typed endpoint commands run with their command path on the context, so
// their ledger rows name the command (chart create, qrcode, ...).
func init() {
	registerNovelCommand(func(root *cobra.Command, flags *rootFlags) {
		var walk func(c *cobra.Command)
		walk = func(c *cobra.Command) {
			for _, sub := range c.Commands() {
				walk(sub)
			}
			if c.RunE == nil || !strings.HasPrefix(c.Annotations["pp:path"], "/v1/") {
				return
			}
			orig := c.RunE
			c.RunE = func(cmd *cobra.Command, args []string) error {
				name := strings.Join(strings.Fields(cmd.CommandPath())[1:], " ")
				ctx := cmd.Context()
				if ctx == nil {
					ctx = context.Background()
				}
				cmd.SetContext(withCommand(ctx, name))
				return orig(cmd, args)
			}
		}
		walk(root)
	})
}

// ---------------------------------------------------------------------------
// Rendering through the generated client

// renderAnswer is one renderer answer: image bytes, or JSON (share=true,
// is_async, soft_fail errors).
type renderAnswer struct {
	Bytes       []byte
	ContentType string
	Ext         string
	JSON        json.RawMessage
}

// postRender POSTs a JSON body to a renderer and splits the answer into
// image bytes or JSON.
func postRender(ctx context.Context, c *client.Client, path string, body any) (renderAnswer, error) {
	data, _, err := c.PostQueryWithParamsAndHeaders(ctx, path, nil, body, map[string]string{client.BinaryResponseHeader: "true"})
	if err != nil {
		return renderAnswer{}, err
	}
	if raw, ct, ok := client.UnwrapBinaryResponse(data); ok {
		return renderAnswer{Bytes: raw, ContentType: ct, Ext: extForContent(ct, raw)}, nil
	}
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) > 0 && (trimmed[0] == '{' || trimmed[0] == '[') && json.Valid(trimmed) {
		if e := apiBodyError(trimmed); e != "" {
			return renderAnswer{}, apiErr(fmt.Errorf("%s: %s", path, e))
		}
		return renderAnswer{JSON: json.RawMessage(trimmed)}, nil
	}
	ext := extForContent("", data)
	return renderAnswer{Bytes: []byte(data), Ext: ext}, nil
}

// postJSON POSTs a JSON body to a JSON endpoint (label tools).
func postJSON(ctx context.Context, c *client.Client, path string, body any) (map[string]any, error) {
	data, _, err := c.PostQueryWithParamsAndHeaders(ctx, path, nil, body, nil)
	if err != nil {
		return nil, err
	}
	if e := apiBodyError(data); e != "" {
		return nil, apiErr(fmt.Errorf("%s: %s", path, e))
	}
	return decodeObject(data)
}

// writeOutputFile writes bytes to a user-chosen path, creating parents.
func writeOutputFile(path string, b []byte) error {
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o750); err != nil {
			return fmt.Errorf("creating %s: %w", dir, err)
		}
	}
	if err := os.WriteFile(path, b, 0o644); err != nil { // #nosec G306 -- user-requested output image
		return fmt.Errorf("writing %s: %w", path, err)
	}
	return nil
}

// ---------------------------------------------------------------------------
// Errors

// httpStatusOf returns the HTTP status of an API error, or 0.
func httpStatusOf(err error) int {
	var apiE *client.APIError
	if errors.As(err, &apiE) {
		return apiE.StatusCode
	}
	var rl *platform.RateLimitedError
	if errors.As(err, &rl) {
		return http.StatusTooManyRequests
	}
	var ce *cliError
	if errors.As(err, &ce) && ce.code == 7 {
		return http.StatusTooManyRequests
	}
	return 0
}

// apiBodyError returns the "error" field of a JSON object body, if any.
func apiBodyError(body []byte) string {
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return ""
	}
	var m map[string]any
	if json.Unmarshal(trimmed, &m) != nil {
		return ""
	}
	s, _ := m["error"].(string)
	return strings.TrimSpace(s)
}

// apiErrorText returns the API's own error message when there is one.
func apiErrorText(err error) string {
	var apiE *client.APIError
	if errors.As(err, &apiE) {
		if e := apiBodyError([]byte(apiE.Body)); e != "" {
			return fmt.Sprintf("HTTP %d: %s", apiE.StatusCode, e)
		}
		return fmt.Sprintf("HTTP %d", apiE.StatusCode)
	}
	if err == nil {
		return ""
	}
	return err.Error()
}

// isFatalAPIError reports errors that repeat on every following call (bad
// key, no credits, rate limit after retries), so fan-out commands stop.
func isFatalAPIError(err error) bool {
	switch httpStatusOf(err) {
	case 401, 402, 429:
		return true
	}
	return strings.Contains(strings.ToLower(err.Error()), "rate limit")
}

// cqClassify adds ChartQuery-specific guidance to API errors, then falls
// back to the generated classifier.
func cqClassify(err error) error {
	if err == nil {
		return nil
	}
	var typed *cliError
	if errors.As(err, &typed) {
		return err
	}
	msg := err.Error()
	lower := strings.ToLower(msg)
	switch {
	case strings.Contains(msg, "HTTP 401") && strings.Contains(lower, "rate limit"):
		return rateLimitErr(fmt.Errorf("%w\nhint: ChartQuery's rate limit; retry later or lower --concurrency", err))
	case strings.Contains(msg, "HTTP 402"):
		return apiErr(fmt.Errorf("%w\nhint: the account is out of credits; 'chartquery-pp-cli usage --select credits' shows the balance", err))
	case strings.Contains(msg, "HTTP 403") && strings.Contains(msg, "/v1/stats"):
		return apiErr(fmt.Errorf("%w\nhint: engine statistics are a per-account feature; this account does not include /v1/stats", err))
	case strings.Contains(msg, "HTTP 410"):
		return notFoundErr(fmt.Errorf("%w\nhint: the share expired (shares live 3 days); render again with 'chartquery-pp-cli plot --share'", err))
	}
	return classifyAPIErrorOnly(err)
}

// ---------------------------------------------------------------------------
// JSON helpers

// anyString renders a JSON scalar as text (numbers without exponent).
func anyString(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case json.Number:
		return x.String()
	case bool:
		return strconv.FormatBool(x)
	}
	return ""
}

func anyFloat(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case int:
		return float64(x), true
	case int64:
		return float64(x), true
	case json.Number:
		f, err := x.Float64()
		return f, err == nil
	}
	return 0, false
}

func jsonString(m map[string]any, key string) string { return anyString(m[key]) }

// jsonPath walks nested keys separated by "." or "/".
func jsonPath(m map[string]any, path string) any {
	var cur any = m
	for _, k := range strings.FieldsFunc(path, func(r rune) bool { return r == '.' || r == '/' }) {
		obj, ok := cur.(map[string]any)
		if !ok {
			return nil
		}
		cur = obj[k]
	}
	return cur
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func decodeObject(data []byte) (map[string]any, error) {
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("parsing response: %w", err)
	}
	if m == nil {
		return nil, fmt.Errorf("parsing response: not a JSON object")
	}
	return m, nil
}

// ---------------------------------------------------------------------------
// Jobs

var terminalJobStatuses = map[string]bool{"CompletedJob": true, "Error": true, "NotFound": true, "BadRequest": true}

type cqJob struct {
	ID          string          `json:"id"`
	Status      string          `json:"status"`
	Success     *bool           `json:"success"`
	Progress    int             `json:"progress"`
	Endpoint    string          `json:"endpoint,omitempty"`
	CreatedAt   string          `json:"created_at,omitempty"`
	CompletedAt string          `json:"completed_at,omitempty"`
	DurationMS  float64         `json:"duration_ms,omitempty"`
	Result      json.RawMessage `json:"result,omitempty"`
	Error       string          `json:"error,omitempty"`
}

func jobFromAPI(data []byte) (cqJob, error) {
	m, err := decodeObject(data)
	if err != nil {
		return cqJob{}, err
	}
	j := cqJob{
		ID:          firstNonEmpty(jsonString(m, "id"), jsonString(m, "job_id")),
		Status:      jsonString(m, "status"),
		Endpoint:    jsonString(m, "endpoint"),
		CreatedAt:   jsonString(m, "created_at"),
		CompletedAt: jsonString(m, "completed_at"),
		Error:       jsonString(m, "error"),
	}
	if p, ok := anyFloat(m["progress"]); ok {
		j.Progress = int(p)
	}
	if d, ok := anyFloat(m["duration_ms"]); ok {
		j.DurationMS = d
	}
	if b, ok := m["success"].(bool); ok {
		j.Success = &b
	}
	if res, ok := m["result"]; ok && res != nil {
		raw, _ := json.Marshal(res)
		j.Result = raw
		if s, isStr := res.(string); isStr && j.Status != "CompletedJob" && j.Error == "" {
			j.Error = s
		}
	}
	if j.ID == "" {
		return j, fmt.Errorf("job response has no id")
	}
	return j, nil
}

var errJobWaitTimeout = errors.New("job did not finish before the wait timeout")

// waitForJob polls GET /v1/jobs/{id} (free) until a terminal status, backing
// off 1.5x from interval up to 30s. Progress lines go to stderr unless quiet.
func waitForJob(ctx context.Context, c *client.Client, id string, interval, timeout time.Duration, quiet bool, stderr io.Writer) (cqJob, error) {
	if interval <= 0 {
		interval = time.Second
	}
	if timeout <= 0 {
		timeout = 10 * time.Minute
	}
	started := time.Now()
	last := ""
	for {
		data, err := c.GetNoCache(withCommand(ctx, "wait"), replacePathParam("/v1/jobs/{id}", "id", id), nil)
		if err != nil {
			return cqJob{}, err
		}
		j, err := jobFromAPI(data)
		if err != nil {
			return j, err
		}
		line := firstNonEmpty(j.Status, "Queued")
		if !terminalJobStatuses[j.Status] {
			line = fmt.Sprintf("%s %d%%", line, j.Progress)
		}
		if !quiet && stderr != nil && line != last {
			fmt.Fprintf(stderr, "job %s: %s\n", id, line)
			last = line
		}
		if terminalJobStatuses[j.Status] {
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
		if interval > 30*time.Second {
			interval = 30 * time.Second
		}
	}
}

// jobOutcomeErr maps a terminal non-success status to a typed exit code.
func jobOutcomeErr(j cqJob) error {
	switch j.Status {
	case "CompletedJob":
		if j.Success != nil && !*j.Success {
			return apiErr(fmt.Errorf("job %s completed without a result: %s", j.ID, firstNonEmpty(j.Error, "no detail")))
		}
	case "NotFound":
		return notFoundErr(fmt.Errorf("job %s: not found: %s", j.ID, firstNonEmpty(j.Error, "unknown job id")))
	case "BadRequest":
		return usageErr(fmt.Errorf("job %s: ChartQuery rejected the request: %s", j.ID, firstNonEmpty(j.Error, "bad request")))
	case "Error":
		return apiErr(fmt.Errorf("job %s failed: %s", j.ID, firstNonEmpty(j.Error, "no detail")))
	}
	return nil
}

// ---------------------------------------------------------------------------
// Usage

type usageInfo struct {
	Remaining   int64  `json:"remaining"`
	Consumed    int64  `json:"consumed"`
	Given       int64  `json:"given"`
	PercentUsed int64  `json:"percent_used"`
	PeriodStart string `json:"period_start,omitempty"`
	PeriodEnd   string `json:"period_end,omitempty"`
}

// fetchUsage reads the live balance and period from GET /v1/usage (free).
func fetchUsage(ctx context.Context, c *client.Client, command string) (usageInfo, error) {
	data, err := c.GetNoCache(withCommand(ctx, command), "/v1/usage", nil)
	if err != nil {
		return usageInfo{}, err
	}
	m, err := decodeObject(data)
	if err != nil {
		return usageInfo{}, err
	}
	num := func(paths ...string) (int64, bool) {
		for _, p := range paths {
			if v, ok := anyFloat(jsonPath(m, p)); ok {
				return int64(v), true
			}
		}
		return 0, false
	}
	u := usageInfo{PeriodStart: anyString(jsonPath(m, "period/start")), PeriodEnd: firstNonEmpty(anyString(jsonPath(m, "period/end")), jsonString(m, "renewal_date"))}
	var ok bool
	if u.Remaining, ok = num("credits/remaining", "remaining", "subscription/remaining"); !ok {
		return u, fmt.Errorf("usage response has no remaining credits")
	}
	u.Consumed, _ = num("credits/consumed", "total_used", "subscription/used")
	u.Given, _ = num("credits/given", "subscription/total")
	u.PercentUsed, _ = num("credits/percent_used", "subscription/percent_used")
	return u, nil
}
