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
		got := notaOmonimiDdl(tc.recs, tc.aperto, 18, 1, 9)
		if (tc.vuole == "") != (got == "") || !strings.Contains(got, tc.vuole) {
			t.Errorf("%s: %q, atteso %q", tc.nome, got, tc.vuole)
		}
	}
}

// Nello store vince l'ultima riga con lo stesso numero: una scheda vuota che
// segue il ddl lo cancellerebbe. Da sola, invece, resta.
func TestSenzaSegnaposto(t *testing.T) {
	vero, vuoto := rigaDdl("Museo Alessi", "16.06.26"), rigaDdl("Documento n. 2", "16.06.26")
	if got := senzaSegnaposto([]icaro.Record{vero, vuoto}); len(got) != 1 || got[0].Title != vero.Title {
		t.Errorf("atteso il solo ddl vero, ottenuto %v", got)
	}
	if got := senzaSegnaposto([]icaro.Record{vuoto}); len(got) != 1 {
		t.Errorf("una scheda senza alternativa va tenuta, ottenuto %v", got)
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

// La chiave non deve dipendere da quante pagine si scaricano: ogni sequenza di
// sync, lunga o breve e in qualunque ordine, tiene i due atti e non ne scambia
// le chiavi.
func TestChiaveDdlNonDipendeDallePagine(t *testing.T) {
	museo, registro := rigaDdl("Museo Alessi", "16.06.26"), rigaDdl("Registro operatori", "3.06.26")
	vuoto := rigaDdl("Documento n. 1", "16.06.26")
	casi := map[string][][]icaro.Record{
		"completa poi breve":        {{museo, registro}, {museo}},
		"breve poi completa":        {{museo}, {museo, registro}},
		"solo il secondo poi tutto": {{registro}, {museo, registro}, {museo}},
		"scheda vuota prima":        {{vuoto}, {museo, registro}},
		"scheda vuota dopo":         {{museo, registro}, {vuoto}},
	}
	for nome, sync := range casi {
		store := map[string]icaro.Record{}
		salvato := func(id string) (string, string, bool) {
			r, ok := store[id]
			return r.Title, r.Fields["Data"], ok
		}
		chiavi := map[string]string{}
		for _, recs := range sync {
			for _, r := range recs {
				id, salva := chiaveDdl("18-1", r, salvato)
				if !salva {
					continue
				}
				if prima, ok := chiavi[r.Title]; ok && prima != id {
					t.Errorf("%s: «%s» passa da %s a %s", nome, r.Title, prima, id)
				}
				store[id], chiavi[r.Title] = r, id
			}
		}
		titoli := map[string]bool{}
		for _, r := range store {
			titoli[r.Title] = true
		}
		if len(store) != 2 || !titoli[museo.Title] || !titoli[registro.Title] {
			t.Errorf("%s: nello store %v, attesi i due atti", nome, store)
		}
	}
}

// Un titolo corretto dalla fonte, o una versione con un'altra data, è sempre lo
// stesso atto.
func TestChiaveDdlStessoAtto(t *testing.T) {
	salvato := func(id string) (string, string, bool) { return "Museo Alessi", "16.06.26", id == "18-1" }
	for _, r := range []icaro.Record{rigaDdl("Museo Alessi di Enna", "16.06.26"), rigaDdl("MUSEO Alessi.", "20.06.26")} {
		if id, salva := chiaveDdl("18-1", r, salvato); id != "18-1" || !salva {
			t.Errorf("%q %s: %s %v, attesa la stessa chiave", r.Title, r.Fields["Data"], id, salva)
		}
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
