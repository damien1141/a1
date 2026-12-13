package project

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
)

// GenerateConfigSchema builds a JSON Schema (draft-07) describing the
// config.yaml file format, reflected from fileConfig and its nested types.
// The yaml struct tags are the single source of truth: the schema cannot
// drift from the decoder as long as it is regenerated (make gen-schema),
// and the drift test fails when struct fields change without a regen.
//
// Deliberate choices:
//   - No "required" lists: every config key is optional (a missing file
//     yields defaults), mirroring the pointer-field decode semantics.
//   - Nested objects are inlined, not $ref'd: the config tree is shallow
//     and inlined schemas are friendlier to editor hover/completion.
//   - Unknown kinds (custom unmarshalers, interfaces) emit an empty
//     schema — permissive rather than a false validation error.
func GenerateConfigSchema() ([]byte, error) {
	schema := map[string]any{
		"$schema":     "http://json-schema.org/draft-07/schema#",
		"title":       "a1 config",
		"description": "Schema for ~/.a1/config.yaml. Regenerate with: make gen-schema",
		"type":        "object",
		"properties":  objectProperties(reflect.TypeOf(fileConfig{})),
	}
	out, err := json.MarshalIndent(schema, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("marshal schema: %w", err)
	}
	return append(out, '\n'), nil
}

// objectProperties reflects a struct type into JSON Schema properties.
func objectProperties(t reflect.Type) map[string]any {
	props := map[string]any{}
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		if !f.IsExported() {
			continue
		}
		name := yamlFieldName(f)
		if name == "" || name == "-" || strings.HasPrefix(name, ",") {
			continue
		}
		// Strip ",omitempty" and any other options after the comma.
		if c := strings.Index(name, ","); c >= 0 {
			name = name[:c]
		}
		props[name] = schemaFor(f.Type)
	}
	return props
}

// yamlFieldName extracts the key from a `yaml:"key,opts"` tag.
func yamlFieldName(f reflect.StructField) string {
	tag := f.Tag.Get("yaml")
	if tag == "" {
		return f.Name
	}
	return tag
}

// schemaFor maps a Go type to its JSON Schema. Pointers unwrap to the
// pointee (optionality is expressed by the absence of "required", which
// this generator never emits).
func schemaFor(t reflect.Type) map[string]any {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	switch t.Kind() {
	case reflect.String:
		return map[string]any{"type": "string"}
	case reflect.Bool:
		return map[string]any{"type": "boolean"}
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		// time.Duration is an int64 kind; nanoseconds in YAML reads as
		// a number either way.
		return map[string]any{"type": "integer"}
	case reflect.Float32, reflect.Float64:
		return map[string]any{"type": "number"}
	case reflect.Slice, reflect.Array:
		return map[string]any{
			"type":  "array",
			"items": schemaFor(t.Elem()),
		}
	case reflect.Map:
		// Config maps are free-form key/value: permissive value schema.
		return map[string]any{"type": "object"}
	case reflect.Struct:
		return map[string]any{
			"type":       "object",
			"properties": objectProperties(t),
		}
	default:
		// Interface, chan, func, unknown: anything goes.
		return map[string]any{}
	}
}
