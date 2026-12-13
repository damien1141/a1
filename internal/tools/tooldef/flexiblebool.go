package tooldef

import (
	"fmt"
	"strings"
)

// FlexibleBool accepts the spellings weaker models emit for booleans: real
// JSON booleans, the strings "true"/"1"/"yes"/"on" (case-insensitive), and
// the numerics 1/0. Anything else is an error, so the tool reports bad
// arguments instead of silently guessing. (ZCode's semanticBoolean, from
// contracts/src/tools/json-schema.ts.)
//
// Use it for tool-input boolean fields; keep the JSON Schema declaration
// strict ("boolean") — the leniency is parse-time only.
type FlexibleBool bool

// UnmarshalJSON implements json.Unmarshaler.
func (b *FlexibleBool) UnmarshalJSON(data []byte) error {
	s := strings.TrimSpace(string(data))
	if s == "null" {
		*b = false
		return nil
	}
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		inner := strings.ToLower(s[1 : len(s)-1])
		switch inner {
		case "true", "1", "yes", "on":
			*b = true
			return nil
		case "false", "0", "no", "off":
			*b = false
			return nil
		}
		return fmt.Errorf("invalid boolean %q: want true/false (or \"true\"/\"1\"/\"yes\"/\"on\")", s[1:len(s)-1])
	}
	switch s {
	case "true", "1":
		*b = true
		return nil
	case "false", "0":
		*b = false
		return nil
	}
	return fmt.Errorf("invalid boolean %s: want true/false", s)
}

// Value returns the Go boolean.
func (b FlexibleBool) Value() bool { return bool(b) }
