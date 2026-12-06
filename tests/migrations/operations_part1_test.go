package migrations_test

import (
	"context"
	"fmt"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/migrations"
	"github.com/jlmorton/gjango/db/types"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

func TestOperationTestsPart1(t *testing.T) {
	ctx := context.Background()
	run := func(name string, fn func(t *testing.T, env *migTestEnv)) {
		t.Run("OperationTests/"+name, func(t *testing.T) {
			env := openMigTestDB(t)
			fn(t, env)
		})
	}

	// 1
	run("test_create_model", func(t *testing.T, env *migTestEnv) {
		op := &migrations.CreateModel{
			Name: "Pony",
			Fields: []migrations.FieldState{
				autoPKField("id"),
				{Name: "pink", Attname: "pink", Column: "pink", Type: "IntegerField", HasDefault: true, Default: 1},
			},
		}
		if got := op.Describe(); got != "Create model Pony" {
			t.Fatalf("Describe() = %q", got)
		}
		if got := migrations.FormattedDescription(op); got != "+ Create model Pony" {
			t.Fatalf("FormattedDescription() = %q", got)
		}
		if got := op.MigrationNameFragment(); got != "pony" {
			t.Fatalf("MigrationNameFragment() = %q", got)
		}
		ps := migrations.NewProjectState()
		newState := ps.Clone()
		ormtest.AssertNoError(t, op.StateForwards("test_crmo", newState))
		if m, ok := newState.GetModel("test_crmo", "pony"); !ok || m.Name != "Pony" || len(m.Fields) != 2 {
			t.Fatalf("unexpected model state: %+v", m)
		}
		env.assertTableNotExists(t, "test_crmo_pony")
		se := env.schemaEditor(ctx, false)
		ormtest.AssertNoError(t, op.DatabaseForwards(ctx, "test_crmo", se, ps, newState))
		env.assertTableExists(t, "test_crmo_pony")
		ormtest.AssertNoError(t, op.DatabaseBackwards(ctx, "test_crmo", se, newState, ps))
		env.assertTableNotExists(t, "test_crmo_pony")
		name, args, kwargs := op.Deconstruct()
		if name != "CreateModel" || len(args) != 0 {
			t.Fatalf("deconstruct = %s %v", name, args)
		}
		if _, ok := kwargs["fields"]; !ok {
			t.Fatal("missing fields in deconstruct")
		}
		op2 := &migrations.CreateModel{Name: "Foo", Managers: []string{"objects"}}
		if _, _, kw2 := op2.Deconstruct(); len(kw2) == 0 {
			t.Fatal("expected name in deconstruct")
		}
	})

	// 2
	run("test_create_model_with_duplicate_field_name", func(t *testing.T, env *migTestEnv) {
		_, err := migrations.NewCreateModel("test_crmo", "Pony", []migrations.FieldState{
			autoPKField("id"),
			{Name: "pink", Type: "TextField"},
			{Name: "pink", Type: "IntegerField", HasDefault: true, Default: 1},
		}, migrations.ModelOptions{}, nil, nil)
		if err == nil || !strings.Contains(err.Error(), "Found duplicate value pink in CreateModel fields argument.") {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	// 3
	run("test_create_model_with_duplicate_base", func(t *testing.T, env *migTestEnv) {
		// unused env intentionally works cleanly
		_, err := migrations.NewCreateModel("test_crmo", "Pony", nil, migrations.ModelOptions{}, []string{"test_crmo.Pony", "test_crmo.pony"}, nil)
		if err == nil || !strings.Contains(err.Error(), "Found duplicate value test_crmo.pony in CreateModel bases argument.") {
			t.Fatalf("unexpected error: %v", err)
		}
		_, err = migrations.NewCreateModel("migrations", "Pony", nil, migrations.ModelOptions{}, []string{"migrations.UnicodeModel", "UnicodeModel"}, nil)
		if err == nil || !strings.Contains(err.Error(), "Found duplicate value migrations.unicodemodel in CreateModel bases argument.") {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	// 4
	run("test_create_model_with_duplicate_manager_name", func(t *testing.T, env *migTestEnv) {
		_, err := migrations.NewCreateModel("test_crmo", "Pony", nil, migrations.ModelOptions{}, nil, []string{"objects", "objects"})
		if err == nil || !strings.Contains(err.Error(), "Found duplicate value objects in CreateModel managers argument.") {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	// 5
	run("test_create_model_with_unique_after", func(t *testing.T, env *migTestEnv) {
		op1 := &migrations.CreateModel{
			Name:   "Pony",
			Fields: []migrations.FieldState{autoPKField("id"), {Name: "pink", Column: "pink", Type: "IntegerField", HasDefault: true, Default: 1}},
		}
		op2 := &migrations.CreateModel{
			Name: "Rider",
			Fields: []migrations.FieldState{
				autoPKField("id"),
				{Name: "number", Column: "number", Type: "IntegerField", HasDefault: true, Default: 1},
				{Name: "pony", Attname: "pony_id", Column: "pony_id", Type: "ForeignKey", Relation: &migrations.RelationState{Kind: "fk", TargetModel: "test_crmoua.Pony", OnDelete: types.CASCADE}},
			},
		}
		op3 := &migrations.AlterUniqueTogether{Name: "Rider", UniqueTogether: [][]string{{"number", "pony"}}}
		env.assertTableNotExists(t, "test_crmoua_pony")
		env.assertTableNotExists(t, "test_crmoua_rider")
		env.applyOperations(t, "test_crmoua", migrations.NewProjectState(), op1, op2, op3)
		env.assertTableExists(t, "test_crmoua_pony")
		env.assertTableExists(t, "test_crmoua_rider")
	})

	// 6
	run("test_create_model_m2m", func(t *testing.T, env *migTestEnv) {
		ps := env.setUpTestModel(t, "test_crmomm", setUpTestModelOpts{secondModel: true})
		op := &migrations.CreateModel{
			Name: "Rider",
			Fields: []migrations.FieldState{
				autoPKField("id"),
				{Name: "ponies", Type: "ManyToManyField", Relation: &migrations.RelationState{Kind: "m2m", TargetModel: "Pony"}},
				{Name: "stables", Type: "ManyToManyField", Relation: &migrations.RelationState{Kind: "m2m", TargetModel: "Stable", DBTable: "custom_db_table"}},
			},
		}
		newState := ps.Clone()
		ormtest.AssertNoError(t, op.StateForwards("test_crmomm", newState))
		env.assertTableNotExists(t, "test_crmomm_rider")
		env.assertTableNotExists(t, "test_crmomm_rider_ponies")
		env.assertTableNotExists(t, "custom_db_table")
		se := env.schemaEditor(ctx, false)
		ormtest.AssertNoError(t, op.DatabaseForwards(ctx, "test_crmomm", se, ps, newState))
		env.assertTableExists(t, "test_crmomm_rider")
		env.assertTableExists(t, "test_crmomm_rider_ponies")
		env.assertTableExists(t, "custom_db_table")
		ormtest.AssertNoError(t, op.DatabaseBackwards(ctx, "test_crmomm", se, newState, ps))
		env.assertTableNotExists(t, "test_crmomm_rider")
		env.assertTableNotExists(t, "test_crmomm_rider_ponies")
		env.assertTableNotExists(t, "custom_db_table")
	})

	// 7
	run("test_create_fk_models_to_pk_field_db_collation", func(t *testing.T, env *migTestEnv) {
		if env.db.Features() == nil || !env.db.Features().SupportsCollationOnCharField() {
			t.Skip("backend does not support db_collation on CharField")
		}
		coll := env.db.Features().TestCollations()["non_default"]
		if coll == "" {
			t.Skip("no non_default test collation")
		}
		op1 := &migrations.CreateModel{
			Name: "App",
			Fields: []migrations.FieldState{
				{Name: "id", Column: "id", Type: "CharField", MaxLength: 255, PrimaryKey: true, DBCollation: coll},
			},
		}
		op2 := &migrations.CreateModel{
			Name: "Page",
			Fields: []migrations.FieldState{
				{Name: "id", Column: "id", Type: "CharField", MaxLength: 255, PrimaryKey: true},
				{Name: "app", Attname: "app_id", Column: "app_id", Type: "ForeignKey", Relation: &migrations.RelationState{Kind: "fk", TargetModel: "App", OnDelete: types.CASCADE}},
			},
		}
		env.applyOperations(t, "test_fkcoll", migrations.NewProjectState(), op1, op2)
		env.assertTableExists(t, "test_fkcoll_app")
		env.assertTableExists(t, "test_fkcoll_page")
	})

	// 8
	run("test_create_model_inheritance", func(t *testing.T, env *migTestEnv) {
		ps := env.setUpTestModel(t, "test_crmoin", setUpTestModelOpts{mtiModel: true})
		env.assertTableExists(t, "test_crmoin_pony")
		env.assertTableExists(t, "test_crmoin_shetlandpony")
		env.assertColumnExists(t, "test_crmoin_shetlandpony", "pony_ptr_id")
		_ = ps
	})

	// 9
	run("test_create_proxy_model", func(t *testing.T, env *migTestEnv) {
		op := &migrations.CreateModel{
			Name:    "ProxyPony",
			Options: migrations.ModelOptions{Proxy: true},
			Bases:   []string{"test_crprmo.Pony"},
		}
		ps := env.setUpTestModel(t, "test_crprmo", setUpTestModelOpts{})
		newState := ps.Clone()
		ormtest.AssertNoError(t, op.StateForwards("test_crprmo", newState))
		if _, ok := newState.GetModel("test_crprmo", "proxypony"); !ok {
			t.Fatal("expected ProxyPony in state")
		}
		env.assertTableNotExists(t, "test_crprmo_proxypony")
		se := env.schemaEditor(ctx, false)
		ormtest.AssertNoError(t, op.DatabaseForwards(ctx, "test_crprmo", se, ps, newState))
		env.assertTableNotExists(t, "test_crprmo_proxypony")
		ormtest.AssertNoError(t, op.DatabaseBackwards(ctx, "test_crprmo", se, newState, ps))
		env.assertTableNotExists(t, "test_crprmo_proxypony")
	})

	// 10
	run("test_create_unmanaged_model", func(t *testing.T, env *migTestEnv) {
		op := &migrations.CreateModel{
			Name:    "UnmanagedPony",
			Fields:  []migrations.FieldState{autoPKField("id"), {Name: "pink", Column: "pink", Type: "IntegerField"}},
			Options: migrations.ModelOptions{Managed: boolPtr(false)},
		}
		ps := migrations.NewProjectState()
		newState := ps.Clone()
		ormtest.AssertNoError(t, op.StateForwards("test_crunmo", newState))
		se := env.schemaEditor(ctx, false)
		ormtest.AssertNoError(t, op.DatabaseForwards(ctx, "test_crunmo", se, ps, newState))
		env.assertTableNotExists(t, "test_crunmo_unmanagedpony")
		ormtest.AssertNoError(t, op.DatabaseBackwards(ctx, "test_crunmo", se, newState, ps))
		env.assertTableNotExists(t, "test_crunmo_unmanagedpony")
	})

	// 11
	run("test_create_model_with_constraint", func(t *testing.T, env *migTestEnv) {
		if env.db.Features() == nil || !env.db.Features().SupportsTableCheckConstraints() {
			t.Skip("backend does not support table check constraints")
		}
		cc := migrations.ConstraintState{
			Kind:  backend.ConstraintCheck,
			Name:  "test_constraint_pony_pink_gt_2",
			Check: orm.Q(orm.KV{"pink__gt": 2}),
		}
		op := &migrations.CreateModel{
			Name:    "Pony",
			Fields:  []migrations.FieldState{autoPKField("id"), {Name: "pink", Column: "pink", Type: "IntegerField", HasDefault: true, Default: 3}},
			Options: migrations.ModelOptions{Constraints: []migrations.ConstraintState{cc}},
		}
		ps := migrations.NewProjectState()
		newState := ps.Clone()
		ormtest.AssertNoError(t, op.StateForwards("test_crmo", newState))
		env.assertTableNotExists(t, "test_crmo_pony")
		se := env.schemaEditor(ctx, false)
		ormtest.AssertNoError(t, op.DatabaseForwards(ctx, "test_crmo", se, ps, newState))
		env.assertTableExists(t, "test_crmo_pony")
		env.execErrSQL(t, "INSERT INTO test_crmo_pony (id, pink) VALUES (1, 1)")
		ormtest.AssertNoError(t, op.DatabaseBackwards(ctx, "test_crmo", se, newState, ps))
		env.assertTableNotExists(t, "test_crmo_pony")
	})

	// 12
	run("test_create_model_with_boolean_expression_in_check_constraint", func(t *testing.T, env *migTestEnv) {
		if env.db.Features() == nil || !env.db.Features().SupportsTableCheckConstraints() {
			t.Skip("backend does not support table check constraints")
		}
		appLabel := "test_crmobechc"
		c1 := migrations.ConstraintState{
			Kind:     backend.ConstraintCheck,
			Name:     appLabel + "_price_lt_1000_raw",
			CheckSQL: "price < 1000",
		}
		c2 := migrations.ConstraintState{
			Kind:  backend.ConstraintCheck,
			Name:  appLabel + "_price_neq_500_wrap",
			Check: orm.Or(orm.Q(orm.KV{"price__gt": 500}), orm.Q(orm.KV{"price__lt": 500})),
		}
		op := &migrations.CreateModel{
			Name:    "Product",
			Fields:  []migrations.FieldState{autoPKField("id"), {Name: "price", Column: "price", Type: "IntegerField", Null: true}},
			Options: migrations.ModelOptions{Constraints: []migrations.ConstraintState{c1, c2}},
		}
		env.applyOperations(t, appLabel, migrations.NewProjectState(), op)
		tbl := appLabel + "_product"
		env.assertTableExists(t, tbl)
		env.execErrSQL(t, fmt.Sprintf("INSERT INTO %s (id, price) VALUES (1, 1000)", tbl))
		env.execSQL(t, fmt.Sprintf("INSERT INTO %s (id, price) VALUES (1, 999)", tbl))
		env.execErrSQL(t, fmt.Sprintf("INSERT INTO %s (id, price) VALUES (2, 500)", tbl))
		env.execSQL(t, fmt.Sprintf("INSERT INTO %s (id, price) VALUES (2, 499)", tbl))
	})

	// 13
	run("test_create_model_with_partial_unique_constraint", func(t *testing.T, env *migTestEnv) {
		pu := migrations.ConstraintState{
			Kind:      backend.ConstraintUnique,
			Name:      "test_constraint_pony_pink_for_weight_gt_5_uniq",
			Fields:    []string{"pink"},
			Condition: orm.Q(orm.KV{"weight__gt": 5}),
		}
		op := &migrations.CreateModel{
			Name: "Pony",
			Fields: []migrations.FieldState{
				autoPKField("id"),
				{Name: "pink", Column: "pink", Type: "IntegerField", HasDefault: true, Default: 3},
				{Name: "weight", Column: "weight", Type: "FloatField"},
			},
			Options: migrations.ModelOptions{Constraints: []migrations.ConstraintState{pu}},
		}
		ps := migrations.NewProjectState()
		newState := ps.Clone()
		ormtest.AssertNoError(t, op.StateForwards("test_crmo", newState))
		se := env.schemaEditor(ctx, false)
		ormtest.AssertNoError(t, op.DatabaseForwards(ctx, "test_crmo", se, ps, newState))
		env.assertTableExists(t, "test_crmo_pony")
		env.execSQL(t, "INSERT INTO test_crmo_pony (pink, weight) VALUES (1, 4.0)")
		env.execSQL(t, "INSERT INTO test_crmo_pony (pink, weight) VALUES (1, 4.0)")
		env.execSQL(t, "INSERT INTO test_crmo_pony (pink, weight) VALUES (1, 6.0)")
		if env.db.Features().SupportsPartialIndexes() {
			env.execErrSQL(t, "INSERT INTO test_crmo_pony (pink, weight) VALUES (1, 7.0)")
		} else {
			env.execSQL(t, "INSERT INTO test_crmo_pony (pink, weight) VALUES (1, 7.0)")
		}
		ormtest.AssertNoError(t, op.DatabaseBackwards(ctx, "test_crmo", se, newState, ps))
		env.assertTableNotExists(t, "test_crmo_pony")
	})

	// 14
	run("test_create_model_with_deferred_unique_constraint", func(t *testing.T, env *migTestEnv) {
		du := migrations.ConstraintState{
			Kind:       backend.ConstraintUnique,
			Name:       "deferrable_pink_constraint",
			Fields:     []string{"pink"},
			Deferrable: backend.DeferrableDeferred,
		}
		op := &migrations.CreateModel{
			Name:    "Pony",
			Fields:  []migrations.FieldState{autoPKField("id"), {Name: "pink", Column: "pink", Type: "IntegerField", HasDefault: true, Default: 3}},
			Options: migrations.ModelOptions{Constraints: []migrations.ConstraintState{du}},
		}
		ps := migrations.NewProjectState()
		newState := ps.Clone()
		ormtest.AssertNoError(t, op.StateForwards("test_crmo", newState))
		se := env.schemaEditor(ctx, false)
		ormtest.AssertNoError(t, op.DatabaseForwards(ctx, "test_crmo", se, ps, newState))
		env.assertTableExists(t, "test_crmo_pony")
		env.execSQL(t, "INSERT INTO test_crmo_pony (pink) VALUES (1)")
		if env.db.Features().SupportsDeferrableUniqueConstraints() {
			err := conn.Atomic(ctx, env.db, conn.AtomicOptions{}, func(txCtx context.Context) error {
				_, err := env.db.ExecContext(txCtx, "INSERT INTO test_crmo_pony (id, pink) VALUES (99, 1)")
				if err != nil {
					return err
				}
				_, err = env.db.ExecContext(txCtx, "UPDATE test_crmo_pony SET pink = 2 WHERE id = 99")
				return err
			})
			ormtest.AssertNoError(t, err)
			err = conn.Atomic(ctx, env.db, conn.AtomicOptions{}, func(txCtx context.Context) error {
				if _, err := env.db.ExecContext(txCtx, `SET CONSTRAINTS "deferrable_pink_constraint" IMMEDIATE`); err != nil {
					return err
				}
				_, err := env.db.ExecContext(txCtx, "INSERT INTO test_crmo_pony (pink) VALUES (1)")
				return err
			})
			if err == nil {
				t.Fatal("expected IntegrityError on immediate constraint")
			}
		} else {
			env.execSQL(t, "INSERT INTO test_crmo_pony (pink) VALUES (1)")
		}
		ormtest.AssertNoError(t, op.DatabaseBackwards(ctx, "test_crmo", se, newState, ps))
		env.assertTableNotExists(t, "test_crmo_pony")
	})

	// 15
	run("test_create_model_with_covering_unique_constraint", func(t *testing.T, env *migTestEnv) {
		if !env.db.Features().SupportsCoveringIndexes() {
			t.Skip("backend does not support covering indexes")
		}
		cu := migrations.ConstraintState{
			Kind:    backend.ConstraintUnique,
			Name:    "test_constraint_pony_pink_covering_weight",
			Fields:  []string{"pink"},
			Include: []string{"weight"},
		}
		op := &migrations.CreateModel{
			Name: "Pony",
			Fields: []migrations.FieldState{
				autoPKField("id"),
				{Name: "pink", Column: "pink", Type: "IntegerField", HasDefault: true, Default: 3},
				{Name: "weight", Column: "weight", Type: "FloatField"},
			},
			Options: migrations.ModelOptions{Constraints: []migrations.ConstraintState{cu}},
		}
		ps := migrations.NewProjectState()
		newState := ps.Clone()
		ormtest.AssertNoError(t, op.StateForwards("test_crmo", newState))
		se := env.schemaEditor(ctx, false)
		ormtest.AssertNoError(t, op.DatabaseForwards(ctx, "test_crmo", se, ps, newState))
		env.assertTableExists(t, "test_crmo_pony")
		env.execSQL(t, "INSERT INTO test_crmo_pony (pink, weight) VALUES (1, 4.0)")
		env.execErrSQL(t, "INSERT INTO test_crmo_pony (pink, weight) VALUES (1, 7.0)")
		ormtest.AssertNoError(t, op.DatabaseBackwards(ctx, "test_crmo", se, newState, ps))
		env.assertTableNotExists(t, "test_crmo_pony")
	})

	// 16
	run("test_create_model_managers", func(t *testing.T, env *migTestEnv) {
		ps := env.setUpTestModel(t, "test_cmoma", setUpTestModelOpts{})
		op := &migrations.CreateModel{
			Name:     "Food",
			Fields:   []migrations.FieldState{autoPKField("id")},
			Managers: []string{"food_qs", "food_mgr", "food_mgr_kwargs"},
		}
		if op.Describe() != "Create model Food" {
			t.Fatalf("Describe = %q", op.Describe())
		}
		newState := ps.Clone()
		ormtest.AssertNoError(t, op.StateForwards("test_cmoma", newState))
		fm, ok := newState.GetModel("test_cmoma", "food")
		if !ok || !slices.Equal(fm.Managers, []string{"food_qs", "food_mgr", "food_mgr_kwargs"}) {
			t.Fatalf("unexpected Food managers: %+v", fm)
		}
	})

	// 17
	run("test_delete_model", func(t *testing.T, env *migTestEnv) {
		ps := env.setUpTestModel(t, "test_dlmo", setUpTestModelOpts{})
		op := &migrations.DeleteModel{Name: "Pony"}
		if op.Describe() != "Delete model Pony" || migrations.FormattedDescription(op) != "- Delete model Pony" || op.MigrationNameFragment() != "delete_pony" {
			t.Fatalf("unexpected descriptions: %q / %q / %q", op.Describe(), migrations.FormattedDescription(op), op.MigrationNameFragment())
		}
		newState := ps.Clone()
		ormtest.AssertNoError(t, op.StateForwards("test_dlmo", newState))
		if _, ok := newState.GetModel("test_dlmo", "pony"); ok {
			t.Fatal("expected pony removed")
		}
		env.assertTableExists(t, "test_dlmo_pony")
		se := env.schemaEditor(ctx, false)
		ormtest.AssertNoError(t, op.DatabaseForwards(ctx, "test_dlmo", se, ps, newState))
		env.assertTableNotExists(t, "test_dlmo_pony")
		ormtest.AssertNoError(t, op.DatabaseBackwards(ctx, "test_dlmo", se, newState, ps))
		env.assertTableExists(t, "test_dlmo_pony")
	})

	// 18
	run("test_delete_proxy_model", func(t *testing.T, env *migTestEnv) {
		ps := env.setUpTestModel(t, "test_dlprmo", setUpTestModelOpts{proxyModel: true})
		op := &migrations.DeleteModel{Name: "ProxyPony"}
		newState := ps.Clone()
		ormtest.AssertNoError(t, op.StateForwards("test_dlprmo", newState))
		if _, ok := newState.GetModel("test_dlprmo", "proxypony"); ok {
			t.Fatal("expected proxypony removed from state")
		}
		se := env.schemaEditor(ctx, false)
		ormtest.AssertNoError(t, op.DatabaseForwards(ctx, "test_dlprmo", se, ps, newState))
		env.assertTableExists(t, "test_dlprmo_pony")
		ormtest.AssertNoError(t, op.DatabaseBackwards(ctx, "test_dlprmo", se, newState, ps))
		env.assertTableExists(t, "test_dlprmo_pony")
	})

	// 19
	run("test_delete_mti_model", func(t *testing.T, env *migTestEnv) {
		ps := env.setUpTestModel(t, "test_dlmtimo", setUpTestModelOpts{mtiModel: true})
		op := &migrations.DeleteModel{Name: "ShetlandPony"}
		newState := ps.Clone()
		ormtest.AssertNoError(t, op.StateForwards("test_dlmtimo", newState))
		env.assertTableExists(t, "test_dlmtimo_pony")
		env.assertTableExists(t, "test_dlmtimo_shetlandpony")
		env.assertColumnExists(t, "test_dlmtimo_shetlandpony", "pony_ptr_id")
		se := env.schemaEditor(ctx, false)
		ormtest.AssertNoError(t, op.DatabaseForwards(ctx, "test_dlmtimo", se, ps, newState))
		env.assertTableExists(t, "test_dlmtimo_pony")
		env.assertTableNotExists(t, "test_dlmtimo_shetlandpony")
		ormtest.AssertNoError(t, op.DatabaseBackwards(ctx, "test_dlmtimo", se, newState, ps))
		env.assertTableExists(t, "test_dlmtimo_shetlandpony")
		env.assertColumnExists(t, "test_dlmtimo_shetlandpony", "pony_ptr_id")
	})

	// 20
	run("test_rename_model", func(t *testing.T, env *migTestEnv) {
		ps := env.setUpTestModel(t, "test_rnmo", setUpTestModelOpts{relatedModel: true})
		op := &migrations.RenameModel{OldName: "Pony", NewName: "Horse"}
		if op.Describe() != "Rename model Pony to Horse" || migrations.FormattedDescription(op) != "~ Rename model Pony to Horse" || op.MigrationNameFragment() != "rename_pony_horse" {
			t.Fatalf("unexpected describe: %q", op.Describe())
		}
		if env.db.Features().SupportsForeignKeys() {
			env.assertFKExists(t, "test_rnmo_rider", []string{"pony_id"}, "test_rnmo_pony", "id")
		}
		newState := env.applyOperations(t, "test_rnmo", ps.Clone(), op)
		rider, _ := newState.GetModel("test_rnmo", "rider")
		ponyF, _ := rider.GetField("pony")
		if ponyF.Relation.TargetModel != "test_rnmo.Horse" {
			t.Fatalf("expected target test_rnmo.Horse, got %q", ponyF.Relation.TargetModel)
		}
		env.assertTableNotExists(t, "test_rnmo_pony")
		env.assertTableExists(t, "test_rnmo_horse")
		if env.db.Features().SupportsForeignKeys() {
			env.assertFKExists(t, "test_rnmo_rider", []string{"pony_id"}, "test_rnmo_horse", "id")
		}
		origState := env.unapplyOperations(t, "test_rnmo", ps, op)
		if _, ok := origState.GetModel("test_rnmo", "pony"); !ok {
			t.Fatal("expected pony restored on unapply")
		}
		env.assertTableExists(t, "test_rnmo_pony")
		env.assertTableNotExists(t, "test_rnmo_horse")
	})

	// 21
	run("test_rename_model_state_forwards", func(t *testing.T, env *migTestEnv) {
		st := migrations.NewProjectState()
		st.AddModel(migrations.NewModelState("migrations", "Foo", nil, migrations.ModelOptions{}))
		op1 := &migrations.RenameModel{OldName: "Foo", NewName: "Bar"}
		ormtest.AssertNoError(t, op1.StateForwards("migrations", st))
		if _, ok := st.GetModel("migrations", "bar"); !ok {
			t.Fatal("expected bar in state")
		}
		_, err := st.Apps()
		ormtest.AssertNoError(t, err)
		op2 := &migrations.RenameModel{OldName: "Bar", NewName: "Foo"}
		ormtest.AssertNoError(t, op2.StateForwards("migrations", st))
		if _, ok := st.GetModel("migrations", "foo"); !ok {
			t.Fatal("expected foo restored in state")
		}
	})

	// 22
	run("test_rename_model_with_self_referential_fk", func(t *testing.T, env *migTestEnv) {
		ps := env.setUpTestModel(t, "test_rmwsrf", setUpTestModelOpts{relatedModel: true})
		op := &migrations.RenameModel{OldName: "Rider", NewName: "HorseRider"}
		newState := ps.Clone()
		ormtest.AssertNoError(t, op.StateForwards("test_rmwsrf", newState))
		hr, _ := newState.GetModel("test_rmwsrf", "horserider")
		fr, _ := hr.GetField("friend")
		if fr.Relation.TargetModel != "self" {
			t.Fatalf("expected target self, got %q", fr.Relation.TargetModel)
		}
		se := env.schemaEditor(ctx, false)
		ormtest.AssertNoError(t, op.DatabaseForwards(ctx, "test_rmwsrf", se, ps, newState))
		env.assertTableNotExists(t, "test_rmwsrf_rider")
		env.assertTableExists(t, "test_rmwsrf_horserider")
		if env.db.Features().SupportsForeignKeys() {
			env.assertFKExists(t, "test_rmwsrf_horserider", []string{"friend_id"}, "test_rmwsrf_horserider", "id")
		}
		ormtest.AssertNoError(t, op.DatabaseBackwards(ctx, "test_rmwsrf", se, newState, ps))
		env.assertTableExists(t, "test_rmwsrf_rider")
		env.assertTableNotExists(t, "test_rmwsrf_horserider")
	})

	// 23
	run("test_rename_model_with_superclass_fk", func(t *testing.T, env *migTestEnv) {
		ps := env.setUpTestModel(t, "test_rmwsc", setUpTestModelOpts{relatedModel: true, mtiModel: true})
		op := &migrations.RenameModel{OldName: "ShetlandPony", NewName: "LittleHorse"}
		newState := ps.Clone()
		ormtest.AssertNoError(t, op.StateForwards("test_rmwsc", newState))
		se := env.schemaEditor(ctx, false)
		ormtest.AssertNoError(t, op.DatabaseForwards(ctx, "test_rmwsc", se, ps, newState))
		env.assertTableNotExists(t, "test_rmwsc_shetlandpony")
		env.assertTableExists(t, "test_rmwsc_littlehorse")
		if env.db.Features().SupportsForeignKeys() {
			env.assertFKExists(t, "test_rmwsc_rider", []string{"pony_id"}, "test_rmwsc_pony", "id")
		}
	})

	// 24
	run("test_rename_model_no_relations_with_db_table_noop", func(t *testing.T, env *migTestEnv) {
		appLabel := "test_rmwdbtnoop"
		ps := env.setUpTestModel(t, appLabel, setUpTestModelOpts{dbTable: "my_pony"})
		op := &migrations.RenameModel{OldName: "Pony", NewName: "LittleHorse"}
		newState := ps.Clone()
		ormtest.AssertNoError(t, op.StateForwards(appLabel, newState))
		se := env.schemaEditor(ctx, false)
		env.assertNumQueries(t, 0, func() {
			ormtest.AssertNoError(t, op.DatabaseForwards(ctx, appLabel, se, ps, newState))
		})
	})

	// 25
	run("test_rename_model_with_db_table_and_fk_noop", func(t *testing.T, env *migTestEnv) {
		if !env.db.Features().SupportsForeignKeys() {
			t.Skip("backend does not support foreign keys")
		}
		appLabel := "test_rmwdbtfk"
		ps := env.setUpTestModel(t, appLabel, setUpTestModelOpts{dbTable: "my_pony", relatedModel: true})
		op := &migrations.RenameModel{OldName: "Pony", NewName: "LittleHorse"}
		newState := ps.Clone()
		ormtest.AssertNoError(t, op.StateForwards(appLabel, newState))
		se := env.schemaEditor(ctx, false)
		env.assertNumQueries(t, 0, func() {
			ormtest.AssertNoError(t, op.DatabaseForwards(ctx, appLabel, se, ps, newState))
		})
	})

	// 26
	run("test_rename_model_with_self_referential_m2m", func(t *testing.T, env *migTestEnv) {
		app := "test_rename_model_with_self_referential_m2m"
		ps := env.applyOperations(t, app, migrations.NewProjectState(), &migrations.CreateModel{
			Name: "ReflexivePony",
			Fields: []migrations.FieldState{
				autoPKField("id"),
				{Name: "ponies", Type: "ManyToManyField", Relation: &migrations.RelationState{Kind: "m2m", TargetModel: "self"}},
			},
		})
		ps = env.applyOperations(t, app, ps, &migrations.RenameModel{OldName: "ReflexivePony", NewName: "ReflexivePony2"})
		expectedM2M := app + "_reflexivepony2_ponies"
		if maxLen := env.db.Operations().MaxNameLength(); maxLen > 0 {
			expectedM2M = env.db.Operations().TruncateName(expectedM2M, maxLen)
		}
		env.assertTableExists(t, app+"_reflexivepony2")
		env.assertTableExists(t, expectedM2M)
		_ = ps
	})

	// 27
	run("test_rename_model_with_m2m", func(t *testing.T, env *migTestEnv) {
		app := "test_rename_model_with_m2m"
		ps := env.applyOperations(t, app, migrations.NewProjectState(),
			&migrations.CreateModel{Name: "Rider", Fields: []migrations.FieldState{autoPKField("id")}},
			&migrations.CreateModel{
				Name: "Pony",
				Fields: []migrations.FieldState{
					autoPKField("id"),
					{Name: "riders", Type: "ManyToManyField", Relation: &migrations.RelationState{Kind: "m2m", TargetModel: "Rider"}},
				},
			},
		)
		env.execSQL(t, fmt.Sprintf("INSERT INTO %s_pony DEFAULT VALUES", app))
		env.execSQL(t, fmt.Sprintf("INSERT INTO %s_rider DEFAULT VALUES", app))
		env.execSQL(t, fmt.Sprintf("INSERT INTO %s_pony_riders (pony_id, rider_id) VALUES (1, 1)", app))
		ps = env.applyOperations(t, app, ps, &migrations.RenameModel{OldName: "Pony", NewName: "Pony2"})
		env.assertTableExists(t, app+"_pony2_riders")
		env.assertColumnExists(t, app+"_pony2_riders", "pony2_id")
		_ = ps
	})

	// 28
	run("test_rename_model_with_m2m_models_in_different_apps_with_same_name", func(t *testing.T, env *migTestEnv) {
		app1 := "test_rmw_m2m_1"
		app2 := "test_rmw_m2m_2"
		ps := env.applyOperations(t, app1, migrations.NewProjectState(), &migrations.CreateModel{
			Name: "Rider", Fields: []migrations.FieldState{autoPKField("id")},
		})
		ps = env.applyOperations(t, app2, ps, &migrations.CreateModel{
			Name: "Rider",
			Fields: []migrations.FieldState{
				autoPKField("id"),
				{Name: "riders", Type: "ManyToManyField", Relation: &migrations.RelationState{Kind: "m2m", TargetModel: app1 + ".Rider"}},
			},
		})
		m2mTbl := app2 + "_rider_riders"
		env.assertColumnExists(t, m2mTbl, "from_rider_id")
		env.assertColumnExists(t, m2mTbl, "to_rider_id")
		psOrig := ps.Clone()
		ps = env.applyOperations(t, app2, ps, &migrations.RenameModel{OldName: "Rider", NewName: "Pony"})
		m2mTbl2 := app2 + "_pony_riders"
		env.assertColumnExists(t, m2mTbl2, "pony_id")
		env.assertColumnExists(t, m2mTbl2, "rider_id")
		env.unapplyOperations(t, app2, psOrig, &migrations.RenameModel{OldName: "Rider", NewName: "Pony"})
		env.assertColumnExists(t, m2mTbl, "from_rider_id")
		env.assertColumnExists(t, m2mTbl, "to_rider_id")
		_ = ps
	})

	// 29
	run("test_rename_model_with_db_table_rename_m2m", func(t *testing.T, env *migTestEnv) {
		app := "test_rmwdbrm2m"
		ps := env.applyOperations(t, app, migrations.NewProjectState(),
			&migrations.CreateModel{Name: "Rider", Fields: []migrations.FieldState{autoPKField("id")}},
			&migrations.CreateModel{
				Name:    "Pony",
				Fields:  []migrations.FieldState{autoPKField("id"), {Name: "riders", Type: "ManyToManyField", Relation: &migrations.RelationState{Kind: "m2m", TargetModel: "Rider"}}},
				Options: migrations.ModelOptions{DBTable: "pony"},
			},
		)
		ps = env.applyOperations(t, app, ps, &migrations.RenameModel{OldName: "Pony", NewName: "PinkPony"})
		env.assertColumnExists(t, "pony_riders", "pinkpony_id")
		_ = ps
	})

	// 30
	run("test_rename_m2m_target_model", func(t *testing.T, env *migTestEnv) {
		app := "test_rename_m2m_target_model"
		ps := env.applyOperations(t, app, migrations.NewProjectState(),
			&migrations.CreateModel{Name: "Rider", Fields: []migrations.FieldState{autoPKField("id")}},
			&migrations.CreateModel{
				Name:   "Pony",
				Fields: []migrations.FieldState{autoPKField("id"), {Name: "riders", Type: "ManyToManyField", Relation: &migrations.RelationState{Kind: "m2m", TargetModel: "Rider"}}},
			},
		)
		ps = env.applyOperations(t, app, ps, &migrations.RenameModel{OldName: "Rider", NewName: "Rider2"})
		env.assertColumnExists(t, app+"_pony_riders", "rider2_id")
		_ = ps
	})

	// 31
	run("test_rename_m2m_through_model", func(t *testing.T, env *migTestEnv) {
		app := "test_rename_through"
		ps := env.applyOperations(t, app, migrations.NewProjectState(),
			&migrations.CreateModel{Name: "Rider", Fields: []migrations.FieldState{autoPKField("id")}},
			&migrations.CreateModel{Name: "Pony", Fields: []migrations.FieldState{autoPKField("id")}},
			&migrations.CreateModel{
				Name: "PonyRider",
				Fields: []migrations.FieldState{
					autoPKField("id"),
					{Name: "rider", Attname: "rider_id", Column: "rider_id", Type: "ForeignKey", Relation: &migrations.RelationState{Kind: "fk", TargetModel: app + ".Rider", OnDelete: types.CASCADE}},
					{Name: "pony", Attname: "pony_id", Column: "pony_id", Type: "ForeignKey", Relation: &migrations.RelationState{Kind: "fk", TargetModel: app + ".Pony", OnDelete: types.CASCADE}},
				},
			},
			&migrations.AddField{
				ModelName: "Pony", Name: "riders",
				Field: migrations.FieldState{Name: "riders", Type: "ManyToManyField", Relation: &migrations.RelationState{Kind: "m2m", TargetModel: app + ".Rider", Through: app + ".PonyRider"}},
			},
		)
		ps = env.applyOperations(t, app, ps, &migrations.RenameModel{OldName: "PonyRider", NewName: "PonyRider2"})
		env.assertTableExists(t, app+"_ponyrider2")
		_ = ps
	})

	// 32
	run("test_rename_m2m_model_after_rename_field", func(t *testing.T, env *migTestEnv) {
		app := "test_rename_multiple"
		ps := env.applyOperations(t, app, migrations.NewProjectState(),
			&migrations.CreateModel{Name: "Pony", Fields: []migrations.FieldState{autoPKField("id"), charField("name", 20)}},
			&migrations.CreateModel{Name: "Rider", Fields: []migrations.FieldState{autoPKField("id"), {Name: "pony", Attname: "pony_id", Column: "pony_id", Type: "ForeignKey", Relation: &migrations.RelationState{Kind: "fk", TargetModel: app + ".Pony", OnDelete: types.CASCADE}}}},
			&migrations.CreateModel{Name: "PonyRider", Fields: []migrations.FieldState{autoPKField("id"), {Name: "riders", Type: "ManyToManyField", Relation: &migrations.RelationState{Kind: "m2m", TargetModel: "Rider"}}}},
			&migrations.RenameField{ModelName: "pony", OldName: "name", NewName: "fancy_name"},
			&migrations.RenameModel{OldName: "Rider", NewName: "Jockey"},
		)
		env.assertTableExists(t, app+"_jockey")
		env.assertColumnExists(t, app+"_ponyrider_riders", "jockey_id")
		_ = ps
	})

	// 33
	run("test_rename_m2m_field_with_2_references", func(t *testing.T, env *migTestEnv) {
		app := "test_rename_many_refs"
		ps := env.applyOperations(t, app, migrations.NewProjectState(),
			&migrations.CreateModel{Name: "Person", Fields: []migrations.FieldState{{Name: "id", Column: "id", Type: "BigAutoField", PrimaryKey: true, AutoCreated: true}, charField("name", 255)}},
			&migrations.CreateModel{
				Name: "Relation",
				Fields: []migrations.FieldState{
					{Name: "id", Column: "id", Type: "BigAutoField", PrimaryKey: true, AutoCreated: true},
					{Name: "child", Attname: "child_id", Column: "child_id", Type: "ForeignKey", Relation: &migrations.RelationState{Kind: "fk", TargetModel: app + ".person", RelatedName: "relations_as_child", OnDelete: types.CASCADE}},
					{Name: "parent", Attname: "parent_id", Column: "parent_id", Type: "ForeignKey", Relation: &migrations.RelationState{Kind: "fk", TargetModel: app + ".person", RelatedName: "relations_as_parent", OnDelete: types.CASCADE}},
				},
			},
			&migrations.AddField{
				ModelName: "person", Name: "parents_or_children",
				Field: migrations.FieldState{Name: "parents_or_children", Type: "ManyToManyField", Blank: true, Relation: &migrations.RelationState{Kind: "m2m", TargetModel: app + ".person", Through: app + ".Relation"}},
			},
		)
		env.assertTableExists(t, app+"_person")
		ps = env.applyOperations(t, app, ps, &migrations.RenameModel{OldName: "Person", NewName: "Other"})
		env.assertTableNotExists(t, app+"_person")
		env.assertTableExists(t, app+"_other")
		_ = ps
	})

	// 34
	run("test_add_field", func(t *testing.T, env *migTestEnv) {
		op := &migrations.AddField{ModelName: "Pony", Name: "height", Field: migrations.FieldState{Name: "height", Type: "FloatField", Null: true, HasDefault: true, Default: 5.0}}
		if op.Describe() != "Add field height to Pony" || migrations.FormattedDescription(op) != "+ Add field height to Pony" || op.MigrationNameFragment() != "pony_height" {
			t.Fatalf("unexpected descriptions: %q", op.Describe())
		}
		ps, newState := env.makeTestState(t, "test_adfl", op, setUpTestModelOpts{})
		env.assertColumnNotExists(t, "test_adfl_pony", "height")
		se := env.schemaEditor(ctx, false)
		ormtest.AssertNoError(t, op.DatabaseForwards(ctx, "test_adfl", se, ps, newState))
		env.assertColumnExists(t, "test_adfl_pony", "height")
		ormtest.AssertNoError(t, op.DatabaseBackwards(ctx, "test_adfl", se, newState, ps))
		env.assertColumnNotExists(t, "test_adfl_pony", "height")
	})

	// 35
	run("test_add_generated_field", func(t *testing.T, env *migTestEnv) {
		if !env.db.Features().SupportsStoredGeneratedColumns() {
			t.Skip("backend does not support stored generated columns")
		}
		app := "test_add_generated_field"
		exprSQL := "name || CAST(rider_id AS TEXT)"
		ps := env.applyOperations(t, app, migrations.NewProjectState(),
			&migrations.CreateModel{Name: "Rider", Fields: []migrations.FieldState{autoPKField("id")}},
			&migrations.CreateModel{
				Name: "Pony",
				Fields: []migrations.FieldState{
					autoPKField("id"),
					charField("name", 20),
					{Name: "rider", Attname: "rider_id", Column: "rider_id", Type: "ForeignKey", Relation: &migrations.RelationState{Kind: "fk", TargetModel: app + ".Rider", OnDelete: types.CASCADE}},
					{Name: "name_and_id", Column: "name_and_id", Type: "TextField", GeneratedSQL: exprSQL, GeneratedPersist: true},
				},
			},
		)
		env.assertColumnExists(t, app+"_pony", "name_and_id")
		env.execSQL(t, fmt.Sprintf("INSERT INTO %s_rider DEFAULT VALUES", app))
		env.execSQL(t, fmt.Sprintf("INSERT INTO %s_pony (name, rider_id) VALUES ('pony', 1)", app))
		var got string
		ormtest.AssertNoError(t, env.db.QueryRowContext(ctx, fmt.Sprintf("SELECT name_and_id FROM %s_pony", app)).Scan(&got))
		if got != "pony1" {
			t.Fatalf("generated name_and_id = %q, want pony1", got)
		}
		_ = ps
	})

	// 36
	run("test_add_charfield", func(t *testing.T, env *migTestEnv) {
		ps := env.setUpTestModel(t, "test_adchfl", setUpTestModelOpts{})
		env.execSQL(t, "INSERT INTO test_adchfl_pony (pink, weight) VALUES (3, 42)")
		ps = env.applyOperations(t, "test_adchfl", ps,
			&migrations.AddField{ModelName: "Pony", Name: "text", Field: migrations.FieldState{Name: "text", Type: "CharField", MaxLength: 10, HasDefault: true, Default: "Hello"}},
			&migrations.AddField{ModelName: "Pony", Name: "empty", Field: migrations.FieldState{Name: "empty", Type: "CharField", MaxLength: 10, HasDefault: true, Default: ""}},
		)
		var txt, emp string
		ormtest.AssertNoError(t, env.db.QueryRowContext(ctx, "SELECT text, empty FROM test_adchfl_pony").Scan(&txt, &emp))
		if txt != "Hello" || emp != "" {
			t.Fatalf("got (%q, %q), want (Hello, '')", txt, emp)
		}
		_ = ps
	})

	// 37
	run("test_add_textfield", func(t *testing.T, env *migTestEnv) {
		ps := env.setUpTestModel(t, "test_adtxfl", setUpTestModelOpts{})
		env.execSQL(t, "INSERT INTO test_adtxfl_pony (pink, weight) VALUES (3, 42)")
		ps = env.applyOperations(t, "test_adtxfl", ps,
			&migrations.AddField{ModelName: "Pony", Name: "text", Field: migrations.FieldState{Name: "text", Type: "TextField", HasDefault: true, Default: "Hello"}},
			&migrations.AddField{ModelName: "Pony", Name: "empty", Field: migrations.FieldState{Name: "empty", Type: "TextField", HasDefault: true, Default: ""}},
		)
		var txt, emp string
		ormtest.AssertNoError(t, env.db.QueryRowContext(ctx, "SELECT text, empty FROM test_adtxfl_pony").Scan(&txt, &emp))
		if txt != "Hello" || emp != "" {
			t.Fatalf("got (%q, %q)", txt, emp)
		}
		_ = ps
	})

	// 38
	run("test_add_binaryfield", func(t *testing.T, env *migTestEnv) {
		ps := env.setUpTestModel(t, "test_adbnfl", setUpTestModelOpts{})
		env.execSQL(t, "INSERT INTO test_adbnfl_pony (pink, weight) VALUES (3, 42)")
		ps = env.applyOperations(t, "test_adbnfl", ps,
			&migrations.AddField{ModelName: "Pony", Name: "blob", Field: migrations.FieldState{Name: "blob", Type: "BinaryField", HasDefault: true, Default: []byte("Hello")}},
			&migrations.AddField{ModelName: "Pony", Name: "empty", Field: migrations.FieldState{Name: "empty", Type: "BinaryField", HasDefault: true, Default: []byte{}}},
		)
		var b1, b2 []byte
		ormtest.AssertNoError(t, env.db.QueryRowContext(ctx, "SELECT blob, empty FROM test_adbnfl_pony").Scan(&b1, &b2))
		if string(b1) != "Hello" || len(b2) != 0 {
			t.Fatalf("got (%q, %v)", b1, b2)
		}
		_ = ps
	})

	// 39
	run("test_column_name_quoting", func(t *testing.T, env *migTestEnv) {
		ps := env.setUpTestModel(t, "test_cnq", setUpTestModelOpts{})
		op := &migrations.AddField{
			ModelName: "Pony", Name: "select",
			Field: migrations.FieldState{Name: "select", Column: "select", Type: "CharField", MaxLength: 10, HasDefault: true, Default: "ok"},
		}
		env.applyOperations(t, "test_cnq", ps, op)
		env.assertColumnExists(t, "test_cnq_pony", "select")
	})

	// 40
	run("test_add_field_preserve_default", func(t *testing.T, env *migTestEnv) {
		op := &migrations.AddField{
			ModelName:       "Pony",
			Name:            "height",
			Field:           migrations.FieldState{Name: "height", Type: "FloatField", Null: true, HasDefault: true, Default: 4.0},
			PreserveDefault: boolPtr(false),
		}
		ps, newState := env.makeTestState(t, "test_adflpd", op, setUpTestModelOpts{})
		m, _ := newState.GetModel("test_adflpd", "pony")
		f, _ := m.GetField("height")
		if f.HasDefault {
			t.Fatal("expected preserve_default=false to drop Default in state")
		}
		se := env.schemaEditor(ctx, false)
		ormtest.AssertNoError(t, op.DatabaseForwards(ctx, "test_adflpd", se, ps, newState))
		env.assertColumnExists(t, "test_adflpd_pony", "height")
	})

	// 41
	run("test_add_field_database_default", func(t *testing.T, env *migTestEnv) {
		app := "test_adfldd"
		ps := env.setUpTestModel(t, app, setUpTestModelOpts{})
		op := &migrations.AddField{
			ModelName: "Pony", Name: "height",
			Field: migrations.FieldState{Name: "height", Type: "FloatField", Null: true, HasDBDefault: true, DBDefaultSQL: "4"},
		}
		newState := ps.Clone()
		ormtest.AssertNoError(t, op.StateForwards(app, newState))
		env.execSQL(t, fmt.Sprintf("INSERT INTO %s_pony (pink, weight) VALUES (3, 4)", app))
		se := env.schemaEditor(ctx, false)
		ormtest.AssertNoError(t, op.DatabaseForwards(ctx, app, se, ps, newState))
		var h1 float64
		ormtest.AssertNoError(t, env.db.QueryRowContext(ctx, fmt.Sprintf("SELECT height FROM %s_pony", app)).Scan(&h1))
		if h1 != 4 {
			t.Fatalf("existing row height = %v, want 4", h1)
		}
		env.execSQL(t, fmt.Sprintf("INSERT INTO %s_pony (pink, weight) VALUES (3, 5)", app))
		var cnt int
		ormtest.AssertNoError(t, env.db.QueryRowContext(ctx, fmt.Sprintf("SELECT COUNT(*) FROM %s_pony WHERE height = 4", app)).Scan(&cnt))
		if cnt != 2 {
			t.Fatalf("rows with height=4 = %d, want 2", cnt)
		}
		ormtest.AssertNoError(t, op.DatabaseBackwards(ctx, app, se, newState, ps))
		env.assertColumnNotExists(t, app+"_pony", "height")
	})

	// 42
	run("test_add_field_database_default_special_char_escaping", func(t *testing.T, env *migTestEnv) {
		app := "test_adflddsce"
		tbl := app + "_pony"
		ps := env.setUpTestModel(t, app, setUpTestModelOpts{})
		env.execSQL(t, fmt.Sprintf("INSERT INTO %s (pink, weight) VALUES (3, 4)", tbl))
		se := env.schemaEditor(ctx, false)
		for i, ch := range []string{"%", "'", `"`} {
			qDef, err := se.QuoteValue(ch)
			ormtest.AssertNoError(t, err)
			op := &migrations.AddField{
				ModelName: "Pony", Name: "special_char",
				Field: migrations.FieldState{Name: "special_char", Column: "special_char", Type: "CharField", MaxLength: 1, HasDBDefault: true, DBDefaultSQL: qDef},
			}
			newState := ps.Clone()
			ormtest.AssertNoError(t, op.StateForwards(app, newState))
			ormtest.AssertNoError(t, op.DatabaseForwards(ctx, app, se, ps, newState))
			env.execSQL(t, fmt.Sprintf("INSERT INTO %s (pink, weight) VALUES (3, 5)", tbl))
			var cnt int
			ormtest.AssertNoError(t, env.db.QueryRowContext(ctx, fmt.Sprintf("SELECT COUNT(*) FROM %s WHERE special_char = %s", tbl, qDef)).Scan(&cnt))
			if cnt != i+2 {
				t.Fatalf("special_char=%q expected %d matching rows, got %d", ch, i+2, cnt)
			}
			ormtest.AssertNoError(t, op.DatabaseBackwards(ctx, app, se, newState, ps))
		}
	})

	// 43
	run("test_add_field_database_default_function", func(t *testing.T, env *migTestEnv) {
		if !env.db.Features().SupportsExpressionDefaults() {
			t.Skip("backend does not support expression defaults")
		}
		app := "test_adflddf"
		tbl := app + "_pony"
		ps := env.setUpTestModel(t, app, setUpTestModelOpts{})
		env.execSQL(t, fmt.Sprintf("INSERT INTO %s (pink, weight) VALUES (3, 4)", tbl))
		op := &migrations.AddField{
			ModelName: "Pony", Name: "height",
			Field: migrations.FieldState{Name: "height", Type: "FloatField", HasDBDefault: true, DBDefaultSQL: "(PI())"},
		}
		newState := ps.Clone()
		ormtest.AssertNoError(t, op.StateForwards(app, newState))
		se := env.schemaEditor(ctx, false)
		ormtest.AssertNoError(t, op.DatabaseForwards(ctx, app, se, ps, newState))
		var h float64
		ormtest.AssertNoError(t, env.db.QueryRowContext(ctx, fmt.Sprintf("SELECT height FROM %s", tbl)).Scan(&h))
		if math.Abs(h-math.Pi) > 1e-6 {
			t.Fatalf("got %v, want %v", h, math.Pi)
		}
	})

	// 44
	run("test_add_field_both_defaults", func(t *testing.T, env *migTestEnv) {
		app := "test_adflbddd"
		tbl := app + "_pony"
		op := &migrations.AddField{
			ModelName: "Pony", Name: "height",
			Field: migrations.FieldState{Name: "height", Type: "FloatField", HasDefault: true, Default: 3.0, HasDBDefault: true, DBDefaultSQL: "4"},
		}
		ps, newState := env.makeTestState(t, app, op, setUpTestModelOpts{})
		env.execSQL(t, fmt.Sprintf("INSERT INTO %s (pink, weight) VALUES (3, 4)", tbl))
		se := env.schemaEditor(ctx, false)
		ormtest.AssertNoError(t, op.DatabaseForwards(ctx, app, se, ps, newState))
		var h float64
		ormtest.AssertNoError(t, env.db.QueryRowContext(ctx, fmt.Sprintf("SELECT height FROM %s", tbl)).Scan(&h))
		if h != 4 {
			t.Fatalf("got %v, want 4", h)
		}
		ormtest.AssertNoError(t, op.DatabaseBackwards(ctx, app, se, newState, ps))
		env.assertColumnNotExists(t, tbl, "height")
	})

	// 45
	run("test_add_field_m2m", func(t *testing.T, env *migTestEnv) {
		op := &migrations.AddField{
			ModelName: "Pony", Name: "stables",
			Field: migrations.FieldState{Name: "stables", Type: "ManyToManyField", Relation: &migrations.RelationState{Kind: "m2m", TargetModel: "Stable"}},
		}
		ps, newState := env.makeTestState(t, "test_adflmm", op, setUpTestModelOpts{secondModel: true})
		se := env.schemaEditor(ctx, false)
		ormtest.AssertNoError(t, op.DatabaseForwards(ctx, "test_adflmm", se, ps, newState))
		env.assertTableExists(t, "test_adflmm_pony_stables")
		ormtest.AssertNoError(t, op.DatabaseBackwards(ctx, "test_adflmm", se, newState, ps))
		env.assertTableNotExists(t, "test_adflmm_pony_stables")
	})

	// 46
	run("test_alter_field_m2m", func(t *testing.T, env *migTestEnv) {
		ps := env.setUpTestModel(t, "test_alflmm", setUpTestModelOpts{secondModel: true})
		ps = env.applyOperations(t, "test_alflmm", ps, &migrations.AddField{
			ModelName: "Pony", Name: "stables",
			Field: migrations.FieldState{Name: "stables", Type: "ManyToManyField", Relation: &migrations.RelationState{Kind: "m2m", TargetModel: "Stable"}},
		})
		op := &migrations.AlterField{
			ModelName: "Pony", Name: "stables",
			Field: migrations.FieldState{Name: "stables", Type: "ManyToManyField", Relation: &migrations.RelationState{Kind: "m2m", TargetModel: "Stable", DBTable: "custom_stables"}},
		}
		newState := ps.Clone()
		ormtest.AssertNoError(t, op.StateForwards("test_alflmm", newState))
		se := env.schemaEditor(ctx, false)
		ormtest.AssertNoError(t, op.DatabaseForwards(ctx, "test_alflmm", se, ps, newState))
		env.assertTableNotExists(t, "test_alflmm_pony_stables")
		env.assertTableExists(t, "custom_stables")
		ormtest.AssertNoError(t, op.DatabaseBackwards(ctx, "test_alflmm", se, newState, ps))
		env.assertTableExists(t, "test_alflmm_pony_stables")
		env.assertTableNotExists(t, "custom_stables")
	})

	// 47
	run("test_repoint_field_m2m", func(t *testing.T, env *migTestEnv) {
		ps := env.setUpTestModel(t, "test_reflmm", setUpTestModelOpts{secondModel: true, thirdModel: true})
		ps = env.applyOperations(t, "test_reflmm", ps, &migrations.AddField{
			ModelName: "Pony", Name: "places",
			Field: migrations.FieldState{Name: "places", Type: "ManyToManyField", Relation: &migrations.RelationState{Kind: "m2m", TargetModel: "Stable"}},
		})
		op := &migrations.AlterField{
			ModelName: "Pony", Name: "places",
			Field: migrations.FieldState{Name: "places", Type: "ManyToManyField", Relation: &migrations.RelationState{Kind: "m2m", TargetModel: "Van"}},
		}
		newState := ps.Clone()
		ormtest.AssertNoError(t, op.StateForwards("test_reflmm", newState))
		se := env.schemaEditor(ctx, false)
		ormtest.AssertNoError(t, op.DatabaseForwards(ctx, "test_reflmm", se, ps, newState))
		env.assertColumnExists(t, "test_reflmm_pony_places", "stable_id")
		_ = reflect.TypeOf(op)
	})

	// 48
	run("test_remove_field_m2m", func(t *testing.T, env *migTestEnv) {
		ps := env.setUpTestModel(t, "test_rmflmm", setUpTestModelOpts{secondModel: true})
		ps = env.applyOperations(t, "test_rmflmm", ps, &migrations.AddField{
			ModelName: "Pony", Name: "stables",
			Field: migrations.FieldState{Name: "stables", Type: "ManyToManyField", Relation: &migrations.RelationState{Kind: "m2m", TargetModel: "Stable"}},
		})
		op := &migrations.RemoveField{ModelName: "Pony", Name: "stables"}
		newState := ps.Clone()
		ormtest.AssertNoError(t, op.StateForwards("test_rmflmm", newState))
		se := env.schemaEditor(ctx, false)
		ormtest.AssertNoError(t, op.DatabaseForwards(ctx, "test_rmflmm", se, ps, newState))
		env.assertTableNotExists(t, "test_rmflmm_pony_stables")
		ormtest.AssertNoError(t, op.DatabaseBackwards(ctx, "test_rmflmm", se, newState, ps))
		env.assertTableExists(t, "test_rmflmm_pony_stables")
	})

	// 49
	run("test_remove_field_m2m_with_through", func(t *testing.T, env *migTestEnv) {
		app := "test_rmflmmwt"
		ps := env.applyOperations(t, app, migrations.NewProjectState(),
			&migrations.CreateModel{Name: "Rider", Fields: []migrations.FieldState{autoPKField("id")}},
			&migrations.CreateModel{Name: "Pony", Fields: []migrations.FieldState{autoPKField("id")}},
			&migrations.CreateModel{
				Name: "PonyRider",
				Fields: []migrations.FieldState{
					autoPKField("id"),
					{Name: "rider", Attname: "rider_id", Column: "rider_id", Type: "ForeignKey", Relation: &migrations.RelationState{Kind: "fk", TargetModel: "Rider", OnDelete: types.CASCADE}},
					{Name: "pony", Attname: "pony_id", Column: "pony_id", Type: "ForeignKey", Relation: &migrations.RelationState{Kind: "fk", TargetModel: "Pony", OnDelete: types.CASCADE}},
				},
			},
			&migrations.AddField{
				ModelName: "Pony", Name: "riders",
				Field: migrations.FieldState{Name: "riders", Type: "ManyToManyField", Relation: &migrations.RelationState{Kind: "m2m", TargetModel: "Rider", Through: "PonyRider"}},
			},
		)
		op := &migrations.RemoveField{ModelName: "Pony", Name: "riders"}
		newState := ps.Clone()
		ormtest.AssertNoError(t, op.StateForwards(app, newState))
		se := env.schemaEditor(ctx, false)
		ormtest.AssertNoError(t, op.DatabaseForwards(ctx, app, se, ps, newState))
		env.assertTableExists(t, app+"_ponyrider")
	})

	// 50
	run("test_remove_field", func(t *testing.T, env *migTestEnv) {
		op := &migrations.RemoveField{ModelName: "Pony", Name: "pink"}
		if op.Describe() != "Remove field pink from Pony" || migrations.FormattedDescription(op) != "- Remove field pink from Pony" {
			t.Fatalf("unexpected description: %q", op.Describe())
		}
		ps, newState := env.makeTestState(t, "test_rmfl", op, setUpTestModelOpts{})
		env.assertColumnExists(t, "test_rmfl_pony", "pink")
		se := env.schemaEditor(ctx, false)
		ormtest.AssertNoError(t, op.DatabaseForwards(ctx, "test_rmfl", se, ps, newState))
		env.assertColumnNotExists(t, "test_rmfl_pony", "pink")
		ormtest.AssertNoError(t, op.DatabaseBackwards(ctx, "test_rmfl", se, newState, ps))
		env.assertColumnExists(t, "test_rmfl_pony", "pink")
	})

	// 51
	run("test_remove_fk", func(t *testing.T, env *migTestEnv) {
		ps := env.setUpTestModel(t, "test_rmfk", setUpTestModelOpts{relatedModel: true})
		op := &migrations.RemoveField{ModelName: "Rider", Name: "pony"}
		newState := ps.Clone()
		ormtest.AssertNoError(t, op.StateForwards("test_rmfk", newState))
		env.assertColumnExists(t, "test_rmfk_rider", "pony_id")
		se := env.schemaEditor(ctx, false)
		ormtest.AssertNoError(t, op.DatabaseForwards(ctx, "test_rmfk", se, ps, newState))
		env.assertColumnNotExists(t, "test_rmfk_rider", "pony_id")
		ormtest.AssertNoError(t, op.DatabaseBackwards(ctx, "test_rmfk", se, newState, ps))
		env.assertColumnExists(t, "test_rmfk_rider", "pony_id")
	})

	// 52
	run("test_alter_model_table", func(t *testing.T, env *migTestEnv) {
		op := &migrations.AlterModelTable{Name: "Pony", Table: "pony_test_table"}
		if op.Describe() != "Rename table for Pony to pony_test_table" || migrations.FormattedDescription(op) != "~ Rename table for Pony to pony_test_table" {
			t.Fatalf("unexpected description: %q", op.Describe())
		}
		ps, newState := env.makeTestState(t, "test_almota", op, setUpTestModelOpts{})
		env.assertTableExists(t, "test_almota_pony")
		se := env.schemaEditor(ctx, false)
		ormtest.AssertNoError(t, op.DatabaseForwards(ctx, "test_almota", se, ps, newState))
		env.assertTableNotExists(t, "test_almota_pony")
		env.assertTableExists(t, "pony_test_table")
		ormtest.AssertNoError(t, op.DatabaseBackwards(ctx, "test_almota", se, newState, ps))
		env.assertTableExists(t, "test_almota_pony")
		env.assertTableNotExists(t, "pony_test_table")
	})

	// 53
	run("test_alter_model_table_none", func(t *testing.T, env *migTestEnv) {
		ps := env.setUpTestModel(t, "test_almotano", setUpTestModelOpts{dbTable: "pony_custom"})
		op := &migrations.AlterModelTable{Name: "Pony", Table: ""}
		newState := ps.Clone()
		ormtest.AssertNoError(t, op.StateForwards("test_almotano", newState))
		se := env.schemaEditor(ctx, false)
		ormtest.AssertNoError(t, op.DatabaseForwards(ctx, "test_almotano", se, ps, newState))
		env.assertTableNotExists(t, "pony_custom")
		env.assertTableExists(t, "test_almotano_pony")
	})

	// 54
	run("test_alter_model_table_noop", func(t *testing.T, env *migTestEnv) {
		ps := env.setUpTestModel(t, "test_almotanoop", setUpTestModelOpts{})
		op := &migrations.AlterModelTable{Name: "Pony", Table: "test_almotanoop_pony"}
		newState := ps.Clone()
		ormtest.AssertNoError(t, op.StateForwards("test_almotanoop", newState))
		se := env.schemaEditor(ctx, false)
		env.assertNumQueries(t, 0, func() {
			ormtest.AssertNoError(t, op.DatabaseForwards(ctx, "test_almotanoop", se, ps, newState))
		})
	})

	// 55
	run("test_alter_model_table_m2m", func(t *testing.T, env *migTestEnv) {
		ps := env.setUpTestModel(t, "test_almotam2m", setUpTestModelOpts{secondModel: true})
		ps = env.applyOperations(t, "test_almotam2m", ps, &migrations.AddField{
			ModelName: "Pony", Name: "stables",
			Field: migrations.FieldState{Name: "stables", Type: "ManyToManyField", Relation: &migrations.RelationState{Kind: "m2m", TargetModel: "Stable"}},
		})
		op := &migrations.AlterModelTable{Name: "Pony", Table: "pony_m2m_tbl"}
		newState := ps.Clone()
		ormtest.AssertNoError(t, op.StateForwards("test_almotam2m", newState))
		se := env.schemaEditor(ctx, false)
		ormtest.AssertNoError(t, op.DatabaseForwards(ctx, "test_almotam2m", se, ps, newState))
		env.assertTableExists(t, "pony_m2m_tbl")
		env.assertTableExists(t, "pony_m2m_tbl_stables")
		ormtest.AssertNoError(t, op.DatabaseBackwards(ctx, "test_almotam2m", se, newState, ps))
		env.assertTableExists(t, "test_almotam2m_pony_stables")
	})

	// 56
	run("test_alter_model_table_m2m_field", func(t *testing.T, env *migTestEnv) {
		ps := env.setUpTestModel(t, "test_almotam2mf", setUpTestModelOpts{secondModel: true})
		ps = env.applyOperations(t, "test_almotam2mf", ps, &migrations.AddField{
			ModelName: "Pony", Name: "stables",
			Field: migrations.FieldState{Name: "stables", Type: "ManyToManyField", Relation: &migrations.RelationState{Kind: "m2m", TargetModel: "Stable", DBTable: "explicit_m2m"}},
		})
		op := &migrations.AlterModelTable{Name: "Pony", Table: "pony_m2m_tbl2"}
		newState := ps.Clone()
		ormtest.AssertNoError(t, op.StateForwards("test_almotam2mf", newState))
		se := env.schemaEditor(ctx, false)
		ormtest.AssertNoError(t, op.DatabaseForwards(ctx, "test_almotam2mf", se, ps, newState))
		env.assertTableExists(t, "pony_m2m_tbl2")
		env.assertTableExists(t, "explicit_m2m")
	})
}
