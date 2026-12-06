package datatypes

import (
	"context"
	"testing"
	"time"

	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/types"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

// TestDataTypes ports Django's datatypes.tests suite (7 tests).
func TestDataTypes(t *testing.T) {
	suite := ormtest.NewSuite(t, ormtest.Config{Registry: orm.DefaultRegistry})
	tc := suite.TestCase(t)

	tc.RunCtx("DataTypesTestCase/test_boolean_type", func(t *testing.T, ctx context.Context, db *conn.DB) {
		d := NewDonut()
		d.Name = "Apple Fritter"
		if d.IsFrosted {
			t.Fatal("expected d.IsFrosted to be false")
		}
		if d.HasSprinkles.Valid {
			t.Fatalf("expected d.HasSprinkles to be None, got %v", d.HasSprinkles)
		}
		d.HasSprinkles = types.Some(true)
		if !d.HasSprinkles.Valid || !d.HasSprinkles.V {
			t.Fatalf("expected d.HasSprinkles to be true, got %v", d.HasSprinkles)
		}
		ormtest.AssertNoError(t, d.Save(ctx, db))

		d2, err := DonutObjects(db).Get(ctx, orm.KV{"name": "Apple Fritter"})
		ormtest.AssertNoError(t, err)
		if d2.IsFrosted {
			t.Fatal("expected d2.IsFrosted to be false")
		}
		if !d2.HasSprinkles.Valid || !d2.HasSprinkles.V {
			t.Fatalf("expected d2.HasSprinkles to be Some(true), got %v", d2.HasSprinkles)
		}
	})

	tc.RunCtx("DataTypesTestCase/test_date_type", func(t *testing.T, ctx context.Context, db *conn.DB) {
		d := NewDonut()
		d.Name = "Apple Fritter"
		wantDate := types.Date{Year: 1938, Month: 6, Day: 4}
		wantTime := types.Time{Hour: 5, Minute: 30}
		wantDT := time.Date(2007, 4, 20, 16, 19, 59, 0, time.UTC)
		d.BakedDate = types.Some(wantDate)
		d.BakedTime = types.Some(wantTime)
		d.ConsumedAt = types.Some(wantDT)
		ormtest.AssertNoError(t, d.Save(ctx, db))

		d2, err := DonutObjects(db).Get(ctx, orm.KV{"name": "Apple Fritter"})
		ormtest.AssertNoError(t, err)
		if d2.BakedDate != types.Some(wantDate) {
			t.Fatalf("BakedDate = %v, want %v", d2.BakedDate, types.Some(wantDate))
		}
		if d2.BakedTime != types.Some(wantTime) {
			t.Fatalf("BakedTime = %v, want %v", d2.BakedTime, types.Some(wantTime))
		}
		if !d2.ConsumedAt.Valid || !d2.ConsumedAt.V.UTC().Equal(wantDT) {
			t.Fatalf("ConsumedAt = %v, want %v", d2.ConsumedAt, wantDT)
		}
	})

	tc.RunCtx("DataTypesTestCase/test_time_field", func(t *testing.T, ctx context.Context, db *conn.DB) {
		// Regression test for #12059: TimeField handling a datetime value.
		d := NewDonut()
		d.Name = "Apple Fritter"
		ormtest.AssertNoError(t, d.SetFieldValue("baked_time", time.Date(2007, 4, 20, 16, 19, 59, 0, time.UTC)))
		ormtest.AssertNoError(t, d.Save(ctx, db))

		d2, err := DonutObjects(db).Get(ctx, orm.KV{"name": "Apple Fritter"})
		ormtest.AssertNoError(t, err)
		wantTime := types.Time{Hour: 16, Minute: 19, Second: 59}
		if d2.BakedTime != types.Some(wantTime) {
			t.Fatalf("BakedTime = %v, want %v", d2.BakedTime, types.Some(wantTime))
		}
	})

	tc.RunCtx("DataTypesTestCase/test_year_boundaries", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, err := DonutObjects(db).Create(ctx, orm.KV{
			"name":        "Date Test 2007",
			"baked_date":  time.Date(2007, 12, 31, 0, 0, 0, 0, time.UTC),
			"consumed_at": time.Date(2007, 12, 31, 23, 59, 59, 0, time.UTC),
		})
		ormtest.AssertNoError(t, err)
		_, err = DonutObjects(db).Create(ctx, orm.KV{
			"name":        "Date Test 2006",
			"baked_date":  time.Date(2006, 1, 1, 0, 0, 0, 0, time.UTC),
			"consumed_at": time.Date(2006, 1, 1, 0, 0, 0, 0, time.UTC),
		})
		ormtest.AssertNoError(t, err)

		res2007, err := DonutObjects(db).Filter(orm.KV{"baked_date__year": 2007}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(res2007) != 1 || res2007[0].Name != "Date Test 2007" {
			t.Fatalf("baked_date__year=2007 got %v, want Date Test 2007", res2007)
		}

		res2006, err := DonutObjects(db).Filter(orm.KV{"baked_date__year": 2006}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(res2006) != 1 || res2006[0].Name != "Date Test 2006" {
			t.Fatalf("baked_date__year=2006 got %v, want Date Test 2006", res2006)
		}

		_, err = DonutObjects(db).Create(ctx, orm.KV{
			"name":        "Apple Fritter",
			"consumed_at": time.Date(2007, 4, 20, 16, 19, 59, 0, time.UTC),
		})
		ormtest.AssertNoError(t, err)

		names2007, err := DonutObjects(db).Filter(orm.KV{"consumed_at__year": 2007}).OrderBy("name").ValuesListFlat(ctx, "name")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, names2007, []any{"Apple Fritter", "Date Test 2007"})

		c2005, err := DonutObjects(db).Filter(orm.KV{"consumed_at__year": 2005}).Count(ctx)
		ormtest.AssertNoError(t, err)
		if c2005 != 0 {
			t.Fatalf("consumed_at__year=2005 count = %d, want 0", c2005)
		}

		c2008, err := DonutObjects(db).Filter(orm.KV{"consumed_at__year": 2008}).Count(ctx)
		ormtest.AssertNoError(t, err)
		if c2008 != 0 {
			t.Fatalf("consumed_at__year=2008 count = %d, want 0", c2008)
		}
	})

	tc.RunCtx("DataTypesTestCase/test_textfields_str", func(t *testing.T, ctx context.Context, db *conn.DB) {
		d, err := DonutObjects(db).Create(ctx, orm.KV{
			"name":   "Jelly Donut",
			"review": "Outstanding",
		})
		ormtest.AssertNoError(t, err)
		newd, err := DonutObjects(db).Get(ctx, orm.KV{"id": d.ID})
		ormtest.AssertNoError(t, err)
		if newd.Review != "Outstanding" {
			t.Fatalf("Review = %q, want %q", newd.Review, "Outstanding")
		}
	})

	tc.RunCtx("DataTypesTestCase/test_error_on_timezone", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if db.Features().SupportsTimezones() {
			t.Skip("skipping: backend supports timezones")
		}
		if db.Backend().Vendor() == "sqlite" {
			t.Skip("skipping: sqlite3 supports_timezones in Django and Go time.Time is always zone-aware")
		}
		dt := time.Date(2008, 8, 31, 16, 20, 0, 0, time.UTC)
		d := NewDonut()
		d.Name = "Bear claw"
		d.ConsumedAt = types.Some(dt)
		if err := d.Save(ctx, db); err == nil {
			t.Fatal("expected error saving timezone-aware datetime on backend without timezone support")
		}
	})

	tc.RunCtx("DataTypesTestCase/test_datefield_auto_now_add", func(t *testing.T, ctx context.Context, db *conn.DB) {
		b, err := RumBabaObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		if b.BakedTimestamp.IsZero() {
			t.Fatal("expected non-zero BakedTimestamp")
		}
		if b.BakedDate.IsZero() {
			t.Fatal("expected non-zero BakedDate")
		}
		// BakedDate is types.Date (distinct from time.Time).
		if _, ok := any(b.BakedDate).(types.Date); !ok {
			t.Fatalf("expected BakedDate to be types.Date, got %T", b.BakedDate)
		}
		if _, ok := any(b.BakedTimestamp).(time.Time); !ok {
			t.Fatalf("expected BakedTimestamp to be time.Time, got %T", b.BakedTimestamp)
		}
	})
}
