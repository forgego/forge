package sql

import (
	"testing"

	"github.com/stretchr/testify/assert"

	generator "github.com/gosaz-dev/gosaz/codegen"
)

func TestFunctionalFieldTypesMapToSameSQLAsBareTypes(t *testing.T) {
	tests := []struct {
		name           string
		bareType       string
		functionalType string
		goType         string
		options        map[string]interface{}
		wantSQLite     string
		wantPostgres   string
	}{
		{
			name:           "String without MaxLength",
			bareType:       "String",
			functionalType: "StringField",
			goType:         "string",
			wantSQLite:     "TEXT",
			wantPostgres:   "TEXT",
		},
		{
			name:           "String with MaxLength",
			bareType:       "String",
			functionalType: "StringField",
			goType:         "string",
			options:        map[string]interface{}{"max_length": 120},
			wantSQLite:     "VARCHAR(120)",
			wantPostgres:   "VARCHAR(120)",
		},
		{
			name:           "Text",
			bareType:       "Text",
			functionalType: "TextField",
			goType:         "string",
			wantSQLite:     "TEXT",
			wantPostgres:   "TEXT",
		},
		{
			name:           "Email without MaxLength",
			bareType:       "Email",
			functionalType: "EmailField",
			goType:         "string",
			wantSQLite:     "TEXT",
			wantPostgres:   "TEXT",
		},
		{
			name:           "Email with MaxLength",
			bareType:       "Email",
			functionalType: "EmailField",
			goType:         "string",
			options:        map[string]interface{}{"max_length": 254},
			wantSQLite:     "VARCHAR(254)",
			wantPostgres:   "VARCHAR(254)",
		},
		{
			name:           "URL without MaxLength",
			bareType:       "URL",
			functionalType: "URLField",
			goType:         "string",
			wantSQLite:     "TEXT",
			wantPostgres:   "TEXT",
		},
		{
			name:           "URL with MaxLength",
			bareType:       "URL",
			functionalType: "URLField",
			goType:         "string",
			options:        map[string]interface{}{"max_length": 500},
			wantSQLite:     "VARCHAR(500)",
			wantPostgres:   "VARCHAR(500)",
		},
		{
			name:           "UUID",
			bareType:       "UUID",
			functionalType: "UUIDField",
			goType:         "string",
			wantSQLite:     "CHAR(36)",
			wantPostgres:   "UUID",
		},
		{
			name:           "Date",
			bareType:       "Date",
			functionalType: "DateField",
			goType:         "time.Time",
			wantSQLite:     "DATE",
			wantPostgres:   "DATE",
		},
		{
			name:           "DateTime",
			bareType:       "DateTime",
			functionalType: "DateTimeField",
			goType:         "time.Time",
			wantSQLite:     "TIMESTAMP",
			wantPostgres:   "TIMESTAMP WITH TIME ZONE",
		},
		{
			name:           "Time",
			bareType:       "Time",
			functionalType: "TimeField",
			goType:         "time.Time",
			wantSQLite:     "TIMESTAMP",
			wantPostgres:   "TIMESTAMP WITH TIME ZONE",
		},
		{
			name:           "JSON",
			bareType:       "JSON",
			functionalType: "JSONField",
			goType:         "[]byte",
			wantSQLite:     "TEXT",
			wantPostgres:   "JSONB",
		},
		{
			name:           "Bytes",
			bareType:       "Bytes",
			functionalType: "BytesField",
			goType:         "[]byte",
			wantSQLite:     "BLOB",
			wantPostgres:   "BYTEA",
		},
		{
			name:           "Bool",
			bareType:       "Bool",
			functionalType: "BoolField",
			goType:         "bool",
			wantSQLite:     "INTEGER",
			wantPostgres:   "BOOLEAN",
		},
		{
			name:           "Int64",
			bareType:       "Int64",
			functionalType: "Int64Field",
			goType:         "int64",
			wantSQLite:     "INTEGER",
			wantPostgres:   "BIGINT",
		},
		{
			name:           "Int",
			bareType:       "Int",
			functionalType: "IntField",
			goType:         "int64",
			wantSQLite:     "INTEGER",
			wantPostgres:   "BIGINT",
		},
		{
			name:           "Int32",
			bareType:       "Int32",
			functionalType: "Int32Field",
			goType:         "int32",
			wantSQLite:     "INTEGER",
			wantPostgres:   "INTEGER",
		},
		{
			name:           "Float64",
			bareType:       "Float64",
			functionalType: "Float64Field",
			goType:         "float64",
			wantSQLite:     "REAL",
			wantPostgres:   "DOUBLE PRECISION",
		},
		{
			name:           "Float alias",
			bareType:       "Float",
			functionalType: "FloatField",
			goType:         "float64",
			wantSQLite:     "REAL",
			wantPostgres:   "DOUBLE PRECISION",
		},
		{
			name:           "Float32",
			bareType:       "Float32",
			functionalType: "Float32Field",
			goType:         "float32",
			wantSQLite:     "REAL",
			wantPostgres:   "REAL",
		},
		{
			name:           "Float32 without GoType fallback",
			bareType:       "Float32",
			functionalType: "Float32Field",
			goType:         "",
			wantSQLite:     "REAL",
			wantPostgres:   "REAL",
		},
		{
			name:           "Decimal defaults",
			bareType:       "Decimal",
			functionalType: "DecimalField",
			goType:         "float64",
			wantSQLite:     "NUMERIC(10,2)",
			wantPostgres:   "NUMERIC(10,2)",
		},
		{
			name:           "Decimal with max_digits and decimal_places",
			bareType:       "Decimal",
			functionalType: "DecimalField",
			goType:         "float64",
			options:        map[string]interface{}{"max_digits": 12, "decimal_places": 4},
			wantSQLite:     "NUMERIC(12,4)",
			wantPostgres:   "NUMERIC(12,4)",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			bareField := generator.FieldDefinition{
				Name:    "col",
				Type:    tc.bareType,
				GoType:  tc.goType,
				Options: tc.options,
			}
			functionalField := generator.FieldDefinition{
				Name:    "col",
				Type:    tc.functionalType,
				GoType:  tc.goType,
				Options: tc.options,
			}

			bareSQLite := mapFieldTypeToSQL(bareField, true, false)
			funcSQLite := mapFieldTypeToSQL(functionalField, true, false)
			assert.Equal(t, tc.wantSQLite, bareSQLite, "SQLite bare %s", tc.bareType)
			assert.Equal(t, tc.wantSQLite, funcSQLite, "SQLite functional %s", tc.functionalType)
			assert.Equal(t, bareSQLite, funcSQLite, "SQLite bare vs functional")
			assert.NotEqual(t, "TIME", bareSQLite, "SQLite bare %s must not map to bare TIME", tc.bareType)
			assert.NotEqual(t, "TIME", funcSQLite, "SQLite functional %s must not map to bare TIME", tc.functionalType)

			barePostgres := mapFieldTypeToSQL(bareField, false, true)
			funcPostgres := mapFieldTypeToSQL(functionalField, false, true)
			assert.Equal(t, tc.wantPostgres, barePostgres, "Postgres bare %s", tc.bareType)
			assert.Equal(t, tc.wantPostgres, funcPostgres, "Postgres functional %s", tc.functionalType)
			assert.Equal(t, barePostgres, funcPostgres, "Postgres bare vs functional")
			assert.NotEqual(t, "TIME", barePostgres, "Postgres bare %s must not map to bare TIME", tc.bareType)
			assert.NotEqual(t, "TIME", funcPostgres, "Postgres functional %s must not map to bare TIME", tc.functionalType)
		})
	}
}

func TestNoFieldTypeMapsToBareTime(t *testing.T) {
	fieldTypes := []string{
		"Int64", "Int64Field",
		"Int32", "Int32Field",
		"Int", "IntField",
		"String", "StringField",
		"Text", "TextField",
		"Email", "EmailField",
		"URL", "URLField",
		"UUID", "UUIDField",
		"Bool", "BoolField",
		"Time", "TimeField",
		"Date", "DateField",
		"DateTime", "DateTimeField",
		"Float64", "Float64Field",
		"Float", "FloatField",
		"Float32", "Float32Field",
		"Decimal", "DecimalField",
		"JSON", "JSONField",
		"Bytes", "BytesField",
	}
	drivers := []struct {
		name       string
		isSQLite   bool
		isPostgres bool
	}{
		{"sqlite", true, false},
		{"postgres", false, true},
		{"default", false, false},
	}

	for _, ft := range fieldTypes {
		for _, d := range drivers {
			got := mapFieldTypeToSQL(generator.FieldDefinition{Name: "col", Type: ft}, d.isSQLite, d.isPostgres)
			assert.NotEqual(t, "TIME", got, "driver=%s fieldType=%s", d.name, ft)
		}
	}
}

func TestFormatDefaultValue_DecimalFieldMatchesBareDecimal(t *testing.T) {
	opts := map[string]interface{}{"decimal_places": 3}
	bare := formatDefaultValue(1.5, "float64", "Decimal", opts, false)
	functional := formatDefaultValue(1.5, "float64", "DecimalField", opts, false)

	assert.Equal(t, "1.500", bare)
	assert.Equal(t, bare, functional)
}
