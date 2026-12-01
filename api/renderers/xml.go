package renderers

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"reflect"
	"sort"
	"strings"
)

// XMLRenderer renders data as XML
type XMLRenderer struct {
	// Indent is the indentation string (default: "  ")
	Indent string
}

// NewXMLRenderer creates a new XML renderer
func NewXMLRenderer() *XMLRenderer {
	return &XMLRenderer{
		Indent: "  ",
	}
}

// Render renders data to XML bytes
func (r *XMLRenderer) Render(data interface{}) ([]byte, error) {
	if !containsDynamicMap(reflect.ValueOf(data)) {
		return xml.MarshalIndent(data, "", r.Indent)
	}
	var buf bytes.Buffer
	if err := r.RenderToWriter(&buf, data); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// MediaType returns the XML media type
func (r *XMLRenderer) MediaType() string {
	return "application/xml"
}

// Format returns the short format name for XML
func (r *XMLRenderer) Format() string {
	return "xml"
}

// RenderToWriter renders data directly to a writer
func (r *XMLRenderer) RenderToWriter(w io.Writer, data interface{}) error {
	encoder := xml.NewEncoder(w)
	encoder.Indent("", r.Indent)
	if !containsDynamicMap(reflect.ValueOf(data)) {
		if err := encoder.Encode(data); err != nil {
			return err
		}
		return encoder.Flush()
	}
	root := rootElementName(data)
	if err := encodeXMLValue(encoder, root, reflect.ValueOf(data)); err != nil {
		return err
	}
	return encoder.Flush()
}

var xmlMarshalerType = reflect.TypeOf((*xml.Marshaler)(nil)).Elem()

func containsDynamicMap(v reflect.Value) bool {
	if !v.IsValid() {
		return false
	}
	if v.Type().Implements(xmlMarshalerType) || (v.CanAddr() && v.Addr().Type().Implements(xmlMarshalerType)) {
		return false
	}
	switch v.Kind() {
	case reflect.Interface, reflect.Ptr:
		if v.IsNil() {
			return false
		}
		return containsDynamicMap(v.Elem())
	case reflect.Map:
		return true
	case reflect.Slice, reflect.Array:
		for i := 0; i < v.Len(); i++ {
			if containsDynamicMap(v.Index(i)) {
				return true
			}
		}
		return false
	case reflect.Struct:
		for i := 0; i < v.NumField(); i++ {
			if v.Type().Field(i).IsExported() && containsDynamicMap(v.Field(i)) {
				return true
			}
		}
		return false
	default:
		return false
	}
}

func rootElementName(data interface{}) string {
	v := reflect.ValueOf(data)
	for v.IsValid() && (v.Kind() == reflect.Interface || v.Kind() == reflect.Ptr) {
		if v.IsNil() {
			return "response"
		}
		v = v.Elem()
	}
	if v.IsValid() && v.Kind() == reflect.Struct {
		name := sanitizeXMLName(v.Type().Name())
		if name != "" {
			return name
		}
	}
	return "response"
}

func encodeXMLValue(enc *xml.Encoder, name string, v reflect.Value) error {
	elemName := sanitizeXMLName(name)
	start := xml.StartElement{Name: xml.Name{Local: elemName}}

	for v.IsValid() && (v.Kind() == reflect.Interface || v.Kind() == reflect.Ptr) {
		if v.IsNil() {
			if err := enc.EncodeToken(start); err != nil {
				return err
			}
			return enc.EncodeToken(start.End())
		}
		v = v.Elem()
	}
	if !v.IsValid() {
		if err := enc.EncodeToken(start); err != nil {
			return err
		}
		return enc.EncodeToken(start.End())
	}

	switch v.Kind() {
	case reflect.Map:
		if v.Type().Key().Kind() != reflect.String {
			return fmt.Errorf("XMLRenderer: unsupported map key type %s", v.Type().Key())
		}
		if err := enc.EncodeToken(start); err != nil {
			return err
		}
		keys := make([]string, 0, v.Len())
		for _, k := range v.MapKeys() {
			keys = append(keys, k.String())
		}
		sort.Strings(keys)
		for _, k := range keys {
			if err := encodeXMLValue(enc, k, v.MapIndex(reflect.ValueOf(k))); err != nil {
				return err
			}
		}
		return enc.EncodeToken(start.End())

	case reflect.Slice, reflect.Array:
		if err := enc.EncodeToken(start); err != nil {
			return err
		}
		for i := 0; i < v.Len(); i++ {
			if err := encodeXMLValue(enc, "item", v.Index(i)); err != nil {
				return err
			}
		}
		return enc.EncodeToken(start.End())

	case reflect.Struct:
		if !containsDynamicMap(v) {
			return enc.EncodeElement(v.Interface(), start)
		}
		if err := enc.EncodeToken(start); err != nil {
			return err
		}
		t := v.Type()
		for i := 0; i < v.NumField(); i++ {
			field := t.Field(i)
			if !field.IsExported() {
				continue
			}
			fieldName, omitempty, skip := xmlFieldMeta(field)
			if skip {
				continue
			}
			fv := v.Field(i)
			if omitempty && isZeroOrNil(fv) {
				continue
			}
			if err := encodeXMLValue(enc, fieldName, fv); err != nil {
				return err
			}
		}
		return enc.EncodeToken(start.End())

	default:
		if err := enc.EncodeToken(start); err != nil {
			return err
		}
		if err := enc.EncodeToken(xml.CharData(fmt.Sprint(v.Interface()))); err != nil {
			return err
		}
		return enc.EncodeToken(start.End())
	}
}

func xmlFieldMeta(field reflect.StructField) (name string, omitempty bool, skip bool) {
	if tag := field.Tag.Get("xml"); tag != "" {
		if tag == "-" {
			return "", false, true
		}
		parts := strings.Split(tag, ",")
		if parts[0] != "" {
			name = parts[0]
		}
		for _, opt := range parts[1:] {
			if opt == "omitempty" {
				omitempty = true
			}
		}
	}
	if name == "" {
		if tag := field.Tag.Get("json"); tag != "" {
			if tag == "-" {
				return "", false, true
			}
			parts := strings.Split(tag, ",")
			if parts[0] != "" {
				name = parts[0]
			}
			for _, opt := range parts[1:] {
				if opt == "omitempty" {
					omitempty = true
				}
			}
		}
	}
	if name == "" {
		name = field.Name
	}
	return name, omitempty, false
}

func isZeroOrNil(v reflect.Value) bool {
	switch v.Kind() {
	case reflect.Ptr, reflect.Interface, reflect.Slice, reflect.Map:
		return v.IsNil()
	default:
		return v.IsZero()
	}
}

func sanitizeXMLName(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return "item"
	}
	var b strings.Builder
	for i, r := range name {
		valid := (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || r == '_' || (i > 0 && ((r >= '0' && r <= '9') || r == '-' || r == '.'))
		if valid {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	out := b.String()
	if out == "" {
		return "item"
	}
	return out
}
