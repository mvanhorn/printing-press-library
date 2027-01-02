// Copyright 2027 aborruso. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	icaro "github.com/mvanhorn/printing-press-library/library/other/ars-sicilia/internal/icaroclient"
	"github.com/mvanhorn/printing-press-library/library/other/ars-sicilia/internal/store"
	"github.com/spf13/cobra"
)

const erroreScheda = `<div class="pad_form"><div>Si è verificato un errore durante l'esecuzione<br/>di un'operazione con il Server</div></div>`

func bloccoScheda(campi ...string) string {
	var b strings.Builder
	for i := 0; i < len(campi); i += 2 {
		fmt.Fprintf(&b, `<div class="blocco"><h3>%s</h3><div class="testo_gestionale"><p>%s</p></div></div>`, campi[i], campi[i+1])
	}
	return b.String()
}

// clientSchede serve schede[icaDocId-1].
func clientSchede(t *testing.T, schede ...string) (*icaro.Client, []icaro.Record) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var id int
		_, _ = fmt.Sscan(r.URL.Query().Get("icaDocId"), &id)
		_, _ = w.Write([]byte(schede[id-1]))
	}))
	t.Cleanup(srv.Close)
	c, err := icaro.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	c.BaseURL = srv.URL
	var recs []icaro.Record
	for i := range schede {
		recs = append(recs, icaro.Record{DocID: i + 1, URL: fmt.Sprint(i + 1), Title: "Atto", Fields: map[string]string{"Numero": fmt.Sprint(i + 1)}})
	}
	return c, recs
}

func TestFirmatariByDoc_SchedeNonLetteEFirmeAssenti(t *testing.T) {
	c, recs := clientSchede(t,
		erroreScheda,
		bloccoScheda("Firmatari", "Di Mauro Giovanni (Misto). • Rizzotto Antonino (Misto)."),
		bloccoScheda("Firmatari", "De Luca Cateno (Misto). • Rizzotto Antonino (Misto)."),
	)
	firm, nonLetti, senzaFirma := firmatariByDoc(context.Background(), c, *icaro.BySlug("mozioni"), recs, "De Luca Cateno")
	if len(firm) != 2 || !reflect.DeepEqual(numeriCitati(nonLetti, false), []string{"1"}) || !reflect.DeepEqual(numeriCitati(senzaFirma, false), []string{"2"}) {
		t.Errorf("firm=%v nonLetti=%v senzaFirma=%v, attesi 2 righe, [1], [2]", firm, nonLetti, senzaFirma)
	}
}

func TestFirmaAssente(t *testing.T) {
	casi := []struct {
		nome, firmatari, iniziativa, cercato string
		vuole                                bool
	}{
		{"firma decaduta", "Di Mauro Giovanni (Misto).", "", "De Luca Cateno", true},
		{"omonimo di cognome", "De Luca Antonino (M5S).", "", "De Luca Cateno", true},
		{"solo cognome", "De Luca Antonino (M5S).", "", "De Luca", false},
		{"apostrofo", "D Agostino Nicola (FI).", "", "D'Agostino", false},
		{"accento", "Rossi Nicolò (FI).", "", "Rossi Nicolo", false},
		{"iniziativa, non nome", "Schifani Renato (Presidente Regione).", "Governativa", "Governativa", false},
		{"radice con jolly", "Cracolici Antonino (PD).", "", "Cracol$", false},
		{"desinenza con jolly", "Cracolici Antonino (PD).", "", "%colici", false},
		{"due nomi con operatore", "Cracolici Antonino (PD).", "", "Cracolici O Catanzaro", false},
		{"operatore in parentesi", "Cracolici Antonino (PD).", "", "(Cracolici not Catanzaro)", false},
		{"elenco troncato dal portale", "Di Mauro Giovanni (Misto). • Galluzzo Giuseppe (Fratelli d'It", "", "De Luca Cateno", false},
		{"nessun nome cercato", "Di Mauro Giovanni (Misto).", "", "", false},
	}
	for _, c := range casi {
		doc := icaro.Doc{Fields: map[string]string{"Firmatari": c.firmatari, "Iniziativa": c.iniziativa}}
		if got := firmaAssente(doc, docFirmatari(doc), c.cercato); got != c.vuole {
			t.Errorf("%s: firmaAssente = %v, atteso %v", c.nome, got, c.vuole)
		}
	}
}

func TestFirmatariHint(t *testing.T) {
	if h := firmatariHint(nil, nil, "X"); h != "" {
		t.Errorf("senza nulla da dire: %q", h)
	}
	h := firmatariHint([]string{"1060"}, []string{"45"}, "De Luca Cateno")
	for _, want := range []string{"1060", "45", "De Luca Cateno"} {
		if !strings.Contains(h, want) {
			t.Errorf("manca %q in %q", want, h)
		}
	}
}

func TestApriDdl_SchedeInErrore(t *testing.T) {
	senzaIter := bloccoScheda("Titolo", "Atto")
	conIter := bloccoScheda("Titolo", "Atto", "Iter", "Attuale 01 apr 2026 Assegnato per esame Commissione SECONDA Storico")
	casi := []struct {
		nome     string
		schede   []string
		aperto   int
		nonLette []int
		errore   bool
		avviso   bool
	}{
		{"una sola, in errore", []string{erroreScheda}, 0, []int{0}, true, false},
		{"prima in errore, seconda con iter", []string{erroreScheda, conIter}, 1, []int{0}, false, true},
		{"prima in errore, seconda senza iter", []string{erroreScheda, senzaIter}, 1, []int{0}, false, true},
		{"prima senza iter, seconda in errore", []string{senzaIter, erroreScheda}, 0, []int{1}, false, true},
		{"prima con iter: la seconda non si apre", []string{conIter, erroreScheda}, 0, nil, false, false},
	}
	for _, tc := range casi {
		t.Run(tc.nome, func(t *testing.T) {
			c, recs := clientSchede(t, tc.schede...)
			_, aperto, nonLette, err := apriDdl(context.Background(), c, *icaro.BySlug("ddl"), recs)
			if aperto != tc.aperto || !reflect.DeepEqual(nonLette, tc.nonLette) || (err != nil) != tc.errore {
				t.Errorf("aperto=%d nonLette=%v err=%v", aperto, nonLette, err)
			}
			if got := nonLetteHint(nonLette, aperto) != ""; got != tc.avviso {
				t.Errorf("avviso = %v, atteso %v", got, tc.avviso)
			}
			// Una scheda non aperta non si può dire «senza iter, scartata».
			if nota := notaOmonimiDdl(recs, aperto, nonLette, 18, 1, 0); tc.avviso && strings.Contains(nota, "scartata") {
				t.Errorf("nota = %q", nota)
			}
		})
	}
}

func TestNotaSenzaScheda(t *testing.T) {
	nota := notaSenzaScheda(&icaro.UnreadableDocError{}, "La Vardera Ismaele (Sud chiama Nord)")
	if !strings.Contains(nota, "scheda non letta") || !strings.Contains(nota, "La Vardera Ismaele") {
		t.Errorf("nota = %q", nota)
	}
}

// portaleSenzaScheda trova l'atto nell'elenco e fallisce su ogni scheda, come il
// portale su 18/1025 e 18/1060.
func portaleSenzaScheda(t *testing.T, riga string) {
	t.Helper()
	prima := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = prima })
	http.DefaultTransport = portaleFinto(func(r *http.Request) string {
		switch {
		case strings.Contains(r.URL.Path, "default.jsp"):
			return "<h3><a>Lista Documenti</a>\n(1)</h3>"
		case strings.Contains(r.URL.Path, "/doc"):
			return erroreScheda
		case r.URL.Path == "/icaro/shortList.jsp":
			return `<ul id="shortListTable"><li class="intestazione">h</li><li href="javascript: showDoc(1)">` + riga + `</li></ul>`
		}
		return ""
	})
}

func eseguiJSON(t *testing.T, cmd *cobra.Command, args ...string) map[string]any {
	t.Helper()
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&bytes.Buffer{})
	cmd.SetArgs(args)
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	got := map[string]any{}
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatalf("%v: %s", err, out.String())
	}
	return got
}

func TestGetSenzaScheda(t *testing.T) {
	portaleSenzaScheda(t, `<div>18</div><div>1060</div><div>6.05.24</div><div></div><div><h3>N. 1060 - Interventi</h3><p>La Vardera Ismaele (Sud chiama Nord)</p></div>`)
	got := eseguiJSON(t, newInterrogazioniGetCmd(&rootFlags{asJSON: true}), "18", "1060")
	if nota, _ := got["nota"].(string); !strings.Contains(nota, "scheda non letta") {
		t.Errorf("nota = %q", nota)
	}
	if got["body"] != "" || got["titolo"] != "N. 1060 - Interventi" || got["data"] != "6.05.24" {
		t.Errorf("attesi body vuoto e dati dell'elenco: %v", got)
	}
}

func TestIterSenzaSchedaNonConsigliaDiRiprovare(t *testing.T) {
	portaleSenzaScheda(t, `<div>18</div><div>1153</div><div>16.06.26</div><div><h3>Titolo</h3></div>`)
	iter := eseguiJSON(t, newNovelDdlIterCmd(&rootFlags{asJSON: true}), "18", "1153")
	legge := eseguiJSON(t, newNovelLeggeCronologiaCmd(&rootFlags{asJSON: true}), "18", "26", "--anno", "2025")
	for nome, got := range map[string]map[string]any{"ddl iter": iter, "legge cronologia": legge} {
		note, _ := got["note"].(string)
		if !strings.Contains(note, "pagina d'errore") || strings.Contains(note, "Riprova") {
			t.Errorf("%s: note = %q", nome, note)
		}
	}
}

func TestSyncDeepSenzaSchedaNonSvuotaIlRecord(t *testing.T) {
	riga := `<div>18</div><div>1153</div><div>16.06.26</div><div><h3>Titolo</h3></div>`
	dbPath := filepath.Join(t.TempDir(), "data.db")
	sync := func() {
		cmd := &cobra.Command{}
		cmd.SetContext(context.Background())
		cmd.SetOut(&strings.Builder{})
		if err := runSyncAll(cmd, &rootFlags{asJSON: true}, dbPath, 1, []string{"ddl"}, "18", true); err != nil {
			t.Fatal(err)
		}
	}
	portaleSenzaScheda(t, riga)
	rotto := http.DefaultTransport
	http.DefaultTransport = portaleFinto(func(r *http.Request) string {
		if strings.Contains(r.URL.Path, "/doc") {
			return bloccoScheda("Firmatari", "De Luca Cateno (Misto).")
		}
		resp, _ := rotto.RoundTrip(r)
		var b bytes.Buffer
		_, _ = b.ReadFrom(resp.Body)
		return b.String()
	})
	sync()
	http.DefaultTransport = rotto
	sync()
	db, err := store.OpenWithContext(context.Background(), dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var data string
	if err := db.DB().QueryRow(`SELECT data FROM resources WHERE resource_type='ddl'`).Scan(&data); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(data, "De Luca Cateno") {
		t.Errorf("la scheda in errore ha cancellato i firmatari già scaricati: %s", data)
	}
}
