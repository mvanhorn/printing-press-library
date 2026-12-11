// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package nlm

import (
	"regexp"
	"strings"
)

var shapeRules = []struct {
	re     *regexp.Regexp
	tables []string
}{
	{regexp.MustCompile(`^(?i)HP:\d{7}$`), []string{"hpo"}},
	{regexp.MustCompile(`^(?i)rs\d+$`), []string{"snps"}},
	{regexp.MustCompile(`^\d{1,7}-\d$`), []string{"loinc"}},
	{regexp.MustCompile(`^\d{10}$`), []string{"npi-idv", "npi-org"}},
	{regexp.MustCompile(`^(?i)[A-V]\d{4}$`), []string{"hcpcs"}},
	{regexp.MustCompile(`^(?i)[A-TV-Z]\d{2}(\.?[0-9A-Z]{1,4})?$`), []string{"icd10cm", "icd11"}},
	{regexp.MustCompile(`^(?i)[0-9][A-Z][0-9A-Z]{2}(\.[0-9A-Z]{1,4})?$`), []string{"icd11"}},
	{regexp.MustCompile(`^(?i)[1-9][A-Z]\d{2}(\.\w+)?$`), []string{"icd11"}},
	// ICD-9-CM diagnosis codes: numeric codes have three digits before the
	// dot (250.00, undotted 25000); V-codes have two (V09.2, undotted V092).
	{regexp.MustCompile(`^\d{3}(\.\d{1,2})?$`), []string{"icd9cm-dx"}},
	{regexp.MustCompile(`^\d{4,5}$`), []string{"icd9cm-dx"}},
	{regexp.MustCompile(`^(?i)V\d{2}(\.?\d{1,2})?$`), []string{"icd9cm-dx"}},
	{regexp.MustCompile(`^(?i)E[89]\d{2}(\.?\d)?$`), []string{"icd9cm-dx"}},
	{regexp.MustCompile(`^\d{2}(\.\d{1,2})?$`), []string{"icd9cm-sg"}},
	{regexp.MustCompile(`^\d{3,4}$`), []string{"icd9cm-sg"}},
	{regexp.MustCompile(`^(?i)HGNC:\d+$`), []string{"genes"}},
	{regexp.MustCompile(`^(?i)[A-Z0-9]+\*\d+`), []string{"star-alleles"}},
	{regexp.MustCompile(`^(?i)N[MRPC]_\d+(\.\d+)?$`), []string{"refseqs"}},
}

// CandidateTables returns the tables a bare code could belong to, in
// priority order, based on its shape. An empty result means the shape is
// unrecognized.
func CandidateTables(code string) []string {
	code = strings.TrimSpace(code)
	seen := map[string]bool{}
	var out []string
	for _, r := range shapeRules {
		if r.re.MatchString(code) {
			for _, t := range r.tables {
				if !seen[t] {
					seen[t] = true
					out = append(out, t)
				}
			}
		}
	}
	return out
}

// CodeVariants returns the forms of a code to try for an exact match:
// the code as given, upper-cased, and for ICD-style codes the dotted or
// undotted variant ("E119" <-> "E11.9").
func CodeVariants(table, code string) []string {
	code = strings.TrimSpace(code)
	seen := map[string]bool{}
	var out []string
	add := func(s string) {
		if s != "" && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	add(code)
	up := strings.ToUpper(code)
	if table != "ucum" {
		add(up)
	}
	switch table {
	case "icd10cm":
		if !strings.Contains(up, ".") && len(up) > 3 {
			add(up[:3] + "." + up[3:])
		}
	case "icd9cm-dx":
		if !strings.Contains(up, ".") && len(up) > 3 {
			cut := 3
			if strings.HasPrefix(up, "E") {
				cut = 4
			}
			if len(up) > cut {
				add(up[:cut] + "." + up[cut:])
			}
		}
	case "icd9cm-sg":
		if !strings.Contains(up, ".") && len(up) > 2 {
			add(up[:2] + "." + up[2:])
		}
	}
	return out
}

// ExactQuery builds an Elasticsearch query-string clause that matches field
// exactly, escaping reserved characters.
func ExactQuery(field, value string) string {
	return field + `:"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(value) + `"`
}

// SameCode reports whether item's code (or its exact-match field) equals
// value. UCUM codes are case-sensitive; other code systems are not.
func SameCode(t Table, it Item, field, value string) bool {
	cands := []string{it.Code(), it.DisplayCode()}
	if v, ok := it[FieldKey(field)].(string); ok {
		cands = append(cands, v)
	}
	for _, c := range cands {
		c = strings.TrimSpace(c)
		if t.Command == "ucum" {
			if c == value {
				return true
			}
		} else if strings.EqualFold(c, value) {
			return true
		}
	}
	return false
}

// ExactField returns the field to match codes against for a table. Some
// tables store the dotted form in a separate field.
func ExactField(t Table) string {
	switch t.Command {
	case "icd9cm-dx", "icd9cm-sg":
		return "code_dotted"
	}
	return t.CodeField
}
