package postgres_tests

import (
	"context"
	"testing"

	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/ormtest"
)

// TestIntrospection ports postgres_tests/test_introspection.py (1 test).
func TestIntrospection(t *testing.T) {
	suite := setupPostgresSuite(t)
	tc := suite.TestCase(t)

	// InspectDBTests (1)
	tc.RunCtx("InspectDBTests/test_range_fields", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		cols, err := db.Backend().Introspection(db).TableDescription(ctx, "postgres_tests_rangesmodel")
		ormtest.AssertNoError(t, err)

		gotTypes := make(map[string]string, len(cols))
		for _, c := range cols {
			gotTypes[c.Name] = c.FieldType
		}

		want := map[string]string{
			"ints":       "IntegerRangeField",
			"bigints":    "BigIntegerRangeField",
			"decimals":   "DecimalRangeField",
			"timestamps": "DateTimeRangeField",
			"dates":      "DateRangeField",
		}
		for col, wantType := range want {
			got, ok := gotTypes[col]
			if !ok {
				t.Fatalf("column %q not introspected in postgres_tests_rangesmodel: %v", col, gotTypes)
			}
			if got != wantType {
				t.Fatalf("column %q introspected as %q, want %q", col, got, wantType)
			}
		}
	})
}
