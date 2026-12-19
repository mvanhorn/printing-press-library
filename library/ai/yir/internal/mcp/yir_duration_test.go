// Copyright 2026 GargantuaX and contributors. Licensed under Apache-2.0. See LICENSE.

package mcp

import "testing"

func TestCoerceMCPVideoDuration(t *testing.T) {
	binding := mcpParamBinding{PublicName: "parameters-duration", WireName: "duration", Location: "body", Format: "int_or_auto"}
	got, err := coerceMCPBodyValue(binding, "5")
	if err != nil || got != 5 {
		t.Fatalf("coerceMCPBodyValue(\"5\") = %#v, %v; want int 5", got, err)
	}
	if got, _ := coerceMCPBodyValue(binding, "auto"); got != "auto" {
		t.Fatalf("coerceMCPBodyValue(\"auto\") = %#v; want \"auto\"", got)
	}
	audio := mcpParamBinding{PublicName: "parameters-duration", WireName: "duration", Location: "body"}
	if got, _ := coerceMCPBodyValue(audio, "5"); got != "5" {
		t.Fatalf("a binding without the format must pass values through; got %#v", got)
	}
}
