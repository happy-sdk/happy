// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package serve

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/google/jsonschema-go/jsonschema"
)

// inputValidator checks call arguments against a tool's declared input schema
// before anything runs. AddTool's low-level handler validates nothing, so
// without this the declared schema would be documentation only.
type inputValidator struct {
	resolved *jsonschema.Resolved
	// props are the declared property schemas, used for the leading-dash rule.
	props map[string]any
}

func newInputValidator(schema map[string]any) (*inputValidator, error) {
	data, err := json.Marshal(schema)
	if err != nil {
		return nil, err
	}
	var s jsonschema.Schema
	if err := json.Unmarshal(data, &s); err != nil {
		return nil, err
	}
	rs, err := s.Resolve(nil)
	if err != nil {
		return nil, err
	}
	props, _ := schema["properties"].(map[string]any)
	return &inputValidator{resolved: rs, props: props}, nil
}

// validate returns an error describing the first violation: the schema
// (required, type, enum, pattern, ...), or a string starting with "-" for a
// property whose schema declares no pattern. Such a value would become its own
// argv entry and be read as an option by the command (argv injection), so it is
// refused unless the schema opts in with a pattern.
func (v *inputValidator) validate(args map[string]any) error {
	if err := v.resolved.Validate(args); err != nil {
		return fmt.Errorf("invalid arguments: %w", err)
	}
	names := make([]string, 0, len(args))
	for name := range args {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		prop, _ := v.props[name].(map[string]any)
		if err := checkDash(name, args[name], prop); err != nil {
			return err
		}
	}
	return nil
}

func checkDash(name string, val any, schema map[string]any) error {
	switch t := val.(type) {
	case string:
		if strings.HasPrefix(t, "-") {
			if _, ok := schema["pattern"]; !ok {
				return fmt.Errorf("invalid arguments: %q must not start with \"-\" (it would be read as an option); declare a pattern in the input schema to allow it", name)
			}
		}
	case []any:
		items, _ := schema["items"].(map[string]any)
		for _, e := range t {
			if err := checkDash(name, e, items); err != nil {
				return err
			}
		}
	}
	return nil
}
