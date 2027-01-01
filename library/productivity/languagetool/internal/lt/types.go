// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package lt

// Language is one entry of GET /languages.
type Language struct {
	Name     string `json:"name"`
	Code     string `json:"code"`
	LongCode string `json:"longCode"`
}

// CheckResponse is the subset of POST /check this CLI relies on.
type CheckResponse struct {
	Language struct {
		Name             string `json:"name"`
		Code             string `json:"code"`
		DetectedLanguage struct {
			Name       string  `json:"name"`
			Code       string  `json:"code"`
			Confidence float64 `json:"confidence"`
		} `json:"detectedLanguage"`
	} `json:"language"`
	Matches []Match `json:"matches"`
}

// Match is one LanguageTool finding. Offset and Length are UTF-16 code
// units relative to the submitted text (Java string indexes).
type Match struct {
	Message      string        `json:"message"`
	ShortMessage string        `json:"shortMessage,omitempty"`
	Replacements []Replacement `json:"replacements"`
	Offset       int           `json:"offset"`
	Length       int           `json:"length"`
	Context      struct {
		Text   string `json:"text"`
		Offset int    `json:"offset"`
		Length int    `json:"length"`
	} `json:"context"`
	Sentence string `json:"sentence"`
	Rule     Rule   `json:"rule"`
}

// Replacement is one suggested fix.
type Replacement struct {
	Value string `json:"value"`
}

// Rule identifies the LanguageTool rule that fired.
type Rule struct {
	ID          string   `json:"id"`
	SubID       string   `json:"subId,omitempty"`
	Description string   `json:"description"`
	IssueType   string   `json:"issueType"`
	Category    Category `json:"category"`
}

// Category groups rules (TYPOS, GRAMMAR, PUNCTUATION, STYLE, ...).
type Category struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Diag is a match placed in a source: file, 1-based line and column, and
// byte span in the original document.
type Diag struct {
	File         string   `json:"file"`
	Line         int      `json:"line"`
	Column       int      `json:"column"`
	ByteOffset   int      `json:"byte_offset"`
	ByteLength   int      `json:"byte_length"`
	MatchedText  string   `json:"matched_text"`
	Message      string   `json:"message"`
	ShortMessage string   `json:"short_message,omitempty"`
	Replacements []string `json:"replacements"`
	Sentence     string   `json:"sentence"`
	Rule         Rule     `json:"rule"`
	Fingerprint  string   `json:"fingerprint"`
}
