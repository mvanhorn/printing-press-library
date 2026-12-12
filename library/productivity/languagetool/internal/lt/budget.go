// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package lt

import "math"

// Free-tier limits documented at https://dev.languagetool.org/public-http-api.
const (
	FreeTierRequestsPerMinute = 20
	FreeTierBytesPerMinute    = 75000
)

// BudgetFile is the per-file plan.
type BudgetFile struct {
	File     string `json:"file"`
	Bytes    int    `json:"bytes"`
	Requests int    `json:"requests"`
}

// Budget is the request plan for a batch under a rate limit.
type Budget struct {
	Files             []BudgetFile `json:"files"`
	TotalBytes        int          `json:"total_bytes"`
	CheckedBytes      int          `json:"checked_bytes"`
	TotalRequests     int          `json:"total_requests"`
	MaxRequestBytes   int          `json:"max_request_bytes"`
	RequestsPerMinute float64      `json:"requests_per_minute"`
	BytesPerMinute    int          `json:"bytes_per_minute"`
	MinMinutes        float64      `json:"min_minutes"`
	Bottleneck        string       `json:"bottleneck"`
	OverFreeTier      bool         `json:"over_free_tier_minute"`
	Advice            string       `json:"advice"`
}

// PlanFile computes requests and form-encoded request bytes for one document
// using the default /check form fields (language=auto), matching what Client
// charges against ByteWindow.
func PlanFile(file, doc string, markdown bool, maxBytes int) (BudgetFile, int) {
	return PlanFileWithParams(file, doc, markdown, maxBytes, CheckParams{})
}

// PlanFileWithParams computes requests and form-encoded request bytes for one
// document using the supplied /check parameters.
func PlanFileWithParams(file, doc string, markdown bool, maxBytes int, p CheckParams) (BudgetFile, int) {
	segs := PlainSegments(doc)
	if markdown {
		segs = MarkdownSegments(doc)
	}
	bf := BudgetFile{File: file, Bytes: len(doc)}
	checked := 0
	for _, ch := range ChunkSegments(segs, maxBytes) {
		if !ch.HasText() {
			continue
		}
		bf.Requests++
		checked += ch.EncodedBytes(p)
	}
	return bf, checked
}

// Summarize fills totals and the minimum wall time under the given limits.
func Summarize(files []BudgetFile, checked, maxBytes int, rpm float64, bpm int) Budget {
	b := Budget{Files: files, MaxRequestBytes: maxBytes, RequestsPerMinute: rpm, BytesPerMinute: bpm, CheckedBytes: checked}
	if b.Files == nil {
		b.Files = []BudgetFile{}
	}
	for _, f := range files {
		b.TotalBytes += f.Bytes
		b.TotalRequests += f.Requests
	}
	byReq, byBytes := 0.0, 0.0
	if rpm > 0 {
		byReq = float64(b.TotalRequests) / rpm
	}
	if bpm > 0 {
		byBytes = float64(checked) / float64(bpm)
	}
	b.MinMinutes = math.Round(math.Max(byReq, byBytes)*100) / 100
	switch {
	case b.TotalRequests == 0:
		b.Bottleneck = "none"
	case byReq >= byBytes:
		b.Bottleneck = "requests_per_minute"
	default:
		b.Bottleneck = "bytes_per_minute"
	}
	b.OverFreeTier = float64(b.TotalRequests) > float64(FreeTierRequestsPerMinute) || checked > FreeTierBytesPerMinute
	switch {
	case b.TotalRequests == 0:
		b.Advice = "nothing to check"
	case b.MinMinutes > 5:
		b.Advice = "large batch: point LANGUAGETOOL_BASE_URL at a self-hosted LanguageTool server instead of the public API"
	case b.OverFreeTier:
		b.Advice = "fits the free tier only with pacing; check will pace requests automatically"
	default:
		b.Advice = "fits within one minute of the free tier"
	}
	return b
}
