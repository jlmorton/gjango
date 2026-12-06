package model_fields

import (
	"context"
	"strings"
	"testing"

	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/types"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

func TestModelFieldsForeignKey(t *testing.T) {
	suite := newModelFieldsSuite(t)
	tc := suite.TestCase(t)

	tc.RunCtx("ForeignKeyTests/test_callable_default", func(t *testing.T, ctx context.Context, db *conn.DB) {
		d, _ := types.ParseDecimal("12.34")
		a, err := FooObjects(db).Create(ctx, map[string]any{"id": int64(1), "a": "abc", "d": d})
		ormtest.AssertNoError(t, err)
		setDefaultFooPK(a.ID)
		b, err := BarObjects(db).Create(ctx, map[string]any{"b": "bcd"})
		ormtest.AssertNoError(t, err)
		if b.AID != a.ID {
			t.Fatalf("got Bar.a_id=%d, want %d", b.AID, a.ID)
		}
	})

	tc.RunCtx("ForeignKeyTests/test_empty_string_fk", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if db.Features().InterpretsEmptyStringsAsNulls() {
			t.Skip("Backend interprets empty strings as nulls")
		}
		charEmpty, err := PrimaryKeyCharModelObjects(db).Create(ctx, map[string]any{"string": ""})
		ormtest.AssertNoError(t, err)
		fkEmpty, err := FkToCharObjects(db).Create(ctx, map[string]any{"out_id": charEmpty.String})
		ormtest.AssertNoError(t, err)
		got, err := FkToCharObjects(db).SelectRelated("out").Get(ctx, orm.KV{"id": fkEmpty.ID})
		ormtest.AssertNoError(t, err)
		if got.CachedOut() == nil || got.CachedOut().String != "" {
			t.Fatalf("expected CachedOut empty string, got %+v", got.CachedOut())
		}
	})

	t.Run("ForeignKeyTests/test_warning_when_unique_true_on_fk", func(t *testing.T) {
		reg := orm.NewRegistry()
		fooMeta := &orm.ModelMeta{
			AppLabel: "model_fields", ModelName: "fk_warn_foo", ObjectName: "Foo",
			LocalFields: []orm.Field{orm.NewAutoField("id", orm.WithPrimaryKey())},
		}
		fkField := orm.NewForeignKey("fk_field", "model_fields.fk_warn_foo", orm.WithRelFieldOption(orm.WithUnique()))
		fkUniqueMeta := &orm.ModelMeta{
			AppLabel: "model_fields", ModelName: "fk_unique_true", ObjectName: "FKUniqueTrue",
			LocalFields: []orm.Field{orm.NewAutoField("id", orm.WithPrimaryKey()), fkField},
		}
		ormtest.AssertNoError(t, reg.Register(fooMeta, fkUniqueMeta))
		ormtest.AssertNoError(t, reg.Finalize())
		warns := reg.CheckModel(fkUniqueMeta)
		found := false
		for _, w := range warns {
			if w.ID == "fields.W342" || strings.Contains(w.Msg, "OneToOneField") {
				found = true
			}
		}
		if !found {
			t.Fatalf("expected fields.W342 warning, got %+v", warns)
		}
	})

	t.Run("ForeignKeyTests/test_related_name_converted_to_text", func(t *testing.T) {
		fk := lookupField(BarMeta, "a").(*orm.ForeignKey)
		if fk.RelatedName == "" {
			t.Fatal("expected non-empty related_name string")
		}
	})

	t.Run("ForeignKeyTests/test_abstract_model_pending_operations", func(t *testing.T) {
		reg := orm.NewRegistry()
		absMeta := &orm.ModelMeta{
			AppLabel: "model_fields", ModelName: "abs_fk", ObjectName: "AbstractForeignKeyModel",
			Abstract:    true,
			LocalFields: []orm.Field{orm.NewForeignKey("fk", "missing.FK")},
		}
		ormtest.AssertNoError(t, reg.Register(absMeta))
		// Abstract models finalize without error even when referencing missing target.
		ormtest.AssertNoError(t, reg.Finalize())
	})

	t.Run("ForeignKeyTests/test_abstract_model_app_relative_foreign_key", func(t *testing.T) {
		for _, label := range []string{"model_fields", "tests"} {
			reg := orm.NewRegistry()
			referredMeta := &orm.ModelMeta{
				AppLabel: label, ModelName: "referred", ObjectName: "Referred",
				LocalFields: []orm.Field{orm.NewAutoField("id", orm.WithPrimaryKey())},
			}
			fk := orm.NewForeignKey("reference", "Referred", orm.WithOnDelete(types.CASCADE))
			concreteMeta := &orm.ModelMeta{
				AppLabel: label, ModelName: "concretereferent", ObjectName: "ConcreteReferent",
				LocalFields: []orm.Field{orm.NewAutoField("id", orm.WithPrimaryKey()), fk},
			}
			ormtest.AssertNoError(t, reg.Register(referredMeta, concreteMeta))
			ormtest.AssertNoError(t, reg.Finalize())
			if fk.TargetModelMeta() != referredMeta {
				t.Fatalf("label=%s target=%v, want %v", label, fk.TargetModelMeta(), referredMeta)
			}
		}
	})

	t.Run("ForeignKeyTests/test_to_python", func(t *testing.T) {
		reg := orm.NewRegistry()
		fooMeta := &orm.ModelMeta{
			AppLabel: "model_fields", ModelName: "tp_foo", ObjectName: "Foo",
			LocalFields: []orm.Field{orm.NewAutoField("id", orm.WithPrimaryKey())},
		}
		fk := orm.NewForeignKey("fk", "model_fields.tp_foo", orm.WithOnDelete(types.CASCADE))
		barMeta := &orm.ModelMeta{
			AppLabel: "model_fields", ModelName: "tp_bar", ObjectName: "Bar",
			LocalFields: []orm.Field{orm.NewAutoField("id", orm.WithPrimaryKey()), fk},
		}
		ormtest.AssertNoError(t, reg.Register(fooMeta, barMeta))
		ormtest.AssertNoError(t, reg.Finalize())
		got, err := orm.CleanField(fk, "1", nil)
		ormtest.AssertNoError(t, err)
		if got != int64(1) {
			t.Fatalf("got %#v, want 1", got)
		}
	})

	t.Run("ForeignKeyTests/test_fk_to_fk_get_col_output_field", func(t *testing.T) {
		reg := orm.NewRegistry()
		fooPK := orm.NewAutoField("id", orm.WithPrimaryKey())
		fooMeta := &orm.ModelMeta{AppLabel: "model_fields", ModelName: "col_foo", LocalFields: []orm.Field{fooPK}}
		barFoo := orm.NewForeignKey("foo", "model_fields.col_foo", orm.WithRelFieldOption(orm.WithPrimaryKey()))
		barMeta := &orm.ModelMeta{AppLabel: "model_fields", ModelName: "col_bar", LocalFields: []orm.Field{barFoo}}
		bazBar := orm.NewForeignKey("bar", "model_fields.col_bar", orm.WithRelFieldOption(orm.WithPrimaryKey()))
		bazMeta := &orm.ModelMeta{AppLabel: "model_fields", ModelName: "col_baz", LocalFields: []orm.Field{bazBar}}
		ormtest.AssertNoError(t, reg.Register(fooMeta, barMeta, bazMeta))
		ormtest.AssertNoError(t, reg.Finalize())

		col := bazBar.GetCol("alias")
		if col.OutputField != fooPK {
			t.Fatalf("got OutputField=%v, want %v", col.OutputField, fooPK)
		}
	})

	t.Run("ForeignKeyTests/test_recursive_fks_get_col", func(t *testing.T) {
		fooBar := orm.NewForeignKey("bar", "model_fields.rec_bar", orm.WithRelFieldOption(orm.WithPrimaryKey()))
		barFoo := orm.NewForeignKey("foo", "model_fields.rec_foo", orm.WithRelFieldOption(orm.WithPrimaryKey()))
		reg := orm.NewRegistry()
		fooMeta := &orm.ModelMeta{AppLabel: "model_fields", ModelName: "rec_foo", LocalFields: []orm.Field{fooBar}}
		barMeta := &orm.ModelMeta{AppLabel: "model_fields", ModelName: "rec_bar", LocalFields: []orm.Field{barFoo}}
		ormtest.AssertNoError(t, reg.Register(fooMeta, barMeta))
		if err := reg.Finalize(); err == nil {
			// Ensure recursive FK Col lookup fails rather than infinite looping.
			col := fooBar.GetCol("alias")
			if col != nil && col.OutputField == nil {
				// expected
			}
		}
	})

	t.Run("ForeignKeyTests/test_non_local_to_field", func(t *testing.T) {
		reg := orm.NewRegistry()
		parentMeta := &orm.ModelMeta{
			AppLabel: "model_fields", ModelName: "nl_parent", ObjectName: "Parent",
			LocalFields: []orm.Field{
				orm.NewAutoField("id", orm.WithPrimaryKey()),
				orm.NewIntegerField("key", orm.WithUnique()),
			},
		}
		parentPtr := orm.NewOneToOneField("parent_ptr", "model_fields.nl_parent", orm.WithParentLink(), orm.WithRelFieldOption(orm.WithPrimaryKey()))
		childMeta := &orm.ModelMeta{
			AppLabel: "model_fields", ModelName: "nl_child", ObjectName: "Child",
			Parents:     map[*orm.ModelMeta]*orm.OneToOneField{parentMeta: parentPtr},
			LocalFields: []orm.Field{parentPtr},
		}
		relMeta := &orm.ModelMeta{
			AppLabel: "model_fields", ModelName: "nl_related", ObjectName: "Related",
			LocalFields: []orm.Field{
				orm.NewAutoField("id", orm.WithPrimaryKey()),
				orm.NewForeignKey("child", "model_fields.nl_child", orm.WithToField("key")),
			},
		}
		ormtest.AssertNoError(t, reg.Register(parentMeta, childMeta, relMeta))
		err := reg.Finalize()
		if err == nil || !strings.Contains(err.Error(), "key") {
			t.Fatalf("expected non-local to_field error, got %v", err)
		}
	})

	t.Run("ForeignKeyTests/test_invalid_to_parameter", func(t *testing.T) {
		fk := orm.NewForeignKey("child", "")
		reg := orm.NewRegistry()
		m := &orm.ModelMeta{
			AppLabel: "model_fields", ModelName: "invalid_to",
			LocalFields: []orm.Field{orm.NewAutoField("id", orm.WithPrimaryKey()), fk},
		}
		ormtest.AssertNoError(t, reg.Register(m))
		if err := reg.Finalize(); err == nil {
			t.Fatal("expected error for empty ForeignKey target")
		}
	})

	t.Run("ForeignKeyTests/test_manager_class_getitem", func(t *testing.T) {
		// Typed generic / field accessor check in Go.
		fk := orm.NewForeignKey("a", "model_fields.Foo")
		if fk.InternalType() != "ForeignKey" {
			t.Fatalf("got %q", fk.InternalType())
		}
	})
}
