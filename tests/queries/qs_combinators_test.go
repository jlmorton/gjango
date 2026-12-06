package queries

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

func seedCombinatorNumbers(t *testing.T, ctx context.Context, db *conn.DB) {
	t.Helper()
	objs := make([]*Number, 10)
	for i := 0; i < 10; i++ {
		n := NewNumber()
		n.Num = int64(i)
		n.OtherNum.Valid = true
		n.OtherNum.V = int64(10 - i)
		objs[i] = n
	}
	_, err := NumberObjects(db).BulkCreate(ctx, objs)
	ormtest.AssertNoError(t, err)
}

func assertNumbersEqual(t *testing.T, ctx context.Context, qs *orm.QuerySet[*Number], expected []int64, ordered ...bool) {
	t.Helper()
	ormtest.AssertQuerySetEqualTransform(t, ctx, qs, expected, func(n *Number) int64 { return n.Num }, ordered...)
}

func TestQSCombinators(t *testing.T) {
	suite := ormtest.NewSuite(t, ormtest.Config{Registry: newQueriesRegistry()})

	suite.RunTestCase("QuerySetSetOperationTests/test_simple_union", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedCombinatorNumbers(t, ctx, db)
		qs1 := NumberObjects(db).Filter(orm.KV{"num__lte": 1})
		qs2 := NumberObjects(db).Filter(orm.KV{"num__gte": 8})
		qs3 := NumberObjects(db).Filter(orm.KV{"num": 5})
		assertNumbersEqual(t, ctx, qs1.Union(qs2, qs3), []int64{0, 1, 5, 8, 9}, false)
	})

	suite.RunTestCase("QuerySetSetOperationTests/test_simple_intersection", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		if !db.Backend().Features().SupportsSelectIntersection() {
			t.Skip("backend does not support intersection")
		}
		seedCombinatorNumbers(t, ctx, db)
		qs1 := NumberObjects(db).Filter(orm.KV{"num__lte": 5})
		qs2 := NumberObjects(db).Filter(orm.KV{"num__gte": 5})
		qs3 := NumberObjects(db).Filter(orm.KV{"num__gte": 4, "num__lte": 6})
		assertNumbersEqual(t, ctx, qs1.Intersection(qs2, qs3), []int64{5}, false)
	})

	suite.RunTestCase("QuerySetSetOperationTests/test_intersection_with_values", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		if !db.Backend().Features().SupportsSelectIntersection() {
			t.Skip("backend does not support intersection")
		}
		_, err := ReservedNameObjects(db).Create(ctx, orm.KV{"name": "a", "order": 2})
		ormtest.AssertNoError(t, err)
		qs1 := ReservedNameObjects(db).All()
		rn, err := qs1.Intersection(qs1).ValuesQuery("name", "order", "id").Get(ctx)
		ormtest.AssertNoError(t, err)
		if rn["name"] != "a" || rn["order"] != int64(2) {
			t.Fatalf("unexpected values map: %+v", rn)
		}
		rows, err := qs1.Intersection(qs1).ValuesListQuery("name", "order", "id").Rows(ctx)
		ormtest.AssertNoError(t, err)
		if len(rows) != 1 || rows[0][0] != "a" || rows[0][1] != int64(2) {
			t.Fatalf("unexpected values_list rows: %+v", rows)
		}
	})

	suite.RunTestCase("QuerySetSetOperationTests/test_simple_difference", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		if !db.Backend().Features().SupportsSelectDifference() {
			t.Skip("backend does not support difference")
		}
		seedCombinatorNumbers(t, ctx, db)
		qs1 := NumberObjects(db).Filter(orm.KV{"num__lte": 5})
		qs2 := NumberObjects(db).Filter(orm.KV{"num__lte": 4})
		assertNumbersEqual(t, ctx, qs1.Difference(qs2), []int64{5}, false)
	})

	suite.RunTestCase("QuerySetSetOperationTests/test_union_distinct", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedCombinatorNumbers(t, ctx, db)
		qs1 := NumberObjects(db).All()
		qs2 := NumberObjects(db).All()
		allRows, err := qs1.UnionAll(qs2).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(allRows) != 20 {
			t.Fatalf("expected 20 rows for union(all=True), got %d", len(allRows))
		}
		distinctRows, err := qs1.Union(qs2).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(distinctRows) != 10 {
			t.Fatalf("expected 10 rows for union(all=False), got %d", len(distinctRows))
		}
	})

	suite.RunTestCase("QuerySetSetOperationTests/test_union_none", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedCombinatorNumbers(t, ctx, db)
		qs1 := NumberObjects(db).Filter(orm.KV{"num__lte": 1})
		qs2 := NumberObjects(db).Filter(orm.KV{"num__gte": 8})
		qs3 := qs1.Union(qs2)
		noneRes, err := qs3.None().Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(noneRes) != 0 {
			t.Fatalf("expected empty none(), got %d", len(noneRes))
		}
		assertNumbersEqual(t, ctx, qs3, []int64{0, 1, 8, 9}, false)
	})

	suite.RunTestCase("QuerySetSetOperationTests/test_union_none_slice", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedCombinatorNumbers(t, ctx, db)
		qs1 := NumberObjects(db).Filter(orm.KV{"num__lte": 0})
		qs2 := NumberObjects(db).None()
		qs3 := qs1.Union(qs2)
		assertNumbersEqual(t, ctx, qs3.Slice(0, 1), []int64{0})
	})

	suite.RunTestCase("QuerySetSetOperationTests/test_union_empty_slice", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedCombinatorNumbers(t, ctx, db)
		qs := NumberObjects(db).Union()
		assertNumbersEqual(t, ctx, qs.Slice(0, 1), []int64{0})
		qsAll := NumberObjects(db).UnionAll()
		assertNumbersEqual(t, ctx, qsAll.Slice(0, 1), []int64{0})
		assertNumbersEqual(t, ctx, qsAll.OrderBy("num").Offset(0), []int64{0, 1, 2, 3, 4, 5, 6, 7, 8, 9})
	})

	suite.RunTestCase("QuerySetSetOperationTests/test_union_all_none_slice", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedCombinatorNumbers(t, ctx, db)
		qs := NumberObjects(db).Filter(orm.KV{"id__in": []any{}})
		ormtest.AssertNumQueries(t, db, 0, func() {
			r1, err := qs.Union(qs).Fetch(ctx)
			ormtest.AssertNoError(t, err)
			if len(r1) != 0 {
				t.Fatalf("expected 0 rows, got %d", len(r1))
			}
			r2, err := qs.Union(qs).Slice(0, 0).Fetch(ctx)
			ormtest.AssertNoError(t, err)
			if len(r2) != 0 {
				t.Fatalf("expected 0 rows on slice(0,0), got %d", len(r2))
			}
		})
	})

	suite.RunTestCase("QuerySetSetOperationTests/test_union_empty_filter_slice", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedCombinatorNumbers(t, ctx, db)
		qs1 := NumberObjects(db).Filter(orm.KV{"num__lte": 0})
		qs2 := NumberObjects(db).Filter(orm.KV{"pk__in": []any{}})
		qs3 := qs1.Union(qs2)
		assertNumbersEqual(t, ctx, qs3.Slice(0, 1), []int64{0})
	})

	suite.RunTestCase("QuerySetSetOperationTests/test_union_slice_compound_empty", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		if !db.Backend().Features().SupportsSlicingOrderingInCompound() {
			t.Skip("backend does not support supports_slicing_ordering_in_compound")
		}
		seedCombinatorNumbers(t, ctx, db)
		qs1 := NumberObjects(db).Filter(orm.KV{"num__lte": 0}).Slice(0, 1)
		qs2 := NumberObjects(db).None()
		qs3 := qs1.Union(qs2)
		assertNumbersEqual(t, ctx, qs3.Slice(0, 1), []int64{0})
	})

	suite.RunTestCase("QuerySetSetOperationTests/test_union_combined_slice_compound_empty", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		if !db.Backend().Features().SupportsSlicingOrderingInCompound() {
			t.Skip("backend does not support supports_slicing_ordering_in_compound")
		}
		seedCombinatorNumbers(t, ctx, db)
		qs1 := NumberObjects(db).Filter(orm.KV{"num__lte": 2}).Slice(0, 3)
		qs2 := NumberObjects(db).None()
		qs3 := qs1.Union(qs2)
		assertNumbersEqual(t, ctx, qs3.OrderBy("num").Slice(2, 3), []int64{2})
	})

	suite.RunTestCase("QuerySetSetOperationTests/test_union_slice_index", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := CelebrityObjects(db).Create(ctx, orm.KV{"name": "Famous"})
		ormtest.AssertNoError(t, err)
		c1, err := CelebrityObjects(db).Create(ctx, orm.KV{"name": "Very famous"})
		ormtest.AssertNoError(t, err)

		qs1 := CelebrityObjects(db).Filter(orm.KV{"name": "nonexistent"})
		qs2 := CelebrityObjects(db).All()
		rows, err := qs1.Union(qs2).OrderBy("name").Slice(1, 2).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, rows, []*Celebrity{c1})
	})

	suite.RunTestCase("QuerySetSetOperationTests/test_union_order_with_null_first_last", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedCombinatorNumbers(t, ctx, db)
		_, err := NumberObjects(db).Filter(orm.KV{"other_num": 5}).Update(ctx, orm.KV{"other_num": nil})
		ormtest.AssertNoError(t, err)
		qs1 := NumberObjects(db).Filter(orm.KV{"num__lte": 1})
		qs2 := NumberObjects(db).Filter(orm.KV{"num__gte": 2})
		qs3 := qs1.Union(qs2)

		gotFirst, err := qs3.OrderBy(orm.F("other_num").Asc(orm.WithNullsFirst())).ValuesListFlat(ctx, "other_num")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, gotFirst, []any{nil, int64(1), int64(2), int64(3), int64(4), int64(6), int64(7), int64(8), int64(9), int64(10)})

		gotLast, err := qs3.OrderBy(orm.F("other_num").Asc(orm.WithNullsLast())).ValuesListFlat(ctx, "other_num")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, gotLast, []any{int64(1), int64(2), int64(3), int64(4), int64(6), int64(7), int64(8), int64(9), int64(10), nil})
	})

	suite.RunTestCase("QuerySetSetOperationTests/test_union_nested", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedCombinatorNumbers(t, ctx, db)
		qs1 := NumberObjects(db).All()
		qs2 := qs1.Union(qs1)
		assertNumbersEqual(t, ctx, qs1.Union(qs2), []int64{0, 1, 2, 3, 4, 5, 6, 7, 8, 9}, false)
	})

	suite.RunTestCase("QuerySetSetOperationTests/test_intersection_with_empty_qs", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		if !db.Backend().Features().SupportsSelectIntersection() {
			t.Skip("backend does not support intersection")
		}
		seedCombinatorNumbers(t, ctx, db)
		qs1 := NumberObjects(db).All()
		qs2 := NumberObjects(db).None()
		qs3 := NumberObjects(db).Filter(orm.KV{"pk__in": []any{}})
		for _, pair := range [][2]*orm.QuerySet[*Number]{
			{qs1, qs2}, {qs1, qs3}, {qs2, qs1}, {qs3, qs1}, {qs2, qs2}, {qs3, qs3},
		} {
			res, err := pair[0].Intersection(pair[1]).Fetch(ctx)
			ormtest.AssertNoError(t, err)
			if len(res) != 0 {
				t.Fatalf("expected 0 rows, got %d", len(res))
			}
		}
	})

	suite.RunTestCase("QuerySetSetOperationTests/test_difference_with_empty_qs", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		if !db.Backend().Features().SupportsSelectDifference() {
			t.Skip("backend does not support difference")
		}
		seedCombinatorNumbers(t, ctx, db)
		qs1 := NumberObjects(db).All()
		qs2 := NumberObjects(db).None()
		qs3 := NumberObjects(db).Filter(orm.KV{"pk__in": []any{}})
		for _, tcItem := range []struct {
			a, b *orm.QuerySet[*Number]
			want int
		}{
			{qs1, qs2, 10}, {qs1, qs3, 10},
			{qs2, qs1, 0}, {qs3, qs1, 0},
			{qs2, qs2, 0}, {qs3, qs3, 0},
		} {
			res, err := tcItem.a.Difference(tcItem.b).Fetch(ctx)
			ormtest.AssertNoError(t, err)
			if len(res) != tcItem.want {
				t.Fatalf("expected %d rows, got %d", tcItem.want, len(res))
			}
		}
	})

	suite.RunTestCase("QuerySetSetOperationTests/test_difference_with_values", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		if !db.Backend().Features().SupportsSelectDifference() {
			t.Skip("backend does not support difference")
		}
		_, err := ReservedNameObjects(db).Create(ctx, orm.KV{"name": "a", "order": 2})
		ormtest.AssertNoError(t, err)
		qs1 := ReservedNameObjects(db).All()
		qs2 := ReservedNameObjects(db).None()
		rn, err := qs1.Difference(qs2).ValuesQuery("name", "order", "id").Get(ctx)
		ormtest.AssertNoError(t, err)
		if rn["name"] != "a" || rn["order"] != int64(2) {
			t.Fatalf("unexpected values: %+v", rn)
		}
		rows, err := qs1.Difference(qs2).ValuesListQuery("name", "order", "id").Rows(ctx)
		ormtest.AssertNoError(t, err)
		if len(rows) != 1 || rows[0][0] != "a" || rows[0][1] != int64(2) {
			t.Fatalf("unexpected values_list: %+v", rows)
		}
	})

	suite.RunTestCase("QuerySetSetOperationTests/test_union_with_empty_qs", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedCombinatorNumbers(t, ctx, db)
		qs1 := NumberObjects(db).All()
		qs2 := NumberObjects(db).None()
		qs3 := NumberObjects(db).Filter(orm.KV{"pk__in": []any{}})
		for _, tcItem := range []struct {
			qs   *orm.QuerySet[*Number]
			want int
		}{
			{qs1.Union(qs2), 10},
			{qs2.Union(qs1), 10},
			{qs1.Union(qs3), 10},
			{qs3.Union(qs1), 10},
			{qs2.Union(qs1, qs1, qs1), 10},
			{qs2.UnionAll(qs1, qs1), 20},
			{qs2.Union(qs2), 0},
			{qs3.Union(qs3), 0},
		} {
			res, err := tcItem.qs.Fetch(ctx)
			ormtest.AssertNoError(t, err)
			if len(res) != tcItem.want {
				t.Fatalf("expected %d rows, got %d", tcItem.want, len(res))
			}
		}
	})

	suite.RunTestCase("QuerySetSetOperationTests/test_empty_qs_union_with_ordered_qs", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedCombinatorNumbers(t, ctx, db)
		qs1 := NumberObjects(db).OrderBy("num")
		qs2 := NumberObjects(db).None().Union(qs1).OrderBy("num")
		r1, err := qs1.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		r2, err := qs2.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, r2, r1)
	})

	suite.RunTestCase("QuerySetSetOperationTests/test_limits", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedCombinatorNumbers(t, ctx, db)
		qs1 := NumberObjects(db).All()
		qs2 := NumberObjects(db).All()
		res, err := qs1.Union(qs2).Slice(0, 2).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(res) != 2 {
			t.Fatalf("expected 2 rows, got %d", len(res))
		}
	})

	suite.RunTestCase("QuerySetSetOperationTests/test_ordering", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedCombinatorNumbers(t, ctx, db)
		qs1 := NumberObjects(db).Filter(orm.KV{"num__lte": 1})
		qs2 := NumberObjects(db).Filter(orm.KV{"num__gte": 2, "num__lte": 3})
		assertNumbersEqual(t, ctx, qs1.Union(qs2).OrderBy("-num"), []int64{3, 2, 1, 0})
	})

	suite.RunTestCase("QuerySetSetOperationTests/test_ordering_by_alias", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedCombinatorNumbers(t, ctx, db)
		qs1 := NumberObjects(db).Filter(orm.KV{"num__lte": 1}).ValuesQueryExpr(nil, map[string]orm.Expression{"alias": orm.F("num")})
		qs2 := NumberObjects(db).Filter(orm.KV{"num__gte": 2, "num__lte": 3}).ValuesQueryExpr(nil, map[string]orm.Expression{"alias": orm.F("num")})
		rows, err := qs1.Union(qs2).OrderBy("-alias").Maps(ctx)
		ormtest.AssertNoError(t, err)
		got := make([]int64, len(rows))
		for i, r := range rows {
			got[i] = r["alias"].(int64)
		}
		ormtest.AssertValuesEqual(t, got, []int64{3, 2, 1, 0})
	})

	suite.RunTestCase("QuerySetSetOperationTests/test_ordering_by_f_expression", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedCombinatorNumbers(t, ctx, db)
		qs1 := NumberObjects(db).Filter(orm.KV{"num__lte": 1})
		qs2 := NumberObjects(db).Filter(orm.KV{"num__gte": 2, "num__lte": 3})
		assertNumbersEqual(t, ctx, qs1.Union(qs2).OrderBy(orm.F("num").Desc()), []int64{3, 2, 1, 0})
	})

	suite.RunTestCase("QuerySetSetOperationTests/test_ordering_by_f_expression_and_alias", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedCombinatorNumbers(t, ctx, db)
		qs1 := NumberObjects(db).Filter(orm.KV{"num__lte": 1}).ValuesQueryExpr(nil, map[string]orm.Expression{"alias": orm.F("other_num")})
		qs2 := NumberObjects(db).Filter(orm.KV{"num__gte": 2, "num__lte": 3}).ValuesQueryExpr(nil, map[string]orm.Expression{"alias": orm.F("other_num")})
		rows, err := qs1.Union(qs2).OrderBy(orm.F("alias").Desc()).Maps(ctx)
		ormtest.AssertNoError(t, err)
		got := make([]any, len(rows))
		for i, r := range rows {
			got[i] = r["alias"]
		}
		ormtest.AssertValuesEqual(t, got, []any{int64(10), int64(9), int64(8), int64(7)})

		_, err = NumberObjects(db).Create(ctx, orm.KV{"num": -1})
		ormtest.AssertNoError(t, err)
		rows2, err := qs1.Union(qs2).OrderBy(orm.F("alias").Desc(orm.WithNullsLast())).Maps(ctx)
		ormtest.AssertNoError(t, err)
		got2 := make([]any, len(rows2))
		for i, r := range rows2 {
			got2[i] = r["alias"]
		}
		ormtest.AssertValuesEqual(t, got2, []any{int64(10), int64(9), int64(8), int64(7), nil})
	})

	suite.RunTestCase("QuerySetSetOperationTests/test_union_with_values", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := ReservedNameObjects(db).Create(ctx, orm.KV{"name": "a", "order": 2})
		ormtest.AssertNoError(t, err)
		qs1 := ReservedNameObjects(db).All()
		rn, err := qs1.Union(qs1).ValuesQuery("name", "order", "id").Get(ctx)
		ormtest.AssertNoError(t, err)
		if rn["name"] != "a" || rn["order"] != int64(2) {
			t.Fatalf("unexpected values: %+v", rn)
		}
		rows, err := qs1.Union(qs1).ValuesListQuery("name", "order", "id").Rows(ctx)
		ormtest.AssertNoError(t, err)
		if len(rows) != 1 || rows[0][0] != "a" || rows[0][1] != int64(2) {
			t.Fatalf("unexpected values_list: %+v", rows)
		}
		rows2, err := qs1.Union(qs1).ValuesListQuery("order").Rows(ctx)
		ormtest.AssertNoError(t, err)
		if len(rows2) != 1 || !reflect.DeepEqual(rows2[0], []any{int64(2)}) {
			t.Fatalf("unexpected values_list('order'): %+v", rows2)
		}
	})

	suite.RunTestCase("QuerySetSetOperationTests/test_union_with_two_annotated_values_list", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedCombinatorNumbers(t, ctx, db)
		qs1 := NumberObjects(db).Filter(orm.KV{"num": 1}).
			Annotate(map[string]orm.Expression{"count": orm.NewValue(0, orm.NewIntegerField(""))}).
			ValuesListQuery("num", "count")
		qs2 := NumberObjects(db).Filter(orm.KV{"num": 2}).
			ValuesQuery("pk").
			Annotate(map[string]orm.Expression{"count": orm.F("num")}).
			Annotate(map[string]orm.Expression{"num": orm.NewValue(1, orm.NewIntegerField(""))}).
			ValuesListQuery("num", "count")
		rows, err := qs1.Union(qs2).Rows(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, rows, [][]any{{int64(1), int64(0)}, {int64(1), int64(2)}}, false)
	})

	suite.RunTestCase("QuerySetSetOperationTests/test_union_with_field_and_annotation_values", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedCombinatorNumbers(t, ctx, db)
		qs1 := NumberObjects(db).Filter(orm.KV{"num": 1}).
			Annotate(map[string]orm.Expression{"zero": orm.NewValue(0, orm.NewIntegerField(""))}).
			ValuesListQuery("num", "zero")
		qs2 := NumberObjects(db).Filter(orm.KV{"num": 2}).
			Annotate(map[string]orm.Expression{"zero": orm.NewValue(0, orm.NewIntegerField(""))}).
			ValuesListQuery("zero", "num")
		rows, err := qs1.Union(qs2).Rows(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, rows, [][]any{{int64(1), int64(0)}, {int64(0), int64(2)}}, false)
	})

	suite.RunTestCase("QuerySetSetOperationTests/test_union_with_extra_and_values_list", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedCombinatorNumbers(t, ctx, db)
		qs1 := NumberObjects(db).Filter(orm.KV{"num": 1}).
			Extra(map[string]string{"count": "0"}).
			ValuesListQuery("num", "count")
		qs2 := NumberObjects(db).Filter(orm.KV{"num": 2}).
			Extra(map[string]string{"count": "1"}).
			ValuesListQuery("num", "count")
		rows, err := qs1.Union(qs2).Rows(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, rows, [][]any{{int64(1), int64(0)}, {int64(2), int64(1)}}, false)
	})

	suite.RunTestCase("QuerySetSetOperationTests/test_union_with_values_list_on_annotated_and_unannotated", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedCombinatorNumbers(t, ctx, db)
		_, err := ReservedNameObjects(db).Create(ctx, orm.KV{"name": "rn1", "order": 1})
		ormtest.AssertNoError(t, err)
		qs1 := NumberObjects(db).Annotate(map[string]orm.Expression{
			"has_reserved_name": orm.NewExists(ReservedNameObjects(db).Filter(orm.KV{"order": orm.OuterRef("num")}).RawQuery()),
		}).Filter(orm.KV{"has_reserved_name": true})
		qs2 := NumberObjects(db).Filter(orm.KV{"num": 9})
		got, err := qs1.Union(qs2).ValuesListQuery("num").Flat(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, got, []any{int64(1), int64(9)}, false)
	})

	suite.RunTestCase("QuerySetSetOperationTests/test_union_with_values_list_and_order", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		for _, item := range []struct {
			name  string
			order int64
		}{
			{"rn1", 7}, {"rn2", 5}, {"rn0", 6}, {"rn9", -1},
		} {
			_, err := ReservedNameObjects(db).Create(ctx, orm.KV{"name": item.name, "order": item.order})
			ormtest.AssertNoError(t, err)
		}
		qs1 := ReservedNameObjects(db).Filter(orm.KV{"order__gte": 6})
		qs2 := ReservedNameObjects(db).Filter(orm.KV{"order__lte": 5})
		unionQS := qs1.Union(qs2)
		for _, tcCase := range []struct {
			vqs  *orm.ValuesQuerySet
			want []any
		}{
			{unionQS.OrderBy("-pk").ValuesListQuery("order"), []any{int64(-1), int64(6), int64(5), int64(7)}},
			{unionQS.OrderBy("pk").ValuesListQuery("order"), []any{int64(7), int64(5), int64(6), int64(-1)}},
			{unionQS.ValuesListQuery("order").OrderBy("-pk"), []any{int64(-1), int64(6), int64(5), int64(7)}},
			{unionQS.ValuesListQuery("order").OrderBy("pk"), []any{int64(7), int64(5), int64(6), int64(-1)}},
			{unionQS.OrderBy("-name", "pk").ValuesListQuery("order"), []any{int64(-1), int64(5), int64(7), int64(6)}},
			{unionQS.ValuesListQuery("order").OrderBy("-name", "pk"), []any{int64(-1), int64(5), int64(7), int64(6)}},
		} {
			got, err := tcCase.vqs.Flat(ctx)
			ormtest.AssertNoError(t, err)
			ormtest.AssertValuesEqual(t, got, tcCase.want)
		}
	})

	suite.RunTestCase("QuerySetSetOperationTests/test_union_with_values_list_and_order_on_annotation", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedCombinatorNumbers(t, ctx, db)
		qs1 := NumberObjects(db).Annotate(map[string]orm.Expression{
			"annotation": orm.NewValue(-1),
			"multiplier": orm.F("annotation"),
		}).Filter(orm.KV{"num__gte": 6})
		qs2 := NumberObjects(db).Annotate(map[string]orm.Expression{
			"annotation": orm.NewValue(2),
			"multiplier": orm.F("annotation"),
		}).Filter(orm.KV{"num__lte": 5})

		got1, err := qs1.Union(qs2).OrderBy("annotation", "num").ValuesListQuery("num").Flat(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, got1, []any{int64(6), int64(7), int64(8), int64(9), int64(0), int64(1), int64(2), int64(3), int64(4), int64(5)})

		rows2, err := qs1.Union(qs2).OrderBy(orm.F("annotation").Mul(orm.F("multiplier")), "num").ValuesQuery("num").Maps(ctx)
		ormtest.AssertNoError(t, err)
		got2 := make([]int64, len(rows2))
		for i, r := range rows2 {
			got2[i] = r["num"].(int64)
		}
		ormtest.AssertValuesEqual(t, got2, []int64{6, 7, 8, 9, 0, 1, 2, 3, 4, 5})
	})

	suite.RunTestCase("QuerySetSetOperationTests/test_order_by_annotation_transform", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedCombinatorNumbers(t, ctx, db)
		qs1 := NumberObjects(db).Annotate(map[string]orm.Expression{"annotation": orm.NewValue(1, orm.NewIntegerField(""))})
		qs2 := NumberObjects(db).Annotate(map[string]orm.Expression{"annotation": orm.NewValue(2, orm.NewIntegerField(""))})
		_, err := qs1.Union(qs2).OrderBy("annotation__mod2").Fetch(ctx)
		if err == nil {
			t.Fatal("expected error ordering combined query by annotation transform")
		}
	})

	suite.RunTestCase("QuerySetSetOperationTests/test_union_with_select_related_and_order", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		e1, err := ExtraInfoObjects(db).Create(ctx, orm.KV{"value": 7, "info": "e1"})
		ormtest.AssertNoError(t, err)
		a1, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "a1", "num": 1, "extra": e1})
		ormtest.AssertNoError(t, err)
		a2, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "a2", "num": 3, "extra": e1})
		ormtest.AssertNoError(t, err)
		_, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "a3", "num": 2, "extra": e1})
		ormtest.AssertNoError(t, err)

		baseQS := AuthorObjects(db).SelectRelated("extra").OrderBy()
		qs1 := baseQS.Filter(orm.KV{"name": "a1"})
		qs2 := baseQS.Filter(orm.KV{"name": "a2"})
		got, err := qs1.Union(qs2).OrderBy("pk").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, got, []*Author{a1, a2})
	})

	suite.RunTestCase("QuerySetSetOperationTests/test_union_with_select_related_and_first", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		if !db.Backend().Features().SupportsSlicingOrderingInCompound() {
			t.Skip("backend does not support supports_slicing_ordering_in_compound")
		}
		e1, err := ExtraInfoObjects(db).Create(ctx, orm.KV{"value": 7, "info": "e1"})
		ormtest.AssertNoError(t, err)
		a1, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "a1", "num": 1, "extra": e1})
		ormtest.AssertNoError(t, err)
		_, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "a2", "num": 3, "extra": e1})
		ormtest.AssertNoError(t, err)

		baseQS := AuthorObjects(db).SelectRelated("extra").OrderBy()
		qs1 := baseQS.Filter(orm.KV{"name": "a1"})
		qs2 := baseQS.Filter(orm.KV{"name": "a2"})
		got, err := qs1.Union(qs2).OrderBy("name").First(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, []*Author{got}, []*Author{a1})
	})

	suite.RunTestCase("QuerySetSetOperationTests/test_union_with_first", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		e1, err := ExtraInfoObjects(db).Create(ctx, orm.KV{"value": 7, "info": "e1"})
		ormtest.AssertNoError(t, err)
		a1, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "a1", "num": 1, "extra": e1})
		ormtest.AssertNoError(t, err)
		baseQS := AuthorObjects(db).OrderBy()
		qs1 := baseQS.Filter(orm.KV{"name": "a1"})
		qs2 := baseQS.Filter(orm.KV{"name": "a2"})
		got, err := qs1.Union(qs2).First(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, []*Author{got}, []*Author{a1})
	})

	suite.RunTestCase("QuerySetSetOperationTests/test_union_multiple_models_with_values_list_and_order", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		rn, err := ReservedNameObjects(db).Create(ctx, orm.KV{"name": "rn1", "order": 0})
		ormtest.AssertNoError(t, err)
		qs1 := orm.NewQuerySet[orm.Model](db, CelebrityMeta)
		qs2 := orm.NewQuerySet[orm.Model](db, ReservedNameMeta)
		got, err := qs1.Union(qs2).OrderBy("name").ValuesListQuery("pk").Flat(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, got, []any{rn.ID})
	})

	suite.RunTestCase("QuerySetSetOperationTests/test_union_multiple_models_with_values_list_and_order_by_extra_select", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		rn, err := ReservedNameObjects(db).Create(ctx, orm.KV{"name": "rn1", "order": 0})
		ormtest.AssertNoError(t, err)
		qs1 := orm.NewQuerySet[orm.Model](db, CelebrityMeta).Extra(map[string]string{"extra_name": "name"})
		qs2 := orm.NewQuerySet[orm.Model](db, ReservedNameMeta).Extra(map[string]string{"extra_name": "name"})
		got, err := qs1.Union(qs2).OrderBy("extra_name").ValuesListQuery("pk").Flat(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, got, []any{rn.ID})
	})

	suite.RunTestCase("QuerySetSetOperationTests/test_union_multiple_models_with_values_list_and_annotations", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := ReservedNameObjects(db).Create(ctx, orm.KV{"name": "rn1", "order": 10})
		ormtest.AssertNoError(t, err)
		_, err = CelebrityObjects(db).Create(ctx, orm.KV{"name": "c1"})
		ormtest.AssertNoError(t, err)

		qs1 := orm.NewQuerySet[orm.Model](db, ReservedNameMeta).
			Annotate(map[string]orm.Expression{"row_type": orm.NewValue("rn")}).
			ValuesListQuery("name", "order", "row_type")
		qs2 := orm.NewQuerySet[orm.Model](db, CelebrityMeta).
			Annotate(map[string]orm.Expression{
				"row_type": orm.NewValue("cb"),
				"order":    orm.NewValue(-10),
			}).
			ValuesListQuery("name", "order", "row_type")
		rows, err := qs1.Union(qs2).OrderBy("order").Rows(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, rows, [][]any{{"c1", int64(-10), "cb"}, {"rn1", int64(10), "rn"}})
	})

	suite.RunTestCase("QuerySetSetOperationTests/test_union_multiple_models_with_values_list_and_datetime_annotations", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		genX := time.Date(1966, 6, 6, 0, 0, 0, 0, time.UTC)
		genY := time.Date(1991, 10, 10, 0, 0, 0, 0, time.UTC)
		_, err := ArticleObjects(db).Create(ctx, orm.KV{"name": "Bellatrix", "created": genX})
		ormtest.AssertNoError(t, err)
		_, err = ReservedNameObjects(db).Create(ctx, orm.KV{"name": "Rigel", "order": 2})
		ormtest.AssertNoError(t, err)

		qs1 := orm.NewQuerySet[orm.Model](db, ArticleMeta).
			Annotate(map[string]orm.Expression{"order": orm.NewValue(1)}).
			ValuesListQuery("name", "created", "order")
		qs2 := orm.NewQuerySet[orm.Model](db, ReservedNameMeta).
			Annotate(map[string]orm.Expression{"created": orm.Cast(orm.NewValue(genY), orm.NewDateTimeField(""))}).
			ValuesListQuery("name", "created", "order")
		rows, err := qs1.Union(qs2).OrderBy("order").Rows(ctx)
		ormtest.AssertNoError(t, err)
		if len(rows) != 2 || rows[0][0] != "Bellatrix" || rows[1][0] != "Rigel" {
			t.Fatalf("unexpected rows: %+v", rows)
		}
	})

	suite.RunTestCase("QuerySetSetOperationTests/test_union_multiple_models_with_values_and_datetime_annotations", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		genX := time.Date(1966, 6, 6, 0, 0, 0, 0, time.UTC)
		genY := time.Date(1991, 10, 10, 0, 0, 0, 0, time.UTC)
		_, err := ArticleObjects(db).Create(ctx, orm.KV{"name": "Bellatrix", "created": genX})
		ormtest.AssertNoError(t, err)
		_, err = ReservedNameObjects(db).Create(ctx, orm.KV{"name": "Rigel", "order": 2})
		ormtest.AssertNoError(t, err)

		qs1 := orm.NewQuerySet[orm.Model](db, ArticleMeta).
			ValuesQueryExpr([]string{"name", "created", "order"}, map[string]orm.Expression{"order": orm.NewValue(1)})
		qs2 := orm.NewQuerySet[orm.Model](db, ReservedNameMeta).
			ValuesQueryExpr([]string{"name", "created", "order"}, map[string]orm.Expression{"created": orm.Cast(orm.NewValue(genY), orm.NewDateTimeField(""))})
		rows, err := qs1.Union(qs2).OrderBy("order").Maps(ctx)
		ormtest.AssertNoError(t, err)
		if len(rows) != 2 || rows[0]["name"] != "Bellatrix" || rows[1]["name"] != "Rigel" {
			t.Fatalf("unexpected maps: %+v", rows)
		}
	})

	suite.RunTestCase("QuerySetSetOperationTests/test_union_in_subquery", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedCombinatorNumbers(t, ctx, db)
		for _, it := range []struct {
			n string
			o int64
		}{{"rn1", 8}, {"rn2", 1}, {"rn3", 5}} {
			_, err := ReservedNameObjects(db).Create(ctx, orm.KV{"name": it.n, "order": it.o})
			ormtest.AssertNoError(t, err)
		}
		qs1 := NumberObjects(db).Filter(orm.KV{"num__gt": 7, "num": orm.OuterRef("order")})
		qs2 := NumberObjects(db).Filter(orm.KV{"num__lt": 2, "num": orm.OuterRef("order")})
		got, err := ReservedNameObjects(db).Annotate(map[string]orm.Expression{
			"number": orm.NewSubquery(qs1.Union(qs2).ValuesQuery("num").RawQuery()),
		}).Filter(orm.KV{"number__isnull": false}).ValuesListFlat(ctx, "order")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, got, []any{int64(8), int64(1)}, false)
	})

	suite.RunTestCase("QuerySetSetOperationTests/test_intersection_in_nested_subquery", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		if !db.Backend().Features().SupportsSelectIntersection() {
			t.Skip("backend does not support intersection")
		}
		tag, err := TagObjects(db).Create(ctx, orm.KV{"name": "tag"})
		ormtest.AssertNoError(t, err)
		note, err := NoteObjects(db).Create(ctx, orm.KV{"tag": tag})
		ormtest.AssertNoError(t, err)
		ann, err := AnnotationObjects(db).Create(ctx, orm.KV{"tag": tag})
		ormtest.AssertNoError(t, err)

		tagsBase := TagObjects(db).OrderBy()
		tags := tagsBase.Filter(orm.KV{"id": orm.OuterRef("tag_id")}).Intersection(
			tagsBase.Filter(orm.KV{"id": orm.OuterRef(orm.OuterRef("tag_id"))}),
		)
		qs := NoteObjects(db).Filter(orm.Q(orm.NewExists(
			AnnotationObjects(db).Filter(
				orm.Q(orm.NewExists(tags.RawQuery())),
				orm.KV{"notes__in": orm.OuterRef("pk")},
			).RawQuery(),
		)))
		first1, err := qs.First(ctx)
		ormtest.AssertNoError(t, err)
		if first1 != nil {
			t.Fatalf("expected nil, got %+v", first1)
		}
		notesMgr, err := ann.Notes(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, notesMgr.Add(ctx, note))
		first2, err := qs.First(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, []*Note{first2}, []*Note{note})
	})

	suite.RunTestCase("QuerySetSetOperationTests/test_union_in_subquery_related_outerref", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		e1, err := ExtraInfoObjects(db).Create(ctx, orm.KV{"value": 7, "info": "e3"})
		ormtest.AssertNoError(t, err)
		e2, err := ExtraInfoObjects(db).Create(ctx, orm.KV{"value": 5, "info": "e2"})
		ormtest.AssertNoError(t, err)
		e3, err := ExtraInfoObjects(db).Create(ctx, orm.KV{"value": 1, "info": "e1"})
		ormtest.AssertNoError(t, err)
		_, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "a1", "num": 1, "extra": e1})
		ormtest.AssertNoError(t, err)
		_, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "a2", "num": 3, "extra": e2})
		ormtest.AssertNoError(t, err)
		_, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "a3", "num": 2, "extra": e3})
		ormtest.AssertNoError(t, err)

		qs1 := ExtraInfoObjects(db).OrderBy().Filter(orm.KV{"value": orm.OuterRef("num")})
		qs2 := ExtraInfoObjects(db).OrderBy().Filter(orm.KV{"value__lt": orm.OuterRef("extra__value")})
		qs := AuthorObjects(db).Annotate(map[string]orm.Expression{
			"info": orm.NewSubquery(qs1.Union(qs2).ValuesQuery("info").Slice(0, 1).RawQuery()),
		}).Filter(orm.KV{"info__isnull": false})

		got1, err := qs.ValuesListFlat(ctx, "name")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, got1, []any{"a1", "a2"}, false)

		got2, err := qs.ValuesListFlat(ctx, "name")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, got2, []any{"a1", "a2"}, false)
	})

	suite.RunTestCase("QuerySetSetOperationTests/test_union_in_with_ordering", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		if !db.Backend().Features().SupportsSlicingOrderingInCompound() {
			t.Skip("backend does not support supports_slicing_ordering_in_compound")
		}
		seedCombinatorNumbers(t, ctx, db)
		qs1 := NumberObjects(db).Filter(orm.KV{"num__gt": 7}).OrderBy("num")
		qs2 := NumberObjects(db).Filter(orm.KV{"num__lt": 2}).OrderBy("num")
		assertNumbersEqual(t, ctx, NumberObjects(db).Exclude(orm.KV{"id__in": qs1.Union(qs2).ValuesQuery("id")}), []int64{2, 3, 4, 5, 6, 7}, false)
	})

	suite.RunTestCase("QuerySetSetOperationTests/test_union_in_with_ordering_and_slice", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		feat := db.Backend().Features()
		if !feat.SupportsSlicingOrderingInCompound() || db.Backend().Vendor() == "mysql" {
			t.Skip("backend does not support supports_slicing_ordering_in_compound and allow_sliced_subqueries_with_in")
		}
		seedCombinatorNumbers(t, ctx, db)
		qs1 := NumberObjects(db).Filter(orm.KV{"num__gt": 7}).OrderBy("num").Slice(0, 1)
		qs2 := NumberObjects(db).Filter(orm.KV{"num__lt": 2}).OrderBy("-num").Slice(0, 1)
		assertNumbersEqual(t, ctx, NumberObjects(db).Exclude(orm.KV{"id__in": qs1.Union(qs2).ValuesQuery("id")}), []int64{0, 2, 3, 4, 5, 6, 7, 9}, false)
	})

	suite.RunTestCase("QuerySetSetOperationTests/test_count_union", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedCombinatorNumbers(t, ctx, db)
		qs1 := NumberObjects(db).Filter(orm.KV{"num__lte": 1}).ValuesQuery("num")
		qs2 := NumberObjects(db).Filter(orm.KV{"num__gte": 2, "num__lte": 3}).ValuesQuery("num")
		cnt, err := qs1.Union(qs2).Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 4 {
			t.Fatalf("expected count=4, got %d", cnt)
		}
	})

	suite.RunTestCase("QuerySetSetOperationTests/test_count_union_empty_result", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		qs := NumberObjects(db).Filter(orm.KV{"pk__in": []any{}})
		cnt, err := qs.Union(qs).Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 0 {
			t.Fatalf("expected count=0, got %d", cnt)
		}
	})

	suite.RunTestCase("QuerySetSetOperationTests/test_count_union_with_select_related", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		e1, err := ExtraInfoObjects(db).Create(ctx, orm.KV{"value": 1, "info": "e1"})
		ormtest.AssertNoError(t, err)
		_, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "a1", "num": 1, "extra": e1})
		ormtest.AssertNoError(t, err)
		qs := AuthorObjects(db).SelectRelated("extra").OrderBy()
		cnt, err := qs.Union(qs).Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 1 {
			t.Fatalf("expected count=1, got %d", cnt)
		}
	})

	suite.RunTestCase("QuerySetSetOperationTests/test_count_difference", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		if !db.Backend().Features().SupportsSelectDifference() {
			t.Skip("backend does not support difference")
		}
		seedCombinatorNumbers(t, ctx, db)
		qs1 := NumberObjects(db).Filter(orm.KV{"num__lt": 10})
		qs2 := NumberObjects(db).Filter(orm.KV{"num__lt": 9})
		cnt, err := qs1.Difference(qs2).Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 1 {
			t.Fatalf("expected count=1, got %d", cnt)
		}
	})

	suite.RunTestCase("QuerySetSetOperationTests/test_count_intersection", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		if !db.Backend().Features().SupportsSelectIntersection() {
			t.Skip("backend does not support intersection")
		}
		seedCombinatorNumbers(t, ctx, db)
		qs1 := NumberObjects(db).Filter(orm.KV{"num__gte": 5})
		qs2 := NumberObjects(db).Filter(orm.KV{"num__lte": 5})
		cnt, err := qs1.Intersection(qs2).Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 1 {
			t.Fatalf("expected count=1, got %d", cnt)
		}
	})

	suite.RunTestCase("QuerySetSetOperationTests/test_exists_union", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedCombinatorNumbers(t, ctx, db)
		qs1 := NumberObjects(db).Filter(orm.KV{"num__gte": 5})
		qs2 := NumberObjects(db).Filter(orm.KV{"num__lte": 5})
		queries := ormtest.CaptureQueries(t, db, func() {
			ok, err := qs1.Union(qs2).Exists(ctx)
			ormtest.AssertNoError(t, err)
			if !ok {
				t.Fatal("expected exists=true")
			}
		})
		if len(queries) != 1 {
			t.Fatalf("expected 1 query, got %d", len(queries))
		}
		if !strings.Contains(queries[0].SQL, "LIMIT 1") {
			t.Fatalf("expected LIMIT 1 in SQL %q", queries[0].SQL)
		}
	})

	suite.RunTestCase("QuerySetSetOperationTests/test_exists_union_empty_result", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		qs := NumberObjects(db).Filter(orm.KV{"pk__in": []any{}})
		ok, err := qs.Union(qs).Exists(ctx)
		ormtest.AssertNoError(t, err)
		if ok {
			t.Fatal("expected exists=false")
		}
	})

	suite.RunTestCase("QuerySetSetOperationTests/test_exists_intersection", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		if !db.Backend().Features().SupportsSelectIntersection() {
			t.Skip("backend does not support intersection")
		}
		seedCombinatorNumbers(t, ctx, db)
		qs1 := NumberObjects(db).Filter(orm.KV{"num__gt": 5})
		qs2 := NumberObjects(db).Filter(orm.KV{"num__lt": 5})
		ok1, err := qs1.Intersection(qs1).Exists(ctx)
		ormtest.AssertNoError(t, err)
		if !ok1 {
			t.Fatal("expected exists=true")
		}
		ok2, err := qs1.Intersection(qs2).Exists(ctx)
		ormtest.AssertNoError(t, err)
		if ok2 {
			t.Fatal("expected exists=false")
		}
	})

	suite.RunTestCase("QuerySetSetOperationTests/test_exists_difference", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		if !db.Backend().Features().SupportsSelectDifference() {
			t.Skip("backend does not support difference")
		}
		seedCombinatorNumbers(t, ctx, db)
		qs1 := NumberObjects(db).Filter(orm.KV{"num__gte": 5})
		qs2 := NumberObjects(db).Filter(orm.KV{"num__gte": 3})
		ok1, err := qs1.Difference(qs2).Exists(ctx)
		ormtest.AssertNoError(t, err)
		if ok1 {
			t.Fatal("expected exists=false")
		}
		ok2, err := qs2.Difference(qs1).Exists(ctx)
		ormtest.AssertNoError(t, err)
		if !ok2 {
			t.Fatal("expected exists=true")
		}
	})

	suite.RunTestCase("QuerySetSetOperationTests/test_get_union", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedCombinatorNumbers(t, ctx, db)
		qs := NumberObjects(db).Filter(orm.KV{"num": 2})
		n, err := qs.Union(qs).Get(ctx)
		ormtest.AssertNoError(t, err)
		if n.Num != 2 {
			t.Fatalf("expected num=2, got %d", n.Num)
		}
	})

	suite.RunTestCase("QuerySetSetOperationTests/test_get_difference", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		if !db.Backend().Features().SupportsSelectDifference() {
			t.Skip("backend does not support difference")
		}
		seedCombinatorNumbers(t, ctx, db)
		qs1 := NumberObjects(db).All()
		qs2 := NumberObjects(db).Exclude(orm.KV{"num": 2})
		n, err := qs1.Difference(qs2).Get(ctx)
		ormtest.AssertNoError(t, err)
		if n.Num != 2 {
			t.Fatalf("expected num=2, got %d", n.Num)
		}
	})

	suite.RunTestCase("QuerySetSetOperationTests/test_get_intersection", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		if !db.Backend().Features().SupportsSelectIntersection() {
			t.Skip("backend does not support intersection")
		}
		seedCombinatorNumbers(t, ctx, db)
		qs1 := NumberObjects(db).All()
		qs2 := NumberObjects(db).Filter(orm.KV{"num": 2})
		n, err := qs1.Intersection(qs2).Get(ctx)
		ormtest.AssertNoError(t, err)
		if n.Num != 2 {
			t.Fatalf("expected num=2, got %d", n.Num)
		}
	})

	suite.RunTestCase("QuerySetSetOperationTests/test_ordering_subqueries", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		if !db.Backend().Features().SupportsSlicingOrderingInCompound() {
			t.Skip("backend does not support supports_slicing_ordering_in_compound")
		}
		seedCombinatorNumbers(t, ctx, db)
		qs1 := NumberObjects(db).OrderBy("num").Slice(0, 2)
		qs2 := NumberObjects(db).OrderBy("-num").Slice(0, 2)
		assertNumbersEqual(t, ctx, qs1.Union(qs2).OrderBy("-num").Slice(0, 4), []int64{9, 8, 1, 0})
	})

	suite.RunTestCase("QuerySetSetOperationTests/test_unsupported_ordering_slicing_raises_db_error", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		if db.Backend().Features().SupportsSlicingOrderingInCompound() {
			t.Skip("backend supports supports_slicing_ordering_in_compound")
		}
		seedCombinatorNumbers(t, ctx, db)
		qs1 := NumberObjects(db).All()
		qs2 := NumberObjects(db).All()
		qs3 := NumberObjects(db).All()

		_, err := qs1.Union(qs2.Slice(0, 10)).Fetch(ctx)
		if !errors.Is(err, dberr.ErrDatabase) || !strings.Contains(err.Error(), "LIMIT/OFFSET not allowed in subqueries of compound statements") {
			t.Fatalf("expected LIMIT/OFFSET DatabaseError, got %v", err)
		}
		_, err = qs1.OrderBy("id").Union(qs2).Fetch(ctx)
		if !errors.Is(err, dberr.ErrDatabase) || !strings.Contains(err.Error(), "ORDER BY not allowed in subqueries of compound statements") {
			t.Fatalf("expected ORDER BY DatabaseError, got %v", err)
		}
		_, err = qs1.Union(qs2).OrderBy("id").Union(qs3).Fetch(ctx)
		if !errors.Is(err, dberr.ErrDatabase) || !strings.Contains(err.Error(), "ORDER BY not allowed in subqueries of compound statements") {
			t.Fatalf("expected ORDER BY DatabaseError on nested union, got %v", err)
		}
	})

	suite.RunTestCase("QuerySetSetOperationTests/test_unsupported_intersection_raises_db_error", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		if db.Backend().Features().SupportsSelectIntersection() {
			t.Skip("backend supports supports_select_intersection")
		}
		qs1 := NumberObjects(db).All()
		qs2 := NumberObjects(db).All()
		_, err := qs1.Intersection(qs2).Fetch(ctx)
		if !errors.Is(err, dberr.ErrNotSupported) {
			t.Fatalf("expected NotSupportedError, got %v", err)
		}
	})

	suite.RunTestCase("QuerySetSetOperationTests/test_combining_multiple_models", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedCombinatorNumbers(t, ctx, db)
		_, err := ReservedNameObjects(db).Create(ctx, orm.KV{"name": "99 little bugs", "order": 99})
		ormtest.AssertNoError(t, err)
		qs1 := orm.NewQuerySet[orm.Model](db, NumberMeta).Filter(orm.KV{"num": 1}).ValuesListQuery("num")
		qs2 := orm.NewQuerySet[orm.Model](db, ReservedNameMeta).ValuesListQuery("order")
		got, err := qs1.Union(qs2).OrderBy("num").Flat(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, got, []any{int64(1), int64(99)})
	})

	suite.RunTestCase("QuerySetSetOperationTests/test_order_raises_on_non_selected_column", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedCombinatorNumbers(t, ctx, db)
		qs1 := NumberObjects(db).Filter().
			Annotate(map[string]orm.Expression{"annotation": orm.NewValue(1, orm.NewIntegerField(""))}).
			ValuesQueryExpr([]string{"annotation"}, map[string]orm.Expression{"num2": orm.F("num")})
		qs2 := NumberObjects(db).Filter().ValuesQuery("id", "num")

		_, err := qs1.Union(qs2).OrderBy("annotation").Maps(ctx)
		ormtest.AssertNoError(t, err)
		_, err = qs1.Union(qs2).OrderBy("num2").Maps(ctx)
		ormtest.AssertNoError(t, err)

		for _, badOrder := range []any{"id", "num", orm.F("num"), orm.F("num").Desc()} {
			err := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
				_, e := qs1.Union(qs2).OrderBy(badOrder).Maps(txCtx)
				return e
			})
			if !errors.Is(err, dberr.ErrDatabase) || !strings.Contains(err.Error(), "ORDER BY term does not match any column in the result set") {
				t.Fatalf("order=%v: expected ORDER BY mismatch DatabaseError, got %v", badOrder, err)
			}
		}

		_, err = qs2.Union(qs1).OrderBy("num").Maps(ctx)
		ormtest.AssertNoError(t, err)
	})

	suite.RunTestCase("QuerySetSetOperationTests/test_qs_with_subcompound_qs", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		feat := db.Backend().Features()
		if !feat.SupportsSelectDifference() || !feat.SupportsSelectIntersection() {
			t.Skip("backend does not support difference and intersection")
		}
		seedCombinatorNumbers(t, ctx, db)
		qs1 := NumberObjects(db).All()
		qs2 := NumberObjects(db).Intersection(NumberObjects(db).Filter(orm.KV{"num__gt": 1}))
		cnt, err := qs1.Difference(qs2).Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 2 {
			t.Fatalf("expected count=2, got %d", cnt)
		}
	})

	suite.RunTestCase("QuerySetSetOperationTests/test_order_by_same_type", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedCombinatorNumbers(t, ctx, db)
		qs := NumberObjects(db).All()
		union := qs.Union(qs)
		assertNumbersEqual(t, ctx, union.OrderBy("num"), []int64{0, 1, 2, 3, 4, 5, 6, 7, 8, 9})
		assertNumbersEqual(t, ctx, union.OrderBy("other_num"), []int64{9, 8, 7, 6, 5, 4, 3, 2, 1, 0})
	})

	suite.RunTestCase("QuerySetSetOperationTests/test_unsupported_operations_on_combined_qs", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedCombinatorNumbers(t, ctx, db)
		qs := NumberObjects(db).All()
		feat := db.Backend().Features()
		combinators := []string{"union"}
		if feat.SupportsSelectDifference() {
			combinators = append(combinators, "difference")
		}
		if feat.SupportsSelectIntersection() {
			combinators = append(combinators, "intersection")
		}

		combine := func(comb string) *orm.QuerySet[*Number] {
			switch comb {
			case "union":
				return qs.Union(qs)
			case "difference":
				return qs.Difference(qs)
			default:
				return qs.Intersection(qs)
			}
		}

		firstObj, err := NumberObjects(db).First(ctx)
		ormtest.AssertNoError(t, err)

		for _, comb := range combinators {
			cqs := combine(comb)
			ops := []struct {
				name string
				fn   func() error
			}{
				{"alias", func() error { return cqs.Alias(map[string]orm.Expression{"a": orm.F("num")}).Err() }},
				{"annotate", func() error { return cqs.Annotate(map[string]orm.Expression{"a": orm.F("num")}).Err() }},
				{"defer", func() error { return cqs.Defer("num").Err() }},
				{"delete", func() error { _, _, e := cqs.Delete(ctx); return e }},
				{"distinct", func() error { return cqs.Distinct().Err() }},
				{"exclude", func() error { return cqs.Exclude(orm.KV{"num": 1}).Err() }},
				{"extra", func() error { return cqs.Extra(map[string]string{"a": "1"}).Err() }},
				{"filter", func() error { return cqs.Filter(orm.KV{"num": 1}).Err() }},
				{"only", func() error { return cqs.Only("num").Err() }},
				{"prefetch_related", func() error { return cqs.PrefetchRelated("id").Err() }},
				{"select_related", func() error { return cqs.SelectRelated("id").Err() }},
				{"update", func() error { _, e := cqs.Update(ctx, orm.KV{"num": 1}); return e }},
				{"contains", func() error { _, e := cqs.Contains(ctx, firstObj); return e }},
			}
			for _, op := range ops {
				gotErr := op.fn()
				expected := fmt.Sprintf("Calling QuerySet.%s() after %s() is not supported.", op.name, comb)
				if !errors.Is(gotErr, dberr.ErrNotSupported) || !strings.Contains(gotErr.Error(), expected) {
					t.Fatalf("%s/%s: expected NotSupportedError %q, got %v", comb, op.name, expected, gotErr)
				}
			}
		}
	})

	suite.RunTestCase("QuerySetSetOperationTests/test_get_with_filters_unsupported_on_combined_qs", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedCombinatorNumbers(t, ctx, db)
		qs := NumberObjects(db).All()
		feat := db.Backend().Features()
		combinators := []string{"union"}
		if feat.SupportsSelectDifference() {
			combinators = append(combinators, "difference")
		}
		if feat.SupportsSelectIntersection() {
			combinators = append(combinators, "intersection")
		}
		for _, comb := range combinators {
			var cqs *orm.QuerySet[*Number]
			switch comb {
			case "union":
				cqs = qs.Union(qs)
			case "difference":
				cqs = qs.Difference(qs)
			case "intersection":
				cqs = qs.Intersection(qs)
			}
			_, err := cqs.Get(ctx, orm.KV{"num": 2})
			expected := fmt.Sprintf("Calling QuerySet.get(...) with filters after %s() is not supported.", comb)
			if !errors.Is(err, dberr.ErrNotSupported) || !strings.Contains(err.Error(), expected) {
				t.Fatalf("%s: expected NotSupportedError %q, got %v", comb, expected, err)
			}
		}
	})

	suite.RunTestCase("QuerySetSetOperationTests/test_operator_on_combined_qs_error", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedCombinatorNumbers(t, ctx, db)
		qs := NumberObjects(db).All()
		feat := db.Backend().Features()
		combinators := []string{"union"}
		if feat.SupportsSelectDifference() {
			combinators = append(combinators, "difference")
		}
		if feat.SupportsSelectIntersection() {
			combinators = append(combinators, "intersection")
		}
		for _, comb := range combinators {
			var cqs *orm.QuerySet[*Number]
			switch comb {
			case "union":
				cqs = qs.Union(qs)
			case "difference":
				cqs = qs.Difference(qs)
			case "intersection":
				cqs = qs.Intersection(qs)
			}
			for _, op := range []struct {
				sym string
				fn  func(a, b *orm.QuerySet[*Number]) *orm.QuerySet[*Number]
			}{
				{"|", func(a, b *orm.QuerySet[*Number]) *orm.QuerySet[*Number] { return a.Or(b) }},
				{"&", func(a, b *orm.QuerySet[*Number]) *orm.QuerySet[*Number] { return a.And(b) }},
				{"^", func(a, b *orm.QuerySet[*Number]) *orm.QuerySet[*Number] { return a.Xor(b) }},
			} {
				e1 := op.fn(qs, cqs).Err()
				e2 := op.fn(cqs, qs).Err()
				expected := fmt.Sprintf("Cannot use %s operator with combined queryset.", op.sym)
				if e1 == nil || !strings.Contains(e1.Error(), expected) {
					t.Fatalf("%s/%s (qs op cqs): expected %q, got %v", comb, op.sym, expected, e1)
				}
				if e2 == nil || !strings.Contains(e2.Error(), expected) {
					t.Fatalf("%s/%s (cqs op qs): expected %q, got %v", comb, op.sym, expected, e2)
				}
			}
		}
	})
}
