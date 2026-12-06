package extra_regress

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

func toInt64Val(v any) int64 {
	switch x := v.(type) {
	case int64:
		return x
	case int32:
		return int64(x)
	case int:
		return int64(x)
	default:
		panic(fmt.Sprintf("unexpected integer type %T (%v)", v, v))
	}
}

// TestExtraRegressTests ports Django's ExtraRegressTests (12 tests).
func TestExtraRegressTests(t *testing.T) {
	suite := ormtest.NewSuite(t, ormtest.Config{
		Models: []*orm.ModelMeta{
			AuthUserMeta,
			OrderMeta,
			RevisionableModelMeta,
			TestObjectMeta,
		},
	})

	ctx := context.Background()
	db := suite.DB()
	u, err := AuthUserObjects(db).Create(ctx, orm.KV{
		"username": "fred",
		"password": "secret",
		"email":    "fred@example.com",
	})
	ormtest.AssertNoError(t, err)

	suite.RunTestCase("ExtraRegressTests/test_regression_7314_7372", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()

		rm, err := RevisionableModelObjects(db).Create(ctx, orm.KV{
			"title": "First Revision",
			"when":  time.Date(2008, 9, 28, 10, 30, 0, 0, time.UTC),
		})
		ormtest.AssertNoError(t, err)
		rmBase, err := rm.Base(ctx, db)
		ormtest.AssertNoError(t, err)
		if rm.PK() != rmBase.PK() {
			t.Fatalf("expected rm.pk == rm.base.pk (%v vs %v)", rm.PK(), rmBase.PK())
		}

		rm2 := rm.NewRevision()
		rm2.Title = "Second Revision"
		rm.When = time.Date(2008, 9, 28, 14, 25, 0, 0, time.UTC)
		ormtest.AssertNoError(t, rm2.Save(ctx, db))

		rm2Base, err := rm2.Base(ctx, db)
		ormtest.AssertNoError(t, err)
		if rm2.Title != "Second Revision" || rm2Base.Title != "First Revision" {
			t.Fatalf("unexpected titles: %q, %q", rm2.Title, rm2Base.Title)
		}
		if rm2.PK() == rm.PK() || rm2Base.PK() != rm.PK() {
			t.Fatalf("unexpected PKs: rm=%v rm2=%v rm2.base=%v", rm.PK(), rm2.PK(), rm2Base.PK())
		}

		tbl := RevisionableModelMeta.DBTable
		qs := RevisionableModelObjects(db).ExtraOpts(orm.ExtraArgs{
			Where: []string{
				fmt.Sprintf("%s.id IN (SELECT MAX(rev.id) FROM %s rev GROUP BY rev.base_id)", tbl, tbl),
			},
		})
		pairTransform := func(r *RevisionableModel) [2]string {
			b, err := r.Base(ctx, db)
			ormtest.AssertNoError(t, err)
			return [2]string{r.Title, b.Title}
		}
		ormtest.AssertQuerySetEqualTransform(t, ctx, qs, [][2]string{{"Second Revision", "First Revision"}}, pairTransform)

		qs2 := RevisionableModelObjects(db).Filter(orm.KV{"title__contains": "Revision"})
		ormtest.AssertQuerySetEqualTransform(t, ctx, qs2, [][2]string{
			{"First Revision", "First Revision"},
			{"Second Revision", "First Revision"},
		}, pairTransform, false)

		ormtest.AssertQuerySetEqualTransform(t, ctx, qs.And(qs2), [][2]string{{"Second Revision", "First Revision"}}, pairTransform, false)
	})

	suite.RunTestCase("ExtraRegressTests/test_extra_stay_tied", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		qs := AuthUserObjects(db).ExtraOpts(orm.ExtraArgs{
			Select:       map[string]string{"alpha": "CAST(? AS BIGINT)", "beta": "2", "gamma": "CAST(? AS BIGINT)"},
			SelectParams: []any{int64(1), int64(3)},
		})
		qs = qs.Extra(map[string]string{"beta": "4"})
		qs = qs.Extra(map[string]string{"alpha": "CAST(? AS BIGINT)"}, int64(5))
		vals, err := qs.Filter(orm.KV{"id": u.ID}).Values(ctx, "alpha", "beta", "gamma")
		ormtest.AssertNoError(t, err)
		if len(vals) != 1 || toInt64Val(vals[0]["alpha"]) != 5 || toInt64Val(vals[0]["beta"]) != 4 || toInt64Val(vals[0]["gamma"]) != 3 {
			t.Fatalf("unexpected values: %v", vals)
		}
	})

	suite.RunTestCase("ExtraRegressTests/test_regression_7957", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		res1, err := AuthUserObjects(db).Extra(map[string]string{"alpha": "CAST(? AS BIGINT)"}, int64(1)).Extra(map[string]string{"beta": "CAST(? AS BIGINT)"}, int64(2)).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		a1, _ := res1[0].State().GetExtra("alpha")
		if toInt64Val(a1) != 1 {
			t.Fatalf("expected alpha == 1, got %v", a1)
		}

		res2, err := AuthUserObjects(db).Extra(map[string]string{"beta": "CAST(? AS BIGINT)"}, int64(1)).Extra(map[string]string{"alpha": "CAST(? AS BIGINT)"}, int64(2)).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		a2, _ := res2[0].State().GetExtra("alpha")
		if toInt64Val(a2) != 2 {
			t.Fatalf("expected alpha == 2, got %v", a2)
		}
	})

	suite.RunTestCase("ExtraRegressTests/test_regression_7961", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		got, err := AuthUserObjects(db).Extra(map[string]string{"alpha": "?"}, int64(-6)).Filter(orm.KV{"id": u.ID}).ValuesListFlat(ctx, "id")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, got, []any{u.ID})
	})

	suite.RunTestCase("ExtraRegressTests/test_regression_8063", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		qs := AuthUserObjects(db).ExtraOpts(orm.ExtraArgs{
			Where:  []string{"id=?"},
			Params: []any{u.ID},
		})
		got1, err := qs.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, got1, []*AuthUser{u})

		got2, err := qs.Slice(0, 1).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, got2, []*AuthUser{u})
	})

	suite.RunTestCase("ExtraRegressTests/test_regression_8039", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		qs := OrderObjects(db).ExtraOpts(orm.ExtraArgs{
			Where:  []string{"username=?"},
			Params: []any{"fred"},
			Tables: []string{"auth_user"},
		}).OrderBy("created_by")
		ormtest.AssertQuerySetEqual(t, ctx, qs, []any{})
	})

	suite.RunTestCase("ExtraRegressTests/test_regression_8819", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		got1, err := AuthUserObjects(db).Filter(orm.KV{"pk": u.ID}).Extra(map[string]string{"extra_field": "1"}).Distinct().Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, got1, []*AuthUser{u})

		got2, err := AuthUserObjects(db).Filter(orm.KV{"pk": u.ID}).ExtraWithOrderBy(map[string]string{"extra_field": "1"}, []string{"extra_field"}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, got2, []*AuthUser{u})

		got3, err := AuthUserObjects(db).Filter(orm.KV{"pk": u.ID}).ExtraWithOrderBy(map[string]string{"extra_field": "1"}, []string{"extra_field"}).Distinct().Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, got3, []*AuthUser{u})
	})

	suite.RunTestCase("ExtraRegressTests/test_dates_query", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := RevisionableModelObjects(db).Create(ctx, orm.KV{
			"title": "First Revision",
			"when":  time.Date(2008, 9, 28, 10, 30, 0, 0, time.UTC),
		})
		ormtest.AssertNoError(t, err)
		got, err := RevisionableModelObjects(db).Extra(map[string]string{"the_answer": "id"}).Datetimes(ctx, "when", "month", "ASC", nil)
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, got, []time.Time{time.Date(2008, 9, 1, 0, 0, 0, 0, time.UTC)})
	})

	suite.RunTestCase("ExtraRegressTests/test_values_with_extra", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		obj, err := TestObjectObjects(db).Create(ctx, orm.KV{"first": "first", "second": "second", "third": "third"})
		ormtest.AssertNoError(t, err)
		extraSel := map[string]string{"foo": "first", "bar": "second", "whiz": "third"}

		wantAllMap := []map[string]any{{
			"bar":    "second",
			"third":  "third",
			"second": "second",
			"whiz":   "third",
			"foo":    "first",
			"id":     obj.PK(),
			"first":  "first",
		}}
		v1, err := TestObjectObjects(db).Extra(extraSel).Values(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, v1, wantAllMap)

		v2, err := TestObjectObjects(db).ValuesQuery().Extra(extraSel).Maps(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, v2, wantAllMap)

		v3, err := TestObjectObjects(db).Extra(extraSel).Values(ctx, "first", "second")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, v3, []map[string]any{{"second": "second", "first": "first"}})

		v4, err := TestObjectObjects(db).ValuesQuery("first", "second").Extra(extraSel).Maps(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, v4, []map[string]any{{"second": "second", "first": "first"}})

		v5, err := TestObjectObjects(db).Extra(extraSel).Values(ctx, "first", "second", "foo")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, v5, []map[string]any{{"second": "second", "foo": "first", "first": "first"}})

		v6, err := TestObjectObjects(db).Extra(extraSel).Values(ctx, "foo", "whiz")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, v6, []map[string]any{{"foo": "first", "whiz": "third"}})

		// values_list
		// Note: ExtraSelectOrder is sorted alphabetically: bar, foo, whiz
		vl1, err := TestObjectObjects(db).Extra(extraSel).ValuesList(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, vl1, [][]any{{obj.PK(), "first", "second", "third", "second", "first", "third"}})

		vl2, err := TestObjectObjects(db).ValuesListQuery().Extra(extraSel).Rows(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, vl2, [][]any{{obj.PK(), "first", "second", "third", "second", "first", "third"}})

		vl3, err := TestObjectObjects(db).Extra(extraSel).ValuesList(ctx, "first", "second")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, vl3, [][]any{{"first", "second"}})

		vl4, err := TestObjectObjects(db).ValuesListQuery("first", "second").Extra(extraSel).Rows(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, vl4, [][]any{{"first", "second"}})

		vl5, err := TestObjectObjects(db).Extra(extraSel).ValuesListFlat(ctx, "second")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, vl5, []any{"second"})

		vl6, err := TestObjectObjects(db).Extra(extraSel).ValuesList(ctx, "first", "second", "whiz")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, vl6, [][]any{{"first", "second", "third"}})

		vl7, err := TestObjectObjects(db).Extra(extraSel).ValuesList(ctx, "foo", "whiz")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, vl7, [][]any{{"first", "third"}})

		vl8, err := TestObjectObjects(db).Extra(extraSel).ValuesListFlat(ctx, "whiz")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, vl8, []any{"third"})

		vl9, err := TestObjectObjects(db).Extra(extraSel).ValuesList(ctx, "whiz", "foo")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, vl9, [][]any{{"third", "first"}})

		vl10, err := TestObjectObjects(db).Extra(extraSel).ValuesList(ctx, "first", "id")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, vl10, [][]any{{"first", obj.PK()}})

		vl11, err := TestObjectObjects(db).Extra(extraSel).ValuesList(ctx, "whiz", "first", "bar", "id")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, vl11, [][]any{{"third", "first", "second", obj.PK()}})
	})

	suite.RunTestCase("ExtraRegressTests/test_regression_10847", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		obj, err := TestObjectObjects(db).Create(ctx, orm.KV{"first": "first", "second": "second", "third": "third"})
		ormtest.AssertNoError(t, err)

		v1, err := TestObjectObjects(db).Extra(map[string]string{"extra": "1"}).Values(ctx, "pk")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, v1, []map[string]any{{"pk": obj.PK()}})

		ormtest.AssertQuerySetEqual(t, ctx,
			TestObjectObjects(db).Filter(orm.KV{"pk__in": TestObjectObjects(db).Extra(map[string]string{"extra": "1"}).ValuesQuery("pk")}),
			[]any{obj},
		)

		v2, err := TestObjectObjects(db).ValuesQuery("pk").Extra(map[string]string{"extra": "1"}).Maps(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, v2, []map[string]any{{"pk": obj.PK()}})

		ormtest.AssertQuerySetEqual(t, ctx,
			TestObjectObjects(db).Filter(orm.KV{"pk__in": TestObjectObjects(db).ValuesQuery("pk").Extra(map[string]string{"extra": "1"})}),
			[]any{obj},
		)

		ormtest.AssertQuerySetEqual(t, ctx,
			TestObjectObjects(db).Filter(orm.KV{"pk": obj.PK()}).Or(TestObjectObjects(db).ExtraOpts(orm.ExtraArgs{Where: []string{"id > ?"}, Params: []any{obj.PK()}})),
			[]any{obj},
		)
	})

	suite.RunTestCase("ExtraRegressTests/test_regression_17877", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		t1, err := TestObjectObjects(db).Create(ctx, orm.KV{"first": "a", "second": "a", "third": "a"})
		ormtest.AssertNoError(t, err)
		t2, err := TestObjectObjects(db).Create(ctx, orm.KV{"first": "b", "second": "a", "third": "a"})
		ormtest.AssertNoError(t, err)
		for _, kv := range []orm.KV{
			{"first": "a", "second": "a", "third": "b"},
			{"first": "b", "second": "a", "third": "b"},
			{"first": "b", "second": "b", "third": "a"},
			{"first": "a", "second": "b", "third": "b"},
		} {
			_, err := TestObjectObjects(db).Create(ctx, kv)
			ormtest.AssertNoError(t, err)
		}

		qs := TestObjectObjects(db).ExtraOpts(orm.ExtraArgs{
			Where: []string{"first = 'a' OR second = 'a'", "third = 'a'"},
		})
		ormtest.AssertQuerySetEqual(t, ctx, qs, []any{t1, t2}, false)
	})

	suite.RunTestCase("ExtraRegressTests/test_extra_values_distinct_ordering", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		t1, err := TestObjectObjects(db).Create(ctx, orm.KV{"first": "a", "second": "a", "third": "a"})
		ormtest.AssertNoError(t, err)
		t2, err := TestObjectObjects(db).Create(ctx, orm.KV{"first": "a", "second": "b", "third": "b"})
		ormtest.AssertNoError(t, err)

		qs := TestObjectObjects(db).Extra(map[string]string{"second_extra": "second"}).ValuesListQuery("id").Distinct()

		got1, err := qs.OrderBy("second_extra").Flat(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, got1, []any{t1.PK(), t2.PK()})

		got2, err := qs.OrderBy("-second_extra").Flat(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, got2, []any{t2.PK(), t1.PK()})

		got3, err := qs.OrderBy("-second_extra").ValuesQuery("first").Rows(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, got3, [][]any{{"a"}, {"a"}})
	})
}
