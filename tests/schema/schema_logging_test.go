package schema

import (
	"context"
	"testing"

	"github.com/jlmorton/gjango/db/migrations"
	"github.com/jlmorton/gjango/ormtest"
)

// TestSchemaLoggerTests ports Django's schema.test_logging.SchemaLoggerTests (1 test).
func TestSchemaLoggerTests(t *testing.T) {
	env := openSchemaTestDB(t)

	t.Run("SchemaLoggerTests/test_extra_args", func(t *testing.T) {
		ctx := context.Background()
		ed := env.newEditor(t, nil, migrations.WithCollectSQL(true))
		defer func() { _ = ed.Close(ctx) }()

		sqlStr := "SELECT * FROM foo WHERE id in (%s, %s)"
		params := []any{42, 1337}
		ormtest.AssertNoError(t, ed.Execute(ctx, sqlStr, params...))

		if len(ed.Logs) != 1 {
			t.Fatalf("expected 1 schema log record, got %d", len(ed.Logs))
		}
		rec := ed.Logs[0]
		expectedSQL := sqlStr
		expectedHasParams := true
		expectedMsg := "SELECT * FROM foo WHERE id in (%s, %s); (params [42 1337])"
		if f := env.db.Features(); f != nil && f.SchemaEditorUsesClientsideParamBinding() {
			expectedSQL = "SELECT * FROM foo WHERE id in (42, 1337)"
			expectedHasParams = false
			expectedMsg = "SELECT * FROM foo WHERE id in (42, 1337); (params None)"
		}
		if rec.SQL != expectedSQL {
			t.Fatalf("rec.SQL = %q, want %q", rec.SQL, expectedSQL)
		}
		if rec.HasParams != expectedHasParams {
			t.Fatalf("rec.HasParams = %v, want %v", rec.HasParams, expectedHasParams)
		}
		if rec.Message != expectedMsg {
			t.Fatalf("rec.Message = %q, want %q", rec.Message, expectedMsg)
		}
	})
}
