// Copyright 2026 Josselin and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

// Shared CaptureKit pieces for the novel commands: the local store, the
// request ledger (every billable call with the credit it cost), the
// recording transport that files captures and page documents, S3 secret
// handling, job polling and small JSON helpers.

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
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/developer-tools/capturekit/internal/client"
	"github.com/mvanhorn/printing-press-library/library/developer-tools/capturekit/internal/cliutil"
	"github.com/mvanhorn/printing-press-library/library/developer-tools/capturekit/internal/store"
)

const ckStoreName = "capturekit-pp-cli"

// tsLayout is fixed width, so text order is time order in SQLite.
const tsLayout = "2006-01-02T15:04:05.000000000Z"

func nowTS() string                   { return time.Now().UTC().Format(tsLayout) }
func tsBefore(d time.Duration) string { return time.Now().Add(-d).UTC().Format(tsLayout) }
func ckDBPath() string                { return defaultDBPath(ckStoreName) }

// ---------------------------------------------------------------------------
// Local store

var (
	ckStoreMu   sync.Mutex
	ckStores    = map[string]*store.Store{}
	ckStoreErrs = map[string]error{}
)

// writeThroughSuppressed is set while a typed capture or website command
// runs: the generated write-through cache cannot key binary or HTML answers
// and would warn on every call, so it is turned off for those commands while
// this CLI's own recorder keeps filing captures and ledger rows.
var writeThroughSuppressed atomic.Bool

// ckLocalDisabled is localDataDisabled, ignoring the temporary switch above.
func ckLocalDisabled() bool { return localDataDisabled() && !writeThroughSuppressed.Load() }

// ckStore returns the process-wide local store, opened (and migrated) once
// per database path. It returns nil when local data is disabled, under the
// mock verifier, or when the store cannot be opened (reported once on
// stderr). Callers treat nil as "no local history".
func ckStore(ctx context.Context) *store.Store {
	if ckLocalDisabled() || cliutil.IsVerifyEnv() {
		return nil
	}
	path := ckDBPath()
	ckStoreMu.Lock()
	defer ckStoreMu.Unlock()
	if db, ok := ckStores[path]; ok {
		return db
	}
	if _, failed := ckStoreErrs[path]; failed {
		return nil
	}
	db, err := store.OpenWithContext(context.WithoutCancel(ctx), path)
	if err != nil {
		if !strings.Contains(strings.ToLower(err.Error()), "locked") {
			ckStoreErrs[path] = err
		}
		fmt.Fprintf(os.Stderr, "warning: local history unavailable: %v\n", err)
		return nil
	}
	ckStores[path] = db
	return db
}

// ckStoreIfPresent is ckStore for read-only commands: it returns nil
// without creating a database when none exists yet.
func ckStoreIfPresent(ctx context.Context) *store.Store {
	if ckLocalDisabled() || cliutil.IsVerifyEnv() {
		return nil
	}
	if _, err := os.Stat(ckDBPath()); err != nil {
		return nil
	}
	return ckStore(ctx)
}

// ---------------------------------------------------------------------------
// Prices

// creditsForPath is the published per-call price of an API path: 1 credit
// for capture, content, analyze and the crawler; jobs, usage and stats are free.
func creditsForPath(p string) int {
	switch p {
	case "/v1/capture", "/v1/content", "/v1/analyze", "/v1/website/crawler":
		return 1
	}
	return 0
}

// ---------------------------------------------------------------------------
// Secrets

const (
	s3SecretEnv = "CAPTUREKIT_S3_SECRET_KEY" // #nosec G101 -- env var name, not a credential value
	s3AccessEnv = "CAPTUREKIT_S3_ACCESS_KEY_ID"
)

// secretParamNames are query parameters whose values never reach the
// ledger, errors or output.
var secretParamNames = map[string]bool{"s3_secret_key": true, "s3_access_key_id": true, "proxy": true,
	"api_key": true, "apikey": true, "x-api-key": true, "token": true}

var (
	stashMu       sync.Mutex
	stashedParams = map[string]string{}
)

// stashSecretParam keeps an S3 credential given on the command line out of
// the generated command's params (and so out of dry-run output and error
// text); the transport adds it to the outgoing request only.
func stashSecretParam(name, value string) {
	stashMu.Lock()
	defer stashMu.Unlock()
	stashedParams[name] = value
}

// underMCP reports whether this process serves MCP tools: the MCP server
// itself (its typed tools call the API in-process) or a CLI child it spawned.
func underMCP() bool {
	return cliutil.IsMCPChildEnv() || os.Getenv("CAPTUREKIT_LEARN_SURFACE") == "mcp"
}

func clearStashedParams() {
	stashMu.Lock()
	defer stashMu.Unlock()
	clear(stashedParams)
}

// s3UploadCredential is the credential attached to an S3 upload: the value
// given on this command line, else the env fallback. A process the MCP server
// spawned never falls back to the env, so an agent cannot write into the
// user's bucket with the user's own keys.
func s3UploadCredential(name string) string {
	if underMCP() {
		stashMu.Lock()
		defer stashMu.Unlock()
		return stashedParams[name]
	}
	return s3CredentialFor(name)
}

// s3CredentialFor returns the stashed flag value, else the env fallback.
func s3CredentialFor(name string) string {
	stashMu.Lock()
	v := stashedParams[name]
	stashMu.Unlock()
	if v != "" {
		return v
	}
	switch name {
	case "s3_secret_key":
		return strings.TrimSpace(os.Getenv(s3SecretEnv))
	case "s3_access_key_id":
		return strings.TrimSpace(os.Getenv(s3AccessEnv))
	}
	return ""
}

// redactParam hides a secret parameter's value, or the credentials inside a
// URL-valued one; other values pass through unchanged.
func redactParam(k, v string) string {
	if secretParamNames[strings.ToLower(k)] {
		return "REDACTED"
	}
	return redactURLSecrets(v)
}

var urlUserinfoPattern = regexp.MustCompile(`((?:^|//)\s*)[^/@\s]+@`)

// redactURLSecrets strips user:password@ and signed query values from a
// URL-valued parameter; other values pass through unchanged.
func redactURLSecrets(v string) string {
	s := strings.TrimSpace(v)
	if !strings.Contains(s, "://") && !strings.HasPrefix(s, "//") {
		return v
	}
	u, err := url.Parse(s)
	if err != nil || u.Host == "" {
		return urlUserinfoPattern.ReplaceAllString(v, "${1}REDACTED@")
	}
	changed := false
	if u.User != nil {
		u.User, changed = nil, true
	}
	q := u.Query()
	for k := range q {
		lk := strings.ToLower(k)
		if strings.HasPrefix(lk, "x-amz-") || strings.HasPrefix(lk, "x-goog-") {
			q.Set(k, "REDACTED")
			changed = true
			continue
		}
		switch lk {
		case "signature", "sig", "access_token", "password", "api_key", "apikey", "token", "client_secret", "secret":
			q.Set(k, "REDACTED")
			changed = true
		}
	}
	if !changed {
		return v
	}
	u.RawQuery = q.Encode()
	return u.String()
}

// cleanParams drops empty and secret params and redacts URL credentials, for
// anything stored or printed.
func cleanParams(params map[string]string) map[string]string {
	out := map[string]string{}
	for k, v := range params {
		if strings.TrimSpace(v) == "" || secretParamNames[strings.ToLower(k)] {
			continue
		}
		out[k] = redactParam(k, v)
	}
	return out
}

func paramsJSON(params map[string]string) string {
	raw, _ := json.Marshal(cleanParams(params))
	return string(raw)
}

var textUserinfoPattern = regexp.MustCompile(`//[^/@\s"']+@`)

// scrubSecrets removes every known secret value (stashed S3 flags, env
// credentials, the proxy) and URL user:password@ parts from text the API may
// have echoed back.
func scrubSecrets(text string) string {
	if text == "" {
		return text
	}
	text = textUserinfoPattern.ReplaceAllString(text, "//REDACTED@")
	for _, name := range []string{"s3_secret_key", "s3_access_key_id", "proxy"} {
		v := s3CredentialFor(name)
		if len(v) < 4 {
			continue
		}
		text = strings.ReplaceAll(text, v, "REDACTED")
		if esc := url.QueryEscape(v); esc != v {
			text = strings.ReplaceAll(text, esc, "REDACTED")
		}
	}
	return text
}

// The capture hook moves --s3-secret-key / --s3-access-key-id values out of
// the generated capture command before it builds its request, so the values
// exist only on the wire (the transport adds them back). For capture and
// website it also turns off the generated write-through cache (see
// writeThroughSuppressed).
func init() {
	registerNovelCommand(func(root *cobra.Command, flags *rootFlags) {
		for _, name := range []string{"capture", "website", "content", "analyze"} {
			c, _, err := root.Find([]string{name})
			if err != nil || c == nil || c.RunE == nil || c.Name() != name {
				continue
			}
			orig := c.RunE
			suppressWriteThrough := name == "capture" || name == "website"
			c.RunE = func(cmd *cobra.Command, args []string) error {
				for flagName, param := range map[string]string{"s3-secret-key": "s3_secret_key", "s3-access-key-id": "s3_access_key_id", "proxy": "proxy"} { // #nosec G101 -- flag and query-parameter names, not credential values
					f := cmd.Flags().Lookup(flagName)
					if f == nil {
						continue
					}
					if v := f.Value.String(); v != "" {
						stashSecretParam(param, v)
						_ = f.Value.Set("")
					}
				}
				defer clearStashedParams()
				if suppressWriteThrough && !localDataDisabled() {
					prev, had := os.LookupEnv(noLocalDataEnvVar)
					writeThroughSuppressed.Store(true)
					_ = os.Setenv(noLocalDataEnvVar, "1")
					defer func() {
						if had {
							_ = os.Setenv(noLocalDataEnvVar, prev)
						} else {
							_ = os.Unsetenv(noLocalDataEnvVar)
						}
						writeThroughSuppressed.Store(false)
					}()
				}
				return orig(cmd, args)
			}
		}
	})
}

// ---------------------------------------------------------------------------
// URLs

// canonicalURL lowercases scheme and host, drops default ports, user info
// and the fragment, adds https:// when the scheme is missing and "/" for an
// empty path, so one page maps to one history key.
func canonicalURL(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil || u.Host == "" {
		return strings.TrimSpace(raw)
	}
	u.Scheme = strings.ToLower(u.Scheme)
	host := strings.ToLower(u.Hostname())
	port := u.Port()
	if (u.Scheme == "https" && port == "443") || (u.Scheme == "http" && port == "80") {
		port = ""
	}
	if port != "" {
		host += ":" + port
	}
	u.Host = host
	u.Fragment, u.RawFragment = "", ""
	u.User = nil
	if u.Path == "" {
		u.Path = "/"
	}
	return u.String()
}

// storeURL is the form of a page URL kept in the store, manifests and front
// matter: canonical, with signed query values (X-Amz-*, token, sig...)
// redacted, so a presigned link never lands on disk as a working credential.
func storeURL(raw string) string { return redactURLSecrets(canonicalURL(raw)) }

// urlKey identifies a page URL exactly, signed query values included,
// without storing them: the first 16 hex chars of its SHA-256.
func urlKey(raw string) string { return sha256Hex([]byte(canonicalURL(raw)))[:16] }

// hostOf returns the lowercase host of a URL, without "www.".
func hostOf(raw string) string {
	u, err := url.Parse(canonicalURL(raw))
	if err != nil {
		return ""
	}
	return strings.TrimPrefix(u.Hostname(), "www.")
}

// validTargetURL checks a page URL given on the command line.
func validTargetURL(raw string) (string, error) {
	c := canonicalURL(raw)
	u, err := url.Parse(c)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") || !strings.Contains(u.Hostname(), ".") {
		return "", usageErr(fmt.Errorf("invalid URL %q: use an http or https page address such as https://capturekit.dev", raw))
	}
	return c, nil
}

// ---------------------------------------------------------------------------
// Ledger

type requestRow struct {
	ID          int64             `json:"id"`
	At          string            `json:"at"`
	Path        string            `json:"path"`
	Params      map[string]string `json:"params,omitempty"`
	URL         string            `json:"url,omitempty"`
	Host        string            `json:"host,omitempty"`
	Status      int               `json:"status"`
	Credits     int               `json:"credits"`
	Reused      bool              `json:"reused"`
	Command     string            `json:"command,omitempty"`
	Bytes       int64             `json:"bytes"`
	ContentType string            `json:"content_type,omitempty"`
	Error       string            `json:"error,omitempty"`
}

func insertRequest(ctx context.Context, db *store.Store, r requestRow) error {
	if db == nil {
		return nil
	}
	if r.At == "" {
		r.At = nowTS()
	}
	if r.URL == "" {
		r.URL = storeURL(firstNonEmpty(r.Params["url"], r.Params["query"]))
	}
	if r.Host == "" && r.URL != "" {
		r.Host = hostOf(r.URL)
	}
	reused := 0
	if r.Reused {
		reused = 1
	}
	_, err := db.DB().ExecContext(ctx, `INSERT INTO ck_requests
		(at, path, params_json, target_url, host, status, credits, reused, command, bytes, content_type, error)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?)`,
		r.At, r.Path, paramsJSON(r.Params), r.URL, r.Host, r.Status, r.Credits, reused, r.Command, r.Bytes, r.ContentType, scrubSecrets(r.Error))
	if err != nil {
		return fmt.Errorf("recording request locally: %w", err)
	}
	return nil
}

// logReuse records a capture served from the local store (0 credits).
func logReuse(ctx context.Context, path string, params map[string]string, command string, n int64) {
	db := ckStore(ctx)
	if db == nil {
		return
	}
	if err := insertRequest(context.WithoutCancel(ctx), db, requestRow{Path: path, Params: params, Status: 200, Reused: true, Command: command, Bytes: n}); err != nil {
		fmt.Fprintf(os.Stderr, "warning: %v\n", err)
	}
}

// ---------------------------------------------------------------------------
// Recording transport: every client this CLI builds (typed endpoint
// commands, novel commands and MCP tools) logs its billable calls into
// ck_requests and files captures and content/analyze answers into
// ck_captures / ck_documents, so history, diff, page-diff, leads and spend
// see all of them. It also adds S3 credentials from the env or the stash.

type commandKey struct{}
type sinkKey struct{}

// withCommand tags ctx with the command name stored on ledger rows.
func withCommand(ctx context.Context, name string) context.Context {
	return context.WithValue(ctx, commandKey{}, name)
}

// artifactSink receives the capture or document the transport recorded for
// a call, so the calling novel command can report and reuse it.
type artifactSink struct {
	mu       sync.Mutex
	capture  *captureRow
	document *docRow
}

func withSink(ctx context.Context, s *artifactSink) context.Context {
	return context.WithValue(ctx, sinkKey{}, s)
}

func (s *artifactSink) lastCapture() *captureRow {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.capture
}

func (s *artifactSink) lastDocument() *docRow {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.document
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
		if _, already := base.(*ckRecorder); already {
			return nil
		}
		c.HTTPClient.Transport = &ckRecorder{base: base}
		return nil
	})
}

// maxRecordedBody bounds what the transport buffers to record; a larger
// answer streams through untouched and is only counted.
const maxRecordedBody = 64 << 20

type ckRecorder struct{ base http.RoundTripper }

type readCloser struct {
	io.Reader
	io.Closer
}

// prepareOutgoing returns the request to send: a clone carrying S3
// credentials from the stash or env when the call uploads to S3, without
// empty credential params, and with a neutral Accept on capture (the
// generated command asks for PDF whatever the format).
func prepareOutgoing(req *http.Request) *http.Request {
	stashMu.Lock()
	proxy := stashedParams["proxy"]
	stashMu.Unlock()
	if proxy != "" && !req.URL.Query().Has("proxy") {
		req = req.Clone(req.Context())
		q := req.URL.Query()
		q.Set("proxy", proxy)
		req.URL.RawQuery = q.Encode()
	}
	if req.URL.Path != "/v1/capture" {
		return req
	}
	out := req.Clone(req.Context())
	if out.Header.Get("Accept") == "application/pdf" {
		out.Header.Set("Accept", "*/*")
	}
	q := out.URL.Query()
	changed := false
	uploads := q.Get("s3_bucket") != "" || q.Get("s3_url") == "true"
	for _, name := range []string{"s3_secret_key", "s3_access_key_id"} {
		if q.Get(name) != "" {
			continue
		}
		if v := s3UploadCredential(name); uploads && v != "" {
			q.Set(name, v)
			changed = true
		} else if q.Has(name) {
			q.Del(name)
			changed = true
		}
	}
	if changed {
		out.URL.RawQuery = q.Encode()
	}
	return out
}

func firstValues(q url.Values) map[string]string {
	out := map[string]string{}
	for k, vs := range q {
		if len(vs) > 0 {
			out[k] = strings.Join(vs, ",")
		}
	}
	return out
}

// maxRecordedRequestBody bounds the POST body read to learn a call's
// parameters; a larger body is sent untouched and only the query is recorded.
const maxRecordedRequestBody = 1 << 20

// requestBodyParams returns the top-level fields of a JSON object POST body
// as params, without consuming the body: it reads a copy from GetBody, or
// buffers the body and returns a request whose body replays it unchanged.
func requestBodyParams(req *http.Request) (map[string]string, *http.Request) {
	if req.Method != http.MethodPost || req.Body == nil || req.Body == http.NoBody {
		return nil, req
	}
	var raw []byte
	if req.GetBody != nil {
		rc, err := req.GetBody()
		if err != nil {
			return nil, req
		}
		raw, err = io.ReadAll(io.LimitReader(rc, maxRecordedRequestBody+1))
		_ = rc.Close()
		if err != nil {
			return nil, req
		}
	} else {
		orig := req.Body
		b, err := io.ReadAll(io.LimitReader(orig, maxRecordedRequestBody+1))
		req = req.Clone(req.Context())
		req.Body = readCloser{Reader: io.MultiReader(bytes.NewReader(b), orig), Closer: orig}
		if err != nil {
			return nil, req
		}
		raw = b
	}
	if len(raw) > maxRecordedRequestBody {
		return nil, req
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var m map[string]any
	if dec.Decode(&m) != nil || m == nil {
		return nil, req
	}
	out := map[string]string{}
	for k, v := range m {
		switch t := v.(type) {
		case nil:
		case string:
			out[k] = t
		case bool:
			out[k] = strconv.FormatBool(t)
		case json.Number:
			out[k] = t.String()
		case []any:
			parts := make([]string, 0, len(t))
			for _, e := range t {
				parts = append(parts, fmt.Sprint(e))
			}
			out[k] = strings.Join(parts, ",")
		default:
			if b, err := json.Marshal(t); err == nil {
				out[k] = string(b)
			}
		}
	}
	return out, req
}

func (r *ckRecorder) RoundTrip(req *http.Request) (*http.Response, error) {
	p := req.URL.Path
	if !strings.HasPrefix(p, "/v1/") {
		return r.base.RoundTrip(req)
	}
	var bodyParams map[string]string
	if !ckLocalDisabled() && (creditsForPath(p) > 0) {
		bodyParams, req = requestBodyParams(req)
	}
	resp, err := r.base.RoundTrip(prepareOutgoing(req))
	isJob := strings.HasPrefix(p, "/v1/jobs/")
	credits := creditsForPath(p)
	if ckLocalDisabled() || (credits == 0 && !isJob) {
		return resp, err
	}
	// A POST call's parameters are in its JSON body; query values win.
	params := bodyParams
	if params == nil {
		params = map[string]string{}
	}
	for k, v := range firstValues(req.URL.Query()) {
		params[k] = v
	}
	command, _ := req.Context().Value(commandKey{}).(string)
	if command == "" {
		command = commandFromPath(p)
	}
	row := requestRow{Path: p, Params: params, Command: command}
	if err != nil || resp == nil {
		if err != nil && !isJob {
			row.Error = redactErrorURLs(err.Error())
			r.record(req.Context(), row)
		}
		return resp, err
	}
	row.Status = resp.StatusCode
	row.ContentType = resp.Header.Get("Content-Type")
	if resp.Body == nil || req.Method == http.MethodHead {
		if !isJob {
			r.record(req.Context(), row)
		}
		return resp, nil
	}
	body, readErr := io.ReadAll(io.LimitReader(resp.Body, maxRecordedBody+1))
	if readErr != nil {
		_ = resp.Body.Close()
		if !isJob {
			row.Error = "reading response: " + readErr.Error()
			r.record(req.Context(), row)
		}
		return nil, readErr
	}
	complete := len(body) <= maxRecordedBody
	if complete {
		_ = resp.Body.Close()
		resp.Body = io.NopCloser(bytes.NewReader(body))
	} else {
		resp.Body = readCloser{Reader: io.MultiReader(bytes.NewReader(body), resp.Body), Closer: resp.Body}
	}
	ok2xx := resp.StatusCode >= 200 && resp.StatusCode <= 299
	if complete && (isJob || !ok2xx) {
		// Job answers echo the request args (S3 keys, proxy) and error
		// bodies can echo the query: every caller, the generated
		// write-through cache included, gets the scrubbed copy.
		if clean := sanitizeBody(body, isJob); !bytes.Equal(clean, body) {
			body = clean
			resp.Body = io.NopCloser(bytes.NewReader(body))
			resp.ContentLength = int64(len(body))
			resp.Header.Del("Content-Length")
		}
	}
	row.Bytes = int64(len(body))
	bodyErr := apiBodyError(body)
	switch {
	case isJob:
		if ok2xx && complete && bodyErr == "" {
			r.recordJobDocument(req.Context(), body)
		}
		return resp, nil
	case !ok2xx:
		row.Error = firstNonEmpty(bodyErr, fmt.Sprintf("HTTP %d", resp.StatusCode))
	case bodyErr != "":
		// soft_fail answer: HTTP 200 with an error field; not charged.
		row.Error = bodyErr
	default:
		row.Credits = credits
		if complete && (req.Method == http.MethodGet || req.Method == http.MethodPost) &&
			params["is_async"] != "true" && params["url"] != "" {
			r.recordArtifact(req.Context(), p, params, row.ContentType, body, command)
		}
	}
	r.record(req.Context(), row)
	return resp, nil
}

// commandFromPath names typed endpoint calls in the ledger.
func commandFromPath(p string) string {
	switch p {
	case "/v1/capture":
		return "capture"
	case "/v1/content":
		return "content"
	case "/v1/analyze":
		return "analyze"
	case "/v1/website/crawler":
		return "website"
	}
	return strings.TrimPrefix(p, "/v1/")
}

// sanitizeBody scrubs secret values from an error body. For a job answer it
// only touches args and error, leaving the page result (which may hold
// ordinary user@host links) byte-for-byte as sent unless those changed.
func sanitizeBody(body []byte, isJob bool) []byte {
	if !isJob {
		return []byte(scrubSecrets(string(body)))
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	var m map[string]any
	if dec.Decode(&m) != nil || m == nil {
		return []byte(scrubSecrets(string(body)))
	}
	changed := false
	if args, ok := m["args"].(map[string]any); ok {
		red := redactArgs(args)
		for k, v := range red {
			if s, isStr := v.(string); isStr {
				red[k] = scrubSecrets(s)
			}
			if fmt.Sprint(red[k]) != fmt.Sprint(args[k]) {
				changed = true
			}
		}
		m["args"] = red
	}
	if e, ok := m["error"].(string); ok {
		if clean := scrubSecrets(e); clean != e {
			m["error"], changed = clean, true
		}
	}
	if !changed {
		return body
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if enc.Encode(m) != nil {
		return []byte(scrubSecrets(string(body)))
	}
	return bytes.TrimRight(buf.Bytes(), "\n")
}

func (r *ckRecorder) record(ctx context.Context, row requestRow) {
	ctx = context.WithoutCancel(ctx)
	db := ckStore(ctx)
	if db == nil {
		return
	}
	if err := insertRequest(ctx, db, row); err != nil {
		fmt.Fprintf(os.Stderr, "warning: %v\n", err)
	}
}

// recordArtifact files a capture or a content/analyze document.
func (r *ckRecorder) recordArtifact(ctx context.Context, p string, params map[string]string, contentType string, body []byte, command string) {
	sink, _ := ctx.Value(sinkKey{}).(*artifactSink)
	ctx = context.WithoutCancel(ctx)
	db := ckStore(ctx)
	if db == nil {
		return
	}
	switch p {
	case "/v1/capture":
		if !isBinaryContent(contentType) {
			return // s3_url answers and other JSON are not image bytes
		}
		row, err := saveCapture(ctx, db, params, contentType, body, command)
		if err != nil {
			fmt.Fprintf(os.Stderr, "warning: %v\n", err)
			return
		}
		if sink != nil {
			sink.mu.Lock()
			sink.capture = &row
			sink.mu.Unlock()
		}
	case "/v1/content", "/v1/analyze":
		if params["fields"] != "" {
			return // a projection is not the whole document
		}
		row, err := saveDocument(ctx, db, strings.TrimPrefix(p, "/v1/"), params, body, command)
		if err != nil {
			fmt.Fprintf(os.Stderr, "warning: %v\n", err)
			return
		}
		if sink != nil {
			sink.mu.Lock()
			sink.document = &row
			sink.mu.Unlock()
		}
	}
}

// recordJobDocument files the result of a finished async content or analyze
// job as a document, so async answers feed the same history.
func (r *ckRecorder) recordJobDocument(ctx context.Context, body []byte) {
	j, err := jobFromAPI(body)
	if err != nil || j.Status != "CompletedJob" || len(j.Result) == 0 || j.Result[0] != '{' {
		return
	}
	kind := ""
	switch {
	case strings.Contains(j.Endpoint, "content"):
		kind = "content"
	case strings.Contains(j.Endpoint, "analyze"):
		kind = "analyze"
	default:
		return
	}
	params := map[string]string{}
	for k, v := range j.Args {
		params[k] = anyString(v)
	}
	if params["url"] == "" || params["fields"] != "" {
		return
	}
	ctx = context.WithoutCancel(ctx)
	db := ckStore(ctx)
	if db == nil {
		return
	}
	result := j.Result
	if m, err := decodeObject(result); err == nil {
		if _, has := m["data"]; !has {
			if wrapped, err := json.Marshal(map[string]any{"data": m}); err == nil {
				result = wrapped
			}
		}
	}
	if _, err := saveDocument(ctx, db, kind, params, result, "wait"); err != nil {
		fmt.Fprintf(os.Stderr, "warning: %v\n", err)
	}
}

// ---------------------------------------------------------------------------
// Calls

// ckGetJSON GETs a JSON endpoint without the response cache and fails on a
// soft_fail error body. The transport records the call.
func ckGetJSON(ctx context.Context, c *client.Client, path string, params map[string]string, command string) (json.RawMessage, error) {
	data, err := c.GetNoCache(withCommand(ctx, command), path, params)
	if err != nil {
		return nil, scrubError(err)
	}
	if e := apiBodyError(data); e != "" {
		return data, apiErr(fmt.Errorf("%s: %s", path, scrubSecrets(e)))
	}
	return data, nil
}

// ckCaptureBytes GETs /v1/capture and returns the image or PDF bytes.
func ckCaptureBytes(ctx context.Context, c *client.Client, params map[string]string, command string) ([]byte, string, error) {
	headers := map[string]string{client.BinaryResponseHeader: "true", "Accept": "*/*"}
	data, err := c.GetWithHeadersNoCache(withCommand(ctx, command), "/v1/capture", params, headers)
	if err != nil {
		return nil, "", scrubError(err)
	}
	raw, ct, ok := client.UnwrapBinaryResponse(data)
	if !ok {
		if e := apiBodyError(data); e != "" {
			return nil, "", apiErr(fmt.Errorf("capture: %s", scrubSecrets(e)))
		}
		return nil, "", apiErr(fmt.Errorf("capture returned JSON instead of an image"))
	}
	return raw, ct, nil
}

// scrubError removes S3 credentials from an API error before it is shown.
func scrubError(err error) error {
	var apiE *client.APIError
	if errors.As(err, &apiE) {
		apiE.Body = scrubSecrets(apiE.Body)
		apiE.RawBody = scrubSecrets(apiE.RawBody)
		return err
	}
	if s := scrubSecrets(err.Error()); s != err.Error() {
		return errors.New(s)
	}
	return err
}

// ---------------------------------------------------------------------------
// Errors

// httpStatusOf returns the HTTP status of an API error, or 0.
func httpStatusOf(err error) int {
	var apiE *client.APIError
	if errors.As(err, &apiE) {
		return apiE.StatusCode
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
			return fmt.Sprintf("HTTP %d: %s", apiE.StatusCode, scrubSecrets(e))
		}
		return fmt.Sprintf("HTTP %d", apiE.StatusCode)
	}
	if err == nil {
		return ""
	}
	return scrubSecrets(redactErrorURLs(err.Error()))
}

var errURLPattern = regexp.MustCompile(`(https?://[^\s"?]+)\?[^\s"]*`)

// redactErrorURLs drops query strings from URLs quoted in error text.
func redactErrorURLs(s string) string { return errURLPattern.ReplaceAllString(s, "$1?REDACTED") }

// isFatalAPIError reports errors that repeat on every following call (bad
// key or rate limit, no credits), so fan-out commands stop early.
func isFatalAPIError(err error) bool {
	switch httpStatusOf(err) {
	case 401, 402, 429:
		return true
	}
	return false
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
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(x), 64)
		return f, err == nil
	case json.Number:
		f, err := x.Float64()
		return f, err == nil
	}
	return 0, false
}

func jsonString(m map[string]any, key string) string         { return anyString(m[key]) }
func jsonFloat(m map[string]any, key string) (float64, bool) { return anyFloat(m[key]) }

func jsonMap(m map[string]any, key string) map[string]any {
	if v, ok := m[key].(map[string]any); ok {
		return v
	}
	return nil
}

// jsonPath walks dot-separated keys ("data.metadata.title").
func jsonPath(m map[string]any, path string) any {
	return jsonKeys(m, strings.Split(path, ".")...)
}

// jsonKeys walks nested objects key by key.
func jsonKeys(m map[string]any, keys ...string) any {
	var cur any = m
	for _, k := range keys {
		obj, ok := cur.(map[string]any)
		if !ok {
			return nil
		}
		cur = obj[k]
	}
	return cur
}

func stringAt(m map[string]any, path string) string { return anyString(jsonPath(m, path)) }

// stringsAt reads a JSON string array at a dot path.
func stringsAt(m map[string]any, path string) []string { return stringsOf(jsonPath(m, path)) }

// stringsOf turns a JSON array into its non-empty strings.
func stringsOf(v any) []string {
	out := make([]string, 0)
	arr, _ := v.([]any)
	for _, v := range arr {
		if s := strings.TrimSpace(anyString(v)); s != "" {
			out = append(out, s)
		}
	}
	return out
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
	return m, nil
}

// ---------------------------------------------------------------------------
// Jobs

var terminalJobStatuses = map[string]bool{"CompletedJob": true, "Error": true, "NotFound": true, "BadRequest": true}

type ckJob struct {
	ID          string          `json:"id"`
	Status      string          `json:"status"`
	Success     *bool           `json:"success"`
	Progress    int             `json:"progress"`
	Endpoint    string          `json:"endpoint,omitempty"`
	CreatedAt   string          `json:"created_at,omitempty"`
	CompletedAt string          `json:"completed_at,omitempty"`
	DurationMS  float64         `json:"duration_ms,omitempty"`
	Args        map[string]any  `json:"args,omitempty"`
	Result      json.RawMessage `json:"result,omitempty"`
	Error       string          `json:"error,omitempty"`
}

func jobFromAPI(data []byte) (ckJob, error) {
	m, err := decodeObject(data)
	if err != nil {
		return ckJob{}, err
	}
	j := ckJob{
		ID:          jsonString(m, "id"),
		Status:      jsonString(m, "status"),
		Endpoint:    jsonString(m, "endpoint"),
		CreatedAt:   jsonString(m, "created_at"),
		CompletedAt: jsonString(m, "completed_at"),
		Args:        redactArgs(jsonMap(m, "args")),
		Error:       jsonString(m, "error"),
	}
	if p, ok := jsonFloat(m, "progress"); ok {
		j.Progress = int(p)
	}
	if d, ok := jsonFloat(m, "duration_ms"); ok {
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

// redactArgs hides secret job arguments (S3 keys, proxy credentials).
func redactArgs(m map[string]any) map[string]any {
	if m == nil {
		return nil
	}
	out := make(map[string]any, len(m))
	for k, v := range m {
		if s, ok := v.(string); ok {
			out[k] = redactParam(k, s)
		} else if secretParamNames[strings.ToLower(k)] {
			out[k] = "REDACTED"
		} else {
			out[k] = v
		}
	}
	return out
}

var errJobWaitTimeout = errors.New("job did not finish before the wait timeout")

// waitForJob polls GET /v1/jobs/{id} (free) until a terminal status, backing
// off 1.5x from interval up to 30s. Progress lines go to stderr unless quiet.
func waitForJob(ctx context.Context, c *client.Client, id, command string, interval, timeout time.Duration, quiet bool, stderr io.Writer) (ckJob, error) {
	if interval < time.Second {
		interval = time.Second
	}
	if timeout <= 0 {
		timeout = 10 * time.Minute
	}
	started := time.Now()
	last := ""
	for {
		data, err := c.GetNoCache(withCommand(ctx, command), "/v1/jobs/"+url.PathEscape(id), nil)
		if err != nil {
			return ckJob{}, err
		}
		j, err := jobFromAPI(data)
		if err != nil {
			return j, err
		}
		line := fmt.Sprintf("%s %d%%", firstNonEmpty(j.Status, "Queued"), j.Progress)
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
func jobOutcomeErr(j ckJob) error {
	j.Error = scrubSecrets(j.Error)
	switch j.Status {
	case "CompletedJob":
		if j.Success != nil && !*j.Success {
			return apiErr(fmt.Errorf("job %s completed without a result: %s", j.ID, firstNonEmpty(j.Error, "no detail")))
		}
	case "NotFound":
		return notFoundErr(fmt.Errorf("job %s: not found: %s", j.ID, firstNonEmpty(j.Error, "unknown job id")))
	case "BadRequest":
		return usageErr(fmt.Errorf("job %s: CaptureKit rejected the request: %s", j.ID, firstNonEmpty(j.Error, "bad request")))
	case "Error":
		return apiErr(fmt.Errorf("job %s failed: %s", j.ID, firstNonEmpty(j.Error, "no detail")))
	}
	return nil
}

// ---------------------------------------------------------------------------
// Usage

type usageInfo struct {
	Remaining   int64  `json:"remaining"`
	Used        int64  `json:"used"`
	Total       int64  `json:"total"`
	RenewalDate string `json:"renewal_date,omitempty"`
}

// fetchUsage reads the live balance and renewal date from GET /v1/usage (free).
func fetchUsage(ctx context.Context, c *client.Client, command string) (usageInfo, error) {
	data, err := c.GetNoCache(withCommand(ctx, command), "/v1/usage", nil)
	if err != nil {
		return usageInfo{}, err
	}
	m, err := decodeObject(data)
	if err != nil {
		return usageInfo{}, err
	}
	u := usageInfo{RenewalDate: firstNonEmpty(jsonString(m, "renewal_date"), stringAt(m, "period.end"))}
	if v, ok := anyFloat(m["remaining"]); ok {
		u.Remaining = int64(v)
	} else if v, ok := anyFloat(jsonPath(m, "credits.remaining")); ok {
		u.Remaining = int64(v)
	} else if v, ok := anyFloat(jsonPath(m, "subscription.remaining")); ok {
		u.Remaining = int64(v)
	} else {
		return u, fmt.Errorf("usage response has no remaining credits")
	}
	if v, ok := anyFloat(m["total_used"]); ok {
		u.Used = int64(v)
	} else if v, ok := anyFloat(jsonPath(m, "credits.consumed")); ok {
		u.Used = int64(v)
	}
	if v, ok := anyFloat(jsonPath(m, "credits.given")); ok {
		u.Total = int64(v)
	} else if v, ok := anyFloat(jsonKeys(m, "subscription", "total")); ok {
		u.Total = int64(v)
	}
	return u, nil
}
