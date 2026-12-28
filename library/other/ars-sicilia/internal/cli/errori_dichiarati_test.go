// Copyright 2026 aborruso. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

type portaleCaduto struct {
	cade  func(*http.Request) bool
	altro portaleFinto
}

func (p portaleCaduto) RoundTrip(r *http.Request) (*http.Response, error) {
	if p.cade(r) {
		return nil, errors.New("connessione caduta")
	}
	return p.altro.RoundTrip(r)
}

// Una richiesta caduta deve dirlo nell'output. Taciuta, si legge come un fatto:
// un ddl fermo alla presentazione, una legge senza ddl d'origine.
func TestRichiestaCadutaSiDichiara(t *testing.T) {
	prima := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = prima })
	http.DefaultTransport = portaleCaduto{
		cade: func(r *http.Request) bool { return strings.Contains(r.URL.Path, "/doc221-") },
		altro: func(r *http.Request) string {
			if strings.Contains(r.URL.Path, "default.jsp") {
				return "<h3><a>Lista Documenti</a>\n(1)</h3>"
			}
			return `<html><body><ul id="shortListTable"><li class="intestazione">h</li>` +
				`<li href="javascript: showDoc(1)"><div>18</div><div>26</div><div>Art. 1</div><div>10.06.2025</div><div><h3>Titolo</h3></div></li>` +
				`</ul><div class="pagination"><span class="pagina_di">Pagina 1 di 1</span></div></body></html>`
		},
	}
	for nome, crea := range map[string]func(*rootFlags) *cobra.Command{
		"ddl iter": newNovelDdlIterCmd, "legge cronologia": newNovelLeggeCronologiaCmd,
	} {
		var out, avvisi bytes.Buffer
		cmd := crea(&rootFlags{asJSON: true})
		cmd.SetOut(&out)
		cmd.SetErr(&avvisi)
		cmd.SetArgs([]string{"18", "26"})
		if err := cmd.Execute(); err != nil {
			t.Fatalf("%s: %v", nome, err)
		}
		var got iterReport
		if err := json.Unmarshal(out.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(got.Note, "Riprova") || strings.Contains(got.Note, "Nessun DDL") || !strings.Contains(avvisi.String(), "Riprova") {
			t.Errorf("%s: la caduta non si vede: note %q, stderr %q", nome, got.Note, avvisi.String())
		}
	}
}

// Con il portale giù del tutto il dossier è un errore, non una commissione senza
// attività.
func TestDossierPortaleGiu(t *testing.T) {
	prima := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = prima })
	http.DefaultTransport = portaleCaduto{cade: func(*http.Request) bool { return true }}
	cmd := newNovelCommissioneDossierCmd(&rootFlags{asJSON: true})
	cmd.SetOut(&bytes.Buffer{})
	cmd.SetErr(&bytes.Buffer{})
	cmd.SetArgs([]string{"5", "--legisl", "18"})
	if err := cmd.Execute(); err == nil || !strings.Contains(err.Error(), "impossibile contattare") {
		t.Errorf("errore = %v, atteso «impossibile contattare»", err)
	}
}
