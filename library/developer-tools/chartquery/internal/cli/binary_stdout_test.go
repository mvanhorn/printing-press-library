// Copyright 2026 Josselin and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"strings"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/developer-tools/chartquery/internal/client"
)

var pngMagic = []byte("\x89PNG\r\n\x1a\n")

// `> chart.png` must save the image, not the client's base64 JSON envelope.
func TestBinaryCommandsWriteRawBytesToRedirectedStdout(t *testing.T) {
	cases := map[string][]string{
		"chart render": {"chart", "render", "cq-abc", "--format", "png"},
		"chart create": {"chart", "create", "--type", "bar", "--data-labels", "Jan,Feb", "--data-datasets", `[{"label":"S","data":[1,2]}]`, "--format", "png"},
		"qrcode":       {"qrcode", "--data", "https://example.com", "--format", "png"},
	}
	for name, args := range cases {
		t.Run(name, func(t *testing.T) {
			setupCQ(t)
			out, stderr, err := runCQ(t, args...)
			if err != nil {
				t.Fatalf("%v: %v\nstderr: %s", args, err, stderr)
			}
			if !bytes.HasPrefix([]byte(out), pngMagic) {
				t.Fatalf("stdout is not PNG bytes: %q", truncate(out, 120))
			}
			if strings.Contains(out, "_pp_binary") {
				t.Fatalf("stdout still carries the JSON envelope: %q", truncate(out, 120))
			}
		})
	}
}

func TestWriteBinaryStdoutKeepsEnvelopeForCapturedSinks(t *testing.T) {
	envelope := []byte(`{"_pp_binary":true,"content_type":"image/png","encoding":"base64","bytes":3,"data":"YWJj"}`)
	if raw, _, ok := client.UnwrapBinaryResponse(envelope); !ok || string(raw) != "abc" {
		t.Fatalf("test envelope does not decode: %q %v", raw, ok)
	}
	var plain bytes.Buffer
	if err := writeBinaryStdout(&plain, envelope); err != nil || plain.String() != "abc" {
		t.Fatalf("plain writer = %q (%v), want raw bytes", plain.String(), err)
	}
	var primary, captured bytes.Buffer
	if err := writeBinaryStdout(&mirrorWriter{primary: &primary, copy: &captured}, envelope); err != nil {
		t.Fatal(err)
	}
	if primary.String() != "abc" || captured.String() != string(envelope) {
		t.Fatalf("mirror primary=%q captured=%q", primary.String(), captured.String())
	}
	var notBinary bytes.Buffer
	if err := writeBinaryStdout(&notBinary, []byte("<svg/>")); err != nil || notBinary.String() != "<svg/>" {
		t.Fatalf("non-envelope body = %q (%v), want unchanged", notBinary.String(), err)
	}
}
