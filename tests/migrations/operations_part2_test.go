package migrations_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/jlmorton/gjango/db/migrations"
	"github.com/jlmorton/gjango/db/types"
	"github.com/jlmorton/gjango/ormtest"
)

func TestOperationTestsPart2(t *testing.T) {
	ctx := context.Background()
	run := func(name string, fn func(t *testing.T, env *migTestEnv)) {
		t.Run("OperationTests/"+name, func(t *testing.T) {
			env := openMigTestDB(t)
			fn(t, env)
		})
	}

	colInfo := func(t *testing.T, env *migTestEnv, table, col string) (sqlType string, nullable bool) {
		t.Helper()
		for _, c := range env.getTableDescription(t, table) {
			if c.Name == col {
				if c.TypeName != "" {
					return strings.ToLower(c.TypeName), c.Nullable
				}
				return strings.ToLower(c.FieldType), c.Nullable
			}
		}
		t.Fatalf("column %s.%s not found", table, col)
		return "", false
	}

	// 57
	run("test_alter_field", func(t *testing.T, env *migTestEnv) {
		op := &migrations.AlterField{
			ModelName: "Pony",
			Name:      "pink",
			Field:     migrations.FieldState{Name: "pink", Column: "pink", Type: "IntegerField", Null: true},
		}
		if op.Describe() != "Alter field pink on Pony" || migrations.FormattedDescription(op) != "~ Alter field pink on Pony" || op.MigrationNameFragment() != "alter_pony_pink" {
			t.Fatalf("unexpected descriptions: %q", op.Describe())
		}
		ps, newState := env.makeTestState(t, "test_alfl", op, setUpTestModelOpts{})
		env.assertColumnNotNull(t, "test_alfl_pony", "pink")
		se := env.schemaEditor(ctx, false)
		ormtest.AssertNoError(t, op.DatabaseForwards(ctx, "test_alfl", se, ps, newState))
		env.assertColumnNull(t, "test_alfl_pony", "pink")
		ormtest.AssertNoError(t, op.DatabaseBackwards(ctx, "test_alfl", se, newState, ps))
		env.assertColumnNotNull(t, "test_alfl_pony", "pink")
	})

	// 58
	run("test_alter_field_add_database_default", func(t *testing.T, env *migTestEnv) {
		app := "test_alfladd"
		tbl := app + "_pony"
		ps := env.setUpTestModel(t, app, setUpTestModelOpts{})
		op := &migrations.AlterField{
			ModelName: "Pony", Name: "pink",
			Field: migrations.FieldState{Name: "pink", Column: "pink", Type: "IntegerField", HasDefault: true, Default: 3, HasDBDefault: true, DBDefaultSQL: "4"},
		}
		newState := ps.Clone()
		ormtest.AssertNoError(t, op.StateForwards(app, newState))
		se := env.schemaEditor(ctx, false)
		ormtest.AssertNoError(t, op.DatabaseForwards(ctx, app, se, ps, newState))
		env.execSQL(t, fmt.Sprintf("INSERT INTO %s (weight) VALUES (1)", tbl))
		var pink int
		ormtest.AssertNoError(t, env.db.QueryRowContext(ctx, fmt.Sprintf("SELECT pink FROM %s", tbl)).Scan(&pink))
		if pink != 4 {
			t.Fatalf("pink = %d, want 4", pink)
		}
		ormtest.AssertNoError(t, op.DatabaseBackwards(ctx, app, se, newState, ps))
	})

	// 59
	run("test_alter_field_change_default_to_database_default", func(t *testing.T, env *migTestEnv) {
		app := "test_alflcdtdd"
		tbl := app + "_pony"
		ps := env.setUpTestModel(t, app, setUpTestModelOpts{})
		op := &migrations.AlterField{
			ModelName: "Pony", Name: "pink",
			Field: migrations.FieldState{Name: "pink", Column: "pink", Type: "IntegerField", HasDBDefault: true, DBDefaultSQL: "4"},
		}
		newState := ps.Clone()
		ormtest.AssertNoError(t, op.StateForwards(app, newState))
		se := env.schemaEditor(ctx, false)
		ormtest.AssertNoError(t, op.DatabaseForwards(ctx, app, se, ps, newState))
		env.execSQL(t, fmt.Sprintf("INSERT INTO %s (weight) VALUES (1)", tbl))
		var pink int
		ormtest.AssertNoError(t, env.db.QueryRowContext(ctx, fmt.Sprintf("SELECT pink FROM %s", tbl)).Scan(&pink))
		if pink != 4 {
			t.Fatalf("pink = %d, want 4", pink)
		}
		ormtest.AssertNoError(t, op.DatabaseBackwards(ctx, app, se, newState, ps))
	})

	// 60
	run("test_alter_field_change_nullable_to_database_default_not_null", func(t *testing.T, env *migTestEnv) {
		app := "test_alflcntddnn"
		tbl := app + "_pony"
		ps := env.setUpTestModel(t, app, setUpTestModelOpts{})
		env.execSQL(t, fmt.Sprintf("INSERT INTO %s (pink, weight, green) VALUES (3, 1, NULL)", tbl))
		op := &migrations.AlterField{
			ModelName: "Pony", Name: "green",
			Field: migrations.FieldState{Name: "green", Column: "green", Type: "IntegerField", HasDBDefault: true, DBDefaultSQL: "4"},
		}
		newState := ps.Clone()
		ormtest.AssertNoError(t, op.StateForwards(app, newState))
		se := env.schemaEditor(ctx, false)
		ormtest.AssertNoError(t, op.DatabaseForwards(ctx, app, se, ps, newState))
		env.execSQL(t, fmt.Sprintf("INSERT INTO %s (pink, weight) VALUES (3, 1)", tbl))
		var cnt int
		ormtest.AssertNoError(t, env.db.QueryRowContext(ctx, fmt.Sprintf("SELECT COUNT(*) FROM %s WHERE green = 4", tbl)).Scan(&cnt))
		if cnt != 2 {
			t.Fatalf("rows with green=4 = %d, want 2", cnt)
		}
		ormtest.AssertNoError(t, op.DatabaseBackwards(ctx, app, se, newState, ps))
		env.assertColumnNull(t, tbl, "green")
	})

	// 61
	run("test_alter_field_change_nullable_to_decimal_database_default_not_null", func(t *testing.T, env *migTestEnv) {
		app := "test_alflcntdddn"
		tbl := app + "_pony"
		ps := env.setUpTestModel(t, app, setUpTestModelOpts{})
		ps = env.applyOperations(t, app, ps, &migrations.AddField{
			ModelName: "Pony", Name: "height",
			Field: migrations.FieldState{Name: "height", Column: "height", Type: "DecimalField", MaxDigits: 5, DecimalPlaces: 2, Null: true},
		})
		env.execSQL(t, fmt.Sprintf("INSERT INTO %s (pink, weight, height) VALUES (3, 1, NULL)", tbl))
		op := &migrations.AlterField{
			ModelName: "Pony", Name: "height",
			Field: migrations.FieldState{Name: "height", Column: "height", Type: "DecimalField", MaxDigits: 5, DecimalPlaces: 2, HasDBDefault: true, DBDefaultSQL: "12.22"},
		}
		env.applyOperations(t, app, ps, op)
		env.execSQL(t, fmt.Sprintf("INSERT INTO %s (pink, weight) VALUES (3, 2)", tbl))
		var cnt int
		ormtest.AssertNoError(t, env.db.QueryRowContext(ctx, fmt.Sprintf("SELECT COUNT(*) FROM %s WHERE height IS NOT NULL", tbl)).Scan(&cnt))
		if cnt != 2 {
			t.Fatalf("non-null height rows = %d, want 2", cnt)
		}
	})

	// 62
	run("test_alter_field_change_blank_nullable_database_default_to_not_null", func(t *testing.T, env *migTestEnv) {
		if env.db.Features().InterpretsEmptyStringsAsNulls() {
			t.Skip("backend interprets empty strings as nulls")
		}
		app := "test_alflcbnddnn"
		tbl := app + "_pony"
		ps := env.setUpTestModel(t, app, setUpTestModelOpts{})
		env.execSQL(t, fmt.Sprintf("INSERT INTO %s (pink, weight, yellow) VALUES (3, 1, NULL)", tbl))
		op := &migrations.AlterField{
			ModelName: "Pony", Name: "yellow",
			Field: migrations.FieldState{Name: "yellow", Column: "yellow", Type: "CharField", MaxLength: 20, Blank: true, HasDBDefault: true, DBDefaultSQL: "'Yellow'"},
		}
		newState := ps.Clone()
		ormtest.AssertNoError(t, op.StateForwards(app, newState))
		se := env.schemaEditor(ctx, false)
		ormtest.AssertNoError(t, op.DatabaseForwards(ctx, app, se, ps, newState))
		env.assertColumnNotNull(t, tbl, "yellow")
		var got string
		ormtest.AssertNoError(t, env.db.QueryRowContext(ctx, fmt.Sprintf("SELECT yellow FROM %s", tbl)).Scan(&got))
		if got != "Yellow" {
			t.Fatalf("yellow = %q, want Yellow", got)
		}
		ormtest.AssertNoError(t, op.DatabaseBackwards(ctx, app, se, newState, ps))
		env.assertColumnNull(t, tbl, "yellow")
	})

	// 63
	run("test_alter_field_add_db_column_noop", func(t *testing.T, env *migTestEnv) {
		app := "test_afadbn"
		ps := env.setUpTestModel(t, app, setUpTestModelOpts{relatedModel: true})
		op := &migrations.AlterField{
			ModelName: "Pony", Name: "weight",
			Field: migrations.FieldState{Name: "weight", Column: "weight", Type: "FloatField"},
		}
		newState := ps.Clone()
		ormtest.AssertNoError(t, op.StateForwards(app, newState))
		se := env.schemaEditor(ctx, false)
		env.assertNumQueries(t, 0, func() {
			ormtest.AssertNoError(t, op.DatabaseForwards(ctx, app, se, ps, newState))
		})
		op2 := &migrations.AlterField{
			ModelName: "Rider", Name: "pony",
			Field: migrations.FieldState{Name: "pony", Attname: "pony_id", Column: "pony_id", Type: "ForeignKey", Relation: &migrations.RelationState{Kind: "fk", TargetModel: "Pony", OnDelete: types.CASCADE}},
		}
		newState2 := ps.Clone()
		ormtest.AssertNoError(t, op2.StateForwards(app, newState2))
		env.assertNumQueries(t, 0, func() {
			ormtest.AssertNoError(t, op2.DatabaseForwards(ctx, app, se, ps, newState2))
		})
	})

	// 64
	run("test_alter_field_foreignobject_noop", func(t *testing.T, env *migTestEnv) {
		app := "test_alflfo_noop"
		ps := env.setUpTestModel(t, app, setUpTestModelOpts{})
		ps = env.applyOperations(t, app, ps, &migrations.CreateModel{
			Name: "Rider",
			Fields: []migrations.FieldState{
				{Name: "pony_id", Column: "pony_id", Type: "IntegerField"},
				{Name: "pony", Type: "ForeignObject", Relation: &migrations.RelationState{Kind: "fk", TargetModel: app + ".Pony", FromFields: []string{"pony_id"}, ToFields: []string{"id"}, OnDelete: types.CASCADE}},
			},
		})
		op := &migrations.AlterField{
			ModelName: "Rider", Name: "pony",
			Field: migrations.FieldState{Name: "pony", Type: "ForeignObject", Null: true, Relation: &migrations.RelationState{Kind: "fk", TargetModel: app + ".Pony", FromFields: []string{"pony_id"}, ToFields: []string{"id"}, OnDelete: types.CASCADE}},
		}
		newState := ps.Clone()
		ormtest.AssertNoError(t, op.StateForwards(app, newState))
		se := env.schemaEditor(ctx, false)
		env.assertNumQueries(t, 0, func() {
			ormtest.AssertNoError(t, op.DatabaseForwards(ctx, app, se, ps, newState))
		})
	})

	// 65
	run("test_alter_model_table_comment", func(t *testing.T, env *migTestEnv) {
		if !env.db.Features().SupportsComments() {
			t.Skip("backend does not support table comments")
		}
		app := "test_almotaco"
		ps := env.setUpTestModel(t, app, setUpTestModelOpts{})
		op := &migrations.AlterModelTableComment{Name: "Pony", TableComment: "Custom pony comment"}
		if op.Describe() != "Alter Pony table comment" || migrations.FormattedDescription(op) != "~ Alter Pony table comment" || op.MigrationNameFragment() != "alter_pony_table_comment" {
			t.Fatalf("unexpected descriptions: %q", op.Describe())
		}
		newState := ps.Clone()
		ormtest.AssertNoError(t, op.StateForwards(app, newState))
		se := env.schemaEditor(ctx, false)
		ormtest.AssertNoError(t, op.DatabaseForwards(ctx, app, se, ps, newState))
		if got := env.tableComment(t, app+"_pony"); got != "Custom pony comment" {
			t.Fatalf("table comment = %q", got)
		}
		ormtest.AssertNoError(t, op.DatabaseBackwards(ctx, app, se, newState, ps))
		if got := env.tableComment(t, app+"_pony"); got != "" {
			t.Fatalf("expected empty table comment after reversal, got %q", got)
		}
	})

	// 66
	run("test_alter_field_pk", func(t *testing.T, env *migTestEnv) {
		ps := env.setUpTestModel(t, "test_alflpk", setUpTestModelOpts{})
		op := &migrations.AlterField{
			ModelName: "Pony", Name: "id",
			Field: migrations.FieldState{Name: "id", Column: "id", Type: "IntegerField", PrimaryKey: true},
		}
		newState := ps.Clone()
		ormtest.AssertNoError(t, op.StateForwards("test_alflpk", newState))
		se := env.schemaEditor(ctx, false)
		ormtest.AssertNoError(t, op.DatabaseForwards(ctx, "test_alflpk", se, ps, newState))
		ormtest.AssertNoError(t, op.DatabaseBackwards(ctx, "test_alflpk", se, newState, ps))
	})

	// 67
	run("test_alter_field_pk_fk", func(t *testing.T, env *migTestEnv) {
		if !env.db.Features().SupportsForeignKeys() {
			t.Skip("backend does not support foreign keys")
		}
		app := "test_alflpkfk"
		ps := env.setUpTestModel(t, app, setUpTestModelOpts{relatedModel: true})
		ps = env.applyOperations(t, app, ps,
			&migrations.CreateModel{
				Name: "Stable",
				Fields: []migrations.FieldState{
					autoPKField("id"),
					{Name: "ponies", Type: "ManyToManyField", Relation: &migrations.RelationState{Kind: "m2m", TargetModel: "Pony"}},
				},
			},
			&migrations.AddField{
				ModelName: "Pony", Name: "stables",
				Field: migrations.FieldState{Name: "stables", Type: "ManyToManyField", Relation: &migrations.RelationState{Kind: "m2m", TargetModel: "Stable"}},
			},
		)
		op := &migrations.AlterField{
			ModelName: "Pony", Name: "id",
			Field: migrations.FieldState{Name: "id", Column: "id", Type: "FloatField", PrimaryKey: true},
		}
		newState := ps.Clone()
		ormtest.AssertNoError(t, op.StateForwards(app, newState))
		assertEqualTypes := func() {
			idT, idN := colInfo(t, env, app+"_pony", "id")
			fkT, fkN := colInfo(t, env, app+"_rider", "pony_id")
			m1T, m1N := colInfo(t, env, app+"_pony_stables", "pony_id")
			m2T, m2N := colInfo(t, env, app+"_stable_ponies", "pony_id")
			if idT != fkT || idT != m1T || idT != m2T || idN != fkN || idN != m1N || idN != m2N {
				t.Fatalf("mismatch types: id=%s/%v fk=%s/%v m1=%s/%v m2=%s/%v", idT, idN, fkT, fkN, m1T, m1N, m2T, m2N)
			}
		}
		assertEqualTypes()
		se := env.schemaEditor(ctx, false)
		ormtest.AssertNoError(t, op.DatabaseForwards(ctx, app, se, ps, newState))
		assertEqualTypes()
		ormtest.AssertNoError(t, op.DatabaseBackwards(ctx, app, se, newState, ps))
		assertEqualTypes()
	})

	// 68
	run("test_alter_field_pk_fk_db_collation", func(t *testing.T, env *migTestEnv) {
		if !env.db.Features().SupportsCollationOnCharField() || !env.db.Features().SupportsForeignKeys() {
			t.Skip("backend does not support charfield collation or FKs")
		}
		coll := env.db.Features().TestCollations()["non_default"]
		if coll == "" {
			t.Skip("no non_default test collation")
		}
		app := "test_alflpkfkdbc"
		ps := env.applyOperations(t, app, migrations.NewProjectState(),
			&migrations.CreateModel{Name: "Pony", Fields: []migrations.FieldState{{Name: "id", Column: "id", Type: "CharField", MaxLength: 10, PrimaryKey: true}}},
			&migrations.CreateModel{Name: "Rider", Fields: []migrations.FieldState{autoPKField("id"), {Name: "pony", Attname: "pony_id", Column: "pony_id", Type: "ForeignKey", Relation: &migrations.RelationState{Kind: "fk", TargetModel: "Pony", OnDelete: types.CASCADE}}}},
			&migrations.CreateModel{Name: "Stable", Fields: []migrations.FieldState{autoPKField("id"), {Name: "ponies", Type: "ManyToManyField", Relation: &migrations.RelationState{Kind: "m2m", TargetModel: "Pony"}}}},
		)
		op := &migrations.AlterField{
			ModelName: "Pony", Name: "id",
			Field: migrations.FieldState{Name: "id", Column: "id", Type: "CharField", MaxLength: 10, PrimaryKey: true, DBCollation: coll},
		}
		newState := ps.Clone()
		ormtest.AssertNoError(t, op.StateForwards(app, newState))
		se := env.schemaEditor(ctx, false)
		ormtest.AssertNoError(t, op.DatabaseForwards(ctx, app, se, ps, newState))
		ormtest.AssertNoError(t, op.DatabaseBackwards(ctx, app, se, newState, ps))
	})

	// 69
	run("test_alter_field_pk_mti_fk", func(t *testing.T, env *migTestEnv) {
		app := "test_alflpkmtifk"
		ps := env.setUpTestModel(t, app, setUpTestModelOpts{mtiModel: true})
		ps = env.applyOperations(t, app, ps, &migrations.CreateModel{
			Name: "ShetlandRider",
			Fields: []migrations.FieldState{
				autoPKField("id"),
				{Name: "pony", Attname: "pony_id", Column: "pony_id", Type: "ForeignKey", Relation: &migrations.RelationState{Kind: "fk", TargetModel: app + ".ShetlandPony", OnDelete: types.CASCADE}},
			},
		})
		op := &migrations.AlterField{
			ModelName: "Pony", Name: "id",
			Field: migrations.FieldState{Name: "id", Column: "id", Type: "BigAutoField", PrimaryKey: true},
		}
		newState := ps.Clone()
		ormtest.AssertNoError(t, op.StateForwards(app, newState))
		se := env.schemaEditor(ctx, false)
		ormtest.AssertNoError(t, op.DatabaseForwards(ctx, app, se, ps, newState))
		if env.db.Features().SupportsForeignKeys() {
			env.assertFKExists(t, app+"_shetlandpony", []string{"pony_ptr_id"}, app+"_pony", "id")
			env.assertFKExists(t, app+"_shetlandrider", []string{"pony_id"}, app+"_shetlandpony", "pony_ptr_id")
		}
		ormtest.AssertNoError(t, op.DatabaseBackwards(ctx, app, se, newState, ps))
	})

	// 70
	run("test_alter_field_pk_mti_and_fk_to_base", func(t *testing.T, env *migTestEnv) {
		app := "test_alflpkmtiftb"
		ps := env.setUpTestModel(t, app, setUpTestModelOpts{mtiModel: true, relatedModel: true})
		op := &migrations.AlterField{
			ModelName: "Pony", Name: "id",
			Field: migrations.FieldState{Name: "id", Column: "id", Type: "BigAutoField", PrimaryKey: true},
		}
		newState := ps.Clone()
		ormtest.AssertNoError(t, op.StateForwards(app, newState))
		se := env.schemaEditor(ctx, false)
		ormtest.AssertNoError(t, op.DatabaseForwards(ctx, app, se, ps, newState))
		if env.db.Features().SupportsForeignKeys() {
			env.assertFKExists(t, app+"_shetlandpony", []string{"pony_ptr_id"}, app+"_pony", "id")
			env.assertFKExists(t, app+"_rider", []string{"pony_id"}, app+"_pony", "id")
		}
		ormtest.AssertNoError(t, op.DatabaseBackwards(ctx, app, se, newState, ps))
	})

	// 71
	run("test_alter_id_pk_to_uuid_pk", func(t *testing.T, env *migTestEnv) {
		app := "test_alidpktuuidpk"
		tbl := app + "_pony"
		ps := env.setUpTestModel(t, app, setUpTestModelOpts{})
		ps = env.applyOperations(t, app, ps,
			&migrations.AddField{ModelName: "Pony", Name: "uuid", Field: migrations.FieldState{Name: "uuid", Column: "uuid", Type: "UUIDField", Null: true}},
			&migrations.RemoveField{ModelName: "Pony", Name: "id"},
		)
		env.assertColumnNotExists(t, tbl, "id")
		ps = env.applyOperations(t, app, ps,
			&migrations.RenameField{ModelName: "Pony", OldName: "uuid", NewName: "id"},
			&migrations.AlterField{ModelName: "Pony", Name: "id", Field: migrations.FieldState{Name: "id", Column: "id", Type: "UUIDField", PrimaryKey: true}},
		)
		env.assertColumnNotExists(t, tbl, "uuid")
		env.assertColumnExists(t, tbl, "id")
		_ = ps
	})

	// 72
	run("test_alter_field_reloads_state_on_fk_with_to_field_target_type_change", func(t *testing.T, env *migTestEnv) {
		if !env.db.Features().SupportsForeignKeys() {
			t.Skip("backend does not support foreign keys")
		}
		app := "test_alflrsfkwtflttc"
		ps := env.applyOperations(t, app, migrations.NewProjectState(),
			&migrations.CreateModel{Name: "Rider", Fields: []migrations.FieldState{autoPKField("id"), {Name: "code", Column: "code", Type: "IntegerField", Unique: true}}},
			&migrations.CreateModel{Name: "Pony", Fields: []migrations.FieldState{autoPKField("id"), {Name: "rider", Attname: "rider_id", Column: "rider_id", Type: "ForeignKey", Relation: &migrations.RelationState{Kind: "fk", TargetModel: app + ".Rider", ToField: "code", OnDelete: types.CASCADE}}}},
		)
		env.applyOperations(t, app, ps, &migrations.AlterField{
			ModelName: "Rider", Name: "code",
			Field: migrations.FieldState{Name: "code", Column: "code", Type: "CharField", MaxLength: 100, Unique: true},
		})
		t1, _ := colInfo(t, env, app+"_rider", "code")
		t2, _ := colInfo(t, env, app+"_pony", "rider_id")
		if t1 != t2 {
			t.Fatalf("code=%s vs rider_id=%s", t1, t2)
		}
	})

	// 73
	run("test_alter_field_reloads_state_fk_with_to_field_related_name_target_type_change", func(t *testing.T, env *migTestEnv) {
		if !env.db.Features().SupportsForeignKeys() {
			t.Skip("backend does not support foreign keys")
		}
		app := "test_alflrsfkwtflrnttc"
		ps := env.applyOperations(t, app, migrations.NewProjectState(),
			&migrations.CreateModel{Name: "Rider", Fields: []migrations.FieldState{autoPKField("id"), {Name: "code", Column: "code", Type: "PositiveIntegerField", Unique: true}}},
			&migrations.CreateModel{Name: "Pony", Fields: []migrations.FieldState{autoPKField("id"), {Name: "rider", Attname: "rider_id", Column: "rider_id", Type: "ForeignKey", Relation: &migrations.RelationState{Kind: "fk", TargetModel: app + ".Rider", ToField: "code", RelatedName: "+", OnDelete: types.CASCADE}}}},
		)
		env.applyOperations(t, app, ps, &migrations.AlterField{
			ModelName: "Rider", Name: "code",
			Field: migrations.FieldState{Name: "code", Column: "code", Type: "CharField", MaxLength: 100, Unique: true},
		})
	})

	// 74
	run("test_alter_field_reloads_state_on_fk_target_changes", func(t *testing.T, env *migTestEnv) {
		app := "alter_alter_field_reloads_state_on_fk_target_changes"
		ps := env.applyOperations(t, app, migrations.NewProjectState(),
			&migrations.CreateModel{Name: "Rider", Fields: []migrations.FieldState{{Name: "id", Column: "id", Type: "CharField", MaxLength: 100, PrimaryKey: true}}},
			&migrations.CreateModel{Name: "Pony", Fields: []migrations.FieldState{{Name: "id", Column: "id", Type: "CharField", MaxLength: 100, PrimaryKey: true}, {Name: "rider", Attname: "rider_id", Column: "rider_id", Type: "ForeignKey", Relation: &migrations.RelationState{Kind: "fk", TargetModel: app + ".Rider", OnDelete: types.CASCADE}}}},
			&migrations.CreateModel{Name: "PonyRider", Fields: []migrations.FieldState{autoPKField("id"), {Name: "pony", Attname: "pony_id", Column: "pony_id", Type: "ForeignKey", Relation: &migrations.RelationState{Kind: "fk", TargetModel: app + ".Pony", OnDelete: types.CASCADE}}}},
		)
		env.applyOperations(t, app, ps,
			&migrations.AlterField{ModelName: "Rider", Name: "id", Field: migrations.FieldState{Name: "id", Column: "id", Type: "CharField", MaxLength: 99, PrimaryKey: true}},
			&migrations.AlterField{ModelName: "Pony", Name: "id", Field: migrations.FieldState{Name: "id", Column: "id", Type: "CharField", MaxLength: 99, PrimaryKey: true}},
		)
	})

	// 75
	run("test_alter_field_reloads_state_on_fk_with_to_field_target_changes", func(t *testing.T, env *migTestEnv) {
		app := "test_alflrsfkwtftc"
		ps := env.applyOperations(t, app, migrations.NewProjectState(),
			&migrations.CreateModel{Name: "Rider", Fields: []migrations.FieldState{{Name: "id", Column: "id", Type: "CharField", MaxLength: 100, PrimaryKey: true}, {Name: "slug", Column: "slug", Type: "CharField", MaxLength: 100, Unique: true}}},
			&migrations.CreateModel{Name: "Pony", Fields: []migrations.FieldState{{Name: "id", Column: "id", Type: "CharField", MaxLength: 100, PrimaryKey: true}, {Name: "rider", Attname: "rider_id", Column: "rider_id", Type: "ForeignKey", Relation: &migrations.RelationState{Kind: "fk", TargetModel: app + ".Rider", ToField: "slug", OnDelete: types.CASCADE}}, {Name: "slug", Column: "slug", Type: "CharField", MaxLength: 100, Unique: true}}},
			&migrations.CreateModel{Name: "PonyRider", Fields: []migrations.FieldState{autoPKField("id"), {Name: "pony", Attname: "pony_id", Column: "pony_id", Type: "ForeignKey", Relation: &migrations.RelationState{Kind: "fk", TargetModel: app + ".Pony", ToField: "slug", OnDelete: types.CASCADE}}}},
		)
		env.applyOperations(t, app, ps,
			&migrations.AlterField{ModelName: "Rider", Name: "slug", Field: migrations.FieldState{Name: "slug", Column: "slug", Type: "CharField", MaxLength: 99, Unique: true}},
			&migrations.AlterField{ModelName: "Pony", Name: "slug", Field: migrations.FieldState{Name: "slug", Column: "slug", Type: "CharField", MaxLength: 99, Unique: true}},
		)
	})

	// 76
	run("test_alter_field_pk_fk_char_to_int", func(t *testing.T, env *migTestEnv) {
		app := "alter_field_pk_fk_char_to_int"
		ps := env.applyOperations(t, app, migrations.NewProjectState(),
			&migrations.CreateModel{Name: "Parent", Fields: []migrations.FieldState{{Name: "id", Column: "id", Type: "CharField", MaxLength: 255, PrimaryKey: true}}},
			&migrations.CreateModel{Name: "Child", Fields: []migrations.FieldState{{Name: "id", Column: "id", Type: "BigAutoField", PrimaryKey: true}, {Name: "parent", Attname: "parent_id", Column: "parent_id", Type: "ForeignKey", Relation: &migrations.RelationState{Kind: "fk", TargetModel: app + ".Parent", OnDelete: types.CASCADE}}}},
		)
		env.applyOperations(t, app, ps, &migrations.AlterField{
			ModelName: "parent", Name: "id",
			Field: migrations.FieldState{Name: "id", Column: "id", Type: "BigIntegerField", PrimaryKey: true},
		})
	})

	// 77
	run("test_rename_field_reloads_state_on_fk_target_changes", func(t *testing.T, env *migTestEnv) {
		app := "alter_rename_field_reloads_state_on_fk_target_changes"
		ps := env.applyOperations(t, app, migrations.NewProjectState(),
			&migrations.CreateModel{Name: "Rider", Fields: []migrations.FieldState{{Name: "id", Column: "id", Type: "CharField", MaxLength: 100, PrimaryKey: true}}},
			&migrations.CreateModel{Name: "Pony", Fields: []migrations.FieldState{{Name: "id", Column: "id", Type: "CharField", MaxLength: 100, PrimaryKey: true}, {Name: "rider", Attname: "rider_id", Column: "rider_id", Type: "ForeignKey", Relation: &migrations.RelationState{Kind: "fk", TargetModel: app + ".Rider", OnDelete: types.CASCADE}}}},
			&migrations.CreateModel{Name: "PonyRider", Fields: []migrations.FieldState{autoPKField("id"), {Name: "pony", Attname: "pony_id", Column: "pony_id", Type: "ForeignKey", Relation: &migrations.RelationState{Kind: "fk", TargetModel: app + ".Pony", OnDelete: types.CASCADE}}}},
		)
		env.applyOperations(t, app, ps,
			&migrations.RenameField{ModelName: "Rider", OldName: "id", NewName: "id2"},
			&migrations.AlterField{ModelName: "Pony", Name: "id", Field: migrations.FieldState{Name: "id", Column: "id", Type: "CharField", MaxLength: 99, PrimaryKey: true}},
		)
	})

	// 78
	run("test_rename_field", func(t *testing.T, env *migTestEnv) {
		ps := env.setUpTestModel(t, "test_rnfl", setUpTestModelOpts{})
		op := &migrations.RenameField{ModelName: "Pony", OldName: "pink", NewName: "blue"}
		if op.Describe() != "Rename field pink on Pony to blue" || migrations.FormattedDescription(op) != "~ Rename field pink on Pony to blue" || op.MigrationNameFragment() != "rename_pink_pony_blue" {
			t.Fatalf("unexpected descriptions: %q", op.Describe())
		}
		newState := ps.Clone()
		ormtest.AssertNoError(t, op.StateForwards("test_rnfl", newState))
		se := env.schemaEditor(ctx, false)
		ormtest.AssertNoError(t, op.DatabaseForwards(ctx, "test_rnfl", se, ps, newState))
		env.assertColumnExists(t, "test_rnfl_pony", "blue")
		env.assertColumnNotExists(t, "test_rnfl_pony", "pink")
		ormtest.AssertNoError(t, op.DatabaseBackwards(ctx, "test_rnfl", se, newState, ps))
		env.assertColumnExists(t, "test_rnfl_pony", "pink")
		env.assertColumnNotExists(t, "test_rnfl_pony", "blue")
	})

	// 79
	run("test_rename_field_unique_together", func(t *testing.T, env *migTestEnv) {
		ps := env.setUpTestModel(t, "test_rnflut", setUpTestModelOpts{uniqueTogether: true})
		op := &migrations.RenameField{ModelName: "Pony", OldName: "pink", NewName: "blue"}
		newState := ps.Clone()
		ormtest.AssertNoError(t, op.StateForwards("test_rnflut", newState))
		se := env.schemaEditor(ctx, false)
		ormtest.AssertNoError(t, op.DatabaseForwards(ctx, "test_rnflut", se, ps, newState))
		env.assertColumnExists(t, "test_rnflut_pony", "blue")
		env.execSQL(t, "INSERT INTO test_rnflut_pony (blue, weight) VALUES (1, 1)")
		env.execErrSQL(t, "INSERT INTO test_rnflut_pony (blue, weight) VALUES (1, 1)")
		env.execSQL(t, "DELETE FROM test_rnflut_pony")
		ormtest.AssertNoError(t, op.DatabaseBackwards(ctx, "test_rnflut", se, newState, ps))
		env.assertColumnExists(t, "test_rnflut_pony", "pink")
	})

	// 80
	run("test_rename_field_index_together", func(t *testing.T, env *migTestEnv) {
		app := "test_rnflit"
		ps := env.applyOperations(t, app, migrations.NewProjectState(), &migrations.CreateModel{
			Name:    "Pony",
			Fields:  []migrations.FieldState{autoPKField("id"), {Name: "pink", Column: "pink", Type: "IntegerField", HasDefault: true, Default: 3}, {Name: "weight", Column: "weight", Type: "FloatField"}},
			Options: migrations.ModelOptions{IndexTogether: [][]string{{"weight", "pink"}}},
		})
		op := &migrations.RenameField{ModelName: "Pony", OldName: "pink", NewName: "blue"}
		newState := ps.Clone()
		ormtest.AssertNoError(t, op.StateForwards(app, newState))
		se := env.schemaEditor(ctx, false)
		ormtest.AssertNoError(t, op.DatabaseForwards(ctx, app, se, ps, newState))
		env.assertIndexExists(t, app+"_pony", "weight", "blue")
		ormtest.AssertNoError(t, op.DatabaseBackwards(ctx, app, se, newState, ps))
		env.assertIndexExists(t, app+"_pony", "weight", "pink")
	})

	// 81
	run("test_rename_field_add_non_nullable_field_with_composite_pk", func(t *testing.T, env *migTestEnv) {
		app := "test_rnfafnnwcpk"
		ps := env.applyOperations(t, app, migrations.NewProjectState(), &migrations.CreateModel{
			Name: "Release",
			Fields: []migrations.FieldState{
				{Name: "pk", Type: "CompositePrimaryKey", PrimaryKey: true, CompositeFields: []string{"version", "name"}},
				{Name: "version", Column: "version", Type: "IntegerField"},
				{Name: "name", Column: "name", Type: "CharField", MaxLength: 20},
			},
		})
		ps = env.applyOperations(t, app, ps,
			&migrations.RenameField{ModelName: "Release", OldName: "name", NewName: "renamed_field"},
			&migrations.AddField{ModelName: "Release", Name: "new_non_nullable_field", Field: migrations.FieldState{Name: "new_non_nullable_field", Column: "new_non_nullable_field", Type: "CharField", MaxLength: 20, HasDefault: true, Default: "x"}},
		)
		env.assertColumnExists(t, app+"_release", "renamed_field")
		env.assertColumnExists(t, app+"_release", "new_non_nullable_field")
		_ = ps
	})

	// 82
	run("test_rename_field_with_db_column", func(t *testing.T, env *migTestEnv) {
		ps := env.applyOperations(t, "test_rfwdbc", migrations.NewProjectState(), &migrations.CreateModel{
			Name: "Pony",
			Fields: []migrations.FieldState{
				autoPKField("id"),
				{Name: "field", Attname: "field", Column: "db_field", Type: "IntegerField"},
				{Name: "fk_field", Attname: "fk_field_id", Column: "db_fk_field", Type: "ForeignKey", Relation: &migrations.RelationState{Kind: "fk", TargetModel: "Pony", OnDelete: types.CASCADE}},
			},
		})
		op := &migrations.RenameField{ModelName: "Pony", OldName: "field", NewName: "renamed_field"}
		newState := ps.Clone()
		ormtest.AssertNoError(t, op.StateForwards("test_rfwdbc", newState))
		se := env.schemaEditor(ctx, false)
		env.assertNumQueries(t, 0, func() {
			ormtest.AssertNoError(t, op.DatabaseForwards(ctx, "test_rfwdbc", se, ps, newState))
		})
		op2 := &migrations.RenameField{ModelName: "Pony", OldName: "fk_field", NewName: "renamed_fk_field"}
		newState2 := ps.Clone()
		ormtest.AssertNoError(t, op2.StateForwards("test_rfwdbc", newState2))
		env.assertNumQueries(t, 0, func() {
			ormtest.AssertNoError(t, op2.DatabaseForwards(ctx, "test_rfwdbc", se, ps, newState2))
		})
	})

	// 83
	run("test_rename_field_case", func(t *testing.T, env *migTestEnv) {
		ps := env.applyOperations(t, "test_rfmx", migrations.NewProjectState(), &migrations.CreateModel{
			Name: "Pony", Fields: []migrations.FieldState{autoPKField("id"), {Name: "field", Column: "field", Type: "IntegerField"}},
		})
		op := &migrations.RenameField{ModelName: "Pony", OldName: "field", NewName: "FiElD"}
		newState := ps.Clone()
		ormtest.AssertNoError(t, op.StateForwards("test_rfmx", newState))
		se := env.schemaEditor(ctx, false)
		ormtest.AssertNoError(t, op.DatabaseForwards(ctx, "test_rfmx", se, ps, newState))
		cols := env.getTableDescription(t, "test_rfmx_pony")
		found := false
		for _, c := range cols {
			if strings.EqualFold(c.Name, "FiElD") {
				found = true
			}
		}
		if !found {
			t.Fatalf("expected FiElD column in %+v", cols)
		}
		ormtest.AssertNoError(t, op.DatabaseBackwards(ctx, "test_rfmx", se, newState, ps))
		env.assertColumnExists(t, "test_rfmx_pony", "field")
	})

	// 84
	run("test_rename_missing_field", func(t *testing.T, env *migTestEnv) {
		st := migrations.NewProjectState()
		st.AddModel(migrations.NewModelState("app", "model", nil, migrations.ModelOptions{}))
		err := (&migrations.RenameField{ModelName: "model", OldName: "field", NewName: "new_field"}).StateForwards("app", st)
		if err == nil || !strings.Contains(err.Error(), "not found in ProjectState") {
			t.Fatalf("expected FieldDoesNotExist, got %v", err)
		}
	})

	// 85
	run("test_rename_referenced_field_state_forward", func(t *testing.T, env *migTestEnv) {
		st := migrations.NewProjectState()
		st.AddModel(migrations.NewModelState("app", "Model", []migrations.FieldState{
			autoPKField("id"),
			{Name: "field", Column: "field", Type: "IntegerField", Unique: true},
		}, migrations.ModelOptions{}))
		st.AddModel(migrations.NewModelState("app", "OtherModel", []migrations.FieldState{
			autoPKField("id"),
			{Name: "fk", Attname: "fk_id", Column: "fk_id", Type: "ForeignKey", Relation: &migrations.RelationState{Kind: "fk", TargetModel: "Model", ToField: "field", FromFields: []string{"self"}, ToFields: []string{"field"}}},
			{Name: "fo", Type: "ForeignObject", Relation: &migrations.RelationState{Kind: "fk", TargetModel: "Model", FromFields: []string{"fk"}, ToFields: []string{"field"}}},
		}, migrations.ModelOptions{}))
		op1 := &migrations.RenameField{ModelName: "Model", OldName: "field", NewName: "renamed"}
		ns := st.Clone()
		ormtest.AssertNoError(t, op1.StateForwards("app", ns))
		om, _ := ns.GetModel("app", "othermodel")
		fk, _ := om.GetField("fk")
		fo, _ := om.GetField("fo")
		if fk.Relation.ToField != "renamed" || fo.Relation.ToFields[0] != "renamed" {
			t.Fatalf("unexpected fk=%+v fo=%+v", fk.Relation, fo.Relation)
		}
		op2 := &migrations.RenameField{ModelName: "OtherModel", OldName: "fk", NewName: "renamed_fk"}
		ns2 := st.Clone()
		ormtest.AssertNoError(t, op2.StateForwards("app", ns2))
		om2, _ := ns2.GetModel("app", "othermodel")
		fo2, _ := om2.GetField("fo")
		if fo2.Relation.FromFields[0] != "renamed_fk" {
			t.Fatalf("expected fo.FromFields renamed to renamed_fk, got %+v", fo2.Relation)
		}
	})

	// 86
	run("test_alter_unique_together", func(t *testing.T, env *migTestEnv) {
		ps := env.setUpTestModel(t, "test_alunto", setUpTestModelOpts{})
		op := &migrations.AlterUniqueTogether{Name: "Pony", UniqueTogether: [][]string{{"pink", "weight"}}}
		if op.Describe() != "Alter unique_together for Pony (1 constraint(s))" || migrations.FormattedDescription(op) != "~ Alter unique_together for Pony (1 constraint(s))" {
			t.Fatalf("unexpected description: %q", op.Describe())
		}
		newState := ps.Clone()
		ormtest.AssertNoError(t, op.StateForwards("test_alunto", newState))
		env.execSQL(t, "INSERT INTO test_alunto_pony (pink, weight) VALUES (1, 1)")
		env.execSQL(t, "INSERT INTO test_alunto_pony (pink, weight) VALUES (1, 1)")
		env.execSQL(t, "DELETE FROM test_alunto_pony")
		se := env.schemaEditor(ctx, false)
		ormtest.AssertNoError(t, op.DatabaseForwards(ctx, "test_alunto", se, ps, newState))
		env.execSQL(t, "INSERT INTO test_alunto_pony (pink, weight) VALUES (1, 1)")
		env.execErrSQL(t, "INSERT INTO test_alunto_pony (pink, weight) VALUES (1, 1)")
		env.execSQL(t, "DELETE FROM test_alunto_pony")
		ormtest.AssertNoError(t, op.DatabaseBackwards(ctx, "test_alunto", se, newState, ps))
		env.execSQL(t, "INSERT INTO test_alunto_pony (pink, weight) VALUES (1, 1)")
		env.execSQL(t, "INSERT INTO test_alunto_pony (pink, weight) VALUES (1, 1)")
	})

	// 87
	run("test_alter_unique_together_remove", func(t *testing.T, env *migTestEnv) {
		op := &migrations.AlterUniqueTogether{Name: "Pony"}
		if op.Describe() != "Alter unique_together for Pony (0 constraint(s))" {
			t.Fatalf("Describe = %q", op.Describe())
		}
	})

	// 88
	run("test_remove_unique_together_on_pk_field", func(t *testing.T, env *migTestEnv) {
		if !env.db.Features().AllowsMultipleConstraintsOnSameFields() {
			t.Skip("backend disallows multiple constraints on same fields")
		}
		app := "test_rutopkf"
		tbl := app + "_pony"
		ps := env.applyOperations(t, app, migrations.NewProjectState(), &migrations.CreateModel{
			Name:    "Pony",
			Fields:  []migrations.FieldState{autoPKField("id")},
			Options: migrations.ModelOptions{UniqueTogether: [][]string{{"id"}}},
		})
		env.assertTableExists(t, tbl)
		op := &migrations.AlterUniqueTogether{Name: "Pony"}
		ns := ps.Clone()
		ormtest.AssertNoError(t, op.StateForwards(app, ns))
		se := env.schemaEditor(ctx, false)
		ormtest.AssertNoError(t, op.DatabaseForwards(ctx, app, se, ps, ns))
		// Verify PK constraint still remains while unique_together constraint is removed.
		hasPK := false
		uniqCount := 0
		for _, ci := range env.constraints(t, tbl) {
			if ci.PrimaryKey {
				hasPK = true
			} else if ci.Unique {
				uniqCount++
			}
		}
		if !hasPK || uniqCount != 0 {
			t.Fatalf("expected hasPK=true uniqCount=0, got hasPK=%v uniqCount=%d (%+v)", hasPK, uniqCount, env.constraints(t, tbl))
		}
	})

	// 89
	run("test_remove_unique_together_on_unique_field", func(t *testing.T, env *migTestEnv) {
		if !env.db.Features().AllowsMultipleConstraintsOnSameFields() {
			t.Skip("backend disallows multiple constraints on same fields")
		}
		app := "test_rutouf"
		ps := env.applyOperations(t, app, migrations.NewProjectState(), &migrations.CreateModel{
			Name:    "Pony",
			Fields:  []migrations.FieldState{autoPKField("id"), {Name: "name", Column: "name", Type: "CharField", MaxLength: 30, Unique: true}},
			Options: migrations.ModelOptions{UniqueTogether: [][]string{{"name"}}},
		})
		tbl := app + "_pony"
		op := &migrations.AlterUniqueTogether{Name: "Pony"}
		ns := ps.Clone()
		ormtest.AssertNoError(t, op.StateForwards(app, ns))
		se := env.schemaEditor(ctx, false)
		ormtest.AssertNoError(t, op.DatabaseForwards(ctx, app, se, ps, ns))
		nameUniq := 0
		for _, ci := range env.constraints(t, tbl) {
			if ci.Unique && !ci.PrimaryKey && len(ci.Columns) == 1 && ci.Columns[0] == "name" {
				nameUniq++
			}
		}
		if nameUniq != 1 {
			t.Fatalf("expected 1 remaining unique constraint on name, got %d (%+v)", nameUniq, env.constraints(t, tbl))
		}
	})

	// 90
	run("test_add_index", func(t *testing.T, env *migTestEnv) {
		ps := env.setUpTestModel(t, "test_adin", setUpTestModelOpts{})
		if _, err := migrations.NewAddIndex("Pony", migrations.IndexState{Fields: []string{"pink"}}); err == nil {
			t.Fatal("expected error for unnamed AddIndex")
		}
		op := &migrations.AddIndex{ModelName: "Pony", Index: migrations.IndexState{Name: "test_adin_pony_pink_idx", Fields: []string{"pink"}}}
		if migrations.FormattedDescription(op) != "+ "+op.Describe() {
			t.Fatalf("FormattedDescription = %q", migrations.FormattedDescription(op))
		}
		ns := ps.Clone()
		ormtest.AssertNoError(t, op.StateForwards("test_adin", ns))
		env.assertIndexNotExists(t, "test_adin_pony", "pink")
		se := env.schemaEditor(ctx, false)
		ormtest.AssertNoError(t, op.DatabaseForwards(ctx, "test_adin", se, ps, ns))
		env.assertIndexExists(t, "test_adin_pony", "pink")
		ormtest.AssertNoError(t, op.DatabaseBackwards(ctx, "test_adin", se, ns, ps))
		env.assertIndexNotExists(t, "test_adin_pony", "pink")
	})

	// 91
	run("test_remove_index", func(t *testing.T, env *migTestEnv) {
		ps := env.setUpTestModel(t, "test_rmin", setUpTestModelOpts{multicolIndex: true})
		env.assertIndexExists(t, "test_rmin_pony", "pink", "weight")
		op := &migrations.RemoveIndex{ModelName: "Pony", Name: "pony_test_idx"}
		if migrations.FormattedDescription(op) != "- Remove index pony_test_idx from Pony" {
			t.Fatalf("FormattedDescription = %q", migrations.FormattedDescription(op))
		}
		ns := ps.Clone()
		ormtest.AssertNoError(t, op.StateForwards("test_rmin", ns))
		se := env.schemaEditor(ctx, false)
		ormtest.AssertNoError(t, op.DatabaseForwards(ctx, "test_rmin", se, ps, ns))
		env.assertIndexNotExists(t, "test_rmin_pony", "pink", "weight")
		ormtest.AssertNoError(t, op.DatabaseBackwards(ctx, "test_rmin", se, ns, ps))
		env.assertIndexExists(t, "test_rmin_pony", "pink", "weight")

		ps2 := env.applyOperations(t, "test_rmin", ps.Clone(),
			&migrations.RemoveIndex{ModelName: "Pony", Name: "pony_test_idx"},
			&migrations.RemoveField{ModelName: "Pony", Name: "pink"},
		)
		env.assertColumnNotExists(t, "test_rmin_pony", "pink")
		env.assertIndexNotExists(t, "test_rmin_pony", "pink", "weight")
		env.unapplyOperations(t, "test_rmin", ps,
			&migrations.RemoveIndex{ModelName: "Pony", Name: "pony_test_idx"},
			&migrations.RemoveField{ModelName: "Pony", Name: "pink"},
		)
		env.assertIndexExists(t, "test_rmin_pony", "pink", "weight")
		_ = ps2
	})

	// 92
	run("test_rename_index", func(t *testing.T, env *migTestEnv) {
		app := "test_rnin"
		ps := env.setUpTestModel(t, app, setUpTestModelOpts{index: true})
		tbl := app + "_pony"
		env.assertIndexNameExists(t, tbl, "pony_pink_idx")
		op := &migrations.RenameIndex{ModelName: "Pony", OldName: "pony_pink_idx", NewName: "new_pony_test_idx"}
		if migrations.FormattedDescription(op) != "~ Rename index pony_pink_idx on Pony to new_pony_test_idx" {
			t.Fatalf("FormattedDescription = %q", migrations.FormattedDescription(op))
		}
		ns := ps.Clone()
		ormtest.AssertNoError(t, op.StateForwards(app, ns))
		expectedQ := 2
		if env.db.Features().CanRenameIndex() {
			expectedQ = 1
		}
		se := env.schemaEditor(ctx, false)
		env.assertNumQueries(t, expectedQ, func() {
			ormtest.AssertNoError(t, op.DatabaseForwards(ctx, app, se, ps, ns))
		})
		env.assertIndexNameNotExists(t, tbl, "pony_pink_idx")
		env.assertIndexNameExists(t, tbl, "new_pony_test_idx")
		env.assertNumQueries(t, expectedQ, func() {
			ormtest.AssertNoError(t, op.DatabaseBackwards(ctx, app, se, ns, ps))
		})
		env.assertIndexNameExists(t, tbl, "pony_pink_idx")
		env.assertIndexNameNotExists(t, tbl, "new_pony_test_idx")
	})

	// 93
	run("test_rename_index_arguments", func(t *testing.T, env *migTestEnv) {
		if _, err := migrations.NewRenameIndex("Pony", "new", "old", "weight", "pink"); err == nil || !strings.Contains(err.Error(), "mutually exclusive") {
			t.Fatalf("expected mutually exclusive error, got %v", err)
		}
		if _, err := migrations.NewRenameIndex("Pony", "new", ""); err == nil || !strings.Contains(err.Error(), "requires one of old_name and old_fields") {
			t.Fatalf("expected missing args error, got %v", err)
		}
	})

	// 94
	run("test_rename_index_unnamed_index", func(t *testing.T, env *migTestEnv) {
		app := "test_rninui"
		ps := env.applyOperations(t, app, migrations.NewProjectState(), &migrations.CreateModel{
			Name:    "Pony",
			Fields:  []migrations.FieldState{autoPKField("id"), {Name: "pink", Column: "pink", Type: "IntegerField", HasDefault: true, Default: 3}, {Name: "weight", Column: "weight", Type: "FloatField"}},
			Options: migrations.ModelOptions{IndexTogether: [][]string{{"weight", "pink"}}},
		})
		tbl := app + "_pony"
		env.assertIndexNameNotExists(t, tbl, "new_pony_test_idx")
		op := &migrations.RenameIndex{ModelName: "Pony", NewName: "new_pony_test_idx", OldFields: []string{"weight", "pink"}}
		ns := ps.Clone()
		ormtest.AssertNoError(t, op.StateForwards(app, ns))
		se := env.schemaEditor(ctx, false)
		ormtest.AssertNoError(t, op.DatabaseForwards(ctx, app, se, ps, ns))
		env.assertIndexNameExists(t, tbl, "new_pony_test_idx")
		env.assertNumQueries(t, 0, func() {
			ormtest.AssertNoError(t, op.DatabaseBackwards(ctx, app, se, ns, ps))
		})
		env.assertIndexNameExists(t, tbl, "new_pony_test_idx")
	})

	// 95
	run("test_rename_index_unknown_unnamed_index", func(t *testing.T, env *migTestEnv) {
		app := "test_rninuui"
		ps := env.setUpTestModel(t, app, setUpTestModelOpts{})
		op := &migrations.RenameIndex{ModelName: "Pony", NewName: "new_pony_test_idx", OldFields: []string{"weight", "pink"}}
		ns := ps.Clone()
		ormtest.AssertNoError(t, op.StateForwards(app, ns))
		se := env.schemaEditor(ctx, false)
		err := op.DatabaseForwards(ctx, app, se, ps, ns)
		if err == nil || !strings.Contains(err.Error(), "Found wrong number (0) of indexes for test_rninuui_pony(weight, pink).") {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	// 96
	run("test_rename_index_unnamed_index_with_unique_index", func(t *testing.T, env *migTestEnv) {
		if !env.db.Features().AllowsMultipleConstraintsOnSameFields() {
			t.Skip("backend disallows multiple constraints on same fields")
		}
		app := "test_rninuniwui"
		ps := env.setUpTestModel(t, app, setUpTestModelOpts{multicolIndex: true, uniqueTogether: true})
		tbl := app + "_pony"
		env.assertIndexNameNotExists(t, tbl, "new_pony_test_idx")
		op := &migrations.RenameIndex{ModelName: "Pony", NewName: "new_pony_test_idx", OldFields: []string{"pink", "weight"}}
		ns := ps.Clone()
		ormtest.AssertNoError(t, op.StateForwards(app, ns))
		se := env.schemaEditor(ctx, false)
		ormtest.AssertNoError(t, op.DatabaseForwards(ctx, app, se, ps, ns))
		env.assertIndexNameExists(t, tbl, "new_pony_test_idx")
	})

	// 97
	run("test_add_index_state_forwards", func(t *testing.T, env *migTestEnv) {
		ps := migrations.NewProjectState()
		ps.AddModel(migrations.NewModelState("migrations", "Pony", []migrations.FieldState{autoPKField("id")}, migrations.ModelOptions{}))
		_, _ = ps.Apps()
		op := &migrations.AddIndex{ModelName: "Pony", Index: migrations.IndexState{Name: "test_idx", Fields: []string{"id"}}}
		ormtest.AssertNoError(t, op.StateForwards("migrations", ps))
		m, _ := ps.GetModel("migrations", "pony")
		if len(m.Options.Indexes) != 1 {
			t.Fatalf("expected 1 index, got %+v", m.Options.Indexes)
		}
	})

	// 98
	run("test_remove_index_state_forwards", func(t *testing.T, env *migTestEnv) {
		ps := migrations.NewProjectState()
		ps.AddModel(migrations.NewModelState("migrations", "Pony", []migrations.FieldState{autoPKField("id")}, migrations.ModelOptions{
			Indexes: []migrations.IndexState{{Name: "test_idx", Fields: []string{"id"}}},
		}))
		op := &migrations.RemoveIndex{ModelName: "Pony", Name: "test_idx"}
		ormtest.AssertNoError(t, op.StateForwards("migrations", ps))
		m, _ := ps.GetModel("migrations", "pony")
		if len(m.Options.Indexes) != 0 {
			t.Fatalf("expected 0 indexes, got %+v", m.Options.Indexes)
		}
	})

	// 99
	run("test_rename_index_state_forwards", func(t *testing.T, env *migTestEnv) {
		ps := migrations.NewProjectState()
		ps.AddModel(migrations.NewModelState("migrations", "Pony", []migrations.FieldState{autoPKField("id")}, migrations.ModelOptions{
			Indexes: []migrations.IndexState{{Name: "old_idx", Fields: []string{"id"}}},
		}))
		op := &migrations.RenameIndex{ModelName: "Pony", OldName: "old_idx", NewName: "new_idx"}
		ormtest.AssertNoError(t, op.StateForwards("migrations", ps))
		m, _ := ps.GetModel("migrations", "pony")
		if m.Options.Indexes[0].Name != "new_idx" {
			t.Fatalf("got index %+v", m.Options.Indexes)
		}
	})

	// 100
	run("test_rename_index_state_forwards_unnamed_index", func(t *testing.T, env *migTestEnv) {
		ps := migrations.NewProjectState()
		ps.AddModel(migrations.NewModelState("migrations", "Pony", []migrations.FieldState{autoPKField("id"), {Name: "pink", Type: "IntegerField"}}, migrations.ModelOptions{
			IndexTogether: [][]string{{"id", "pink"}},
		}))
		op := &migrations.RenameIndex{ModelName: "Pony", OldFields: []string{"id", "pink"}, NewName: "new_idx"}
		ormtest.AssertNoError(t, op.StateForwards("migrations", ps))
		m, _ := ps.GetModel("migrations", "pony")
		if len(m.Options.IndexTogether) != 0 || len(m.Options.Indexes) != 1 || m.Options.Indexes[0].Name != "new_idx" {
			t.Fatalf("unexpected model state: %+v", m.Options)
		}
	})

	// 101
	run("test_add_func_index", func(t *testing.T, env *migTestEnv) {
		if !env.db.Features().SupportsExpressionIndexes() {
			t.Skip("backend does not support expression indexes")
		}
		app := "test_addfuncin"
		idxName := app + "_pony_abs_idx"
		tbl := app + "_pony"
		ps := env.setUpTestModel(t, app, setUpTestModelOpts{})
		op := &migrations.AddIndex{
			ModelName: "Pony",
			Index:     migrations.IndexState{Name: idxName, Expressions: []string{"ABS(weight)"}},
		}
		ns := ps.Clone()
		ormtest.AssertNoError(t, op.StateForwards(app, ns))
		env.assertIndexNameNotExists(t, tbl, idxName)
		se := env.schemaEditor(ctx, false)
		ormtest.AssertNoError(t, op.DatabaseForwards(ctx, app, se, ps, ns))
		env.assertIndexNameExists(t, tbl, idxName)
		ormtest.AssertNoError(t, op.DatabaseBackwards(ctx, app, se, ns, ps))
		env.assertIndexNameNotExists(t, tbl, idxName)
	})

	// 102
	run("test_remove_func_index", func(t *testing.T, env *migTestEnv) {
		if !env.db.Features().SupportsExpressionIndexes() {
			t.Skip("backend does not support expression indexes")
		}
		app := "test_rmfuncin"
		idxName := app + "_pony_abs_idx"
		tbl := app + "_pony"
		ps := env.setUpTestModel(t, app, setUpTestModelOpts{
			indexes: []migrations.IndexState{{Name: idxName, Expressions: []string{"ABS(weight)"}}},
		})
		env.assertIndexNameExists(t, tbl, idxName)
		op := &migrations.RemoveIndex{ModelName: "Pony", Name: idxName}
		ns := ps.Clone()
		ormtest.AssertNoError(t, op.StateForwards(app, ns))
		se := env.schemaEditor(ctx, false)
		ormtest.AssertNoError(t, op.DatabaseForwards(ctx, app, se, ps, ns))
		env.assertIndexNameNotExists(t, tbl, idxName)
		ormtest.AssertNoError(t, op.DatabaseBackwards(ctx, app, se, ns, ps))
		env.assertIndexNameExists(t, tbl, idxName)
	})

	// 103
	run("test_alter_field_with_func_index", func(t *testing.T, env *migTestEnv) {
		if !env.db.Features().SupportsExpressionIndexes() {
			t.Skip("backend does not support expression indexes")
		}
		app := "test_alfuncin"
		idxName := app + "_pony_idx"
		tbl := app + "_pony"
		ps := env.setUpTestModel(t, app, setUpTestModelOpts{
			indexes: []migrations.IndexState{{Name: idxName, Expressions: []string{"ABS(pink)"}}},
		})
		op := &migrations.AlterField{ModelName: "Pony", Name: "pink", Field: migrations.FieldState{Name: "pink", Column: "pink", Type: "IntegerField", Null: true}}
		ns := ps.Clone()
		ormtest.AssertNoError(t, op.StateForwards(app, ns))
		se := env.schemaEditor(ctx, false)
		ormtest.AssertNoError(t, op.DatabaseForwards(ctx, app, se, ps, ns))
		env.assertIndexNameExists(t, tbl, idxName)
		ormtest.AssertNoError(t, op.DatabaseBackwards(ctx, app, se, ns, ps))
		env.assertIndexNameExists(t, tbl, idxName)
	})

	// 104
	run("test_alter_field_with_index", func(t *testing.T, env *migTestEnv) {
		app := "test_alin"
		ps := env.setUpTestModel(t, app, setUpTestModelOpts{index: true})
		op := &migrations.AlterField{ModelName: "Pony", Name: "pink", Field: migrations.FieldState{Name: "pink", Column: "pink", Type: "IntegerField", Null: true}}
		ns := ps.Clone()
		ormtest.AssertNoError(t, op.StateForwards(app, ns))
		se := env.schemaEditor(ctx, false)
		ormtest.AssertNoError(t, op.DatabaseForwards(ctx, app, se, ps, ns))
		env.assertIndexNameExists(t, app+"_pony", "pony_pink_idx")
		ormtest.AssertNoError(t, op.DatabaseBackwards(ctx, app, se, ns, ps))
		env.assertIndexNameExists(t, app+"_pony", "pony_pink_idx")
	})

	// 105
	run("test_alter_index_together", func(t *testing.T, env *migTestEnv) {
		ps := env.setUpTestModel(t, "test_alinto", setUpTestModelOpts{})
		op := &migrations.AlterIndexTogether{Name: "Pony", IndexTogether: [][]string{{"pink", "weight"}}}
		if migrations.FormattedDescription(op) != "~ "+op.Describe() {
			t.Fatalf("FormattedDescription = %q", migrations.FormattedDescription(op))
		}
		ns := ps.Clone()
		ormtest.AssertNoError(t, op.StateForwards("test_alinto", ns))
		env.assertIndexNotExists(t, "test_alinto_pony", "pink", "weight")
		se := env.schemaEditor(ctx, false)
		ormtest.AssertNoError(t, op.DatabaseForwards(ctx, "test_alinto", se, ps, ns))
		env.assertIndexExists(t, "test_alinto_pony", "pink", "weight")
		ormtest.AssertNoError(t, op.DatabaseBackwards(ctx, "test_alinto", se, ns, ps))
		env.assertIndexNotExists(t, "test_alinto_pony", "pink", "weight")
	})

	// 106
	run("test_alter_index_together_remove", func(t *testing.T, env *migTestEnv) {
		op := &migrations.AlterIndexTogether{Name: "Pony"}
		if op.Describe() != "Alter index_together for Pony (0 constraint(s))" {
			t.Fatalf("Describe = %q", op.Describe())
		}
	})

	// 107
	run("test_alter_index_together_remove_with_unique_together", func(t *testing.T, env *migTestEnv) {
		if !env.db.Features().AllowsMultipleConstraintsOnSameFields() {
			t.Skip("backend disallows multiple constraints on same fields")
		}
		app := "test_alintorwut"
		ps := env.setUpTestModel(t, app, setUpTestModelOpts{uniqueTogether: true})
		ps = env.applyOperations(t, app, ps, &migrations.AlterIndexTogether{Name: "Pony", IndexTogether: [][]string{{"pink", "weight"}}})
		ps = env.applyOperations(t, app, ps, &migrations.AlterIndexTogether{Name: "Pony"})
		env.assertIndexNotExists(t, app+"_pony", "pink", "weight")
		// Unique constraint on (pink, weight) must still exist.
		env.execSQL(t, fmt.Sprintf("INSERT INTO %s_pony (pink, weight) VALUES (1, 1)", app))
		env.execErrSQL(t, fmt.Sprintf("INSERT INTO %s_pony (pink, weight) VALUES (1, 1)", app))
		_ = ps
	})
}
