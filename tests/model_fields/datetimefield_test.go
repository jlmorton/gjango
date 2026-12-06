package model_fields

import (
	"context"
	"testing"
	"time"

	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/types"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

func TestModelFieldsDateTime(t *testing.T) {
	suite := newModelFieldsSuite(t)
	tc := suite.TestCase(t)

	t.Run("DateTimeFieldTests/test_datetimefield_to_python_microseconds", func(t *testing.T) {
		f := orm.NewDateTimeField("dt")
		v1, err := orm.CleanField(f, "2001-01-02 03:04:05.000006", nil)
		ormtest.AssertNoError(t, err)
		want1 := time.Date(2001, 1, 2, 3, 4, 5, 6000, time.UTC)
		if !v1.(time.Time).Equal(want1) {
			t.Fatalf("got %v, want %v", v1, want1)
		}
		v2, err := orm.CleanField(f, "2001-01-02 03:04:05.999999", nil)
		ormtest.AssertNoError(t, err)
		want2 := time.Date(2001, 1, 2, 3, 4, 5, 999999000, time.UTC)
		if !v2.(time.Time).Equal(want2) {
			t.Fatalf("got %v, want %v", v2, want2)
		}
	})

	t.Run("DateTimeFieldTests/test_timefield_to_python_microseconds", func(t *testing.T) {
		f := orm.NewTimeField("t")
		v1, err := orm.CleanField(f, "01:02:03.000004", nil)
		ormtest.AssertNoError(t, err)
		want1 := types.NewTime(1, 2, 3, 4)
		if v1.(types.Time) != want1 {
			t.Fatalf("got %+v, want %+v", v1, want1)
		}
		v2, err := orm.CleanField(f, "01:02:03.999999", nil)
		ormtest.AssertNoError(t, err)
		want2 := types.NewTime(1, 2, 3, 999999)
		if v2.(types.Time) != want2 {
			t.Fatalf("got %+v, want %+v", v2, want2)
		}
	})

	tc.RunCtx("DateTimeFieldTests/test_datetimes_save_completely", func(t *testing.T, ctx context.Context, db *conn.DB) {
		dat := types.NewDate(2014, 3, 12)
		datetim := time.Date(2014, 3, 12, 21, 22, 23, 240000000, time.UTC)
		tim := types.NewTime(21, 22, 23, 240000)
		_, err := DateTimeModelObjects(db).Create(ctx, map[string]any{"d": dat, "dt": datetim, "t": tim})
		ormtest.AssertNoError(t, err)
		obj, err := DateTimeModelObjects(db).First(ctx)
		ormtest.AssertNoError(t, err)
		if obj == nil {
			t.Fatal("expected row")
		}
		if obj.D != dat {
			t.Fatalf("D = %+v, want %+v", obj.D, dat)
		}
		if !obj.Dt.UTC().Equal(datetim) {
			t.Fatalf("Dt = %v, want %v", obj.Dt.UTC(), datetim)
		}
		if obj.T != tim {
			t.Fatalf("T = %+v, want %+v", obj.T, tim)
		}
	})

	tc.RunCtx("DateTimeFieldTests/test_lookup_date_without_use_tz", func(t *testing.T, ctx context.Context, db *conn.DB) {
		d := types.NewDate(2014, 3, 12)
		dt1 := time.Date(2014, 3, 12, 21, 22, 23, 240000000, time.UTC)
		dt2 := time.Date(2014, 3, 11, 21, 22, 23, 240000000, time.UTC)
		tim := types.NewTime(21, 22, 23, 240000)
		m, err := DateTimeModelObjects(db).Create(ctx, map[string]any{"d": d, "dt": dt1, "t": tim})
		ormtest.AssertNoError(t, err)
		_, err = DateTimeModelObjects(db).Create(ctx, map[string]any{"d": d, "dt": dt2, "t": tim})
		ormtest.AssertNoError(t, err)
		got, err := DateTimeModelObjects(db).Get(ctx, orm.KV{"dt__date": d})
		ormtest.AssertNoError(t, err)
		if got.ID != m.ID {
			t.Fatalf("got ID %d, want %d", got.ID, m.ID)
		}
	})

	tc.RunCtx("DateTimeFieldTests/test_lookup_date_with_use_tz", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsTimezones() {
			t.Skip("Database does not support timezones / zoneinfo database")
		}
		vanLoc, err := time.LoadLocation("America/Vancouver")
		ormtest.AssertNoError(t, err)
		d := types.NewDate(2014, 3, 12)
		dt1 := time.Date(2014, 3, 12, 10, 22, 23, 240000000, vanLoc)
		dt2 := time.Date(2014, 3, 12, 21, 22, 23, 240000000, vanLoc)
		tim := types.NewTime(21, 22, 23, 240000)
		m1, err := DateTimeModelObjects(db).Create(ctx, map[string]any{"d": d, "dt": dt1, "t": tim})
		ormtest.AssertNoError(t, err)
		m2, err := DateTimeModelObjects(db).Create(ctx, map[string]any{"d": d, "dt": dt2, "t": tim})
		ormtest.AssertNoError(t, err)

		rowsUTC, err := DateTimeModelObjects(db).Filter(orm.KV{"dt__date": d}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(rowsUTC) != 1 || rowsUTC[0].ID != m1.ID {
			t.Fatalf("UTC dt__date expected [%d], got %+v", m1.ID, rowsUTC)
		}
		_ = m2
		// In Vancouver session TZ, both rows match 2014-03-12.
		_, err = db.ExecContext(ctx, "SET LOCAL TIME ZONE 'America/Vancouver'")
		ormtest.AssertNoError(t, err)
		rowsVan, err := DateTimeModelObjects(db).Filter(orm.KV{"dt__date": d}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(rowsVan) != 2 {
			t.Fatalf("Vancouver dt__date expected 2 rows, got %d", len(rowsVan))
		}
		_, err = db.ExecContext(ctx, "SET LOCAL TIME ZONE 'UTC'")
		ormtest.AssertNoError(t, err)
	})

	t.Run("ValidationTest/test_datefield_cleans_date", func(t *testing.T) {
		f := orm.NewDateField("d")
		got, err := orm.CleanField(f, "2008-10-10", nil)
		ormtest.AssertNoError(t, err)
		want := types.NewDate(2008, 10, 10)
		if got.(types.Date) != want {
			t.Fatalf("got %+v, want %+v", got, want)
		}
	})
}
