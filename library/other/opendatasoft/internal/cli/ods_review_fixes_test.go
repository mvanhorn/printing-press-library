// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"testing"
)

func TestWriteExportRawUnwrapsBinaryEnvelope(t *testing.T) {
	payload := []byte("PAR1\x00\x01\xff binary")
	env, _ := json.Marshal(map[string]any{
		"_pp_binary": true, "encoding": "base64", "content_type": "application/octet-stream",
		"data": base64.StdEncoding.EncodeToString(payload),
	})
	var out bytes.Buffer
	if err := writeExportRaw(&out, env); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(out.Bytes(), payload) {
		t.Fatalf("stdout = %q, want raw bytes %q", out.Bytes(), payload)
	}
	out.Reset()
	if err := writeExportRaw(&out, []byte("a;b\n1;2\n")); err != nil || out.String() != "a;b\n1;2\n" {
		t.Fatalf("plain body changed: %q %v", out.String(), err)
	}
}

func TestNearOrderBy(t *testing.T) {
	if got := nearOrderBy("geo_point_2d", "coordinates", "geom'POINT(2 48)'"); got != "distance(`coordinates`, geom'POINT(2 48)')" {
		t.Fatalf("point order_by = %q", got)
	}
	if got := nearOrderBy("geo_shape", "geo_shape", "geom'POINT(2 48)'"); got != "" {
		t.Fatalf("geo_shape must not send distance order_by, got %q", got)
	}
}
