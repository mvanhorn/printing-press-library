package cli

import (
	"reflect"
	"strings"
	"testing"
)

func TestCheckTagName(t *testing.T) {
	tags := []any{map[string]any{"name": "Travel"}}
	if err := checkTagName(tags, "travel"); err == nil {
		t.Fatal("accepted duplicate with different capitalization")
	}
	if err := checkTagName(tags, "Travel expenses"); err != nil {
		t.Fatal(err)
	}
}

func TestVerifyCreatedTag(t *testing.T) {
	tags := []any{
		map[string]any{"id": "1", "name": "Travel", "color": "#1348A5"},
		map[string]any{"id": "2", "name": "Work", "color": "#1348A5"},
	}
	tag, err := verifyCreatedTag(tags, "2", "Work", "#1348a5")
	if err != nil || tag["id"] != "2" {
		t.Fatalf("got %v, %v", tag, err)
	}
	for _, tc := range []struct{ id, name, color string }{
		{"3", "Work", "#1348A5"},
		{"2", "Travel", "#1348A5"},
		{"2", "Work", "#FFFFFF"},
	} {
		if _, err := verifyCreatedTag(tags, tc.id, tc.name, tc.color); err == nil {
			t.Errorf("verified mismatched tag %+v", tc)
		}
	}
}

func TestTagsCreate(t *testing.T) {
	const list = "GetHouseholdTransactionTags"
	const create = "Common_CreateTransactionTag"
	const write = list + "," + create
	const verify = write + "," + list
	full := make([]any, 1000)
	for i := range full {
		full[i] = map[string]any{"name": "Existing"}
	}
	existing := full[:999:999]
	saved := append(existing, map[string]any{"id": "new", "name": "Travel", "color": "#19D2A5"})
	created := map[string]any{"tag": map[string]any{"id": "new"}}
	for _, tc := range []struct {
		name             string
		preview          bool
		before           []any
		result           map[string]any
		after            []any
		wantOps, wantErr string
	}{
		{"preview", true, existing, nil, nil, list, ""},
		{"verify tag 1000", false, existing, created, saved, verify, ""},
		{"full list", false, full, nil, nil, list, "truncated"},
		{"rejected", false, existing, map[string]any{"errors": map[string]any{"message": "Invalid color"}}, nil, write, "Invalid color"},
		{"missing ID", false, existing, map[string]any{"tag": map[string]any{}}, nil, write, "creation unconfirmed"},
		{"missing saved tag", false, existing, created, existing, verify, "could not verify tag new"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := fakeMonarchSeq(t, map[string][]map[string]any{
				list:   {{"householdTransactionTags": tc.before}, {"householdTransactionTags": tc.after}},
				create: {{"createTransactionTag": tc.result}},
			})
			args := []string{"create", "--name", "Travel", "--color", "#19D2A5"}
			if !tc.preview {
				args = append(args, "--yes")
			}
			err := runCmd(t, newTagsCmd(), args...)
			if got := ops(*calls); got != tc.wantOps {
				t.Fatalf("operations %q, want %q", got, tc.wantOps)
			}
			if tc.wantErr == "" && err != nil || tc.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tc.wantErr)) {
				t.Fatalf("got %v, want error %q", err, tc.wantErr)
			}
			if tc.wantOps != list {
				want := map[string]any{"name": "Travel", "color": "#19D2A5"}
				if got := (*calls)[1].input; !reflect.DeepEqual(got, want) {
					t.Errorf("tag input %v, want %v", got, want)
				}
			}
		})
	}
}
