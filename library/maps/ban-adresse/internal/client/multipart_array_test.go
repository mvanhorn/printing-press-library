// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package client

import (
	"bytes"
	"mime"
	"mime/multipart"
	"testing"
)

func TestEncodeMultipartBodyExpandsArrayFields(t *testing.T) {
	body, ct, err := encodeMultipartBody(multipartRequestBody{Fields: map[string]string{"columns": `["adresse","ville"]`, "postcode": "cp"}})
	if err != nil {
		t.Fatal(err)
	}
	_, params, err := mime.ParseMediaType(ct)
	if err != nil {
		t.Fatal(err)
	}
	form, err := multipart.NewReader(bytes.NewReader(body), params["boundary"]).ReadForm(1 << 20)
	if err != nil {
		t.Fatal(err)
	}
	if got := form.Value["columns"]; len(got) != 2 || got[0] != "adresse" || got[1] != "ville" {
		t.Fatalf("columns parts = %v, want [adresse ville]", got)
	}
	if got := form.Value["postcode"]; len(got) != 1 || got[0] != "cp" {
		t.Fatalf("postcode parts = %v", got)
	}
}
