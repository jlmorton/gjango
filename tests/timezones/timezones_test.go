package timezones

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/types"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

func assertEq[T comparable](t *testing.T, got, want T) {
	t.Helper()
	if got != want {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func mustLoc(t *testing.T, name string) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation(name)
	if err != nil {
		t.Fatalf("LoadLocation(%q): %v", name, err)
	}
	return loc
}

func assertTimeEqualInstant(t *testing.T, got, want time.Time) {
	t.Helper()
	if !got.Equal(want) {
		t.Fatalf("got %v, want %v (instant mismatch)", got, want)
	}
}

func assertNaiveSameWall(t *testing.T, got, want time.Time) {
	t.Helper()
	if !types.IsNaiveDateTime(got) {
		t.Fatalf("expected naive datetime, got location %v (%v)", got.Location(), got)
	}
	if got.Year() != want.Year() || got.Month() != want.Month() || got.Day() != want.Day() ||
		got.Hour() != want.Hour() || got.Minute() != want.Minute() || got.Second() != want.Second() ||
		got.Nanosecond()/1000 != want.Nanosecond()/1000 {
		t.Fatalf("got naive %v, want wall clock %v", got, want)
	}
}

func newTimezonesSuite(t *testing.T) *ormtest.Suite {
	t.Helper()
	_ = RegisterModels(orm.DefaultRegistry)
	return ormtest.NewSuite(t, ormtest.Config{
		Models: []*orm.ModelMeta{
			EventMeta,
			MaybeEventMeta,
			SessionMeta,
			SessionEventMeta,
			TimestampMeta,
			AllDayEventMeta,
			DailyEventMeta,
		},
	})
}

func TestTimezones(t *testing.T) {
	suite := newTimezonesSuite(t)
	eat := mustLoc(t, "Africa/Nairobi")
	ict := mustLoc(t, "Asia/Bangkok")

	// =========================================================================
	// LegacyDatabaseTests (USE_TZ=false, TIME_ZONE="Africa/Nairobi") — 17 tests
	// =========================================================================

	suite.RunTestCase("LegacyDatabaseTests/test_naive_datetime", func(t *testing.T, tc *ormtest.TestCase) {
		defer orm.OverrideTimezoneSettings(false, eat, nil)()
		dt := types.NewNaiveDateTime(2011, 9, 1, 13, 20, 30, 0)
		_, err := EventObjects(tc.DB()).Create(tc.Ctx(), orm.KV{"dt": dt})
		ormtest.AssertNoError(t, err)
		event, err := EventObjects(tc.DB()).Get(tc.Ctx())
		ormtest.AssertNoError(t, err)
		assertNaiveSameWall(t, event.Dt, dt)
	})

	suite.RunTestCase("LegacyDatabaseTests/test_naive_datetime_with_microsecond", func(t *testing.T, tc *ormtest.TestCase) {
		defer orm.OverrideTimezoneSettings(false, eat, nil)()
		dt := types.NewNaiveDateTime(2011, 9, 1, 13, 20, 30, 405060)
		_, err := EventObjects(tc.DB()).Create(tc.Ctx(), orm.KV{"dt": dt})
		ormtest.AssertNoError(t, err)
		event, err := EventObjects(tc.DB()).Get(tc.Ctx())
		ormtest.AssertNoError(t, err)
		assertNaiveSameWall(t, event.Dt, dt)
	})

	suite.RunTestCase("LegacyDatabaseTests/test_aware_datetime_in_local_timezone", func(t *testing.T, tc *ormtest.TestCase) {
		if !tc.DB().Features().SupportsTimezones() {
			t.Skip("backend does not support supports_timezones")
		}
		defer orm.OverrideTimezoneSettings(false, eat, nil)()
		dt := time.Date(2011, 9, 1, 13, 20, 30, 0, eat)
		_, err := EventObjects(tc.DB()).Create(tc.Ctx(), orm.KV{"dt": dt})
		ormtest.AssertNoError(t, err)
		event, err := EventObjects(tc.DB()).Get(tc.Ctx())
		ormtest.AssertNoError(t, err)
		if !types.IsNaiveDateTime(event.Dt) {
			t.Fatalf("expected naive datetime, got %v", event.Dt.Location())
		}
		reinterpreted := time.Date(event.Dt.Year(), event.Dt.Month(), event.Dt.Day(), event.Dt.Hour(), event.Dt.Minute(), event.Dt.Second(), event.Dt.Nanosecond(), eat)
		assertTimeEqualInstant(t, reinterpreted, dt)
	})

	suite.RunTestCase("LegacyDatabaseTests/test_aware_datetime_in_local_timezone_with_microsecond", func(t *testing.T, tc *ormtest.TestCase) {
		if !tc.DB().Features().SupportsTimezones() {
			t.Skip("backend does not support supports_timezones")
		}
		defer orm.OverrideTimezoneSettings(false, eat, nil)()
		dt := time.Date(2011, 9, 1, 13, 20, 30, 405060*1000, eat)
		_, err := EventObjects(tc.DB()).Create(tc.Ctx(), orm.KV{"dt": dt})
		ormtest.AssertNoError(t, err)
		event, err := EventObjects(tc.DB()).Get(tc.Ctx())
		ormtest.AssertNoError(t, err)
		if !types.IsNaiveDateTime(event.Dt) {
			t.Fatalf("expected naive datetime, got %v", event.Dt.Location())
		}
		reinterpreted := time.Date(event.Dt.Year(), event.Dt.Month(), event.Dt.Day(), event.Dt.Hour(), event.Dt.Minute(), event.Dt.Second(), event.Dt.Nanosecond(), eat)
		assertTimeEqualInstant(t, reinterpreted, dt)
	})

	suite.RunTestCase("LegacyDatabaseTests/test_aware_datetime_in_utc", func(t *testing.T, tc *ormtest.TestCase) {
		if !tc.DB().Features().SupportsTimezones() {
			t.Skip("backend does not support supports_timezones")
		}
		defer orm.OverrideTimezoneSettings(false, eat, nil)()
		dt := time.Date(2011, 9, 1, 10, 20, 30, 0, time.UTC)
		_, err := EventObjects(tc.DB()).Create(tc.Ctx(), orm.KV{"dt": dt})
		ormtest.AssertNoError(t, err)
		event, err := EventObjects(tc.DB()).Get(tc.Ctx())
		ormtest.AssertNoError(t, err)
		if !types.IsNaiveDateTime(event.Dt) {
			t.Fatalf("expected naive datetime, got %v", event.Dt.Location())
		}
		reinterpreted := time.Date(event.Dt.Year(), event.Dt.Month(), event.Dt.Day(), event.Dt.Hour(), event.Dt.Minute(), event.Dt.Second(), event.Dt.Nanosecond(), eat)
		assertTimeEqualInstant(t, reinterpreted, dt)
	})

	suite.RunTestCase("LegacyDatabaseTests/test_aware_datetime_in_other_timezone", func(t *testing.T, tc *ormtest.TestCase) {
		if !tc.DB().Features().SupportsTimezones() {
			t.Skip("backend does not support supports_timezones")
		}
		defer orm.OverrideTimezoneSettings(false, eat, nil)()
		dt := time.Date(2011, 9, 1, 17, 20, 30, 0, ict)
		_, err := EventObjects(tc.DB()).Create(tc.Ctx(), orm.KV{"dt": dt})
		ormtest.AssertNoError(t, err)
		event, err := EventObjects(tc.DB()).Get(tc.Ctx())
		ormtest.AssertNoError(t, err)
		if !types.IsNaiveDateTime(event.Dt) {
			t.Fatalf("expected naive datetime, got %v", event.Dt.Location())
		}
		reinterpreted := time.Date(event.Dt.Year(), event.Dt.Month(), event.Dt.Day(), event.Dt.Hour(), event.Dt.Minute(), event.Dt.Second(), event.Dt.Nanosecond(), eat)
		assertTimeEqualInstant(t, reinterpreted, dt)
	})

	suite.RunTestCase("LegacyDatabaseTests/test_aware_datetime_unsupported", func(t *testing.T, tc *ormtest.TestCase) {
		if tc.DB().Features().SupportsTimezones() {
			t.Skip("backend supports supports_timezones")
		}
		defer orm.OverrideTimezoneSettings(false, eat, nil)()
		dt := time.Date(2011, 9, 1, 13, 20, 30, 0, eat)
		_, err := EventObjects(tc.DB()).Create(tc.Ctx(), orm.KV{"dt": dt})
		if err == nil || !strings.Contains(err.Error(), "does not support timezone-aware datetimes when USE_TZ is False") {
			t.Fatalf("expected unsupported aware datetime error, got %v", err)
		}
	})

	suite.RunTestCase("LegacyDatabaseTests/test_auto_now_and_auto_now_add", func(t *testing.T, tc *ormtest.TestCase) {
		defer orm.OverrideTimezoneSettings(false, eat, nil)()
		nowLocal := time.Now().In(eat)
		past := nowLocal.Add(-2 * time.Second)
		future := nowLocal.Add(2 * time.Second)
		_, err := TimestampObjects(tc.DB()).Create(tc.Ctx(), orm.KV{})
		ormtest.AssertNoError(t, err)
		ts, err := TimestampObjects(tc.DB()).Get(tc.Ctx())
		ormtest.AssertNoError(t, err)
		createdEAT := time.Date(ts.Created.Year(), ts.Created.Month(), ts.Created.Day(), ts.Created.Hour(), ts.Created.Minute(), ts.Created.Second(), ts.Created.Nanosecond(), eat)
		updatedEAT := time.Date(ts.Updated.Year(), ts.Updated.Month(), ts.Updated.Day(), ts.Updated.Hour(), ts.Updated.Minute(), ts.Updated.Second(), ts.Updated.Nanosecond(), eat)
		if !past.Before(createdEAT) || !past.Before(updatedEAT) || !future.After(createdEAT) || !future.After(updatedEAT) {
			t.Fatalf("auto_now timestamps out of expected range: created=%v updated=%v (now=%v)", createdEAT, updatedEAT, nowLocal)
		}
	})

	suite.RunTestCase("LegacyDatabaseTests/test_query_filter", func(t *testing.T, tc *ormtest.TestCase) {
		defer orm.OverrideTimezoneSettings(false, eat, nil)()
		dt1 := types.NewNaiveDateTime(2011, 9, 1, 12, 20, 30, 0)
		dt2 := types.NewNaiveDateTime(2011, 9, 1, 14, 20, 30, 0)
		_, err := EventObjects(tc.DB()).Create(tc.Ctx(), orm.KV{"dt": dt1})
		ormtest.AssertNoError(t, err)
		_, err = EventObjects(tc.DB()).Create(tc.Ctx(), orm.KV{"dt": dt2})
		ormtest.AssertNoError(t, err)

		c, err := EventObjects(tc.DB()).Filter(orm.KV{"dt__gte": dt1}).Count(tc.Ctx())
		ormtest.AssertNoError(t, err)
		assertEq(t, c, int64(2))
		c, err = EventObjects(tc.DB()).Filter(orm.KV{"dt__gt": dt1}).Count(tc.Ctx())
		ormtest.AssertNoError(t, err)
		assertEq(t, c, int64(1))
		c, err = EventObjects(tc.DB()).Filter(orm.KV{"dt__gte": dt2}).Count(tc.Ctx())
		ormtest.AssertNoError(t, err)
		assertEq(t, c, int64(1))
		c, err = EventObjects(tc.DB()).Filter(orm.KV{"dt__gt": dt2}).Count(tc.Ctx())
		ormtest.AssertNoError(t, err)
		assertEq(t, c, int64(0))
	})

	suite.RunTestCase("LegacyDatabaseTests/test_query_datetime_lookups", func(t *testing.T, tc *ormtest.TestCase) {
		defer orm.OverrideTimezoneSettings(false, eat, nil)()
		_, err := EventObjects(tc.DB()).Create(tc.Ctx(), orm.KV{"dt": types.NewNaiveDateTime(2011, 1, 1, 1, 30, 0, 0)})
		ormtest.AssertNoError(t, err)
		_, err = EventObjects(tc.DB()).Create(tc.Ctx(), orm.KV{"dt": types.NewNaiveDateTime(2011, 1, 1, 4, 30, 0, 0)})
		ormtest.AssertNoError(t, err)

		checks := []struct {
			kv   orm.KV
			want int64
		}{
			{orm.KV{"dt__year": 2011}, 2},
			{orm.KV{"dt__month": 1}, 2},
			{orm.KV{"dt__day": 1}, 2},
			{orm.KV{"dt__week_day": 7}, 2},
			{orm.KV{"dt__iso_week_day": 6}, 2},
			{orm.KV{"dt__hour": 1}, 1},
			{orm.KV{"dt__minute": 30}, 2},
			{orm.KV{"dt__second": 0}, 2},
		}
		for _, ch := range checks {
			c, err := EventObjects(tc.DB()).Filter(ch.kv).Count(tc.Ctx())
			ormtest.AssertNoError(t, err)
			if c != ch.want {
				t.Fatalf("filter %v = %d, want %d", ch.kv, c, ch.want)
			}
		}
	})

	suite.RunTestCase("LegacyDatabaseTests/test_query_aggregation", func(t *testing.T, tc *ormtest.TestCase) {
		defer orm.OverrideTimezoneSettings(false, eat, nil)()
		_, err := EventObjects(tc.DB()).Create(tc.Ctx(), orm.KV{"dt": types.NewNaiveDateTime(2011, 9, 1, 23, 20, 20, 0)})
		ormtest.AssertNoError(t, err)
		_, err = EventObjects(tc.DB()).Create(tc.Ctx(), orm.KV{"dt": types.NewNaiveDateTime(2011, 9, 1, 13, 20, 30, 0)})
		ormtest.AssertNoError(t, err)
		_, err = EventObjects(tc.DB()).Create(tc.Ctx(), orm.KV{"dt": types.NewNaiveDateTime(2011, 9, 1, 3, 20, 40, 0)})
		ormtest.AssertNoError(t, err)

		res, err := EventObjects(tc.DB()).Aggregate(tc.Ctx(), map[string]orm.Expression{
			"dt__min": orm.Min("dt"),
			"dt__max": orm.Max("dt"),
		})
		ormtest.AssertNoError(t, err)
		minT, err := orm.NewDateTimeField("dt").FromDBValue(res["dt__min"], nil, tc.DB().Backend())
		ormtest.AssertNoError(t, err)
		maxT, err := orm.NewDateTimeField("dt").FromDBValue(res["dt__max"], nil, tc.DB().Backend())
		ormtest.AssertNoError(t, err)
		assertNaiveSameWall(t, minT.(time.Time), types.NewNaiveDateTime(2011, 9, 1, 3, 20, 40, 0))
		assertNaiveSameWall(t, maxT.(time.Time), types.NewNaiveDateTime(2011, 9, 1, 23, 20, 20, 0))
	})

	suite.RunTestCase("LegacyDatabaseTests/test_query_annotation", func(t *testing.T, tc *ormtest.TestCase) {
		defer orm.OverrideTimezoneSettings(false, eat, nil)()
		morning, err := SessionObjects(tc.DB()).Create(tc.Ctx(), orm.KV{"name": "morning"})
		ormtest.AssertNoError(t, err)
		afternoon, err := SessionObjects(tc.DB()).Create(tc.Ctx(), orm.KV{"name": "afternoon"})
		ormtest.AssertNoError(t, err)
		_, err = SessionEventObjects(tc.DB()).Create(tc.Ctx(), orm.KV{"dt": types.NewNaiveDateTime(2011, 9, 1, 23, 20, 20, 0), "session": afternoon.ID})
		ormtest.AssertNoError(t, err)
		_, err = SessionEventObjects(tc.DB()).Create(tc.Ctx(), orm.KV{"dt": types.NewNaiveDateTime(2011, 9, 1, 13, 20, 30, 0), "session": afternoon.ID})
		ormtest.AssertNoError(t, err)
		_, err = SessionEventObjects(tc.DB()).Create(tc.Ctx(), orm.KV{"dt": types.NewNaiveDateTime(2011, 9, 1, 3, 20, 40, 0), "session": morning.ID})
		ormtest.AssertNoError(t, err)

		morningMin := types.NewNaiveDateTime(2011, 9, 1, 3, 20, 40, 0)
		afternoonMin := types.NewNaiveDateTime(2011, 9, 1, 13, 20, 30, 0)

		rows, err := SessionObjects(tc.DB()).Annotate(map[string]orm.Expression{"dt": orm.Min("events__dt")}).OrderBy("dt").Fetch(tc.Ctx())
		ormtest.AssertNoError(t, err)
		assertEq(t, len(rows), 2)
		v0, _ := rows[0].State().GetAnnotation("dt")
		v1, _ := rows[1].State().GetAnnotation("dt")
		dt0, _ := orm.NewDateTimeField("dt").FromDBValue(v0, nil, tc.DB().Backend())
		dt1, _ := orm.NewDateTimeField("dt").FromDBValue(v1, nil, tc.DB().Backend())
		assertNaiveSameWall(t, dt0.(time.Time), morningMin)
		assertNaiveSameWall(t, dt1.(time.Time), afternoonMin)

		ltRows, err := SessionObjects(tc.DB()).Annotate(map[string]orm.Expression{"dt": orm.Min("events__dt")}).Filter(orm.KV{"dt__lt": afternoonMin}).Fetch(tc.Ctx())
		ormtest.AssertNoError(t, err)
		assertEq(t, len(ltRows), 1)
		assertEq(t, ltRows[0].ID, morning.ID)

		gteRows, err := SessionObjects(tc.DB()).Annotate(map[string]orm.Expression{"dt": orm.Min("events__dt")}).Filter(orm.KV{"dt__gte": afternoonMin}).Fetch(tc.Ctx())
		ormtest.AssertNoError(t, err)
		assertEq(t, len(gteRows), 1)
		assertEq(t, gteRows[0].ID, afternoon.ID)
	})

	suite.RunTestCase("LegacyDatabaseTests/test_query_datetimes", func(t *testing.T, tc *ormtest.TestCase) {
		defer orm.OverrideTimezoneSettings(false, eat, nil)()
		_, err := EventObjects(tc.DB()).Create(tc.Ctx(), orm.KV{"dt": types.NewNaiveDateTime(2011, 1, 1, 1, 30, 0, 0)})
		ormtest.AssertNoError(t, err)
		_, err = EventObjects(tc.DB()).Create(tc.Ctx(), orm.KV{"dt": types.NewNaiveDateTime(2011, 1, 1, 4, 30, 0, 0)})
		ormtest.AssertNoError(t, err)

		for _, tcKind := range []struct {
			kind string
			want []time.Time
		}{
			{"year", []time.Time{types.NewNaiveDateTime(2011, 1, 1, 0, 0, 0, 0)}},
			{"month", []time.Time{types.NewNaiveDateTime(2011, 1, 1, 0, 0, 0, 0)}},
			{"day", []time.Time{types.NewNaiveDateTime(2011, 1, 1, 0, 0, 0, 0)}},
			{"hour", []time.Time{types.NewNaiveDateTime(2011, 1, 1, 1, 0, 0, 0), types.NewNaiveDateTime(2011, 1, 1, 4, 0, 0, 0)}},
			{"minute", []time.Time{types.NewNaiveDateTime(2011, 1, 1, 1, 30, 0, 0), types.NewNaiveDateTime(2011, 1, 1, 4, 30, 0, 0)}},
			{"second", []time.Time{types.NewNaiveDateTime(2011, 1, 1, 1, 30, 0, 0), types.NewNaiveDateTime(2011, 1, 1, 4, 30, 0, 0)}},
		} {
			got, err := EventObjects(tc.DB()).Datetimes(tc.Ctx(), "dt", tcKind.kind, "ASC", nil)
			ormtest.AssertNoError(t, err)
			if len(got) != len(tcKind.want) {
				t.Fatalf("datetimes(%q) len=%d, want %d (%v)", tcKind.kind, len(got), len(tcKind.want), got)
			}
			for i := range got {
				assertNaiveSameWall(t, got[i], tcKind.want[i])
			}
		}
	})

	suite.RunTestCase("LegacyDatabaseTests/test_raw_sql", func(t *testing.T, tc *ormtest.TestCase) {
		defer orm.OverrideTimezoneSettings(false, eat, nil)()
		dt := types.NewNaiveDateTime(2011, 9, 1, 13, 20, 30, 0)
		ev, err := EventObjects(tc.DB()).Create(tc.Ctx(), orm.KV{"dt": dt})
		ormtest.AssertNoError(t, err)
		ph := tc.DB().Backend().Operations().Placeholder(1)
		rows, err := EventObjects(tc.DB()).Raw("SELECT * FROM timezones_event WHERE dt = "+ph, dt).Fetch(tc.Ctx())
		ormtest.AssertNoError(t, err)
		assertEq(t, len(rows), 1)
		assertEq(t, rows[0].ID, ev.ID)
	})

	suite.RunTestCase("LegacyDatabaseTests/test_cursor_execute_accepts_naive_datetime", func(t *testing.T, tc *ormtest.TestCase) {
		defer orm.OverrideTimezoneSettings(false, eat, nil)()
		dt := types.NewNaiveDateTime(2011, 9, 1, 13, 20, 30, 0)
		prep, err := orm.NewDateTimeField("dt").GetDBPrepValue(dt, tc.DB().Backend(), false)
		ormtest.AssertNoError(t, err)
		ph := tc.DB().Backend().Operations().Placeholder(1)
		_, err = tc.DB().ExecContext(tc.Ctx(), "INSERT INTO timezones_event (dt) VALUES ("+ph+")", prep)
		ormtest.AssertNoError(t, err)
		ev, err := EventObjects(tc.DB()).Get(tc.Ctx())
		ormtest.AssertNoError(t, err)
		assertNaiveSameWall(t, ev.Dt, dt)
	})

	suite.RunTestCase("LegacyDatabaseTests/test_cursor_execute_returns_naive_datetime", func(t *testing.T, tc *ormtest.TestCase) {
		defer orm.OverrideTimezoneSettings(false, eat, nil)()
		dt := types.NewNaiveDateTime(2011, 9, 1, 13, 20, 30, 0)
		_, err := EventObjects(tc.DB()).Create(tc.Ctx(), orm.KV{"dt": dt})
		ormtest.AssertNoError(t, err)
		prep, err := orm.NewDateTimeField("dt").GetDBPrepValue(dt, tc.DB().Backend(), false)
		ormtest.AssertNoError(t, err)
		ph := tc.DB().Backend().Operations().Placeholder(1)
		var raw any
		err = tc.DB().QueryRowContext(tc.Ctx(), "SELECT dt FROM timezones_event WHERE dt = "+ph, prep).Scan(&raw)
		ormtest.AssertNoError(t, err)
		conv, err := orm.NewDateTimeField("dt").FromDBValue(raw, nil, tc.DB().Backend())
		ormtest.AssertNoError(t, err)
		assertNaiveSameWall(t, conv.(time.Time), dt)
	})

	suite.RunTestCase("LegacyDatabaseTests/test_filter_date_field_with_aware_datetime", func(t *testing.T, tc *ormtest.TestCase) {
		defer orm.OverrideTimezoneSettings(false, eat, nil)()
		day := types.NewDate(2011, 9, 1)
		_, err := AllDayEventObjects(tc.DB()).Create(tc.Ctx(), orm.KV{"day": day})
		ormtest.AssertNoError(t, err)
		// 2011-09-01 22:30:00 UTC is 2011-09-02 01:30:00 EAT, but USE_TZ=False extracts date without tz conversion (2011-09-01).
		dt := time.Date(2011, 9, 1, 22, 30, 0, 0, time.UTC)
		exists, err := AllDayEventObjects(tc.DB()).Filter(orm.KV{"day__gte": dt}).Exists(tc.Ctx())
		ormtest.AssertNoError(t, err)
		if !exists {
			t.Fatalf("expected day__gte with aware datetime under USE_TZ=false to match")
		}
	})

	// =========================================================================
	// NewDatabaseTests (USE_TZ=true, TIME_ZONE="Africa/Nairobi") — 29 tests
	// =========================================================================

	suite.RunTestCase("NewDatabaseTests/test_aware_time_unsupported", func(t *testing.T, tc *ormtest.TestCase) {
		if tc.DB().Features().SupportsTimezones() {
			t.Skip("backend supports supports_timezones")
		}
		defer orm.OverrideTimezoneSettings(true, eat, nil)()
		tm := time.Date(2000, 1, 1, 13, 20, 30, 0, eat)
		_, err := orm.NewTimeField("time").GetDBPrepValue(tm, tc.DB().Backend(), false)
		if err == nil || !strings.Contains(err.Error(), "does not support timezone-aware times") {
			t.Fatalf("expected unsupported aware time error, got %v", err)
		}
	})

	suite.RunTestCase("NewDatabaseTests/test_naive_datetime", func(t *testing.T, tc *ormtest.TestCase) {
		defer orm.OverrideTimezoneSettings(true, eat, nil)()
		dt := types.NewNaiveDateTime(2011, 9, 1, 13, 20, 30, 0)
		_, err := EventObjects(tc.DB()).Create(tc.Ctx(), orm.KV{"dt": dt})
		ormtest.AssertNoError(t, err)
		ev, err := EventObjects(tc.DB()).Get(tc.Ctx())
		ormtest.AssertNoError(t, err)
		assertTimeEqualInstant(t, ev.Dt, time.Date(2011, 9, 1, 13, 20, 30, 0, eat))
	})

	suite.RunTestCase("NewDatabaseTests/test_datetime_from_date", func(t *testing.T, tc *ormtest.TestCase) {
		defer orm.OverrideTimezoneSettings(true, eat, nil)()
		d := types.NewDate(2011, 9, 1)
		prepped, err := orm.NewDateTimeField("dt").GetPrepValue(d)
		ormtest.AssertNoError(t, err)
		_, err = EventObjects(tc.DB()).Create(tc.Ctx(), orm.KV{"dt": prepped})
		ormtest.AssertNoError(t, err)
		ev, err := EventObjects(tc.DB()).Get(tc.Ctx())
		ormtest.AssertNoError(t, err)
		assertTimeEqualInstant(t, ev.Dt, time.Date(2011, 9, 1, 0, 0, 0, 0, eat))
	})

	suite.RunTestCase("NewDatabaseTests/test_filter_unbound_datetime_with_naive_date", func(t *testing.T, tc *ormtest.TestCase) {
		defer orm.OverrideTimezoneSettings(true, eat, nil)()
		d := types.NewDate(2011, 9, 1)
		_, err := EventObjects(tc.DB()).Annotate(map[string]orm.Expression{"unbound_datetime": orm.Now()}).Filter(orm.KV{"unbound_datetime": d}).Fetch(tc.Ctx())
		ormtest.AssertNoError(t, err)
	})

	suite.RunTestCase("NewDatabaseTests/test_naive_datetime_with_microsecond", func(t *testing.T, tc *ormtest.TestCase) {
		defer orm.OverrideTimezoneSettings(true, eat, nil)()
		dt := types.NewNaiveDateTime(2011, 9, 1, 13, 20, 30, 405060)
		_, err := EventObjects(tc.DB()).Create(tc.Ctx(), orm.KV{"dt": dt})
		ormtest.AssertNoError(t, err)
		ev, err := EventObjects(tc.DB()).Get(tc.Ctx())
		ormtest.AssertNoError(t, err)
		assertTimeEqualInstant(t, ev.Dt, time.Date(2011, 9, 1, 13, 20, 30, 405060*1000, eat))
	})

	suite.RunTestCase("NewDatabaseTests/test_aware_datetime_in_local_timezone", func(t *testing.T, tc *ormtest.TestCase) {
		defer orm.OverrideTimezoneSettings(true, eat, nil)()
		dt := time.Date(2011, 9, 1, 13, 20, 30, 0, eat)
		_, err := EventObjects(tc.DB()).Create(tc.Ctx(), orm.KV{"dt": dt})
		ormtest.AssertNoError(t, err)
		ev, err := EventObjects(tc.DB()).Get(tc.Ctx())
		ormtest.AssertNoError(t, err)
		assertTimeEqualInstant(t, ev.Dt, dt)
	})

	suite.RunTestCase("NewDatabaseTests/test_aware_datetime_in_local_timezone_with_microsecond", func(t *testing.T, tc *ormtest.TestCase) {
		defer orm.OverrideTimezoneSettings(true, eat, nil)()
		dt := time.Date(2011, 9, 1, 13, 20, 30, 405060*1000, eat)
		_, err := EventObjects(tc.DB()).Create(tc.Ctx(), orm.KV{"dt": dt})
		ormtest.AssertNoError(t, err)
		ev, err := EventObjects(tc.DB()).Get(tc.Ctx())
		ormtest.AssertNoError(t, err)
		assertTimeEqualInstant(t, ev.Dt, dt)
	})

	suite.RunTestCase("NewDatabaseTests/test_aware_datetime_in_utc", func(t *testing.T, tc *ormtest.TestCase) {
		defer orm.OverrideTimezoneSettings(true, eat, nil)()
		dt := time.Date(2011, 9, 1, 10, 20, 30, 0, time.UTC)
		_, err := EventObjects(tc.DB()).Create(tc.Ctx(), orm.KV{"dt": dt})
		ormtest.AssertNoError(t, err)
		ev, err := EventObjects(tc.DB()).Get(tc.Ctx())
		ormtest.AssertNoError(t, err)
		assertTimeEqualInstant(t, ev.Dt, dt)
	})

	suite.RunTestCase("NewDatabaseTests/test_aware_datetime_in_other_timezone", func(t *testing.T, tc *ormtest.TestCase) {
		defer orm.OverrideTimezoneSettings(true, eat, nil)()
		dt := time.Date(2011, 9, 1, 17, 20, 30, 0, ict)
		_, err := EventObjects(tc.DB()).Create(tc.Ctx(), orm.KV{"dt": dt})
		ormtest.AssertNoError(t, err)
		ev, err := EventObjects(tc.DB()).Get(tc.Ctx())
		ormtest.AssertNoError(t, err)
		assertTimeEqualInstant(t, ev.Dt, dt)
	})

	suite.RunTestCase("NewDatabaseTests/test_auto_now_and_auto_now_add", func(t *testing.T, tc *ormtest.TestCase) {
		defer orm.OverrideTimezoneSettings(true, eat, nil)()
		now := time.Now().UTC()
		past := now.Add(-2 * time.Second)
		future := now.Add(2 * time.Second)
		_, err := TimestampObjects(tc.DB()).Create(tc.Ctx(), orm.KV{})
		ormtest.AssertNoError(t, err)
		ts, err := TimestampObjects(tc.DB()).Get(tc.Ctx())
		ormtest.AssertNoError(t, err)
		if !past.Before(ts.Created) || !past.Before(ts.Updated) || !future.After(ts.Created) || !future.After(ts.Updated) {
			t.Fatalf("timestamps out of range: created=%v updated=%v (now=%v)", ts.Created, ts.Updated, now)
		}
	})

	suite.RunTestCase("NewDatabaseTests/test_query_filter", func(t *testing.T, tc *ormtest.TestCase) {
		defer orm.OverrideTimezoneSettings(true, eat, nil)()
		dt1 := time.Date(2011, 9, 1, 12, 20, 30, 0, eat)
		dt2 := time.Date(2011, 9, 1, 14, 20, 30, 0, eat)
		_, err := EventObjects(tc.DB()).Create(tc.Ctx(), orm.KV{"dt": dt1})
		ormtest.AssertNoError(t, err)
		_, err = EventObjects(tc.DB()).Create(tc.Ctx(), orm.KV{"dt": dt2})
		ormtest.AssertNoError(t, err)

		c, err := EventObjects(tc.DB()).Filter(orm.KV{"dt__gte": dt1}).Count(tc.Ctx())
		ormtest.AssertNoError(t, err)
		assertEq(t, c, int64(2))
		c, err = EventObjects(tc.DB()).Filter(orm.KV{"dt__gt": dt1}).Count(tc.Ctx())
		ormtest.AssertNoError(t, err)
		assertEq(t, c, int64(1))
		c, err = EventObjects(tc.DB()).Filter(orm.KV{"dt__gte": dt2}).Count(tc.Ctx())
		ormtest.AssertNoError(t, err)
		assertEq(t, c, int64(1))
		c, err = EventObjects(tc.DB()).Filter(orm.KV{"dt__gt": dt2}).Count(tc.Ctx())
		ormtest.AssertNoError(t, err)
		assertEq(t, c, int64(0))
	})

	suite.RunTestCase("NewDatabaseTests/test_query_filter_with_timezones", func(t *testing.T, tc *ormtest.TestCase) {
		defer orm.OverrideTimezoneSettings(true, eat, nil)()
		paris := mustLoc(t, "Europe/Paris")
		dt := time.Date(2011, 9, 1, 12, 20, 30, 0, paris)
		_, err := EventObjects(tc.DB()).Create(tc.Ctx(), orm.KV{"dt": dt})
		ormtest.AssertNoError(t, err)
		next := dt.Add(3 * time.Second)
		prev := dt.Add(-3 * time.Second)

		for _, ch := range []struct {
			kv   orm.KV
			want int64
		}{
			{orm.KV{"dt__exact": dt}, 1},
			{orm.KV{"dt__exact": next}, 0},
			{orm.KV{"dt__in": []time.Time{prev, next}}, 0},
			{orm.KV{"dt__in": []time.Time{prev, dt, next}}, 1},
			{orm.KV{"dt__range": []time.Time{prev, next}}, 1},
		} {
			c, err := EventObjects(tc.DB()).Filter(ch.kv).Count(tc.Ctx())
			ormtest.AssertNoError(t, err)
			if c != ch.want {
				t.Fatalf("filter %v = %d, want %d", ch.kv, c, ch.want)
			}
		}
	})

	suite.RunTestCase("NewDatabaseTests/test_query_convert_timezones", func(t *testing.T, tc *ormtest.TestCase) {
		// 1. Connection timezone == current timezone (Africa/Nairobi)
		restore1 := orm.OverrideTimezoneSettings(true, eat, eat)
		evDT := time.Date(2016, 1, 2, 23, 10, 11, 123*1000, eat)
		ev, err := EventObjects(tc.DB()).Create(tc.Ctx(), orm.KV{"dt": evDT})
		ormtest.AssertNoError(t, err)
		got, err := EventObjects(tc.DB()).Filter(orm.KV{"dt__date": types.NewDate(2016, 1, 2)}).First(tc.Ctx())
		ormtest.AssertNoError(t, err)
		if got == nil || got.ID != ev.ID {
			t.Fatalf("got %v, want ID=%d", got, ev.ID)
		}
		restore1()

		// 2. Connection timezone != current timezone (Asia/Bangkok vs Africa/Nairobi)
		if tc.DB().Features().SupportsTimezones() {
			_, err = tc.DB().ExecContext(tc.Ctx(), "SET LOCAL TIME ZONE 'Asia/Bangkok'")
			ormtest.AssertNoError(t, err)
			defer func() { _, _ = tc.DB().ExecContext(tc.Ctx(), "SET LOCAL TIME ZONE 'UTC'") }()
		}
		restore2 := orm.OverrideTimezoneSettings(true, eat, ict)
		defer restore2()
		evDT2 := time.Date(2016, 1, 2, 3, 10, 11, 0, ict) // 2016-01-01 23:10:11 EAT
		ev2, err := EventObjects(tc.DB()).Create(tc.Ctx(), orm.KV{"dt": evDT2})
		ormtest.AssertNoError(t, err)
		got2, err := EventObjects(tc.DB()).Filter(orm.KV{"dt__date": types.NewDate(2016, 1, 1)}).First(tc.Ctx())
		ormtest.AssertNoError(t, err)
		if got2 == nil || got2.ID != ev2.ID {
			t.Fatalf("got %v, want ID=%d", got2, ev2.ID)
		}
	})

	suite.RunTestCase("NewDatabaseTests/test_query_filter_with_naive_datetime", func(t *testing.T, tc *ormtest.TestCase) {
		defer orm.OverrideTimezoneSettings(true, eat, nil)()
		dt := time.Date(2011, 9, 1, 12, 20, 30, 0, eat)
		_, err := EventObjects(tc.DB()).Create(tc.Ctx(), orm.KV{"dt": dt})
		ormtest.AssertNoError(t, err)
		naiveDT := types.NewNaiveDateTime(2011, 9, 1, 12, 20, 30, 0)

		c, err := EventObjects(tc.DB()).Filter(orm.KV{"dt__exact": naiveDT}).Count(tc.Ctx())
		ormtest.AssertNoError(t, err)
		assertEq(t, c, int64(1))
		c, err = EventObjects(tc.DB()).Filter(orm.KV{"dt__lte": naiveDT}).Count(tc.Ctx())
		ormtest.AssertNoError(t, err)
		assertEq(t, c, int64(1))
		c, err = EventObjects(tc.DB()).Filter(orm.KV{"dt__gt": naiveDT}).Count(tc.Ctx())
		ormtest.AssertNoError(t, err)
		assertEq(t, c, int64(0))
	})

	suite.RunTestCase("NewDatabaseTests/test_query_datetime_lookups", func(t *testing.T, tc *ormtest.TestCase) {
		defer orm.OverrideTimezoneSettings(true, eat, nil)()
		_, err := EventObjects(tc.DB()).Create(tc.Ctx(), orm.KV{"dt": time.Date(2011, 1, 1, 1, 30, 0, 0, eat)})
		ormtest.AssertNoError(t, err)
		_, err = EventObjects(tc.DB()).Create(tc.Ctx(), orm.KV{"dt": time.Date(2011, 1, 1, 4, 30, 0, 0, eat)})
		ormtest.AssertNoError(t, err)

		for _, ch := range []struct {
			kv   orm.KV
			want int64
		}{
			{orm.KV{"dt__year": 2011}, 2},
			{orm.KV{"dt__month": 1}, 2},
			{orm.KV{"dt__day": 1}, 2},
			{orm.KV{"dt__week_day": 7}, 2},
			{orm.KV{"dt__iso_week_day": 6}, 2},
			{orm.KV{"dt__hour": 1}, 1},
			{orm.KV{"dt__minute": 30}, 2},
			{orm.KV{"dt__second": 0}, 2},
		} {
			c, err := EventObjects(tc.DB()).Filter(ch.kv).Count(tc.Ctx())
			ormtest.AssertNoError(t, err)
			if c != ch.want {
				t.Fatalf("filter %v = %d, want %d", ch.kv, c, ch.want)
			}
		}
	})

	suite.RunTestCase("NewDatabaseTests/test_query_datetime_lookups_in_other_timezone", func(t *testing.T, tc *ormtest.TestCase) {
		defer orm.OverrideTimezoneSettings(true, eat, nil)()
		_, err := EventObjects(tc.DB()).Create(tc.Ctx(), orm.KV{"dt": time.Date(2011, 1, 1, 1, 30, 0, 0, eat)})
		ormtest.AssertNoError(t, err)
		_, err = EventObjects(tc.DB()).Create(tc.Ctx(), orm.KV{"dt": time.Date(2011, 1, 1, 4, 30, 0, 0, eat)})
		ormtest.AssertNoError(t, err)

		restoreUTC := orm.OverrideTimezoneSettings(true, time.UTC, nil)
		defer restoreUTC()
		for _, ch := range []struct {
			kv   orm.KV
			want int64
		}{
			{orm.KV{"dt__year": 2011}, 1},
			{orm.KV{"dt__month": 1}, 1},
			{orm.KV{"dt__day": 1}, 1},
			{orm.KV{"dt__week_day": 7}, 1},
			{orm.KV{"dt__iso_week_day": 6}, 1},
			{orm.KV{"dt__hour": 22}, 1},
			{orm.KV{"dt__minute": 30}, 2},
			{orm.KV{"dt__second": 0}, 2},
		} {
			c, err := EventObjects(tc.DB()).Filter(ch.kv).Count(tc.Ctx())
			ormtest.AssertNoError(t, err)
			if c != ch.want {
				t.Fatalf("UTC filter %v = %d, want %d", ch.kv, c, ch.want)
			}
		}
	})

	suite.RunTestCase("NewDatabaseTests/test_query_aggregation", func(t *testing.T, tc *ormtest.TestCase) {
		defer orm.OverrideTimezoneSettings(true, eat, nil)()
		_, err := EventObjects(tc.DB()).Create(tc.Ctx(), orm.KV{"dt": time.Date(2011, 9, 1, 23, 20, 20, 0, eat)})
		ormtest.AssertNoError(t, err)
		_, err = EventObjects(tc.DB()).Create(tc.Ctx(), orm.KV{"dt": time.Date(2011, 9, 1, 13, 20, 30, 0, eat)})
		ormtest.AssertNoError(t, err)
		_, err = EventObjects(tc.DB()).Create(tc.Ctx(), orm.KV{"dt": time.Date(2011, 9, 1, 3, 20, 40, 0, eat)})
		ormtest.AssertNoError(t, err)

		res, err := EventObjects(tc.DB()).Aggregate(tc.Ctx(), map[string]orm.Expression{
			"dt__min": orm.Min("dt"),
			"dt__max": orm.Max("dt"),
		})
		ormtest.AssertNoError(t, err)
		minT, err := orm.NewDateTimeField("dt").FromDBValue(res["dt__min"], nil, tc.DB().Backend())
		ormtest.AssertNoError(t, err)
		maxT, err := orm.NewDateTimeField("dt").FromDBValue(res["dt__max"], nil, tc.DB().Backend())
		ormtest.AssertNoError(t, err)
		assertTimeEqualInstant(t, minT.(time.Time), time.Date(2011, 9, 1, 3, 20, 40, 0, eat))
		assertTimeEqualInstant(t, maxT.(time.Time), time.Date(2011, 9, 1, 23, 20, 20, 0, eat))
	})

	suite.RunTestCase("NewDatabaseTests/test_query_annotation", func(t *testing.T, tc *ormtest.TestCase) {
		defer orm.OverrideTimezoneSettings(true, eat, nil)()
		morning, err := SessionObjects(tc.DB()).Create(tc.Ctx(), orm.KV{"name": "morning"})
		ormtest.AssertNoError(t, err)
		afternoon, err := SessionObjects(tc.DB()).Create(tc.Ctx(), orm.KV{"name": "afternoon"})
		ormtest.AssertNoError(t, err)
		_, err = SessionEventObjects(tc.DB()).Create(tc.Ctx(), orm.KV{"dt": time.Date(2011, 9, 1, 23, 20, 20, 0, eat), "session": afternoon.ID})
		ormtest.AssertNoError(t, err)
		_, err = SessionEventObjects(tc.DB()).Create(tc.Ctx(), orm.KV{"dt": time.Date(2011, 9, 1, 13, 20, 30, 0, eat), "session": afternoon.ID})
		ormtest.AssertNoError(t, err)
		_, err = SessionEventObjects(tc.DB()).Create(tc.Ctx(), orm.KV{"dt": time.Date(2011, 9, 1, 3, 20, 40, 0, eat), "session": morning.ID})
		ormtest.AssertNoError(t, err)

		morningMin := time.Date(2011, 9, 1, 3, 20, 40, 0, eat)
		afternoonMin := time.Date(2011, 9, 1, 13, 20, 30, 0, eat)

		rows, err := SessionObjects(tc.DB()).Annotate(map[string]orm.Expression{"dt": orm.Min("events__dt")}).OrderBy("dt").Fetch(tc.Ctx())
		ormtest.AssertNoError(t, err)
		assertEq(t, len(rows), 2)
		v0, _ := rows[0].State().GetAnnotation("dt")
		v1, _ := rows[1].State().GetAnnotation("dt")
		dt0, _ := orm.NewDateTimeField("dt").FromDBValue(v0, nil, tc.DB().Backend())
		dt1, _ := orm.NewDateTimeField("dt").FromDBValue(v1, nil, tc.DB().Backend())
		assertTimeEqualInstant(t, dt0.(time.Time), morningMin)
		assertTimeEqualInstant(t, dt1.(time.Time), afternoonMin)

		ltRows, err := SessionObjects(tc.DB()).Annotate(map[string]orm.Expression{"dt": orm.Min("events__dt")}).Filter(orm.KV{"dt__lt": afternoonMin}).Fetch(tc.Ctx())
		ormtest.AssertNoError(t, err)
		assertEq(t, len(ltRows), 1)
		assertEq(t, ltRows[0].ID, morning.ID)

		gteRows, err := SessionObjects(tc.DB()).Annotate(map[string]orm.Expression{"dt": orm.Min("events__dt")}).Filter(orm.KV{"dt__gte": afternoonMin}).Fetch(tc.Ctx())
		ormtest.AssertNoError(t, err)
		assertEq(t, len(gteRows), 1)
		assertEq(t, gteRows[0].ID, afternoon.ID)
	})

	suite.RunTestCase("NewDatabaseTests/test_query_datetimes", func(t *testing.T, tc *ormtest.TestCase) {
		defer orm.OverrideTimezoneSettings(true, eat, nil)()
		_, err := EventObjects(tc.DB()).Create(tc.Ctx(), orm.KV{"dt": time.Date(2011, 1, 1, 1, 30, 0, 0, eat)})
		ormtest.AssertNoError(t, err)
		_, err = EventObjects(tc.DB()).Create(tc.Ctx(), orm.KV{"dt": time.Date(2011, 1, 1, 4, 30, 0, 0, eat)})
		ormtest.AssertNoError(t, err)

		for _, ch := range []struct {
			kind string
			want []time.Time
		}{
			{"year", []time.Time{time.Date(2011, 1, 1, 0, 0, 0, 0, eat)}},
			{"month", []time.Time{time.Date(2011, 1, 1, 0, 0, 0, 0, eat)}},
			{"day", []time.Time{time.Date(2011, 1, 1, 0, 0, 0, 0, eat)}},
			{"hour", []time.Time{time.Date(2011, 1, 1, 1, 0, 0, 0, eat), time.Date(2011, 1, 1, 4, 0, 0, 0, eat)}},
			{"minute", []time.Time{time.Date(2011, 1, 1, 1, 30, 0, 0, eat), time.Date(2011, 1, 1, 4, 30, 0, 0, eat)}},
			{"second", []time.Time{time.Date(2011, 1, 1, 1, 30, 0, 0, eat), time.Date(2011, 1, 1, 4, 30, 0, 0, eat)}},
		} {
			got, err := EventObjects(tc.DB()).Datetimes(tc.Ctx(), "dt", ch.kind, "ASC", nil)
			ormtest.AssertNoError(t, err)
			if len(got) != len(ch.want) {
				t.Fatalf("datetimes(%q) len=%d, want %d (%v)", ch.kind, len(got), len(ch.want), got)
			}
			for i := range got {
				assertTimeEqualInstant(t, got[i], ch.want[i])
			}
		}
	})

	suite.RunTestCase("NewDatabaseTests/test_query_datetimes_in_other_timezone", func(t *testing.T, tc *ormtest.TestCase) {
		defer orm.OverrideTimezoneSettings(true, eat, nil)()
		_, err := EventObjects(tc.DB()).Create(tc.Ctx(), orm.KV{"dt": time.Date(2011, 1, 1, 1, 30, 0, 0, eat)})
		ormtest.AssertNoError(t, err)
		_, err = EventObjects(tc.DB()).Create(tc.Ctx(), orm.KV{"dt": time.Date(2011, 1, 1, 4, 30, 0, 0, eat)})
		ormtest.AssertNoError(t, err)

		restoreUTC := orm.OverrideTimezoneSettings(true, time.UTC, nil)
		defer restoreUTC()
		for _, ch := range []struct {
			kind string
			want []time.Time
		}{
			{"year", []time.Time{time.Date(2010, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2011, 1, 1, 0, 0, 0, 0, time.UTC)}},
			{"month", []time.Time{time.Date(2010, 12, 1, 0, 0, 0, 0, time.UTC), time.Date(2011, 1, 1, 0, 0, 0, 0, time.UTC)}},
			{"day", []time.Time{time.Date(2010, 12, 31, 0, 0, 0, 0, time.UTC), time.Date(2011, 1, 1, 0, 0, 0, 0, time.UTC)}},
			{"hour", []time.Time{time.Date(2010, 12, 31, 22, 0, 0, 0, time.UTC), time.Date(2011, 1, 1, 1, 0, 0, 0, time.UTC)}},
			{"minute", []time.Time{time.Date(2010, 12, 31, 22, 30, 0, 0, time.UTC), time.Date(2011, 1, 1, 1, 30, 0, 0, time.UTC)}},
			{"second", []time.Time{time.Date(2010, 12, 31, 22, 30, 0, 0, time.UTC), time.Date(2011, 1, 1, 1, 30, 0, 0, time.UTC)}},
		} {
			got, err := EventObjects(tc.DB()).Datetimes(tc.Ctx(), "dt", ch.kind, "ASC", nil)
			ormtest.AssertNoError(t, err)
			if len(got) != len(ch.want) {
				t.Fatalf("UTC datetimes(%q) len=%d, want %d (%v)", ch.kind, len(got), len(ch.want), got)
			}
			for i := range got {
				assertTimeEqualInstant(t, got[i], ch.want[i])
			}
		}
	})

	suite.RunTestCase("NewDatabaseTests/test_raw_sql", func(t *testing.T, tc *ormtest.TestCase) {
		defer orm.OverrideTimezoneSettings(true, eat, nil)()
		dt := time.Date(2011, 9, 1, 13, 20, 30, 0, eat)
		ev, err := EventObjects(tc.DB()).Create(tc.Ctx(), orm.KV{"dt": dt})
		ormtest.AssertNoError(t, err)
		ph := tc.DB().Backend().Operations().Placeholder(1)
		rows, err := EventObjects(tc.DB()).Raw("SELECT * FROM timezones_event WHERE dt = "+ph, dt).Fetch(tc.Ctx())
		ormtest.AssertNoError(t, err)
		assertEq(t, len(rows), 1)
		assertEq(t, rows[0].ID, ev.ID)
	})

	suite.RunTestCase("NewDatabaseTests/test_cursor_execute_accepts_aware_datetime", func(t *testing.T, tc *ormtest.TestCase) {
		if !tc.DB().Features().SupportsTimezones() {
			t.Skip("backend does not support supports_timezones")
		}
		defer orm.OverrideTimezoneSettings(true, eat, nil)()
		dt := time.Date(2011, 9, 1, 13, 20, 30, 0, eat)
		ph := tc.DB().Backend().Operations().Placeholder(1)
		_, err := tc.DB().ExecContext(tc.Ctx(), "INSERT INTO timezones_event (dt) VALUES ("+ph+")", dt)
		ormtest.AssertNoError(t, err)
		ev, err := EventObjects(tc.DB()).Get(tc.Ctx())
		ormtest.AssertNoError(t, err)
		assertTimeEqualInstant(t, ev.Dt, dt)
	})

	suite.RunTestCase("NewDatabaseTests/test_cursor_execute_accepts_naive_datetime", func(t *testing.T, tc *ormtest.TestCase) {
		if tc.DB().Features().SupportsTimezones() {
			t.Skip("backend supports supports_timezones")
		}
		defer orm.OverrideTimezoneSettings(true, eat, nil)()
		dt := time.Date(2011, 9, 1, 13, 20, 30, 0, eat)
		prep, err := orm.NewDateTimeField("dt").GetDBPrepValue(dt.UTC(), tc.DB().Backend(), false)
		ormtest.AssertNoError(t, err)
		ph := tc.DB().Backend().Operations().Placeholder(1)
		_, err = tc.DB().ExecContext(tc.Ctx(), "INSERT INTO timezones_event (dt) VALUES ("+ph+")", prep)
		ormtest.AssertNoError(t, err)
		ev, err := EventObjects(tc.DB()).Get(tc.Ctx())
		ormtest.AssertNoError(t, err)
		assertTimeEqualInstant(t, ev.Dt, dt)
	})

	suite.RunTestCase("NewDatabaseTests/test_cursor_execute_returns_aware_datetime", func(t *testing.T, tc *ormtest.TestCase) {
		if !tc.DB().Features().SupportsTimezones() {
			t.Skip("backend does not support supports_timezones")
		}
		defer orm.OverrideTimezoneSettings(true, eat, nil)()
		dt := time.Date(2011, 9, 1, 13, 20, 30, 0, eat)
		_, err := EventObjects(tc.DB()).Create(tc.Ctx(), orm.KV{"dt": dt})
		ormtest.AssertNoError(t, err)
		ph := tc.DB().Backend().Operations().Placeholder(1)
		var got time.Time
		err = tc.DB().QueryRowContext(tc.Ctx(), "SELECT dt FROM timezones_event WHERE dt = "+ph, dt).Scan(&got)
		ormtest.AssertNoError(t, err)
		assertTimeEqualInstant(t, got, dt)
	})

	suite.RunTestCase("NewDatabaseTests/test_cursor_execute_returns_naive_datetime", func(t *testing.T, tc *ormtest.TestCase) {
		if tc.DB().Features().SupportsTimezones() {
			t.Skip("backend supports supports_timezones")
		}
		defer orm.OverrideTimezoneSettings(true, eat, nil)()
		dt := time.Date(2011, 9, 1, 13, 20, 30, 0, eat)
		_, err := EventObjects(tc.DB()).Create(tc.Ctx(), orm.KV{"dt": dt})
		ormtest.AssertNoError(t, err)
		prep, err := orm.NewDateTimeField("dt").GetDBPrepValue(dt.UTC(), tc.DB().Backend(), false)
		ormtest.AssertNoError(t, err)
		ph := tc.DB().Backend().Operations().Placeholder(1)
		var gotAny any
		err = tc.DB().QueryRowContext(tc.Ctx(), "SELECT dt FROM timezones_event WHERE dt = "+ph, prep).Scan(&gotAny)
		ormtest.AssertNoError(t, err)
		switch v := gotAny.(type) {
		case time.Time:
			assertTimeEqualInstant(t, v, time.Date(2011, 9, 1, 10, 20, 30, 0, time.UTC))
		case string:
			assertEq(t, v, "2011-09-01 10:20:30")
		default:
			t.Fatalf("unexpected scanned type %T (%v)", gotAny, gotAny)
		}
	})

	suite.RunTestCase("NewDatabaseTests/test_cursor_explicit_time_zone", func(t *testing.T, tc *ormtest.TestCase) {
		if !tc.DB().Features().SupportsTimezones() {
			t.Skip("backend does not support supports_timezones")
		}
		_, err := tc.DB().ExecContext(tc.Ctx(), "SET LOCAL TIME ZONE 'Europe/Paris'")
		ormtest.AssertNoError(t, err)
		defer func() { _, _ = tc.DB().ExecContext(tc.Ctx(), "SET LOCAL TIME ZONE 'UTC'") }()
		var tzName string
		err = tc.DB().QueryRowContext(tc.Ctx(), "SHOW TIME ZONE").Scan(&tzName)
		ormtest.AssertNoError(t, err)
		assertEq(t, tzName, "Europe/Paris")
	})

	suite.RunTestCase("NewDatabaseTests/test_filter_date_field_with_aware_datetime", func(t *testing.T, tc *ormtest.TestCase) {
		defer orm.OverrideTimezoneSettings(true, eat, nil)()
		day := types.NewDate(2011, 9, 1)
		_, err := AllDayEventObjects(tc.DB()).Create(tc.Ctx(), orm.KV{"day": day})
		ormtest.AssertNoError(t, err)
		// 2011-09-01 22:30:00 UTC is 2011-09-02 01:30:00 EAT, so day__gte converts to 2011-09-02 -> False!
		dt := time.Date(2011, 9, 1, 22, 30, 0, 0, time.UTC)
		exists, err := AllDayEventObjects(tc.DB()).Filter(orm.KV{"day__gte": dt}).Exists(tc.Ctx())
		ormtest.AssertNoError(t, err)
		if exists {
			t.Fatalf("expected day__gte with aware datetime under USE_TZ=true (EAT) to return false")
		}
	})

	suite.RunTestCase("NewDatabaseTests/test_null_datetime", func(t *testing.T, tc *ormtest.TestCase) {
		defer orm.OverrideTimezoneSettings(true, eat, nil)()
		me, err := MaybeEventObjects(tc.DB()).Create(tc.Ctx(), orm.KV{})
		ormtest.AssertNoError(t, err)
		if me.Dt.Valid {
			t.Fatalf("expected null datetime, got %v", me.Dt)
		}
	})

	suite.RunTestCase("NewDatabaseTests/test_update_with_timedelta", func(t *testing.T, tc *ormtest.TestCase) {
		defer orm.OverrideTimezoneSettings(true, eat, nil)()
		initial := time.Now().UTC().Truncate(time.Second)
		ev, err := EventObjects(tc.DB()).Create(tc.Ctx(), orm.KV{"dt": initial})
		ormtest.AssertNoError(t, err)
		_, err = EventObjects(tc.DB()).Update(tc.Ctx(), orm.KV{"dt": orm.F("dt").Add(types.Duration(2 * time.Hour))})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, ev.RefreshFromDB(tc.Ctx(), tc.DB()))
		assertTimeEqualInstant(t, ev.Dt, initial.Add(2*time.Hour))
	})

	// =========================================================================
	// ForcedTimeZoneDatabaseTests (USE_TZ=true, !supports_timezones) — 2 tests
	// =========================================================================

	suite.RunTestCase("ForcedTimeZoneDatabaseTests/test_read_datetime", func(t *testing.T, tc *ormtest.TestCase) {
		if tc.DB().Features().SupportsTimezones() {
			t.Skip("Database has feature(s) supports_timezones")
		}
		restore1 := orm.OverrideTimezoneSettings(true, eat, nil)
		fakeDT := time.Date(2011, 9, 1, 17, 20, 30, 0, time.UTC)
		_, err := EventObjects(tc.DB()).Create(tc.Ctx(), orm.KV{"dt": fakeDT})
		ormtest.AssertNoError(t, err)
		restore1()

		defer orm.OverrideTimezoneSettings(true, eat, ict)()
		ev, err := EventObjects(tc.DB()).Get(tc.Ctx())
		ormtest.AssertNoError(t, err)
		assertTimeEqualInstant(t, ev.Dt, time.Date(2011, 9, 1, 10, 20, 30, 0, time.UTC))
	})

	suite.RunTestCase("ForcedTimeZoneDatabaseTests/test_write_datetime", func(t *testing.T, tc *ormtest.TestCase) {
		if tc.DB().Features().SupportsTimezones() {
			t.Skip("Database has feature(s) supports_timezones")
		}
		restore1 := orm.OverrideTimezoneSettings(true, eat, ict)
		dt := time.Date(2011, 9, 1, 10, 20, 30, 0, time.UTC)
		_, err := EventObjects(tc.DB()).Create(tc.Ctx(), orm.KV{"dt": dt})
		ormtest.AssertNoError(t, err)
		restore1()

		defer orm.OverrideTimezoneSettings(true, eat, nil)()
		ev, err := EventObjects(tc.DB()).Get(tc.Ctx())
		ormtest.AssertNoError(t, err)
		assertTimeEqualInstant(t, ev.Dt, time.Date(2011, 9, 1, 17, 20, 30, 0, time.UTC))
	})

	// =========================================================================
	// SerializationTests (TIME_ZONE="Africa/Nairobi") — 6 tests
	// =========================================================================

	runSerializationCheck := func(t *testing.T, dt time.Time, wantJSON, wantXML string, expectMSRound bool) {
		t.Helper()
		ev := NewEvent()
		ev.Dt = dt

		jsonOut, err := orm.Serialize("json", []orm.Model{ev})
		ormtest.AssertNoError(t, err)
		if !strings.Contains(jsonOut, fmt.Sprintf(`"fields": {"dt": %q}`, wantJSON)) {
			t.Fatalf("JSON %s missing %q", jsonOut, wantJSON)
		}
		deserJSON, err := orm.Deserialize("json", []byte(jsonOut))
		ormtest.AssertNoError(t, err)
		if len(deserJSON) != 1 {
			t.Fatalf("deserialized %d objects", len(deserJSON))
		}
		gotJSONDT := deserJSON[0].Object.(*Event).Dt
		wantJSONDT := dt
		if expectMSRound {
			wantJSONDT = dt.Truncate(time.Millisecond)
		}
		if types.IsNaiveDateTime(dt) {
			assertNaiveSameWall(t, gotJSONDT, wantJSONDT)
		} else {
			assertTimeEqualInstant(t, gotJSONDT, wantJSONDT)
		}

		xmlOut, err := orm.Serialize("xml", []orm.Model{ev})
		ormtest.AssertNoError(t, err)
		if !strings.Contains(xmlOut, fmt.Sprintf(`>%s</field>`, wantXML)) {
			t.Fatalf("XML %s missing %q", xmlOut, wantXML)
		}
		deserXML, err := orm.Deserialize("xml", []byte(xmlOut))
		ormtest.AssertNoError(t, err)
		gotXMLDT := deserXML[0].Object.(*Event).Dt
		if types.IsNaiveDateTime(dt) {
			assertNaiveSameWall(t, gotXMLDT, dt)
		} else {
			assertTimeEqualInstant(t, gotXMLDT, dt)
		}
	}

	suite.RunTestCase("SerializationTests/test_naive_datetime", func(t *testing.T, tc *ormtest.TestCase) {
		dt := types.NewNaiveDateTime(2011, 9, 1, 13, 20, 30, 0)
		runSerializationCheck(t, dt, "2011-09-01T13:20:30", "2011-09-01T13:20:30", false)
	})

	suite.RunTestCase("SerializationTests/test_naive_datetime_with_microsecond", func(t *testing.T, tc *ormtest.TestCase) {
		dt := types.NewNaiveDateTime(2011, 9, 1, 13, 20, 30, 405060)
		runSerializationCheck(t, dt, "2011-09-01T13:20:30.405", "2011-09-01T13:20:30.405060", true)
	})

	suite.RunTestCase("SerializationTests/test_aware_datetime_with_microsecond", func(t *testing.T, tc *ormtest.TestCase) {
		ictFixed := time.FixedZone("ICT", 7*3600)
		dt := time.Date(2011, 9, 1, 17, 20, 30, 405060*1000, ictFixed)
		runSerializationCheck(t, dt, "2011-09-01T17:20:30.405+07:00", "2011-09-01T17:20:30.405060+07:00", true)
	})

	suite.RunTestCase("SerializationTests/test_aware_datetime_in_utc", func(t *testing.T, tc *ormtest.TestCase) {
		dt := time.Date(2011, 9, 1, 10, 20, 30, 0, time.UTC)
		runSerializationCheck(t, dt, "2011-09-01T10:20:30Z", "2011-09-01T10:20:30+00:00", false)
	})

	suite.RunTestCase("SerializationTests/test_aware_datetime_in_local_timezone", func(t *testing.T, tc *ormtest.TestCase) {
		eatFixed := time.FixedZone("EAT", 3*3600)
		dt := time.Date(2011, 9, 1, 13, 20, 30, 0, eatFixed)
		runSerializationCheck(t, dt, "2011-09-01T13:20:30+03:00", "2011-09-01T13:20:30+03:00", false)
	})

	suite.RunTestCase("SerializationTests/test_aware_datetime_in_other_timezone", func(t *testing.T, tc *ormtest.TestCase) {
		ictFixed := time.FixedZone("ICT", 7*3600)
		dt := time.Date(2011, 9, 1, 17, 20, 30, 0, ictFixed)
		runSerializationCheck(t, dt, "2011-09-01T17:20:30+07:00", "2011-09-01T17:20:30+07:00", false)
	})

	// =========================================================================
	// TemplateTests (13), LegacyFormsTests (5), NewFormsTests (8), AdminTests (6)
	// =========================================================================
	skipWebTests := func(className string, methods []string) {
		for _, m := range methods {
			suite.RunTestCase(className+"/"+m, func(t *testing.T, tc *ormtest.TestCase) {
				t.Skip("Django template/forms/admin web layer test; outside Go ORM scope")
			})
		}
	}

	skipWebTests("TemplateTests", []string{
		"test_localtime_templatetag_and_filters",
		"test_localtime_filters_with_iana",
		"test_localtime_templatetag_invalid_argument",
		"test_localtime_filters_do_not_raise_exceptions",
		"test_timezone_templatetag",
		"test_timezone_templatetag_with_iana",
		"test_get_current_timezone_templatetag",
		"test_get_current_timezone_templatetag_with_iana",
		"test_get_current_timezone_templatetag_invalid_argument",
		"test_tz_template_context_processor",
		"test_date_and_time_template_filters",
		"test_date_and_time_template_filters_honor_localtime",
		"test_now_template_tag_uses_current_time_zone",
	})

	skipWebTests("LegacyFormsTests", []string{
		"test_form",
		"test_form_with_non_existent_time",
		"test_form_with_ambiguous_time",
		"test_split_form",
		"test_model_form",
	})

	skipWebTests("NewFormsTests", []string{
		"test_form",
		"test_form_with_other_timezone",
		"test_form_with_non_existent_time",
		"test_form_with_ambiguous_time",
		"test_split_form",
		"test_localized_form",
		"test_model_form",
		"test_localized_model_form",
	})

	skipWebTests("AdminTests", []string{
		"test_changelist",
		"test_changelist_in_other_timezone",
		"test_change_editable",
		"test_change_editable_in_other_timezone",
		"test_change_readonly",
		"test_change_readonly_in_other_timezone",
	})
}

var _ = (*conn.DB)(nil)
