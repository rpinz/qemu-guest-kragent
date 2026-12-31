package qga

import (
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"reflect"
	"strings"
)

// ParseArgs decodes a command's arguments object into out, a pointer to a
// struct whose fields carry json tags. Fields tagged omitempty are optional;
// all others are required. Unknown members, null values, and null list
// elements are rejected, matching the reference agent's QAPI validation.
func ParseArgs(raw json.RawMessage, out any) error {
	var fields map[string]json.RawMessage
	if len(raw) != 0 {
		if err := jsonv2.Unmarshal(raw, &fields); err != nil {
			return fmt.Errorf("invalid arguments: %w", err)
		}
		if fields == nil {
			return errors.New("invalid arguments: expected an object")
		}
	}
	target := reflect.ValueOf(out).Elem()
	for i := range target.NumField() {
		name, optional := strings.CutSuffix(target.Type().Field(i).Tag.Get("json"), ",omitempty")
		value, ok := fields[name]
		if !ok {
			if !optional {
				return fmt.Errorf("missing argument %q", name)
			}
			continue
		}
		delete(fields, name)
		if string(value) == "null" {
			return fmt.Errorf("invalid argument %q: null is not permitted", name)
		}
		field := target.Field(i)
		if field.Kind() == reflect.Slice && field.Type().Elem().Kind() == reflect.String {
			var elements []*string
			if err := json.Unmarshal(value, &elements); err != nil {
				return fmt.Errorf("invalid argument %q: %w", name, err)
			}
			for _, element := range elements {
				if element == nil {
					return fmt.Errorf("invalid argument %q: null list element", name)
				}
			}
		}
		if err := json.Unmarshal(value, field.Addr().Interface()); err != nil {
			return fmt.Errorf("invalid argument %q: %w", name, err)
		}
	}
	for name := range fields {
		return fmt.Errorf("unexpected argument %q", name)
	}
	return nil
}
