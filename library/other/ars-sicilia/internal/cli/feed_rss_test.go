// Copyright 2026 aborruso. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"testing"

	icaro "github.com/mvanhorn/printing-press-library/library/other/ars-sicilia/internal/icaroclient"
)

func TestFeedRSS(t *testing.T) {
	const url = "https://ars-iter-rss.andy-pr.workers.dev/ddl/18/1251/rss"
	uno := []icaro.Record{rigaDdl("Legge di stabilità", "12.11.26")}
	aperto := []iterEvent{{Titolo: "Assegnato per esame Commissione SECONDA"}}
	casi := []struct {
		nome   string
		legisl int
		data   string
		recs   []icaro.Record
		evs    []iterEvent
		want   string
	}{
		{"in corso", 18, "", uno, aperto, url},
		{"appena presentato, senza passaggi", 18, "", uno, nil, url},
		{"scheda vuota accanto", 18, "", append([]icaro.Record{rigaDdl("Documento n. 1", "")}, uno...), aperto, url},
		{"versioni dello stesso ddl", 18, "", append([]icaro.Record{rigaDdl("LEGGE di  stabilità.", "1.11.26")}, uno...), aperto, url},
		{"atti distinti", 18, "", append([]icaro.Record{rigaDdl("Museo Alessi", "16.06.26")}, uno...), aperto, ""},
		{"scelto con --data", 18, "2026-11-12", uno, aperto, ""},
		{"concluso", 18, "", uno, append([]iterEvent{{Titolo: "Concluso"}}, aperto...), ""},
		{"legislatura passata", 17, "", uno, aperto, ""},
	}
	for _, c := range casi {
		if got := feedRSS(c.legisl, 1251, c.data, c.recs, c.evs); got != c.want {
			t.Errorf("%s: %q, atteso %q", c.nome, got, c.want)
		}
	}
}
