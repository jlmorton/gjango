package postgres_tests

import (
	"context"
	"testing"
	"time"

	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

// TestBulkUpdate ports postgres_tests/test_bulk_update.py (2 tests).
func TestBulkUpdate(t *testing.T) {
	suite := setupPostgresSuite(t)
	tc := suite.TestCase(t)

	// BulkSaveTests (2)
	tc.RunCtx("BulkSaveTests/test_bulk_update", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)

		today := time.Now().UTC()
		todayDate := time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, time.UTC)

		t.Run("IntegerArrayModel", func(t *testing.T) {
			objs := make([]*IntegerArrayModel, 20)
			for i := range objs {
				objs[i] = NewIntegerArrayModel()
				objs[i].Field = []int64{}
			}
			_, err := orm.Objects[*IntegerArrayModel](db, IntegerArrayModelMeta).BulkCreate(ctx, objs)
			ormtest.AssertNoError(t, err)
			for _, o := range objs {
				o.Field = []int64{1, 2, 3}
			}
			_, err = orm.Objects[*IntegerArrayModel](db, IntegerArrayModelMeta).BulkUpdate(ctx, objs, []string{"field"})
			ormtest.AssertNoError(t, err)
			got, err := orm.Objects[*IntegerArrayModel](db, IntegerArrayModelMeta).Filter(orm.KV{"field": []int64{1, 2, 3}}).Fetch(ctx)
			ormtest.AssertNoError(t, err)
			if len(got) != 20 {
				t.Fatalf("expected 20 rows, got %d", len(got))
			}
		})

		t.Run("NullableIntegerArrayModel", func(t *testing.T) {
			objs := make([]*NullableIntegerArrayModel, 20)
			for i := range objs {
				objs[i] = NewNullableIntegerArrayModel()
				objs[i].Field = []int64{1, 2, 3}
			}
			_, err := orm.Objects[*NullableIntegerArrayModel](db, NullableIntegerArrayModelMeta).BulkCreate(ctx, objs)
			ormtest.AssertNoError(t, err)
			for _, o := range objs {
				o.Field = nil
			}
			_, err = orm.Objects[*NullableIntegerArrayModel](db, NullableIntegerArrayModelMeta).BulkUpdate(ctx, objs, []string{"field"})
			ormtest.AssertNoError(t, err)
			got, err := orm.Objects[*NullableIntegerArrayModel](db, NullableIntegerArrayModelMeta).Filter(orm.KV{"field__isnull": true}).Fetch(ctx)
			ormtest.AssertNoError(t, err)
			if len(got) != 20 {
				t.Fatalf("expected 20 rows, got %d", len(got))
			}
		})

		t.Run("NestedIntegerArrayModel", func(t *testing.T) {
			objs := make([]*NestedIntegerArrayModel, 20)
			for i := range objs {
				objs[i] = NewNestedIntegerArrayModel()
				objs[i].Field = [][]int64{}
			}
			_, err := orm.Objects[*NestedIntegerArrayModel](db, NestedIntegerArrayModelMeta).BulkCreate(ctx, objs)
			ormtest.AssertNoError(t, err)
			for _, o := range objs {
				o.Field = [][]int64{{1, 2, 3}}
			}
			_, err = orm.Objects[*NestedIntegerArrayModel](db, NestedIntegerArrayModelMeta).BulkUpdate(ctx, objs, []string{"field"})
			ormtest.AssertNoError(t, err)
			got, err := orm.Objects[*NestedIntegerArrayModel](db, NestedIntegerArrayModelMeta).Filter(orm.KV{"field": [][]int64{{1, 2, 3}}}).Fetch(ctx)
			ormtest.AssertNoError(t, err)
			if len(got) != 20 {
				t.Fatalf("expected 20 rows, got %d", len(got))
			}
		})

		t.Run("HStoreModel", func(t *testing.T) {
			objs := make([]*HStoreModel, 20)
			for i := range objs {
				objs[i] = NewHStoreModel()
				objs[i].Field = map[string]any{}
			}
			_, err := orm.Objects[*HStoreModel](db, HStoreModelMeta).BulkCreate(ctx, objs)
			ormtest.AssertNoError(t, err)
			for _, o := range objs {
				o.Field = map[string]any{"1": "2"}
			}
			_, err = orm.Objects[*HStoreModel](db, HStoreModelMeta).BulkUpdate(ctx, objs, []string{"field"})
			ormtest.AssertNoError(t, err)
			got, err := orm.Objects[*HStoreModel](db, HStoreModelMeta).Filter(orm.KV{"field": map[string]any{"1": "2"}}).Fetch(ctx)
			ormtest.AssertNoError(t, err)
			if len(got) != 20 {
				t.Fatalf("expected 20 rows, got %d", len(got))
			}
		})

		t.Run("RangesModel_ints", func(t *testing.T) {
			objs := make([]*RangesModel, 20)
			for i := range objs {
				objs[i] = NewRangesModel()
			}
			_, err := orm.Objects[*RangesModel](db, RangesModelMeta).BulkCreate(ctx, objs)
			ormtest.AssertNoError(t, err)
			r := orm.NewRangeValue(1, 10)
			for _, o := range objs {
				o.Ints = &r
			}
			_, err = orm.Objects[*RangesModel](db, RangesModelMeta).BulkUpdate(ctx, objs, []string{"ints"})
			ormtest.AssertNoError(t, err)
			got, err := orm.Objects[*RangesModel](db, RangesModelMeta).Filter(orm.KV{"ints": r}).Fetch(ctx)
			ormtest.AssertNoError(t, err)
			if len(got) != 20 {
				t.Fatalf("expected 20 rows, got %d", len(got))
			}
		})

		t.Run("RangesModel_dates", func(t *testing.T) {
			objs := make([]*RangesModel, 20)
			for i := range objs {
				objs[i] = NewRangesModel()
			}
			_, err := orm.Objects[*RangesModel](db, RangesModelMeta).BulkCreate(ctx, objs)
			ormtest.AssertNoError(t, err)
			r := orm.NewRangeValue(todayDate, todayDate)
			for _, o := range objs {
				o.Dates = &r
			}
			_, err = orm.Objects[*RangesModel](db, RangesModelMeta).BulkUpdate(ctx, objs, []string{"dates"})
			ormtest.AssertNoError(t, err)
			got, err := orm.Objects[*RangesModel](db, RangesModelMeta).Filter(orm.KV{"dates": r}).Fetch(ctx)
			ormtest.AssertNoError(t, err)
			if len(got) != 20 {
				t.Fatalf("expected 20 rows, got %d", len(got))
			}
		})

		t.Run("OtherTypesArrayModel_ips", func(t *testing.T) {
			objs := make([]*OtherTypesArrayModel, 20)
			for i := range objs {
				objs[i] = NewOtherTypesArrayModel()
			}
			_, err := orm.Objects[*OtherTypesArrayModel](db, OtherTypesArrayModelMeta).BulkCreate(ctx, objs)
			ormtest.AssertNoError(t, err)
			for _, o := range objs {
				o.IPs = []string{"1.2.3.4"}
			}
			_, err = orm.Objects[*OtherTypesArrayModel](db, OtherTypesArrayModelMeta).BulkUpdate(ctx, objs, []string{"ips"})
			ormtest.AssertNoError(t, err)
			got, err := orm.Objects[*OtherTypesArrayModel](db, OtherTypesArrayModelMeta).Filter(orm.KV{"ips": []string{"1.2.3.4"}}).Fetch(ctx)
			ormtest.AssertNoError(t, err)
			if len(got) != 20 {
				t.Fatalf("expected 20 rows, got %d", len(got))
			}
		})

		t.Run("OtherTypesArrayModel_json", func(t *testing.T) {
			objs := make([]*OtherTypesArrayModel, 20)
			for i := range objs {
				objs[i] = NewOtherTypesArrayModel()
			}
			_, err := orm.Objects[*OtherTypesArrayModel](db, OtherTypesArrayModelMeta).BulkCreate(ctx, objs)
			ormtest.AssertNoError(t, err)
			for _, o := range objs {
				o.JSON = []map[string]any{{"a": "b"}}
			}
			_, err = orm.Objects[*OtherTypesArrayModel](db, OtherTypesArrayModelMeta).BulkUpdate(ctx, objs, []string{"json"})
			ormtest.AssertNoError(t, err)
			got, err := orm.Objects[*OtherTypesArrayModel](db, OtherTypesArrayModelMeta).Filter(orm.KV{"json": []map[string]any{{"a": "b"}}}).Fetch(ctx)
			ormtest.AssertNoError(t, err)
			if len(got) != 20 {
				t.Fatalf("expected 20 rows, got %d", len(got))
			}
		})
	})

	tc.RunCtx("BulkSaveTests/test_bulk_create", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		objs := make([]*OffByOneModel, 20)
		for i := range objs {
			objs[i] = NewOffByOneModel()
			objs[i].OneOff = 0
		}
		_, err := orm.Objects[*OffByOneModel](db, OffByOneModelMeta).BulkCreate(ctx, objs)
		ormtest.AssertNoError(t, err)
		all, err := orm.Objects[*OffByOneModel](db, OffByOneModelMeta).All().Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(all) != 20 {
			t.Fatalf("expected 20 rows, got %d", len(all))
		}
		for _, m := range all {
			if m.OneOff != 1 {
				t.Fatalf("expected one_off=1, got %d", m.OneOff)
			}
		}
	})
}
