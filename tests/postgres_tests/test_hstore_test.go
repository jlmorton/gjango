package postgres_tests

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

// TestHStore ports postgres_tests/test_hstore.py (55 tests).
func TestHStore(t *testing.T) {
	suite := setupPostgresSuite(t)
	tc := suite.TestCase(t)

	// =========================================================================
	// SimpleTests (5)
	// =========================================================================

	tc.RunCtx("SimpleTests/test_save_load_success", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		val := map[string]any{"a": "b"}
		inst := NewHStoreModel()
		inst.Field = val
		ormtest.AssertNoError(t, orm.Save(ctx, db, inst))
		reloaded, err := orm.Objects[*HStoreModel](db, HStoreModelMeta).Get(ctx)
		ormtest.AssertNoError(t, err)
		if !reflect.DeepEqual(reloaded.Field, val) {
			t.Fatalf("got %v, want %v", reloaded.Field, val)
		}
	})

	tc.RunCtx("SimpleTests/test_null", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		inst := NewHStoreModel()
		inst.Field = nil
		ormtest.AssertNoError(t, orm.Save(ctx, db, inst))
		reloaded, err := orm.Objects[*HStoreModel](db, HStoreModelMeta).Get(ctx)
		ormtest.AssertNoError(t, err)
		if reloaded.Field != nil {
			t.Fatalf("expected nil, got %v", reloaded.Field)
		}
	})

	tc.RunCtx("SimpleTests/test_value_null", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		val := map[string]any{"a": nil}
		inst := NewHStoreModel()
		inst.Field = val
		ormtest.AssertNoError(t, orm.Save(ctx, db, inst))
		reloaded, err := orm.Objects[*HStoreModel](db, HStoreModelMeta).Get(ctx)
		ormtest.AssertNoError(t, err)
		if !reflect.DeepEqual(reloaded.Field, val) {
			t.Fatalf("got %v, want %v", reloaded.Field, val)
		}
	})

	tc.RunCtx("SimpleTests/test_key_val_cast_to_string", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		val := map[string]any{"a": 1, "b": "B", "2": "c", "ï": "ê"}
		want := map[string]any{"a": "1", "b": "B", "2": "c", "ï": "ê"}
		_, err := orm.Objects[*HStoreModel](db, HStoreModelMeta).Create(ctx, orm.KV{"field": val})
		ormtest.AssertNoError(t, err)
		inst, err := orm.Objects[*HStoreModel](db, HStoreModelMeta).Get(ctx)
		ormtest.AssertNoError(t, err)
		if !reflect.DeepEqual(inst.Field, want) {
			t.Fatalf("got %v, want %v", inst.Field, want)
		}
		inst, err = orm.Objects[*HStoreModel](db, HStoreModelMeta).Get(ctx, orm.KV{"field__a": 1})
		ormtest.AssertNoError(t, err)
		if !reflect.DeepEqual(inst.Field, want) {
			t.Fatalf("got %v, want %v", inst.Field, want)
		}
		inst, err = orm.Objects[*HStoreModel](db, HStoreModelMeta).Get(ctx, orm.KV{"field__has_keys": []any{2, "a", "ï"}})
		ormtest.AssertNoError(t, err)
		if !reflect.DeepEqual(inst.Field, want) {
			t.Fatalf("got %v, want %v", inst.Field, want)
		}
	})

	tc.RunCtx("SimpleTests/test_array_field", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		val := []map[string]any{
			{"a": 1, "b": "B", "2": "c", "ï": "ê"},
			{"a": 1, "b": "B", "2": "c", "ï": "ê"},
		}
		want := []map[string]any{
			{"a": "1", "b": "B", "2": "c", "ï": "ê"},
			{"a": "1", "b": "B", "2": "c", "ï": "ê"},
		}
		inst, err := orm.Objects[*HStoreModel](db, HStoreModelMeta).Create(ctx, orm.KV{"array_field": val})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, orm.RefreshFromDB(ctx, db, inst))
		if !reflect.DeepEqual(inst.ArrayField, want) {
			t.Fatalf("got %v, want %v", inst.ArrayField, want)
		}
	})

	// =========================================================================
	// TestQuerying (28)
	// =========================================================================

	seedQuerying := func(t *testing.T, ctx context.Context, db *conn.DB) []*HStoreModel {
		t.Helper()
		specs := []map[string]any{
			{"a": "b"},
			{"a": "b", "c": "d"},
			{"c": "d"},
			{},
			nil,
			{"cat": "TigrOu", "breed": "birman"},
			{"cat": "minou", "breed": "ragdoll"},
			{"cat": "kitty", "breed": "Persian"},
			{"cat": "Kit Kat", "breed": "persian"},
		}
		objs := make([]*HStoreModel, len(specs))
		for i, sp := range specs {
			o := NewHStoreModel()
			o.Field = sp
			objs[i] = o
		}
		res, err := orm.Objects[*HStoreModel](db, HStoreModelMeta).BulkCreate(ctx, objs)
		ormtest.AssertNoError(t, err)
		return res
	}

	assertObjsEqual := func(t *testing.T, ctx context.Context, qs *orm.QuerySet[*HStoreModel], want []*HStoreModel) {
		t.Helper()
		got, err := qs.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(got) != len(want) {
			t.Fatalf("expected %d rows, got %d", len(want), len(got))
		}
		gotIDs := make([]int64, len(got))
		wantIDs := make([]int64, len(want))
		for i := range got {
			gotIDs[i] = got[i].ID
			wantIDs[i] = want[i].ID
		}
		sort.Slice(gotIDs, func(i, j int) bool { return gotIDs[i] < gotIDs[j] })
		sort.Slice(wantIDs, func(i, j int) bool { return wantIDs[i] < wantIDs[j] })
		if !reflect.DeepEqual(gotIDs, wantIDs) {
			t.Fatalf("got IDs %v, want %v", gotIDs, wantIDs)
		}
	}

	tc.RunCtx("TestQuerying/test_exact", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		objs := seedQuerying(t, ctx, db)
		assertObjsEqual(t, ctx, orm.Objects[*HStoreModel](db, HStoreModelMeta).Filter(orm.KV{"field__exact": map[string]any{"a": "b"}}), objs[:1])
	})

	tc.RunCtx("TestQuerying/test_contained_by", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		objs := seedQuerying(t, ctx, db)
		assertObjsEqual(t, ctx, orm.Objects[*HStoreModel](db, HStoreModelMeta).Filter(orm.KV{"field__contained_by": map[string]any{"a": "b", "c": "d"}}), objs[:4])
	})

	tc.RunCtx("TestQuerying/test_contains", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		objs := seedQuerying(t, ctx, db)
		assertObjsEqual(t, ctx, orm.Objects[*HStoreModel](db, HStoreModelMeta).Filter(orm.KV{"field__contains": map[string]any{"a": "b"}}), objs[:2])
	})

	tc.RunCtx("TestQuerying/test_in_generator", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		objs := seedQuerying(t, ctx, db)
		assertObjsEqual(t, ctx, orm.Objects[*HStoreModel](db, HStoreModelMeta).Filter(orm.KV{"field__in": []map[string]any{{"a": "b"}}}), objs[:1])
	})

	tc.RunCtx("TestQuerying/test_has_key", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		objs := seedQuerying(t, ctx, db)
		assertObjsEqual(t, ctx, orm.Objects[*HStoreModel](db, HStoreModelMeta).Filter(orm.KV{"field__has_key": "c"}), objs[1:3])
	})

	tc.RunCtx("TestQuerying/test_has_keys", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		objs := seedQuerying(t, ctx, db)
		assertObjsEqual(t, ctx, orm.Objects[*HStoreModel](db, HStoreModelMeta).Filter(orm.KV{"field__has_keys": []string{"a", "c"}}), objs[1:2])
	})

	tc.RunCtx("TestQuerying/test_has_any_keys", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		objs := seedQuerying(t, ctx, db)
		assertObjsEqual(t, ctx, orm.Objects[*HStoreModel](db, HStoreModelMeta).Filter(orm.KV{"field__has_any_keys": []string{"a", "c"}}), objs[:3])
	})

	tc.RunCtx("TestQuerying/test_key_transform", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		objs := seedQuerying(t, ctx, db)
		assertObjsEqual(t, ctx, orm.Objects[*HStoreModel](db, HStoreModelMeta).Filter(orm.KV{"field__a": "b"}), objs[:2])
	})

	tc.RunCtx("TestQuerying/test_key_transform_raw_expression", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		objs := seedQuerying(t, ctx, db)
		expr := orm.NewRawSQL("?::hstore", []any{"x => b, y => c"})
		assertObjsEqual(t, ctx, orm.Objects[*HStoreModel](db, HStoreModelMeta).Filter(orm.KV{"field__a": orm.NewHStoreKeyTransform("x", expr)}), objs[:2])
	})

	tc.RunCtx("TestQuerying/test_key_transform_annotation", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		seedQuerying(t, ctx, db)
		vals, err := orm.Objects[*HStoreModel](db, HStoreModelMeta).
			Annotate(map[string]orm.Expression{"a": orm.F("field__a")}).
			ValuesListFlat(ctx, "a")
		ormtest.AssertNoError(t, err)
		bCount, nilCount := 0, 0
		for _, v := range vals {
			if v == nil {
				nilCount++
			} else if v == "b" {
				bCount++
			} else {
				t.Fatalf("unexpected annotated value: %v", v)
			}
		}
		if bCount != 2 || nilCount != 7 {
			t.Fatalf("got bCount=%d nilCount=%d, want 2 and 7", bCount, nilCount)
		}
	})

	tc.RunCtx("TestQuerying/test_keys", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		objs := seedQuerying(t, ctx, db)
		assertObjsEqual(t, ctx, orm.Objects[*HStoreModel](db, HStoreModelMeta).Filter(orm.KV{"field__keys": []string{"a"}}), objs[:1])
	})

	tc.RunCtx("TestQuerying/test_values", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		objs := seedQuerying(t, ctx, db)
		assertObjsEqual(t, ctx, orm.Objects[*HStoreModel](db, HStoreModelMeta).Filter(orm.KV{"field__values": []string{"b"}}), objs[:1])
	})

	tc.RunCtx("TestQuerying/test_field_chaining_contains", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		objs := seedQuerying(t, ctx, db)
		assertObjsEqual(t, ctx, orm.Objects[*HStoreModel](db, HStoreModelMeta).Filter(orm.KV{"field__a__contains": "b"}), objs[:2])
	})

	tc.RunCtx("TestQuerying/test_field_chaining_icontains", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		objs := seedQuerying(t, ctx, db)
		assertObjsEqual(t, ctx, orm.Objects[*HStoreModel](db, HStoreModelMeta).Filter(orm.KV{"field__cat__icontains": "INo"}), objs[6:7])
	})

	tc.RunCtx("TestQuerying/test_field_chaining_startswith", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		objs := seedQuerying(t, ctx, db)
		assertObjsEqual(t, ctx, orm.Objects[*HStoreModel](db, HStoreModelMeta).Filter(orm.KV{"field__cat__startswith": "kit"}), objs[7:8])
	})

	tc.RunCtx("TestQuerying/test_field_chaining_istartswith", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		objs := seedQuerying(t, ctx, db)
		assertObjsEqual(t, ctx, orm.Objects[*HStoreModel](db, HStoreModelMeta).Filter(orm.KV{"field__cat__istartswith": "kit"}), objs[7:])
	})

	tc.RunCtx("TestQuerying/test_field_chaining_endswith", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		objs := seedQuerying(t, ctx, db)
		assertObjsEqual(t, ctx, orm.Objects[*HStoreModel](db, HStoreModelMeta).Filter(orm.KV{"field__cat__endswith": "ou"}), objs[6:7])
	})

	tc.RunCtx("TestQuerying/test_field_chaining_iendswith", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		objs := seedQuerying(t, ctx, db)
		assertObjsEqual(t, ctx, orm.Objects[*HStoreModel](db, HStoreModelMeta).Filter(orm.KV{"field__cat__iendswith": "ou"}), objs[5:7])
	})

	tc.RunCtx("TestQuerying/test_field_chaining_iexact", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		objs := seedQuerying(t, ctx, db)
		assertObjsEqual(t, ctx, orm.Objects[*HStoreModel](db, HStoreModelMeta).Filter(orm.KV{"field__breed__iexact": "persian"}), objs[7:])
	})

	tc.RunCtx("TestQuerying/test_field_chaining_regex", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		objs := seedQuerying(t, ctx, db)
		assertObjsEqual(t, ctx, orm.Objects[*HStoreModel](db, HStoreModelMeta).Filter(orm.KV{"field__cat__regex": `ou$`}), objs[6:7])
	})

	tc.RunCtx("TestQuerying/test_field_chaining_iregex", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		objs := seedQuerying(t, ctx, db)
		assertObjsEqual(t, ctx, orm.Objects[*HStoreModel](db, HStoreModelMeta).Filter(orm.KV{"field__cat__iregex": `oU$`}), objs[5:7])
	})

	tc.RunCtx("TestQuerying/test_order_by_field", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		seedQuerying(t, ctx, db)
		vals := []string{"637", "002", "042", "981"}
		more := make([]*HStoreModel, len(vals))
		for i, v := range vals {
			o, err := orm.Objects[*HStoreModel](db, HStoreModelMeta).Create(ctx, orm.KV{"field": map[string]any{"g": v}})
			ormtest.AssertNoError(t, err)
			more[i] = o
		}
		got, err := orm.Objects[*HStoreModel](db, HStoreModelMeta).Filter(orm.KV{"field__has_key": "g"}).OrderBy("field__g").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		wantOrder := []*HStoreModel{more[1], more[2], more[0], more[3]}
		if len(got) != len(wantOrder) {
			t.Fatalf("got %d rows, want %d", len(got), len(wantOrder))
		}
		for i := range got {
			if got[i].ID != wantOrder[i].ID {
				t.Fatalf("order mismatch at %d: got ID=%d, want ID=%d", i, got[i].ID, wantOrder[i].ID)
			}
		}
	})

	tc.RunCtx("TestQuerying/test_keys_contains", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		objs := seedQuerying(t, ctx, db)
		assertObjsEqual(t, ctx, orm.Objects[*HStoreModel](db, HStoreModelMeta).Filter(orm.KV{"field__keys__contains": []string{"a"}}), objs[:2])
	})

	tc.RunCtx("TestQuerying/test_values_overlap", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		objs := seedQuerying(t, ctx, db)
		assertObjsEqual(t, ctx, orm.Objects[*HStoreModel](db, HStoreModelMeta).Filter(orm.KV{"field__values__overlap": []string{"b", "d"}}), objs[:3])
	})

	tc.RunCtx("TestQuerying/test_key_isnull", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		objs := seedQuerying(t, ctx, db)
		extra, err := orm.Objects[*HStoreModel](db, HStoreModelMeta).Create(ctx, orm.KV{"field": map[string]any{"a": nil}})
		ormtest.AssertNoError(t, err)
		assertObjsEqual(t, ctx, orm.Objects[*HStoreModel](db, HStoreModelMeta).Filter(orm.KV{"field__a__isnull": true}), append(append([]*HStoreModel(nil), objs[2:9]...), extra))
		assertObjsEqual(t, ctx, orm.Objects[*HStoreModel](db, HStoreModelMeta).Filter(orm.KV{"field__a__isnull": false}), objs[:2])
	})

	tc.RunCtx("TestQuerying/test_usage_in_subquery", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		objs := seedQuerying(t, ctx, db)
		sub := orm.Objects[*HStoreModel](db, HStoreModelMeta).Filter(orm.KV{"field__a": "b"})
		assertObjsEqual(t, ctx, orm.Objects[*HStoreModel](db, HStoreModelMeta).Filter(orm.KV{"id__in": sub}), objs[:2])
	})

	tc.RunCtx("TestQuerying/test_key_sql_injection", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		seedQuerying(t, ctx, db)
		var exists bool
		queries := ormtest.CaptureQueries(t, db, func() {
			var err error
			exists, err = orm.Objects[*HStoreModel](db, HStoreModelMeta).Filter(orm.KV{
				"field__test' = 'a') OR 1 = 1 OR ('d": "x",
			}).Exists(ctx)
			ormtest.AssertNoError(t, err)
		})
		if exists {
			t.Fatal("expected exists=false for SQL injection attempt")
		}
		if len(queries) == 0 || !strings.Contains(queries[0].SQL, `."field" -> `) {
			t.Fatalf("expected HStore key lookup SQL, got %v", queries)
		}
	})

	tc.RunCtx("TestQuerying/test_obj_subquery_lookup", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		objs := seedQuerying(t, ctx, db)
		sub := orm.NewSubquery(orm.Objects[*HStoreModel](db, HStoreModelMeta).Filter(orm.KV{"pk": orm.OuterRef("pk")}).ValuesQuery("field").RawQuery())
		qs := orm.Objects[*HStoreModel](db, HStoreModelMeta).Annotate(map[string]orm.Expression{"value": sub}).Filter(orm.KV{"value__a": "b"})
		assertObjsEqual(t, ctx, qs, objs[:2])
	})

	// =========================================================================
	// TestChecks (2)
	// =========================================================================

	tc.RunCtx("TestChecks/test_invalid_default", func(t *testing.T, _ context.Context, _ *conn.DB) {
		f := orm.NewHStoreField("field", orm.WithDefault(map[string]any{}))
		msgs := f.Check()
		if len(msgs) != 1 || msgs[0].ID != "fields.E010" {
			t.Fatalf("expected [fields.E010], got %+v", msgs)
		}
		if !strings.Contains(msgs[0].Message, "HStoreField default should be a callable") {
			t.Fatalf("unexpected message: %s", msgs[0].Message)
		}
	})

	tc.RunCtx("TestChecks/test_valid_default", func(t *testing.T, _ context.Context, _ *conn.DB) {
		f := orm.NewHStoreField("field", orm.WithDefaultFunc(func() any { return map[string]any{} }))
		msgs := f.Check()
		if len(msgs) != 0 {
			t.Fatalf("expected 0 check messages, got %+v", msgs)
		}
	})

	// =========================================================================
	// TestSerialization (3)
	// =========================================================================

	serializationCases := []struct {
		fieldVal map[string]any
		arrVal   []map[string]any
	}{
		{map[string]any{"a": "b"}, []map[string]any{{"a": "b"}, {"b": "a"}}},
		{map[string]any{"все": "Трурль и Клапауций"}, []map[string]any{{"Трурль": "Клапауций"}, {"Клапауций": "Трурль"}}},
	}

	makeJSONFixture := func(t *testing.T, fv map[string]any, av []map[string]any) []byte {
		t.Helper()
		fvB, err := json.Marshal(fv)
		ormtest.AssertNoError(t, err)
		arrItems := make([]string, len(av))
		for i, item := range av {
			ib, err := json.Marshal(item)
			ormtest.AssertNoError(t, err)
			arrItems[i] = string(ib)
		}
		avB, err := json.Marshal(arrItems)
		ormtest.AssertNoError(t, err)
		payload := []map[string]any{{
			"model": "postgres_tests.hstoremodel",
			"pk":    nil,
			"fields": map[string]any{
				"field":       string(fvB),
				"array_field": string(avB),
			},
		}}
		out, err := json.Marshal(payload)
		ormtest.AssertNoError(t, err)
		return out
	}

	tc.RunCtx("TestSerialization/test_dumping", func(t *testing.T, _ context.Context, _ *conn.DB) {
		for _, c := range serializationCases {
			inst := NewHStoreModel()
			inst.Field = c.fieldVal
			inst.ArrayField = c.arrVal
			data, err := orm.Serialize("json", []orm.Model{inst}, orm.WithSerializerRegistry(pgRegistry))
			ormtest.AssertNoError(t, err)
			var gotAny, wantAny any
			ormtest.AssertNoError(t, json.Unmarshal([]byte(data), &gotAny))
			ormtest.AssertNoError(t, json.Unmarshal(makeJSONFixture(t, c.fieldVal, c.arrVal), &wantAny))
			if !reflect.DeepEqual(gotAny, wantAny) {
				t.Fatalf("serialized JSON mismatch:\ngot:  %s\nwant: %s", data, string(makeJSONFixture(t, c.fieldVal, c.arrVal)))
			}
		}
	})

	tc.RunCtx("TestSerialization/test_loading", func(t *testing.T, _ context.Context, _ *conn.DB) {
		for _, c := range serializationCases {
			raw := makeJSONFixture(t, c.fieldVal, c.arrVal)
			objs, err := orm.Deserialize("json", raw, orm.WithSerializerRegistry(pgRegistry))
			ormtest.AssertNoError(t, err)
			inst := objs[0].Object.(*HStoreModel)
			if !reflect.DeepEqual(inst.Field, c.fieldVal) {
				t.Fatalf("Field got %v, want %v", inst.Field, c.fieldVal)
			}
			if !reflect.DeepEqual(inst.ArrayField, c.arrVal) {
				t.Fatalf("ArrayField got %v, want %v", inst.ArrayField, c.arrVal)
			}
		}
	})

	tc.RunCtx("TestSerialization/test_roundtrip_with_null", func(t *testing.T, _ context.Context, _ *conn.DB) {
		for _, fv := range []map[string]any{
			{"a": "b", "c": nil},
			{"Енеїда": "Ти знаєш, він який суціга", "Зефір": nil},
		} {
			inst := NewHStoreModel()
			inst.Field = fv
			data, err := orm.Serialize("json", []orm.Model{inst}, orm.WithSerializerRegistry(pgRegistry))
			ormtest.AssertNoError(t, err)
			objs, err := orm.Deserialize("json", []byte(data), orm.WithSerializerRegistry(pgRegistry))
			ormtest.AssertNoError(t, err)
			reloaded := objs[0].Object.(*HStoreModel)
			if !reflect.DeepEqual(reloaded.Field, inst.Field) {
				t.Fatalf("roundtrip mismatch: got %v, want %v", reloaded.Field, inst.Field)
			}
		}
	})

	// =========================================================================
	// TestValidation (2)
	// =========================================================================

	tc.RunCtx("TestValidation/test_not_a_string", func(t *testing.T, _ context.Context, _ *conn.DB) {
		f := orm.NewHStoreField("")
		_, err := f.Clean(map[string]any{"a": 1}, nil)
		ormtest.AssertErrorIs(t, err, dberr.ErrValidation)
		var ve *dberr.ValidationError
		if !errors.As(err, &ve) || ve.Code != "not_a_string" {
			t.Fatalf("expected code not_a_string, got %v", err)
		}
		if !strings.Contains(ve.Message, "The value of \u201ca\u201d is not a string or null.") {
			t.Fatalf("unexpected message: %q", ve.Message)
		}
	})

	tc.RunCtx("TestValidation/test_none_allowed_as_value", func(t *testing.T, _ context.Context, _ *conn.DB) {
		f := orm.NewHStoreField("")
		cleaned, err := f.Clean(map[string]any{"a": nil}, nil)
		ormtest.AssertNoError(t, err)
		if !reflect.DeepEqual(cleaned, map[string]any{"a": nil}) {
			t.Fatalf("got %v, want {a: nil}", cleaned)
		}
	})

	// =========================================================================
	// TestFormField (9) - exercising ORM JSON parsing/cleaning/prep equivalents
	// =========================================================================

	tc.RunCtx("TestFormField/test_valid", func(t *testing.T, _ context.Context, _ *conn.DB) {
		f := orm.NewHStoreField("")
		v, err := f.GetPrepValue(`{"a": "b"}`)
		ormtest.AssertNoError(t, err)
		if !reflect.DeepEqual(v, map[string]any{"a": "b"}) {
			t.Fatalf("got %v", v)
		}
	})

	tc.RunCtx("TestFormField/test_invalid_json", func(t *testing.T, _ context.Context, _ *conn.DB) {
		f := orm.NewHStoreField("")
		_, err := f.GetPrepValue(`{"a": "b"`)
		ormtest.AssertErrorIs(t, err, dberr.ErrValidation)
	})

	tc.RunCtx("TestFormField/test_non_dict_json", func(t *testing.T, _ context.Context, _ *conn.DB) {
		f := orm.NewHStoreField("")
		_, err := f.GetPrepValue(`["a", "b", 1]`)
		ormtest.AssertErrorIs(t, err, dberr.ErrValidation)
	})

	tc.RunCtx("TestFormField/test_not_string_values", func(t *testing.T, _ context.Context, _ *conn.DB) {
		f := orm.NewHStoreField("")
		v, err := f.GetPrepValue(`{"a": 1}`)
		ormtest.AssertNoError(t, err)
		if !reflect.DeepEqual(v, map[string]any{"a": "1"}) {
			t.Fatalf("got %v", v)
		}
	})

	tc.RunCtx("TestFormField/test_none_value", func(t *testing.T, _ context.Context, _ *conn.DB) {
		f := orm.NewHStoreField("")
		v, err := f.GetPrepValue(`{"a": null}`)
		ormtest.AssertNoError(t, err)
		if !reflect.DeepEqual(v, map[string]any{"a": nil}) {
			t.Fatalf("got %v", v)
		}
	})

	tc.RunCtx("TestFormField/test_empty", func(t *testing.T, _ context.Context, _ *conn.DB) {
		f := orm.NewHStoreField("", orm.WithBlank())
		v, err := f.GetPrepValue("")
		ormtest.AssertNoError(t, err)
		if !reflect.DeepEqual(v, map[string]any{}) {
			t.Fatalf("got %v", v)
		}
	})

	tc.RunCtx("TestFormField/test_model_field_formfield", func(t *testing.T, _ context.Context, _ *conn.DB) {
		f := orm.NewHStoreField("")
		if f.InternalType() != "HStoreField" {
			t.Fatalf("got %q", f.InternalType())
		}
	})

	tc.RunCtx("TestFormField/test_field_has_changed", func(t *testing.T, _ context.Context, _ *conn.DB) {
		f := orm.NewHStoreField("")
		a, err := f.GetPrepValue(`{"a": 1}`)
		ormtest.AssertNoError(t, err)
		b, err := f.GetPrepValue(map[string]any{"a": 1})
		ormtest.AssertNoError(t, err)
		c, err := f.GetPrepValue(`{"a": 2}`)
		ormtest.AssertNoError(t, err)
		if !reflect.DeepEqual(a, b) || reflect.DeepEqual(a, c) {
			t.Fatalf("expected a==b and a!=c: a=%v b=%v c=%v", a, b, c)
		}
	})

	tc.RunCtx("TestFormField/test_prepare_value", func(t *testing.T, _ context.Context, _ *conn.DB) {
		f := orm.NewHStoreField("")
		s, err := f.SerializeValue(map[string]any{"aira_maplayer": "Αρδευτικό δίκτυο"})
		ormtest.AssertNoError(t, err)
		if s != `{"aira_maplayer": "Αρδευτικό δίκτυο"}` && s != `{"aira_maplayer":"Αρδευτικό δίκτυο"}` {
			t.Fatalf("unexpected serialized string: %q", s)
		}
	})

	// =========================================================================
	// TestValidator (6)
	// =========================================================================

	tc.RunCtx("TestValidator/test_simple_valid", func(t *testing.T, _ context.Context, _ *conn.DB) {
		v := orm.NewKeysValidator([]string{"a", "b"}, false, nil)
		ormtest.AssertNoError(t, v.Validate(map[string]any{"a": "foo", "b": "bar", "c": "baz"}))
	})

	tc.RunCtx("TestValidator/test_missing_keys", func(t *testing.T, _ context.Context, _ *conn.DB) {
		v := orm.NewKeysValidator([]string{"a", "b"}, false, nil)
		err := v.Validate(map[string]any{"a": "foo", "c": "baz"})
		ormtest.AssertErrorIs(t, err, dberr.ErrValidation)
		var ve *dberr.ValidationError
		if !errors.As(err, &ve) || ve.Code != "missing_keys" || ve.Message != "Some keys were missing: b" {
			t.Fatalf("got %v", err)
		}
	})

	tc.RunCtx("TestValidator/test_strict_valid", func(t *testing.T, _ context.Context, _ *conn.DB) {
		v := orm.NewKeysValidator([]string{"a", "b"}, true, nil)
		ormtest.AssertNoError(t, v.Validate(map[string]any{"a": "foo", "b": "bar"}))
	})

	tc.RunCtx("TestValidator/test_extra_keys", func(t *testing.T, _ context.Context, _ *conn.DB) {
		v := orm.NewKeysValidator([]string{"a", "b"}, true, nil)
		err := v.Validate(map[string]any{"a": "foo", "b": "bar", "c": "baz"})
		ormtest.AssertErrorIs(t, err, dberr.ErrValidation)
		var ve *dberr.ValidationError
		if !errors.As(err, &ve) || ve.Code != "extra_keys" || ve.Message != "Some unknown keys were provided: c" {
			t.Fatalf("got %v", err)
		}
	})

	tc.RunCtx("TestValidator/test_custom_messages", func(t *testing.T, _ context.Context, _ *conn.DB) {
		v := orm.NewKeysValidator([]string{"a", "b"}, true, map[string]string{"missing_keys": "Foobar"})
		err := v.Validate(map[string]any{"a": "foo", "c": "baz"})
		var ve *dberr.ValidationError
		if !errors.As(err, &ve) || ve.Code != "missing_keys" || ve.Message != "Foobar" {
			t.Fatalf("got %v", err)
		}
		err = v.Validate(map[string]any{"a": "foo", "b": "bar", "c": "baz"})
		if !errors.As(err, &ve) || ve.Code != "extra_keys" || ve.Message != "Some unknown keys were provided: c" {
			t.Fatalf("got %v", err)
		}
	})

	tc.RunCtx("TestValidator/test_deconstruct", func(t *testing.T, _ context.Context, _ *conn.DB) {
		msgs := map[string]string{"missing_keys": "Foobar"}
		v := orm.NewKeysValidator([]string{"a", "b"}, true, msgs)
		path, args, kwargs := v.Deconstruct()
		if path != "django.contrib.postgres.validators.KeysValidator" {
			t.Fatalf("path=%q", path)
		}
		if len(args) != 0 {
			t.Fatalf("args=%v", args)
		}
		if !reflect.DeepEqual(kwargs["keys"], []string{"a", "b"}) || kwargs["strict"] != true || !reflect.DeepEqual(kwargs["messages"], msgs) {
			t.Fatalf("kwargs=%v", kwargs)
		}
	})
}
