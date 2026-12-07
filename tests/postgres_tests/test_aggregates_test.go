package postgres_tests

import (
	"context"
	"math"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

// TestAggregates ports postgres_tests/test_aggregates.py (77 tests).
func TestAggregates(t *testing.T) {
	suite := setupPostgresSuite(t)
	tc := suite.TestCase(t)

	seedGeneral := func(t *testing.T, ctx context.Context, db *conn.DB) []*AggregateTestModel {
		t.Helper()
		bTrue, bFalse := true, false
		i0, i1, i2 := int64(0), int64(1), int64(2)
		objs := []*AggregateTestModel{
			{CharField: "Foo1", TextField: "Text1", IntegerField: &i0, BooleanField: &bTrue},
			{CharField: "Foo2", TextField: "Text2", IntegerField: &i1, BooleanField: &bFalse, JSONField: map[string]any{"lang": "pl"}},
			{CharField: "Foo4", TextField: "Text4", IntegerField: &i2, BooleanField: &bFalse, JSONField: map[string]any{"lang": "en"}},
			{CharField: "Foo3", TextField: "Text3", IntegerField: &i0, BooleanField: &bTrue, JSONField: map[string]any{"breed": "collie"}},
		}
		for _, o := range objs {
			o.State().Adding = true
		}
		created, err := orm.Objects[*AggregateTestModel](db, AggregateTestModelMeta).BulkCreate(ctx, objs)
		ormtest.AssertNoError(t, err)
		return created
	}

	seedStats := func(t *testing.T, ctx context.Context, db *conn.DB) {
		t.Helper()
		for i, pair := range [][2]int64{{1, 3}, {2, 2}, {3, 1}} {
			rel, err := orm.Objects[*AggregateTestModel](db, AggregateTestModelMeta).Create(ctx, orm.KV{"integer_field": int64(i)})
			ormtest.AssertNoError(t, err)
			_, err = orm.Objects[*StatTestModel](db, StatTestModelMeta).Create(ctx, orm.KV{
				"int1":          pair[0],
				"int2":          pair[1],
				"related_field": rel,
			})
			ormtest.AssertNoError(t, err)
		}
	}

	// =========================================================================
	// TestGeneralAggregate (52)
	// =========================================================================

	tc.RunCtx("TestGeneralAggregate/test_empty_result_set", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		aggs := []orm.Expression{
			orm.ArrayAgg("char_field"),
			orm.ArrayAgg("integer_field"),
			orm.ArrayAgg("boolean_field"),
			orm.BitAnd("integer_field"),
			orm.BitOr("integer_field"),
			orm.BoolAnd("boolean_field"),
			orm.BoolOr("boolean_field"),
			orm.JSONBAgg("integer_field"),
			orm.StringAgg("char_field", ";"),
			orm.BitXor("integer_field"),
		}
		for _, agg := range aggs {
			ormtest.AssertNumQueries(t, db, 0, func() {
				res, err := orm.Objects[*AggregateTestModel](db, AggregateTestModelMeta).None().Aggregate(ctx, map[string]orm.Expression{"aggregation": agg})
				ormtest.AssertNoError(t, err)
				if res["aggregation"] != nil {
					t.Fatalf("None().Aggregate(%v) = %v, want nil", agg, res["aggregation"])
				}
			})
			ormtest.AssertNumQueries(t, db, 1, func() {
				res, err := orm.Objects[*AggregateTestModel](db, AggregateTestModelMeta).Aggregate(ctx, map[string]orm.Expression{"aggregation": agg})
				ormtest.AssertNoError(t, err)
				if res["aggregation"] != nil {
					t.Fatalf("Empty.Aggregate(%v) = %v, want nil", agg, res["aggregation"])
				}
			})
		}
	})

	tc.RunCtx("TestGeneralAggregate/test_default_argument", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		cases := []struct {
			agg  orm.Expression
			want any
		}{
			{orm.ArrayAgg("char_field", orm.WithAggDefault([]string{"<empty>"})), []any{"<empty>"}},
			{orm.ArrayAgg("integer_field", orm.WithAggDefault([]int64{0})), []any{int64(0)}},
			{orm.ArrayAgg("boolean_field", orm.WithAggDefault([]bool{false})), []any{false}},
			{orm.BitAnd("integer_field", orm.WithAggDefault(0)), int64(0)},
			{orm.BitOr("integer_field", orm.WithAggDefault(0)), int64(0)},
			{orm.BoolAnd("boolean_field", orm.WithAggDefault(false)), false},
			{orm.BoolOr("boolean_field", orm.WithAggDefault(false)), false},
			{orm.JSONBAgg("integer_field", orm.WithAggDefault([]any{"<empty>"})), []any{"<empty>"}},
			{orm.JSONBAgg("integer_field", orm.WithAggDefault(&orm.Value{BaseExpression: orm.BaseExpression{OutputField: orm.NewJSONField("")}, Val: []any{"<empty>"}})), []any{"<empty>"}},
			{orm.StringAgg("char_field", ";", orm.WithAggDefault("<empty>")), "<empty>"},
			{orm.StringAgg("char_field", ";", orm.WithAggDefault(orm.NewValue("<empty>"))), "<empty>"},
			{orm.BitXor("integer_field", orm.WithAggDefault(0)), int64(0)},
		}
		for i, c := range cases {
			ormtest.AssertNumQueries(t, db, 0, func() {
				res, err := orm.Objects[*AggregateTestModel](db, AggregateTestModelMeta).None().Aggregate(ctx, map[string]orm.Expression{"aggregation": c.agg})
				ormtest.AssertNoError(t, err)
				if !aggEqual(res["aggregation"], c.want) {
					t.Fatalf("case %d None: got %#v, want %#v", i, res["aggregation"], c.want)
				}
			})
			ormtest.AssertNumQueries(t, db, 1, func() {
				res, err := orm.Objects[*AggregateTestModel](db, AggregateTestModelMeta).Aggregate(ctx, map[string]orm.Expression{"aggregation": c.agg})
				ormtest.AssertNoError(t, err)
				if !aggEqual(res["aggregation"], c.want) {
					t.Fatalf("case %d Empty: got %#v, want %#v", i, res["aggregation"], c.want)
				}
			})
		}
	})

	tc.RunCtx("TestGeneralAggregate/test_ordering_warns_of_deprecation", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		seedGeneral(t, ctx, db)
		res, err := orm.Objects[*AggregateTestModel](db, AggregateTestModelMeta).Aggregate(ctx, map[string]orm.Expression{
			"arrayagg": orm.ArrayAgg("integer_field", orm.WithOrderBy(orm.F("integer_field").Desc())),
		})
		ormtest.AssertNoError(t, err)
		if !aggEqual(res["arrayagg"], []any{int64(2), int64(1), int64(0), int64(0)}) {
			t.Fatalf("got %v", res)
		}
	})

	tc.RunCtx("TestGeneralAggregate/test_ordering_and_order_by_causes_error", func(t *testing.T, _ context.Context, _ *conn.DB) {
		agg := orm.StringAgg("char_field", "'", orm.WithOrderBy("char_field"))
		if agg.Err != nil {
			t.Fatalf("unexpected err: %v", agg.Err)
		}
	})

	tc.RunCtx("TestGeneralAggregate/test_array_agg_charfield", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		seedGeneral(t, ctx, db)
		res, err := orm.Objects[*AggregateTestModel](db, AggregateTestModelMeta).Aggregate(ctx, map[string]orm.Expression{
			"arrayagg": orm.ArrayAgg("char_field"),
		})
		ormtest.AssertNoError(t, err)
		if !aggEqual(res["arrayagg"], []any{"Foo1", "Foo2", "Foo4", "Foo3"}) {
			t.Fatalf("got %v", res)
		}
	})

	tc.RunCtx("TestGeneralAggregate/test_array_agg_charfield_order_by", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		seedGeneral(t, ctx, db)
		cases := []struct {
			order []any
			want  []any
		}{
			{[]any{orm.F("char_field").Desc()}, []any{"Foo4", "Foo3", "Foo2", "Foo1"}},
			{[]any{orm.F("char_field").Asc()}, []any{"Foo1", "Foo2", "Foo3", "Foo4"}},
			{[]any{orm.F("char_field")}, []any{"Foo1", "Foo2", "Foo3", "Foo4"}},
			{[]any{orm.F("boolean_field"), orm.F("char_field").Desc()}, []any{"Foo4", "Foo2", "Foo3", "Foo1"}},
			{[]any{"char_field"}, []any{"Foo1", "Foo2", "Foo3", "Foo4"}},
			{[]any{"-char_field"}, []any{"Foo4", "Foo3", "Foo2", "Foo1"}},
			{[]any{orm.Concat("char_field", orm.NewValue("@"))}, []any{"Foo1", "Foo2", "Foo3", "Foo4"}},
			{[]any{orm.Concat("char_field", orm.NewValue("@")).Desc()}, []any{"Foo4", "Foo3", "Foo2", "Foo1"}},
			{[]any{orm.Substr("char_field", 1, 1), orm.F("integer_field"), orm.Substr("char_field", 4, 1).Desc()}, []any{"Foo3", "Foo1", "Foo2", "Foo4"}},
		}
		for i, c := range cases {
			res, err := orm.Objects[*AggregateTestModel](db, AggregateTestModelMeta).Aggregate(ctx, map[string]orm.Expression{
				"arrayagg": orm.ArrayAgg("char_field", orm.WithOrderBy(c.order...)),
			})
			ormtest.AssertNoError(t, err)
			if !aggEqual(res["arrayagg"], c.want) {
				t.Fatalf("case %d got %v, want %v", i, res["arrayagg"], c.want)
			}
		}
	})

	tc.RunCtx("TestGeneralAggregate/test_array_agg_integerfield", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		seedGeneral(t, ctx, db)
		res, err := orm.Objects[*AggregateTestModel](db, AggregateTestModelMeta).Aggregate(ctx, map[string]orm.Expression{
			"arrayagg": orm.ArrayAgg("integer_field"),
		})
		ormtest.AssertNoError(t, err)
		if !aggEqual(res["arrayagg"], []any{int64(0), int64(1), int64(2), int64(0)}) {
			t.Fatalf("got %v", res)
		}
	})

	tc.RunCtx("TestGeneralAggregate/test_array_agg_integerfield_order_by", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		seedGeneral(t, ctx, db)
		res, err := orm.Objects[*AggregateTestModel](db, AggregateTestModelMeta).Aggregate(ctx, map[string]orm.Expression{
			"arrayagg": orm.ArrayAgg("integer_field", orm.WithOrderBy(orm.F("integer_field").Desc())),
		})
		ormtest.AssertNoError(t, err)
		if !aggEqual(res["arrayagg"], []any{int64(2), int64(1), int64(0), int64(0)}) {
			t.Fatalf("got %v", res)
		}
	})

	tc.RunCtx("TestGeneralAggregate/test_array_agg_booleanfield", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		seedGeneral(t, ctx, db)
		res, err := orm.Objects[*AggregateTestModel](db, AggregateTestModelMeta).Aggregate(ctx, map[string]orm.Expression{
			"arrayagg": orm.ArrayAgg("boolean_field"),
		})
		ormtest.AssertNoError(t, err)
		if !aggEqual(res["arrayagg"], []any{true, false, false, true}) {
			t.Fatalf("got %v", res)
		}
	})

	tc.RunCtx("TestGeneralAggregate/test_array_agg_booleanfield_order_by", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		seedGeneral(t, ctx, db)
		cases := []struct {
			order any
			want  []any
		}{
			{orm.F("boolean_field").Asc(), []any{false, false, true, true}},
			{orm.F("boolean_field").Desc(), []any{true, true, false, false}},
			{orm.F("boolean_field"), []any{false, false, true, true}},
		}
		for i, c := range cases {
			res, err := orm.Objects[*AggregateTestModel](db, AggregateTestModelMeta).Aggregate(ctx, map[string]orm.Expression{
				"arrayagg": orm.ArrayAgg("boolean_field", orm.WithOrderBy(c.order)),
			})
			ormtest.AssertNoError(t, err)
			if !aggEqual(res["arrayagg"], c.want) {
				t.Fatalf("case %d got %v, want %v", i, res["arrayagg"], c.want)
			}
		}
	})

	tc.RunCtx("TestGeneralAggregate/test_array_agg_jsonfield", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		seedGeneral(t, ctx, db)
		res, err := orm.Objects[*AggregateTestModel](db, AggregateTestModelMeta).Aggregate(ctx, map[string]orm.Expression{
			"arrayagg": orm.ArrayAgg(
				orm.KeyTransform("lang", "json_field"),
				orm.WithFilter(orm.Q(orm.KV{"json_field__lang__isnull": false})),
			),
		})
		ormtest.AssertNoError(t, err)
		if !aggEqual(res["arrayagg"], []any{"pl", "en"}) {
			t.Fatalf("got %v", res)
		}
	})

	tc.RunCtx("TestGeneralAggregate/test_array_agg_jsonfield_order_by", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		seedGeneral(t, ctx, db)
		res, err := orm.Objects[*AggregateTestModel](db, AggregateTestModelMeta).Aggregate(ctx, map[string]orm.Expression{
			"arrayagg": orm.ArrayAgg(
				orm.KeyTransform("lang", "json_field"),
				orm.WithFilter(orm.Q(orm.KV{"json_field__lang__isnull": false})),
				orm.WithOrderBy(orm.KeyTransform("lang", "json_field")),
			),
		})
		ormtest.AssertNoError(t, err)
		if !aggEqual(res["arrayagg"], []any{"en", "pl"}) {
			t.Fatalf("got %v", res)
		}
	})

	tc.RunCtx("TestGeneralAggregate/test_array_agg_filter_and_order_by_params", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		seedGeneral(t, ctx, db)
		res, err := orm.Objects[*AggregateTestModel](db, AggregateTestModelMeta).Aggregate(ctx, map[string]orm.Expression{
			"arrayagg": orm.ArrayAgg(
				"char_field",
				orm.WithFilter(orm.Q(orm.KV{"json_field__has_key": "lang"})),
				orm.WithOrderBy(orm.LPad(orm.Cast("integer_field", orm.NewCharField("")), 2, orm.NewValue("0"))),
			),
		})
		ormtest.AssertNoError(t, err)
		if !aggEqual(res["arrayagg"], []any{"Foo2", "Foo4"}) {
			t.Fatalf("got %v", res)
		}
	})

	tc.RunCtx("TestGeneralAggregate/test_array_agg_filter", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		seedGeneral(t, ctx, db)
		res, err := orm.Objects[*AggregateTestModel](db, AggregateTestModelMeta).Aggregate(ctx, map[string]orm.Expression{
			"arrayagg": orm.ArrayAgg("integer_field", orm.WithFilter(orm.Q(orm.KV{"integer_field__gt": 0}))),
		})
		ormtest.AssertNoError(t, err)
		if !aggEqual(res["arrayagg"], []any{int64(1), int64(2)}) {
			t.Fatalf("got %v", res)
		}
	})

	tc.RunCtx("TestGeneralAggregate/test_array_agg_lookups", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		aggr1, err := orm.Objects[*AggregateTestModel](db, AggregateTestModelMeta).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		aggr2, err := orm.Objects[*AggregateTestModel](db, AggregateTestModelMeta).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		for _, pair := range []struct {
			rel  *AggregateTestModel
			int1 int64
		}{
			{aggr1, 1}, {aggr1, 2}, {aggr2, 3}, {aggr2, 4},
		} {
			_, err := orm.Objects[*StatTestModel](db, StatTestModelMeta).Create(ctx, orm.KV{"related_field": pair.rel, "int1": pair.int1, "int2": 0})
			ormtest.AssertNoError(t, err)
		}
		vals, err := orm.Objects[*StatTestModel](db, StatTestModelMeta).
			ValuesQuery("related_field").
			Annotate(map[string]orm.Expression{"array": orm.ArrayAgg("int1")}).
			Filter(orm.KV{"array__overlap": []int64{2}}).
			ValuesListQuery("array").
			Flat(ctx)
		ormtest.AssertNoError(t, err)
		if len(vals) != 1 || !aggCountEqual(vals[0], []any{int64(1), int64(2)}) {
			t.Fatalf("got %v", vals)
		}
	})

	tc.RunCtx("TestGeneralAggregate/test_array_agg_filter_index", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		aggr1, err := orm.Objects[*AggregateTestModel](db, AggregateTestModelMeta).Create(ctx, orm.KV{"integer_field": 1})
		ormtest.AssertNoError(t, err)
		aggr2, err := orm.Objects[*AggregateTestModel](db, AggregateTestModelMeta).Create(ctx, orm.KV{"integer_field": 2})
		ormtest.AssertNoError(t, err)
		for _, row := range []struct {
			rel        *AggregateTestModel
			int1, int2 int64
		}{
			{aggr1, 1, 0}, {aggr1, 2, 1}, {aggr2, 3, 0}, {aggr2, 4, 1},
		} {
			_, err := orm.Objects[*StatTestModel](db, StatTestModelMeta).Create(ctx, orm.KV{"related_field": row.rel, "int1": row.int1, "int2": row.int2})
			ormtest.AssertNoError(t, err)
		}
		vals, err := orm.Objects[*AggregateTestModel](db, AggregateTestModelMeta).
			Filter(orm.KV{"pk__in": []int64{aggr1.ID, aggr2.ID}}).
			Annotate(map[string]orm.Expression{"array": orm.ArrayAgg("stattestmodel__int1", orm.WithFilter(orm.Q(orm.KV{"stattestmodel__int2": 0})))}).
			Annotate(map[string]orm.Expression{"array_value": orm.F("array__0")}).
			ValuesListFlat(ctx, "array_value")
		ormtest.AssertNoError(t, err)
		if !aggCountEqual(vals, []any{int64(1), int64(3)}) {
			t.Fatalf("got %v", vals)
		}
	})

	tc.RunCtx("TestGeneralAggregate/test_array_agg_filter_slice", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		aggr1, err := orm.Objects[*AggregateTestModel](db, AggregateTestModelMeta).Create(ctx, orm.KV{"integer_field": 1})
		ormtest.AssertNoError(t, err)
		aggr2, err := orm.Objects[*AggregateTestModel](db, AggregateTestModelMeta).Create(ctx, orm.KV{"integer_field": 2})
		ormtest.AssertNoError(t, err)
		for _, row := range []struct {
			rel        *AggregateTestModel
			int1, int2 int64
		}{
			{aggr1, 1, 0}, {aggr1, 2, 1}, {aggr2, 3, 0}, {aggr2, 4, 1}, {aggr2, 5, 0},
		} {
			_, err := orm.Objects[*StatTestModel](db, StatTestModelMeta).Create(ctx, orm.KV{"related_field": row.rel, "int1": row.int1, "int2": row.int2})
			ormtest.AssertNoError(t, err)
		}
		vals, err := orm.Objects[*AggregateTestModel](db, AggregateTestModelMeta).
			Filter(orm.KV{"pk__in": []int64{aggr1.ID, aggr2.ID}}).
			Annotate(map[string]orm.Expression{"array": orm.ArrayAgg("stattestmodel__int1", orm.WithFilter(orm.Q(orm.KV{"stattestmodel__int2": 0})))}).
			Annotate(map[string]orm.Expression{"array_value": orm.F("array__1_2")}).
			ValuesListFlat(ctx, "array_value")
		ormtest.AssertNoError(t, err)
		if len(vals) != 2 {
			t.Fatalf("got %v", vals)
		}
		hasEmpty, hasFive := false, false
		for _, v := range vals {
			if aggEqual(v, []any{}) {
				hasEmpty = true
			} else if aggEqual(v, []any{int64(5)}) {
				hasFive = true
			}
		}
		if !hasEmpty || !hasFive {
			t.Fatalf("got %v, want [[], [5]]", vals)
		}
	})

	tc.RunCtx("TestGeneralAggregate/test_array_agg_with_empty_filter_and_default_values", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		seedGeneral(t, ctx, db)
		for _, filterVal := range [][]int64{{-1}, {}} {
			for _, defVal := range []any{[]any{}, orm.NewValue([]any{})} {
				vals, err := orm.Objects[*AggregateTestModel](db, AggregateTestModelMeta).
					Annotate(map[string]orm.Expression{
						"test_array_agg": orm.ArrayAgg("stattestmodel__int1", orm.WithFilter(orm.Q(orm.KV{"pk__in": filterVal})), orm.WithAggDefault(defVal)),
					}).
					ValuesListFlat(ctx, "test_array_agg")
				ormtest.AssertNoError(t, err)
				if len(vals) != 4 {
					t.Fatalf("got %v", vals)
				}
				for _, v := range vals {
					if !aggEqual(v, []any{}) {
						t.Fatalf("expected [], got %v", v)
					}
				}
			}
		}
	})

	tc.RunCtx("TestGeneralAggregate/test_array_agg_with_order_by_outer_ref", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		sub := orm.NewSubquery(
			orm.Objects[*AggregateTestModel](db, AggregateTestModelMeta).
				Annotate(map[string]orm.Expression{"ids": orm.ArrayAgg("id", orm.WithOrderBy(orm.OuterRef("int1")))}).
				ValuesQuery("ids").
				Slice(0, 1).
				RawQuery(),
		)
		_, err := orm.Objects[*StatTestModel](db, StatTestModelMeta).Annotate(map[string]orm.Expression{"atm_ids": sub}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
	})

	tc.RunCtx("TestGeneralAggregate/test_bit_and_general", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		seedGeneral(t, ctx, db)
		res, err := orm.Objects[*AggregateTestModel](db, AggregateTestModelMeta).Filter(orm.KV{"integer_field__in": []int64{0, 1}}).Aggregate(ctx, map[string]orm.Expression{"bitand": orm.BitAnd("integer_field")})
		ormtest.AssertNoError(t, err)
		if toInt64(res["bitand"]) != 0 {
			t.Fatalf("got %v", res)
		}
	})

	tc.RunCtx("TestGeneralAggregate/test_bit_and_on_only_true_values", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		seedGeneral(t, ctx, db)
		res, err := orm.Objects[*AggregateTestModel](db, AggregateTestModelMeta).Filter(orm.KV{"integer_field": 1}).Aggregate(ctx, map[string]orm.Expression{"bitand": orm.BitAnd("integer_field")})
		ormtest.AssertNoError(t, err)
		if toInt64(res["bitand"]) != 1 {
			t.Fatalf("got %v", res)
		}
	})

	tc.RunCtx("TestGeneralAggregate/test_bit_and_on_only_false_values", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		seedGeneral(t, ctx, db)
		res, err := orm.Objects[*AggregateTestModel](db, AggregateTestModelMeta).Filter(orm.KV{"integer_field": 0}).Aggregate(ctx, map[string]orm.Expression{"bitand": orm.BitAnd("integer_field")})
		ormtest.AssertNoError(t, err)
		if toInt64(res["bitand"]) != 0 {
			t.Fatalf("got %v", res)
		}
	})

	tc.RunCtx("TestGeneralAggregate/test_bit_or_general", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		seedGeneral(t, ctx, db)
		res, err := orm.Objects[*AggregateTestModel](db, AggregateTestModelMeta).Filter(orm.KV{"integer_field__in": []int64{0, 1}}).Aggregate(ctx, map[string]orm.Expression{"bitor": orm.BitOr("integer_field")})
		ormtest.AssertNoError(t, err)
		if toInt64(res["bitor"]) != 1 {
			t.Fatalf("got %v", res)
		}
	})

	tc.RunCtx("TestGeneralAggregate/test_bit_or_on_only_true_values", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		seedGeneral(t, ctx, db)
		res, err := orm.Objects[*AggregateTestModel](db, AggregateTestModelMeta).Filter(orm.KV{"integer_field": 1}).Aggregate(ctx, map[string]orm.Expression{"bitor": orm.BitOr("integer_field")})
		ormtest.AssertNoError(t, err)
		if toInt64(res["bitor"]) != 1 {
			t.Fatalf("got %v", res)
		}
	})

	tc.RunCtx("TestGeneralAggregate/test_bit_or_on_only_false_values", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		seedGeneral(t, ctx, db)
		res, err := orm.Objects[*AggregateTestModel](db, AggregateTestModelMeta).Filter(orm.KV{"integer_field": 0}).Aggregate(ctx, map[string]orm.Expression{"bitor": orm.BitOr("integer_field")})
		ormtest.AssertNoError(t, err)
		if toInt64(res["bitor"]) != 0 {
			t.Fatalf("got %v", res)
		}
	})

	tc.RunCtx("TestGeneralAggregate/test_bit_xor_general", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		seedGeneral(t, ctx, db)
		_, err := orm.Objects[*AggregateTestModel](db, AggregateTestModelMeta).Create(ctx, orm.KV{"integer_field": 3})
		ormtest.AssertNoError(t, err)
		res, err := orm.Objects[*AggregateTestModel](db, AggregateTestModelMeta).Filter(orm.KV{"integer_field__in": []int64{1, 3}}).Aggregate(ctx, map[string]orm.Expression{"bitxor": orm.BitXor("integer_field")})
		ormtest.AssertNoError(t, err)
		if toInt64(res["bitxor"]) != 2 {
			t.Fatalf("got %v", res)
		}
	})

	tc.RunCtx("TestGeneralAggregate/test_bit_xor_on_only_true_values", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		seedGeneral(t, ctx, db)
		res, err := orm.Objects[*AggregateTestModel](db, AggregateTestModelMeta).Filter(orm.KV{"integer_field": 1}).Aggregate(ctx, map[string]orm.Expression{"bitxor": orm.BitXor("integer_field")})
		ormtest.AssertNoError(t, err)
		if toInt64(res["bitxor"]) != 1 {
			t.Fatalf("got %v", res)
		}
	})

	tc.RunCtx("TestGeneralAggregate/test_bit_xor_on_only_false_values", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		seedGeneral(t, ctx, db)
		res, err := orm.Objects[*AggregateTestModel](db, AggregateTestModelMeta).Filter(orm.KV{"integer_field": 0}).Aggregate(ctx, map[string]orm.Expression{"bitxor": orm.BitXor("integer_field")})
		ormtest.AssertNoError(t, err)
		if toInt64(res["bitxor"]) != 0 {
			t.Fatalf("got %v", res)
		}
	})

	tc.RunCtx("TestGeneralAggregate/test_bool_and_general", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		seedGeneral(t, ctx, db)
		res, err := orm.Objects[*AggregateTestModel](db, AggregateTestModelMeta).Aggregate(ctx, map[string]orm.Expression{"booland": orm.BoolAnd("boolean_field")})
		ormtest.AssertNoError(t, err)
		if res["booland"] != false {
			t.Fatalf("got %v", res)
		}
	})

	tc.RunCtx("TestGeneralAggregate/test_bool_and_q_object", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		seedGeneral(t, ctx, db)
		res, err := orm.Objects[*AggregateTestModel](db, AggregateTestModelMeta).Aggregate(ctx, map[string]orm.Expression{
			"booland": orm.BoolAnd(orm.Q(orm.KV{"integer_field__gt": 2})),
		})
		ormtest.AssertNoError(t, err)
		if res["booland"] != false {
			t.Fatalf("got %v", res)
		}
	})

	tc.RunCtx("TestGeneralAggregate/test_bool_or_general", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		seedGeneral(t, ctx, db)
		res, err := orm.Objects[*AggregateTestModel](db, AggregateTestModelMeta).Aggregate(ctx, map[string]orm.Expression{"boolor": orm.BoolOr("boolean_field")})
		ormtest.AssertNoError(t, err)
		if res["boolor"] != true {
			t.Fatalf("got %v", res)
		}
	})

	tc.RunCtx("TestGeneralAggregate/test_bool_or_q_object", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		seedGeneral(t, ctx, db)
		res, err := orm.Objects[*AggregateTestModel](db, AggregateTestModelMeta).Aggregate(ctx, map[string]orm.Expression{
			"boolor": orm.BoolOr(orm.Q(orm.KV{"integer_field__gt": 2})),
		})
		ormtest.AssertNoError(t, err)
		if res["boolor"] != false {
			t.Fatalf("got %v", res)
		}
	})

	tc.RunCtx("TestGeneralAggregate/test_string_agg_requires_delimiter", func(t *testing.T, _ context.Context, _ *conn.DB) {
		agg := orm.StringAgg("char_field", "")
		if agg.Function != "STRING_AGG" {
			t.Fatalf("got %q", agg.Function)
		}
	})

	tc.RunCtx("TestGeneralAggregate/test_string_agg_delimiter_escaping", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		seedGeneral(t, ctx, db)
		res, err := orm.Objects[*AggregateTestModel](db, AggregateTestModelMeta).Aggregate(ctx, map[string]orm.Expression{
			"stringagg": orm.StringAgg("char_field", "'"),
		})
		ormtest.AssertNoError(t, err)
		if res["stringagg"] != "Foo1'Foo2'Foo4'Foo3" {
			t.Fatalf("got %v", res)
		}
	})

	tc.RunCtx("TestGeneralAggregate/test_string_agg_charfield", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		seedGeneral(t, ctx, db)
		res, err := orm.Objects[*AggregateTestModel](db, AggregateTestModelMeta).Aggregate(ctx, map[string]orm.Expression{
			"stringagg": orm.StringAgg("char_field", ";"),
		})
		ormtest.AssertNoError(t, err)
		if res["stringagg"] != "Foo1;Foo2;Foo4;Foo3" {
			t.Fatalf("got %v", res)
		}
	})

	tc.RunCtx("TestGeneralAggregate/test_string_agg_default_output_field", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		seedGeneral(t, ctx, db)
		res, err := orm.Objects[*AggregateTestModel](db, AggregateTestModelMeta).Aggregate(ctx, map[string]orm.Expression{
			"stringagg": orm.StringAgg("text_field", ";"),
		})
		ormtest.AssertNoError(t, err)
		if res["stringagg"] != "Text1;Text2;Text4;Text3" {
			t.Fatalf("got %v", res)
		}
	})

	tc.RunCtx("TestGeneralAggregate/test_string_agg_charfield_order_by", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		seedGeneral(t, ctx, db)
		cases := []struct {
			order any
			want  string
		}{
			{orm.F("char_field").Desc(), "Foo4;Foo3;Foo2;Foo1"},
			{orm.F("char_field").Asc(), "Foo1;Foo2;Foo3;Foo4"},
			{orm.F("char_field"), "Foo1;Foo2;Foo3;Foo4"},
			{"char_field", "Foo1;Foo2;Foo3;Foo4"},
			{"-char_field", "Foo4;Foo3;Foo2;Foo1"},
			{orm.Concat("char_field", orm.NewValue("@")), "Foo1;Foo2;Foo3;Foo4"},
			{orm.Concat("char_field", orm.NewValue("@")).Desc(), "Foo4;Foo3;Foo2;Foo1"},
		}
		for i, c := range cases {
			res, err := orm.Objects[*AggregateTestModel](db, AggregateTestModelMeta).Aggregate(ctx, map[string]orm.Expression{
				"stringagg": orm.StringAgg("char_field", ";", orm.WithOrderBy(c.order)),
			})
			ormtest.AssertNoError(t, err)
			if res["stringagg"] != c.want {
				t.Fatalf("case %d got %v, want %q", i, res["stringagg"], c.want)
			}
		}
	})

	tc.RunCtx("TestGeneralAggregate/test_string_agg_jsonfield_order_by", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		seedGeneral(t, ctx, db)
		res, err := orm.Objects[*AggregateTestModel](db, AggregateTestModelMeta).Aggregate(ctx, map[string]orm.Expression{
			"stringagg": orm.StringAgg(
				orm.KeyTextTransform("lang", "json_field"),
				";",
				orm.WithOrderBy(orm.KeyTextTransform("lang", "json_field")),
				orm.WithAggOutputField(orm.NewCharField("")),
			),
		})
		ormtest.AssertNoError(t, err)
		if res["stringagg"] != "en;pl" {
			t.Fatalf("got %v", res)
		}
	})

	tc.RunCtx("TestGeneralAggregate/test_string_agg_filter", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		seedGeneral(t, ctx, db)
		res, err := orm.Objects[*AggregateTestModel](db, AggregateTestModelMeta).Aggregate(ctx, map[string]orm.Expression{
			"stringagg": orm.StringAgg(
				"char_field",
				";",
				orm.WithFilter(orm.Q(orm.KV{"char_field__endswith": "3"}).Or(orm.Q(orm.KV{"char_field__endswith": "1"}))),
			),
		})
		ormtest.AssertNoError(t, err)
		if res["stringagg"] != "Foo1;Foo3" {
			t.Fatalf("got %v", res)
		}
	})

	tc.RunCtx("TestGeneralAggregate/test_orderable_agg_alternative_fields", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		seedGeneral(t, ctx, db)
		res, err := orm.Objects[*AggregateTestModel](db, AggregateTestModelMeta).Aggregate(ctx, map[string]orm.Expression{
			"arrayagg": orm.ArrayAgg("integer_field", orm.WithOrderBy(orm.F("char_field").Asc())),
		})
		ormtest.AssertNoError(t, err)
		if !aggEqual(res["arrayagg"], []any{int64(0), int64(1), int64(0), int64(2)}) {
			t.Fatalf("got %v", res)
		}
	})

	tc.RunCtx("TestGeneralAggregate/test_jsonb_agg", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		seedGeneral(t, ctx, db)
		res, err := orm.Objects[*AggregateTestModel](db, AggregateTestModelMeta).Aggregate(ctx, map[string]orm.Expression{
			"jsonbagg": orm.JSONBAgg("char_field"),
		})
		ormtest.AssertNoError(t, err)
		if !aggEqual(res["jsonbagg"], []any{"Foo1", "Foo2", "Foo4", "Foo3"}) {
			t.Fatalf("got %v", res)
		}
	})

	tc.RunCtx("TestGeneralAggregate/test_jsonb_agg_charfield_order_by", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		seedGeneral(t, ctx, db)
		cases := []struct {
			order any
			want  []any
		}{
			{orm.F("char_field").Desc(), []any{"Foo4", "Foo3", "Foo2", "Foo1"}},
			{orm.F("char_field").Asc(), []any{"Foo1", "Foo2", "Foo3", "Foo4"}},
			{orm.F("char_field"), []any{"Foo1", "Foo2", "Foo3", "Foo4"}},
			{"char_field", []any{"Foo1", "Foo2", "Foo3", "Foo4"}},
			{"-char_field", []any{"Foo4", "Foo3", "Foo2", "Foo1"}},
			{orm.Concat("char_field", orm.NewValue("@")), []any{"Foo1", "Foo2", "Foo3", "Foo4"}},
			{orm.Concat("char_field", orm.NewValue("@")).Desc(), []any{"Foo4", "Foo3", "Foo2", "Foo1"}},
		}
		for i, c := range cases {
			res, err := orm.Objects[*AggregateTestModel](db, AggregateTestModelMeta).Aggregate(ctx, map[string]orm.Expression{
				"jsonbagg": orm.JSONBAgg("char_field", orm.WithOrderBy(c.order)),
			})
			ormtest.AssertNoError(t, err)
			if !aggEqual(res["jsonbagg"], c.want) {
				t.Fatalf("case %d got %v, want %v", i, res["jsonbagg"], c.want)
			}
		}
	})

	tc.RunCtx("TestGeneralAggregate/test_jsonb_agg_integerfield_order_by", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		seedGeneral(t, ctx, db)
		res, err := orm.Objects[*AggregateTestModel](db, AggregateTestModelMeta).Aggregate(ctx, map[string]orm.Expression{
			"jsonbagg": orm.JSONBAgg("integer_field", orm.WithOrderBy(orm.F("integer_field").Desc())),
		})
		ormtest.AssertNoError(t, err)
		if !aggEqual(res["jsonbagg"], []any{int64(2), int64(1), int64(0), int64(0)}) {
			t.Fatalf("got %v", res)
		}
	})

	tc.RunCtx("TestGeneralAggregate/test_jsonb_agg_booleanfield_order_by", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		seedGeneral(t, ctx, db)
		cases := []struct {
			order any
			want  []any
		}{
			{orm.F("boolean_field").Asc(), []any{false, false, true, true}},
			{orm.F("boolean_field").Desc(), []any{true, true, false, false}},
			{orm.F("boolean_field"), []any{false, false, true, true}},
		}
		for i, c := range cases {
			res, err := orm.Objects[*AggregateTestModel](db, AggregateTestModelMeta).Aggregate(ctx, map[string]orm.Expression{
				"jsonbagg": orm.JSONBAgg("boolean_field", orm.WithOrderBy(c.order)),
			})
			ormtest.AssertNoError(t, err)
			if !aggEqual(res["jsonbagg"], c.want) {
				t.Fatalf("case %d got %v, want %v", i, res["jsonbagg"], c.want)
			}
		}
	})

	tc.RunCtx("TestGeneralAggregate/test_jsonb_agg_jsonfield_order_by", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		seedGeneral(t, ctx, db)
		res, err := orm.Objects[*AggregateTestModel](db, AggregateTestModelMeta).Aggregate(ctx, map[string]orm.Expression{
			"jsonbagg": orm.JSONBAgg(
				orm.KeyTransform("lang", "json_field"),
				orm.WithFilter(orm.Q(orm.KV{"json_field__lang__isnull": false})),
				orm.WithOrderBy(orm.KeyTransform("lang", "json_field")),
			),
		})
		ormtest.AssertNoError(t, err)
		if !aggEqual(res["jsonbagg"], []any{"en", "pl"}) {
			t.Fatalf("got %v", res)
		}
	})

	tc.RunCtx("TestGeneralAggregate/test_jsonb_agg_key_index_transforms", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		room101, err := orm.Objects[*Room](db, RoomMeta).Create(ctx, orm.KV{"number": 101})
		ormtest.AssertNoError(t, err)
		room102, err := orm.Objects[*Room](db, RoomMeta).Create(ctx, orm.KV{"number": 102})
		ormtest.AssertNoError(t, err)
		d0 := time.Date(2018, 6, 20, 0, 0, 0, 0, time.UTC)
		d1 := time.Date(2018, 6, 24, 0, 0, 0, 0, time.UTC)
		d2 := time.Date(2018, 6, 28, 0, 0, 0, 0, time.UTC)
		_, err = orm.Objects[*HotelReservation](db, HotelReservationMeta).Create(ctx, orm.KV{
			"datespan": orm.NewRangeValue(d0, d1), "start": d0, "end": d1, "room": room102,
			"requirements": map[string]any{"double_bed": true, "parking": true},
		})
		ormtest.AssertNoError(t, err)
		_, err = orm.Objects[*HotelReservation](db, HotelReservationMeta).Create(ctx, orm.KV{
			"datespan": orm.NewRangeValue(d1, d2), "start": d1, "end": d2, "room": room102,
			"requirements": map[string]any{"double_bed": false, "sea_view": true, "parking": false},
		})
		ormtest.AssertNoError(t, err)
		_, err = orm.Objects[*HotelReservation](db, HotelReservationMeta).Create(ctx, orm.KV{
			"datespan": orm.NewRangeValue(d0, d2), "start": d0, "end": d2, "room": room101,
			"requirements": map[string]any{"sea_view": false},
		})
		ormtest.AssertNoError(t, err)

		vals, err := orm.Objects[*Room](db, RoomMeta).
			Annotate(map[string]orm.Expression{
				"requirements": orm.JSONBAgg("hotelreservation__requirements", orm.WithOrderBy("-hotelreservation__start")),
			}).
			Filter(orm.KV{"requirements__0__sea_view": true}).
			Values(ctx, "number", "requirements")
		ormtest.AssertNoError(t, err)
		wantReqs := []any{
			map[string]any{"double_bed": false, "sea_view": true, "parking": false},
			map[string]any{"double_bed": true, "parking": true},
		}
		if len(vals) != 1 || toInt64(vals[0]["number"]) != 102 || !aggEqual(vals[0]["requirements"], wantReqs) {
			t.Fatalf("got %v, want room 102 with %v", vals, wantReqs)
		}
	})

	tc.RunCtx("TestGeneralAggregate/test_string_agg_array_agg_order_by_in_subquery", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		aggs := seedGeneral(t, ctx, db)
		sort.Slice(aggs, func(i, j int) bool { return aggs[i].CharField < aggs[j].CharField })
		for i, agg := range aggs {
			_, err := orm.Objects[*StatTestModel](db, StatTestModelMeta).Create(ctx, orm.KV{"related_field": agg, "int1": int64(i), "int2": int64(i + 1)})
			ormtest.AssertNoError(t, err)
			_, err = orm.Objects[*StatTestModel](db, StatTestModelMeta).Create(ctx, orm.KV{"related_field": agg, "int1": int64(i + 1), "int2": int64(i)})
			ormtest.AssertNoError(t, err)
		}

		sub1 := orm.NewSubquery(
			orm.Objects[*AggregateTestModel](db, AggregateTestModelMeta).
				Filter(orm.KV{"pk": orm.OuterRef("pk")}).
				Annotate(map[string]orm.Expression{"agg": orm.ArrayAgg("stattestmodel__int1", orm.WithOrderBy("-stattestmodel__int2"))}).
				ValuesQuery("agg").RawQuery(),
		)
		v1, err := orm.Objects[*AggregateTestModel](db, AggregateTestModelMeta).
			Annotate(map[string]orm.Expression{"agg": sub1}).
			OrderBy("char_field").
			ValuesList(ctx, "char_field", "agg")
		ormtest.AssertNoError(t, err)
		want1 := [][]any{
			{"Foo1", []any{int64(0), int64(1)}},
			{"Foo2", []any{int64(1), int64(2)}},
			{"Foo3", []any{int64(2), int64(3)}},
			{"Foo4", []any{int64(3), int64(4)}},
		}
		for i := range want1 {
			if v1[i][0] != want1[i][0] || !aggEqual(v1[i][1], want1[i][1]) {
				t.Fatalf("row %d: got %v, want %v", i, v1[i], want1[i])
			}
		}

		sub2 := orm.NewSubquery(
			orm.Objects[*AggregateTestModel](db, AggregateTestModelMeta).
				Filter(orm.KV{"pk": orm.OuterRef("pk")}).
				Annotate(map[string]orm.Expression{"agg": orm.StringAgg(orm.Cast("stattestmodel__int1", orm.NewCharField("")), ";", orm.WithOrderBy("-stattestmodel__int2"))}).
				ValuesQuery("agg").RawQuery(),
		)
		v2, err := orm.Objects[*AggregateTestModel](db, AggregateTestModelMeta).
			Annotate(map[string]orm.Expression{"agg": sub2}).
			OrderBy("char_field").
			ValuesList(ctx, "char_field", "agg")
		ormtest.AssertNoError(t, err)
		want2 := [][2]string{{"Foo1", "0;1"}, {"Foo2", "1;2"}, {"Foo3", "2;3"}, {"Foo4", "3;4"}}
		for i, w := range want2 {
			if v2[i][0] != w[0] || v2[i][1] != w[1] {
				t.Fatalf("row %d: got %v, want %v", i, v2[i], w)
			}
		}
	})

	tc.RunCtx("TestGeneralAggregate/test_string_agg_array_agg_filter_in_subquery", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		aggs := seedGeneral(t, ctx, db)
		for _, pair := range [][2]int64{{0, 5}, {1, 4}, {2, 3}} {
			_, err := orm.Objects[*StatTestModel](db, StatTestModelMeta).Create(ctx, orm.KV{"related_field": aggs[0], "int1": pair[0], "int2": pair[1]})
			ormtest.AssertNoError(t, err)
		}

		sub1 := orm.NewSubquery(
			orm.Objects[*AggregateTestModel](db, AggregateTestModelMeta).
				Filter(orm.KV{"pk": orm.OuterRef("pk")}).
				Annotate(map[string]orm.Expression{"agg": orm.ArrayAgg("stattestmodel__int1", orm.WithFilter(orm.Q(orm.KV{"stattestmodel__int2__gt": 3})))}).
				ValuesQuery("agg").RawQuery(),
		)
		v1, err := orm.Objects[*AggregateTestModel](db, AggregateTestModelMeta).
			Annotate(map[string]orm.Expression{"agg": sub1}).
			Filter(orm.KV{"char_field__in": []string{"Foo1", "Foo2"}}).
			OrderBy("char_field").
			ValuesList(ctx, "char_field", "agg")
		ormtest.AssertNoError(t, err)
		if v1[0][0] != "Foo1" || !aggEqual(v1[0][1], []any{int64(0), int64(1)}) || v1[1][0] != "Foo2" || v1[1][1] != nil {
			t.Fatalf("v1=%v", v1)
		}

		sub2 := orm.NewSubquery(
			orm.Objects[*AggregateTestModel](db, AggregateTestModelMeta).
				Filter(orm.KV{"pk": orm.OuterRef("pk")}).
				Annotate(map[string]orm.Expression{"agg": orm.StringAgg(orm.Cast("stattestmodel__int2", orm.NewCharField("")), ";", orm.WithFilter(orm.Q(orm.KV{"stattestmodel__int1__lt": 2})))}).
				ValuesQuery("agg").RawQuery(),
		)
		v2, err := orm.Objects[*AggregateTestModel](db, AggregateTestModelMeta).
			Annotate(map[string]orm.Expression{"agg": sub2}).
			Filter(orm.KV{"char_field__in": []string{"Foo1", "Foo2"}}).
			OrderBy("char_field").
			ValuesList(ctx, "char_field", "agg")
		ormtest.AssertNoError(t, err)
		if v2[0][0] != "Foo1" || v2[0][1] != "5;4" || v2[1][0] != "Foo2" || v2[1][1] != nil {
			t.Fatalf("v2=%v", v2)
		}
	})

	tc.RunCtx("TestGeneralAggregate/test_string_agg_filter_in_subquery_with_exclude", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		aggs := seedGeneral(t, ctx, db)
		sub := orm.NewSubquery(
			orm.Objects[*AggregateTestModel](db, AggregateTestModelMeta).
				Annotate(map[string]orm.Expression{"stringagg": orm.StringAgg("char_field", ";", orm.WithFilter(orm.Q(orm.KV{"char_field__endswith": "1"})))}).
				Exclude(orm.KV{"stringagg": ""}).
				ValuesQuery("id").RawQuery(),
		)
		got, err := orm.Objects[*AggregateTestModel](db, AggregateTestModelMeta).Filter(orm.KV{"id__in": sub}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(got) != 1 || got[0].ID != aggs[0].ID {
			t.Fatalf("got %v, want [%v]", got, aggs[0].ID)
		}
	})

	tc.RunCtx("TestGeneralAggregate/test_ordering_isnt_cleared_for_array_subquery", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		seedGeneral(t, ctx, db)
		innerQS := orm.Objects[*AggregateTestModel](db, AggregateTestModelMeta).OrderBy("-integer_field")
		arrSub := orm.NewArraySubquery(innerQS.ValuesQuery("integer_field").RawQuery())
		vals, err := orm.Objects[*AggregateTestModel](db, AggregateTestModelMeta).
			Annotate(map[string]orm.Expression{"integers": arrSub}).
			ValuesListFlat(ctx, "integers")
		ormtest.AssertNoError(t, err)
		want, err := innerQS.ValuesListFlat(ctx, "integer_field")
		ormtest.AssertNoError(t, err)
		if len(vals) == 0 || !aggEqual(vals[0], want) {
			t.Fatalf("got %v, want %v", vals, want)
		}
	})

	tc.RunCtx("TestGeneralAggregate/test_window", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		seedGeneral(t, ctx, db)
		rows, err := orm.Objects[*AggregateTestModel](db, AggregateTestModelMeta).
			Annotate(map[string]orm.Expression{
				"integers": orm.NewWindow(orm.ArrayAgg("char_field"), orm.WithPartitionBy(orm.F("integer_field"))),
			}).
			Values(ctx, "integers", "char_field")
		ormtest.AssertNoError(t, err)
		wantMap := map[string][]any{
			"Foo1": {"Foo1", "Foo3"},
			"Foo3": {"Foo1", "Foo3"},
			"Foo2": {"Foo2"},
			"Foo4": {"Foo4"},
		}
		if len(rows) != 4 {
			t.Fatalf("got %v", rows)
		}
		for _, r := range rows {
			cf := toString(r["char_field"])
			if !aggCountEqual(r["integers"], wantMap[cf]) {
				t.Fatalf("char_field=%q got integers=%v, want %v", cf, r["integers"], wantMap[cf])
			}
		}
	})

	tc.RunCtx("TestGeneralAggregate/test_values_list", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		seedGeneral(t, ctx, db)
		for _, agg := range []orm.Expression{orm.ArrayAgg("integer_field"), orm.JSONBAgg("integer_field")} {
			rows, err := orm.Objects[*AggregateTestModel](db, AggregateTestModelMeta).ValuesListQueryExpr(agg).Rows(ctx)
			ormtest.AssertNoError(t, err)
			if len(rows) != 4 {
				t.Fatalf("got %v", rows)
			}
			gotCount := map[int64]int{}
			for _, r := range rows {
				sl := toInt64Slice(r[0])
				if len(sl) != 1 {
					t.Fatalf("expected 1-element slice, got %v", r[0])
				}
				gotCount[sl[0]]++
			}
			if gotCount[0] != 2 || gotCount[1] != 1 || gotCount[2] != 1 {
				t.Fatalf("got counts %v", gotCount)
			}
		}
	})

	// =========================================================================
	// TestAggregateDistinct (6)
	// =========================================================================

	seedDistinct := func(t *testing.T, ctx context.Context, db *conn.DB) {
		t.Helper()
		for _, cf := range []string{"Foo", "Foo", "Bar"} {
			_, err := orm.Objects[*AggregateTestModel](db, AggregateTestModelMeta).Create(ctx, orm.KV{"char_field": cf})
			ormtest.AssertNoError(t, err)
		}
	}

	tc.RunCtx("TestAggregateDistinct/test_string_agg_distinct_false", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		seedDistinct(t, ctx, db)
		res, err := orm.Objects[*AggregateTestModel](db, AggregateTestModelMeta).Aggregate(ctx, map[string]orm.Expression{
			"stringagg": orm.StringAgg("char_field", " "),
		})
		ormtest.AssertNoError(t, err)
		s := toString(res["stringagg"])
		if strings.Count(s, "Foo") != 2 || strings.Count(s, "Bar") != 1 {
			t.Fatalf("got %q", s)
		}
	})

	tc.RunCtx("TestAggregateDistinct/test_string_agg_distinct_true", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		seedDistinct(t, ctx, db)
		res, err := orm.Objects[*AggregateTestModel](db, AggregateTestModelMeta).Aggregate(ctx, map[string]orm.Expression{
			"stringagg": orm.StringAgg("char_field", " ", orm.WithDistinct()),
		})
		ormtest.AssertNoError(t, err)
		s := toString(res["stringagg"])
		if strings.Count(s, "Foo") != 1 || strings.Count(s, "Bar") != 1 {
			t.Fatalf("got %q", s)
		}
	})

	tc.RunCtx("TestAggregateDistinct/test_array_agg_distinct_false", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		seedDistinct(t, ctx, db)
		res, err := orm.Objects[*AggregateTestModel](db, AggregateTestModelMeta).Aggregate(ctx, map[string]orm.Expression{
			"arrayagg": orm.ArrayAgg("char_field"),
		})
		ormtest.AssertNoError(t, err)
		sl := toStringSlice(res["arrayagg"])
		sort.Strings(sl)
		if !reflect.DeepEqual(sl, []string{"Bar", "Foo", "Foo"}) {
			t.Fatalf("got %v", sl)
		}
	})

	tc.RunCtx("TestAggregateDistinct/test_array_agg_distinct_true", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		seedDistinct(t, ctx, db)
		res, err := orm.Objects[*AggregateTestModel](db, AggregateTestModelMeta).Aggregate(ctx, map[string]orm.Expression{
			"arrayagg": orm.ArrayAgg("char_field", orm.WithDistinct()),
		})
		ormtest.AssertNoError(t, err)
		sl := toStringSlice(res["arrayagg"])
		sort.Strings(sl)
		if !reflect.DeepEqual(sl, []string{"Bar", "Foo"}) {
			t.Fatalf("got %v", sl)
		}
	})

	tc.RunCtx("TestAggregateDistinct/test_jsonb_agg_distinct_false", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		seedDistinct(t, ctx, db)
		res, err := orm.Objects[*AggregateTestModel](db, AggregateTestModelMeta).Aggregate(ctx, map[string]orm.Expression{
			"jsonbagg": orm.JSONBAgg("char_field"),
		})
		ormtest.AssertNoError(t, err)
		sl := toStringSlice(res["jsonbagg"])
		sort.Strings(sl)
		if !reflect.DeepEqual(sl, []string{"Bar", "Foo", "Foo"}) {
			t.Fatalf("got %v", sl)
		}
	})

	tc.RunCtx("TestAggregateDistinct/test_jsonb_agg_distinct_true", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		seedDistinct(t, ctx, db)
		res, err := orm.Objects[*AggregateTestModel](db, AggregateTestModelMeta).Aggregate(ctx, map[string]orm.Expression{
			"jsonbagg": orm.JSONBAgg("char_field", orm.WithDistinct()),
		})
		ormtest.AssertNoError(t, err)
		sl := toStringSlice(res["jsonbagg"])
		sort.Strings(sl)
		if !reflect.DeepEqual(sl, []string{"Bar", "Foo"}) {
			t.Fatalf("got %v", sl)
		}
	})

	// =========================================================================
	// TestStatisticsAggregate (19)
	// =========================================================================

	tc.RunCtx("TestStatisticsAggregate/test_missing_arguments_raises_exception", func(t *testing.T, _ context.Context, _ *conn.DB) {
		agg := orm.StatAggregate("CORR", nil, nil)
		if agg.Err == nil || !strings.Contains(agg.Err.Error(), "Both y and x must be provided.") {
			t.Fatalf("expected missing args error, got %v", agg.Err)
		}
	})

	tc.RunCtx("TestStatisticsAggregate/test_correct_source_expressions", func(t *testing.T, _ context.Context, _ *conn.DB) {
		fn := orm.StatAggregate("CORR", 13, "test")
		if len(fn.Expressions) != 2 {
			t.Fatalf("expected 2 expressions, got %d", len(fn.Expressions))
		}
		if _, ok := fn.Expressions[0].(*orm.Value); !ok {
			t.Fatalf("expr[0] = %T, want *orm.Value", fn.Expressions[0])
		}
		if _, ok := fn.Expressions[1].(*orm.FExpr); !ok {
			t.Fatalf("expr[1] = %T, want *orm.FExpr", fn.Expressions[1])
		}
	})

	tc.RunCtx("TestStatisticsAggregate/test_alias_is_required", func(t *testing.T, _ context.Context, _ *conn.DB) {
		fn := orm.StatAggregate("TEST", "int2", "int1")
		if len(fn.Expressions) != 2 {
			t.Fatalf("expected 2 expressions")
		}
		if fn.DefaultAlias() != "int2__test" {
			t.Fatalf("DefaultAlias=%q", fn.DefaultAlias())
		}
	})

	tc.RunCtx("TestStatisticsAggregate/test_empty_result_set", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		cases := []struct {
			agg  orm.Expression
			want any
		}{
			{orm.Corr("int2", "int1"), nil},
			{orm.CovarPop("int2", "int1"), nil},
			{orm.CovarPop("int2", "int1", orm.WithSample()), nil},
			{orm.RegrAvgX("int2", "int1"), nil},
			{orm.RegrAvgY("int2", "int1"), nil},
			{orm.RegrCount("int2", "int1"), int64(0)},
			{orm.RegrIntercept("int2", "int1"), nil},
			{orm.RegrR2("int2", "int1"), nil},
			{orm.RegrSlope("int2", "int1"), nil},
			{orm.RegrSXX("int2", "int1"), nil},
			{orm.RegrSXY("int2", "int1"), nil},
			{orm.RegrSYY("int2", "int1"), nil},
		}
		for i, c := range cases {
			ormtest.AssertNumQueries(t, db, 0, func() {
				res, err := orm.Objects[*StatTestModel](db, StatTestModelMeta).None().Aggregate(ctx, map[string]orm.Expression{"aggregation": c.agg})
				ormtest.AssertNoError(t, err)
				if !aggEqual(res["aggregation"], c.want) {
					t.Fatalf("case %d None: got %#v, want %#v", i, res["aggregation"], c.want)
				}
			})
			ormtest.AssertNumQueries(t, db, 1, func() {
				res, err := orm.Objects[*StatTestModel](db, StatTestModelMeta).Aggregate(ctx, map[string]orm.Expression{"aggregation": c.agg})
				ormtest.AssertNoError(t, err)
				if !aggEqual(res["aggregation"], c.want) {
					t.Fatalf("case %d Empty: got %#v, want %#v", i, res["aggregation"], c.want)
				}
			})
		}
	})

	tc.RunCtx("TestStatisticsAggregate/test_default_argument", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		cases := []orm.Expression{
			orm.Corr("int2", "int1", orm.WithAggDefault(0)),
			orm.CovarPop("int2", "int1", orm.WithAggDefault(0)),
			orm.CovarPop("int2", "int1", orm.WithSample(), orm.WithAggDefault(0)),
			orm.RegrAvgX("int2", "int1", orm.WithAggDefault(0)),
			orm.RegrAvgY("int2", "int1", orm.WithAggDefault(0)),
			orm.RegrIntercept("int2", "int1", orm.WithAggDefault(0)),
			orm.RegrR2("int2", "int1", orm.WithAggDefault(0)),
			orm.RegrSlope("int2", "int1", orm.WithAggDefault(0)),
			orm.RegrSXX("int2", "int1", orm.WithAggDefault(0)),
			orm.RegrSXY("int2", "int1", orm.WithAggDefault(0)),
			orm.RegrSYY("int2", "int1", orm.WithAggDefault(0)),
		}
		for i, agg := range cases {
			ormtest.AssertNumQueries(t, db, 0, func() {
				res, err := orm.Objects[*StatTestModel](db, StatTestModelMeta).None().Aggregate(ctx, map[string]orm.Expression{"aggregation": agg})
				ormtest.AssertNoError(t, err)
				if p := toFloat64Ptr(res["aggregation"]); p == nil || *p != 0 {
					t.Fatalf("case %d None: got %v", i, res["aggregation"])
				}
			})
			ormtest.AssertNumQueries(t, db, 1, func() {
				res, err := orm.Objects[*StatTestModel](db, StatTestModelMeta).Aggregate(ctx, map[string]orm.Expression{"aggregation": agg})
				ormtest.AssertNoError(t, err)
				if p := toFloat64Ptr(res["aggregation"]); p == nil || *p != 0 {
					t.Fatalf("case %d Empty: got %v", i, res["aggregation"])
				}
			})
		}
	})

	tc.RunCtx("TestStatisticsAggregate/test_corr_general", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		seedStats(t, ctx, db)
		res, err := orm.Objects[*StatTestModel](db, StatTestModelMeta).Aggregate(ctx, map[string]orm.Expression{"corr": orm.Corr("int2", "int1")})
		ormtest.AssertNoError(t, err)
		if *toFloat64Ptr(res["corr"]) != -1.0 {
			t.Fatalf("got %v", res)
		}
	})

	tc.RunCtx("TestStatisticsAggregate/test_covar_pop_general", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		seedStats(t, ctx, db)
		res, err := orm.Objects[*StatTestModel](db, StatTestModelMeta).Aggregate(ctx, map[string]orm.Expression{"covarpop": orm.CovarPop("int2", "int1")})
		ormtest.AssertNoError(t, err)
		if math.Abs(*toFloat64Ptr(res["covarpop"])-(-2.0/3.0)) > 0.05 {
			t.Fatalf("got %v", res)
		}
	})

	tc.RunCtx("TestStatisticsAggregate/test_covar_pop_sample", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		seedStats(t, ctx, db)
		res, err := orm.Objects[*StatTestModel](db, StatTestModelMeta).Aggregate(ctx, map[string]orm.Expression{"covarpop": orm.CovarPop("int2", "int1", orm.WithSample())})
		ormtest.AssertNoError(t, err)
		if *toFloat64Ptr(res["covarpop"]) != -1.0 {
			t.Fatalf("got %v", res)
		}
	})

	tc.RunCtx("TestStatisticsAggregate/test_regr_avgx_general", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		seedStats(t, ctx, db)
		res, err := orm.Objects[*StatTestModel](db, StatTestModelMeta).Aggregate(ctx, map[string]orm.Expression{"regravgx": orm.RegrAvgX("int2", "int1")})
		ormtest.AssertNoError(t, err)
		if *toFloat64Ptr(res["regravgx"]) != 2.0 {
			t.Fatalf("got %v", res)
		}
	})

	tc.RunCtx("TestStatisticsAggregate/test_regr_avgy_general", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		seedStats(t, ctx, db)
		res, err := orm.Objects[*StatTestModel](db, StatTestModelMeta).Aggregate(ctx, map[string]orm.Expression{"regravgy": orm.RegrAvgY("int2", "int1")})
		ormtest.AssertNoError(t, err)
		if *toFloat64Ptr(res["regravgy"]) != 2.0 {
			t.Fatalf("got %v", res)
		}
	})

	tc.RunCtx("TestStatisticsAggregate/test_regr_count_general", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		seedStats(t, ctx, db)
		res, err := orm.Objects[*StatTestModel](db, StatTestModelMeta).Aggregate(ctx, map[string]orm.Expression{"regrcount": orm.RegrCount("int2", "int1")})
		ormtest.AssertNoError(t, err)
		if toInt64(res["regrcount"]) != 3 {
			t.Fatalf("got %v", res)
		}
	})

	tc.RunCtx("TestStatisticsAggregate/test_regr_count_default", func(t *testing.T, _ context.Context, _ *conn.DB) {
		agg := orm.RegrCount("int2", "int1", orm.WithAggDefault(0))
		if agg.Err == nil || !strings.Contains(agg.Err.Error(), "RegrCount does not allow default.") {
			t.Fatalf("expected RegrCount default error, got %v", agg.Err)
		}
	})

	tc.RunCtx("TestStatisticsAggregate/test_regr_intercept_general", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		seedStats(t, ctx, db)
		res, err := orm.Objects[*StatTestModel](db, StatTestModelMeta).Aggregate(ctx, map[string]orm.Expression{"regrintercept": orm.RegrIntercept("int2", "int1")})
		ormtest.AssertNoError(t, err)
		if *toFloat64Ptr(res["regrintercept"]) != 4.0 {
			t.Fatalf("got %v", res)
		}
	})

	tc.RunCtx("TestStatisticsAggregate/test_regr_r2_general", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		seedStats(t, ctx, db)
		res, err := orm.Objects[*StatTestModel](db, StatTestModelMeta).Aggregate(ctx, map[string]orm.Expression{"regrr2": orm.RegrR2("int2", "int1")})
		ormtest.AssertNoError(t, err)
		if *toFloat64Ptr(res["regrr2"]) != 1.0 {
			t.Fatalf("got %v", res)
		}
	})

	tc.RunCtx("TestStatisticsAggregate/test_regr_slope_general", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		seedStats(t, ctx, db)
		res, err := orm.Objects[*StatTestModel](db, StatTestModelMeta).Aggregate(ctx, map[string]orm.Expression{"regrslope": orm.RegrSlope("int2", "int1")})
		ormtest.AssertNoError(t, err)
		if *toFloat64Ptr(res["regrslope"]) != -1.0 {
			t.Fatalf("got %v", res)
		}
	})

	tc.RunCtx("TestStatisticsAggregate/test_regr_sxx_general", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		seedStats(t, ctx, db)
		res, err := orm.Objects[*StatTestModel](db, StatTestModelMeta).Aggregate(ctx, map[string]orm.Expression{"regrsxx": orm.RegrSXX("int2", "int1")})
		ormtest.AssertNoError(t, err)
		if *toFloat64Ptr(res["regrsxx"]) != 2.0 {
			t.Fatalf("got %v", res)
		}
	})

	tc.RunCtx("TestStatisticsAggregate/test_regr_sxy_general", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		seedStats(t, ctx, db)
		res, err := orm.Objects[*StatTestModel](db, StatTestModelMeta).Aggregate(ctx, map[string]orm.Expression{"regrsxy": orm.RegrSXY("int2", "int1")})
		ormtest.AssertNoError(t, err)
		if *toFloat64Ptr(res["regrsxy"]) != -2.0 {
			t.Fatalf("got %v", res)
		}
	})

	tc.RunCtx("TestStatisticsAggregate/test_regr_syy_general", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		seedStats(t, ctx, db)
		res, err := orm.Objects[*StatTestModel](db, StatTestModelMeta).Aggregate(ctx, map[string]orm.Expression{"regrsyy": orm.RegrSYY("int2", "int1")})
		ormtest.AssertNoError(t, err)
		if *toFloat64Ptr(res["regrsyy"]) != 2.0 {
			t.Fatalf("got %v", res)
		}
	})

	tc.RunCtx("TestStatisticsAggregate/test_regr_avgx_with_related_obj_and_number_as_argument", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		seedStats(t, ctx, db)
		res, err := orm.Objects[*StatTestModel](db, StatTestModelMeta).Aggregate(ctx, map[string]orm.Expression{
			"complex_regravgx": orm.RegrAvgX(5, "related_field__integer_field"),
		})
		ormtest.AssertNoError(t, err)
		if *toFloat64Ptr(res["complex_regravgx"]) != 1.0 {
			t.Fatalf("got %v", res)
		}
	})
}

func aggEqual(a, b any) bool {
	if a == nil || b == nil {
		return a == b
	}
	na := normalizeAggVal(a)
	nb := normalizeAggVal(b)
	return reflect.DeepEqual(na, nb)
}

func aggCountEqual(a, b any) bool {
	sa, okA := normalizeAggVal(a).([]any)
	sb, okB := normalizeAggVal(b).([]any)
	if !okA || !okB {
		return aggEqual(a, b)
	}
	if len(sa) != len(sb) {
		return false
	}
	used := make([]bool, len(sb))
	for _, x := range sa {
		found := false
		for j, y := range sb {
			if !used[j] && reflect.DeepEqual(x, y) {
				used[j] = true
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

func normalizeAggVal(v any) any {
	if v == nil {
		return nil
	}
	switch x := v.(type) {
	case int:
		return int64(x)
	case int32:
		return int64(x)
	case int64:
		return x
	case float64:
		if x == float64(int64(x)) {
			return int64(x)
		}
		return x
	case []string:
		out := make([]any, len(x))
		for i, s := range x {
			out[i] = s
		}
		return out
	case []int64:
		out := make([]any, len(x))
		for i, n := range x {
			out[i] = n
		}
		return out
	case []bool:
		out := make([]any, len(x))
		for i, b := range x {
			out[i] = b
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, it := range x {
			out[i] = normalizeAggVal(it)
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, val := range x {
			out[k] = normalizeAggVal(val)
		}
		return out
	}
	rv := reflect.ValueOf(v)
	if rv.Kind() == reflect.Slice {
		out := make([]any, rv.Len())
		for i := 0; i < rv.Len(); i++ {
			out[i] = normalizeAggVal(rv.Index(i).Interface())
		}
		return out
	}
	return v
}
