// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import "testing"

func TestClassifyAccession(t *testing.T) {
	cases := map[string]string{
		"PRJEB1787":     "study",
		"ERP001736":     "study",
		"SAMEA2627327":  "sample",
		"SAMN02952049":  "sample",
		"ERS497226":     "sample",
		"SRX674272":     "read_experiment",
		"SRR1553610":    "read_run",
		"drr001173":     "read_run",
		"ERZ123456":     "analysis",
		"GCA_000001405": "assembly",
		"9606":          "taxon",
	}
	for acc, want := range cases {
		k, ok := classifyAccession(acc)
		if !ok || k.Result != want {
			t.Errorf("classifyAccession(%q) = %+v, %v; want result %q", acc, k, ok, want)
		}
	}
	if _, ok := classifyAccession("NOTANACC"); ok {
		t.Error("classifyAccession(NOTANACC) matched; want no match")
	}
}

func TestParseQueryTerms(t *testing.T) {
	terms := parseQueryTerms(`tax_tree(9606) AND library_strategy="RNA-Seq" AND read_count>=1000`)
	if len(terms) != 2 {
		t.Fatalf("got %d terms, want 2: %+v", len(terms), terms)
	}
	if terms[0].Field != "library_strategy" || terms[0].Value != "RNA-Seq" || !terms[0].Quote {
		t.Errorf("term 0 = %+v", terms[0])
	}
	if terms[1].Field != "read_count" || terms[1].Value != "1000" || terms[1].Quote {
		t.Errorf("term 1 = %+v", terms[1])
	}
}

func TestBuildSamplesheetPairsAndSingles(t *testing.T) {
	runs := []runEntry{
		{RunAccession: "SRR1", Files: []runFile{{Read: 1, URL: "ftp://x/SRR1_1.fastq.gz"}, {Read: 2, URL: "ftp://x/SRR1_2.fastq.gz"}}},
		{RunAccession: "SRR2", Files: []runFile{{URL: "ftp://x/SRR2.fastq.gz"}}},
		{RunAccession: "SRR3", Files: []runFile{}},
	}
	rows := buildSamplesheet(runs)
	if len(rows) != 2 {
		t.Fatalf("got %d rows, want 2 (run without FASTQ is skipped)", len(rows))
	}
	if rows[0].Fastq2 == "" || rows[0].SingleEnd {
		t.Errorf("paired run row = %+v", rows[0])
	}
	if !rows[1].SingleEnd || rows[1].Fastq2 != "" {
		t.Errorf("single run row = %+v", rows[1])
	}
	if readNumber("ftp.sra.ebi.ac.uk/vol1/SRR1_2.fastq.gz") != 2 || readNumber("ftp.sra.ebi.ac.uk/vol1/SRR2.fastq.gz") != 0 {
		t.Error("readNumber did not infer read numbers from _1/_2 suffixes")
	}
}

func TestNearestNames(t *testing.T) {
	got := nearestNames("instrument_platfrom", []string{"instrument_platform", "instrument_model", "country"})
	if len(got) == 0 || got[0] != "instrument_platform" {
		t.Errorf("nearestNames = %v", got)
	}
}

func TestReadNumberAndSamplesheetFallbacks(t *testing.T) {
	cases := map[string]int{
		"ftp.sra.ebi.ac.uk/vol1/SRR1_1.fastq.gz":  1,
		"ftp.sra.ebi.ac.uk/vol1/SRR1_2.fq.gz":     2,
		"ftp.sra.ebi.ac.uk/vol1/SRR1_10.fastq.gz": 0,
		"ftp.sra.ebi.ac.uk/vol1/SRR1.fastq.gz":    0,
	}
	for link, want := range cases {
		if got := readNumber(link); got != want {
			t.Errorf("readNumber(%q) = %d, want %d", link, got, want)
		}
	}
	rows := buildSamplesheet([]runEntry{{RunAccession: "SRR9", Files: []runFile{{Read: 2, URL: "ftp://x/SRR9_2.fastq.gz"}}}})
	if len(rows) != 1 || !rows[0].SingleEnd || rows[0].Fastq1 == "" {
		t.Errorf("read-2-only run = %+v, want a single-end row", rows)
	}
}

func TestSplitSemiKeepsAlignment(t *testing.T) {
	got := splitSemi("a;;b")
	if len(got) != 3 || got[1] != "" || got[2] != "b" {
		t.Errorf("splitSemi = %q, want [a  b] with blank kept", got)
	}
	if splitSemi("  ") != nil {
		t.Error("splitSemi(blank) should be nil")
	}
}

func TestEnaFieldNameRe(t *testing.T) {
	if !enaFieldNameRe.MatchString("library_strategy") {
		t.Error("library_strategy should be a valid field name")
	}
	if enaFieldNameRe.MatchString(`x="1" OR y`) {
		t.Error("query syntax must not pass as a field name")
	}
}
