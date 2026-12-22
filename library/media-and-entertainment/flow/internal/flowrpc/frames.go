// Package flowrpc speaks Google Flow's batchexecute wire on flow.google.com.
//
// Flow has no public API. Its web app calls one endpoint,
// /_/AiSandboxAngularFrontend/data/batchexecute, with an rpc id in the query
// string, a form-encoded f.req envelope and the page's `at` token. This
// package encodes those requests, decodes the reply frames and turns the
// positional JSON payloads into named JSON objects the rest of the CLI can
// print, store and query.
package flowrpc

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

// BatchPath is the single endpoint every Flow RPC goes through.
const BatchPath = "/_/AiSandboxAngularFrontend/data/batchexecute"

// Origin is the Flow web app origin.
const Origin = "https://flow.google.com"

// Frame is one decoded reply frame.
type Frame struct {
	RPCID string
	// Payload is the inner JSON (already unwrapped from its string form).
	// Nil when the frame carried an error instead.
	Payload json.RawMessage
	// Code is the RPC status code of an error frame (0 when none).
	Code int
	// NoCode marks an error frame that carried no status code (Code is
	// then the INTERNAL placeholder): Flow said nothing about the outcome.
	NoCode bool
}

// RPCError is an RPC-level refusal inside an HTTP 200 reply.
type RPCError struct {
	RPCID string
	Code  int
	// NoCode is set when the refusal frame had no status code.
	NoCode bool
}

func (e *RPCError) Error() string {
	return fmt.Sprintf("flow rpc %s refused with code %d (%s)", e.RPCID, e.Code, CodeName(e.Code))
}

// CodeName names the google.rpc status codes Flow answers with.
func CodeName(code int) string {
	switch code {
	case 1:
		return "CANCELLED"
	case 3:
		return "INVALID_ARGUMENT"
	case 5:
		return "NOT_FOUND"
	case 7:
		return "PERMISSION_DENIED"
	case 8:
		return "RESOURCE_EXHAUSTED"
	case 9:
		return "FAILED_PRECONDITION"
	case 13:
		return "INTERNAL"
	case 14:
		return "UNAVAILABLE"
	case 16:
		return "UNAUTHENTICATED"
	default:
		return "UNKNOWN"
	}
}

// HTTPStatusForCode maps an RPC status code to the HTTP status the generated
// client classifies into typed exit codes.
func HTTPStatusForCode(code int) int {
	switch code {
	case 3:
		return 400
	case 5:
		return 404
	case 7:
		return 403
	case 8:
		return 429
	case 9:
		return 409
	case 16:
		return 401
	case 14:
		return 503
	default:
		return 502
	}
}

// ParseFrames decodes a batchexecute reply body (the `)]}'` guard followed by
// length-prefixed chunks when rt=c, or one JSON array otherwise).
func ParseFrames(body []byte) ([]Frame, error) {
	text := strings.TrimPrefix(string(body), ")]}'")
	var frames []Frame
	sc := bufio.NewScanner(strings.NewReader(text))
	sc.Buffer(make([]byte, 0, 64*1024), 64*1024*1024)
	for sc.Scan() {
		line := bytes.TrimSpace(sc.Bytes())
		if len(line) == 0 || line[0] != '[' {
			continue // length prefixes and blank separators
		}
		var rows []json.RawMessage
		if err := json.Unmarshal(line, &rows); err != nil {
			continue
		}
		for _, row := range rows {
			if f, ok := decodeRow(row); ok {
				frames = append(frames, f)
			}
		}
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("reading batchexecute reply: %w", err)
	}
	if len(frames) == 0 {
		return nil, fmt.Errorf("batchexecute reply carried no rpc frame")
	}
	return frames, nil
}

func decodeRow(row json.RawMessage) (Frame, bool) {
	var cells []json.RawMessage
	if err := json.Unmarshal(row, &cells); err != nil || len(cells) < 2 {
		return Frame{}, false
	}
	var tag string
	if json.Unmarshal(cells[0], &tag) != nil {
		return Frame{}, false
	}
	switch tag {
	case "wrb.fr":
		var f Frame
		_ = json.Unmarshal(cells[1], &f.RPCID)
		var inner *string
		if len(cells) > 2 {
			_ = json.Unmarshal(cells[2], &inner)
		}
		if inner != nil {
			f.Payload = json.RawMessage(*inner)
			if !json.Valid(f.Payload) {
				return Frame{}, false
			}
			return f, true
		}
		// Error frame: the status sits at [5] as [code, ...] or code.
		f.Code, f.NoCode = 13, true
		if len(cells) > 5 {
			// A null slot decodes as 0; keep INTERNAL so the frame
			// never reads as "no error" (Code 0) with no payload.
			if c, ok := firstInt(cells[5]); ok && c > 0 {
				f.Code, f.NoCode = c, false
			}
		}
		return f, true
	case "er":
		f := Frame{Code: 13, NoCode: true}
		for _, c := range cells[1:] {
			if n, ok := firstInt(c); ok && n > 0 {
				f.Code, f.NoCode = n, false
				break
			}
		}
		return f, true
	}
	return Frame{}, false
}

func firstInt(raw json.RawMessage) (int, bool) {
	var n int
	if json.Unmarshal(raw, &n) == nil {
		return n, true
	}
	var arr []json.RawMessage
	if json.Unmarshal(raw, &arr) == nil && len(arr) > 0 {
		if json.Unmarshal(arr[0], &n) == nil {
			return n, true
		}
	}
	return 0, false
}

// Find returns the payload for rpcid, or an *RPCError when Flow refused it.
func Find(frames []Frame, rpcid string) (json.RawMessage, error) {
	var unnamedErr *Frame
	for i := range frames {
		f := frames[i]
		if f.RPCID == rpcid {
			if f.Payload == nil {
				return nil, &RPCError{RPCID: rpcid, Code: f.Code, NoCode: f.NoCode}
			}
			return f.Payload, nil
		}
		if f.RPCID == "" && f.Payload == nil && unnamedErr == nil {
			unnamedErr = &frames[i]
		}
	}
	if unnamedErr != nil {
		return nil, &RPCError{RPCID: rpcid, Code: unnamedErr.Code, NoCode: unnamedErr.NoCode}
	}
	return nil, fmt.Errorf("batchexecute reply has no frame for %s", rpcid)
}

// EncodeFReq builds the f.req form value for one rpc call.
func EncodeFReq(rpcid string, args any) (string, error) {
	inner := "[]"
	if args != nil {
		b, err := json.Marshal(args)
		if err != nil {
			return "", err
		}
		inner = string(b)
	}
	outer := []any{[]any{[]any{rpcid, inner, nil, "generic"}}}
	b, err := json.Marshal(outer)
	if err != nil {
		return "", err
	}
	return string(b), nil
}
