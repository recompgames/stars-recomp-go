package mcp

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"reflect"
	"slices"
	"strconv"
	"strings"
)

// schema is the part of JSON Schema that the types of the tools need.
type schema struct {
	Type        any                `json:"type"` // a name, or "null" and a name
	Description string             `json:"description,omitempty"`
	Properties  map[string]*schema `json:"properties,omitempty"`
	Required    []string           `json:"required,omitempty"`
	Items       *schema            `json:"items,omitempty"`
	Others      any                `json:"additionalProperties,omitempty"` // of an object: false, or the schema of all values

	kind     string // the name in Type
	nullable bool
}

func newSchema(kind string, nullable bool) *schema {
	s := &schema{Type: kind, kind: kind, nullable: nullable}
	if nullable {
		s.Type = []string{"null", kind}
	}
	return s
}

// schemaOf describes how encoding/json writes a type. One that it does not know is a mistake in the program, as is a type
// that contains itself.
func schemaOf(t reflect.Type) *schema {
	switch t.Kind() {
	case reflect.Pointer:
		s := schemaOf(t.Elem())
		if !s.nullable {
			s.Type, s.nullable = []string{"null", s.kind}, true
		}
		return s
	case reflect.Bool:
		return newSchema("boolean", false)
	case reflect.Int:
		return newSchema("integer", false)
	case reflect.String:
		return newSchema("string", false)
	case reflect.Slice:
		s := newSchema("array", true)
		s.Items = schemaOf(t.Elem())
		return s
	case reflect.Map:
		s := newSchema("object", false)
		s.Others = schemaOf(t.Elem())
		return s
	case reflect.Struct:
		s := newSchema("object", false)
		s.Others = false
		for _, f := range reflect.VisibleFields(t) {
			tag := f.Tag.Get("json")
			if f.Anonymous && tag == "" { // its fields come by themselves
				continue
			}
			name, options, _ := strings.Cut(tag, ",")
			if name == "" || !f.IsExported() {
				panic(fmt.Sprintf("mcp: the field %s of %s has no name in JSON", f.Name, t))
			}
			p := schemaOf(f.Type)
			p.Description = f.Tag.Get("jsonschema")
			if s.Properties == nil {
				s.Properties = map[string]*schema{}
			}
			s.Properties[name] = p
			if options != "omitempty" {
				s.Required = append(s.Required, name)
			}
		}
		return s
	}
	panic(fmt.Sprintf("mcp: no schema for %s", t))
}

// read puts arguments that fit into a struct. None are the same as an empty object.
func (s *schema) read(arguments json.RawMessage, into any) error {
	if len(arguments) == 0 || string(arguments) == "null" {
		arguments = json.RawMessage("{}")
	}
	var value any
	d := json.NewDecoder(bytes.NewReader(arguments))
	d.UseNumber() // float64 would round
	if err := d.Decode(&value); err != nil {
		return err
	}
	value, err := s.check("", value)
	if err != nil {
		return err
	}
	// What was checked is read, not what came: that can have a name twice.
	data, _ := json.Marshal(value) // it came from JSON
	return json.Unmarshal(data, into)
}

// check answers with the value, in which whole numbers are written as such. at is its place in the arguments.
func (s *schema) check(at string, value any) (any, error) {
	wrong := func(have string) (any, error) {
		where := "the arguments"
		if at != "" {
			where = at
		}
		return nil, fmt.Errorf("%s: %s instead of %s", where, have, s.kind)
	}
	switch v := value.(type) {
	case nil:
		if !s.nullable {
			return wrong("null")
		}
	case bool:
		if s.kind != "boolean" {
			return wrong("boolean")
		}
	case string:
		if s.kind != "string" {
			return wrong("string")
		}
	case json.Number:
		if s.kind != "integer" {
			return wrong("number")
		}
		n, ok := whole(string(v))
		if !ok {
			return wrong("the number " + shortened(string(v)))
		}
		return n, nil
	case []any:
		if s.kind != "array" {
			return wrong("array")
		}
		for i := range v {
			var err error
			if v[i], err = s.Items.check(fmt.Sprintf("%s[%d]", at, i), v[i]); err != nil {
				return nil, err
			}
		}
	case map[string]any:
		if s.kind != "object" {
			return wrong("object")
		}
		for _, name := range s.Required {
			if _, ok := v[name]; !ok {
				return nil, fmt.Errorf("%s is missing", inside(at, name))
			}
		}
		for _, name := range slices.Sorted(maps.Keys(v)) {
			of := s.Properties[name]
			if of == nil {
				of, _ = s.Others.(*schema)
			}
			if of == nil {
				return nil, fmt.Errorf("there is no %q", inside(at, shortened(name)))
			}
			var err error
			if v[name], err = of.check(inside(at, shortened(name)), v[name]); err != nil {
				return nil, err
			}
		}
	}
	return value, nil
}

func inside(at, name string) string {
	if at == "" {
		return name
	}
	return at + "." + name
}

// shortened keeps an answer small when the client has sent something long.
func shortened(s string) string {
	if len(s) > 60 {
		return strings.ToValidUTF8(s[:60], "") + "..."
	}
	return s
}

// whole reads a number without a fraction, which can be written as 1.0 or 1e3. Those are taken as far as float64 is exact.
func whole(s string) (int64, bool) {
	if n, err := strconv.ParseInt(s, 10, 64); err == nil {
		return n, true
	}
	f, err := strconv.ParseFloat(s, 64)
	return int64(f), err == nil && f == math.Trunc(f) && math.Abs(f) < 1<<53
}
