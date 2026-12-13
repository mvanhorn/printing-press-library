// Copyright 2026 aborruso. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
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

// eseguiCLI lancia la CLI con stdout su un buffer, come fa --deliver.
func eseguiCLI(t *testing.T, args ...string) (string, error) {
	t.Helper()
	var flags rootFlags
	cmd := newRootCmd(&flags)
	cmd.SilenceErrors = true
	var out, stderr bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&stderr)
	cmd.SetArgs(args)
	err := cmd.Execute()
	return out.String(), err
}

// Un'anteprima non deve cambiare nulla su disco ne' inviare nulla: i comandi
// che scrivono profili, feedback o file di export si fermano prima.
func TestDryRunNonScriveNulla(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	if _, err := eseguiCLI(t, "profile", "save", "tenuto", "--json"); err != nil {
		t.Fatalf("profile save: %v", err)
	}
	if _, err := eseguiCLI(t, "profile", "delete", "tenuto", "--yes", "--dry-run"); err != nil {
		t.Fatalf("profile delete --dry-run: %v", err)
	}
	if _, err := eseguiCLI(t, "profile", "save", "nuovo", "--json", "--dry-run"); err != nil {
		t.Fatalf("profile save --dry-run: %v", err)
	}
	dati, err := os.ReadFile(filepath.Join(home, ".anac-pl-pp-cli", "profiles.json"))
	if err != nil {
		t.Fatalf("profili: %v", err)
	}
	if !strings.Contains(string(dati), `"tenuto"`) || strings.Contains(string(dati), `"nuovo"`) {
		t.Fatalf("un'anteprima ha cambiato i profili: %s", dati)
	}

	if _, err := eseguiCLI(t, "feedback", "solo una prova", "--dry-run"); err != nil {
		t.Fatalf("feedback --dry-run: %v", err)
	}
	if _, err := os.Stat(filepath.Join(home, ".local", "share", "anac-pl-pp-cli", "feedback.jsonl")); !os.IsNotExist(err) {
		t.Fatalf("feedback --dry-run ha scritto il file (stat err %v)", err)
	}

	dest := filepath.Join(home, "export.jsonl")
	if err := os.WriteFile(dest, []byte("contenuto\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := eseguiCLI(t, "export", "news", "--output", dest, "--dry-run"); err != nil {
		t.Fatalf("export --dry-run: %v", err)
	}
	if dati, _ := os.ReadFile(dest); string(dati) != "contenuto\n" {
		t.Fatalf("export --dry-run ha toccato il file: %q", dati)
	}
}

// tail --follow=false scrive l'evento su cmd.OutOrStdout(), cioe' dove
// --deliver lo raccoglie, e non direttamente su os.Stdout.
func TestTailFollowFalseScriveSuOutOrStdout(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"content":[]}`))
	}))
	defer srv.Close()
	t.Setenv("ANAC_PL_BASE_URL", srv.URL)

	out, err := eseguiCLI(t, "tail", "news", "--follow=false")
	if err != nil {
		t.Fatalf("tail: %v", err)
	}
	if !strings.Contains(out, `"event":"data"`) {
		t.Fatalf("l'evento non e' arrivato su cmd.OutOrStdout(): %q", out)
	}
}

// Un tail che segue non finisce mai: con --deliver su file l'output
// crescerebbe in memoria senza limite, quindi la combinazione e' rifiutata
// prima di qualunque richiesta.
func TestTailCheSegueRifiutaDeliver(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	_, err := eseguiCLI(t, "tail", "news", "--deliver", "file:"+filepath.Join(home, "news.ndjson"))
	if err == nil || !strings.Contains(err.Error(), "--follow=false") {
		t.Fatalf("atteso rifiuto che nomina --follow=false, avuto %v", err)
	}
	if ExitCode(err) != 2 {
		t.Fatalf("atteso exit 2, avuto %d", ExitCode(err))
	}
}
