package migrations_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/db/migrations"
	"github.com/jlmorton/gjango/ormtest"
)

func TestMultiDBOperationTests(t *testing.T) {
	ctx := context.Background()

	agnosticRouter := migrations.DatabaseRouterFunc(func(dbAlias, appLabel string, hints map[string]any) *bool {
		return nil
	})
	migrateNothingRouter := migrations.DatabaseRouterFunc(func(dbAlias, appLabel string, hints map[string]any) *bool {
		return boolPtr(false)
	})
	migrateEverythingRouter := migrations.DatabaseRouterFunc(func(dbAlias, appLabel string, hints map[string]any) *bool {
		return boolPtr(true)
	})
	migrateWhenFooRouter := migrations.DatabaseRouterFunc(func(dbAlias, appLabel string, hints map[string]any) *bool {
		v, _ := hints["foo"].(bool)
		return boolPtr(v)
	})

	runCreateModel := func(t *testing.T, env *migTestEnv, appLabel string, shouldRun bool, routers ...migrations.DatabaseRouter) {
		t.Helper()
		op := &migrations.CreateModel{
			Name:   "Pony",
			Fields: []migrations.FieldState{autoPKField("id")},
		}
		ps := migrations.NewProjectState()
		newState := ps.Clone()
		ormtest.AssertNoError(t, op.StateForwards(appLabel, newState))

		tableName := fmt.Sprintf("%s_pony", appLabel)
		env.assertTableNotExists(t, tableName)

		se := migrations.NewMigrationSchemaEditor(ctx, env.db, false)
		se.SetRouters(routers...)
		ormtest.AssertNoError(t, op.DatabaseForwards(ctx, appLabel, se, ps, newState))
		if shouldRun {
			env.assertTableExists(t, tableName)
		} else {
			env.assertTableNotExists(t, tableName)
		}

		ormtest.AssertNoError(t, op.DatabaseBackwards(ctx, appLabel, se, newState, ps))
		env.assertTableNotExists(t, tableName)
	}

	setupPony := func(t *testing.T, env *migTestEnv, appLabel string) *migrations.ProjectState {
		t.Helper()
		op := &migrations.CreateModel{
			Name: "Pony",
			Fields: []migrations.FieldState{
				autoPKField("id"),
				{Name: "pink", Attname: "pink", Column: "pink", Type: "IntegerField", HasDefault: true, Default: 3},
				{Name: "weight", Attname: "weight", Column: "weight", Type: "FloatField"},
			},
		}
		ps := migrations.NewProjectState()
		newState := ps.Clone()
		ormtest.AssertNoError(t, op.StateForwards(appLabel, newState))
		se := migrations.NewMigrationSchemaEditor(ctx, env.db, false)
		se.SetRouters(migrateEverythingRouter)
		ormtest.AssertNoError(t, op.DatabaseForwards(ctx, appLabel, se, ps, newState))
		return newState
	}

	countRows := func(t *testing.T, env *migTestEnv, table string) int {
		t.Helper()
		var cnt int
		err := env.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM "+env.db.Operations().QuoteName(table)).Scan(&cnt)
		ormtest.AssertNoError(t, err)
		return cnt
	}

	runSQLTest := func(t *testing.T, env *migTestEnv, appLabel string, shouldRun bool, hints map[string]any, routers ...migrations.DatabaseRouter) {
		t.Helper()
		ps := setupPony(t, env, appLabel)
		tableName := fmt.Sprintf("%s_pony", appLabel)
		qt := env.db.Operations().QuoteName(tableName)
		sql := fmt.Sprintf("INSERT INTO %s (pink, weight) VALUES (1, 3.55);\nINSERT INTO %s (pink, weight) VALUES (3, 5.0);", qt, qt)
		op := &migrations.RunSQL{SQL: sql, Hints: hints}
		newState := ps.Clone()
		ormtest.AssertNoError(t, op.StateForwards(appLabel, newState))
		if !newState.Equal(ps) {
			t.Fatal("expected state untouched by RunSQL")
		}
		if got := countRows(t, env, tableName); got != 0 {
			t.Fatalf("expected 0 initial rows, got %d", got)
		}
		se := migrations.NewMigrationSchemaEditor(ctx, env.db, false)
		se.SetRouters(routers...)
		ormtest.AssertNoError(t, op.DatabaseForwards(ctx, appLabel, se, ps, newState))
		want := 0
		if shouldRun {
			want = 2
		}
		if got := countRows(t, env, tableName); got != want {
			t.Fatalf("row count = %d, want %d", got, want)
		}
	}

	runGoTest := func(t *testing.T, env *migTestEnv, appLabel string, shouldRun bool, hints map[string]any, routers ...migrations.DatabaseRouter) {
		t.Helper()
		ps := setupPony(t, env, appLabel)
		tableName := fmt.Sprintf("%s_pony", appLabel)
		qt := env.db.Operations().QuoteName(tableName)
		op := &migrations.RunGo{
			Code: func(apps *migrations.StateApps, se backend.SchemaEditor) error {
				if _, err := apps.GetModel(appLabel, "Pony"); err != nil {
					return err
				}
				if _, err := apps.DB().ExecContext(apps.Context(), fmt.Sprintf("INSERT INTO %s (pink, weight) VALUES (1, 3.55)", qt)); err != nil {
					return err
				}
				_, err := apps.DB().ExecContext(apps.Context(), fmt.Sprintf("INSERT INTO %s (pink, weight) VALUES (3, 5.0)", qt))
				return err
			},
			Hints: hints,
		}
		newState := ps.Clone()
		ormtest.AssertNoError(t, op.StateForwards(appLabel, newState))
		if !newState.Equal(ps) {
			t.Fatal("expected state untouched by RunGo")
		}
		if got := countRows(t, env, tableName); got != 0 {
			t.Fatalf("expected 0 initial rows, got %d", got)
		}
		se := migrations.NewMigrationSchemaEditor(ctx, env.db, false)
		se.SetRouters(routers...)
		ormtest.AssertNoError(t, op.DatabaseForwards(ctx, appLabel, se, ps, newState))
		want := 0
		if shouldRun {
			want = 2
		}
		if got := countRows(t, env, tableName); got != want {
			t.Fatalf("row count = %d, want %d", got, want)
		}
	}

	run := func(name string, fn func(t *testing.T, env *migTestEnv)) {
		t.Run("MultiDBOperationTests/"+name, func(t *testing.T) {
			env := openMigTestDB(t)
			fn(t, env)
		})
	}

	run("test_create_model", func(t *testing.T, env *migTestEnv) {
		runCreateModel(t, env, "test_mltdb_crmo", true, agnosticRouter)
	})
	run("test_create_model2", func(t *testing.T, env *migTestEnv) {
		runCreateModel(t, env, "test_mltdb_crmo2", false, migrateNothingRouter)
	})
	run("test_create_model3", func(t *testing.T, env *migTestEnv) {
		runCreateModel(t, env, "test_mltdb_crmo3", true, migrateEverythingRouter)
	})
	run("test_create_model4", func(t *testing.T, env *migTestEnv) {
		runCreateModel(t, env, "test_mltdb_crmo4", true, agnosticRouter, agnosticRouter)
		runCreateModel(t, env, "test_mltdb_crmo4", false, migrateNothingRouter, migrateEverythingRouter)
		runCreateModel(t, env, "test_mltdb_crmo4", true, migrateEverythingRouter, migrateNothingRouter)
	})
	run("test_run_sql_migrate_nothing_router", func(t *testing.T, env *migTestEnv) {
		runSQLTest(t, env, "test_mltdb_runsql", false, nil, migrateNothingRouter)
	})
	run("test_run_sql_migrate_foo_router_without_hints", func(t *testing.T, env *migTestEnv) {
		runSQLTest(t, env, "test_mltdb_runsql2", false, nil, migrateWhenFooRouter)
	})
	run("test_run_sql_migrate_foo_router_with_hints", func(t *testing.T, env *migTestEnv) {
		runSQLTest(t, env, "test_mltdb_runsql3", true, map[string]any{"foo": true}, migrateWhenFooRouter)
	})
	run("test_run_python_migrate_nothing_router", func(t *testing.T, env *migTestEnv) {
		runGoTest(t, env, "test_mltdb_runpython", false, nil, migrateNothingRouter)
	})
	run("test_run_python_migrate_foo_router_without_hints", func(t *testing.T, env *migTestEnv) {
		runGoTest(t, env, "test_mltdb_runpython2", false, nil, migrateWhenFooRouter)
	})
	run("test_run_python_migrate_foo_router_with_hints", func(t *testing.T, env *migTestEnv) {
		runGoTest(t, env, "test_mltdb_runpython3", true, map[string]any{"foo": true}, migrateWhenFooRouter)
	})
}

func TestDeprecatedFieldsTests(t *testing.T) {
	ctx := context.Background()
	t.Run("Tests/test_migrate", func(t *testing.T) {
		env := openMigTestDB(t)
		m1 := migrations.NewMigration("migrations", "0001_initial", &migrations.CreateModel{
			Name: "IPAddressField",
			Fields: []migrations.FieldState{
				autoPKField("id"),
				{Name: "ip", Attname: "ip", Column: "ip", Type: "IPAddressField", Null: true, Blank: true},
			},
		})
		m2 := migrations.NewMigration("migrations", "0002_remove_ipaddressfield_ip", &migrations.RemoveField{
			ModelName: "ipaddressfield",
			Name:      "ip",
		})
		m2.Dependencies = []migrations.MigrationKey{{App: "migrations", Name: "0001_initial"}}

		exec, err := migrations.NewMigrationExecutor(ctx, env.db, []*migrations.Migration{m1, m2})
		ormtest.AssertNoError(t, err)
		env.assertTableNotExists(t, "migrations_ipaddressfield")
		_, err = exec.Migrate(ctx, nil)
		ormtest.AssertNoError(t, err)
		env.assertTableExists(t, "migrations_ipaddressfield")
		ormtest.AssertNoError(t, exec.BuildGraph(ctx))
		_, err = exec.Migrate(ctx, []migrations.MigrationKey{{App: "migrations", Name: ""}})
		ormtest.AssertNoError(t, err)
		env.assertTableNotExists(t, "migrations_ipaddressfield")
	})
}
