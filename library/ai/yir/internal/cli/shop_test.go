// Copyright 2026 GargantuaX and contributors. Licensed under Apache-2.0. See LICENSE.
// cli-printing-press: novel-scaffold-test

package cli

import (
	"bytes"
	"strings"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/ai/yir/internal/cliutil/testenv"
)

// TestNovelShopHelpWires smoke-tests that the shop command
// resolves at runtime and renders useful --help output.
func TestNovelShopHelpWires(t *testing.T) {
	testenv.Isolate(t)
	cmd := RootCmd()
	cmd.SetArgs([]string{"shop", "--help"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("shop --help error = %v (novel command not wired correctly?)", err)
	}
	help := out.String()
	for _, want := range []string{"Usage:", "shop"} {
		if !strings.Contains(help, want) {
			t.Fatalf("shop --help missing %q in output:\n%s", want, help)
		}
	}
}

func TestYirRankQuotesOrdersByExpectedAmount(t *testing.T) {
	models := []string{"openai/gpt-image-2", "prodia/flux-fast-schnell", "acme/no-supply", "acme/bad", "alibaba/z-image-turbo"}
	data := []byte(`{"object":"quote_batch","request_id":"req_1","data":[
	 {"index":0,"quote":{"model":"openai/gpt-image-2","supply":{"available":true,"issues":[]},"expected_amount":"0.04","official":{"kind":"fixed","amount":"0.05"},"price_difference_percent":{"min":-20,"max":-20}}},
	 {"index":1,"quote":{"model":"prodia/flux-fast-schnell","supply":{"available":true,"issues":[]},"expected_amount":"0.003","official":{"kind":"unavailable","amount":null,"reason":"official_price_unavailable"}}},
	 {"index":2,"quote":{"model":"acme/no-supply","supply":{"available":false,"issues":["no_matching_supply"]}}},
	 {"index":3,"error":{"code":"YIR_INVALID_REQUEST","message":"bad parameter","retryable":false}},
	 {"index":4,"quote":{"model":"alibaba/z-image-turbo","supply":{"available":true,"issues":[]},"expected_amount":"0.005"}}]}`)
	rows, err := yirRankQuotes(data, models)
	if err != nil {
		t.Fatal(err)
	}
	wantOrder := []string{"prodia/flux-fast-schnell", "alibaba/z-image-turbo", "openai/gpt-image-2", "acme/no-supply", "acme/bad"}
	wantRank := []int{1, 2, 3, 0, 0}
	if len(rows) != len(wantOrder) {
		t.Fatalf("got %d rows, want %d", len(rows), len(wantOrder))
	}
	for i, r := range rows {
		if r.Model != wantOrder[i] || r.Rank != wantRank[i] {
			t.Fatalf("row %d = %s rank %d, want %s rank %d", i, r.Model, r.Rank, wantOrder[i], wantRank[i])
		}
	}
	if rows[2].OfficialAmount != "0.05" || rows[2].PriceDiffPercentMin == nil || *rows[2].PriceDiffPercentMin != -20 {
		t.Fatalf("official comparison not carried: %+v", rows[2])
	}
	if rows[0].OfficialAmount != "" {
		t.Fatalf("unavailable official amount should stay empty, got %q", rows[0].OfficialAmount)
	}
	if rows[4].ErrorCode != "YIR_INVALID_REQUEST" || rows[3].Available {
		t.Fatalf("error and no-supply rows not kept: %+v %+v", rows[3], rows[4])
	}
}

func TestYirRankQuotesEmptyBatch(t *testing.T) {
	rows, err := yirRankQuotes([]byte(`{"object":"quote_batch","data":[],"request_id":"r"}`), nil)
	if err != nil || rows == nil || len(rows) != 0 {
		t.Fatalf("empty batch = %v, %v; want empty non-nil slice", rows, err)
	}
}

func TestYirSplitModelsDedupes(t *testing.T) {
	got := yirSplitModels(" a/b, ,c/d,a/b ")
	if strings.Join(got, "|") != "a/b|c/d" {
		t.Fatalf("got %v", got)
	}
}
