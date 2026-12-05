// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/productivity/languagetool/internal/client"
	"github.com/mvanhorn/printing-press-library/library/productivity/languagetool/internal/cliutil"
	"github.com/mvanhorn/printing-press-library/library/productivity/languagetool/internal/config"
	"github.com/mvanhorn/printing-press-library/library/productivity/languagetool/internal/lt"
	"github.com/mvanhorn/printing-press-library/library/productivity/languagetool/internal/store"
)

// ltDoc is one input document.
type ltDoc struct {
	File     string
	Content  string
	Markdown bool
}

// ltCheckOpts holds the shared check flags used by check, fix, baseline and changed.
type ltCheckOpts struct {
	language           string
	motherTongue       string
	preferredVariants  string
	enabledRules       string
	disabledRules      string
	enabledCategories  string
	disabledCategories string
	enabledOnly        bool
	level              string
	data               string
	markdown           bool
	plain              bool
	onlyRules          string
	onlyCategories     string
	onlyIssueTypes     string
	maxBytes           int
	rate               float64
	noWords            bool
}

func addLTCheckFlags(cmd *cobra.Command, o *ltCheckOpts) {
	cmd.Flags().StringVarP(&o.language, "language", "l", "auto", "Language code like en-US, en-GB, de-DE, fr, or auto to detect (see 'languages')")
	cmd.Flags().StringVar(&o.motherTongue, "mother-tongue", "", "Your native language code (e.g. de) to enable false-friend checks")
	cmd.Flags().StringVar(&o.preferredVariants, "preferred-variants", "", "Comma-separated variants used with --language auto, e.g. en-GB,de-AT")
	cmd.Flags().StringVar(&o.enabledRules, "enabled-rules", "", "Comma-separated rule IDs to enable on the server (e.g. EN_QUOTES)")
	cmd.Flags().StringVar(&o.disabledRules, "disabled-rules", "", "Comma-separated rule IDs to disable on the server (e.g. WHITESPACE_RULE,EN_QUOTES)")
	cmd.Flags().StringVar(&o.enabledCategories, "enabled-categories", "", "Comma-separated category IDs to enable on the server (e.g. STYLE)")
	cmd.Flags().StringVar(&o.disabledCategories, "disabled-categories", "", "Comma-separated category IDs to disable on the server (e.g. TYPOGRAPHY,CASING)")
	cmd.Flags().BoolVar(&o.enabledOnly, "enabled-only", false, "Only run the rules/categories given in --enabled-rules/--enabled-categories")
	cmd.Flags().StringVar(&o.level, "level", "", "Rule level: default or picky (picky adds stricter style rules)")
	cmd.Flags().StringVar(&o.data, "data", "", "Raw LanguageTool annotation JSON ({\"annotation\":[{\"text\":...},{\"markup\":...}]}) instead of text")
	cmd.Flags().BoolVar(&o.markdown, "markdown", false, "Treat input as Markdown: skip code blocks, inline code, URLs and markup (auto for .md files)")
	cmd.Flags().BoolVar(&o.plain, "plain-text", false, "Treat .md files as plain text (disable the automatic Markdown mode)")
	cmd.Flags().StringVar(&o.onlyRules, "rule", "", "Keep only matches from these comma-separated rule IDs (client-side filter)")
	cmd.Flags().StringVar(&o.onlyCategories, "category", "", "Keep only matches in these comma-separated categories, e.g. TYPOS,GRAMMAR (client-side)")
	cmd.Flags().StringVar(&o.onlyIssueTypes, "issue-type", "", "Keep only these comma-separated issue types, e.g. misspelling,grammar,style (client-side)")
	cmd.Flags().IntVar(&o.maxBytes, "max-request-bytes", lt.DefaultChunkBytes, "Split input into requests of at most this many bytes (free tier allows 20000)")
	cmd.Flags().Float64Var(&o.rate, "rate", -1, "Max requests per minute (default 20 for the public API, unlimited for self-hosted; 0 disables pacing)")
	cmd.Flags().BoolVar(&o.noWords, "no-word-list", false, "Do not suppress spelling matches for words in the local word list")
}

func (o *ltCheckOpts) params() lt.CheckParams {
	return lt.CheckParams{
		Language: o.language, MotherTongue: o.motherTongue, PreferredVariants: o.preferredVariants,
		EnabledRules: o.enabledRules, DisabledRules: o.disabledRules,
		EnabledCategories: o.enabledCategories, DisabledCategories: o.disabledCategories,
		EnabledOnly: o.enabledOnly, Level: o.level,
	}
}

func (o *ltCheckOpts) validate() error {
	if o.level != "" && o.level != "default" && o.level != "picky" {
		return usageErr(fmt.Errorf("--level must be default or picky, got %q", o.level))
	}
	if o.maxBytes <= 0 || o.maxBytes > lt.FreeTierMaxRequestBytes*10 {
		return usageErr(fmt.Errorf("--max-request-bytes must be between 1 and %d", lt.FreeTierMaxRequestBytes*10))
	}
	return nil
}

// rejectData refuses --data for commands that need local text (line/column
// mapping, fixes, git hunks, baselines): annotation offsets refer to text
// that only exists server side.
func (o *ltCheckOpts) rejectData(command string) error {
	if o.data != "" {
		return usageErr(fmt.Errorf("--data is only supported by check; %s needs plain text or files", command))
	}
	return nil
}

// ltConfig loads the CLI config with TLS flag overrides applied. A config
// that fails to load is an error: silently falling back to the public API
// would send text meant for a self-hosted server to api.languagetool.org.
func ltConfig(flags *rootFlags) (*config.Config, error) {
	cfg, err := config.Load(flags.configPath)
	if err != nil {
		return nil, configErr(err)
	}
	flags.applyTLSFlags(cfg)
	return cfg, nil
}

// ltBaseURL resolves the LanguageTool base URL from config/LANGUAGETOOL_BASE_URL.
func ltBaseURL(flags *rootFlags) (string, error) {
	cfg, err := ltConfig(flags)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(cfg.BaseURL) == "" {
		return lt.DefaultBaseURL, nil
	}
	return cfg.BaseURL, nil
}

func isPublicLT(base string) bool {
	b := strings.ToLower(base)
	return strings.Contains(b, "api.languagetool.org")
}

// ltEffectiveRate resolves --rate: < 0 picks 20/min for the public API and no
// pacing for self-hosted servers.
func ltEffectiveRate(base string, rate float64) float64 {
	if rate < 0 {
		if isPublicLT(base) {
			return lt.FreeTierRequestsPerMinute
		}
		return 0
	}
	return rate
}

// newLTClient builds the form-encoding LanguageTool client. It reuses the
// generated client's HTTP transport so --ca-cert, --tls-server-name and the
// configured static headers apply to check/fix/changed/baseline too.
func newLTClient(flags *rootFlags, rate float64) (*lt.Client, error) {
	cfg, err := ltConfig(flags)
	if err != nil {
		return nil, err
	}
	base := cfg.BaseURL
	if strings.TrimSpace(base) == "" {
		base = lt.DefaultBaseURL
		cfg.BaseURL = base
	}
	gen := client.New(cfg, flags.timeout, 0)
	if tlsErr := gen.TLSConfigError(); tlsErr != nil {
		return nil, configErr(tlsErr)
	}
	eff := ltEffectiveRate(base, rate)
	c := lt.NewClient(base, flags.timeout, eff)
	if isPublicLT(base) && eff > 0 {
		c.Bytes = lt.NewByteWindow(lt.FreeTierBytesPerMinute, time.Minute)
	}
	if gen.HTTPClient != nil {
		c.HTTP = gen.HTTPClient
	}
	c.Headers = cfg.Headers
	return c, nil
}

// ltBoundCtx bounds a paced multi-request run. boundCtx applies --timeout to
// the whole command, which would kill any batch longer than one timeout once
// the free-tier limiter spaces requests 3s apart. Each HTTP request is still
// bounded by --timeout through the client; the overall deadline allows every
// planned request its own timeout plus the pacing delay.
func ltBoundCtx(parent context.Context, flags *rootFlags, docs []ltDoc, o *ltCheckOpts) (context.Context, context.CancelFunc) {
	if flags == nil || flags.timeout <= 0 {
		return parent, func() {}
	}
	requests := 0
	for _, d := range docs {
		if o.data != "" {
			requests = 1
			break
		}
		n := (len(d.Content) + o.maxBytes - 1) / maxInt(o.maxBytes, 1)
		requests += maxInt(n, 1)
	}
	requests = maxInt(requests, 1)
	budget := flags.timeout * time.Duration(requests+1)
	base, err := ltBaseURL(flags)
	if err == nil {
		if r := ltEffectiveRate(base, o.rate); r > 0 {
			budget += time.Duration(float64(requests) * 60 / r * float64(time.Second))
		}
	}
	return context.WithTimeout(parent, budget)
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// openLTStoreOptional opens the history store unless LANGUAGETOOL_NO_LOCAL_DATA=1
// is set, in which case it returns (nil, nil): nothing is read from or written
// to disk and the accepted-word list is not applied.
func openLTStoreOptional(ctx context.Context) (*store.Store, error) {
	if localDataDisabled() {
		return nil, nil
	}
	return openLTStore(ctx)
}

// requireLocalData refuses commands whose whole purpose is persisting local
// state when LANGUAGETOOL_NO_LOCAL_DATA=1 is set.
func requireLocalData(command string) error {
	if localDataDisabled() {
		return usageErr(fmt.Errorf("%s needs the local history database, which %s=1 disables", command, noLocalDataEnvVar))
	}
	return nil
}

// ltBaselineKey identifies a file across runs: its absolute, symlink-resolved
// path, so two checkouts with the same relative names never share a baseline.
func ltBaselineKey(file string) string {
	if strings.HasPrefix(file, "<") {
		return file
	}
	abs, err := filepath.Abs(file)
	if err != nil {
		return file
	}
	if real, err := filepath.EvalSymlinks(abs); err == nil {
		return real
	}
	return abs
}

// ltBaselineMatches converts matches into baseline entries keyed by
// ltBaselineKey with a position-independent fingerprint on that key.
func ltBaselineMatches(diags []lt.Diag) []lt.BaselineMatch {
	out := make([]lt.BaselineMatch, 0, len(diags))
	keys := map[string]string{}
	for _, d := range diags {
		k, ok := keys[d.File]
		if !ok {
			k = ltBaselineKey(d.File)
			keys[d.File] = k
		}
		out = append(out, lt.BaselineMatch{Key: k, Fingerprint: lt.Fingerprint(k, d.Rule, d.MatchedText, d.Sentence), RuleID: d.Rule.ID, Message: d.Message})
	}
	return out
}

// storeErr marks local history database failures (exit 10) so CI can tell
// them apart from findings (exit 1).
func storeErr(err error) error {
	if err == nil {
		return nil
	}
	return &cliError{code: 10, err: fmt.Errorf("local history database: %w", err)}
}

func openLTStore(ctx context.Context) (*store.Store, error) {
	st, err := store.OpenWithContext(ctx, defaultDBPath("languagetool-pp-cli"))
	if err != nil {
		return nil, storeErr(err)
	}
	return st, nil
}

// readLTInputs collects documents from --text, file args ("-" = stdin), or stdin.
func readLTInputs(cmd *cobra.Command, args []string, text string, o *ltCheckOpts) ([]ltDoc, error) {
	md := func(name string) bool {
		if o.plain {
			return false
		}
		return o.markdown || lt.IsMarkdownFile(name)
	}
	if text != "" && len(args) > 0 {
		return nil, usageErr(fmt.Errorf("pass either --text or file arguments, not both"))
	}
	if text != "" {
		return []ltDoc{{File: "<text>", Content: text, Markdown: md("")}}, nil
	}
	var docs []ltDoc
	for _, a := range args {
		if a == "-" {
			b, err := io.ReadAll(cmd.InOrStdin())
			if err != nil {
				return nil, err
			}
			docs = append(docs, ltDoc{File: "<stdin>", Content: string(b), Markdown: md("")})
			continue
		}
		b, err := os.ReadFile(a) // #nosec G304 -- reading user-named files is the command's purpose
		if err != nil {
			return nil, usageErr(fmt.Errorf("reading %s: %w", a, err))
		}
		docs = append(docs, ltDoc{File: a, Content: string(b), Markdown: md(a)})
	}
	return docs, nil
}

// ltCheckResult is the JSON shape returned by check-like commands.
type ltCheckResult struct {
	RunID                int64          `json:"run_id,omitempty"`
	BaseURL              string         `json:"base_url"`
	Files                []lt.DocResult `json:"files"`
	Total                int            `json:"total"`
	SuppressedByWordList int            `json:"suppressed_by_word_list"`
	Matches              []lt.Diag      `json:"matches"`
}

// runLTCheck checks every document and applies filters plus the word list
// from st (when st is non-nil). The run is recorded only when save is true.
func runLTCheck(ctx context.Context, flags *rootFlags, docs []ltDoc, o *ltCheckOpts, command string, st *store.Store, save bool) (*ltCheckResult, error) {
	c, err := newLTClient(flags, o.rate)
	if err != nil {
		return nil, err
	}
	res := &ltCheckResult{BaseURL: c.BaseURL, Files: make([]lt.DocResult, 0, len(docs)), Matches: make([]lt.Diag, 0)}
	filter := lt.Filter{Rules: lt.SplitCSV(o.onlyRules), Categories: lt.SplitCSV(o.onlyCategories), IssueTypes: lt.SplitCSV(o.onlyIssueTypes)}
	if st != nil && !o.noWords {
		ws, err := lt.WordSet(ctx, st.DB())
		if err != nil {
			return nil, storeErr(err)
		}
		filter.Words = ws
	}
	words := 0
	lang := ""
	var files []string
	for _, d := range docs {
		var dr *lt.DocResult
		var err error
		if o.data != "" {
			resp, cerr := c.Check(ctx, "", o.data, o.params())
			if cerr != nil {
				return nil, classifyLTErr(cerr)
			}
			dr = &lt.DocResult{File: "<data>", Language: resp.Language.Code, DetectedLanguage: resp.Language.DetectedLanguage.Code, Requests: 1, Bytes: len(o.data)}
			for _, m := range resp.Matches {
				reps := make([]string, 0, len(m.Replacements))
				for _, r := range m.Replacements {
					reps = append(reps, r.Value)
				}
				// Offsets refer to the server-side extracted text, which is not
				// available locally; take the matched text from the UTF-16 context.
				cs := lt.UTF16ToByte(m.Context.Text, m.Context.Offset)
				ce := lt.UTF16ToByte(m.Context.Text, m.Context.Offset+m.Context.Length)
				dr.Diags = append(dr.Diags, lt.Diag{File: "<data>", Line: 1, Column: m.Offset + 1, ByteOffset: m.Offset, ByteLength: m.Length,
					Message: m.Message, ShortMessage: m.ShortMessage, Replacements: reps, Sentence: m.Sentence, Rule: m.Rule,
					MatchedText: m.Context.Text[cs:maxInt(cs, ce)],
					Fingerprint: lt.Fingerprint("<data>", m.Rule, "", m.Sentence)})
			}
		} else {
			dr, err = lt.CheckDocument(ctx, c, d.File, d.Content, d.Markdown, o.maxBytes, o.params())
			if err != nil {
				return nil, classifyLTErr(fmt.Errorf("checking %s: %w", d.File, err))
			}
		}
		kept, suppressed := filter.Apply(dr.Diags)
		res.SuppressedByWordList += suppressed
		res.Matches = append(res.Matches, kept...)
		res.Files = append(res.Files, *dr)
		words += lt.WordCount(d.Content)
		files = append(files, dr.File)
		if lang == "" {
			lang = dr.Language
		}
		if o.data != "" {
			break
		}
	}
	res.Total = len(res.Matches)
	if st != nil && save && !localDataDisabled() {
		id, err := lt.SaveRun(ctx, st.DB(), command, lang, files, words, res.Matches)
		if err != nil {
			return nil, storeErr(fmt.Errorf("storing check run: %w", err))
		}
		res.RunID = id
	}
	return res, nil
}

// findingsErr is returned when --fail-on-match finds matches (exit 1).
func findingsErr(n int) error {
	return &cliError{code: 1, err: fmt.Errorf("%d LanguageTool match(es) found", n)}
}

// classifyLTErr maps lt client errors onto typed exit codes.
func classifyLTErr(err error) error {
	if err == nil {
		return nil
	}
	var typed *cliError
	if errors.As(err, &typed) {
		return err
	}
	var rl *cliutil.RateLimitError
	if errors.As(err, &rl) {
		return rateLimitErr(err)
	}
	var ae *lt.APIError
	if errors.As(err, &ae) {
		if ae.Status == 400 {
			return usageErr(err)
		}
		return apiErr(err)
	}
	return apiErr(err)
}

// isTerminalReader reports whether the command's stdin is an interactive
// terminal (so a bare call should print help instead of waiting on stdin).
func isTerminalReader(cmd *cobra.Command) bool {
	f, ok := cmd.InOrStdin().(*os.File)
	if !ok {
		return false
	}
	fi, err := f.Stat()
	if err != nil {
		return false
	}
	return fi.Mode()&os.ModeCharDevice != 0
}
