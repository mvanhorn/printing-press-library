// Copyright 2026 Josselin and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

// Shared Piloterr pieces for the novel commands: the endpoint catalog lookup,
// the local request log (every API call with the credits it cost), the
// store-backed reuse window, job polling and small JSON helpers.

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/developer-tools/piloterr/internal/client"
	"github.com/mvanhorn/printing-press-library/library/developer-tools/piloterr/internal/cliutil"
	"github.com/mvanhorn/printing-press-library/library/developer-tools/piloterr/internal/store"
)

const piloterrStoreName = "piloterr-pp-cli"

// tsLayout is fixed width, so text order is time order in SQLite.
const tsLayout = "2006-01-02T15:04:05.000000000Z"

func nowTS() string                   { return time.Now().UTC().Format(tsLayout) }
func tsBefore(d time.Duration) string { return time.Now().Add(-d).UTC().Format(tsLayout) }
func piloterrDBPath() string          { return defaultDBPath(piloterrStoreName) }

// ---------------------------------------------------------------------------
// Local store

var (
	piloterrStoreMu   sync.Mutex
	piloterrStores    = map[string]*store.Store{}
	piloterrStoreErrs = map[string]error{}
)

// piloterrStore returns the process-wide local store, opened (and migrated)
// once per database path. It returns nil when local data is disabled, under
// the mock verifier, or when the store cannot be opened (the reason is
// reported once on stderr). Callers treat nil as "no local history".
func piloterrStore(ctx context.Context) *store.Store {
	if localDataDisabled() || cliutil.IsVerifyEnv() {
		return nil
	}
	path := piloterrDBPath()
	piloterrStoreMu.Lock()
	defer piloterrStoreMu.Unlock()
	if db, ok := piloterrStores[path]; ok {
		return db
	}
	if _, failed := piloterrStoreErrs[path]; failed {
		return nil
	}
	db, err := store.OpenWithContext(context.WithoutCancel(ctx), path)
	if err != nil {
		if !strings.Contains(strings.ToLower(err.Error()), "locked") {
			piloterrStoreErrs[path] = err
		}
		fmt.Fprintf(os.Stderr, "warning: local history unavailable: %v\n", err)
		return nil
	}
	piloterrStores[path] = db
	return db
}

// piloterrStoreIfPresent is piloterrStore for read-only commands: it returns
// nil without creating a database when none exists yet.
func piloterrStoreIfPresent(ctx context.Context) *store.Store {
	if localDataDisabled() || cliutil.IsVerifyEnv() {
		return nil
	}
	if _, err := os.Stat(piloterrDBPath()); err != nil {
		return nil
	}
	return piloterrStore(ctx)
}

// ---------------------------------------------------------------------------
// Endpoint catalog

// normEndpointName folds "google search", "/v2/google/search",
// "get-google-search" and "website email_phone_extractor" to one key.
func normEndpointName(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.TrimPrefix(s, "piloterr-pp-cli ")
	if u, err := url.Parse(s); err == nil && u.Host != "" {
		s = u.Path
	}
	s = strings.TrimPrefix(s, "/")
	s = strings.TrimPrefix(s, "v2/")
	s = strings.NewReplacer(" ", "-", "_", "-", "/", "-").Replace(s)
	s = strings.TrimPrefix(s, "get-")
	for strings.Contains(s, "--") {
		s = strings.ReplaceAll(s, "--", "-")
	}
	return strings.Trim(s, "-")
}

var (
	catalogIndexOnce sync.Once
	catalogIndex     map[string]int
)

func catalogLookup() map[string]int {
	catalogIndexOnce.Do(func() {
		catalogIndex = make(map[string]int, len(piloterrCatalog)*2)
		for i, e := range piloterrCatalog {
			catalogIndex[normEndpointName(e.Path)] = i
			catalogIndex[normEndpointName(e.Name)] = i
		}
		catalogIndex["jobs"] = catalogIndex["v1-jobs-{id}"]
	})
	return catalogIndex
}

// commandPathIndex maps typed command paths ("trustpilot", "piloterr-jobs",
// "linkedin company-info") to their API path through the pp:path annotation
// the generator puts on every endpoint command.
func commandPathIndex(root *cobra.Command) map[string]string {
	out := map[string]string{}
	if root == nil {
		return out
	}
	var walk func(c *cobra.Command)
	walk = func(c *cobra.Command) {
		if p := c.Annotations["pp:path"]; p != "" {
			name := strings.TrimSpace(strings.TrimPrefix(c.CommandPath(), root.Name()))
			out[normEndpointName(name)] = p
		}
		for _, sub := range c.Commands() {
			walk(sub)
		}
	}
	walk(root)
	return out
}

// findEndpoint resolves a command phrase, operation name or API path to a
// catalog entry. root may be nil; when set, typed command names are tried too.
func findEndpoint(root *cobra.Command, in string) (piloterrEndpoint, bool) {
	key := normEndpointName(in)
	if key == "" {
		return piloterrEndpoint{}, false
	}
	idx := catalogLookup()
	if i, ok := idx[key]; ok {
		return piloterrCatalog[i], true
	}
	if strings.HasPrefix(key, "v1-jobs-") {
		return piloterrCatalog[idx["jobs"]], true
	}
	if p, ok := commandPathIndex(root)[key]; ok {
		if i, ok := idx[normEndpointName(p)]; ok {
			return piloterrCatalog[i], true
		}
	}
	return piloterrEndpoint{}, false
}

// suggestEndpoints returns up to n catalog names containing every word of in.
func suggestEndpoints(in string, n int) []string {
	words := strings.FieldsFunc(normEndpointName(in), func(r rune) bool { return r == '-' })
	out := make([]string, 0, n)
	for _, e := range piloterrCatalog {
		name := normEndpointName(e.Path)
		ok := len(words) > 0
		for _, w := range words {
			if !strings.Contains(name, w) {
				ok = false
				break
			}
		}
		if ok {
			out = append(out, e.Path)
			if len(out) >= n {
				break
			}
		}
	}
	return out
}

// creditsForPath is the published per-call price of an API path; 0 for free
// endpoints and for paths the catalog does not price.
func creditsForPath(p string) int {
	if strings.HasPrefix(p, "/v1/jobs/") {
		return 0
	}
	if i, ok := catalogLookup()[normEndpointName(p)]; ok && piloterrCatalog[i].Credits > 0 {
		return piloterrCatalog[i].Credits
	}
	return 0
}

// ---------------------------------------------------------------------------
// Request log

// requestKey identifies a call by path and sorted non-empty params. Secret
// values are replaced by a fixed marker so none is kept at rest; answers to
// calls that carried a secret are never stored, so the marker cannot make
// one caller's answer replay for another.
func requestKey(path string, params map[string]string) string {
	v := url.Values{}
	for k, val := range params {
		if strings.TrimSpace(val) == "" {
			continue
		}
		v.Set(k, redactParam(k, val))
	}
	if enc := v.Encode(); enc != "" {
		return path + "?" + enc
	}
	return path
}

var secretParamNames = map[string]bool{"api_key": true, "apikey": true, "x-api-key": true, "key": true, "token": true,
	"s3_secret_key": true, "s3_access_key_id": true, "proxy": true, "s3_url": true}

// redactURLSecrets strips user:password@ and signed or token query values
// from a URL-valued parameter; other values pass through unchanged.
func redactURLSecrets(v string) string {
	s := strings.TrimSpace(v)
	if !strings.Contains(s, "://") && !strings.HasPrefix(s, "//") {
		return v
	}
	u, err := url.Parse(s)
	if err != nil || u.Host == "" {
		// Unparseable: still mask anything that looks like user:pass@.
		return urlUserinfoPattern.ReplaceAllString(v, "${1}REDACTED@")
	}
	changed := false
	if u.User != nil {
		u.User, changed = nil, true
	}
	q := u.Query()
	for k := range q {
		if secretQueryKey(k) {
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

var urlUserinfoPattern = regexp.MustCompile(`((?:^|//)\s*)[^/@\s]+@`)

// secretQueryKey reports query keys inside a URL value that carry
// signatures or credentials. Kept narrow: ordinary page URLs (?code=42,
// ?key=...) must still be reusable.
func secretQueryKey(k string) bool {
	lk := strings.ToLower(k)
	if strings.HasPrefix(lk, "x-amz-") || strings.HasPrefix(lk, "x-goog-") {
		return true
	}
	switch lk {
	case "signature", "sig", "access_token", "password", "api_key", "apikey", "token", "client_secret", "secret":
		return true
	}
	return false
}

func paramsJSON(params map[string]string) string {
	clean := map[string]string{}
	for k, v := range params {
		if secretParamNames[strings.ToLower(k)] || strings.TrimSpace(v) == "" {
			continue
		}
		clean[k] = redactParam(k, v)
	}
	raw, _ := json.Marshal(clean)
	return string(raw)
}

type requestRow struct {
	ID       int64             `json:"id"`
	At       string            `json:"at"`
	Path     string            `json:"path"`
	Params   map[string]string `json:"params,omitempty"`
	Status   int               `json:"status"`
	Credits  int               `json:"credits"`
	CacheHit bool              `json:"cache_hit"`
	Command  string            `json:"command,omitempty"`
	Bytes    int64             `json:"bytes"`
	Error    string            `json:"error,omitempty"`
}

func insertRequest(ctx context.Context, db *store.Store, r requestRow, key, body string) error {
	if db == nil {
		return nil
	}
	if r.At == "" {
		r.At = nowTS()
	}
	cache := 0
	if r.CacheHit {
		cache = 1
	}
	_, err := db.DB().ExecContext(ctx, `INSERT INTO piloterr_requests
		(at, path, params_json, request_key, status, credits, cache_hit, command, bytes, body, error)
		VALUES (?,?,?,?,?,?,?,?,?,?,?)`,
		r.At, r.Path, paramsJSON(r.Params), key, r.Status, r.Credits, cache, r.Command, r.Bytes, body, r.Error)
	if err != nil {
		return fmt.Errorf("recording request locally: %w", err)
	}
	return nil
}

// cachedBody returns the newest stored successful body for key within maxAge.
func cachedBody(ctx context.Context, db *store.Store, key string, maxAge time.Duration) (string, string, bool) {
	if db == nil || maxAge <= 0 {
		return "", "", false
	}
	var body, at string
	err := db.DB().QueryRowContext(ctx, `SELECT body, at FROM piloterr_requests
		WHERE request_key = ? AND status BETWEEN 200 AND 299 AND cache_hit = 0 AND body <> '' AND at >= ?
		ORDER BY at DESC LIMIT 1`, key, tsBefore(maxAge)).Scan(&body, &at)
	if err != nil || apiBodyError([]byte(body)) != "" {
		return "", "", false
	}
	return body, at, true
}

// ---------------------------------------------------------------------------
// Recording hook: every client this CLI builds logs its Piloterr GET calls
// (typed endpoint commands and novel commands alike) into piloterr_requests,
// so history, cost --from and the reuse window see all spend.

type commandKey struct{}

// withCommand tags ctx with the command name stored on the request row.
func withCommand(ctx context.Context, name string) context.Context {
	return context.WithValue(ctx, commandKey{}, name)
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
		if _, already := base.(*piloterrRecorder); already {
			return nil
		}
		c.HTTPClient.Transport = &piloterrRecorder{base: base}
		return nil
	})
}

const maxStoredBody = 8 << 20

type piloterrRecorder struct{ base http.RoundTripper }

type readCloser struct {
	io.Reader
	io.Closer
}

func (r *piloterrRecorder) RoundTrip(req *http.Request) (*http.Response, error) {
	p := req.URL.Path
	if req.Method != http.MethodGet || !(strings.HasPrefix(p, "/v2/") || strings.HasPrefix(p, "/v1/jobs/")) {
		return r.base.RoundTrip(req)
	}
	resp, err := r.base.RoundTrip(req)
	params := map[string]string{}
	for k, vs := range req.URL.Query() {
		if len(vs) > 0 {
			params[k] = vs[0]
		}
	}
	command, _ := req.Context().Value(commandKey{}).(string)
	row := requestRow{Path: p, Params: params, Command: command}
	if err != nil || resp == nil {
		if err != nil {
			row.Error = err.Error()
		}
		r.record(req.Context(), row, "")
		return resp, err
	}
	row.Status = resp.StatusCode
	if resp.Body == nil {
		r.record(req.Context(), row, "")
		return resp, nil
	}
	body, readErr := io.ReadAll(io.LimitReader(resp.Body, maxStoredBody+1))
	if readErr != nil {
		_ = resp.Body.Close()
		row.Error = "reading response: " + readErr.Error()
		r.record(req.Context(), row, "")
		return nil, readErr
	}
	stored := ""
	if len(body) > maxStoredBody {
		// Too large to store: pass the stream through; bytes is a lower bound.
		resp.Body = readCloser{Reader: io.MultiReader(bytes.NewReader(body), resp.Body), Closer: resp.Body}
		row.Bytes = int64(len(body))
	} else {
		_ = resp.Body.Close()
		resp.Body = io.NopCloser(bytes.NewReader(body))
		row.Bytes = int64(len(body))
		if json.Valid(body) {
			stored = string(body)
		}
	}
	if strings.HasPrefix(p, "/v1/jobs/") || carriesSecret(params) || params["is_async"] != "" {
		// Job and async answers, and answers to calls with secret params,
		// may echo those params: never stored.
		stored = ""
	}
	if resp.StatusCode >= 200 && resp.StatusCode <= 299 {
		if e := apiBodyError(body); e != "" {
			// soft_fail answer: HTTP 200 with an error field; not counted, not reused.
			row.Error, stored = e, ""
		} else {
			row.Credits = creditsForPath(p)
		}
	} else {
		row.Error = apiBodyError(body)
		if row.Error == "" {
			row.Error = fmt.Sprintf("HTTP %d", resp.StatusCode)
		}
		stored = ""
	}
	r.record(req.Context(), row, stored)
	return resp, nil
}

func (r *piloterrRecorder) record(ctx context.Context, row requestRow, body string) {
	ctx = context.WithoutCancel(ctx)
	db := piloterrStore(ctx)
	if db == nil {
		return
	}
	if row.Error != "" && carriesSecret(row.Params) {
		// The API may echo params in any encoding: keep only the status.
		if row.Status > 0 {
			row.Error = fmt.Sprintf("HTTP %d (details withheld: the call carried a secret parameter)", row.Status)
		} else {
			row.Error = "request failed (details withheld: the call carried a secret parameter)"
		}
	}
	if err := insertRequest(ctx, db, row, requestKey(row.Path, row.Params), body); err != nil {
		fmt.Fprintf(os.Stderr, "warning: %v\n", err)
	}
}

// ---------------------------------------------------------------------------
// Calls

// piloterrCall is one Piloterr GET as the novel commands see it.
type piloterrCall struct {
	Path     string
	Params   map[string]string
	Data     json.RawMessage
	Credits  int
	CacheHit bool
	At       string
}

// callPiloterr GETs path, or reuses a stored answer for the same request no
// older than maxAge (maxAge <= 0 or --no-cache always calls the API). The recording hook
// logs live calls; a reuse is logged here with zero credits.
func callPiloterr(ctx context.Context, c *client.Client, path string, params map[string]string, maxAge time.Duration, command string) (piloterrCall, error) {
	if c != nil && c.NoCache {
		maxAge = 0
	}
	if call, ok := reuseStored(ctx, path, params, maxAge, command); ok {
		return call, nil
	}
	call := piloterrCall{Path: path, Params: params}
	data, err := c.GetNoCache(withCommand(ctx, command), path, params)
	if err != nil {
		if carriesSecret(params) {
			err = scrubCallError(err, params)
		}
		return call, err
	}
	call.Data, call.At = data, nowTS()
	if e := apiBodyError(data); e != "" {
		// soft_fail style answer: HTTP 200 with an error field.
		return call, apiErr(fmt.Errorf("%s: %s", path, e))
	}
	call.Credits = creditsForPath(path)
	return call, nil
}

// reuseStored returns a stored answer for the same request no older than
// maxAge, logging the reuse with zero credits. Calls that carried a secret
// never reuse: their answers are not stored, and their key is redacted.
func reuseStored(ctx context.Context, path string, params map[string]string, maxAge time.Duration, command string) (piloterrCall, bool) {
	call := piloterrCall{Path: path, Params: params}
	if maxAge <= 0 || carriesSecret(params) {
		return call, false
	}
	db := piloterrStore(ctx)
	if db == nil {
		return call, false
	}
	key := requestKey(path, params)
	body, at, ok := cachedBody(ctx, db, key, maxAge)
	if !ok {
		return call, false
	}
	call.Data, call.CacheHit, call.At = json.RawMessage(body), true, at
	if err := insertRequest(ctx, db, requestRow{Path: path, Params: params, Status: 200, CacheHit: true, Command: command, Bytes: int64(len(body))}, key, ""); err != nil {
		fmt.Fprintf(os.Stderr, "warning: %v\n", err)
	}
	return call, true
}

// scrubCallError removes a call's secret values from an API error body, or
// from a transport error's text, before it is shown to the user.
func scrubCallError(err error, params map[string]string) error {
	var apiE *client.APIError
	if errors.As(err, &apiE) {
		apiE.Body = scrubSecretValues(apiE.Body, params)
		return err
	}
	return errors.New(scrubSecretValues(err.Error(), params))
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
	// Only a text error counts: {"error": false} or {"error": 0} is success.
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
	return redactErrorURLs(err.Error())
}

var errURLPattern = regexp.MustCompile(`(https?://[^\s"?]+)\?[^\s"]*`)

// redactErrorURLs drops query strings from URLs quoted in error text.
func redactErrorURLs(s string) string { return errURLPattern.ReplaceAllString(s, "$1?REDACTED") }

// isFatalAPIError reports errors that will repeat on every following call
// (bad key, rate limit, no credits), so fan-out commands stop early.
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

// anyFloat reads a JSON number, or a price-like string, as a float.
func anyFloat(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case string:
		return parsePrice(x)
	case json.Number:
		f, err := x.Float64()
		return f, err == nil
	}
	return 0, false
}

func jsonString(m map[string]any, key string) string         { return anyString(m[key]) }
func jsonFloat(m map[string]any, key string) (float64, bool) { return anyFloat(m[key]) }

// stringAt and numberAt read a slash-separated path ("location/city").
func stringAt(m map[string]any, path string) string { return anyString(jsonPath(m, path)) }
func numberAt(m map[string]any, path string) (float64, bool) {
	return anyFloat(jsonPath(m, path))
}

func jsonMap(m map[string]any, key string) map[string]any {
	if v, ok := m[key].(map[string]any); ok {
		return v
	}
	return nil
}

func jsonSlice(m map[string]any, key string) []any {
	if v, ok := m[key].([]any); ok {
		return v
	}
	return nil
}

// jsonPath walks slash-separated keys ("location/city") through nested objects.
func jsonPath(m map[string]any, path string) any {
	var cur any = m
	for _, k := range strings.Split(path, "/") {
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

// decodeObject parses a JSON object, unwrapping a {"results": {...}} envelope.
func decodeObject(data json.RawMessage) (map[string]any, error) {
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("parsing response: %w", err)
	}
	if inner := jsonMap(m, "results"); inner != nil && len(m) == 1 {
		m = inner
	}
	return m, nil
}

// parsePrice reads "1,299.00", "$19.99", "19,99 €" or "EUR 12" as a number.
func parsePrice(s string) (float64, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false
	}
	var b strings.Builder
	for _, r := range s {
		if (r >= '0' && r <= '9') || r == '.' || r == ',' {
			b.WriteRune(r)
		} else if b.Len() > 0 && r != ' ' && r != ' ' {
			break
		}
	}
	num := b.String()
	if num == "" {
		return 0, false
	}
	lastDot, lastComma := strings.LastIndex(num, "."), strings.LastIndex(num, ",")
	switch {
	case lastComma > lastDot && len(num)-lastComma-1 <= 2:
		// European decimal comma: 1.299,00 or 19,99
		num = strings.ReplaceAll(num, ".", "")
		num = strings.Replace(num, ",", ".", 1)
	default:
		num = strings.ReplaceAll(num, ",", "")
	}
	f, err := strconv.ParseFloat(num, 64)
	return f, err == nil
}

// ---------------------------------------------------------------------------
// Jobs

var terminalJobStatuses = map[string]bool{"CompletedJob": true, "Error": true, "NotFound": true, "BadRequest": true}

type piloterrJob struct {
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

func jobFromAPI(data json.RawMessage) (piloterrJob, error) {
	m, err := decodeObject(data)
	if err != nil {
		return piloterrJob{}, err
	}
	j := piloterrJob{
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

var errJobWaitTimeout = errors.New("job did not finish before the wait timeout")

// waitForJob polls GET /v1/jobs/{id} (free) until a terminal status, backing
// off 1.5x from interval up to 30s. Progress lines go to stderr unless quiet.
func waitForJob(ctx context.Context, c *client.Client, id, command string, interval, timeout time.Duration, quiet bool, stderr io.Writer) (piloterrJob, error) {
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
			return piloterrJob{}, err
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
func jobOutcomeErr(j piloterrJob) error {
	switch j.Status {
	case "CompletedJob":
		if j.Success != nil && !*j.Success {
			return apiErr(fmt.Errorf("job %s completed without a result: %s", j.ID, firstNonEmpty(j.Error, "no detail")))
		}
	case "NotFound":
		return notFoundErr(fmt.Errorf("job %s: target not found: %s", j.ID, firstNonEmpty(j.Error, "not found")))
	case "BadRequest":
		return usageErr(fmt.Errorf("job %s: Piloterr rejected the request: %s", j.ID, firstNonEmpty(j.Error, "bad request")))
	case "Error":
		return apiErr(fmt.Errorf("job %s failed: %s", j.ID, firstNonEmpty(j.Error, "no detail")))
	}
	return nil
}

// ---------------------------------------------------------------------------
// Spend summaries over the request log

type spendRow struct {
	Path      string `json:"path"`
	Calls     int    `json:"calls"`
	CacheHits int    `json:"cache_hits"`
	Errors    int    `json:"errors"`
	Credits   int    `json:"credits"`
}

// spendByPath sums logged calls since a timestamp ("" = all), most credits first.
func spendByPath(ctx context.Context, db *store.Store, since, pathFilter string) ([]spendRow, error) {
	out := make([]spendRow, 0)
	if db == nil {
		return out, nil
	}
	q := `SELECT path, COUNT(*), SUM(cache_hit), SUM(CASE WHEN cache_hit = 1 OR (status BETWEEN 200 AND 299 AND error = '') THEN 0 ELSE 1 END), SUM(credits)
		FROM piloterr_requests WHERE at >= ?`
	args := []any{since}
	if pathFilter != "" {
		q += ` AND path = ?`
		args = append(args, pathFilter)
	}
	q += ` GROUP BY path`
	rows, err := db.DB().QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var r spendRow
		var hits, errs, credits sql.NullInt64
		if err := rows.Scan(&r.Path, &r.Calls, &hits, &errs, &credits); err != nil {
			_ = rows.Close()
			return nil, err
		}
		r.CacheHits, r.Errors, r.Credits = int(hits.Int64), int(errs.Int64), int(credits.Int64)
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Credits != out[j].Credits {
			return out[i].Credits > out[j].Credits
		}
		return out[i].Path < out[j].Path
	})
	return out, nil
}

// fetchRemainingCredits reads the live balance from GET /v2/usage (free).
func fetchRemainingCredits(ctx context.Context, c *client.Client, command string) (int64, error) {
	data, err := c.GetNoCache(withCommand(ctx, command), "/v2/usage", nil)
	if err != nil {
		return 0, err
	}
	m, err := decodeObject(data)
	if err != nil {
		return 0, err
	}
	if cr := jsonMap(m, "credits"); cr != nil {
		if v, ok := jsonFloat(cr, "remaining"); ok {
			return int64(v), nil
		}
	}
	return 0, fmt.Errorf("usage response has no credits.remaining")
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

// carriesSecret reports whether a call sent any secret parameter.
func carriesSecret(params map[string]string) bool {
	for k, v := range params {
		if strings.TrimSpace(v) != "" && isSecretValue(k, v) {
			return true
		}
	}
	return false
}

func isSecretValue(k, v string) bool { return redactParam(k, v) != v }

// redactParam hides a secret parameter's value, or the credentials inside
// a URL-valued one; other values pass through unchanged.
func redactParam(k, v string) string {
	if secretParamNames[strings.ToLower(k)] {
		return "REDACTED"
	}
	return redactURLSecrets(v)
}

// scrubSecretValues removes the call's secret values (raw and JSON-escaped)
// from text the API may have echoed back, such as an error message.
func scrubSecretValues(text string, params map[string]string) string {
	if text == "" {
		return text
	}
	for k, v := range params {
		v = strings.TrimSpace(v)
		if v == "" || !isSecretValue(k, v) {
			continue
		}
		esc, _ := json.Marshal(v)
		for _, form := range []string{v, strings.Trim(string(esc), `"`), url.QueryEscape(v), url.PathEscape(v)} {
			text = strings.ReplaceAll(text, form, "REDACTED")
		}
		if u, err := url.Parse(v); err == nil && u.User != nil {
			if pw, ok := u.User.Password(); ok && pw != "" {
				text = strings.ReplaceAll(text, pw, "REDACTED")
			}
		}
	}
	return redactErrorURLs(text)
}
