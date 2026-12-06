package migrations_test

import (
	"context"
	"errors"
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

func TestOperationTestsPart3(t *testing.T) {
	ctx := context.Background()
	run := func(name string, fn func(t *testing.T, env *migTestEnv)) {
		t.Run("OperationTests/"+name, func(t *testing.T) {
			env := openMigTestDB(t)
			fn(t, env)
		})
	}

	// 108
	run("test_add_constraint", func(t *testing.T, env *migTestEnv) {
		if !env.db.Features().SupportsTableCheckConstraints() {
			t.Skip("backend does not support check constraints")
		}
		app := "test_addconstraint"
		ps := env.setUpTestModel(t, app, setUpTestModelOpts{})
		c1 := migrations.ConstraintState{Kind: backend.ConstraintCheck, Name: "test_add_constraint_pony_pink_gt_2", Check: orm.Q(orm.KV{"pink__gt": 2})}
		op := &migrations.AddConstraint{ModelName: "Pony", Constraint: c1}
		if migrations.FormattedDescription(op) != "+ Create constraint test_add_constraint_pony_pink_gt_2 on model Pony" {
			t.Fatalf("FormattedDescription = %q", migrations.FormattedDescription(op))
		}
		ns := ps.Clone()
		ormtest.AssertNoError(t, op.StateForwards(app, ns))
		se := env.schemaEditor(ctx, false)
		ormtest.AssertNoError(t, op.DatabaseForwards(ctx, app, se, ps, ns))
		env.assertConstraintExists(t, app+"_pony", c1.Name, true)
		env.execErrSQL(t, fmt.Sprintf("INSERT INTO %s_pony (pink, weight) VALUES (1, 1.0)", app))
		ormtest.AssertNoError(t, op.DatabaseBackwards(ctx, app, se, ns, ps))
		env.assertConstraintNotExists(t, app+"_pony", c1.Name)
		env.execSQL(t, fmt.Sprintf("INSERT INTO %s_pony (pink, weight) VALUES (1, 1.0)", app))
	})

	// 109
	run("test_create_model_constraint_percent_escaping", func(t *testing.T, env *migTestEnv) {
		if !env.db.Features().SupportsTableCheckConstraints() {
			t.Skip("backend does not support check constraints")
		}
		app := "add_constraint_string_quoting"
		cases := []struct {
			cond    *orm.QNode
			valid   [3]string // name, surname, rebate
			invalid [3]string
		}{
			{orm.Q(orm.KV{"name__startswith": "Albert"}), [3]string{"Alberta", "", "0"}, [3]string{"Artur", "", "0"}},
			{orm.Q(orm.KV{"rebate__endswith": "%"}), [3]string{"X", "", "10%"}, [3]string{"X", "", "10%$"}},
			{orm.Not(orm.Q(orm.KV{"surname__startswith": orm.F("name")})), [3]string{"Albert", "Bob", "0"}, [3]string{"Albert", "Alberto", "0"}},
			{orm.Q(orm.KV{"name": "%"}), [3]string{"%", "", "0"}, [3]string{"Albert", "", "0"}},
		}
		for _, tc := range cases {
			op := &migrations.CreateModel{
				Name: "Author",
				Fields: []migrations.FieldState{
					autoPKField("id"),
					charField("name", 100),
					{Name: "surname", Column: "surname", Type: "CharField", MaxLength: 100, HasDBDefault: true, DBDefaultSQL: "''"},
					charField("rebate", 100),
				},
				Options: migrations.ModelOptions{Constraints: []migrations.ConstraintState{{Kind: backend.ConstraintCheck, Name: "constraint", Check: tc.cond}}},
			}
			ps := migrations.NewProjectState()
			ns := ps.Clone()
			ormtest.AssertNoError(t, op.StateForwards(app, ns))
			se := env.schemaEditor(ctx, false)
			ormtest.AssertNoError(t, op.DatabaseForwards(ctx, app, se, ps, ns))
			ph1, ph2, ph3 := env.db.Operations().Placeholder(1), env.db.Operations().Placeholder(2), env.db.Operations().Placeholder(3)
			env.execSQL(t, fmt.Sprintf("INSERT INTO %s_author (name, surname, rebate) VALUES (%s, %s, %s)", app, ph1, ph2, ph3), tc.valid[0], tc.valid[1], tc.valid[2])
			env.execErrSQL(t, fmt.Sprintf("INSERT INTO %s_author (name, surname, rebate) VALUES (%s, %s, %s)", app, ph1, ph2, ph3), tc.invalid[0], tc.invalid[1], tc.invalid[2])
			ormtest.AssertNoError(t, (&migrations.DeleteModel{Name: "Author"}).DatabaseForwards(ctx, app, se, ns, ps))
		}
	})

	// 110
	run("test_add_constraint_percent_escaping", func(t *testing.T, env *migTestEnv) {
		if !env.db.Features().SupportsTableCheckConstraints() {
			t.Skip("backend does not support check constraints")
		}
		app := "add_constraint_string_quoting2"
		ps := env.applyOperations(t, app, migrations.NewProjectState(), &migrations.CreateModel{
			Name: "Author",
			Fields: []migrations.FieldState{
				autoPKField("id"),
				charField("name", 100),
				{Name: "surname", Column: "surname", Type: "CharField", MaxLength: 100, HasDefault: true, Default: ""},
				charField("rebate", 100),
			},
		})
		cases := []struct {
			cond    *orm.QNode
			valid   [3]string
			invalid [3]string
		}{
			{orm.Q(orm.KV{"name__startswith": "Albert"}), [3]string{"Alberta", "", "0"}, [3]string{"Artur", "", "0"}},
			{orm.Q(orm.KV{"rebate__endswith": "%"}), [3]string{"X", "", "10%"}, [3]string{"X", "", "10%$"}},
			{orm.Not(orm.Q(orm.KV{"surname__startswith": orm.F("name")})), [3]string{"Albert", "Bob", "0"}, [3]string{"Albert", "Alberto", "0"}},
			{orm.Q(orm.KV{"name": "%"}), [3]string{"%", "", "0"}, [3]string{"Albert", "", "0"}},
		}
		se := env.schemaEditor(ctx, false)
		for _, tc := range cases {
			op := &migrations.AddConstraint{ModelName: "Author", Constraint: migrations.ConstraintState{Kind: backend.ConstraintCheck, Name: "constraint", Check: tc.cond}}
			ns := ps.Clone()
			ormtest.AssertNoError(t, op.StateForwards(app, ns))
			ormtest.AssertNoError(t, op.DatabaseForwards(ctx, app, se, ps, ns))
			ph1, ph2, ph3 := env.db.Operations().Placeholder(1), env.db.Operations().Placeholder(2), env.db.Operations().Placeholder(3)
			env.execSQL(t, fmt.Sprintf("INSERT INTO %s_author (name, surname, rebate) VALUES (%s, %s, %s)", app, ph1, ph2, ph3), tc.valid[0], tc.valid[1], tc.valid[2])
			env.execErrSQL(t, fmt.Sprintf("INSERT INTO %s_author (name, surname, rebate) VALUES (%s, %s, %s)", app, ph1, ph2, ph3), tc.invalid[0], tc.invalid[1], tc.invalid[2])
			env.execSQL(t, fmt.Sprintf("DELETE FROM %s_author", app))
			ormtest.AssertNoError(t, op.DatabaseBackwards(ctx, app, se, ps, ns))
		}
	})

	// 111
	run("test_add_or_constraint", func(t *testing.T, env *migTestEnv) {
		if !env.db.Features().SupportsTableCheckConstraints() {
			t.Skip("backend does not support check constraints")
		}
		app := "test_addorconstraint"
		ps := env.setUpTestModel(t, app, setUpTestModelOpts{})
		con := migrations.ConstraintState{
			Kind:  backend.ConstraintCheck,
			Name:  "add_constraint_or",
			Check: orm.Or(orm.Q(orm.KV{"pink__gt": 2, "weight__gt": 2}), orm.Q(orm.KV{"weight__lt": 0})),
		}
		env.applyOperations(t, app, ps, &migrations.AddConstraint{ModelName: "Pony", Constraint: con})
		env.execErrSQL(t, fmt.Sprintf("INSERT INTO %s_pony (pink, weight) VALUES (2, 3.0)", app))
		env.execErrSQL(t, fmt.Sprintf("INSERT INTO %s_pony (pink, weight) VALUES (3, 1.0)", app))
		env.execSQL(t, fmt.Sprintf("INSERT INTO %s_pony (pink, weight) VALUES (3, -1.0)", app))
		env.execSQL(t, fmt.Sprintf("INSERT INTO %s_pony (pink, weight) VALUES (1, -1.0)", app))
		env.execSQL(t, fmt.Sprintf("INSERT INTO %s_pony (pink, weight) VALUES (3, 3.0)", app))
	})

	// 112
	run("test_add_constraint_combinable", func(t *testing.T, env *migTestEnv) {
		if !env.db.Features().SupportsTableCheckConstraints() {
			t.Skip("backend does not support check constraints")
		}
		app := "test_addconstraint_combinable"
		ps := env.applyOperations(t, app, migrations.NewProjectState(), &migrations.CreateModel{
			Name:   "Book",
			Fields: []migrations.FieldState{autoPKField("id"), {Name: "read", Column: "read", Type: "PositiveIntegerField"}, {Name: "unread", Column: "unread", Type: "PositiveIntegerField"}},
		})
		con := migrations.ConstraintState{Kind: backend.ConstraintCheck, Name: "test_addconstraint_combinable_sum_100", CheckSQL: "read = 100 - unread"}
		env.applyOperations(t, app, ps, &migrations.AddConstraint{ModelName: "Book", Constraint: con})
		env.execErrSQL(t, fmt.Sprintf("INSERT INTO %s_book (read, unread) VALUES (70, 10)", app))
		env.execSQL(t, fmt.Sprintf("INSERT INTO %s_book (read, unread) VALUES (70, 30)", app))
	})

	// 113
	run("test_remove_constraint", func(t *testing.T, env *migTestEnv) {
		if !env.db.Features().SupportsTableCheckConstraints() {
			t.Skip("backend does not support check constraints")
		}
		app := "test_removeconstraint"
		con := migrations.ConstraintState{Kind: backend.ConstraintCheck, Name: "test_remove_constraint_pony_pink_gt_2", Check: orm.Q(orm.KV{"pink__gt": 2})}
		ps := env.setUpTestModel(t, app, setUpTestModelOpts{constraints: []migrations.ConstraintState{con}})
		env.assertConstraintExists(t, app+"_pony", con.Name, true)
		op := &migrations.RemoveConstraint{ModelName: "Pony", Name: con.Name}
		if migrations.FormattedDescription(op) != "- Remove constraint test_remove_constraint_pony_pink_gt_2 from model Pony" {
			t.Fatalf("FormattedDescription = %q", migrations.FormattedDescription(op))
		}
		ns := ps.Clone()
		ormtest.AssertNoError(t, op.StateForwards(app, ns))
		se := env.schemaEditor(ctx, false)
		ormtest.AssertNoError(t, op.DatabaseForwards(ctx, app, se, ps, ns))
		env.assertConstraintNotExists(t, app+"_pony", con.Name)
		env.execSQL(t, fmt.Sprintf("INSERT INTO %s_pony (pink, weight) VALUES (1, 1.0)", app))
		env.execSQL(t, fmt.Sprintf("DELETE FROM %s_pony", app))
		ormtest.AssertNoError(t, op.DatabaseBackwards(ctx, app, se, ns, ps))
		env.assertConstraintExists(t, app+"_pony", con.Name, true)
	})

	// 114
	run("test_alter_constraint", func(t *testing.T, env *migTestEnv) {
		app := "test_alterconstraint"
		c1 := migrations.ConstraintState{Kind: backend.ConstraintUnique, Name: "test_alter_constraint_pony_fields_uq", Fields: []string{"pink"}}
		ps := env.setUpTestModel(t, app, setUpTestModelOpts{constraints: []migrations.ConstraintState{c1}})
		c2 := migrations.ConstraintState{Kind: backend.ConstraintUnique, Name: c1.Name, Fields: []string{"pink"}, ViolationErrorMessage: "Pink isn't unique"}
		op := &migrations.AlterConstraint{ModelName: "Pony", Name: c1.Name, Constraint: c2}
		if migrations.FormattedDescription(op) != "~ Alter constraint test_alter_constraint_pony_fields_uq on Pony" {
			t.Fatalf("FormattedDescription = %q", migrations.FormattedDescription(op))
		}
		ns := ps.Clone()
		ormtest.AssertNoError(t, op.StateForwards(app, ns))
		m, _ := ns.GetModel(app, "pony")
		if m.Options.Constraints[0].ViolationErrorMessage != "Pink isn't unique" {
			t.Fatalf("unexpected constraint message: %+v", m.Options.Constraints[0])
		}
		se := env.schemaEditor(ctx, false)
		env.assertNumQueries(t, 0, func() {
			ormtest.AssertNoError(t, op.DatabaseForwards(ctx, app, se, ps, ns))
		})
		env.assertNumQueries(t, 0, func() {
			ormtest.AssertNoError(t, op.DatabaseBackwards(ctx, app, se, ps, ns))
		})
	})

	// 115
	run("test_add_partial_unique_constraint", func(t *testing.T, env *migTestEnv) {
		app := "test_adpauc"
		ps := env.setUpTestModel(t, app, setUpTestModelOpts{})
		pu := migrations.ConstraintState{Kind: backend.ConstraintUnique, Name: app + "_pony_pink_for_weight_gt_5_uniq", Fields: []string{"pink"}, Condition: orm.Q(orm.KV{"weight__gt": 5})}
		op := &migrations.AddConstraint{ModelName: "Pony", Constraint: pu}
		ns := ps.Clone()
		ormtest.AssertNoError(t, op.StateForwards(app, ns))
		se := env.schemaEditor(ctx, false)
		ormtest.AssertNoError(t, op.DatabaseForwards(ctx, app, se, ps, ns))
		env.execSQL(t, fmt.Sprintf("INSERT INTO %s_pony (pink, weight) VALUES (1, 4.0)", app))
		env.execSQL(t, fmt.Sprintf("INSERT INTO %s_pony (pink, weight) VALUES (1, 4.0)", app))
		env.execSQL(t, fmt.Sprintf("INSERT INTO %s_pony (pink, weight) VALUES (1, 6.0)", app))
		if env.db.Features().SupportsPartialIndexes() {
			env.execErrSQL(t, fmt.Sprintf("INSERT INTO %s_pony (pink, weight) VALUES (1, 7.0)", app))
		}
		ormtest.AssertNoError(t, op.DatabaseBackwards(ctx, app, se, ns, ps))
		env.assertIndexNameNotExists(t, app+"_pony", pu.Name)
	})

	// 116
	run("test_remove_partial_unique_constraint", func(t *testing.T, env *migTestEnv) {
		app := "test_rmpauc"
		pu := migrations.ConstraintState{Kind: backend.ConstraintUnique, Name: app + "_pony_pink_for_weight_gt_5_uniq", Fields: []string{"pink"}, Condition: orm.Q(orm.KV{"weight__gt": 5})}
		ps := env.setUpTestModel(t, app, setUpTestModelOpts{constraints: []migrations.ConstraintState{pu}})
		op := &migrations.RemoveConstraint{ModelName: "Pony", Name: pu.Name}
		ns := ps.Clone()
		ormtest.AssertNoError(t, op.StateForwards(app, ns))
		se := env.schemaEditor(ctx, false)
		ormtest.AssertNoError(t, op.DatabaseForwards(ctx, app, se, ps, ns))
		env.execSQL(t, fmt.Sprintf("INSERT INTO %s_pony (pink, weight) VALUES (1, 6.0)", app))
		env.execSQL(t, fmt.Sprintf("INSERT INTO %s_pony (pink, weight) VALUES (1, 7.0)", app))
		env.execSQL(t, fmt.Sprintf("DELETE FROM %s_pony", app))
		ormtest.AssertNoError(t, op.DatabaseBackwards(ctx, app, se, ns, ps))
		if env.db.Features().SupportsPartialIndexes() {
			env.execSQL(t, fmt.Sprintf("INSERT INTO %s_pony (pink, weight) VALUES (1, 6.0)", app))
			env.execErrSQL(t, fmt.Sprintf("INSERT INTO %s_pony (pink, weight) VALUES (1, 7.0)", app))
		}
	})

	// 117
	run("test_add_deferred_unique_constraint", func(t *testing.T, env *migTestEnv) {
		app := "test_addeuc"
		ps := env.setUpTestModel(t, app, setUpTestModelOpts{})
		du := migrations.ConstraintState{Kind: backend.ConstraintUnique, Name: "deferrable_pink_constraint", Fields: []string{"pink"}, Deferrable: backend.DeferrableDeferred}
		op := &migrations.AddConstraint{ModelName: "Pony", Constraint: du}
		ns := ps.Clone()
		ormtest.AssertNoError(t, op.StateForwards(app, ns))
		se := env.schemaEditor(ctx, false)
		ormtest.AssertNoError(t, op.DatabaseForwards(ctx, app, se, ps, ns))
		if env.db.Features().SupportsDeferrableUniqueConstraints() {
			env.execSQL(t, fmt.Sprintf("INSERT INTO %s_pony (pink, weight) VALUES (1, 1.0)", app))
			err := conn.Atomic(ctx, env.db, conn.AtomicOptions{}, func(txCtx context.Context) error {
				if _, err := env.db.ExecContext(txCtx, fmt.Sprintf("INSERT INTO %s_pony (id, pink, weight) VALUES (99, 1, 1.0)", app)); err != nil {
					return err
				}
				_, err := env.db.ExecContext(txCtx, fmt.Sprintf("UPDATE %s_pony SET pink = 2 WHERE id = 99", app))
				return err
			})
			ormtest.AssertNoError(t, err)
		}
		ormtest.AssertNoError(t, op.DatabaseBackwards(ctx, app, se, ns, ps))
	})

	// 118
	run("test_remove_deferred_unique_constraint", func(t *testing.T, env *migTestEnv) {
		app := "test_rmdeuc"
		du := migrations.ConstraintState{Kind: backend.ConstraintUnique, Name: "deferrable_pink_constraint", Fields: []string{"pink"}, Deferrable: backend.DeferrableDeferred}
		ps := env.setUpTestModel(t, app, setUpTestModelOpts{constraints: []migrations.ConstraintState{du}})
		op := &migrations.RemoveConstraint{ModelName: "Pony", Name: du.Name}
		ns := ps.Clone()
		ormtest.AssertNoError(t, op.StateForwards(app, ns))
		se := env.schemaEditor(ctx, false)
		ormtest.AssertNoError(t, op.DatabaseForwards(ctx, app, se, ps, ns))
		env.execSQL(t, fmt.Sprintf("INSERT INTO %s_pony (pink, weight) VALUES (1, 1.0)", app))
		env.execSQL(t, fmt.Sprintf("INSERT INTO %s_pony (pink, weight) VALUES (1, 2.0)", app))
		env.execSQL(t, fmt.Sprintf("DELETE FROM %s_pony", app))
		ormtest.AssertNoError(t, op.DatabaseBackwards(ctx, app, se, ns, ps))
	})

	// 119
	run("test_add_covering_unique_constraint", func(t *testing.T, env *migTestEnv) {
		if !env.db.Features().SupportsCoveringIndexes() {
			t.Skip("backend does not support covering indexes")
		}
		app := "test_adcouc"
		ps := env.setUpTestModel(t, app, setUpTestModelOpts{})
		cu := migrations.ConstraintState{Kind: backend.ConstraintUnique, Name: app + "_pony_pink_covering_weight", Fields: []string{"pink"}, Include: []string{"weight"}}
		op := &migrations.AddConstraint{ModelName: "Pony", Constraint: cu}
		ns := ps.Clone()
		ormtest.AssertNoError(t, op.StateForwards(app, ns))
		se := env.schemaEditor(ctx, false)
		ormtest.AssertNoError(t, op.DatabaseForwards(ctx, app, se, ps, ns))
		env.execSQL(t, fmt.Sprintf("INSERT INTO %s_pony (pink, weight) VALUES (1, 4.0)", app))
		env.execErrSQL(t, fmt.Sprintf("INSERT INTO %s_pony (pink, weight) VALUES (1, 7.0)", app))
		ormtest.AssertNoError(t, op.DatabaseBackwards(ctx, app, se, ns, ps))
	})

	// 120
	run("test_remove_covering_unique_constraint", func(t *testing.T, env *migTestEnv) {
		if !env.db.Features().SupportsCoveringIndexes() {
			t.Skip("backend does not support covering indexes")
		}
		app := "test_rmcouc"
		cu := migrations.ConstraintState{Kind: backend.ConstraintUnique, Name: app + "_pony_pink_covering_weight", Fields: []string{"pink"}, Include: []string{"weight"}}
		ps := env.setUpTestModel(t, app, setUpTestModelOpts{constraints: []migrations.ConstraintState{cu}})
		op := &migrations.RemoveConstraint{ModelName: "Pony", Name: cu.Name}
		ns := ps.Clone()
		ormtest.AssertNoError(t, op.StateForwards(app, ns))
		se := env.schemaEditor(ctx, false)
		ormtest.AssertNoError(t, op.DatabaseForwards(ctx, app, se, ps, ns))
		env.execSQL(t, fmt.Sprintf("INSERT INTO %s_pony (pink, weight) VALUES (1, 4.0)", app))
		env.execSQL(t, fmt.Sprintf("INSERT INTO %s_pony (pink, weight) VALUES (1, 7.0)", app))
		env.execSQL(t, fmt.Sprintf("DELETE FROM %s_pony", app))
		ormtest.AssertNoError(t, op.DatabaseBackwards(ctx, app, se, ns, ps))
	})

	// 121
	run("test_alter_field_with_func_unique_constraint", func(t *testing.T, env *migTestEnv) {
		app := "test_alfuncuc"
		cName := app + "_pony_uq"
		ps := env.setUpTestModel(t, app, setUpTestModelOpts{
			constraints: []migrations.ConstraintState{{Kind: backend.ConstraintUnique, Name: cName, Expressions: []string{"ABS(pink)", "weight"}}},
		})
		op := &migrations.AlterField{ModelName: "Pony", Name: "pink", Field: migrations.FieldState{Name: "pink", Column: "pink", Type: "IntegerField", Null: true}}
		ns := ps.Clone()
		ormtest.AssertNoError(t, op.StateForwards(app, ns))
		se := env.schemaEditor(ctx, false)
		ormtest.AssertNoError(t, op.DatabaseForwards(ctx, app, se, ps, ns))
		if env.db.Features().SupportsExpressionIndexes() {
			env.assertIndexNameExists(t, app+"_pony", cName)
		}
		ormtest.AssertNoError(t, op.DatabaseBackwards(ctx, app, se, ns, ps))
	})

	// 122
	run("test_add_func_unique_constraint", func(t *testing.T, env *migTestEnv) {
		app := "test_adfuncuc"
		cName := app + "_pony_abs_uq"
		ps := env.setUpTestModel(t, app, setUpTestModelOpts{})
		con := migrations.ConstraintState{Kind: backend.ConstraintUnique, Name: cName, Expressions: []string{"ABS(weight)"}}
		op := &migrations.AddConstraint{ModelName: "Pony", Constraint: con}
		ns := ps.Clone()
		ormtest.AssertNoError(t, op.StateForwards(app, ns))
		se := env.schemaEditor(ctx, false)
		ormtest.AssertNoError(t, op.DatabaseForwards(ctx, app, se, ps, ns))
		env.execSQL(t, fmt.Sprintf("INSERT INTO %s_pony (pink, weight) VALUES (1, 4.0)", app))
		if env.db.Features().SupportsExpressionIndexes() {
			env.assertIndexNameExists(t, app+"_pony", cName)
			env.execErrSQL(t, fmt.Sprintf("INSERT INTO %s_pony (pink, weight) VALUES (1, -4.0)", app))
		}
		ormtest.AssertNoError(t, op.DatabaseBackwards(ctx, app, se, ns, ps))
		env.assertIndexNameNotExists(t, app+"_pony", cName)
	})

	// 123
	run("test_remove_func_unique_constraint", func(t *testing.T, env *migTestEnv) {
		app := "test_rmfuncuc"
		cName := app + "_pony_abs_uq"
		con := migrations.ConstraintState{Kind: backend.ConstraintUnique, Name: cName, Expressions: []string{"ABS(weight)"}}
		ps := env.setUpTestModel(t, app, setUpTestModelOpts{constraints: []migrations.ConstraintState{con}})
		op := &migrations.RemoveConstraint{ModelName: "Pony", Name: cName}
		ns := ps.Clone()
		ormtest.AssertNoError(t, op.StateForwards(app, ns))
		se := env.schemaEditor(ctx, false)
		ormtest.AssertNoError(t, op.DatabaseForwards(ctx, app, se, ps, ns))
		env.assertIndexNameNotExists(t, app+"_pony", cName)
		env.execSQL(t, fmt.Sprintf("INSERT INTO %s_pony (pink, weight) VALUES (1, 4.0)", app))
		env.execSQL(t, fmt.Sprintf("INSERT INTO %s_pony (pink, weight) VALUES (1, -4.0)", app))
		env.execSQL(t, fmt.Sprintf("DELETE FROM %s_pony", app))
		ormtest.AssertNoError(t, op.DatabaseBackwards(ctx, app, se, ns, ps))
	})

	// 124
	run("test_alter_model_options", func(t *testing.T, env *migTestEnv) {
		ps := env.setUpTestModel(t, "test_almoop", setUpTestModelOpts{})
		op := &migrations.AlterModelOptions{Name: "Pony", Options: map[string]any{"permissions": [][2]string{{"can_groom", "Can groom"}}}}
		if op.Describe() != "Change Meta options on Pony" || migrations.FormattedDescription(op) != "~ Change Meta options on Pony" || op.MigrationNameFragment() != "alter_pony_options" {
			t.Fatalf("unexpected description: %q", op.Describe())
		}
		ns := ps.Clone()
		ormtest.AssertNoError(t, op.StateForwards("test_almoop", ns))
		m, _ := ns.GetModel("test_almoop", "pony")
		if len(m.Options.Permissions) != 1 || m.Options.Permissions[0][0] != "can_groom" {
			t.Fatalf("unexpected permissions: %+v", m.Options.Permissions)
		}
	})

	// 125
	run("test_alter_model_options_emptying", func(t *testing.T, env *migTestEnv) {
		ps := env.setUpTestModel(t, "test_almoop", setUpTestModelOpts{options: true})
		op := &migrations.AlterModelOptions{Name: "Pony", Options: map[string]any{}}
		ns := ps.Clone()
		ormtest.AssertNoError(t, op.StateForwards("test_almoop", ns))
		m, _ := ns.GetModel("test_almoop", "pony")
		if len(m.Options.Permissions) != 0 {
			t.Fatalf("expected empty permissions, got %+v", m.Options.Permissions)
		}
	})

	// 126
	run("test_alter_order_with_respect_to", func(t *testing.T, env *migTestEnv) {
		app := "test_alorwrtto"
		ps := env.setUpTestModel(t, app, setUpTestModelOpts{relatedModel: true})
		op := &migrations.AlterOrderWithRespectTo{Name: "Rider", OrderWithRespectTo: "pony"}
		if migrations.FormattedDescription(op) != "~ Set order_with_respect_to on Rider to pony" {
			t.Fatalf("FormattedDescription = %q", migrations.FormattedDescription(op))
		}
		ns := ps.Clone()
		ormtest.AssertNoError(t, op.StateForwards(app, ns))
		env.assertColumnNotExists(t, app+"_rider", "_order")
		env.execSQL(t, fmt.Sprintf("INSERT INTO %s_pony (pink, weight) VALUES (3, 50)", app))
		env.execSQL(t, fmt.Sprintf("INSERT INTO %s_rider (pony_id) VALUES (1)", app))
		env.execSQL(t, fmt.Sprintf("INSERT INTO %s_rider (pony_id) VALUES (1)", app))
		se := env.schemaEditor(ctx, false)
		ormtest.AssertNoError(t, op.DatabaseForwards(ctx, app, se, ps, ns))
		env.assertColumnExists(t, app+"_rider", "_order")
		var sum int
		ormtest.AssertNoError(t, env.db.QueryRowContext(ctx, fmt.Sprintf("SELECT COALESCE(SUM(_order), -1) FROM %s_rider", app)).Scan(&sum))
		if sum != 0 {
			t.Fatalf("expected _order=0 default sum=0, got %d", sum)
		}
		ormtest.AssertNoError(t, op.DatabaseBackwards(ctx, app, se, ns, ps))
		env.assertColumnNotExists(t, app+"_rider", "_order")
	})

	// 127
	run("test_alter_model_managers", func(t *testing.T, env *migTestEnv) {
		ps := env.setUpTestModel(t, "test_almoma", setUpTestModelOpts{})
		op := &migrations.AlterModelManagers{Name: "Pony", Managers: []string{"food_qs", "food_mgr", "food_mgr_kwargs"}}
		if migrations.FormattedDescription(op) != "~ Change managers on Pony" {
			t.Fatalf("FormattedDescription = %q", migrations.FormattedDescription(op))
		}
		ns := ps.Clone()
		ormtest.AssertNoError(t, op.StateForwards("test_almoma", ns))
		m, _ := ns.GetModel("test_almoma", "pony")
		if !slices.Equal(m.Managers, []string{"food_qs", "food_mgr", "food_mgr_kwargs"}) {
			t.Fatalf("managers = %v", m.Managers)
		}
	})

	// 128
	run("test_alter_model_managers_emptying", func(t *testing.T, env *migTestEnv) {
		ps := env.setUpTestModel(t, "test_almomae", setUpTestModelOpts{managerModel: true})
		op := &migrations.AlterModelManagers{Name: "Food"}
		ns := ps.Clone()
		ormtest.AssertNoError(t, op.StateForwards("test_almomae", ns))
		m, _ := ns.GetModel("test_almomae", "food")
		if len(m.Managers) != 0 {
			t.Fatalf("expected 0 managers, got %v", m.Managers)
		}
	})

	// 129
	run("test_alter_fk", func(t *testing.T, env *migTestEnv) {
		app := "test_alfk"
		ps := env.setUpTestModel(t, app, setUpTestModelOpts{})
		createOp := &migrations.CreateModel{
			Name:   "Rider",
			Fields: []migrations.FieldState{autoPKField("id"), {Name: "pony", Attname: "pony_id", Column: "pony_id", Type: "ForeignKey", Relation: &migrations.RelationState{Kind: "fk", TargetModel: "Pony", OnDelete: types.CASCADE}}},
		}
		alterOp := &migrations.AlterField{
			ModelName: "Rider", Name: "pony",
			Field: migrations.FieldState{Name: "pony", Attname: "pony_id", Column: "pony_id", Type: "ForeignKey", Editable: boolPtr(false), Relation: &migrations.RelationState{Kind: "fk", TargetModel: "Pony", OnDelete: types.CASCADE}},
		}
		env.applyOperations(t, app, ps, createOp, alterOp)
		env.assertTableExists(t, app+"_rider")
	})

	// 130
	run("test_alter_fk_non_fk", func(t *testing.T, env *migTestEnv) {
		op := &migrations.AlterField{
			ModelName: "Rider", Name: "pony",
			Field: migrations.FieldState{Name: "pony", Attname: "pony", Column: "pony", Type: "FloatField"},
		}
		ps, ns := env.makeTestState(t, "test_afknfk", op, setUpTestModelOpts{relatedModel: true})
		env.assertColumnExists(t, "test_afknfk_rider", "pony_id")
		env.assertColumnNotExists(t, "test_afknfk_rider", "pony")
		se := env.schemaEditor(ctx, false)
		ormtest.AssertNoError(t, op.DatabaseForwards(ctx, "test_afknfk", se, ps, ns))
		env.assertColumnExists(t, "test_afknfk_rider", "pony")
		env.assertColumnNotExists(t, "test_afknfk_rider", "pony_id")
		ormtest.AssertNoError(t, op.DatabaseBackwards(ctx, "test_afknfk", se, ns, ps))
		env.assertColumnExists(t, "test_afknfk_rider", "pony_id")
	})

	// 131
	run("test_run_sql", func(t *testing.T, env *migTestEnv) {
		ps := env.setUpTestModel(t, "test_runsql", setUpTestModelOpts{})
		op := &migrations.RunSQL{
			SQL: `CREATE TABLE i_love_ponies (id int, special_thing int);
				INSERT INTO i_love_ponies (id, special_thing) VALUES (1, 12);`,
			ReverseSQL:      "DROP TABLE IF EXISTS i_love_ponies;",
			StateOperations: []migrations.Operation{&migrations.CreateModel{Name: "SomethingElse", Fields: []migrations.FieldState{autoPKField("id")}}},
		}
		if migrations.FormattedDescription(op) != "? Raw SQL operation" {
			t.Fatalf("FormattedDescription = %q", migrations.FormattedDescription(op))
		}
		ns := ps.Clone()
		ormtest.AssertNoError(t, op.StateForwards("test_runsql", ns))
		if _, ok := ns.GetModel("test_runsql", "somethingelse"); !ok {
			t.Fatal("expected SomethingElse in state")
		}
		env.assertTableNotExists(t, "i_love_ponies")
		se := env.schemaEditor(ctx, false)
		ormtest.AssertNoError(t, op.DatabaseForwards(ctx, "test_runsql", se, ps, ns))
		env.assertTableExists(t, "i_love_ponies")
		ormtest.AssertNoError(t, op.DatabaseBackwards(ctx, "test_runsql", se, ns, ps))
		env.assertTableNotExists(t, "i_love_ponies")
	})

	// 132
	run("test_run_sql_params", func(t *testing.T, env *migTestEnv) {
		ps := env.setUpTestModel(t, "test_runsql", setUpTestModelOpts{})
		ph1, ph2 := env.db.Operations().Placeholder(1), env.db.Operations().Placeholder(2)
		createOp := &migrations.RunSQL{
			Statements:        []backend.SQLFragment{{SQL: "CREATE TABLE i_love_ponies (id int, special_thing varchar(15))"}},
			ReverseStatements: []backend.SQLFragment{{SQL: "DROP TABLE i_love_ponies"}},
		}
		paramOp := &migrations.RunSQL{
			Statements: []backend.SQLFragment{
				{SQL: "INSERT INTO i_love_ponies (id, special_thing) VALUES (1, 'Django')"},
				{SQL: fmt.Sprintf("INSERT INTO i_love_ponies (id, special_thing) VALUES (2, %s)", ph1), Args: []any{"Ponies"}},
				{SQL: fmt.Sprintf("INSERT INTO i_love_ponies (id, special_thing) VALUES (%s, %s)", ph1, ph2), Args: []any{3, "Python"}},
			},
			ReverseStatements: []backend.SQLFragment{
				{SQL: "DELETE FROM i_love_ponies WHERE special_thing = 'Django'"},
				{SQL: "DELETE FROM i_love_ponies WHERE special_thing = 'Ponies'"},
				{SQL: fmt.Sprintf("DELETE FROM i_love_ponies WHERE id = %s OR special_thing = %s", ph1, ph2), Args: []any{3, "Python"}},
			},
		}
		ns := ps.Clone()
		se := env.schemaEditor(ctx, false)
		ormtest.AssertNoError(t, createOp.DatabaseForwards(ctx, "test_runsql", se, ps, ns))
		ormtest.AssertNoError(t, paramOp.DatabaseForwards(ctx, "test_runsql", se, ps, ns))
		var cnt int
		ormtest.AssertNoError(t, env.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM i_love_ponies").Scan(&cnt))
		if cnt != 3 {
			t.Fatalf("cnt = %d, want 3", cnt)
		}
		ormtest.AssertNoError(t, paramOp.DatabaseBackwards(ctx, "test_runsql", se, ns, ps))
		ormtest.AssertNoError(t, env.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM i_love_ponies").Scan(&cnt))
		if cnt != 0 {
			t.Fatalf("cnt after reverse = %d, want 0", cnt)
		}
		ormtest.AssertNoError(t, createOp.DatabaseBackwards(ctx, "test_runsql", se, ns, ps))
		env.assertTableNotExists(t, "i_love_ponies")
	})

	// 133
	run("test_run_sql_params_invalid", func(t *testing.T, env *migTestEnv) {
		// In statically typed Go, SQLFragment requires exact struct {SQL string; Args []any};
		// verify RunSQL rejects nil SchemaEditor cleanly when non-noop SQL is supplied.
		op := &migrations.RunSQL{SQL: "INSERT INTO foo (bar) VALUES ('buz');"}
		if err := op.DatabaseForwards(ctx, "test_runsql", nil, nil, nil); err == nil {
			t.Fatal("expected error with nil schemaEditor")
		}
	})

	// 134
	run("test_run_sql_noop", func(t *testing.T, env *migTestEnv) {
		op := &migrations.RunSQL{SQL: migrations.RunSQLNoop, ReverseSQL: migrations.RunSQLNoop, ReverseNoop: true}
		se := env.schemaEditor(ctx, false)
		ormtest.AssertNoError(t, op.DatabaseForwards(ctx, "test_runsql", se, nil, nil))
		ormtest.AssertNoError(t, op.DatabaseBackwards(ctx, "test_runsql", se, nil, nil))
	})

	// 135
	run("test_run_sql_add_missing_semicolon_on_collect_sql", func(t *testing.T, env *migTestEnv) {
		ps := env.setUpTestModel(t, "test_runsql", setUpTestModelOpts{})
		ns := ps.Clone()
		for _, sqlStr := range []string{
			"INSERT INTO test_runsql_pony (pink, weight) VALUES (1, 1);\n",
			"INSERT INTO test_runsql_pony (pink, weight) VALUES (1, 1)\n",
		} {
			op := &migrations.RunSQL{SQL: sqlStr, ReverseNoop: true}
			se := env.schemaEditor(ctx, false)
			se.CollectSQL = true
			ormtest.AssertNoError(t, op.DatabaseForwards(ctx, "test_runsql", se, ps, ns))
			joined := strings.Join(se.CollectedSQL, "\n")
			if strings.Count(joined, ";") != 1 {
				t.Fatalf("expected 1 semicolon in %q", joined)
			}
		}
	})

	// 136
	run("test_run_sql_backward_reverse_sql_required", func(t *testing.T, env *migTestEnv) {
		op := &migrations.RunSQL{SQL: migrations.RunSQLNoop}
		se := env.schemaEditor(ctx, false)
		err := op.DatabaseBackwards(ctx, "test_runsql", se, nil, nil)
		if _, ok := err.(*migrations.IrreversibleError); !ok {
			t.Fatalf("expected *IrreversibleError, got %T (%v)", err, err)
		}
	})

	// 137
	run("test_run_python", func(t *testing.T, env *migTestEnv) {
		app := "test_runpython"
		ps := env.setUpTestModel(t, app, setUpTestModelOpts{})
		fwd := func(apps *migrations.StateApps, se backend.SchemaEditor) error {
			m, err := apps.GetModel(app, "Pony")
			if err != nil {
				return err
			}
			qt := env.db.Operations().QuoteName(m.DBTable)
			if _, err := apps.DB().ExecContext(apps.Context(), fmt.Sprintf("INSERT INTO %s (pink, weight) VALUES (1, 3.55)", qt)); err != nil {
				return err
			}
			_, err = apps.DB().ExecContext(apps.Context(), fmt.Sprintf("INSERT INTO %s (pink, weight) VALUES (3, 5.0)", qt))
			return err
		}
		rev := func(apps *migrations.StateApps, se backend.SchemaEditor) error {
			m, err := apps.GetModel(app, "Pony")
			if err != nil {
				return err
			}
			_, err = apps.DB().ExecContext(apps.Context(), fmt.Sprintf("DELETE FROM %s", env.db.Operations().QuoteName(m.DBTable)))
			return err
		}
		op := &migrations.RunGo{Code: fwd, ReverseCode: rev}
		ns := ps.Clone()
		ormtest.AssertNoError(t, op.StateForwards(app, ns))
		if !ns.Equal(ps) {
			t.Fatal("RunGo should not mutate ProjectState")
		}
		se := env.schemaEditor(ctx, false)
		ormtest.AssertNoError(t, op.DatabaseForwards(ctx, app, se, ps, ns))
		var cnt int
		ormtest.AssertNoError(t, env.db.QueryRowContext(ctx, fmt.Sprintf("SELECT COUNT(*) FROM %s_pony", app)).Scan(&cnt))
		if cnt != 2 {
			t.Fatalf("cnt = %d, want 2", cnt)
		}
		ormtest.AssertNoError(t, op.DatabaseBackwards(ctx, app, se, ns, ps))
		ormtest.AssertNoError(t, env.db.QueryRowContext(ctx, fmt.Sprintf("SELECT COUNT(*) FROM %s_pony", app)).Scan(&cnt))
		if cnt != 0 {
			t.Fatalf("cnt after reverse = %d, want 0", cnt)
		}
	})

	// 138
	run("test_run_python_invalid_reverse_code", func(t *testing.T, env *migTestEnv) {
		op := &migrations.RunGo{Code: migrations.RunGoNoop, ReverseCode: nil}
		if op.Reversible() {
			t.Fatal("expected Reversible=false without ReverseCode")
		}
		se := env.schemaEditor(ctx, false)
		err := op.DatabaseBackwards(ctx, "test_runpython", se, migrations.NewProjectState(), migrations.NewProjectState())
		if _, ok := err.(*migrations.IrreversibleError); !ok {
			t.Fatalf("expected *IrreversibleError, got %T (%v)", err, err)
		}
	})

	// 139
	run("test_run_python_atomic", func(t *testing.T, env *migTestEnv) {
		app := "test_runpythonatomic"
		ps := env.setUpTestModel(t, app, setUpTestModelOpts{mtiModel: true})
		boom := func(apps *migrations.StateApps, se backend.SchemaEditor) error {
			m, err := apps.GetModel(app, "Pony")
			if err != nil {
				return err
			}
			_, err = apps.DB().ExecContext(apps.Context(), fmt.Sprintf("INSERT INTO %s (pink, weight) VALUES (1, 3.55)", env.db.Operations().QuoteName(m.DBTable)))
			if err != nil {
				return err
			}
			return errors.New("Adrian hates ponies.")
		}
		atomicMig := migrations.NewMigration(app, "0001_atomic", &migrations.RunGo{Code: boom, ReverseCode: boom})
		atomicMig.Atomic = boolPtr(true)
		nonAtomicMig := migrations.NewMigration(app, "0001_non_atomic", &migrations.RunGo{Code: boom, ReverseCode: boom, IsAtomic: boolPtr(false)})
		nonAtomicMig.Atomic = boolPtr(true)

		se := env.schemaEditor(ctx, false)
		_, err := atomicMig.Apply(ctx, ps.Clone(), se)
		if err == nil {
			t.Fatal("expected atomic error")
		}
		var cnt int
		ormtest.AssertNoError(t, env.db.QueryRowContext(ctx, fmt.Sprintf("SELECT COUNT(*) FROM %s_pony", app)).Scan(&cnt))
		if cnt != 0 {
			t.Fatalf("expected atomic rollback leaving 0 rows, got %d", cnt)
		}
		_, err = nonAtomicMig.Apply(ctx, ps.Clone(), se)
		if err == nil {
			t.Fatal("expected non-atomic error")
		}
		ormtest.AssertNoError(t, env.db.QueryRowContext(ctx, fmt.Sprintf("SELECT COUNT(*) FROM %s_pony", app)).Scan(&cnt))
		if cnt != 1 {
			t.Fatalf("expected non-atomic op to commit 1 row, got %d", cnt)
		}
	})

	// 140
	run("test_run_python_related_assignment", func(t *testing.T, env *migTestEnv) {
		ps := migrations.NewProjectState()
		ps = env.applyOperations(t, "test_authors", ps, &migrations.CreateModel{
			Name:   "Author",
			Fields: []migrations.FieldState{autoPKField("id"), charField("name", 100)},
		})
		ps = env.applyOperations(t, "test_books", ps, &migrations.CreateModel{
			Name:   "Book",
			Fields: []migrations.FieldState{autoPKField("id"), charField("title", 100), {Name: "author", Attname: "author_id", Column: "author_id", Type: "ForeignKey", Relation: &migrations.RelationState{Kind: "fk", TargetModel: "test_authors.Author", OnDelete: types.CASCADE}}},
		})
		ps = env.applyOperations(t, "test_authors", ps, &migrations.AddField{
			ModelName: "Author", Name: "hometown",
			Field: migrations.FieldState{Name: "hometown", Column: "hometown", Type: "CharField", MaxLength: 100, HasDefault: true, Default: ""},
		})
		env.applyOperations(t, "test_books", ps, &migrations.RunGo{
			Code: func(apps *migrations.StateApps, se backend.SchemaEditor) error {
				a, err := apps.GetModel("test_authors", "Author")
				if err != nil {
					return err
				}
				b, err := apps.GetModel("test_books", "Book")
				if err != nil {
					return err
				}
				if _, err := apps.DB().ExecContext(apps.Context(), fmt.Sprintf("INSERT INTO %s (name, hometown) VALUES ('Hemingway', 'Oak Park')", a.DBTable)); err != nil {
					return err
				}
				_, err = apps.DB().ExecContext(apps.Context(), fmt.Sprintf("INSERT INTO %s (title, author_id) VALUES ('Old Man and The Sea', 1)", b.DBTable))
				return err
			},
		})
	})

	// 141
	run("test_model_with_bigautofield", func(t *testing.T, env *migTestEnv) {
		bigVal := int64(1) << 33
		ps := env.applyOperations(t, "test_author", migrations.NewProjectState(), &migrations.CreateModel{
			Name:   "Author",
			Fields: []migrations.FieldState{{Name: "id", Column: "id", Type: "BigAutoField", PrimaryKey: true, AutoCreated: true}, charField("name", 100)},
		})
		ps = env.applyOperations(t, "test_book", ps, &migrations.CreateModel{
			Name:   "Book",
			Fields: []migrations.FieldState{{Name: "id", Column: "id", Type: "BigAutoField", PrimaryKey: true, AutoCreated: true}, charField("title", 100), {Name: "author", Attname: "author_id", Column: "author_id", Type: "ForeignKey", Relation: &migrations.RelationState{Kind: "fk", TargetModel: "test_author.Author", OnDelete: types.CASCADE}}},
		})
		env.applyOperations(t, "fill_data", ps, &migrations.RunGo{
			Code: func(apps *migrations.StateApps, se backend.SchemaEditor) error {
				a, _ := apps.GetModel("test_author", "Author")
				b, _ := apps.GetModel("test_book", "Book")
				if _, err := apps.DB().ExecContext(apps.Context(), fmt.Sprintf("INSERT INTO %s (id, name) VALUES (%d, 'Remarque')", a.DBTable, bigVal)); err != nil {
					return err
				}
				_, err := apps.DB().ExecContext(apps.Context(), fmt.Sprintf("INSERT INTO %s (id, title, author_id) VALUES (%d, 'Arc de Triomphe', %d)", b.DBTable, bigVal, bigVal))
				return err
			},
		})
	})

	runAutoFieldGrowth := func(t *testing.T, env *migTestEnv, srcType, dstType string, targetVal int64) {
		t.Helper()
		ps := env.applyOperations(t, "test_blog", migrations.NewProjectState(), &migrations.CreateModel{
			Name:   "Blog",
			Fields: []migrations.FieldState{{Name: "id", Column: "id", Type: srcType, PrimaryKey: true, AutoCreated: true}, charField("name", 100)},
		})
		ps = env.applyOperations(t, "test_article", ps, &migrations.CreateModel{
			Name: "Article",
			Fields: []migrations.FieldState{
				{Name: "id", Column: "id", Type: srcType, PrimaryKey: true, AutoCreated: true},
				{Name: "blog", Attname: "blog_id", Column: "blog_id", Type: "ForeignKey", Relation: &migrations.RelationState{Kind: "fk", TargetModel: "test_blog.Blog", OnDelete: types.CASCADE}},
				charField("name", 100),
				{Name: "data", Column: "data", Type: "TextField", HasDefault: true, Default: ""},
			},
		})
		env.execSQL(t, "INSERT INTO test_blog_blog (name) VALUES ('web')")
		env.execSQL(t, "INSERT INTO test_article_article (blog_id, name, data) VALUES (1, 'Frameworks', '')")
		ps = env.applyOperations(t, "test_article", ps, &migrations.AlterField{
			ModelName: "Article", Name: "id",
			Field: migrations.FieldState{Name: "id", Column: "id", Type: dstType, PrimaryKey: true, AutoCreated: true},
		})
		ps = env.applyOperations(t, "test_blog", ps, &migrations.AlterField{
			ModelName: "Blog", Name: "id",
			Field: migrations.FieldState{Name: "id", Column: "id", Type: dstType, PrimaryKey: true, AutoCreated: true},
		})
		env.execSQL(t, fmt.Sprintf("INSERT INTO test_blog_blog (id, name) VALUES (%d, 'big')", targetVal))
		env.execSQL(t, fmt.Sprintf("INSERT INTO test_article_article (id, blog_id, name, data) VALUES (%d, %d, 'big2', '')", targetVal, targetVal))
		_ = ps
	}

	// 142
	run("test_autofield__bigautofield_foreignfield_growth", func(t *testing.T, env *migTestEnv) {
		runAutoFieldGrowth(t, env, "AutoField", "BigAutoField", int64(1)<<33)
	})

	// 143
	run("test_smallfield_autofield_foreignfield_growth", func(t *testing.T, env *migTestEnv) {
		runAutoFieldGrowth(t, env, "SmallAutoField", "AutoField", int64(1)<<22)
	})

	// 144
	run("test_smallfield_bigautofield_foreignfield_growth", func(t *testing.T, env *migTestEnv) {
		runAutoFieldGrowth(t, env, "SmallAutoField", "BigAutoField", int64(1)<<33)
	})

	// 145
	run("test_run_python_noop", func(t *testing.T, env *migTestEnv) {
		ps := migrations.NewProjectState()
		ns := ps.Clone()
		op := &migrations.RunGo{Code: migrations.RunGoNoop, ReverseCode: migrations.RunGoNoop}
		se := env.schemaEditor(ctx, false)
		ormtest.AssertNoError(t, op.DatabaseForwards(ctx, "test_runpython", se, ps, ns))
		ormtest.AssertNoError(t, op.DatabaseBackwards(ctx, "test_runpython", se, ns, ps))
	})

	// 146
	run("test_separate_database_and_state", func(t *testing.T, env *migTestEnv) {
		app := "test_separatedatabaseandstate"
		ps := env.setUpTestModel(t, app, setUpTestModelOpts{})
		op := &migrations.SeparateDatabaseAndState{
			StateOperations:    []migrations.Operation{&migrations.CreateModel{Name: "SomethingElse", Fields: []migrations.FieldState{autoPKField("id")}}},
			DatabaseOperations: []migrations.Operation{&migrations.RunSQL{SQL: "CREATE TABLE i_love_ponies (id int, special_thing int);", ReverseSQL: "DROP TABLE i_love_ponies;"}},
		}
		if migrations.FormattedDescription(op) != "? Custom state/database change combination" {
			t.Fatalf("FormattedDescription = %q", migrations.FormattedDescription(op))
		}
		ns := ps.Clone()
		ormtest.AssertNoError(t, op.StateForwards(app, ns))
		if _, ok := ns.GetModel(app, "somethingelse"); !ok {
			t.Fatal("expected SomethingElse in state")
		}
		env.assertTableNotExists(t, "i_love_ponies")
		se := env.schemaEditor(ctx, false)
		ormtest.AssertNoError(t, op.DatabaseForwards(ctx, app, se, ps, ns))
		env.assertTableExists(t, "i_love_ponies")
		if !op.Reversible() {
			t.Fatal("expected SeparateDatabaseAndState reversible")
		}
		ormtest.AssertNoError(t, op.DatabaseBackwards(ctx, app, se, ns, ps))
		env.assertTableNotExists(t, "i_love_ponies")
	})

	// 147
	run("test_separate_database_and_state2", func(t *testing.T, env *migTestEnv) {
		app := "test_separatedatabaseandstate2"
		ps := env.setUpTestModel(t, app, setUpTestModelOpts{})
		op := &migrations.SeparateDatabaseAndState{
			DatabaseOperations: []migrations.Operation{
				&migrations.CreateModel{Name: "ILovePonies", Fields: []migrations.FieldState{autoPKField("id")}, Options: migrations.ModelOptions{DBTable: "iloveponies"}},
				&migrations.CreateModel{Name: "ILoveMorePonies", Fields: []migrations.FieldState{{Name: "id", Column: "id", Type: "IntegerField", PrimaryKey: true}}, Options: migrations.ModelOptions{DBTable: "ilovemoreponies"}},
				&migrations.DeleteModel{Name: "ILoveMorePonies"},
				&migrations.CreateModel{Name: "ILoveEvenMorePonies", Fields: []migrations.FieldState{autoPKField("id")}, Options: migrations.ModelOptions{DBTable: "iloveevenmoreponies"}},
			},
			StateOperations: []migrations.Operation{
				&migrations.CreateModel{Name: "SomethingElse", Fields: []migrations.FieldState{autoPKField("id")}, Options: migrations.ModelOptions{DBTable: "somethingelse"}},
				&migrations.DeleteModel{Name: "SomethingElse"},
				&migrations.CreateModel{Name: "SomethingCompletelyDifferent", Fields: []migrations.FieldState{autoPKField("id")}, Options: migrations.ModelOptions{DBTable: "somethingcompletelydifferent"}},
			},
		}
		ns := ps.Clone()
		ormtest.AssertNoError(t, op.StateForwards(app, ns))
		if _, ok := ns.GetModel(app, "somethingelse"); ok {
			t.Fatal("did not expect somethingelse in state")
		}
		if _, ok := ns.GetModel(app, "somethingcompletelydifferent"); !ok {
			t.Fatal("expected somethingcompletelydifferent in state")
		}
		se := env.schemaEditor(ctx, false)
		ormtest.AssertNoError(t, op.DatabaseForwards(ctx, app, se, ps, ns))
		env.assertTableExists(t, "iloveponies")
		env.assertTableExists(t, "iloveevenmoreponies")
		env.assertTableNotExists(t, "ilovemoreponies")
		env.assertTableNotExists(t, "somethingelse")
		env.assertTableNotExists(t, "somethingcompletelydifferent")
		ormtest.AssertNoError(t, op.DatabaseBackwards(ctx, app, se, ns, ps))
		env.assertTableNotExists(t, "iloveponies")
		env.assertTableNotExists(t, "iloveevenmoreponies")
	})

	runInvalidGenField := func(t *testing.T, env *migTestEnv, persist bool) {
		regular := migrations.FieldState{Name: "modified_pink", Column: "modified_pink", Type: "IntegerField", HasDefault: true, Default: 1}
		gen1 := migrations.FieldState{Name: "modified_pink", Column: "modified_pink", Type: "IntegerField", GeneratedSQL: "pink + pink", GeneratedPersist: persist}
		gen2 := migrations.FieldState{Name: "modified_pink", Column: "modified_pink", Type: "IntegerField", GeneratedSQL: "pink + pink + pink", GeneratedPersist: persist}
		for i, pair := range [][2]migrations.FieldState{{regular, gen1}, {gen1, regular}, {gen1, gen2}} {
			app := fmt.Sprintf("test_igfc_%d", i+1)
			ps := env.setUpTestModel(t, app, setUpTestModelOpts{})
			mig := migrations.NewMigration(app, "0001_err",
				&migrations.AddField{ModelName: "Pony", Name: "modified_pink", Field: pair[0]},
				&migrations.AlterField{ModelName: "Pony", Name: "modified_pink", Field: pair[1]},
			)
			_, err := mig.Apply(ctx, ps, env.schemaEditor(ctx, false))
			if err == nil || !strings.Contains(err.Error(), "Modifying GeneratedFields is not supported") {
				t.Fatalf("expected Modifying GeneratedFields error, got %v", err)
			}
		}
	}

	// 148
	run("test_invalid_generated_field_changes_stored", func(t *testing.T, env *migTestEnv) {
		if !env.db.Features().SupportsStoredGeneratedColumns() {
			t.Skip("backend does not support stored generated columns")
		}
		runInvalidGenField(t, env, true)
	})

	// 149
	run("test_invalid_generated_field_changes_virtual", func(t *testing.T, env *migTestEnv) {
		if !env.db.Features().SupportsVirtualGeneratedColumns() {
			t.Skip("backend does not support virtual generated columns")
		}
		runInvalidGenField(t, env, false)
	})

	runInvalidGenRename := func(t *testing.T, env *migTestEnv, persist bool) {
		app := "test_igfcor"
		ps := env.setUpTestModel(t, app, setUpTestModelOpts{})
		ps = env.applyOperations(t, app, ps, &migrations.AddField{
			ModelName: "Pony", Name: "modified_pink",
			Field: migrations.FieldState{Name: "modified_pink", Column: "modified_pink", Type: "IntegerField", GeneratedSQL: "pink + pink", GeneratedPersist: persist},
		})
		mig := migrations.NewMigration(app, "0002_err",
			&migrations.RenameField{ModelName: "Pony", OldName: "pink", NewName: "renamed_pink"},
			&migrations.AlterField{ModelName: "Pony", Name: "modified_pink", Field: migrations.FieldState{Name: "modified_pink", Column: "modified_pink", Type: "IntegerField", GeneratedSQL: "renamed_pink", GeneratedPersist: persist}},
		)
		_, err := mig.Apply(ctx, ps, env.schemaEditor(ctx, false))
		if err == nil || !strings.Contains(err.Error(), "Modifying GeneratedFields is not supported") {
			t.Fatalf("expected Modifying GeneratedFields error, got %v", err)
		}
	}

	// 150
	run("test_invalid_generated_field_changes_on_rename_stored", func(t *testing.T, env *migTestEnv) {
		if !env.db.Features().SupportsStoredGeneratedColumns() {
			t.Skip("backend does not support stored generated columns")
		}
		runInvalidGenRename(t, env, true)
	})

	// 151
	run("test_invalid_generated_field_changes_on_rename_virtual", func(t *testing.T, env *migTestEnv) {
		if !env.db.Features().SupportsVirtualGeneratedColumns() {
			t.Skip("backend does not support virtual generated columns")
		}
		runInvalidGenRename(t, env, false)
	})

	// 152
	run("test_invalid_generated_field_persistency_change", func(t *testing.T, env *migTestEnv) {
		if !env.db.Features().SupportsStoredGeneratedColumns() || !env.db.Features().SupportsVirtualGeneratedColumns() {
			t.Skip("backend does not support both stored and virtual generated columns")
		}
		app := "test_igfpc"
		ps := env.setUpTestModel(t, app, setUpTestModelOpts{})
		mig := migrations.NewMigration(app, "0001_err",
			&migrations.AddField{ModelName: "Pony", Name: "modified_pink", Field: migrations.FieldState{Name: "modified_pink", Column: "modified_pink", Type: "IntegerField", GeneratedSQL: "pink", GeneratedPersist: true}},
			&migrations.AlterField{ModelName: "Pony", Name: "modified_pink", Field: migrations.FieldState{Name: "modified_pink", Column: "modified_pink", Type: "IntegerField", GeneratedSQL: "pink", GeneratedPersist: false}},
		)
		_, err := mig.Apply(ctx, ps, env.schemaEditor(ctx, false))
		if err == nil || !strings.Contains(err.Error(), "Modifying GeneratedFields is not supported") {
			t.Fatalf("expected Modifying GeneratedFields error, got %v", err)
		}
	})

	// 153
	run("test_generated_field_changes_output_field", func(t *testing.T, env *migTestEnv) {
		if !env.db.Features().SupportsStoredGeneratedColumns() {
			t.Skip("backend does not support stored generated columns")
		}
		app := "test_gfcof"
		ps := env.setUpTestModel(t, app, setUpTestModelOpts{})
		ps = env.applyOperations(t, app, ps, &migrations.AddField{
			ModelName: "Pony", Name: "modified_pink",
			Field: migrations.FieldState{Name: "modified_pink", Column: "modified_pink", Type: "IntegerField", GeneratedSQL: "pink + pink", GeneratedPersist: true},
		})
		ps = env.applyOperations(t, app, ps, &migrations.AlterField{
			ModelName: "Pony", Name: "modified_pink",
			Field: migrations.FieldState{Name: "modified_pink", Column: "modified_pink", Type: "DecimalField", MaxDigits: 16, DecimalPlaces: 2, GeneratedSQL: "pink + pink", GeneratedPersist: true},
		})
		env.assertColumnExists(t, app+"_pony", "modified_pink")
		_ = ps
	})

	runAddGen := func(t *testing.T, env *migTestEnv, persist bool) {
		app := "test_agf"
		op := &migrations.AddField{
			ModelName: "Pony", Name: "modified_pink",
			Field: migrations.FieldState{Name: "modified_pink", Column: "modified_pink", Type: "IntegerField", GeneratedSQL: "pink + pink", GeneratedPersist: persist},
		}
		ps, ns := env.makeTestState(t, app, op, setUpTestModelOpts{})
		se := env.schemaEditor(ctx, false)
		ormtest.AssertNoError(t, op.DatabaseForwards(ctx, app, se, ps, ns))
		env.assertColumnExists(t, app+"_pony", "modified_pink")
		env.execSQL(t, fmt.Sprintf("INSERT INTO %s_pony (pink, weight) VALUES (5, 3.23)", app))
		var got int
		ormtest.AssertNoError(t, env.db.QueryRowContext(ctx, fmt.Sprintf("SELECT modified_pink FROM %s_pony", app)).Scan(&got))
		if got != 10 {
			t.Fatalf("modified_pink = %d, want 10", got)
		}
		ormtest.AssertNoError(t, op.DatabaseBackwards(ctx, app, se, ns, ps))
		env.assertColumnNotExists(t, app+"_pony", "modified_pink")
	}

	// 154
	run("test_add_generated_field_stored", func(t *testing.T, env *migTestEnv) {
		if !env.db.Features().SupportsStoredGeneratedColumns() {
			t.Skip("backend does not support stored generated columns")
		}
		runAddGen(t, env, true)
	})

	// 155
	run("test_add_generated_field_virtual", func(t *testing.T, env *migTestEnv) {
		if !env.db.Features().SupportsVirtualGeneratedColumns() {
			t.Skip("backend does not support virtual generated columns")
		}
		runAddGen(t, env, false)
	})

	runRemGen := func(t *testing.T, env *migTestEnv, persist bool) {
		app := "test_rgf"
		ps := env.setUpTestModel(t, app, setUpTestModelOpts{})
		ps = env.applyOperations(t, app, ps, &migrations.AddField{
			ModelName: "Pony", Name: "modified_pink",
			Field: migrations.FieldState{Name: "modified_pink", Column: "modified_pink", Type: "IntegerField", GeneratedSQL: "pink + pink", GeneratedPersist: persist},
		})
		ps = env.applyOperations(t, app, ps, &migrations.RemoveField{ModelName: "Pony", Name: "modified_pink"})
		env.assertColumnNotExists(t, app+"_pony", "modified_pink")
		_ = ps
	}

	// 156
	run("test_remove_generated_field_stored", func(t *testing.T, env *migTestEnv) {
		if !env.db.Features().SupportsStoredGeneratedColumns() {
			t.Skip("backend does not support stored generated columns")
		}
		runRemGen(t, env, true)
	})

	// 157
	run("test_remove_generated_field_virtual", func(t *testing.T, env *migTestEnv) {
		if !env.db.Features().SupportsVirtualGeneratedColumns() {
			t.Skip("backend does not support virtual generated columns")
		}
		runRemGen(t, env, false)
	})

	// 158
	run("test_add_field_after_generated_field", func(t *testing.T, env *migTestEnv) {
		if !env.db.Features().SupportsStoredGeneratedColumns() {
			t.Skip("backend does not support stored generated columns")
		}
		app := "test_adfagf"
		ps := env.setUpTestModel(t, app, setUpTestModelOpts{})
		ps = env.applyOperations(t, app, ps, &migrations.AddField{
			ModelName: "Pony", Name: "generated",
			Field: migrations.FieldState{Name: "generated", Column: "generated", Type: "IntegerField", GeneratedSQL: "1", GeneratedPersist: true},
		})
		env.execSQL(t, fmt.Sprintf("INSERT INTO %s_pony (pink, weight) VALUES (3, 20)", app))
		ps = env.applyOperations(t, app, ps, &migrations.AddField{
			ModelName: "Pony", Name: "static",
			Field: migrations.FieldState{Name: "static", Column: "static", Type: "IntegerField", HasDefault: true, Default: 2},
		})
		var g, s int
		ormtest.AssertNoError(t, env.db.QueryRowContext(ctx, fmt.Sprintf("SELECT generated, static FROM %s_pony", app)).Scan(&g, &s))
		if g != 1 || s != 2 {
			t.Fatalf("got (%d, %d), want (1, 2)", g, s)
		}
		_ = ps
	})

	// 159
	run("test_composite_pk_operations", func(t *testing.T, env *migTestEnv) {
		app := "test_d8d90af6"
		ps := env.setUpTestModel(t, app, setUpTestModelOpts{})
		ps = env.applyOperations(t, app, ps,
			&migrations.AlterField{ModelName: "Pony", Name: "id", Field: migrations.FieldState{Name: "id", Column: "id", Type: "IntegerField", PrimaryKey: true}},
			&migrations.AddField{ModelName: "Pony", Name: "pk", Field: migrations.FieldState{Name: "pk", Type: "CompositePrimaryKey", PrimaryKey: true, CompositeFields: []string{"id", "pink"}}},
		)
		env.assertColumnNotExists(t, app+"_pony", "pk")
		ps = env.applyOperations(t, app, ps,
			&migrations.AlterField{ModelName: "Pony", Name: "id", Field: migrations.FieldState{Name: "id", Column: "id", Type: "IntegerField"}},
		)
		ps = env.applyOperations(t, app, ps,
			&migrations.RemoveField{ModelName: "Pony", Name: "pk"},
		)
		m, _ := ps.GetModel(app, "pony")
		if len(m.CompositePKFields) != 0 {
			t.Fatalf("expected CompositePKFields cleared, got %v", m.CompositePKFields)
		}
		_ = math.Pi
		_ = reflect.TypeOf(ps)
	})
}

func TestSwappableOperationTests(t *testing.T) {
	ctx := context.Background()
	run := func(name string, fn func(t *testing.T, env *migTestEnv)) {
		t.Run("SwappableOperationTests/"+name, func(t *testing.T) {
			env := openMigTestDB(t)
			fn(t, env)
		})
	}
	opts := setUpTestModelOpts{swappable: "TEST_SWAP_MODEL"}

	// 1
	run("test_create_ignore_swapped", func(t *testing.T, env *migTestEnv) {
		op := &migrations.CreateModel{
			Name:    "Pony",
			Fields:  []migrations.FieldState{autoPKField("id"), {Name: "pink", Column: "pink", Type: "IntegerField", HasDefault: true, Default: 1}},
			Options: migrations.ModelOptions{Swapped: "TEST_SWAP_MODEL"},
		}
		ps := migrations.NewProjectState()
		ns := ps.Clone()
		ormtest.AssertNoError(t, op.StateForwards("test_crigsw", ns))
		if _, ok := ns.GetModel("test_crigsw", "pony"); !ok {
			t.Fatal("expected pony in state")
		}
		se := env.schemaEditor(ctx, false)
		ormtest.AssertNoError(t, op.DatabaseForwards(ctx, "test_crigsw", se, ps, ns))
		env.assertTableNotExists(t, "test_crigsw_pony")
		ormtest.AssertNoError(t, op.DatabaseBackwards(ctx, "test_crigsw", se, ns, ps))
		env.assertTableNotExists(t, "test_crigsw_pony")
	})

	// 2
	run("test_delete_ignore_swapped", func(t *testing.T, env *migTestEnv) {
		op := &migrations.DeleteModel{Name: "Pony"}
		ps, ns := env.makeTestState(t, "test_dligsw", op, opts)
		se := env.schemaEditor(ctx, false)
		env.assertNumQueries(t, 0, func() {
			ormtest.AssertNoError(t, op.DatabaseForwards(ctx, "test_dligsw", se, ps, ns))
			ormtest.AssertNoError(t, op.DatabaseBackwards(ctx, "test_dligsw", se, ns, ps))
		})
		env.assertTableNotExists(t, "test_dligsw_pony")
	})

	// 3
	run("test_add_field_ignore_swapped", func(t *testing.T, env *migTestEnv) {
		op := &migrations.AddField{ModelName: "Pony", Name: "height", Field: migrations.FieldState{Name: "height", Type: "FloatField", Null: true, HasDefault: true, Default: 5.0}}
		ps, ns := env.makeTestState(t, "test_adfligsw", op, opts)
		se := env.schemaEditor(ctx, false)
		env.assertNumQueries(t, 0, func() {
			ormtest.AssertNoError(t, op.DatabaseForwards(ctx, "test_adfligsw", se, ps, ns))
			ormtest.AssertNoError(t, op.DatabaseBackwards(ctx, "test_adfligsw", se, ns, ps))
		})
		env.assertTableNotExists(t, "test_adfligsw_pony")
	})

	// 4
	run("test_indexes_ignore_swapped", func(t *testing.T, env *migTestEnv) {
		addOp := &migrations.AddIndex{ModelName: "Pony", Index: migrations.IndexState{Name: "my_name_idx", Fields: []string{"pink"}}}
		ps1, ns1 := env.makeTestState(t, "test_adinigsw", addOp, opts)
		se := env.schemaEditor(ctx, false)
		env.assertNumQueries(t, 0, func() {
			ormtest.AssertNoError(t, addOp.DatabaseForwards(ctx, "test_adinigsw", se, ps1, ns1))
			ormtest.AssertNoError(t, addOp.DatabaseBackwards(ctx, "test_adinigsw", se, ns1, ps1))
		})

		rmOp := &migrations.RemoveIndex{ModelName: "Pony", Name: "my_name_idx"}
		ps2, ns2 := env.makeTestState(t, "test_rminigsw", rmOp, opts)
		env.assertNumQueries(t, 0, func() {
			ormtest.AssertNoError(t, rmOp.DatabaseForwards(ctx, "test_rminigsw", se, ps2, ns2))
		})
		_ = ps2
		_ = ns2
	})
}

func TestCreateModelOperationTests(t *testing.T) {
	t.Run("TestCreateModel/test_references_model_mixin", func(t *testing.T) {
		op := &migrations.CreateModel{Name: "name", Bases: []string{"Mixin", "models.Model"}}
		_ = op.ReferencesModel("other_model", "migrations")
	})
}

func TestFieldOperationTests(t *testing.T) {
	run := func(name string, fn func(t *testing.T)) {
		t.Run("FieldOperationTests/"+name, fn)
	}
	makeOp := func(modelName, fieldName string, fs migrations.FieldState) *migrations.AddField {
		return &migrations.AddField{ModelName: modelName, Name: fieldName, Field: fs}
	}

	// 1
	run("test_references_model", func(t *testing.T) {
		op := makeOp("MoDel", "field", migrations.FieldState{Name: "field", Type: "ForeignKey", Relation: &migrations.RelationState{Kind: "fk", TargetModel: "Other"}})
		if !op.ReferencesModel("mOdEl", "migrations") || !op.ReferencesModel("oTher", "migrations") || op.ReferencesModel("Whatever", "migrations") {
			t.Fatal("unexpected ReferencesModel results")
		}
	})
	// 2
	run("test_references_field_by_name", func(t *testing.T) {
		op := makeOp("MoDel", "field", migrations.FieldState{Name: "field", Type: "BooleanField"})
		if !op.ReferencesField("model", "field", "migrations") {
			t.Fatal("expected ReferencesField true")
		}
	})
	// 3
	run("test_references_field_by_remote_field_model", func(t *testing.T) {
		op := makeOp("Model", "field", migrations.FieldState{Name: "field", Type: "ForeignKey", Relation: &migrations.RelationState{Kind: "fk", TargetModel: "Other"}})
		if !op.ReferencesField("Other", "whatever", "migrations") || op.ReferencesField("Missing", "whatever", "migrations") {
			t.Fatal("unexpected ReferencesField remote_field results")
		}
	})
	// 4
	run("test_references_field_by_from_fields", func(t *testing.T) {
		op := makeOp("Model", "field", migrations.FieldState{Name: "field", Type: "ForeignObject", Relation: &migrations.RelationState{Kind: "fk", TargetModel: "Other", FromFields: []string{"from"}, ToFields: []string{"to"}}})
		if !op.ReferencesField("Model", "from", "migrations") || op.ReferencesField("Model", "to", "migrations") || op.ReferencesField("Other", "from", "migrations") {
			t.Fatal("unexpected ReferencesField from_fields results")
		}
	})
	// 5
	run("test_references_field_by_to_fields", func(t *testing.T) {
		op := makeOp("Model", "field", migrations.FieldState{Name: "field", Type: "ForeignKey", Relation: &migrations.RelationState{Kind: "fk", TargetModel: "Other", ToField: "field", ToFields: []string{"field"}}})
		if !op.ReferencesField("Other", "field", "migrations") || op.ReferencesField("Other", "whatever", "migrations") || op.ReferencesField("Missing", "whatever", "migrations") {
			t.Fatal("unexpected ReferencesField to_fields results")
		}
	})
	// 6
	run("test_references_field_by_through", func(t *testing.T) {
		op := makeOp("Model", "field", migrations.FieldState{Name: "field", Type: "ManyToManyField", Relation: &migrations.RelationState{Kind: "m2m", TargetModel: "Other", Through: "Through"}})
		if !op.ReferencesField("Other", "whatever", "migrations") || !op.ReferencesField("Through", "whatever", "migrations") || op.ReferencesField("Missing", "whatever", "migrations") {
			t.Fatal("unexpected ReferencesField through results")
		}
	})
	// 7
	run("test_reference_field_by_through_fields", func(t *testing.T) {
		op := makeOp("Model", "field", migrations.FieldState{Name: "field", Type: "ManyToManyField", Relation: &migrations.RelationState{Kind: "m2m", TargetModel: "Other", Through: "Through", ThroughFields: [2]string{"first", "second"}}})
		if !op.ReferencesField("Other", "whatever", "migrations") || op.ReferencesField("Through", "whatever", "migrations") ||
			!op.ReferencesField("Through", "first", "migrations") || !op.ReferencesField("Through", "second", "migrations") {
			t.Fatal("unexpected ReferencesField through_fields results")
		}
	})
}

func TestBaseOperationTests(t *testing.T) {
	t.Run("BaseOperationTests/test_formatted_description_no_category", func(t *testing.T) {
		if got := migrations.FormattedDescription(nil); got != "? Operation: ((), {})" {
			t.Fatalf("got %q", got)
		}
	})
}
