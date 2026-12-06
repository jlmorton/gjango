package mutually_referential

import (
	"testing"

	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

// TestMutuallyReferentialTests ports Django's MutuallyReferentialTests (1 test).
func TestMutuallyReferentialTests(t *testing.T) {
	suite := ormtest.NewSuite(t, ormtest.Config{
		Models: []*orm.ModelMeta{ParentMeta, ChildMeta},
	})

	suite.RunTestCase("MutuallyReferentialTests/test_mutually_referential", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()

		q := NewParent()
		q.Name = "Elizabeth"
		ormtest.AssertNoError(t, q.Save(ctx, db))

		children, err := q.ChildSet(db)
		ormtest.AssertNoError(t, err)
		cModel, err := children.Create(ctx, orm.KV{"name": "Charles"})
		ormtest.AssertNoError(t, err)
		c := cModel.(*Child)
		_, err = children.Create(ctx, orm.KV{"name": "Edward"})
		ormtest.AssertNoError(t, err)

		q.SetBestchild(c)
		ormtest.AssertNoError(t, q.Save(ctx, db))
		_, _, err = q.Delete(ctx, db)
		ormtest.AssertNoError(t, err)
	})
}
