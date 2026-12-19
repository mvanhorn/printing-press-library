// Copyright 2026 Josselin and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/developer-tools/veille/internal/client"
	"github.com/mvanhorn/printing-press-library/library/developer-tools/veille/internal/cliutil/testenv"
	"github.com/mvanhorn/printing-press-library/library/developer-tools/veille/internal/config"
)

func TestNormalizeAndInputProblem(t *testing.T) {
	cases := []struct{ kind, in, want, problem string }{
		{"email", " Jane.Doe@Example.COM ", "jane.doe@example.com", ""},
		{"email", "not-an-email", "not-an-email", "not an email address"},
		{"phone", "+33 6 12-34-56-78", "+33612345678", ""},
		{"phone", "12", "12", "not a phone number (6 to 15 digits)"},
		{"phone", "(+33) 6 12 34 56 78", "+33612345678", ""},
		{"phone", "0033 612345678", "+33612345678", ""},
		{"phone", "06 12 34 56 78", "0612345678", "needs the international E.164 form, e.g. +33612345678"},
		{"ip", "2001:0db8:0000:0000:0000:0000:0000:0001", "2001:db8::1", ""},
		{"ip", "999.1.1.1", "999.1.1.1", "not an IP address"},
		{"domain", "https://WWW.Example.com/path?q=1", "www.example.com", ""},
		{"domain", "jane@example.org", "example.org", ""},
		{"vat", "fr 40 303.265-045", "FR40303265045", ""},
		{"vat", "40303265045", "40303265045", "not a VAT number (two-letter country prefix, e.g. FR40303265045)"},
		{"iban", "fr76 3000 6000 0112 3456 7890 189", "FR7630006000011234567890189", ""},
		{"iban", "FR76", "FR76", "not an IBAN (country code, 2 check digits, account)"},
	}
	for _, c := range cases {
		got := normalizeInput(c.kind, c.in)
		if got != c.want {
			t.Errorf("normalizeInput(%s, %q) = %q, want %q", c.kind, c.in, got, c.want)
		}
		if p := inputProblem(c.kind, got); p != c.problem {
			t.Errorf("inputProblem(%s, %q) = %q, want %q", c.kind, got, p, c.problem)
		}
	}
}

func obj(t *testing.T, s string) map[string]any {
	t.Helper()
	m, err := decodeObject([]byte(s))
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestSummarizeVerdicts(t *testing.T) {
	cases := []struct {
		kind, body, verdict string
		score, valid        int
	}{
		{"email", `{"disposable":true,"risk_score":90,"dns":{"mx":true}}`, "disposable", 90, -1},
		{"email", `{"disposable":false,"risk_score":5,"dns":{"mx":false}}`, "invalid", 5, -1},
		{"email", `{"disposable":false,"risk_score":5,"role_account":true,"dns":{"mx":true}}`, "risky", 5, -1},
		{"email", `{"disposable":false,"risk_score":5,"dns":{"mx":true}}`, "valid", 5, -1},
		{"emailq", `{"qualification":"Risky","smtp_valid":true,"risk_score":20,"dns":{"mx":true}}`, "risky", 20, 1},
		{"emailq", `{"smtp_valid":false,"risk_score":20,"dns":{"mx":true}}`, "invalid", 20, 0},
		{"phone", `{"is_valid":false}`, "invalid", -1, 0},
		{"phone", `{"is_valid":true,"is_virtual":true,"risk_score":10}`, "risky", 10, 1},
		{"phone", `{"is_valid":true,"risk_score":10}`, "valid", 10, 1},
		{"ip", `{"threat_score":80}`, "malicious", 80, -1},
		{"ip", `{"threat_score":10,"is_vpn":true}`, "suspicious", 10, -1},
		{"ip", `{"threat_score":10}`, "clean", 10, -1},
		{"domain", `{"disposable":true}`, "disposable", -1, -1},
		{"domain", `{"dns":{"mx":true}}`, "valid", -1, -1},
		{"vat", `{"valid":true}`, "valid", -1, 1},
		{"iban", `{"valid":false}`, "invalid", -1, 0},
		{"vat", `{}`, "unknown", -1, -1},
	}
	for _, c := range cases {
		s := summarize(c.kind, obj(t, c.body))
		if s.Verdict != c.verdict || s.Score != c.score || s.Valid != c.valid {
			t.Errorf("summarize(%s, %s) = %+v, want verdict %s score %d valid %d", c.kind, c.body, s, c.verdict, c.score, c.valid)
		}
	}
}

func result(kind, body string) *checkResult {
	r := &checkResult{Kind: kind}
	r.fill(kind, []byte(body))
	return r
}

func TestDecideSignup(t *testing.T) {
	th := signupThresholds{BlockThreat: 75, ReviewThreat: 40, ReviewRisk: 50}
	email := result("email", `{"disposable":false,"risk_score":5,"dns":{"mx":true}}`)
	if d, r := decideSignup(email, result("ip", `{"threat_score":3,"location":{"country_code":"FR"}}`), nil, th); d != "allow" || len(r) != 0 {
		t.Fatalf("clean sign-up = %s %v, want allow", d, r)
	}
	if d, _ := decideSignup(result("email", `{"disposable":true,"dns":{"mx":true}}`), nil, nil, th); d != "block" {
		t.Fatalf("disposable email = %s, want block", d)
	}
	if d, r := decideSignup(email, result("ip", `{"threat_score":10,"is_vpn":true}`), nil, th); d != "review" || !strings.Contains(strings.Join(r, ","), "VPN") {
		t.Fatalf("VPN ip = %s %v, want review with VPN", d, r)
	}
	ip := result("ip", `{"threat_score":3,"location":{"country_code":"US"}}`)
	phone := result("phone", `{"is_valid":true,"risk_score":1,"country_code":"33","country":"FR"}`)
	if d, r := decideSignup(email, ip, phone, th); d != "review" || !strings.Contains(strings.Join(r, ","), "country mismatch") {
		t.Fatalf("country mismatch = %s %v, want review", d, r)
	}
	failed := &checkResult{Kind: "email", Error: "HTTP 500"}
	if d, _ := decideSignup(failed, nil, nil, th); d != "review" {
		t.Fatalf("failed check = %s, want review", d)
	}
	if d, _ := decideSignup(&checkResult{Kind: "email", Skipped: "not an email address"}, nil, nil, th); d != "block" {
		t.Fatalf("malformed email = %s, want block", d)
	}
	// --review-risk applies to the score of an otherwise clean email that
	// summarize labels risky at the default 50.
	scored := result("email", `{"disposable":false,"risk_score":60,"dns":{"mx":true}}`)
	if d, r := decideSignup(scored, nil, nil, th); d != "review" || !strings.Contains(strings.Join(r, ","), "risk score 60") {
		t.Fatalf("score 60 at --review-risk 50 = %s %v, want review", d, r)
	}
	high := signupThresholds{BlockThreat: 75, ReviewThreat: 40, ReviewRisk: 80}
	if d, r := decideSignup(scored, nil, nil, high); d != "allow" {
		t.Fatalf("score 60 at --review-risk 80 = %s %v, want allow", d, r)
	}
	role := result("email", `{"disposable":false,"risk_score":60,"role_account":true,"dns":{"mx":true}}`)
	if d, r := decideSignup(role, nil, nil, high); d != "review" || !strings.Contains(strings.Join(r, ","), "role account") || strings.Contains(strings.Join(r, ","), "risk score") {
		t.Fatalf("role account at --review-risk 80 = %s %v, want review for the role account only", d, r)
	}
}

func TestNameMatch(t *testing.T) {
	cases := []struct{ a, b, want string }{
		{"Michelin SCA", "MANUFACTURE FRANCAISE DES PNEUMATIQUES MICHELIN", "match"},
		{"Société Générale S.A.", "SOCIETE GENERALE", "match"},
		{"Acme GmbH", "MICHELIN SCA", "mismatch"},
		{"Acme Widgets Europe", "ACME HOLDING", "partial"},
		{"", "X", ""},
	}
	for _, c := range cases {
		if got, _ := nameMatch(c.a, c.b); got != c.want {
			t.Errorf("nameMatch(%q, %q) = %q, want %q", c.a, c.b, got, c.want)
		}
	}
}

func TestAssessSupplier(t *testing.T) {
	s := &kybSupplier{Name: "Acme", vatResult: result("vat", `{"valid":true,"company_name":"ACME SAS","country_code":"FR"}`),
		ibanResult: result("iban", `{"valid":true,"country_code":"DE","in_sepa_zone":true}`)}
	assessSupplier(s)
	if s.Status != "review" || s.NameMatch != "match" || !strings.Contains(strings.Join(s.Reasons, ","), "bank account in DE") {
		t.Fatalf("cross-border supplier = %+v", s)
	}
	s = &kybSupplier{vatResult: result("vat", `{"valid":false,"country_code":"FR"}`)}
	assessSupplier(s)
	if s.Status != "fail" {
		t.Fatalf("invalid VAT status = %s, want fail", s.Status)
	}
	s = &kybSupplier{vatResult: result("vat", `{"valid":true,"country_code":"EL"}`), ibanResult: result("iban", `{"valid":true,"country_code":"GR","in_sepa_zone":true}`)}
	assessSupplier(s)
	if s.Status != "ok" {
		t.Fatalf("Greek EL/GR supplier = %s %v, want ok", s.Status, s.Reasons)
	}
}

func TestDiffAnswers(t *testing.T) {
	before := obj(t, `{"valid":true,"company_name":"ACME SAS ","company_address":"1 RUE"}`)
	after := obj(t, `{"valid":false,"company_name":"acme sas","company_address":"2 RUE"}`)
	got := diffAnswers("vat", before, after)
	if len(got) != 2 || got[0].Field != "valid" || got[1].Field != "company_address" {
		t.Fatalf("diffAnswers = %+v, want valid and company_address", got)
	}
}

func TestRollUpASNs(t *testing.T) {
	answers := []ipAnswer{
		ipAnswerFrom("1.1.1.1", obj(t, `{"threat_score":90,"is_vpn":true,"asn":{"asn":9009,"org":"M247"},"location":{"country_code":"ro"}}`)),
		ipAnswerFrom("1.1.1.2", obj(t, `{"threat_score":70,"asn":{"asn":9009,"org":"M247"},"location":{"country_code":"NL"}}`)),
		ipAnswerFrom("8.8.8.8", obj(t, `{"threat_score":0,"asn":{"asn":15169,"org":"Google"}}`)),
	}
	groups := rollUpASNs(answers)
	if len(groups) != 2 || groups[0].ASN != "9009" || groups[0].IPs != 2 || groups[0].AvgThreat != 80 || groups[0].VPN != 1 {
		t.Fatalf("rollUpASNs = %+v", groups)
	}
	if strings.Join(groups[0].Countries, ",") != "NL,RO" {
		t.Fatalf("countries = %v", groups[0].Countries)
	}
}

func TestReadValuesCSVAndPlain(t *testing.T) {
	dir := t.TempDir()
	csvPath := filepath.Join(dir, "leads.csv")
	if err := os.WriteFile(csvPath, []byte("\xef\xbb\xbfName;E-mail\nJane;jane@example.com\nEmpty;\nBob;bob@example.com\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	txtPath := filepath.Join(dir, "list.txt")
	if err := os.WriteFile(txtPath, []byte("# comment\n\nJANE@example.com\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := &cobra.Command{}
	cmd.SetIn(strings.NewReader("stdin@example.com\n"))
	vals, header, err := readValues(cmd, []string{csvPath, txtPath, "-"}, []string{"a@example.com,b@example.com"}, "", "email")
	if err != nil {
		t.Fatal(err)
	}
	if len(header) != 2 || header[1] != "E-mail" {
		t.Fatalf("header = %v", header)
	}
	got := make([]string, 0)
	for _, v := range vals {
		got = append(got, v.Value)
	}
	want := "jane@example.com,bob@example.com,JANE@example.com,stdin@example.com,a@example.com,b@example.com"
	if strings.Join(got, ",") != want {
		t.Fatalf("values = %v, want %s", got, want)
	}
	unique, dups := dedupeValues("email", vals)
	if len(unique) != 5 || dups != 1 {
		t.Fatalf("dedupe = %d unique, %d dups", len(unique), dups)
	}
	if _, _, err := readValues(cmd, []string{csvPath}, nil, "phone_number", "email"); err == nil {
		t.Fatal("missing column must fail")
	}
}

func TestVeilleErrorHints(t *testing.T) {
	quota := &client.APIError{Method: "GET", Path: "/v1/vat", StatusCode: 401, Body: `{"error":"API key daily quota exceeded"}`}
	if got := classifyAPIErrorOnly(quota); ExitCode(got) != 7 || !strings.Contains(got.Error(), "quota") {
		t.Fatalf("quota error = exit %d %v", ExitCode(got), got)
	}
	credits := &client.APIError{Method: "GET", Path: "/v1/vat", StatusCode: 402, Body: `{"error":"Insufficient credits"}`}
	if got := classifyAPIErrorOnly(credits); ExitCode(got) != 5 || !strings.Contains(got.Error(), "out of credits") {
		t.Fatalf("credits error = exit %d %v", ExitCode(got), got)
	}
	badKey := &client.APIError{Method: "GET", Path: "/v1/vat", StatusCode: 401, Body: `{"error":"Invalid API key"}`}
	if got := classifyAPIErrorOnly(badKey); ExitCode(got) != 4 {
		t.Fatalf("bad key = exit %d, want 4", ExitCode(got))
	}
	if !isTransientRateLimit(401, []byte(`{"error":"Rate limit exceeded"}`)) || isTransientRateLimit(401, []byte(`{"error":"Rate limit exceeded: monthly quota"}`)) {
		t.Fatal("isTransientRateLimit misclassified")
	}
	if !isFatalAPIError(credits) || isFatalAPIError(errors.New("HTTP 400")) {
		t.Fatal("isFatalAPIError misclassified")
	}
}

func TestKindForEndpointAndPrices(t *testing.T) {
	for in, want := range map[string]string{"intelligence/emailq": "emailq", "/v1/intelligence/email": "email", "vat/iban": "iban", "/v1/vat": "vat", "vat/rates": ""} {
		if got := kindForEndpoint(in); got != want {
			t.Errorf("kindForEndpoint(%q) = %q, want %q", in, got, want)
		}
	}
	if creditsForPath("/v1/intelligence/emailq") != 5 || creditsForPath("/v1/usage") != 0 || creditsForPath("/v1/vat/rates") != 1 {
		t.Fatal("creditsForPath prices drifted")
	}
}

func TestProjectRunway(t *testing.T) {
	now := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	b := &spendBalance{Remaining: 100, RenewalDate: "2026-12-31T00:00:00Z"}
	projectRunway(b, 100, 10, now)
	if b.BurnPerDay != 10 || b.DaysLeft != 10 || b.RunsOutOn != "2026-12-11" || b.LastsUntilRenewal == nil || *b.LastsUntilRenewal {
		t.Fatalf("projectRunway = %+v", b)
	}
}

// mockVeille serves the check endpoints and counts calls per path.
func mockVeille(t *testing.T, calls *map[string]*int64) *httptest.Server {
	t.Helper()
	counts := map[string]*int64{}
	for _, k := range kindNames {
		counts[checkKinds[k].Path] = new(int64)
	}
	counts["/v1/usage"] = new(int64)
	*calls = counts
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if n, ok := counts[r.URL.Path]; ok {
			atomic.AddInt64(n, 1)
		}
		q := r.URL.Query().Get("query")
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/vat":
			if strings.HasPrefix(q, "XX") {
				w.WriteHeader(400)
				fmt.Fprint(w, `{"error":"Invalid country code"}`)
				return
			}
			fmt.Fprintf(w, `{"valid":true,"vat_number":%q,"company_name":"ACME SAS","country_code":"FR"}`, q)
		case "/v1/intelligence/domain":
			fmt.Fprintf(w, `{"domain":%q,"risk_score":10,"ct":%q}`, q, r.URL.Query().Get("certificate_transparency"))
		case "/v1/intelligence/ip":
			fmt.Fprintf(w, `{"ip":%q,"threat_score":5,"asn":{"asn":15169,"org":"Google"}}`, q)
		case "/v1/usage":
			fmt.Fprint(w, `{"remaining":90,"total_used":10,"subscription":{"used":10,"total":100,"remaining":90,"percent_used":10},"credits":{"given":0,"consumed":0,"remaining":0},"renewal_date":"2027-01-01"}`)
		default:
			w.WriteHeader(404)
			fmt.Fprint(w, `{"error":"not found"}`)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func runRoot(t *testing.T, args ...string) (string, error) {
	t.Helper()
	cmd := RootCmd()
	cmd.SetArgs(args)
	var out, errOut bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errOut)
	err := cmd.Execute()
	return out.String(), err
}

func TestBatchReusesStoredAnswers(t *testing.T) {
	testenv.Isolate(t)
	var calls map[string]*int64
	srv := mockVeille(t, &calls)
	t.Setenv("VEILLE_BASE_URL", srv.URL)
	t.Setenv("VEILLE_API_KEY", "test-key-for-mock")

	out, err := runRoot(t, "batch", "vat", "FR40303265045", "fr 40303265045", "XX1", "--json", "--no-data")
	if err != nil {
		t.Fatalf("batch: %v\n%s", err, out)
	}
	var view batchView
	if err := json.Unmarshal([]byte(out), &view); err != nil {
		t.Fatalf("batch output: %v\n%s", err, out)
	}
	if view.Unique != 2 || view.Checked != 1 || view.Credits != 1 || view.Skipped != 1 || atomic.LoadInt64(calls["/v1/vat"]) != 1 {
		t.Fatalf("first batch = %+v, vat calls %d", view, atomic.LoadInt64(calls["/v1/vat"]))
	}
	out, err = runRoot(t, "batch", "vat", "FR40303265045", "--json")
	if err != nil {
		t.Fatalf("second batch: %v", err)
	}
	view = batchView{}
	_ = json.Unmarshal([]byte(out), &view)
	if view.Reused != 1 || view.Credits != 0 || atomic.LoadInt64(calls["/v1/vat"]) != 1 {
		t.Fatalf("second batch = %+v, vat calls %d (want reuse, no new call)", view, atomic.LoadInt64(calls["/v1/vat"]))
	}
	// The typed endpoint command feeds the same history through the transport.
	if _, err := runRoot(t, "intelligence", "ip", "--query", "8.8.8.8", "--json"); err != nil {
		t.Fatalf("intelligence ip: %v", err)
	}
	out, err = runRoot(t, "asn", "--json")
	if err != nil || !strings.Contains(out, `"15169"`) {
		t.Fatalf("asn after typed ip check: %v\n%s", err, out)
	}
	out, err = runRoot(t, "spend", "--json", "--by", "kind")
	if err != nil {
		t.Fatalf("spend: %v", err)
	}
	var sp spendView
	_ = json.Unmarshal([]byte(out), &sp)
	if sp.Credits != 3 || sp.CreditsSaved != 1 || sp.Balance == nil || sp.Balance.Remaining != 90 {
		t.Fatalf("spend = %+v", sp)
	}
}

func TestBatchResumeMatchesOptions(t *testing.T) {
	testenv.Isolate(t)
	var calls map[string]*int64
	srv := mockVeille(t, &calls)
	t.Setenv("VEILLE_BASE_URL", srv.URL)
	t.Setenv("VEILLE_API_KEY", "test-key-for-mock")
	out := filepath.Join(t.TempDir(), "domains.jsonl")
	domainCalls := calls["/v1/intelligence/domain"]

	steps := []struct {
		args             []string
		resumed, checked int
		calls            int64
	}{
		{nil, 0, 1, 1},
		{nil, 1, 0, 1},
		// Answers made without the option do not satisfy a run that asks for it.
		{[]string{"--certificate-transparency"}, 0, 1, 2},
		{[]string{"--certificate-transparency"}, 1, 0, 2},
	}
	for i, st := range steps {
		args := append([]string{"batch", "domain", "example.com", "--out", out, "--json", "--reuse-within", "0s"}, st.args...)
		got, err := runRoot(t, args...)
		if err != nil {
			t.Fatalf("step %d: %v\n%s", i, err, got)
		}
		var view batchView
		if err := json.Unmarshal([]byte(got), &view); err != nil {
			t.Fatalf("step %d output: %v\n%s", i, err, got)
		}
		if view.Resumed != st.resumed || view.Checked != st.checked || atomic.LoadInt64(domainCalls) != st.calls {
			t.Fatalf("step %d = %+v, domain calls %d", i, view, atomic.LoadInt64(domainCalls))
		}
	}
	b, err := os.ReadFile(out)
	if err != nil || !strings.Contains(string(b), `"options":"certificate_transparency=true"`) {
		t.Fatalf("--out records: %v\n%s", err, b)
	}
}

func TestBatchKeepsAnswersWhenOutWriteFails(t *testing.T) {
	testenv.Isolate(t)
	var calls map[string]*int64
	srv := mockVeille(t, &calls)
	t.Setenv("VEILLE_BASE_URL", srv.URL)
	t.Setenv("VEILLE_API_KEY", "test-key-for-mock")
	orig := batchWriteLine
	batchWriteLine = func(io.Writer, any) error { return errors.New("no space left on device") }
	t.Cleanup(func() { batchWriteLine = orig })

	out := filepath.Join(t.TempDir(), "vat.jsonl")
	got, err := runRoot(t, "batch", "vat", "FR40303265045", "DE811569869", "--out", out, "--json", "--no-data")
	if err == nil || !strings.Contains(err.Error(), "no space left on device") {
		t.Fatalf("batch with a failing --out: err = %v, want the write error", err)
	}
	var view batchView
	if jerr := json.Unmarshal([]byte(got), &view); jerr != nil {
		t.Fatalf("batch output: %v\n%s", jerr, got)
	}
	if view.Checked != 2 || view.Unsaved != 2 || len(view.Results) != 2 || view.OutError == "" {
		t.Fatalf("view = %+v, want both paid answers kept in the report", view)
	}
}

func TestPreflightAndEmptyStore(t *testing.T) {
	testenv.Isolate(t)
	var calls map[string]*int64
	srv := mockVeille(t, &calls)
	t.Setenv("VEILLE_BASE_URL", srv.URL)
	t.Setenv("VEILLE_API_KEY", "test-key-for-mock")
	out, err := runRoot(t, "preflight", "emailq", "--value", "a@example.com,a@example.com,bad", "--json")
	if err != nil {
		t.Fatalf("preflight: %v", err)
	}
	var pv preflightView
	_ = json.Unmarshal([]byte(out), &pv)
	if pv.ToCall != 1 || pv.Credits != 5 || pv.Duplicates != 1 || pv.InvalidSyntax != 1 || pv.Fits == nil || !*pv.Fits {
		t.Fatalf("preflight = %+v\n%s", pv, out)
	}
	for _, args := range [][]string{{"recheck", "--kind", "vat", "--json"}, {"asn", "--json"}, {"spend", "--json", "--data-source", "local"}} {
		if out, err := runRoot(t, args...); err != nil {
			t.Fatalf("%v on an empty store: %v\n%s", args, err, out)
		}
	}
}

func TestCapIgnoresFreeValues(t *testing.T) {
	testenv.Isolate(t)
	var calls map[string]*int64
	srv := mockVeille(t, &calls)
	t.Setenv("VEILLE_BASE_URL", srv.URL)
	t.Setenv("VEILLE_API_KEY", "test-key-for-mock")

	// One paid value and one malformed value fit a 1-credit cap.
	out, err := runRoot(t, "batch", "vat", "FR40303265045", "1", "--max-credits", "1", "--concurrency", "1", "--json")
	if err != nil {
		t.Fatalf("batch under cap: %v\n%s", err, out)
	}
	var view batchView
	_ = json.Unmarshal([]byte(out), &view)
	if view.Checked != 1 || view.Skipped != 1 || view.NotRun != 0 {
		t.Fatalf("batch under cap = %+v", view)
	}
	// A reusable value is free too, so it still runs after the cap is spent.
	out, err = runRoot(t, "batch", "vat", "DE811569869", "FR40303265045", "--max-credits", "1", "--concurrency", "1", "--json")
	if err != nil {
		t.Fatalf("batch with reuse under cap: %v\n%s", err, out)
	}
	view = batchView{}
	_ = json.Unmarshal([]byte(out), &view)
	if view.Reused != 1 || view.NotRun != 0 {
		t.Fatalf("batch with reuse = %+v", view)
	}
}

func TestConfigureStoreScopeMatchesCLI(t *testing.T) {
	testenv.Isolate(t)
	t.Setenv("VEILLE_API_KEY", "test-key-for-scope")
	configureDefaultDBScope("")
	wantHash, _, _ := currentDefaultDBScope()
	if wantHash == "" {
		t.Fatal("the CLI scope is empty with a key set")
	}
	cfg, err := config.Load("")
	if err != nil {
		t.Fatal(err)
	}
	setDefaultDBScopeIdentity("", "", "")
	ConfigureStoreScope(cfg)
	if got, _, _ := currentDefaultDBScope(); got != wantHash {
		t.Fatalf("MCP scope = %q, CLI scope = %q", got, wantHash)
	}
}
