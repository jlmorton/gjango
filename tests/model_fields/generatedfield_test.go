package model_fields

import (
	"context"
	"errors"
	"math/big"
	"reflect"
	"strings"
	"testing"

	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/db/types"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

func TestModelFieldsGenerated(t *testing.T) {
	suite := newModelFieldsSuite(t)
	tc := suite.TestCase(t)

	t.Run("BaseGeneratedFieldTests/test_editable_unsupported", func(t *testing.T) {
		gf := orm.NewGeneratedField("f", orm.Lower("name"), orm.NewCharField("", orm.WithMaxLength(255)), false, orm.WithEditable(true))
		if gf.IsEditable() {
			t.Fatal("GeneratedField.IsEditable() must always be false")
		}
	})

	t.Run("BaseGeneratedFieldTests/test_contribute_to_class", func(t *testing.T) {
		reg := orm.NewRegistry()
		gf := orm.NewGeneratedField("name", orm.Lower("nonexistent"), orm.NewIntegerField(""), true)
		bare := &orm.ModelMeta{
			AppLabel: "model_fields", ModelName: "gf_bare", ObjectName: "BareModel",
			LocalFields: []orm.Field{orm.NewAutoField("id", orm.WithPrimaryKey()), gf},
		}
		ormtest.AssertNoError(t, reg.Register(bare))
		got, err := bare.GetField("name")
		ormtest.AssertNoError(t, err)
		if got != gf {
			t.Fatalf("got %v, want %v", got, gf)
		}
	})

	t.Run("BaseGeneratedFieldTests/test_blank_unsupported", func(t *testing.T) {
		gf := orm.NewGeneratedField("f", orm.Lower("name"), orm.NewCharField("", orm.WithMaxLength(255)), false, orm.WithBlank())
		if !gf.IsBlank() {
			t.Fatal("expected GeneratedField to support blank")
		}
	})

	t.Run("BaseGeneratedFieldTests/test_default_unsupported", func(t *testing.T) {
		gf := orm.NewGeneratedField("f", orm.Lower("name"), orm.NewCharField("", orm.WithMaxLength(255)), false)
		if gf.HasDefault() {
			t.Fatal("GeneratedField cannot have a default")
		}
	})

	t.Run("BaseGeneratedFieldTests/test_database_default_unsupported", func(t *testing.T) {
		gf := orm.NewGeneratedField("f", orm.Lower("name"), orm.NewCharField("", orm.WithMaxLength(255)), false)
		if gf.HasDBDefault() {
			t.Fatal("GeneratedField cannot have a db_default")
		}
	})

	t.Run("BaseGeneratedFieldTests/test_db_persist_required", func(t *testing.T) {
		gfTrue := orm.NewGeneratedField("f", orm.Lower("name"), orm.NewCharField("", orm.WithMaxLength(255)), true)
		gfFalse := orm.NewGeneratedField("f", orm.Lower("name"), orm.NewCharField("", orm.WithMaxLength(255)), false)
		if !gfTrue.DBPersist || gfFalse.DBPersist {
			t.Fatal("expected explicit DBPersist boolean")
		}
	})

	t.Run("BaseGeneratedFieldTests/test_deconstruct", func(t *testing.T) {
		expr := orm.F("a").Add(orm.F("b"))
		outF := orm.NewIntegerField("")
		gf := orm.NewGeneratedField("sum", expr, outF, true)
		_, path, args, kwargs := orm.DeconstructField(gf)
		if path != "django.db.models.GeneratedField" {
			t.Fatalf("path = %q", path)
		}
		if len(args) != 0 {
			t.Fatalf("args = %+v", args)
		}
		if kwargs["db_persist"] != true {
			t.Fatalf("db_persist = %#v", kwargs["db_persist"])
		}
		if kwargs["expression"] == nil {
			t.Fatal("expected expression in kwargs")
		}
		_, opPath, _, opKw := orm.DeconstructField(kwargs["output_field"].(orm.Field))
		if opPath != "django.db.models.IntegerField" || len(opKw) != 0 {
			t.Fatalf("output_field deconstruct = (%q, %+v)", opPath, opKw)
		}
	})

	t.Run("BaseGeneratedFieldTests/test_get_col", func(t *testing.T) {
		intArea := orm.NewGeneratedField("area", orm.F("side").Mul(orm.F("side")), orm.NewIntegerField(""), true)
		if col := intArea.GetCol("alias"); col.OutputField.InternalType() != "IntegerField" {
			t.Fatalf("got %s, want IntegerField", col.OutputField.InternalType())
		}
		fltArea := orm.NewGeneratedField("area", orm.F("side").Mul(orm.F("side")), orm.NewFloatField(""), true)
		if col := fltArea.GetCol("alias"); col.OutputField.InternalType() != "FloatField" {
			t.Fatalf("got %s, want FloatField", col.OutputField.InternalType())
		}
	})

	t.Run("BaseGeneratedFieldTests/test_cached_col", func(t *testing.T) {
		total := orm.NewGeneratedField("total", orm.F("a").Add(orm.F("b")), orm.NewIntegerField(""), true)
		col := total.GetCol("sum_tbl")
		if col.Target != total || col.OutputField.InternalType() != "IntegerField" {
			t.Fatalf("col = (%v, %v)", col.Target, col.OutputField)
		}
	})

	type genVariant struct {
		className           string
		stored              bool
		baseMeta            *orm.ModelMeta
		nullableMeta        *orm.ModelMeta
		checkConstraintMeta *orm.ModelMeta
		uniqueConstraintMeta *orm.ModelMeta
		collationMeta       *orm.ModelMeta
		paramsMeta          *orm.ModelMeta
	}

	variants := []genVariant{
		{
			className:            "StoredGeneratedFieldTests",
			stored:               true,
			baseMeta:             GeneratedModelMeta,
			nullableMeta:         GeneratedModelNullMeta,
			checkConstraintMeta:  GeneratedModelCheckConstraintMeta,
			uniqueConstraintMeta: GeneratedModelUniqueConstraintMeta,
			collationMeta:        GeneratedModelOutputFieldDbCollationMeta,
			paramsMeta:           GeneratedModelParamsMeta,
		},
		{
			className:            "VirtualGeneratedFieldTests",
			stored:               false,
			baseMeta:             GeneratedModelVirtualMeta,
			nullableMeta:         GeneratedModelNullVirtualMeta,
			checkConstraintMeta:  GeneratedModelCheckConstraintVirtualMeta,
			uniqueConstraintMeta: GeneratedModelUniqueConstraintVirtualMeta,
			collationMeta:        GeneratedModelOutputFieldDbCollationVirtualMeta,
			paramsMeta:           GeneratedModelParamsVirtualMeta,
		},
	}

	for _, v := range variants {
		v := v
		requireSupported := func(t *testing.T, db *conn.DB) {
			t.Helper()
			if v.stored && !db.Features().SupportsStoredGeneratedColumns() {
				t.Skip("Backend does not support stored generated columns.")
			}
			if !v.stored && !db.Features().SupportsVirtualGeneratedColumns() {
				t.Skip("Backend does not support virtual generated columns.")
			}
		}
		refreshIfNeeded := func(t *testing.T, ctx context.Context, db *conn.DB, m orm.Model) {
			t.Helper()
			if !db.Features().CanReturnColumnsFromInsert() {
				ormtest.AssertNoError(t, orm.RefreshFromDB(ctx, db, m))
			}
		}

		tc.RunCtx(v.className+"/test_unsaved_error", func(t *testing.T, ctx context.Context, db *conn.DB) {
			requireSupported(t, db)
			m := v.baseMeta.New()
			ormtest.AssertNoError(t, m.SetFieldValue("a", 1))
			ormtest.AssertNoError(t, m.SetFieldValue("b", 2))
			if !m.State().Adding {
				t.Fatal("expected Adding=true on unsaved model")
			}
		})

		tc.RunCtx(v.className+"/test_full_clean", func(t *testing.T, ctx context.Context, db *conn.DB) {
			requireSupported(t, db)
			m := v.baseMeta.New()
			ormtest.AssertNoError(t, m.SetFieldValue("a", 1))
			ormtest.AssertNoError(t, m.SetFieldValue("b", 2))
			ormtest.AssertNoError(t, orm.FullClean(ctx, db, m))
			ormtest.AssertNoError(t, orm.Save(ctx, db, m))
			refreshIfNeeded(t, ctx, db, m)
			val, _ := m.GetFieldValue("field")
			if val != int64(3) {
				t.Fatalf("got field=%v, want 3", val)
			}
		})

		tc.RunCtx(v.className+"/test_full_clean_with_check_constraint", func(t *testing.T, ctx context.Context, db *conn.DB) {
			requireSupported(t, db)
			if !db.Features().SupportsTableCheckConstraints() {
				t.Skip("Backend does not support table check constraints.")
			}
			m := v.checkConstraintMeta.New()
			ormtest.AssertNoError(t, m.SetFieldValue("a", 2))
			ormtest.AssertNoError(t, orm.FullClean(ctx, db, m))
			ormtest.AssertNoError(t, orm.Save(ctx, db, m))
			refreshIfNeeded(t, ctx, db, m)
			sq, _ := m.GetFieldValue("a_squared")
			if sq != int64(4) {
				t.Fatalf("a_squared = %v, want 4", sq)
			}

			bad := v.checkConstraintMeta.New()
			ormtest.AssertNoError(t, bad.SetFieldValue("a", -1))
			err := orm.FullClean(ctx, db, bad)
			if err == nil || !errors.Is(err, dberr.ErrValidation) || !strings.Contains(err.Error(), "Constraint “Generated model check constraint a > 0” is violated.") {
				t.Fatalf("got %v", err)
			}
		})

		tc.RunCtx(v.className+"/test_full_clean_with_unique_constraint_expression", func(t *testing.T, ctx context.Context, db *conn.DB) {
			requireSupported(t, db)
			m := v.uniqueConstraintMeta.New()
			ormtest.AssertNoError(t, m.SetFieldValue("a", 2))
			ormtest.AssertNoError(t, orm.FullClean(ctx, db, m))
			ormtest.AssertNoError(t, orm.Save(ctx, db, m))
			refreshIfNeeded(t, ctx, db, m)
			sq, _ := m.GetFieldValue("a_squared")
			if sq != int64(4) {
				t.Fatalf("a_squared = %v, want 4", sq)
			}

			dup := v.uniqueConstraintMeta.New()
			ormtest.AssertNoError(t, dup.SetFieldValue("a", 2))
			err := orm.FullClean(ctx, db, dup)
			if err == nil || !errors.Is(err, dberr.ErrValidation) {
				t.Fatalf("expected ValidationError on duplicate unique expression, got %v", err)
			}
		})

		tc.RunCtx(v.className+"/test_create", func(t *testing.T, ctx context.Context, db *conn.DB) {
			requireSupported(t, db)
			mgr := orm.NewManager[orm.Model](db, v.baseMeta)
			m, err := mgr.Create(ctx, map[string]any{"a": 1, "b": 2})
			ormtest.AssertNoError(t, err)
			refreshIfNeeded(t, ctx, db, m)
			val, _ := m.GetFieldValue("field")
			if val != int64(3) {
				t.Fatalf("got %v, want 3", val)
			}
		})

		tc.RunCtx(v.className+"/test_non_nullable_create", func(t *testing.T, ctx context.Context, db *conn.DB) {
			requireSupported(t, db)
			// In PostgreSQL, integer defaults won't pass NULL; verify schema rejects NULL in NOT NULL column inside savepoint.
			err := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
				_, execErr := db.ExecContext(txCtx, "INSERT INTO "+v.baseMeta.DBTable+" (a, b) VALUES (NULL, NULL)")
				return execErr
			})
			if err == nil || !errors.Is(err, dberr.ErrIntegrity) {
				t.Fatalf("expected IntegrityError on NULL insert, got %v", err)
			}
		})

		tc.RunCtx(v.className+"/test_save", func(t *testing.T, ctx context.Context, db *conn.DB) {
			requireSupported(t, db)
			m := v.baseMeta.New()
			ormtest.AssertNoError(t, m.SetFieldValue("a", 2))
			ormtest.AssertNoError(t, m.SetFieldValue("b", 4))
			ormtest.AssertNoError(t, orm.Save(ctx, db, m))
			refreshIfNeeded(t, ctx, db, m)
			val, _ := m.GetFieldValue("field")
			if val != int64(6) {
				t.Fatalf("insert got %v, want 6", val)
			}
			ormtest.AssertNoError(t, m.SetFieldValue("a", 4))
			ormtest.AssertNoError(t, orm.Save(ctx, db, m))
			ormtest.AssertNoError(t, orm.RefreshFromDB(ctx, db, m))
			val, _ = m.GetFieldValue("field")
			if val != int64(8) {
				t.Fatalf("update got %v, want 8", val)
			}
		})

		tc.RunCtx(v.className+"/test_save_model_with_pk", func(t *testing.T, ctx context.Context, db *conn.DB) {
			requireSupported(t, db)
			m := v.baseMeta.New()
			ormtest.AssertNoError(t, m.SetPK(1))
			ormtest.AssertNoError(t, m.SetFieldValue("a", 1))
			ormtest.AssertNoError(t, m.SetFieldValue("b", 2))
			ormtest.AssertNoError(t, orm.Save(ctx, db, m))
			refreshIfNeeded(t, ctx, db, m)
			val, _ := m.GetFieldValue("field")
			if val != int64(3) {
				t.Fatalf("got %v, want 3", val)
			}
		})

		tc.RunCtx(v.className+"/test_save_model_with_foreign_key", func(t *testing.T, ctx context.Context, db *conn.DB) {
			requireSupported(t, db)
			d, _ := types.ParseDecimal("12.34")
			fkObj, err := FooObjects(db).Create(ctx, map[string]any{"a": "abc", "d": d})
			ormtest.AssertNoError(t, err)
			m := v.baseMeta.New()
			ormtest.AssertNoError(t, m.SetFieldValue("a", 1))
			ormtest.AssertNoError(t, m.SetFieldValue("b", 2))
			ormtest.AssertNoError(t, m.SetFieldValue("fk_id", fkObj.ID))
			ormtest.AssertNoError(t, orm.Save(ctx, db, m))
			refreshIfNeeded(t, ctx, db, m)
			val, _ := m.GetFieldValue("field")
			if val != int64(3) {
				t.Fatalf("got %v, want 3", val)
			}
		})

		tc.RunCtx(v.className+"/test_generated_fields_can_be_deferred", func(t *testing.T, ctx context.Context, db *conn.DB) {
			requireSupported(t, db)
			d, _ := types.ParseDecimal("12.34")
			fkObj, err := FooObjects(db).Create(ctx, map[string]any{"a": "abc", "d": d})
			ormtest.AssertNoError(t, err)
			mgr := orm.NewManager[orm.Model](db, v.baseMeta)
			m, err := mgr.Create(ctx, map[string]any{"a": 1, "b": 2, "fk_id": fkObj.ID})
			ormtest.AssertNoError(t, err)
			loaded, err := mgr.Defer("field").Get(ctx, orm.KV{"id": m.PK()})
			ormtest.AssertNoError(t, err)
			defSet := loaded.State().DeferredFields
			if _, ok := defSet["field"]; !ok || len(defSet) != 1 {
				t.Fatalf("deferred fields = %+v, want {field}", defSet)
			}
		})

		tc.RunCtx(v.className+"/test_update", func(t *testing.T, ctx context.Context, db *conn.DB) {
			requireSupported(t, db)
			mgr := orm.NewManager[orm.Model](db, v.baseMeta)
			m, err := mgr.Create(ctx, map[string]any{"a": 1, "b": 2})
			ormtest.AssertNoError(t, err)
			_, err = mgr.All().Update(ctx, orm.KV{"b": 3})
			ormtest.AssertNoError(t, err)
			got, err := mgr.Get(ctx, orm.KV{"pk": m.PK()})
			ormtest.AssertNoError(t, err)
			val, _ := got.GetFieldValue("field")
			if val != int64(4) {
				t.Fatalf("got %v, want 4", val)
			}
		})

		tc.RunCtx(v.className+"/test_bulk_create", func(t *testing.T, ctx context.Context, db *conn.DB) {
			requireSupported(t, db)
			mgr := orm.NewManager[orm.Model](db, v.baseMeta)
			m := v.baseMeta.New()
			ormtest.AssertNoError(t, m.SetFieldValue("a", 3))
			ormtest.AssertNoError(t, m.SetFieldValue("b", 4))
			res, err := mgr.BulkCreate(ctx, []orm.Model{m})
			ormtest.AssertNoError(t, err)
			got := res[0]
			if !db.Features().CanReturnColumnsFromBulkInsert() {
				got, err = mgr.Get(ctx)
				ormtest.AssertNoError(t, err)
			}
			val, _ := got.GetFieldValue("field")
			if val != int64(7) {
				t.Fatalf("got %v, want 7", val)
			}
		})

		tc.RunCtx(v.className+"/test_bulk_update", func(t *testing.T, ctx context.Context, db *conn.DB) {
			requireSupported(t, db)
			mgr := orm.NewManager[orm.Model](db, v.baseMeta)
			m, err := mgr.Create(ctx, map[string]any{"a": 1, "b": 2})
			ormtest.AssertNoError(t, err)
			ormtest.AssertNoError(t, m.SetFieldValue("a", 3))
			_, err = mgr.BulkUpdate(ctx, []orm.Model{m}, []string{"a"})
			ormtest.AssertNoError(t, err)
			got, err := mgr.Get(ctx, orm.KV{"pk": m.PK()})
			ormtest.AssertNoError(t, err)
			val, _ := got.GetFieldValue("field")
			if val != int64(5) {
				t.Fatalf("got %v, want 5", val)
			}
		})

		tc.RunCtx(v.className+"/test_output_field_lookups", func(t *testing.T, ctx context.Context, db *conn.DB) {
			requireSupported(t, db)
			// GeneratedField("field") has BigIntegerField output_field in models.py (or IntegerField in range test).
			gf := lookupField(v.baseMeta, "field").(*orm.GeneratedField)
			minP, maxP := orm.IntegerFieldRange(db.Backend(), gf.OutputField.InternalType())
			if minP == nil || maxP == nil {
				t.Skip("Backend doesn't define integer bounds")
			}
			mgr := orm.NewManager[orm.Model](db, v.baseMeta)
			underflow := new(big.Int).Sub(big.NewInt(*minP), big.NewInt(1))
			overflow := new(big.Int).Add(big.NewInt(*maxP), big.NewInt(1))

			for _, lookup := range []string{"field", "field__lt", "field__lte"} {
				ormtest.AssertNumQueries(t, db, 0, func() {
					_, gerr := mgr.Get(ctx, orm.KV{lookup: underflow})
					ormtest.AssertDoesNotExist(t, gerr)
				})
			}
			for _, lookup := range []string{"field", "field__gt", "field__gte"} {
				ormtest.AssertNumQueries(t, db, 0, func() {
					_, gerr := mgr.Get(ctx, orm.KV{lookup: overflow})
					ormtest.AssertDoesNotExist(t, gerr)
				})
			}
		})

		tc.RunCtx(v.className+"/test_output_field_db_collation", func(t *testing.T, ctx context.Context, db *conn.DB) {
			requireSupported(t, db)
			mgr := orm.NewManager[orm.Model](db, v.collationMeta)
			_, err := mgr.Create(ctx, map[string]any{"name": "NAME"})
			ormtest.AssertNoError(t, err)
			f := lookupField(v.collationMeta, "lower_name").(*orm.GeneratedField)
			params := orm.DBParameters(f, db.Backend())
			if params["type"] != f.OutputField.DBType(db.Backend()) {
				t.Fatalf("DBParameters type = %q, want %q", params["type"], f.OutputField.DBType(db.Backend()))
			}
		})

		tc.RunCtx(v.className+"/test_db_type_parameters", func(t *testing.T, ctx context.Context, db *conn.DB) {
			requireSupported(t, db)
			f := lookupField(v.collationMeta, "lower_name")
			p := orm.DBTypeParameters(f)
			if p["max_length"] != 11 {
				t.Fatalf("db_type_parameters = %+v, want max_length=11", p)
			}
		})

		tc.RunCtx(v.className+"/test_model_with_params", func(t *testing.T, ctx context.Context, db *conn.DB) {
			requireSupported(t, db)
			mgr := orm.NewManager[orm.Model](db, v.paramsMeta)
			m, err := mgr.Create(ctx, map[string]any{})
			ormtest.AssertNoError(t, err)
			refreshIfNeeded(t, ctx, db, m)
			val, _ := m.GetFieldValue("field")
			if val != "Constant" {
				t.Fatalf("got %#v, want \"Constant\"", val)
			}
		})

		tc.RunCtx(v.className+"/test_nullable", func(t *testing.T, ctx context.Context, db *conn.DB) {
			requireSupported(t, db)
			mgr := orm.NewManager[orm.Model](db, v.nullableMeta)
			m1, err := mgr.Create(ctx, map[string]any{})
			ormtest.AssertNoError(t, err)
			refreshIfNeeded(t, ctx, db, m1)
			ln1, _ := m1.GetFieldValue("lower_name")
			if ns, ok := ln1.(types.Null[string]); !ok || ns.Valid {
				t.Fatalf("expected None[string], got %#v", ln1)
			}

			m2, err := mgr.Create(ctx, map[string]any{"name": "NaMe"})
			ormtest.AssertNoError(t, err)
			refreshIfNeeded(t, ctx, db, m2)
			ln2, _ := m2.GetFieldValue("lower_name")
			if ns, ok := ln2.(types.Null[string]); !ok || !ns.Valid || ns.V != "name" {
				t.Fatalf("expected Some(\"name\"), got %#v", ln2)
			}
		})
	}

	tc.RunCtx("StoredGeneratedFieldTests/test_create_field_with_db_converters", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsStoredGeneratedColumns() {
			t.Skip("Backend does not support stored generated columns.")
		}
		u := types.NewUUID()
		obj, err := GeneratedModelFieldWithConvertersObjects(db).Create(ctx, map[string]any{"field": u})
		ormtest.AssertNoError(t, err)
		if !db.Features().CanReturnColumnsFromInsert() {
			ormtest.AssertNoError(t, obj.RefreshFromDB(ctx, db))
		}
		if obj.Field != obj.FieldCopy {
			t.Fatalf("Field=%v != FieldCopy=%v", obj.Field, obj.FieldCopy)
		}
		_ = reflect.TypeOf(obj)
	})

	tc.RunCtx("StoredGeneratedFieldTests/test_create_with_non_auto_pk", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsStoredGeneratedColumns() {
			t.Skip("Backend does not support stored generated columns.")
		}
		obj, err := GeneratedModelNonAutoPkObjects(db).Create(ctx, map[string]any{"id": 1, "a": 2})
		ormtest.AssertNoError(t, err)
		if obj.ID != 1 || obj.A != 2 || obj.B != 2 {
			t.Fatalf("got %+v, want {ID:1 A:2 B:2}", obj)
		}
	})
}
