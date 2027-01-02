// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package client

import (
	"encoding/json"
	"testing"
)

func TestDatagetterChunks(t *testing.T) {
	p := map[string]string{"product": "water_level", "begin_date": "20240101", "end_date": "20240301"}
	chunks, err := datagetterChunks(p)
	if err != nil {
		t.Fatal(err)
	}
	if len(chunks) != 2 || chunks[0]["begin_date"] != "20240101 00:00" || chunks[0]["end_date"] != "20240131 23:59" || chunks[1]["end_date"] != "20240301 23:59" {
		t.Fatalf("unexpected chunks %+v", chunks)
	}
	short, _ := datagetterChunks(map[string]string{"product": "predictions", "interval": "hilo", "begin_date": "20240101", "end_date": "20301231"})
	if len(short) != 1 {
		t.Fatalf("hilo predictions within 10 years must not split, got %d", len(short))
	}
	if _, err := datagetterChunks(map[string]string{"product": "water_level", "begin_date": "20240301", "end_date": "20240101"}); err == nil {
		t.Fatal("reversed range must error")
	}
}

func TestDatagetterMergeAndError(t *testing.T) {
	m := &datagetterMerge{}
	_ = m.add(json.RawMessage(`{"metadata":{"id":"1"},"data":[{"t":"a"}]}`))
	_ = m.add(json.RawMessage(`{"metadata":{"id":"1"},"data":[{"t":"b"}]}`))
	out, err := m.result()
	if err != nil {
		t.Fatal(err)
	}
	var env struct {
		Data []map[string]string `json:"data"`
	}
	_ = json.Unmarshal(out, &env)
	if len(env.Data) != 2 {
		t.Fatalf("want 2 merged rows, got %s", out)
	}
	if DatagetterError([]byte(`{"error":{"message":" No data was found "}}`)) != "No data was found" {
		t.Fatal("error envelope not detected")
	}
	if DatagetterError([]byte(`{"data":[]}`)) != "" {
		t.Fatal("false error detection")
	}
}

func TestDatagetterNotFoundWordings(t *testing.T) {
	cases := map[string]bool{
		"No data was found. This product may not be offered at this station at the requested time.": true,
		"No Predictions data was found. Please make sure the Datum input is valid.":                 true,
		"9999999 is not a valid station":                 true,
		"There is no MLLW for the station: 9999999":      true,
		"Wrong Begin Date: The Begin Date is not valid.": false,
	}
	for msg, want := range cases {
		if got := datagetterAPIError(map[string]string{"product": "x"}, msg).StatusCode == 404; got != want {
			t.Errorf("%q: not-found=%v, want %v", msg, got, want)
		}
	}
	if datagetterNoData("there is no mllw for the station: 1") {
		t.Error("missing datum must not be treated as a skippable gap")
	}
}
