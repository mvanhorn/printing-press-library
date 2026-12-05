package cli

// datasetCatalogDefaults are the Discovery API scope values that sync uses
// when it fills the local datasets table. Every synced row already matches
// them, so a local read must treat them as satisfied instead of rejecting
// them as filters the local reader cannot apply.
var datasetCatalogDefaults = map[string]string{
	"domains":        "data.cdc.gov",
	"search_context": "data.cdc.gov",
	"only":           "dataset",
}

// datasetLocalParams drops catalog scope params that equal the sync defaults
// when the read is served from the local store. Live reads keep them because
// the Discovery API searches every Socrata domain without them. A non-default
// value is kept so the local reader still refuses a scope it cannot honor.
func datasetLocalParams(dataSource string, params map[string]string) map[string]string {
	if dataSource != "local" {
		return params
	}
	out := make(map[string]string, len(params))
	for k, v := range params {
		if def, ok := datasetCatalogDefaults[k]; ok && v == def {
			continue
		}
		out[k] = v
	}
	return out
}
