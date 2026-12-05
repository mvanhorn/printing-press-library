// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"encoding/csv"
	"fmt"
	"path"
	"regexp"
	"strconv"
	"strings"

	"github.com/mvanhorn/printing-press-library/library/health/ebi-ena/internal/cliutil"

	"github.com/spf13/cobra"
)

type runFile struct {
	Read  int    `json:"read,omitempty"`
	URL   string `json:"url"`
	MD5   string `json:"md5,omitempty"`
	Bytes int64  `json:"bytes,omitempty"`
}

type runEntry struct {
	Accession     string    `json:"accession"`
	RunAccession  string    `json:"run_accession"`
	Sample        string    `json:"sample_accession,omitempty"`
	LibraryLayout string    `json:"library_layout,omitempty"`
	Files         []runFile `json:"files"`
	Submitted     []string  `json:"submitted_ftp,omitempty"`
}

type runsForView struct {
	Accessions   []string   `json:"accessions"`
	Runs         []runEntry `json:"runs"`
	RunCount     int        `json:"run_count"`
	FileCount    int        `json:"file_count"`
	TotalBytes   int64      `json:"total_bytes"`
	NoFastqRuns  []string   `json:"runs_without_fastq,omitempty"`
	Truncated    bool       `json:"truncated,omitempty"`
	FetchFailure []string   `json:"fetch_failures,omitempty"`
}

type samplesheetRow struct {
	Sample    string `json:"sample"`
	Fastq1    string `json:"fastq_1"`
	Fastq2    string `json:"fastq_2"`
	SingleEnd bool   `json:"single_end"`
}

type md5Row struct {
	MD5  string `json:"md5"`
	File string `json:"file"`
	URL  string `json:"url"`
}

func newNovelRunsForCmd(flags *rootFlags) *cobra.Command {
	var flagAs string
	var flagProtocol string
	var flagLimit int

	cmd := &cobra.Command{
		Use:   "runs-for [accession...]",
		Short: "Turn a study, sample, experiment or run accession into a per-file FASTQ manifest",
		Long: `Use this command to get FASTQ/submitted FTP links, md5s, sizes or a samplesheet for a study/sample/experiment/run.
Do NOT use this command to identify what an accession is; use 'resolve' instead. Do NOT use it for metadata completeness; use 'audit' instead.

Paired-end runs are split into read 1 and read 2 files. This command only prints
links and checksums; it never downloads data.`,
		Example: strings.Trim(`
  ebi-ena-pp-cli runs-for PRJNA335681 --as manifest --limit 5 --agent
  ebi-ena-pp-cli runs-for SRR3997890 --as samplesheet
  ebi-ena-pp-cli runs-for SRR3997890 SRR3997891 --as md5 --protocol https`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "accession=SRR3997890;--limit=5"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if len(args) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("at least one accession is required (study, sample, experiment or run)"))
			}
			switch flagAs {
			case "manifest", "samplesheet", "md5":
			default:
				return usageErr(fmt.Errorf("invalid --as %q: must be manifest, samplesheet or md5", flagAs))
			}
			if flagProtocol != "ftp" && flagProtocol != "https" {
				return usageErr(fmt.Errorf("invalid --protocol %q: must be ftp or https", flagProtocol))
			}
			if flagLimit < 0 {
				return usageErr(fmt.Errorf("--limit must be 0 (all) or a positive number"))
			}
			limit := flagLimit
			if cliutil.IsDogfoodEnv() && (limit == 0 || limit > 25) {
				limit = 25
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "runs-for")
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			view := runsForView{Accessions: args, Runs: []runEntry{}}
			for _, acc := range args {
				acc = strings.TrimSpace(acc)
				params := map[string]string{
					"accession": acc,
					"result":    "read_run",
					"fields":    "run_accession,sample_accession,library_layout,fastq_ftp,fastq_md5,fastq_bytes,submitted_ftp",
					"limit":     strconv.Itoa(limit),
				}
				rows, err := enaGetRows(ctx, c, "/filereport", params)
				if err != nil {
					if len(args) == 1 {
						return classifyAPIError(cmd.ErrOrStderr(), err, flags)
					}
					view.FetchFailure = append(view.FetchFailure, fmt.Sprintf("%s: %v", acc, err))
					continue
				}
				if limit > 0 && len(rows) >= limit {
					view.Truncated = true
				}
				for _, row := range rows {
					e := runEntry{
						Accession:     acc,
						RunAccession:  rowString(row, "run_accession"),
						Sample:        rowString(row, "sample_accession"),
						LibraryLayout: rowString(row, "library_layout"),
						Files:         []runFile{},
					}
					links := splitSemi(rowString(row, "fastq_ftp"))
					md5s := splitSemi(rowString(row, "fastq_md5"))
					sizes := splitSemi(rowString(row, "fastq_bytes"))
					for i, l := range links {
						if l == "" {
							// Keep i so md5s[i] and sizes[i] stay aligned.
							continue
						}
						f := runFile{URL: enaFTPURL(l, flagProtocol)}
						if i < len(md5s) {
							f.MD5 = md5s[i]
						}
						if i < len(sizes) {
							if n, err := strconv.ParseInt(sizes[i], 10, 64); err == nil {
								f.Bytes = n
								view.TotalBytes += n
							}
						}
						f.Read = readNumber(l)
						e.Files = append(e.Files, f)
					}
					for _, s := range splitSemi(rowString(row, "submitted_ftp")) {
						if s == "" {
							continue
						}
						e.Submitted = append(e.Submitted, enaFTPURL(s, flagProtocol))
					}
					if len(e.Files) == 0 {
						view.NoFastqRuns = append(view.NoFastqRuns, e.RunAccession)
					}
					view.FileCount += len(e.Files)
					view.Runs = append(view.Runs, e)
				}
			}
			view.RunCount = len(view.Runs)
			if len(view.FetchFailure) == len(args) {
				return apiErr(fmt.Errorf("all %d accessions failed: %s", len(args), strings.Join(view.FetchFailure, "; ")))
			}
			if len(view.FetchFailure) > 0 {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: %d of %d accessions failed; totals cover the remaining %d\n", len(view.FetchFailure), len(args), len(args)-len(view.FetchFailure))
			}
			if view.Truncated {
				fmt.Fprintf(cmd.ErrOrStderr(), "note: reached --limit %d runs for at least one accession, so results may be truncated; pass --limit 0 for all runs\n", limit)
			}
			switch flagAs {
			case "samplesheet":
				rows := buildSamplesheet(view.Runs)
				if extra := countExtraSamplesheetRows(rows); extra > 0 {
					fmt.Fprintf(cmd.ErrOrStderr(), "note: %d unsuffixed FASTQ file(s) sit next to _1/_2 pairs; emitted as separate single-end rows named <run>_unpaired or <run>_extraN\n", extra)
				}
				if wantsMachineOutput(flags) || flags.agent {
					return printJSONFilteredKeep(cmd.OutOrStdout(), rows, flags, "sample", "fastq_1", "fastq_2", "single_end")
				}
				w := csv.NewWriter(cmd.OutOrStdout())
				_ = w.Write([]string{"sample", "fastq_1", "fastq_2", "single_end"})
				for _, r := range rows {
					_ = w.Write([]string{
						cliutil.EscapeTerminalControls(r.Sample),
						cliutil.EscapeTerminalControls(r.Fastq1),
						cliutil.EscapeTerminalControls(r.Fastq2),
						strconv.FormatBool(r.SingleEnd),
					})
				}
				w.Flush()
				return w.Error()
			case "md5":
				rows := buildMD5List(view.Runs)
				if wantsMachineOutput(flags) || flags.agent {
					return printJSONFilteredKeep(cmd.OutOrStdout(), rows, flags, "md5", "file", "url")
				}
				for _, r := range rows {
					fmt.Fprintf(cmd.OutOrStdout(), "%s  %s\n", cliutil.EscapeTerminalControls(r.MD5), cliutil.EscapeTerminalControls(r.File))
				}
				return nil
			}
			return printJSONFilteredKeep(cmd.OutOrStdout(), view, flags, "accession", "run_accession", "files", "library_layout", "sample_accession")
		},
	}
	cmd.Flags().StringVar(&flagAs, "as", "manifest", "Output shape: manifest (per-run files with md5 and bytes), samplesheet (nf-core style CSV), or md5 (md5sum list)")
	cmd.Flags().StringVar(&flagProtocol, "protocol", "ftp", "Scheme to prefix on ENA file links: ftp or https")
	cmd.Flags().IntVar(&flagLimit, "limit", 0, "Maximum runs per accession (0 = all runs)")
	return cmd
}

var readSuffixRe = regexp.MustCompile(`_([12])\.f(ast)?q(\.gz)?$`)

// readNumber infers read 1/2 from the _1/_2 file suffix ENA uses for paired
// runs. Single-file runs and unpaired extras (no suffix) report 0.
func readNumber(link string) int {
	m := readSuffixRe.FindStringSubmatch(path.Base(link))
	if m == nil {
		return 0
	}
	if m[1] == "1" {
		return 1
	}
	return 2
}

// buildSamplesheet emits one nf-core style row per run. A run that carries
// both _1/_2 pairs and unsuffixed FASTQ files (common for SRA uploads that
// kept unpaired reads) gets one extra single-end row per unsuffixed file.
// Those rows use a distinct "<run>_unpaired" sample name because nf-core
// pipelines reject a sample that mixes single-end and paired-end rows.
func buildSamplesheet(runs []runEntry) []samplesheetRow {
	out := []samplesheetRow{}
	for _, r := range runs {
		var r1, r2 string
		var singles []string
		for _, f := range r.Files {
			switch f.Read {
			case 1:
				r1 = f.URL
			case 2:
				r2 = f.URL
			default:
				if f.URL != "" {
					singles = append(singles, f.URL)
				}
			}
		}
		switch {
		case r1 != "" && r2 != "":
			out = append(out, samplesheetRow{Sample: r.RunAccession, Fastq1: r1, Fastq2: r2})
			for i, s := range singles {
				name := r.RunAccession + "_unpaired"
				if i > 0 {
					name = fmt.Sprintf("%s_unpaired%d", r.RunAccession, i+1)
				}
				out = append(out, samplesheetRow{Sample: name, Fastq1: s, SingleEnd: true})
			}
			continue
		case r1 != "":
			out = append(out, samplesheetRow{Sample: r.RunAccession, Fastq1: r1, SingleEnd: true})
		case len(singles) > 0:
			out = append(out, samplesheetRow{Sample: r.RunAccession, Fastq1: singles[0], SingleEnd: true})
			singles = singles[1:]
		case r2 != "":
			out = append(out, samplesheetRow{Sample: r.RunAccession, Fastq1: r2, SingleEnd: true})
		}
		for i, s := range singles {
			out = append(out, samplesheetRow{Sample: fmt.Sprintf("%s_extra%d", r.RunAccession, i+1), Fastq1: s, SingleEnd: true})
		}
	}
	return out
}

// countExtraSamplesheetRows counts rows buildSamplesheet added beyond the
// one primary row per run.
func countExtraSamplesheetRows(rows []samplesheetRow) int {
	n := 0
	for _, r := range rows {
		if strings.Contains(r.Sample, "_unpaired") || strings.Contains(r.Sample, "_extra") {
			n++
		}
	}
	return n
}

func buildMD5List(runs []runEntry) []md5Row {
	out := []md5Row{}
	for _, r := range runs {
		for _, f := range r.Files {
			if f.MD5 == "" {
				continue
			}
			out = append(out, md5Row{MD5: f.MD5, File: path.Base(f.URL), URL: f.URL})
		}
	}
	return out
}
