package vista

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"

	"github.com/mvanhorn/printing-press-library/library/marketing/vistasocial/internal/cliutil"
)

// RequestGuard applies API2 input validation to REST as well as OAuth and is
// the final no-write boundary for verification, dogfood and raw MCP handlers.
// It wraps the caller's transport; no credentials or global transport change.
type RequestGuard struct {
	Base http.RoundTripper
}

func (g *RequestGuard) RoundTrip(req *http.Request) (*http.Response, error) {
	op, known := Lookup(req.URL.Path)
	if cliutil.IsAnyHarness() && ((known && !op.ReadOnly) || (!known && req.Method != http.MethodGet && req.Method != http.MethodHead && req.Method != http.MethodOptions)) {
		return nil, fmt.Errorf("write execution is disabled under verification and dogfood harnesses")
	}
	if known {
		if req.Method != http.MethodPost {
			return nil, fmt.Errorf("Vista Social operation %s requires POST", op.OperationID)
		}
		input := map[string]any{}
		if req.Body != nil {
			body, err := io.ReadAll(io.LimitReader(req.Body, (4<<20)+1))
			if err != nil {
				return nil, err
			}
			if len(body) > 4<<20 {
				return nil, fmt.Errorf("request body exceeds 4 MiB")
			}
			_ = req.Body.Close()
			req.Body = io.NopCloser(bytes.NewReader(body))
			if len(bytes.TrimSpace(body)) > 0 {
				dec := json.NewDecoder(bytes.NewReader(body))
				dec.UseNumber()
				if !json.Valid(body) {
					return nil, fmt.Errorf("invalid API JSON body")
				}
				if err := dec.Decode(&input); err != nil {
					return nil, fmt.Errorf("invalid API JSON body: %w", err)
				}
			}
		}
		if err := ValidateInput(op, input); err != nil {
			return nil, err
		}
	}
	base := g.Base
	if base == nil {
		base = http.DefaultTransport
	}
	return base.RoundTrip(req)
}
