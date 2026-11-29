package cli

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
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
	cases := map[string]struct {
		args     []string
		wantErr  string
		wantGoal any
		sent     bool
	}{
		"needs goal or unlink":  {args: nil, wantErr: "exactly one"},
		"not both":              {args: []string{"--goal-id", "g1", "--unlink"}, wantErr: "exactly one"},
		"dry-run sends nothing": {args: []string{"--goal-id", "g1"}},
		"link":                  {args: []string{"--goal-id", "g1", "--yes"}, wantGoal: "g1", sent: true},
		"unlink sends null":     {args: []string{"--unlink", "--yes"}, wantGoal: nil, sent: true},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			var got map[string]any
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var req struct {
					Variables map[string]any `json:"variables"`
				}
				_ = json.NewDecoder(r.Body).Decode(&req)
				got = asMap(req.Variables["input"])
				_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"linkTransactionToGoal": map[string]any{"goalEvent": map[string]any{"goal": map[string]any{"name": "G"}}}}})
			}))
			defer srv.Close()
			old := graphqlURL
			graphqlURL = srv.URL
			defer func() { graphqlURL = old }()
			t.Setenv("MONARCH_TOKEN", "test")

			cmd := newTransactionLinkGoalCmd()
			cmd.SetArgs(append([]string{"123"}, tc.args...))
			cmd.SilenceUsage, cmd.SilenceErrors = true, true
			err := cmd.Execute()
			if tc.wantErr == "" && err != nil || tc.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tc.wantErr)) {
				t.Fatalf("want error %q, got %v", tc.wantErr, err)
			}
			if (got != nil) != tc.sent {
				t.Fatalf("sent=%v, want %v", got != nil, tc.sent)
			}
			if tc.sent {
				if v, ok := got["goalId"]; !ok || v != tc.wantGoal || got["transactionId"] != "123" {
					t.Fatalf("bad input %v", got)
				}
			}
		})
	}
}
