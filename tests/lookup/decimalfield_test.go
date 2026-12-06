package lookup

import (
	"context"
	"testing"

	"github.com/go-django-orm/go-django-orm/orm"
	"github.com/go-django-orm/go-django-orm/ormtest"
)

func newLookupSuite(t *testing.T) *ormtest.Suite {
	t.Helper()
	reg := orm.NewRegistry()
	ormtest.AssertNoError(t, RegisterModels(reg))
	return ormtest.NewSuite(t, ormtest.Config{
		Registry: reg,
	})
}

func TestDecimalFieldLookupTests(t *testing.T) {
	suite := newLookupSuite(t)
	ctx := context.Background()
	db := suite.DB()

	p1, err := ProductObjects(db).Create(ctx, orm.KV{"name": "Product1", "qty_target": 10})
	ormtest.AssertNoError(t, err)
	_, err = StockObjects(db).Create(ctx, orm.KV{"product": p1, "qty_available": 5})
	ormtest.AssertNoError(t, err)
	_, err = StockObjects(db).Create(ctx, orm.KV{"product": p1, "qty_available": 6})
	ormtest.AssertNoError(t, err)

	p2, err := ProductObjects(db).Create(ctx, orm.KV{"name": "Product2", "qty_target": 10})
	ormtest.AssertNoError(t, err)
	_, err = StockObjects(db).Create(ctx, orm.KV{"product": p2, "qty_available": 5})
	ormtest.AssertNoError(t, err)
	_, err = StockObjects(db).Create(ctx, orm.KV{"product": p2, "qty_available": 5})
	ormtest.AssertNoError(t, err)

	p3, err := ProductObjects(db).Create(ctx, orm.KV{"name": "Product3", "qty_target": 10})
	ormtest.AssertNoError(t, err)
	_, err = StockObjects(db).Create(ctx, orm.KV{"product": p3, "qty_available": 5})
	ormtest.AssertNoError(t, err)
	_, err = StockObjects(db).Create(ctx, orm.KV{"product": p3, "qty_available": 4})
	ormtest.AssertNoError(t, err)

	baseQS := func(qdb *orm.Manager[*Product]) *orm.QuerySet[*Product] {
		return qdb.Annotate(map[string]orm.Expression{
			"qty_available_sum": orm.Sum("stock__qty_available"),
		}).Annotate(map[string]orm.Expression{
			"qty_needed": orm.F("qty_target").Sub(orm.F("qty_available_sum")),
		})
	}

	suite.RunTestCase("DecimalFieldLookupTests/test_gt", func(t *testing.T, tc *ormtest.TestCase) {
		qs := baseQS(ProductObjects(tc.DB())).Filter(orm.KV{"qty_needed__gt": 0})
		ormtest.AssertQuerySetEqual(t, tc.Ctx(), qs, []any{p3}, false)
	})

	suite.RunTestCase("DecimalFieldLookupTests/test_gte", func(t *testing.T, tc *ormtest.TestCase) {
		qs := baseQS(ProductObjects(tc.DB())).Filter(orm.KV{"qty_needed__gte": 0})
		ormtest.AssertQuerySetEqual(t, tc.Ctx(), qs, []any{p2, p3}, false)
	})

	suite.RunTestCase("DecimalFieldLookupTests/test_lt", func(t *testing.T, tc *ormtest.TestCase) {
		qs := baseQS(ProductObjects(tc.DB())).Filter(orm.KV{"qty_needed__lt": 0})
		ormtest.AssertQuerySetEqual(t, tc.Ctx(), qs, []any{p1}, false)
	})

	suite.RunTestCase("DecimalFieldLookupTests/test_lte", func(t *testing.T, tc *ormtest.TestCase) {
		qs := baseQS(ProductObjects(tc.DB())).Filter(orm.KV{"qty_needed__lte": 0})
		ormtest.AssertQuerySetEqual(t, tc.Ctx(), qs, []any{p1, p2}, false)
	})
}
