package cli

import (
	"bytes"
	"encoding/json"
	"testing"
)

// Il contratto di --dry-run --json: un oggetto con dry_run true e un action
// non vuoto, e nessun lavoro fatto. doctor sotto --dry-run lanciava i
// controlli veri, ricerca dal vivo compresa; feedback list e profile list
// stampavano il loro elenco.
func TestDryRunJSONContratto(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	for _, args := range [][]string{
		{"doctor"},
		{"feedback", "list"},
		{"feedback", "testo di prova"},
		{"feedback", "--stdin"},
		{"profile", "list"},
		{"profile", "delete", "inesistente"},
		{"search", "appalto"},
		{"sync"},
	} {
		var out bytes.Buffer
		root := newRootCmd(&rootFlags{})
		root.SetOut(&out)
		root.SetErr(&bytes.Buffer{})
		// A reader that never ends: a dry run that waited for stdin would
		// hang here instead of returning.
		root.SetIn(bloccante{})
		root.SetArgs(append(args, "--json", "--dry-run"))
		if err := root.Execute(); err != nil {
			t.Errorf("%v: errore %v", args, err)
			continue
		}
		var got map[string]any
		if err := json.Unmarshal(out.Bytes(), &got); err != nil {
			t.Errorf("%v: non e' un oggetto JSON: %q", args, out.String())
			continue
		}
		if got["dry_run"] != true {
			t.Errorf("%v: dry_run = %v", args, got["dry_run"])
		}
		if a, _ := got["action"].(string); a == "" {
			t.Errorf("%v: action vuoto: %q", args, out.String())
		}
	}
}

// bloccante is a stdin that never delivers data nor EOF.
type bloccante struct{}

func (bloccante) Read([]byte) (int, error) { select {} }
