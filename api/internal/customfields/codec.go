package customfields

import (
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"reflect"
)

var (
	jsonMarshalerType   = reflect.TypeOf((*json.Marshaler)(nil)).Elem()
	jsonUnmarshalerType = reflect.TypeOf((*json.Unmarshaler)(nil)).Elem()
	sqlScannerType      = reflect.TypeOf((*sql.Scanner)(nil)).Elem()
	driverValuerType    = reflect.TypeOf((*driver.Valuer)(nil)).Elem()
)

// JSONValue converts a custom model field to its JSON-facing value. JSON
// marshaling takes precedence over database conversion.
func JSONValue(field reflect.Value) (interface{}, error) {
	if !field.IsValid() {
		return nil, nil
	}
	if (field.Kind() == reflect.Ptr || field.Kind() == reflect.Interface) && field.IsNil() {
		return nil, nil
	}

	if marshaler := interfaceFor(field, jsonMarshalerType); marshaler != nil {
		raw, err := marshaler.(json.Marshaler).MarshalJSON()
		if err != nil {
			return nil, fmt.Errorf("marshal custom field: %w", err)
		}
		if !json.Valid(raw) {
			return nil, fmt.Errorf("marshal custom field: invalid JSON")
		}
		return json.RawMessage(append([]byte(nil), raw...)), nil
	}

	valuer := interfaceFor(field, driverValuerType)
	if valuer == nil {
		return nil, fmt.Errorf("custom field %s does not implement driver.Valuer", field.Type())
	}
	value, err := valuer.(driver.Valuer).Value()
	if err != nil {
		return nil, fmt.Errorf("value custom field: %w", err)
	}
	switch value := value.(type) {
	case nil:
		return nil, nil
	case []byte:
		return string(value), nil
	case string, bool, int64, float64:
		return value, nil
	default:
		return nil, fmt.Errorf("custom field Value returned unsupported type %T", value)
	}
}

// SetJSONValue assigns a decoded JSON string to a custom model field. JSON
// unmarshaling takes precedence over database scanning.
func SetJSONValue(field reflect.Value, value interface{}) error {
	if value == nil {
		field.Set(reflect.Zero(field.Type()))
		return nil
	}
	text, ok := value.(string)
	if !ok {
		return fmt.Errorf("expected string for custom field, got %T", value)
	}

	target, err := decodeTarget(field)
	if err != nil {
		return err
	}
	if target.Type().Implements(jsonUnmarshalerType) {
		raw, err := json.Marshal(text)
		if err != nil {
			return err
		}
		return target.Interface().(json.Unmarshaler).UnmarshalJSON(raw)
	}
	if target.Type().Implements(sqlScannerType) {
		return target.Interface().(sql.Scanner).Scan(text)
	}
	return fmt.Errorf("custom field %s implements neither json.Unmarshaler nor sql.Scanner", field.Type())
}

func decodeTarget(field reflect.Value) (reflect.Value, error) {
	if field.Kind() == reflect.Ptr {
		if field.IsNil() {
			candidate := reflect.New(field.Type().Elem())
			if !candidate.Type().Implements(jsonUnmarshalerType) && !candidate.Type().Implements(sqlScannerType) {
				return reflect.Value{}, fmt.Errorf("custom field %s has no decoder", field.Type())
			}
			field.Set(candidate)
		}
		return field, nil
	}
	if !field.CanAddr() {
		return reflect.Value{}, fmt.Errorf("custom field %s is not addressable", field.Type())
	}
	return field.Addr(), nil
}

func interfaceFor(value reflect.Value, target reflect.Type) interface{} {
	if value.Type().Implements(target) && value.CanInterface() {
		return value.Interface()
	}
	if value.CanAddr() && value.Addr().Type().Implements(target) && value.Addr().CanInterface() {
		return value.Addr().Interface()
	}
	return nil
}
