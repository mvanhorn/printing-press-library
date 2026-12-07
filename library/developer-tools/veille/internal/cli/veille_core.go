// Copyright 2026 Josselin and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

// Shared Veille pieces for the hand-written commands: the local store, the
// check kinds and their prices, input normalization, verdicts, the request
// ledger, the recording transport that files every successful check (typed
// endpoint commands included), reuse of recent answers, job polling, usage
// and the Veille-specific error hints.

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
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

	"github.com/mvanhorn/printing-press-library/library/developer-tools/veille/internal/client"
	"github.com/mvanhorn/printing-press-library/library/developer-tools/veille/internal/cliutil"
	"github.com/mvanhorn/printing-press-library/library/developer-tools/veille/internal/platform"
	"github.com/mvanhorn/printing-press-library/library/developer-tools/veille/internal/store"
)

const vlStoreName = "veille-pp-cli"

// tsLayout is fixed width, so text order is time order in SQLite.
const tsLayout = "2006-01-02T15:04:05.000000000Z"

func nowTS() string                   { return time.Now().UTC().Format(tsLayout) }
func tsBefore(d time.Duration) string { return time.Now().Add(-d).UTC().Format(tsLayout) }
func vlDBPath() string                { return defaultDBPath(vlStoreName) }

// ---------------------------------------------------------------------------
// Local store

var (
	vlStoreMu   sync.Mutex
	vlStores    = map[string]*store.Store{}
	vlStoreErrs = map[string]error{}
)

// vlStore returns the process-wide local store, opened (and migrated) once
// per database path. It returns nil when local data is disabled, under the
// mock verifier, or when the store cannot be opened (reported once on
// stderr). Callers treat nil as "no local history".
func vlStore(ctx context.Context) *store.Store {
	if localDataDisabled() || cliutil.IsVerifyEnv() {
		return nil
	}
	path := vlDBPath()
	vlStoreMu.Lock()
	defer vlStoreMu.Unlock()
	if db, ok := vlStores[path]; ok {
		return db
	}
	if _, failed := vlStoreErrs[path]; failed {
		return nil
	}
	db, err := store.OpenWithContext(context.WithoutCancel(ctx), path)
	if err != nil {
		vlStoreErrs[path] = err
		fmt.Fprintf(os.Stderr, "warning: local history unavailable: %v\n", err)
		return nil
	}
	vlStores[path] = db
	return db
}

// vlStoreIfPresent is vlStore for read-only commands: it returns nil
// without creating a database when none exists yet.
func vlStoreIfPresent(ctx context.Context) *store.Store {
	if _, err := os.Stat(vlDBPath()); err != nil {
		return nil
	}
	return vlStore(ctx)
}

// ---------------------------------------------------------------------------
// Check kinds and prices

type checkKind struct {
	Name    string
	Path    string
	Credits int
}

// checkKinds are the billable single-value checks, with their published
// credit prices.
var checkKinds = map[string]checkKind{
	"email":  {"email", "/v1/intelligence/email", 3},
	"emailq": {"emailq", "/v1/intelligence/emailq", 5},
	"phone":  {"phone", "/v1/intelligence/phone", 1},
	"ip":     {"ip", "/v1/intelligence/ip", 2},
	"domain": {"domain", "/v1/intelligence/domain", 2},
	"vat":    {"vat", "/v1/vat", 1},
	"iban":   {"iban", "/v1/vat/iban", 1},
}

// kindNames lists the check kinds in a stable order for help and errors.
var kindNames = []string{"email", "emailq", "phone", "ip", "domain", "vat", "iban"}

func lookupKind(name string) (checkKind, error) {
	k, ok := checkKinds[strings.ToLower(strings.TrimSpace(name))]
	if !ok {
		return checkKind{}, usageErr(fmt.Errorf("unknown kind %q: use one of %s", name, strings.Join(kindNames, ", ")))
	}
	return k, nil
}

// kindForPath maps an API path to its check kind ("" when not a check).
func kindForPath(p string) string {
	for _, k := range checkKinds {
		if k.Path == p {
			return k.Name
		}
	}
	return ""
}

// ratesPath and ratesCredits price the one billable path that is not a
// single-value check.
const (
	ratesPath    = "/v1/vat/rates"
	ratesCredits = 1
)

// creditsForPath is the published per-call price of an API path; usage,
// stats and jobs are free.
func creditsForPath(p string) int {
	if p == ratesPath {
		return ratesCredits
	}
	if k := kindForPath(p); k != "" {
		return checkKinds[k].Credits
	}
	return 0
}

// ---------------------------------------------------------------------------
// Inputs

var (
	vatPattern   = regexp.MustCompile(`^[A-Z]{2}[0-9A-Z+*]{2,13}$`)
	ibanPattern  = regexp.MustCompile(`^[A-Z]{2}[0-9]{2}[A-Z0-9]{10,30}$`)
	phoneDigits  = regexp.MustCompile(`[0-9]`)
	domainSyntax = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?(\.[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)+$`)
)

// idSeparators are stripped from VAT numbers and IBANs.
var idSeparators = strings.NewReplacer(" ", "", "-", "", ".", "", "\t", "")

// normalizeInput returns the form of a value used as its history key, so
// "Jane@Example.com " and "jane@example.com" share one answer.
func normalizeInput(kind, v string) string {
	v = strings.TrimSpace(v)
	switch kind {
	case "email", "emailq":
		return strings.ToLower(v)
	case "phone":
		// E.164: keep a leading + (also after an opening parenthesis), turn
		// an international 00 prefix into +, drop spaces, dots and dashes.
		var b strings.Builder
		for _, r := range v {
			switch {
			case r == '+' && b.Len() == 0:
				b.WriteRune(r)
			case r >= '0' && r <= '9':
				b.WriteRune(r)
			}
		}
		out := b.String()
		if strings.HasPrefix(out, "00") {
			out = "+" + out[2:]
		}
		return out
	case "ip":
		if ip := net.ParseIP(v); ip != nil {
			return ip.String()
		}
		return v
	case "domain":
		s := strings.ToLower(v)
		if i := strings.Index(s, "://"); i >= 0 {
			s = s[i+3:]
		}
		if i := strings.LastIndex(s, "@"); i >= 0 {
			s = s[i+1:]
		}
		if i := strings.IndexAny(s, "/?#:"); i >= 0 {
			s = s[:i]
		}
		return strings.TrimSuffix(s, ".")
	case "vat", "iban":
		return strings.ToUpper(idSeparators.Replace(v))
	}
	return v
}

// inputProblem returns why a normalized value cannot be a valid input of
// kind, or "" when it looks plausible. Values that fail are reported
// without calling the API, so they cost nothing.
func inputProblem(kind, v string) string {
	if v == "" {
		return "empty value"
	}
	switch kind {
	case "email", "emailq":
		at := strings.LastIndex(v, "@")
		if at <= 0 || at == len(v)-1 || !strings.Contains(v[at+1:], ".") || strings.ContainsAny(v, " \t,;") {
			return "not an email address"
		}
	case "phone":
		if n := len(phoneDigits.FindAllString(v, -1)); n < 6 || n > 15 {
			return "not a phone number (6 to 15 digits)"
		}
		if !strings.HasPrefix(v, "+") {
			return "needs the international E.164 form, e.g. +33612345678"
		}
	case "ip":
		if net.ParseIP(v) == nil {
			return "not an IP address"
		}
	case "domain":
		if !domainSyntax.MatchString(v) {
			return "not a domain name"
		}
	case "vat":
		if !vatPattern.MatchString(v) {
			return "not a VAT number (two-letter country prefix, e.g. FR40303265045)"
		}
	case "iban":
		if !ibanPattern.MatchString(v) {
			return "not an IBAN (country code, 2 check digits, account)"
		}
	}
	return ""
}

// ---------------------------------------------------------------------------
// Verdicts

// checkSummary is the short reading of one check answer.
type checkSummary struct {
	Score   int      `json:"score"`   // risk_score or threat_score, -1 when absent
	Valid   int      `json:"valid"`   // 1, 0, or -1 when the answer does not say
	Verdict string   `json:"verdict"` // valid, risky, invalid, disposable, unknown (ip: clean, suspicious, malicious)
	Reasons []string `json:"reasons"`
}

// Score thresholds used by the verdicts.
const (
	riskyScore     = 50
	maliciousScore = 75
	suspectScore   = 40
)

func boolAt(m map[string]any, path string) (bool, bool) {
	b, ok := jsonPath(m, path).(bool)
	return b, ok
}

func isTrue(m map[string]any, path string) bool {
	b, _ := boolAt(m, path)
	return b
}

func intAt(m map[string]any, path string) (int, bool) {
	f, ok := anyFloat(jsonPath(m, path))
	return int(f), ok
}

// summarize reads the verdict of one check answer.
func summarize(kind string, m map[string]any) checkSummary {
	s := checkSummary{Score: -1, Valid: -1, Reasons: make([]string, 0)}
	add := func(r string) { s.Reasons = append(s.Reasons, r) }
	switch kind {
	case "email", "emailq":
		if v, ok := intAt(m, "risk_score"); ok {
			s.Score = v
		}
		mx, hasMX := boolAt(m, "dns/mx")
		if kind == "emailq" {
			if b, ok := boolAt(m, "smtp_valid"); ok {
				s.Valid = boolInt(b)
			}
		}
		if isTrue(m, "disposable") {
			add("disposable domain")
		}
		if hasMX && !mx {
			add("domain has no MX record")
		}
		if isTrue(m, "role_account") {
			add("role account")
		}
		if isTrue(m, "relay_domain") {
			add("relay (forwarding) domain")
		}
		if s.Score >= riskyScore {
			add(fmt.Sprintf("risk score %d", s.Score))
		}
		if d := strings.TrimSpace(jsonString(m, "did_you_mean")); d != "" {
			add("possible typo, did you mean " + d)
		}
		if kind == "emailq" && s.Valid == 0 {
			add("mailbox rejected by SMTP")
		}
		q := strings.ToLower(strings.TrimSpace(jsonString(m, "qualification")))
		switch {
		case kind == "emailq" && (q == "valid" || q == "invalid" || q == "risky" || q == "disposable" || q == "unknown"):
			s.Verdict = q
		case isTrue(m, "disposable"):
			s.Verdict = "disposable"
		case hasMX && !mx, s.Valid == 0:
			s.Verdict = "invalid"
		case s.Score >= riskyScore || isTrue(m, "role_account") || isTrue(m, "relay_domain") || jsonString(m, "did_you_mean") != "":
			s.Verdict = "risky"
		case hasMX || s.Score >= 0:
			s.Verdict = "valid"
		default:
			s.Verdict = "unknown"
		}
	case "phone":
		if v, ok := intAt(m, "risk_score"); ok {
			s.Score = v
		}
		if b, ok := boolAt(m, "is_valid"); ok {
			s.Valid = boolInt(b)
		}
		if s.Valid == 0 {
			add("not a valid number")
		}
		if isTrue(m, "is_disposable") {
			add("disposable number")
		}
		if isTrue(m, "is_virtual") {
			add("virtual (VoIP) number")
		}
		if isTrue(m, "is_spam") {
			add("reported as spam")
		}
		if isTrue(m, "is_threat") {
			add("reported as a threat")
		}
		if s.Score >= riskyScore {
			add(fmt.Sprintf("risk score %d", s.Score))
		}
		switch {
		case s.Valid == 0:
			s.Verdict = "invalid"
		case isTrue(m, "is_disposable"):
			s.Verdict = "disposable"
		case isTrue(m, "is_spam") || isTrue(m, "is_threat") || isTrue(m, "is_virtual") || s.Score >= riskyScore:
			s.Verdict = "risky"
		case s.Valid == 1:
			s.Verdict = "valid"
		default:
			s.Verdict = "unknown"
		}
	case "ip":
		if v, ok := intAt(m, "threat_score"); ok {
			s.Score = v
		}
		for _, f := range []struct{ key, label string }{
			{"is_tor", "Tor exit node"}, {"is_abuser", "known abuser"}, {"is_vpn", "VPN"},
			{"is_proxy", "proxy"}, {"is_datacenter", "datacenter network"}, {"is_crawler", "crawler"}, {"is_bogon", "bogon address"},
		} {
			if isTrue(m, f.key) {
				add(f.label)
			}
		}
		if s.Score >= suspectScore {
			add(fmt.Sprintf("threat score %d", s.Score))
		}
		switch {
		case s.Score >= maliciousScore || isTrue(m, "is_tor") || isTrue(m, "is_abuser") || isTrue(m, "is_bogon"):
			s.Verdict = "malicious"
		case s.Score >= suspectScore || isTrue(m, "is_vpn") || isTrue(m, "is_proxy") || isTrue(m, "is_datacenter") || isTrue(m, "is_crawler"):
			s.Verdict = "suspicious"
		default:
			s.Verdict = "clean"
		}
	case "domain":
		mx, hasMX := boolAt(m, "dns/mx")
		if isTrue(m, "disposable") {
			add("disposable domain")
		}
		if hasMX && !mx {
			add("no MX record")
		}
		if isTrue(m, "relay_domain") {
			add("relay (forwarding) domain")
		}
		if age, ok := intAt(m, "domain_age_days"); ok && age >= 0 && age < 30 {
			add(fmt.Sprintf("registered %d days ago", age))
		}
		switch {
		case isTrue(m, "disposable"):
			s.Verdict = "disposable"
		case hasMX && !mx:
			s.Verdict = "invalid"
		case isTrue(m, "relay_domain"):
			s.Verdict = "risky"
		default:
			s.Verdict = "valid"
		}
	case "vat", "iban":
		if b, ok := boolAt(m, "valid"); ok {
			s.Valid = boolInt(b)
		}
		switch s.Valid {
		case 1:
			s.Verdict = "valid"
		case 0:
			s.Verdict = "invalid"
			add("not valid")
		default:
			s.Verdict = "unknown"
		}
	default:
		s.Verdict = "unknown"
	}
	return s
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// ---------------------------------------------------------------------------
// Ledger and check history

type requestRow struct {
	Path    string
	Kind    string
	Input   string
	Status  int
	Credits int
	Reused  bool
	Command string
	Error   string
}

func insertRequest(ctx context.Context, db *store.Store, r requestRow) error {
	if db == nil {
		return nil
	}
	_, err := db.DB().ExecContext(ctx, `INSERT INTO vl_requests
		(at, path, kind, input, status, credits, reused, command, error) VALUES (?,?,?,?,?,?,?,?,?)`,
		nowTS(), r.Path, r.Kind, r.Input, r.Status, r.Credits, boolInt(r.Reused), r.Command, truncate(r.Error, 500))
	if err != nil {
		return fmt.Errorf("recording request locally: %w", err)
	}
	return nil
}

// storedCheck is one row of vl_checks.
type storedCheck struct {
	ID      int64           `json:"id"`
	At      string          `json:"at"`
	Kind    string          `json:"kind"`
	Input   string          `json:"input"`
	Options string          `json:"options,omitempty"`
	Score   int             `json:"score"`
	Valid   int             `json:"valid"`
	Verdict string          `json:"verdict"`
	Body    json.RawMessage `json:"body"`
	Command string          `json:"command,omitempty"`
}

// optionsKey keeps the answer-changing parameters of a check (only
// certificate_transparency today), so a reuse never mixes answers.
func optionsKey(kind string, params map[string]string) string {
	if kind == "domain" && strings.EqualFold(params["certificate_transparency"], "true") {
		return "certificate_transparency=true"
	}
	return ""
}

// optionsParams is the inverse of optionsKey: the query parameters that
// reproduce a stored answer's options.
func optionsParams(options string) map[string]string {
	out := map[string]string{}
	for _, part := range strings.Split(options, "&") {
		if k, v, ok := strings.Cut(part, "="); ok && k != "" {
			out[k] = v
		}
	}
	return out
}

func insertCheck(ctx context.Context, db *store.Store, kind, input, options string, body []byte, command string) (storedCheck, error) {
	return insertCheckAt(ctx, db, "", kind, input, options, body, command)
}

// insertCheckAt is insertCheck with the answer's own time (tsLayout); ""
// means now.
func insertCheckAt(ctx context.Context, db *store.Store, at, kind, input, options string, body []byte, command string) (storedCheck, error) {
	row := storedCheck{At: firstNonEmpty(at, nowTS()), Kind: kind, Input: input, Options: options, Body: json.RawMessage(body), Command: command}
	m, err := decodeObject(body)
	if err != nil {
		return row, err
	}
	sum := summarize(kind, m)
	row.Score, row.Valid, row.Verdict = sum.Score, sum.Valid, sum.Verdict
	res, err := db.DB().ExecContext(ctx, `INSERT INTO vl_checks (at, kind, input, options, score, valid, verdict, body, command)
		VALUES (?,?,?,?,?,?,?,?,?)`, row.At, kind, input, options, row.Score, row.Valid, row.Verdict, string(body), command)
	if err != nil {
		return row, fmt.Errorf("recording check locally: %w", err)
	}
	row.ID, _ = res.LastInsertId()
	return row, nil
}

const checkColumns = `id, at, kind, input, options, score, valid, verdict, body, command`

func scanCheck(rows interface{ Scan(...any) error }) (storedCheck, error) {
	var c storedCheck
	var body string
	if err := rows.Scan(&c.ID, &c.At, &c.Kind, &c.Input, &c.Options, &c.Score, &c.Valid, &c.Verdict, &body, &c.Command); err != nil {
		return c, err
	}
	c.Body = json.RawMessage(body)
	return c, nil
}

// latestCheck returns the newest stored answer for a value, if any.
func latestCheck(ctx context.Context, db *store.Store, kind, input, options string) (storedCheck, bool) {
	if db == nil {
		return storedCheck{}, false
	}
	row := db.DB().QueryRowContext(ctx, `SELECT `+checkColumns+` FROM vl_checks
		WHERE kind = ? AND input = ? AND options = ? ORDER BY at DESC, id DESC LIMIT 1`, kind, input, options)
	c, err := scanCheck(row)
	if err != nil {
		return storedCheck{}, false
	}
	return c, true
}

// reusableCheck returns the newest stored answer younger than maxAge.
func reusableCheck(ctx context.Context, db *store.Store, kind, input, options string, maxAge time.Duration) (storedCheck, bool) {
	if maxAge <= 0 {
		return storedCheck{}, false
	}
	c, ok := latestCheck(ctx, db, kind, input, options)
	if !ok || c.At < tsBefore(maxAge) {
		return storedCheck{}, false
	}
	return c, true
}

// ---------------------------------------------------------------------------
// Recording transport: every client this CLI builds (typed endpoint
// commands, hand-written commands and MCP tools) logs its billable calls in
// vl_requests and files successful check answers in vl_checks, so spend,
// recheck, asn and the reuse logic see all of them. It also turns Veille's
// 401 "Rate limit exceeded" into a 429 so the client's backoff retries it.

type commandKey struct{}

// withCommand tags ctx with the command name stored on ledger rows.
func withCommand(ctx context.Context, name string) context.Context {
	return context.WithValue(ctx, commandKey{}, name)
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
		if _, already := base.(*vlRecorder); already {
			return nil
		}
		c.HTTPClient.Transport = &vlRecorder{base: base}
		return nil
	})
}

const maxRecordedBody = 8 << 20

type vlRecorder struct{ base http.RoundTripper }

// isTransientRateLimit reports Veille's per-second limit, which it answers
// with 401 instead of 429; per-key quotas (daily, weekly, monthly) are not
// transient and stay 401.
func isTransientRateLimit(status int, body []byte) bool {
	if status != http.StatusUnauthorized {
		return false
	}
	e := strings.ToLower(apiBodyError(body))
	return strings.Contains(e, "rate limit") && !strings.Contains(e, "quota")
}

func (r *vlRecorder) RoundTrip(req *http.Request) (*http.Response, error) {
	p := req.URL.Path
	if !strings.HasPrefix(p, "/v1/") {
		return r.base.RoundTrip(req)
	}
	resp, err := r.base.RoundTrip(req)
	if err != nil || resp == nil || resp.Body == nil {
		if err != nil && creditsForPath(p) > 0 {
			r.record(req, requestRow{Path: p, Error: redactErrorURLs(err.Error())})
		}
		return resp, err
	}
	body, readErr := io.ReadAll(io.LimitReader(resp.Body, maxRecordedBody+1))
	if readErr != nil {
		_ = resp.Body.Close()
		return nil, readErr
	}
	if len(body) > maxRecordedBody {
		// Too large to record: pass the whole stream on, unread part included.
		resp.Body = struct {
			io.Reader
			io.Closer
		}{io.MultiReader(bytes.NewReader(body), resp.Body), resp.Body}
		return resp, nil
	}
	_ = resp.Body.Close()
	resp.Body = io.NopCloser(bytes.NewReader(body))
	if isTransientRateLimit(resp.StatusCode, body) {
		resp.StatusCode = http.StatusTooManyRequests
		resp.Status = "429 Too Many Requests"
		return resp, nil
	}
	if req.Method != http.MethodGet {
		return resp, nil
	}
	isJob := strings.HasPrefix(p, "/v1/jobs/")
	credits := creditsForPath(p)
	if credits == 0 && !isJob {
		return resp, nil
	}
	ok2xx := resp.StatusCode >= 200 && resp.StatusCode <= 299
	bodyErr := apiBodyError(body)
	if isJob {
		if ok2xx && bodyErr == "" {
			r.recordJobResult(req.Context(), body)
		}
		return resp, nil
	}
	params := firstValues(req.URL.Query())
	kind := kindForPath(p)
	input := normalizeInput(kind, params["query"])
	row := requestRow{Path: p, Kind: kind, Input: input, Status: resp.StatusCode}
	switch {
	case !ok2xx:
		row.Error = firstNonEmpty(bodyErr, fmt.Sprintf("HTTP %d", resp.StatusCode))
	case bodyErr != "":
		// soft_fail answer: HTTP 200 with an error field; not charged.
		row.Error = bodyErr
	default:
		row.Credits = credits
		if kind != "" && params["fields"] == "" && params["is_async"] != "true" && resp.StatusCode == http.StatusOK {
			r.storeCheck(req.Context(), kind, input, optionsKey(kind, params), body)
		}
	}
	r.record(req, row)
	return resp, nil
}

func firstValues(q url.Values) map[string]string {
	out := map[string]string{}
	for k, vs := range q {
		if len(vs) > 0 {
			out[k] = vs[0]
		}
	}
	return out
}

func commandOf(ctx context.Context, p string) string {
	if c, _ := ctx.Value(commandKey{}).(string); c != "" {
		return c
	}
	return strings.TrimPrefix(p, "/v1/")
}

func (r *vlRecorder) record(req *http.Request, row requestRow) {
	ctx := context.WithoutCancel(req.Context())
	db := vlStore(ctx)
	if db == nil {
		return
	}
	row.Command = commandOf(req.Context(), row.Path)
	if err := insertRequest(ctx, db, row); err != nil {
		fmt.Fprintf(os.Stderr, "warning: %v\n", err)
	}
}

func (r *vlRecorder) storeCheck(ctx context.Context, kind, input, options string, body []byte) {
	command := commandOf(ctx, checkKinds[kind].Path)
	ctx = context.WithoutCancel(ctx)
	db := vlStore(ctx)
	if db == nil || input == "" {
		return
	}
	if _, err := insertCheck(ctx, db, kind, input, options, body, command); err != nil {
		fmt.Fprintf(os.Stderr, "warning: %v\n", err)
	}
}

// recordJobResult files the result of a finished async check, so async
// answers feed the same history as synchronous ones.
func (r *vlRecorder) recordJobResult(ctx context.Context, body []byte) {
	j, err := jobFromAPI(body)
	if err != nil || j.Status != "CompletedJob" || len(j.Result) == 0 || j.Result[0] != '{' {
		return
	}
	if (j.Success != nil && !*j.Success) || apiBodyError(j.Result) != "" {
		return
	}
	kind := kindForEndpoint(j.Endpoint)
	input := normalizeInput(kind, anyString(j.Args["query"]))
	if kind == "" || input == "" || anyString(j.Args["fields"]) != "" {
		return
	}
	opts := map[string]string{}
	for k, v := range j.Args {
		opts[k] = anyString(v)
	}
	options := optionsKey(kind, opts)
	done, err := time.Parse(time.RFC3339Nano, j.CompletedAt)
	if err != nil {
		// Without a completion time a repeat poll cannot be told apart
		// from a new answer, so the result is not filed.
		return
	}
	at := done.UTC().Format(tsLayout)
	cctx := context.WithoutCancel(ctx)
	db := vlStore(cctx)
	if db == nil {
		return
	}
	// Polling a finished job again must not file its answer twice.
	var n int
	if err := db.DB().QueryRowContext(cctx, `SELECT COUNT(*) FROM vl_checks WHERE kind = ? AND input = ? AND options = ? AND at = ?`,
		kind, input, options, at).Scan(&n); err == nil && n > 0 {
		return
	}
	if _, err := insertCheckAt(cctx, db, at, kind, input, options, j.Result, "jobs"); err != nil {
		fmt.Fprintf(os.Stderr, "warning: %v\n", err)
	}
}

// kindForEndpoint maps a job's endpoint (a path or a name such as
// "intelligence/emailq") to a check kind.
func kindForEndpoint(e string) string {
	e = strings.ToLower(strings.TrimSpace(e))
	e = strings.TrimSuffix(strings.TrimPrefix(e, "/"), "/")
	e = strings.TrimPrefix(e, "v1/")
	switch {
	case strings.HasSuffix(e, "emailq"):
		return "emailq"
	case strings.HasSuffix(e, "email"):
		return "email"
	case strings.HasSuffix(e, "phone"):
		return "phone"
	case strings.HasSuffix(e, "ip"):
		return "ip"
	case strings.HasSuffix(e, "domain"):
		return "domain"
	case strings.HasSuffix(e, "iban"):
		return "iban"
	case e == "vat" || strings.HasSuffix(e, "/vat") || e == "vat_vat" || e == "vat.vat":
		return "vat"
	}
	return ""
}

// ---------------------------------------------------------------------------
// Checks

// checkResult is one value checked by a hand-written command.
type checkResult struct {
	Kind    string          `json:"kind"`
	Input   string          `json:"input"`
	OK      bool            `json:"ok"`
	Verdict string          `json:"verdict,omitempty"`
	Score   *int            `json:"score,omitempty"`
	Valid   *bool           `json:"valid,omitempty"`
	Reasons []string        `json:"reasons,omitempty"`
	Credits int             `json:"credits"`
	Reused  bool            `json:"reused"`
	At      string          `json:"checked_at,omitempty"`
	Skipped string          `json:"skipped,omitempty"`
	Error   string          `json:"error,omitempty"`
	Data    json.RawMessage `json:"data,omitempty"`
	fatal   error
}

func (r *checkResult) fill(kind string, body []byte) {
	m, err := decodeObject(body)
	if err != nil {
		r.Error = err.Error()
		return
	}
	s := summarize(kind, m)
	r.OK = true
	r.Verdict = s.Verdict
	r.Reasons = s.Reasons
	if s.Score >= 0 {
		v := s.Score
		r.Score = &v
	}
	if s.Valid >= 0 {
		v := s.Valid == 1
		r.Valid = &v
	}
	r.Data = json.RawMessage(body)
}

// object returns the answer as a map (nil when there is none).
func (r checkResult) object() map[string]any {
	if len(r.Data) == 0 {
		return nil
	}
	m, _ := decodeObject(r.Data)
	return m
}

// runCheck checks one value: a stored answer younger than maxAge is reused
// for free (and logged in the ledger as reused), else the API is called.
// The value is normalized first; an implausible value is reported without
// a call. Errors that will repeat on every call (bad key, quota, no
// credits, rate limit) are returned in fatal.
func runCheck(ctx context.Context, c *client.Client, kind, raw string, extra map[string]string, maxAge time.Duration, command string) checkResult {
	input := normalizeInput(kind, raw)
	res := checkResult{Kind: kind, Input: input}
	if p := inputProblem(kind, input); p != "" {
		res.Skipped = p
		return res
	}
	options := optionsKey(kind, extra)
	db := vlStore(ctx)
	if prev, ok := reusableCheck(ctx, db, kind, input, options, maxAge); ok {
		res.fill(kind, prev.Body)
		res.Reused = true
		res.At = prev.At
		if err := insertRequest(context.WithoutCancel(ctx), db, requestRow{Path: checkKinds[kind].Path, Kind: kind, Input: input, Status: 200, Reused: true, Command: command}); err != nil {
			fmt.Fprintf(os.Stderr, "warning: %v\n", err)
		}
		return res
	}
	params := map[string]string{"query": input}
	for k, v := range extra {
		params[k] = v
	}
	data, err := c.GetNoCache(withCommand(ctx, command), checkKinds[kind].Path, params)
	if err != nil {
		res.Error = apiErrorText(err)
		if isFatalAPIError(err) {
			res.fatal = err
		}
		return res
	}
	if e := apiBodyError(data); e != "" {
		res.Error = e
		return res
	}
	res.fill(kind, data)
	if res.OK {
		res.Credits = checkKinds[kind].Credits
		res.At = nowTS()
	}
	return res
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
	return redactErrorURLs(err.Error())
}

var errURLPattern = regexp.MustCompile(`(https?://[^\s"?]+)\?[^\s"]*`)

// redactErrorURLs drops query strings from URLs quoted in error text.
func redactErrorURLs(s string) string { return errURLPattern.ReplaceAllString(s, "$1?REDACTED") }

// isFatalAPIError reports errors that repeat on every following call (bad
// key, quota, rate limit after retries, no credits), so fan-out commands
// stop early instead of failing every remaining value.
func isFatalAPIError(err error) bool {
	switch httpStatusOf(err) {
	case 401, 402, 403, 429:
		return true
	}
	return strings.Contains(strings.ToLower(err.Error()), "rate limit")
}

// veilleErrorHint adds Veille-specific guidance to API errors: per-key
// quotas and out-of-credit answers are not auth problems, and /v1/stats is
// a plan feature. It returns nil for errors the generic classifier handles.
func veilleErrorHint(err error) error {
	msg := err.Error()
	lower := strings.ToLower(msg)
	switch {
	case strings.Contains(msg, "HTTP 401") && strings.Contains(lower, "quota"):
		return rateLimitErr(fmt.Errorf("%w\nhint: this API key reached its own daily, weekly or monthly quota (set on the key in the Veille dashboard)."+
			"\n      It resets at the start of the next period; 'veille-pp-cli usage --select api_key.quotas' shows the limits", err))
	case strings.Contains(msg, "HTTP 401") && strings.Contains(lower, "rate limit"):
		return rateLimitErr(fmt.Errorf("%w\nhint: Veille's per-second rate limit; retry later or lower --concurrency", err))
	case strings.Contains(msg, "HTTP 402"):
		return apiErr(fmt.Errorf("%w\nhint: the account is out of credits. 'veille-pp-cli usage --select remaining,renewal_date' shows the balance;"+
			"\n      'veille-pp-cli preflight' estimates what a list will cost before you run it", err))
	case strings.Contains(msg, "HTTP 403") && strings.Contains(msg, "/v1/stats"):
		return apiErr(fmt.Errorf("%w\nhint: engine statistics are a plan feature; this key's plan does not include /v1/stats", err))
	}
	return nil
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

func jsonMap(m map[string]any, key string) map[string]any {
	if v, ok := m[key].(map[string]any); ok {
		return v
	}
	return nil
}

// jsonPath walks nested keys separated by "." or "/" ("location.country_code").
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

func stringAt(m map[string]any, path string) string { return anyString(jsonPath(m, path)) }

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

type vlJob struct {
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

func jobFromAPI(data []byte) (vlJob, error) {
	m, err := decodeObject(data)
	if err != nil {
		return vlJob{}, err
	}
	j := vlJob{
		ID:          firstNonEmpty(jsonString(m, "id"), jsonString(m, "job_id")),
		Status:      jsonString(m, "status"),
		Endpoint:    jsonString(m, "endpoint"),
		CreatedAt:   jsonString(m, "created_at"),
		CompletedAt: jsonString(m, "completed_at"),
		Args:        jsonMap(m, "args"),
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
func waitForJob(ctx context.Context, c *client.Client, id string, interval, timeout time.Duration, quiet bool, stderr io.Writer) (vlJob, error) {
	if interval < time.Second {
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
			return vlJob{}, err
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
func jobOutcomeErr(j vlJob) error {
	switch j.Status {
	case "CompletedJob":
		if j.Success != nil && !*j.Success {
			return apiErr(fmt.Errorf("job %s completed without a result: %s", j.ID, firstNonEmpty(j.Error, "no detail")))
		}
	case "NotFound":
		return notFoundErr(fmt.Errorf("job %s: not found: %s", j.ID, firstNonEmpty(j.Error, "unknown job id")))
	case "BadRequest":
		return usageErr(fmt.Errorf("job %s: Veille rejected the request: %s", j.ID, firstNonEmpty(j.Error, "bad request")))
	case "Error":
		return apiErr(fmt.Errorf("job %s failed: %s", j.ID, firstNonEmpty(j.Error, "no detail")))
	}
	return nil
}

// ---------------------------------------------------------------------------
// Usage

type usageInfo struct {
	Remaining   int64            `json:"remaining"`
	Used        int64            `json:"used"`
	Total       int64            `json:"total"`
	PercentUsed int64            `json:"percent_used"`
	RenewalDate string           `json:"renewal_date,omitempty"`
	Quotas      map[string]int64 `json:"quotas,omitempty"`
	PerMinute   int64            `json:"rate_limit_per_minute,omitempty"`
	PerSecond   int64            `json:"rate_limit_per_second,omitempty"`
}

// fetchUsage reads the live balance, key quotas and rate limit from
// GET /v1/usage (free).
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
	// The top-level and subscription fields are canonical; credits.* is the
	// one-time-pack block and reads 0 on accounts without packs.
	num := func(paths ...string) (int64, bool) {
		for _, p := range paths {
			if v, ok := anyFloat(jsonPath(m, p)); ok {
				return int64(v), true
			}
		}
		return 0, false
	}
	var ok bool
	if u.Remaining, ok = num("remaining", "subscription/remaining", "credits/remaining"); !ok {
		return u, fmt.Errorf("usage response has no remaining credits")
	}
	u.Used, _ = num("total_used", "subscription/used", "credits/consumed")
	u.Total, _ = num("subscription/total", "credits/given")
	u.PercentUsed, _ = num("subscription/percent_used", "credits/percent_used")
	for _, period := range []string{"daily", "weekly", "monthly", "total"} {
		if v, ok := num("api_key.quotas." + period); ok {
			if u.Quotas == nil {
				u.Quotas = map[string]int64{}
			}
			u.Quotas[period] = v
		}
	}
	u.PerMinute, _ = num("rate_limit.per_minute")
	u.PerSecond, _ = num("rate_limit.per_second")
	return u, nil
}

// ---------------------------------------------------------------------------
// Response cache: job polls and --is-async calls must never be answered from
// the generated client's five-minute response cache (a cached poll would
// show a job as still running; a cached async call would hand back an old
// job id), so the typed jobs command and any --is-async call run uncached.

func init() {
	registerNovelCommand(func(root *cobra.Command, flags *rootFlags) {
		var walk func(c *cobra.Command)
		walk = func(c *cobra.Command) {
			for _, sub := range c.Commands() {
				walk(sub)
			}
			p := c.Annotations["pp:path"]
			if c.RunE == nil || !strings.HasPrefix(p, "/v1/") {
				return
			}
			orig := c.RunE
			isJobs := strings.HasPrefix(p, "/v1/jobs")
			c.RunE = func(cmd *cobra.Command, args []string) error {
				if f := cmd.Flags().Lookup("is-async"); isJobs || (f != nil && f.Value.String() == "true") {
					flags.noCache = true
				}
				return orig(cmd, args)
			}
		}
		walk(root)
		// "vat vat" reads oddly; "vat check" is the same command.
		if c, _, err := root.Find([]string{"vat", "vat"}); err == nil && c != nil && c.Name() == "vat" && c.Parent() != nil && c.Parent().Name() == "vat" {
			c.Aliases = append(c.Aliases, "check")
		}
	})
}

// sortedKeys returns a map's keys in order, for stable output.
func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// nullString scans a nullable TEXT column.
func nullString(ns sql.NullString) string {
	if ns.Valid {
		return ns.String
	}
	return ""
}
