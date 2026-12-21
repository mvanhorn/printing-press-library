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
