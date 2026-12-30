package cli

import (
	"testing"

	icaro "github.com/mvanhorn/printing-press-library/library/other/ars-sicilia/internal/icaroclient"
)

// Senza il filtro sul supporto il comando restituiva tutto il catalogo, libri
// compresi: stessi risultati di `biblioteca cerca`.
func TestSoloMultimediali(t *testing.T) {
	arc := *icaro.BySlug("biblioteca")
	const filtro = "(CD O DVD O VIDEO O FLOPPY O AUDIO).SEGNAT"
	for _, c := range []struct {
		nome, raw, want string
		params          map[string]string
	}{
		{"nessun criterio", "", "(" + filtro + ")", map[string]string{}},
		{"titolo", "", "(" + filtro + " E mafia.TITOLO)", map[string]string{"titolo": "mafia"}},
		{"escludi", "", "((" + filtro + ")) NOT (cinema)", map[string]string{"escludi": "cinema"}},
		{"espressione grezza", "mafia.TITOLO", "(mafia.TITOLO) E (" + filtro + ")", map[string]string{}},
	} {
		params, raw := soloMultimediali(c.params, c.raw)
		if got := icaro.BuildQuery(arc, normalizeParams(arc, params), raw); got != c.want {
			t.Errorf("%s: %q, want %q", c.nome, got, c.want)
		}
	}
}
