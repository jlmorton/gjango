package db_functions

import (
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/db/types"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

func truncateTimeTo(v time.Time, kind string, tz *time.Location) time.Time {
	if tz != nil {
		v = v.In(tz)
	}
	switch kind {
	case "second":
		return time.Date(v.Year(), v.Month(), v.Day(), v.Hour(), v.Minute(), v.Second(), 0, time.UTC)
	case "minute":
		return time.Date(v.Year(), v.Month(), v.Day(), v.Hour(), v.Minute(), 0, 0, time.UTC)
	case "hour":
		return time.Date(v.Year(), v.Month(), v.Day(), v.Hour(), 0, 0, 0, time.UTC)
	case "day":
		return time.Date(v.Year(), v.Month(), v.Day(), 0, 0, 0, 0, time.UTC)
	case "week":
		isoWD := int(v.Weekday())
		if isoWD == 0 {
			isoWD = 7
		}
		mon := v.AddDate(0, 0, -(isoWD - 1))
		return time.Date(mon.Year(), mon.Month(), mon.Day(), 0, 0, 0, 0, time.UTC)
	case "month":
		return time.Date(v.Year(), v.Month(), 1, 0, 0, 0, 0, time.UTC)
	case "quarter":
		qm := time.Month(int(v.Month()) - (int(v.Month())-1)%3)
		return time.Date(v.Year(), qm, 1, 0, 0, 0, 0, time.UTC)
	default:
		return time.Date(v.Year(), time.January, 1, 0, 0, 0, 0, time.UTC)
	}
}

func truncateDateTo(v types.Date, kind string) types.Date {
	t := truncateTimeTo(v.Time(), kind, nil)
	return types.DateFromTime(t)
}

func truncateClockTo(v types.Time, kind string) types.Time {
	switch kind {
	case "hour":
		return types.NewTime(v.Hour, 0, 0, 0)
	case "minute":
		return types.NewTime(v.Hour, v.Minute, 0, 0)
	case "second":
		return types.NewTime(v.Hour, v.Minute, v.Second, 0)
	default:
		return v
	}
}

func createDTModel(t *testing.T, tc *ormtest.TestCase, start, end *time.Time) *DTModel {
	t.Helper()
	kv := orm.KV{"name": "None"}
	if start != nil {
		kv["name"] = start.Format(time.RFC3339Nano)
		kv["start_datetime"] = *start
		kv["start_date"] = types.DateFromTime(*start)
		kv["start_time"] = types.TimeFromTime(*start)
	}
	if end != nil {
		kv["end_datetime"] = *end
		kv["end_date"] = types.DateFromTime(*end)
		kv["end_time"] = types.TimeFromTime(*end)
	}
	if start != nil && end != nil {
		kv["duration"] = types.Duration(end.Sub(*start))
	}
	m, err := DTModelObjects(tc.DB()).Create(tc.Ctx(), kv)
	ormtest.AssertNoError(t, err)
	return m
}

func querySQL[T orm.Model](t *testing.T, tc *ormtest.TestCase, qs *orm.QuerySet[T]) string {
	t.Helper()
	sqlStr, _, err := orm.NewSQLCompiler(qs.RawQuery(), tc.DB().Backend()).AsSQL(true, true)
	ormtest.AssertNoError(t, err)
	return strings.ToLower(sqlStr)
}

func TestDatetime(t *testing.T) {
	suite := newDBFunctionsSuite(t)

	// --- NowTests (2) ---

	suite.RunTestCase("NowTests/test_basic", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		lorem := "\n    Lorem ipsum dolor sit amet, consectetur adipiscing elit, sed do eiusmod\n    tempor incididunt ut labore et dolore magna aliqua."
		a1, err := ArticleObjects(db).Create(ctx, orm.KV{"title": "How to Django", "text": lorem, "written": time.Now().UTC()})
		ormtest.AssertNoError(t, err)
		a2, err := ArticleObjects(db).Create(ctx, orm.KV{"title": "How to Time Travel", "text": lorem, "written": time.Now().UTC()})
		ormtest.AssertNoError(t, err)

		n, err := ArticleObjects(db).Filter(orm.KV{"id": a1.ID, "published__isnull": true}).Update(ctx, orm.KV{"published": orm.Now()})
		ormtest.AssertNoError(t, err)
		if n != 1 {
			t.Fatalf("updated = %d, want 1", n)
		}
		n, err = ArticleObjects(db).Filter(orm.KV{"id": a1.ID, "published__isnull": true}).Update(ctx, orm.KV{"published": orm.Now()})
		ormtest.AssertNoError(t, err)
		if n != 0 {
			t.Fatalf("updated = %d, want 0", n)
		}
		ormtest.AssertNoError(t, a1.RefreshFromDB(ctx, db))
		if !a1.Published.Valid {
			t.Fatal("expected a1.Published to be set")
		}

		a2.State().SetPendingExpr("published", orm.Now().Add(types.Duration(48*time.Hour)))
		ormtest.AssertNoError(t, a2.Save(ctx, db))
		ormtest.AssertNoError(t, a2.RefreshFromDB(ctx, db))
		if !a2.Published.Valid {
			t.Fatal("expected a2.Published to be set")
		}

		ormtest.AssertQuerySetEqualTransform(t, ctx, ArticleObjects(db).Filter(orm.KV{"published__lte": orm.Now()}), []string{"How to Django"}, func(a *Article) string { return a.Title })
		ormtest.AssertQuerySetEqualTransform(t, ctx, ArticleObjects(db).Filter(orm.KV{"published__gt": orm.Now()}), []string{"How to Time Travel"}, func(a *Article) string { return a.Title })
	})

	suite.RunTestCase("NowTests/test_microseconds", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := ArticleObjects(db).Create(ctx, orm.KV{"title": "How to Django", "text": "x", "written": time.Now().UTC()})
		ormtest.AssertNoError(t, err)

		got, err := ArticleObjects(db).Annotate(map[string]orm.Expression{
			"now_string": orm.Cast(orm.Now(), orm.NewTextField("")),
		}).Get(ctx)
		ormtest.AssertNoError(t, err)
		nowStr := annStr(t, got, "now_string")
		prec := timeCastPrecision(db.Backend())
		re := regexp.MustCompile(fmt.Sprintf(`^.*\.\d{1,%d}`, prec))
		if !re.MatchString(nowStr) {
			t.Fatalf("now_string = %q does not match %s", nowStr, re.String())
		}
	})

	// --- DateFunctionTests (46) ---

	suite.RunTestCase("DateFunctionTests/test_extract_year_exact_lookup", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		startDT := dt(2015, 6, 15, 14, 10, 0)
		endDT := dt(2016, 6, 15, 14, 10, 0)
		createDTModel(t, tc, &startDT, &endDT)
		createDTModel(t, tc, &endDT, &startDT)

		for _, lookup := range []string{"year", "iso_year"} {
			qs := DTModelObjects(db).Filter(orm.KV{fmt.Sprintf("start_datetime__%s__exact", lookup): 2015})
			cnt, err := qs.Count(ctx)
			ormtest.AssertNoError(t, err)
			if cnt != 1 {
				t.Fatalf("%s__exact count = %d, want 1", lookup, cnt)
			}
			qStr := querySQL(t, tc, qs)
			if strings.Count(qStr, " between ") != 1 || strings.Count(qStr, "extract") != 0 {
				t.Fatalf("%s__exact SQL mismatch: %s", lookup, qStr)
			}

			qs = DTModelObjects(db).Filter(orm.KV{fmt.Sprintf("start_datetime__%s", lookup): 2015})
			cnt, err = qs.Count(ctx)
			ormtest.AssertNoError(t, err)
			if cnt != 1 {
				t.Fatalf("%s count = %d, want 1", lookup, cnt)
			}
			qStr = querySQL(t, tc, qs)
			if strings.Count(qStr, " between ") != 1 || strings.Count(qStr, "extract") != 0 {
				t.Fatalf("%s SQL mismatch: %s", lookup, qStr)
			}

			qs = DTModelObjects(db).Filter(orm.KV{fmt.Sprintf("start_date__%s", lookup): 2015})
			cnt, err = qs.Count(ctx)
			ormtest.AssertNoError(t, err)
			if cnt != 1 {
				t.Fatalf("start_date__%s count = %d, want 1", lookup, cnt)
			}
			qStr = querySQL(t, tc, qs)
			if strings.Count(qStr, " between ") != 1 || strings.Count(qStr, "extract") != 0 {
				t.Fatalf("start_date__%s SQL mismatch: %s", lookup, qStr)
			}

			qs = DTModelObjects(db).Annotate(map[string]orm.Expression{
				"start_year": orm.ExtractYear("start_datetime"),
			}).Filter(orm.KV{"end_datetime__year": orm.F("start_year").Add(1)})
			cnt, err = qs.Count(ctx)
			ormtest.AssertNoError(t, err)
			if cnt != 1 {
				t.Fatalf("expr rhs count = %d, want 1", cnt)
			}
			qStr = querySQL(t, tc, qs)
			if strings.Count(qStr, " between ") != 0 || strings.Count(qStr, "extract") != 3 {
				t.Fatalf("expr rhs SQL mismatch: %s", qStr)
			}
		}
	})

	suite.RunTestCase("DateFunctionTests/test_extract_year_greaterthan_lookup", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		startDT := dt(2015, 6, 15, 14, 10, 0)
		endDT := dt(2016, 6, 15, 14, 10, 0)
		createDTModel(t, tc, &startDT, &endDT)
		createDTModel(t, tc, &endDT, &startDT)

		for _, lookup := range []string{"year", "iso_year"} {
			qs := DTModelObjects(db).Filter(orm.KV{fmt.Sprintf("start_datetime__%s__gt", lookup): 2015})
			cnt, err := qs.Count(ctx)
			ormtest.AssertNoError(t, err)
			if cnt != 1 || strings.Count(querySQL(t, tc, qs), "extract") != 0 {
				t.Fatalf("%s__gt failed", lookup)
			}

			qs = DTModelObjects(db).Filter(orm.KV{fmt.Sprintf("start_datetime__%s__gte", lookup): 2015})
			cnt, err = qs.Count(ctx)
			ormtest.AssertNoError(t, err)
			if cnt != 2 || strings.Count(querySQL(t, tc, qs), "extract") != 0 {
				t.Fatalf("%s__gte failed", lookup)
			}

			qs = DTModelObjects(db).Annotate(map[string]orm.Expression{
				"start_year": orm.ExtractYear("start_datetime"),
			}).Filter(orm.KV{fmt.Sprintf("end_datetime__%s__gte", lookup): orm.F("start_year")})
			cnt, err = qs.Count(ctx)
			ormtest.AssertNoError(t, err)
			if cnt != 1 || strings.Count(querySQL(t, tc, qs), "extract") < 2 {
				t.Fatalf("%s__gte expr failed", lookup)
			}
		}
	})

	suite.RunTestCase("DateFunctionTests/test_extract_year_lessthan_lookup", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		startDT := dt(2015, 6, 15, 14, 10, 0)
		endDT := dt(2016, 6, 15, 14, 10, 0)
		createDTModel(t, tc, &startDT, &endDT)
		createDTModel(t, tc, &endDT, &startDT)

		for _, lookup := range []string{"year", "iso_year"} {
			qs := DTModelObjects(db).Filter(orm.KV{fmt.Sprintf("start_datetime__%s__lt", lookup): 2016})
			cnt, err := qs.Count(ctx)
			ormtest.AssertNoError(t, err)
			if cnt != 1 || strings.Count(querySQL(t, tc, qs), "extract") != 0 {
				t.Fatalf("%s__lt failed", lookup)
			}

			qs = DTModelObjects(db).Filter(orm.KV{fmt.Sprintf("start_datetime__%s__lte", lookup): 2016})
			cnt, err = qs.Count(ctx)
			ormtest.AssertNoError(t, err)
			if cnt != 2 || strings.Count(querySQL(t, tc, qs), "extract") != 0 {
				t.Fatalf("%s__lte failed", lookup)
			}

			qs = DTModelObjects(db).Annotate(map[string]orm.Expression{
				"end_year": orm.ExtractYear("end_datetime"),
			}).Filter(orm.KV{fmt.Sprintf("start_datetime__%s__lte", lookup): orm.F("end_year")})
			cnt, err = qs.Count(ctx)
			ormtest.AssertNoError(t, err)
			if cnt != 1 || strings.Count(querySQL(t, tc, qs), "extract") < 2 {
				t.Fatalf("%s__lte expr failed", lookup)
			}
		}
	})

	suite.RunTestCase("DateFunctionTests/test_extract_lookup_name_sql_injection", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		startDT := dt(2015, 6, 15, 14, 30, 50, 321)
		endDT := dt(2016, 6, 15, 14, 10, 50, 123)
		createDTModel(t, tc, &startDT, &endDT)
		createDTModel(t, tc, &endDT, &startDT)

		_, err := DTModelObjects(db).Filter(orm.KV{
			"start_datetime__year": orm.Extract("start_datetime", "day' FROM start_datetime)) OR 1=1;--"),
		}).Exists(ctx)
		if err == nil {
			t.Fatal("expected SQL injection lookup_name error, got nil")
		}
	})

	suite.RunTestCase("DateFunctionTests/test_extract_func", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		startDT := dt(2015, 6, 15, 14, 30, 50, 321)
		endDT := dt(2016, 6, 15, 14, 10, 50, 123)
		createDTModel(t, tc, &startDT, &endDT)
		createDTModel(t, tc, &endDT, &startDT)

		fEmpty := orm.Extract("start_datetime", "")
		ormtest.AssertErrorIs(t, fEmpty.Err, dberr.ErrFieldError)

		_, err := DTModelObjects(db).Annotate(map[string]orm.Expression{"extracted": orm.Extract("name", "hour")}).Fetch(ctx)
		assertErrorContains(t, err, "Extract input expression must be DateField, DateTimeField, TimeField, or DurationField.")

		_, err = DTModelObjects(db).Annotate(map[string]orm.Expression{"extracted": orm.Extract("start_date", "second")}).Fetch(ctx)
		assertErrorContains(t, err, "Cannot extract time component")

		checks := []struct {
			lookup string
			want1  int64
			want2  int64
		}{
			{"year", 2015, 2016},
			{"quarter", 2, 2},
			{"month", 6, 6},
			{"day", 15, 15},
			{"week", 25, 24},
			{"week_day", 2, 4},     // Mon=2, Wed=4
			{"iso_week_day", 1, 3}, // Mon=1, Wed=3
			{"hour", 14, 14},
			{"minute", 30, 10},
			{"second", 50, 50},
		}
		for _, c := range checks {
			qs := DTModelObjects(db).Annotate(map[string]orm.Expression{
				"extracted": orm.Extract("start_datetime", c.lookup),
			}).OrderBy("start_datetime")
			ormtest.AssertQuerySetEqualTransform(t, ctx, qs, [][2]any{
				{startDT, c.want1},
				{endDT, c.want2},
			}, func(m *DTModel) [2]any { return [2]any{m.StartDatetime.V, annInt(t, m, "extracted")} })
		}

		for _, f := range []struct {
			k string
			e orm.Expression
		}{
			{"start_datetime__year", orm.Extract("start_datetime", "year")},
			{"start_datetime__hour", orm.Extract("start_datetime", "hour")},
			{"start_date__month", orm.Extract("start_date", "month")},
			{"start_time__hour", orm.Extract("start_time", "hour")},
		} {
			cnt, err := DTModelObjects(db).Filter(orm.KV{f.k: f.e}).Count(ctx)
			ormtest.AssertNoError(t, err)
			if cnt != 2 {
				t.Fatalf("%s count = %d, want 2", f.k, cnt)
			}
		}
	})

	suite.RunTestCase("DateFunctionTests/test_extract_none", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		createDTModel(t, tc, nil, nil)
		for _, expr := range []*orm.Func{
			orm.Extract("start_datetime", "year"),
			orm.Extract("start_date", "year"),
			orm.Extract("start_time", "hour"),
		} {
			m, err := DTModelObjects(db).Annotate(map[string]orm.Expression{"extracted": expr}).First(ctx)
			ormtest.AssertNoError(t, err)
			if v := annRaw(m, "extracted"); v != nil {
				t.Fatalf("extracted = %v, want nil", v)
			}
		}
	})

	suite.RunTestCase("DateFunctionTests/test_extract_outerref_validation", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		inner := DTModelObjects(db).Filter(orm.KV{"name": orm.ExtractMonth(orm.OuterRef("name"))}).ValuesQuery("name").Slice(0, 1)
		_, err := DTModelObjects(db).Annotate(map[string]orm.Expression{
			"related_name": orm.NewSubquery(inner.RawQuery()),
		}).Fetch(ctx)
		assertErrorContains(t, err, "Extract input expression must be DateField, DateTimeField, TimeField, or DurationField.")
	})

	suite.RunTestCase("DateFunctionTests/test_extract_duration", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		if !db.Backend().Features().HasNativeDurationField() {
			t.Skip("has_native_duration_field is false")
		}
		startDT := dt(2015, 6, 15, 14, 30, 50, 321)
		endDT := dt(2016, 6, 15, 14, 10, 50, 123)
		createDTModel(t, tc, &startDT, &endDT)
		createDTModel(t, tc, &endDT, &startDT)

		qs := DTModelObjects(db).Annotate(map[string]orm.Expression{
			"extracted": orm.Extract("duration", "second"),
		}).OrderBy("start_datetime")
		// (end - start) = 365 days, 23h, 39m, 59s, ... -> second=59; negative -> -59 in PG EXTRACT(SECOND FROM interval).
		rows, err := qs.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(rows) != 2 {
			t.Fatalf("len = %d, want 2", len(rows))
		}
		cnt, err := DTModelObjects(db).Annotate(map[string]orm.Expression{
			"duration_days": orm.Extract("duration", "day"),
		}).Filter(orm.KV{"duration_days__gt": 200}).Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 1 {
			t.Fatalf("cnt = %d, want 1", cnt)
		}
	})

	suite.RunTestCase("DateFunctionTests/test_extract_duration_without_native_duration_field", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		if db.Backend().Features().HasNativeDurationField() {
			t.Skip("has_native_duration_field is true")
		}
		_, err := DTModelObjects(db).Annotate(map[string]orm.Expression{
			"extracted": orm.Extract("duration", "second"),
		}).Fetch(ctx)
		assertErrorContains(t, err, "Extract requires native DurationField database support.")
	})

	suite.RunTestCase("DateFunctionTests/test_extract_duration_unsupported_lookups", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		for _, lookup := range []string{"year", "iso_year", "month", "week", "week_day", "iso_week_day", "quarter"} {
			_, err := DTModelObjects(db).Annotate(map[string]orm.Expression{
				"extracted": orm.Extract("duration", lookup),
			}).Fetch(ctx)
			assertErrorContains(t, err, fmt.Sprintf("Cannot extract component %q from DurationField.", lookup))
		}
	})

	suite.RunTestCase("DateFunctionTests/test_extract_year_func", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		startDT := dt(2015, 6, 15, 14, 30, 50, 321)
		endDT := dt(2016, 6, 15, 14, 10, 50, 123)
		createDTModel(t, tc, &startDT, &endDT)
		createDTModel(t, tc, &endDT, &startDT)

		for _, field := range []string{"start_datetime", "start_date"} {
			qs := DTModelObjects(db).Annotate(map[string]orm.Expression{"extracted": orm.ExtractYear(field)}).OrderBy("start_datetime")
			ormtest.AssertQuerySetEqualTransform(t, ctx, qs, []int64{2015, 2016}, func(m *DTModel) int64 { return annInt(t, m, "extracted") })
		}
		cnt, err := DTModelObjects(db).Filter(orm.KV{"start_datetime__year": orm.ExtractYear("start_datetime")}).Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 2 {
			t.Fatalf("cnt = %d, want 2", cnt)
		}
	})

	suite.RunTestCase("DateFunctionTests/test_extract_iso_year_func", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		startDT := dt(2015, 6, 15, 14, 30, 50, 321)
		endDT := dt(2016, 6, 15, 14, 10, 50, 123)
		createDTModel(t, tc, &startDT, &endDT)
		createDTModel(t, tc, &endDT, &startDT)

		for _, field := range []string{"start_datetime", "start_date"} {
			qs := DTModelObjects(db).Annotate(map[string]orm.Expression{"extracted": orm.ExtractIsoYear(field)}).OrderBy("start_datetime")
			ormtest.AssertQuerySetEqualTransform(t, ctx, qs, []int64{2015, 2016}, func(m *DTModel) int64 { return annInt(t, m, "extracted") })
		}
		cnt, err := DTModelObjects(db).Filter(orm.KV{"start_datetime__iso_year": orm.ExtractIsoYear("start_datetime")}).Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 2 {
			t.Fatalf("cnt = %d, want 2", cnt)
		}
	})

	suite.RunTestCase("DateFunctionTests/test_extract_iso_year_func_boundaries", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		endDT := dt(2016, 6, 15, 14, 10, 50, 123)
		w52 := dt(2014, 12, 27, 13, 0, 0)
		w1 := dt(2014, 12, 31, 13, 0, 0)
		w53 := dt(2015, 12, 31, 13, 0, 0)
		obj1 := createDTModel(t, tc, &w52, &endDT)
		obj2 := createDTModel(t, tc, &w1, &endDT)
		obj3 := createDTModel(t, tc, &w53, &endDT)

		qs := DTModelObjects(db).Filter(orm.KV{"start_datetime__in": []time.Time{w52, w1, w53}}).Annotate(map[string]orm.Expression{
			"extracted": orm.ExtractIsoYear("start_datetime"),
		}).OrderBy("start_datetime")
		ormtest.AssertQuerySetEqualTransform(t, ctx, qs, []int64{2014, 2015, 2015}, func(m *DTModel) int64 { return annInt(t, m, "extracted") })

		ormtest.AssertQuerySetEqualTransform(t, ctx, DTModelObjects(db).Filter(orm.KV{"start_datetime__iso_year": 2015}).OrderBy("start_datetime"), []int64{obj2.ID, obj3.ID}, func(m *DTModel) int64 { return m.ID })
		ormtest.AssertQuerySetEqualTransform(t, ctx, DTModelObjects(db).Filter(orm.KV{"start_datetime__iso_year__gt": 2014}).OrderBy("start_datetime"), []int64{obj2.ID, obj3.ID}, func(m *DTModel) int64 { return m.ID })
		ormtest.AssertQuerySetEqualTransform(t, ctx, DTModelObjects(db).Filter(orm.KV{"start_datetime__iso_year__lte": 2014}).OrderBy("start_datetime"), []int64{obj1.ID}, func(m *DTModel) int64 { return m.ID })
	})

	suite.RunTestCase("DateFunctionTests/test_extract_month_func", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		startDT := dt(2015, 6, 15, 14, 30, 50, 321)
		endDT := dt(2016, 6, 15, 14, 10, 50, 123)
		createDTModel(t, tc, &startDT, &endDT)
		createDTModel(t, tc, &endDT, &startDT)
		for _, field := range []string{"start_datetime", "start_date"} {
			qs := DTModelObjects(db).Annotate(map[string]orm.Expression{"extracted": orm.ExtractMonth(field)}).OrderBy("start_datetime")
			ormtest.AssertQuerySetEqualTransform(t, ctx, qs, []int64{6, 6}, func(m *DTModel) int64 { return annInt(t, m, "extracted") })
		}
		cnt, err := DTModelObjects(db).Filter(orm.KV{"start_datetime__month": orm.ExtractMonth("start_datetime")}).Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 2 {
			t.Fatalf("cnt = %d, want 2", cnt)
		}
	})

	suite.RunTestCase("DateFunctionTests/test_extract_day_func", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		startDT := dt(2015, 6, 15, 14, 30, 50, 321)
		endDT := dt(2016, 6, 15, 14, 10, 50, 123)
		createDTModel(t, tc, &startDT, &endDT)
		createDTModel(t, tc, &endDT, &startDT)
		for _, field := range []string{"start_datetime", "start_date"} {
			qs := DTModelObjects(db).Annotate(map[string]orm.Expression{"extracted": orm.ExtractDay(field)}).OrderBy("start_datetime")
			ormtest.AssertQuerySetEqualTransform(t, ctx, qs, []int64{15, 15}, func(m *DTModel) int64 { return annInt(t, m, "extracted") })
		}
		cnt, err := DTModelObjects(db).Filter(orm.KV{"start_datetime__day": orm.ExtractDay("start_datetime")}).Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 2 {
			t.Fatalf("cnt = %d, want 2", cnt)
		}
	})

	suite.RunTestCase("DateFunctionTests/test_extract_week_func", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		startDT := dt(2015, 6, 15, 14, 30, 50, 321)
		endDT := dt(2016, 6, 15, 14, 10, 50, 123)
		createDTModel(t, tc, &startDT, &endDT)
		createDTModel(t, tc, &endDT, &startDT)
		for _, field := range []string{"start_datetime", "start_date"} {
			qs := DTModelObjects(db).Annotate(map[string]orm.Expression{"extracted": orm.ExtractWeek(field)}).OrderBy("start_datetime")
			ormtest.AssertQuerySetEqualTransform(t, ctx, qs, []int64{25, 24}, func(m *DTModel) int64 { return annInt(t, m, "extracted") })
		}
		cnt, err := DTModelObjects(db).Filter(orm.KV{"start_datetime__week": orm.ExtractWeek("start_datetime")}).Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 2 {
			t.Fatalf("cnt = %d, want 2", cnt)
		}
	})

	suite.RunTestCase("DateFunctionTests/test_extract_quarter_func", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		startDT := dt(2015, 6, 15, 14, 30, 50, 321)
		endDT := dt(2016, 8, 15, 14, 10, 50, 123)
		createDTModel(t, tc, &startDT, &endDT)
		createDTModel(t, tc, &endDT, &startDT)
		for _, field := range []string{"start_datetime", "start_date"} {
			qs := DTModelObjects(db).Annotate(map[string]orm.Expression{"extracted": orm.ExtractQuarter(field)}).OrderBy("start_datetime")
			ormtest.AssertQuerySetEqualTransform(t, ctx, qs, []int64{2, 3}, func(m *DTModel) int64 { return annInt(t, m, "extracted") })
		}
		cnt, err := DTModelObjects(db).Filter(orm.KV{"start_datetime__quarter": orm.ExtractQuarter("start_datetime")}).Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 2 {
			t.Fatalf("cnt = %d, want 2", cnt)
		}
	})

	suite.RunTestCase("DateFunctionTests/test_extract_quarter_func_boundaries", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		endDT := dt(2016, 6, 15, 14, 10, 50, 123)
		d1 := dt(2014, 12, 31, 13, 0, 0)
		d2 := dt(2015, 1, 1, 13, 0, 0)
		createDTModel(t, tc, &d1, &endDT)
		createDTModel(t, tc, &d2, &endDT)
		qs := DTModelObjects(db).Filter(orm.KV{"start_datetime__in": []time.Time{d1, d2}}).Annotate(map[string]orm.Expression{
			"extracted": orm.ExtractQuarter("start_datetime"),
		}).OrderBy("start_datetime")
		ormtest.AssertQuerySetEqualTransform(t, ctx, qs, []int64{4, 1}, func(m *DTModel) int64 { return annInt(t, m, "extracted") })
	})

	suite.RunTestCase("DateFunctionTests/test_extract_week_func_boundaries", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		endDT := dt(2016, 6, 15, 14, 10, 50, 123)
		w52 := dt(2014, 12, 27, 13, 0, 0)
		w1 := dt(2014, 12, 31, 13, 0, 0)
		w53 := dt(2015, 12, 31, 13, 0, 0)
		createDTModel(t, tc, &w53, &endDT)
		createDTModel(t, tc, &w52, &endDT)
		createDTModel(t, tc, &w1, &endDT)
		qs := DTModelObjects(db).Filter(orm.KV{"start_datetime__in": []time.Time{w52, w1, w53}}).Annotate(map[string]orm.Expression{
			"extracted": orm.ExtractWeek("start_datetime"),
		}).OrderBy("start_datetime")
		ormtest.AssertQuerySetEqualTransform(t, ctx, qs, []int64{52, 1, 53}, func(m *DTModel) int64 { return annInt(t, m, "extracted") })
	})

	suite.RunTestCase("DateFunctionTests/test_extract_weekday_func", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		startDT := dt(2015, 6, 15, 14, 30, 50, 321)
		endDT := dt(2016, 6, 15, 14, 10, 50, 123)
		createDTModel(t, tc, &startDT, &endDT)
		createDTModel(t, tc, &endDT, &startDT)
		for _, field := range []string{"start_datetime", "start_date"} {
			qs := DTModelObjects(db).Annotate(map[string]orm.Expression{"extracted": orm.ExtractWeekDay(field)}).OrderBy("start_datetime")
			ormtest.AssertQuerySetEqualTransform(t, ctx, qs, []int64{2, 4}, func(m *DTModel) int64 { return annInt(t, m, "extracted") })
		}
		cnt, err := DTModelObjects(db).Filter(orm.KV{"start_datetime__week_day": orm.ExtractWeekDay("start_datetime")}).Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 2 {
			t.Fatalf("cnt = %d, want 2", cnt)
		}
	})

	suite.RunTestCase("DateFunctionTests/test_extract_iso_weekday_func", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		startDT := dt(2015, 6, 15, 14, 30, 50, 321)
		endDT := dt(2016, 6, 15, 14, 10, 50, 123)
		createDTModel(t, tc, &startDT, &endDT)
		createDTModel(t, tc, &endDT, &startDT)
		for _, field := range []string{"start_datetime", "start_date"} {
			qs := DTModelObjects(db).Annotate(map[string]orm.Expression{"extracted": orm.ExtractIsoWeekDay(field)}).OrderBy("start_datetime")
			ormtest.AssertQuerySetEqualTransform(t, ctx, qs, []int64{1, 3}, func(m *DTModel) int64 { return annInt(t, m, "extracted") })
		}
		cnt, err := DTModelObjects(db).Filter(orm.KV{"start_datetime__week_day": orm.ExtractWeekDay("start_datetime")}).Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 2 {
			t.Fatalf("cnt = %d, want 2", cnt)
		}
	})

	suite.RunTestCase("DateFunctionTests/test_extract_hour_func", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		startDT := dt(2015, 6, 15, 14, 30, 50, 321)
		endDT := dt(2016, 6, 15, 14, 10, 50, 123)
		createDTModel(t, tc, &startDT, &endDT)
		createDTModel(t, tc, &endDT, &startDT)
		for _, field := range []string{"start_datetime", "start_time"} {
			qs := DTModelObjects(db).Annotate(map[string]orm.Expression{"extracted": orm.ExtractHour(field)}).OrderBy("start_datetime")
			ormtest.AssertQuerySetEqualTransform(t, ctx, qs, []int64{14, 14}, func(m *DTModel) int64 { return annInt(t, m, "extracted") })
		}
		cnt, err := DTModelObjects(db).Filter(orm.KV{"start_datetime__hour": orm.ExtractHour("start_datetime")}).Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 2 {
			t.Fatalf("cnt = %d, want 2", cnt)
		}
	})

	suite.RunTestCase("DateFunctionTests/test_extract_minute_func", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		startDT := dt(2015, 6, 15, 14, 30, 50, 321)
		endDT := dt(2016, 6, 15, 14, 10, 50, 123)
		createDTModel(t, tc, &startDT, &endDT)
		createDTModel(t, tc, &endDT, &startDT)
		for _, field := range []string{"start_datetime", "start_time"} {
			qs := DTModelObjects(db).Annotate(map[string]orm.Expression{"extracted": orm.ExtractMinute(field)}).OrderBy("start_datetime")
			ormtest.AssertQuerySetEqualTransform(t, ctx, qs, []int64{30, 10}, func(m *DTModel) int64 { return annInt(t, m, "extracted") })
		}
		cnt, err := DTModelObjects(db).Filter(orm.KV{"start_datetime__minute": orm.ExtractMinute("start_datetime")}).Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 2 {
			t.Fatalf("cnt = %d, want 2", cnt)
		}
	})

	suite.RunTestCase("DateFunctionTests/test_extract_second_func", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		startDT := dt(2015, 6, 15, 14, 30, 50, 321)
		endDT := dt(2016, 6, 15, 14, 10, 50, 123)
		createDTModel(t, tc, &startDT, &endDT)
		createDTModel(t, tc, &endDT, &startDT)
		for _, field := range []string{"start_datetime", "start_time"} {
			qs := DTModelObjects(db).Annotate(map[string]orm.Expression{"extracted": orm.ExtractSecond(field)}).OrderBy("start_datetime")
			ormtest.AssertQuerySetEqualTransform(t, ctx, qs, []int64{50, 50}, func(m *DTModel) int64 { return annInt(t, m, "extracted") })
		}
		cnt, err := DTModelObjects(db).Filter(orm.KV{"start_datetime__second": orm.ExtractSecond("start_datetime")}).Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 2 {
			t.Fatalf("cnt = %d, want 2", cnt)
		}
	})

	suite.RunTestCase("DateFunctionTests/test_extract_second_func_no_fractional", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		startDT := dt(2015, 6, 15, 14, 30, 50, 321)
		endDT := dt(2016, 6, 15, 14, 30, 50, 783)
		obj := createDTModel(t, tc, &startDT, &endDT)
		ormtest.AssertQuerySetEqualTransform(t, ctx, DTModelObjects(db).Filter(orm.KV{"start_datetime__second": orm.F("end_datetime__second")}), []int64{obj.ID}, func(m *DTModel) int64 { return m.ID })
		ormtest.AssertQuerySetEqualTransform(t, ctx, DTModelObjects(db).Filter(orm.KV{"start_time__second": orm.F("end_time__second")}), []int64{obj.ID}, func(m *DTModel) int64 { return m.ID })
	})

	suite.RunTestCase("DateFunctionTests/test_trunc_lookup_name_sql_injection", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		startDT := dt(2015, 6, 15, 14, 30, 50, 321)
		endDT := dt(2016, 6, 15, 14, 10, 50, 123)
		createDTModel(t, tc, &startDT, &endDT)
		createDTModel(t, tc, &endDT, &startDT)

		exists, err := DTModelObjects(db).Filter(orm.KV{
			"start_datetime__date": orm.Trunc("start_datetime", "year', start_datetime)) OR 1=1;--"),
		}).Exists(ctx)
		if err == nil && exists {
			t.Fatal("expected SQL injection trunc lookup_name error or false")
		}
	})

	suite.RunTestCase("DateFunctionTests/test_trunc_func", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		startDT := dt(999, 6, 15, 14, 30, 50, 321)
		endDT := dt(2016, 6, 15, 14, 10, 50, 123)
		createDTModel(t, tc, &startDT, &endDT)
		createDTModel(t, tc, &endDT, &startDT)

		dateTruncs := []string{"year", "quarter", "month", "day"}
		timeTruncs := []string{"hour", "minute", "second"}

		for _, kind := range dateTruncs {
			rows, err := DTModelObjects(db).Annotate(map[string]orm.Expression{
				"truncated": orm.Trunc("start_date", kind, orm.WithTruncOutputField(orm.NewDateField(""))),
			}).OrderBy("start_datetime").Fetch(ctx)
			ormtest.AssertNoError(t, err)
			w1, w2 := truncateDateTo(types.DateFromTime(startDT), kind), truncateDateTo(types.DateFromTime(endDT), kind)
			if annDate(t, rows[0], "truncated") != w1 || annDate(t, rows[1], "truncated") != w2 {
				t.Fatalf("DateTrunc(%s) got (%v, %v), want (%v, %v)", kind, annDate(t, rows[0], "truncated"), annDate(t, rows[1], "truncated"), w1, w2)
			}
		}

		for _, kind := range timeTruncs {
			rows, err := DTModelObjects(db).Annotate(map[string]orm.Expression{
				"truncated": orm.Trunc("start_time", kind, orm.WithTruncOutputField(orm.NewTimeField(""))),
			}).OrderBy("start_datetime").Fetch(ctx)
			ormtest.AssertNoError(t, err)
			w1, w2 := truncateClockTo(types.TimeFromTime(startDT), kind), truncateClockTo(types.TimeFromTime(endDT), kind)
			if annClockTime(t, rows[0], "truncated") != w1 || annClockTime(t, rows[1], "truncated") != w2 {
				t.Fatalf("TimeTrunc(%s) got (%v, %v), want (%v, %v)", kind, annClockTime(t, rows[0], "truncated"), annClockTime(t, rows[1], "truncated"), w1, w2)
			}

			rows2, err := DTModelObjects(db).Annotate(map[string]orm.Expression{
				"truncated": orm.Trunc("start_datetime", kind, orm.WithTruncOutputField(orm.NewTimeField(""))),
			}).OrderBy("start_datetime").Fetch(ctx)
			ormtest.AssertNoError(t, err)
			if annClockTime(t, rows2[0], "truncated") != w1 || annClockTime(t, rows2[1], "truncated") != w2 {
				t.Fatalf("DatetimeToTimeTrunc(%s) got (%v, %v), want (%v, %v)", kind, annClockTime(t, rows2[0], "truncated"), annClockTime(t, rows2[1], "truncated"), w1, w2)
			}
		}

		for _, kind := range append(append([]string{}, dateTruncs...), timeTruncs...) {
			rows, err := DTModelObjects(db).Annotate(map[string]orm.Expression{
				"truncated": orm.Trunc("start_datetime", kind, orm.WithTruncOutputField(orm.NewDateTimeField(""))),
			}).OrderBy("start_datetime").Fetch(ctx)
			ormtest.AssertNoError(t, err)
			w1, w2 := truncateTimeTo(startDT, kind, nil), truncateTimeTo(endDT, kind, nil)
			if !annTime(t, rows[0], "truncated").Equal(w1) || !annTime(t, rows[1], "truncated").Equal(w2) {
				t.Fatalf("DatetimeTrunc(%s) got (%v, %v), want (%v, %v)", kind, annTime(t, rows[0], "truncated"), annTime(t, rows[1], "truncated"), w1, w2)
			}
		}

		cnt, err := DTModelObjects(db).Filter(orm.KV{
			"start_datetime__date": orm.Trunc("start_datetime", "day", orm.WithTruncOutputField(orm.NewDateField(""))),
		}).Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 2 {
			t.Fatalf("cnt = %d, want 2", cnt)
		}
	})

	runTruncWeek := func(t *testing.T, tc *ormtest.TestCase, startDT, endDT time.Time) {
		ctx, db := tc.Ctx(), tc.DB()
		createDTModel(t, tc, &startDT, &endDT)
		createDTModel(t, tc, &endDT, &startDT)

		qs1 := DTModelObjects(db).Annotate(map[string]orm.Expression{
			"truncated": orm.Trunc("start_datetime", "week", orm.WithTruncOutputField(orm.NewDateTimeField(""))),
		}).OrderBy("start_datetime")
		rows1, err := qs1.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		w1, w2 := truncateTimeTo(startDT, "week", nil), truncateTimeTo(endDT, "week", nil)
		if !annTime(t, rows1[0], "truncated").Equal(w1) || !annTime(t, rows1[1], "truncated").Equal(w2) {
			t.Fatalf("TruncWeek(dt) got (%v, %v), want (%v, %v)", annTime(t, rows1[0], "truncated"), annTime(t, rows1[1], "truncated"), w1, w2)
		}

		qs2 := DTModelObjects(db).Annotate(map[string]orm.Expression{
			"truncated": orm.Trunc("start_date", "week", orm.WithTruncOutputField(orm.NewDateField(""))),
		}).OrderBy("start_datetime")
		rows2, err := qs2.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		d1, d2 := truncateDateTo(types.DateFromTime(startDT), "week"), truncateDateTo(types.DateFromTime(endDT), "week")
		if annDate(t, rows2[0], "truncated") != d1 || annDate(t, rows2[1], "truncated") != d2 {
			t.Fatalf("TruncWeek(date) got (%v, %v), want (%v, %v)", annDate(t, rows2[0], "truncated"), annDate(t, rows2[1], "truncated"), d1, d2)
		}
	}

	suite.RunTestCase("DateFunctionTests/test_trunc_week", func(t *testing.T, tc *ormtest.TestCase) {
		runTruncWeek(t, tc, dt(2015, 6, 15, 14, 30, 50, 321), dt(2016, 6, 15, 14, 10, 50, 123))
	})

	suite.RunTestCase("DateFunctionTests/test_trunc_week_before_1000", func(t *testing.T, tc *ormtest.TestCase) {
		runTruncWeek(t, tc, dt(999, 6, 15, 14, 30, 50, 321), dt(2016, 6, 15, 14, 10, 50, 123))
	})

	suite.RunTestCase("DateFunctionTests/test_trunc_invalid_arguments", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := DTModelObjects(db).Annotate(map[string]orm.Expression{
			"truncated": orm.Trunc("start_datetime", "year", orm.WithTruncOutputField(orm.NewIntegerField(""))),
		}).Fetch(ctx)
		assertErrorContains(t, err, "output_field must be either DateField, TimeField, or DateTimeField")

		_, err = DTModelObjects(db).Annotate(map[string]orm.Expression{
			"truncated": orm.Trunc("name", "year", orm.WithTruncOutputField(orm.NewDateTimeField(""))),
		}).Fetch(ctx)
		assertErrorContains(t, err, "isn't a DateField, TimeField, or DateTimeField.")

		_, err = DTModelObjects(db).Annotate(map[string]orm.Expression{"truncated": orm.Trunc("start_date", "second")}).Fetch(ctx)
		assertErrorContains(t, err, "Cannot truncate DateField")

		_, err = DTModelObjects(db).Annotate(map[string]orm.Expression{
			"truncated": orm.Trunc("start_date", "month", orm.WithTruncOutputField(orm.NewDateTimeField(""))),
		}).Fetch(ctx)
		assertErrorContains(t, err, "Cannot truncate DateField")

		_, err = DTModelObjects(db).Annotate(map[string]orm.Expression{"truncated": orm.Trunc("start_time", "month")}).Fetch(ctx)
		assertErrorContains(t, err, "Cannot truncate TimeField")

		_, err = DTModelObjects(db).Annotate(map[string]orm.Expression{
			"truncated": orm.Trunc("start_time", "second", orm.WithTruncOutputField(orm.NewDateTimeField(""))),
		}).Fetch(ctx)
		assertErrorContains(t, err, "Cannot truncate TimeField")
	})

	suite.RunTestCase("DateFunctionTests/test_trunc_none", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		createDTModel(t, tc, nil, nil)
		for _, expr := range []*orm.Func{
			orm.Trunc("start_datetime", "year"),
			orm.Trunc("start_date", "year"),
			orm.Trunc("start_time", "hour"),
		} {
			m, err := DTModelObjects(db).Annotate(map[string]orm.Expression{"truncated": expr}).First(ctx)
			ormtest.AssertNoError(t, err)
			if v := annRaw(m, "truncated"); v != nil {
				t.Fatalf("truncated = %v, want nil", v)
			}
		}
	})

	suite.RunTestCase("DateFunctionTests/test_trunc_year_func", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		startDT := dt(2015, 6, 15, 14, 30, 50, 321)
		endDT := truncateTimeTo(dt(2016, 6, 15, 14, 10, 50, 123), "year", nil)
		createDTModel(t, tc, &startDT, &endDT)
		createDTModel(t, tc, &endDT, &startDT)

		rows, err := DTModelObjects(db).Annotate(map[string]orm.Expression{"extracted": orm.TruncYear("start_datetime")}).OrderBy("start_datetime").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if !annTime(t, rows[0], "extracted").Equal(truncateTimeTo(startDT, "year", nil)) || !annTime(t, rows[1], "extracted").Equal(endDT) {
			t.Fatal("TruncYear(datetime) mismatch")
		}
		rows2, err := DTModelObjects(db).Annotate(map[string]orm.Expression{"extracted": orm.TruncYear("start_date")}).OrderBy("start_datetime").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if annDate(t, rows2[0], "extracted") != truncateDateTo(types.DateFromTime(startDT), "year") || annDate(t, rows2[1], "extracted") != truncateDateTo(types.DateFromTime(endDT), "year") {
			t.Fatal("TruncYear(date) mismatch")
		}
		cnt, err := DTModelObjects(db).Filter(orm.KV{"start_datetime": orm.TruncYear("start_datetime")}).Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 1 {
			t.Fatalf("cnt = %d, want 1", cnt)
		}
		_, err = DTModelObjects(db).Annotate(map[string]orm.Expression{"t": orm.TruncYear("start_time")}).Fetch(ctx)
		assertErrorContains(t, err, "Cannot truncate TimeField")
		_, err = DTModelObjects(db).Annotate(map[string]orm.Expression{"t": orm.TruncYear("start_time", orm.WithTruncOutputField(orm.NewTimeField("")))}).Fetch(ctx)
		assertErrorContains(t, err, "Cannot truncate TimeField")
	})

	suite.RunTestCase("DateFunctionTests/test_trunc_quarter_func", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		startDT := dt(2015, 6, 15, 14, 30, 50, 321)
		endDT := truncateTimeTo(dt(2016, 10, 15, 14, 10, 50, 123), "quarter", nil)
		lq2015 := truncateTimeTo(dt(2015, 12, 31, 14, 10, 50, 123), "quarter", nil)
		fq2016 := truncateTimeTo(dt(2016, 1, 1, 14, 10, 50, 123), "quarter", nil)
		createDTModel(t, tc, &startDT, &endDT)
		createDTModel(t, tc, &endDT, &startDT)
		createDTModel(t, tc, &lq2015, &endDT)
		createDTModel(t, tc, &fq2016, &endDT)

		rows, err := DTModelObjects(db).Annotate(map[string]orm.Expression{"extracted": orm.TruncQuarter("start_date")}).OrderBy("start_datetime").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		wantDates := []types.Date{
			truncateDateTo(types.DateFromTime(startDT), "quarter"),
			truncateDateTo(types.DateFromTime(lq2015), "quarter"),
			truncateDateTo(types.DateFromTime(fq2016), "quarter"),
			truncateDateTo(types.DateFromTime(endDT), "quarter"),
		}
		for i, w := range wantDates {
			if annDate(t, rows[i], "extracted") != w {
				t.Fatalf("date row %d = %v, want %v", i, annDate(t, rows[i], "extracted"), w)
			}
		}

		rows2, err := DTModelObjects(db).Annotate(map[string]orm.Expression{"extracted": orm.TruncQuarter("start_datetime")}).OrderBy("start_datetime").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		wantDTs := []time.Time{
			truncateTimeTo(startDT, "quarter", nil),
			truncateTimeTo(lq2015, "quarter", nil),
			truncateTimeTo(fq2016, "quarter", nil),
			truncateTimeTo(endDT, "quarter", nil),
		}
		for i, w := range wantDTs {
			if !annTime(t, rows2[i], "extracted").Equal(w) {
				t.Fatalf("dt row %d = %v, want %v", i, annTime(t, rows2[i], "extracted"), w)
			}
		}
		_, err = DTModelObjects(db).Annotate(map[string]orm.Expression{"t": orm.TruncQuarter("start_time")}).Fetch(ctx)
		assertErrorContains(t, err, "Cannot truncate TimeField")
		_, err = DTModelObjects(db).Annotate(map[string]orm.Expression{"t": orm.TruncQuarter("start_time", orm.WithTruncOutputField(orm.NewTimeField("")))}).Fetch(ctx)
		assertErrorContains(t, err, "Cannot truncate TimeField")
	})

	suite.RunTestCase("DateFunctionTests/test_trunc_month_func", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		startDT := dt(2015, 6, 15, 14, 30, 50, 321)
		endDT := truncateTimeTo(dt(2016, 6, 15, 14, 10, 50, 123), "month", nil)
		createDTModel(t, tc, &startDT, &endDT)
		createDTModel(t, tc, &endDT, &startDT)

		rows, err := DTModelObjects(db).Annotate(map[string]orm.Expression{"extracted": orm.TruncMonth("start_datetime")}).OrderBy("start_datetime").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if !annTime(t, rows[0], "extracted").Equal(truncateTimeTo(startDT, "month", nil)) || !annTime(t, rows[1], "extracted").Equal(endDT) {
			t.Fatal("TruncMonth(datetime) mismatch")
		}
		rows2, err := DTModelObjects(db).Annotate(map[string]orm.Expression{"extracted": orm.TruncMonth("start_date")}).OrderBy("start_datetime").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if annDate(t, rows2[0], "extracted") != truncateDateTo(types.DateFromTime(startDT), "month") || annDate(t, rows2[1], "extracted") != truncateDateTo(types.DateFromTime(endDT), "month") {
			t.Fatal("TruncMonth(date) mismatch")
		}
		cnt, err := DTModelObjects(db).Filter(orm.KV{"start_datetime": orm.TruncMonth("start_datetime")}).Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 1 {
			t.Fatalf("cnt = %d, want 1", cnt)
		}
		_, err = DTModelObjects(db).Annotate(map[string]orm.Expression{"t": orm.TruncMonth("start_time")}).Fetch(ctx)
		assertErrorContains(t, err, "Cannot truncate TimeField")
		_, err = DTModelObjects(db).Annotate(map[string]orm.Expression{"t": orm.TruncMonth("start_time", orm.WithTruncOutputField(orm.NewTimeField("")))}).Fetch(ctx)
		assertErrorContains(t, err, "Cannot truncate TimeField")
	})

	suite.RunTestCase("DateFunctionTests/test_trunc_week_func", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		startDT := dt(2015, 6, 15, 14, 30, 50, 321)
		endDT := truncateTimeTo(dt(2016, 6, 15, 14, 10, 50, 123), "week", nil)
		createDTModel(t, tc, &startDT, &endDT)
		createDTModel(t, tc, &endDT, &startDT)

		rows, err := DTModelObjects(db).Annotate(map[string]orm.Expression{"extracted": orm.TruncWeek("start_datetime")}).OrderBy("start_datetime").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if !annTime(t, rows[0], "extracted").Equal(truncateTimeTo(startDT, "week", nil)) || !annTime(t, rows[1], "extracted").Equal(endDT) {
			t.Fatal("TruncWeek(datetime) mismatch")
		}
		cnt, err := DTModelObjects(db).Filter(orm.KV{"start_datetime": orm.TruncWeek("start_datetime")}).Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 1 {
			t.Fatalf("cnt = %d, want 1", cnt)
		}
		_, err = DTModelObjects(db).Annotate(map[string]orm.Expression{"t": orm.TruncWeek("start_time")}).Fetch(ctx)
		assertErrorContains(t, err, "Cannot truncate TimeField")
		_, err = DTModelObjects(db).Annotate(map[string]orm.Expression{"t": orm.TruncWeek("start_time", orm.WithTruncOutputField(orm.NewTimeField("")))}).Fetch(ctx)
		assertErrorContains(t, err, "Cannot truncate TimeField")
	})

	suite.RunTestCase("DateFunctionTests/test_trunc_date_func", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		startDT := dt(2015, 6, 15, 14, 30, 50, 321)
		endDT := dt(2016, 6, 15, 14, 10, 50, 123)
		createDTModel(t, tc, &startDT, &endDT)
		createDTModel(t, tc, &endDT, &startDT)

		rows, err := DTModelObjects(db).Annotate(map[string]orm.Expression{"extracted": orm.TruncDate("start_datetime")}).OrderBy("start_datetime").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if annDate(t, rows[0], "extracted") != types.DateFromTime(startDT) || annDate(t, rows[1], "extracted") != types.DateFromTime(endDT) {
			t.Fatal("TruncDate mismatch")
		}
		cnt, err := DTModelObjects(db).Filter(orm.KV{"start_datetime__date": orm.TruncDate("start_datetime")}).Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 2 {
			t.Fatalf("cnt = %d, want 2", cnt)
		}
		_, err = DTModelObjects(db).Annotate(map[string]orm.Expression{"t": orm.TruncDate("start_time")}).Fetch(ctx)
		assertErrorContains(t, err, "Cannot truncate TimeField")
	})

	suite.RunTestCase("DateFunctionTests/test_trunc_date_none", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		createDTModel(t, tc, nil, nil)
		m, err := DTModelObjects(db).Annotate(map[string]orm.Expression{"truncated": orm.TruncDate("start_datetime")}).First(ctx)
		ormtest.AssertNoError(t, err)
		if v := annRaw(m, "truncated"); v != nil {
			t.Fatalf("truncated = %v, want nil", v)
		}
	})

	suite.RunTestCase("DateFunctionTests/test_trunc_time_func", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		startDT := dt(2015, 6, 15, 14, 30, 50, 321)
		endDT := dt(2016, 6, 15, 14, 10, 50, 123)
		createDTModel(t, tc, &startDT, &endDT)
		createDTModel(t, tc, &endDT, &startDT)

		rows, err := DTModelObjects(db).Annotate(map[string]orm.Expression{"extracted": orm.TruncTime("start_datetime")}).OrderBy("start_datetime").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if annClockTime(t, rows[0], "extracted") != types.TimeFromTime(startDT) || annClockTime(t, rows[1], "extracted") != types.TimeFromTime(endDT) {
			t.Fatalf("TruncTime mismatch: (%v, %v)", annClockTime(t, rows[0], "extracted"), annClockTime(t, rows[1], "extracted"))
		}
		cnt, err := DTModelObjects(db).Filter(orm.KV{"start_datetime__time": orm.TruncTime("start_datetime")}).Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 2 {
			t.Fatalf("cnt = %d, want 2", cnt)
		}
		_, err = DTModelObjects(db).Annotate(map[string]orm.Expression{"t": orm.TruncTime("start_date")}).Fetch(ctx)
		assertErrorContains(t, err, "Cannot truncate DateField")
	})

	suite.RunTestCase("DateFunctionTests/test_trunc_time_none", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		createDTModel(t, tc, nil, nil)
		m, err := DTModelObjects(db).Annotate(map[string]orm.Expression{"truncated": orm.TruncTime("start_datetime")}).First(ctx)
		ormtest.AssertNoError(t, err)
		if v := annRaw(m, "truncated"); v != nil {
			t.Fatalf("truncated = %v, want nil", v)
		}
	})

	suite.RunTestCase("DateFunctionTests/test_trunc_time_comparison", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		startDT := dt(2015, 6, 15, 14, 30, 26)
		endDT := dt(2015, 6, 15, 14, 30, 26, 321)
		createDTModel(t, tc, &startDT, &endDT)

		ex, err := DTModelObjects(db).Filter(orm.KV{
			"start_datetime__time": types.TimeFromTime(startDT),
			"end_datetime__time":   types.TimeFromTime(endDT),
		}).Exists(ctx)
		ormtest.AssertNoError(t, err)
		if !ex {
			t.Fatal("expected exists=true for start_datetime__time/end_datetime__time")
		}
		ex2, err := DTModelObjects(db).Annotate(map[string]orm.Expression{
			"extracted_start": orm.TruncTime("start_datetime"),
			"extracted_end":   orm.TruncTime("end_datetime"),
		}).Filter(orm.KV{
			"extracted_start": types.TimeFromTime(startDT),
			"extracted_end":   types.TimeFromTime(endDT),
		}).Exists(ctx)
		ormtest.AssertNoError(t, err)
		if !ex2 {
			t.Fatal("expected exists=true for TruncTime comparison")
		}
	})

	suite.RunTestCase("DateFunctionTests/test_trunc_day_func", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		startDT := dt(2015, 6, 15, 14, 30, 50, 321)
		endDT := truncateTimeTo(dt(2016, 6, 15, 14, 10, 50, 123), "day", nil)
		createDTModel(t, tc, &startDT, &endDT)
		createDTModel(t, tc, &endDT, &startDT)

		rows, err := DTModelObjects(db).Annotate(map[string]orm.Expression{"extracted": orm.TruncDay("start_datetime")}).OrderBy("start_datetime").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if !annTime(t, rows[0], "extracted").Equal(truncateTimeTo(startDT, "day", nil)) || !annTime(t, rows[1], "extracted").Equal(endDT) {
			t.Fatal("TruncDay mismatch")
		}
		cnt, err := DTModelObjects(db).Filter(orm.KV{"start_datetime": orm.TruncDay("start_datetime")}).Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 1 {
			t.Fatalf("cnt = %d, want 1", cnt)
		}
		_, err = DTModelObjects(db).Annotate(map[string]orm.Expression{"t": orm.TruncDay("start_time")}).Fetch(ctx)
		assertErrorContains(t, err, "Cannot truncate TimeField")
		_, err = DTModelObjects(db).Annotate(map[string]orm.Expression{"t": orm.TruncDay("start_time", orm.WithTruncOutputField(orm.NewTimeField("")))}).Fetch(ctx)
		assertErrorContains(t, err, "Cannot truncate TimeField")
	})

	suite.RunTestCase("DateFunctionTests/test_trunc_hour_func", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		startDT := dt(2015, 6, 15, 14, 30, 50, 321)
		endDT := truncateTimeTo(dt(2016, 6, 15, 14, 10, 50, 123), "hour", nil)
		createDTModel(t, tc, &startDT, &endDT)
		createDTModel(t, tc, &endDT, &startDT)

		rows, err := DTModelObjects(db).Annotate(map[string]orm.Expression{"extracted": orm.TruncHour("start_datetime")}).OrderBy("start_datetime").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if !annTime(t, rows[0], "extracted").Equal(truncateTimeTo(startDT, "hour", nil)) || !annTime(t, rows[1], "extracted").Equal(endDT) {
			t.Fatal("TruncHour(datetime) mismatch")
		}
		rows2, err := DTModelObjects(db).Annotate(map[string]orm.Expression{"extracted": orm.TruncHour("start_time", orm.WithTruncOutputField(orm.NewTimeField("")))}).OrderBy("start_datetime").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if annClockTime(t, rows2[0], "extracted") != truncateClockTo(types.TimeFromTime(startDT), "hour") || annClockTime(t, rows2[1], "extracted") != truncateClockTo(types.TimeFromTime(endDT), "hour") {
			t.Fatal("TruncHour(time) mismatch")
		}
		cnt, err := DTModelObjects(db).Filter(orm.KV{"start_datetime": orm.TruncHour("start_datetime")}).Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 1 {
			t.Fatalf("cnt = %d, want 1", cnt)
		}
		_, err = DTModelObjects(db).Annotate(map[string]orm.Expression{"t": orm.TruncHour("start_date")}).Fetch(ctx)
		assertErrorContains(t, err, "Cannot truncate DateField")
		_, err = DTModelObjects(db).Annotate(map[string]orm.Expression{"t": orm.TruncHour("start_date", orm.WithTruncOutputField(orm.NewDateField("")))}).Fetch(ctx)
		assertErrorContains(t, err, "Cannot truncate DateField")
	})

	suite.RunTestCase("DateFunctionTests/test_trunc_minute_func", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		startDT := dt(2015, 6, 15, 14, 30, 50, 321)
		endDT := truncateTimeTo(dt(2016, 6, 15, 14, 10, 50, 123), "minute", nil)
		createDTModel(t, tc, &startDT, &endDT)
		createDTModel(t, tc, &endDT, &startDT)

		rows, err := DTModelObjects(db).Annotate(map[string]orm.Expression{"extracted": orm.TruncMinute("start_datetime")}).OrderBy("start_datetime").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if !annTime(t, rows[0], "extracted").Equal(truncateTimeTo(startDT, "minute", nil)) || !annTime(t, rows[1], "extracted").Equal(endDT) {
			t.Fatal("TruncMinute(datetime) mismatch")
		}
		rows2, err := DTModelObjects(db).Annotate(map[string]orm.Expression{"extracted": orm.TruncMinute("start_time", orm.WithTruncOutputField(orm.NewTimeField("")))}).OrderBy("start_datetime").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if annClockTime(t, rows2[0], "extracted") != truncateClockTo(types.TimeFromTime(startDT), "minute") || annClockTime(t, rows2[1], "extracted") != truncateClockTo(types.TimeFromTime(endDT), "minute") {
			t.Fatal("TruncMinute(time) mismatch")
		}
		cnt, err := DTModelObjects(db).Filter(orm.KV{"start_datetime": orm.TruncMinute("start_datetime")}).Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 1 {
			t.Fatalf("cnt = %d, want 1", cnt)
		}
		_, err = DTModelObjects(db).Annotate(map[string]orm.Expression{"t": orm.TruncMinute("start_date")}).Fetch(ctx)
		assertErrorContains(t, err, "Cannot truncate DateField")
		_, err = DTModelObjects(db).Annotate(map[string]orm.Expression{"t": orm.TruncMinute("start_date", orm.WithTruncOutputField(orm.NewDateField("")))}).Fetch(ctx)
		assertErrorContains(t, err, "Cannot truncate DateField")
	})

	suite.RunTestCase("DateFunctionTests/test_trunc_second_func", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		startDT := dt(2015, 6, 15, 14, 30, 50, 321)
		endDT := truncateTimeTo(dt(2016, 6, 15, 14, 10, 50, 123), "second", nil)
		createDTModel(t, tc, &startDT, &endDT)
		createDTModel(t, tc, &endDT, &startDT)

		rows, err := DTModelObjects(db).Annotate(map[string]orm.Expression{"extracted": orm.TruncSecond("start_datetime")}).OrderBy("start_datetime").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if !annTime(t, rows[0], "extracted").Equal(truncateTimeTo(startDT, "second", nil)) || !annTime(t, rows[1], "extracted").Equal(endDT) {
			t.Fatal("TruncSecond(datetime) mismatch")
		}
		rows2, err := DTModelObjects(db).Annotate(map[string]orm.Expression{"extracted": orm.TruncSecond("start_time", orm.WithTruncOutputField(orm.NewTimeField("")))}).OrderBy("start_datetime").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if annClockTime(t, rows2[0], "extracted") != truncateClockTo(types.TimeFromTime(startDT), "second") || annClockTime(t, rows2[1], "extracted") != truncateClockTo(types.TimeFromTime(endDT), "second") {
			t.Fatal("TruncSecond(time) mismatch")
		}
		cnt, err := DTModelObjects(db).Filter(orm.KV{"start_datetime": orm.TruncSecond("start_datetime")}).Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 1 {
			t.Fatalf("cnt = %d, want 1", cnt)
		}
		_, err = DTModelObjects(db).Annotate(map[string]orm.Expression{"t": orm.TruncSecond("start_date")}).Fetch(ctx)
		assertErrorContains(t, err, "Cannot truncate DateField")
		_, err = DTModelObjects(db).Annotate(map[string]orm.Expression{"t": orm.TruncSecond("start_date", orm.WithTruncOutputField(orm.NewDateField("")))}).Fetch(ctx)
		assertErrorContains(t, err, "Cannot truncate DateField")
	})

	suite.RunTestCase("DateFunctionTests/test_trunc_subquery_with_parameters", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		a1, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "J. R. R. Tolkien"})
		ormtest.AssertNoError(t, err)
		a2, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "G. R. R. Martin"})
		ormtest.AssertNoError(t, err)
		_, err = FanObjects(db).Create(ctx, orm.KV{"author": a1, "name": "Tom", "fan_since": dt(2016, 2, 3, 15, 0, 0)})
		ormtest.AssertNoError(t, err)
		_, err = FanObjects(db).Create(ctx, orm.KV{"author": a1, "name": "Emma", "fan_since": dt(2015, 2, 3, 15, 0, 0)})
		ormtest.AssertNoError(t, err)
		_, err = FanObjects(db).Create(ctx, orm.KV{"author": a2, "name": "Isabella", "fan_since": dt(2017, 2, 3, 15, 0, 0)})
		ormtest.AssertNoError(t, err)

		inner := FanObjects(db).Filter(orm.KV{"author": orm.OuterRef("pk"), "name__in": []string{"Emma", "Isabella", "Tom"}}).
			ValuesQuery("author").Annotate(map[string]orm.Expression{"newest_fan": orm.Max("fan_since")}).ValuesQuery("newest_fan")
		sq := orm.NewSubquery(inner.RawQuery())
		sq.OutputField = orm.NewDateTimeField("")
		outer := AuthorObjects(db).Annotate(map[string]orm.Expression{
			"newest_fan_year": orm.TruncYear(sq),
		}).OrderBy("name")
		rows, err := outer.Values(ctx, "name", "newest_fan_year")
		ormtest.AssertNoError(t, err)
		if len(rows) != 2 || rows[0]["name"] != "G. R. R. Martin" || !rows[0]["newest_fan_year"].(time.Time).Equal(dt(2017, 1, 1, 0, 0, 0)) ||
			rows[1]["name"] != "J. R. R. Tolkien" || !rows[1]["newest_fan_year"].(time.Time).Equal(dt(2016, 1, 1, 0, 0, 0)) {
			t.Fatalf("unexpected rows: %#v", rows)
		}
	})

	suite.RunTestCase("DateFunctionTests/test_extract_outerref", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		d1, d2, d3 := dt(2000, 1, 1, 0, 0, 0), dt(2001, 3, 5, 0, 0, 0), dt(2002, 1, 3, 0, 0, 0)
		o1 := createDTModel(t, tc, &d1, &d3)
		o2 := createDTModel(t, tc, &d2, &d1)
		o3 := createDTModel(t, tc, &d3, &d2)

		inner := DTModelObjects(db).Filter(orm.KV{
			"start_datetime__year":  2000,
			"start_datetime__month": orm.ExtractMonth(orm.OuterRef("end_datetime")),
		}).ValuesQuery("pk").Slice(0, 1)
		qs := DTModelObjects(db).Annotate(map[string]orm.Expression{
			"related_pk": orm.NewSubquery(inner.RawQuery()),
		}).OrderBy("name")
		rows, err := qs.Values(ctx, "pk", "related_pk")
		ormtest.AssertNoError(t, err)
		if len(rows) != 3 || rows[0]["pk"] != o1.ID || rows[0]["related_pk"] != o1.ID ||
			rows[1]["pk"] != o2.ID || rows[1]["related_pk"] != o1.ID ||
			rows[2]["pk"] != o3.ID || rows[2]["related_pk"] != nil {
			t.Fatalf("unexpected rows: %#v", rows)
		}
	})

	// --- DateFunctionWithTimeZoneTests (7) ---

	suite.RunTestCase("DateFunctionWithTimeZoneTests/test_extract_func_with_timezone", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		startDT := dt(2015, 6, 15, 23, 30, 1, 321)
		endDT := dt(2015, 6, 16, 13, 11, 27, 123)
		createDTModel(t, tc, &startDT, &endDT)

		deltaPos := time.FixedZone("UTC+05:00", 5*3600)
		deltaNeg := time.FixedZone("UTC-04:43", -5*3600+17*60)
		melb, err := time.LoadLocation("Australia/Melbourne")
		ormtest.AssertNoError(t, err)

		qs := DTModelObjects(db).Annotate(map[string]orm.Expression{
			"day":                   orm.Extract("start_datetime", "day"),
			"day_melb":              orm.Extract("start_datetime", "day", melb),
			"week":                  orm.Extract("start_datetime", "week", melb),
			"isoyear":               orm.ExtractIsoYear("start_datetime", melb),
			"weekday":               orm.ExtractWeekDay("start_datetime"),
			"weekday_melb":          orm.ExtractWeekDay("start_datetime", melb),
			"isoweekday":            orm.ExtractIsoWeekDay("start_datetime"),
			"isoweekday_melb":       orm.ExtractIsoWeekDay("start_datetime", melb),
			"quarter":               orm.ExtractQuarter("start_datetime", melb),
			"hour":                  orm.ExtractHour("start_datetime"),
			"hour_melb":             orm.ExtractHour("start_datetime", melb),
			"hour_with_delta_pos":   orm.ExtractHour("start_datetime", deltaPos),
			"hour_with_delta_neg":   orm.ExtractHour("start_datetime", deltaNeg),
			"minute_with_delta_neg": orm.ExtractMinute("start_datetime", deltaNeg),
		}).OrderBy("start_datetime")
		qs.RawQuery().Config = &orm.Config{UseTZ: true, TimeZone: time.UTC}
		m, err := qs.Get(ctx)
		ormtest.AssertNoError(t, err)
		wants := map[string]int64{
			"day": 15, "day_melb": 16, "week": 25, "isoyear": 2015,
			"weekday": 2, "weekday_melb": 3, "isoweekday": 1, "isoweekday_melb": 2,
			"quarter": 2, "hour": 23, "hour_melb": 9,
			"hour_with_delta_pos": 4, "hour_with_delta_neg": 18, "minute_with_delta_neg": 47,
		}
		for k, w := range wants {
			if got := annInt(t, m, k); got != w {
				t.Fatalf("UTC %s = %d, want %d", k, got, w)
			}
		}

		qsMelb := qs.All()
		qsMelb.RawQuery().Config = &orm.Config{UseTZ: true, TimeZone: melb}
		mMelb, err := qsMelb.Get(ctx)
		ormtest.AssertNoError(t, err)
		wantsMelb := map[string]int64{
			"day": 16, "day_melb": 16, "week": 25, "isoyear": 2015,
			"weekday": 3, "isoweekday": 2, "quarter": 2,
			"weekday_melb": 3, "isoweekday_melb": 2, "hour": 9, "hour_melb": 9,
		}
		for k, w := range wantsMelb {
			if got := annInt(t, mMelb, k); got != w {
				t.Fatalf("Melb %s = %d, want %d", k, got, w)
			}
		}
	})

	suite.RunTestCase("DateFunctionWithTimeZoneTests/test_extract_func_with_timezone_minus_no_offset", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		startDT := dt(2015, 6, 15, 23, 30, 1, 321)
		endDT := dt(2015, 6, 16, 13, 11, 27, 123)
		createDTModel(t, tc, &startDT, &endDT)

		ustNera, err := time.LoadLocation("Asia/Ust-Nera")
		ormtest.AssertNoError(t, err)
		qs := DTModelObjects(db).Annotate(map[string]orm.Expression{
			"hour":    orm.ExtractHour("start_datetime"),
			"hour_tz": orm.ExtractHour("start_datetime", ustNera),
		}).OrderBy("start_datetime")
		qs.RawQuery().Config = &orm.Config{UseTZ: true, TimeZone: time.UTC}
		m, err := qs.Get(ctx)
		ormtest.AssertNoError(t, err)
		if annInt(t, m, "hour") != 23 || annInt(t, m, "hour_tz") != 9 {
			t.Fatalf("UTC got (%d, %d), want (23, 9)", annInt(t, m, "hour"), annInt(t, m, "hour_tz"))
		}

		qsUst := qs.All()
		qsUst.RawQuery().Config = &orm.Config{UseTZ: true, TimeZone: ustNera}
		mUst, err := qsUst.Get(ctx)
		ormtest.AssertNoError(t, err)
		if annInt(t, mUst, "hour") != 9 || annInt(t, mUst, "hour_tz") != 9 {
			t.Fatalf("Ust-Nera got (%d, %d), want (9, 9)", annInt(t, mUst, "hour"), annInt(t, mUst, "hour_tz"))
		}
	})

	suite.RunTestCase("DateFunctionWithTimeZoneTests/test_extract_func_explicit_timezone_priority", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		startDT := dt(2015, 6, 15, 23, 30, 1, 321)
		endDT := dt(2015, 6, 16, 13, 11, 27, 123)
		createDTModel(t, tc, &startDT, &endDT)

		melb, err := time.LoadLocation("Australia/Melbourne")
		ormtest.AssertNoError(t, err)
		qs := DTModelObjects(db).Annotate(map[string]orm.Expression{
			"day_melb": orm.Extract("start_datetime", "day"),
			"day_utc":  orm.Extract("start_datetime", "day", time.UTC),
		}).OrderBy("start_datetime")
		qs.RawQuery().Config = &orm.Config{UseTZ: true, TimeZone: melb}
		m, err := qs.Get(ctx)
		ormtest.AssertNoError(t, err)
		if annInt(t, m, "day_melb") != 16 || annInt(t, m, "day_utc") != 15 {
			t.Fatalf("got (%d, %d), want (16, 15)", annInt(t, m, "day_melb"), annInt(t, m, "day_utc"))
		}
	})

	suite.RunTestCase("DateFunctionWithTimeZoneTests/test_extract_invalid_field_with_timezone", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		melb, err := time.LoadLocation("Australia/Melbourne")
		ormtest.AssertNoError(t, err)

		_, err = DTModelObjects(db).Annotate(map[string]orm.Expression{"d": orm.Extract("start_date", "day", melb)}).Get(ctx)
		assertErrorContains(t, err, "tzinfo can only be used with DateTimeField.")
		_, err = DTModelObjects(db).Annotate(map[string]orm.Expression{"h": orm.Extract("start_time", "hour", melb)}).Get(ctx)
		assertErrorContains(t, err, "tzinfo can only be used with DateTimeField.")
	})

	suite.RunTestCase("DateFunctionWithTimeZoneTests/test_trunc_timezone_applied_before_truncation", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		startDT := dt(2016, 1, 1, 1, 30, 50, 321)
		endDT := dt(2016, 6, 15, 14, 10, 50, 123)
		createDTModel(t, tc, &startDT, &endDT)

		melb, err := time.LoadLocation("Australia/Melbourne")
		ormtest.AssertNoError(t, err)
		pacific, err := time.LoadLocation("America/Los_Angeles")
		ormtest.AssertNoError(t, err)

		qs := DTModelObjects(db).Annotate(map[string]orm.Expression{
			"melb_year":    orm.TruncYear("start_datetime", orm.WithTruncTZ(melb)),
			"pacific_year": orm.TruncYear("start_datetime", orm.WithTruncTZ(pacific)),
			"melb_date":    orm.TruncDate("start_datetime", melb),
			"pacific_date": orm.TruncDate("start_datetime", pacific),
			"melb_time":    orm.TruncTime("start_datetime", melb),
			"pacific_time": orm.TruncTime("start_datetime", pacific),
		}).OrderBy("start_datetime")
		qs.RawQuery().Config = &orm.Config{UseTZ: true, TimeZone: time.UTC}
		m, err := qs.Get(ctx)
		ormtest.AssertNoError(t, err)

		melbLocal := startDT.In(melb)
		pacificLocal := startDT.In(pacific)
		if annTime(t, m, "melb_year").Year() != 2016 || annTime(t, m, "pacific_year").Year() != 2015 {
			t.Fatalf("years = (%d, %d), want (2016, 2015)", annTime(t, m, "melb_year").Year(), annTime(t, m, "pacific_year").Year())
		}
		if annDate(t, m, "melb_date") != types.DateFromTime(melbLocal) || annDate(t, m, "pacific_date") != types.DateFromTime(pacificLocal) {
			t.Fatalf("dates mismatch: melb=%v pacific=%v", annDate(t, m, "melb_date"), annDate(t, m, "pacific_date"))
		}
		if annClockTime(t, m, "melb_time") != types.TimeFromTime(melbLocal) || annClockTime(t, m, "pacific_time") != types.TimeFromTime(pacificLocal) {
			t.Fatalf("times mismatch: melb=%v pacific=%v", annClockTime(t, m, "melb_time"), annClockTime(t, m, "pacific_time"))
		}
	})

	suite.RunTestCase("DateFunctionWithTimeZoneTests/test_trunc_func_with_timezone", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		startDT := dt(2015, 6, 15, 14, 30, 50, 321)
		endDT := dt(2016, 6, 15, 14, 10, 50, 123)
		createDTModel(t, tc, &startDT, &endDT)
		createDTModel(t, tc, &endDT, &startDT)

		melb, err := time.LoadLocation("Australia/Melbourne")
		ormtest.AssertNoError(t, err)
		gmt10, err := time.LoadLocation("Etc/GMT+10")
		ormtest.AssertNoError(t, err)
		tzs := []*time.Location{melb, gmt10}
		dateTruncs := []string{"year", "quarter", "month", "week", "day"}
		timeTruncs := []string{"hour", "minute", "second"}

		for _, tz := range tzs {
			for _, kind := range dateTruncs {
				qs := DTModelObjects(db).Annotate(map[string]orm.Expression{
					"truncated": orm.Trunc("start_datetime", kind, orm.WithTruncOutputField(orm.NewDateField("")), orm.WithTruncTZ(tz)),
				}).OrderBy("start_datetime")
				qs.RawQuery().Config = &orm.Config{UseTZ: true, TimeZone: time.UTC}
				rows, err := qs.Fetch(ctx)
				ormtest.AssertNoError(t, err)
				w1 := truncateDateTo(types.DateFromTime(startDT.In(tz)), kind)
				w2 := truncateDateTo(types.DateFromTime(endDT.In(tz)), kind)
				if annDate(t, rows[0], "truncated") != w1 || annDate(t, rows[1], "truncated") != w2 {
					t.Fatalf("tz=%s date(%s) got (%v, %v), want (%v, %v)", tz.String(), kind, annDate(t, rows[0], "truncated"), annDate(t, rows[1], "truncated"), w1, w2)
				}
			}
			for _, kind := range timeTruncs {
				qs := DTModelObjects(db).Annotate(map[string]orm.Expression{
					"truncated": orm.Trunc("start_datetime", kind, orm.WithTruncOutputField(orm.NewTimeField("")), orm.WithTruncTZ(tz)),
				}).OrderBy("start_datetime")
				qs.RawQuery().Config = &orm.Config{UseTZ: true, TimeZone: time.UTC}
				rows, err := qs.Fetch(ctx)
				ormtest.AssertNoError(t, err)
				w1 := truncateClockTo(types.TimeFromTime(startDT.In(tz)), kind)
				w2 := truncateClockTo(types.TimeFromTime(endDT.In(tz)), kind)
				if annClockTime(t, rows[0], "truncated") != w1 || annClockTime(t, rows[1], "truncated") != w2 {
					t.Fatalf("tz=%s time(%s) got (%v, %v), want (%v, %v)", tz.String(), kind, annClockTime(t, rows[0], "truncated"), annClockTime(t, rows[1], "truncated"), w1, w2)
				}
			}
			for _, kind := range append(append([]string{}, dateTruncs...), timeTruncs...) {
				qs := DTModelObjects(db).Annotate(map[string]orm.Expression{
					"truncated": orm.Trunc("start_datetime", kind, orm.WithTruncOutputField(orm.NewDateTimeField("")), orm.WithTruncTZ(tz)),
				}).OrderBy("start_datetime")
				qs.RawQuery().Config = &orm.Config{UseTZ: true, TimeZone: time.UTC}
				rows, err := qs.Fetch(ctx)
				ormtest.AssertNoError(t, err)
				w1 := truncateTimeTo(startDT, kind, tz)
				w2 := truncateTimeTo(endDT, kind, tz)
				if !annTime(t, rows[0], "truncated").Equal(w1) || !annTime(t, rows[1], "truncated").Equal(w2) {
					t.Fatalf("tz=%s dt(%s) got (%v, %v), want (%v, %v)", tz.String(), kind, annTime(t, rows[0], "truncated"), annTime(t, rows[1], "truncated"), w1, w2)
				}
			}
		}

		cnt, err := DTModelObjects(db).Filter(orm.KV{
			"start_datetime__date": orm.Trunc("start_datetime", "day", orm.WithTruncOutputField(orm.NewDateField(""))),
		}).Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 2 {
			t.Fatalf("cnt = %d, want 2", cnt)
		}
	})

	suite.RunTestCase("DateFunctionWithTimeZoneTests/test_trunc_invalid_field_with_timezone", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		melb, err := time.LoadLocation("Australia/Melbourne")
		ormtest.AssertNoError(t, err)

		_, err = DTModelObjects(db).Annotate(map[string]orm.Expression{
			"d": orm.Trunc("start_date", "day", orm.WithTruncTZ(melb)),
		}).Get(ctx)
		assertErrorContains(t, err, "tzinfo can only be used with DateTimeField.")
		_, err = DTModelObjects(db).Annotate(map[string]orm.Expression{
			"h": orm.Trunc("start_time", "hour", orm.WithTruncTZ(melb)),
		}).Get(ctx)
		assertErrorContains(t, err, "tzinfo can only be used with DateTimeField.")
	})
}
