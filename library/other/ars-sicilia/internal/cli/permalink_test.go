// Copyright 2026 aborruso. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	icaro "github.com/mvanhorn/printing-press-library/library/other/ars-sicilia/internal/icaroclient"
)

type portaleFinto func(*http.Request) string

func (f portaleFinto) RoundTrip(r *http.Request) (*http.Response, error) {
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": {"text/html"}},
		Body:       io.NopCloser(strings.NewReader(f(r))),
		Request:    r,
	}, nil
}

// `url` vale solo nella sessione che lo ha prodotto: chi cita la fonte ha
// bisogno del permalink, che `ddl iter` deve dare senza un secondo comando.
func TestDdlIterDaIlPermalink(t *testing.T) {
	prima := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = prima })
	http.DefaultTransport = portaleFinto(func(r *http.Request) string {
		switch {
		case strings.Contains(r.URL.Path, "default.jsp"):
			return "<h3><a>Lista Documenti</a>\n(1)</h3>"
		case strings.Contains(r.URL.Path, "/doc221-"):
			return `<html><body><script>var u = "icaQuery=docno(9479)";</script></body></html>`
		default:
			return `<html><body><ul id="shortListTable"><li class="intestazione">h</li>` +
				`<li href="javascript: showDoc(1)"><div>18</div><div>1153</div><div>16.06.26</div><div><h3>Titolo</h3></div></li>` +
				`</ul><div class="pagination"><span class="pagina_di">Pagina 1 di 1</span></div></body></html>`
		}
	})

	var out bytes.Buffer
	cmd := newNovelDdlIterCmd(&rootFlags{asJSON: true})
	cmd.SetOut(&out)
	cmd.SetArgs([]string{"18", "1153"})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	var got struct {
		Permalink string `json:"permalink"`
	}
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatalf("%v: %s", err, out.String())
	}
	if want := "https://dati.ars.sicilia.it/icaro/default.jsp?icaDB=221&icaQuery=docno%289479%29"; got.Permalink != want {
		t.Errorf("permalink = %q, atteso %q", got.Permalink, want)
	}
}

// La scheda di una legge non porta il `docno`: il permalink è la ricerca per
// legislatura, numero e anno. L'anno viene dalla promulgazione quando manca
// --anno, o il link aprirebbe tutte le leggi con quel numero; se non lo dà
// nemmeno la promulgazione, il permalink non esce.
func TestLeggeCronologiaDaIPermalink(t *testing.T) {
	const link = "https://dati.ars.sicilia.it/icaro/default.jsp?icaDB=201&icaQuery=%282025.LEGANN+E+18.LEGISL+E+26.LEGNUM%29"
	casi := []struct {
		nome, data string
		args       []string
		permalink  string
		eventi     int
	}{
		{"anno dalla promulgazione", "10.06.2025", []string{"18", "26"}, link, 2},
		{"data assente con --anno", "", []string{"18", "26", "--anno", "2025"}, link, 2},
		{"anno sconosciuto", "", []string{"18", "26"}, "", 1},
	}
	for _, tc := range casi {
		t.Run(tc.nome, func(t *testing.T) {
			provaLeggeCronologia(t, tc.data, tc.args, tc.permalink, tc.eventi)
		})
	}
}

func provaLeggeCronologia(t *testing.T, data string, args []string, permalink string, eventi int) {
	t.Helper()
	prima := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = prima })
	riga := func(numero, presentato string) string {
		return `<html><body><ul id="shortListTable"><li class="intestazione">h</li>` +
			`<li href="javascript: showDoc(1)"><div>18</div><div>` + numero + `</div><div>` + presentato + `</div><div><h3>Titolo</h3></div></li>` +
			`</ul><div class="pagination"><span class="pagina_di">Pagina 1 di 1</span></div></body></html>`
	}
	archivio := ""
	http.DefaultTransport = portaleFinto(func(r *http.Request) string {
		switch {
		case strings.Contains(r.URL.Path, "default.jsp"):
			archivio = r.URL.Query().Get("icaDB")
			return "<h3><a>Lista Documenti</a>\n(1)</h3>"
		case strings.Contains(r.URL.Path, "/doc221-"):
			return `<html><body><script>var u = "icaQuery=docno(9191)";</script></body></html>`
		case archivio == "201":
			return `<html><body><ul id="shortListTable"><li class="intestazione">h</li>` +
				`<li href="javascript: showDoc(1)"><div>18</div><div>L.R. 26</div><div>Art. 1</div><div>` + data + `</div><div><h3>Titolo</h3></div></li>` +
				`</ul><div class="pagination"><span class="pagina_di">Pagina 1 di 1</span></div></body></html>`
		default:
			return riga("933", "20.02.25")
		}
	})

	var out bytes.Buffer
	cmd := newNovelLeggeCronologiaCmd(&rootFlags{asJSON: true})
	cmd.SetOut(&out)
	cmd.SetArgs(args)
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	var got iterReport
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatalf("%v: %s", err, out.String())
	}
	if got.Permalink != permalink {
		t.Errorf("permalink = %q, atteso %q", got.Permalink, permalink)
	}
	for _, e := range got.Eventi {
		vuole := e.Fase == "ddl_originario"
		if (e.Permalink != "") != vuole || (vuole && !strings.HasSuffix(e.Permalink, "docno%289191%29")) {
			t.Errorf("evento %s: permalink = %q", e.Fase, e.Permalink)
		}
	}
	if len(got.Eventi) != eventi {
		t.Errorf("eventi = %d, attesi %d: %s", len(got.Eventi), eventi, out.String())
	}
}

func TestPermalinkRiga(t *testing.T) {
	const base = "https://dati.ars.sicilia.it/icaro/default.jsp?"
	casi := []struct {
		nome, archivio string
		campi          map[string]string
		vuole          string
	}{
		{"ddl", "ddl", map[string]string{"Legisl.": "18", "Numero": "1153"}, base + "icaDB=221&icaQuery=%2818.LEGISL+E+1153.NUMDDL%29"},
		{"ddl con data", "ddl", map[string]string{"Legisl.": "18", "Numero": "1145", "Data": "3.06.26"}, base + "icaDB=221&icaQuery=%28260603.DATPRE+E+18.LEGISL+E+1145.NUMDDL%29"},
		{"parere", "pareri", map[string]string{"Legisl.": "18", "Numero": "176"}, base + "icaDB=226&icaQuery=%2818.LEGISL+E+176.NUMISC%29"},
		{"legge con anno", "leggi", map[string]string{"Legisl.": "18", "Atto": "L.R. 26", "Data": "10.06.2025"}, base + "icaDB=201&icaQuery=%282025.LEGANN+E+18.LEGISL+E+26.LEGNUM%29"},
		{"legge senza data", "leggi", map[string]string{"Legisl.": "18", "Atto": "L.R. 26"}, ""},
		{"risoluzione con data", "risoluzioni", map[string]string{"Legisl.": "18", "Numero": "1", "Data": "02.04.25"}, base + "icaDB=238&icaQuery=%28250402.DATPRE+E+18.LEGISL+E+1.NUMORD%29"},
		{"risoluzione senza data", "risoluzioni", map[string]string{"Legisl.": "18", "Numero": "1"}, ""},
		{"senza numero", "ddl", map[string]string{"Legisl.": "18"}, ""},
		{"backend /bd/", "resoconti", map[string]string{"Legisl.": "18", "Numero": "268"}, ""},
		{"biblioteca", "biblioteca", map[string]string{"Autore": "Sciascia"}, ""},
	}
	for _, tc := range casi {
		if got := permalinkRiga(*icaro.BySlug(tc.archivio), icaro.Record{Fields: tc.campi}); got != tc.vuole {
			t.Errorf("%s: %q, atteso %q", tc.nome, got, tc.vuole)
		}
	}
}
