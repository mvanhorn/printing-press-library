// Copyright 2026 aborruso. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	icaro "github.com/mvanhorn/printing-press-library/library/other/ars-sicilia/internal/icaroclient"
	"github.com/spf13/cobra"
)

func TestSyncBibliotecaSoloSuRichiesta(t *testing.T) {
	atti := filterArchives(icaro.All, nil)
	if len(atti) != len(icaro.All)-1 {
		t.Errorf("senza filtro: %d archivi, attesi %d", len(atti), len(icaro.All)-1)
	}
	for _, a := range atti {
		if a.Slug == "biblioteca" {
			t.Error("la biblioteca non va scaricata senza chiederla")
		}
	}
	if got := filterArchives(icaro.All, []string{"biblioteca"}); len(got) != 1 {
		t.Errorf("chiesta per nome: %d archivi, atteso 1", len(got))
	}
}

// La biblioteca non ha legislature: --legisl 18 diventava la parola «18».
func TestSyncLegislSoloDoveEsiste(t *testing.T) {
	prima := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = prima })
	for slug, vuole := range map[string]string{"ddl": "18.LEGISL", "biblioteca": "docno(1/9999999)"} {
		var chieste []string
		http.DefaultTransport = portaleFinto(func(r *http.Request) string {
			q, _ := url.QueryUnescape(r.URL.RawQuery)
			chieste = append(chieste, q)
			return "<h3><a>Lista Documenti</a>\n(0)</h3>"
		})
		cmd := &cobra.Command{}
		cmd.SetOut(&strings.Builder{})
		_ = runSyncAll(cmd, &rootFlags{asJSON: true}, filepath.Join(t.TempDir(), "data.db"), 1, []string{slug}, "18", false)
		if tutte := strings.Join(chieste, "\n"); !strings.Contains(tutte, vuole) {
			t.Errorf("%s: %q non contiene %q", slug, tutte, vuole)
		}
	}
}

func TestAvvisoDatiVecchiIgnoraLaBiblioteca(t *testing.T) {
	db := newSyncHintTestStore(t)
	semina := func(slug string, eta time.Duration) {
		if _, err := db.DB().Exec(`INSERT INTO sync_state(resource_type, last_synced_at, total_count) VALUES (?, ?, 1)`,
			slug, time.Now().Add(-eta)); err != nil {
			t.Fatal(err)
		}
	}
	semina("biblioteca", 100*24*time.Hour)
	cmd, errOut := newSyncHintTestCmd()
	if !hintIfStale(cmd, db, "", time.Hour) {
		t.Error("con la sola biblioteca l'avviso serve")
	}
	if !strings.Contains(errOut.String(), "sync --resources biblioteca") {
		t.Errorf("l'avviso deve dare il comando che aggiorna la biblioteca: %q", errOut.String())
	}
	semina("ddl", time.Minute)
	if hintIfStale(cmd, db, "", time.Hour) {
		t.Error("atti freschi: la biblioteca vecchia non deve accendere l'avviso")
	}
}
