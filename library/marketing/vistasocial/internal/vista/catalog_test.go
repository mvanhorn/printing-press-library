package vista

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestCatalogContainsAllOfficialOperations(t *testing.T) {
	if len(Operations()) != 93 {
		t.Fatalf("got %d operations, want93", len(Operations()))
	}
	for _, name := range []string{"me", "whoami", "/v2/me", "profiles.search", "profilesSearch", "findProfiles"} {
		if _, ok := Lookup(name); !ok {
			t.Errorf("Lookup(%q) not found", name)
		}
	}
	if _, ok := Lookup("made-up"); ok {
		t.Fatal("unknown operation unexpectedly resolved")
	}
	op, _ := Lookup("me")
	if !op.ReadOnly || op.Tool != "whoami" {
		t.Fatalf("incorrect me mapping: %+v", op)
	}
	op, _ = Lookup("postsSave")
	if op.ReadOnly || op.Tool != "createOrUpdatePost" {
		t.Fatalf("incorrect write mapping: %+v", op)
	}
	for _, name := range []string{"profilesSearch", "reportsProfileMetrics"} {
		op, _ := Lookup(name)
		if _, ok := op.Schema["properties"].(map[string]any); !ok {
			t.Errorf("%s Schema.properties not resolved", name)
		}
	}
}

func TestValidateInputUsesOfficialFields(t *testing.T) {
	tests := []struct {
		name, input string
		valid       bool
		want        string
	}{
		{"me", `{}`, true, ""},
		{"me", `{"made_up":true}`, false, "not a supported"},
		{"inboxActions", `{"action":"reply","message":"A reply","inbox_id":"message1","conversation_id":"thread1"}`, true, ""},
		{"inboxActions", `{"action":"unknown"}`, false, "enum"},
		{"inboxActions", `{"message":"missing action"}`, false, "required"},
		{"inboxSearch", `{"profile_id":[123],"has_replies":false}`, true, ""},
		{"inboxSearch", `{"profile_id":[123],"has_replies":"false"}`, false, "boolean"},
		{"inboxSearch", `{"profile_id":[123],"limit":100}`, false, "at most"},
	}
	for _, tt := range tests {
		t.Run(tt.name+tt.input, func(t *testing.T) {
			op, ok := Lookup(tt.name)
			if !ok {
				t.Fatal("operation missing")
			}
			var in map[string]any
			if err := json.Unmarshal([]byte(tt.input), &in); err != nil {
				t.Fatal(err)
			}
			err := ValidateInput(op, in)
			if (err == nil) != tt.valid {
				t.Fatalf("ValidateInput =%v, want valid=%v", err, tt.valid)
			}
			if err != nil && !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error %q missing %q", err, tt.want)
			}
		})
	}
}

func TestValidateToolInputNestedSchema(t *testing.T) {
	var schema map[string]any
	_ = json.Unmarshal([]byte(`{"type":"object","required":["items"],"properties":{"items":{"type":"array","items":{"type":"object","required":["id"],"properties":{"id":{"type":"integer"}},"additionalProperties":false}}},"additionalProperties":false}`), &schema)
	for _, tt := range []struct {
		input string
		valid bool
	}{{`{"items":[{"id":2}]}`, true}, {`{"items":[{"id":2.5}]}`, false}, {`{"items":[{}]}`, false}, {`{"items":[{"id":2,"extra":1}]}`, false}} {
		var in map[string]any
		_ = json.Unmarshal([]byte(tt.input), &in)
		err := ValidateToolInput(schema, in)
		if (err == nil) != tt.valid {
			t.Errorf("%s=>%v,valid=%v", tt.input, err, tt.valid)
		}
	}
}

func TestValidateNumericGoValuesAndJSONNumbersExactly(t *testing.T) {
	op, _ := Lookup("inboxSearch")
	for _, in := range []map[string]any{
		{"profile_id": []int{123}, "limit": 20, "skip": 20},
		{"profile_id": []any{json.Number("123")}, "limit": json.Number("20"), "skip": int64(40)},
	} {
		if err := ValidateInput(op, in); err != nil {
			t.Fatalf("valid numeric input rejected: %v", err)
		}
	}
	schema := map[string]any{"type": "object", "properties": map[string]any{"n": map[string]any{"type": "integer"}}}
	for _, tc := range []struct {
		n     json.Number
		valid bool
	}{{"9007199254740993", true}, {"9007199254740993.1", false}, {"1e3", true}} {
		err := ValidateToolInput(schema, map[string]any{"n": tc.n})
		if (err == nil) != tc.valid {
			t.Errorf("n=%s error=%v valid=%v", tc.n, err, tc.valid)
		}
	}
}
