// Copyright 2026 aborruso. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	icaro "github.com/mvanhorn/printing-press-library/library/other/ars-sicilia/internal/icaroclient"
)

func rigaDdl(titolo, data string) icaro.Record {
	return icaro.Record{Title: titolo, Fields: map[string]string{"Legisl.": "18", "Numero": "1", "Data": data}}
}

func TestTitoloSegnaposto(t *testing.T) {
	for titolo, vuole := range map[string]bool{
		"": true, "*": true, "Documento n. 1": true, "Documento n. 12": true,
		"Documento di economia e finanza": false, "Legge di stabilità regionale": false,
	} {
		if got := titoloSegnaposto(titolo); got != vuole {
			t.Errorf("%q: %v, atteso %v", titolo, got, vuole)
		}
	}
}

func TestNotaOmonimiDdl(t *testing.T) {
	museo, registro := rigaDdl("Museo Alessi", "16.06.26"), rigaDdl("Registro operatori", "3.06.26")
	casi := []struct {
		nome   string
		recs   []icaro.Record
		aperto int
		vuole  string
	}{
		{"una riga sola", []icaro.Record{museo}, 0, ""},
		{"atti distinti", []icaro.Record{museo, registro}, 0, "atti distinti"},
		{"segnaposto dopo", []icaro.Record{museo, rigaDdl("Documento n. 2", "16.06.26")}, 0, "scartata"},
		{"segnaposto prima", []icaro.Record{rigaDdl("Documento n. 1", "16.06.26"), museo}, 1, "scartata"},
		{"stesso titolo scritto diverso", []icaro.Record{museo, rigaDdl("museo  ALESSI.", "16.06.26")}, 0, "versioni"},
	}
	for _, tc := range casi {
		got := notaOmonimiDdl(tc.recs, tc.aperto, nil, 18, 1, 9)
		if (tc.vuole == "") != (got == "") || !strings.Contains(got, tc.vuole) {
			t.Errorf("%s: %q, atteso %q", tc.nome, got, tc.vuole)
		}
	}
}

// Il caso della finanziaria 2027-2029: la prima scheda è vuota, il ddl è la
// seconda.
func TestDdlIterApreLaSchedaConIter(t *testing.T) {
	prima := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = prima })
	riga := func(id, titolo string) string {
		return `<li href="javascript: showDoc(` + id + `)"><div>18</div><div>1251</div><div>12.11.26</div><div></div><div><h3>` + titolo + `</h3></div></li>`
	}
	http.DefaultTransport = portaleFinto(func(r *http.Request) string {
		switch {
		case strings.Contains(r.URL.Path, "default.jsp"):
			return "<h3><a>Lista Documenti</a>\n(2)</h3>"
		case strings.Contains(r.URL.Path, "/doc221-") && r.URL.Query().Get("icaDocId") == "1":
			return `<html><body><p>Attuale Storico</p><script>"docno(9594)"</script></body></html>`
		case strings.Contains(r.URL.Path, "/doc221-"):
			return `<html><body><p>Attuale 04 dic 2026 Esitato per Aula Storico 12 nov 2026 Assegnato per esame Commissione SECONDA (n. 1251)</p><script>"docno(9577)"</script></body></html>`
		default:
			return `<html><body><ul id="shortListTable"><li class="intestazione">h</li>` + riga("1", "Documento n. 1") + riga("2", "Legge di stabilità") +
				`</ul><div class="pagination"><span class="pagina_di">Pagina 1 di 1</span></div></body></html>`
		}
	})
	var out bytes.Buffer
	cmd := newNovelDdlIterCmd(&rootFlags{asJSON: true})
	cmd.SetOut(&out)
	cmd.SetErr(&bytes.Buffer{})
	cmd.SetArgs([]string{"18", "1251"})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	var got iterReport
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Titolo != "Legge di stabilità" || len(got.Eventi) != 3 || !strings.Contains(got.Permalink, "9577") || !strings.Contains(got.Note, "scartata") {
		t.Errorf("aperta la scheda sbagliata: %s", out.String())
	}
}

func TestDataPresentazione(t *testing.T) {
	for v, vuole := range map[string]string{"": "", "2026-06-03": "2026-06-03", "3.06.26": "2026-06-03"} {
		if got, err := dataPresentazione(v); err != nil || got != vuole {
			t.Errorf("%q: %q %v, atteso %q", v, got, err, vuole)
		}
	}
	for _, v := range []string{"garbage", "2026-13-45", "2026-02-31", "31.02.26", "2026"} {
		if got, err := dataPresentazione(v); err == nil {
			t.Errorf("%q accettata come %q", v, got)
		}
	}
	if got := ddlIterSearchParams(18, 1145, "2026-06-03")["data"]; got != "260603" {
		t.Errorf("data = %q, attesa 260603", got)
	}
}

func TestControllaData(t *testing.T) {
	ddl := *icaro.BySlug("ddl")
	for _, v := range []string{"", "2026-06-03", "260603", "2026-01-01:2026-06-30", "260101/260630"} {
		if err := controllaData(ddl, v); err != nil {
			t.Errorf("%q rifiutata: %v", v, err)
		}
	}
	for _, v := range []string{"garbage", "2026-02-31", "260231", "2026-01-01:", ":2026-01-01", "2026-01-01:boh"} {
		if controllaData(ddl, v) == nil {
			t.Errorf("%q accettata", v)
		}
	}
}
