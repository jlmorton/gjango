package reserved_names

import (
	"context"
	"testing"
	"time"

	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/types"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

func d(year int, month time.Month, day int) types.Date {
	return types.Date{Year: year, Month: month, Day: day}
}

func generateThings(t *testing.T, ctx context.Context, db *conn.DB) {
	t.Helper()
	_, err := ThingObjects(db).Create(ctx, orm.KV{
		"when":       "a",
		"join":       "b",
		"like":       "c",
		"drop":       "d",
		"alter":      "e",
		"having":     "f",
		"where":      d(2005, 1, 1),
		"has_hyphen": "h",
	})
	ormtest.AssertNoError(t, err)
	_, err = ThingObjects(db).Create(ctx, orm.KV{
		"when":   "h",
		"join":   "i",
		"like":   "j",
		"drop":   "k",
		"alter":  "l",
		"having": "m",
		"where":  d(2006, 2, 2),
	})
	ormtest.AssertNoError(t, err)
}

// TestReservedNameTests ports Django's ReservedNameTests (5 tests).
func TestReservedNameTests(t *testing.T) {
	suite := ormtest.NewSuite(t, ormtest.Config{
		Models: []*orm.ModelMeta{ThingMeta},
	})

	suite.RunTestCase("ReservedNameTests/test_simple", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()

		obj, err := ThingObjects(db).Create(ctx, orm.KV{
			"when":       "a",
			"join":       "b",
			"like":       "c",
			"drop":       "d",
			"alter":      "e",
			"having":     "f",
			"where":      d(2005, 1, 1),
			"has_hyphen": "h",
		})
		ormtest.AssertNoError(t, err)
		if obj.When != "a" {
			t.Fatalf("expected 'a', got %q", obj.When)
		}

		u, err := ThingObjects(db).Create(ctx, orm.KV{
			"when":   "h",
			"join":   "i",
			"like":   "j",
			"drop":   "k",
			"alter":  "l",
			"having": "m",
			"where":  d(2006, 2, 2),
		})
		ormtest.AssertNoError(t, err)
		if u.When != "h" {
			t.Fatalf("expected 'h', got %q", u.When)
		}
	})

	suite.RunTestCase("ReservedNameTests/test_order_by", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		generateThings(t, ctx, db)

		ormtest.AssertQuerySetEqualTransform(t, ctx, ThingObjects(db).OrderBy("when"), []string{"a", "h"}, func(th *Thing) string {
			return th.When
		})
	})

	suite.RunTestCase("ReservedNameTests/test_fields", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		generateThings(t, ctx, db)

		v, err := ThingObjects(db).Get(ctx, orm.KV{"pk": "a"})
		ormtest.AssertNoError(t, err)
		if v.Join != "b" {
			t.Fatalf("expected join 'b', got %q", v.Join)
		}
		if v.Where != d(2005, 1, 1) {
			t.Fatalf("expected where 2005-01-01, got %v", v.Where)
		}
	})

	suite.RunTestCase("ReservedNameTests/test_dates", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		generateThings(t, ctx, db)

		resp, err := ThingObjects(db).Dates(ctx, "where", "year", "ASC")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, resp, []types.Date{d(2005, 1, 1), d(2006, 1, 1)})
	})

	suite.RunTestCase("ReservedNameTests/test_month_filter", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		generateThings(t, ctx, db)

		got, err := ThingObjects(db).Filter(orm.KV{"where__month": 1}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(got) != 1 || got[0].When != "a" {
			t.Fatalf("expected [a], got %v", got)
		}
	})
}
