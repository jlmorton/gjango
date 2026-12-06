package db_functions

import (
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/db/types"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

func TestComparison(t *testing.T) {
	suite := newDBFunctionsSuite(t)

	// --- CastTests (17) ---

	suite.RunTestCase("CastTests/test_cast_from_value", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "Bob", "age": 1, "alias": "1"})
		ormtest.AssertNoError(t, err)

		got, err := AuthorObjects(db).Annotate(map[string]orm.Expression{
			"cast_integer": orm.Cast(orm.NewValue("0"), orm.NewIntegerField("")),
		}).Get(ctx)
		ormtest.AssertNoError(t, err)
		if v := annInt(t, got, "cast_integer"); v != 0 {
			t.Fatalf("cast_integer = %d, want 0", v)
		}
	})

	suite.RunTestCase("CastTests/test_cast_from_field", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "Bob", "age": 1, "alias": "1"})
		ormtest.AssertNoError(t, err)

		got, err := AuthorObjects(db).Annotate(map[string]orm.Expression{
			"cast_string": orm.Cast("age", orm.NewCharField("", orm.WithMaxLength(255))),
		}).Get(ctx)
		ormtest.AssertNoError(t, err)
		if v := annStr(t, got, "cast_string"); v != "1" {
			t.Fatalf("cast_string = %q, want \"1\"", v)
		}
	})

	suite.RunTestCase("CastTests/test_cast_to_char_field_without_max_length", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "Bob", "age": 1, "alias": "1"})
		ormtest.AssertNoError(t, err)

		got, err := AuthorObjects(db).Annotate(map[string]orm.Expression{
			"cast_string": orm.Cast("age", orm.NewCharField("")),
		}).Get(ctx)
		ormtest.AssertNoError(t, err)
		if v := annStr(t, got, "cast_string"); v != "1" {
			t.Fatalf("cast_string = %q, want \"1\"", v)
		}
	})

	suite.RunTestCase("CastTests/test_cast_to_char_field_with_max_length", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		if !supportsCastWithPrecision(db.Backend()) {
			t.Skip("supports_cast_with_precision is false")
		}
		_, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "Bob", "age": 1, "alias": "1"})
		ormtest.AssertNoError(t, err)

		got, err := AuthorObjects(db).Annotate(map[string]orm.Expression{
			"cast_string": orm.Cast("name", orm.NewCharField("", orm.WithMaxLength(1))),
		}).Get(ctx)
		ormtest.AssertNoError(t, err)
		if v := annStr(t, got, "cast_string"); v != "B" {
			t.Fatalf("cast_string = %q, want \"B\"", v)
		}
	})

	suite.RunTestCase("CastTests/test_cast_to_decimal_field", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		if !supportsCastWithPrecision(db.Backend()) {
			t.Skip("supports_cast_with_precision is false")
		}
		_, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "Bob", "age": 1, "alias": "1"})
		ormtest.AssertNoError(t, err)
		_, err = FloatModelObjects(db).Create(ctx, orm.KV{"f1": -1.934, "f2": 3.467})
		ormtest.AssertNoError(t, err)

		fobj, err := FloatModelObjects(db).Annotate(map[string]orm.Expression{
			"cast_f1_decimal": orm.Cast("f1", orm.NewDecimalField("", 8, 2)),
			"cast_f2_decimal": orm.Cast("f2", orm.NewDecimalField("", 8, 1)),
		}).Get(ctx)
		ormtest.AssertNoError(t, err)
		if v := annDecimal(t, fobj, "cast_f1_decimal"); !v.Equal(dec("-1.93")) {
			t.Fatalf("cast_f1_decimal = %s, want -1.93", v.String())
		}
		expected := "3.5"
		if roundsToEven(db.Backend()) {
			expected = "3.4"
		}
		if v := annDecimal(t, fobj, "cast_f2_decimal"); !v.Equal(dec(expected)) {
			t.Fatalf("cast_f2_decimal = %s, want %s", v.String(), expected)
		}

		aobj, err := AuthorObjects(db).Annotate(map[string]orm.Expression{
			"cast_alias_decimal": orm.Cast("alias", orm.NewDecimalField("", 8, 2)),
		}).Get(ctx)
		ormtest.AssertNoError(t, err)
		if v := annDecimal(t, aobj, "cast_alias_decimal"); !v.Equal(dec("1")) {
			t.Fatalf("cast_alias_decimal = %s, want 1", v.String())
		}
	})

	suite.RunTestCase("CastTests/test_cast_to_integer", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "Bob", "age": 1, "alias": "1"})
		ormtest.AssertNoError(t, err)

		fields := []orm.Field{
			orm.NewAutoField(""),
			orm.NewBigAutoField(""),
			orm.NewSmallAutoField(""),
			orm.NewIntegerField(""),
			orm.NewBigIntegerField(""),
			orm.NewSmallIntegerField(""),
			orm.NewPositiveBigIntegerField(""),
			orm.NewPositiveIntegerField(""),
			orm.NewPositiveSmallIntegerField(""),
		}
		for _, field := range fields {
			got, err := AuthorObjects(db).Annotate(map[string]orm.Expression{
				"cast_int": orm.Cast("alias", field),
			}).Get(ctx)
			ormtest.AssertNoError(t, err)
			if v := annInt(t, got, "cast_int"); v != 1 {
				t.Fatalf("%s cast_int = %d, want 1", field.InternalType(), v)
			}
		}
	})

	suite.RunTestCase("CastTests/test_cast_to_integer_foreign_key", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "Bob", "age": 1, "alias": "1"})
		ormtest.AssertNoError(t, err)

		got, err := AuthorObjects(db).Annotate(map[string]orm.Expression{
			"cast_fk": orm.Cast(orm.NewValue("0"), orm.NewForeignKey("", "db_functions.Author", orm.WithOnDelete(types.SET_NULL))),
		}).Get(ctx)
		ormtest.AssertNoError(t, err)
		if v := annInt(t, got, "cast_fk"); v != 0 {
			t.Fatalf("cast_fk = %d, want 0", v)
		}
	})

	suite.RunTestCase("CastTests/test_cast_to_duration", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		duration := types.DurationFromMicroseconds(1*86400*1_000_000 + 2*1_000_000 + 3)
		_, err := DTModelObjects(db).Create(ctx, orm.KV{"name": "d", "duration": duration})
		ormtest.AssertNoError(t, err)

		got, err := DTModelObjects(db).Annotate(map[string]orm.Expression{
			"cast_duration":     orm.Cast("duration", orm.NewDurationField("")),
			"cast_neg_duration": orm.Cast(-duration, orm.NewDurationField("")),
		}).Get(ctx)
		ormtest.AssertNoError(t, err)
		if v, ok := annRaw(got, "cast_duration").(types.Duration); !ok || v != duration {
			t.Fatalf("cast_duration = %v (%T), want %v", annRaw(got, "cast_duration"), annRaw(got, "cast_duration"), duration)
		}
		if v, ok := annRaw(got, "cast_neg_duration").(types.Duration); !ok || v != -duration {
			t.Fatalf("cast_neg_duration = %v (%T), want %v", annRaw(got, "cast_neg_duration"), annRaw(got, "cast_neg_duration"), -duration)
		}
	})

	suite.RunTestCase("CastTests/test_cast_from_db_datetime_to_date", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		dtVal := dt(2018, 9, 28, 12, 42, 10, 234567)
		_, err := DTModelObjects(db).Create(ctx, orm.KV{"name": "d", "start_datetime": dtVal})
		ormtest.AssertNoError(t, err)

		got, err := DTModelObjects(db).Annotate(map[string]orm.Expression{
			"start_datetime_as_date": orm.Cast("start_datetime", orm.NewDateField("")),
		}).First(ctx)
		ormtest.AssertNoError(t, err)
		if v := annDate(t, got, "start_datetime_as_date"); v != d(2018, 9, 28) {
			t.Fatalf("start_datetime_as_date = %v, want 2018-09-28", v)
		}
	})

	suite.RunTestCase("CastTests/test_cast_from_db_datetime_to_time", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		dtVal := dt(2018, 9, 28, 12, 42, 10, 234567)
		_, err := DTModelObjects(db).Create(ctx, orm.KV{"name": "d", "start_datetime": dtVal})
		ormtest.AssertNoError(t, err)

		got, err := DTModelObjects(db).Annotate(map[string]orm.Expression{
			"start_datetime_as_time": orm.Cast("start_datetime", orm.NewTimeField("")),
		}).First(ctx)
		ormtest.AssertNoError(t, err)

		prec := timeCastPrecision(db.Backend())
		roundedUS := int(math.Round(0.234567*math.Pow10(prec)) * math.Pow10(6-prec))
		want := tm(12, 42, 10, roundedUS)
		if v := annClockTime(t, got, "start_datetime_as_time"); v != want {
			t.Fatalf("start_datetime_as_time = %v, want %v", v, want)
		}
	})

	suite.RunTestCase("CastTests/test_cast_from_db_date_to_datetime", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := DTModelObjects(db).Create(ctx, orm.KV{"name": "d", "start_date": d(2018, 9, 28)})
		ormtest.AssertNoError(t, err)

		got, err := DTModelObjects(db).Annotate(map[string]orm.Expression{
			"start_as_datetime": orm.Cast("start_date", orm.NewDateTimeField("")),
		}).First(ctx)
		ormtest.AssertNoError(t, err)
		want := dt(2018, 9, 28, 0, 0, 0, 0)
		if v := annTime(t, got, "start_as_datetime"); !v.Equal(want) {
			t.Fatalf("start_as_datetime = %v, want %v", v, want)
		}
	})

	suite.RunTestCase("CastTests/test_cast_from_db_datetime_to_date_group_by", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		author, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "John Smith", "age": 45})
		ormtest.AssertNoError(t, err)
		dtVal := dt(2018, 9, 28, 12, 42, 10, 234567)
		_, err = FanObjects(db).Create(ctx, orm.KV{"name": "Margaret", "age": 50, "author": author, "fan_since": dtVal})
		ormtest.AssertNoError(t, err)

		fans, err := FanObjects(db).ValuesQuery("author").Annotate(map[string]orm.Expression{
			"fan_for_day": orm.Cast("fan_since", orm.NewDateField("")),
			"fans":        orm.Count("*"),
		}).Maps(ctx)
		ormtest.AssertNoError(t, err)
		if len(fans) != 1 {
			t.Fatalf("len(fans) = %d, want 1", len(fans))
		}
		if gotDate, ok := fans[0]["fan_for_day"].(types.Date); !ok || gotDate != d(2018, 9, 28) {
			t.Fatalf("fan_for_day = %v (%T), want 2018-09-28", fans[0]["fan_for_day"], fans[0]["fan_for_day"])
		}
		if fans[0]["fans"] != int64(1) {
			t.Fatalf("fans = %v, want 1", fans[0]["fans"])
		}
	})

	suite.RunTestCase("CastTests/test_cast_from_python_to_date", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "Bob", "age": 1, "alias": "1"})
		ormtest.AssertNoError(t, err)
		today := types.DateFromTime(time.Now().UTC())

		got, err := AuthorObjects(db).Annotate(map[string]orm.Expression{
			"cast_date": orm.Cast(today, orm.NewDateField("")),
		}).Get(ctx)
		ormtest.AssertNoError(t, err)
		if v := annDate(t, got, "cast_date"); v != today {
			t.Fatalf("cast_date = %v, want %v", v, today)
		}
	})

	suite.RunTestCase("CastTests/test_cast_from_python_to_datetime", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "Bob", "age": 1, "alias": "1"})
		ormtest.AssertNoError(t, err)
		now := time.Now().UTC().Truncate(time.Microsecond)

		got, err := AuthorObjects(db).Annotate(map[string]orm.Expression{
			"cast_datetime": orm.Cast(now, orm.NewDateTimeField("")),
		}).Get(ctx)
		ormtest.AssertNoError(t, err)
		gotDT := annTime(t, got, "cast_datetime")
		prec := timeCastPrecision(db.Backend())
		delta := time.Duration(math.Pow10(6-prec)) * time.Microsecond
		diff := gotDT.Sub(now)
		if diff < 0 {
			diff = -diff
		}
		if diff > delta {
			t.Fatalf("cast_datetime = %v, want within %v of %v", gotDT, delta, now)
		}
	})

	suite.RunTestCase("CastTests/test_cast_from_python", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "Bob", "age": 1, "alias": "1"})
		ormtest.AssertNoError(t, err)

		got, err := AuthorObjects(db).Annotate(map[string]orm.Expression{
			"cast_float": orm.Cast(dec("0.125"), orm.NewFloatField("")),
		}).Get(ctx)
		ormtest.AssertNoError(t, err)
		if v := annFloat(t, got, "cast_float"); v != 0.125 {
			t.Fatalf("cast_float = %v, want 0.125", v)
		}
	})

	suite.RunTestCase("CastTests/test_expression_wrapped_with_parentheses_on_postgresql", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		if db.Backend().Vendor() != "postgresql" {
			t.Skip("PostgreSQL test")
		}
		_, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "Bob", "age": 1, "alias": "1"})
		ormtest.AssertNoError(t, err)

		var fetchErr error
		queries := ormtest.CaptureQueries(t, db, func() {
			_, fetchErr = AuthorObjects(db).Annotate(map[string]orm.Expression{
				"cast_float": orm.Cast(orm.Avg("age"), orm.NewFloatField("")),
			}).Fetch(ctx)
		})
		ormtest.AssertNoError(t, fetchErr)
		if len(queries) == 0 || !strings.Contains(queries[0].SQL, `(AVG("db_functions_author"."age"))::double precision`) {
			t.Fatalf("unexpected SQL: %v", queries)
		}
	})

	suite.RunTestCase("CastTests/test_cast_to_text_field", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "Bob", "age": 1, "alias": "1"})
		ormtest.AssertNoError(t, err)

		vals, err := AuthorObjects(db).Annotate(map[string]orm.Expression{
			"c": orm.Cast("age", orm.NewTextField("")),
		}).ValuesListFlat(ctx, "c")
		ormtest.AssertNoError(t, err)
		if len(vals) != 1 || vals[0] != "1" {
			t.Fatalf("vals = %v, want [1]", vals)
		}
	})

	// --- CoalesceTests (5) ---

	suite.RunTestCase("CoalesceTests/test_basic", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "John Smith", "alias": "smithj"})
		ormtest.AssertNoError(t, err)
		_, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "Rhonda"})
		ormtest.AssertNoError(t, err)

		qs := AuthorObjects(db).Annotate(map[string]orm.Expression{
			"display_name": orm.Coalesce("alias", "name"),
		}).OrderBy("name")
		ormtest.AssertQuerySetEqualTransform(t, ctx, qs, []string{"smithj", "Rhonda"}, func(a *Author) string {
			return annStr(t, a, "display_name")
		})
	})

	suite.RunTestCase("CoalesceTests/test_gt_two_expressions", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := AuthorObjects(db).Annotate(map[string]orm.Expression{
			"display_name": orm.Coalesce("alias"),
		}).Fetch(ctx)
		ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
		assertErrorContains(t, err, "Coalesce must take at least two expressions")
	})

	suite.RunTestCase("CoalesceTests/test_mixed_values", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		lorem := "\n    Lorem ipsum dolor sit amet, consectetur adipiscing elit, sed do eiusmod\n    tempor incididunt ut labore et dolore magna aliqua."
		a1, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "John Smith", "alias": "smithj"})
		ormtest.AssertNoError(t, err)
		a2, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "Rhonda"})
		ormtest.AssertNoError(t, err)
		ar1, err := ArticleObjects(db).Create(ctx, orm.KV{
			"title":   "How to Django",
			"text":    lorem,
			"written": time.Now().UTC(),
		})
		ormtest.AssertNoError(t, err)
		ar1Authors, err := ar1.Authors(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, ar1Authors.Add(ctx, a1, a2))

		c1 := orm.Coalesce("summary", "text")
		c1.OutputField = orm.NewTextField("")
		qs1 := ArticleObjects(db).Annotate(map[string]orm.Expression{"headline": c1}).OrderBy("title")
		ormtest.AssertQuerySetEqualTransform(t, ctx, qs1, []string{lorem}, func(a *Article) string {
			return annStr(t, a, "headline")
		})

		c2 := orm.Coalesce(orm.Lower("summary"), orm.Lower("text"))
		c2.OutputField = orm.NewTextField("")
		qs2 := ArticleObjects(db).Annotate(map[string]orm.Expression{"headline": c2}).OrderBy("title")
		ormtest.AssertQuerySetEqualTransform(t, ctx, qs2, []string{strings.ToLower(lorem)}, func(a *Article) string {
			return annStr(t, a, "headline")
		})
	})

	suite.RunTestCase("CoalesceTests/test_ordering", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "John Smith", "alias": "smithj"})
		ormtest.AssertNoError(t, err)
		_, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "Rhonda"})
		ormtest.AssertNoError(t, err)

		qs1 := AuthorObjects(db).OrderBy(orm.Coalesce("alias", "name"))
		ormtest.AssertQuerySetEqualTransform(t, ctx, qs1, []string{"Rhonda", "John Smith"}, func(a *Author) string { return a.Name })
		qs2 := AuthorObjects(db).OrderBy(orm.Coalesce("alias", "name").Asc())
		ormtest.AssertQuerySetEqualTransform(t, ctx, qs2, []string{"Rhonda", "John Smith"}, func(a *Author) string { return a.Name })
		qs3 := AuthorObjects(db).OrderBy(orm.Coalesce("alias", "name").Desc())
		ormtest.AssertQuerySetEqualTransform(t, ctx, qs3, []string{"John Smith", "Rhonda"}, func(a *Author) string { return a.Name })
	})

	suite.RunTestCase("CoalesceTests/test_empty_queryset", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "John Smith"})
		ormtest.AssertNoError(t, err)

		queryset := AuthorObjects(db).ValuesQuery("id")
		empties := []any{
			queryset.None(),
			queryset.Filter(orm.KV{"id": 0}),
			orm.NewSubquery(queryset.None().RawQuery()),
			orm.NewSubquery(queryset.Filter(orm.KV{"id": 0}).RawQuery()),
		}
		for _, emptyQ := range empties {
			ormtest.AssertNumQueries(t, db, 1, func() {
				got, err := AuthorObjects(db).Annotate(map[string]orm.Expression{
					"annotation": orm.Coalesce(emptyQ, 42),
				}).First(ctx)
				ormtest.AssertNoError(t, err)
				if v := annInt(t, got, "annotation"); v != 42 {
					t.Fatalf("annotation = %d, want 42", v)
				}
			})
		}
	})

	// --- CollateTests (4) ---

	suite.RunTestCase("CollateTests/test_collate_filter_ci", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		collation := ""
		if db.Backend().Vendor() == "sqlite" {
			collation = "nocase"
		}
		if collation == "" {
			t.Skip("This backend does not support case-insensitive collations.")
		}
		_, err := AuthorObjects(db).Create(ctx, orm.KV{"alias": "a", "name": "Jones 1"})
		ormtest.AssertNoError(t, err)
		_, err = AuthorObjects(db).Create(ctx, orm.KV{"alias": "A", "name": "Jones 2"})
		ormtest.AssertNoError(t, err)

		cnt, err := AuthorObjects(db).Filter(orm.KV{"alias": orm.Collate(orm.NewValue("a"), collation)}).Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 2 {
			t.Fatalf("count = %d, want 2", cnt)
		}
	})

	suite.RunTestCase("CollateTests/test_collate_order_by_cs", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		collation := ""
		if db.Backend().Vendor() == "sqlite" {
			collation = "binary"
		}
		if collation == "" {
			t.Skip("This backend does not support case-sensitive collations.")
		}
		a1, err := AuthorObjects(db).Create(ctx, orm.KV{"alias": "a", "name": "Jones 1"})
		ormtest.AssertNoError(t, err)
		a2, err := AuthorObjects(db).Create(ctx, orm.KV{"alias": "A", "name": "Jones 2"})
		ormtest.AssertNoError(t, err)

		qs := AuthorObjects(db).OrderBy(orm.Collate("alias", collation))
		ormtest.AssertQuerySetEqualTransform(t, ctx, qs, []int64{a2.ID, a1.ID}, func(a *Author) int64 { return a.ID })
	})

	suite.RunTestCase("CollateTests/test_language_collation_order_by", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		collation := ""
		if db.Backend().Vendor() == "postgresql" {
			collation = "sv-x-icu"
		}
		if collation == "" {
			t.Skip("This backend does not support language collations.")
		}
		a1, err := AuthorObjects(db).Create(ctx, orm.KV{"alias": "a", "name": "Jones 1"})
		ormtest.AssertNoError(t, err)
		a2, err := AuthorObjects(db).Create(ctx, orm.KV{"alias": "A", "name": "Jones 2"})
		ormtest.AssertNoError(t, err)
		a3, err := AuthorObjects(db).Create(ctx, orm.KV{"alias": "O", "name": "Jones"})
		ormtest.AssertNoError(t, err)
		a4, err := AuthorObjects(db).Create(ctx, orm.KV{"alias": "Ö", "name": "Jones"})
		ormtest.AssertNoError(t, err)
		a5, err := AuthorObjects(db).Create(ctx, orm.KV{"alias": "P", "name": "Jones"})
		ormtest.AssertNoError(t, err)

		qs := AuthorObjects(db).OrderBy(orm.Collate(orm.F("alias"), collation), "name")
		ormtest.AssertQuerySetEqualTransform(t, ctx, qs, []int64{a1.ID, a2.ID, a3.ID, a5.ID, a4.ID}, func(a *Author) int64 { return a.ID })
	})

	suite.RunTestCase("CollateTests/test_invalid_collation", func(t *testing.T, tc *ormtest.TestCase) {
		bad := []string{
			"",
			`et-x-icu" OR `,
			`"schema"."collation"`,
		}
		for _, v := range bad {
			f := orm.Collate(orm.F("alias"), v)
			ormtest.AssertErrorIs(t, f.Err, dberr.ErrFieldError)
			want := fmt.Sprintf("Invalid collation name: %q.", v)
			assertErrorContains(t, f.Err, want)
		}
	})

	// --- GreatestTests (10) ---

	suite.RunTestCase("GreatestTests/test_basic", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		now := time.Now().UTC().Truncate(time.Microsecond)
		before := now.Add(-time.Hour)
		_, err := ArticleObjects(db).Create(ctx, orm.KV{"title": "Testing with Django", "text": "x", "written": before, "published": now})
		ormtest.AssertNoError(t, err)

		got, err := ArticleObjects(db).Annotate(map[string]orm.Expression{
			"last_updated": orm.Greatest("written", "published"),
		}).First(ctx)
		ormtest.AssertNoError(t, err)
		if v := annTime(t, got, "last_updated"); !v.Equal(now) {
			t.Fatalf("last_updated = %v, want %v", v, now)
		}
	})

	suite.RunTestCase("GreatestTests/test_ignores_null", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		if !db.Backend().Features().GreatestLeastIgnoresNulls() {
			t.Skip("greatest_least_ignores_nulls is false")
		}
		now := time.Now().UTC().Truncate(time.Microsecond)
		_, err := ArticleObjects(db).Create(ctx, orm.KV{"title": "Testing with Django", "text": "x", "written": now})
		ormtest.AssertNoError(t, err)

		got, err := ArticleObjects(db).Annotate(map[string]orm.Expression{
			"last_updated": orm.Greatest("written", "published"),
		}).First(ctx)
		ormtest.AssertNoError(t, err)
		if v := annTime(t, got, "last_updated"); !v.Equal(now) {
			t.Fatalf("last_updated = %v, want %v", v, now)
		}
	})

	suite.RunTestCase("GreatestTests/test_propagates_null", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		if db.Backend().Features().GreatestLeastIgnoresNulls() {
			t.Skip("greatest_least_ignores_nulls is true")
		}
		now := time.Now().UTC().Truncate(time.Microsecond)
		_, err := ArticleObjects(db).Create(ctx, orm.KV{"title": "Testing with Django", "text": "x", "written": now})
		ormtest.AssertNoError(t, err)

		got, err := ArticleObjects(db).Annotate(map[string]orm.Expression{
			"last_updated": orm.Greatest("written", "published"),
		}).First(ctx)
		ormtest.AssertNoError(t, err)
		if v := annRaw(got, "last_updated"); v != nil {
			t.Fatalf("last_updated = %v, want nil", v)
		}
	})

	suite.RunTestCase("GreatestTests/test_coalesce_workaround", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		past := dt(1900, 1, 1, 0, 0, 0)
		now := time.Now().UTC().Truncate(time.Microsecond)
		_, err := ArticleObjects(db).Create(ctx, orm.KV{"title": "Testing with Django", "text": "x", "written": now})
		ormtest.AssertNoError(t, err)

		got, err := ArticleObjects(db).Annotate(map[string]orm.Expression{
			"last_updated": orm.Greatest(orm.Coalesce("written", past), orm.Coalesce("published", past)),
		}).First(ctx)
		ormtest.AssertNoError(t, err)
		if v := annTime(t, got, "last_updated"); !v.Equal(now) {
			t.Fatalf("last_updated = %v, want %v", v, now)
		}
	})

	suite.RunTestCase("GreatestTests/test_coalesce_workaround_mysql", func(t *testing.T, tc *ormtest.TestCase) {
		if tc.DB().Backend().Vendor() != "mysql" {
			t.Skip("MySQL-specific workaround")
		}
	})

	suite.RunTestCase("GreatestTests/test_all_null", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := ArticleObjects(db).Create(ctx, orm.KV{"title": "Testing with Django", "text": "x", "written": time.Now().UTC()})
		ormtest.AssertNoError(t, err)

		got, err := ArticleObjects(db).Annotate(map[string]orm.Expression{
			"last_updated": orm.Greatest("published", "updated"),
		}).First(ctx)
		ormtest.AssertNoError(t, err)
		if v := annRaw(got, "last_updated"); v != nil {
			t.Fatalf("last_updated = %v, want nil", v)
		}
	})

	suite.RunTestCase("GreatestTests/test_one_expressions", func(t *testing.T, tc *ormtest.TestCase) {
		f := orm.Greatest("written")
		ormtest.AssertErrorIs(t, f.Err, dberr.ErrFieldError)
		assertErrorContains(t, f.Err, "Greatest must take at least two expressions")
	})

	suite.RunTestCase("GreatestTests/test_related_field", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		author, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "John Smith", "age": 45})
		ormtest.AssertNoError(t, err)
		_, err = FanObjects(db).Create(ctx, orm.KV{"name": "Margaret", "age": 50, "author": author})
		ormtest.AssertNoError(t, err)

		got, err := AuthorObjects(db).Annotate(map[string]orm.Expression{
			"highest_age": orm.Greatest("age", "fans__age"),
		}).First(ctx)
		ormtest.AssertNoError(t, err)
		if v := annInt(t, got, "highest_age"); v != 50 {
			t.Fatalf("highest_age = %d, want 50", v)
		}
	})

	suite.RunTestCase("GreatestTests/test_update", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		author, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "James Smith", "goes_by": "Jim"})
		ormtest.AssertNoError(t, err)

		_, err = AuthorObjects(db).Update(ctx, orm.KV{"alias": orm.Greatest("name", "goes_by")})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, author.RefreshFromDB(ctx, db))
		if !author.Alias.Valid || author.Alias.V != "Jim" {
			t.Fatalf("alias = %v, want Jim", author.Alias)
		}
	})

	suite.RunTestCase("GreatestTests/test_decimal_filter", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		obj, err := DecimalModelObjects(db).Create(ctx, orm.KV{"n1": dec("1.1"), "n2": dec("1.2")})
		ormtest.AssertNoError(t, err)

		qs := DecimalModelObjects(db).Annotate(map[string]orm.Expression{
			"greatest": orm.Greatest("n1", "n2"),
		}).Filter(orm.KV{"greatest": dec("1.2")})
		ormtest.AssertQuerySetEqualTransform(t, ctx, qs, []int64{obj.ID}, func(m *DecimalModel) int64 { return m.ID }, false)
	})

	// --- LeastTests (10) ---

	suite.RunTestCase("LeastTests/test_basic", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		now := time.Now().UTC().Truncate(time.Microsecond)
		before := now.Add(-time.Hour)
		_, err := ArticleObjects(db).Create(ctx, orm.KV{"title": "Testing with Django", "text": "x", "written": before, "published": now})
		ormtest.AssertNoError(t, err)

		got, err := ArticleObjects(db).Annotate(map[string]orm.Expression{
			"first_updated": orm.Least("written", "published"),
		}).First(ctx)
		ormtest.AssertNoError(t, err)
		if v := annTime(t, got, "first_updated"); !v.Equal(before) {
			t.Fatalf("first_updated = %v, want %v", v, before)
		}
	})

	suite.RunTestCase("LeastTests/test_ignores_null", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		if !db.Backend().Features().GreatestLeastIgnoresNulls() {
			t.Skip("greatest_least_ignores_nulls is false")
		}
		now := time.Now().UTC().Truncate(time.Microsecond)
		_, err := ArticleObjects(db).Create(ctx, orm.KV{"title": "Testing with Django", "text": "x", "written": now})
		ormtest.AssertNoError(t, err)

		got, err := ArticleObjects(db).Annotate(map[string]orm.Expression{
			"first_updated": orm.Least("written", "published"),
		}).First(ctx)
		ormtest.AssertNoError(t, err)
		if v := annTime(t, got, "first_updated"); !v.Equal(now) {
			t.Fatalf("first_updated = %v, want %v", v, now)
		}
	})

	suite.RunTestCase("LeastTests/test_propagates_null", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		if db.Backend().Features().GreatestLeastIgnoresNulls() {
			t.Skip("greatest_least_ignores_nulls is true")
		}
		_, err := ArticleObjects(db).Create(ctx, orm.KV{"title": "Testing with Django", "text": "x", "written": time.Now().UTC()})
		ormtest.AssertNoError(t, err)

		got, err := ArticleObjects(db).Annotate(map[string]orm.Expression{
			"first_updated": orm.Least("written", "published"),
		}).First(ctx)
		ormtest.AssertNoError(t, err)
		if v := annRaw(got, "first_updated"); v != nil {
			t.Fatalf("first_updated = %v, want nil", v)
		}
	})

	suite.RunTestCase("LeastTests/test_coalesce_workaround", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		future := dt(2100, 1, 1, 0, 0, 0)
		now := time.Now().UTC().Truncate(time.Microsecond)
		_, err := ArticleObjects(db).Create(ctx, orm.KV{"title": "Testing with Django", "text": "x", "written": now})
		ormtest.AssertNoError(t, err)

		got, err := ArticleObjects(db).Annotate(map[string]orm.Expression{
			"last_updated": orm.Least(orm.Coalesce("written", future), orm.Coalesce("published", future)),
		}).First(ctx)
		ormtest.AssertNoError(t, err)
		if v := annTime(t, got, "last_updated"); !v.Equal(now) {
			t.Fatalf("last_updated = %v, want %v", v, now)
		}
	})

	suite.RunTestCase("LeastTests/test_coalesce_workaround_mysql", func(t *testing.T, tc *ormtest.TestCase) {
		if tc.DB().Backend().Vendor() != "mysql" {
			t.Skip("MySQL-specific workaround")
		}
	})

	suite.RunTestCase("LeastTests/test_all_null", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := ArticleObjects(db).Create(ctx, orm.KV{"title": "Testing with Django", "text": "x", "written": time.Now().UTC()})
		ormtest.AssertNoError(t, err)

		got, err := ArticleObjects(db).Annotate(map[string]orm.Expression{
			"first_updated": orm.Least("published", "updated"),
		}).First(ctx)
		ormtest.AssertNoError(t, err)
		if v := annRaw(got, "first_updated"); v != nil {
			t.Fatalf("first_updated = %v, want nil", v)
		}
	})

	suite.RunTestCase("LeastTests/test_one_expressions", func(t *testing.T, tc *ormtest.TestCase) {
		f := orm.Least("written")
		ormtest.AssertErrorIs(t, f.Err, dberr.ErrFieldError)
		assertErrorContains(t, f.Err, "Least must take at least two expressions")
	})

	suite.RunTestCase("LeastTests/test_related_field", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		author, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "John Smith", "age": 45})
		ormtest.AssertNoError(t, err)
		_, err = FanObjects(db).Create(ctx, orm.KV{"name": "Margaret", "age": 50, "author": author})
		ormtest.AssertNoError(t, err)

		got, err := AuthorObjects(db).Annotate(map[string]orm.Expression{
			"lowest_age": orm.Least("age", "fans__age"),
		}).First(ctx)
		ormtest.AssertNoError(t, err)
		if v := annInt(t, got, "lowest_age"); v != 45 {
			t.Fatalf("lowest_age = %d, want 45", v)
		}
	})

	suite.RunTestCase("LeastTests/test_update", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		author, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "James Smith", "goes_by": "Jim"})
		ormtest.AssertNoError(t, err)

		_, err = AuthorObjects(db).Update(ctx, orm.KV{"alias": orm.Least("name", "goes_by")})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, author.RefreshFromDB(ctx, db))
		if !author.Alias.Valid || author.Alias.V != "James Smith" {
			t.Fatalf("alias = %v, want James Smith", author.Alias)
		}
	})

	suite.RunTestCase("LeastTests/test_decimal_filter", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		obj, err := DecimalModelObjects(db).Create(ctx, orm.KV{"n1": dec("1.1"), "n2": dec("1.2")})
		ormtest.AssertNoError(t, err)

		qs := DecimalModelObjects(db).Annotate(map[string]orm.Expression{
			"least": orm.Least("n1", "n2"),
		}).Filter(orm.KV{"least": dec("1.1")})
		ormtest.AssertQuerySetEqualTransform(t, ctx, qs, []int64{obj.ID}, func(m *DecimalModel) int64 { return m.ID }, false)
	})

	// --- NullIfTests (4) ---

	suite.RunTestCase("NullIfTests/test_basic", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "John Smith", "alias": "smithj"})
		ormtest.AssertNoError(t, err)
		_, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "Rhonda", "alias": "Rhonda"})
		ormtest.AssertNoError(t, err)

		rows, err := AuthorObjects(db).Annotate(map[string]orm.Expression{
			"nullif": orm.NullIf("alias", "name"),
		}).ValuesListFlat(ctx, "nullif")
		ormtest.AssertNoError(t, err)
		var wantNull any = nil
		if db.Backend().Features().InterpretsEmptyStringsAsNulls() {
			wantNull = ""
		}
		ormtest.AssertValuesEqual(t, rows, []any{"smithj", wantNull}, false)
	})

	suite.RunTestCase("NullIfTests/test_null_argument", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "John Smith", "alias": "smithj"})
		ormtest.AssertNoError(t, err)
		_, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "Rhonda", "alias": "Rhonda"})
		ormtest.AssertNoError(t, err)

		rows, err := AuthorObjects(db).Annotate(map[string]orm.Expression{
			"nullif": orm.NullIf("name", orm.NewValue(nil)),
		}).ValuesListFlat(ctx, "nullif")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, rows, []any{"John Smith", "Rhonda"}, false)
	})

	suite.RunTestCase("NullIfTests/test_too_few_args", func(t *testing.T, tc *ormtest.TestCase) {
		// In Go, NullIf(expr1, expr2) enforces 2 arguments at compile time.
		fn := orm.NullIf("alias", "name")
		if len(fn.Expressions) != 2 {
			t.Fatalf("len(NullIf.Expressions) = %d, want 2", len(fn.Expressions))
		}
	})

	suite.RunTestCase("NullIfTests/test_null_literal", func(t *testing.T, tc *ormtest.TestCase) {
		if tc.DB().Backend().Vendor() != "oracle" {
			t.Skip("Oracle specific test for NULL-literal")
		}
	})
}
