package migrations_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/db/migrations"
	"github.com/jlmorton/gjango/db/types"
	"github.com/jlmorton/gjango/ormtest"
)

func unicodeModelState() *migrations.ModelState {
	return migrations.NewModelState(
		"migrations",
		"UnicodeModel",
		[]migrations.FieldState{
			cmdAutoPK("id"),
			{
				Name:        "title",
				Attname:     "title",
				Column:      "title",
				Type:        "CharField",
				MaxLength:   20,
				HasDefault:  true,
				Default:     "“Ðjáñgó”",
				VerboseName: "ÚÑÍ¢ÓÐÉ",
			},
		},
		migrations.ModelOptions{
			VerboseName:       "úñí©óðé µóðéø",
			VerboseNamePlural: "úñí©óðé µóðéøß",
		},
	)
}

func defaultMigrationsAppProjectState() *migrations.ProjectState {
	ps := migrations.NewProjectState()
	ps.AddModel(migrations.NewModelState("migrations", "ModelWithCustomBase", []migrations.FieldState{cmdAutoPK("id")}, migrations.ModelOptions{}))
	ps.AddModel(migrations.NewModelState("migrations", "UnmigratedModel", []migrations.FieldState{cmdAutoPK("id")}, migrations.ModelOptions{}))
	return ps
}

type unserializableMarker struct{}

func (unserializableMarker) String() string { return "<Unserializable>" }

func TestMakeMigrationsTests(t *testing.T) {
	ctx := context.Background()

	t.Run("MakeMigrationsTests/test_files_content", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		dbEnv.assertTableNotExists(t, "migrations_unicodemodel")
		dir := seedTempMigDir(t, false)
		ps := defaultMigrationsAppProjectState()
		ps.AddModel(unicodeModelState())
		cmdEnv, _, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Dir: dir},
		})
		cmdEnv.ProjectState = ps
		ormtest.AssertNoError(t, cmdEnv.MakeMigrations(ctx, migrations.MakeMigrationsOptions{
			AppLabels: []string{"migrations"}, Verbosity: cmdIntPtr(0),
		}))

		initBytes, err := os.ReadFile(filepath.Join(dir, "__init__.py"))
		ormtest.AssertNoError(t, err)
		assertEqStr(t, string(initBytes), "")

		contentBytes, err := os.ReadFile(filepath.Join(dir, "0001_initial.py"))
		ormtest.AssertNoError(t, err)
		content := string(contentBytes)
		assertSubstr(t, content, "migrations.CreateModel")
		assertSubstr(t, content, "initial = True")
		assertSubstr(t, content, "úñí©óðé µóðéø")
		assertSubstr(t, content, "úñí©óðé µóðéøß")
		assertSubstr(t, content, "ÚÑÍ¢ÓÐÉ")
		assertSubstr(t, content, "“Ðjáñgó”")
	})

	t.Run("MakeMigrationsTests/test_makemigrations_order", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		m0 := migrations.NewMigration("migrations", "0001")
		m0.Initial = cmdBoolPtr(true)
		dir := seedTempMigDir(t, true, m0)
		cmdEnv, _, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Dir: dir, Migrations: []*migrations.Migration{m0}},
		})
		ormtest.AssertNoError(t, cmdEnv.MakeMigrations(ctx, migrations.MakeMigrationsOptions{
			AppLabels: []string{"migrations"}, Empty: true, Name: "a", Verbosity: cmdIntPtr(0),
		}))
		if _, err := os.Stat(filepath.Join(dir, "0002_a.py")); err != nil {
			t.Fatalf("expected 0002_a.py to exist: %v", err)
		}
	})

	t.Run("MakeMigrationsTests/test_makemigrations_empty_connections", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		cmdEnv := &migrations.CommandEnv{
			Connections:   map[string]*conn.DB{"default": nil},
			InstalledApps: []string{"migrations"},
			MigrationModules: map[string]migrations.MigrationModuleSpec{
				"migrations": {Disabled: true},
			},
			Stdout: &stdout,
			Stderr: &stderr,
		}
		ormtest.AssertNoError(t, cmdEnv.MakeMigrations(ctx, migrations.MakeMigrationsOptions{}))
		assertSubstr(t, stdout.String(), "No changes detected")

		dir := seedTempMigDir(t, false)
		cmdEnv.MigrationModules = map[string]migrations.MigrationModuleSpec{
			"migrations": {Dir: dir},
		}
		cmdEnv.ProjectState = defaultMigrationsAppProjectState()
		ormtest.AssertNoError(t, cmdEnv.MakeMigrations(ctx, migrations.MakeMigrationsOptions{
			AppLabels: []string{"migrations"}, Verbosity: cmdIntPtr(0),
		}))
		if _, err := os.Stat(filepath.Join(dir, "__init__.py")); err != nil {
			t.Fatalf("expected __init__.py created: %v", err)
		}
	})

	t.Run("MakeMigrationsTests/test_makemigrations_consistency_checks_respect_routers", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		otherDB := openSecondTestDB(t, dbEnv.db)
		dbEnv.assertTableNotExists(t, "migrations_unicodemodel")

		dir := seedTempMigDir(t, false)
		ps := defaultMigrationsAppProjectState()
		ps.AddModel(unicodeModelState())

		hasTableCalls := 0
		cmdEnv, _, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations":  {Dir: dir},
			"migrations2": {Dir: t.TempDir()},
		}, "migrations", "migrations2")
		cmdEnv.Connections = map[string]*conn.DB{"default": dbEnv.db, "other": otherDB}
		cmdEnv.ProjectState = ps
		cmdEnv.HasTableHook = func(ctx context.Context, dbAlias string, rec *migrations.MigrationRecorder) (bool, error) {
			hasTableCalls++
			if dbAlias == "other" {
				return false, errors.New("Other connection")
			}
			return rec.HasTable(ctx)
		}

		// 1. No routers -> only 'default' is checked.
		ormtest.AssertNoError(t, cmdEnv.MakeMigrations(ctx, migrations.MakeMigrationsOptions{
			AppLabels: []string{"migrations"}, Verbosity: cmdIntPtr(0),
		}))
		if _, err := os.Stat(filepath.Join(dir, "0001_initial.py")); err != nil {
			t.Fatalf("expected 0001_initial.py: %v", err)
		}
		if hasTableCalls != 1 {
			t.Fatalf("expected hasTableCalls=1, got %d", hasTableCalls)
		}

		// 2. TestRouter forbids 'other' -> only 'default' checked.
		cmdEnv.Routers = []migrations.DatabaseRouter{testRouter()}
		ormtest.AssertNoError(t, cmdEnv.MakeMigrations(ctx, migrations.MakeMigrationsOptions{
			AppLabels: []string{"migrations"}, Verbosity: cmdIntPtr(0),
		}))
		if hasTableCalls != 2 {
			t.Fatalf("expected hasTableCalls=2, got %d", hasTableCalls)
		}

		// 3. DefaultOtherRouter allows 'other' -> fails on "Other connection".
		cmdEnv.Routers = []migrations.DatabaseRouter{defaultOtherRouter()}
		err := cmdEnv.MakeMigrations(ctx, migrations.MakeMigrationsOptions{
			AppLabels: []string{"migrations"}, Verbosity: cmdIntPtr(0),
		})
		if err == nil || !strings.Contains(err.Error(), "Other connection") {
			t.Fatalf("expected 'Other connection' error, got %v", err)
		}
		if hasTableCalls != 4 {
			t.Fatalf("expected hasTableCalls=4, got %d", hasTableCalls)
		}

		// 4. Router disallowing all DBs -> no consistency checks run, correct args passed.
		seenAliases := make(map[string]bool)
		sawUnicodeOnOther := false
		cmdEnv.Routers = []migrations.DatabaseRouter{migrations.DatabaseRouterFunc(func(dbAlias, appLabel string, hints map[string]any) *bool {
			seenAliases[dbAlias] = true
			mn, _ := hints["model_name"].(string)
			if dbAlias == "other" && appLabel == "migrations" && mn == "UnicodeModel" {
				sawUnicodeOnOther = true
			}
			v := false
			return &v
		})}
		ormtest.AssertNoError(t, cmdEnv.MakeMigrations(ctx, migrations.MakeMigrationsOptions{
			AppLabels: []string{"migrations"}, Verbosity: cmdIntPtr(0),
		}))
		if !sawUnicodeOnOther || !seenAliases["default"] || !seenAliases["other"] {
			t.Fatalf("expected router called for default & other with UnicodeModel, seen=%v", seenAliases)
		}
		if hasTableCalls != 4 {
			t.Fatalf("expected hasTableCalls still 4, got %d", hasTableCalls)
		}
	})

	t.Run("MakeMigrationsTests/test_failing_migration", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		dir := seedTempMigDir(t, false)
		ps := migrations.NewProjectState()
		ps.AddModel(migrations.NewModelState("migrations", "UnserializableModel", []migrations.FieldState{
			cmdAutoPK("id"),
			{
				Name: "title", Attname: "title", Column: "title", Type: "CharField", MaxLength: 20,
				HasDefault: true, Default: unserializableMarker{},
			},
		}, migrations.ModelOptions{}))
		cmdEnv, _, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Dir: dir},
		})
		cmdEnv.ProjectState = ps
		err := cmdEnv.MakeMigrations(ctx, migrations.MakeMigrationsOptions{AppLabels: []string{"migrations"}, Verbosity: cmdIntPtr(0)})
		if err == nil || !strings.Contains(err.Error(), "Cannot serialize") {
			t.Fatalf("expected Cannot serialize error, got %v", err)
		}
		if _, statErr := os.Stat(filepath.Join(dir, "0001_initial.py")); !os.IsNotExist(statErr) {
			t.Fatal("0001_initial.py should not exist on serialization failure")
		}
	})

	t.Run("MakeMigrationsTests/test_makemigrations_conflict_exit", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		cmdEnv, _, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Migrations: fixtureTestMigrationsConflict("migrations")},
		})
		err := cmdEnv.MakeMigrations(ctx, migrations.MakeMigrationsOptions{})
		assertCmdErrContains(t, err,
			"Conflicting migrations detected; multiple leaf nodes in the migration graph: (0002_conflicting_second, 0002_second in migrations).\n"+
				"To fix them run 'python manage.py makemigrations --merge'",
		)
	})

	t.Run("MakeMigrationsTests/test_makemigrations_merge_no_conflict", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		cmdEnv, stdout, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Migrations: fixtureTestMigrations("migrations")},
		})
		ormtest.AssertNoError(t, cmdEnv.MakeMigrations(ctx, migrations.MakeMigrationsOptions{Merge: true}))
		assertSubstr(t, stdout.String(), "No conflicts detected to merge.")
	})

	t.Run("MakeMigrationsTests/test_makemigrations_empty_no_app_specified", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		cmdEnv, _, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{"migrations": {}})
		err := cmdEnv.MakeMigrations(ctx, migrations.MakeMigrationsOptions{Empty: true})
		assertCmdErrContains(t, err, "You must supply at least one app label when using --empty.")
	})

	t.Run("MakeMigrationsTests/test_makemigrations_empty_migration", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		dir := seedTempMigDir(t, true)
		cmdEnv, _, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Dir: dir},
		})
		ormtest.AssertNoError(t, cmdEnv.MakeMigrations(ctx, migrations.MakeMigrationsOptions{
			AppLabels: []string{"migrations"}, Empty: true, Verbosity: cmdIntPtr(0),
		}))
		b, err := os.ReadFile(filepath.Join(dir, "0001_initial.py"))
		ormtest.AssertNoError(t, err)
		compact := strings.ReplaceAll(string(b), " ", "")
		assertSubstr(t, compact, "dependencies=[\n]")
		assertSubstr(t, compact, "operations=[\n]")
	})

	t.Run("MakeMigrationsTests/test_makemigrations_disabled_migrations_for_app", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		cmdEnv, _, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Disabled: true},
		})
		err := cmdEnv.MakeMigrations(ctx, migrations.MakeMigrationsOptions{
			AppLabels: []string{"migrations"}, Empty: true, Verbosity: cmdIntPtr(0),
		})
		if err == nil || !strings.Contains(err.Error(), "Django can't create migrations for app 'migrations' because migrations have been disabled via the MIGRATION_MODULES setting.") {
			t.Fatalf("expected disabled migrations error, got %v", err)
		}
	})

	t.Run("MakeMigrationsTests/test_makemigrations_no_changes_no_apps", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		cmdEnv, stdout, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {},
		})
		ormtest.AssertNoError(t, cmdEnv.MakeMigrations(ctx, migrations.MakeMigrationsOptions{}))
		assertSubstr(t, stdout.String(), "No changes detected")
	})

	t.Run("MakeMigrationsTests/test_makemigrations_no_changes", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		cmdEnv, stdout, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Migrations: fixtureTestMigrationsNoChanges()},
		})
		cmdEnv.ProjectState = defaultMigrationsAppProjectState()
		ormtest.AssertNoError(t, cmdEnv.MakeMigrations(ctx, migrations.MakeMigrationsOptions{AppLabels: []string{"migrations"}}))
		assertSubstr(t, stdout.String(), "No changes detected in app 'migrations'")
	})

	t.Run("MakeMigrationsTests/test_makemigrations_no_apps_initial", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		dir := seedTempMigDir(t, true)
		cmdEnv, stdout, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Dir: dir},
		})
		cmdEnv.ProjectState = defaultMigrationsAppProjectState()
		ormtest.AssertNoError(t, cmdEnv.MakeMigrations(ctx, migrations.MakeMigrationsOptions{}))
		assertSubstr(t, stdout.String(), "0001_initial.py")
	})

	t.Run("MakeMigrationsTests/test_makemigrations_no_init", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		dir := seedTempMigDir(t, false)
		cmdEnv, stdout, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Dir: dir},
		})
		cmdEnv.ProjectState = defaultMigrationsAppProjectState()
		ormtest.AssertNoError(t, cmdEnv.MakeMigrations(ctx, migrations.MakeMigrationsOptions{}))
		assertSubstr(t, stdout.String(), "0001_initial.py")
	})

	t.Run("MakeMigrationsTests/test_makemigrations_no_init_ambiguous", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		dir := seedTempMigDir(t, false)
		cmdEnv, stdout, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Dir: dir, NamespaceAmbiguous: true},
		})
		cmdEnv.ProjectState = defaultMigrationsAppProjectState()
		ormtest.AssertNoError(t, cmdEnv.MakeMigrations(ctx, migrations.MakeMigrationsOptions{}))
		assertEqStr(t, stdout.String(), "No changes detected\n")
	})

	t.Run("MakeMigrationsTests/test_makemigrations_migrations_announce", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		dir := seedTempMigDir(t, true)
		cmdEnv, stdout, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Dir: dir},
		})
		cmdEnv.ProjectState = defaultMigrationsAppProjectState()
		ormtest.AssertNoError(t, cmdEnv.MakeMigrations(ctx, migrations.MakeMigrationsOptions{AppLabels: []string{"migrations"}}))
		assertSubstr(t, stdout.String(), "Migrations for 'migrations'")
	})

	t.Run("MakeMigrationsTests/test_makemigrations_no_common_ancestor", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		migs := fixtureTestMigrationsConflict("migrations")
		migs[2].Dependencies = nil // 0002_conflicting_second has no common ancestor
		cmdEnv, _, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Migrations: migs},
		})
		err := cmdEnv.MakeMigrations(ctx, migrations.MakeMigrationsOptions{AppLabels: []string{"migrations"}, Merge: true})
		if err == nil {
			t.Fatal("expected error for no common ancestor")
		}
		assertSubstr(t, err.Error(), "Could not find common ancestor of")
		assertSubstr(t, err.Error(), "0002_second")
		assertSubstr(t, err.Error(), "0002_conflicting_second")
	})

	t.Run("MakeMigrationsTests/test_makemigrations_interactive_reject", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		migs := fixtureTestMigrationsConflict("migrations")
		dir := seedTempMigDir(t, true, migs...)
		cmdEnv, _, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Dir: dir, Migrations: migs},
		})
		cmdEnv.Stdin = strings.NewReader("N\n")
		ormtest.AssertNoError(t, cmdEnv.MakeMigrations(ctx, migrations.MakeMigrationsOptions{
			AppLabels: []string{"migrations"}, Name: "merge", Merge: true, Verbosity: cmdIntPtr(0),
		}))
		if _, err := os.Stat(filepath.Join(dir, "0003_merge.py")); !os.IsNotExist(err) {
			t.Fatal("did not expect 0003_merge.py when user rejected merge")
		}
	})

	t.Run("MakeMigrationsTests/test_makemigrations_interactive_accept", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		migs := fixtureTestMigrationsConflict("migrations")
		dir := seedTempMigDir(t, true, migs...)
		cmdEnv, stdout, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Dir: dir, Migrations: migs},
		})
		cmdEnv.Stdin = strings.NewReader("y\n")
		ormtest.AssertNoError(t, cmdEnv.MakeMigrations(ctx, migrations.MakeMigrationsOptions{
			AppLabels: []string{"migrations"}, Name: "merge", Merge: true,
		}))
		if _, err := os.Stat(filepath.Join(dir, "0003_merge.py")); err != nil {
			t.Fatalf("expected 0003_merge.py: %v", err)
		}
		assertSubstr(t, stdout.String(), "Created new merge migration")
	})

	t.Run("MakeMigrationsTests/test_makemigrations_default_merge_name", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		migs := fixtureTestMigrationsConflict("migrations")
		dir := seedTempMigDir(t, true, migs...)
		cmdEnv, stdout, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Dir: dir, Migrations: migs},
		})
		ormtest.AssertNoError(t, cmdEnv.MakeMigrations(ctx, migrations.MakeMigrationsOptions{
			AppLabels: []string{"migrations"}, Merge: true, NoInput: true,
		}))
		mergeFile := filepath.Join(dir, "0003_merge_0002_conflicting_second_0002_second.py")
		b, err := os.ReadFile(mergeFile)
		ormtest.AssertNoError(t, err)
		assertSubstr(t, string(b), "('migrations', '0002_conflicting_second')")
		assertSubstr(t, stdout.String(), "Created new merge migration "+mergeFile)
	})

	t.Run("MakeMigrationsTests/test_makemigrations_auto_merge_name", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		m1 := migrations.NewMigration("migrations", "0001_initial", &migrations.CreateModel{Name: "Author", Fields: []migrations.FieldState{cmdAutoPK("id")}})
		m2a := migrations.NewMigration("migrations", "0002_second", &migrations.CreateModel{Name: "Something", Fields: []migrations.FieldState{cmdAutoPK("id")}})
		m2a.Dependencies = []migrations.MigrationKey{{App: "migrations", Name: "0001_initial"}}
		m2b := migrations.NewMigration("migrations", "0002_conflicting_second_migration_with_long_name", &migrations.CreateModel{Name: "SomethingElse", Fields: []migrations.FieldState{cmdAutoPK("id")}})
		m2b.Dependencies = []migrations.MigrationKey{{App: "migrations", Name: "0001_initial"}}
		migs := []*migrations.Migration{m1, m2a, m2b}
		dir := seedTempMigDir(t, true, migs...)

		cmdEnv, stdout, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Dir: dir, Migrations: migs},
		})
		cmdEnv.Stdin = strings.NewReader("y\n")
		cmdEnv.NowFn = func() time.Time { return time.Date(2016, 1, 2, 3, 4, 0, 0, time.UTC) }
		ormtest.AssertNoError(t, cmdEnv.MakeMigrations(ctx, migrations.MakeMigrationsOptions{
			AppLabels: []string{"migrations"}, Merge: true,
		}))
		if _, err := os.Stat(filepath.Join(dir, "0003_merge_20160102_0304.py")); err != nil {
			t.Fatalf("expected 0003_merge_20160102_0304.py: %v", err)
		}
		assertSubstr(t, stdout.String(), "Created new merge migration")
	})

	t.Run("MakeMigrationsTests/test_makemigrations_non_interactive_not_null_addition", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		m1 := migrations.NewMigration("migrations", "0001_initial", &migrations.CreateModel{
			Name: "SillyModel", Fields: []migrations.FieldState{cmdAutoPK("id"), cmdBoolField("silly_field", false)},
		})
		ps := migrations.NewProjectState()
		ps.AddModel(migrations.NewModelState("migrations", "SillyModel", []migrations.FieldState{
			cmdAutoPK("id"),
			cmdBoolField("silly_field", false),
			{Name: "silly_int", Attname: "silly_int", Column: "silly_int", Type: "IntegerField"},
		}, migrations.ModelOptions{}))

		cmdEnv, stdout, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Dir: seedTempMigDir(t, true, m1), Migrations: []*migrations.Migration{m1}},
		})
		cmdEnv.ProjectState = ps
		err := cmdEnv.MakeMigrations(ctx, migrations.MakeMigrationsOptions{AppLabels: []string{"migrations"}, NoInput: true})
		assertCmdExit(t, err, 3)
		assertSubstr(t, stdout.String(),
			"Field 'silly_int' on model 'sillymodel' not migrated: it is impossible to add a non-nullable field without specifying a default.",
		)
	})

	t.Run("MakeMigrationsTests/test_makemigrations_interactive_not_null_addition", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		migs := fixtureTestMigrations("migrations")
		dir := seedTempMigDir(t, true, migs...)
		ps := migrations.NewProjectState()
		ps.AddModel(migrations.NewModelState("migrations", "Author", []migrations.FieldState{
			cmdAutoPK("id"),
			cmdBoolField("silly_field", false),
		}, migrations.ModelOptions{}))
		// Exact model has silly_field added as NOT NULL without default on Author
		ps.Models[migrations.ModelKey{App: "migrations", Model: "author"}].Fields[1].HasDefault = false
		ps.Models[migrations.ModelKey{App: "migrations", Model: "author"}].Fields[1].Default = nil

		inputMsg := "It is impossible to add a non-nullable field 'silly_field' to author without specifying a default. This is because the database needs something to populate existing rows.\n" +
			"Please select a fix:\n" +
			" 1) Provide a one-off default now (will be set on all existing rows with a null value for this column)\n" +
			" 2) Quit and manually define a default value in models.py."

		// 2 - quit
		cmdEnv, stdout, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Dir: dir, Migrations: migs},
		})
		cmdEnv.ProjectState = ps
		cmdEnv.Stdin = strings.NewReader("2\n")
		err := cmdEnv.MakeMigrations(ctx, migrations.MakeMigrationsOptions{AppLabels: []string{"migrations"}})
		assertCmdExit(t, err, 3)
		assertSubstr(t, stdout.String(), inputMsg)

		// 1 - provide default
		stdout.Reset()
		cmdEnv.Stdin = strings.NewReader("1\n1\n")
		ormtest.AssertNoError(t, cmdEnv.MakeMigrations(ctx, migrations.MakeMigrationsOptions{AppLabels: []string{"migrations"}}))
		out := stdout.String()
		assertSubstr(t, out, inputMsg)
		assertSubstr(t, out, "Please enter the default value as valid Python.")
		assertSubstr(t, out, "The datetime and django.utils.timezone modules are available, so it is possible to provide e.g. timezone.now as a value")
		assertSubstr(t, out, "Type 'exit' to exit this prompt")
	})

	t.Run("MakeMigrationsTests/test_makemigrations_non_interactive_not_null_alteration", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		migs := fixtureTestMigrations("migrations")
		dir := seedTempMigDir(t, true, migs...)
		ps := migrations.NewProjectState()
		ps.AddModel(migrations.NewModelState("migrations", "Author", []migrations.FieldState{
			cmdAutoPK("id"),
			cmdCharField("name", 255),
			cmdSlugField("slug", false),
			cmdIntField("age", 0),
		}, migrations.ModelOptions{}))

		cmdEnv, stdout, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Dir: dir, Migrations: migs},
		})
		cmdEnv.ProjectState = ps
		ormtest.AssertNoError(t, cmdEnv.MakeMigrations(ctx, migrations.MakeMigrationsOptions{
			AppLabels: []string{"migrations"}, NoInput: true,
		}))
		assertSubstr(t, stdout.String(), "Alter field slug on author")
		assertSubstr(t, stdout.String(), "Field 'slug' on model 'author' given a default of NOT PROVIDED and must be corrected.")
	})

	t.Run("MakeMigrationsTests/test_makemigrations_interactive_not_null_alteration", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		migs := fixtureTestMigrations("migrations")
		dir := seedTempMigDir(t, true, migs...)
		ps := migrations.NewProjectState()
		ps.AddModel(migrations.NewModelState("migrations", "Author", []migrations.FieldState{
			cmdAutoPK("id"),
			cmdSlugField("slug", false),
		}, migrations.ModelOptions{}))

		inputMsg := "It is impossible to change a nullable field 'slug' on author to non-nullable without providing a default. This is because the database needs something to populate existing rows.\n" +
			"Please select a fix:\n" +
			" 1) Provide a one-off default now (will be set on all existing rows with a null value for this column)\n" +
			" 2) Ignore for now. Existing rows that contain NULL values will have to be handled manually, for example with a RunPython or RunSQL operation.\n" +
			" 3) Quit and manually define a default value in models.py."

		cmdEnv, stdout, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Dir: dir, Migrations: migs},
		})
		cmdEnv.ProjectState = ps
		// No message if --dry-run
		ormtest.AssertNoError(t, cmdEnv.MakeMigrations(ctx, migrations.MakeMigrationsOptions{AppLabels: []string{"migrations"}, DryRun: true}))
		assertNotSubstr(t, stdout.String(), inputMsg)

		// 3 - quit
		stdout.Reset()
		cmdEnv.Stdin = strings.NewReader("3\n")
		err := cmdEnv.MakeMigrations(ctx, migrations.MakeMigrationsOptions{AppLabels: []string{"migrations"}})
		assertCmdExit(t, err, 3)
		assertSubstr(t, stdout.String(), inputMsg)

		// 1 - provide default
		stdout.Reset()
		cmdEnv.Stdin = strings.NewReader("1\n1\n")
		ormtest.AssertNoError(t, cmdEnv.MakeMigrations(ctx, migrations.MakeMigrationsOptions{AppLabels: []string{"migrations"}}))
		out := stdout.String()
		assertSubstr(t, out, inputMsg)
		assertSubstr(t, out, "Please enter the default value as valid Python.")
		assertSubstr(t, out, "The datetime and django.utils.timezone modules are available, so it is possible to provide e.g. timezone.now as a value")
		assertSubstr(t, out, "Type 'exit' to exit this prompt")
	})

	t.Run("MakeMigrationsTests/test_makemigrations_non_interactive_no_model_rename", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		m1 := migrations.NewMigration("migrations", "0001_initial", &migrations.CreateModel{
			Name: "SillyModel", Fields: []migrations.FieldState{cmdAutoPK("id"), cmdBoolField("silly_field", false)},
		})
		ps := migrations.NewProjectState()
		ps.AddModel(migrations.NewModelState("migrations", "RenamedModel", []migrations.FieldState{cmdAutoPK("id"), cmdBoolField("silly_field", false)}, migrations.ModelOptions{}))
		cmdEnv, stdout, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Dir: seedTempMigDir(t, true, m1), Migrations: []*migrations.Migration{m1}},
		})
		cmdEnv.ProjectState = ps
		ormtest.AssertNoError(t, cmdEnv.MakeMigrations(ctx, migrations.MakeMigrationsOptions{AppLabels: []string{"migrations"}, NoInput: true}))
		assertSubstr(t, stdout.String(), "Delete model SillyModel")
		assertSubstr(t, stdout.String(), "Create model RenamedModel")
	})

	t.Run("MakeMigrationsTests/test_makemigrations_non_interactive_no_field_rename", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		m1 := migrations.NewMigration("migrations", "0001_initial", &migrations.CreateModel{
			Name: "SillyModel", Fields: []migrations.FieldState{cmdAutoPK("id"), cmdBoolField("silly_field", false)},
		})
		ps := migrations.NewProjectState()
		ps.AddModel(migrations.NewModelState("migrations", "SillyModel", []migrations.FieldState{cmdAutoPK("id"), cmdBoolField("silly_rename", false)}, migrations.ModelOptions{}))
		cmdEnv, stdout, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Dir: seedTempMigDir(t, true, m1), Migrations: []*migrations.Migration{m1}},
		})
		cmdEnv.ProjectState = ps
		ormtest.AssertNoError(t, cmdEnv.MakeMigrations(ctx, migrations.MakeMigrationsOptions{AppLabels: []string{"migrations"}, NoInput: true}))
		assertSubstr(t, stdout.String(), "Remove field silly_field from sillymodel")
		assertSubstr(t, stdout.String(), "Add field silly_rename to sillymodel")
	})

	t.Run("MakeMigrationsTests/test_makemigrations_model_rename_interactive", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		m1 := migrations.NewMigration("migrations", "0001_initial", &migrations.CreateModel{
			Name: "SillyModel", Fields: []migrations.FieldState{cmdAutoPK("id"), cmdBoolField("silly_field", false)},
		})
		ps := migrations.NewProjectState()
		ps.AddModel(migrations.NewModelState("migrations", "RenamedModel", []migrations.FieldState{cmdAutoPK("id"), cmdBoolField("silly_field", false)}, migrations.ModelOptions{}))
		cmdEnv, stdout, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Dir: seedTempMigDir(t, true, m1), Migrations: []*migrations.Migration{m1}},
		})
		cmdEnv.ProjectState = ps
		cmdEnv.Stdin = strings.NewReader("Y\n")
		ormtest.AssertNoError(t, cmdEnv.MakeMigrations(ctx, migrations.MakeMigrationsOptions{AppLabels: []string{"migrations"}}))
		assertSubstr(t, stdout.String(), "Rename model SillyModel to RenamedModel")
	})

	t.Run("MakeMigrationsTests/test_makemigrations_field_rename_interactive", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		m1 := migrations.NewMigration("migrations", "0001_initial", &migrations.CreateModel{
			Name: "SillyModel", Fields: []migrations.FieldState{cmdAutoPK("id"), cmdBoolField("silly_field", false)},
		})
		ps := migrations.NewProjectState()
		ps.AddModel(migrations.NewModelState("migrations", "SillyModel", []migrations.FieldState{cmdAutoPK("id"), cmdBoolField("silly_rename", false)}, migrations.ModelOptions{}))
		cmdEnv, stdout, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Dir: seedTempMigDir(t, true, m1), Migrations: []*migrations.Migration{m1}},
		})
		cmdEnv.ProjectState = ps
		cmdEnv.Stdin = strings.NewReader("Y\n")
		ormtest.AssertNoError(t, cmdEnv.MakeMigrations(ctx, migrations.MakeMigrationsOptions{AppLabels: []string{"migrations"}}))
		assertSubstr(t, stdout.String(), "Rename field silly_field on sillymodel to silly_rename")
	})

	t.Run("MakeMigrationsTests/test_makemigrations_handle_merge", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		migs := fixtureTestMigrationsConflict("migrations")
		dir := seedTempMigDir(t, true, migs...)
		cmdEnv, stdout, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Dir: dir, Migrations: migs},
		})
		ormtest.AssertNoError(t, cmdEnv.MakeMigrations(ctx, migrations.MakeMigrationsOptions{
			AppLabels: []string{"migrations"}, Name: "merge", Merge: true, NoInput: true,
		}))
		if _, err := os.Stat(filepath.Join(dir, "0003_merge.py")); err != nil {
			t.Fatalf("expected 0003_merge.py: %v", err)
		}
		out := stdout.String()
		assertSubstr(t, out, "Merging migrations")
		assertSubstr(t, out, "Branch 0002_second")
		assertSubstr(t, out, "Branch 0002_conflicting_second")
		assertSubstr(t, out, "Created new merge migration")
	})

	t.Run("MakeMigrationsTests/test_makemigration_merge_dry_run", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		migs := fixtureTestMigrationsConflict("migrations")
		dir := seedTempMigDir(t, true, migs...)
		cmdEnv, stdout, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Dir: dir, Migrations: migs},
		})
		ormtest.AssertNoError(t, cmdEnv.MakeMigrations(ctx, migrations.MakeMigrationsOptions{
			AppLabels: []string{"migrations"}, Name: "merge", DryRun: true, Merge: true, NoInput: true,
		}))
		if _, err := os.Stat(filepath.Join(dir, "0003_merge.py")); !os.IsNotExist(err) {
			t.Fatal("did not expect 0003_merge.py in dry-run")
		}
		out := stdout.String()
		assertSubstr(t, out, "Merging migrations")
		assertSubstr(t, out, "Branch 0002_second")
		assertSubstr(t, out, "Branch 0002_conflicting_second")
		assertNotSubstr(t, out, "Created new merge migration")
	})

	t.Run("MakeMigrationsTests/test_makemigration_merge_dry_run_verbosity_3", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		migs := fixtureTestMigrationsConflict("migrations")
		dir := seedTempMigDir(t, true, migs...)
		cmdEnv, stdout, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Dir: dir, Migrations: migs},
		})
		ormtest.AssertNoError(t, cmdEnv.MakeMigrations(ctx, migrations.MakeMigrationsOptions{
			AppLabels: []string{"migrations"}, Name: "merge", DryRun: true, Merge: true, NoInput: true, Verbosity: cmdIntPtr(3),
		}))
		if _, err := os.Stat(filepath.Join(dir, "0003_merge.py")); !os.IsNotExist(err) {
			t.Fatal("did not expect 0003_merge.py in dry-run")
		}
		out := stdout.String()
		assertSubstr(t, out, "Merging migrations")
		assertSubstr(t, out, "Branch 0002_second")
		assertSubstr(t, out, "Branch 0002_conflicting_second")
		assertNotSubstr(t, out, "Created new merge migration")
		assertSubstr(t, out, "class Migration(migrations.Migration):")
		assertSubstr(t, out, "dependencies = [")
		assertSubstr(t, out, "('migrations', '0002_second')")
		assertSubstr(t, out, "('migrations', '0002_conflicting_second')")
		assertSubstr(t, out, "operations = [")
		assertSubstr(t, out, "]")
	})

	t.Run("MakeMigrationsTests/test_makemigrations_dry_run", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		m1 := migrations.NewMigration("migrations", "0001_initial", &migrations.CreateModel{
			Name: "SillyModel", Fields: []migrations.FieldState{cmdAutoPK("id"), cmdBoolField("silly_field", false)},
		})
		ps := migrations.NewProjectState()
		ps.AddModel(migrations.NewModelState("migrations", "SillyModel", []migrations.FieldState{
			cmdAutoPK("id"),
			cmdBoolField("silly_field", false),
			{Name: "silly_date", Attname: "silly_date", Column: "silly_date", Type: "DateField"},
			{Name: "silly_auto_now", Attname: "silly_auto_now", Column: "silly_auto_now", Type: "DateTimeField", AutoNowAdd: true},
		}, migrations.ModelOptions{}))
		cmdEnv, stdout, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Dir: seedTempMigDir(t, true, m1), Migrations: []*migrations.Migration{m1}},
		})
		cmdEnv.ProjectState = ps
		ormtest.AssertNoError(t, cmdEnv.MakeMigrations(ctx, migrations.MakeMigrationsOptions{
			AppLabels: []string{"migrations"}, DryRun: true,
		}))
		assertSubstr(t, stdout.String(), "Add field silly_date to sillymodel")
	})

	t.Run("MakeMigrationsTests/test_makemigrations_dry_run_verbosity_3", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		m1 := migrations.NewMigration("migrations", "0001_initial", &migrations.CreateModel{
			Name: "SillyModel", Fields: []migrations.FieldState{cmdAutoPK("id"), cmdBoolField("silly_field", false)},
		})
		ps := migrations.NewProjectState()
		ps.AddModel(migrations.NewModelState("migrations", "SillyModel", []migrations.FieldState{
			cmdAutoPK("id"),
			cmdBoolField("silly_field", false),
			cmdCharField("silly_char", 100, func(f *migrations.FieldState) { f.HasDefault = true; f.Default = "" }),
		}, migrations.ModelOptions{}))
		cmdEnv, stdout, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Dir: seedTempMigDir(t, true, m1), Migrations: []*migrations.Migration{m1}},
		})
		cmdEnv.ProjectState = ps
		ormtest.AssertNoError(t, cmdEnv.MakeMigrations(ctx, migrations.MakeMigrationsOptions{
			AppLabels: []string{"migrations"}, DryRun: true, Verbosity: cmdIntPtr(3),
		}))
		out := stdout.String()
		assertSubstr(t, out, "+ Add field silly_char to sillymodel")
		assertSubstr(t, out, "class Migration(migrations.Migration):")
		assertSubstr(t, out, "dependencies = [")
		assertSubstr(t, out, "('migrations', '0001_initial'),")
		assertSubstr(t, out, "migrations.AddField(")
		assertSubstr(t, out, "model_name='sillymodel',")
		assertSubstr(t, out, "name='silly_char',")
	})

	t.Run("MakeMigrationsTests/test_makemigrations_scriptable", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		dir := seedTempMigDir(t, true)
		cmdEnv, stdout, stderr := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Dir: dir},
		})
		cmdEnv.ProjectState = defaultMigrationsAppProjectState()
		ormtest.AssertNoError(t, cmdEnv.MakeMigrations(ctx, migrations.MakeMigrationsOptions{
			AppLabels: []string{"migrations"}, Scriptable: true,
		}))
		initialFile := filepath.Join(dir, "0001_initial.py")
		assertEqStr(t, stdout.String(), initialFile+"\n")
		assertSubstr(t, stderr.String(), "    + Create model ModelWithCustomBase\n")
	})

	t.Run("MakeMigrationsTests/test_makemigrations_scriptable_merge", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		migs := fixtureTestMigrationsConflict("migrations")
		dir := seedTempMigDir(t, true, migs...)
		cmdEnv, stdout, stderr := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Dir: dir, Migrations: migs},
		})
		cmdEnv.Stdin = strings.NewReader("Y\n")
		ormtest.AssertNoError(t, cmdEnv.MakeMigrations(ctx, migrations.MakeMigrationsOptions{
			AppLabels: []string{"migrations"}, Merge: true, Name: "merge", Scriptable: true,
		}))
		mergeFile := filepath.Join(dir, "0003_merge.py")
		assertEqStr(t, stdout.String(), mergeFile+"\n")
		assertSubstr(t, stderr.String(), "Created new merge migration "+mergeFile)
	})

	t.Run("MakeMigrationsTests/test_makemigrations_failure_to_format_code", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		dir := seedTempMigDir(t, true)
		cmdEnv, _, stderr := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Dir: dir},
		})
		cmdEnv.ProjectState = defaultMigrationsAppProjectState()
		cmdEnv.RunFormattersFn = func(paths []string, stderr io.Writer) {
			_, _ = io.WriteString(stderr, "Formatters failed to launch\n")
		}
		ormtest.AssertNoError(t, cmdEnv.MakeMigrations(ctx, migrations.MakeMigrationsOptions{AppLabels: []string{"migrations"}}))
		assertSubstr(t, stderr.String(), "Formatters failed to launch")
	})

	t.Run("MakeMigrationsTests/test_merge_makemigrations_failure_to_format_code", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		dir := seedTempMigDir(t, true)
		cmdEnv, _, stderr := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Dir: dir},
		})
		cmdEnv.RunFormattersFn = func(paths []string, stderr io.Writer) {
			_, _ = io.WriteString(stderr, "Formatters failed to launch\n")
		}
		ormtest.AssertNoError(t, cmdEnv.MakeMigrations(ctx, migrations.MakeMigrationsOptions{
			AppLabels: []string{"migrations"}, Empty: true,
		}))
		assertSubstr(t, stderr.String(), "Formatters failed to launch")

		stderr.Reset()
		migs := fixtureTestMigrationsConflict("migrations")
		dir2 := seedTempMigDir(t, true, migs...)
		cmdEnv.MigrationModules["migrations"] = migrations.MigrationModuleSpec{Dir: dir2, Migrations: migs}
		ormtest.AssertNoError(t, cmdEnv.MakeMigrations(ctx, migrations.MakeMigrationsOptions{
			AppLabels: []string{"migrations"}, Merge: true, NoInput: true,
		}))
		assertSubstr(t, stderr.String(), "Formatters failed to launch")
	})

	t.Run("MakeMigrationsTests/test_makemigrations_migrations_modules_path_not_exist", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		base := t.TempDir()
		migDir := filepath.Join(base, "test_migrations_path_doesnt_exist", "foo", "bar")
		ps := migrations.NewProjectState()
		ps.AddModel(migrations.NewModelState("migrations", "SillyModel", []migrations.FieldState{
			cmdAutoPK("id"), cmdBoolField("silly_field", false),
		}, migrations.ModelOptions{}))
		cmdEnv, stdout, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Module: "migrations.test_migrations_path_doesnt_exist.foo.bar"},
		})
		cmdEnv.AppBaseDirs = map[string]string{"migrations": base}
		cmdEnv.ProjectState = ps
		ormtest.AssertNoError(t, cmdEnv.MakeMigrations(ctx, migrations.MakeMigrationsOptions{AppLabels: []string{"migrations"}}))
		if _, err := os.Stat(filepath.Join(migDir, "0001_initial.py")); err != nil {
			t.Fatalf("expected 0001_initial.py at %s: %v", migDir, err)
		}
		assertSubstr(t, stdout.String(), "+ Create model SillyModel")
	})

	t.Run("MakeMigrationsTests/test_makemigrations_migrations_modules_nonexistent_toplevel_package", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		cmdEnv, _, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Module: "some.nonexistent.path"},
		})
		err := cmdEnv.MakeMigrations(ctx, migrations.MakeMigrationsOptions{
			AppLabels: []string{"migrations"}, Empty: true, Verbosity: cmdIntPtr(0),
		})
		if err == nil || !strings.Contains(err.Error(), "Could not locate an appropriate location to create migrations package some.nonexistent.path. Make sure the toplevel package exists and can be imported.") {
			t.Fatalf("expected package error, got %v", err)
		}
	})

	t.Run("MakeMigrationsTests/test_makemigrations_interactive_by_default", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		migs := fixtureTestMigrationsConflict("migrations")
		dir := seedTempMigDir(t, true, migs...)
		cmdEnv, stdout, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Dir: dir, Migrations: migs},
		})
		cmdEnv.Stdin = strings.NewReader("N\n")
		ormtest.AssertNoError(t, cmdEnv.MakeMigrations(ctx, migrations.MakeMigrationsOptions{
			AppLabels: []string{"migrations"}, Name: "merge", Merge: true,
		}))
		if _, err := os.Stat(filepath.Join(dir, "0003_merge.py")); !os.IsNotExist(err) {
			t.Fatal("did not expect 0003_merge.py when interactive prompt gets N")
		}
		assertNotSubstr(t, stdout.String(), "Created new merge migration")
	})

	t.Run("MakeMigrationsTests/test_makemigrations_unspecified_app_with_conflict_no_merge", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		cmdEnv, _, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations":                    {Migrations: fixtureTestMigrationsNoChanges()},
			"unspecified_app_with_conflict": {Migrations: fixtureTestMigrationsConflict("unspecified_app_with_conflict")},
		}, "migrations", "unspecified_app_with_conflict")
		cmdEnv.ProjectState = defaultMigrationsAppProjectState()
		ormtest.AssertNoError(t, cmdEnv.MakeMigrations(ctx, migrations.MakeMigrationsOptions{
			AppLabels: []string{"migrations"}, Merge: false, Verbosity: cmdIntPtr(0),
		}))
	})

	t.Run("MakeMigrationsTests/test_makemigrations_unspecified_app_with_conflict_merge", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		mApp := migrations.NewMigration("migrated_app", "0001_initial", fixtureTestMigrations("migrated_app")[0].Operations[:2]...)
		dir := seedTempMigDir(t, true, mApp)
		cmdEnv, stdout, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrated_app":                  {Dir: dir, Migrations: []*migrations.Migration{mApp}},
			"unspecified_app_with_conflict": {Migrations: fixtureTestMigrationsConflict("unspecified_app_with_conflict")},
		}, "migrated_app", "unspecified_app_with_conflict")
		cmdEnv.Stdin = strings.NewReader("y\n")
		ormtest.AssertNoError(t, cmdEnv.MakeMigrations(ctx, migrations.MakeMigrationsOptions{
			AppLabels: []string{"migrated_app"}, Name: "merge", Merge: true,
		}))
		if _, err := os.Stat(filepath.Join(dir, "0003_merge.py")); !os.IsNotExist(err) {
			t.Fatal("did not expect 0003_merge.py")
		}
		assertSubstr(t, stdout.String(), "No conflicts detected to merge.")
	})

	t.Run("MakeMigrationsTests/test_makemigrations_merge_dont_output_dependency_operations", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		migs := fixtureTestMigrationsConflict("conflicting_app_with_dependencies")
		migs[1].Dependencies = append(migs[1].Dependencies, migrations.MigrationKey{App: "migrated_app", Name: "0001_initial"})
		mDep := migrations.NewMigration("migrated_app", "0001_initial", fixtureTestMigrations("migrated_app")[0].Operations[:2]...)

		cmdEnv, stdout, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrated_app":                      {Migrations: []*migrations.Migration{mDep}},
			"conflicting_app_with_dependencies": {Migrations: migs},
		}, "migrated_app", "conflicting_app_with_dependencies")
		cmdEnv.Stdin = strings.NewReader("N\n")
		ormtest.AssertNoError(t, cmdEnv.MakeMigrations(ctx, migrations.MakeMigrationsOptions{
			AppLabels: []string{"conflicting_app_with_dependencies"}, Merge: true,
		}))
		assertEqStr(t, strings.ToLower(stdout.String()),
			"merging conflicting_app_with_dependencies\n"+
				"  branch 0002_conflicting_second\n"+
				"    + create model something\n"+
				"  branch 0002_second\n"+
				"    - delete model tribble\n"+
				"    - remove field silly_field from author\n"+
				"    + add field rating to author\n"+
				"    + create model book\n"+
				"\n"+
				"merging will only work if the operations printed above do not conflict\n"+
				"with each other (working on different fields or models)\n"+
				"should these migration branches be merged? [y/n] ",
		)
	})

	t.Run("MakeMigrationsTests/test_makemigrations_with_custom_name", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		dir := seedTempMigDir(t, true)
		cmdEnv, _, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Dir: dir},
		})
		cmdEnv.ProjectState = defaultMigrationsAppProjectState()

		ormtest.AssertNoError(t, cmdEnv.MakeMigrations(ctx, migrations.MakeMigrationsOptions{
			AppLabels: []string{"migrations"}, Verbosity: cmdIntPtr(0), Name: "my_initial_migration",
		}))
		b1, err := os.ReadFile(filepath.Join(dir, "0001_my_initial_migration.py"))
		ormtest.AssertNoError(t, err)
		assertSubstr(t, strings.ReplaceAll(string(b1), " ", ""), "dependencies=[\n]")

		ormtest.AssertNoError(t, cmdEnv.MakeMigrations(ctx, migrations.MakeMigrationsOptions{
			AppLabels: []string{"migrations"}, Verbosity: cmdIntPtr(0), Name: "my_custom_migration", Empty: true,
		}))
		b2, err := os.ReadFile(filepath.Join(dir, "0002_my_custom_migration.py"))
		ormtest.AssertNoError(t, err)
		compact2 := strings.ReplaceAll(string(b2), " ", "")
		assertSubstr(t, compact2, "dependencies=[\n('migrations','0001_my_initial_migration'),\n]")
		assertSubstr(t, compact2, "operations=[\n]")
	})

	t.Run("MakeMigrationsTests/test_makemigrations_with_invalid_custom_name", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		cmdEnv, _, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{"migrations": {}})
		err := cmdEnv.MakeMigrations(ctx, migrations.MakeMigrationsOptions{
			AppLabels: []string{"migrations"}, Name: "invalid name", Empty: true,
		})
		assertCmdErrContains(t, err, "The migration name must be a valid Python identifier.")
	})

	t.Run("MakeMigrationsTests/test_makemigrations_check_with_changes", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		dir := seedTempMigDir(t, true)
		cmdEnv, stdout, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Dir: dir},
		})
		cmdEnv.ProjectState = defaultMigrationsAppProjectState()
		err := cmdEnv.MakeMigrations(ctx, migrations.MakeMigrationsOptions{
			AppLabels: []string{"migrations"}, Check: true,
		})
		assertCmdExit(t, err, 1)
		entries, rerr := os.ReadDir(dir)
		ormtest.AssertNoError(t, rerr)
		if len(entries) != 1 || entries[0].Name() != "__init__.py" {
			t.Fatalf("expected only __init__.py in dir, got %v", entries)
		}
		assertSubstr(t, stdout.String(), "Migrations for 'migrations':")
	})

	t.Run("MakeMigrationsTests/test_makemigrations_check_no_changes", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		cmdEnv, stdout, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Migrations: fixtureTestMigrationsNoChanges()},
		})
		cmdEnv.ProjectState = defaultMigrationsAppProjectState()
		ormtest.AssertNoError(t, cmdEnv.MakeMigrations(ctx, migrations.MakeMigrationsOptions{
			AppLabels: []string{"migrations"}, Check: true,
		}))
		assertEqStr(t, stdout.String(), "No changes detected in app 'migrations'\n")
	})

	t.Run("MakeMigrationsTests/test_makemigrations_migration_path_output", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		dir := seedTempMigDir(t, true)
		cmdEnv, stdout, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Dir: dir},
		})
		ps := defaultMigrationsAppProjectState()
		ps.AddModel(unicodeModelState())
		cmdEnv.ProjectState = ps
		ormtest.AssertNoError(t, cmdEnv.MakeMigrations(ctx, migrations.MakeMigrationsOptions{AppLabels: []string{"migrations"}}))
		assertSubstr(t, stdout.String(), filepath.Join(dir, "0001_initial.py"))
	})

	t.Run("MakeMigrationsTests/test_makemigrations_migration_path_output_valueerror", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		dir := seedTempMigDir(t, true)
		cmdEnv, stdout, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Dir: dir},
		})
		cmdEnv.ProjectState = defaultMigrationsAppProjectState()
		ormtest.AssertNoError(t, cmdEnv.MakeMigrations(ctx, migrations.MakeMigrationsOptions{AppLabels: []string{"migrations"}}))
		assertSubstr(t, stdout.String(), filepath.Join(dir, "0001_initial.py"))
	})

	t.Run("MakeMigrationsTests/test_makemigrations_inconsistent_history", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		rec := migrations.NewMigrationRecorder(dbEnv.db)
		ormtest.AssertNoError(t, rec.RecordApplied(ctx, "migrations", "0002_second"))
		cmdEnv, _, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Migrations: fixtureTestMigrations("migrations")},
		})
		cmdEnv.ProjectState = defaultMigrationsAppProjectState()
		err := cmdEnv.MakeMigrations(ctx, migrations.MakeMigrationsOptions{})
		if err == nil || !strings.Contains(err.Error(), "Migration migrations.0002_second is applied before its dependency migrations.0001_initial") {
			t.Fatalf("expected InconsistentMigrationHistoryError, got %v", err)
		}
	})

	t.Run("MakeMigrationsTests/test_makemigrations_inconsistent_history_db_failure", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		cmdEnv, _, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Dir: seedTempMigDir(t, true)},
		})
		cmdEnv.ProjectState = defaultMigrationsAppProjectState()
		cmdEnv.CheckConsistentHistoryHook = func(ctx context.Context, loader *migrations.MigrationLoader, db *conn.DB) error {
			return dberr.NewOperationalError("could not connect to server", nil)
		}
		var warnings []string
		cmdEnv.RuntimeWarningFn = func(msg string) {
			warnings = append(warnings, msg)
		}
		ormtest.AssertNoError(t, cmdEnv.MakeMigrations(ctx, migrations.MakeMigrationsOptions{Verbosity: cmdIntPtr(0)}))
		if len(warnings) != 1 || warnings[0] != "Got an error checking a consistent migration history performed for database connection 'default': could not connect to server" {
			t.Fatalf("unexpected warnings: %v", warnings)
		}
	})

	t.Run("MakeMigrationsTests/test_makemigrations_auto_now_add_interactive", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		m1 := migrations.NewMigration("migrations", "0001_initial", &migrations.CreateModel{
			Name: "Entry", Fields: []migrations.FieldState{cmdAutoPK("id"), cmdCharField("title", 255)},
		})
		ps := migrations.NewProjectState()
		ps.AddModel(migrations.NewModelState("migrations", "Entry", []migrations.FieldState{
			cmdAutoPK("id"),
			cmdCharField("title", 255),
			{Name: "creation_date", Attname: "creation_date", Column: "creation_date", Type: "DateTimeField", AutoNowAdd: true},
		}, migrations.ModelOptions{}))

		inputMsg := "It is impossible to add the field 'creation_date' with 'auto_now_add=True' to entry without providing a default. This is because the database needs something to populate existing rows.\n" +
			" 1) Provide a one-off default now which will be set on all existing rows\n" +
			" 2) Quit and manually define a default value in models.py."

		cmdEnv, stdout, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Dir: seedTempMigDir(t, true, m1), Migrations: []*migrations.Migration{m1}},
		})
		cmdEnv.ProjectState = ps
		cmdEnv.Stdin = strings.NewReader("1\n1\n")
		ormtest.AssertNoError(t, cmdEnv.MakeMigrations(ctx, migrations.MakeMigrationsOptions{AppLabels: []string{"migrations"}}))
		out := stdout.String()
		assertSubstr(t, out, inputMsg)
		assertSubstr(t, out, "Please enter the default value as valid Python.")
		assertSubstr(t, out, "Accept the default 'timezone.now' by pressing 'Enter' or provide another value.")
		assertSubstr(t, out, "Type 'exit' to exit this prompt")
		assertSubstr(t, out, "Add field creation_date to entry")
	})

	t.Run("MakeMigrationsTests/test_makemigrations_auto_now_add_interactive_quit", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		migs := fixtureTestMigrations("migrations")
		ps := migrations.NewProjectState()
		ps.AddModel(migrations.NewModelState("migrations", "Author", []migrations.FieldState{
			cmdAutoPK("id"),
			{Name: "publishing_date", Attname: "publishing_date", Column: "publishing_date", Type: "DateField", AutoNowAdd: true},
		}, migrations.ModelOptions{}))
		cmdEnv, _, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Dir: seedTempMigDir(t, true, migs...), Migrations: migs},
		})
		cmdEnv.ProjectState = ps
		cmdEnv.Stdin = strings.NewReader("2\n")
		err := cmdEnv.MakeMigrations(ctx, migrations.MakeMigrationsOptions{AppLabels: []string{"migrations"}})
		assertCmdExit(t, err, 3)
	})

	t.Run("MakeMigrationsTests/test_makemigrations_non_interactive_auto_now_add_addition", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		m1 := migrations.NewMigration("migrations", "0001_initial", &migrations.CreateModel{
			Name: "Entry", Fields: []migrations.FieldState{cmdAutoPK("id"), cmdCharField("title", 255)},
		})
		ps := migrations.NewProjectState()
		ps.AddModel(migrations.NewModelState("migrations", "Entry", []migrations.FieldState{
			cmdAutoPK("id"),
			{Name: "creation_date", Attname: "creation_date", Column: "creation_date", Type: "DateTimeField", AutoNowAdd: true},
		}, migrations.ModelOptions{}))
		cmdEnv, stdout, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Dir: seedTempMigDir(t, true, m1), Migrations: []*migrations.Migration{m1}},
		})
		cmdEnv.ProjectState = ps
		err := cmdEnv.MakeMigrations(ctx, migrations.MakeMigrationsOptions{AppLabels: []string{"migrations"}, NoInput: true})
		assertCmdExit(t, err, 3)
		assertSubstr(t, stdout.String(),
			"Field 'creation_date' on model 'entry' not migrated: it is impossible to add a field with 'auto_now_add=True' without specifying a default.",
		)
	})

	t.Run("MakeMigrationsTests/test_makemigrations_interactive_unique_callable_default_addition", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		migs := fixtureTestMigrations("migrations")
		ps := migrations.NewProjectState()
		ps.AddModel(migrations.NewModelState("migrations", "Book", []migrations.FieldState{
			cmdAutoPK("id"),
			{
				Name: "created", Attname: "created", Column: "created", Type: "DateTimeField", Unique: true,
				HasDefault: true, DefaultCallableName: "now",
				Default: migrations.FunctionRef{Module: "django.utils.timezone", Qualname: "now"},
			},
		}, migrations.ModelOptions{}))

		inputMsg := "Callable default on unique field book.created will not generate unique values upon migrating.\n" +
			"Please choose how to proceed:\n" +
			" 1) Continue making this migration as the first step in writing a manual migration to generate unique values described here: https://docs.djangoproject.com/en/5.2/howto/writing-migrations/#migrations-that-add-unique-fields.\n" +
			" 2) Quit and edit field options in models.py.\n"

		// 2 - quit
		cmdEnv, stdout, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Dir: seedTempMigDir(t, true, migs...), Migrations: migs},
		})
		cmdEnv.ProjectState = ps
		cmdEnv.Stdin = strings.NewReader("2\n")
		err := cmdEnv.MakeMigrations(ctx, migrations.MakeMigrationsOptions{AppLabels: []string{"migrations"}})
		assertCmdExit(t, err, 3)
		assertSubstr(t, stdout.String(), inputMsg)
		assertNotSubstr(t, stdout.String(), "Add field created to book")

		// 1 - continue
		stdout.Reset()
		cmdEnv.MigrationModules["migrations"] = migrations.MigrationModuleSpec{Dir: seedTempMigDir(t, true, migs...), Migrations: migs}
		cmdEnv.Stdin = strings.NewReader("1\n")
		ormtest.AssertNoError(t, cmdEnv.MakeMigrations(ctx, migrations.MakeMigrationsOptions{AppLabels: []string{"migrations"}}))
		assertSubstr(t, stdout.String(), inputMsg)
		assertSubstr(t, stdout.String(), "Add field created to book")
	})

	t.Run("MakeMigrationsTests/test_makemigrations_non_interactive_unique_callable_default_addition", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		migs := fixtureTestMigrations("migrations")
		ps := migrations.NewProjectState()
		ps.AddModel(migrations.NewModelState("migrations", "Book", []migrations.FieldState{
			cmdAutoPK("id"),
			{
				Name: "created", Attname: "created", Column: "created", Type: "DateTimeField", Unique: true,
				HasDefault: true, DefaultCallableName: "now",
				Default: migrations.FunctionRef{Module: "django.utils.timezone", Qualname: "now"},
			},
		}, migrations.ModelOptions{}))
		cmdEnv, stdout, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Dir: seedTempMigDir(t, true, migs...), Migrations: migs},
		})
		cmdEnv.ProjectState = ps
		ormtest.AssertNoError(t, cmdEnv.MakeMigrations(ctx, migrations.MakeMigrationsOptions{
			AppLabels: []string{"migrations"}, NoInput: true,
		}))
		assertSubstr(t, stdout.String(), "Add field created to book")
	})

	t.Run("MakeMigrationsTests/test_makemigrations_continues_number_sequence_after_squash", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		migs := fixtureTestMigrationsSquashed("migrations")
		dir := seedTempMigDir(t, true, migs...)
		cmdEnv, stdout, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Dir: dir, Migrations: migs},
		})
		ormtest.AssertNoError(t, cmdEnv.MakeMigrations(ctx, migrations.MakeMigrationsOptions{
			AppLabels: []string{"migrations"}, NoInput: true, Empty: true,
		}))
		assertSubstr(t, stdout.String(), "0003_auto")
	})

	t.Run("MakeMigrationsTests/test_makemigrations_update", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		migs := fixtureTestMigrations("migrations")
		dir := seedTempMigDir(t, true, migs...)
		migFile := filepath.Join(dir, "0002_second.py")
		initBytes, err := os.ReadFile(migFile)
		ormtest.AssertNoError(t, err)

		cmdEnv, stdout, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Dir: dir, Migrations: migs},
		})
		cmdEnv.ProjectState = defaultMigrationsAppProjectState()
		cmdEnv.Stdin = strings.NewReader("n\nn\nn\nn\n")
		ormtest.AssertNoError(t, cmdEnv.MakeMigrations(ctx, migrations.MakeMigrationsOptions{
			AppLabels: []string{"migrations"}, Update: true,
		}))
		entries, rerr := os.ReadDir(dir)
		ormtest.AssertNoError(t, rerr)
		for _, ent := range entries {
			if strings.HasPrefix(ent.Name(), "0003") {
				t.Fatalf("did not expect 0003 migration, found %s", ent.Name())
			}
		}
		if _, err := os.Stat(migFile); !os.IsNotExist(err) {
			t.Fatal("expected old 0002_second.py removed")
		}
		newFile := filepath.Join(dir, "0002_delete_tribble_author_rating_modelwithcustombase_and_more.py")
		newBytes, err := os.ReadFile(newFile)
		ormtest.AssertNoError(t, err)
		if string(newBytes) == string(initBytes) {
			t.Fatal("expected updated migration file content to differ")
		}
		assertSubstr(t, stdout.String(), "Deleted "+migFile)
	})

	t.Run("MakeMigrationsTests/test_makemigrations_update_existing_name", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		m1 := migrations.NewMigration("migrations", "0001_initial", &migrations.CreateModel{
			Name: "Entry", Fields: []migrations.FieldState{cmdAutoPK("id"), cmdCharField("title", 255)},
		})
		m1.Initial = cmdBoolPtr(true)
		dir := seedTempMigDir(t, true, m1)
		migFile := filepath.Join(dir, "0001_initial.py")
		initBytes, err := os.ReadFile(migFile)
		ormtest.AssertNoError(t, err)

		cmdEnv, stdout, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Dir: dir, Migrations: []*migrations.Migration{m1}},
		})
		cmdEnv.ProjectState = defaultMigrationsAppProjectState()
		cmdEnv.Stdin = strings.NewReader("n\nn\nn\nn\n")
		ormtest.AssertNoError(t, cmdEnv.MakeMigrations(ctx, migrations.MakeMigrationsOptions{
			AppLabels: []string{"migrations"}, Update: true,
		}))
		if _, err := os.Stat(migFile); !os.IsNotExist(err) {
			t.Fatal("expected 0001_initial.py removed")
		}
		newFile := filepath.Join(dir, "0001_initial_updated.py")
		newBytes, err := os.ReadFile(newFile)
		ormtest.AssertNoError(t, err)
		if string(newBytes) == string(initBytes) {
			t.Fatal("expected content changed")
		}
		assertSubstr(t, stdout.String(), "Deleted "+migFile)
	})

	t.Run("MakeMigrationsTests/test_makemigrations_update_custom_name", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		migs := fixtureTestMigrations("migrations")
		dir := seedTempMigDir(t, true, migs...)
		oldFile := filepath.Join(dir, "0002_second.py")
		initBytes, err := os.ReadFile(oldFile)
		ormtest.AssertNoError(t, err)

		cmdEnv, stdout, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Dir: dir, Migrations: migs},
		})
		cmdEnv.ProjectState = defaultMigrationsAppProjectState()
		ormtest.AssertNoError(t, cmdEnv.MakeMigrations(ctx, migrations.MakeMigrationsOptions{
			AppLabels: []string{"migrations"}, Update: true, Name: "delete_something",
		}))
		if _, err := os.Stat(oldFile); !os.IsNotExist(err) {
			t.Fatal("expected old 0002_second.py deleted")
		}
		newFile := filepath.Join(dir, "0002_delete_something.py")
		newBytes, err := os.ReadFile(newFile)
		ormtest.AssertNoError(t, err)
		if string(newBytes) == string(initBytes) {
			t.Fatal("expected new content")
		}
		assertSubstr(t, stdout.String(), "Deleted "+oldFile)
	})

	t.Run("MakeMigrationsTests/test_makemigrations_update_applied_migration", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		rec := migrations.NewMigrationRecorder(dbEnv.db)
		ormtest.AssertNoError(t, rec.RecordApplied(ctx, "migrations", "0001_initial"))
		ormtest.AssertNoError(t, rec.RecordApplied(ctx, "migrations", "0002_second"))
		cmdEnv, _, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Migrations: fixtureTestMigrations("migrations")},
		})
		cmdEnv.ProjectState = defaultMigrationsAppProjectState()
		err := cmdEnv.MakeMigrations(ctx, migrations.MakeMigrationsOptions{AppLabels: []string{"migrations"}, Update: true})
		assertCmdErrContains(t, err, "Cannot update applied migration 'migrations.0002_second'.")
	})

	t.Run("MakeMigrationsTests/test_makemigrations_update_no_migration", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		cmdEnv, _, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Dir: seedTempMigDir(t, true)},
		})
		cmdEnv.ProjectState = defaultMigrationsAppProjectState()
		err := cmdEnv.MakeMigrations(ctx, migrations.MakeMigrationsOptions{AppLabels: []string{"migrations"}, Update: true})
		assertCmdErrContains(t, err, "App migrations has no migration, cannot update last migration.")
	})

	t.Run("MakeMigrationsTests/test_makemigrations_update_squash_migration", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		cmdEnv, _, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Migrations: fixtureTestMigrationsSquashed("migrations")},
		})
		cmdEnv.ProjectState = defaultMigrationsAppProjectState()
		err := cmdEnv.MakeMigrations(ctx, migrations.MakeMigrationsOptions{AppLabels: []string{"migrations"}, Update: true})
		assertCmdErrContains(t, err, "Cannot update squash migration 'migrations.0001_squashed_0002'.")
	})

	t.Run("MakeMigrationsTests/test_makemigrations_update_manual_porting", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		migs := fixtureTestMigrationsPlan()
		dir := seedTempMigDir(t, true, migs...)
		cmdEnv, stdout, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Dir: dir, Migrations: migs},
		})
		cmdEnv.ProjectState = defaultMigrationsAppProjectState()
		cmdEnv.Stdin = strings.NewReader("n\nn\nn\nn\n")
		ormtest.AssertNoError(t, cmdEnv.MakeMigrations(ctx, migrations.MakeMigrationsOptions{
			AppLabels: []string{"migrations"}, Update: true,
		}))
		prevFile := filepath.Join(dir, "0005_fifth.py")
		if _, err := os.Stat(prevFile); err != nil {
			t.Fatalf("expected 0005_fifth.py kept: %v", err)
		}
		entries, rerr := os.ReadDir(dir)
		ormtest.AssertNoError(t, rerr)
		updatedFile := ""
		for _, ent := range entries {
			if strings.HasPrefix(ent.Name(), "0005_auto") {
				updatedFile = filepath.Join(dir, ent.Name())
				break
			}
		}
		if updatedFile == "" {
			t.Fatalf("expected 0005_auto*.py created in %s", dir)
		}
		assertSubstr(t, stdout.String(),
			fmt.Sprintf("Updated migration %s requires manual porting.\nPrevious migration %s was kept and must be deleted after porting functions manually.", updatedFile, prevFile),
		)
	})

	t.Run("MakeMigrationsTests/test_makemigrations_update_dependency_migration", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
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
		cmdEnv, _, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"author_app": {Migrations: []*migrations.Migration{auth1, auth2}},
			"book_app":   {Migrations: []*migrations.Migration{book1}},
		}, "author_app", "book_app")
		err := cmdEnv.MakeMigrations(ctx, migrations.MakeMigrationsOptions{AppLabels: []string{"book_app"}, Update: true})
		assertCmdErrContains(t, err, "Cannot update migration 'book_app.0001_initial' that migrations 'author_app.0002_alter_id' depend on.")
	})
}

func TestSquashMigrationsTests(t *testing.T) {
	ctx := context.Background()

	t.Run("SquashMigrationsTests/test_squashmigrations_squashes", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		migs := fixtureTestMigrations("migrations")
		dir := seedTempMigDir(t, true, migs...)
		cmdEnv, stdout, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Dir: dir, Migrations: migs},
		})
		ormtest.AssertNoError(t, cmdEnv.SquashMigrations(ctx, migrations.SquashMigrationsOptions{
			AppLabel: "migrations", MigrationName: "0002", NoInput: true, NoColor: true,
		}))
		sqFile := filepath.Join(dir, "0001_squashed_0002_second.py")
		if _, err := os.Stat(sqFile); err != nil {
			t.Fatalf("expected %s: %v", sqFile, err)
		}
		assertEqStr(t, stdout.String(),
			"Will squash the following migrations:\n"+
				" - 0001_initial\n"+
				" - 0002_second\n"+
				"Optimizing...\n"+
				"  Optimized from 8 operations to 2 operations.\n"+
				fmt.Sprintf("Created new squashed migration %s\n", sqFile)+
				"  You should commit this migration but leave the old ones in place;\n"+
				"  the new migration will be used for new installs. Once you are sure\n"+
				"  all instances of the codebase have applied the migrations you squashed,\n"+
				"  you can delete them.\n",
		)
	})

	t.Run("SquashMigrationsTests/test_squashmigrations_initial_attribute", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		migs := fixtureTestMigrations("migrations")
		dir := seedTempMigDir(t, true, migs...)
		cmdEnv, _, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Dir: dir, Migrations: migs},
		})
		ormtest.AssertNoError(t, cmdEnv.SquashMigrations(ctx, migrations.SquashMigrationsOptions{
			AppLabel: "migrations", MigrationName: "0002", NoInput: true, Verbosity: cmdIntPtr(0),
		}))
		b, err := os.ReadFile(filepath.Join(dir, "0001_squashed_0002_second.py"))
		ormtest.AssertNoError(t, err)
		assertSubstr(t, string(b), "initial = True")
	})

	t.Run("SquashMigrationsTests/test_squashmigrations_optimizes", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		migs := fixtureTestMigrations("migrations")
		dir := seedTempMigDir(t, true, migs...)
		cmdEnv, stdout, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Dir: dir, Migrations: migs},
		})
		ormtest.AssertNoError(t, cmdEnv.SquashMigrations(ctx, migrations.SquashMigrationsOptions{
			AppLabel: "migrations", MigrationName: "0002", NoInput: true, Verbosity: cmdIntPtr(1),
		}))
		assertSubstr(t, stdout.String(), "Optimized from 8 operations to 2 operations.")
	})

	t.Run("SquashMigrationsTests/test_ticket_23799_squashmigrations_no_optimize", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		migs := fixtureTestMigrations("migrations")
		dir := seedTempMigDir(t, true, migs...)
		cmdEnv, stdout, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Dir: dir, Migrations: migs},
		})
		ormtest.AssertNoError(t, cmdEnv.SquashMigrations(ctx, migrations.SquashMigrationsOptions{
			AppLabel: "migrations", MigrationName: "0002", NoInput: true, Verbosity: cmdIntPtr(1), NoOptimize: true,
		}))
		assertSubstr(t, stdout.String(), "Skipping optimization")
	})

	t.Run("SquashMigrationsTests/test_squashmigrations_valid_start", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		migs := fixtureTestMigrationsNoChanges()
		dir := seedTempMigDir(t, true, migs...)
		cmdEnv, stdout, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Dir: dir, Migrations: migs},
		})
		ormtest.AssertNoError(t, cmdEnv.SquashMigrations(ctx, migrations.SquashMigrationsOptions{
			AppLabel: "migrations", StartMigrationName: "0002", MigrationName: "0003", NoInput: true, Verbosity: cmdIntPtr(1),
		}))
		b, err := os.ReadFile(filepath.Join(dir, "0002_second_squashed_0003_third.py"))
		ormtest.AssertNoError(t, err)
		assertSubstr(t, string(b), "        ('migrations', '0001_initial')")
		assertNotSubstr(t, string(b), "initial = True")
		out := stdout.String()
		assertNotSubstr(t, out, " - 0001_initial")
		assertSubstr(t, out, " - 0002_second")
		assertSubstr(t, out, " - 0003_third")
	})

	t.Run("SquashMigrationsTests/test_squashmigrations_invalid_start", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		migs := fixtureTestMigrationsNoChanges()
		cmdEnv, _, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Migrations: migs},
		})
		err := cmdEnv.SquashMigrations(ctx, migrations.SquashMigrationsOptions{
			AppLabel: "migrations", StartMigrationName: "0003", MigrationName: "0002", NoInput: true, Verbosity: cmdIntPtr(0),
		})
		assertCmdErrContains(t, err, "The migration 'migrations.0003_third' cannot be found. Maybe it comes after the migration 'migrations.0002_second'")
	})

	t.Run("SquashMigrationsTests/test_squashed_name_with_start_migration_name", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		migs := fixtureTestMigrations("migrations")
		dir := seedTempMigDir(t, true, migs...)
		cmdEnv, _, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Dir: dir, Migrations: migs},
		})
		ormtest.AssertNoError(t, cmdEnv.SquashMigrations(ctx, migrations.SquashMigrationsOptions{
			AppLabel: "migrations", StartMigrationName: "0001", MigrationName: "0002", SquashedName: "squashed_name", NoInput: true, Verbosity: cmdIntPtr(0),
		}))
		if _, err := os.Stat(filepath.Join(dir, "0001_squashed_name.py")); err != nil {
			t.Fatalf("expected 0001_squashed_name.py: %v", err)
		}
	})

	t.Run("SquashMigrationsTests/test_squashed_name_without_start_migration_name", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		migs := fixtureTestMigrations("migrations")
		dir := seedTempMigDir(t, true, migs...)
		cmdEnv, _, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Dir: dir, Migrations: migs},
		})
		ormtest.AssertNoError(t, cmdEnv.SquashMigrations(ctx, migrations.SquashMigrationsOptions{
			AppLabel: "migrations", MigrationName: "0001", SquashedName: "squashed_name", NoInput: true, Verbosity: cmdIntPtr(0),
		}))
		if _, err := os.Stat(filepath.Join(dir, "0001_squashed_name.py")); err != nil {
			t.Fatalf("expected 0001_squashed_name.py: %v", err)
		}
	})

	t.Run("SquashMigrationsTests/test_squashed_name_exists", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		migs := fixtureTestMigrations("migrations")
		dir := seedTempMigDir(t, true, migs...)
		cmdEnv, _, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Dir: dir, Migrations: migs},
		})
		err := cmdEnv.SquashMigrations(ctx, migrations.SquashMigrationsOptions{
			AppLabel: "migrations", StartMigrationName: "0001", MigrationName: "0002", SquashedName: "initial", NoInput: true, Verbosity: cmdIntPtr(0),
		})
		assertCmdErrContains(t, err, "Migration 0001_initial already exists. Use a different name.")
	})

	t.Run("SquashMigrationsTests/test_squashmigrations_manual_porting", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		migs := fixtureTestMigrationsManualPorting()
		dir := seedTempMigDir(t, true, migs...)
		cmdEnv, stdout, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Dir: dir, Migrations: migs},
		})
		ormtest.AssertNoError(t, cmdEnv.SquashMigrations(ctx, migrations.SquashMigrationsOptions{
			AppLabel: "migrations", MigrationName: "0002", NoInput: true, NoColor: true,
		}))
		sqFile := filepath.Join(dir, "0001_squashed_0002_second.py")
		if _, err := os.Stat(sqFile); err != nil {
			t.Fatalf("expected %s: %v", sqFile, err)
		}
		assertEqStr(t, stdout.String(),
			"Will squash the following migrations:\n"+
				" - 0001_initial\n"+
				" - 0002_second\n"+
				"Optimizing...\n"+
				"  No optimizations possible.\n"+
				fmt.Sprintf("Created new squashed migration %s\n", sqFile)+
				"  You should commit this migration but leave the old ones in place;\n"+
				"  the new migration will be used for new installs. Once you are sure\n"+
				"  all instances of the codebase have applied the migrations you squashed,\n"+
				"  you can delete them.\n"+
				"Manual porting required\n"+
				"  Your migrations contained functions that must be manually copied over,\n"+
				"  as we could not safely copy their implementation.\n"+
				"  See the comment at the top of the squashed migration for details.\n",
		)
	})

	t.Run("SquashMigrationsTests/test_failure_to_format_code", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		migs := fixtureTestMigrations("migrations")
		dir := seedTempMigDir(t, true, migs...)
		cmdEnv, _, stderr := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Dir: dir, Migrations: migs},
		})
		cmdEnv.RunFormattersFn = func(paths []string, stderr io.Writer) {
			_, _ = io.WriteString(stderr, "Formatters failed to launch\n")
		}
		ormtest.AssertNoError(t, cmdEnv.SquashMigrations(ctx, migrations.SquashMigrationsOptions{
			AppLabel: "migrations", MigrationName: "0002", NoInput: true,
		}))
		assertSubstr(t, stderr.String(), "Formatters failed to launch")
	})
}

func TestOptimizeMigrationTests(t *testing.T) {
	ctx := context.Background()

	t.Run("OptimizeMigrationTests/test_no_optimization_possible", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		migs := fixtureTestMigrations("migrations")
		dir := seedTempMigDir(t, true, migs...)
		cmdEnv, stdout, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Dir: dir, Migrations: migs},
		})
		ormtest.AssertNoError(t, cmdEnv.OptimizeMigration(ctx, migrations.OptimizeMigrationOptions{
			AppLabel: "migrations", MigrationName: "0002", NoColor: true,
		}))
		if _, err := os.Stat(filepath.Join(dir, "0002_second.py")); err != nil {
			t.Fatalf("expected 0002_second.py: %v", err)
		}
		ormtest.AssertNoError(t, cmdEnv.OptimizeMigration(ctx, migrations.OptimizeMigrationOptions{
			AppLabel: "migrations", MigrationName: "0002", NoColor: true, Verbosity: cmdIntPtr(0),
		}))
		assertEqStr(t, stdout.String(), "No optimizations possible.\n")
	})

	t.Run("OptimizeMigrationTests/test_optimization", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		migs := fixtureTestMigrations("migrations")
		dir := seedTempMigDir(t, true, migs...)
		cmdEnv, stdout, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Dir: dir, Migrations: migs},
		})
		ormtest.AssertNoError(t, cmdEnv.OptimizeMigration(ctx, migrations.OptimizeMigrationOptions{
			AppLabel: "migrations", MigrationName: "0001", NoColor: true,
		}))
		initFile := filepath.Join(dir, "0001_initial.py")
		b, err := os.ReadFile(initFile)
		ormtest.AssertNoError(t, err)
		assertSubstr(t, string(b), "('bool', models.BooleanField")
		assertEqStr(t, stdout.String(), fmt.Sprintf("Optimizing from 4 operations to 2 operations.\nOptimized migration %s\n", initFile))
	})

	t.Run("OptimizeMigrationTests/test_optimization_no_verbosity", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		migs := fixtureTestMigrations("migrations")
		dir := seedTempMigDir(t, true, migs...)
		cmdEnv, stdout, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Dir: dir, Migrations: migs},
		})
		ormtest.AssertNoError(t, cmdEnv.OptimizeMigration(ctx, migrations.OptimizeMigrationOptions{
			AppLabel: "migrations", MigrationName: "0001", NoColor: true, Verbosity: cmdIntPtr(0),
		}))
		b, err := os.ReadFile(filepath.Join(dir, "0001_initial.py"))
		ormtest.AssertNoError(t, err)
		assertSubstr(t, string(b), "('bool', models.BooleanField")
		assertEqStr(t, stdout.String(), "")
	})

	t.Run("OptimizeMigrationTests/test_creates_replace_migration_manual_porting", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		migs := fixtureTestMigrationsManualPorting()
		dir := seedTempMigDir(t, true, migs...)
		cmdEnv, stdout, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Dir: dir, Migrations: migs},
		})
		ormtest.AssertNoError(t, cmdEnv.OptimizeMigration(ctx, migrations.OptimizeMigrationOptions{
			AppLabel: "migrations", MigrationName: "0003", NoColor: true,
		}))
		optFile := filepath.Join(dir, "0003_third_optimized.py")
		b, err := os.ReadFile(optFile)
		ormtest.AssertNoError(t, err)
		assertSubstr(t, string(b), "replaces = [")
		assertEqStr(t, stdout.String(),
			"Optimizing from 3 operations to 2 operations.\n"+
				"Manual porting required\n"+
				"  Your migrations contained functions that must be manually copied over,\n"+
				"  as we could not safely copy their implementation.\n"+
				"  See the comment at the top of the optimized migration for details.\n"+
				fmt.Sprintf("Optimized migration %s\n", optFile),
		)
	})

	t.Run("OptimizeMigrationTests/test_fails_squash_migration_manual_porting", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		migs := fixtureTestMigrationsManualPorting()
		dir := seedTempMigDir(t, true, migs...)
		cmdEnv, stdout, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Dir: dir, Migrations: migs},
		})
		err := cmdEnv.OptimizeMigration(ctx, migrations.OptimizeMigrationOptions{
			AppLabel: "migrations", MigrationName: "0004",
		})
		assertCmdErrContains(t, err,
			"Migration will require manual porting but is already a squashed migration.\n"+
				"Transition to a normal migration first: https://docs.djangoproject.com/en/5.2/topics/migrations/#squashing-migrations",
		)
		if _, statErr := os.Stat(filepath.Join(dir, "0004_fourth_optimized.py")); !os.IsNotExist(statErr) {
			t.Fatal("did not expect 0004_fourth_optimized.py created")
		}
		assertEqStr(t, stdout.String(), "Optimizing from 3 operations to 2 operations.\n")
	})

	t.Run("OptimizeMigrationTests/test_optimizemigration_check", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		cmdEnv, _, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Migrations: fixtureTestMigrations("migrations")},
		})
		err := cmdEnv.OptimizeMigration(ctx, migrations.OptimizeMigrationOptions{
			AppLabel: "migrations", MigrationName: "0001", Check: true, Verbosity: cmdIntPtr(0),
		})
		assertCmdExit(t, err, 1)
		ormtest.AssertNoError(t, cmdEnv.OptimizeMigration(ctx, migrations.OptimizeMigrationOptions{
			AppLabel: "migrations", MigrationName: "0002", Check: true, Verbosity: cmdIntPtr(0),
		}))
	})

	t.Run("OptimizeMigrationTests/test_app_without_migrations", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		cmdEnv, _, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"unmigrated_app_simple": {Disabled: true},
		}, "unmigrated_app_simple")
		err := cmdEnv.OptimizeMigration(ctx, migrations.OptimizeMigrationOptions{
			AppLabel: "unmigrated_app_simple", MigrationName: "0001",
		})
		assertCmdErrContains(t, err, "App 'unmigrated_app_simple' does not have migrations.")
	})

	t.Run("OptimizeMigrationTests/test_ambigious_prefix", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		mA := migrations.NewMigration("migrations", "a")
		mAB := migrations.NewMigration("migrations", "ab")
		mAB.Dependencies = []migrations.MigrationKey{{App: "migrations", Name: "a"}}
		cmdEnv, _, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Migrations: []*migrations.Migration{mA, mAB}},
		})
		err := cmdEnv.OptimizeMigration(ctx, migrations.OptimizeMigrationOptions{
			AppLabel: "migrations", MigrationName: "a",
		})
		assertCmdErrContains(t, err, "More than one migration matches 'a' in app 'migrations'. Please be more specific.")
	})

	t.Run("OptimizeMigrationTests/test_unknown_prefix", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		cmdEnv, _, _ := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Migrations: fixtureTestMigrations("migrations")},
		})
		err := cmdEnv.OptimizeMigration(ctx, migrations.OptimizeMigrationOptions{
			AppLabel: "migrations", MigrationName: "nonexistent",
		})
		assertCmdErrContains(t, err, "Cannot find a migration matching 'nonexistent' from app 'migrations'.")
	})

	t.Run("OptimizeMigrationTests/test_failure_to_format_code", func(t *testing.T) {
		dbEnv := openMigTestDB(t)
		migs := fixtureTestMigrations("migrations")
		dir := seedTempMigDir(t, true, migs...)
		cmdEnv, _, stderr := newCmdEnv(t, dbEnv.db, map[string]migrations.MigrationModuleSpec{
			"migrations": {Dir: dir, Migrations: migs},
		})
		cmdEnv.RunFormattersFn = func(paths []string, stderr io.Writer) {
			_, _ = io.WriteString(stderr, "Formatters failed to launch\n")
		}
		ormtest.AssertNoError(t, cmdEnv.OptimizeMigration(ctx, migrations.OptimizeMigrationOptions{
			AppLabel: "migrations", MigrationName: "0001",
		}))
		assertSubstr(t, stderr.String(), "Formatters failed to launch")
	})
}
