package cli

import (
	"bytes"
	"encoding/json"
	"reflect"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/marketing/vistasocial/internal/ops"
	"github.com/spf13/cobra"
)

type vistaNoInput struct{ t *testing.T }

func (r vistaNoInput) Read([]byte) (int, error) {
	r.t.Fatal("authentication test read stdin")
	return 0, nil
}

func TestVistaAuthTokenHarnessAndDryRunNeverReadOrSave(t *testing.T) {
	for _, mode := range []string{"PRINTING_PRESS_VERIFY", "PRINTING_PRESS_DOGFOOD", "dry-run"} {
		t.Run(mode, func(t *testing.T) {
			t.Setenv("VISTASOCIAL_HOME", t.TempDir())
			t.Setenv("PRINTING_PRESS_VERIFY", "")
			t.Setenv("PRINTING_PRESS_DOGFOOD", "")
			args := []string{"auth", "set-token", "--json", "--no-learn"}
			if mode == "dry-run" {
				args = append(args, "--dry-run")
			} else {
				t.Setenv(mode, "1")
			}
			root := RootCmd()
			var out bytes.Buffer
			root.SetOut(&out)
			root.SetErr(&out)
			root.SetIn(vistaNoInput{t})
			root.SetArgs(args)
			if err := root.Execute(); err != nil {
				t.Fatal(err)
			}
			var got map[string]any
			if err := json.Unmarshal(out.Bytes(), &got); err != nil {
				t.Fatalf("%v %s", err, out.String())
			}
			if got["dry_run"] != true && got["refused"] != true {
				t.Fatalf("not a dry-run/refusal: %v", got)
			}
		})
	}
}

func TestOpsProfileIDsCanonicalizedBeforeFiltering(t *testing.T) {
	f := opsFlags{window: ops.WindowOptions{Limit: 10, ProfileIDs: []string{"1", " 002 "}}}
	if err := validateOpsInputs(&cobra.Command{Use: "test"}, nil, &rootFlags{}, f); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(f.window.ProfileIDs, []string{"1", "2"}) {
		t.Fatalf("uncanonical IDs: %v", f.window.ProfileIDs)
	}
}
