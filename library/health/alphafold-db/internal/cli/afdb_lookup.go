// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"bufio"
	"encoding/csv"
	"fmt"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"sync"

	"github.com/mvanhorn/printing-press-library/library/health/alphafold-db/internal/cliutil"

	"github.com/spf13/cobra"
)

func init() {
	registerNovelCommand(func(root *cobra.Command, flags *rootFlags) {
		addNovelCommandIfAbsent(root, newFilesCmd(flags))
		addNovelCommandIfAbsent(root, newConfidenceCmd(flags))
		addNovelCommandIfAbsent(root, newBatchCmd(flags))
		addNovelCommandIfAbsent(root, newDownloadCmd(flags))
	})
}

type fileRow struct {
	ModelID string `json:"model_id"`
	Version *int   `json:"version"`
	Kind    string `json:"kind"`
	URL     string `json:"url"`
}

var fileKinds = []string{"cif", "bcif", "pdb", "pae", "pae-image", "plddt", "msa", "am", "am-hg19", "am-hg38"}

func modelFiles(p afPrediction) []fileRow {
	urls := map[string]string{
		"cif": p.CifURL, "bcif": p.BcifURL, "pdb": p.PdbURL, "pae": p.PaeDocURL,
		"pae-image": p.PaeImageURL, "plddt": p.PlddtDocURL, "msa": p.MsaURL,
		"am": p.AMAnnotationsURL, "am-hg19": p.AMAnnotationsHg19URL, "am-hg38": p.AMAnnotationsHg38URL,
	}
	rows := make([]fileRow, 0, len(fileKinds))
	for _, k := range fileKinds {
		if urls[k] == "" {
			continue
		}
		rows = append(rows, fileRow{ModelID: p.id(), Version: p.LatestVersion, Kind: k, URL: urls[k]})
	}
	return rows
}

func parseKinds(raw string) (map[string]bool, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, nil
	}
	valid := map[string]bool{}
	for _, k := range fileKinds {
		valid[k] = true
	}
	out := map[string]bool{}
	for _, k := range strings.Split(raw, ",") {
		k = strings.ToLower(strings.TrimSpace(k))
		if k == "" {
			continue
		}
		if !valid[k] {
			return nil, fmt.Errorf("unknown --kind %q (valid: %s)", k, strings.Join(fileKinds, ", "))
		}
		out[k] = true
	}
	return out, nil
}

func newFilesCmd(flags *rootFlags) *cobra.Command {
	var kinds string
	var allModels bool
	cmd := &cobra.Command{
		Use:   "files [accession]",
		Short: "List versioned file URLs (mmCIF, PDB, BinaryCIF, PAE, pLDDT, MSA, AlphaMissense) for an accession",
		Long: "List the versioned download URLs published for an accession's AlphaFold model, one row per file kind.\n" +
			"Use this command to get URLs. Use 'download' to save the files locally.",
		Example: strings.Trim(`
  alphafold-db-pp-cli files P00520 --agent
  alphafold-db-pp-cli files Q5VSL9 --kind cif,pae --all-models --json`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "accession=P00520"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "files")
			}
			if len(args) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("accession is required"))
			}
			q, err := normalizeQualifier(args[0])
			if err != nil {
				return usageErr(err)
			}
			want, err := parseKinds(kinds)
			if err != nil {
				return usageErr(err)
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			preds, err := fetchPredictions(cmd.Context(), c, q)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			if len(preds) == 0 {
				return notFoundErr(fmt.Errorf("no AlphaFold model found for %s", q))
			}
			models := preds
			if !allModels {
				p, _ := canonicalPrediction(preds, q)
				models = []afPrediction{p}
			}
			rows := make([]fileRow, 0)
			for _, p := range models {
				for _, r := range modelFiles(p) {
					if want == nil || want[r.Kind] {
						rows = append(rows, r)
					}
				}
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), rows, flags)
			}
			if len(rows) == 0 {
				fmt.Fprintln(cmd.OutOrStdout(), "No matching files.")
				return nil
			}
			table := make([][]string, 0, len(rows))
			for _, r := range rows {
				table = append(table, []string{r.ModelID, intPtrString(r.Version), r.Kind, r.URL})
			}
			return flags.printTable(cmd, []string{"MODEL", "VERSION", "KIND", "URL"}, table)
		},
	}
	cmd.Flags().StringVar(&kinds, "kind", "", "Comma-separated file kinds: cif,bcif,pdb,pae,pae-image,plddt,msa,am,am-hg19,am-hg38 (default all)")
	cmd.Flags().BoolVar(&allModels, "all-models", false, "Include isoform and fragment models, not just the canonical F1 model")
	return cmd
}

// confidenceKeepFields keeps gene/organism (omitted on some isoform and
// fragment rows) and every score in --agent/--compact output.
var confidenceKeepFields = []string{"model_id", "canonical", "gene", "organism", "residue_start", "residue_end", "mean_plddt", "fraction_very_high", "fraction_confident", "fraction_low", "fraction_very_low", "latest_version", "band"}

type confidenceRow struct {
	ModelID          string   `json:"model_id"`
	Canonical        bool     `json:"canonical"`
	Gene             string   `json:"gene,omitempty"`
	Organism         string   `json:"organism,omitempty"`
	ResidueStart     *int     `json:"residue_start"`
	ResidueEnd       *int     `json:"residue_end"`
	MeanPLDDT        *float64 `json:"mean_plddt"`
	FractionVeryHigh *float64 `json:"fraction_very_high"`
	FractionConfid   *float64 `json:"fraction_confident"`
	FractionLow      *float64 `json:"fraction_low"`
	FractionVeryLow  *float64 `json:"fraction_very_low"`
	LatestVersion    *int     `json:"latest_version"`
	Band             string   `json:"band"`
}

// plddtBand maps mean pLDDT to the AlphaFold DB colour bands. A missing value
// stays "unknown" rather than being treated as zero.
func plddtBand(v *float64) string {
	if v == nil {
		return "unknown"
	}
	switch {
	case *v > 90:
		return "very_high"
	case *v >= 70:
		return "confident"
	case *v >= 50:
		return "low"
	default:
		return "very_low"
	}
}

func newConfidenceCmd(flags *rootFlags) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "confidence [accession]",
		Short: "Mean pLDDT and confidence-band fractions for every model of an accession",
		Long: "Report whole-model confidence (mean pLDDT and the fraction of residues in each band) for the canonical model and any isoforms.\n" +
			"Use this command for whole-model confidence. Do NOT use it to find where along the chain confidence drops; use 'regions' instead.",
		Example:     "  alphafold-db-pp-cli confidence P00520 --agent",
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "accession=P00520"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "confidence")
			}
			if len(args) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("accession is required"))
			}
			q, err := normalizeQualifier(args[0])
			if err != nil {
				return usageErr(err)
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			preds, err := fetchPredictions(cmd.Context(), c, q)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			if len(preds) == 0 {
				return notFoundErr(fmt.Errorf("no AlphaFold model found for %s", q))
			}
			canon, _ := canonicalPrediction(preds, q)
			rows := make([]confidenceRow, 0, len(preds))
			for _, p := range preds {
				rows = append(rows, confidenceRow{
					ModelID: p.id(), Canonical: p.id() == canon.id(), Gene: p.Gene, Organism: p.OrganismScientificName,
					ResidueStart: p.UniprotStart, ResidueEnd: p.UniprotEnd, MeanPLDDT: p.GlobalMetricValue,
					FractionVeryHigh: p.FractionVeryHigh, FractionConfid: p.FractionConfident, FractionLow: p.FractionLow,
					FractionVeryLow: p.FractionVeryLow, LatestVersion: p.LatestVersion, Band: plddtBand(p.GlobalMetricValue),
				})
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFilteredKeep(cmd.OutOrStdout(), rows, flags, confidenceKeepFields...)
			}
			table := make([][]string, 0, len(rows))
			for _, r := range rows {
				table = append(table, []string{r.ModelID, floatPtrString(r.MeanPLDDT), r.Band, floatPtrString(r.FractionVeryHigh), floatPtrString(r.FractionVeryLow), intPtrString(r.LatestVersion)})
			}
			return flags.printTable(cmd, []string{"MODEL", "MEAN_PLDDT", "BAND", "VERY_HIGH", "VERY_LOW", "VERSION"}, table)
		},
	}
	return cmd
}

type batchRow struct {
	Accession        string   `json:"accession"`
	Status           string   `json:"status"`
	Models           int      `json:"models"`
	ModelID          string   `json:"model_id,omitempty"`
	Gene             string   `json:"gene,omitempty"`
	LatestVersion    *int     `json:"latest_version,omitempty"`
	MeanPLDDT        *float64 `json:"mean_plddt,omitempty"`
	FractionVeryHigh *float64 `json:"fraction_very_high,omitempty"`
	CifURL           string   `json:"cif_url,omitempty"`
	Error            string   `json:"error,omitempty"`
}

// batchKeepFields are the row fields --agent/--compact must keep. They are
// sparse (absent on missing/error rows), so the compact frequency rule would
// otherwise drop a found model's ID, version, pLDDT and mmCIF URL.
var batchKeepFields = []string{"accession", "status", "models", "model_id", "gene", "latest_version", "mean_plddt", "fraction_very_high", "cif_url", "error"}

type batchResult struct {
	Results       []batchRow `json:"results"`
	Requested     int        `json:"requested"`
	Found         int        `json:"found"`
	Missing       []string   `json:"missing"`
	FetchFailures []batchRow `json:"fetch_failures"`
}

// readAccessionList collects accessions from args and an optional file
// ("-" for stdin). Blank lines, '#' comments and FASTA '>' headers in UniProt
// format (sp|P00520|ABL1_MOUSE) are handled.
// strictAccessionPattern is the official UniProt accession format (with an
// optional isoform suffix) or an AlphaFold model ID; used for --file tokens.
var strictAccessionPattern = regexp.MustCompile(`^(?:AF-)?(?:[OPQ][0-9][A-Z0-9]{3}[0-9]|[A-NR-Z][0-9](?:[A-Z][A-Z0-9]{2}[0-9]){1,2})(?:-[0-9]+)?(?:-F[0-9]+)?$`)

// splitAccessionLine splits one --file line into cells. The delimiter (tab,
// then comma) is chosen from characters outside double quotes only, so a
// quoted cell containing a tab or comma does not change how the row splits.
// Delimited lines are parsed with encoding/csv; every resulting token has
// surrounding quotes trimmed, including single-column and whitespace lines.
func splitAccessionLine(line string) []string {
	sep := unquotedDelimiter(line)
	var cells []string
	if sep != 0 {
		r := csv.NewReader(strings.NewReader(line))
		r.Comma = sep
		r.LazyQuotes = true
		r.TrimLeadingSpace = true
		r.FieldsPerRecord = -1
		if rec, err := r.Read(); err == nil {
			cells = rec
		}
	}
	if cells == nil {
		cells = []string{line}
	}
	out := make([]string, 0, len(cells))
	for _, c := range cells {
		for _, tok := range strings.Fields(c) {
			if tok = strings.Trim(tok, `"'`); tok != "" {
				out = append(out, tok)
			}
		}
	}
	return out
}

// unquotedDelimiter returns '\t' or ',' when that character appears outside
// double-quoted text, preferring tab, or 0 when neither does.
func unquotedDelimiter(line string) rune {
	inQuote, comma := false, false
	for _, r := range line {
		switch {
		case r == '"':
			inQuote = !inQuote
		case inQuote:
		case r == '\t':
			return '\t'
		case r == ',':
			comma = true
		}
	}
	if comma {
		return ','
	}
	return 0
}

func readAccessionList(args []string, file string, stdin *os.File) ([]string, error) {
	seen := map[string]bool{}
	out := make([]string, 0, len(args))
	add := func(tok string) {
		tok = strings.TrimSpace(tok)
		if strings.HasPrefix(tok, ">") {
			parts := strings.Split(strings.TrimPrefix(tok, ">"), "|")
			if len(parts) >= 2 {
				tok = parts[1]
			} else {
				fs := strings.Fields(strings.TrimPrefix(tok, ">"))
				if len(fs) == 0 {
					return
				}
				tok = fs[0]
			}
		}
		if tok == "" || strings.HasPrefix(tok, "#") {
			return
		}
		up := strings.ToUpper(tok)
		if !seen[up] {
			seen[up] = true
			out = append(out, up)
		}
	}
	for _, a := range args {
		for _, f := range strings.FieldsFunc(a, func(r rune) bool { return r == ',' || r == ' ' }) {
			add(f)
		}
	}
	if file != "" {
		var f *os.File
		if file == "-" {
			f = stdin
		} else {
			// #nosec G304 -- --file is the user's own accession list; reading it is the command's purpose.
			opened, err := os.Open(filepath.Clean(file))
			if err != nil {
				return nil, fmt.Errorf("opening --file: %w", err)
			}
			defer opened.Close()
			f = opened
		}
		sc := bufio.NewScanner(f)
		sc.Buffer(make([]byte, 1024*1024), 1024*1024)
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			if strings.HasPrefix(line, ">") {
				add(line)
				continue
			}
			if strings.HasPrefix(line, "#") {
				continue
			}
			for _, f := range splitAccessionLine(line) {
				// Strict UniProt/AlphaFold ID match skips sequence lines and gene symbols.
				if strictAccessionPattern.MatchString(strings.ToUpper(f)) {
					add(f)
				}
			}
		}
		if err := sc.Err(); err != nil {
			return nil, fmt.Errorf("reading --file: %w", err)
		}
	}
	return out, nil
}

func newBatchCmd(flags *rootFlags) *cobra.Command {
	var file string
	var concurrency int
	cmd := &cobra.Command{
		Use:   "batch [accession...]",
		Short: "Look up many accessions at once: model ID, version, mean pLDDT and mmCIF URL, with missing models reported",
		Long: "Look up a list of UniProt accessions (args, --file, or --file - for stdin; FASTA headers accepted) and return one summary row per accession.\n" +
			"Accessions with no AlphaFold model are listed under 'missing'; transport failures are kept in 'fetch_failures' and excluded from the found count.",
		Example: strings.Trim(`
  alphafold-db-pp-cli batch P00520 Q5VSL9 P04637 --agent
  alphafold-db-pp-cli batch --file genes.txt --csv`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "a=P00520;b=Q5VSL9"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "batch")
			}
			accs, err := readAccessionList(args, file, os.Stdin)
			if err != nil {
				return usageErr(err)
			}
			if len(accs) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("at least one accession (or --file) is required"))
			}
			for _, a := range accs {
				if _, err := normalizeQualifier(a); err != nil {
					return usageErr(err)
				}
			}
			if concurrency < 1 {
				concurrency = 1
			}
			if concurrency > 8 {
				concurrency = 8
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			rows := make([]batchRow, len(accs))
			var wg sync.WaitGroup
			sem := make(chan struct{}, concurrency)
			for i, acc := range accs {
				wg.Add(1)
				go func(i int, acc string) {
					defer wg.Done()
					sem <- struct{}{}
					defer func() { <-sem }()
					preds, err := fetchPredictions(cmd.Context(), c, acc)
					row := batchRow{Accession: acc}
					switch {
					case err != nil:
						row.Status = "error"
						row.Error = err.Error()
					case len(preds) == 0:
						row.Status = "missing"
					default:
						p, _ := canonicalPrediction(preds, acc)
						row.Status = "found"
						row.Models = len(preds)
						row.ModelID = p.id()
						row.Gene = p.Gene
						row.LatestVersion = p.LatestVersion
						row.MeanPLDDT = p.GlobalMetricValue
						row.FractionVeryHigh = p.FractionVeryHigh
						row.CifURL = p.CifURL
					}
					rows[i] = row
				}(i, acc)
			}
			wg.Wait()
			res := batchResult{Results: make([]batchRow, 0, len(rows)), Requested: len(accs), Missing: make([]string, 0), FetchFailures: make([]batchRow, 0)}
			for _, r := range rows {
				switch r.Status {
				case "found":
					res.Found++
					res.Results = append(res.Results, r)
				case "missing":
					res.Missing = append(res.Missing, r.Accession)
					res.Results = append(res.Results, r)
				default:
					res.FetchFailures = append(res.FetchFailures, r)
				}
			}
			if n := len(res.FetchFailures); n > 0 {
				if n == len(accs) {
					return apiErr(fmt.Errorf("all %d lookups failed; first error: %s", n, res.FetchFailures[0].Error))
				}
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: %d of %d lookups failed; found/missing counts cover the remaining %d accessions\n", n, len(accs), len(accs)-n)
			}
			if flags.csv {
				// CSV keeps failed rows (status "error" with the error text) so callers can retry them.
				return printJSONFilteredKeep(cmd.OutOrStdout(), append(append([]batchRow{}, res.Results...), res.FetchFailures...), flags, batchKeepFields...)
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFilteredKeep(cmd.OutOrStdout(), res, flags, batchKeepFields...)
			}
			table := make([][]string, 0, len(rows))
			for _, r := range rows {
				table = append(table, []string{r.Accession, r.Status, r.ModelID, intPtrString(r.LatestVersion), floatPtrString(r.MeanPLDDT), r.CifURL})
			}
			if err := flags.printTable(cmd, []string{"ACCESSION", "STATUS", "MODEL", "VERSION", "MEAN_PLDDT", "CIF_URL"}, table); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "\n%d requested, %d found, %d missing, %d failed\n", res.Requested, res.Found, len(res.Missing), len(res.FetchFailures))
			return nil
		},
	}
	cmd.Flags().StringVar(&file, "file", "", "Read accessions from a file (one per line, CSV/TSV, or FASTA headers); '-' reads stdin")
	cmd.Flags().IntVar(&concurrency, "concurrency", 4, "Parallel lookups (1-8)")
	return cmd
}

type downloadRow struct {
	ModelID string `json:"model_id"`
	Kind    string `json:"kind"`
	URL     string `json:"url"`
	Path    string `json:"path"`
	Bytes   int    `json:"bytes"`
}

func newDownloadCmd(flags *rootFlags) *cobra.Command {
	var kinds, outDir string
	var allModels bool
	cmd := &cobra.Command{
		Use:   "download [accession]",
		Short: "Download model files (mmCIF by default) for an accession into a directory, keeping versioned file names",
		Long: "Download AlphaFold files for an accession. Files keep their published, versioned names (for example AF-P00520-F1-model_v6.cif).\n" +
			"Use 'files' to list URLs without downloading.",
		Example: strings.Trim(`
  alphafold-db-pp-cli download P00520 --out ./models
  alphafold-db-pp-cli download Q5VSL9 --kind cif,pae --all-models --out ./models --json`, "\n"),
		Annotations: map[string]string{"pp:data-source": "live", "pp:happy-args": "accession=P00520"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "download")
			}
			if len(args) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("accession is required"))
			}
			q, err := normalizeQualifier(args[0])
			if err != nil {
				return usageErr(err)
			}
			if kinds == "" {
				kinds = "cif"
			}
			want, err := parseKinds(kinds)
			if err != nil {
				return usageErr(err)
			}
			if outDir == "" {
				outDir = "."
				if cliutil.IsAnyHarness() {
					outDir = filepath.Join(os.TempDir(), "alphafold-db-pp-cli-download")
				}
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			preds, err := fetchPredictions(cmd.Context(), c, q)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			if len(preds) == 0 {
				return notFoundErr(fmt.Errorf("no AlphaFold model found for %s", q))
			}
			models := preds
			if !allModels {
				p, _ := canonicalPrediction(preds, q)
				models = []afPrediction{p}
			}
			if err := os.MkdirAll(outDir, 0o750); err != nil {
				return fmt.Errorf("creating --out directory: %w", err)
			}
			rows := make([]downloadRow, 0)
			for _, p := range models {
				for _, f := range modelFiles(p) {
					if !want[f.Kind] {
						continue
					}
					data, err := fetchFile(cmd.Context(), flags, f.URL)
					if err != nil {
						return err
					}
					name, err := safeFileName(f.URL)
					if err != nil {
						return err
					}
					path := filepath.Join(outDir, name)
					if err := writeFileAtomic(path, data); err != nil {
						return fmt.Errorf("writing %s: %w", path, err)
					}
					rows = append(rows, downloadRow{ModelID: f.ModelID, Kind: f.Kind, URL: f.URL, Path: path, Bytes: len(data)})
				}
			}
			if len(rows) == 0 {
				return notFoundErr(fmt.Errorf("model for %s publishes none of the requested kinds (%s)", q, kinds))
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), rows, flags)
			}
			for _, r := range rows {
				fmt.Fprintf(cmd.OutOrStdout(), "%s  %s  %d bytes\n", r.Kind, r.Path, r.Bytes)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&kinds, "kind", "cif", "Comma-separated file kinds: cif,bcif,pdb,pae,pae-image,plddt,msa,am,am-hg19,am-hg38")
	cmd.Flags().StringVar(&outDir, "out", "", "Output directory (default current directory)")
	cmd.Flags().BoolVar(&allModels, "all-models", false, "Also download isoform and fragment models")
	return cmd
}

func intPtrString(v *int) string {
	if v == nil {
		return "-"
	}
	return fmt.Sprintf("%d", *v)
}

func floatPtrString(v *float64) string {
	if v == nil {
		return "-"
	}
	return fmt.Sprintf("%.3g", *v)
}

var safeNamePattern = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

// safeFileName returns the last path segment of a file URL, ignoring any
// query string, and rejects names that are not plain file names.
func safeFileName(rawURL string) (string, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "", fmt.Errorf("refusing unsafe file URL %q", rawURL)
	}
	name := path.Base(u.Path)
	if strings.HasSuffix(u.Path, "/") || !safeNamePattern.MatchString(name) || name == "." || name == ".." {
		return "", fmt.Errorf("refusing unsafe file name from %s", rawURL)
	}
	return name, nil
}

// writeFileAtomic writes to a temp file in the same directory and renames it
// into place, so a partial write never leaves a truncated model file.
func writeFileAtomic(dst string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(dst), ".afdb-download-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(name)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(name)
		return err
	}
	// Downloaded AlphaFold files are public model data; give them the same
	// world-readable mode a normal download gets instead of CreateTemp's 0600.
	if err := os.Chmod(name, 0o644); err != nil { // #nosec G302 -- public model data, not secrets
		_ = os.Remove(name)
		return err
	}
	return os.Rename(name, dst)
}
