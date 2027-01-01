// Copyright 2027 aborruso. Licensed under Apache-2.0. See LICENSE.

package icaroclient

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// paginaErroreScheda è il corpo che il portale dà su interrogazioni 18/1060
// (2027-01-01): 200, senza il blocco `message ko` delle ricerche rifiutate.
const paginaErroreScheda = `<div class="colonna_2 colonna_3">
	<div class="pad_form">
		<div style="margin: 50px 0 40px 0; text-align: center; font-size: 22px;">
			Si è verificato un errore durante l'esecuzione<br/>di un'operazione con il Server
		</div>
	</div>
</div>`

func TestGetDoc_SchedaIlleggibile(t *testing.T) {
	casi := []struct {
		nome, corpo   string
		errore, vuota bool
	}{
		{"pagina d'errore", paginaErroreScheda, true, false},
		{"corpo vuoto", " \n", true, true},
		{"scheda sana", `<div><h3>Titolo</h3><div class="testo_gestionale"><p>N. 1061 - Interventi</p></div></div>`, false, false},
	}
	for _, c := range casi {
		t.Run(c.nome, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write([]byte(c.corpo))
			}))
			defer srv.Close()
			doc, err := clientDiProva(t, srv.URL).GetDoc(context.Background(), ddlArchive, Record{DocID: 1})
			ill := new(UnreadableDocError)
			if errors.As(err, &ill) != c.errore {
				t.Fatalf("err = %v, attesa scheda illeggibile: %v", err, c.errore)
			}
			if c.errore && ill.Vuota != c.vuota {
				t.Errorf("Vuota = %v, atteso %v", ill.Vuota, c.vuota)
			}
			if doc.Fields == nil || doc.URL == "" {
				t.Error("la Doc deve restare usabile: Fields scrivibile e URL presente")
			}
		})
	}
}

// Il portale numera le ricerche della sessione e quella rifiutata conta: dopo un
// periodo spezzato le schede stanno sotto il numero della loro fetta, non sotto
// l'1. Le fette danno gli stessi DocID, quindi l'URL deve distinguerle.
func TestGetDoc_RicercaSpezzataUsaIlSuoNumero(t *testing.T) {
	ricerca := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		switch {
		case strings.HasSuffix(r.URL.Path, "default.jsp"):
			ricerca++
			if ricerca == 1 {
				_, _ = w.Write([]byte(corpoErrore))
				return
			}
			_, _ = fmt.Fprintf(w, "<script>u='?icaQueryId=%d'</script><h3><a>Lista Documenti</a>\n(1)</h3>", ricerca)
		case strings.HasSuffix(r.URL.Path, "shortList.jsp"):
			_, _ = fmt.Fprintf(w, `<ul id="shortListTable"><li class="intestazione">h</li><li href="javascript: showDoc(1)"><div>18</div><div>%d</div><div>1.01.23</div><div><h3>T</h3></div></li></ul>`, ricerca)
		case q.Get("icaQueryId") == "1":
			_, _ = w.Write([]byte(paginaErroreScheda))
		default:
			_, _ = fmt.Fprintf(w, `<div class="blocco"><h3>Numero</h3><div class="testo_gestionale"><p>%s</p></div></div>`, q.Get("icaQueryId"))
		}
	}))
	defer srv.Close()
	c := clientDiProva(t, srv.URL)
	recs, err := c.Search(context.Background(), ddlArchive, SearchOptions{
		Params: map[string]string{"legisl": "18", "data": "230101/240229"}, MaxPages: 1,
	})
	if err != nil || len(recs) != 2 {
		t.Fatalf("recs = %v, err = %v: attese 2 righe da 2 fette", recs, err)
	}
	if recs[0].URL == recs[1].URL {
		t.Errorf("due righe diverse con lo stesso URL: %s", recs[0].URL)
	}
	for _, r := range recs {
		doc, err := c.GetDoc(context.Background(), ddlArchive, r)
		if err != nil || doc.Fields["Numero"] != r.Fields["Numero"] {
			t.Errorf("riga %s: scheda %v, err %v", r.Fields["Numero"], doc.Fields, err)
		}
	}
}
