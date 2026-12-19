// Copyright 2026 Josselin and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live
// pp:client-call

package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/developer-tools/chartquery/internal/client"
)

// lintLanguages maps printer file extensions to the API's language names.
var lintLanguages = map[string]string{".zpl": "zpl", ".tsc": "tsc", ".tspl": "tsc", ".epl": "epl", ".cpcl": "cpcl", ".dpl": "dpl", ".sbpl": "sbpl", ".ipl": "ipl"}

var lintLanguageNames = map[string]bool{"tsc": true, "zpl": true, "epl": true, "cpcl": true, "dpl": true, "sbpl": true, "ipl": true}

// lintCredits is the price of one file: validate (1) + parse (1).
const lintCredits = 2

type lintIssue struct {
	Level   string `json:"level"`
	Command string `json:"command,omitempty"`
	Message string `json:"message"`
}

type lintFile struct {
	File          string         `json:"file"`
	Language      string         `json:"language"`
	Valid         bool           `json:"valid"`
	Errors        int            `json:"errors"`
	Warnings      int            `json:"warnings"`
	Infos         int            `json:"infos"`
	Issues        []lintIssue    `json:"issues"`
	ElementsCount int            `json:"elements_count"`
	ElementTypes  map[string]int `json:"element_types"`
	WidthDots     int            `json:"width_dots,omitempty"`
	HeightDots    int            `json:"height_dots,omitempty"`
	DPI           int            `json:"dpi,omitempty"`
	Credits       int            `json:"credits"`
	Error         string         `json:"error,omitempty"`
	checked       bool           // validate answered, so Valid is the API's verdict
}

type lintReport struct {
	Files   int        `json:"files"`
	Valid   int        `json:"valid"`
	Invalid int        `json:"invalid"`
	Failed  int        `json:"failed"`
	Credits int        `json:"credits"`
	Results []lintFile `json:"results"`
	Skipped []string   `json:"skipped"`
}

func init() {
	registerNovelCommand(func(root *cobra.Command, flags *rootFlags) {
		labelCmd, _, err := root.Find([]string{"label"})
		if err == nil && labelCmd != nil && labelCmd.Name() == "label" {
			addNovelCommandIfAbsent(labelCmd, newNovelLabelLintCmd(flags))
		}
	})
}

type lintInput struct {
	name, language, source string
}

func newNovelLabelLintCmd(flags *rootFlags) *cobra.Command {
	var flagLanguage, flagSource string
	var flagMaxCredits int

	cmd := &cobra.Command{
		Use:   "lint [files...]",
		Short: "Validate and summarize a set of ZPL, TSC or EPL printer files in one pass",
		Long: `Validate and summarize a set of ZPL, TSC or EPL printer files in one pass, with a non-zero exit when any file has errors.

For each file (or - for stdin, or inline --source) the command calls
/v1/label/validate and /v1/label/parse (1 credit each) and folds both into one
report: valid, error/warning counts, the issues with their command, the
number of elements and a count per element type. The language comes from the
extension (.zpl zpl, .tsc/.tspl tsc, .epl epl) or --language, which is
required for other files and for stdin/--source. --max-credits stops before
the budget is exceeded; skipped files are listed.

Exit codes: 0 every file is valid, 6 at least one file has errors (the
report is still printed), 5 a file could not be fully checked (validate or
parse failed), the API error's own code when the run stopped early on a
credit, key or rate-limit error (files after it are listed as skipped), 2
bad input.`,
		Example: strings.Trim(`
  chartquery-pp-cli label lint --source '^XA^FO10,10^A0N,20,20^FDHello^FS^XZ' --language zpl --json
  chartquery-pp-cli label lint shipping.zpl --language zpl --json
  chartquery-pp-cli label lint templates/*.zpl templates/*.tspl --max-credits 40`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":       "true",
			"pp:data-source":      "live",
			"pp:live-happy-path":  "true",
			"pp:happy-args":       "--source=^XA^FO10,10^A0N,20,20^FDHello^FS^XZ;--language=zpl",
			"pp:typed-exit-codes": "0,6",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "label lint")
			}
			lang := strings.ToLower(strings.TrimSpace(flagLanguage))
			if lang != "" && !lintLanguageNames[lang] {
				return usageErr(fmt.Errorf("--language must be one of tsc, zpl, epl, cpcl, dpl, sbpl, ipl"))
			}
			var inputs []lintInput
			if flagSource != "" {
				if len(args) > 0 {
					return usageErr(fmt.Errorf("use --source or files, not both"))
				}
				if lang == "" {
					return usageErr(fmt.Errorf("--language is required with --source"))
				}
				inputs = append(inputs, lintInput{name: "(source)", language: lang, source: flagSource})
			}
			for _, a := range args {
				in := lintInput{name: a, language: lang}
				if in.language == "" {
					in.language = lintLanguages[strings.ToLower(filepath.Ext(a))]
				}
				if in.language == "" {
					_ = cmd.Usage()
					return usageErr(fmt.Errorf("%s: cannot tell the printer language from the extension; pass --language zpl, tsc or epl", a))
				}
				var raw []byte
				var err error
				if a == "-" {
					raw, err = io.ReadAll(io.LimitReader(cmd.InOrStdin(), 8<<20))
				} else {
					raw, err = os.ReadFile(filepath.Clean(a))
				}
				if err != nil {
					return usageErr(fmt.Errorf("reading %s: %w", a, err))
				}
				in.source = string(raw)
				inputs = append(inputs, in)
			}
			if len(inputs) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("give printer files, - for stdin, or --source"))
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx, cancel := workCtx(cmd, flags)
			defer cancel()
			ctx = withCommand(ctx, "label lint")
			rep := lintReport{Results: make([]lintFile, 0, len(inputs)), Skipped: make([]string, 0)}
			var stopped error
			for i, in := range inputs {
				if flagMaxCredits > 0 && rep.Credits+lintCredits > flagMaxCredits {
					for _, rest := range inputs[i:] {
						rep.Skipped = append(rep.Skipped, rest.name)
					}
					fmt.Fprintf(cmd.ErrOrStderr(), "warning: --max-credits %d reached; %d file(s) not checked\n", flagMaxCredits, len(inputs)-i)
					break
				}
				res, fatal := lintOne(ctx, c, in)
				rep.Results = append(rep.Results, res)
				rep.Credits += res.Credits
				if fatal != nil {
					for _, rest := range inputs[i+1:] {
						rep.Skipped = append(rep.Skipped, rest.name)
					}
					if len(rep.Results) == 1 {
						return cqClassify(fatal)
					}
					fmt.Fprintf(cmd.ErrOrStderr(), "warning: stopped: %s\n", apiErrorText(fatal))
					stopped = fatal
					break
				}
			}
			for _, r := range rep.Results {
				switch lintStatus(r) {
				case "valid":
					rep.Valid++
				case "failed":
					rep.Failed++
				default:
					rep.Invalid++
				}
			}
			rep.Files = len(rep.Results)
			if err := emitLint(cmd, flags, rep); err != nil {
				return err
			}
			if rep.Invalid > 0 {
				return invalidInputErr(fmt.Errorf("%d of %d printer file(s) have errors", rep.Invalid, rep.Files))
			}
			if stopped != nil {
				// Files after the stop were not checked: exit non-zero
				// after the report so the run cannot pass as clean.
				return cqClassify(stopped)
			}
			if rep.Failed > 0 {
				return apiErr(fmt.Errorf("%d of %d printer file(s) could not be checked", rep.Failed, rep.Files))
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&flagLanguage, "language", "", "Printer language: zpl, tsc, epl, cpcl, dpl, sbpl or ipl (default: from the file extension)")
	cmd.Flags().StringVar(&flagSource, "source", "", "Lint these inline printer commands instead of files (needs --language)")
	cmd.Flags().IntVar(&flagMaxCredits, "max-credits", 0, "Stop before spending more than this many credits, 2 per file (0: no cap)")
	return cmd
}

// lintOne validates and parses one source. fatal is set for errors that
// will repeat on every call (no credits, bad key, rate limit).
func lintOne(ctx context.Context, c *client.Client, in lintInput) (lintFile, error) {
	res := lintFile{File: in.name, Language: in.language, Issues: make([]lintIssue, 0), ElementTypes: map[string]int{}}
	body := map[string]any{"source": in.source, "language": in.language}
	v, err := postJSON(ctx, c, "/v1/label/validate", body)
	if err != nil {
		res.Error = "validate: " + apiErrorText(err)
		if isFatalAPIError(err) {
			return res, err
		}
		return res, nil
	}
	res.Credits += creditsForPath("/v1/label/validate")
	res.checked = true
	res.Valid, _ = v["valid"].(bool)
	if n, ok := anyFloat(v["errors"]); ok {
		res.Errors = int(n)
	}
	if n, ok := anyFloat(v["warnings"]); ok {
		res.Warnings = int(n)
	}
	if n, ok := anyFloat(v["infos"]); ok {
		res.Infos = int(n)
	}
	if issues, ok := v["issues"].([]any); ok {
		for _, raw := range issues {
			m, ok := raw.(map[string]any)
			if !ok {
				continue
			}
			res.Issues = append(res.Issues, lintIssue{Level: jsonString(m, "level"), Command: jsonString(m, "command"), Message: jsonString(m, "message")})
		}
	}
	p, err := postJSON(ctx, c, "/v1/label/parse", body)
	if err != nil {
		res.Error = "parse: " + apiErrorText(err)
		if isFatalAPIError(err) {
			return res, err
		}
		return res, nil
	}
	res.Credits += creditsForPath("/v1/label/parse")
	if els, ok := p["elements"].([]any); ok {
		res.ElementsCount = len(els)
		for _, raw := range els {
			if m, ok := raw.(map[string]any); ok {
				res.ElementTypes[firstNonEmpty(jsonString(m, "type"), "unknown")]++
			}
		}
	}
	if n, ok := anyFloat(p["widthDots"]); ok {
		res.WidthDots = int(n)
	}
	if n, ok := anyFloat(p["heightDots"]); ok {
		res.HeightDots = int(n)
	}
	if n, ok := anyFloat(p["dpi"]); ok {
		res.DPI = int(n)
	}
	return res, nil
}

// lintStatus judges one file: invalid when validate answered and rejected
// it, failed when validate or parse could not run (the file was not fully
// checked, even if validate said valid), valid otherwise.
func lintStatus(r lintFile) string {
	switch {
	case r.checked && !r.Valid:
		return "invalid"
	case r.Error != "":
		return "failed"
	case r.Valid:
		return "valid"
	default:
		return "failed"
	}
}

func emitLint(cmd *cobra.Command, flags *rootFlags, rep lintReport) error {
	if flags.quiet {
		return nil
	}
	if !wantsHumanTable(cmd.OutOrStdout(), flags) {
		return printJSONFiltered(cmd.OutOrStdout(), rep, flags)
	}
	w := cmd.OutOrStdout()
	for _, r := range rep.Results {
		status := "ok"
		switch lintStatus(r) {
		case "valid":
		case "failed":
			status = "FAILED"
		default:
			status = "INVALID"
		}
		types := make([]string, 0, len(r.ElementTypes))
		for _, k := range sortedKeys(r.ElementTypes) {
			types = append(types, fmt.Sprintf("%s=%d", k, r.ElementTypes[k]))
		}
		fmt.Fprintf(w, "%-8s %s (%s): %d errors, %d warnings, %d elements [%s]\n", status, r.File, r.Language, r.Errors, r.Warnings, r.ElementsCount, strings.Join(types, " "))
		if r.Error != "" {
			fmt.Fprintf(w, "         error: %s\n", r.Error)
		}
		for _, is := range r.Issues {
			fmt.Fprintf(w, "         %s %s: %s\n", is.Level, is.Command, is.Message)
		}
	}
	fmt.Fprintf(w, "%d file(s), %d valid, %d invalid, %d failed, %d credits\n", rep.Files, rep.Valid, rep.Invalid, rep.Failed, rep.Credits)
	for _, s := range rep.Skipped {
		fmt.Fprintf(w, "skipped %s (budget or stop)\n", s)
	}
	return nil
}
