package cli

import "testing"

func TestNormalizePinInput(t *testing.T) {
	got, err := normalizePinInput("191051209189753405")
	if err != nil || got != "https://www.pinterest.com/pin/191051209189753405/" {
		t.Fatalf("got %q, %v", got, err)
	}
	if _, err = normalizePinInput("https://example.com/x"); err == nil {
		t.Fatal("expected invalid host")
	}
}
