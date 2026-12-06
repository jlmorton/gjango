package migrations_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/jlmorton/gjango/db/migrations"
	"github.com/jlmorton/gjango/db/types"
)

func testMigrationsFixture() []*migrations.Migration {
	m1 := migrations.NewMigration("migrations", "0001_initial",
		&migrations.CreateModel{
			Name: "Author",
			Fields: []migrations.FieldState{
				adAutoPK("id"),
				adChar("name", 255),
				{Name: "slug", Type: "SlugField", Null: true},
				{Name: "age", Type: "IntegerField", HasDefault: true, Default: 0},
				{Name: "silly_field", Type: "BooleanField", HasDefault: true, Default: false},
			},
		},
		&migrations.CreateModel{
			Name: "Tribble",
			Fields: []migrations.FieldState{
				adAutoPK("id"),
				{Name: "fluffy", Type: "BooleanField", HasDefault: true, Default: true},
			},
		},
		&migrations.AddField{
			ModelName: "tribble",
			Name:      "bool",
			Field:     migrations.FieldState{Name: "bool", Type: "BooleanField", HasDefault: true, Default: false},
		},
		&migrations.AlterUniqueTogether{
			Name:           "author",
			UniqueTogether: [][]string{{"name", "slug"}},
		},
	)
	m1.Initial = migrations.Bool(true)

	m2 := migrations.NewMigration("migrations", "0002_second",
		&migrations.DeleteModel{Name: "Tribble"},
		&migrations.RemoveField{ModelName: "Author", Name: "silly_field"},
		&migrations.AddField{
			ModelName: "Author",
			Name:      "rating",
			Field:     migrations.FieldState{Name: "rating", Type: "IntegerField", HasDefault: true, Default: 0},
		},
		&migrations.CreateModel{
			Name: "Book",
			Fields: []migrations.FieldState{
				adAutoPK("id"),
				{Name: "author", Type: "ForeignKey", Null: true, Relation: &migrations.RelationState{Kind: "fk", TargetModel: "migrations.Author", OnDelete: types.SET_NULL}},
			},
		},
	)
	m2.Dependencies = []migrations.MigrationKey{{App: "migrations", Name: "0001_initial"}}
	return []*migrations.Migration{m1, m2}
}

func loaderKeysLess(keys []migrations.MigrationKey) {
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].App != keys[j].App {
			return keys[i].App < keys[j].App
		}
		return keys[i].Name < keys[j].Name
	})
}

func TestRecorderTests(t *testing.T) {
	run := func(name string, fn func(t *testing.T)) {
		t.Run("RecorderTests/"+name, fn)
	}

	run("test_apply", func(t *testing.T) {
		env := openMigTestDB(t)
		env2 := openMigTestDB(t)
		ctx := context.Background()

		rec := migrations.NewMigrationRecorder(env.db)
		applied, err := rec.AppliedMigrations(ctx)
		if err != nil {
			t.Fatal(err)
		}
		for k := range applied {
			if k.App == "myapp" {
				t.Fatalf("expected no myapp migrations, found %v", k)
			}
		}

		if err := rec.RecordApplied(ctx, "myapp", "0432_ponies"); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = rec.RecordUnapplied(context.Background(), "myapp", "0432_ponies") })

		applied, err = rec.AppliedMigrations(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := applied[migrations.MigrationKey{App: "myapp", Name: "0432_ponies"}]; !ok {
			t.Fatal("expected myapp.0432_ponies recorded")
		}

		// Separate database must remain isolated.
		recOther := migrations.NewMigrationRecorder(env2.db)
		if env.db != env2.db {
			if otherApp, err := recOther.AppliedMigrations(ctx); err == nil {
				for k := range otherApp {
					if k.App == "myapp" && env.db.Backend().Vendor() != "postgresql" {
						t.Fatalf("unexpected myapp record on other db: %v", k)
					}
				}
			}
		}

		if err := rec.RecordUnapplied(ctx, "myapp", "0432_ponies"); err != nil {
			t.Fatal(err)
		}
		applied, err = rec.AppliedMigrations(ctx)
		if err != nil {
			t.Fatal(err)
		}
		for k := range applied {
			if k.App == "myapp" {
				t.Fatalf("expected myapp unapplied, found %v", k)
			}
		}
	})

	run("test_has_table_cached", func(t *testing.T) {
		env := openMigTestDB(t)
		ctx := context.Background()
		rec := migrations.NewMigrationRecorder(env.db)
		if err := rec.EnsureSchema(ctx); err != nil {
			t.Fatal(err)
		}
		ok, err := rec.HasTable(ctx)
		if err != nil || !ok {
			t.Fatalf("HasTable failed: ok=%v err=%v", ok, err)
		}
		env.assertNumQueries(t, 0, func() {
			ok2, err2 := rec.HasTable(ctx)
			if err2 != nil || !ok2 {
				t.Fatalf("cached HasTable failed: ok=%v err=%v", ok2, err2)
			}
		})
	})
}

func TestLoaderTests(t *testing.T) {
	run := func(name string, fn func(t *testing.T)) {
		t.Run("LoaderTests/"+name, fn)
	}

	ctx := context.Background()

	run("test_load", func(t *testing.T) {
		env := openMigTestDB(t)
		loader, err := migrations.NewMigrationLoader(ctx, env.db,
			migrations.WithLoaderInstalledApps("migrations", "basic"),
			migrations.WithMigrationModules(map[string]migrations.MigrationModuleSpec{
				"migrations": {Module: "migrations.test_migrations", Migrations: testMigrationsFixture()},
			}),
		)
		if err != nil {
			t.Fatal(err)
		}
		plan, err := loader.Graph.ForwardsPlan(migrations.MigrationKey{App: "migrations", Name: "0002_second"})
		if err != nil {
			t.Fatal(err)
		}
		wantPlan := []migrations.MigrationKey{
			{App: "migrations", Name: "0001_initial"},
			{App: "migrations", Name: "0002_second"},
		}
		if !reflect.DeepEqual(plan, wantPlan) {
			t.Fatalf("plan=%v want=%v", plan, wantPlan)
		}
		ps, err := loader.ProjectState([]migrations.MigrationKey{{App: "migrations", Name: "0002_second"}}, true)
		if err != nil {
			t.Fatal(err)
		}
		if len(ps.Models) != 2 {
			t.Fatalf("expected 2 models, got %d", len(ps.Models))
		}
		author := ps.Models[migrations.NewModelKey("migrations", "author")]
		var af []string
		for _, fld := range author.Fields {
			af = append(af, fld.Name)
		}
		if !reflect.DeepEqual(af, []string{"id", "name", "slug", "age", "rating"}) {
			t.Fatalf("author fields=%v", af)
		}
		book := ps.Models[migrations.NewModelKey("migrations", "book")]
		var bf []string
		for _, fld := range book.Fields {
			bf = append(bf, fld.Name)
		}
		if !reflect.DeepEqual(bf, []string{"id", "author"}) {
			t.Fatalf("book fields=%v", bf)
		}
		if _, ok := ps.RealApps["basic"]; !ok {
			t.Fatal("expected 'basic' in RealApps")
		}
	})

	run("test_plan_handles_repeated_migrations", func(t *testing.T) {
		env := openMigTestDB(t)
		m2_1 := migrations.NewMigration("migrations2", "0001_initial")
		loader, err := migrations.NewMigrationLoader(ctx, env.db,
			migrations.WithLoaderInstalledApps("migrations", "migrations2"),
			migrations.WithMigrationModules(map[string]migrations.MigrationModuleSpec{
				"migrations":  {Module: "migrations.test_migrations", Migrations: testMigrationsFixture()},
				"migrations2": {Module: "migrations2.test_migrations_2", Migrations: []*migrations.Migration{m2_1}},
			}),
		)
		if err != nil {
			t.Fatal(err)
		}
		var combined []migrations.MigrationKey
		seen := map[migrations.MigrationKey]bool{}
		for _, target := range []migrations.MigrationKey{
			{App: "migrations", Name: "0002_second"},
			{App: "migrations2", Name: "0001_initial"},
		} {
			p, err := loader.Graph.ForwardsPlan(target)
			if err != nil {
				t.Fatal(err)
			}
			for _, k := range p {
				if !seen[k] {
					seen[k] = true
					combined = append(combined, k)
				}
			}
		}
		want := []migrations.MigrationKey{
			{App: "migrations", Name: "0001_initial"},
			{App: "migrations", Name: "0002_second"},
			{App: "migrations2", Name: "0001_initial"},
		}
		if !reflect.DeepEqual(combined, want) {
			t.Fatalf("plan=%v want=%v", combined, want)
		}
	})

	run("test_load_unmigrated_dependency", func(t *testing.T) {
		env := openMigTestDB(t)
		mBook := migrations.NewMigration("migrations", "0001_initial",
			&migrations.CreateModel{
				Name: "Book",
				Fields: []migrations.FieldState{
					adAutoPK("id"),
					{Name: "user", Type: "ForeignKey", Null: true, Relation: &migrations.RelationState{Kind: "fk", TargetModel: "auth.User", OnDelete: types.SET_NULL}},
				},
			},
		)
		mBook.Dependencies = []migrations.MigrationKey{{App: "auth", Name: "__first__"}}
		mAuth := migrations.NewMigration("auth", "0001_initial")
		mAuth.Dependencies = []migrations.MigrationKey{{App: "contenttypes", Name: "__first__"}}
		mCT := migrations.NewMigration("contenttypes", "0001_initial")
		loader, err := migrations.NewMigrationLoader(ctx, env.db,
			migrations.WithLoaderInstalledApps("migrations", "auth", "contenttypes"),
			migrations.WithMigrationModules(map[string]migrations.MigrationModuleSpec{
				"migrations":   {Module: "migrations.test_migrations_unmigdep", Migrations: []*migrations.Migration{mBook}},
				"auth":         {Module: "auth.migrations", Migrations: []*migrations.Migration{mAuth}},
				"contenttypes": {Module: "contenttypes.migrations", Migrations: []*migrations.Migration{mCT}},
			}),
		)
		if err != nil {
			t.Fatal(err)
		}
		plan, err := loader.Graph.ForwardsPlan(migrations.MigrationKey{App: "migrations", Name: "0001_initial"})
		if err != nil {
			t.Fatal(err)
		}
		want := []migrations.MigrationKey{
			{App: "contenttypes", Name: "0001_initial"},
			{App: "auth", Name: "0001_initial"},
			{App: "migrations", Name: "0001_initial"},
		}
		if !reflect.DeepEqual(plan, want) {
			t.Fatalf("plan=%v want=%v", plan, want)
		}
		ps, err := loader.ProjectState([]migrations.MigrationKey{{App: "migrations", Name: "0001_initial"}}, true)
		if err != nil {
			t.Fatal(err)
		}
		cnt := 0
		for k := range ps.Models {
			if k.App == "migrations" {
				cnt++
			}
		}
		if cnt != 1 {
			t.Fatalf("expected 1 model in migrations, got %d", cnt)
		}
	})

	run("test_run_before", func(t *testing.T) {
		env := openMigTestDB(t)
		m1 := migrations.NewMigration("migrations", "0001_initial", &migrations.CreateModel{Name: "Salamander", Fields: []migrations.FieldState{adAutoPK("id")}})
		m2 := migrations.NewMigration("migrations", "0002_second", &migrations.CreateModel{Name: "Book", Fields: []migrations.FieldState{adAutoPK("id")}})
		m2.Dependencies = []migrations.MigrationKey{{App: "migrations", Name: "0001_initial"}}
		m3 := migrations.NewMigration("migrations", "0003_third", &migrations.CreateModel{Name: "Author", Fields: []migrations.FieldState{adAutoPK("id")}})
		m3.Dependencies = []migrations.MigrationKey{{App: "migrations", Name: "0001_initial"}}
		m3.RunBefore = []migrations.MigrationKey{{App: "migrations", Name: "0002_second"}}

		loader, err := migrations.NewMigrationLoader(ctx, env.db,
			migrations.WithLoaderInstalledApps("migrations"),
			migrations.WithMigrationModules(map[string]migrations.MigrationModuleSpec{
				"migrations": {Module: "migrations.test_migrations_run_before", Migrations: []*migrations.Migration{m1, m2, m3}},
			}),
		)
		if err != nil {
			t.Fatal(err)
		}
		plan, err := loader.Graph.ForwardsPlan(migrations.MigrationKey{App: "migrations", Name: "0002_second"})
		if err != nil {
			t.Fatal(err)
		}
		want := []migrations.MigrationKey{
			{App: "migrations", Name: "0001_initial"},
			{App: "migrations", Name: "0003_third"},
			{App: "migrations", Name: "0002_second"},
		}
		if !reflect.DeepEqual(plan, want) {
			t.Fatalf("plan=%v want=%v", plan, want)
		}
	})

	run("test_first", func(t *testing.T) {
		env := openMigTestDB(t)
		thefirst := migrations.NewMigration("migrations", "thefirst")
		second := migrations.NewMigration("migrations", "second")
		second.Dependencies = []migrations.MigrationKey{
			{App: "migrations", Name: "thefirst"},
			{App: "migrations2", Name: "0002_second"},
		}
		m2_1 := migrations.NewMigration("migrations2", "0001_initial")
		m2_1.Dependencies = []migrations.MigrationKey{{App: "migrations", Name: "__first__"}}
		m2_2 := migrations.NewMigration("migrations2", "0002_second")
		m2_2.Dependencies = []migrations.MigrationKey{{App: "migrations2", Name: "0001_initial"}}

		loader, err := migrations.NewMigrationLoader(ctx, env.db,
			migrations.WithLoaderInstalledApps("migrations", "migrations2"),
			migrations.WithMigrationModules(map[string]migrations.MigrationModuleSpec{
				"migrations":  {Module: "migrations.test_migrations_first", Migrations: []*migrations.Migration{thefirst, second}},
				"migrations2": {Module: "migrations2.test_migrations_2_first", Migrations: []*migrations.Migration{m2_1, m2_2}},
			}),
		)
		if err != nil {
			t.Fatal(err)
		}
		plan, err := loader.Graph.ForwardsPlan(migrations.MigrationKey{App: "migrations", Name: "second"})
		if err != nil {
			t.Fatal(err)
		}
		want := []migrations.MigrationKey{
			{App: "migrations", Name: "thefirst"},
			{App: "migrations2", Name: "0001_initial"},
			{App: "migrations2", Name: "0002_second"},
			{App: "migrations", Name: "second"},
		}
		if !reflect.DeepEqual(plan, want) {
			t.Fatalf("plan=%v want=%v", plan, want)
		}
	})

	run("test_name_match", func(t *testing.T) {
		env := openMigTestDB(t)
		loader, err := migrations.NewMigrationLoader(ctx, env.db,
			migrations.WithLoaderInstalledApps("migrations"),
			migrations.WithMigrationModules(map[string]migrations.MigrationModuleSpec{
				"migrations": {Module: "migrations.test_migrations", Migrations: testMigrationsFixture()},
			}),
		)
		if err != nil {
			t.Fatal(err)
		}
		m, err := loader.GetMigrationByPrefix("migrations", "0001")
		if err != nil || m.Name != "0001_initial" {
			t.Fatalf("unexpected result: m=%v err=%v", m, err)
		}
		_, err = loader.GetMigrationByPrefix("migrations", "0")
		var ambErr *migrations.AmbiguityError
		if !errors.As(err, &ambErr) || !strings.Contains(err.Error(), "There is more than one migration for 'migrations' with the prefix '0'") {
			t.Fatalf("expected AmbiguityError, got %v", err)
		}
		_, err = loader.GetMigrationByPrefix("migrations", "blarg")
		var keyErr *migrations.KeyNotFoundError
		if !errors.As(err, &keyErr) || !strings.Contains(err.Error(), "There is no migration for 'migrations' with the prefix 'blarg'") {
			t.Fatalf("expected KeyNotFoundError, got %v", err)
		}
	})

	run("test_load_import_error", func(t *testing.T) {
		env := openMigTestDB(t)
		_, err := migrations.NewMigrationLoader(ctx, env.db,
			migrations.WithLoaderInstalledApps("migrations"),
			migrations.WithMigrationModules(map[string]migrations.MigrationModuleSpec{
				"migrations": {Module: "import_error_package", ImportErr: "No module named 'import_error_package'"},
			}),
		)
		var impErr *migrations.ImportError
		if !errors.As(err, &impErr) {
			t.Fatalf("expected ImportError, got %v", err)
		}
	})

	run("test_load_module_file", func(t *testing.T) {
		env := openMigTestDB(t)
		tmp := t.TempDir()
		filePath := filepath.Join(tmp, "file.py")
		if err := os.WriteFile(filePath, []byte(""), 0o644); err != nil {
			t.Fatal(err)
		}
		loader, err := migrations.NewMigrationLoader(ctx, env.db,
			migrations.WithLoaderInstalledApps("migrations"),
			migrations.WithMigrationModules(map[string]migrations.MigrationModuleSpec{
				"migrations": {Module: "migrations.faulty_migrations.file", Dir: filePath},
			}),
		)
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := loader.UnmigratedApps["migrations"]; !ok {
			t.Fatal("App with migrations module file not in unmigrated apps.")
		}
	})

	run("test_load_empty_dir", func(t *testing.T) {
		env := openMigTestDB(t)
		tmp := t.TempDir()
		loader, err := migrations.NewMigrationLoader(ctx, env.db,
			migrations.WithLoaderInstalledApps("migrations"),
			migrations.WithMigrationModules(map[string]migrations.MigrationModuleSpec{
				"migrations": {Module: "migrations.faulty_migrations.namespace", Dir: tmp},
			}),
		)
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := loader.UnmigratedApps["migrations"]; !ok {
			t.Fatal("App missing __init__.py in migrations module not in unmigrated apps.")
		}
	})

	run("test_marked_as_migrated", func(t *testing.T) {
		env := openMigTestDB(t)
		loader, err := migrations.NewMigrationLoader(ctx, env.db,
			migrations.WithLoaderInstalledApps("migrated_app"),
			migrations.WithLoaderModuleMigrations("migrated_app.migrations"),
		)
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := loader.MigratedApps["migrated_app"]; !ok || len(loader.UnmigratedApps) != 0 {
			t.Fatalf("migrated=%v unmigrated=%v", loader.MigratedApps, loader.UnmigratedApps)
		}
	})

	run("test_marked_as_unmigrated", func(t *testing.T) {
		env := openMigTestDB(t)
		loader, err := migrations.NewMigrationLoader(ctx, env.db,
			migrations.WithLoaderInstalledApps("migrated_app"),
			migrations.WithMigrationModules(map[string]migrations.MigrationModuleSpec{
				"migrated_app": {Disabled: true},
			}),
		)
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := loader.UnmigratedApps["migrated_app"]; !ok || len(loader.MigratedApps) != 0 {
			t.Fatalf("migrated=%v unmigrated=%v", loader.MigratedApps, loader.UnmigratedApps)
		}
	})

	run("test_explicit_missing_module", func(t *testing.T) {
		env := openMigTestDB(t)
		_, err := migrations.NewMigrationLoader(ctx, env.db,
			migrations.WithLoaderInstalledApps("migrated_app"),
			migrations.WithMigrationModules(map[string]migrations.MigrationModuleSpec{
				"migrated_app": {Module: "missing-module", ImportErr: "No module named 'missing-module'"},
			}),
		)
		if err == nil || !strings.Contains(err.Error(), "missing-module") {
			t.Fatalf("expected missing-module error, got %v", err)
		}
		loader, err := migrations.NewMigrationLoader(ctx, env.db,
			migrations.WithIgnoreNoMigrations(true),
			migrations.WithLoaderInstalledApps("migrated_app"),
			migrations.WithMigrationModules(map[string]migrations.MigrationModuleSpec{
				"migrated_app": {Module: "missing-module", ImportErr: "No module named 'missing-module'"},
			}),
		)
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := loader.UnmigratedApps["migrated_app"]; !ok || len(loader.MigratedApps) != 0 {
			t.Fatalf("migrated=%v unmigrated=%v", loader.MigratedApps, loader.UnmigratedApps)
		}
	})

	run("test_loading_squashed", func(t *testing.T) {
		env := openMigTestDB(t)
		rec := migrations.NewMigrationRecorder(env.db)
		t.Cleanup(func() { _ = rec.Flush(ctx) })

		m1 := migrations.NewMigration("migrations", "0001_initial")
		m2 := migrations.NewMigration("migrations", "0002_second")
		m2.Dependencies = []migrations.MigrationKey{{App: "migrations", Name: "0001_initial"}}
		sq := migrations.NewMigration("migrations", "0001_squashed_0002")
		sq.Replaces = []migrations.MigrationKey{{App: "migrations", Name: "0001_initial"}, {App: "migrations", Name: "0002_second"}}

		loader, err := migrations.NewMigrationLoader(ctx, env.db,
			migrations.WithLoaderInstalledApps("migrations"),
			migrations.WithMigrationModules(map[string]migrations.MigrationModuleSpec{
				"migrations": {Module: "migrations.test_migrations_squashed", Migrations: []*migrations.Migration{m1, m2, sq}},
			}),
		)
		if err != nil {
			t.Fatal(err)
		}
		if len(loader.Graph.Nodes) != 1 {
			t.Fatalf("expected 1 node, got %d", len(loader.Graph.Nodes))
		}
		if err := rec.RecordApplied(ctx, "migrations", "0001_initial"); err != nil {
			t.Fatal(err)
		}
		if err := loader.BuildGraph(ctx); err != nil {
			t.Fatal(err)
		}
		if len(loader.Graph.Nodes) != 2 {
			t.Fatalf("expected 2 nodes after partial apply, got %d", len(loader.Graph.Nodes))
		}
	})

	run("test_loading_squashed_complex", func(t *testing.T) {
		env := openMigTestDB(t)
		rec := migrations.NewMigrationRecorder(env.db)
		t.Cleanup(func() { _ = rec.Flush(ctx) })

		var migs []*migrations.Migration
		for i := 1; i <= 7; i++ {
			name := string(rune('0'+i)) + "_auto"
			m := migrations.NewMigration("migrations", name)
			if i > 1 {
				prev := string(rune('0'+i-1)) + "_auto"
				m.Dependencies = []migrations.MigrationKey{{App: "migrations", Name: prev}}
			}
			migs = append(migs, m)
		}
		sq := migrations.NewMigration("migrations", "3_squashed_5")
		sq.Dependencies = []migrations.MigrationKey{{App: "migrations", Name: "2_auto"}}
		sq.Replaces = []migrations.MigrationKey{
			{App: "migrations", Name: "3_auto"},
			{App: "migrations", Name: "4_auto"},
			{App: "migrations", Name: "5_auto"},
		}
		migs = append(migs, sq)

		loader, err := migrations.NewMigrationLoader(ctx, env.db,
			migrations.WithLoaderInstalledApps("migrations"),
			migrations.WithMigrationModules(map[string]migrations.MigrationModuleSpec{
				"migrations": {Module: "migrations.test_migrations_squashed_complex", Migrations: migs},
			}),
		)
		if err != nil {
			t.Fatal(err)
		}
		numNodes := func() int {
			plan, err := loader.Graph.ForwardsPlan(migrations.MigrationKey{App: "migrations", Name: "7_auto"})
			if err != nil {
				t.Fatal(err)
			}
			cnt := 0
			for _, k := range plan {
				if _, applied := loader.AppliedMigrations[k]; !applied {
					cnt++
				}
			}
			return cnt
		}
		expected := []struct {
			apply string
			want  int
		}{
			{"", 5},
			{"1_auto", 4},
			{"2_auto", 3},
			{"3_auto", 4},
			{"4_auto", 3},
			{"5_auto", 2},
			{"6_auto", 1},
			{"7_auto", 0},
		}
		for _, tc := range expected {
			if tc.apply != "" {
				if err := rec.RecordApplied(ctx, "migrations", tc.apply); err != nil {
					t.Fatal(err)
				}
			}
			if err := loader.BuildGraph(ctx); err != nil {
				t.Fatal(err)
			}
			if got := numNodes(); got != tc.want {
				t.Fatalf("after %q: got %d unapplied nodes, want %d", tc.apply, got, tc.want)
			}
		}
	})

	run("test_loading_squashed_complex_multi_apps", func(t *testing.T) {
		env := openMigTestDB(t)
		a1 := migrations.NewMigration("app1", "1_auto")
		a2 := migrations.NewMigration("app1", "2_auto")
		a2.Dependencies = []migrations.MigrationKey{{App: "app1", Name: "1_auto"}}
		a3 := migrations.NewMigration("app1", "3_auto")
		a3.Dependencies = []migrations.MigrationKey{{App: "app1", Name: "2_auto"}, {App: "app2", Name: "2_auto"}}
		aSq := migrations.NewMigration("app1", "2_squashed_3")
		aSq.Dependencies = []migrations.MigrationKey{{App: "app1", Name: "1_auto"}, {App: "app2", Name: "2_auto"}}
		aSq.Replaces = []migrations.MigrationKey{{App: "app1", Name: "2_auto"}, {App: "app1", Name: "3_auto"}}
		a4 := migrations.NewMigration("app1", "4_auto")
		a4.Dependencies = []migrations.MigrationKey{{App: "app1", Name: "3_auto"}}

		b1 := migrations.NewMigration("app2", "1_auto")
		b1.Dependencies = []migrations.MigrationKey{{App: "app1", Name: "1_auto"}}
		b2 := migrations.NewMigration("app2", "2_auto")
		b2.Dependencies = []migrations.MigrationKey{{App: "app2", Name: "1_auto"}}
		bSq := migrations.NewMigration("app2", "1_squashed_2")
		bSq.Dependencies = []migrations.MigrationKey{{App: "app1", Name: "1_auto"}}
		bSq.Replaces = []migrations.MigrationKey{{App: "app2", Name: "1_auto"}, {App: "app2", Name: "2_auto"}}

		loader, err := migrations.NewMigrationLoader(ctx, env.db,
			migrations.WithLoaderInstalledApps("app1", "app2"),
			migrations.WithMigrationModules(map[string]migrations.MigrationModuleSpec{
				"app1": {Module: "app1.migrations", Migrations: []*migrations.Migration{a1, a2, a3, aSq, a4}},
				"app2": {Module: "app2.migrations", Migrations: []*migrations.Migration{b1, b2, bSq}},
			}),
		)
		if err != nil {
			t.Fatal(err)
		}
		plan, err := loader.Graph.ForwardsPlan(migrations.MigrationKey{App: "app1", Name: "4_auto"})
		if err != nil {
			t.Fatal(err)
		}
		loaderKeysLess(plan)
		want := []migrations.MigrationKey{
			{App: "app1", Name: "1_auto"},
			{App: "app1", Name: "2_squashed_3"},
			{App: "app1", Name: "4_auto"},
			{App: "app2", Name: "1_squashed_2"},
		}
		if !reflect.DeepEqual(plan, want) {
			t.Fatalf("plan=%v want=%v", plan, want)
		}
	})

	run("test_loading_squashed_complex_multi_apps_partially_applied", func(t *testing.T) {
		env := openMigTestDB(t)
		rec := migrations.NewMigrationRecorder(env.db)
		t.Cleanup(func() { _ = rec.Flush(ctx) })

		a1 := migrations.NewMigration("app1", "1_auto")
		a2 := migrations.NewMigration("app1", "2_auto")
		a2.Dependencies = []migrations.MigrationKey{{App: "app1", Name: "1_auto"}}
		a3 := migrations.NewMigration("app1", "3_auto")
		a3.Dependencies = []migrations.MigrationKey{{App: "app1", Name: "2_auto"}, {App: "app2", Name: "2_auto"}}
		aSq := migrations.NewMigration("app1", "2_squashed_3")
		aSq.Dependencies = []migrations.MigrationKey{{App: "app1", Name: "1_auto"}, {App: "app2", Name: "2_auto"}}
		aSq.Replaces = []migrations.MigrationKey{{App: "app1", Name: "2_auto"}, {App: "app1", Name: "3_auto"}}
		a4 := migrations.NewMigration("app1", "4_auto")
		a4.Dependencies = []migrations.MigrationKey{{App: "app1", Name: "3_auto"}}

		b1 := migrations.NewMigration("app2", "1_auto")
		b1.Dependencies = []migrations.MigrationKey{{App: "app1", Name: "1_auto"}}
		b2 := migrations.NewMigration("app2", "2_auto")
		b2.Dependencies = []migrations.MigrationKey{{App: "app2", Name: "1_auto"}}
		bSq := migrations.NewMigration("app2", "1_squashed_2")
		bSq.Dependencies = []migrations.MigrationKey{{App: "app1", Name: "1_auto"}}
		bSq.Replaces = []migrations.MigrationKey{{App: "app2", Name: "1_auto"}, {App: "app2", Name: "2_auto"}}

		_ = rec.RecordApplied(ctx, "app1", "1_auto")
		_ = rec.RecordApplied(ctx, "app1", "2_auto")

		loader, err := migrations.NewMigrationLoader(ctx, env.db,
			migrations.WithLoaderInstalledApps("app1", "app2"),
			migrations.WithMigrationModules(map[string]migrations.MigrationModuleSpec{
				"app1": {Module: "app1.migrations", Migrations: []*migrations.Migration{a1, a2, a3, aSq, a4}},
				"app2": {Module: "app2.migrations", Migrations: []*migrations.Migration{b1, b2, bSq}},
			}),
		)
		if err != nil {
			t.Fatal(err)
		}
		rawPlan, err := loader.Graph.ForwardsPlan(migrations.MigrationKey{App: "app1", Name: "4_auto"})
		if err != nil {
			t.Fatal(err)
		}
		var unapplied []migrations.MigrationKey
		for _, k := range rawPlan {
			if _, ok := loader.AppliedMigrations[k]; !ok {
				unapplied = append(unapplied, k)
			}
		}
		loaderKeysLess(unapplied)
		want := []migrations.MigrationKey{
			{App: "app1", Name: "3_auto"},
			{App: "app1", Name: "4_auto"},
			{App: "app2", Name: "1_squashed_2"},
		}
		if !reflect.DeepEqual(unapplied, want) {
			t.Fatalf("plan=%v want=%v", unapplied, want)
		}
	})

	run("test_loading_squashed_erroneous", func(t *testing.T) {
		env := openMigTestDB(t)
		rec := migrations.NewMigrationRecorder(env.db)
		t.Cleanup(func() { _ = rec.Flush(ctx) })

		m1 := migrations.NewMigration("migrations", "1_auto")
		m2 := migrations.NewMigration("migrations", "2_auto")
		m2.Dependencies = []migrations.MigrationKey{{App: "migrations", Name: "1_auto"}}
		sq := migrations.NewMigration("migrations", "3_squashed_5")
		sq.Dependencies = []migrations.MigrationKey{{App: "migrations", Name: "2_auto"}}
		sq.Replaces = []migrations.MigrationKey{
			{App: "migrations", Name: "3_auto"},
			{App: "migrations", Name: "4_auto"},
			{App: "migrations", Name: "5_auto"},
		}
		m6 := migrations.NewMigration("migrations", "6_auto")
		m6.Dependencies = []migrations.MigrationKey{{App: "migrations", Name: "5_auto"}}
		m7 := migrations.NewMigration("migrations", "7_auto")
		m7.Dependencies = []migrations.MigrationKey{{App: "migrations", Name: "6_auto"}}

		loader, err := migrations.NewMigrationLoader(ctx, env.db,
			migrations.WithLoaderInstalledApps("migrations"),
			migrations.WithMigrationModules(map[string]migrations.MigrationModuleSpec{
				"migrations": {Module: "migrations.test_migrations_squashed_erroneous", Migrations: []*migrations.Migration{m1, m2, sq, m6, m7}},
			}),
		)
		if err != nil {
			t.Fatal(err)
		}
		wantMsg := "Migration migrations.6_auto depends on nonexistent node ('migrations', '5_auto'). Django tried to replace migration migrations.5_auto with any of [migrations.3_squashed_5] but wasn't able to because some of the replaced migrations are already applied."
		for _, apply := range []string{"1_auto", "2_auto", "3_auto", "4_auto"} {
			_ = rec.RecordApplied(ctx, "migrations", apply)
			err = loader.BuildGraph(ctx)
			if apply == "3_auto" || apply == "4_auto" {
				if err == nil || !strings.Contains(err.Error(), wantMsg) {
					t.Fatalf("after %s: expected error %q, got %v", apply, wantMsg, err)
				}
			} else if err != nil {
				t.Fatalf("after %s: unexpected err %v", apply, err)
			}
		}
	})

	run("test_check_consistent_history", func(t *testing.T) {
		env := openMigTestDB(t)
		rec := migrations.NewMigrationRecorder(env.db)
		t.Cleanup(func() { _ = rec.Flush(ctx) })

		loader, err := migrations.NewMigrationLoader(ctx, nil,
			migrations.WithLoaderInstalledApps("migrations"),
			migrations.WithMigrationModules(map[string]migrations.MigrationModuleSpec{
				"migrations": {Module: "migrations.test_migrations", Migrations: testMigrationsFixture()},
			}),
		)
		if err != nil {
			t.Fatal(err)
		}
		if err := loader.CheckConsistentHistory(ctx, env.db); err != nil {
			t.Fatal(err)
		}
		_ = rec.RecordApplied(ctx, "migrations", "0002_second")
		err = loader.CheckConsistentHistory(ctx, env.db)
		wantMsg := "Migration migrations.0002_second is applied before its dependency migrations.0001_initial on database 'default'."
		var incErr *migrations.InconsistentMigrationHistoryError
		if !errors.As(err, &incErr) || err.Error() != wantMsg {
			t.Fatalf("expected InconsistentMigrationHistoryError %q, got %v", wantMsg, err)
		}
	})

	run("test_check_consistent_history_squashed", func(t *testing.T) {
		env := openMigTestDB(t)
		rec := migrations.NewMigrationRecorder(env.db)
		t.Cleanup(func() { _ = rec.Flush(ctx) })

		m1 := migrations.NewMigration("migrations", "0001_initial")
		m2 := migrations.NewMigration("migrations", "0002_second")
		m2.Dependencies = []migrations.MigrationKey{{App: "migrations", Name: "0001_initial"}}
		m3 := migrations.NewMigration("migrations", "0003_third")
		m3.Dependencies = []migrations.MigrationKey{{App: "migrations", Name: "0002_second"}}
		sq := migrations.NewMigration("migrations", "0001_squashed_0002")
		sq.Replaces = []migrations.MigrationKey{{App: "migrations", Name: "0001_initial"}, {App: "migrations", Name: "0002_second"}}

		loader, err := migrations.NewMigrationLoader(ctx, nil,
			migrations.WithLoaderInstalledApps("migrations"),
			migrations.WithMigrationModules(map[string]migrations.MigrationModuleSpec{
				"migrations": {Module: "migrations.test_migrations_squashed_extra", Migrations: []*migrations.Migration{m1, m2, m3, sq}},
			}),
		)
		if err != nil {
			t.Fatal(err)
		}
		_ = rec.RecordApplied(ctx, "migrations", "0001_initial")
		_ = rec.RecordApplied(ctx, "migrations", "0002_second")
		if err := loader.CheckConsistentHistory(ctx, env.db); err != nil {
			t.Fatal(err)
		}
		_ = rec.RecordApplied(ctx, "migrations", "0003_third")
		if err := loader.CheckConsistentHistory(ctx, env.db); err != nil {
			t.Fatal(err)
		}
	})

	run("test_loading_squashed_ref_squashed", func(t *testing.T) {
		env := openMigTestDB(t)
		rec := migrations.NewMigrationRecorder(env.db)
		t.Cleanup(func() { _ = rec.Flush(ctx) })

		a1 := migrations.NewMigration("app1", "1_auto")
		a2 := migrations.NewMigration("app1", "2_auto")
		a2.Dependencies = []migrations.MigrationKey{{App: "app1", Name: "1_auto"}}
		a3 := migrations.NewMigration("app1", "3_auto")
		a3.Dependencies = []migrations.MigrationKey{{App: "app1", Name: "2_auto"}, {App: "app2", Name: "2_auto"}}
		aSq := migrations.NewMigration("app1", "2_squashed_3")
		aSq.Dependencies = []migrations.MigrationKey{{App: "app1", Name: "1_auto"}, {App: "app2", Name: "1_squashed_2"}}
		aSq.Replaces = []migrations.MigrationKey{{App: "app1", Name: "2_auto"}, {App: "app1", Name: "3_auto"}}
		a4 := migrations.NewMigration("app1", "4_auto")
		a4.Dependencies = []migrations.MigrationKey{{App: "app1", Name: "2_squashed_3"}}

		b1 := migrations.NewMigration("app2", "1_auto")
		b1.Dependencies = []migrations.MigrationKey{{App: "app1", Name: "1_auto"}}
		b2 := migrations.NewMigration("app2", "2_auto")
		b2.Dependencies = []migrations.MigrationKey{{App: "app2", Name: "1_auto"}}
		bSq := migrations.NewMigration("app2", "1_squashed_2")
		bSq.Dependencies = []migrations.MigrationKey{{App: "app1", Name: "1_auto"}}
		bSq.Replaces = []migrations.MigrationKey{{App: "app2", Name: "1_auto"}, {App: "app2", Name: "2_auto"}}

		loader, err := migrations.NewMigrationLoader(ctx, env.db,
			migrations.WithLoaderInstalledApps("app1", "app2"),
			migrations.WithMigrationModules(map[string]migrations.MigrationModuleSpec{
				"app1": {Module: "app1.migrations", Migrations: []*migrations.Migration{a1, a2, a3, aSq, a4}},
				"app2": {Module: "app2.migrations", Migrations: []*migrations.Migration{b1, b2, bSq}},
			}),
		)
		if err != nil {
			t.Fatal(err)
		}
		plan, err := loader.Graph.ForwardsPlan(migrations.MigrationKey{App: "app1", Name: "4_auto"})
		if err != nil {
			t.Fatal(err)
		}
		loaderKeysLess(plan)
		if !reflect.DeepEqual(plan, []migrations.MigrationKey{
			{App: "app1", Name: "1_auto"},
			{App: "app1", Name: "2_squashed_3"},
			{App: "app1", Name: "4_auto"},
			{App: "app2", Name: "1_squashed_2"},
		}) {
			t.Fatalf("unexpected plan: %v", plan)
		}

		// With replace_migrations=True, replaced node 3_auto is not in graph.
		if _, err := loader.Graph.ForwardsPlan(migrations.MigrationKey{App: "app1", Name: "3_auto"}); err == nil {
			t.Fatal("expected NodeNotFoundError for replaced 3_auto")
		}
		// With replace_migrations=False, 3_auto IS in graph.
		loader.ReplaceMigrations = false
		if err := loader.BuildGraph(ctx); err != nil {
			t.Fatal(err)
		}
		plan3, err := loader.Graph.ForwardsPlan(migrations.MigrationKey{App: "app1", Name: "3_auto"})
		if err != nil {
			t.Fatal(err)
		}
		loaderKeysLess(plan3)
		if !reflect.DeepEqual(plan3, []migrations.MigrationKey{
			{App: "app1", Name: "1_auto"},
			{App: "app1", Name: "2_auto"},
			{App: "app1", Name: "3_auto"},
			{App: "app2", Name: "1_auto"},
			{App: "app2", Name: "2_auto"},
		}) {
			t.Fatalf("unexpected non-replaced plan: %v", plan3)
		}

		loader.ReplaceMigrations = true
		_ = rec.RecordApplied(ctx, "app1", "1_auto")
		_ = rec.RecordApplied(ctx, "app1", "2_auto")
		if err := loader.BuildGraph(ctx); err != nil {
			t.Fatal(err)
		}
		rawPlan, err := loader.Graph.ForwardsPlan(migrations.MigrationKey{App: "app1", Name: "4_auto"})
		if err != nil {
			t.Fatal(err)
		}
		var rem []migrations.MigrationKey
		for _, k := range rawPlan {
			if _, ok := loader.AppliedMigrations[k]; !ok {
				rem = append(rem, k)
			}
		}
		loaderKeysLess(rem)
		if !reflect.DeepEqual(rem, []migrations.MigrationKey{
			{App: "app1", Name: "3_auto"},
			{App: "app1", Name: "4_auto"},
			{App: "app2", Name: "1_squashed_2"},
		}) {
			t.Fatalf("unexpected partially unsquashed plan: %v", rem)
		}

		_ = rec.RecordApplied(ctx, "app2", "1_auto")
		if err := loader.BuildGraph(ctx); err != nil {
			t.Fatal(err)
		}
		rawPlan, err = loader.Graph.ForwardsPlan(migrations.MigrationKey{App: "app1", Name: "4_auto"})
		if err != nil {
			t.Fatal(err)
		}
		rem = nil
		for _, k := range rawPlan {
			if _, ok := loader.AppliedMigrations[k]; !ok {
				rem = append(rem, k)
			}
		}
		loaderKeysLess(rem)
		if !reflect.DeepEqual(rem, []migrations.MigrationKey{
			{App: "app1", Name: "3_auto"},
			{App: "app1", Name: "4_auto"},
			{App: "app2", Name: "2_auto"},
		}) {
			t.Fatalf("unexpected both-unsquashed plan: %v", rem)
		}
	})

	run("test_ignore_files", func(t *testing.T) {
		env := openMigTestDB(t)
		dir := t.TempDir()
		for _, fn := range []string{"__init__.py", "0001_initial.py", ".util.py", "_util.py", "~util.py"} {
			if err := os.WriteFile(filepath.Join(dir, fn), []byte(""), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		loader, err := migrations.NewMigrationLoader(ctx, env.db,
			migrations.WithLoaderBuild(false),
			migrations.WithLoaderInstalledApps("migrations"),
			migrations.WithMigrationModules(map[string]migrations.MigrationModuleSpec{
				"migrations": {Module: "migrations.test_migrations_private", Dir: dir},
			}),
		)
		if err != nil {
			t.Fatal(err)
		}
		if err := loader.LoadDisk(); err != nil {
			t.Fatal(err)
		}
		var names []string
		for k := range loader.DiskMigrations {
			if k.App == "migrations" {
				names = append(names, k.Name)
			}
		}
		if !reflect.DeepEqual(names, []string{"0001_initial"}) {
			t.Fatalf("loaded migrations=%v", names)
		}
	})

	run("test_loading_namespace_package", func(t *testing.T) {
		env := openMigTestDB(t)
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "0001_initial.py"), []byte(""), 0o644); err != nil {
			t.Fatal(err)
		}
		loader, err := migrations.NewMigrationLoader(ctx, env.db,
			migrations.WithLoaderBuild(false),
			migrations.WithLoaderInstalledApps("migrations"),
			migrations.WithMigrationModules(map[string]migrations.MigrationModuleSpec{
				"migrations": {Module: "migrations.test_migrations_namespace_package", Dir: dir},
			}),
		)
		if err != nil {
			t.Fatal(err)
		}
		if err := loader.LoadDisk(); err != nil {
			t.Fatal(err)
		}
		if len(loader.DiskMigrations) != 0 {
			t.Fatalf("expected 0 disk migrations without __init__.py, got %d", len(loader.DiskMigrations))
		}
	})

	run("test_loading_package_without__file__", func(t *testing.T) {
		env := openMigTestDB(t)
		loader, err := migrations.NewMigrationLoader(ctx, env.db,
			migrations.WithLoaderBuild(false),
			migrations.WithLoaderInstalledApps("migrations"),
			migrations.WithMigrationModules(map[string]migrations.MigrationModuleSpec{
				"migrations": {Module: "migrations.test_migrations", Migrations: testMigrationsFixture()},
			}),
		)
		if err != nil {
			t.Fatal(err)
		}
		if err := loader.LoadDisk(); err != nil {
			t.Fatal(err)
		}
		var names []string
		for k := range loader.DiskMigrations {
			if k.App == "migrations" {
				names = append(names, k.Name)
			}
		}
		sort.Strings(names)
		if !reflect.DeepEqual(names, []string{"0001_initial", "0002_second"}) {
			t.Fatalf("loaded=%v", names)
		}
	})
}

func TestPycLoaderTests(t *testing.T) {
	run := func(name string, fn func(t *testing.T)) {
		t.Run("PycLoaderTests/"+name, fn)
	}

	ctx := context.Background()

	run("test_valid", func(t *testing.T) {
		env := openMigTestDB(t)
		dir := t.TempDir()
		_ = os.WriteFile(filepath.Join(dir, "__init__.py"), []byte(""), 0o644)
		// Valid recent magic bytes (>= 3400 LE, e.g. Python 3.12 ~ 3531).
		magic := []byte{0xcb, 0x0d, 0x0d, 0x0a, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}
		_ = os.WriteFile(filepath.Join(dir, "0001_initial.pyc"), magic, 0o644)
		loader, err := migrations.NewMigrationLoader(ctx, env.db,
			migrations.WithLoaderInstalledApps("migrations"),
			migrations.WithMigrationModules(map[string]migrations.MigrationModuleSpec{
				"migrations": {Module: "migrations.test_migrations", Dir: dir, Migrations: testMigrationsFixture()},
			}),
		)
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := loader.DiskMigrations[migrations.MigrationKey{App: "migrations", Name: "0001_initial"}]; !ok {
			t.Fatal("expected 0001_initial loaded from valid .pyc")
		}
	})

	run("test_invalid", func(t *testing.T) {
		env := openMigTestDB(t)
		dir := t.TempDir()
		_ = os.WriteFile(filepath.Join(dir, "__init__.py"), []byte(""), 0o644)
		staleMagic := []byte{0x00, 0x00, 0x00, 0x00}
		_ = os.WriteFile(filepath.Join(dir, "0001_initial.pyc"), staleMagic, 0o644)
		_, err := migrations.NewMigrationLoader(ctx, env.db,
			migrations.WithLoaderInstalledApps("migrations"),
			migrations.WithMigrationModules(map[string]migrations.MigrationModuleSpec{
				"migrations": {Module: "tmp.migrations", Dir: dir},
			}),
		)
		if err == nil || !strings.Contains(err.Error(), "as it appears to be a stale .pyc file.") {
			t.Fatalf("expected stale .pyc error, got %v", err)
		}
	})
}
