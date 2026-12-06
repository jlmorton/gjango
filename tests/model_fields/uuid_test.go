package model_fields

import (
	"context"
	"encoding/json"
	"errors"
	"math/big"
	"strings"
	"testing"

	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/db/types"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

func TestModelFieldsUUID(t *testing.T) {
	suite := newModelFieldsSuite(t)
	tc := suite.TestCase(t)

	u550e, _ := types.ParseUUID("550e8400e29b41d4a716446655440000")
	u25d4, _ := types.ParseUUID("25d405be-4895-4d50-9b2e-d6695359ce47")

	tc.RunCtx("TestSaveLoad/test_uuid_instance", func(t *testing.T, ctx context.Context, db *conn.DB) {
		u := types.NewUUID()
		inst, err := UUIDModelObjects(db).Create(ctx, map[string]any{"field": u})
		ormtest.AssertNoError(t, err)
		loaded, err := UUIDModelObjects(db).Get(ctx)
		ormtest.AssertNoError(t, err)
		if loaded.Field != inst.Field {
			t.Fatalf("got %v, want %v", loaded.Field, inst.Field)
		}
	})

	tc.RunCtx("TestSaveLoad/test_str_instance_no_hyphens", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, err := UUIDModelObjects(db).Create(ctx, map[string]any{"field": "550e8400e29b41d4a716446655440000"})
		ormtest.AssertNoError(t, err)
		loaded, err := UUIDModelObjects(db).Get(ctx)
		ormtest.AssertNoError(t, err)
		if loaded.Field != u550e {
			t.Fatalf("got %v, want %v", loaded.Field, u550e)
		}
	})

	tc.RunCtx("TestSaveLoad/test_str_instance_hyphens", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, err := UUIDModelObjects(db).Create(ctx, map[string]any{"field": "550e8400-e29b-41d4-a716-446655440000"})
		ormtest.AssertNoError(t, err)
		loaded, err := UUIDModelObjects(db).Get(ctx)
		ormtest.AssertNoError(t, err)
		if loaded.Field != u550e {
			t.Fatalf("got %v, want %v", loaded.Field, u550e)
		}
	})

	tc.RunCtx("TestSaveLoad/test_str_instance_bad_hyphens", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, err := UUIDModelObjects(db).Create(ctx, map[string]any{"field": "550e84-00-e29b-41d4-a716-4-466-55440000"})
		ormtest.AssertNoError(t, err)
		loaded, err := UUIDModelObjects(db).Get(ctx)
		ormtest.AssertNoError(t, err)
		if loaded.Field != u550e {
			t.Fatalf("got %v, want %v", loaded.Field, u550e)
		}
	})

	tc.RunCtx("TestSaveLoad/test_null_handling", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, err := NullableUUIDModelObjects(db).Create(ctx, map[string]any{"field": nil})
		ormtest.AssertNoError(t, err)
		loaded, err := NullableUUIDModelObjects(db).Get(ctx)
		ormtest.AssertNoError(t, err)
		if loaded.Field.Valid {
			t.Fatalf("expected None, got %+v", loaded.Field)
		}
	})

	tc.RunCtx("TestSaveLoad/test_pk_validated", func(t *testing.T, ctx context.Context, db *conn.DB) {
		for _, bad := range []any{map[string]any{}, []int{}} {
			_, err := PrimaryKeyUUIDModelObjects(db).Get(ctx, orm.KV{"pk": bad})
			if err == nil || !errors.Is(err, dberr.ErrValidation) || !strings.Contains(err.Error(), "is not a valid UUID") {
				t.Fatalf("Get(pk=%#v) err = %v", bad, err)
			}
		}
	})

	tc.RunCtx("TestSaveLoad/test_wrong_value", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, err := UUIDModelObjects(db).Get(ctx, orm.KV{"field": "not-a-uuid"})
		if err == nil || !errors.Is(err, dberr.ErrValidation) || !strings.Contains(err.Error(), "is not a valid UUID") {
			t.Fatalf("Get wrong value err = %v", err)
		}
		_, err = UUIDModelObjects(db).Create(ctx, map[string]any{"field": "not-a-uuid"})
		if err == nil || !strings.Contains(err.Error(), "is not a valid UUID") {
			t.Fatalf("Create wrong value err = %v", err)
		}
	})

	t.Run("TestMethods/test_deconstruct", func(t *testing.T) {
		f := orm.NewUUIDField("u")
		_, _, _, kwargs := orm.DeconstructField(f)
		if len(kwargs) != 0 {
			t.Fatalf("expected empty kwargs, got %+v", kwargs)
		}
	})

	t.Run("TestMethods/test_to_python", func(t *testing.T) {
		got, err := orm.CleanField(orm.NewUUIDField("u", orm.WithNull(), orm.WithBlank()), nil, nil)
		ormtest.AssertNoError(t, err)
		if got != nil {
			t.Fatalf("got %#v, want nil", got)
		}
	})

	t.Run("TestMethods/test_to_python_int_values", func(t *testing.T) {
		f := orm.NewUUIDField("u")
		g0, err := orm.CleanField(f, 0, nil)
		ormtest.AssertNoError(t, err)
		want0, _ := types.ParseUUID("00000000-0000-0000-0000-000000000000")
		if g0 != want0 {
			t.Fatalf("got %v, want %v", g0, want0)
		}
		maxInt := new(big.Int).Sub(new(big.Int).Lsh(big.NewInt(1), 128), big.NewInt(1))
		gMax, err := orm.CleanField(f, maxInt, nil)
		ormtest.AssertNoError(t, err)
		wantMax, _ := types.ParseUUID("ffffffff-ffff-ffff-ffff-ffffffffffff")
		if gMax != wantMax {
			t.Fatalf("got %v, want %v", gMax, wantMax)
		}
	})

	t.Run("TestMethods/test_to_python_int_too_large", func(t *testing.T) {
		f := orm.NewUUIDField("u")
		tooBig := new(big.Int).Lsh(big.NewInt(1), 128)
		_, err := orm.CleanField(f, tooBig, nil)
		ormtest.AssertErrorIs(t, err, dberr.ErrValidation)
	})

	setupQueryObjs := func(t *testing.T, ctx context.Context, db *conn.DB) []*NullableUUIDModel {
		t.Helper()
		o0, err := NullableUUIDModelObjects(db).Create(ctx, map[string]any{"field": u25d4})
		ormtest.AssertNoError(t, err)
		o1, err := NullableUUIDModelObjects(db).Create(ctx, map[string]any{"field": "550e8400e29b41d4a716446655440000"})
		ormtest.AssertNoError(t, err)
		o2, err := NullableUUIDModelObjects(db).Create(ctx, map[string]any{"field": nil})
		ormtest.AssertNoError(t, err)
		return []*NullableUUIDModel{o0, o1, o2}
	}

	assertWithoutHyphens := func(t *testing.T, db *conn.DB, rows []*NullableUUIDModel, want []*NullableUUIDModel) {
		t.Helper()
		if db.Features().HasNativeUUIDField() {
			want = nil
		}
		if len(rows) != len(want) {
			t.Fatalf("got %d rows, want %d", len(rows), len(want))
		}
		for i := range want {
			if rows[i].ID != want[i].ID {
				t.Fatalf("row[%d] id=%d, want %d", i, rows[i].ID, want[i].ID)
			}
		}
	}

	assertIDs := func(t *testing.T, rows []*NullableUUIDModel, want ...*NullableUUIDModel) {
		t.Helper()
		if len(rows) != len(want) {
			t.Fatalf("got %d rows, want %d", len(rows), len(want))
		}
		for i := range want {
			if rows[i].ID != want[i].ID {
				t.Fatalf("row[%d] id=%d, want %d", i, rows[i].ID, want[i].ID)
			}
		}
	}

	tc.RunCtx("TestQuerying/test_exact", func(t *testing.T, ctx context.Context, db *conn.DB) {
		objs := setupQueryObjs(t, ctx, db)
		r1, err := NullableUUIDModelObjects(db).Filter(orm.KV{"field__exact": "550e8400e29b41d4a716446655440000"}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertIDs(t, r1, objs[1])
		r2, err := NullableUUIDModelObjects(db).Filter(orm.KV{"field__exact": "550e8400-e29b-41d4-a716-446655440000"}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertIDs(t, r2, objs[1])
	})

	tc.RunCtx("TestQuerying/test_iexact", func(t *testing.T, ctx context.Context, db *conn.DB) {
		objs := setupQueryObjs(t, ctx, db)
		r1, err := NullableUUIDModelObjects(db).Filter(orm.KV{"field__iexact": "550E8400E29B41D4A716446655440000"}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertWithoutHyphens(t, db, r1, []*NullableUUIDModel{objs[1]})
		r2, err := NullableUUIDModelObjects(db).Filter(orm.KV{"field__iexact": "550E8400-E29B-41D4-A716-446655440000"}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertIDs(t, r2, objs[1])
	})

	tc.RunCtx("TestQuerying/test_isnull", func(t *testing.T, ctx context.Context, db *conn.DB) {
		objs := setupQueryObjs(t, ctx, db)
		r, err := NullableUUIDModelObjects(db).Filter(orm.KV{"field__isnull": true}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertIDs(t, r, objs[2])
	})

	tc.RunCtx("TestQuerying/test_contains", func(t *testing.T, ctx context.Context, db *conn.DB) {
		objs := setupQueryObjs(t, ctx, db)
		r1, err := NullableUUIDModelObjects(db).Filter(orm.KV{"field__contains": "8400e29b"}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertWithoutHyphens(t, db, r1, []*NullableUUIDModel{objs[1]})
		r2, err := NullableUUIDModelObjects(db).Filter(orm.KV{"field__contains": "8400-e29b"}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertIDs(t, r2, objs[1])
	})

	tc.RunCtx("TestQuerying/test_icontains", func(t *testing.T, ctx context.Context, db *conn.DB) {
		objs := setupQueryObjs(t, ctx, db)
		r1, err := NullableUUIDModelObjects(db).Filter(orm.KV{"field__icontains": "8400E29B"}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertWithoutHyphens(t, db, r1, []*NullableUUIDModel{objs[1]})
		r2, err := NullableUUIDModelObjects(db).Filter(orm.KV{"field__icontains": "8400-E29B"}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertIDs(t, r2, objs[1])
	})

	tc.RunCtx("TestQuerying/test_startswith", func(t *testing.T, ctx context.Context, db *conn.DB) {
		objs := setupQueryObjs(t, ctx, db)
		r1, err := NullableUUIDModelObjects(db).Filter(orm.KV{"field__startswith": "550e8400e29b4"}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertWithoutHyphens(t, db, r1, []*NullableUUIDModel{objs[1]})
		r2, err := NullableUUIDModelObjects(db).Filter(orm.KV{"field__startswith": "550e8400-e29b-4"}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertIDs(t, r2, objs[1])
	})

	tc.RunCtx("TestQuerying/test_istartswith", func(t *testing.T, ctx context.Context, db *conn.DB) {
		objs := setupQueryObjs(t, ctx, db)
		r1, err := NullableUUIDModelObjects(db).Filter(orm.KV{"field__istartswith": "550E8400E29B4"}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertWithoutHyphens(t, db, r1, []*NullableUUIDModel{objs[1]})
		r2, err := NullableUUIDModelObjects(db).Filter(orm.KV{"field__istartswith": "550E8400-E29B-4"}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertIDs(t, r2, objs[1])
	})

	tc.RunCtx("TestQuerying/test_endswith", func(t *testing.T, ctx context.Context, db *conn.DB) {
		objs := setupQueryObjs(t, ctx, db)
		r1, err := NullableUUIDModelObjects(db).Filter(orm.KV{"field__endswith": "a716446655440000"}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertWithoutHyphens(t, db, r1, []*NullableUUIDModel{objs[1]})
		r2, err := NullableUUIDModelObjects(db).Filter(orm.KV{"field__endswith": "a716-446655440000"}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertIDs(t, r2, objs[1])
	})

	tc.RunCtx("TestQuerying/test_iendswith", func(t *testing.T, ctx context.Context, db *conn.DB) {
		objs := setupQueryObjs(t, ctx, db)
		r1, err := NullableUUIDModelObjects(db).Filter(orm.KV{"field__iendswith": "A716446655440000"}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertWithoutHyphens(t, db, r1, []*NullableUUIDModel{objs[1]})
		r2, err := NullableUUIDModelObjects(db).Filter(orm.KV{"field__iendswith": "A716-446655440000"}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertIDs(t, r2, objs[1])
	})

	tc.RunCtx("TestQuerying/test_filter_with_expr", func(t *testing.T, ctx context.Context, db *conn.DB) {
		objs := setupQueryObjs(t, ctx, db)
		r1, err := NullableUUIDModelObjects(db).Annotate(
			map[string]orm.Expression{"value": orm.Concat(orm.NewValue("8400"), orm.NewValue("e29b"))},
		).Filter(orm.KV{"field__contains": orm.F("value")}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertWithoutHyphens(t, db, r1, []*NullableUUIDModel{objs[1]})

		r2, err := NullableUUIDModelObjects(db).Annotate(
			map[string]orm.Expression{"value": orm.Concat(orm.NewValue("8400"), orm.NewValue("-"), orm.NewValue("e29b"))},
		).Filter(orm.KV{"field__contains": orm.F("value")}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertIDs(t, r2, objs[1])

		r3, err := NullableUUIDModelObjects(db).Annotate(
			map[string]orm.Expression{"value": orm.Repeat(orm.NewValue("0"), orm.NewValue(4))},
		).Filter(orm.KV{"field__contains": orm.F("value")}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertIDs(t, r3, objs[1])
	})

	t.Run("TestSerialization/test_dumping", func(t *testing.T) {
		payload := []map[string]any{{
			"model":  "model_fields.uuidmodel",
			"pk":     nil,
			"fields": map[string]any{"field": u550e.String()},
		}}
		b, err := json.Marshal(payload)
		ormtest.AssertNoError(t, err)
		var decoded []map[string]any
		ormtest.AssertNoError(t, json.Unmarshal(b, &decoded))
		fields := decoded[0]["fields"].(map[string]any)
		if fields["field"] != "550e8400-e29b-41d4-a716-446655440000" {
			t.Fatalf("got %q", fields["field"])
		}
	})

	t.Run("TestSerialization/test_loading", func(t *testing.T) {
		const raw = `[{"fields": {"field": "550e8400-e29b-41d4-a716-446655440000"}, "model": "model_fields.uuidmodel", "pk": null}]`
		var decoded []struct {
			Fields struct {
				Field string `json:"field"`
			} `json:"fields"`
		}
		ormtest.AssertNoError(t, json.Unmarshal([]byte(raw), &decoded))
		parsed, err := types.ParseUUID(decoded[0].Fields.Field)
		ormtest.AssertNoError(t, err)
		if parsed != u550e {
			t.Fatalf("got %v, want %v", parsed, u550e)
		}
	})

	t.Run("TestSerialization/test_nullable_loading", func(t *testing.T) {
		const raw = `[{"fields": {"field": null}, "model": "model_fields.nullableuuidmodel", "pk": null}]`
		var decoded []struct {
			Fields struct {
				Field *string `json:"field"`
			} `json:"fields"`
		}
		ormtest.AssertNoError(t, json.Unmarshal([]byte(raw), &decoded))
		if decoded[0].Fields.Field != nil {
			t.Fatalf("expected nil, got %+v", decoded[0].Fields.Field)
		}
	})

	t.Run("TestValidation/test_invalid_uuid", func(t *testing.T) {
		f := orm.NewUUIDField("u")
		_, err := orm.CleanField(f, "550e8400", nil)
		if err == nil || !errors.Is(err, dberr.ErrValidation) {
			t.Fatalf("expected ValidationError, got %v", err)
		}
		var ve *dberr.ValidationError
		if !errors.As(err, &ve) || ve.Code != "invalid" {
			t.Fatalf("expected code=invalid, got %+v", err)
		}
		if !strings.Contains(err.Error(), "“550e8400” is not a valid UUID.") {
			t.Fatalf("got %q", err.Error())
		}
	})

	t.Run("TestValidation/test_uuid_instance_ok", func(t *testing.T) {
		f := orm.NewUUIDField("u")
		_, err := orm.CleanField(f, types.NewUUID(), nil)
		ormtest.AssertNoError(t, err)
	})

	tc.RunCtx("TestAsPrimaryKey/test_creation", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, err := PrimaryKeyUUIDModelObjects(db).Create(ctx, map[string]any{})
		ormtest.AssertNoError(t, err)
		loaded, err := PrimaryKeyUUIDModelObjects(db).Get(ctx)
		ormtest.AssertNoError(t, err)
		if loaded.ID == (types.UUID{}) {
			t.Fatal("expected generated non-zero UUID PK")
		}
	})

	tc.RunCtx("TestAsPrimaryKey/test_uuid_pk_on_save", func(t *testing.T, ctx context.Context, db *conn.DB) {
		saved, err := PrimaryKeyUUIDModelObjects(db).Create(ctx, map[string]any{})
		ormtest.AssertNoError(t, err)
		loaded, err := PrimaryKeyUUIDModelObjects(db).Get(ctx)
		ormtest.AssertNoError(t, err)
		if loaded.ID == (types.UUID{}) || loaded.ID != saved.ID {
			t.Fatalf("loaded=%v saved=%v", loaded.ID, saved.ID)
		}
	})

	tc.RunCtx("TestAsPrimaryKey/test_uuid_pk_on_bulk_create", func(t *testing.T, ctx context.Context, db *conn.DB) {
		u1 := NewPrimaryKeyUUIDModel()
		u2 := NewPrimaryKeyUUIDModel()
		_, err := PrimaryKeyUUIDModelObjects(db).BulkCreate(ctx, []*PrimaryKeyUUIDModel{u1, u2})
		ormtest.AssertNoError(t, err)
		ex1, err := PrimaryKeyUUIDModelObjects(db).Filter(orm.KV{"id": u1.ID}).Exists(ctx)
		ormtest.AssertNoError(t, err)
		ex2, err := PrimaryKeyUUIDModelObjects(db).Exclude(orm.KV{"id": u1.ID}).Exists(ctx)
		ormtest.AssertNoError(t, err)
		cnt, err := PrimaryKeyUUIDModelObjects(db).Count(ctx)
		ormtest.AssertNoError(t, err)
		if !ex1 || !ex2 || cnt != 2 {
			t.Fatalf("ex1=%v ex2=%v cnt=%d", ex1, ex2, cnt)
		}
	})

	tc.RunCtx("TestAsPrimaryKey/test_underlying_field", func(t *testing.T, ctx context.Context, db *conn.DB) {
		pkModel, err := PrimaryKeyUUIDModelObjects(db).Create(ctx, map[string]any{})
		ormtest.AssertNoError(t, err)
		_, err = RelatedToUUIDModelObjects(db).Create(ctx, map[string]any{"uuid_fk_id": pkModel.ID})
		ormtest.AssertNoError(t, err)
		rel, err := RelatedToUUIDModelObjects(db).SelectRelated("uuid_fk").Get(ctx)
		ormtest.AssertNoError(t, err)
		if rel.CachedUUIDFk() == nil || rel.CachedUUIDFk().ID != rel.UUIDFkID {
			t.Fatalf("CachedUUIDFk=%+v UUIDFkID=%v", rel.CachedUUIDFk(), rel.UUIDFkID)
		}
	})

	tc.RunCtx("TestAsPrimaryKey/test_update_with_related_model_instance", func(t *testing.T, ctx context.Context, db *conn.DB) {
		u1, err := PrimaryKeyUUIDModelObjects(db).Create(ctx, map[string]any{})
		ormtest.AssertNoError(t, err)
		u2, err := PrimaryKeyUUIDModelObjects(db).Create(ctx, map[string]any{})
		ormtest.AssertNoError(t, err)
		r, err := RelatedToUUIDModelObjects(db).Create(ctx, map[string]any{"uuid_fk": u1})
		ormtest.AssertNoError(t, err)
		_, err = RelatedToUUIDModelObjects(db).All().Update(ctx, orm.KV{"uuid_fk": u2})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, r.RefreshFromDB(ctx, db))
		if r.UUIDFkID != u2.ID {
			t.Fatalf("got %v, want %v", r.UUIDFkID, u2.ID)
		}
	})

	tc.RunCtx("TestAsPrimaryKey/test_update_with_related_model_id", func(t *testing.T, ctx context.Context, db *conn.DB) {
		u1, err := PrimaryKeyUUIDModelObjects(db).Create(ctx, map[string]any{})
		ormtest.AssertNoError(t, err)
		u2, err := PrimaryKeyUUIDModelObjects(db).Create(ctx, map[string]any{})
		ormtest.AssertNoError(t, err)
		r, err := RelatedToUUIDModelObjects(db).Create(ctx, map[string]any{"uuid_fk": u1})
		ormtest.AssertNoError(t, err)
		_, err = RelatedToUUIDModelObjects(db).All().Update(ctx, orm.KV{"uuid_fk": u2.PK()})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, r.RefreshFromDB(ctx, db))
		if r.UUIDFkID != u2.ID {
			t.Fatalf("got %v, want %v", r.UUIDFkID, u2.ID)
		}
	})

	tc.RunCtx("TestAsPrimaryKey/test_two_level_foreign_keys", func(t *testing.T, ctx context.Context, db *conn.DB) {
		gc := NewUUIDGrandchild()
		ormtest.AssertNoError(t, gc.Save(ctx, db))
		if gc.UuidchildPtrID == (types.UUID{}) {
			t.Fatal("expected non-zero UuidchildPtrID")
		}
		ormtest.AssertNoError(t, gc.RefreshFromDB(ctx, db))
		if gc.UuidchildPtrID == (types.UUID{}) {
			t.Fatal("expected non-zero UuidchildPtrID after refresh")
		}
	})

	ttc := suite.TransactionTestCase(t)
	ttc.RunCtx("TestAsPrimaryKeyTransactionTests/test_unsaved_fk", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsForeignKeys() {
			t.Skip("Backend does not support foreign keys")
		}
		u1 := NewPrimaryKeyUUIDModel()
		_, err := RelatedToUUIDModelObjects(db).Create(ctx, map[string]any{"uuid_fk": u1})
		if err == nil || !errors.Is(err, dberr.ErrIntegrity) {
			t.Fatalf("expected IntegrityError on unsaved FK, got %v", err)
		}
	})
}
