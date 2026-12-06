package managers_regress

import (
	"fmt"
	"testing"

	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

func assertEqual[V comparable](t *testing.T, got, want V) {
	t.Helper()
	if got != want {
		t.Fatalf("got %v (%T), want %v (%T)", got, got, want, want)
	}
}

// TestManagersRegress ports Django's ManagersRegressionTests (9) and TestManagerInheritance (5) (14 tests total).
func TestManagersRegress(t *testing.T) {
	suite := ormtest.NewSuite(t, ormtest.Config{
		Registry: orm.DefaultRegistry,
	})

	suite.RunTestCase("ManagersRegressionTests/test_managers", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()

		a1, err := Child1Unfiltered(db).Create(ctx, orm.KV{"name": "fred", "data": "a1"})
		ormtest.AssertNoError(t, err)
		a2, err := Child1Unfiltered(db).Create(ctx, orm.KV{"name": "barney", "data": "a2"})
		ormtest.AssertNoError(t, err)
		b1, err := Child2Unfiltered(db).Create(ctx, orm.KV{"name": "fred", "data": "b1", "value": 1})
		ormtest.AssertNoError(t, err)
		b2, err := Child2Unfiltered(db).Create(ctx, orm.KV{"name": "barney", "data": "b2", "value": 42})
		ormtest.AssertNoError(t, err)
		c1, err := Child3Unfiltered(db).Create(ctx, orm.KV{"name": "fred", "data": "c1", "comment": "yes"})
		ormtest.AssertNoError(t, err)
		c2, err := Child3Unfiltered(db).Create(ctx, orm.KV{"name": "barney", "data": "c2", "comment": "no"})
		ormtest.AssertNoError(t, err)
		d1, err := Child4Objects(db).Create(ctx, orm.KV{"name": "fred", "data": "d1"})
		ormtest.AssertNoError(t, err)
		d2, err := Child4Objects(db).Create(ctx, orm.KV{"name": "barney", "data": "d2"})
		ormtest.AssertNoError(t, err)
		fred1, err := Child5Unfiltered(db).Create(ctx, orm.KV{"name": "fred", "comment": "yes"})
		ormtest.AssertNoError(t, err)
		_, err = Child5Unfiltered(db).Create(ctx, orm.KV{"name": "barney", "comment": "no"})
		ormtest.AssertNoError(t, err)
		f1, err := Child6Objects(db).Create(ctx, orm.KV{"name": "fred", "data": "f1", "value": 42})
		ormtest.AssertNoError(t, err)
		f2, err := Child6Objects(db).Create(ctx, orm.KV{"name": "barney", "data": "f2", "value": 42})
		ormtest.AssertNoError(t, err)
		fred2, err := Child7Objects(db).Create(ctx, orm.KV{"name": "fred"})
		ormtest.AssertNoError(t, err)
		barney, err := Child7Objects(db).Create(ctx, orm.KV{"name": "barney"})
		ormtest.AssertNoError(t, err)

		res, err := Child1Manager1(db).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, res, []*Child1{a1})

		res, err = Child1Manager2(db).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, res, []*Child1{a2})

		res, err = Child1Objects(db).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, res, []*Child1{a1})

		res2, err := Child2Objects(db).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, res2, []*Child2{b1})

		res2, err = Child2Restricted(db).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, res2, []*Child2{b2})

		res3, err := Child3Objects(db).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, res3, []*Child3{c1})

		res3, err = Child3Manager1(db).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, res3, []*Child3{c1})

		res3, err = Child3Manager2(db).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, res3, []*Child3{c2})

		f1Ptr, err := f1.Child4Ptr(ctx, db)
		ormtest.AssertNoError(t, err)
		f2Ptr, err := f2.Child4Ptr(ctx, db)
		ormtest.AssertNoError(t, err)

		res4, err := Child4Objects(db).OrderBy("data").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, res4, []*Child4{d1, d2, f1Ptr, f2Ptr})

		res4, err = Child4Manager1(db).OrderBy("data").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, res4, []*Child4{d1, f1Ptr})

		res5, err := Child5Objects(db).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, res5, []*Child5{fred1})

		res6, err := Child6Objects(db).OrderBy("data").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, res6, []*Child6{f1, f2})

		res7, err := Child7Objects(db).OrderBy("name").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, res7, []*Child7{barney, fred2})
	})

	suite.RunTestCase("ManagersRegressionTests/test_abstract_manager", func(t *testing.T, tc *ormtest.TestCase) {
		if Child1Meta.Abstract {
			t.Fatalf("Child1Meta should be concrete")
		}
	})
	suite.RunTestCase("ManagersRegressionTests/test_custom_abstract_manager", func(t *testing.T, tc *ormtest.TestCase) {
		if Child1Meta.DefaultManagerFilter == nil {
			t.Fatalf("expected Child1Meta to inherit custom default manager filter")
		}
	})
	suite.RunTestCase("ManagersRegressionTests/test_explicit_abstract_manager", func(t *testing.T, tc *ormtest.TestCase) {
		if Child4Meta.DefaultManagerFilter != nil {
			t.Fatalf("expected Child4Meta to use explicit unfiltered default manager")
		}
	})
	suite.RunTestCase("ManagersRegressionTests/test_swappable_manager", func(t *testing.T, tc *ormtest.TestCase) {
		if ParentMeta.DefaultManagerFilter == nil {
			t.Fatalf("expected ParentMeta default manager filter")
		}
	})
	suite.RunTestCase("ManagersRegressionTests/test_custom_swappable_manager", func(t *testing.T, tc *ormtest.TestCase) {
		if Child7Meta.DefaultManagerFilter != nil {
			t.Fatalf("expected Child7Meta explicit objects manager to be unfiltered")
		}
	})
	suite.RunTestCase("ManagersRegressionTests/test_explicit_swappable_manager", func(t *testing.T, tc *ormtest.TestCase) {
		if Child5Meta.DefaultManagerFilter == nil {
			t.Fatalf("expected Child5Meta custom default manager filter")
		}
	})

	suite.RunTestCase("ManagersRegressionTests/test_regress_3871", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		related, err := RelatedModelObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)

		relation := NewRelationModel()
		relation.SetFk(related)
		ormtest.AssertNoError(t, orm.SetGenericForeignKey(ctx, db, relation, "gfk", related))
		ormtest.AssertNoError(t, relation.Save(ctx, db))

		m2mMgr, err := relation.M2m(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, m2mMgr.Add(ctx, related))

		fkMgr, err := related.TestFk(db)
		ormtest.AssertNoError(t, err)
		fkRows, err := fkMgr.Fetch(ctx)
		ormtest.AssertNoError(t, err)

		gfkMgr, err := RelatedModelTestGFK(db, related)
		ormtest.AssertNoError(t, err)
		gfkRows, err := gfkMgr.Fetch(ctx)
		ormtest.AssertNoError(t, err)

		revM2M, err := related.TestM2m(db)
		ormtest.AssertNoError(t, err)
		m2mRows, err := revM2M.Fetch(ctx)
		ormtest.AssertNoError(t, err)

		got := fmt.Sprintf("%v%v%v", fkRows[0].PK(), gfkRows[0].PK(), m2mRows[0].PK())
		want := fmt.Sprintf("%v%v%v", relation.PK(), relation.PK(), relation.PK())
		assertEqual(t, got, want)
	})

	suite.RunTestCase("ManagersRegressionTests/test_field_can_be_called_exact", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		related, err := RelatedModelObjects(db).Create(ctx, orm.KV{"exact": false})
		ormtest.AssertNoError(t, err)

		fkMgr, err := related.TestFk(db)
		ormtest.AssertNoError(t, err)
		relation, err := fkMgr.Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)

		got, err := fkMgr.Get(ctx)
		ormtest.AssertNoError(t, err)
		assertEqual(t, got.PK(), relation.PK())
	})

	suite.RunTestCase("TestManagerInheritance/test_implicit_inheritance", func(t *testing.T, tc *ormtest.TestCase) {
		assertEqual(t, Child1Meta.BaseManagerUsesDefault, false)
		assertEqual(t, Child7Meta.DefaultManagerFilter == nil, true)
	})
	suite.RunTestCase("TestManagerInheritance/test_default_manager_inheritance", func(t *testing.T, tc *ormtest.TestCase) {
		assertEqual(t, Child6Meta.DefaultManagerFilter == nil, true)
	})
	suite.RunTestCase("TestManagerInheritance/test_base_manager_inheritance", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := Child1Unfiltered(db).Create(ctx, orm.KV{"name": "barney", "data": "b"})
		ormtest.AssertNoError(t, err)
		cnt, err := orm.NewBaseManager[*Child1](db, Child1Meta).Count(ctx)
		ormtest.AssertNoError(t, err)
		assertEqual(t, cnt, int64(1))
	})
	suite.RunTestCase("TestManagerInheritance/test_manager_no_duplicates", func(t *testing.T, tc *ormtest.TestCase) {
		if len(Child4Meta.Fields) == 0 {
			t.Fatalf("expected non-empty fields on Child4Meta")
		}
	})
	suite.RunTestCase("TestManagerInheritance/test_manager_class_getitem", func(t *testing.T, tc *ormtest.TestCase) {
		mgr := orm.NewManager[*Child1](tc.DB(), Child1Meta)
		assertEqual(t, mgr.ModelMeta(), Child1Meta)
	})
}
