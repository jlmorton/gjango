package async

import (
	"testing"

	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

func TestAsyncModelMethods(t *testing.T) {
	suite := ormtest.NewSuite(t, ormtest.Config{Registry: newAsyncRegistry()})

	suite.RunTestCase("AsyncModelOperationTest/test_asave", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		s1, err := SimpleModelObjects(db).Create(ctx, orm.KV{"field": 0})
		ormtest.AssertNoError(t, err)

		s1.Field = 10
		err = orm.ASave(ctx, db, s1).Await(ctx)
		ormtest.AssertNoError(t, err)

		refetched, err := SimpleModelObjects(db).AGet(ctx).Await(ctx)
		ormtest.AssertNoError(t, err)
		if refetched.Field != 10 {
			t.Fatalf("expected Field=10, got %d", refetched.Field)
		}
	})

	suite.RunTestCase("AsyncModelOperationTest/test_adelete", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		s1, err := SimpleModelObjects(db).Create(ctx, orm.KV{"field": 0})
		ormtest.AssertNoError(t, err)

		_, err = orm.ADelete(ctx, db, s1).Await(ctx)
		ormtest.AssertNoError(t, err)

		cnt, err := SimpleModelObjects(db).ACount(ctx).Await(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 0 {
			t.Fatalf("expected count=0, got %d", cnt)
		}
	})

	suite.RunTestCase("AsyncModelOperationTest/test_arefresh_from_db", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		s1, err := SimpleModelObjects(db).Create(ctx, orm.KV{"field": 0})
		ormtest.AssertNoError(t, err)

		_, err = SimpleModelObjects(db).Filter(orm.KV{"pk": s1.PK()}).AUpdate(ctx, orm.KV{"field": 20}).Await(ctx)
		ormtest.AssertNoError(t, err)

		err = orm.ARefreshFromDB(ctx, db, s1).Await(ctx)
		ormtest.AssertNoError(t, err)
		if s1.Field != 20 {
			t.Fatalf("expected Field=20, got %d", s1.Field)
		}
	})

	suite.RunTestCase("AsyncModelOperationTest/test_arefresh_from_db_from_queryset", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		s1, err := SimpleModelObjects(db).Create(ctx, orm.KV{"field": 0})
		ormtest.AssertNoError(t, err)

		_, err = SimpleModelObjects(db).Filter(orm.KV{"pk": s1.PK()}).AUpdate(ctx, orm.KV{"field": 20}).Await(ctx)
		ormtest.AssertNoError(t, err)

		err = orm.ARefreshFromDB(ctx, db, s1, orm.WithFromQuerySet(SimpleModelObjects(db).Filter(orm.KV{"field": 0}))).Await(ctx)
		ormtest.AssertDoesNotExist(t, err)

		err = orm.ARefreshFromDB(ctx, db, s1, orm.WithFromQuerySet(SimpleModelObjects(db).Filter(orm.KV{"field__gt": 0}))).Await(ctx)
		ormtest.AssertNoError(t, err)
		if s1.Field != 20 {
			t.Fatalf("expected Field=20, got %d", s1.Field)
		}
	})
}
