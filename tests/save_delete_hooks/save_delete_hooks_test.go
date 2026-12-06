package save_delete_hooks

import (
	"testing"

	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

// TestSaveDeleteHookTests ports Django's SaveDeleteHookTests (1 test).
func TestSaveDeleteHookTests(t *testing.T) {
	suite := ormtest.NewSuite(t, ormtest.Config{
		Models: []*orm.ModelMeta{PersonMeta},
	})

	suite.RunTestCase("SaveDeleteHookTests/test_basic", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()

		p := NewPerson()
		p.FirstName = "John"
		p.LastName = "Smith"
		ormtest.AssertValuesEqual(t, p.Data(), []string{})

		ormtest.AssertNoError(t, p.Save(ctx, db))
		ormtest.AssertValuesEqual(t, p.Data(), []string{"Before save", "After save"})

		ormtest.AssertQuerySetEqualTransform(t, ctx, PersonObjects(db).All(), []string{"John Smith"}, func(per *Person) string {
			return per.String()
		})

		_, _, err := p.Delete(ctx, db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, p.Data(), []string{
			"Before save",
			"After save",
			"Before deletion",
			"After deletion",
		})
		ormtest.AssertQuerySetEqual(t, ctx, PersonObjects(db).All(), []any{})
	})
}
