package cli

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"testing"
	"time"

	"github.com/mvanhorn/printing-press-library/library/food-and-dining/mealie/internal/kitchen"
)

func TestPruneBackupsKeepsNewestByTimestamp(t *testing.T) {
	dir := t.TempDir()
	newest := "mealie_v3.33.0_2026.03.01.00.00.00.zip"
	names := []string{
		newest,
		"mealie_v3.9.0_2025.01.01.00.00.00.zip",
		"mealie_v3.33.0_2026.02.01.00.00.00.zip",
		"other.zip",
		"mealie_pre-migration.zip",
	}
	for _, name := range names {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	pruned, err := pruneBackups(dir, newest, 2)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(pruned, []string{"mealie_v3.9.0_2025.01.01.00.00.00.zip"}) {
		t.Errorf("pruned = %v", pruned)
	}
	left, err := filepath.Glob(filepath.Join(dir, "*"))
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(left)
	if len(left) != 4 {
		t.Errorf("left = %v", left)
	}
	if kept, err := pruneBackups(dir, newest, 0); err != nil || len(kept) != 0 {
		t.Errorf("keep 0 must prune nothing: %v %v", kept, err)
	}
}

func TestParseKeepsRecordedQuantityAndUnit(t *testing.T) {
	recorded := kitchen.Ingredient{Quantity: 2, Unit: &kitchen.Unit{Name: "cup"}, Note: "flour, sifted", Display: "2 cups flour, sifted"}
	if got := parserText(recorded, recorded.Note); got != "2 cups flour, sifted" {
		t.Errorf("parserText = %q", got)
	}
	if got := parserText(kitchen.Ingredient{Display: "salt"}, "salt"); got != "salt" {
		t.Errorf("parserText plain = %q", got)
	}
	kept := keepRecorded(kitchen.Ingredient{Food: &kitchen.Food{Name: "flour"}}, recorded)
	if kept.Quantity != 2 || kept.Unit == nil || kept.Unit.Name != "cup" {
		t.Errorf("keepRecorded lost data: %+v", kept)
	}
}

func TestListFiltersAreSentAsSeparateValues(t *testing.T) {
	var received url.Values
	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, request *http.Request) {
		received = request.URL.Query()
	}))
	defer server.Close()
	var joined string
	flag := listFlag(&joined)
	for _, value := range []string{"a,b", "c"} {
		if err := flag.Set(value); err != nil {
			t.Fatal(err)
		}
	}
	caller := &http.Client{Transport: listQueryTransport{next: http.DefaultTransport}}
	response, err := caller.Get(server.URL + "/api/recipes/suggestions?foods=" + url.QueryEscape(joined) + "&search=x,y")
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if !reflect.DeepEqual(received["foods"], []string{"a", "b", "c"}) || received.Get("search") != "x,y" {
		t.Errorf("query = %v", received)
	}
}

func TestStoreScopeDiffersPerServer(t *testing.T) {
	scope := func(baseURL string) string {
		setDefaultDBScopeIdentity("same-token", "", baseURL)
		hash, _, _ := currentDefaultDBScope()
		return hash
	}
	t.Cleanup(func() { setDefaultDBScopeIdentity("", "", "") })
	if scope("https://a.example.com") == scope("https://b.example.com") {
		t.Error("two servers with one token must not share a store")
	}
	if scope("https://a.example.com") != scope("https://a.example.com/") {
		t.Error("a trailing slash must not change the store")
	}
}

func TestIsLater(t *testing.T) {
	when := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	for recorded, want := range map[string]bool{"": true, "2026-02-01T00:00:00Z": true, "2026-04-01T00:00:00+00:00": false, "2026-04-01T00:00:00": false} {
		if got := isLater(when, recorded); got != want {
			t.Errorf("isLater(%q) = %v", recorded, got)
		}
	}
}

func TestMatchShoppingItems(t *testing.T) {
	items := []kitchen.ShoppingItem{
		{ID: "1", Note: "milk"},
		{ID: "2", Note: "Milk"},
		{ID: "3", Note: "oat milk"},
	}
	cases := []struct {
		name    string
		queries []string
		want    []int
		wantErr bool
	}{
		{name: "same name matches all copies", queries: []string{"milk"}, want: []int{0, 1}},
		{name: "partial on one item", queries: []string{"oat"}, want: []int{2}},
		{name: "different names are ambiguous", queries: []string{"il"}, wantErr: true},
		{name: "unknown", queries: []string{"eggs"}, wantErr: true},
	}
	for _, tc := range cases {
		got, err := matchShoppingItems(tc.queries, items)
		if (err != nil) != tc.wantErr {
			t.Errorf("%s: error = %v", tc.name, err)
		}
		if !tc.wantErr && !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestMergeCommandUsesResourceFlags(t *testing.T) {
	members := []kitchen.DuplicateMember{{ID: "keep"}, {ID: "drop"}}
	cases := map[string]string{
		"foods":   "mealie-pp-cli foods merge --from-food drop --to-food keep",
		"units":   "mealie-pp-cli units merge --from-unit drop --to-unit keep",
		"tags":    "mealie-pp-cli tags merge --from-id drop --to-id keep",
		"recipes": "",
	}
	for kind, want := range cases {
		if got := mergeCommand(kind, members); got != want {
			t.Errorf("%s: got %q, want %q", kind, got, want)
		}
	}
}
