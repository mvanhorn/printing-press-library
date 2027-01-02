// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"encoding/base64"
	"fmt"
	"io"
	"unicode/utf8"

	"github.com/spf13/cobra"
)

// exportJSONEnvelope is the structured form of an export download. Text
// formats (csv, json, geojson, xml, rdf, ...) are returned inline in body;
// binary formats (xlsx, parquet, zip) are returned as base64.
type exportJSONEnvelope struct {
	ContentType string `json:"content_type,omitempty"`
	Bytes       int    `json:"bytes"`
	Body        string `json:"body,omitempty"`
	BodyBase64  string `json:"body_base64,omitempty"`
}

// printExportAsJSON renders a downloaded export under --json/--agent/--compact
// as an envelope instead of refusing. --csv and --plain cannot describe a file
// payload, so they still fail with a usage error.
func printExportAsJSON(cmd *cobra.Command, flags *rootFlags, data []byte) error {
	if flags.csv || flags.plain {
		return usageErr(fmt.Errorf("export downloads cannot be rendered as --csv or --plain; redirect stdout or use --deliver file:<path>"))
	}
	raw, contentType := binaryDeliverPayload(data)
	env := exportJSONEnvelope{ContentType: contentType, Bytes: len(raw)}
	if utf8.Valid(raw) {
		env.Body = string(raw)
	} else {
		env.BodyBase64 = base64.StdEncoding.EncodeToString(raw)
	}
	return printJSONFiltered(cmd.OutOrStdout(), env, flags)
}

// writeExportRaw writes the downloaded file bytes to w, unwrapping the
// client's binary envelope so `> out.parquet` produces a readable file.
func writeExportRaw(w io.Writer, data []byte) error {
	raw, _ := binaryDeliverPayload(data)
	_, err := w.Write(raw)
	return err
}
