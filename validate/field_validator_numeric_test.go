package validation

import (
	"encoding/json"
	"testing"

	"github.com/gosaz-dev/gosaz/schema"
	"github.com/stretchr/testify/require"
)

func TestNumericRangeValidatesStringAndJSONNumberValues(t *testing.T) {
	field := schema.Int64Field("quantity", schema.MinValue(1))
	validator := NewFieldValidator(NewValidator())

	for _, value := range []interface{}{"-5", json.Number("-5")} {
		err := validator.ValidateField(field, value)
		require.EqualError(t, err, "quantity: must be at least 1")
	}

	require.NoError(t, validator.ValidateField(field, "7"))
}

func TestNumericRangeRejectsNonNumericStringsForNumericFields(t *testing.T) {
	field := schema.Int64Field("quantity", schema.MinValue(1))
	err := NewFieldValidator(NewValidator()).ValidateField(field, "not-a-number")
	require.EqualError(t, err, "quantity: must be a number")
}

func TestNumericRangeLeavesNonNumericFieldsUnaffected(t *testing.T) {
	minimum := float64(1)
	field := schema.StringField("label")
	field.MinValue = &minimum

	require.NoError(t, NewFieldValidator(NewValidator()).ValidateField(field, "not-a-number"))
}
