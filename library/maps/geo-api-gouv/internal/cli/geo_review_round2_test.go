// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"strings"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/maps/geo-api-gouv/internal/cliutil/testenv"
)

// Round 2, finding 1: nom is a fuzzy API search, so local reads reject it
// instead of answering with exact-equality matches.
func TestLocalReadRejectsNomSearch(t *testing.T) {
	_, _, _, unsupported := splitLocalReadPath("/communes", map[string]string{"nom": "paris"})
	if len(unsupported) != 1 || unsupported[0] != "nom" {
		t.Fatalf("nom must be rejected locally, got %v", unsupported)
	}
}

// Round 2, finding 2: density ranking sorts on the unrounded value.
func TestRankDensitySortsOnFullPrecision(t *testing.T) {
	communes := []geoCommune{
		{Code: "A", Nom: "Lower", Population: 10000, Surface: 10000},
		{Code: "B", Nom: "Higher", Population: 10004, Surface: 10000},
	}
	rows := rankCommunes(communes, "density", false, 1)
	if len(rows) != 1 || rows[0].Code != "B" {
		t.Fatalf("densest must be B, got %+v", rows)
	}
	if rows[0].DensityPerKm2 != 100.0 {
		t.Fatalf("display density should still be rounded, got %v", rows[0].DensityPerKm2)
	}
	asc := rankCommunes(communes, "density", true, 1)
	if asc[0].Code != "A" {
		t.Fatalf("ascending must start with A, got %+v", asc)
	}
}

// Round 2, finding 3: oversized stdin fails instead of being truncated.
func TestReadStdinLinesRejectsOversizedInput(t *testing.T) {
	cmd := RootCmd()
	cmd.SetIn(strings.NewReader(strings.Repeat("75056\n", maxStdinBytes/6+1)))
	if _, err := readStdinLines(cmd); err == nil || !strings.Contains(err.Error(), "stdin exceeds") {
		t.Fatalf("want size error, got %v", err)
	}
	cmd.SetIn(strings.NewReader("75056\n# c\n\n69123\r\n"))
	lines, err := readStdinLines(cmd)
	if err != nil || strings.Join(lines, ",") != "75056,69123" {
		t.Fatalf("small input: %v %v", lines, err)
	}
}

// Round 2, finding 4: NaN and Inf coordinates and radii are usage errors.
func TestNearRejectsNonFiniteInput(t *testing.T) {
	testenv.Isolate(t)
	cases := [][]string{
		{"near", "--lat", "NaN", "--lon", "0", "--json"},
		{"near", "--lat", "0", "--lon", "Inf", "--json"},
		{"near", "NaN,1", "--json"},
		{"near", "--lat", "48", "--lon", "2", "--radius", "NaN", "--json"},
	}
	for _, args := range cases {
		cmd := RootCmd()
		cmd.SetArgs(args)
		var out bytes.Buffer
		cmd.SetOut(&out)
		cmd.SetErr(&out)
		err := cmd.Execute()
		if err == nil {
			t.Fatalf("%v: want usage error, got success: %s", args, out.String())
		}
		if !strings.Contains(err.Error(), "invalid coordinates") && !strings.Contains(err.Error(), "--radius must be") {
			t.Fatalf("%v: want coordinate/radius usage error, got %v", args, err)
		}
	}
}
