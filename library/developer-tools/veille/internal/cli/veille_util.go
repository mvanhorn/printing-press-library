// Copyright 2026 Josselin and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

// Input reading (plain lists, CSV/TSV files, stdin), flag parsing and output
// helpers shared by the hand-written Veille commands.

import (
	"bufio"
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/developer-tools/veille/internal/client"
	"github.com/mvanhorn/printing-press-library/library/developer-tools/veille/internal/cliutil"
)

// parseSinceFlag accepts "7d", "12h", "2w", a Go duration, an RFC 3339 time
// or a YYYY-MM-DD date, and returns the window start as a tsLayout string.
// An empty value returns "" (no lower bound).
func parseSinceFlag(name, v string) (string, error) {
	v = strings.TrimSpace(v)
	if v == "" {
		return "", nil
	}
	if t, err := time.Parse(time.RFC3339, v); err == nil {
		return t.UTC().Format(tsLayout), nil
	}
	if t, err := time.Parse("2006-01-02", v); err == nil {
		return t.UTC().Format(tsLayout), nil
	}
	d, err := cliutil.ParseDurationLoose(v)
	if err != nil || d < 0 {
		return "", usageErr(fmt.Errorf("invalid --%s %q: use 7d, 12h, 2w, a date (2026-12-01) or an RFC 3339 time", name, v))
	}
	return tsBefore(d), nil
}

// parseMaxAge parses a reuse window such as 24h or 7d; "" or "0" disables
// reuse, and so does --no-cache.
func parseMaxAge(name, v string, noCache bool) (time.Duration, error) {
	v = strings.TrimSpace(v)
	if v == "" || v == "0" || noCache {
		return 0, nil
	}
	d, err := cliutil.ParseDurationLoose(v)
	if err != nil || d < 0 {
		return 0, usageErr(fmt.Errorf("invalid --%s %q: use a duration such as 24h or 7d (0 always calls the API)", name, v))
	}
	return d, nil
}

// emitResult writes v as filtered JSON for machines and agents, or rows as a
// table when a person reads a terminal. rows may be nil to always use JSON.
// --csv writes rows as CSV (header only when there are none).
func emitResult(cmd *cobra.Command, flags *rootFlags, v any, rows []map[string]any, cols []string, empty string) error {
	w := cmd.OutOrStdout()
	if flags.csv && rows != nil && flags.selectFields == "" {
		if len(rows) == 0 {
			writeCSVRow(w, cols)
			return nil
		}
		return writeCSVTable(w, rows, cols)
	}
	if rows != nil && wantsHumanTable(w, flags) {
		if len(rows) == 0 {
			if empty != "" {
				fmt.Fprintln(cmd.ErrOrStderr(), empty)
			}
			return nil
		}
		if len(cols) > 0 {
			return printColumns(w, rows, cols)
		}
		return printAutoTable(w, rows)
	}
	return printJSONFiltered(w, v, flags)
}

// printColumns prints rows as an aligned table in the given column order,
// dropping columns that are empty in every row.
func printColumns(w io.Writer, rows []map[string]any, cols []string) error {
	used := make([]string, 0, len(cols))
	for _, c := range cols {
		for _, r := range rows {
			if cell := formatTabularCell(r[c]); cell != "" && cell != "false" && cell != "0" {
				used = append(used, c)
				break
			}
		}
	}
	if len(used) == 0 {
		used = cols
	}
	tw := newTabWriter(w)
	fmt.Fprintln(tw, strings.ToUpper(strings.Join(used, "\t")))
	for _, r := range rows {
		cells := make([]string, len(used))
		for i, c := range used {
			cells[i] = truncate(terminalText(w, formatTabularCell(r[c])), 70)
		}
		fmt.Fprintln(tw, strings.Join(cells, "\t"))
	}
	return tw.Flush()
}

// writeCSVTable writes rows with the given column order (extra keys after).
func writeCSVTable(w io.Writer, rows []map[string]any, cols []string) error {
	if len(cols) == 0 {
		return writeCSVRows(w, rows)
	}
	writeCSVRow(w, cols)
	for _, r := range rows {
		vals := make([]string, len(cols))
		for i, c := range cols {
			vals[i] = formatTabularCell(r[c])
		}
		writeCSVRow(w, vals)
	}
	return nil
}

func warnf(w io.Writer, format string, a ...any) {
	fmt.Fprintf(w, "warning: "+format+"\n", a...)
}

// workCtx bounds multi-call work by --timeout only when the user set it: the
// default is a per-request timeout the client already applies.
func workCtx(cmd *cobra.Command, flags *rootFlags) (context.Context, context.CancelFunc) {
	if cmd.Flags().Changed("timeout") || (cmd.Root() != nil && cmd.Root().PersistentFlags().Changed("timeout")) {
		return boundCtx(cmd.Context(), flags)
	}
	return context.WithCancel(cmd.Context())
}

// runPool calls fn(i) for every i in [0, n), at most workers at a time, and
// returns when all calls are done or stop() reports true.
func runPool(workers, n int, stop func() bool, fn func(i int)) {
	if workers < 1 {
		workers = 1
	}
	next := make(chan int)
	var wg sync.WaitGroup
	for w := 0; w < min(workers, n); w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range next {
				fn(i)
			}
		}()
	}
	for i := 0; i < n; i++ {
		if stop != nil && stop() {
			break
		}
		next <- i
	}
	close(next)
	wg.Wait()
}

// ---------------------------------------------------------------------------
// Tables

// table is a parsed input file: a header (synthesized as "value" for plain
// lists) and its rows.
type table struct {
	Source string
	Header []string
	Rows   [][]string
	Lines  []int // 1-based line number of each row in the source
	IsCSV  bool
}

// maxInputBytes bounds one input file or stdin.
const maxInputBytes = 64 << 20

// readTable reads a CSV/TSV file (detected by extension or by a delimiter in
// the first line when forceCSV is set) or a plain list with one value per
// line ("#" comments and blank lines skipped). "-" reads stdin.
func readTable(cmd *cobra.Command, path string, forceCSV bool) (table, error) {
	var raw []byte
	var err error
	name := path
	if path == "-" {
		name = "stdin"
		raw, err = io.ReadAll(io.LimitReader(cmd.InOrStdin(), maxInputBytes+1))
	} else {
		var f *os.File
		if f, err = os.Open(filepath.Clean(path)); err == nil {
			// LimitReader also bounds FIFOs and growing files, whose
			// size Stat cannot tell.
			raw, err = io.ReadAll(io.LimitReader(f, maxInputBytes+1))
			_ = f.Close()
		}
	}
	if err != nil {
		return table{}, usageErr(fmt.Errorf("reading %s: %w", name, err))
	}
	if len(raw) > maxInputBytes {
		return table{}, usageErr(fmt.Errorf("%s is over %d MB; split the input", name, maxInputBytes>>20))
	}
	raw = bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf"))
	ext := strings.ToLower(filepath.Ext(path))
	firstLine := string(raw)
	if i := strings.IndexByte(firstLine, '\n'); i >= 0 {
		firstLine = firstLine[:i]
	}
	delim := detectDelimiter(firstLine, ext)
	isCSV := ext == ".csv" || ext == ".tsv" || (forceCSV && delim != 0)
	if !isCSV {
		t := table{Source: name, Header: []string{"value"}}
		sc := bufio.NewScanner(bytes.NewReader(raw))
		sc.Buffer(make([]byte, 0, 64*1024), 1<<20)
		n := 0
		for sc.Scan() {
			n++
			line := strings.TrimSpace(sc.Text())
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			t.Rows = append(t.Rows, []string{line})
			t.Lines = append(t.Lines, n)
		}
		if err := sc.Err(); err != nil {
			return table{}, usageErr(fmt.Errorf("reading %s: %w", name, err))
		}
		return t, nil
	}
	if delim == 0 {
		delim = ','
	}
	r := csv.NewReader(bytes.NewReader(raw))
	r.Comma = delim
	r.FieldsPerRecord = -1
	r.LazyQuotes = true
	t := table{Source: name, IsCSV: true}
	for {
		rec, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return table{}, usageErr(fmt.Errorf("parsing %s as CSV: %w", name, err))
		}
		line, _ := r.FieldPos(0)
		if t.Header == nil {
			t.Header = rec
			for i := range t.Header {
				t.Header[i] = strings.TrimSpace(t.Header[i])
			}
			continue
		}
		empty := true
		for _, cell := range rec {
			if strings.TrimSpace(cell) != "" {
				empty = false
				break
			}
		}
		if !empty {
			t.Rows = append(t.Rows, rec)
			t.Lines = append(t.Lines, line)
		}
	}
	return t, nil
}

// detectDelimiter picks the CSV delimiter from the header line.
func detectDelimiter(line, ext string) rune {
	if ext == ".tsv" {
		return '\t'
	}
	best, bestN := rune(0), 0
	for _, d := range []rune{',', ';', '\t', '|'} {
		if n := strings.Count(line, string(d)); n > bestN {
			best, bestN = d, n
		}
	}
	return best
}

var emailAliases = []string{"email", "e-mail", "mail", "email_address", "emailaddress", "courriel"}

// columnAliases are the header names tried when no column is given.
var columnAliases = map[string][]string{
	"email":  emailAliases,
	"emailq": emailAliases,
	"phone":  {"phone", "phone_number", "mobile", "tel", "telephone", "téléphone", "number"},
	"ip":     {"ip", "ip_address", "ipaddress", "client_ip", "remote_addr"},
	"domain": {"domain", "website", "site", "url", "host"},
	"vat":    {"vat", "vat_number", "vatnumber", "vat_id", "tva", "tva_intracom", "ust_id"},
	"iban":   {"iban", "bank_account", "account_iban"},
	"name":   {"name", "company", "company_name", "supplier", "vendor", "legal_name", "raison_sociale"},
}

// findColumn returns the index of a column chosen by name (case-insensitive)
// or 1-based number; when want is empty it tries the aliases of kind. It
// returns -1 (no error) when want is empty and nothing matches.
func findColumn(header []string, want, kind string) (int, error) {
	if want = strings.TrimSpace(want); want != "" {
		if n, err := strconv.Atoi(want); err == nil {
			if n < 1 || n > len(header) {
				return -1, usageErr(fmt.Errorf("column %d is out of range (the file has %d columns)", n, len(header)))
			}
			return n - 1, nil
		}
		for i, h := range header {
			if strings.EqualFold(strings.TrimSpace(h), want) {
				return i, nil
			}
		}
		return -1, usageErr(fmt.Errorf("no column named %q; the header has: %s", want, strings.Join(header, ", ")))
	}
	for _, alias := range columnAliases[kind] {
		for i, h := range header {
			if strings.EqualFold(strings.TrimSpace(h), alias) {
				return i, nil
			}
		}
	}
	return -1, nil
}

// inputValue is one value to check, with the row it came from.
type inputValue struct {
	Value  string
	Source string
	Line   int
	Row    []string
}

// readValues gathers the values of one kind from files (CSV column or plain
// list; "-" is stdin) and inline values, in order.
func readValues(cmd *cobra.Command, files []string, inline []string, column, kind string) ([]inputValue, []string, error) {
	out := make([]inputValue, 0)
	var header []string
	for _, f := range files {
		t, err := readTable(cmd, f, column != "")
		if err != nil {
			return nil, nil, err
		}
		idx := 0
		if t.IsCSV {
			idx, err = findColumn(t.Header, column, kind)
			if err != nil {
				return nil, nil, err
			}
			if idx < 0 {
				return nil, nil, usageErr(fmt.Errorf("%s: no %s column found; pass --column <name or number> (header: %s)", t.Source, kind, strings.Join(t.Header, ", ")))
			}
			if header == nil {
				header = t.Header
			} else if strings.Join(header, "\x00") != strings.Join(t.Header, "\x00") {
				return nil, nil, usageErr(fmt.Errorf("%s has different columns than the first CSV file; check files with the same header together", t.Source))
			}
		}
		for i, row := range t.Rows {
			v := ""
			if idx < len(row) {
				v = strings.TrimSpace(row[idx])
			}
			if v == "" {
				continue
			}
			if !t.IsCSV {
				row = nil
			}
			out = append(out, inputValue{Value: v, Source: t.Source, Line: t.Lines[i], Row: row})
		}
	}
	for _, v := range inline {
		for _, part := range strings.Split(v, ",") {
			if part = strings.TrimSpace(part); part != "" {
				out = append(out, inputValue{Value: part, Source: "flag"})
			}
		}
	}
	return out, header, nil
}

// dedupeValues keeps the first occurrence of each normalized value.
func dedupeValues(kind string, in []inputValue) (unique []inputValue, duplicates int) {
	seen := map[string]bool{}
	unique = make([]inputValue, 0, len(in))
	for _, v := range in {
		key := normalizeInput(kind, v.Value)
		if seen[key] {
			duplicates++
			continue
		}
		seen[key] = true
		unique = append(unique, v)
	}
	return unique, duplicates
}

// costPlan is what a list of values will cost before any call.
type costPlan struct {
	Kind          string `json:"kind"`
	Inputs        int    `json:"inputs"`
	Unique        int    `json:"unique"`
	Duplicates    int    `json:"duplicates"`
	InvalidSyntax int    `json:"invalid_syntax"`
	Reusable      int    `json:"reusable"`
	ToCall        int    `json:"to_call"`
	PricePerCall  int    `json:"price_per_call"`
	Credits       int    `json:"credits_needed"`
	CreditsSaved  int    `json:"credits_saved_by_reuse"`
}

// planCost counts what checking values would cost: duplicates and
// implausible values are free, stored answers within maxAge are reused.
func planCost(ctx context.Context, kind string, values []inputValue, extra map[string]string, maxAge time.Duration) costPlan {
	k := checkKinds[kind]
	unique, dups := dedupeValues(kind, values)
	p := costPlan{Kind: kind, Inputs: len(values), Unique: len(unique), Duplicates: dups, PricePerCall: k.Credits}
	db := vlStoreIfPresent(ctx)
	opts := optionsKey(kind, extra)
	for _, v := range unique {
		n := normalizeInput(kind, v.Value)
		if inputProblem(kind, n) != "" {
			p.InvalidSyntax++
			continue
		}
		if _, ok := reusableCheck(ctx, db, kind, n, opts, maxAge); ok {
			p.Reusable++
			continue
		}
		p.ToCall++
	}
	p.Credits = p.ToCall * k.Credits
	p.CreditsSaved = (p.Reusable + p.Duplicates) * k.Credits
	return p
}

// writeJSONLine appends one JSON object line to w.
func writeJSONLine(w io.Writer, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(w, "%s\n", b)
	return err
}

// ---------------------------------------------------------------------------
// Fan-out: the shared run loop of batch, clean, kyb and recheck.

// mcpDefaultCreditCap applies when an MCP host runs a fan-out command
// without --max-credits, so one agent call cannot drain the balance.
const mcpDefaultCreditCap = 50

// fanOutFlags are the flags every billable fan-out command shares.
type fanOutFlags struct {
	Concurrency int
	MaxCredits  int
	ReuseWithin string
	reuse       time.Duration
	cap         int
}

func addFanOutFlags(cmd *cobra.Command, f *fanOutFlags, defaultReuse string) {
	addSpendFlags(cmd, f, "")
	cmd.Flags().StringVar(&f.ReuseWithin, "reuse-within", defaultReuse, "Reuse a stored answer younger than this instead of paying again (0 = always call)")
}

// addSpendFlags adds --concurrency and --max-credits; note extends the
// --max-credits help.
func addSpendFlags(cmd *cobra.Command, f *fanOutFlags, note string) {
	cmd.Flags().IntVar(&f.Concurrency, "concurrency", 4, "Checks in flight at once (1-32)")
	cmd.Flags().IntVar(&f.MaxCredits, "max-credits", 0, "Refuse to start when the estimate is above this many credits, and stop if spend reaches it (0 = no cap; under MCP the cap is 50 unless set to a positive value"+note+")")
}

// reuseAnyAge is a reuse window that accepts any stored answer.
const reuseAnyAge = 100 * 365 * 24 * time.Hour

// maxRunInputs bounds the values of one fan-out run.
const maxRunInputs = 100000

// checkInputCount refuses runs over maxRunInputs.
func checkInputCount(n int) error {
	if n > maxRunInputs {
		return usageErr(fmt.Errorf("%d values is over the %d limit of one run; split the list", n, maxRunInputs))
	}
	return nil
}

// allFailedErr is the error of a run in which no check got an answer.
func allFailedErr(failures []fetchFailure) error {
	return apiErr(fmt.Errorf("all %d checks failed; first error: %s", len(failures), failures[0].Error))
}

// prepare validates the flags and resolves the reuse window and credit cap.
func (f *fanOutFlags) prepare(cmd *cobra.Command, flags *rootFlags) error {
	if f.Concurrency < 1 || f.Concurrency > 32 {
		return usageErr(fmt.Errorf("--concurrency must be between 1 and 32"))
	}
	if f.MaxCredits < 0 {
		return usageErr(fmt.Errorf("--max-credits cannot be negative"))
	}
	d, err := parseMaxAge("reuse-within", f.ReuseWithin, flags.noCache)
	if err != nil {
		return err
	}
	f.reuse = d
	f.cap = f.MaxCredits
	// Under an MCP host only a positive --max-credits changes the cap: an
	// agent copying the advertised default of 0 must not lift it.
	if f.cap <= 0 && cliutil.IsMCPChildEnv() {
		f.cap = mcpDefaultCreditCap
	}
	return nil
}

// checkEstimate refuses a run whose estimate is above the cap.
func (f *fanOutFlags) checkEstimate(estimate int, what string) error {
	if f.cap > 0 && estimate > f.cap {
		return usageErr(fmt.Errorf("%s needs %d credits and the cap is %d (--max-credits); raise the cap or split the input", what, estimate, f.cap))
	}
	return nil
}

// checkJob is one value to check.
type checkJob struct {
	Kind  string
	Value string
	Extra map[string]string
}

// fanOutRun is the outcome of runChecks.
type fanOutRun struct {
	Results   []checkResult
	Ran       []bool
	NotRun    int
	Spent     int
	Fatal     error
	StoppedBy string
	stopErr   error
}

// runChecks runs jobs workers at a time. It stops early on an error that
// would repeat on every call (bad key, quota, rate limit, no credits), when
// ctx ends, or before a call that could push spend over capCredits.
func runChecks(ctx context.Context, c *client.Client, jobs []checkJob, workers, capCredits int, reuse time.Duration, command string) fanOutRun {
	run := fanOutRun{Results: make([]checkResult, len(jobs)), Ran: make([]bool, len(jobs))}
	var mu sync.Mutex
	reserved := 0
	capHit := false
	stop := func() bool {
		mu.Lock()
		defer mu.Unlock()
		return run.Fatal != nil || ctx.Err() != nil
	}
	db := vlStoreIfPresent(ctx)
	runPool(workers, len(jobs), stop, func(i int) {
		// Values that cannot be valid, or that have a reusable stored
		// answer, cost nothing and run even after the cap is reached.
		price := checkKinds[jobs[i].Kind].Credits
		jobReuse := reuse
		input := normalizeInput(jobs[i].Kind, jobs[i].Value)
		if inputProblem(jobs[i].Kind, input) != "" {
			price = 0
		} else if db != nil && reuse > 0 {
			if _, ok := reusableCheck(ctx, db, jobs[i].Kind, input, optionsKey(jobs[i].Kind, jobs[i].Extra), reuse); ok {
				// Priced as free: reuse that answer even if it ages past
				// the window before the call, so this job never pays.
				price, jobReuse = 0, reuseAnyAge
			}
		}
		mu.Lock()
		if run.Fatal != nil || ctx.Err() != nil {
			mu.Unlock()
			return
		}
		if price > 0 && capCredits > 0 && run.Spent+reserved+price > capCredits {
			capHit = true
			mu.Unlock()
			return
		}
		reserved += price
		mu.Unlock()
		r := runCheck(ctx, c, jobs[i].Kind, jobs[i].Value, jobs[i].Extra, jobReuse, command)
		mu.Lock()
		defer mu.Unlock()
		reserved -= price
		run.Results[i], run.Ran[i] = r, true
		run.Spent += r.Credits
		if r.fatal != nil && run.Fatal == nil {
			run.Fatal = r.fatal
		}
	})
	for i := range jobs {
		if !run.answered(i) {
			run.NotRun++
		}
	}
	switch {
	case run.Fatal != nil:
		run.StoppedBy = apiErrorText(run.Fatal)
		run.stopErr = classifyAPIErrorOnly(run.Fatal)
	case ctx.Err() != nil && run.NotRun > 0:
		run.StoppedBy = "interrupted: " + ctx.Err().Error()
		run.stopErr = apiErr(fmt.Errorf("stopped before %d values ran: %w", run.NotRun, ctx.Err()))
	case capHit && run.NotRun > 0:
		run.StoppedBy = fmt.Sprintf("credit cap %d reached", capCredits)
		run.stopErr = apiErr(fmt.Errorf("stopped at the %d-credit cap with %d values not run; raise --max-credits to finish", capCredits, run.NotRun))
	}
	return run
}

// answered reports whether job i ran to an answer the run can use (a
// fatal error, like a job that never ran, does not count).
func (r fanOutRun) answered(i int) bool { return r.Ran[i] && r.Results[i].fatal == nil }

// err is the error a fan-out command returns after printing its report.
func (r fanOutRun) err() error { return r.stopErr }
