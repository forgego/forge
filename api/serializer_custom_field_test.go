package api

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/gosaz-dev/gosaz/schema"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type customValuerText string

func (v customValuerText) Value() (driver.Value, error) {
	return strings.ToUpper(string(v)), nil
}

func (v *customValuerText) Scan(src any) error {
	value, ok := src.(string)
	if !ok {
		return fmt.Errorf("expected string, got %T", src)
	}
	*v = customValuerText("scan:" + value)
	return nil
}

type customJSONText string

func (v customJSONText) Value() (driver.Value, error) { return "valuer:" + string(v), nil }

func (v *customJSONText) Scan(src any) error {
	*v = customJSONText("scan-should-not-run")
	return nil
}

func (v customJSONText) MarshalJSON() ([]byte, error) {
	return json.Marshal("json:" + string(v))
}

func (v *customJSONText) UnmarshalJSON(data []byte) error {
	var decoded string
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}
	*v = customJSONText("unmarshal:" + decoded)
	return nil
}

type customSerializerModel struct {
	schema.BaseSchema
	Valuer customValuerText `json:"valuer" db:"valuer"`
	JSON   customJSONText   `json:"json" db:"json"`
}

func (customSerializerModel) Fields() []schema.Field {
	return []schema.Field{
		schema.TypedField[customValuerText]("valuer", "citext"),
		schema.TypedField[customJSONText]("json", "citext"),
	}
}

func TestCustomFieldSerializerRoundTrip(t *testing.T) {
	input := &customSerializerModel{Valuer: "mixed", JSON: "mixed"}
	encoded, err := json.Marshal(SerializeModel(input))
	require.NoError(t, err)
	assert.JSONEq(t, `{"valuer":"MIXED","json":"json:mixed"}`, string(encoded))

	var request map[string]any
	require.NoError(t, json.Unmarshal([]byte(`{"valuer":"value","json":"value"}`), &request))
	fields := input.Fields()
	out := &customSerializerModel{}
	require.NoError(t, setFieldValue(reflect.ValueOf(&out.Valuer).Elem(), request["valuer"], &fields[0]))
	require.NoError(t, setFieldValue(reflect.ValueOf(&out.JSON).Elem(), request["json"], &fields[1]))
	assert.Equal(t, customValuerText("scan:value"), out.Valuer)
	assert.Equal(t, customJSONText("unmarshal:value"), out.JSON)
}
