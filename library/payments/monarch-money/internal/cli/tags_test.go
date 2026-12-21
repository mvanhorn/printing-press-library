package cli

import "testing"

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

func TestTagListAtLimit(t *testing.T) {
	tags := make([]any, 1000)
	for i := range tags {
		tags[i] = map[string]any{"name": "Existing"}
	}
	if err := checkTagName(tags[:999], "Travel"); err != nil {
		t.Fatal(err)
	}
	tags[999] = map[string]any{"name": "Travel", "id": "new", "color": "#1348A5"}
	if _, err := verifyCreatedTag(tags, "new", "Travel", "#1348A5"); err != nil {
		t.Fatal(err)
	}
	if err := checkTagName(tags, "Other"); err == nil {
		t.Fatal("allowed creation with a potentially truncated list")
	}
}
