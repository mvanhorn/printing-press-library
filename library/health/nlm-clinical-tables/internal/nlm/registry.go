// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

// Package nlm holds the Clinical Table Search Service table registry and the
// mapping from the service's positional array responses to named records.
package nlm

import (
	"sort"
	"strings"
)

// Table describes one Clinical Table Search Service table.
type Table struct {
	// Command is the CLI command name for the table.
	Command string `json:"command"`
	// Name is the API table name used in /api/<name>/<version>/search.
	Name string `json:"name"`
	// Version is the API version segment (v3 or v4).
	Version string `json:"version"`
	// Title is the human name of the code system or dataset.
	Title string `json:"title"`
	// CodeField is the field returned as the item code (the cf default).
	CodeField string `json:"code_field"`
	// Display lists the default display fields (df) the CLI requests.
	Display []string `json:"display_fields"`
	// Search lists the default searched fields (sf).
	Search []string `json:"search_fields"`
	// Extra lists useful extra fields (ef) the table supports.
	Extra []string `json:"extra_fields,omitempty"`
	// NameField is the display field that best reads as the item's name.
	NameField string `json:"name_field"`
	// Doc is the per-table documentation page.
	Doc string `json:"doc"`
}

// SearchPath returns the API search path for the table.
func (t Table) SearchPath() string {
	return "/api/" + t.Name + "/" + t.Version + "/search"
}

func tbl(cmd, name, ver, title, code, nameField string, display, search, extra []string) Table {
	return Table{Command: cmd, Name: name, Version: ver, Title: title, CodeField: code, NameField: nameField,
		Display: display, Search: search, Extra: extra,
		Doc: "https://clinicaltables.nlm.nih.gov/apidoc/" + name + "/" + ver + "/doc.html"}
}

func f(s ...string) []string { return s }

var tables = []Table{
	tbl("icd10cm", "icd10cm", "v3", "ICD-10-CM diagnosis codes", "code", "name", f("code", "name"), f("code", "name"), nil),
	tbl("icd11", "icd11_codes", "v3", "ICD-11 codes (WHO)", "code", "title", f("code", "title", "type"), f("code", "title"), f("definition", "parent", "chapter")),
	tbl("icd9cm-dx", "icd9cm_dx", "v3", "ICD-9-CM diagnosis codes", "code", "long_name", f("code_dotted", "long_name"), f("code", "code_dotted", "short_name", "long_name"), f("short_name")),
	tbl("icd9cm-sg", "icd9cm_sg", "v3", "ICD-9-CM procedure codes", "code", "long_name", f("code_dotted", "long_name"), f("code", "code_dotted", "short_name", "long_name"), f("short_name")),
	tbl("loinc", "loinc_items", "v3", "LOINC questions and forms", "LOINC_NUM", "text", f("text"), f("text", "COMPONENT", "CONSUMER_NAME", "RELATEDNAMES2", "METHOD_TYP", "SHORTNAME", "LONG_COMMON_NAME", "SURVEY_QUEST_TEXT", "LOINC_NUM"), f("LONG_COMMON_NAME", "PROPERTY", "datatype", "units")),
	tbl("rxterms", "rxterms", "v3", "RxTerms drug names", "DISPLAY_NAME", "DISPLAY_NAME", f("DISPLAY_NAME"), f("DISPLAY_NAME", "DISPLAY_NAME_SYNONYM"), f("STRENGTHS_AND_FORMS", "RXCUIS", "SXDG_RXCUI")),
	tbl("drug-ingredients", "drug_ingredients", "v3", "Prescribable drug ingredients (RxTerms)", "code", "name", f("name"), f("name"), nil),
	tbl("conditions", "conditions", "v3", "Medical conditions (consumer names)", "key_id", "consumer_name", f("consumer_name"), f("consumer_name", "primary_name", "word_synonyms", "synonyms", "term_icd9_code", "term_icd9_text"), f("primary_name", "icd10cm_codes", "icd10cm", "term_icd9_code", "term_icd9_text")),
	tbl("procedures", "procedures", "v3", "Major surgeries and implants", "key_id", "consumer_name", f("consumer_name"), f("consumer_name", "primary_name", "word_synonyms", "synonyms", "term_icd9_code", "term_icd9_text"), f("primary_name", "icd10cm_codes", "icd10cm", "term_icd9_code", "term_icd9_text")),
	tbl("hpo", "hpo", "v3", "Human Phenotype Ontology", "id", "name", f("id", "name"), f("id", "name", "synonym.term"), f("definition")),
	tbl("hcpcs", "hcpcs", "v3", "HCPCS Level II codes", "code", "display", f("code", "display"), f("code", "short_desc", "long_desc"), f("short_desc", "long_desc")),
	tbl("ucum", "ucum", "v3", "UCUM units of measure", "cs_code", "name", f("cs_code", "name"), f("cs_code", "name", "synonyms", "cs_code_tokens"), f("category", "synonyms")),
	tbl("npi-idv", "npi_idv", "v3", "NPI individual providers", "NPI", "name.full", f("NPI", "name.full", "provider_type", "addr_practice.full"), f("NPI", "name.full", "provider_type", "addr_practice.full"), nil),
	tbl("npi-org", "npi_org", "v3", "NPI organizations", "NPI", "name.full", f("NPI", "name.full", "provider_type", "addr_practice.full"), f("NPI", "name.full", "provider_type", "addr_practice.full"), nil),
	tbl("genes", "genes", "v4", "HGNC genes", "hgnc_id", "name_mod", f("symbol", "name_mod"), f("symbol", "name_mod", "alias_symbol", "prev_symbol", "hgnc_id"), nil),
	tbl("ncbi-genes", "ncbi_genes", "v3", "NCBI genes", "GeneID", "Symbol", f("GeneID", "Symbol", "chromosome", "description", "type_of_gene"), f("Symbol", "description", "GeneID"), nil),
	tbl("snps", "snps", "v3", "dbSNP variants", "rsNum", "rsNum", f("rsNum", "38.chr", "38.pos", "38.alleles", "38.gene"), f("rsNum", "38.chr", "38.pos", "38.alleles", "38.gene"), nil),
	tbl("variants", "variants", "v4", "ClinVar variants", "VariationID", "Name", f("VariationID", "Name"), f("VariationID", "Name"), nil),
	tbl("refseqs", "refseqs", "v3", "NCBI RefSeqs", "RefSeq", "RefSeq", f("RefSeq", "gene", "NP_RefSeq", "NC_RefSeq"), f("RefSeq", "gene"), nil),
	tbl("cytogenetic-locs", "cytogenetic_locs", "v3", "Cytogenetic band locations", "cytogenetic", "cytogenetic", f("cytogenetic"), f("cytogenetic"), nil),
	tbl("star-alleles", "star_alleles", "v3", "PharmVar star alleles", "StarAlleleName", "StarAlleleName", f("StarAlleleName", "cDNANucleotideChanges", "GeneNucleotideChange", "OtherNames", "ProteinChange"), f("StarAlleleName", "ProteinAffected", "cDNANucleotideChanges", "GeneNucleotideChange", "OtherNames", "ProteinChange"), nil),
	tbl("hla", "hla", "v3", "HLA alleles", "HLA_ID", "name", f("HLA_ID", "name"), f("HLA_ID", "name", "short_name"), nil),
	tbl("disease-names", "disease_names", "v3", "Genetic disease names", "ConceptID", "DiseaseName", f("DiseaseName"), f("DiseaseName", "ConceptID"), nil),
	tbl("dbvar", "dbvar", "v3", "dbVar germline structural variants", "Name", "Name", f("Name", "var_origin", "Zygosity"), f("Name"), nil),
	tbl("cosmic", "cosmic", "v4", "COSMIC somatic mutations", "MutationID", "GeneName", f("MutationID", "GeneName", "MutationCDS", "MutationAA"), f("MutationID", "GeneName", "MutationCDS", "MutationAA"), nil),
	tbl("cosmic-struct", "cosmic_struct", "v3", "COSMIC structural rearrangements", "MutationID", "Description", f("MutationID", "Description", "MutationType"), f("MutationID", "Description"), nil),
}

// Tables returns every table, sorted by command name.
func Tables() []Table {
	out := make([]Table, len(tables))
	copy(out, tables)
	sort.Slice(out, func(i, j int) bool { return out[i].Command < out[j].Command })
	return out
}

// Lookup finds a table by CLI command name, API table name, or a loose alias
// (case-insensitive, "_" and "-" treated alike, e.g. "icd10", "icd-10-cm").
func Lookup(name string) (Table, bool) {
	key := normKey(name)
	for _, t := range tables {
		if normKey(t.Command) == key || normKey(t.Name) == key {
			return t, true
		}
	}
	if alias, ok := aliases[key]; ok {
		return Lookup(alias)
	}
	return Table{}, false
}

var aliases = map[string]string{
	"icd10": "icd10cm", "icd10cm": "icd10cm", "icd-10": "icd10cm", "icd-10-cm": "icd10cm",
	"icd11codes": "icd11", "icd-11": "icd11",
	"loincitems": "loinc", "rxnorm": "rxterms", "drugs": "rxterms",
	"npi": "npi-idv", "clinvar": "variants", "dbsnp": "snps", "units": "ucum",
}

func normKey(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.ReplaceAll(s, "_", "")
	s = strings.ReplaceAll(s, "-", "")
	return s
}

// TableForPath returns the table whose search path matches path.
func TableForPath(path string) (Table, bool) {
	if i := strings.IndexByte(path, '?'); i >= 0 {
		path = path[:i]
	}
	for _, t := range tables {
		if t.SearchPath() == path {
			return t, true
		}
	}
	return Table{}, false
}
