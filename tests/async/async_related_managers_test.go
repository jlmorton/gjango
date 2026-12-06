package async

import (
	"context"
	"testing"

	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

func seedRelatedManagersData(t *testing.T, ctx context.Context, db *conn.DB) (*ManyToManyModel, *ManyToManyModel, *SimpleModel) {
	t.Helper()
	mtm1, err := ManyToManyModelObjects(db).Create(ctx, orm.KV{})
	ormtest.AssertNoError(t, err)
	s1, err := SimpleModelObjects(db).Create(ctx, orm.KV{"field": 0})
	ormtest.AssertNoError(t, err)
	mtm2, err := ManyToManyModelObjects(db).Create(ctx, orm.KV{})
	ormtest.AssertNoError(t, err)
	mgr2, err := mtm2.Simples(db)
	ormtest.AssertNoError(t, err)
	ormtest.AssertNoError(t, mgr2.Set(ctx, []any{s1}))
	return mtm1, mtm2, s1
}

func TestAsyncRelatedManagers(t *testing.T) {
	suite := ormtest.NewSuite(t, ormtest.Config{Registry: newAsyncRegistry()})

	suite.RunTestCase("AsyncRelatedManagersOperationTest/test_acreate", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		mtm1, _, _ := seedRelatedManagersData(t, ctx, db)
		mgr, err := mtm1.Simples(db)
		ormtest.AssertNoError(t, err)

		_, err = mgr.ACreate(ctx, orm.KV{"field": 2}).Await(ctx)
		ormtest.AssertNoError(t, err)
		got, err := mgr.AGet(ctx).Await(ctx)
		ormtest.AssertNoError(t, err)
		if got.(*SimpleModel).Field != 2 {
			t.Fatalf("expected Field=2, got %d", got.(*SimpleModel).Field)
		}
	})

	suite.RunTestCase("AsyncRelatedManagersOperationTest/test_acreate_reverse", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, _, s1 := seedRelatedManagersData(t, ctx, db)
		rm, err := s1.RelatedmodelSet(db)
		ormtest.AssertNoError(t, err)

		_, err = rm.ACreate(ctx, orm.KV{}).Await(ctx)
		ormtest.AssertNoError(t, err)
		got, err := rm.AGet(ctx).Await(ctx)
		ormtest.AssertNoError(t, err)
		if got.(*RelatedModel).SimpleID.V != s1.ID {
			t.Fatalf("expected SimpleID=%d, got %v", s1.ID, got.(*RelatedModel).SimpleID)
		}
	})

	suite.RunTestCase("AsyncRelatedManagersOperationTest/test_aget_or_create", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		mtm1, _, _ := seedRelatedManagersData(t, ctx, db)
		mgr, err := mtm1.Simples(db)
		ormtest.AssertNoError(t, err)

		res, err := mgr.AGetOrCreate(ctx, orm.KV{"field": 2}).Await(ctx)
		ormtest.AssertNoError(t, err)
		if !res.Created {
			t.Fatal("expected Created=true")
		}
		cnt, err := mgr.ACount(ctx).Await(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 1 {
			t.Fatalf("expected count=1, got %d", cnt)
		}
		if res.Object.(*SimpleModel).Field != 2 {
			t.Fatalf("expected Field=2, got %d", res.Object.(*SimpleModel).Field)
		}

		res2, err := mgr.AGetOrCreate(ctx, orm.KV{"id": res.Object.PK()}, orm.WithThroughDefaults(orm.KV{"field": 3})).Await(ctx)
		ormtest.AssertNoError(t, err)
		if res2.Created {
			t.Fatal("expected Created=false")
		}
		cnt, err = mgr.ACount(ctx).Await(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 1 {
			t.Fatalf("expected count=1, got %d", cnt)
		}
		if res2.Object.(*SimpleModel).Field != 2 {
			t.Fatalf("expected Field=2, got %d", res2.Object.(*SimpleModel).Field)
		}
	})

	suite.RunTestCase("AsyncRelatedManagersOperationTest/test_aget_or_create_reverse", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, _, s1 := seedRelatedManagersData(t, ctx, db)
		rm, err := s1.RelatedmodelSet(db)
		ormtest.AssertNoError(t, err)

		res, err := rm.AGetOrCreate(ctx, orm.KV{}).Await(ctx)
		ormtest.AssertNoError(t, err)
		if !res.Created {
			t.Fatal("expected Created=true")
		}
		cnt, err := rm.ACount(ctx).Await(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 1 {
			t.Fatalf("expected count=1, got %d", cnt)
		}
		if res.Object.(*RelatedModel).SimpleID.V != s1.ID {
			t.Fatalf("expected SimpleID=%d, got %v", s1.ID, res.Object.(*RelatedModel).SimpleID)
		}
	})

	suite.RunTestCase("AsyncRelatedManagersOperationTest/test_aupdate_or_create", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		mtm1, _, _ := seedRelatedManagersData(t, ctx, db)
		mgr, err := mtm1.Simples(db)
		ormtest.AssertNoError(t, err)

		res, err := mgr.AUpdateOrCreate(ctx, orm.KV{"field": 2}).Await(ctx)
		ormtest.AssertNoError(t, err)
		if !res.Created {
			t.Fatal("expected Created=true")
		}
		cnt, err := mgr.ACount(ctx).Await(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 1 {
			t.Fatalf("expected count=1, got %d", cnt)
		}
		if res.Object.(*SimpleModel).Field != 2 {
			t.Fatalf("expected Field=2, got %d", res.Object.(*SimpleModel).Field)
		}

		res1, err := mgr.AUpdateOrCreate(ctx, orm.KV{"id": res.Object.PK()}, orm.WithDefaults(orm.KV{"field": 3})).Await(ctx)
		ormtest.AssertNoError(t, err)
		if res1.Created {
			t.Fatal("expected Created=false")
		}
		if res1.Object.(*SimpleModel).Field != 3 {
			t.Fatalf("expected Field=3, got %d", res1.Object.(*SimpleModel).Field)
		}

		res2, err := mgr.AUpdateOrCreate(ctx, orm.KV{"field": 4}, orm.WithDefaults(orm.KV{"field": 6}), orm.WithCreateDefaults(orm.KV{"field": 5})).Await(ctx)
		ormtest.AssertNoError(t, err)
		if !res2.Created {
			t.Fatal("expected Created=true")
		}
		if res2.Object.(*SimpleModel).Field != 5 {
			t.Fatalf("expected Field=5, got %d", res2.Object.(*SimpleModel).Field)
		}
		cnt, err = mgr.ACount(ctx).Await(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 2 {
			t.Fatalf("expected count=2, got %d", cnt)
		}
	})

	suite.RunTestCase("AsyncRelatedManagersOperationTest/test_aupdate_or_create_reverse", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, _, s1 := seedRelatedManagersData(t, ctx, db)
		rm, err := s1.RelatedmodelSet(db)
		ormtest.AssertNoError(t, err)

		res, err := rm.AUpdateOrCreate(ctx, orm.KV{}).Await(ctx)
		ormtest.AssertNoError(t, err)
		if !res.Created {
			t.Fatal("expected Created=true")
		}
		cnt, err := rm.ACount(ctx).Await(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 1 {
			t.Fatalf("expected count=1, got %d", cnt)
		}
		if res.Object.(*RelatedModel).SimpleID.V != s1.ID {
			t.Fatalf("expected SimpleID=%d, got %v", s1.ID, res.Object.(*RelatedModel).SimpleID)
		}
	})

	suite.RunTestCase("AsyncRelatedManagersOperationTest/test_aadd", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		mtm1, _, s1 := seedRelatedManagersData(t, ctx, db)
		mgr, err := mtm1.Simples(db)
		ormtest.AssertNoError(t, err)

		err = mgr.AAdd(ctx, s1).Await(ctx)
		ormtest.AssertNoError(t, err)
		got, err := mgr.AGet(ctx).Await(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, []orm.Model{got}, []orm.Model{s1})
	})

	suite.RunTestCase("AsyncRelatedManagersOperationTest/test_aadd_reverse", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, _, s1 := seedRelatedManagersData(t, ctx, db)
		r1, err := RelatedModelObjects(db).ACreate(ctx, orm.KV{}).Await(ctx)
		ormtest.AssertNoError(t, err)
		rm, err := s1.RelatedmodelSet(db)
		ormtest.AssertNoError(t, err)

		err = rm.AAddWithOptions(ctx, []orm.Model{r1}, false).Await(ctx)
		ormtest.AssertNoError(t, err)
		got, err := rm.AGet(ctx).Await(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, []orm.Model{got}, []orm.Model{r1})
	})

	suite.RunTestCase("AsyncRelatedManagersOperationTest/test_aremove", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, mtm2, s1 := seedRelatedManagersData(t, ctx, db)
		mgr, err := mtm2.Simples(db)
		ormtest.AssertNoError(t, err)

		cnt, err := mgr.ACount(ctx).Await(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 1 {
			t.Fatalf("expected count=1, got %d", cnt)
		}
		ormtest.AssertNoError(t, mgr.ARemove(ctx, s1).Await(ctx))
		cnt, err = mgr.ACount(ctx).Await(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 0 {
			t.Fatalf("expected count=0, got %d", cnt)
		}
	})

	suite.RunTestCase("AsyncRelatedManagersOperationTest/test_aremove_reverse", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, _, s1 := seedRelatedManagersData(t, ctx, db)
		r1, err := RelatedModelObjects(db).ACreate(ctx, orm.KV{"simple": s1}).Await(ctx)
		ormtest.AssertNoError(t, err)
		rm, err := s1.RelatedmodelSet(db)
		ormtest.AssertNoError(t, err)

		cnt, err := rm.ACount(ctx).Await(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 1 {
			t.Fatalf("expected count=1, got %d", cnt)
		}
		ormtest.AssertNoError(t, rm.ARemove(ctx, r1).Await(ctx))
		cnt, err = rm.ACount(ctx).Await(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 0 {
			t.Fatalf("expected count=0, got %d", cnt)
		}
	})

	suite.RunTestCase("AsyncRelatedManagersOperationTest/test_aset", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		mtm1, _, s1 := seedRelatedManagersData(t, ctx, db)
		mgr, err := mtm1.Simples(db)
		ormtest.AssertNoError(t, err)

		ormtest.AssertNoError(t, mgr.ASet(ctx, []any{s1}).Await(ctx))
		got, err := mgr.AGet(ctx).Await(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, []orm.Model{got}, []orm.Model{s1})

		ormtest.AssertNoError(t, mgr.ASet(ctx, []any{}).Await(ctx))
		cnt, err := mgr.ACount(ctx).Await(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 0 {
			t.Fatalf("expected count=0, got %d", cnt)
		}

		ormtest.AssertNoError(t, mgr.ASet(ctx, []any{s1}, orm.WithClear()).Await(ctx))
		got, err = mgr.AGet(ctx).Await(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, []orm.Model{got}, []orm.Model{s1})
	})

	suite.RunTestCase("AsyncRelatedManagersOperationTest/test_aset_reverse", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, _, s1 := seedRelatedManagersData(t, ctx, db)
		r1, err := RelatedModelObjects(db).ACreate(ctx, orm.KV{}).Await(ctx)
		ormtest.AssertNoError(t, err)
		rm, err := s1.RelatedmodelSet(db)
		ormtest.AssertNoError(t, err)

		ormtest.AssertNoError(t, rm.ASet(ctx, []orm.Model{r1}).Await(ctx))
		got, err := rm.AGet(ctx).Await(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, []orm.Model{got}, []orm.Model{r1})

		ormtest.AssertNoError(t, rm.ASet(ctx, []orm.Model{}).Await(ctx))
		cnt, err := rm.ACount(ctx).Await(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 0 {
			t.Fatalf("expected count=0, got %d", cnt)
		}

		ormtest.AssertNoError(t, rm.ASet(ctx, []orm.Model{r1}, orm.WithBulk(false), orm.WithClear()).Await(ctx))
		got, err = rm.AGet(ctx).Await(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, []orm.Model{got}, []orm.Model{r1})
	})

	suite.RunTestCase("AsyncRelatedManagersOperationTest/test_aclear", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, mtm2, _ := seedRelatedManagersData(t, ctx, db)
		mgr, err := mtm2.Simples(db)
		ormtest.AssertNoError(t, err)

		cnt, err := mgr.ACount(ctx).Await(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 1 {
			t.Fatalf("expected count=1, got %d", cnt)
		}
		ormtest.AssertNoError(t, mgr.AClear(ctx).Await(ctx))
		cnt, err = mgr.ACount(ctx).Await(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 0 {
			t.Fatalf("expected count=0, got %d", cnt)
		}
	})

	suite.RunTestCase("AsyncRelatedManagersOperationTest/test_aclear_reverse", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, _, s1 := seedRelatedManagersData(t, ctx, db)
		_, err := RelatedModelObjects(db).ACreate(ctx, orm.KV{"simple": s1}).Await(ctx)
		ormtest.AssertNoError(t, err)
		rm, err := s1.RelatedmodelSet(db)
		ormtest.AssertNoError(t, err)

		cnt, err := rm.ACount(ctx).Await(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 1 {
			t.Fatalf("expected count=1, got %d", cnt)
		}
		ormtest.AssertNoError(t, rm.AClearWithOptions(ctx, false).Await(ctx))
		cnt, err = rm.ACount(ctx).Await(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 0 {
			t.Fatalf("expected count=0, got %d", cnt)
		}
	})
}
