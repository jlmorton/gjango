package async

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

func seedAsyncQuerySetData(t *testing.T, ctx context.Context, db *conn.DB) (s1, s2, s3 *SimpleModel, r1, r2, r3 *RelatedModel) {
	t.Helper()
	var err error
	s1, err = SimpleModelObjects(db).Create(ctx, orm.KV{
		"field":   1,
		"created": time.Date(2022, 1, 1, 0, 0, 0, 0, time.UTC),
	})
	ormtest.AssertNoError(t, err)
	s2, err = SimpleModelObjects(db).Create(ctx, orm.KV{
		"field":   2,
		"created": time.Date(2022, 1, 1, 0, 0, 1, 0, time.UTC),
	})
	ormtest.AssertNoError(t, err)
	s3, err = SimpleModelObjects(db).Create(ctx, orm.KV{
		"field":   3,
		"created": time.Date(2022, 1, 1, 0, 0, 2, 0, time.UTC),
	})
	ormtest.AssertNoError(t, err)
	r1, err = RelatedModelObjects(db).Create(ctx, orm.KV{"simple": s1})
	ormtest.AssertNoError(t, err)
	r2, err = RelatedModelObjects(db).Create(ctx, orm.KV{"simple": s2})
	ormtest.AssertNoError(t, err)
	r3, err = RelatedModelObjects(db).Create(ctx, orm.KV{"simple": s3})
	ormtest.AssertNoError(t, err)
	return
}

func TestAsyncQuerySet(t *testing.T) {
	suite := ormtest.NewSuite(t, ormtest.Config{Registry: newAsyncRegistry()})

	suite.RunTestCase("AsyncQuerySetTest/test_async_iteration", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		s1, s2, s3, _, _, _ := seedAsyncQuerySetData(t, ctx, db)

		var results []*SimpleModel
		for out := range SimpleModelObjects(db).OrderBy("pk").AIterator(ctx) {
			ormtest.AssertNoError(t, out.Err)
			results = append(results, out.Value)
		}
		ormtest.AssertModelsEqual(t, results, []*SimpleModel{s1, s2, s3})

		// Verify context cancellation propagation on AIterator and Await.
		cancelCtx, cancel := context.WithCancel(ctx)
		cancel()
		_, err := SimpleModelObjects(db).OrderBy("pk").AFetch(cancelCtx).Await(cancelCtx)
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("expected context.Canceled, got %v", err)
		}
	})

	suite.RunTestCase("AsyncQuerySetTest/test_aiterator", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		s1, s2, s3, _, _, _ := seedAsyncQuerySetData(t, ctx, db)

		var results []*SimpleModel
		for out := range SimpleModelObjects(db).AIterator(ctx) {
			ormtest.AssertNoError(t, out.Err)
			results = append(results, out.Value)
		}
		ormtest.AssertModelsEqual(t, results, []*SimpleModel{s1, s2, s3}, false)
	})

	suite.RunTestCase("AsyncQuerySetTest/test_aiterator_prefetch_related", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, _, _, r1, r2, r3 := seedAsyncQuerySetData(t, ctx, db)

		qs := SimpleModelObjects(db).PrefetchRelated(
			orm.Prefetch("relatedmodel_set").WithToAttr("prefetched_relatedmodel"),
		)
		var results [][]orm.Model
		for out := range qs.AIterator(ctx) {
			ormtest.AssertNoError(t, out.Err)
			pref, ok := out.Value.State().Prefetched("prefetched_relatedmodel")
			if !ok {
				t.Fatalf("missing prefetched_relatedmodel on SimpleModel %v", out.Value.PK())
			}
			results = append(results, pref)
		}
		expected := [][]orm.Model{{r1}, {r2}, {r3}}
		if len(results) != len(expected) {
			t.Fatalf("expected %d prefetched groups, got %d", len(expected), len(results))
		}
		used := make([]bool, len(expected))
		for _, gotGroup := range results {
			matched := false
			for j, expGroup := range expected {
				if !used[j] && len(gotGroup) == len(expGroup) && orm.Equal(gotGroup[0], expGroup[0]) {
					used[j] = true
					matched = true
					break
				}
			}
			if !matched {
				t.Fatalf("unexpected prefetched group %v", gotGroup)
			}
		}
	})

	suite.RunTestCase("AsyncQuerySetTest/test_aiterator_invalid_chunk_size", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedAsyncQuerySetData(t, ctx, db)

		for _, size := range []int{0, -1} {
			var gotErr error
			for out := range SimpleModelObjects(db).AIterator(ctx, size) {
				if out.Err != nil {
					gotErr = out.Err
					break
				}
			}
			if gotErr == nil || !strings.Contains(gotErr.Error(), "Chunk size must be strictly positive.") {
				t.Fatalf("size=%d: expected 'Chunk size must be strictly positive.', got %v", size, gotErr)
			}
		}
	})

	suite.RunTestCase("AsyncQuerySetTest/test_acount", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedAsyncQuerySetData(t, ctx, db)

		cnt, err := SimpleModelObjects(db).ACount(ctx).Await(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 3 {
			t.Fatalf("expected count=3, got %d", cnt)
		}
	})

	suite.RunTestCase("AsyncQuerySetTest/test_acount_cached_result", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedAsyncQuerySetData(t, ctx, db)

		qs := SimpleModelObjects(db).All()
		_, err := qs.AFetch(ctx).Await(ctx)
		ormtest.AssertNoError(t, err)

		cnt, err := qs.ACount(ctx).Await(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 3 {
			t.Fatalf("expected count=3, got %d", cnt)
		}

		_, err = SimpleModelObjects(db).ACreate(ctx, orm.KV{
			"field":   4,
			"created": time.Date(2022, 1, 1, 0, 0, 0, 0, time.UTC),
		}).Await(ctx)
		ormtest.AssertNoError(t, err)

		cnt, err = qs.ACount(ctx).Await(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 3 {
			t.Fatalf("expected cached count=3, got %d", cnt)
		}
	})

	suite.RunTestCase("AsyncQuerySetTest/test_aget", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		s1, _, _, _, _, _ := seedAsyncQuerySetData(t, ctx, db)

		inst, err := SimpleModelObjects(db).AGet(ctx, orm.KV{"field": 1}).Await(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, []*SimpleModel{inst}, []*SimpleModel{s1})
	})

	suite.RunTestCase("AsyncQuerySetTest/test_acreate", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedAsyncQuerySetData(t, ctx, db)

		_, err := SimpleModelObjects(db).ACreate(ctx, orm.KV{"field": 4}).Await(ctx)
		ormtest.AssertNoError(t, err)
		cnt, err := SimpleModelObjects(db).ACount(ctx).Await(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 4 {
			t.Fatalf("expected count=4, got %d", cnt)
		}
	})

	suite.RunTestCase("AsyncQuerySetTest/test_aget_or_create", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedAsyncQuerySetData(t, ctx, db)

		res, err := SimpleModelObjects(db).AGetOrCreate(ctx, orm.KV{"field": 4}).Await(ctx)
		ormtest.AssertNoError(t, err)
		if !res.Created || res.Object == nil || res.Object.Field != 4 {
			t.Fatalf("unexpected GetOrCreateResult: %+v", res)
		}
		cnt, err := SimpleModelObjects(db).ACount(ctx).Await(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 4 {
			t.Fatalf("expected count=4, got %d", cnt)
		}
	})

	suite.RunTestCase("AsyncQuerySetTest/test_aupdate_or_create", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		s1, _, _, _, _, _ := seedAsyncQuerySetData(t, ctx, db)

		res, err := SimpleModelObjects(db).AUpdateOrCreate(ctx, orm.KV{"id": s1.ID}, orm.WithDefaults(orm.KV{"field": 2})).Await(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, []*SimpleModel{res.Object}, []*SimpleModel{s1})
		if res.Object.Field != 2 || res.Created {
			t.Fatalf("expected updated field=2 created=false, got %+v", res)
		}

		res, err = SimpleModelObjects(db).AUpdateOrCreate(ctx, orm.KV{"field": 4}).Await(ctx)
		ormtest.AssertNoError(t, err)
		if !res.Created {
			t.Fatalf("expected created=true")
		}
		cnt, err := SimpleModelObjects(db).ACount(ctx).Await(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 4 {
			t.Fatalf("expected count=4, got %d", cnt)
		}

		res, err = SimpleModelObjects(db).AUpdateOrCreate(
			ctx,
			orm.KV{"field": 5},
			orm.WithDefaults(orm.KV{"field": 7}),
			orm.WithCreateDefaults(orm.KV{"field": 6}),
		).Await(ctx)
		ormtest.AssertNoError(t, err)
		if !res.Created || res.Object.Field != 6 {
			t.Fatalf("expected created=true field=6, got %+v", res)
		}
		cnt, err = SimpleModelObjects(db).ACount(ctx).Await(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 5 {
			t.Fatalf("expected count=5, got %d", cnt)
		}
	})

	suite.RunTestCase("AsyncQuerySetTest/test_abulk_create", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		if !db.Backend().Features().HasBulkInsert() {
			t.Skip("backend does not support has_bulk_insert")
		}
		seedAsyncQuerySetData(t, ctx, db)

		instances := make([]*SimpleModel, 10)
		for i := range instances {
			m := NewSimpleModel()
			m.Field = int64(i)
			instances[i] = m
		}
		res, err := SimpleModelObjects(db).ABulkCreate(ctx, instances).Await(ctx)
		ormtest.AssertNoError(t, err)
		if len(res) != 10 {
			t.Fatalf("expected 10 created rows, got %d", len(res))
		}
	})

	suite.RunTestCase("AsyncQuerySetTest/test_update_conflicts_unique_field_unsupported", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		feat := db.Backend().Features()
		if !feat.HasBulkInsert() || !feat.SupportsUpdateConflicts() {
			t.Skip("backend does not support has_bulk_insert and supports_update_conflicts")
		}
		if feat.SupportsUpdateConflictsWithTarget() {
			t.Skip("backend supports supports_update_conflicts_with_target")
		}
		m1, m2 := NewSimpleModel(), NewSimpleModel()
		m1.Field, m2.Field = 1, 2
		_, err := SimpleModelObjects(db).ABulkCreate(
			ctx,
			[]*SimpleModel{m1, m2},
			orm.WithUpdateConflicts([]string{"field"}, "created"),
		).Await(ctx)
		if !errors.Is(err, dberr.ErrNotSupported) {
			t.Fatalf("expected NotSupportedError, got %v", err)
		}
	})

	suite.RunTestCase("AsyncQuerySetTest/test_abulk_update", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		s1, s2, s3, _, _, _ := seedAsyncQuerySetData(t, ctx, db)

		var instances []*SimpleModel
		for out := range SimpleModelObjects(db).All().AIterator(ctx) {
			ormtest.AssertNoError(t, out.Err)
			out.Value.Field *= 10
			instances = append(instances, out.Value)
		}
		_, err := SimpleModelObjects(db).ABulkUpdate(ctx, instances, []string{"field"}).Await(ctx)
		ormtest.AssertNoError(t, err)

		type pair struct {
			pk    int64
			field int64
		}
		var got []pair
		for out := range SimpleModelObjects(db).All().AIterator(ctx) {
			ormtest.AssertNoError(t, out.Err)
			got = append(got, pair{pk: out.Value.ID, field: out.Value.Field})
		}
		expected := []pair{{s1.ID, 10}, {s2.ID, 20}, {s3.ID, 30}}
		ormtest.AssertValuesEqual(t, got, expected, false)
	})

	suite.RunTestCase("AsyncQuerySetTest/test_ain_bulk", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		s1, s2, s3, _, _, _ := seedAsyncQuerySetData(t, ctx, db)

		res, err := SimpleModelObjects(db).AInBulk(ctx, nil).Await(ctx)
		ormtest.AssertNoError(t, err)
		expAll := map[any]*SimpleModel{s1.ID: s1, s2.ID: s2, s3.ID: s3}
		if len(res) != len(expAll) || !orm.Equal(res[s1.ID], s1) || !orm.Equal(res[s2.ID], s2) || !orm.Equal(res[s3.ID], s3) {
			t.Fatalf("unexpected AInBulk() result: %v", res)
		}

		res, err = SimpleModelObjects(db).AInBulk(ctx, []any{s2.ID}).Await(ctx)
		ormtest.AssertNoError(t, err)
		if len(res) != 1 || !orm.Equal(res[s2.ID], s2) {
			t.Fatalf("unexpected AInBulk([s2.pk]) result: %v", res)
		}

		res, err = SimpleModelObjects(db).AInBulk(ctx, []any{s2.ID}, "id").Await(ctx)
		ormtest.AssertNoError(t, err)
		if len(res) != 1 || !orm.Equal(res[s2.ID], s2) {
			t.Fatalf("unexpected AInBulk([s2.pk], 'id') result: %v", res)
		}
	})

	suite.RunTestCase("AsyncQuerySetTest/test_alatest", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		s1, _, s3, _, _, _ := seedAsyncQuerySetData(t, ctx, db)

		inst, err := SimpleModelObjects(db).ALatest(ctx, "created").Await(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, []*SimpleModel{inst}, []*SimpleModel{s3})

		inst, err = SimpleModelObjects(db).ALatest(ctx, "-created").Await(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, []*SimpleModel{inst}, []*SimpleModel{s1})
	})

	suite.RunTestCase("AsyncQuerySetTest/test_aearliest", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		s1, _, s3, _, _, _ := seedAsyncQuerySetData(t, ctx, db)

		inst, err := SimpleModelObjects(db).AEarliest(ctx, "created").Await(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, []*SimpleModel{inst}, []*SimpleModel{s1})

		inst, err = SimpleModelObjects(db).AEarliest(ctx, "-created").Await(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, []*SimpleModel{inst}, []*SimpleModel{s3})
	})

	suite.RunTestCase("AsyncQuerySetTest/test_afirst", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		s1, _, _, _, _, _ := seedAsyncQuerySetData(t, ctx, db)

		inst, err := SimpleModelObjects(db).AFirst(ctx).Await(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, []*SimpleModel{inst}, []*SimpleModel{s1})

		inst, err = SimpleModelObjects(db).Filter(orm.KV{"field": 4}).AFirst(ctx).Await(ctx)
		ormtest.AssertNoError(t, err)
		if inst != nil {
			t.Fatalf("expected nil, got %v", inst)
		}
	})

	suite.RunTestCase("AsyncQuerySetTest/test_alast", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, _, s3, _, _, _ := seedAsyncQuerySetData(t, ctx, db)

		inst, err := SimpleModelObjects(db).ALast(ctx).Await(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, []*SimpleModel{inst}, []*SimpleModel{s3})

		inst, err = SimpleModelObjects(db).Filter(orm.KV{"field": 4}).ALast(ctx).Await(ctx)
		ormtest.AssertNoError(t, err)
		if inst != nil {
			t.Fatalf("expected nil, got %v", inst)
		}
	})

	suite.RunTestCase("AsyncQuerySetTest/test_aaggregate", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedAsyncQuerySetData(t, ctx, db)

		total, err := SimpleModelObjects(db).AAggregate(ctx, map[string]orm.Expression{"total": orm.Sum("field")}).Await(ctx)
		ormtest.AssertNoError(t, err)
		if !reflect.DeepEqual(total, map[string]any{"total": int64(6)}) {
			t.Fatalf("expected map[total:6], got %#v", total)
		}
	})

	suite.RunTestCase("AsyncQuerySetTest/test_aexists", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedAsyncQuerySetData(t, ctx, db)

		ok, err := SimpleModelObjects(db).Filter(orm.KV{"field": 1}).AExists(ctx).Await(ctx)
		ormtest.AssertNoError(t, err)
		if !ok {
			t.Fatal("expected exists=true")
		}

		ok, err = SimpleModelObjects(db).Filter(orm.KV{"field": 4}).AExists(ctx).Await(ctx)
		ormtest.AssertNoError(t, err)
		if ok {
			t.Fatal("expected exists=false")
		}
	})

	suite.RunTestCase("AsyncQuerySetTest/test_acontains", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		s1, _, s3, _, _, _ := seedAsyncQuerySetData(t, ctx, db)

		ok, err := SimpleModelObjects(db).AContains(ctx, s1).Await(ctx)
		ormtest.AssertNoError(t, err)
		if !ok {
			t.Fatal("expected contains(s1)=true")
		}

		missing := &SimpleModel{ID: s3.ID + 1, Field: 4}
		ok, err = SimpleModelObjects(db).AContains(ctx, missing).Await(ctx)
		ormtest.AssertNoError(t, err)
		if ok {
			t.Fatal("expected contains(missing)=false")
		}
	})

	suite.RunTestCase("AsyncQuerySetTest/test_aupdate", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedAsyncQuerySetData(t, ctx, db)

		_, err := SimpleModelObjects(db).AUpdate(ctx, orm.KV{"field": 99}).Await(ctx)
		ormtest.AssertNoError(t, err)

		for out := range SimpleModelObjects(db).All().AIterator(ctx) {
			ormtest.AssertNoError(t, out.Err)
			if out.Value.Field != 99 {
				t.Fatalf("expected field=99, got %d", out.Value.Field)
			}
		}
	})

	suite.RunTestCase("AsyncQuerySetTest/test_adelete", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		s1, _, s3, _, _, _ := seedAsyncQuerySetData(t, ctx, db)

		_, err := SimpleModelObjects(db).Filter(orm.KV{"field": 2}).ADelete(ctx).Await(ctx)
		ormtest.AssertNoError(t, err)

		var got []*SimpleModel
		for out := range SimpleModelObjects(db).All().AIterator(ctx) {
			ormtest.AssertNoError(t, out.Err)
			got = append(got, out.Value)
		}
		ormtest.AssertModelsEqual(t, got, []*SimpleModel{s1, s3}, false)
	})

	suite.RunTestCase("AsyncQuerySetTest/test_aexplain", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedAsyncQuerySetData(t, ctx, db)

		formats := []string{""}
		if db.Backend().Vendor() == "postgresql" {
			formats = []string{"", "TEXT", "JSON", "XML", "YAML"}
		}
		for _, format := range formats {
			var opts []orm.ExplainOption
			if format != "" {
				opts = append(opts, orm.WithExplainFormat(format))
			}
			res, err := SimpleModelObjects(db).Filter(orm.KV{"field": 1}).AExplain(ctx, opts...).Await(ctx)
			ormtest.AssertNoError(t, err)
			if res == "" {
				t.Fatalf("format=%q: expected non-empty explain output", format)
			}
			switch strings.ToLower(format) {
			case "xml":
				var doc any
				if err := xml.Unmarshal([]byte(res), &doc); err != nil {
					t.Fatalf("QuerySet.AExplain() XML invalid: %v\noutput:\n%s", err, res)
				}
			case "json":
				var parsed any
				if err := json.Unmarshal([]byte(res), &parsed); err != nil {
					t.Fatalf("QuerySet.AExplain() JSON invalid: %v\noutput:\n%s", err, res)
				}
			}
		}
	})

	suite.RunTestCase("AsyncQuerySetTest/test_raw", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		s1, _, _, _, _, _ := seedAsyncQuerySetData(t, ctx, db)

		sqlStr := "SELECT id, field FROM async_simplemodel WHERE created=" + db.Backend().Operations().Placeholder(1)
		rqs := SimpleModelObjects(db).Raw(sqlStr, s1.Created)
		var got []*SimpleModel
		for out := range rqs.AIterator(ctx) {
			ormtest.AssertNoError(t, out.Err)
			got = append(got, out.Value)
		}
		ormtest.AssertModelsEqual(t, got, []*SimpleModel{s1})
	})
}
