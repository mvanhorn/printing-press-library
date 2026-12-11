// Copyright 2026 Josselin and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

// Captures and page documents in the local store: canonical capture options
// (so identical captures can be reused), the blob folder that keeps capture
// bytes, document fields, file naming and the pixel diff.

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	_ "image/jpeg" // decoders for capture dimensions and pixel diffs
	"image/png"
	"mime"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/mvanhorn/printing-press-library/library/developer-tools/capturekit/internal/store"
)

// ---------------------------------------------------------------------------
// Capture options

// optionNoise are params that do not change the captured pixels: the target
// URL itself, delivery (S3), server cache, projection and transport flags.
// The proxy is listed so its raw value (often with credentials) is never
// stored; withProxyID puts a private hash of it back into the identity.
var optionNoise = map[string]bool{
	"url": true, "fields": true, "is_async": true, "soft_fail": true, "cache": true, "cache_ttl": true,
	"proxy": true, "s3_secret_key": true, "s3_access_key_id": true, "s3_bucket": true, "s3_object_key": true,
	"s3_region": true, "storage_endpoint": true, "s3_url": true,
}

// captureDefaults are the API defaults; a param equal to its default is
// dropped so "format=png" and no format hash the same.
var captureDefaults = map[string]string{
	"format": "png", "full_page": "false", "full_page_scroll": "false", "full_page_scroll_duration": "400",
	"viewport_width": "1280", "viewport_height": "1024", "scale_factor": "1", "image_quality": "80",
	"remove_cookie_banners": "false", "remove_ads": "false", "delay": "0",
}

// canonicalCaptureOptions returns the options that shape a capture, with
// defaults, noise and empty values removed and "jpg" folded into "jpeg".
func canonicalCaptureOptions(params map[string]string) map[string]string {
	out := map[string]string{}
	for k, v := range params {
		k = strings.ToLower(strings.TrimSpace(k))
		v = strings.TrimSpace(v)
		if v == "" || optionNoise[k] {
			continue
		}
		if k == "format" {
			v = strings.ToLower(v)
			if v == "jpg" {
				v = "jpeg"
			}
		}
		if d, ok := captureDefaults[k]; ok && strings.EqualFold(d, v) {
			continue
		}
		out[k] = v
	}
	return withProxyID(out, params)
}

// proxyIDKey holds a private hash of the proxy in a capture's or document's
// identity: a page fetched through another proxy (another country, another
// price) is another result, but the proxy URL and its credentials are never
// stored.
const proxyIDKey = "proxy_id"

// proxyID returns the identity hash of a proxy value, "" for none.
func proxyID(v string) string {
	v = strings.TrimSpace(v)
	if v == "" {
		return ""
	}
	return sha256Hex([]byte("capturekit-pp-cli proxy\x00" + v))[:16]
}

// withProxyID adds proxy_id to opts when params name a proxy, or when the
// running command was given --proxy (the hook keeps that value out of the
// request params). It returns opts.
func withProxyID(opts, params map[string]string) map[string]string {
	v := ""
	for k, pv := range params {
		if strings.EqualFold(strings.TrimSpace(k), "proxy") && strings.TrimSpace(pv) != "" {
			v = pv
		}
	}
	if v == "" {
		stashMu.Lock()
		v = stashedParams["proxy"]
		stashMu.Unlock()
	}
	if id := proxyID(v); id != "" {
		opts[proxyIDKey] = id
	}
	return opts
}

// identityParams are the stored, comparable params of a call: cleanParams
// (no secrets) plus proxy_id.
func identityParams(params map[string]string) map[string]string {
	return withProxyID(cleanParams(params), params)
}

// captureOptionsHash identifies a capture by its canonical URL and options.
func captureOptionsHash(pageURL string, opts map[string]string) string {
	keys := make([]string, 0, len(opts))
	for k := range opts {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	b.WriteString(canonicalURL(pageURL))
	for _, k := range keys {
		b.WriteString("\n" + k + "=" + opts[k])
	}
	sum := sha256.Sum256([]byte(b.String()))
	return hex.EncodeToString(sum[:])
}

// captureFormat returns the normalized output format of a param set.
func captureFormat(opts map[string]string) string {
	if f := opts["format"]; f != "" {
		return f
	}
	return "png"
}

func isBinaryContent(ct string) bool {
	mt, _, _ := mime.ParseMediaType(ct)
	mt = strings.ToLower(mt)
	return strings.HasPrefix(mt, "image/") || mt == "application/pdf" || mt == "application/octet-stream"
}

// extForContent picks a file extension from the response type, falling back
// to the requested format.
func extForContent(ct, format string) string {
	mt, _, _ := mime.ParseMediaType(ct)
	switch strings.ToLower(mt) {
	case "image/png":
		return "png"
	case "image/jpeg", "image/jpg":
		return "jpg"
	case "image/webp":
		return "webp"
	case "application/pdf":
		return "pdf"
	}
	switch format {
	case "jpeg", "jpg":
		return "jpg"
	case "":
		return "png"
	}
	return format
}

// ---------------------------------------------------------------------------
// Captures

type captureRow struct {
	ID          int64             `json:"id"`
	At          string            `json:"captured_at"`
	URL         string            `json:"url"`
	Host        string            `json:"host"`
	OptionsHash string            `json:"options_hash"`
	Options     map[string]string `json:"options"`
	Format      string            `json:"format"`
	Device      string            `json:"device,omitempty"`
	ContentType string            `json:"content_type"`
	Bytes       int64             `json:"bytes"`
	SHA256      string            `json:"sha256"`
	Width       int               `json:"width,omitempty"`
	Height      int               `json:"height,omitempty"`
	BlobPath    string            `json:"blob_path"`
	Command     string            `json:"command,omitempty"`
}

// blobDir is the folder beside the database that keeps capture bytes.
func blobDir() string { return filepath.Join(filepath.Dir(ckDBPath()), "captures") }

// writeBlob stores bytes by content hash (deduplicated) and returns the path.
func writeBlob(sum, ext string, body []byte) (string, error) {
	dir := filepath.Join(blobDir(), sum[:2])
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("creating capture folder: %w", err)
	}
	p := filepath.Join(dir, sum+"."+ext)
	if st, err := os.Stat(p); err == nil && st.Size() == int64(len(body)) {
		return p, nil
	}
	tmp, err := os.CreateTemp(dir, sum+".*.tmp")
	if err != nil {
		return "", fmt.Errorf("writing capture: %w", err)
	}
	_, werr := tmp.Write(body)
	cerr := tmp.Close()
	if werr != nil || cerr != nil {
		_ = os.Remove(tmp.Name())
		return "", fmt.Errorf("writing capture: %v", firstErr(werr, cerr))
	}
	if err := os.Rename(tmp.Name(), p); err != nil {
		_ = os.Remove(tmp.Name())
		return "", fmt.Errorf("writing capture: %w", err)
	}
	return p, nil
}

func firstErr(errs ...error) error {
	for _, e := range errs {
		if e != nil {
			return e
		}
	}
	return nil
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// saveCapture keeps the bytes in the blob folder and records a ck_captures row.
func saveCapture(ctx context.Context, db *store.Store, params map[string]string, contentType string, body []byte, command string) (captureRow, error) {
	pageURL := canonicalURL(params["url"])
	opts := canonicalCaptureOptions(params)
	row := captureRow{
		At: nowTS(), URL: storeURL(pageURL), Host: hostOf(pageURL), Options: opts,
		OptionsHash: captureOptionsHash(pageURL, opts), Format: captureFormat(opts), Device: opts["device"],
		ContentType: contentType, Bytes: int64(len(body)), SHA256: sha256Hex(body), Command: command,
	}
	if cfg, _, err := image.DecodeConfig(bytes.NewReader(body)); err == nil {
		row.Width, row.Height = cfg.Width, cfg.Height
	}
	p, err := writeBlob(row.SHA256, extForContent(contentType, row.Format), body)
	if err != nil {
		return row, err
	}
	row.BlobPath = p
	optsJSON, _ := json.Marshal(opts)
	res, err := db.DB().ExecContext(ctx, `INSERT INTO ck_captures
		(at, url, host, options_hash, options_json, format, device, content_type, bytes, sha256, width, height, blob_path, command)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		row.At, row.URL, row.Host, row.OptionsHash, string(optsJSON), row.Format, row.Device, row.ContentType,
		row.Bytes, row.SHA256, row.Width, row.Height, row.BlobPath, row.Command)
	if err != nil {
		return row, fmt.Errorf("recording capture locally: %w", err)
	}
	row.ID, _ = res.LastInsertId()
	return row, nil
}

const captureCols = `id, at, url, host, options_hash, options_json, format, device, content_type, bytes, sha256, width, height, blob_path, command`

func scanCaptures(rows *sql.Rows) ([]captureRow, error) {
	out := make([]captureRow, 0)
	for rows.Next() {
		var r captureRow
		var optsJSON sql.NullString
		if err := rows.Scan(&r.ID, &r.At, &r.URL, &r.Host, &r.OptionsHash, &optsJSON, &r.Format, &r.Device,
			&r.ContentType, &r.Bytes, &r.SHA256, &r.Width, &r.Height, &r.BlobPath, &r.Command); err != nil {
			_ = rows.Close()
			return nil, err
		}
		r.Options = map[string]string{}
		_ = json.Unmarshal([]byte(optsJSON.String), &r.Options)
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	return out, rows.Close()
}

// findReusableCapture returns the newest capture with the same URL and
// options within maxAge whose bytes are still on disk.
func findReusableCapture(ctx context.Context, db *store.Store, hash string, maxAge time.Duration) (captureRow, bool) {
	if db == nil || maxAge <= 0 {
		return captureRow{}, false
	}
	rows, err := db.DB().QueryContext(ctx, `SELECT `+captureCols+` FROM ck_captures
		WHERE options_hash = ? AND at >= ? ORDER BY at DESC LIMIT 5`, hash, tsBefore(maxAge))
	if err != nil {
		return captureRow{}, false
	}
	list, err := scanCaptures(rows)
	if err != nil {
		return captureRow{}, false
	}
	for _, r := range list {
		if st, err := os.Stat(r.BlobPath); err == nil && st.Size() == r.Bytes {
			return r, true
		}
	}
	return captureRow{}, false
}

// recentCaptures returns up to n captures of a URL, newest first; with a
// non-empty hash only captures with those exact options.
func recentCaptures(ctx context.Context, db *store.Store, pageURL, hash string, n int) ([]captureRow, error) {
	if db == nil {
		return make([]captureRow, 0), nil
	}
	q := `SELECT ` + captureCols + ` FROM ck_captures WHERE url = ?`
	args := []any{storeURL(pageURL)}
	if hash != "" {
		q += ` AND options_hash = ?`
		args = append(args, hash)
	}
	q += ` ORDER BY at DESC, id DESC LIMIT ?`
	args = append(args, n)
	rows, err := db.DB().QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	return scanCaptures(rows)
}

// ---------------------------------------------------------------------------
// Documents

type docRow struct {
	ID      int64             `json:"id"`
	At      string            `json:"fetched_at"`
	Kind    string            `json:"kind"`
	URL     string            `json:"url"`
	Host    string            `json:"host"`
	Options map[string]string `json:"options,omitempty"`
	SHA256  string            `json:"sha256"`
	Title   string            `json:"title,omitempty"`
	Summary string            `json:"summary,omitempty"`
	Body    json.RawMessage   `json:"-"`
	Command string            `json:"command,omitempty"`
}

// docFields picks a title and a summary for history and search.
func docFields(kind string, m map[string]any) (title, summary string) {
	switch kind {
	case "content":
		return stringAt(m, "data.metadata.title"), stringAt(m, "data.metadata.description")
	case "analyze":
		s := stringAt(m, "data.summary")
		t := s
		if r := []rune(t); len(r) > 90 {
			t = string(r[:90]) + "…"
		}
		return t, s
	}
	return "", ""
}

// saveDocument records a content or analyze answer for a URL.
func saveDocument(ctx context.Context, db *store.Store, kind string, params map[string]string, body []byte, command string) (docRow, error) {
	m, err := decodeObject(body)
	if err != nil {
		return docRow{}, err
	}
	canon, _ := json.Marshal(m["data"])
	pageURL := canonicalURL(params["url"])
	opts := map[string]string{}
	for k, v := range identityParams(params) {
		if k != "url" && !optionNoise[k] {
			opts[k] = v
		}
	}
	row := docRow{At: nowTS(), Kind: kind, URL: storeURL(pageURL), Host: hostOf(pageURL), Options: opts, SHA256: sha256Hex(canon), Body: body, Command: command}
	row.Title, row.Summary = docFields(kind, m)
	optsJSON, _ := json.Marshal(opts)
	res, err := db.DB().ExecContext(ctx, `INSERT INTO ck_documents
		(at, kind, url, host, options_json, sha256, title, summary, body, command) VALUES (?,?,?,?,?,?,?,?,?,?)`,
		row.At, row.Kind, row.URL, row.Host, string(optsJSON), row.SHA256, row.Title, row.Summary, string(body), row.Command)
	if err != nil {
		return row, fmt.Errorf("recording %s document locally: %w", kind, err)
	}
	row.ID, _ = res.LastInsertId()
	return row, nil
}

const docCols = `id, at, kind, url, host, options_json, sha256, title, summary, body, command`

func scanDocs(rows *sql.Rows) ([]docRow, error) {
	out := make([]docRow, 0)
	for rows.Next() {
		var r docRow
		var optsJSON, body sql.NullString
		if err := rows.Scan(&r.ID, &r.At, &r.Kind, &r.URL, &r.Host, &optsJSON, &r.SHA256, &r.Title, &r.Summary, &body, &r.Command); err != nil {
			_ = rows.Close()
			return nil, err
		}
		r.Options = map[string]string{}
		_ = json.Unmarshal([]byte(optsJSON.String), &r.Options)
		r.Body = json.RawMessage(body.String)
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	return out, rows.Close()
}

// recentDocuments returns up to n documents of one kind for a URL, newest first.
func recentDocuments(ctx context.Context, db *store.Store, kind, pageURL string, n int) ([]docRow, error) {
	if db == nil {
		return make([]docRow, 0), nil
	}
	rows, err := db.DB().QueryContext(ctx, `SELECT `+docCols+` FROM ck_documents
		WHERE kind = ? AND url = ? ORDER BY at DESC, id DESC LIMIT ?`, kind, storeURL(pageURL), n)
	if err != nil {
		return nil, err
	}
	return scanDocs(rows)
}

// recordChange stores a detected visual or content change.
func recordChange(ctx context.Context, db *store.Store, kind, pageURL string, prevID, curID int64, score float64, detail any) {
	if db == nil {
		return
	}
	raw, _ := json.Marshal(detail)
	if _, err := db.DB().ExecContext(context.WithoutCancel(ctx), `INSERT INTO ck_changes
		(at, kind, url, host, previous_id, current_id, score, detail_json) VALUES (?,?,?,?,?,?,?,?)`,
		nowTS(), kind, storeURL(pageURL), hostOf(pageURL), prevID, curID, score, string(raw)); err != nil {
		fmt.Fprintf(os.Stderr, "warning: recording change locally: %v\n", err)
	}
}

// ---------------------------------------------------------------------------
// File naming

var slugUnsafe = regexp.MustCompile(`[^a-z0-9]+`)

// urlPathSlug turns a URL's path into a file-name part followed by a short
// hash of the whole canonical URL, so URLs whose host, path or query fold to
// the same slug (a.b.example and a-b.example, ?id=1 and ?id=2) never share a
// file name.
func urlPathSlug(pageURL string, u *url.URL, max int, fallback string) string {
	slug := fallback
	if u != nil {
		slug = firstNonEmpty(slugify(u.Path, max), fallback)
	}
	return slug + "-" + sha256Hex([]byte(canonicalURL(pageURL)))[:8]
}

// slugify keeps lowercase letters and digits, joined by single dashes.
func slugify(s string, max int) string {
	s = strings.Trim(slugUnsafe.ReplaceAllString(strings.ToLower(s), "-"), "-")
	if max > 0 && len(s) > max {
		s = strings.Trim(s[:max], "-")
	}
	return s
}

// captureFileName builds "<host>_<path>-<hash>_<variant>.<ext>", for example
// capturekit-dev_pricing-1a2b3c4d_iphone-14-pro.png; hash is the first 8
// hex characters of the SHA-256 of the canonical URL. variant is the device,
// a WIDTHxHEIGHT viewport or "desktop"; "-full" marks full-page captures.
func captureFileName(pageURL string, opts map[string]string, ext string) string {
	u, _ := url.Parse(canonicalURL(pageURL))
	hostPart := "site"
	if u != nil {
		hostPart = firstNonEmpty(slugify(strings.TrimPrefix(u.Hostname(), "www."), 60), hostPart)
	}
	pathPart := urlPathSlug(pageURL, u, 60, "home")
	variant := "desktop"
	switch {
	case opts["device"] != "":
		variant = slugify(opts["device"], 40)
	case opts["viewport_width"] != "" || opts["viewport_height"] != "":
		variant = firstNonEmpty(slugify(opts["viewport_width"], 8), "1280") + "x" + firstNonEmpty(slugify(opts["viewport_height"], 8), "1024")
	}
	if opts["full_page"] == "true" {
		variant += "-full"
	}
	if opts["selector"] != "" {
		variant += "-" + firstNonEmpty(slugify(opts["selector"], 24), "element")
	}
	return hostPart + "_" + pathPart + "_" + variant + "." + ext
}

// copyFile writes src to dst (creating parent folders) and returns the size.
func copyFile(src, dst string) (int64, error) {
	b, err := os.ReadFile(filepath.Clean(src))
	if err != nil {
		return 0, err
	}
	if err := writeOutputFile(dst, b); err != nil {
		return 0, err
	}
	return int64(len(b)), nil
}

// writeOutputFile writes a user-visible file, creating parent folders.
func writeOutputFile(dst string, b []byte) error {
	if dir := filepath.Dir(dst); dir != "" && dir != "." {
		// #nosec G301 -- user-requested output folder; the user's umask applies
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("creating %s: %w", dir, err)
		}
	}
	// #nosec G306 G703 -- dst is the output path the user asked for (--output/--dir); captures and Markdown are meant to be readable
	if err := os.WriteFile(dst, b, 0o644); err != nil {
		return fmt.Errorf("writing %s: %w", dst, err)
	}
	return nil
}

// ---------------------------------------------------------------------------
// Pixel diff

// pixelDiff compares two PNG or JPEG captures. It returns the share of
// pixels whose color moved by more than tolerance (0-255 per channel), or
// ok=false when either image cannot be decoded (WebP, PDF). Images with
// different sizes count as fully changed.
func pixelDiff(a, b []byte, tolerance uint8) (ratio float64, mask image.Image, note string, ok bool) {
	ia, _, errA := image.Decode(bytes.NewReader(a))
	ib, _, errB := image.Decode(bytes.NewReader(b))
	if errA != nil || errB != nil {
		return 0, nil, "pixel comparison needs PNG or JPEG captures; compared file hashes only", false
	}
	ra, rb := ia.Bounds(), ib.Bounds()
	if ra.Dx() != rb.Dx() || ra.Dy() != rb.Dy() {
		return 1, nil, fmt.Sprintf("dimensions changed from %dx%d to %dx%d", ra.Dx(), ra.Dy(), rb.Dx(), rb.Dy()), true
	}
	w, h := ra.Dx(), ra.Dy()
	if w == 0 || h == 0 {
		return 0, nil, "empty image", true
	}
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	changed := 0
	tol := uint32(tolerance) * 257
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			r1, g1, b1, a1 := ia.At(ra.Min.X+x, ra.Min.Y+y).RGBA()
			r2, g2, b2, a2 := ib.At(rb.Min.X+x, rb.Min.Y+y).RGBA()
			if absDiff(r1, r2) > tol || absDiff(g1, g2) > tol || absDiff(b1, b2) > tol || absDiff(a1, a2) > tol {
				changed++
				out.Set(x, y, color.RGBA{R: 255, A: 255})
				continue
			}
			// Unchanged pixels: a faded gray copy of the new capture.
			avg := ((r2 + g2 + b2) / 3) >> 8
			if avg > 255 {
				avg = 255
			}
			gray := uint8(avg) // #nosec G115 -- avg is clamped to 0-255 just above
			fade := 255 - (255-gray)/4
			out.Set(x, y, color.RGBA{R: fade, G: fade, B: fade, A: 255})
		}
	}
	return float64(changed) / float64(w*h), out, "", true
}

func absDiff(a, b uint32) uint32 {
	if a > b {
		return a - b
	}
	return b - a
}

// encodePNG renders an image as PNG bytes.
func encodePNG(img image.Image) ([]byte, error) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// ---------------------------------------------------------------------------
// Content documents

// contentLinks returns the internal, external and social link sets.
func contentLinks(m map[string]any) map[string][]string {
	return map[string][]string{
		"internal": stringsAt(m, "data.links.internal"),
		"external": stringsAt(m, "data.links.external"),
		"social":   stringsOf(jsonKeys(m, "data", "links", "social")),
	}
}

// contentMarkdown finds the Markdown body of a content answer made with
// include_markdown=true.
func contentMarkdown(m map[string]any) string {
	for _, p := range []string{"data.markdown", "data.content.markdown", "data.md", "markdown", "data.content"} {
		if s := stringAt(m, p); strings.TrimSpace(s) != "" {
			return s
		}
	}
	return ""
}

// setDiff returns the items only in b (added) and only in a (removed), sorted.
func setDiff(a, b []string) (added, removed []string) {
	inA, inB := map[string]bool{}, map[string]bool{}
	for _, v := range a {
		inA[v] = true
	}
	for _, v := range b {
		inB[v] = true
	}
	added, removed = make([]string, 0), make([]string, 0)
	for v := range inB {
		if !inA[v] {
			added = append(added, v)
		}
	}
	for v := range inA {
		if !inB[v] {
			removed = append(removed, v)
		}
	}
	sort.Strings(added)
	sort.Strings(removed)
	return added, removed
}

// plainContentDocs returns the newest n content answers for a URL fetched
// without extra options, the shape page-diff itself requests; answers made
// with include_markdown, batch --param and the like are not comparable.
func plainContentDocs(ctx context.Context, db *store.Store, pageURL string, n int) ([]docRow, error) {
	docs, err := recentDocuments(ctx, db, "content", pageURL, 50)
	if err != nil {
		return nil, err
	}
	out := make([]docRow, 0, n)
	for _, d := range docs {
		if len(out) == n {
			break
		}
		if sameStringMap(d.Options, map[string]string{}) {
			out = append(out, d)
		}
	}
	return out, nil
}
