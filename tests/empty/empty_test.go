package empty

import (
	"testing"

	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

// TestEmptyModelTests ports Django's EmptyModelTests (1 test).
func TestEmptyModelTests(t *testing.T) {
	suite := ormtest.NewSuite(t, ormtest.Config{
		Models: []*orm.ModelMeta{EmptyMeta},
	})

	suite.RunTestCase("EmptyModelTests/test_empty", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()

		m := NewEmpty()
		if m.ID != 0 {
			t.Fatalf("expected zero ID before save, got %d", m.ID)
		}
		ormtest.AssertNoError(t, m.Save(ctx, db))
		_, err := EmptyObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)

		all, err := EmptyObjects(db).All().Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(all) != 2 {
			t.Fatalf("expected 2 Empty objects, got %d", len(all))
		}
		if m.ID == 0 {
			t.Fatalf("expected non-zero ID after save")
		}
		existing := NewEmpty()
		existing.ID = m.ID
		ormtest.AssertNoError(t, existing.Save(ctx, db))
	})
}
