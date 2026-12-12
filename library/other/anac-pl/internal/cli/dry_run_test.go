// Copyright 2026 aborruso. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

// Gli argomenti sono quelli con cui il collaudo live della press sonda i
// comandi: ogni --dry-run deve stampare un oggetto JSON con dry_run: true e un
// action non vuoto, anche con --csv, e senza toccare rete o store.
func TestDryRunStampaSempreUnAnteprimaJSON(t *testing.T) {
	casi := [][]string{
		{"affidamenti", "-q", "posta elettronica", "-t", "esiti", "--csv", "--dry-run"},
		{"cerca", "--query", "microsoft", "--size", "5", "--json", "--dry-run"},
		{"cerca-avanzata", "--cpv", "30213000", "--json", "--dry-run"},
		{"cig", "check", "B7E26B1DC7", "--json", "--dry-run"},
		{"cpv", "get", "72000000", "--json", "--dry-run"},
		{"cpv", "search", "software", "--json", "--dry-run"},
		{"doctor", "--dry-run", "--json"},
		{"feedback", "list", "--json", "--dry-run"},
		{"profile", "list", "--json", "--dry-run"},
		{"search-local", "microsoft", "--json", "--dry-run"},
		{"sync", "--dry-run", "--json"},
		{"tipologie", "list", "--json", "--dry-run"},
		{"tipologie", "schede", "AD3", "--json", "--dry-run"},
		{"which", "--dry-run", "--json"},
		{"workflow", "archive", "--dry-run", "--json"},
	}
	for _, args := range casi {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			var flags rootFlags
			cmd := newRootCmd(&flags)
			cmd.SilenceErrors = true
			var out, stderr bytes.Buffer
			cmd.SetOut(&out)
			cmd.SetErr(&stderr)
			cmd.SetArgs(args)
			if err := cmd.Execute(); err != nil {
				t.Fatalf("errore: %v (stderr %q)", err, stderr.String())
			}
			var got struct {
				DryRun bool   `json:"dry_run"`
				Action string `json:"action"`
			}
			if err := json.Unmarshal(out.Bytes(), &got); err != nil {
				t.Fatalf("stdout non e' JSON: %q", out.String())
			}
			if !got.DryRun || got.Action == "" {
				t.Fatalf("anteprima incompleta: %q", out.String())
			}
		})
	}
}
