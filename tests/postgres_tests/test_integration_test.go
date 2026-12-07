package postgres_tests

import (
	"testing"

	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

// TestIntegration ports postgres_tests/test_integration.py (1 test).
func TestIntegration(t *testing.T) {
	// PostgresIntegrationTests (1)
	t.Run("PostgresIntegrationTests/test_check", func(t *testing.T) {
		ormtest.AssertNoError(t, pgRegistry.Finalize())
		for _, meta := range pgRegistry.AllModels() {
			if errs := pgRegistry.CheckModel(meta); len(errs) > 0 {
				t.Fatalf("model %s check errors: %v", meta.ObjectName, errs)
			}
			for _, f := range meta.LocalFields {
				if chk, ok := f.(interface{ Check() []orm.CheckMessage }); ok {
					for _, msg := range chk.Check() {
						t.Fatalf("model %s field %s check error: %s (%s)", meta.ObjectName, f.Name(), msg.Message, msg.ID)
					}
				}
			}
			for _, idx := range meta.Indexes {
				ormtest.AssertNoError(t, orm.ValidateIndexDef(idx))
			}
			for _, c := range meta.Constraints {
				ormtest.AssertNoError(t, orm.ValidateConstraintDef(c))
			}
		}
	})
}
