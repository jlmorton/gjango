package migrations_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/db/migrations"
	"github.com/jlmorton/gjango/db/types"
	"github.com/jlmorton/gjango/ormtest"
)

func newCmdEnv(t *testing.T, db *conn.DB, mods map[string]migrations.MigrationModuleSpec, apps ...string) (*migrations.CommandEnv, *bytes.Buffer, *bytes.Buffer) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	if len(apps) == 0 {
		apps = []string{"migrations"}
	}
	env := &migrations.CommandEnv{
		Connections:      map[string]*conn.DB{"default": db},
		InstalledApps:    apps,
		MigrationModules: mods,
		Stdout:           &stdout,
		Stderr:           &stderr,
	}
	return env, &stdout, &stderr
}

func assertCmdErrContains(t *testing.T, err error, substr string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected CommandError containing %q, got nil", substr)
	}
	var ce *migrations.CommandError
	if !errors.As(err, &ce) {
		t.Fatalf("expected *CommandError, got %T: %v", err, err)
	}
	if !strings.Contains(ce.Message, substr) {
		t.Fatalf("CommandError %q does not contain %q", ce.Message, substr)
	}
}

func assertCmdExit(t *testing.T, err error, code int) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected CommandExitError(%d), got nil", code)
	}
	var ee *migrations.CommandExitError
	if !errors.As(err, &ee) {
		t.Fatalf("expected *CommandExitError, got %T: %v", err, err)
	}
	if ee.Code != code {
		t.Fatalf("expected exit code %d, got %d (%v)", code, ee.Code, err)
	}
}

func assertSubstr(t *testing.T, haystack, needle string) {
	t.Helper()
	if !strings.Contains(haystack, needle) {
		t.Fatalf("expected output to contain %q\ngot:\n%s", needle, haystack)
	}
}

func assertNotSubstr(t *testing.T, haystack, needle string) {
	t.Helper()
	if strings.Contains(haystack, needle) {
		t.Fatalf("did not expect output to contain %q\ngot:\n%s", needle, haystack)
	}
}

func assertEqStr(t *testing.T, got, want string) {
	t.Helper()
	if got != want {
		t.Fatalf("string mismatch:\ngot:\n%q\nwant:\n%q", got, want)
	}
}

func TestMigrateTests(t *testing.T) {
	ctx := context.Background()

	t.Run("MigrateTests/test_migrate", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		cmdEnv, stdout, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Migrations: fixtureTestMigrations("migrations")},
		})

		dbEnv.assertTableNotExists(t, "migrations_author")
		dbEnv.assertTableNotExists(t, "migrations_tribble")
		dbEnv.assertTableNotExists(t, "migrations_book")

		ormtest.AssertNoError(t, cmdEnv.Migrate(ctx, migrations.MigrateOptions{
			AppLabel: "migrations", MigrationName: "0001", Verbosity: cmdIntPtr(2), NoColor: true,
		}))
		out := stdout.String()
		assertSubstr(t, out, "Target specific migration: 0001_initial, from migrations")
		assertSubstr(t, out, "Applying migrations.0001_initial... OK")
		assertSubstr(t, out, "Running pre-migrate handlers for application migrations")
		assertSubstr(t, out, "Running post-migrate handlers for application migrations")

		dbEnv.assertTableExists(t, "migrations_author")
		dbEnv.assertTableExists(t, "migrations_tribble")
		dbEnv.assertTableNotExists(t, "migrations_book")

		ormtest.AssertNoError(t, cmdEnv.Migrate(ctx, migrations.MigrateOptions{Verbosity: cmdIntPtr(0)}))
		dbEnv.assertTableExists(t, "migrations_author")
		dbEnv.assertTableNotExists(t, "migrations_tribble")
		dbEnv.assertTableExists(t, "migrations_book")

		stdout.Reset()
		ormtest.AssertNoError(t, cmdEnv.Migrate(ctx, migrations.MigrateOptions{
			AppLabel: "migrations", MigrationName: "zero", Verbosity: cmdIntPtr(2), NoColor: true,
		}))
		out = stdout.String()
		assertSubstr(t, out, "Unapply all migrations: migrations")
		assertSubstr(t, out, "Unapplying migrations.0002_second... OK")
		assertSubstr(t, out, "Running pre-migrate handlers for application migrations")
		assertSubstr(t, out, "Running post-migrate handlers for application migrations")

		dbEnv.assertTableNotExists(t, "migrations_author")
		dbEnv.assertTableNotExists(t, "migrations_tribble")
		dbEnv.assertTableNotExists(t, "migrations_book")
	})

	t.Run("MigrateTests/test_migrate_with_system_checks", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		m := migrations.NewMigration("migrated_app", "0001_initial")
		cmdEnv, stdout, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"auth":         {},
			"contenttypes": {},
			"migrated_app": {Migrations: []*migrations.Migration{m}},
		}, "auth", "contenttypes", "migrated_app")
		checkCalled := 0
		cmdEnv.CheckFn = func(ctx context.Context, tags []string, databases []string, env *migrations.CommandEnv) ([]migrations.SystemCheckMessage, error) {
			checkCalled++
			return nil, nil
		}
		ormtest.AssertNoError(t, cmdEnv.Migrate(ctx, migrations.MigrateOptions{
			SkipChecks: cmdBoolPtr(false), NoColor: true,
		}))
		assertSubstr(t, stdout.String(), "Apply all migrations: migrated_app")
		if checkCalled != 1 {
			t.Fatalf("expected CheckFn called once, got %d", checkCalled)
		}
	})

	t.Run("MigrateTests/test_migrate_with_custom_system_checks", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		cmdEnv, _, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {},
		})
		cmdEnv.CheckFn = func(ctx context.Context, tags []string, databases []string, env *migrations.CommandEnv) ([]migrations.SystemCheckMessage, error) {
			for _, tag := range tags {
				if tag == "signals" {
					return []migrations.SystemCheckMessage{{Msg: "my error", Level: 40}}, nil
				}
			}
			return nil, nil
		}
		err := cmdEnv.Migrate(ctx, migrations.MigrateOptions{
			SkipChecks: cmdBoolPtr(false), RequiresSystemChecks: []string{"signals"},
		})
		var sce *migrations.SystemCheckError
		if !errors.As(err, &sce) {
			t.Fatalf("expected SystemCheckError, got %v", err)
		}
		ormtest.AssertNoError(t, cmdEnv.Migrate(ctx, migrations.MigrateOptions{
			SkipChecks: cmdBoolPtr(false), RequiresSystemChecks: []string{"security"},
		}))
	})

	t.Run("MigrateTests/test_app_without_migrations", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		cmdEnv, _, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations":          {Migrations: fixtureTestMigrations("migrations")},
			"unmigrated_app_sync": {Disabled: true},
		}, "migrations", "unmigrated_app_sync")
		err := cmdEnv.Migrate(ctx, migrations.MigrateOptions{AppLabel: "unmigrated_app_sync"})
		assertCmdErrContains(t, err, "App 'unmigrated_app_sync' does not have migrations.")
	})

	t.Run("MigrateTests/test_ambiguous_prefix", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		mA := migrations.NewMigration("migrations", "a")
		mAB := migrations.NewMigration("migrations", "ab")
		mAB.Dependencies = []migrations.MigrationKey{{App: "migrations", Name: "a"}}
		cmdEnv, _, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Migrations: []*migrations.Migration{mA, mAB}},
		})
		err := cmdEnv.Migrate(ctx, migrations.MigrateOptions{AppLabel: "migrations", MigrationName: "a"})
		assertCmdErrContains(t, err, "More than one migration matches 'a' in app 'migrations'. Please be more specific.")
	})

	t.Run("MigrateTests/test_unknown_prefix", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		cmdEnv, _, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Migrations: fixtureTestMigrations("migrations")},
		})
		err := cmdEnv.Migrate(ctx, migrations.MigrateOptions{AppLabel: "migrations", MigrationName: "nonexistent"})
		assertCmdErrContains(t, err, "Cannot find a migration matching 'nonexistent' from app 'migrations'.")
	})

	t.Run("MigrateTests/test_migrate_initial_false", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		migs := fixtureTestMigrations("migrations")
		migs[0].Name = "0001_not_initial"
		migs[0].Initial = cmdBoolPtr(false)
		migs[1].Dependencies = []migrations.MigrationKey{{App: "migrations", Name: "0001_not_initial"}}

		cmdEnv, _, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Migrations: migs},
		})
		dbEnv.assertTableNotExists(t, "migrations_author")
		dbEnv.assertTableNotExists(t, "migrations_tribble")

		ormtest.AssertNoError(t, cmdEnv.Migrate(ctx, migrations.MigrateOptions{
			AppLabel: "migrations", MigrationName: "0001", Verbosity: cmdIntPtr(0),
		}))
		ormtest.AssertNoError(t, cmdEnv.Migrate(ctx, migrations.MigrateOptions{
			AppLabel: "migrations", MigrationName: "zero", Fake: true, Verbosity: cmdIntPtr(0),
		}))
		err := cmdEnv.Migrate(ctx, migrations.MigrateOptions{
			AppLabel: "migrations", MigrationName: "0001", FakeInitial: true, Verbosity: cmdIntPtr(0),
		})
		if err == nil || !errors.Is(err, dberr.ErrDatabase) {
			t.Fatalf("expected DatabaseError when initial=False prevents fake-initial, got %v", err)
		}
		ormtest.AssertNoError(t, cmdEnv.Migrate(ctx, migrations.MigrateOptions{
			AppLabel: "migrations", MigrationName: "0001", Fake: true, Verbosity: cmdIntPtr(0),
		}))
		ormtest.AssertNoError(t, cmdEnv.Migrate(ctx, migrations.MigrateOptions{
			AppLabel: "migrations", MigrationName: "zero", Verbosity: cmdIntPtr(0),
		}))
		dbEnv.assertTableNotExists(t, "migrations_author")
		dbEnv.assertTableNotExists(t, "migrations_tribble")
		dbEnv.assertTableNotExists(t, "migrations_book")
	})

	t.Run("MigrateTests/test_migrate_fake_initial", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		otherDB := openSecondTestDB(t, dbEnv.db)
		cmdEnv, stdout, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Migrations: fixtureTestMigrations("migrations")},
		})
		cmdEnv.Connections = map[string]*conn.DB{"default": dbEnv.db, "other": otherDB}
		cmdEnv.Routers = []migrations.DatabaseRouter{testRouter()}

		assertTableNotExistsDB(t, dbEnv.db, "migrations_author")
		assertTableNotExistsDB(t, dbEnv.db, "migrations_tribble")
		assertTableNotExistsDB(t, otherDB, "migrations_author")
		assertTableNotExistsDB(t, otherDB, "migrations_tribble")

		ormtest.AssertNoError(t, cmdEnv.Migrate(ctx, migrations.MigrateOptions{AppLabel: "migrations", MigrationName: "0001", Verbosity: cmdIntPtr(0)}))
		ormtest.AssertNoError(t, cmdEnv.Migrate(ctx, migrations.MigrateOptions{AppLabel: "migrations", MigrationName: "0001", Database: "other", Verbosity: cmdIntPtr(0)}))
		assertTableExistsDB(t, dbEnv.db, "migrations_author")
		assertTableNotExistsDB(t, dbEnv.db, "migrations_tribble")
		assertTableNotExistsDB(t, otherDB, "migrations_author")
		assertTableExistsDB(t, otherDB, "migrations_tribble")

		ormtest.AssertNoError(t, cmdEnv.Migrate(ctx, migrations.MigrateOptions{AppLabel: "migrations", MigrationName: "zero", Fake: true, Verbosity: cmdIntPtr(0)}))
		ormtest.AssertNoError(t, cmdEnv.Migrate(ctx, migrations.MigrateOptions{AppLabel: "migrations", MigrationName: "zero", Fake: true, Database: "other", Verbosity: cmdIntPtr(0)}))
		assertTableExistsDB(t, dbEnv.db, "migrations_author")
		assertTableExistsDB(t, otherDB, "migrations_tribble")

		err := cmdEnv.Migrate(ctx, migrations.MigrateOptions{AppLabel: "migrations", MigrationName: "0001", Verbosity: cmdIntPtr(0)})
		if err == nil || !errors.Is(err, dberr.ErrDatabase) {
			t.Fatalf("expected DatabaseError on existing table, got %v", err)
		}

		stdout.Reset()
		ormtest.AssertNoError(t, cmdEnv.Migrate(ctx, migrations.MigrateOptions{AppLabel: "migrations", MigrationName: "0001", FakeInitial: true, Verbosity: cmdIntPtr(1), NoColor: true}))
		ormtest.AssertNoError(t, cmdEnv.Migrate(ctx, migrations.MigrateOptions{AppLabel: "migrations", MigrationName: "0001", FakeInitial: true, Database: "other", Verbosity: cmdIntPtr(0)}))
		assertSubstr(t, strings.ToLower(stdout.String()), "migrations.0001_initial... faked")

		ormtest.AssertNoError(t, cmdEnv.Migrate(ctx, migrations.MigrateOptions{Verbosity: cmdIntPtr(0)}))
		ormtest.AssertNoError(t, cmdEnv.Migrate(ctx, migrations.MigrateOptions{Database: "other", Verbosity: cmdIntPtr(0)}))
		assertTableExistsDB(t, dbEnv.db, "migrations_author")
		assertTableNotExistsDB(t, dbEnv.db, "migrations_tribble")
		assertTableExistsDB(t, dbEnv.db, "migrations_book")
		assertTableNotExistsDB(t, otherDB, "migrations_author")
		assertTableNotExistsDB(t, otherDB, "migrations_tribble")
		assertTableNotExistsDB(t, otherDB, "migrations_book")

		ormtest.AssertNoError(t, cmdEnv.Migrate(ctx, migrations.MigrateOptions{AppLabel: "migrations", MigrationName: "zero", Fake: true, Verbosity: cmdIntPtr(0)}))
		ormtest.AssertNoError(t, cmdEnv.Migrate(ctx, migrations.MigrateOptions{AppLabel: "migrations", MigrationName: "zero", Fake: true, Database: "other", Verbosity: cmdIntPtr(0)}))

		err = cmdEnv.Migrate(ctx, migrations.MigrateOptions{AppLabel: "migrations", Verbosity: cmdIntPtr(0)})
		if err == nil {
			t.Fatal("expected DatabaseError on re-apply without fake-initial")
		}
		err = cmdEnv.Migrate(ctx, migrations.MigrateOptions{AppLabel: "migrations", FakeInitial: true, Verbosity: cmdIntPtr(0)})
		if err == nil {
			t.Fatal("expected DatabaseError when migrations_tribble does not exist for fake-initial")
		}

		ormtest.AssertNoError(t, cmdEnv.Migrate(ctx, migrations.MigrateOptions{AppLabel: "migrations", Fake: true, Verbosity: cmdIntPtr(0)}))
		ormtest.AssertNoError(t, cmdEnv.Migrate(ctx, migrations.MigrateOptions{AppLabel: "migrations", Fake: true, Database: "other", Verbosity: cmdIntPtr(0)}))

		ormtest.AssertNoError(t, cmdEnv.Migrate(ctx, migrations.MigrateOptions{AppLabel: "migrations", MigrationName: "zero", Verbosity: cmdIntPtr(0)}))
		ormtest.AssertNoError(t, cmdEnv.Migrate(ctx, migrations.MigrateOptions{AppLabel: "migrations", MigrationName: "zero", Database: "other", Verbosity: cmdIntPtr(0)}))
		assertTableNotExistsDB(t, dbEnv.db, "migrations_author")
		assertTableNotExistsDB(t, dbEnv.db, "migrations_tribble")
		assertTableNotExistsDB(t, dbEnv.db, "migrations_book")
	})

	t.Run("MigrateTests/test_migrate_fake_initial_case_insensitive", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		if !dbEnv.db.Backend().Features().IgnoresTableNameCase() {
			t.Skip("backend does not ignore table name case")
		}
		initM := migrations.NewMigration("migrations", "0001_initial",
			&migrations.CreateModel{
				Name: "fakeinitialmodel",
				Fields: []migrations.FieldState{
					cmdAutoPK("id"),
					cmdCharField("field", 20),
					{Name: "field_mixed_case", Attname: "field_mixed_case", Column: "FiEld_MiXeD_CaSe", DBColumnSet: true, Type: "CharField", MaxLength: 20},
					{
						Name: "fake_initial_mode", Attname: "fake_initial_mode", Column: "fake_initial_mode",
						Type: "ManyToManyField",
						Relation: &migrations.RelationState{
							TargetModel: "migrations.fakeinitialmodel",
							DBTable:     "m2m_MiXeD_CaSe",
						},
					},
				},
				Options: migrations.ModelOptions{DBTable: "migrations_MiXeD_CaSe_MoDel"},
			},
		)
		initM.Initial = cmdBoolPtr(true)
		cmdEnv, stdout, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Migrations: []*migrations.Migration{initM}},
		})
		ormtest.AssertNoError(t, cmdEnv.Migrate(ctx, migrations.MigrateOptions{AppLabel: "migrations", MigrationName: "0001", Verbosity: cmdIntPtr(0)}))
		ormtest.AssertNoError(t, cmdEnv.Migrate(ctx, migrations.MigrateOptions{AppLabel: "migrations", MigrationName: "zero", Fake: true, Verbosity: cmdIntPtr(0)}))

		fakeM := migrations.NewMigration("migrations", "0001_initial",
			&migrations.CreateModel{
				Name:    "fakeinitialmodel",
				Fields:  []migrations.FieldState{cmdAutoPK("id"), cmdCharField("field", 20)},
				Options: migrations.ModelOptions{DBTable: "migrations_mIxEd_cAsE_mOdEl"},
			},
			&migrations.AddField{
				ModelName: "fakeinitialmodel", Name: "field_mixed_case",
				Field: migrations.FieldState{Name: "field_mixed_case", Attname: "field_mixed_case", Column: "fIeLd_mIxEd_cAsE", DBColumnSet: true, Type: "CharField", MaxLength: 20},
			},
			&migrations.AddField{
				ModelName: "fakeinitialmodel", Name: "fake_initial_model",
				Field: migrations.FieldState{
					Name: "fake_initial_model", Attname: "fake_initial_model", Column: "fake_initial_model",
					Type:     "ManyToManyField",
					Relation: &migrations.RelationState{TargetModel: "migrations.fakeinitialmodel", DBTable: "m2m_mIxEd_cAsE"},
				},
			},
		)
		fakeM.Initial = cmdBoolPtr(true)
		cmdEnv.MigrationModules["migrations"] = migrations.MigrationModuleSpec{Migrations: []*migrations.Migration{fakeM}}
		stdout.Reset()
		ormtest.AssertNoError(t, cmdEnv.Migrate(ctx, migrations.MigrateOptions{
			AppLabel: "migrations", MigrationName: "0001", FakeInitial: true, Verbosity: cmdIntPtr(1), NoColor: true,
		}))
		assertSubstr(t, strings.ToLower(stdout.String()), "migrations.0001_initial... faked")
	})

	t.Run("MigrateTests/test_migrate_fake_split_initial", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		m1 := migrations.NewMigration("migrations", "0001_initial",
			&migrations.CreateModel{
				Name: "Author",
				Fields: []migrations.FieldState{
					cmdAutoPK("id"),
					cmdCharField("name", 255),
					cmdSlugField("slug", true),
					cmdIntField("age", 0),
					cmdBoolField("silly_field", false),
				},
			},
			&migrations.CreateModel{
				Name: "Tribble",
				Fields: []migrations.FieldState{
					cmdAutoPK("id"),
					cmdBoolField("fluffy", true),
				},
			},
			&migrations.AlterUniqueTogether{
				Name:           "author",
				UniqueTogether: [][]string{{"name", "slug"}},
			},
		)
		m1.Initial = cmdBoolPtr(true)
		m2 := migrations.NewMigration("migrations", "0002_second",
			&migrations.AddField{ModelName: "Author", Name: "rating", Field: cmdIntField("rating", 0)},
			&migrations.CreateModel{
				Name: "Book",
				Fields: []migrations.FieldState{
					cmdAutoPK("id"),
					cmdFKField("author", "migrations.Author", types.SET_NULL, true),
				},
			},
		)
		m2.Dependencies = []migrations.MigrationKey{{App: "migrations", Name: "0001_initial"}}
		m2.Initial = cmdBoolPtr(true)
		cmdEnv, stdout, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Migrations: []*migrations.Migration{m1, m2}},
		})
		ormtest.AssertNoError(t, cmdEnv.Migrate(ctx, migrations.MigrateOptions{AppLabel: "migrations", MigrationName: "0002", Verbosity: cmdIntPtr(0)}))
		ormtest.AssertNoError(t, cmdEnv.Migrate(ctx, migrations.MigrateOptions{AppLabel: "migrations", MigrationName: "zero", Fake: true, Verbosity: cmdIntPtr(0)}))

		ormtest.AssertNoError(t, cmdEnv.Migrate(ctx, migrations.MigrateOptions{
			AppLabel: "migrations", MigrationName: "0002", FakeInitial: true, Verbosity: cmdIntPtr(1), NoColor: true,
		}))
		out := strings.ToLower(stdout.String())
		assertSubstr(t, out, "migrations.0001_initial... faked")
		assertSubstr(t, out, "migrations.0002_second... faked")

		ormtest.AssertNoError(t, cmdEnv.Migrate(ctx, migrations.MigrateOptions{AppLabel: "migrations", Fake: true, Verbosity: cmdIntPtr(0)}))
		ormtest.AssertNoError(t, cmdEnv.Migrate(ctx, migrations.MigrateOptions{AppLabel: "migrations", MigrationName: "zero", Verbosity: cmdIntPtr(0)}))
	})

	t.Run("MigrateTests/test_migrate_conflict_exit", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		cmdEnv, _, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Migrations: fixtureTestMigrationsConflict("migrations")},
		})
		err := cmdEnv.Migrate(ctx, migrations.MigrateOptions{AppLabel: "migrations"})
		assertCmdErrContains(t, err,
			"Conflicting migrations detected; multiple leaf nodes in the migration graph: (0002_conflicting_second, 0002_second in migrations).\n"+
				"To fix them run 'python manage.py makemigrations --merge'",
		)
	})

	t.Run("MigrateTests/test_migrate_check", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		cmdEnv, _, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Migrations: fixtureTestMigrations("migrations")},
		})
		err := cmdEnv.Migrate(ctx, migrations.MigrateOptions{
			AppLabel: "migrations", MigrationName: "0001", CheckUnapplied: true,
		})
		assertCmdExit(t, err, 1)
		dbEnv.assertTableNotExists(t, "migrations_author")
		dbEnv.assertTableNotExists(t, "migrations_tribble")
		dbEnv.assertTableNotExists(t, "migrations_book")
	})

	t.Run("MigrateTests/test_migrate_check_migrated_app", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		m := migrations.NewMigration("migrated_app", "0001_initial",
			&migrations.CreateModel{Name: "Author", Fields: []migrations.FieldState{cmdAutoPK("id"), cmdCharField("name", 255)}},
		)
		cmdEnv, stdout, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrated_app": {Migrations: []*migrations.Migration{m}},
		}, "migrated_app")

		ormtest.AssertNoError(t, cmdEnv.Migrate(ctx, migrations.MigrateOptions{AppLabel: "migrated_app", Verbosity: cmdIntPtr(0)}))
		ormtest.AssertNoError(t, cmdEnv.Migrate(ctx, migrations.MigrateOptions{AppLabel: "migrated_app", CheckUnapplied: true}))
		assertEqStr(t, stdout.String(), "")
		ormtest.AssertNoError(t, cmdEnv.Migrate(ctx, migrations.MigrateOptions{AppLabel: "migrated_app", MigrationName: "zero", Verbosity: cmdIntPtr(0)}))
	})

	t.Run("MigrateTests/test_migrate_check_plan", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		cmdEnv, stdout, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Migrations: fixtureTestMigrationsPlan()},
		})
		err := cmdEnv.Migrate(ctx, migrations.MigrateOptions{
			AppLabel: "migrations", MigrationName: "0001", CheckUnapplied: true, Plan: true, NoColor: true,
		})
		assertCmdExit(t, err, 1)
		assertEqStr(t, stdout.String(),
			"Planned operations:\n"+
				"migrations.0001_initial\n"+
				"    Create model Salamander\n"+
				"    Raw Go operation -> Grow salamander tail.\n",
		)
	})

	t.Run("MigrateTests/test_showmigrations_list", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		cmdEnv, stdout, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Migrations: fixtureTestMigrations("migrations")},
		})
		cmdEnv.SupportsColor = true
		ormtest.AssertNoError(t, cmdEnv.ShowMigrations(ctx, migrations.ShowMigrationsOptions{
			Format: "list", Verbosity: cmdIntPtr(0), NoColor: false,
		}))
		assertEqStr(t, strings.ToLower(stdout.String()), "\x1b[1mmigrations\n\x1b[0m [ ] 0001_initial\n [ ] 0002_second\n")

		ormtest.AssertNoError(t, cmdEnv.Migrate(ctx, migrations.MigrateOptions{AppLabel: "migrations", MigrationName: "0001", Verbosity: cmdIntPtr(0)}))

		stdout.Reset()
		ormtest.AssertNoError(t, cmdEnv.ShowMigrations(ctx, migrations.ShowMigrationsOptions{
			AppLabels: []string{"migrations"}, Format: "list", Verbosity: cmdIntPtr(0), NoColor: true,
		}))
		assertEqStr(t, strings.ToLower(stdout.String()), "migrations\n [x] 0001_initial\n [ ] 0002_second\n")

		stdout.Reset()
		ormtest.AssertNoError(t, cmdEnv.ShowMigrations(ctx, migrations.ShowMigrationsOptions{
			AppLabels: []string{"migrations"}, Format: "list", Verbosity: cmdIntPtr(2), NoColor: true,
		}))
		applied, err := migrations.NewMigrationRecorder(dbEnv.db).AppliedMigrations(ctx)
		ormtest.AssertNoError(t, err)
		rec := applied[migrations.MigrationKey{App: "migrations", Name: "0001_initial"}]
		want := fmt.Sprintf("migrations\n [x] 0001_initial (applied at %s)\n [ ] 0002_second\n", rec.Applied.Format("2006-01-02 15:04:05"))
		assertEqStr(t, strings.ToLower(stdout.String()), want)

		ormtest.AssertNoError(t, cmdEnv.Migrate(ctx, migrations.MigrateOptions{AppLabel: "migrations", MigrationName: "zero", Verbosity: cmdIntPtr(0)}))
	})

	t.Run("MigrateTests/test_showmigrations_list_squashed", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		cmdEnv, stdout, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Migrations: fixtureTestMigrationsSquashed("migrations")},
		})
		ormtest.AssertNoError(t, cmdEnv.ShowMigrations(ctx, migrations.ShowMigrationsOptions{
			Format: "list", Verbosity: cmdIntPtr(2), NoColor: true,
		}))
		assertEqStr(t, strings.ToLower(stdout.String()), "migrations\n [ ] 0001_squashed_0002 (2 squashed migrations)\n")

		stdout.Reset()
		ormtest.AssertNoError(t, cmdEnv.Migrate(ctx, migrations.MigrateOptions{
			AppLabel: "migrations", MigrationName: "0001_squashed_0002", Verbosity: cmdIntPtr(2), NoColor: true,
		}))
		low := strings.ToLower(stdout.String())
		assertSubstr(t, low, "target specific migration: 0001_squashed_0002, from migrations")
		assertSubstr(t, low, "running pre-migrate handlers for application migrations")
		assertSubstr(t, low, "applying migrations.0001_squashed_0002... ok (")

		stdout.Reset()
		ormtest.AssertNoError(t, cmdEnv.ShowMigrations(ctx, migrations.ShowMigrationsOptions{
			Format: "list", Verbosity: cmdIntPtr(2), NoColor: true,
		}))
		assertEqStr(t, strings.ToLower(stdout.String()), "migrations\n [x] 0001_squashed_0002 (2 squashed migrations)\n")
		ormtest.AssertNoError(t, cmdEnv.Migrate(ctx, migrations.MigrateOptions{AppLabel: "migrations", MigrationName: "zero", Verbosity: cmdIntPtr(0)}))
	})

	t.Run("MigrateTests/test_showmigrations_plan", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		m1 := migrations.NewMigration("migrations", "0001_initial", &migrations.CreateModel{Name: "Salamander", Fields: []migrations.FieldState{cmdAutoPK("id")}})
		m2 := migrations.NewMigration("migrations", "0002_second", &migrations.CreateModel{Name: "Book", Fields: []migrations.FieldState{cmdAutoPK("id")}})
		m2.Dependencies = []migrations.MigrationKey{{App: "migrations", Name: "0001_initial"}}
		m3 := migrations.NewMigration("migrations", "0003_third", &migrations.CreateModel{Name: "Author", Fields: []migrations.FieldState{cmdAutoPK("id")}})
		m3.Dependencies = []migrations.MigrationKey{{App: "migrations", Name: "0001_initial"}}
		m3.RunBefore = []migrations.MigrationKey{{App: "migrations", Name: "0002_second"}}

		cmdEnv, stdout, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Migrations: []*migrations.Migration{m1, m2, m3}},
		})
		ormtest.AssertNoError(t, cmdEnv.ShowMigrations(ctx, migrations.ShowMigrationsOptions{Format: "plan"}))
		assertEqStr(t, strings.ToLower(stdout.String()), "[ ]  migrations.0001_initial\n[ ]  migrations.0003_third\n[ ]  migrations.0002_second\n")

		stdout.Reset()
		ormtest.AssertNoError(t, cmdEnv.ShowMigrations(ctx, migrations.ShowMigrationsOptions{Format: "plan", Verbosity: cmdIntPtr(2)}))
		assertEqStr(t, strings.ToLower(stdout.String()),
			"[ ]  migrations.0001_initial\n"+
				"[ ]  migrations.0003_third ... (migrations.0001_initial)\n"+
				"[ ]  migrations.0002_second ... (migrations.0001_initial, migrations.0003_third)\n",
		)

		ormtest.AssertNoError(t, cmdEnv.Migrate(ctx, migrations.MigrateOptions{AppLabel: "migrations", MigrationName: "0003", Verbosity: cmdIntPtr(0)}))
		stdout.Reset()
		ormtest.AssertNoError(t, cmdEnv.ShowMigrations(ctx, migrations.ShowMigrationsOptions{Format: "plan"}))
		assertEqStr(t, strings.ToLower(stdout.String()), "[x]  migrations.0001_initial\n[x]  migrations.0003_third\n[ ]  migrations.0002_second\n")

		stdout.Reset()
		ormtest.AssertNoError(t, cmdEnv.ShowMigrations(ctx, migrations.ShowMigrationsOptions{Format: "plan", Verbosity: cmdIntPtr(2)}))
		assertEqStr(t, strings.ToLower(stdout.String()),
			"[x]  migrations.0001_initial\n"+
				"[x]  migrations.0003_third ... (migrations.0001_initial)\n"+
				"[ ]  migrations.0002_second ... (migrations.0001_initial, migrations.0003_third)\n",
		)
		ormtest.AssertNoError(t, cmdEnv.Migrate(ctx, migrations.MigrateOptions{AppLabel: "migrations", MigrationName: "zero", Verbosity: cmdIntPtr(0)}))
	})

	t.Run("MigrateTests/test_migrate_plan", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		cmdEnv, stdout, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Migrations: fixtureTestMigrationsPlan()},
		})
		ormtest.AssertNoError(t, cmdEnv.Migrate(ctx, migrations.MigrateOptions{
			AppLabel: "migrations", MigrationName: "0003", Plan: true, NoColor: true,
		}))
		assertEqStr(t, stdout.String(),
			"Planned operations:\n"+
				"migrations.0001_initial\n"+
				"    Create model Salamander\n"+
				"    Raw Go operation -> Grow salamander tail.\n"+
				"migrations.0002_second\n"+
				"    Create model Book\n"+
				"    Raw SQL operation -> ['SELECT * FROM migrations_book']\n"+
				"migrations.0003_third\n"+
				"    Create model Author\n"+
				"    Raw SQL operation -> ['SELECT * FROM migrations_author']\n",
		)

		ormtest.AssertNoError(t, cmdEnv.Migrate(ctx, migrations.MigrateOptions{AppLabel: "migrations", MigrationName: "0003", Verbosity: cmdIntPtr(0)}))
		stdout.Reset()
		ormtest.AssertNoError(t, cmdEnv.Migrate(ctx, migrations.MigrateOptions{AppLabel: "migrations", MigrationName: "0003", Plan: true, NoColor: true}))
		assertEqStr(t, stdout.String(), "Planned operations:\n  No planned migration operations.\n")

		stdout.Reset()
		ormtest.AssertNoError(t, cmdEnv.Migrate(ctx, migrations.MigrateOptions{AppLabel: "migrations", MigrationName: "0001", Plan: true, NoColor: true}))
		assertEqStr(t, stdout.String(),
			"Planned operations:\n"+
				"migrations.0003_third\n"+
				"    Undo Create model Author\n"+
				"    Raw SQL operation -> ['SELECT * FROM migrations_book']\n"+
				"migrations.0002_second\n"+
				"    Undo Create model Book\n"+
				"    Raw SQL operation -> ['SELECT * FROM migrations_salamand…\n",
		)

		stdout.Reset()
		ormtest.AssertNoError(t, cmdEnv.Migrate(ctx, migrations.MigrateOptions{AppLabel: "migrations", MigrationName: "0004", Plan: true, NoColor: true}))
		assertEqStr(t, stdout.String(),
			"Planned operations:\n"+
				"migrations.0004_fourth\n"+
				"    Raw SQL operation -> SELECT * FROM migrations_author WHE…\n",
		)

		ormtest.AssertNoError(t, cmdEnv.Migrate(ctx, migrations.MigrateOptions{AppLabel: "migrations", MigrationName: "0004", Verbosity: cmdIntPtr(0)}))
		stdout.Reset()
		ormtest.AssertNoError(t, cmdEnv.Migrate(ctx, migrations.MigrateOptions{AppLabel: "migrations", MigrationName: "0003", Plan: true, NoColor: true}))
		assertEqStr(t, stdout.String(),
			"Planned operations:\n"+
				"migrations.0004_fourth\n"+
				"    Raw SQL operation -> IRREVERSIBLE\n",
		)

		stdout.Reset()
		ormtest.AssertNoError(t, cmdEnv.Migrate(ctx, migrations.MigrateOptions{AppLabel: "migrations", MigrationName: "0005", Plan: true, NoColor: true}))
		assertEqStr(t, stdout.String(),
			"Planned operations:\n"+
				"migrations.0005_fifth\n"+
				"    Raw Go operation\n"+
				"    Raw Go operation\n"+
				"    Raw Go operation -> Feed salamander.\n",
		)

		ormtest.AssertNoError(t, cmdEnv.Migrate(ctx, migrations.MigrateOptions{AppLabel: "migrations", MigrationName: "0005", Verbosity: cmdIntPtr(0)}))
		stdout.Reset()
		ormtest.AssertNoError(t, cmdEnv.Migrate(ctx, migrations.MigrateOptions{AppLabel: "migrations", MigrationName: "0004", Plan: true, NoColor: true}))
		assertEqStr(t, stdout.String(),
			"Planned operations:\n"+
				"migrations.0005_fifth\n"+
				"    Raw Go operation -> IRREVERSIBLE\n"+
				"    Raw Go operation -> IRREVERSIBLE\n"+
				"    Raw Go operation\n",
		)

		ormtest.AssertNoError(t, cmdEnv.Migrate(ctx, migrations.MigrateOptions{AppLabel: "migrations", MigrationName: "0003", Fake: true, Verbosity: cmdIntPtr(0)}))
		ormtest.AssertNoError(t, cmdEnv.Migrate(ctx, migrations.MigrateOptions{AppLabel: "migrations", MigrationName: "zero", Verbosity: cmdIntPtr(0)}))
	})

	t.Run("MigrateTests/test_showmigrations_no_migrations", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		cmdEnv, stdout, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {},
		})
		ormtest.AssertNoError(t, cmdEnv.ShowMigrations(ctx, migrations.ShowMigrationsOptions{NoColor: true}))
		assertEqStr(t, strings.ToLower(stdout.String()), "migrations\n (no migrations)\n")
	})

	t.Run("MigrateTests/test_showmigrations_unmigrated_app", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		cmdEnv, stdout, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"unmigrated_app": {Disabled: true},
		}, "unmigrated_app")
		ormtest.AssertNoError(t, cmdEnv.ShowMigrations(ctx, migrations.ShowMigrationsOptions{
			AppLabels: []string{"unmigrated_app"}, NoColor: true,
		}))
		assertEqStr(t, strings.ToLower(stdout.String()), "unmigrated_app\n (no migrations)\n")
	})

	t.Run("MigrateTests/test_showmigrations_plan_no_migrations", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		cmdEnv, stdout, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {},
		})
		ormtest.AssertNoError(t, cmdEnv.ShowMigrations(ctx, migrations.ShowMigrationsOptions{Format: "plan", NoColor: true}))
		assertEqStr(t, strings.ToLower(stdout.String()), "(no migrations)\n")

		stdout.Reset()
		ormtest.AssertNoError(t, cmdEnv.ShowMigrations(ctx, migrations.ShowMigrationsOptions{Format: "plan", Verbosity: cmdIntPtr(2), NoColor: true}))
		assertEqStr(t, strings.ToLower(stdout.String()), "(no migrations)\n")
	})

	t.Run("MigrateTests/test_showmigrations_plan_squashed", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		noop := func(app, name string, deps ...migrations.MigrationKey) *migrations.Migration {
			m := migrations.NewMigration(app, name, &migrations.RunGo{Code: migrations.RunGoNoop})
			m.Dependencies = deps
			return m
		}
		m1 := noop("migrations", "1_auto")
		m2 := noop("migrations", "2_auto", migrations.MigrationKey{App: "migrations", Name: "1_auto"})
		m3 := noop("migrations", "3_auto", migrations.MigrationKey{App: "migrations", Name: "2_auto"})
		m4 := noop("migrations", "4_auto", migrations.MigrationKey{App: "migrations", Name: "3_auto"})
		m5 := noop("migrations", "5_auto", migrations.MigrationKey{App: "migrations", Name: "4_auto"})
		m3sq5 := noop("migrations", "3_squashed_5", migrations.MigrationKey{App: "migrations", Name: "2_auto"})
		m3sq5.Replaces = []migrations.MigrationKey{
			{App: "migrations", Name: "3_auto"},
			{App: "migrations", Name: "4_auto"},
			{App: "migrations", Name: "5_auto"},
		}
		m6 := noop("migrations", "6_auto", migrations.MigrationKey{App: "migrations", Name: "5_auto"})
		m7 := noop("migrations", "7_auto", migrations.MigrationKey{App: "migrations", Name: "6_auto"})

		cmdEnv, stdout, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Migrations: []*migrations.Migration{m1, m2, m3, m4, m5, m3sq5, m6, m7}},
		})
		ormtest.AssertNoError(t, cmdEnv.ShowMigrations(ctx, migrations.ShowMigrationsOptions{Format: "plan"}))
		assertEqStr(t, strings.ToLower(stdout.String()),
			"[ ]  migrations.1_auto\n[ ]  migrations.2_auto\n[ ]  migrations.3_squashed_5\n[ ]  migrations.6_auto\n[ ]  migrations.7_auto\n",
		)

		stdout.Reset()
		ormtest.AssertNoError(t, cmdEnv.ShowMigrations(ctx, migrations.ShowMigrationsOptions{Format: "plan", Verbosity: cmdIntPtr(2)}))
		assertEqStr(t, strings.ToLower(stdout.String()),
			"[ ]  migrations.1_auto\n"+
				"[ ]  migrations.2_auto ... (migrations.1_auto)\n"+
				"[ ]  migrations.3_squashed_5 ... (migrations.2_auto)\n"+
				"[ ]  migrations.6_auto ... (migrations.3_squashed_5)\n"+
				"[ ]  migrations.7_auto ... (migrations.6_auto)\n",
		)

		ormtest.AssertNoError(t, cmdEnv.Migrate(ctx, migrations.MigrateOptions{AppLabel: "migrations", MigrationName: "3_squashed_5", Verbosity: cmdIntPtr(0)}))
		stdout.Reset()
		ormtest.AssertNoError(t, cmdEnv.ShowMigrations(ctx, migrations.ShowMigrationsOptions{Format: "plan"}))
		assertEqStr(t, strings.ToLower(stdout.String()),
			"[x]  migrations.1_auto\n[x]  migrations.2_auto\n[x]  migrations.3_squashed_5\n[ ]  migrations.6_auto\n[ ]  migrations.7_auto\n",
		)
		stdout.Reset()
		ormtest.AssertNoError(t, cmdEnv.ShowMigrations(ctx, migrations.ShowMigrationsOptions{Format: "plan", Verbosity: cmdIntPtr(2)}))
		assertEqStr(t, strings.ToLower(stdout.String()),
			"[x]  migrations.1_auto\n"+
				"[x]  migrations.2_auto ... (migrations.1_auto)\n"+
				"[x]  migrations.3_squashed_5 ... (migrations.2_auto)\n"+
				"[ ]  migrations.6_auto ... (migrations.3_squashed_5)\n"+
				"[ ]  migrations.7_auto ... (migrations.6_auto)\n",
		)
	})

	setupAlterFKAndMutateB := func(t *testing.T, db *conn.DB) (*migrations.CommandEnv, *bytes.Buffer) {
		msb1 := migrations.NewMigration("mutate_state_b", "0001_initial", &migrations.SeparateDatabaseAndState{
			StateOperations: []migrations.Operation{&migrations.CreateModel{Name: "B", Fields: []migrations.FieldState{cmdAutoPK("id")}}},
		})
		msb2 := migrations.NewMigration("mutate_state_b", "0002_add_field", &migrations.SeparateDatabaseAndState{
			StateOperations: []migrations.Operation{&migrations.AddField{ModelName: "B", Name: "added", Field: migrations.FieldState{Name: "added", Attname: "added", Column: "added", Type: "TextField"}}},
		})
		msb2.Dependencies = []migrations.MigrationKey{{App: "mutate_state_b", Name: "0001_initial"}}

		auth1 := migrations.NewMigration("author_app", "0001_initial", &migrations.CreateModel{
			Name: "Author", Fields: []migrations.FieldState{cmdAutoPK("id"), cmdCharField("name", 50)},
		})
		book1 := migrations.NewMigration("book_app", "0001_initial", &migrations.CreateModel{
			Name: "Book", Fields: []migrations.FieldState{cmdAutoPK("id"), cmdCharField("title", 50), cmdFKField("author", "author_app.Author", types.CASCADE, false)},
		})
		book1.Dependencies = []migrations.MigrationKey{{App: "author_app", Name: "0001_initial"}}
		auth2 := migrations.NewMigration("author_app", "0002_alter_id", &migrations.AlterField{
			ModelName: "author", Name: "id", Field: cmdCharField("id", 10, func(f *migrations.FieldState) { f.PrimaryKey = true }),
		})
		auth2.Dependencies = []migrations.MigrationKey{
			{App: "author_app", Name: "0001_initial"},
			{App: "book_app", Name: "0001_initial"},
		}
		env, stdout, _ := newCmdEnv(t, db, map[string]migrations.MigrationModuleSpec{
			"mutate_state_b": {Migrations: []*migrations.Migration{msb1, msb2}},
			"author_app":     {Migrations: []*migrations.Migration{auth1, auth2}},
			"book_app":       {Migrations: []*migrations.Migration{book1}},
		}, "mutate_state_b", "author_app", "book_app")
		return env, stdout
	}

	t.Run("MigrateTests/test_showmigrations_plan_single_app_label", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		cmdEnv, stdout := setupAlterFKAndMutateB(t, dbEnv.db)

		ormtest.AssertNoError(t, cmdEnv.ShowMigrations(ctx, migrations.ShowMigrationsOptions{
			AppLabels: []string{"mutate_state_b"}, Format: "plan",
		}))
		assertEqStr(t, stdout.String(), "[ ]  mutate_state_b.0001_initial\n[ ]  mutate_state_b.0002_add_field\n")

		stdout.Reset()
		ormtest.AssertNoError(t, cmdEnv.ShowMigrations(ctx, migrations.ShowMigrationsOptions{
			AppLabels: []string{"author_app"}, Format: "plan",
		}))
		assertEqStr(t, stdout.String(), "[ ]  author_app.0001_initial\n[ ]  book_app.0001_initial\n[ ]  author_app.0002_alter_id\n")

		ormtest.AssertNoError(t, cmdEnv.Migrate(ctx, migrations.MigrateOptions{AppLabel: "author_app", MigrationName: "0001", Verbosity: cmdIntPtr(0)}))
		stdout.Reset()
		ormtest.AssertNoError(t, cmdEnv.ShowMigrations(ctx, migrations.ShowMigrationsOptions{
			AppLabels: []string{"author_app"}, Format: "plan",
		}))
		assertEqStr(t, stdout.String(), "[X]  author_app.0001_initial\n[ ]  book_app.0001_initial\n[ ]  author_app.0002_alter_id\n")

		ormtest.AssertNoError(t, cmdEnv.Migrate(ctx, migrations.MigrateOptions{AppLabel: "author_app", MigrationName: "zero", Verbosity: cmdIntPtr(0)}))
	})

	t.Run("MigrateTests/test_showmigrations_plan_multiple_app_labels", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		cmdEnv, stdout := setupAlterFKAndMutateB(t, dbEnv.db)

		ormtest.AssertNoError(t, cmdEnv.ShowMigrations(ctx, migrations.ShowMigrationsOptions{
			AppLabels: []string{"mutate_state_b", "author_app"}, Format: "plan",
		}))
		want := "[ ]  author_app.0001_initial\n[ ]  book_app.0001_initial\n[ ]  author_app.0002_alter_id\n[ ]  mutate_state_b.0001_initial\n[ ]  mutate_state_b.0002_add_field\n"
		assertEqStr(t, stdout.String(), want)

		stdout.Reset()
		ormtest.AssertNoError(t, cmdEnv.ShowMigrations(ctx, migrations.ShowMigrationsOptions{
			AppLabels: []string{"author_app", "mutate_state_b"}, Format: "plan",
		}))
		assertEqStr(t, stdout.String(), want)
	})

	t.Run("MigrateTests/test_showmigrations_plan_app_label_no_migrations", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		cmdEnv, stdout, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"unmigrated_app": {Disabled: true},
		}, "unmigrated_app")
		ormtest.AssertNoError(t, cmdEnv.ShowMigrations(ctx, migrations.ShowMigrationsOptions{
			AppLabels: []string{"unmigrated_app"}, Format: "plan", NoColor: true,
		}))
		assertEqStr(t, stdout.String(), "(no migrations)\n")
	})

	t.Run("MigrateTests/test_sqlmigrate_forwards", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		cmdEnv, stdout, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Migrations: fixtureTestMigrations("migrations")},
		})
		_, err := cmdEnv.SQLMigrate(ctx, migrations.SQLMigrateOptions{AppLabel: "migrations", MigrationName: "0001", NoColor: true})
		ormtest.AssertNoError(t, err)
		lines := strings.Split(strings.TrimSuffix(stdout.String(), "\n"), "\n")
		if dbEnv.db.Features().CanRollbackDDL() {
			if lines[0] != "BEGIN;" || lines[len(lines)-1] != "COMMIT;" {
				t.Fatalf("expected BEGIN;/COMMIT; transaction wrappers, got %v .. %v", lines[0], lines[len(lines)-1])
			}
			lines = lines[1 : len(lines)-1]
		}
		if !reflect.DeepEqual(lines[:3], []string{"--", "-- Create model Author", "--"}) {
			t.Fatalf("unexpected header: %v", lines[:3])
		}
		qAuthor := strings.ToLower(dbEnv.db.Operations().QuoteName("migrations_author"))
		assertSubstr(t, strings.ToLower(lines[3]), "create table "+qAuthor)
		outAll := strings.Join(lines, "\n")
		assertSubstr(t, outAll, "-- Create model Tribble")
		assertSubstr(t, outAll, "-- Add field bool to tribble")
		assertSubstr(t, outAll, "-- Alter unique_together for author (1 constraint(s))")
	})

	t.Run("MigrateTests/test_sqlmigrate_backwards", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		cmdEnv, stdout, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Migrations: fixtureTestMigrations("migrations")},
		})
		ormtest.AssertNoError(t, cmdEnv.Migrate(ctx, migrations.MigrateOptions{AppLabel: "migrations", Verbosity: cmdIntPtr(0)}))

		_, err := cmdEnv.SQLMigrate(ctx, migrations.SQLMigrateOptions{AppLabel: "migrations", MigrationName: "0001", Backwards: true, NoColor: true})
		ormtest.AssertNoError(t, err)
		lines := strings.Split(strings.TrimSuffix(stdout.String(), "\n"), "\n")
		if dbEnv.db.Features().CanRollbackDDL() {
			if lines[0] != "BEGIN;" || lines[len(lines)-1] != "COMMIT;" {
				t.Fatalf("expected BEGIN;/COMMIT; wrappers, got %v", lines)
			}
			lines = lines[1 : len(lines)-1]
		}
		if !reflect.DeepEqual(lines[:3], []string{"--", "-- Alter unique_together for author (1 constraint(s))", "--"}) {
			t.Fatalf("expected Alter unique_together first in backwards SQL, got %v", lines[:3])
		}
		outAll := strings.ToLower(strings.Join(lines, "\n"))
		assertSubstr(t, outAll, "-- add field bool to tribble")
		assertSubstr(t, outAll, "drop table "+strings.ToLower(dbEnv.db.Operations().QuoteName("migrations_tribble")))
		assertSubstr(t, outAll, "drop table "+strings.ToLower(dbEnv.db.Operations().QuoteName("migrations_author")))
		ormtest.AssertNoError(t, cmdEnv.Migrate(ctx, migrations.MigrateOptions{AppLabel: "migrations", MigrationName: "zero", Verbosity: cmdIntPtr(0)}))
	})

	t.Run("MigrateTests/test_sqlmigrate_for_non_atomic_migration", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		m := migrations.NewMigration("migrations", "0001_initial", &migrations.CreateModel{
			Name: "Publisher", Fields: []migrations.FieldState{cmdCharField("name", 255, func(f *migrations.FieldState) { f.PrimaryKey = true })},
		})
		m.Atomic = cmdBoolPtr(false)
		cmdEnv, stdout, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Migrations: []*migrations.Migration{m}},
		})
		_, err := cmdEnv.SQLMigrate(ctx, migrations.SQLMigrateOptions{AppLabel: "migrations", MigrationName: "0001"})
		ormtest.AssertNoError(t, err)
		assertNotSubstr(t, strings.ToLower(stdout.String()), "begin;")
		assertNotSubstr(t, strings.ToLower(stdout.String()), "commit;")
	})

	t.Run("MigrateTests/test_sqlmigrate_for_non_transactional_databases", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		cmdEnv, stdout, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Migrations: fixtureTestMigrations("migrations")},
		})
		cmdEnv.CanRollbackDDL = cmdBoolPtr(false)
		_, err := cmdEnv.SQLMigrate(ctx, migrations.SQLMigrateOptions{AppLabel: "migrations", MigrationName: "0001"})
		ormtest.AssertNoError(t, err)
		assertNotSubstr(t, strings.ToLower(stdout.String()), "begin;")
		assertNotSubstr(t, strings.ToLower(stdout.String()), "commit;")
	})

	t.Run("MigrateTests/test_sqlmigrate_ambiguous_prefix_squashed_migrations", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		cmdEnv, _, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Migrations: fixtureTestMigrationsSquashed("migrations")},
		})
		_, err := cmdEnv.SQLMigrate(ctx, migrations.SQLMigrateOptions{AppLabel: "migrations", MigrationName: "0001"})
		assertCmdErrContains(t, err, "More than one migration matches '0001' in app 'migrations'. Please be more specific.")
	})

	t.Run("MigrateTests/test_sqlmigrate_squashed_migration", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		cmdEnv, stdout, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Migrations: fixtureTestMigrationsSquashed("migrations")},
		})
		_, err := cmdEnv.SQLMigrate(ctx, migrations.SQLMigrateOptions{AppLabel: "migrations", MigrationName: "0001_squashed_0002"})
		ormtest.AssertNoError(t, err)
		out := strings.ToLower(stdout.String())
		assertSubstr(t, out, "-- create model author")
		assertSubstr(t, out, "-- create model book")
		assertNotSubstr(t, out, "-- create model tribble")
	})

	t.Run("MigrateTests/test_sqlmigrate_replaced_migration", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		cmdEnv, stdout, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Migrations: fixtureTestMigrationsSquashed("migrations")},
		})
		_, err := cmdEnv.SQLMigrate(ctx, migrations.SQLMigrateOptions{AppLabel: "migrations", MigrationName: "0001_initial"})
		ormtest.AssertNoError(t, err)
		out := strings.ToLower(stdout.String())
		assertSubstr(t, out, "-- create model author")
		assertSubstr(t, out, "-- create model tribble")
	})

	t.Run("MigrateTests/test_sqlmigrate_no_operations", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		m := migrations.NewMigration("migrations", "0001_initial")
		cmdEnv, _, stderr := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Migrations: []*migrations.Migration{m}},
		})
		_, err := cmdEnv.SQLMigrate(ctx, migrations.SQLMigrateOptions{AppLabel: "migrations", MigrationName: "0001_initial"})
		ormtest.AssertNoError(t, err)
		assertEqStr(t, stderr.String(), "No operations found.\n")
	})

	t.Run("MigrateTests/test_sqlmigrate_noop", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		m := migrations.NewMigration("migrations", "0001_initial", &migrations.RunSQL{SQL: "", ReverseSQL: ""})
		cmdEnv, stdout, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Migrations: []*migrations.Migration{m}},
		})
		_, err := cmdEnv.SQLMigrate(ctx, migrations.SQLMigrateOptions{AppLabel: "migrations", MigrationName: "0001"})
		ormtest.AssertNoError(t, err)
		lines := strings.Split(strings.TrimSuffix(stdout.String(), "\n"), "\n")
		if dbEnv.db.Features().CanRollbackDDL() {
			lines = lines[1 : len(lines)-1]
		}
		if !reflect.DeepEqual(lines, []string{"--", "-- Raw SQL operation", "--", "-- (no-op)"}) {
			t.Fatalf("unexpected noop sqlmigrate output: %v", lines)
		}
	})

	t.Run("MigrateTests/test_sqlmigrate_unrepresentable", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		cmdEnv, stdout, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Migrations: fixtureTestMigrationsManualPorting()},
		})
		_, err := cmdEnv.SQLMigrate(ctx, migrations.SQLMigrateOptions{AppLabel: "migrations", MigrationName: "0002"})
		ormtest.AssertNoError(t, err)
		lines := strings.Split(strings.TrimSuffix(stdout.String(), "\n"), "\n")
		if dbEnv.db.Features().CanRollbackDDL() {
			lines = lines[1 : len(lines)-1]
		}
		if !reflect.DeepEqual(lines, []string{"--", "-- Raw Go operation", "--", "-- THIS OPERATION CANNOT BE WRITTEN AS SQL"}) {
			t.Fatalf("unexpected unrepresentable sqlmigrate output: %v", lines)
		}
	})

	t.Run("MigrateTests/test_sqlmigrate_transaction_keywords_not_colorized", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		cmdEnv, stdout, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Migrations: fixtureTestMigrations("migrations")},
		})
		cmdEnv.SupportsColor = true
		_, err := cmdEnv.SQLMigrate(ctx, migrations.SQLMigrateOptions{AppLabel: "migrations", MigrationName: "0001", NoColor: false})
		ormtest.AssertNoError(t, err)
		assertNotSubstr(t, stdout.String(), "\x1b")
	})

	t.Run("MigrateTests/test_sqlmigrate_system_checks_colorized", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		m := migrations.NewMigration("migrations", "0001_initial")
		cmdEnv, _, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Migrations: []*migrations.Migration{m}},
			"auth":       {},
		}, "migrations", "auth")
		cmdEnv.SupportsColor = true
		cmdEnv.CheckFn = func(ctx context.Context, tags []string, databases []string, env *migrations.CommandEnv) ([]migrations.SystemCheckMessage, error) {
			return []migrations.SystemCheckMessage{{ID: "auth.E001", Msg: "error", Level: 40}}, nil
		}
		_, err := cmdEnv.SQLMigrate(ctx, migrations.SQLMigrateOptions{
			AppLabel: "migrations", MigrationName: "0001", SkipChecks: cmdBoolPtr(false), NoColor: false,
		})
		var sce *migrations.SystemCheckError
		if !errors.As(err, &sce) || !strings.Contains(sce.Message, "\x1b") {
			t.Fatalf("expected colorized SystemCheckError, got %v", err)
		}
	})

	t.Run("MigrateTests/test_regression_22823_unmigrated_fk_to_migrated_model", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		mApp := migrations.NewMigration("migrated_app", "0001_initial", &migrations.CreateModel{
			Name: "Author", Fields: []migrations.FieldState{cmdAutoPK("id"), cmdCharField("name", 255)},
		})
		mUnapp := migrations.NewMigration("migrated_unapplied_app", "0001_initial", &migrations.CreateModel{
			Name: "OtherAuthor", Fields: []migrations.FieldState{cmdAutoPK("id"), cmdCharField("name", 255)},
		})
		cmdEnv, _, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrated_app":           {Migrations: []*migrations.Migration{mApp}},
			"migrated_unapplied_app": {Migrations: []*migrations.Migration{mUnapp}},
			"unmigrated_app":         {Disabled: true},
		}, "migrated_app", "migrated_unapplied_app", "unmigrated_app")
		ormtest.AssertNoError(t, cmdEnv.Migrate(ctx, migrations.MigrateOptions{AppLabel: "migrated_unapplied_app", Verbosity: cmdIntPtr(0)}))
		dbEnv.assertTableExists(t, "migrated_unapplied_app_otherauthor")
	})

	t.Run("MigrateTests/test_migrate_syncdb_deferred_sql_executed_with_schemaeditor", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		ps := migrations.NewProjectState()
		ps.AddModel(migrations.NewModelState("unmigrated_app_syncdb", "Classroom", []migrations.FieldState{cmdAutoPK("id")}, migrations.ModelOptions{}))
		ps.AddModel(migrations.NewModelState("unmigrated_app_syncdb", "Lesson", []migrations.FieldState{
			cmdAutoPK("id"),
			cmdFKField("classroom", "unmigrated_app_syncdb.Classroom", types.CASCADE, false),
		}, migrations.ModelOptions{}))

		cmdEnv, stdout, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"unmigrated_app_syncdb": {Disabled: true},
		}, "unmigrated_app_syncdb")
		cmdEnv.ProjectState = ps
		var executed []string
		cmdEnv.ExecuteSQLHook = func(ctx context.Context, db *conn.DB, sql string) {
			executed = append(executed, sql)
		}

		ormtest.AssertNoError(t, cmdEnv.Migrate(ctx, migrations.MigrateOptions{RunSyncDB: true, Verbosity: cmdIntPtr(1), NoColor: true}))
		createCount := 0
		for _, s := range executed {
			if strings.Contains(s, "CREATE TABLE") {
				createCount++
			}
		}
		if createCount != 2 {
			t.Fatalf("expected 2 CREATE TABLE statements, got %d (%v)", createCount, executed)
		}
		if len(executed) <= 2 {
			t.Fatalf("expected deferred index/FK SQL too, got %v", executed)
		}
		out := stdout.String()
		assertSubstr(t, out, "Synchronize unmigrated apps: unmigrated_app_syncdb")
		assertSubstr(t, out, "Creating tables...")
		tblName := dbEnv.db.Operations().TruncateName("unmigrated_app_syncdb_classroom", dbEnv.db.Operations().MaxNameLength())
		assertSubstr(t, out, "Creating table "+tblName)
	})

	t.Run("MigrateTests/test_migrate_syncdb_app_with_migrations", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		cmdEnv, _, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Migrations: fixtureTestMigrations("migrations")},
		})
		err := cmdEnv.Migrate(ctx, migrations.MigrateOptions{AppLabel: "migrations", RunSyncDB: true, Verbosity: cmdIntPtr(0)})
		assertCmdErrContains(t, err, "Can't use run_syncdb with app 'migrations' as it has migrations.")
	})

	t.Run("MigrateTests/test_migrate_syncdb_app_label", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		ps := migrations.NewProjectState()
		ps.AddModel(migrations.NewModelState("unmigrated_app_syncdb", "Classroom", []migrations.FieldState{cmdAutoPK("id")}, migrations.ModelOptions{}))
		ps.AddModel(migrations.NewModelState("unmigrated_app_syncdb", "Lesson", []migrations.FieldState{
			cmdAutoPK("id"),
			cmdFKField("classroom", "unmigrated_app_syncdb.Classroom", types.CASCADE, false),
		}, migrations.ModelOptions{}))
		ps.AddModel(migrations.NewModelState("unmigrated_app_simple", "UnmigratedModel", []migrations.FieldState{cmdAutoPK("id")}, migrations.ModelOptions{}))

		cmdEnv, stdout, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"unmigrated_app_syncdb": {Disabled: true},
			"unmigrated_app_simple": {Disabled: true},
		}, "unmigrated_app_syncdb", "unmigrated_app_simple")
		cmdEnv.ProjectState = ps
		var executed []string
		cmdEnv.ExecuteSQLHook = func(ctx context.Context, db *conn.DB, sql string) { executed = append(executed, sql) }

		ormtest.AssertNoError(t, cmdEnv.Migrate(ctx, migrations.MigrateOptions{
			AppLabel: "unmigrated_app_syncdb", RunSyncDB: true, NoColor: true,
		}))
		createCount := 0
		for _, s := range executed {
			if strings.Contains(s, "CREATE TABLE") {
				createCount++
			}
		}
		if createCount != 2 || len(executed) <= 2 {
			t.Fatalf("expected 2 CREATE TABLE + deferred SQL, got %v", executed)
		}
		assertSubstr(t, stdout.String(), "Synchronize unmigrated app: unmigrated_app_syncdb")
		dbEnv.assertTableNotExists(t, "unmigrated_app_simple_unmigratedmodel")
	})

	t.Run("MigrateTests/test_migrate_record_replaced", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		cmdEnv, stdout, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Migrations: fixtureTestMigrationsSquashed("migrations")},
		})
		ormtest.AssertNoError(t, cmdEnv.Migrate(ctx, migrations.MigrateOptions{AppLabel: "migrations", Verbosity: cmdIntPtr(0)}))
		ormtest.AssertNoError(t, cmdEnv.ShowMigrations(ctx, migrations.ShowMigrationsOptions{AppLabels: []string{"migrations"}, NoColor: true}))
		assertEqStr(t, strings.ToLower(stdout.String()), "migrations\n [x] 0001_squashed_0002 (2 squashed migrations)\n")

		applied, err := migrations.NewMigrationRecorder(dbEnv.db).AppliedMigrations(ctx)
		ormtest.AssertNoError(t, err)
		for _, name := range []string{"0001_initial", "0002_second", "0001_squashed_0002"} {
			if _, ok := applied[migrations.MigrationKey{App: "migrations", Name: name}]; !ok {
				t.Fatalf("expected %s recorded as applied", name)
			}
		}
		ormtest.AssertNoError(t, cmdEnv.Migrate(ctx, migrations.MigrateOptions{AppLabel: "migrations", MigrationName: "zero", Verbosity: cmdIntPtr(0)}))
	})

	t.Run("MigrateTests/test_migrate_record_squashed", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		rec := migrations.NewMigrationRecorder(dbEnv.db)
		ormtest.AssertNoError(t, rec.RecordApplied(ctx, "migrations", "0001_initial"))
		ormtest.AssertNoError(t, rec.RecordApplied(ctx, "migrations", "0002_second"))

		cmdEnv, stdout, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Migrations: fixtureTestMigrationsSquashed("migrations")},
		})
		ormtest.AssertNoError(t, cmdEnv.ShowMigrations(ctx, migrations.ShowMigrationsOptions{AppLabels: []string{"migrations"}, NoColor: true}))
		assertEqStr(t, strings.ToLower(stdout.String()),
			"migrations\n [-] 0001_squashed_0002 (2 squashed migrations) run 'manage.py migrate' to finish recording.\n",
		)

		stdout.Reset()
		ormtest.AssertNoError(t, cmdEnv.Migrate(ctx, migrations.MigrateOptions{AppLabel: "migrations", Verbosity: cmdIntPtr(0)}))
		ormtest.AssertNoError(t, cmdEnv.ShowMigrations(ctx, migrations.ShowMigrationsOptions{AppLabels: []string{"migrations"}, NoColor: true}))
		assertEqStr(t, strings.ToLower(stdout.String()), "migrations\n [x] 0001_squashed_0002 (2 squashed migrations)\n")

		applied, err := rec.AppliedMigrations(ctx)
		ormtest.AssertNoError(t, err)
		if _, ok := applied[migrations.MigrationKey{App: "migrations", Name: "0001_squashed_0002"}]; !ok {
			t.Fatal("expected 0001_squashed_0002 recorded")
		}
	})

	t.Run("MigrateTests/test_migrate_partially_applied_squashed_migration", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		dir := seedTempMigDir(t, true, fixtureTestMigrations("migrations")...)
		cmdEnv, _, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Dir: dir, Migrations: fixtureTestMigrations("migrations")},
		})
		ormtest.AssertNoError(t, cmdEnv.Migrate(ctx, migrations.MigrateOptions{AppLabel: "migrations", MigrationName: "0001_initial", Verbosity: cmdIntPtr(0)}))
		ormtest.AssertNoError(t, cmdEnv.SquashMigrations(ctx, migrations.SquashMigrationsOptions{
			AppLabel: "migrations", MigrationName: "0002", NoInput: true, Verbosity: cmdIntPtr(0),
		}))
		ormtest.AssertNoError(t, cmdEnv.Migrate(ctx, migrations.MigrateOptions{AppLabel: "migrations", MigrationName: "0001_squashed_0002_second", Verbosity: cmdIntPtr(0)}))
		applied, err := migrations.NewMigrationRecorder(dbEnv.db).AppliedMigrations(ctx)
		ormtest.AssertNoError(t, err)
		if _, ok := applied[migrations.MigrationKey{App: "migrations", Name: "0002_second"}]; !ok {
			t.Fatal("expected 0002_second applied")
		}
		ormtest.AssertNoError(t, cmdEnv.Migrate(ctx, migrations.MigrateOptions{AppLabel: "migrations", MigrationName: "zero", Verbosity: cmdIntPtr(0)}))
	})

	t.Run("MigrateTests/test_migrate_backward_to_squashed_migration", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		cmdEnv, _, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Migrations: fixtureTestMigrationsSquashed("migrations")},
		})
		ormtest.AssertNoError(t, cmdEnv.Migrate(ctx, migrations.MigrateOptions{AppLabel: "migrations", MigrationName: "0001_squashed_0002", Verbosity: cmdIntPtr(0)}))
		dbEnv.assertTableExists(t, "migrations_author")
		dbEnv.assertTableExists(t, "migrations_book")

		ormtest.AssertNoError(t, cmdEnv.Migrate(ctx, migrations.MigrateOptions{AppLabel: "migrations", MigrationName: "0001_initial", Verbosity: cmdIntPtr(0)}))
		dbEnv.assertTableExists(t, "migrations_author")
		dbEnv.assertTableNotExists(t, "migrations_book")

		ormtest.AssertNoError(t, cmdEnv.Migrate(ctx, migrations.MigrateOptions{AppLabel: "migrations", MigrationName: "zero", Verbosity: cmdIntPtr(0)}))
	})

	t.Run("MigrateTests/test_migrate_inconsistent_history", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		rec := migrations.NewMigrationRecorder(dbEnv.db)
		ormtest.AssertNoError(t, rec.RecordApplied(ctx, "migrations", "0002_second"))
		cmdEnv, _, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Migrations: fixtureTestMigrations("migrations")},
		})
		err := cmdEnv.Migrate(ctx, migrations.MigrateOptions{})
		if err == nil || !strings.Contains(err.Error(), "Migration migrations.0002_second is applied before its dependency migrations.0001_initial") {
			t.Fatalf("expected InconsistentMigrationHistoryError, got %v", err)
		}
		applied, rErr := rec.AppliedMigrations(ctx)
		ormtest.AssertNoError(t, rErr)
		if _, ok := applied[migrations.MigrationKey{App: "migrations", Name: "0001_initial"}]; ok {
			t.Fatal("did not expect 0001_initial applied")
		}
	})

	t.Run("MigrateTests/test_migrate_not_reflected_changes", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		mApp := migrations.NewMigration("migrated_app", "0001_initial",
			&migrations.CreateModel{Name: "Author", Fields: []migrations.FieldState{cmdAutoPK("id"), cmdCharField("name", 255), cmdSlugField("slug", true), cmdIntField("age", 0), cmdBoolField("silly_field", false)}},
			&migrations.CreateModel{Name: "Tribble", Fields: []migrations.FieldState{cmdAutoPK("id"), cmdBoolField("fluffy", true)}},
		)
		mUnapp := migrations.NewMigration("migrated_unapplied_app", "0001_initial",
			&migrations.CreateModel{Name: "OtherAuthor", Fields: []migrations.FieldState{cmdAutoPK("id"), cmdCharField("name", 255), cmdSlugField("slug", true), cmdIntField("age", 0), cmdBoolField("silly_field", false)}},
		)
		ps := migrations.NewProjectState()
		ps, err := mApp.MutateState(ps, false)
		ormtest.AssertNoError(t, err)
		ps, err = mUnapp.MutateState(ps, false)
		ormtest.AssertNoError(t, err)
		ps.AddModel(migrations.NewModelState("migrated_app", "NewModel1", []migrations.FieldState{cmdAutoPK("id")}, migrations.ModelOptions{}))
		ps.AddModel(migrations.NewModelState("migrated_unapplied_app", "NewModel2", []migrations.FieldState{cmdAutoPK("id")}, migrations.ModelOptions{}))

		cmdEnv, stdout, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrated_unapplied_app": {Migrations: []*migrations.Migration{mUnapp}},
			"migrated_app":           {Migrations: []*migrations.Migration{mApp}},
		}, "migrated_unapplied_app", "migrated_app")
		cmdEnv.ProjectState = ps

		ormtest.AssertNoError(t, cmdEnv.Migrate(ctx, migrations.MigrateOptions{Verbosity: cmdIntPtr(0)}))
		stdout.Reset()
		ormtest.AssertNoError(t, cmdEnv.Migrate(ctx, migrations.MigrateOptions{NoColor: true}))
		assertEqStr(t, strings.ToLower(stdout.String()),
			"operations to perform:\n"+
				"  apply all migrations: migrated_app, migrated_unapplied_app\n"+
				"running migrations:\n"+
				"  no migrations to apply.\n"+
				"  your models in app(s): 'migrated_app', 'migrated_unapplied_app' have changes that are not yet reflected in a migration, and so won't be applied.\n"+
				"  run 'manage.py makemigrations' to make new migrations, and then re-run 'manage.py migrate' to apply them.\n",
		)
		ormtest.AssertNoError(t, cmdEnv.Migrate(ctx, migrations.MigrateOptions{AppLabel: "migrated_app", MigrationName: "zero", Verbosity: cmdIntPtr(0)}))
		ormtest.AssertNoError(t, cmdEnv.Migrate(ctx, migrations.MigrateOptions{AppLabel: "migrated_unapplied_app", MigrationName: "zero", Verbosity: cmdIntPtr(0)}))
	})

	t.Run("MigrateTests/test_migrate_prune", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		rec := migrations.NewMigrationRecorder(dbEnv.db)
		ormtest.AssertNoError(t, rec.RecordApplied(ctx, "migrations", "0001_initial"))
		ormtest.AssertNoError(t, rec.RecordApplied(ctx, "migrations", "0002_second"))
		ormtest.AssertNoError(t, rec.RecordApplied(ctx, "migrations", "0001_squashed_0002"))

		sqNoRep := migrations.NewMigration("migrations", "0001_squashed_0002", fixtureTestMigrationsSquashed("migrations")[2].Operations...)
		cmdEnv, stdout, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Migrations: []*migrations.Migration{sqNoRep}},
		})
		ormtest.AssertNoError(t, cmdEnv.Migrate(ctx, migrations.MigrateOptions{AppLabel: "migrations", Prune: true, NoColor: true}))
		assertEqStr(t, stdout.String(),
			"Pruning migrations:\n"+
				"  Pruning migrations.0001_initial OK\n"+
				"  Pruning migrations.0002_second OK\n",
		)
		applied, err := rec.AppliedMigrations(ctx)
		ormtest.AssertNoError(t, err)
		var migKeys []migrations.MigrationKey
		for k := range applied {
			if k.App == "migrations" {
				migKeys = append(migKeys, k)
			}
		}
		if !reflect.DeepEqual(migKeys, []migrations.MigrationKey{{App: "migrations", Name: "0001_squashed_0002"}}) {
			t.Fatalf("expected only 0001_squashed_0002 remaining, got %v", migKeys)
		}
	})

	t.Run("MigrateTests/test_prune_deleted_squashed_migrations_in_replaces", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		migs := fixtureTestMigrationsSquashed("migrations")
		dir := seedTempMigDir(t, true, migs...)
		cmdEnv, stdout, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Dir: dir, Migrations: migs},
		})
		ormtest.AssertNoError(t, cmdEnv.Migrate(ctx, migrations.MigrateOptions{AppLabel: "migrations", Verbosity: cmdIntPtr(0)}))
		ormtest.AssertNoError(t, os.Remove(filepath.Join(dir, "0001_initial.py")))
		ormtest.AssertNoError(t, os.Remove(filepath.Join(dir, "0002_second.py")))

		ormtest.AssertNoError(t, cmdEnv.Migrate(ctx, migrations.MigrateOptions{AppLabel: "migrations", Prune: true, NoColor: true}))
		assertEqStr(t, stdout.String(),
			"Pruning migrations:\n"+
				"  Cannot use --prune because the following squashed migrations have their 'replaces' attributes and may not be recorded as applied:\n"+
				"    migrations.0001_squashed_0002\n"+
				"  Re-run 'manage.py migrate' if they are not marked as applied, and remove 'replaces' attributes in their Migration classes.\n",
		)
		ormtest.AssertNoError(t, cmdEnv.Migrate(ctx, migrations.MigrateOptions{AppLabel: "migrations", MigrationName: "zero", Verbosity: cmdIntPtr(0)}))
	})

	t.Run("MigrateTests/test_prune_no_migrations_to_prune", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		cmdEnv, stdout, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Migrations: fixtureTestMigrationsSquashed("migrations")},
		})
		ormtest.AssertNoError(t, cmdEnv.Migrate(ctx, migrations.MigrateOptions{AppLabel: "migrations", Prune: true, NoColor: true}))
		assertEqStr(t, stdout.String(), "Pruning migrations:\n  No migrations to prune.\n")

		stdout.Reset()
		ormtest.AssertNoError(t, cmdEnv.Migrate(ctx, migrations.MigrateOptions{AppLabel: "migrations", Prune: true, NoColor: true, Verbosity: cmdIntPtr(0)}))
		assertEqStr(t, stdout.String(), "")
	})

	t.Run("MigrateTests/test_prune_no_app_label", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		cmdEnv, _, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Migrations: fixtureTestMigrations("migrations")},
		})
		err := cmdEnv.Migrate(ctx, migrations.MigrateOptions{Prune: true})
		assertCmdErrContains(t, err, "Migrations can be pruned only when an app is specified.")
	})

	t.Run("MigrateTests/test_prune_respect_app_label", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		rec := migrations.NewMigrationRecorder(dbEnv.db)
		ormtest.AssertNoError(t, rec.RecordApplied(ctx, "migrations", "0001_initial"))
		ormtest.AssertNoError(t, rec.RecordApplied(ctx, "migrations", "0002_second"))
		ormtest.AssertNoError(t, rec.RecordApplied(ctx, "migrations", "0001_squashed_0002"))
		ormtest.AssertNoError(t, rec.RecordApplied(ctx, "migrations2", "0001_initial"))
		ormtest.AssertNoError(t, rec.RecordApplied(ctx, "migrations2", "0002_second"))
		ormtest.AssertNoError(t, rec.RecordApplied(ctx, "migrations2", "0001_squashed_0002"))

		sq1 := migrations.NewMigration("migrations", "0001_squashed_0002")
		sq2 := migrations.NewMigration("migrations2", "0001_squashed_0002")
		sq2.Replaces = []migrations.MigrationKey{{App: "migrations2", Name: "0001_initial"}, {App: "migrations2", Name: "0002_second"}}

		cmdEnv, stdout, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations":  {Migrations: []*migrations.Migration{sq1}},
			"migrations2": {Migrations: []*migrations.Migration{sq2}},
		}, "migrations", "migrations2")
		ormtest.AssertNoError(t, cmdEnv.Migrate(ctx, migrations.MigrateOptions{AppLabel: "migrations", Prune: true, NoColor: true}))
		assertEqStr(t, stdout.String(),
			"Pruning migrations:\n  Pruning migrations.0001_initial OK\n  Pruning migrations.0002_second OK\n",
		)
		applied, err := rec.AppliedMigrations(ctx)
		ormtest.AssertNoError(t, err)
		for _, want := range []migrations.MigrationKey{
			{App: "migrations", Name: "0001_squashed_0002"},
			{App: "migrations2", Name: "0001_initial"},
			{App: "migrations2", Name: "0002_second"},
			{App: "migrations2", Name: "0001_squashed_0002"},
		} {
			if _, ok := applied[want]; !ok {
				t.Fatalf("expected %v still applied", want)
			}
		}
		if _, ok := applied[migrations.MigrationKey{App: "migrations", Name: "0001_initial"}]; ok {
			t.Fatal("expected migrations.0001_initial pruned")
		}
	})
}

func TestAppLabelErrorTests(t *testing.T) {
	ctx := context.Background()
	nonexistentErr := "No installed app with label 'nonexistent_app'."
	didYouMeanAuthErr := "No installed app with label 'django.contrib.auth'. Did you mean 'auth'?"

	newAppErrEnv := func(t *testing.T, db *conn.DB) (*migrations.CommandEnv, *bytes.Buffer) {
		env, _, stderr := newCmdEnv(t, db, map[string]migrations.MigrationModuleSpec{
			"auth": {},
		}, "auth")
		env.AppModules = map[string]string{"django.contrib.auth": "auth"}
		return env, stderr
	}

	t.Run("AppLabelErrorTests/test_makemigrations_nonexistent_app_label", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		cmdEnv, stderr := newAppErrEnv(t, dbEnv.db)
		err := cmdEnv.MakeMigrations(ctx, migrations.MakeMigrationsOptions{AppLabels: []string{"nonexistent_app"}})
		assertCmdExit(t, err, 2)
		assertSubstr(t, stderr.String(), nonexistentErr)
	})

	t.Run("AppLabelErrorTests/test_makemigrations_app_name_specified_as_label", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		cmdEnv, stderr := newAppErrEnv(t, dbEnv.db)
		err := cmdEnv.MakeMigrations(ctx, migrations.MakeMigrationsOptions{AppLabels: []string{"django.contrib.auth"}})
		assertCmdExit(t, err, 2)
		assertSubstr(t, stderr.String(), didYouMeanAuthErr)
	})

	t.Run("AppLabelErrorTests/test_migrate_nonexistent_app_label", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		cmdEnv, _ := newAppErrEnv(t, dbEnv.db)
		assertCmdErrContains(t, cmdEnv.Migrate(ctx, migrations.MigrateOptions{AppLabel: "nonexistent_app"}), nonexistentErr)
	})

	t.Run("AppLabelErrorTests/test_migrate_app_name_specified_as_label", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		cmdEnv, _ := newAppErrEnv(t, dbEnv.db)
		assertCmdErrContains(t, cmdEnv.Migrate(ctx, migrations.MigrateOptions{AppLabel: "django.contrib.auth"}), didYouMeanAuthErr)
	})

	t.Run("AppLabelErrorTests/test_showmigrations_nonexistent_app_label", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		cmdEnv, stderr := newAppErrEnv(t, dbEnv.db)
		err := cmdEnv.ShowMigrations(ctx, migrations.ShowMigrationsOptions{AppLabels: []string{"nonexistent_app"}})
		assertCmdExit(t, err, 2)
		assertSubstr(t, stderr.String(), nonexistentErr)
	})

	t.Run("AppLabelErrorTests/test_showmigrations_app_name_specified_as_label", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		cmdEnv, stderr := newAppErrEnv(t, dbEnv.db)
		err := cmdEnv.ShowMigrations(ctx, migrations.ShowMigrationsOptions{AppLabels: []string{"django.contrib.auth"}})
		assertCmdExit(t, err, 2)
		assertSubstr(t, stderr.String(), didYouMeanAuthErr)
	})

	t.Run("AppLabelErrorTests/test_sqlmigrate_nonexistent_app_label", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		cmdEnv, _ := newAppErrEnv(t, dbEnv.db)
		_, err := cmdEnv.SQLMigrate(ctx, migrations.SQLMigrateOptions{AppLabel: "nonexistent_app", MigrationName: "0002"})
		assertCmdErrContains(t, err, nonexistentErr)
	})

	t.Run("AppLabelErrorTests/test_sqlmigrate_app_name_specified_as_label", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		cmdEnv, _ := newAppErrEnv(t, dbEnv.db)
		_, err := cmdEnv.SQLMigrate(ctx, migrations.SQLMigrateOptions{AppLabel: "django.contrib.auth", MigrationName: "0002"})
		assertCmdErrContains(t, err, didYouMeanAuthErr)
	})

	t.Run("AppLabelErrorTests/test_squashmigrations_nonexistent_app_label", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		cmdEnv, _ := newAppErrEnv(t, dbEnv.db)
		err := cmdEnv.SquashMigrations(ctx, migrations.SquashMigrationsOptions{AppLabel: "nonexistent_app", MigrationName: "0002"})
		assertCmdErrContains(t, err, nonexistentErr)
	})

	t.Run("AppLabelErrorTests/test_squashmigrations_app_name_specified_as_label", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		cmdEnv, _ := newAppErrEnv(t, dbEnv.db)
		err := cmdEnv.SquashMigrations(ctx, migrations.SquashMigrationsOptions{AppLabel: "django.contrib.auth", MigrationName: "0002"})
		assertCmdErrContains(t, err, didYouMeanAuthErr)
	})

	t.Run("AppLabelErrorTests/test_optimizemigration_nonexistent_app_label", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		cmdEnv, _ := newAppErrEnv(t, dbEnv.db)
		err := cmdEnv.OptimizeMigration(ctx, migrations.OptimizeMigrationOptions{AppLabel: "nonexistent_app", MigrationName: "0002"})
		assertCmdErrContains(t, err, nonexistentErr)
	})

	t.Run("AppLabelErrorTests/test_optimizemigration_app_name_specified_as_label", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		cmdEnv, _ := newAppErrEnv(t, dbEnv.db)
		err := cmdEnv.OptimizeMigration(ctx, migrations.OptimizeMigrationOptions{AppLabel: "django.contrib.auth", MigrationName: "0002"})
		assertCmdErrContains(t, err, didYouMeanAuthErr)
	})
}

type noopAutodetector struct{}

func (noopAutodetector) Changes(*migrations.MigrationGraph, ...migrations.AutodetectOption) (map[string][]*migrations.Migration, error) {
	return map[string][]*migrations.Migration{}, nil
}

func TestCustomMigrationCommandTests(t *testing.T) {
	ctx := context.Background()

	t.Run("CustomMigrationCommandTests/test_makemigrations_custom_autodetector", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		m := migrations.NewMigration("migrated_app", "0001_initial", &migrations.CreateModel{
			Name: "Author", Fields: []migrations.FieldState{cmdAutoPK("id"), cmdCharField("name", 255)},
		})
		ps := migrations.NewProjectState()
		ps.AddModel(migrations.NewModelState("migrated_app", "Author", []migrations.FieldState{cmdAutoPK("id"), cmdCharField("name", 255)}, migrations.ModelOptions{}))
		ps.AddModel(migrations.NewModelState("migrated_app", "NewModel", []migrations.FieldState{cmdAutoPK("id")}, migrations.ModelOptions{}))

		cmdEnv, stdout, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrated_app": {Migrations: []*migrations.Migration{m}},
		}, "migrated_app")
		cmdEnv.ProjectState = ps
		cmdEnv.AutodetectorFactory = func(_, _ *migrations.ProjectState, _ migrations.Questioner) migrations.AutodetectorRunner {
			return noopAutodetector{}
		}
		ormtest.AssertNoError(t, cmdEnv.MakeMigrations(ctx, migrations.MakeMigrationsOptions{AppLabels: []string{"migrated_app"}}))
		assertSubstr(t, stdout.String(), "No changes detected")
	})

	t.Run("CustomMigrationCommandTests/test_migrate_custom_autodetector", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		m := migrations.NewMigration("migrated_app", "0001_initial", &migrations.CreateModel{
			Name: "Author", Fields: []migrations.FieldState{cmdAutoPK("id"), cmdCharField("name", 255)},
		})
		ps := migrations.NewProjectState()
		ps.AddModel(migrations.NewModelState("migrated_app", "Author", []migrations.FieldState{cmdAutoPK("id"), cmdCharField("name", 255)}, migrations.ModelOptions{}))
		ps.AddModel(migrations.NewModelState("migrated_app", "NewModel", []migrations.FieldState{cmdAutoPK("id")}, migrations.ModelOptions{}))

		cmdEnv, stdout, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrated_app": {Migrations: []*migrations.Migration{m}},
		}, "migrated_app")
		cmdEnv.ProjectState = ps
		cmdEnv.AutodetectorFactory = func(_, _ *migrations.ProjectState, _ migrations.Questioner) migrations.AutodetectorRunner {
			return noopAutodetector{}
		}

		ormtest.AssertNoError(t, cmdEnv.Migrate(ctx, migrations.MigrateOptions{Verbosity: cmdIntPtr(0)}))
		stdout.Reset()
		ormtest.AssertNoError(t, cmdEnv.Migrate(ctx, migrations.MigrateOptions{NoColor: true}))
		assertEqStr(t, strings.ToLower(stdout.String()),
			"operations to perform:\n"+
				"  apply all migrations: migrated_app\n"+
				"running migrations:\n"+
				"  no migrations to apply.\n",
		)
		ormtest.AssertNoError(t, cmdEnv.Migrate(ctx, migrations.MigrateOptions{AppLabel: "migrated_app", MigrationName: "zero", Verbosity: cmdIntPtr(0)}))
	})
}
