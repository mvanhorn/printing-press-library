package cli

import (
	"net/http"
	"testing"
)

func TestBands(t *testing.T) {
	for label, want := range map[string]int{"Less than 5": 4, "10 to 15": 15, "50+": -1, "": -1, "0": 0} {
		got, ok := upperBound(label)
		if ok != (want >= 0) || ok && got != want {
			t.Errorf("%q: got %d %v", label, got, ok)
		}
	}
}
func TestReadRoutes(t *testing.T) {
	for _, v := range []struct {
		method, path string
		valid        bool
	}{{"GET", "/listings/find?query=wordpress", true}, {"POST", "/listings/find?query=wordpress", false}, {"GET", "/listings/find", false}, {"GET", "/proposal", false}} {
		req, _ := http.NewRequest(v.method, "https://www.upwork.com"+v.path, nil)
		if _, err := browserArgs(req); (err == nil) != v.valid {
			t.Error(v, err)
		}
	}
}
