package flowrpc

import (
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"testing"
)

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// chunked builds an rt=c reply: the guard, then length-prefixed rows.
func chunked(t *testing.T, rows ...[]any) []byte {
	t.Helper()
	var b strings.Builder
	b.WriteString(")]}'\n\n")
	for _, r := range rows {
		line := mustJSON(t, r)
		b.WriteString(strconv.Itoa(len(line)) + "\n" + line + "\n")
	}
	return []byte(b.String())
}

func TestParseFramesChunkedPayload(t *testing.T) {
	payload := mustJSON(t, []any{100, nil, 5, nil, nil, nil, []any{1766400000, 0}})
	body := chunked(t,
		[]any{[]any{"wrb.fr", "nzlxg", payload, nil, nil, nil, "generic"}, []any{"di", 42}, []any{"af.httprm", 42, "-123", 7}},
		[]any{[]any{"e", 4, nil, nil, 123}},
	)
	frames, err := ParseFrames(body)
	if err != nil {
		t.Fatal(err)
	}
	if len(frames) != 1 || frames[0].RPCID != "nzlxg" || frames[0].Code != 0 {
		t.Fatalf("frames = %+v", frames)
	}
	if string(frames[0].Payload) != payload {
		t.Fatalf("payload = %s, want %s", frames[0].Payload, payload)
	}
	got, err := Find(frames, "nzlxg")
	if err != nil || string(got) != payload {
		t.Fatalf("Find = %s, %v", got, err)
	}
}

func TestParseFramesSingleArrayWithoutChunks(t *testing.T) {
	body := []byte(")]}'\n" + `[["wrb.fr","HTrJv","[[]]",null,null,null,"generic"]]`)
	frames, err := ParseFrames(body)
	if err != nil || len(frames) != 1 || string(frames[0].Payload) != "[[]]" {
		t.Fatalf("frames = %+v, err %v", frames, err)
	}
}

func TestParseFramesErrorFrames(t *testing.T) {
	cases := []struct {
		name string
		row  []any
		rpc  string
		code int
	}{
		{"code array at [5]", []any{"wrb.fr", "as29s", nil, nil, nil, []any{8}, "generic"}, "as29s", 8},
		{"bare code at [5]", []any{"wrb.fr", "ngNC2", nil, nil, nil, 5, "generic"}, "ngNC2", 5},
		{"no code defaults to INTERNAL", []any{"wrb.fr", "UpteDb", nil}, "UpteDb", 13},
		{"null code at [5] defaults to INTERNAL", []any{"wrb.fr", "UpteDb", nil, nil, nil, nil, "generic"}, "UpteDb", 13},
		{"er frame", []any{"er", nil, nil, nil, nil, nil, 16}, "", 16},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			frames, err := ParseFrames(chunked(t, []any{c.row}))
			if err != nil {
				t.Fatal(err)
			}
			if len(frames) != 1 || frames[0].Payload != nil || frames[0].Code != c.code || frames[0].RPCID != c.rpc {
				t.Fatalf("frames = %+v", frames)
			}
			want := c.rpc
			if want == "" {
				want = "nzlxg" // an unnamed error answers for any rpc
			}
			_, err = Find(frames, want)
			var re *RPCError
			if !errors.As(err, &re) || re.Code != c.code || re.RPCID != want {
				t.Fatalf("Find err = %v", err)
			}
		})
	}
}

func TestParseFramesRejectsEmptyAndInvalid(t *testing.T) {
	if _, err := ParseFrames([]byte(")]}'\n\n12\n[[\"di\",42]]\n")); err == nil {
		t.Fatal("a reply with no rpc frame must be an error")
	}
	// A payload string that is not JSON is dropped, leaving no frame.
	if _, err := ParseFrames(chunked(t, []any{[]any{"wrb.fr", "nzlxg", "{not json", nil}})); err == nil {
		t.Fatal("invalid payload must not become a frame")
	}
}

func TestFindMissingRPC(t *testing.T) {
	frames := []Frame{{RPCID: "nzlxg", Payload: json.RawMessage(`[1]`)}}
	_, err := Find(frames, "as29s")
	var re *RPCError
	if err == nil || errors.As(err, &re) {
		t.Fatalf("missing frame should be a plain error, got %v", err)
	}
}

func TestEncodeFReqRoundTrip(t *testing.T) {
	args := []any{"projects/*", 21, nil, nil, nil, nil, []any{1}}
	s, err := EncodeFReq("UpteDb", args)
	if err != nil {
		t.Fatal(err)
	}
	var outer [][][]any
	if err := json.Unmarshal([]byte(s), &outer); err != nil {
		t.Fatalf("f.req is not [[[...]]]: %v %s", err, s)
	}
	call := outer[0][0]
	if call[0] != "UpteDb" || call[2] != nil || call[3] != "generic" {
		t.Fatalf("call = %v", call)
	}
	inner, ok := call[1].(string)
	if !ok || inner != mustJSON(t, args) {
		t.Fatalf("inner = %v, want %s", call[1], mustJSON(t, args))
	}
	s, _ = EncodeFReq("nzlxg", nil)
	if s != `[[["nzlxg","[]",null,"generic"]]]` {
		t.Fatalf("nil args = %s", s)
	}
}

func TestCodeMapping(t *testing.T) {
	for code, status := range map[int]int{3: 400, 5: 404, 7: 403, 8: 429, 9: 409, 16: 401, 14: 503, 13: 502, 99: 502} {
		if got := HTTPStatusForCode(code); got != status {
			t.Errorf("HTTPStatusForCode(%d) = %d, want %d", code, got, status)
		}
	}
	if CodeName(8) != "RESOURCE_EXHAUSTED" || CodeName(42) != "UNKNOWN" {
		t.Fatal("CodeName")
	}
	if !strings.Contains((&RPCError{RPCID: "x", Code: 8}).Error(), "RESOURCE_EXHAUSTED") {
		t.Fatal("RPCError message")
	}
}
