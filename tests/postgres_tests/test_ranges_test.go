package postgres_tests

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/db/types"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

func assertRangePKs(t *testing.T, got []*RangesModel, want ...*RangesModel) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("got %d RangesModel rows, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i].ID != want[i].ID {
			t.Fatalf("idx %d ID=%d, want %d", i, got[i].ID, want[i].ID)
		}
	}
}

func assertRangePKsUnordered(t *testing.T, got []*RangesModel, want ...*RangesModel) {
	t.Helper()
	gotIDs := make([]int64, len(got))
	for i := range got {
		gotIDs[i] = got[i].ID
	}
	wantIDs := make([]int64, len(want))
	for i := range want {
		wantIDs[i] = want[i].ID
	}
	slices.Sort(gotIDs)
	slices.Sort(wantIDs)
	if !reflect.DeepEqual(gotIDs, wantIDs) {
		t.Fatalf("got IDs=%v, want %v", gotIDs, wantIDs)
	}
}

func assertRangeLookupsPKs(t *testing.T, got []*RangeLookupsModel, want ...*RangeLookupsModel) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("got %d RangeLookupsModel rows, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i].ID != want[i].ID {
			t.Fatalf("idx %d ID=%d, want %d", i, got[i].ID, want[i].ID)
		}
	}
}

func TestRanges(t *testing.T) {
	suite := setupPostgresSuite(t)
	tc := suite.TestCase(t)

	// --- BasicTests (5) ---

	tc.RunCtx("BasicTests/test_get_field_display", func(t *testing.T, _ context.Context, _ *conn.DB) {
		reg := orm.NewRegistry()
		f := orm.NewIntegerRangeField("field", orm.WithChoices(
			orm.Choice{Value: []int64{1, 25}, Label: "1-25"},
			orm.Choice{Value: []int64{26, 50}, Label: "26-50"},
			orm.Choice{Value: []int64{51, 100}, Label: "51-100"},
		))
		meta := buildDynamicModel(reg, "postgres_tests_rng_disp", "RngDisp", []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated()),
			f,
		}, nil)
		ormtest.AssertNoError(t, reg.Finalize())

		for _, c := range []struct {
			val  any
			want string
		}{
			{[]int64{1, 25}, "1-25"},
			{[]int64{26, 50}, "26-50"},
			{[]int64{51, 100}, "51-100"},
		} {
			m := meta.New()
			_ = m.SetFieldValue("field", c.val)
			if got := orm.GetFieldDisplay(m, "field"); got != c.want {
				t.Fatalf("val=%v display=%v, want %q", c.val, got, c.want)
			}
		}
		mOther := meta.New()
		_ = mOther.SetFieldValue("field", []int64{1, 2})
		if got := orm.GetFieldDisplay(mOther, "field"); !reflect.DeepEqual(got, []int64{1, 2}) {
			t.Fatalf("got=%#v", got)
		}
	})

	tc.RunCtx("BasicTests/test_discrete_range_fields_unsupported_default_bounds", func(t *testing.T, _ context.Context, _ *conn.DB) {
		cases := []struct {
			name  string
			field *orm.RangeField
		}{
			{"BigIntegerRangeField", orm.NewBigIntegerRangeField("f", orm.WithDefaultBounds("[]"))},
			{"IntegerRangeField", orm.NewIntegerRangeField("f", orm.WithDefaultBounds("[]"))},
			{"DateRangeField", orm.NewDateRangeField("f", orm.WithDefaultBounds("[]"))},
		}
		for _, c := range cases {
			want := fmt.Sprintf("Cannot use 'default_bounds' with %s.", c.name)
			if c.field.InitErr == nil || !strings.Contains(c.field.InitErr.Error(), want) {
				t.Fatalf("%s InitErr=%v, want %q", c.name, c.field.InitErr, want)
			}
			msgs := c.field.Check()
			if len(msgs) != 1 || msgs[0].ID != "postgres.E003" {
				t.Fatalf("%s Check=%+v", c.name, msgs)
			}
		}
	})

	tc.RunCtx("BasicTests/test_continuous_range_fields_default_bounds", func(t *testing.T, _ context.Context, _ *conn.DB) {
		for _, f := range []*orm.RangeField{
			orm.NewDecimalRangeField("f", orm.WithDefaultBounds("[]")),
			orm.NewDateTimeRangeField("f", orm.WithDefaultBounds("[]")),
		} {
			if f.InitErr != nil || f.DefaultBounds != "[]" {
				t.Fatalf("DefaultBounds=%q InitErr=%v", f.DefaultBounds, f.InitErr)
			}
		}
	})

	tc.RunCtx("BasicTests/test_invalid_default_bounds", func(t *testing.T, _ context.Context, _ *conn.DB) {
		want := "default_bounds must be one of '[)', '(]', '()', or '[]'."
		for _, bad := range []string{")]", ")[", "](", "])", "([", "[(", "x", ""} {
			f := orm.NewDecimalRangeField("f", orm.WithDefaultBounds(bad))
			if f.InitErr == nil || !strings.Contains(f.InitErr.Error(), want) {
				t.Fatalf("bad=%q InitErr=%v", bad, f.InitErr)
			}
		}
	})

	tc.RunCtx("BasicTests/test_deconstruct", func(t *testing.T, _ context.Context, _ *conn.DB) {
		f1 := orm.NewDecimalRangeField("f")
		_, _, _, kw1 := f1.Deconstruct()
		if len(kw1) != 0 {
			t.Fatalf("kw1=%#v", kw1)
		}
		f2 := orm.NewDecimalRangeField("f", orm.WithDefaultBounds("[]"))
		_, _, _, kw2 := f2.Deconstruct()
		if !reflect.DeepEqual(kw2, map[string]any{"default_bounds": "[]"}) {
			t.Fatalf("kw2=%#v", kw2)
		}
	})

	// --- TestSaveLoad (10) ---

	tc.RunCtx("TestSaveLoad/test_all_fields", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		now := time.Now().UTC().Truncate(time.Microsecond)
		today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
		inst := NewRangesModel()
		inst.Ints = ptrRange(orm.NewRangeValue(int64(0), int64(10)))
		inst.Bigints = ptrRange(orm.NewRangeValue(int64(10), int64(20)))
		inst.Decimals = ptrRange(orm.NewRangeValue(mustDecimal("20"), mustDecimal("30")))
		inst.Timestamps = ptrRange(orm.NewRangeValue(now.Add(-time.Hour), now))
		inst.Dates = ptrRange(orm.NewRangeValue(today.AddDate(0, 0, -1), today))
		ormtest.AssertNoError(t, orm.Save(ctx, db, inst))

		loaded, err := orm.Objects[*RangesModel](db, RangesModelMeta).Get(ctx)
		ormtest.AssertNoError(t, err)
		if !loaded.Ints.Equal(*inst.Ints) || !loaded.Bigints.Equal(*inst.Bigints) ||
			!loaded.Decimals.Equal(*inst.Decimals) || !loaded.Timestamps.Equal(*inst.Timestamps) ||
			!loaded.Dates.Equal(*inst.Dates) {
			t.Fatalf("loaded mismatch: got=%+v want=%+v", loaded, inst)
		}
	})

	tc.RunCtx("TestSaveLoad/test_range_object", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		r := orm.NewRangeValue(int64(0), int64(10))
		inst := NewRangesModel()
		inst.Ints = &r
		ormtest.AssertNoError(t, orm.Save(ctx, db, inst))
		loaded, err := orm.Objects[*RangesModel](db, RangesModelMeta).Get(ctx)
		ormtest.AssertNoError(t, err)
		if !loaded.Ints.Equal(r) {
			t.Fatalf("loaded=%v, want %v", loaded.Ints, r)
		}
	})

	tc.RunCtx("TestSaveLoad/test_tuple", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		inst := NewRangesModel()
		_ = inst.SetFieldValue("ints", [2]any{int64(0), int64(10)})
		ormtest.AssertNoError(t, orm.Save(ctx, db, inst))
		loaded, err := orm.Objects[*RangesModel](db, RangesModelMeta).Get(ctx)
		ormtest.AssertNoError(t, err)
		if !loaded.Ints.Equal(orm.NewRangeValue(int64(0), int64(10))) {
			t.Fatalf("loaded=%v", loaded.Ints)
		}
	})

	tc.RunCtx("TestSaveLoad/test_tuple_range_with_default_bounds", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		t0 := time.Now().UTC().Truncate(time.Microsecond)
		t1 := t0.Add(time.Hour)
		_, err := orm.Objects[*RangesModel](db, RangesModelMeta).Create(ctx, orm.KV{
			"timestamps_closed_bounds": [2]any{t0, t1},
			"timestamps":               [2]any{t0, t1},
		})
		ormtest.AssertNoError(t, err)
		loaded, err := orm.Objects[*RangesModel](db, RangesModelMeta).Get(ctx)
		ormtest.AssertNoError(t, err)
		if !loaded.TimestampsClosedBounds.Equal(orm.NewRangeValue(t0, t1, "[]")) {
			t.Fatalf("closed=%v", loaded.TimestampsClosedBounds)
		}
		if !loaded.Timestamps.Equal(orm.NewRangeValue(t0, t1, "[)")) {
			t.Fatalf("open=%v", loaded.Timestamps)
		}
	})

	tc.RunCtx("TestSaveLoad/test_range_object_boundaries", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		r := orm.NewRangeValue(mustDecimal("0"), mustDecimal("10"), "[]")
		inst := NewRangesModel()
		inst.Decimals = &r
		ormtest.AssertNoError(t, orm.Save(ctx, db, inst))
		loaded, err := orm.Objects[*RangesModel](db, RangesModelMeta).Get(ctx)
		ormtest.AssertNoError(t, err)
		if !loaded.Decimals.Equal(r) || !loaded.Decimals.Contains(10) {
			t.Fatalf("loaded=%v", loaded.Decimals)
		}
	})

	tc.RunCtx("TestSaveLoad/test_range_object_boundaries_range_with_default_bounds", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		t0 := time.Now().UTC().Truncate(time.Microsecond)
		t1 := t0.Add(time.Hour)
		r := orm.NewRangeValue(t0, t1, "()")
		_, err := orm.Objects[*RangesModel](db, RangesModelMeta).Create(ctx, orm.KV{"timestamps_closed_bounds": r})
		ormtest.AssertNoError(t, err)
		loaded, err := orm.Objects[*RangesModel](db, RangesModelMeta).Get(ctx)
		ormtest.AssertNoError(t, err)
		if !loaded.TimestampsClosedBounds.Equal(r) {
			t.Fatalf("loaded=%v, want %v", loaded.TimestampsClosedBounds, r)
		}
	})

	tc.RunCtx("TestSaveLoad/test_unbounded", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		r := orm.NewRangeValue(nil, nil, "()")
		inst := NewRangesModel()
		inst.Decimals = &r
		ormtest.AssertNoError(t, orm.Save(ctx, db, inst))
		loaded, err := orm.Objects[*RangesModel](db, RangesModelMeta).Get(ctx)
		ormtest.AssertNoError(t, err)
		if !loaded.Decimals.Equal(r) {
			t.Fatalf("loaded=%v, want %v", loaded.Decimals, r)
		}
	})

	tc.RunCtx("TestSaveLoad/test_empty", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		r := orm.NewEmptyRange()
		inst := NewRangesModel()
		inst.Ints = &r
		ormtest.AssertNoError(t, orm.Save(ctx, db, inst))
		loaded, err := orm.Objects[*RangesModel](db, RangesModelMeta).Get(ctx)
		ormtest.AssertNoError(t, err)
		if !loaded.Ints.Equal(r) {
			t.Fatalf("loaded=%v, want empty", loaded.Ints)
		}
	})

	tc.RunCtx("TestSaveLoad/test_null", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		inst := NewRangesModel()
		inst.Ints = nil
		ormtest.AssertNoError(t, orm.Save(ctx, db, inst))
		loaded, err := orm.Objects[*RangesModel](db, RangesModelMeta).Get(ctx)
		ormtest.AssertNoError(t, err)
		if loaded.Ints != nil {
			t.Fatalf("expected nil Ints, got %v", loaded.Ints)
		}
	})

	tc.RunCtx("TestSaveLoad/test_model_set_on_base_field", func(t *testing.T, _ context.Context, _ *conn.DB) {
		f, err := RangesModelMeta.GetField("ints")
		ormtest.AssertNoError(t, err)
		rf := f.(*orm.RangeField)
		if rf.ModelMeta() != RangesModelMeta || rf.BaseFieldElem.(*orm.IntegerField).ModelMeta() != RangesModelMeta {
			t.Fatalf("unexpected model meta on ints/base_field")
		}
	})

	// --- TestRangeContainsLookup (2) ---

	setupContainsObjs := func(t *testing.T, ctx context.Context, db *conn.DB) ([]time.Time, []time.Time, *RangesModel, *RangesModel) {
		t.Helper()
		ts := []time.Time{
			time.Date(2016, 1, 1, 0, 0, 0, 0, time.UTC),
			time.Date(2016, 1, 2, 1, 0, 0, 0, time.UTC),
			time.Date(2016, 1, 2, 12, 0, 0, 0, time.UTC),
			time.Date(2016, 1, 3, 0, 0, 0, 0, time.UTC),
			time.Date(2016, 1, 3, 1, 0, 0, 0, time.UTC),
		}
		ds := []time.Time{
			time.Date(2016, 1, 1, 0, 0, 0, 0, time.UTC),
			time.Date(2016, 1, 2, 0, 0, 0, 0, time.UTC),
			time.Date(2016, 1, 3, 0, 0, 0, 0, time.UTC),
			time.Date(2016, 1, 4, 0, 0, 0, 0, time.UTC),
			time.Date(2016, 2, 2, 0, 0, 0, 0, time.UTC),
		}
		o1 := NewRangesModel()
		o1.Dates = ptrRange(orm.NewRangeValue(ds[0], ds[3]))
		o1.DatesInner = ptrRange(orm.NewRangeValue(ds[1], ds[2]))
		o1.Timestamps = ptrRange(orm.NewRangeValue(ts[0], ts[3]))
		o1.TimestampsInner = ptrRange(orm.NewRangeValue(ts[1], ts[2]))
		ormtest.AssertNoError(t, orm.Save(ctx, db, o1))

		o2 := NewRangesModel()
		o2.Dates = ptrRange(orm.NewRangeValue(ds[0], ds[3]))
		o2.DatesInner = ptrRange(orm.NewRangeValue(ds[1], ds[2]))
		o2.Timestamps = ptrRange(orm.NewRangeValue(ts[0], ts[3]))
		o2.TimestampsInner = ptrRange(orm.NewRangeValue(ts[1], ts[2]))
		ormtest.AssertNoError(t, orm.Save(ctx, db, o2))

		nonMatch := NewRangesModel()
		nonMatch.Dates = ptrRange(orm.NewRangeValue(ds[3], ds[4]))
		nonMatch.Timestamps = ptrRange(orm.NewRangeValue(ts[3], ts[4]))
		ormtest.AssertNoError(t, orm.Save(ctx, db, nonMatch))
		return ts, ds, o1, o2
	}

	tc.RunCtx("TestRangeContainsLookup/test_datetime_range_contains", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		ts, ds, o1, o2 := setupContainsObjs(t, ctx, db)
		lowerDatesFn := orm.NewFunc("lower", orm.F("dates"))
		lowerDatesFn.OutputField = orm.NewDateTimeField("")
		args := []any{
			ts[1],
			[2]any{ts[1], ts[2]},
			orm.NewValue(ds[0]),
			lowerDatesFn,
			orm.F("timestamps_inner"),
		}
		for i, arg := range args {
			got, err := orm.Objects[*RangesModel](db, RangesModelMeta).Filter(orm.KV{"timestamps__contains": arg}).Fetch(ctx)
			ormtest.AssertNoError(t, err)
			if len(got) != 2 {
				t.Fatalf("case %d (%T): got %d rows, want 2", i, arg, len(got))
			}
			assertRangePKsUnordered(t, got, o1, o2)
		}
	})

	tc.RunCtx("TestRangeContainsLookup/test_date_range_contains", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		ts, ds, o1, o2 := setupContainsObjs(t, ctx, db)
		lowerTsFn := orm.NewFunc("lower", orm.F("timestamps"))
		lowerTsFn.OutputField = orm.NewDateField("")
		args := []any{
			ts[1],
			[2]any{ds[1], ds[2]},
			orm.NewValue(ds[0], orm.NewDateField("")),
			lowerTsFn,
			orm.F("dates_inner"),
		}
		for i, arg := range args {
			got, err := orm.Objects[*RangesModel](db, RangesModelMeta).Filter(orm.KV{"dates__contains": arg}).Fetch(ctx)
			ormtest.AssertNoError(t, err)
			if len(got) != 2 {
				t.Fatalf("case %d (%T): got %d rows, want 2", i, arg, len(got))
			}
			assertRangePKsUnordered(t, got, o1, o2)
		}
	})

	// --- TestQuerying (16) ---

	setupRangeQueryObjs := func(t *testing.T, ctx context.Context, db *conn.DB) []*RangesModel {
		t.Helper()
		makeRow := func(r *orm.RangeValue) *RangesModel {
			m := NewRangesModel()
			m.Ints = r
			return m
		}
		objs := []*RangesModel{
			makeRow(ptrRange(orm.NewRangeValue(0, 10))),
			makeRow(ptrRange(orm.NewRangeValue(5, 15))),
			makeRow(ptrRange(orm.NewRangeValue(nil, 0))),
			makeRow(ptrRange(orm.NewEmptyRange())),
			makeRow(nil),
		}
		_, err := orm.Objects[*RangesModel](db, RangesModelMeta).BulkCreate(ctx, objs)
		ormtest.AssertNoError(t, err)
		return objs
	}

	tc.RunCtx("TestQuerying/test_exact", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		objs := setupRangeQueryObjs(t, ctx, db)
		got, err := orm.Objects[*RangesModel](db, RangesModelMeta).Filter(orm.KV{"ints__exact": orm.NewRangeValue(0, 10)}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertRangePKs(t, got, objs[0])
	})

	tc.RunCtx("TestQuerying/test_isnull", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		objs := setupRangeQueryObjs(t, ctx, db)
		got, err := orm.Objects[*RangesModel](db, RangesModelMeta).Filter(orm.KV{"ints__isnull": true}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertRangePKs(t, got, objs[4])
	})

	tc.RunCtx("TestQuerying/test_isempty", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		objs := setupRangeQueryObjs(t, ctx, db)
		got, err := orm.Objects[*RangesModel](db, RangesModelMeta).Filter(orm.KV{"ints__isempty": true}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertRangePKs(t, got, objs[3])
	})

	tc.RunCtx("TestQuerying/test_contains", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		objs := setupRangeQueryObjs(t, ctx, db)
		got, err := orm.Objects[*RangesModel](db, RangesModelMeta).Filter(orm.KV{"ints__contains": 8}).OrderBy("id").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertRangePKs(t, got, objs[0], objs[1])
	})

	tc.RunCtx("TestQuerying/test_contains_range", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		objs := setupRangeQueryObjs(t, ctx, db)
		got, err := orm.Objects[*RangesModel](db, RangesModelMeta).Filter(orm.KV{"ints__contains": orm.NewRangeValue(3, 8)}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertRangePKs(t, got, objs[0])
	})

	tc.RunCtx("TestQuerying/test_contained_by", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		objs := setupRangeQueryObjs(t, ctx, db)
		got, err := orm.Objects[*RangesModel](db, RangesModelMeta).Filter(orm.KV{"ints__contained_by": orm.NewRangeValue(0, 20)}).OrderBy("id").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertRangePKs(t, got, objs[0], objs[1], objs[3])
	})

	tc.RunCtx("TestQuerying/test_overlap", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		objs := setupRangeQueryObjs(t, ctx, db)
		got, err := orm.Objects[*RangesModel](db, RangesModelMeta).Filter(orm.KV{"ints__overlap": orm.NewRangeValue(3, 8)}).OrderBy("id").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertRangePKs(t, got, objs[0], objs[1])
	})

	tc.RunCtx("TestQuerying/test_fully_lt", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		objs := setupRangeQueryObjs(t, ctx, db)
		got, err := orm.Objects[*RangesModel](db, RangesModelMeta).Filter(orm.KV{"ints__fully_lt": orm.NewRangeValue(5, 10)}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertRangePKs(t, got, objs[2])
	})

	tc.RunCtx("TestQuerying/test_fully_gt", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		_ = setupRangeQueryObjs(t, ctx, db)
		got, err := orm.Objects[*RangesModel](db, RangesModelMeta).Filter(orm.KV{"ints__fully_gt": orm.NewRangeValue(5, 10)}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertRangePKs(t, got)
	})

	tc.RunCtx("TestQuerying/test_not_lt", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		objs := setupRangeQueryObjs(t, ctx, db)
		got, err := orm.Objects[*RangesModel](db, RangesModelMeta).Filter(orm.KV{"ints__not_lt": orm.NewRangeValue(5, 10)}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertRangePKs(t, got, objs[1])
	})

	tc.RunCtx("TestQuerying/test_not_gt", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		objs := setupRangeQueryObjs(t, ctx, db)
		got, err := orm.Objects[*RangesModel](db, RangesModelMeta).Filter(orm.KV{"ints__not_gt": orm.NewRangeValue(5, 10)}).OrderBy("id").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertRangePKs(t, got, objs[0], objs[2])
	})

	tc.RunCtx("TestQuerying/test_adjacent_to", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		objs := setupRangeQueryObjs(t, ctx, db)
		got, err := orm.Objects[*RangesModel](db, RangesModelMeta).Filter(orm.KV{"ints__adjacent_to": orm.NewRangeValue(0, 5)}).OrderBy("id").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertRangePKs(t, got, objs[1], objs[2])
	})

	tc.RunCtx("TestQuerying/test_startswith", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		objs := setupRangeQueryObjs(t, ctx, db)
		got, err := orm.Objects[*RangesModel](db, RangesModelMeta).Filter(orm.KV{"ints__startswith": 0}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertRangePKs(t, got, objs[0])
	})

	tc.RunCtx("TestQuerying/test_endswith", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		objs := setupRangeQueryObjs(t, ctx, db)
		got, err := orm.Objects[*RangesModel](db, RangesModelMeta).Filter(orm.KV{"ints__endswith": 0}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertRangePKs(t, got, objs[2])
	})

	tc.RunCtx("TestQuerying/test_startswith_chaining", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		objs := setupRangeQueryObjs(t, ctx, db)
		got, err := orm.Objects[*RangesModel](db, RangesModelMeta).Filter(orm.KV{"ints__startswith__gte": 0}).OrderBy("id").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertRangePKs(t, got, objs[0], objs[1])
	})

	tc.RunCtx("TestQuerying/test_bound_type", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		decs := []*RangesModel{
			{Decimals: ptrRange(orm.NewRangeValue(nil, mustDecimal("10")))},
			{Decimals: ptrRange(orm.NewRangeValue(mustDecimal("10"), nil))},
			{Decimals: ptrRange(orm.NewRangeValue(mustDecimal("5"), mustDecimal("15")))},
			{Decimals: ptrRange(orm.NewRangeValue(mustDecimal("5"), mustDecimal("15"), "(]"))},
		}
		for _, d := range decs {
			d.State().Adding = true
		}
		_, err := orm.Objects[*RangesModel](db, RangesModelMeta).BulkCreate(ctx, decs)
		ormtest.AssertNoError(t, err)

		cases := []struct {
			lookup string
			arg    bool
			want   []*RangesModel
		}{
			{"lower_inc", true, []*RangesModel{decs[1], decs[2]}},
			{"lower_inc", false, []*RangesModel{decs[0], decs[3]}},
			{"lower_inf", true, []*RangesModel{decs[0]}},
			{"lower_inf", false, []*RangesModel{decs[1], decs[2], decs[3]}},
			{"upper_inc", true, []*RangesModel{decs[3]}},
			{"upper_inc", false, []*RangesModel{decs[0], decs[1], decs[2]}},
			{"upper_inf", true, []*RangesModel{decs[1]}},
			{"upper_inf", false, []*RangesModel{decs[0], decs[2], decs[3]}},
		}
		for _, c := range cases {
			got, err := orm.Objects[*RangesModel](db, RangesModelMeta).Filter(orm.KV{"decimals__" + c.lookup: c.arg}).OrderBy("id").Fetch(ctx)
			ormtest.AssertNoError(t, err)
			assertRangePKs(t, got, c.want...)
		}
	})

	// --- TestQueryingWithRanges (13) ---

	tc.RunCtx("TestQueryingWithRanges/test_date_range", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		o1, err := orm.Objects[*RangeLookupsModel](db, RangeLookupsModelMeta).Create(ctx, orm.KV{"date": "2015-01-01"})
		ormtest.AssertNoError(t, err)
		_, err = orm.Objects[*RangeLookupsModel](db, RangeLookupsModelMeta).Create(ctx, orm.KV{"date": "2015-05-05"})
		ormtest.AssertNoError(t, err)
		got, err := orm.Objects[*RangeLookupsModel](db, RangeLookupsModelMeta).Filter(orm.KV{"date__contained_by": orm.NewRangeValue("2015-01-01", "2015-05-04")}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertRangeLookupsPKs(t, got, o1)
	})

	tc.RunCtx("TestQueryingWithRanges/test_date_range_datetime_field", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		o1, err := orm.Objects[*RangeLookupsModel](db, RangeLookupsModelMeta).Create(ctx, orm.KV{"timestamp": "2015-01-01"})
		ormtest.AssertNoError(t, err)
		_, err = orm.Objects[*RangeLookupsModel](db, RangeLookupsModelMeta).Create(ctx, orm.KV{"timestamp": "2015-05-05"})
		ormtest.AssertNoError(t, err)
		got, err := orm.Objects[*RangeLookupsModel](db, RangeLookupsModelMeta).Filter(orm.KV{"timestamp__date__contained_by": orm.NewRangeValue("2015-01-01", "2015-05-04")}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertRangeLookupsPKs(t, got, o1)
	})

	tc.RunCtx("TestQueryingWithRanges/test_datetime_range", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		o1, err := orm.Objects[*RangeLookupsModel](db, RangeLookupsModelMeta).Create(ctx, orm.KV{"timestamp": "2015-01-01T09:00:00Z"})
		ormtest.AssertNoError(t, err)
		_, err = orm.Objects[*RangeLookupsModel](db, RangeLookupsModelMeta).Create(ctx, orm.KV{"timestamp": "2015-05-05T17:00:00Z"})
		ormtest.AssertNoError(t, err)
		got, err := orm.Objects[*RangeLookupsModel](db, RangeLookupsModelMeta).Filter(orm.KV{"timestamp__contained_by": orm.NewRangeValue("2015-01-01T09:00:00Z", "2015-05-04T23:55:00Z")}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertRangeLookupsPKs(t, got, o1)
	})

	tc.RunCtx("TestQueryingWithRanges/test_small_integer_field_contained_by", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		_, err := orm.Objects[*RangeLookupsModel](db, RangeLookupsModelMeta).Create(ctx, orm.KV{"small_integer": 8})
		ormtest.AssertNoError(t, err)
		o2, err := orm.Objects[*RangeLookupsModel](db, RangeLookupsModelMeta).Create(ctx, orm.KV{"small_integer": 4})
		ormtest.AssertNoError(t, err)
		_, err = orm.Objects[*RangeLookupsModel](db, RangeLookupsModelMeta).Create(ctx, orm.KV{"small_integer": -1})
		ormtest.AssertNoError(t, err)
		got, err := orm.Objects[*RangeLookupsModel](db, RangeLookupsModelMeta).Filter(orm.KV{"small_integer__contained_by": orm.NewRangeValue(4, 6)}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertRangeLookupsPKs(t, got, o2)
	})

	tc.RunCtx("TestQueryingWithRanges/test_integer_range", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		o1, err := orm.Objects[*RangeLookupsModel](db, RangeLookupsModelMeta).Create(ctx, orm.KV{"integer": 5})
		ormtest.AssertNoError(t, err)
		_, err = orm.Objects[*RangeLookupsModel](db, RangeLookupsModelMeta).Create(ctx, orm.KV{"integer": 99})
		ormtest.AssertNoError(t, err)
		_, err = orm.Objects[*RangeLookupsModel](db, RangeLookupsModelMeta).Create(ctx, orm.KV{"integer": -1})
		ormtest.AssertNoError(t, err)
		got, err := orm.Objects[*RangeLookupsModel](db, RangeLookupsModelMeta).Filter(orm.KV{"integer__contained_by": orm.NewRangeValue(1, 98)}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertRangeLookupsPKs(t, got, o1)
	})

	tc.RunCtx("TestQueryingWithRanges/test_biginteger_range", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		o1, err := orm.Objects[*RangeLookupsModel](db, RangeLookupsModelMeta).Create(ctx, orm.KV{"big_integer": 5})
		ormtest.AssertNoError(t, err)
		_, err = orm.Objects[*RangeLookupsModel](db, RangeLookupsModelMeta).Create(ctx, orm.KV{"big_integer": 99})
		ormtest.AssertNoError(t, err)
		_, err = orm.Objects[*RangeLookupsModel](db, RangeLookupsModelMeta).Create(ctx, orm.KV{"big_integer": -1})
		ormtest.AssertNoError(t, err)
		got, err := orm.Objects[*RangeLookupsModel](db, RangeLookupsModelMeta).Filter(orm.KV{"big_integer__contained_by": orm.NewRangeValue(1, 98)}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertRangeLookupsPKs(t, got, o1)
	})

	tc.RunCtx("TestQueryingWithRanges/test_decimal_field_contained_by", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		_, err := orm.Objects[*RangeLookupsModel](db, RangeLookupsModelMeta).Create(ctx, orm.KV{"decimal_field": mustDecimal("1.33")})
		ormtest.AssertNoError(t, err)
		o2, err := orm.Objects[*RangeLookupsModel](db, RangeLookupsModelMeta).Create(ctx, orm.KV{"decimal_field": mustDecimal("2.88")})
		ormtest.AssertNoError(t, err)
		_, err = orm.Objects[*RangeLookupsModel](db, RangeLookupsModelMeta).Create(ctx, orm.KV{"decimal_field": mustDecimal("99.17")})
		ormtest.AssertNoError(t, err)
		got, err := orm.Objects[*RangeLookupsModel](db, RangeLookupsModelMeta).Filter(orm.KV{"decimal_field__contained_by": orm.NewRangeValue(mustDecimal("1.89"), mustDecimal("7.91"))}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertRangeLookupsPKs(t, got, o2)
	})

	tc.RunCtx("TestQueryingWithRanges/test_float_range", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		o1, err := orm.Objects[*RangeLookupsModel](db, RangeLookupsModelMeta).Create(ctx, orm.KV{"float": 5.0})
		ormtest.AssertNoError(t, err)
		_, err = orm.Objects[*RangeLookupsModel](db, RangeLookupsModelMeta).Create(ctx, orm.KV{"float": 99.0})
		ormtest.AssertNoError(t, err)
		_, err = orm.Objects[*RangeLookupsModel](db, RangeLookupsModelMeta).Create(ctx, orm.KV{"float": -1.0})
		ormtest.AssertNoError(t, err)
		got, err := orm.Objects[*RangeLookupsModel](db, RangeLookupsModelMeta).Filter(orm.KV{"float__contained_by": orm.NewRangeValue(1, 98)}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertRangeLookupsPKs(t, got, o1)
	})

	tc.RunCtx("TestQueryingWithRanges/test_small_auto_field_contained_by", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		objs := []*SmallAutoFieldModel{NewSmallAutoFieldModel(), NewSmallAutoFieldModel(), NewSmallAutoFieldModel(), NewSmallAutoFieldModel()}
		created, err := orm.Objects[*SmallAutoFieldModel](db, SmallAutoFieldModelMeta).BulkCreate(ctx, objs)
		ormtest.AssertNoError(t, err)
		got, err := orm.Objects[*SmallAutoFieldModel](db, SmallAutoFieldModelMeta).Filter(orm.KV{"id__contained_by": orm.NewRangeValue(created[1].ID, created[3].ID)}).OrderBy("id").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(got) != 2 || got[0].ID != created[1].ID || got[1].ID != created[2].ID {
			t.Fatalf("got=%v, want [%v, %v]", got, created[1].ID, created[2].ID)
		}
	})

	tc.RunCtx("TestQueryingWithRanges/test_auto_field_contained_by", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		objs := []*RangeLookupsModel{NewRangeLookupsModel(), NewRangeLookupsModel(), NewRangeLookupsModel(), NewRangeLookupsModel()}
		created, err := orm.Objects[*RangeLookupsModel](db, RangeLookupsModelMeta).BulkCreate(ctx, objs)
		ormtest.AssertNoError(t, err)
		got, err := orm.Objects[*RangeLookupsModel](db, RangeLookupsModelMeta).Filter(orm.KV{"id__contained_by": orm.NewRangeValue(created[1].ID, created[3].ID)}).OrderBy("id").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertRangeLookupsPKs(t, got, created[1], created[2])
	})

	tc.RunCtx("TestQueryingWithRanges/test_big_auto_field_contained_by", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		objs := []*BigAutoFieldModel{NewBigAutoFieldModel(), NewBigAutoFieldModel(), NewBigAutoFieldModel(), NewBigAutoFieldModel()}
		created, err := orm.Objects[*BigAutoFieldModel](db, BigAutoFieldModelMeta).BulkCreate(ctx, objs)
		ormtest.AssertNoError(t, err)
		got, err := orm.Objects[*BigAutoFieldModel](db, BigAutoFieldModelMeta).Filter(orm.KV{"id__contained_by": orm.NewRangeValue(created[1].ID, created[3].ID)}).OrderBy("id").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(got) != 2 || got[0].ID != created[1].ID || got[1].ID != created[2].ID {
			t.Fatalf("got=%v", got)
		}
	})

	tc.RunCtx("TestQueryingWithRanges/test_f_ranges", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		parent, err := orm.Objects[*RangesModel](db, RangesModelMeta).Create(ctx, orm.KV{"decimals": orm.NewRangeValue(0, 10)})
		ormtest.AssertNoError(t, err)
		o1, err := orm.Objects[*RangeLookupsModel](db, RangeLookupsModelMeta).Create(ctx, orm.KV{"float": 5.0, "parent": parent})
		ormtest.AssertNoError(t, err)
		_, err = orm.Objects[*RangeLookupsModel](db, RangeLookupsModelMeta).Create(ctx, orm.KV{"float": 99.0, "parent": parent})
		ormtest.AssertNoError(t, err)
		got, err := orm.Objects[*RangeLookupsModel](db, RangeLookupsModelMeta).Filter(orm.KV{"float__contained_by": orm.F("parent__decimals")}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertRangeLookupsPKs(t, got, o1)
	})

	tc.RunCtx("TestQueryingWithRanges/test_exclude", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		_, err := orm.Objects[*RangeLookupsModel](db, RangeLookupsModelMeta).Create(ctx, orm.KV{"float": 5.0})
		ormtest.AssertNoError(t, err)
		_, err = orm.Objects[*RangeLookupsModel](db, RangeLookupsModelMeta).Create(ctx, orm.KV{"float": 99.0})
		ormtest.AssertNoError(t, err)
		o3, err := orm.Objects[*RangeLookupsModel](db, RangeLookupsModelMeta).Create(ctx, orm.KV{"float": -1.0})
		ormtest.AssertNoError(t, err)
		got, err := orm.Objects[*RangeLookupsModel](db, RangeLookupsModelMeta).Exclude(orm.KV{"float__contained_by": orm.NewRangeValue(0, 100)}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertRangeLookupsPKs(t, got, o3)
	})

	// --- TestSerialization (3) ---

	testRngSerData := `[{"fields": {"ints": "{\"upper\": \"10\", \"lower\": \"0\", \"bounds\": \"[)\"}", "decimals": "{\"empty\": true}", "bigints": null, "timestamps": "{\"upper\": \"2014-02-02T12:12:12+00:00\", \"lower\": \"2014-01-01T00:00:00+00:00\", \"bounds\": \"[)\"}", "timestamps_inner": null, "timestamps_closed_bounds": "{\"upper\": \"2014-02-02T12:12:12+00:00\", \"lower\": \"2014-01-01T00:00:00+00:00\", \"bounds\": \"()\"}", "dates": "{\"upper\": \"2014-02-02\", \"lower\": \"2014-01-01\", \"bounds\": \"[)\"}", "dates_inner": null}, "model": "postgres_tests.rangesmodel", "pk": null}]`
	lowerDate := time.Date(2014, 1, 1, 0, 0, 0, 0, time.UTC)
	upperDate := time.Date(2014, 2, 2, 0, 0, 0, 0, time.UTC)
	lowerDT := time.Date(2014, 1, 1, 0, 0, 0, 0, time.UTC)
	upperDT := time.Date(2014, 2, 2, 12, 12, 12, 0, time.UTC)

	tc.RunCtx("TestSerialization/test_dumping", func(t *testing.T, _ context.Context, _ *conn.DB) {
		inst := NewRangesModel()
		inst.Ints = ptrRange(orm.NewRangeValue(0, 10))
		inst.Decimals = ptrRange(orm.NewEmptyRange())
		inst.Timestamps = ptrRange(orm.NewRangeValue(lowerDT, upperDT))
		inst.TimestampsClosedBounds = ptrRange(orm.NewRangeValue(lowerDT, upperDT, "()"))
		inst.Dates = ptrRange(orm.NewRangeValue(lowerDate, upperDate))

		data, err := orm.Serialize("json", []orm.Model{inst}, orm.WithSerializerRegistry(pgRegistry))
		ormtest.AssertNoError(t, err)
		var dumped, check []struct {
			Model  string         `json:"model"`
			PK     any            `json:"pk"`
			Fields map[string]any `json:"fields"`
		}
		ormtest.AssertNoError(t, json.Unmarshal([]byte(data), &dumped))
		ormtest.AssertNoError(t, json.Unmarshal([]byte(testRngSerData), &check))
		for _, fn := range []string{"ints", "decimals", "dates", "timestamps", "timestamps_closed_bounds"} {
			var gInner, wInner map[string]any
			ormtest.AssertNoError(t, json.Unmarshal([]byte(dumped[0].Fields[fn].(string)), &gInner))
			ormtest.AssertNoError(t, json.Unmarshal([]byte(check[0].Fields[fn].(string)), &wInner))
			if fn == "timestamps" || fn == "timestamps_closed_bounds" {
				for _, k := range []string{"lower", "upper"} {
					if gs, ok := gInner[k].(string); ok {
						if ws, wok := wInner[k].(string); wok {
							gt, gErr := time.Parse(time.RFC3339, gs)
							wt, wErr := time.Parse(time.RFC3339, ws)
							if gErr == nil && wErr == nil && gt.Equal(wt) {
								gInner[k] = ws
							}
						}
					}
				}
			}
			if !reflect.DeepEqual(gInner, wInner) {
				t.Fatalf("field %s got=%v, want %v", fn, gInner, wInner)
			}
		}
	})

	tc.RunCtx("TestSerialization/test_loading", func(t *testing.T, _ context.Context, _ *conn.DB) {
		objs, err := orm.Deserialize("json", []byte(testRngSerData), orm.WithSerializerRegistry(pgRegistry))
		ormtest.AssertNoError(t, err)
		loaded := objs[0].Object.(*RangesModel)
		if !loaded.Ints.Equal(orm.NewRangeValue(int64(0), int64(10))) ||
			!loaded.Decimals.Equal(orm.NewEmptyRange()) ||
			loaded.Bigints != nil ||
			!loaded.Dates.Equal(orm.NewRangeValue(lowerDate, upperDate)) ||
			!loaded.Timestamps.Equal(orm.NewRangeValue(lowerDT, upperDT)) ||
			!loaded.TimestampsClosedBounds.Equal(orm.NewRangeValue(lowerDT, upperDT, "()")) {
			t.Fatalf("loaded=%+v", loaded)
		}
	})

	tc.RunCtx("TestSerialization/test_serialize_range_with_null", func(t *testing.T, _ context.Context, _ *conn.DB) {
		for _, r := range []orm.RangeValue{orm.NewRangeValue(nil, int64(10)), orm.NewRangeValue(int64(10), nil)} {
			inst := NewRangesModel()
			inst.Ints = &r
			data, err := orm.Serialize("json", []orm.Model{inst}, orm.WithSerializerRegistry(pgRegistry))
			ormtest.AssertNoError(t, err)
			objs, err := orm.Deserialize("json", []byte(data), orm.WithSerializerRegistry(pgRegistry))
			ormtest.AssertNoError(t, err)
			loaded := objs[0].Object.(*RangesModel)
			if !loaded.Ints.Equal(r) {
				t.Fatalf("got=%v, want %v", loaded.Ints, r)
			}
		}
	})

	// --- TestChecks (1) ---

	tc.RunCtx("TestChecks/test_choices_tuple_list", func(t *testing.T, _ context.Context, _ *conn.DB) {
		f := orm.NewIntegerRangeField("field", orm.WithChoices(
			orm.Choice{Value: []int64{1, 25}, Label: "1-25"},
			orm.Choice{Value: []int64{26, 50}, Label: "26-50"},
			orm.Choice{Value: []int64{51, 100}, Label: "51-100"},
		))
		if msgs := f.Check(); len(msgs) != 0 {
			t.Fatalf("msgs=%+v", msgs)
		}
	})

	// --- TestValidators (2) ---

	tc.RunCtx("TestValidators/test_max", func(t *testing.T, _ context.Context, _ *conn.DB) {
		v := orm.NewRangeMaxValueValidator(5)
		ormtest.AssertNoError(t, v.Validate(orm.NewRangeValue(0, 5)))
		want := "Ensure that the upper bound of the range is not greater than 5."
		for _, bad := range []orm.RangeValue{orm.NewRangeValue(0, 10), orm.NewRangeValue(0, nil)} {
			err := v.Validate(bad)
			var ve *dberr.ValidationError
			if !errors.As(err, &ve) || ve.Code != "max_value" || !strings.Contains(ve.Error(), want) {
				t.Fatalf("bad=%v got=%v", bad, err)
			}
		}
	})

	tc.RunCtx("TestValidators/test_min", func(t *testing.T, _ context.Context, _ *conn.DB) {
		v := orm.NewRangeMinValueValidator(5)
		ormtest.AssertNoError(t, v.Validate(orm.NewRangeValue(10, 15)))
		want := "Ensure that the lower bound of the range is not less than 5."
		for _, bad := range []orm.RangeValue{orm.NewRangeValue(0, 10), orm.NewRangeValue(nil, 10)} {
			err := v.Validate(bad)
			var ve *dberr.ValidationError
			if !errors.As(err, &ve) || ve.Code != "min_value" || !strings.Contains(ve.Error(), want) {
				t.Fatalf("bad=%v got=%v", bad, err)
			}
		}
	})

	// --- TestFormField (46) — ORM RangeField cleaning/prep/bounds/validation equivalents ---

	tc.RunCtx("TestFormField/test_valid_integer", func(t *testing.T, _ context.Context, _ *conn.DB) {
		f := orm.NewIntegerRangeField("f")
		got, err := f.Clean([]any{"1", "2"}, nil)
		ormtest.AssertNoError(t, err)
		if !got.(orm.RangeValue).Equal(orm.NewRangeValue(int64(1), int64(2))) {
			t.Fatalf("got=%v", got)
		}
	})

	tc.RunCtx("TestFormField/test_valid_decimal", func(t *testing.T, _ context.Context, _ *conn.DB) {
		f := orm.NewDecimalRangeField("f")
		got, err := f.Clean([]any{"1.12345", "2.001"}, nil)
		ormtest.AssertNoError(t, err)
		if !got.(orm.RangeValue).Equal(orm.NewRangeValue(mustDecimal("1.12345"), mustDecimal("2.001"))) {
			t.Fatalf("got=%v", got)
		}
	})

	tc.RunCtx("TestFormField/test_valid_timestamps", func(t *testing.T, _ context.Context, _ *conn.DB) {
		f := orm.NewDateTimeRangeField("f")
		got, err := f.Clean([]any{"2014-01-01 00:00:00", "2014-02-02 12:12:12"}, nil)
		ormtest.AssertNoError(t, err)
		want := orm.NewRangeValue(time.Date(2014, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2014, 2, 2, 12, 12, 12, 0, time.UTC))
		if !got.(orm.RangeValue).Equal(want) {
			t.Fatalf("got=%v, want %v", got, want)
		}
	})

	tc.RunCtx("TestFormField/test_valid_dates", func(t *testing.T, _ context.Context, _ *conn.DB) {
		f := orm.NewDateRangeField("f")
		got, err := f.Clean([]any{"2014-01-01", "2014-02-02"}, nil)
		ormtest.AssertNoError(t, err)
		want := orm.NewRangeValue(types.NewDate(2014, 1, 1), types.NewDate(2014, 2, 2))
		if !got.(orm.RangeValue).Equal(want) {
			t.Fatalf("got=%v, want %v", got, want)
		}
	})

	tc.RunCtx("TestFormField/test_using_split_datetime_widget", func(t *testing.T, _ context.Context, _ *conn.DB) {
		f := orm.NewDateTimeRangeField("field")
		got, err := f.Clean([]any{"2014-01-01 00:00:00", "2014-02-02 12:12:12"}, nil)
		ormtest.AssertNoError(t, err)
		if !got.(orm.RangeValue).LowerInc() || got.(orm.RangeValue).UpperInc() {
			t.Fatalf("unexpected bounds: %v", got)
		}
	})

	tc.RunCtx("TestFormField/test_none", func(t *testing.T, _ context.Context, _ *conn.DB) {
		f := orm.NewIntegerRangeField("f", orm.WithBlank(), orm.WithNull())
		got, err := f.Clean(nil, nil)
		ormtest.AssertNoError(t, err)
		if got != nil {
			t.Fatalf("got=%v", got)
		}
	})

	tc.RunCtx("TestFormField/test_datetime_form_as_table", func(t *testing.T, _ context.Context, _ *conn.DB) {
		f := orm.NewDateTimeRangeField("datetime_field")
		ser, err := f.SerializeValue(orm.NewRangeValue(
			time.Date(2010, 1, 1, 11, 13, 0, 0, time.UTC),
			time.Date(2020, 12, 12, 16, 59, 0, 0, time.UTC),
		))
		ormtest.AssertNoError(t, err)
		if !strings.Contains(fmt.Sprint(ser), "2010-01-01T11:13:00") {
			t.Fatalf("ser=%v", ser)
		}
	})

	tc.RunCtx("TestFormField/test_datetime_form_initial_data", func(t *testing.T, _ context.Context, _ *conn.DB) {
		f := orm.NewDateTimeRangeField("datetime_field")
		p1, err := f.GetPrepValue([]any{"2010-01-01 11:13:00", nil})
		ormtest.AssertNoError(t, err)
		p2, err := f.GetPrepValue([]any{"2010-01-01 10:12:00", nil})
		ormtest.AssertNoError(t, err)
		if p1.(orm.RangeValue).Equal(p2.(orm.RangeValue)) {
			t.Fatalf("expected different ranges")
		}
	})

	tc.RunCtx("TestFormField/test_rendering", func(t *testing.T, _ context.Context, _ *conn.DB) {
		f := orm.NewIntegerRangeField("ints")
		if f.PGType != "int4range" {
			t.Fatalf("PGType=%q", f.PGType)
		}
	})

	tc.RunCtx("TestFormField/test_integer_lower_bound_higher", func(t *testing.T, _ context.Context, _ *conn.DB) {
		f := orm.NewIntegerRangeField("f")
		_, err := f.Clean([]any{"10", "2"}, nil)
		assertArrayCleanErrCode(t, err, "bound_ordering", "The start of the range must not exceed the end of the range.")
	})

	tc.RunCtx("TestFormField/test_integer_open", func(t *testing.T, _ context.Context, _ *conn.DB) {
		f := orm.NewIntegerRangeField("f")
		got, err := f.Clean([]any{nil, "0"}, nil)
		ormtest.AssertNoError(t, err)
		if !got.(orm.RangeValue).Equal(orm.NewRangeValue(nil, int64(0))) {
			t.Fatalf("got=%v", got)
		}
	})

	tc.RunCtx("TestFormField/test_integer_incorrect_data_type", func(t *testing.T, _ context.Context, _ *conn.DB) {
		f := orm.NewIntegerRangeField("f")
		_, err := f.Clean("1", nil)
		if err == nil {
			t.Fatal("expected ValidationError")
		}
	})

	tc.RunCtx("TestFormField/test_integer_invalid_lower", func(t *testing.T, _ context.Context, _ *conn.DB) {
		f := orm.NewIntegerRangeField("f")
		_, err := f.Clean([]any{"a", "2"}, nil)
		if err == nil {
			t.Fatal("expected ValidationError")
		}
	})

	tc.RunCtx("TestFormField/test_integer_invalid_upper", func(t *testing.T, _ context.Context, _ *conn.DB) {
		f := orm.NewIntegerRangeField("f")
		_, err := f.Clean([]any{"1", "b"}, nil)
		if err == nil {
			t.Fatal("expected ValidationError")
		}
	})

	tc.RunCtx("TestFormField/test_integer_required", func(t *testing.T, _ context.Context, _ *conn.DB) {
		f := orm.NewIntegerRangeField("f")
		_, err := f.Clean(nil, nil)
		if err == nil {
			t.Fatal("expected ValidationError")
		}
		got, err := f.Clean([]any{1, nil}, nil)
		ormtest.AssertNoError(t, err)
		if !got.(orm.RangeValue).Equal(orm.NewRangeValue(int64(1), nil)) {
			t.Fatalf("got=%v", got)
		}
	})

	tc.RunCtx("TestFormField/test_decimal_lower_bound_higher", func(t *testing.T, _ context.Context, _ *conn.DB) {
		f := orm.NewDecimalRangeField("f")
		_, err := f.Clean([]any{"1.8", "1.6"}, nil)
		assertArrayCleanErrCode(t, err, "bound_ordering", "The start of the range must not exceed the end of the range.")
	})

	tc.RunCtx("TestFormField/test_decimal_open", func(t *testing.T, _ context.Context, _ *conn.DB) {
		f := orm.NewDecimalRangeField("f")
		got, err := f.Clean([]any{nil, "3.1415926"}, nil)
		ormtest.AssertNoError(t, err)
		if !got.(orm.RangeValue).Equal(orm.NewRangeValue(nil, mustDecimal("3.1415926"))) {
			t.Fatalf("got=%v", got)
		}
	})

	tc.RunCtx("TestFormField/test_decimal_incorrect_data_type", func(t *testing.T, _ context.Context, _ *conn.DB) {
		f := orm.NewDecimalRangeField("f")
		_, err := f.Clean("1.6", nil)
		if err == nil {
			t.Fatal("expected ValidationError")
		}
	})

	tc.RunCtx("TestFormField/test_decimal_invalid_lower", func(t *testing.T, _ context.Context, _ *conn.DB) {
		f := orm.NewDecimalRangeField("f")
		_, err := f.Clean([]any{"a", "3.1415926"}, nil)
		if err == nil {
			t.Fatal("expected ValidationError")
		}
	})

	tc.RunCtx("TestFormField/test_decimal_invalid_upper", func(t *testing.T, _ context.Context, _ *conn.DB) {
		f := orm.NewDecimalRangeField("f")
		_, err := f.Clean([]any{"1.61803399", "b"}, nil)
		if err == nil {
			t.Fatal("expected ValidationError")
		}
	})

	tc.RunCtx("TestFormField/test_decimal_required", func(t *testing.T, _ context.Context, _ *conn.DB) {
		f := orm.NewDecimalRangeField("f")
		_, err := f.Clean(nil, nil)
		if err == nil {
			t.Fatal("expected ValidationError")
		}
		got, err := f.Clean([]any{"1.61803399", nil}, nil)
		ormtest.AssertNoError(t, err)
		if !got.(orm.RangeValue).Equal(orm.NewRangeValue(mustDecimal("1.61803399"), nil)) {
			t.Fatalf("got=%v", got)
		}
	})

	tc.RunCtx("TestFormField/test_date_lower_bound_higher", func(t *testing.T, _ context.Context, _ *conn.DB) {
		f := orm.NewDateRangeField("f")
		_, err := f.Clean([]any{"2013-04-09", "1976-04-16"}, nil)
		assertArrayCleanErrCode(t, err, "bound_ordering", "The start of the range must not exceed the end of the range.")
	})

	tc.RunCtx("TestFormField/test_date_open", func(t *testing.T, _ context.Context, _ *conn.DB) {
		f := orm.NewDateRangeField("f")
		got, err := f.Clean([]any{nil, "2013-04-09"}, nil)
		ormtest.AssertNoError(t, err)
		if !got.(orm.RangeValue).Equal(orm.NewRangeValue(nil, types.NewDate(2013, 4, 9))) {
			t.Fatalf("got=%v", got)
		}
	})

	tc.RunCtx("TestFormField/test_date_incorrect_data_type", func(t *testing.T, _ context.Context, _ *conn.DB) {
		f := orm.NewDateRangeField("f")
		_, err := f.Clean("1", nil)
		if err == nil {
			t.Fatal("expected ValidationError")
		}
	})

	tc.RunCtx("TestFormField/test_date_invalid_lower", func(t *testing.T, _ context.Context, _ *conn.DB) {
		f := orm.NewDateRangeField("f")
		_, err := f.Clean([]any{"a", "2013-04-09"}, nil)
		if err == nil {
			t.Fatal("expected ValidationError")
		}
	})

	tc.RunCtx("TestFormField/test_date_invalid_upper", func(t *testing.T, _ context.Context, _ *conn.DB) {
		f := orm.NewDateRangeField("f")
		_, err := f.Clean([]any{"2013-04-09", "b"}, nil)
		if err == nil {
			t.Fatal("expected ValidationError")
		}
	})

	tc.RunCtx("TestFormField/test_date_required", func(t *testing.T, _ context.Context, _ *conn.DB) {
		f := orm.NewDateRangeField("f")
		_, err := f.Clean(nil, nil)
		if err == nil {
			t.Fatal("expected ValidationError")
		}
		got, err := f.Clean([]any{"1976-04-16", nil}, nil)
		ormtest.AssertNoError(t, err)
		if !got.(orm.RangeValue).Equal(orm.NewRangeValue(types.NewDate(1976, 4, 16), nil)) {
			t.Fatalf("got=%v", got)
		}
	})

	tc.RunCtx("TestFormField/test_date_has_changed_first", func(t *testing.T, _ context.Context, _ *conn.DB) {
		f := orm.NewDateRangeField("f")
		p1, _ := f.GetPrepValue([]any{"2010-01-01", "2020-12-12"})
		p2, _ := f.GetPrepValue([]any{"2010-01-31", "2020-12-12"})
		if p1.(orm.RangeValue).Equal(p2.(orm.RangeValue)) {
			t.Fatal("expected different ranges")
		}
	})

	tc.RunCtx("TestFormField/test_date_has_changed_last", func(t *testing.T, _ context.Context, _ *conn.DB) {
		f := orm.NewDateRangeField("f")
		p1, _ := f.GetPrepValue([]any{"2010-01-01", "2020-12-12"})
		p2, _ := f.GetPrepValue([]any{"2010-01-01", "2020-12-31"})
		if p1.(orm.RangeValue).Equal(p2.(orm.RangeValue)) {
			t.Fatal("expected different ranges")
		}
	})

	tc.RunCtx("TestFormField/test_datetime_lower_bound_higher", func(t *testing.T, _ context.Context, _ *conn.DB) {
		f := orm.NewDateTimeRangeField("f")
		_, err := f.Clean([]any{"2006-10-25 14:59:00", "2006-10-25 14:58:00"}, nil)
		assertArrayCleanErrCode(t, err, "bound_ordering", "The start of the range must not exceed the end of the range.")
	})

	tc.RunCtx("TestFormField/test_datetime_open", func(t *testing.T, _ context.Context, _ *conn.DB) {
		f := orm.NewDateTimeRangeField("f")
		got, err := f.Clean([]any{nil, "2013-04-09 11:45:00"}, nil)
		ormtest.AssertNoError(t, err)
		want := orm.NewRangeValue(nil, time.Date(2013, 4, 9, 11, 45, 0, 0, time.UTC))
		if !got.(orm.RangeValue).Equal(want) {
			t.Fatalf("got=%v, want %v", got, want)
		}
	})

	tc.RunCtx("TestFormField/test_datetime_incorrect_data_type", func(t *testing.T, _ context.Context, _ *conn.DB) {
		f := orm.NewDateTimeRangeField("f")
		_, err := f.Clean("2013-04-09 11:45:00", nil)
		if err == nil {
			t.Fatal("expected ValidationError")
		}
	})

	tc.RunCtx("TestFormField/test_datetime_invalid_lower", func(t *testing.T, _ context.Context, _ *conn.DB) {
		f := orm.NewDateTimeRangeField("f")
		_, err := f.Clean([]any{"45", "2013-04-09 11:45:00"}, nil)
		if err == nil {
			t.Fatal("expected ValidationError")
		}
	})

	tc.RunCtx("TestFormField/test_datetime_invalid_upper", func(t *testing.T, _ context.Context, _ *conn.DB) {
		f := orm.NewDateTimeRangeField("f")
		_, err := f.Clean([]any{"2013-04-09 11:45:00", "sweet pickles"}, nil)
		if err == nil {
			t.Fatal("expected ValidationError")
		}
	})

	tc.RunCtx("TestFormField/test_datetime_required", func(t *testing.T, _ context.Context, _ *conn.DB) {
		f := orm.NewDateTimeRangeField("f")
		_, err := f.Clean(nil, nil)
		if err == nil {
			t.Fatal("expected ValidationError")
		}
		got, err := f.Clean([]any{"2013-04-09 11:45:00", nil}, nil)
		ormtest.AssertNoError(t, err)
		want := orm.NewRangeValue(time.Date(2013, 4, 9, 11, 45, 0, 0, time.UTC), nil)
		if !got.(orm.RangeValue).Equal(want) {
			t.Fatalf("got=%v, want %v", got, want)
		}
	})

	tc.RunCtx("TestFormField/test_datetime_prepare_value", func(t *testing.T, _ context.Context, _ *conn.DB) {
		f := orm.NewDateTimeRangeField("f")
		dt := time.Date(2015, 5, 22, 16, 6, 33, 0, time.UTC)
		ser, err := f.SerializeValue(orm.NewRangeValue(dt, nil))
		ormtest.AssertNoError(t, err)
		if !strings.Contains(fmt.Sprint(ser), "2015-05-22T16:06:33") {
			t.Fatalf("ser=%v", ser)
		}
	})

	tc.RunCtx("TestFormField/test_datetime_has_changed_first", func(t *testing.T, _ context.Context, _ *conn.DB) {
		f := orm.NewDateTimeRangeField("f")
		p1, _ := f.GetPrepValue([]any{"2010-01-01 00:00:00", "2020-12-12 00:00:00"})
		p2, _ := f.GetPrepValue([]any{"2010-01-31 23:00:00", "2020-12-12 00:00:00"})
		if p1.(orm.RangeValue).Equal(p2.(orm.RangeValue)) {
			t.Fatal("expected different ranges")
		}
	})

	tc.RunCtx("TestFormField/test_datetime_has_changed_last", func(t *testing.T, _ context.Context, _ *conn.DB) {
		f := orm.NewDateTimeRangeField("f")
		p1, _ := f.GetPrepValue([]any{"2010-01-01 00:00:00", "2020-12-12 00:00:00"})
		p2, _ := f.GetPrepValue([]any{"2010-01-01 00:00:00", "2020-12-31 23:00:00"})
		if p1.(orm.RangeValue).Equal(p2.(orm.RangeValue)) {
			t.Fatal("expected different ranges")
		}
	})

	tc.RunCtx("TestFormField/test_model_field_formfield_integer", func(t *testing.T, _ context.Context, _ *conn.DB) {
		f := orm.NewIntegerRangeField("f")
		if f.InternalType() != "IntegerRangeField" || f.DefaultBounds != "[)" {
			t.Fatalf("unexpected field props: %+v", f)
		}
	})

	tc.RunCtx("TestFormField/test_model_field_formfield_biginteger", func(t *testing.T, _ context.Context, _ *conn.DB) {
		f := orm.NewBigIntegerRangeField("f")
		if f.InternalType() != "BigIntegerRangeField" || f.DefaultBounds != "[)" {
			t.Fatalf("unexpected field props: %+v", f)
		}
	})

	tc.RunCtx("TestFormField/test_model_field_formfield_float", func(t *testing.T, _ context.Context, _ *conn.DB) {
		f := orm.NewDecimalRangeField("f", orm.WithDefaultBounds("()"))
		if f.InternalType() != "DecimalRangeField" || f.DefaultBounds != "()" {
			t.Fatalf("unexpected field props: %+v", f)
		}
	})

	tc.RunCtx("TestFormField/test_model_field_formfield_date", func(t *testing.T, _ context.Context, _ *conn.DB) {
		f := orm.NewDateRangeField("f")
		if f.InternalType() != "DateRangeField" || f.DefaultBounds != "[)" {
			t.Fatalf("unexpected field props: %+v", f)
		}
	})

	tc.RunCtx("TestFormField/test_model_field_formfield_datetime", func(t *testing.T, _ context.Context, _ *conn.DB) {
		f := orm.NewDateTimeRangeField("f")
		if f.InternalType() != "DateTimeRangeField" || f.DefaultBounds != orm.CanonicalRangeBounds {
			t.Fatalf("unexpected field props: %+v", f)
		}
	})

	tc.RunCtx("TestFormField/test_model_field_formfield_datetime_default_bounds", func(t *testing.T, _ context.Context, _ *conn.DB) {
		f := orm.NewDateTimeRangeField("f", orm.WithDefaultBounds("[]"))
		if f.DefaultBounds != "[]" {
			t.Fatalf("DefaultBounds=%q", f.DefaultBounds)
		}
	})

	tc.RunCtx("TestFormField/test_model_field_with_default_bounds", func(t *testing.T, _ context.Context, _ *conn.DB) {
		f := orm.NewDateTimeRangeField("f", orm.WithDefaultBounds("[]"))
		got, err := f.Clean([]any{"2014-01-01 00:00:00", "2014-02-03 12:13:14"}, nil)
		ormtest.AssertNoError(t, err)
		want := orm.NewRangeValue(time.Date(2014, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2014, 2, 3, 12, 13, 14, 0, time.UTC), "[]")
		if !got.(orm.RangeValue).Equal(want) {
			t.Fatalf("got=%v, want %v", got, want)
		}
	})

	tc.RunCtx("TestFormField/test_has_changed", func(t *testing.T, _ context.Context, _ *conn.DB) {
		cases := []struct {
			f *orm.RangeField
			v any
		}{
			{orm.NewDateRangeField("f"), []any{"2010-01-01", "2020-12-12"}},
			{orm.NewDateTimeRangeField("f"), []any{"2010-01-01 11:13:00", "2020-12-12 14:52:00"}},
			{orm.NewIntegerRangeField("f"), []int64{1, 2}},
			{orm.NewDecimalRangeField("f"), []any{"1.12345", "2.001"}},
		}
		for _, c := range cases {
			p1, err := c.f.GetPrepValue(c.v)
			ormtest.AssertNoError(t, err)
			p2, err := c.f.GetPrepValue(c.v)
			ormtest.AssertNoError(t, err)
			if !p1.(orm.RangeValue).Equal(p2.(orm.RangeValue)) {
				t.Fatalf("expected equal range values")
			}
		}
	})

	// --- TestWidget (2) — RangeField serialization/deserialization roundtrips ---

	tc.RunCtx("TestWidget/test_range_widget", func(t *testing.T, _ context.Context, _ *conn.DB) {
		f := orm.NewDateTimeRangeField("datetimerange", orm.WithNull(), orm.WithBlank())
		serNil, err := f.SerializeValue(nil)
		ormtest.AssertNoError(t, err)
		if serNil != nil {
			t.Fatalf("serNil=%v", serNil)
		}
		r := orm.NewRangeValue(time.Date(2006, 1, 10, 7, 30, 0, 0, time.UTC), time.Date(2006, 2, 12, 9, 50, 0, 0, time.UTC))
		ser, err := f.SerializeValue(r)
		ormtest.AssertNoError(t, err)
		deser, err := f.DeserializeValue(ser)
		ormtest.AssertNoError(t, err)
		if !deser.(orm.RangeValue).Equal(r) {
			t.Fatalf("deser=%v, want %v", deser, r)
		}
	})

	tc.RunCtx("TestWidget/test_range_widget_render_tuple_value", func(t *testing.T, _ context.Context, _ *conn.DB) {
		f := orm.NewDateTimeRangeField("datetimerange")
		tup := [2]time.Time{time.Date(2022, 4, 22, 10, 24, 0, 0, time.UTC), time.Date(2022, 5, 12, 9, 25, 0, 0, time.UTC)}
		ser, err := f.SerializeValue(tup)
		ormtest.AssertNoError(t, err)
		deser, err := f.DeserializeValue(ser)
		ormtest.AssertNoError(t, err)
		want := orm.NewRangeValue(tup[0], tup[1])
		if !deser.(orm.RangeValue).Equal(want) {
			t.Fatalf("deser=%v, want %v", deser, want)
		}
	})
}
