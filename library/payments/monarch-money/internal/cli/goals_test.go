package cli

import (
	"strings"
	"testing"
)

func TestPayloadErrorsObject(t *testing.T) {
	got := payloadErrors(map[string]any{"message": "nope", "fieldErrors": nil})
	if got != "nope" {
		t.Fatalf("got %q", got)
	}
}

func TestTransactionLinkGoal(t *testing.T) {
	linked := map[string]any{"getTransaction": map[string]any{"id": "123", "savingsGoalEvent": map[string]any{"goal": map[string]any{"id": "g1", "name": "G"}}}}
	unlinked := map[string]any{"getTransaction": map[string]any{"id": "123", "savingsGoalEvent": nil}}
	cases := map[string]struct {
		args     []string
		readBack map[string]any
		wantErr  string
		wantGoal any
		sent     bool
	}{
		"needs goal or unlink":  {args: nil, wantErr: "exactly one"},
		"not both":              {args: []string{"--goal-id", "g1", "--unlink"}, wantErr: "exactly one"},
		"dry-run sends nothing": {args: []string{"--goal-id", "g1"}},
		"link":                  {args: []string{"--goal-id", "g1", "--yes"}, readBack: linked, wantGoal: "g1", sent: true},
		"link json":             {args: []string{"--goal-id", "g1", "--yes", "--json"}, readBack: linked, wantGoal: "g1", sent: true},
		"link not saved":        {args: []string{"--goal-id", "g1", "--yes"}, readBack: unlinked, wantErr: "Monarch shows", wantGoal: "g1", sent: true},
		"unlink sends null":     {args: []string{"--unlink", "--yes"}, readBack: unlinked, wantGoal: nil, sent: true},
		"unlink not saved":      {args: []string{"--unlink", "--yes"}, readBack: linked, wantErr: "still shows", wantGoal: nil, sent: true},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			calls := fakeMonarchData(t, map[string]map[string]any{
				"Common_LinkTransactionToGoal": {"linkTransactionToGoal": map[string]any{}},
				"GetTransactionDrawer":         tc.readBack,
			})
			cmd := newTransactionLinkGoalCmd()
			cmd.SilenceUsage, cmd.SilenceErrors = true, true
			err := runCmd(t, cmd, append([]string{"123"}, tc.args...)...)
			if tc.wantErr == "" && err != nil || tc.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tc.wantErr)) {
				t.Fatalf("want error %q, got %v", tc.wantErr, err)
			}
			if !tc.sent {
				if len(*calls) != 0 {
					t.Fatalf("sent %v", ops(*calls))
				}
				return
			}
			if ops(*calls) != "Common_LinkTransactionToGoal,GetTransactionDrawer" {
				t.Fatalf("requests %v", ops(*calls))
			}
			got := (*calls)[0].input
			if v, ok := got["goalId"]; !ok || v != tc.wantGoal || got["transactionId"] != "123" {
				t.Fatalf("bad input %v", got)
			}
		})
	}
}
