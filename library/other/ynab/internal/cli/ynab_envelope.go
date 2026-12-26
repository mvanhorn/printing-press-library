// Copyright 2026 mikesnowbie and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import "encoding/json"

// ynabUnwrapData returns the payload inside YNAB's {"data": {...}} response
// envelope. The generated client already unwraps the envelope for most reads;
// this keeps hand-written commands correct whether or not it did, so a single
// parse path works for both shapes.
func ynabUnwrapData(raw json.RawMessage) json.RawMessage {
	var env map[string]json.RawMessage
	if err := json.Unmarshal(raw, &env); err != nil || len(env) != 1 {
		return raw
	}
	if inner, ok := env["data"]; ok {
		return inner
	}
	return raw
}

// ynabAsEnvelope normalizes a response body to the {"data": ...} shape the
// typed response structs in this package decode, whether or not the client
// already stripped the envelope.
func ynabAsEnvelope(raw json.RawMessage) json.RawMessage {
	out, err := json.Marshal(map[string]json.RawMessage{"data": ynabUnwrapData(raw)})
	if err != nil {
		return raw
	}
	return out
}
