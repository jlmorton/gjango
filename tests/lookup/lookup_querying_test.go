package lookup

import (
	"context"
	"testing"

	"github.com/go-django-orm/go-django-orm/orm"
	"github.com/go-django-orm/go-django-orm/ormtest"
)

func TestLookupQueryingTests(t *testing.T) {
	suite := newLookupSuite(t)
	ctx := context.Background()
	db := suite.DB()

	s1, err := SeasonObjects(db).Create(ctx, orm.KV{"year": 1942, "gt": 1942})
	ormtest.AssertNoError(t, err)
	s2, err := SeasonObjects(db).Create(ctx, orm.KV{"year": 1842, "gt": 1942, "nulled_text_field": "text"})
	ormtest.AssertNoError(t, err)
	s3, err := SeasonObjects(db).Create(ctx, orm.KV{"year": 2042, "gt": 1942})
	ormtest.AssertNoError(t, err)

	_, err = GameObjects(db).Create(ctx, orm.KV{"season": s1, "home": "NY", "away": "Boston"})
	ormtest.AssertNoError(t, err)
	_, err = GameObjects(db).Create(ctx, orm.KV{"season": s1, "home": "NY", "away": "Tampa"})
	ormtest.AssertNoError(t, err)
	_, err = GameObjects(db).Create(ctx, orm.KV{"season": s3, "home": "Boston", "away": "Tampa"})
	ormtest.AssertNoError(t, err)

	suite.RunTestCase("LookupQueryingTests/test_annotate", func(t *testing.T, tc *ormtest.TestCase) {
		rows, err := SeasonObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"equal": orm.Exact(orm.F("year"), 1942),
		}).ValuesList(tc.Ctx(), "year", "equal")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, rows, [][]any{
			{int64(1942), true},
			{int64(1842), false},
			{int64(2042), false},
		}, false)
	})

	suite.RunTestCase("LookupQueryingTests/test_alias", func(t *testing.T, tc *ormtest.TestCase) {
		qs := SeasonObjects(tc.DB()).Alias(map[string]orm.Expression{
			"greater": orm.GreaterThan(orm.F("year"), 1910),
		}).Filter(orm.KV{"greater": true})
		ormtest.AssertQuerySetEqual(t, tc.Ctx(), qs, []any{s1, s3}, false)
	})

	suite.RunTestCase("LookupQueryingTests/test_annotate_value_greater_than_value", func(t *testing.T, tc *ormtest.TestCase) {
		rows, err := SeasonObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"greater": orm.GreaterThan(orm.NewValue(40), orm.NewValue(30)),
		}).ValuesList(tc.Ctx(), "year", "greater")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, rows, [][]any{
			{int64(1942), true},
			{int64(1842), true},
			{int64(2042), true},
		}, false)
	})

	suite.RunTestCase("LookupQueryingTests/test_annotate_field_greater_than_field", func(t *testing.T, tc *ormtest.TestCase) {
		rows, err := SeasonObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"greater": orm.GreaterThan(orm.F("year"), orm.F("gt")),
		}).ValuesList(tc.Ctx(), "year", "greater")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, rows, [][]any{
			{int64(1942), false},
			{int64(1842), false},
			{int64(2042), true},
		}, false)
	})

	suite.RunTestCase("LookupQueryingTests/test_annotate_field_greater_than_value", func(t *testing.T, tc *ormtest.TestCase) {
		rows, err := SeasonObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"greater": orm.GreaterThan(orm.F("year"), orm.NewValue(1930)),
		}).ValuesList(tc.Ctx(), "year", "greater")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, rows, [][]any{
			{int64(1942), true},
			{int64(1842), false},
			{int64(2042), true},
		}, false)
	})

	suite.RunTestCase("LookupQueryingTests/test_annotate_field_greater_than_literal", func(t *testing.T, tc *ormtest.TestCase) {
		rows, err := SeasonObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"greater": orm.GreaterThan(orm.F("year"), 1930),
		}).ValuesList(tc.Ctx(), "year", "greater")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, rows, [][]any{
			{int64(1942), true},
			{int64(1842), false},
			{int64(2042), true},
		}, false)
	})

	suite.RunTestCase("LookupQueryingTests/test_annotate_literal_greater_than_field", func(t *testing.T, tc *ormtest.TestCase) {
		rows, err := SeasonObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"greater": orm.GreaterThan(1930, orm.F("year")),
		}).ValuesList(tc.Ctx(), "year", "greater")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, rows, [][]any{
			{int64(1942), false},
			{int64(1842), true},
			{int64(2042), false},
		}, false)
	})

	suite.RunTestCase("LookupQueryingTests/test_annotate_less_than_float", func(t *testing.T, tc *ormtest.TestCase) {
		rows, err := SeasonObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"lesser": orm.LessThan(orm.F("year"), 1942.1),
		}).ValuesList(tc.Ctx(), "year", "lesser")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, rows, [][]any{
			{int64(1942), true},
			{int64(1842), true},
			{int64(2042), false},
		}, false)
	})

	suite.RunTestCase("LookupQueryingTests/test_annotate_greater_than_or_equal", func(t *testing.T, tc *ormtest.TestCase) {
		rows, err := SeasonObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"greater": orm.GreaterThanOrEqual(orm.F("year"), 1942),
		}).ValuesList(tc.Ctx(), "year", "greater")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, rows, [][]any{
			{int64(1942), true},
			{int64(1842), false},
			{int64(2042), true},
		}, false)
	})

	suite.RunTestCase("LookupQueryingTests/test_annotate_greater_than_or_equal_float", func(t *testing.T, tc *ormtest.TestCase) {
		rows, err := SeasonObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"greater": orm.GreaterThanOrEqual(orm.F("year"), 1942.1),
		}).ValuesList(tc.Ctx(), "year", "greater")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, rows, [][]any{
			{int64(1942), false},
			{int64(1842), false},
			{int64(2042), true},
		}, false)
	})

	suite.RunTestCase("LookupQueryingTests/test_combined_lookups", func(t *testing.T, tc *ormtest.TestCase) {
		expr := orm.Exact(orm.F("year"), 1942).Or(orm.GreaterThan(orm.F("year"), 1942))
		rows, err := SeasonObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"gte": expr,
		}).ValuesList(tc.Ctx(), "year", "gte")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, rows, [][]any{
			{int64(1942), true},
			{int64(1842), false},
			{int64(2042), true},
		}, false)
	})

	suite.RunTestCase("LookupQueryingTests/test_lookup_in_filter", func(t *testing.T, tc *ormtest.TestCase) {
		qs := SeasonObjects(tc.DB()).Filter(orm.GreaterThan(orm.F("year"), 1910))
		ormtest.AssertQuerySetEqual(t, tc.Ctx(), qs, []any{s1, s3}, false)
	})

	suite.RunTestCase("LookupQueryingTests/test_isnull_lookup_in_filter", func(t *testing.T, tc *ormtest.TestCase) {
		ormtest.AssertQuerySetEqual(
			t, tc.Ctx(),
			SeasonObjects(tc.DB()).Filter(orm.IsNull(orm.F("nulled_text_field"), false)),
			[]any{s2},
		)
		ormtest.AssertQuerySetEqual(
			t, tc.Ctx(),
			SeasonObjects(tc.DB()).Filter(orm.IsNull(orm.F("nulled_text_field"), true)),
			[]any{s1, s3},
			false,
		)
	})

	suite.RunTestCase("LookupQueryingTests/test_in_lookup_in_filter", func(t *testing.T, tc *ormtest.TestCase) {
		cases := []struct {
			years   []int64
			seasons []any
		}{
			{[]int64{}, []any{}},
			{[]int64{1942}, []any{s1}},
			{[]int64{1842}, []any{s2}},
			{[]int64{2042}, []any{s3}},
			{[]int64{1942, 1842}, []any{s1, s2}},
			{[]int64{1942, 2042}, []any{s1, s3}},
			{[]int64{1842, 2042}, []any{s2, s3}},
			{[]int64{1942, 1942, 1942}, []any{s1}},
			{[]int64{1942, 2042, 1842}, []any{s1, s2, s3}},
		}
		for _, c := range cases {
			qs := SeasonObjects(tc.DB()).Filter(orm.In(orm.F("year"), c.years)).OrderBy("pk")
			ormtest.AssertQuerySetEqual(t, tc.Ctx(), qs, c.seasons)
		}
	})

	suite.RunTestCase("LookupQueryingTests/test_filter_lookup_lhs", func(t *testing.T, tc *ormtest.TestCase) {
		qs := SeasonObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"before_20": orm.LessThan(orm.F("year"), 2000),
		}).Filter(orm.KV{"before_20": orm.LessThan(orm.F("year"), 1900)})
		ormtest.AssertQuerySetEqual(t, tc.Ctx(), qs, []any{s2, s3}, false)
	})

	suite.RunTestCase("LookupQueryingTests/test_filter_wrapped_lookup_lhs", func(t *testing.T, tc *ormtest.TestCase) {
		years, err := SeasonObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"before_20": orm.NewExpressionWrapper(orm.Q(orm.KV{"year__lt": 2000}), orm.NewBooleanField("")),
		}).Filter(orm.KV{"before_20": orm.LessThan(orm.F("year"), 1900)}).ValuesListFlat(tc.Ctx(), "year")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, years, []any{int64(1842), int64(2042)}, false)
	})

	suite.RunTestCase("LookupQueryingTests/test_filter_exists_lhs", func(t *testing.T, tc *ormtest.TestCase) {
		qs := SeasonObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"before_20": orm.NewExists(
				SeasonObjects(tc.DB()).Filter(orm.KV{"pk": orm.OuterRef("pk"), "year__lt": 2000}).RawQuery(),
			),
		}).Filter(orm.KV{"before_20": orm.LessThan(orm.F("year"), 1900)})
		ormtest.AssertQuerySetEqual(t, tc.Ctx(), qs, []any{s2, s3}, false)
	})

	suite.RunTestCase("LookupQueryingTests/test_filter_subquery_lhs", func(t *testing.T, tc *ormtest.TestCase) {
		inner := SeasonObjects(tc.DB()).Filter(orm.KV{"pk": orm.OuterRef("pk")}).Annotate(map[string]orm.Expression{
			"lesser": orm.LessThan(orm.F("year"), 2000),
		}).ValuesQuery("lesser")
		qs := SeasonObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"before_20": orm.NewSubquery(inner.RawQuery()),
		}).Filter(orm.KV{"before_20": orm.LessThan(orm.F("year"), 1900)})
		ormtest.AssertQuerySetEqual(t, tc.Ctx(), qs, []any{s2, s3}, false)
	})

	suite.RunTestCase("LookupQueryingTests/test_combined_lookups_in_filter", func(t *testing.T, tc *ormtest.TestCase) {
		expr := orm.Exact(orm.F("year"), 1942).Or(orm.GreaterThan(orm.F("year"), 1942))
		qs := SeasonObjects(tc.DB()).Filter(expr)
		ormtest.AssertQuerySetEqual(t, tc.Ctx(), qs, []any{s1, s3}, false)
	})

	suite.RunTestCase("LookupQueryingTests/test_combined_annotated_lookups_in_filter", func(t *testing.T, tc *ormtest.TestCase) {
		expr := orm.Exact(orm.F("year"), 1942).Or(orm.GreaterThan(orm.F("year"), 1942))
		qs := SeasonObjects(tc.DB()).Annotate(map[string]orm.Expression{"gte": expr}).Filter(orm.KV{"gte": true})
		ormtest.AssertQuerySetEqual(t, tc.Ctx(), qs, []any{s1, s3}, false)
	})

	suite.RunTestCase("LookupQueryingTests/test_combined_annotated_lookups_in_filter_false", func(t *testing.T, tc *ormtest.TestCase) {
		expr := orm.Exact(orm.F("year"), 1942).Or(orm.GreaterThan(orm.F("year"), 1942))
		qs := SeasonObjects(tc.DB()).Annotate(map[string]orm.Expression{"gte": expr}).Filter(orm.KV{"gte": false})
		ormtest.AssertQuerySetEqual(t, tc.Ctx(), qs, []any{s2})
	})

	suite.RunTestCase("LookupQueryingTests/test_lookup_in_order_by", func(t *testing.T, tc *ormtest.TestCase) {
		qs := SeasonObjects(tc.DB()).OrderBy(orm.LessThan(orm.F("year"), 1910), orm.F("year"))
		ormtest.AssertQuerySetEqual(t, tc.Ctx(), qs, []any{s1, s3, s2})
	})

	suite.RunTestCase("LookupQueryingTests/test_aggregate_combined_lookup", func(t *testing.T, tc *ormtest.TestCase) {
		expr := orm.Cast(orm.GreaterThan(orm.F("year"), 1900), orm.NewIntegerField(""))
		res, err := SeasonObjects(tc.DB()).Aggregate(tc.Ctx(), map[string]orm.Expression{"modern": orm.Sum(expr)})
		ormtest.AssertNoError(t, err)
		if res["modern"] != int64(2) {
			t.Fatalf("expected modern == 2, got %#v (%T)", res["modern"], res["modern"])
		}
	})

	suite.RunTestCase("LookupQueryingTests/test_conditional_expression", func(t *testing.T, tc *ormtest.TestCase) {
		qs := SeasonObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"century": orm.NewCase(
				[]*orm.When{
					orm.NewWhen(
						orm.GreaterThan(orm.F("year"), 1900).And(orm.LessThanOrEqual(orm.F("year"), 2000)),
						orm.NewValue("20th"),
					),
				},
				orm.NewValue("other"),
				orm.NewCharField(""),
			),
		})
		rows, err := qs.Values(tc.Ctx(), "year", "century")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, rows, []map[string]any{
			{"year": int64(1942), "century": "20th"},
			{"year": int64(1842), "century": "other"},
			{"year": int64(2042), "century": "other"},
		}, false)
	})

	suite.RunTestCase("LookupQueryingTests/test_multivalued_join_reuse", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()

		got1, err := SeasonObjects(db).Get(ctx, orm.Exact(orm.F("games__home"), "NY"), orm.KV{"games__away": "Boston"})
		ormtest.AssertNoError(t, err)
		if !orm.Equal(got1, s1) {
			t.Fatalf("expected s1, got %v", got1)
		}

		got2, err := SeasonObjects(db).Get(ctx, orm.Q(orm.Exact(orm.F("games__home"), "NY"), orm.KV{"games__away": "Boston"}))
		ormtest.AssertNoError(t, err)
		if !orm.Equal(got2, s1) {
			t.Fatalf("expected s1, got %v", got2)
		}

		got3, err := SeasonObjects(db).Get(ctx, orm.Exact(orm.F("games__home"), "NY").And(orm.Exact(orm.F("games__away"), "Boston")))
		ormtest.AssertNoError(t, err)
		if !orm.Equal(got3, s1) {
			t.Fatalf("expected s1, got %v", got3)
		}
	})
}
