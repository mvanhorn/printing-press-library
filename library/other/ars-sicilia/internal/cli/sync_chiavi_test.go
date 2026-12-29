// Copyright 2026 aborruso. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	icaro "github.com/mvanhorn/printing-press-library/library/other/ars-sicilia/internal/icaroclient"
	"github.com/mvanhorn/printing-press-library/library/other/ars-sicilia/internal/store"
)

// provaSync ripete su uno store vero ciò che fa `sync` con le righe scaricate, e
// torna «titolo|data|excerpt» di ciò che resta.
func provaSync(t *testing.T, slug string, giri [][]icaro.Record) []string {
	t.Helper()
	ctx := context.Background()
	db, err := store.OpenWithContext(ctx, filepath.Join(t.TempDir(), "data.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	arc := *icaro.BySlug(slug)
	for _, recs := range giri {
		chiavi, err := chiaviSync(ctx, db, arc, recs)
		if err != nil {
			t.Fatal(err)
		}
		for i, r := range recs {
			if chiavi[i] == "" {
				continue
			}
			_, flat := flattenRecord(arc, r)
			flat["id"] = chiavi[i]
			data, _ := json.Marshal(flat)
			if err := db.Upsert(slug, chiavi[i], data); err != nil {
				t.Fatal(err)
			}
		}
	}
	righe, err := db.List(slug, 0)
	if err != nil {
		t.Fatal(err)
	}
	out := []string{}
	for _, raw := range righe {
		var m map[string]any
		if err := json.Unmarshal(raw, &m); err != nil {
			t.Fatal(err)
		}
		out = append(out, fmt.Sprintf("%v|%v|%v", m["title"], m["data"], m["excerpt"]))
	}
	sort.Strings(out)
	return out
}

func rigaTesto(titolo, data, excerpt string) icaro.Record {
	r := rigaDdl(titolo, data)
	r.Excerpt = excerpt
	return r
}

func articolo(atto, art, data string) icaro.Record {
	return icaro.Record{Title: "Titolo della legge", Excerpt: "testo di " + art,
		Fields: map[string]string{"Legisl.": "18", "Atto": atto, "Docum.": art, "Data": data}}
}

// Nello store deve restare ogni atto, una volta sola, qualunque sia l'ordine e la
// lunghezza delle sync e qualunque cosa la fonte corregga nel frattempo.
func TestSyncTieneOgniAttoUnaVolta(t *testing.T) {
	museo, registro := rigaDdl("Museo Alessi", "16.06.26"), rigaDdl("Registro operatori", "3.06.26")
	vuoto := rigaDdl("Documento n. 1", "16.06.26")
	nomina := func(citta string) icaro.Record { return rigaTesto("Nomina IACP "+citta, "23 set 2025", "") }
	enna, ragusa, trapani := nomina("Enna"), nomina("Ragusa"), nomina("Trapani")
	uno, due := articolo("L.R. 26", "Art. 1", "7.10.2024"), articolo("L.R. 26", "Art. 2", "7.10.2024")
	dieci, omonima := articolo("L.R. 26", "Art. 10", "7.10.2024"), articolo("L.R. 26", "Art. 1", "10.06.2025")
	corretto := articolo("L.R. 26", "Art. 1", "7.10.2024")
	corretto.Excerpt = "testo corretto"
	type giri = [][]icaro.Record
	casi := []struct {
		nome, slug string
		giri       giri
		righe      int
		contiene   string
	}{
		{"ddl: completa poi breve", "ddl", giri{{museo, registro}, {museo}}, 2, ""},
		{"ddl: breve poi completa", "ddl", giri{{museo}, {museo, registro}}, 2, ""},
		{"ddl: solo il secondo poi tutto", "ddl", giri{{registro}, {museo, registro}, {museo}}, 2, ""},
		{"ddl: scheda vuota prima", "ddl", giri{{vuoto}, {museo, registro}}, 2, "Museo"},
		{"ddl: scheda vuota dopo", "ddl", giri{{museo, registro}, {vuoto}}, 2, "Museo"},
		{"ddl: scheda vuota insieme", "ddl", giri{{museo, vuoto}}, 1, "Museo"},
		{"ddl: scheda vuota da sola", "ddl", giri{{vuoto}}, 1, "Documento"},
		{"ddl: cambia la data del secondo", "ddl", giri{{museo, registro}, {museo, rigaDdl("Registro operatori", "4.06.26")}}, 2, "4.06.26"},
		{"ddl: cambia la data del primo", "ddl", giri{{museo, registro}, {rigaDdl("Museo Alessi", "17.06.26"), registro}}, 2, "17.06.26"},
		{"ddl: cambia il titolo", "ddl", giri{{museo, registro}, {museo, rigaDdl("Registro degli operatori", "3.06.26")}}, 2, "degli"},
		{"ddl: due versioni", "ddl", giri{{museo, rigaDdl("MUSEO Alessi.", "20.06.26")}}, 1, ""},
		{"ddl: atti distinti con la stessa data", "ddl", giri{{museo, rigaDdl("Altro", "16.06.26")}, {museo, rigaDdl("Altro", "16.06.26")}}, 2, ""},
		{"interrogazioni: cambia il titolo", "interrogazioni", giri{{museo}, {rigaDdl("Museo Alessi di Enna", "16.06.26")}}, 1, "di Enna"},
		{"pareri: nomine con numero e data uguali", "pareri", giri{{enna, ragusa, trapani}, {enna, ragusa, trapani}}, 3, ""},
		{"pareri: sync breve", "pareri", giri{{enna, ragusa, trapani}, {enna}}, 3, ""},
		{"pareri: arriva una nomina nuova in testa", "pareri", giri{{enna, ragusa}, {trapani, enna}}, 3, "Ragusa"},
		{"risoluzioni: stesso numero, commissioni diverse", "risoluzioni", giri{{museo, registro}, {registro}, {museo}}, 2, ""},
		{"leggi: articoli e anni diversi", "leggi", giri{{uno, due, dieci, omonima}, {uno, omonima}}, 4, ""},
		{"leggi: cambia il testo di un articolo", "leggi", giri{{uno, due}, {corretto}}, 2, "testo corretto"},
	}
	for _, tc := range casi {
		got := provaSync(t, tc.slug, tc.giri)
		if len(got) != tc.righe || !strings.Contains(strings.Join(got, "\n"), tc.contiene) {
			t.Errorf("%s: nello store %d righe, attese %d (con %q):\n%s", tc.nome, len(got), tc.righe, tc.contiene, strings.Join(got, "\n"))
		}
	}
}

// Uno store della 2026.12.1 tiene di ogni legge l'ultimo articolo, sotto una
// chiave senza anno. Passare alle chiavi nuove non deve costare nessuna riga,
// neanche se la sync che segue è breve e quell'articolo non lo scarica.
func TestMigraChiaviLeggi(t *testing.T) {
	ctx := context.Background()
	db, err := store.OpenWithContext(ctx, filepath.Join(t.TempDir(), "data.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	arc := *icaro.BySlug("leggi")
	salva := func(id string, r icaro.Record) {
		_, flat := flattenRecord(arc, r)
		flat["id"] = id
		data, _ := json.Marshal(flat)
		if err := db.Upsert("leggi", id, data); err != nil {
			t.Fatal(err)
		}
	}
	salva("18-L.R. 26", articolo("L.R. 26", "Art. 19", "7.10.2024"))
	salva("18-L.R. 5", articolo("L.R. 5", "Art. 6", "13.03.2026"))
	for range 2 { // la seconda volta non deve cambiare niente
		if err := migraChiaviLeggi(ctx, db); err != nil {
			t.Fatal(err)
		}
		recs := []icaro.Record{articolo("L.R. 26", "Art. 1", "7.10.2024"), articolo("L.R. 26", "Art. 1", "10.06.2025")}
		chiavi, err := chiaviSync(ctx, db, arc, recs)
		if err != nil {
			t.Fatal(err)
		}
		for i, r := range recs {
			salva(chiavi[i], r)
		}
		for _, id := range []string{"18-L.R. 26-2024-10-07-Art. 19", "18-L.R. 5-2026-03-13-Art. 6", "18-L.R. 26-2024-10-07-Art. 1", "18-L.R. 26-2025-06-10-Art. 1"} {
			if _, err := db.Get("leggi", id); err != nil {
				t.Errorf("manca %s: %v", id, err)
			}
		}
		if righe, _ := db.List("leggi", 0); len(righe) != 4 {
			t.Errorf("nello store %d righe, attese 4", len(righe))
		}
	}
	if trovate, _ := db.Search("testo", 10); len(trovate) != 4 {
		t.Errorf("la ricerca trova %d righe, attese 4", len(trovate))
	}
}
