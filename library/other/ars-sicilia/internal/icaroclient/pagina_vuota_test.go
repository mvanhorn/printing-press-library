// Copyright 2026 aborruso. Licensed under Apache-2.0. See LICENSE.

package icaroclient

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

// serverPaginaVuota è serverTotale, ma le prime `vuote` letture della pagina
// `quale` tornano l'elenco senza righe né paginazione.
func serverPaginaVuota(t *testing.T, totale int, dichiara bool, quale string, vuote int) *httptest.Server {
	t.Helper()
	var sessioni, pagine int
	vero := serverTotale(t, totale, dichiara, &sessioni, &pagine)
	t.Cleanup(vero.Close)
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/icaro/shortList.jsp" && r.URL.Query().Get("setPage") == quale && vuote > 0 {
			vuote--
			_, _ = w.Write([]byte(`<ul id="shortListTable"><li class="intestazione">h</li></ul>`))
			return
		}
		vero.Config.Handler.ServeHTTP(w, r)
	}))
}

func TestSearch_PaginaVuotaNonEUnAssenza(t *testing.T) {
	casi := []struct {
		nome     string
		totale   int
		dichiara bool
		quale    string
		vuote    int
		righe    int
		errore   bool
	}{
		{"prima pagina vuota una volta", 24, true, "", 1, 24, false},
		{"prima pagina sempre vuota", 24, true, "", 99, 0, true},
		{"seconda pagina vuota una volta", 24, true, "2", 1, 24, false},
		{"seconda pagina sempre vuota", 24, true, "2", 99, 10, true},
		{"totale non dichiarato e nessuna riga", 0, false, "", 0, 0, true},
		{"vuoto vero", 0, true, "", 0, 0, false},
	}
	for _, c := range casi {
		srv := serverPaginaVuota(t, c.totale, c.dichiara, c.quale, c.vuote)
		recs, err := clientDiProva(t, srv.URL).Search(context.Background(), ddlArchive, SearchOptions{
			Params: map[string]string{"legisl": "18"}, MaxPages: 10,
		})
		srv.Close()
		var vuota *EmptyPageError
		if errors.As(err, &vuota) != c.errore || (err != nil) != c.errore || len(recs) != c.righe {
			t.Errorf("%s: %d righe, errore %v", c.nome, len(recs), err)
		}
	}
}
