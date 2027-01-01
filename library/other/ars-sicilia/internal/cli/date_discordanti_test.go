// Copyright 2027 aborruso. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"context"
	"net/http"
	"strings"
	"testing"

	icaro "github.com/mvanhorn/printing-press-library/library/other/ars-sicilia/internal/icaroclient"
)

func TestNotaDataDiscordante(t *testing.T) {
	casi := []struct {
		nome, data, iter string
		vuole            bool
	}{
		{"campo sbagliato (18/140)", "23.01.22", "23 gen 2023 Presentazione 14 feb 2023 Trasmissione governo", true},
		{"iter sbagliato (18/813)", "17.01.24", "17 gen 2023 Presentazione 13 feb 2024 Trasmissione", true},
		{"mozione, Deposito", "29.07.24", "29 lug 2023 Deposito", true},
		{"uguali", "6.05.24", "06 mag 2024 Presentazione", false},
		{"due giorni a cavallo d'anno", "31.12.22", "02 gen 2023 Presentazione", false},
		{"iter senza presentazione (ddl)", "13.02.22", "21 feb 2023 Assegnato per esame", false},
	}
	for _, c := range casi {
		got := notaDataDiscordante(map[string]string{"Data": c.data, "Iter Storico": c.iter})
		if (got != "") != c.vuole {
			t.Errorf("%s: %q", c.nome, got)
		}
	}
}

func TestCadeNelPeriodo(t *testing.T) {
	casi := []struct {
		nome, iso, periodo string
		anno               int
		vuole              bool
	}{
		{"giorno giusto", "2022-01-23", "2023-01-23", 2023, true},
		{"anno intero", "2022-01-23", "2023-01-01:2023-12-31", 2023, true},
		{"altro mese", "2022-02-16", "2023-01-01:2023-01-31", 2023, false},
		{"a ridosso di capodanno", "2022-12-31", "2023-01-01:2023-12-31", 2023, false},
		{"registrato già nel periodo", "2024-03-13", "2023-01-01:2024-12-31", 2023, false},
		{"stesso anno", "2023-01-23", "2023-01-23", 2023, false},
	}
	for _, c := range casi {
		lo, hi, ok := estremiData(c.periodo)
		if !ok {
			t.Fatalf("%s: periodo non letto", c.nome)
		}
		if got := cadeNelPeriodo(c.iso, c.anno, lo, hi); got != c.vuole {
			t.Errorf("%s: %v", c.nome, got)
		}
	}
}

func TestDateDiscordantiHint(t *testing.T) {
	prima := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = prima })
	var query string
	http.DefaultTransport = portaleFinto(func(r *http.Request) string {
		if q := r.URL.Query().Get("icaQuery"); q != "" {
			query = q
			return "<h3><a>Lista Documenti</a>\n(1)</h3>"
		}
		return `<ul id="shortListTable"><li class="intestazione">h</li><li href="javascript: showDoc(1)"><div>18</div><div>140</div><div>23.01.22</div><div></div><div><h3>T</h3></div></li></ul>`
	})
	arc := *icaro.BySlug("interrogazioni")
	h := dateDiscordantiHint(context.Background(), arc, map[string]string{"legisl": "18", "data": "2023-01-23"})
	if !strings.Contains(h, "140: 2022-01-23") {
		t.Errorf("hint = %q", h)
	}
	for _, want := range []string{"18.LEGISL", "2023 adj Presentazione", "NOT 230101/231231.DATPRE"} {
		if !strings.Contains(query, want) {
			t.Errorf("manca %q in %q", want, query)
		}
	}
	query = ""
	for _, p := range []map[string]string{{"legisl": "18"}, {"data": "2018-01-01:2023-12-31"}} {
		if h := dateDiscordantiHint(context.Background(), arc, p); h != "" || query != "" {
			t.Errorf("%v: atteso nessun avviso e nessuna richiesta, avuti %q e %q", p, h, query)
		}
	}
}

func TestNotaFirmeProfilo(t *testing.T) {
	if n := notaFirmeProfilo(nil, nil); n != "" {
		t.Errorf("senza nulla da dire: %q", n)
	}
	n := notaFirmeProfilo([]string{"mozioni 45"}, []string{"odg"})
	if !strings.Contains(n, "mozioni 45") || !strings.Contains(n, "odg") {
		t.Errorf("nota = %q", n)
	}
}
