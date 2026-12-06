package async

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

func seedShortcutsData(t *testing.T, ctx context.Context, db *conn.DB) (*SimpleModel, *SimpleModel, *RelatedModel) {
	t.Helper()
	s1, err := SimpleModelObjects(db).Create(ctx, orm.KV{"field": 0})
	ormtest.AssertNoError(t, err)
	s2, err := SimpleModelObjects(db).Create(ctx, orm.KV{"field": 1})
	ormtest.AssertNoError(t, err)
	r1, err := RelatedModelObjects(db).Create(ctx, orm.KV{"simple": s1})
	ormtest.AssertNoError(t, err)
	return s1, s2, r1
}

func TestAsyncShortcuts(t *testing.T) {
	suite := ormtest.NewSuite(t, ormtest.Config{Registry: newAsyncRegistry()})

	suite.RunTestCase("GetListObjectOr404Test/test_aget_object_or_404", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		s1, s2, r1 := seedShortcutsData(t, ctx, db)

		got, err := orm.AGetObjectOr404[*SimpleModel](ctx, SimpleModelObjects(db), orm.KV{"field": 1}).Await(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, []*SimpleModel{got}, []*SimpleModel{s2})

		got, err = orm.AGetObjectOr404[*SimpleModel](ctx, SimpleModelObjects(db), orm.Q(orm.KV{"field": 0})).Await(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, []*SimpleModel{got}, []*SimpleModel{s1})

		got, err = orm.AGetObjectOr404[*SimpleModel](ctx, SimpleModelObjects(db).All(), orm.KV{"field": 1}).Await(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, []*SimpleModel{got}, []*SimpleModel{s2})

		rm, err := s1.RelatedmodelSet(db)
		ormtest.AssertNoError(t, err)
		gotRel, err := orm.AGetObjectOr404[*RelatedModel](ctx, rm, orm.KV{"pk": r1.PK()}).Await(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, []*RelatedModel{gotRel}, []*RelatedModel{r1})

		_, err = orm.AGetObjectOr404[*SimpleModel](ctx, SimpleModelObjects(db), orm.KV{"field": 2}).Await(ctx)
		if !errors.Is(err, orm.ErrHttp404) {
			t.Fatalf("expected ErrHttp404, got %v", err)
		}
		if err == nil || !strings.Contains(err.Error(), "No SimpleModel matches the given query.") {
			t.Fatalf("unexpected 404 message: %v", err)
		}
	})

	suite.RunTestCase("GetListObjectOr404Test/test_get_list_or_404", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		s1, s2, r1 := seedShortcutsData(t, ctx, db)

		got, err := orm.AGetListOr404[*SimpleModel](ctx, SimpleModelObjects(db), orm.KV{"field": 1}).Await(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, got, []*SimpleModel{s2})

		got, err = orm.AGetListOr404[*SimpleModel](ctx, SimpleModelObjects(db), orm.Q(orm.KV{"field": 0})).Await(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, got, []*SimpleModel{s1})

		got, err = orm.AGetListOr404[*SimpleModel](ctx, SimpleModelObjects(db).All(), orm.KV{"field": 1}).Await(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, got, []*SimpleModel{s2})

		rm, err := s1.RelatedmodelSet(db)
		ormtest.AssertNoError(t, err)
		gotRel, err := orm.AGetListOr404[*RelatedModel](ctx, rm, orm.KV{"pk": r1.PK()}).Await(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, gotRel, []*RelatedModel{r1})

		_, err = orm.AGetListOr404[*SimpleModel](ctx, SimpleModelObjects(db), orm.KV{"field": 2}).Await(ctx)
		if !errors.Is(err, orm.ErrHttp404) {
			t.Fatalf("expected ErrHttp404, got %v", err)
		}
		if err == nil || !strings.Contains(err.Error(), "No SimpleModel matches the given query.") {
			t.Fatalf("unexpected 404 message: %v", err)
		}
	})

	suite.RunTestCase("GetListObjectOr404Test/test_get_object_or_404_bad_class", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		_, err := orm.AGetObjectOr404[*SimpleModel](ctx, "SimpleModel", orm.KV{"field": 0}).Await(ctx)
		if !errors.Is(err, orm.ErrValueError) {
			t.Fatalf("expected ErrValueError, got %v", err)
		}
		if err == nil || !strings.Contains(err.Error(), "First argument to aget_object_or_404() must be a Model, Manager, or QuerySet") {
			t.Fatalf("unexpected error message: %v", err)
		}
	})

	suite.RunTestCase("GetListObjectOr404Test/test_get_list_or_404_bad_class", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		_, err := orm.AGetListOr404[*SimpleModel](ctx, []*SimpleModel{}, orm.KV{"field": 1}).Await(ctx)
		if !errors.Is(err, orm.ErrValueError) {
			t.Fatalf("expected ErrValueError, got %v", err)
		}
		if err == nil || !strings.Contains(err.Error(), "First argument to aget_list_or_404() must be a Model, Manager, or QuerySet") {
			t.Fatalf("unexpected error message: %v", err)
		}
	})
}
