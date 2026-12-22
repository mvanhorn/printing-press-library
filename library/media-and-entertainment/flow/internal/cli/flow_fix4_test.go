// Copyright 2026 github-actionsbot and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

// Regression tests for the usability findings from the live CLI test.

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/pbkdf2"
	"crypto/sha1"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/flow/internal/cliutil/testenv"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/flow/internal/flowrpc"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/flow/internal/store"

	"github.com/spf13/cobra"
)

// encryptChromiumCookie is the inverse of decryptChromiumCookie, for tests.
func encryptChromiumCookie(t *testing.T, password, host, value string, metaVersion int) []byte {
	t.Helper()
	key, err := pbkdf2.Key(sha1.New, password, []byte("saltysalt"), 1003, 16)
	if err != nil {
		t.Fatal(err)
	}
	plain := []byte(value)
	if metaVersion >= 24 {
		sum := sha256.Sum256([]byte(host))
		plain = append(sum[:], plain...)
	}
	pad := aes.BlockSize - len(plain)%aes.BlockSize
	plain = append(plain, bytes.Repeat([]byte{byte(pad)}, pad)...)
	block, _ := aes.NewCipher(key)
	out := make([]byte, len(plain))
	cipher.NewCBCEncrypter(block, bytes.Repeat([]byte(" "), aes.BlockSize)).CryptBlocks(out, plain)
	return append([]byte("v10"), out...)
}

type synthCookie struct{ host, name, value string }

// writeSyntheticCookieDB builds a Chromium-shaped Cookies database.
func writeSyntheticCookieDB(t *testing.T, path, password string, metaVersion int, cookies []synthCookie) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, q := range []string{
		`CREATE TABLE meta (key TEXT PRIMARY KEY, value TEXT)`,
		`CREATE TABLE cookies (host_key TEXT, name TEXT, value TEXT, encrypted_value BLOB, path TEXT)`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(`INSERT INTO meta VALUES ('version', ?)`, metaVersion); err != nil {
		t.Fatal(err)
	}
	for _, c := range cookies {
		if _, err := db.Exec(`INSERT INTO cookies VALUES (?, ?, '', ?, '/')`, c.host, c.name, encryptChromiumCookie(t, password, c.host, c.value, metaVersion)); err != nil {
			t.Fatal(err)
		}
	}
}

// Item 2: the pure-Go reader decrypts v10 cookies at meta versions before
// and after 24 (host digest prefix), honours a plain value column, prefers
// the more specific host, and ignores other hosts.
func TestReadChromiumCookiesDecrypts(t *testing.T) {
	for _, mv := range []int{23, 24} {
		path := filepath.Join(t.TempDir(), "Cookies")
		writeSyntheticCookieDB(t, path, "pw-123", mv, []synthCookie{
			{".google.com", "SID", "sid-value"},
			{".google.com", "OSID", "parent-osid"},
			{"flow.google.com", "OSID", "flow-osid"},
			{".example.com", "OTHER", "nope"},
		})
		db, _ := sql.Open("sqlite", path)
		if _, err := db.Exec(`INSERT INTO cookies VALUES ('.google.com', 'HSID', 'plain-hsid', x'', '/')`); err != nil {
			t.Fatal(err)
		}
		db.Close()
		got, err := readChromiumCookies(path, "pw-123", cookieHosts)
		if err != nil {
			t.Fatalf("meta %d: %v", mv, err)
		}
		if got["SID"] != "sid-value" || got["OSID"] != "flow-osid" || got["HSID"] != "plain-hsid" || got["OTHER"] != "" || len(got) != 3 {
			t.Fatalf("meta %d: cookies = %v", mv, got)
		}
		if _, err := readChromiumCookies(path, "wrong", cookieHosts); err == nil || strings.Contains(err.Error(), "sid-value") {
			t.Fatalf("meta %d: wrong password = %v", mv, err)
		}
	}
}

// Item 2 end to end: on a Mac with only Brave installed, `auth login
// --browser brave` and plain `--browser` read the Brave profile, save the
// session and never print a cookie value.
func TestAuthLoginReadsBraveNatively(t *testing.T) {
	for _, args := range [][]string{{"--browser", "brave"}, {"--browser"}} {
		home := testenv.Isolate(t)
		t.Setenv("FLOW_COOKIES", "")
		t.Setenv("PATH", t.TempDir()) // no press-auth, no cookie tools
		root := filepath.Join(home, "Library", "Application Support")
		origSup, origRoot, origKey := nativeCookiesSupported, nativeBrowserRoot, keychainPassword
		t.Cleanup(func() { nativeCookiesSupported, nativeBrowserRoot, keychainPassword = origSup, origRoot, origKey })
		nativeCookiesSupported = func() bool { return true }
		nativeBrowserRoot = func() (string, error) { return root, nil }
		var asked []string
		keychainPassword = func(service, account string) (string, error) {
			asked = append(asked, service)
			return "brave-pw", nil
		}
		var cookies []synthCookie
		for _, name := range requiredAuthCookies() {
			host := ".google.com"
			if strings.Contains(name, "OSID") {
				host = "flow.google.com"
			}
			cookies = append(cookies, synthCookie{host, name, "SECRET-" + name})
		}
		writeSyntheticCookieDB(t, filepath.Join(root, "BraveSoftware", "Brave-Browser", "Default", "Cookies"), "brave-pw", 24, cookies)

		out, stderr, err := runFlowCLIA(t, append([]string{"auth", "login"}, args...)...)
		if err != nil {
			t.Fatalf("%v: %v\n%s%s", args, err, out, stderr)
		}
		if !strings.Contains(out, "Reading cookies from Brave profile Default") || !strings.Contains(out, "Found 11 cookies") {
			t.Fatalf("%v output = %q", args, out)
		}
		if strings.Contains(out+stderr, "SECRET-") {
			t.Fatalf("%v printed a cookie value", args)
		}
		if len(asked) != 1 || asked[0] != "Brave Safe Storage" {
			t.Fatalf("%v keychain lookups = %v", args, asked)
		}
	}
	// Off macOS the tool chain reads Chrome only, so an explicit Brave
	// request fails instead of storing Chrome's session.
	testenv.Isolate(t)
	t.Setenv("FLOW_COOKIES", "")
	origSup := nativeCookiesSupported
	t.Cleanup(func() { nativeCookiesSupported = origSup })
	nativeCookiesSupported = func() bool { return false }
	if _, stderr, err := runFlowCLIA(t, "auth", "login", "--browser", "brave"); err == nil || !strings.Contains(err.Error()+stderr, "--cookies-file") {
		t.Fatalf("--browser brave off macOS: err=%v stderr=%q", err, stderr)
	}
	if _, err := resolveLoginBrowser(false, "netscape", nil); err == nil || !strings.Contains(err.Error(), "brave") {
		t.Fatalf("unknown browser error = %v", err)
	}
	if _, err := resolveLoginBrowser(true, "brave", nil); err == nil {
		t.Fatal("--chrome with --browser brave must conflict")
	}
}

// Item 1: a missing Python backend never reaches the terminal as a
// traceback; the error carries only the exception line, and doctor's note
// names the install options.
func TestCookieProbeHidesTraceback(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 not installed")
	}
	r, w, _ := os.Pipe()
	orig := os.Stderr
	os.Stderr = w
	_, err := runPythonFile("python3", nil, "import pp_no_such_module_xyz")
	os.Stderr = orig
	w.Close()
	leaked, _ := io.ReadAll(r)
	if len(leaked) != 0 {
		t.Fatalf("helper stderr reached the terminal: %q", leaked)
	}
	if err == nil || !strings.Contains(err.Error(), "ModuleNotFoundError") || strings.Contains(err.Error(), "Traceback") {
		t.Fatalf("probe error = %v", err)
	}
	note := cookieToolMissingNote()
	for _, want := range []string{"pip install pycookiecheat", "cookie-scoop-cli", "barnardb/cookies"} {
		if !strings.Contains(note, want) {
			t.Fatalf("doctor note %q lacks %q", note, want)
		}
	}
}

// ttyBuffer is an in-memory stdout the CLI treats as a terminal.
type ttyBuffer struct{ bytes.Buffer }

func (*ttyBuffer) TerminalOverride() bool { return true }

func runFlowCLITTY(t *testing.T, args ...string) (string, string, error) {
	t.Helper()
	cmd := RootCmd()
	cmd.SetArgs(args)
	var out ttyBuffer
	var errb bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errb)
	err := cmd.Execute()
	return out.String(), errb.String(), err
}

// Item 4: in a terminal, `projects list` prints the projects as a table
// with the real count, and `projects get` as a one-row table; --json keeps
// the raw reply.
func TestProjectsHumanOutputIsATable(t *testing.T) {
	testenv.Isolate(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("rpcids") {
		case "UpteDb":
			_ = json.NewEncoder(w).Encode(map[string]any{"projects": []flowrpc.Project{
				{ID: fixProjectA, Title: "Harbor", CreatedAt: "2026-12-20T10:00:00Z"},
				{ID: fixProjectB, Title: "Lighthouse", CreatedAt: "2026-12-21T10:00:00Z"},
			}, "next_page_token": "tok-2"})
		case "ngNC2":
			// ngNC2 carries no create time.
			_ = json.NewEncoder(w).Encode(flowrpc.Project{ID: fixProjectA, Title: "Harbor"})
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	t.Setenv("FLOW_BASE_URL", srv.URL)
	out, stderr, err := runFlowCLITTY(t, "projects", "list", "--no-learn")
	if err != nil {
		t.Fatalf("projects list: %v\n%s", err, stderr)
	}
	for _, want := range []string{"ID", "TITLE", "CREATED", "Harbor", "Lighthouse", fixProjectB} {
		if !strings.Contains(out, want) {
			t.Fatalf("projects list table lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "next_page_token") || strings.Contains(out, "{") {
		t.Fatalf("projects list printed raw JSON:\n%s", out)
	}
	if !strings.Contains(stderr, "2 results (live)") {
		t.Fatalf("count line = %q, want 2 results", stderr)
	}
	if !strings.Contains(stderr, "more projects: run flow-pp-cli projects list --cursor tok-2") {
		t.Fatalf("table hid the next page token: stderr = %q", stderr)
	}

	// --select keeps the reply's field names on the csv, plain and
	// terminal paths, so creation times survive.
	for _, args := range [][]string{
		{"projects", "list", "--csv", "--select", "id,created_at", "--no-learn"},
		{"projects", "list", "--plain", "--select", "id,created_at", "--no-learn"},
		{"projects", "list", "--select", "id,created_at", "--no-learn"},
	} {
		sout, serr, err := runFlowCLITTY(t, args...)
		if err != nil {
			t.Fatalf("%v: %v\n%s", args, err, serr)
		}
		for _, want := range []string{fixProjectA, "2026-12-20T10:00:00Z", fixProjectB, "2026-12-21T10:00:00Z"} {
			if !strings.Contains(sout, want) {
				t.Fatalf("%v output lacks %q:\n%s", args, want, sout)
			}
		}
		if strings.Contains(sout, "Harbor") {
			t.Fatalf("%v ignored --select:\n%s", args, sout)
		}
	}
	sout, serr, err := runFlowCLITTY(t, "projects", "list", "--csv", "--no-learn")
	if err != nil || !strings.Contains(sout, "created_at") || !strings.Contains(serr, "--cursor tok-2") {
		t.Fatalf("csv output %q / stderr %q (%v)", sout, serr, err)
	}
	out, stderr, err = runFlowCLITTY(t, "projects", "get", fixProjectA, "--no-learn")
	if err != nil {
		t.Fatalf("projects get: %v\n%s", err, stderr)
	}
	if !strings.Contains(out, "TITLE") || !strings.Contains(out, "Harbor") || strings.Contains(out, "{") || !strings.Contains(stderr, "1 results (live)") {
		t.Fatalf("projects get = %q / %q", out, stderr)
	}
	if strings.Contains(out, "CREATED") {
		t.Fatalf("projects get kept a CREATED column that is empty on every row:\n%s", out)
	}
	out, _, err = runFlowCLIA(t, "projects", "list", "--json", "--no-learn")
	if err != nil || !strings.Contains(out, "next_page_token") || !strings.Contains(out, `"projects"`) {
		t.Fatalf("--json output changed: %v\n%s", err, out)
	}
}

// Item 3: the signed-out error and its hint name the same commands.
func TestSignedOutHintIsConsistent(t *testing.T) {
	testenv.Isolate(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(401)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{"code": 16, "status": "UNAUTHENTICATED", "message": flowrpc.ErrSignedOut.Error()}})
	}))
	defer srv.Close()
	t.Setenv("FLOW_BASE_URL", srv.URL)
	_, _, err := runFlowCLIA(t, "credits", "--no-learn")
	if err == nil {
		t.Fatal("signed-out credits must fail")
	}
	msg := err.Error()
	if strings.Contains(msg, "--chrome") || !strings.Contains(msg, "auth login --browser") || strings.Count(msg, "--cookies-file") < 2 {
		t.Fatalf("signed-out error is inconsistent:\n%s", msg)
	}
}

// Item 5: the CLI's bookkeeping (here the cached model catalog) is not Flow
// content: `search` never returns it and generic listings do not count it,
// whether it was written now or left in resources by an older version.
func TestSearchSkipsInternalBookkeeping(t *testing.T) {
	testenv.Isolate(t)
	resetFlowRecorderForTest()
	t.Cleanup(resetFlowRecorderForTest)
	path := defaultDBPath("flow-pp-cli")
	old, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	legacy, _ := json.Marshal(catalogSnapshot{CapturedAt: "2026-12-20T10:00:00Z", Models: []flowrpc.Model{{Name: "Flow Legacy Model"}}})
	if err := old.Upsert(catalogSnapshotType, catalogSnapshotID, legacy); err != nil {
		t.Fatal(err)
	}
	snap, _ := json.Marshal(CreditSnapshot{Balance: 5, CapturedAt: "2026-12-20T10:00:00Z", RefreshAt: "Flow"})
	if err := old.Upsert(creditSnapshotType, "2026-12-20T10:00:00Z", snap); err != nil {
		t.Fatal(err)
	}
	p, _ := json.Marshal(flowrpc.Project{ID: fixProjectA, Title: "Flow harbor"})
	if err := old.UpsertProjects(p); err != nil {
		t.Fatal(err)
	}
	old.Close()

	// The first recorder open moves the old rows; a new catalog write goes
	// to flow_internal directly.
	saveCatalogSnapshot([]flowrpc.Model{{Name: "Flow New Model"}})
	resetFlowRecorderForTest()

	out, stderr, err := runFlowCLIA(t, "search", "Flow", "--json", "--no-learn")
	if err != nil {
		t.Fatalf("search: %v\n%s", err, stderr)
	}
	if !strings.Contains(out, "Flow harbor") {
		t.Fatalf("search lost real content:\n%s", out)
	}
	for _, leak := range []string{"Legacy Model", "New Model", "captured_at", "refresh_at"} {
		if strings.Contains(out, leak) {
			t.Fatalf("search returned bookkeeping (%s):\n%s", leak, out)
		}
	}
	s, err := store.OpenReadOnly(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	status, err := s.Status()
	if err != nil {
		t.Fatal(err)
	}
	for kind := range status {
		if isFlowInternalType(kind) {
			t.Fatalf("generic status lists bookkeeping kind %s: %v", kind, status)
		}
	}
	// The readers still see both catalogs' data.
	if snapRead, ok := loadCatalogSnapshot(s); !ok || snapRead.Models[0].Name != "Flow New Model" {
		t.Fatalf("catalog cache = %+v %v", snapRead, ok)
	}
	if snaps, err := loadCreditSnapshots(s); err != nil || len(snaps) != 1 {
		t.Fatalf("moved credit snapshots = %v %v", snaps, err)
	}
}

// Item 7: an ambiguous variant names every candidate key with its price, in
// the finding message and the JSON candidates.
func TestEstimateAmbiguousVariantListsCandidates(t *testing.T) {
	cat := newPriceCatalog(testCatalog())
	out, _ := estimateQueue([]QueueItem{{ID: "a", Kind: "video", Model: "macaron_cookie", DurationSec: 8, Count: 1}}, cat, testEntitlements(), 100, "max", testNow)
	want := "set model to one of: macaron_cookie_t2v_8s (24), macaron_cookie_t2v_8s_360p (8)"
	var msg string
	for _, f := range out[0].Findings {
		if f.Code == resAmbiguousVariant {
			msg = f.Message
		}
	}
	if !strings.Contains(msg, want) {
		t.Fatalf("ambiguous finding = %q, want %q", msg, want)
	}
	b, _ := json.Marshal(out[0])
	if !strings.Contains(string(b), `"candidates":["macaron_cookie_t2v_8s (24)","macaron_cookie_t2v_8s_360p (8)"]`) || !strings.Contains(string(b), "set model to one of") {
		t.Fatalf("JSON item = %s", b)
	}
}

// Item 6: help examples and the dogfood fixture use model keys the live
// catalog offers today.
func TestQueueExamplesUseCurrentModelKeys(t *testing.T) {
	root := RootCmd()
	var help strings.Builder
	for _, path := range [][]string{{"queue", "add"}, {"queue", "estimate"}, {"queue", "handoff"}, {"queue", "collect"}} {
		c, _, err := root.Find(path)
		if err != nil {
			t.Fatal(err)
		}
		help.WriteString(c.Long + c.Example)
	}
	fixture, err := os.ReadFile(filepath.Join("..", "..", "testdata", "dogfood-fixtures", "queue-sample.json"))
	if err != nil {
		t.Fatal(err)
	}
	all := help.String() + string(fixture)
	for _, stale := range []string{"veo_3_1_fast", "imagen_4", "macaron_cookie_t2v_8s", `"Nano Banana 3"`} {
		if strings.Contains(all, stale) {
			t.Fatalf("stale model key %s in queue help or fixture", stale)
		}
	}
	for _, current := range []string{"veo_3_1_t2v_lite", "macaron_cookie_t2v_6s", "BELUGA"} {
		if !strings.Contains(all, current) {
			t.Fatalf("queue help and fixture lack %s", current)
		}
	}
}

// Item 8: handoff checks each item against the cached catalog: warnings
// without --strict, a refusal (nothing marked) with it, and a note when no
// catalog is cached.
func TestQueueHandoffChecksCatalog(t *testing.T) {
	testenv.Isolate(t)
	resetFlowRecorderForTest()
	t.Cleanup(resetFlowRecorderForTest)
	path := filepath.Join(t.TempDir(), "q.json")
	q := &QueueFile{ProjectID: fixProjectA, Items: []QueueItem{
		{ID: "ok", Kind: "video", Model: "veo_3_1_t2v_lite", DurationSec: 8, Count: 1, Prompt: "harbor", Status: QueuePending},
		{ID: "unknown", Kind: "video", Model: "veo_9_ultra", DurationSec: 8, Count: 1, Prompt: "x", Status: QueuePending},
		{ID: "ambiguous", Kind: "video", Model: "macaron_cookie", DurationSec: 8, Count: 1, Prompt: "y", Status: QueuePending},
	}}
	if err := saveQueueFile(path, q); err != nil {
		t.Fatal(err)
	}
	out, _, err := runFlowCLIA(t, "queue", "handoff", path, "--dry-run", "--json", "--no-learn")
	if err != nil || !strings.Contains(out, "catalog_note") || !strings.Contains(out, "no cached model catalog") {
		t.Fatalf("without a catalog: %v\n%s", err, out)
	}
	saveCatalogSnapshot(testCatalog())
	resetFlowRecorderForTest()

	out, _, err = runFlowCLIA(t, "queue", "handoff", path, "--dry-run", "--json", "--no-learn")
	if err != nil {
		t.Fatal(err)
	}
	var view handoffView
	decodeResults(t, out, &view)
	if len(view.Warnings) != 2 || !strings.HasPrefix(view.Warnings[0], "unknown: ") || !strings.HasPrefix(view.Warnings[1], "ambiguous: ") ||
		!strings.Contains(view.Warnings[1], "macaron_cookie_t2v_8s (24)") || !strings.Contains(view.Warnings[0], "run 'flow-pp-cli queue estimate") {
		t.Fatalf("warnings = %q", view.Warnings)
	}
	if _, _, err := runFlowCLIA(t, "queue", "handoff", path, "--strict", "--json", "--no-learn"); err == nil || !strings.Contains(err.Error(), "2 item(s) fail the catalog check") {
		t.Fatalf("--strict = %v", err)
	}
	if after, _ := loadQueueFile(path); after.Items[0].Status != QueuePending {
		t.Fatal("--strict refusal still marked items")
	}
	if _, _, err := runFlowCLIA(t, "queue", "handoff", path, "--json", "--no-learn"); err != nil {
		t.Fatalf("handoff without --strict must still run: %v", err)
	}
	if after, _ := loadQueueFile(path); after.Items[1].Status != QueueHandedOff {
		t.Fatal("handoff without --strict did not mark the items")
	}
}

// Item 10: the runway table hides 0-clip price points by default with a
// footer, --all shows them, and JSON keeps every row with affordable.
func TestRunwayHidesUnaffordableRows(t *testing.T) {
	r := runwayReport{Balance: 10, Tier: "max", Models: []runwayRow{
		{Model: "cheap_model", Cost: 5, Clips: 2, Affordable: true},
		{Model: "pricey_model", Cost: 20, Clips: 0},
		{Model: "priciest_model", Cost: 40, Clips: 0},
	}}
	render := func(all bool) string {
		cmd := &cobra.Command{}
		var out bytes.Buffer
		cmd.SetOut(&out)
		if err := renderRunway(cmd, r, all); err != nil {
			t.Fatal(err)
		}
		return out.String()
	}
	got := render(false)
	if !strings.Contains(got, "cheap_model") || strings.Contains(got, "pricey_model") {
		t.Fatalf("default table must show only affordable rows:\n%s", got)
	}
	if !strings.Contains(got, "2 options above your balance hidden (use --all)") {
		t.Fatalf("missing hidden-rows footer:\n%s", got)
	}
	got = render(true)
	if !strings.Contains(got, "pricey_model") || !strings.Contains(got, "priciest_model") || strings.Contains(got, "hidden (use --all)") {
		t.Fatalf("--all table must show every row and no footer:\n%s", got)
	}

	rows, _ := buildRunway(10, testCatalog(), testEntitlements(), runwayOptions{Tier: "max"})
	var sawAffordable, sawUnaffordable bool
	for _, row := range rows {
		if row.Affordable != (row.Clips > 0) {
			t.Fatalf("row %s: affordable=%v with clips=%d", row.Model, row.Affordable, row.Clips)
		}
		if row.Affordable {
			sawAffordable = true
		} else {
			sawUnaffordable = true
		}
	}
	if !sawUnaffordable {
		t.Fatalf("a 10-credit balance should leave some rows unaffordable in JSON: %+v", rows)
	}
	_ = sawAffordable
	b, _ := json.Marshal(rows[0])
	if !strings.Contains(string(b), `"affordable":`) {
		t.Fatalf("JSON row lacks affordable: %s", b)
	}
}

// Follow-up (a): with no credential from any source, doctor's Env Vars line
// is a WARN that points at auth login --browser, not a FAIL naming a
// "required" env var; Auth stays the failing line and --fail-on error still
// trips.
func TestDoctorEnvVarsNotRequiredWhenSignedOut(t *testing.T) {
	testenv.Isolate(t)
	t.Setenv("FLOW_COOKIES", "")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(404) }))
	defer srv.Close()
	t.Setenv("FLOW_BASE_URL", srv.URL)
	out, _, _ := runFlowCLITTY(t, "doctor", "--no-learn")
	if strings.Contains(out, "missing required") {
		t.Fatalf("doctor still calls FLOW_COOKIES required:\n%s", out)
	}
	if !strings.Contains(out, "WARN Env Vars: WARN no credentials: run flow-pp-cli auth login --browser (or set FLOW_COOKIES)") {
		t.Fatalf("Env Vars line not a WARN pointing at auth login:\n%s", out)
	}
	if !strings.Contains(out, "FAIL Auth: not configured") {
		t.Fatalf("Auth line must stay FAIL:\n%s", out)
	}
	if err := doctorExitForFailOn("error", map[string]any{"auth": "not configured", "env_vars": "WARN no credentials"}); err == nil {
		t.Fatal("--fail-on error must still trip with no credentials")
	}
	if err := doctorExitForFailOn("error", map[string]any{"auth": "configured", "env_vars": "OK 1/1 available"}); err != nil {
		t.Fatalf("--fail-on error tripped on a healthy report: %v", err)
	}
}
