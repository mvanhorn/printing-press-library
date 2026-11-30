// Package vista adapts the official Vista Social MCP protocol to typed API operations.
package vista

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"math/big"
	"reflect"
	"strings"
)

//go:embed operations.json
var operationsJSON []byte

//go:embed openapi.json
var openapiJSON []byte

type Operation struct {
	OperationID string         `json:"operation_id"`
	Path        string         `json:"path"`
	Tool        string         `json:"tool"`
	ReadOnly    bool           `json:"read_only"`
	Schema      map[string]any `json:"schema"`
}

var catalog []Operation
var schemaDocument map[string]any

func init() {
	if err := json.Unmarshal(operationsJSON, &catalog); err != nil {
		panic(err)
	}
	if err := json.Unmarshal(openapiJSON, &schemaDocument); err != nil {
		panic(err)
	}
	paths := schemaDocument["paths"].(map[string]any)
	for i := range catalog {
		op := paths[catalog[i].Path].(map[string]any)["post"].(map[string]any)
		requestSchema := op["requestBody"].(map[string]any)["content"].(map[string]any)["application/json"].(map[string]any)["schema"].(map[string]any)
		resolved, err := resolveSchema(requestSchema, schemaDocument)
		if err != nil {
			panic(err)
		}
		catalog[i].Schema = resolved
	}
}

func Operations() []Operation { return append([]Operation(nil), catalog...) }

func Lookup(name string) (Operation, bool) {
	norm := func(s string) string {
		return strings.ToLower(strings.NewReplacer("-", "", "_", "", ".", "", "/", "").Replace(s))
	}
	for _, op := range catalog {
		if name == op.Path || norm(name) == norm(op.OperationID) || norm(name) == norm(op.Tool) || norm(name) == norm(strings.TrimPrefix(op.Path, "/v2/")) {
			return op, true
		}
	}
	return Operation{}, false
}

func ValidateInput(op Operation, input map[string]any) error {
	normalized, err := normalizedInput(input)
	if err != nil {
		return err
	}
	if err := validateSchema(op.Schema, normalized, "input", schemaDocument, 0); err != nil {
		return err
	}
	return ValidateThumbnailInput(op, normalized)
}

func ValidateToolInput(schema map[string]any, input map[string]any) error {
	normalized, err := normalizedInput(input)
	if err != nil {
		return err
	}
	return validateSchema(schema, normalized, "input", schema, 0)
}

func normalizedInput(input map[string]any) (map[string]any, error) {
	b, err := json.Marshal(input)
	if err != nil {
		return nil, fmt.Errorf("input must be JSON serializable: %w", err)
	}
	var out map[string]any
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	if err := d.Decode(&out); err != nil {
		return nil, err
	}
	return out, nil
}

func numberValue(v any) (*big.Rat, bool) {
	switch v.(type) {
	case json.Number, float64, float32, int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64:
		r, ok := new(big.Rat).SetString(fmt.Sprint(v))
		return r, ok
	default:
		return nil, false
	}
}

func resolveSchema(s map[string]any, doc map[string]any) (map[string]any, error) {
	ref, _ := s["$ref"].(string)
	if ref == "" {
		return s, nil
	}
	if !strings.HasPrefix(ref, "#/") {
		return nil, fmt.Errorf("unsupported external schema reference")
	}
	var v any = doc
	for _, part := range strings.Split(strings.TrimPrefix(ref, "#/"), "/") {
		m, ok := v.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("invalid schema reference %s", ref)
		}
		v = m[strings.ReplaceAll(strings.ReplaceAll(part, "~1", "/"), "~0", "~")]
	}
	m, ok := v.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("unresolved schema reference %s", ref)
	}
	return m, nil
}

func validateSchema(schema map[string]any, value any, path string, doc map[string]any, depth int) error {
	if depth > 80 {
		return fmt.Errorf("%s: schema nesting limit exceeded", path)
	}
	s, err := resolveSchema(schema, doc)
	if err != nil {
		return err
	}
	if value == nil {
		if n, _ := s["nullable"].(bool); n {
			return nil
		}
		if s["type"] == nil {
			return nil
		}
		return fmt.Errorf("%s must not be null", path)
	}
	for _, key := range []string{"oneOf", "anyOf"} {
		if branches, ok := s[key].([]any); ok {
			successes := 0
			for _, b := range branches {
				m, ok := b.(map[string]any)
				if ok && validateSchema(m, value, path, doc, depth+1) == nil {
					successes++
				}
			}
			if successes == 0 || key == "oneOf" && successes != 1 {
				return fmt.Errorf("%s does not match %s", path, key)
			}
		}
	}
	if branches, ok := s["allOf"].([]any); ok {
		for _, b := range branches {
			if m, ok := b.(map[string]any); ok {
				if err := validateSchema(m, value, path, doc, depth+1); err != nil {
					return err
				}
			}
		}
	}
	if enums, ok := s["enum"].([]any); ok {
		found := false
		for _, e := range enums {
			n, isNumber := numberValue(value)
			en, enumNumber := numberValue(e)
			if reflect.DeepEqual(e, value) || isNumber && enumNumber && n.Cmp(en) == 0 {
				found = true
			}
		}
		if !found {
			return fmt.Errorf("%s is not an allowed enum value", path)
		}
	}
	switch s["type"] {
	case "object":
		m, ok := value.(map[string]any)
		if !ok {
			return fmt.Errorf("%s must be an object", path)
		}
		if req, ok := s["required"].([]any); ok {
			for _, r := range req {
				key, _ := r.(string)
				if _, ok := m[key]; !ok {
					return fmt.Errorf("%s.%s is required", path, key)
				}
			}
		}
		props, _ := s["properties"].(map[string]any)
		for key, v := range m {
			if p, ok := props[key].(map[string]any); ok {
				if err := validateSchema(p, v, path+"."+key, doc, depth+1); err != nil {
					return err
				}
			} else if additional, ok := s["additionalProperties"].(bool); ok && !additional {
				return fmt.Errorf("%s.%s is not a supported field", path, key)
			} else if p, ok := s["additionalProperties"].(map[string]any); ok {
				if err := validateSchema(p, v, path+"."+key, doc, depth+1); err != nil {
					return err
				}
			}
		}
	case "array":
		items, ok := value.([]any)
		if !ok {
			return fmt.Errorf("%s must be an array", path)
		}
		if min, ok := s["minItems"].(float64); ok && len(items) < int(min) {
			return fmt.Errorf("%s requires at least %g items", path, min)
		}
		if max, ok := s["maxItems"].(float64); ok && len(items) > int(max) {
			return fmt.Errorf("%s allows at most %g items", path, max)
		}
		if item, ok := s["items"].(map[string]any); ok {
			for i, v := range items {
				if err := validateSchema(item, v, fmt.Sprintf("%s[%d]", path, i), doc, depth+1); err != nil {
					return err
				}
			}
		}
	case "string":
		if _, ok := value.(string); !ok {
			return fmt.Errorf("%s must be a string", path)
		}
	case "boolean":
		if _, ok := value.(bool); !ok {
			return fmt.Errorf("%s must be a boolean", path)
		}
	case "integer", "number":
		n, ok := numberValue(value)
		if !ok {
			return fmt.Errorf("%s must be a number", path)
		}
		if s["type"] == "integer" && !n.IsInt() {
			return fmt.Errorf("%s must be an integer", path)
		}
		if min, ok := numberValue(s["minimum"]); ok && n.Cmp(min) < 0 {
			return fmt.Errorf("%s must be at least %v", path, s["minimum"])
		}
		if max, ok := numberValue(s["maximum"]); ok && n.Cmp(max) > 0 {
			return fmt.Errorf("%s must be at most %v", path, s["maximum"])
		}
	}
	return nil
}
