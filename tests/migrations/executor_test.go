package migrations_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/db/migrations"
	"github.com/jlmorton/gjango/db/types"
	"github.com/jlmorton/gjango/ormtest"
)

func boolPtr(b bool) *bool { return &b }

func autoPKField(name string) migrations.FieldState {
	if name == "" {
		name = "id"
	}
	return migrations.FieldState{
		Name:        name,
		Attname:     name,
		Column:      name,
		Type:        "AutoField",
		PrimaryKey:  true,
		AutoCreated: true,
	}
}

func basicMigrationsFixtures() []*migrations.Migration {
	m1 := migrations.NewMigration("migrations", "0001_initial",
		&migrations.CreateModel{
			Name: "Author",
			Fields: []migrations.FieldState{
				autoPKField("id"),
				charField("name", 255),
				{Name: "slug", Attname: "slug", Column: "slug", Type: "SlugField", MaxLength: 50, Null: true},
				{Name: "age", Attname: "age", Column: "age", Type: "IntegerField", HasDefault: true, Default: 0},
				{Name: "silly_field", Attname: "silly_field", Column: "silly_field", Type: "BooleanField", HasDefault: true, Default: false},
			},
		},
		&migrations.CreateModel{
			Name: "Tribble",
			Fields: []migrations.FieldState{
				autoPKField("id"),
				{Name: "fluffy", Attname: "fluffy", Column: "fluffy", Type: "BooleanField", HasDefault: true, Default: true},
			},
		},
		&migrations.AddField{
			ModelName: "tribble",
			Name:      "bool",
			Field:     migrations.FieldState{Name: "bool", Column: "bool", Type: "BooleanField", HasDefault: true, Default: false},
		},
		&migrations.AlterUniqueTogether{
			Name:           "author",
			UniqueTogether: [][]string{{"name", "slug"}},
		},
	)
	m1.Initial = boolPtr(true)

	m2 := migrations.NewMigration("migrations", "0002_second",
		&migrations.DeleteModel{Name: "Tribble"},
		&migrations.RemoveField{ModelName: "Author", Name: "silly_field"},
		&migrations.AddField{
			ModelName: "Author",
			Name:      "rating",
			Field:     migrations.FieldState{Name: "rating", Column: "rating", Type: "IntegerField", HasDefault: true, Default: 0},
		},
		&migrations.CreateModel{
			Name: "Book",
			Fields: []migrations.FieldState{
				autoPKField("id"),
				{
					Name: "author", Attname: "author_id", Column: "author_id", Type: "ForeignKey", Null: true,
					Relation: &migrations.RelationState{Kind: "fk", TargetModel: "migrations.Author", OnDelete: types.SET_NULL},
				},
			},
		},
	)
	m2.Dependencies = []migrations.MigrationKey{{App: "migrations", Name: "0001_initial"}}
	return []*migrations.Migration{m1, m2}
}

func squashedMigrationsFixtures() []*migrations.Migration {
	m1 := migrations.NewMigration("migrations", "0001_initial",
		&migrations.CreateModel{
			Name: "Author",
			Fields: []migrations.FieldState{
				autoPKField("id"),
				charField("name", 255),
				{Name: "slug", Attname: "slug", Column: "slug", Type: "SlugField", MaxLength: 50, Null: true},
				{Name: "age", Attname: "age", Column: "age", Type: "IntegerField", HasDefault: true, Default: 0},
				{Name: "silly_field", Attname: "silly_field", Column: "silly_field", Type: "BooleanField", HasDefault: true, Default: false},
			},
		},
		&migrations.CreateModel{
			Name: "Tribble",
			Fields: []migrations.FieldState{
				autoPKField("id"),
				{Name: "fluffy", Attname: "fluffy", Column: "fluffy", Type: "BooleanField", HasDefault: true, Default: true},
			},
		},
	)
	m2 := migrations.NewMigration("migrations", "0002_second",
		&migrations.DeleteModel{Name: "Tribble"},
		&migrations.RemoveField{ModelName: "Author", Name: "silly_field"},
		&migrations.AddField{
			ModelName: "Author",
			Name:      "rating",
			Field:     migrations.FieldState{Name: "rating", Column: "rating", Type: "IntegerField", HasDefault: true, Default: 0},
		},
		&migrations.CreateModel{
			Name: "Book",
			Fields: []migrations.FieldState{
				autoPKField("id"),
				{
					Name: "author", Attname: "author_id", Column: "author_id", Type: "ForeignKey", Null: true,
					Relation: &migrations.RelationState{Kind: "fk", TargetModel: "migrations.Author", OnDelete: types.SET_NULL},
				},
			},
		},
	)
	m2.Dependencies = []migrations.MigrationKey{{App: "migrations", Name: "0001_initial"}}

	sq := migrations.NewMigration("migrations", "0001_squashed_0002",
		&migrations.CreateModel{
			Name: "Author",
			Fields: []migrations.FieldState{
				autoPKField("id"),
				charField("name", 255),
				{Name: "slug", Attname: "slug", Column: "slug", Type: "SlugField", MaxLength: 50, Null: true},
				{Name: "age", Attname: "age", Column: "age", Type: "IntegerField", HasDefault: true, Default: 0},
				{Name: "rating", Attname: "rating", Column: "rating", Type: "IntegerField", HasDefault: true, Default: 0},
			},
		},
		&migrations.CreateModel{
			Name: "Book",
			Fields: []migrations.FieldState{
				autoPKField("id"),
				{
					Name: "author", Attname: "author_id", Column: "author_id", Type: "ForeignKey", Null: true,
					Relation: &migrations.RelationState{Kind: "fk", TargetModel: "migrations.Author", OnDelete: types.SET_NULL},
				},
			},
		},
	)
	sq.Replaces = []migrations.MigrationKey{
		{App: "migrations", Name: "0001_initial"},
		{App: "migrations", Name: "0002_second"},
	}
	return []*migrations.Migration{m1, m2, sq}
}

func TestExecutorTests(t *testing.T) {
	ctx := context.Background()
	run := func(name string, fn func(t *testing.T, env *migTestEnv)) {
		t.Run("ExecutorTests/"+name, func(t *testing.T) {
			env := openMigTestDB(t)
			fn(t, env)
		})
	}

	// 1
	run("test_run", func(t *testing.T, env *migTestEnv) {
		migs := basicMigrationsFixtures()
		exec, err := migrations.NewMigrationExecutor(ctx, env.db, migs)
		ormtest.AssertNoError(t, err)
		target2 := migrations.MigrationKey{App: "migrations", Name: "0002_second"}
		plan, err := exec.MigrationPlan(ctx, []migrations.MigrationKey{target2}, false)
		ormtest.AssertNoError(t, err)
		wantPlan := []migrations.PlanStep{
			{Migration: exec.Graph.Nodes[migrations.MigrationKey{App: "migrations", Name: "0001_initial"}], Backwards: false},
			{Migration: exec.Graph.Nodes[target2], Backwards: false},
		}
		if !reflect.DeepEqual(plan, wantPlan) {
			t.Fatalf("plan = %+v, want %+v", plan, wantPlan)
		}
		env.assertTableNotExists(t, "migrations_author")
		env.assertTableNotExists(t, "migrations_book")

		_, err = exec.Migrate(ctx, []migrations.MigrationKey{target2})
		ormtest.AssertNoError(t, err)
		env.assertTableExists(t, "migrations_author")
		env.assertTableExists(t, "migrations_book")

		ormtest.AssertNoError(t, exec.BuildGraph(ctx))
		zeroTarget := []migrations.MigrationKey{{App: "migrations", Name: ""}}
		bPlan, err := exec.MigrationPlan(ctx, zeroTarget, false)
		ormtest.AssertNoError(t, err)
		wantBack := []migrations.PlanStep{
			{Migration: exec.Graph.Nodes[target2], Backwards: true},
			{Migration: exec.Graph.Nodes[migrations.MigrationKey{App: "migrations", Name: "0001_initial"}], Backwards: true},
		}
		if !reflect.DeepEqual(bPlan, wantBack) {
			t.Fatalf("backwards plan = %+v, want %+v", bPlan, wantBack)
		}
		_, err = exec.Migrate(ctx, zeroTarget)
		ormtest.AssertNoError(t, err)
		env.assertTableNotExists(t, "migrations_author")
		env.assertTableNotExists(t, "migrations_book")
	})

	// 2
	run("test_run_with_squashed", func(t *testing.T, env *migTestEnv) {
		migs := squashedMigrationsFixtures()
		exec, err := migrations.NewMigrationExecutor(ctx, env.db, migs)
		ormtest.AssertNoError(t, err)
		var leaves []migrations.MigrationKey
		for _, k := range exec.Graph.LeafNodes("") {
			if k.App == "migrations" {
				leaves = append(leaves, k)
			}
		}
		sqKey := migrations.MigrationKey{App: "migrations", Name: "0001_squashed_0002"}
		if !slices.Equal(leaves, []migrations.MigrationKey{sqKey}) {
			t.Fatalf("leaves = %v, want [%v]", leaves, sqKey)
		}
		plan, err := exec.MigrationPlan(ctx, []migrations.MigrationKey{sqKey}, false)
		ormtest.AssertNoError(t, err)
		if !reflect.DeepEqual(plan, []migrations.PlanStep{{Migration: exec.Graph.Nodes[sqKey], Backwards: false}}) {
			t.Fatalf("plan = %+v", plan)
		}
		env.assertTableNotExists(t, "migrations_author")
		env.assertTableNotExists(t, "migrations_book")
		_, err = exec.Migrate(ctx, []migrations.MigrationKey{sqKey})
		ormtest.AssertNoError(t, err)
		env.assertTableExists(t, "migrations_author")
		env.assertTableExists(t, "migrations_book")

		ormtest.AssertNoError(t, exec.BuildGraph(ctx))
		zeroTarget := []migrations.MigrationKey{{App: "migrations", Name: ""}}
		bPlan, err := exec.MigrationPlan(ctx, zeroTarget, false)
		ormtest.AssertNoError(t, err)
		if !reflect.DeepEqual(bPlan, []migrations.PlanStep{{Migration: exec.Graph.Nodes[sqKey], Backwards: true}}) {
			t.Fatalf("bPlan = %+v", bPlan)
		}
		_, err = exec.Migrate(ctx, zeroTarget)
		ormtest.AssertNoError(t, err)
		env.assertTableNotExists(t, "migrations_author")
		env.assertTableNotExists(t, "migrations_book")
	})

	// 3
	run("test_migrate_backward_to_squashed_migration", func(t *testing.T, env *migTestEnv) {
		migs := squashedMigrationsFixtures()
		exec, err := migrations.NewMigrationExecutor(ctx, env.db, migs)
		ormtest.AssertNoError(t, err)
		sqKey := migrations.MigrationKey{App: "migrations", Name: "0001_squashed_0002"}
		env.assertTableNotExists(t, "migrations_author")
		env.assertTableNotExists(t, "migrations_book")
		_, err = exec.Migrate(ctx, []migrations.MigrationKey{sqKey})
		ormtest.AssertNoError(t, err)
		env.assertTableExists(t, "migrations_author")
		env.assertTableExists(t, "migrations_book")

		ormtest.AssertNoError(t, exec.BuildGraph(ctx))
		_, err = exec.Migrate(ctx, []migrations.MigrationKey{{App: "migrations", Name: "0001_initial"}})
		ormtest.AssertNoError(t, err)
		env.assertTableExists(t, "migrations_author")
		env.assertTableNotExists(t, "migrations_book")

		exec2, err := migrations.NewMigrationExecutor(ctx, env.db, migs)
		ormtest.AssertNoError(t, err)
		_, err = exec2.Migrate(ctx, []migrations.MigrationKey{{App: "migrations", Name: ""}})
		ormtest.AssertNoError(t, err)
		env.assertTableNotExists(t, "migrations_author")
		env.assertTableNotExists(t, "migrations_book")
	})

	// 4
	run("test_non_atomic_migration", func(t *testing.T, env *migTestEnv) {
		abortErr := errors.New("Abort migration")
		raiseErr := func(apps *migrations.StateApps, se backend.SchemaEditor) error {
			m, err := apps.GetModel("migrations", "Publisher")
			if err != nil {
				return err
			}
			ph := env.db.Operations().Placeholder(1)
			_, err = apps.DB().ExecContext(apps.Context(), fmt.Sprintf("INSERT INTO %s (name) VALUES (%s)", env.db.Operations().QuoteName(m.DBTable), ph), "Test Publisher")
			if err != nil {
				return err
			}
			return abortErr
		}
		m1 := migrations.NewMigration("migrations", "0001_initial",
			&migrations.CreateModel{
				Name:   "Publisher",
				Fields: []migrations.FieldState{{Name: "name", Attname: "name", Column: "name", Type: "CharField", MaxLength: 255, PrimaryKey: true}},
			},
			&migrations.RunGo{Code: raiseErr},
			&migrations.CreateModel{
				Name: "Book",
				Fields: []migrations.FieldState{
					{Name: "title", Attname: "title", Column: "title", Type: "CharField", MaxLength: 255, PrimaryKey: true},
					{Name: "publisher", Attname: "publisher_id", Column: "publisher_id", Type: "ForeignKey", Null: true, Relation: &migrations.RelationState{Kind: "fk", TargetModel: "migrations.Publisher", OnDelete: types.SET_NULL}},
				},
			},
		)
		m1.Atomic = boolPtr(false)
		exec, err := migrations.NewMigrationExecutor(ctx, env.db, []*migrations.Migration{m1})
		ormtest.AssertNoError(t, err)
		_, err = exec.Migrate(ctx, []migrations.MigrationKey{{App: "migrations", Name: "0001_initial"}})
		if err == nil || !strings.Contains(err.Error(), "Abort migration") {
			t.Fatalf("expected Abort migration error, got %v", err)
		}
		env.assertTableExists(t, "migrations_publisher")
		var cnt int
		err = env.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM "+env.db.Operations().QuoteName("migrations_publisher")).Scan(&cnt)
		ormtest.AssertNoError(t, err)
		if cnt != 1 {
			t.Fatalf("expected committed Publisher row in non-atomic migration, got %d", cnt)
		}
		env.assertTableNotExists(t, "migrations_book")
	})

	// 5
	run("test_atomic_operation_in_non_atomic_migration", func(t *testing.T, env *migTestEnv) {
		abortErr := errors.New("Abort migration")
		raiseErr := func(apps *migrations.StateApps, se backend.SchemaEditor) error {
			m, err := apps.GetModel("migrations", "Editor")
			if err != nil {
				return err
			}
			ph := env.db.Operations().Placeholder(1)
			_, err = apps.DB().ExecContext(apps.Context(), fmt.Sprintf("INSERT INTO %s (name) VALUES (%s)", env.db.Operations().QuoteName(m.DBTable), ph), "Test Editor")
			if err != nil {
				return err
			}
			return abortErr
		}
		m1 := migrations.NewMigration("migrations", "0001_initial",
			&migrations.CreateModel{
				Name:   "Editor",
				Fields: []migrations.FieldState{{Name: "name", Attname: "name", Column: "name", Type: "CharField", MaxLength: 255, PrimaryKey: true}},
			},
			&migrations.RunGo{Code: raiseErr, ReverseCode: raiseErr, IsAtomic: boolPtr(true)},
		)
		m1.Atomic = boolPtr(false)
		exec, err := migrations.NewMigrationExecutor(ctx, env.db, []*migrations.Migration{m1})
		ormtest.AssertNoError(t, err)
		_, err = exec.Migrate(ctx, []migrations.MigrationKey{{App: "migrations", Name: "0001_initial"}})
		if err == nil || !strings.Contains(err.Error(), "Abort migration") {
			t.Fatalf("expected Abort migration error, got %v", err)
		}
		var cnt int
		err = env.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM "+env.db.Operations().QuoteName("migrations_editor")).Scan(&cnt)
		ormtest.AssertNoError(t, err)
		if cnt != 0 {
			t.Fatalf("expected rolled-back Editor insert on atomic op, got %d", cnt)
		}
		_, err = exec.Migrate(ctx, []migrations.MigrationKey{{App: "migrations", Name: "0001_initial"}}, migrations.WithFake(true))
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, exec.BuildGraph(ctx))
		_, err = exec.Migrate(ctx, []migrations.MigrationKey{{App: "migrations", Name: ""}})
		if err == nil || !strings.Contains(err.Error(), "Abort migration") {
			t.Fatalf("expected Abort migration on backwards atomic op, got %v", err)
		}
		err = env.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM "+env.db.Operations().QuoteName("migrations_editor")).Scan(&cnt)
		ormtest.AssertNoError(t, err)
		if cnt != 0 {
			t.Fatalf("expected rolled-back Editor insert on backwards atomic op, got %d", cnt)
		}
	})

	// 6
	run("test_empty_plan", func(t *testing.T, env *migTestEnv) {
		migs := basicMigrationsFixtures()
		m2Other := migrations.NewMigration("migrations2", "0001_initial",
			&migrations.CreateModel{
				Name:   "OtherAuthor",
				Fields: []migrations.FieldState{autoPKField("id"), charField("name", 255)},
			},
		)
		m2Other.Dependencies = []migrations.MigrationKey{{App: "migrations", Name: "0002_second"}}
		allMigs := append(migs, m2Other)

		exec, err := migrations.NewMigrationExecutor(ctx, env.db, allMigs)
		ormtest.AssertNoError(t, err)
		targets := []migrations.MigrationKey{
			{App: "migrations", Name: "0002_second"},
			{App: "migrations2", Name: "0001_initial"},
		}
		plan, err := exec.MigrationPlan(ctx, targets, false)
		ormtest.AssertNoError(t, err)
		wantPlan := []migrations.PlanStep{
			{Migration: exec.Graph.Nodes[migrations.MigrationKey{App: "migrations", Name: "0001_initial"}], Backwards: false},
			{Migration: exec.Graph.Nodes[migrations.MigrationKey{App: "migrations", Name: "0002_second"}], Backwards: false},
			{Migration: exec.Graph.Nodes[migrations.MigrationKey{App: "migrations2", Name: "0001_initial"}], Backwards: false},
		}
		if !reflect.DeepEqual(plan, wantPlan) {
			t.Fatalf("plan = %+v, want %+v", plan, wantPlan)
		}
		_, err = exec.Migrate(ctx, targets, migrations.WithFake(true))
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, exec.BuildGraph(ctx))

		plan2, err := exec.MigrationPlan(ctx, targets, false)
		ormtest.AssertNoError(t, err)
		if len(plan2) != 0 {
			t.Fatalf("expected empty plan, got %+v", plan2)
		}
		state, err := exec.Migrate(ctx, targets)
		ormtest.AssertNoError(t, err)
		for _, mk := range []migrations.ModelKey{
			migrations.NewModelKey("migrations", "book"),
			migrations.NewModelKey("migrations", "author"),
			migrations.NewModelKey("migrations2", "otherauthor"),
		} {
			if _, ok := state.Models[mk]; !ok {
				t.Fatalf("expected %s in state.Models", mk)
			}
		}
	})

	// 7
	run("test_mixed_plan_not_supported", func(t *testing.T, env *migTestEnv) {
		migs := basicMigrationsFixtures()
		m2NoDeps := migrations.NewMigration("migrations2", "0001_initial",
			&migrations.CreateModel{
				Name:   "OtherAuthor",
				Fields: []migrations.FieldState{autoPKField("id"), charField("name", 255)},
			},
		)
		allMigs := append(migs, m2NoDeps)
		exec, err := migrations.NewMigrationExecutor(ctx, env.db, allMigs)
		ormtest.AssertNoError(t, err)
		plan, err := exec.MigrationPlan(ctx, []migrations.MigrationKey{{App: "migrations", Name: "0002_second"}}, false)
		ormtest.AssertNoError(t, err)
		_, err = exec.Migrate(ctx, nil, migrations.WithPlan(plan))
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, exec.BuildGraph(ctx))

		mixedPlan, err := exec.MigrationPlan(ctx, []migrations.MigrationKey{
			{App: "migrations", Name: ""},
			{App: "migrations2", Name: "0001_initial"},
		}, false)
		ormtest.AssertNoError(t, err)
		_, err = exec.Migrate(ctx, nil, migrations.WithPlan(mixedPlan))
		impErr, ok := err.(*migrations.InvalidMigrationPlanError)
		if !ok {
			t.Fatalf("expected *InvalidMigrationPlanError, got %T (%v)", err, err)
		}
		wantMsg := "Migration plans with both forwards and backwards migrations are not supported."
		if !strings.Contains(impErr.Error(), wantMsg) {
			t.Fatalf("error = %q, want substring %q", impErr.Error(), wantMsg)
		}
		wantMixed := []migrations.PlanStep{
			{Migration: exec.Graph.Nodes[migrations.MigrationKey{App: "migrations", Name: "0002_second"}], Backwards: true},
			{Migration: exec.Graph.Nodes[migrations.MigrationKey{App: "migrations", Name: "0001_initial"}], Backwards: true},
			{Migration: exec.Graph.Nodes[migrations.MigrationKey{App: "migrations2", Name: "0001_initial"}], Backwards: false},
		}
		if !reflect.DeepEqual(impErr.Plan, wantMixed) {
			t.Fatalf("impErr.Plan = %+v, want %+v", impErr.Plan, wantMixed)
		}

		ormtest.AssertNoError(t, exec.BuildGraph(ctx))
		_, err = exec.Migrate(ctx, []migrations.MigrationKey{{App: "migrations", Name: ""}, {App: "migrations2", Name: ""}})
		ormtest.AssertNoError(t, err)
		env.assertTableNotExists(t, "migrations_author")
		env.assertTableNotExists(t, "migrations_book")
		env.assertTableNotExists(t, "migrations2_otherauthor")
	})

	// 8
	run("test_soft_apply", func(t *testing.T, env *migTestEnv) {
		var lastFake *bool
		cb := func(action string, m *migrations.Migration, fake bool) {
			f := fake
			lastFake = &f
		}
		m1 := basicMigrationsFixtures()[0]
		exec, err := migrations.NewMigrationExecutor(ctx, env.db, []*migrations.Migration{m1}, migrations.WithProgressCallback(cb))
		ormtest.AssertNoError(t, err)
		env.assertTableNotExists(t, "migrations_author")
		env.assertTableNotExists(t, "migrations_tribble")
		_, err = exec.Migrate(ctx, []migrations.MigrationKey{{App: "migrations", Name: "0001_initial"}})
		ormtest.AssertNoError(t, err)
		env.assertTableExists(t, "migrations_author")
		env.assertTableExists(t, "migrations_tribble")
		if lastFake == nil || *lastFake {
			t.Fatalf("expected faked=false, got %v", lastFake)
		}
		ormtest.AssertNoError(t, exec.BuildGraph(ctx))
		_, err = exec.Migrate(ctx, []migrations.MigrationKey{{App: "migrations", Name: ""}}, migrations.WithFake(true))
		ormtest.AssertNoError(t, err)
		env.assertTableExists(t, "migrations_author")
		env.assertTableExists(t, "migrations_tribble")
		if lastFake == nil || !*lastFake {
			t.Fatalf("expected faked=true, got %v", lastFake)
		}
		ormtest.AssertNoError(t, exec.BuildGraph(ctx))
		_, err = exec.Migrate(ctx, []migrations.MigrationKey{{App: "migrations", Name: "0001_initial"}})
		if err == nil {
			t.Fatal("expected database error applying duplicate table without fake_initial")
		}
		lastFake = nil
		_, err = exec.Migrate(ctx, []migrations.MigrationKey{{App: "migrations", Name: "0001_initial"}}, migrations.WithFakeInitial(true))
		ormtest.AssertNoError(t, err)
		if lastFake == nil || !*lastFake {
			t.Fatalf("expected fake_initial to soft-apply with faked=true, got %v", lastFake)
		}
		ormtest.AssertNoError(t, exec.BuildGraph(ctx))
		_, err = exec.Migrate(ctx, []migrations.MigrationKey{{App: "migrations", Name: ""}})
		ormtest.AssertNoError(t, err)
		env.assertTableNotExists(t, "migrations_author")
		env.assertTableNotExists(t, "migrations_tribble")
	})

	// 9
	run("test_custom_user", func(t *testing.T, env *migTestEnv) {
		mUser := migrations.NewMigration("migrations", "0001_initial",
			&migrations.CreateModel{
				Name: "Author",
				Fields: []migrations.FieldState{
					autoPKField("id"),
					charField("name", 255),
				},
			},
			&migrations.CreateModel{
				Name: "Tribble",
				Fields: []migrations.FieldState{
					autoPKField("id"),
					{
						Name: "author", Attname: "author_id", Column: "author_id", Type: "ForeignKey",
						Relation: &migrations.RelationState{Kind: "fk", TargetModel: "migrations.Author", ToField: "id", OnDelete: types.CASCADE},
					},
				},
			},
		)
		mUser.Initial = boolPtr(true)
		mAuth := migrations.NewMigration("auth", "0001_initial",
			&migrations.CreateModel{
				Name: "User",
				Fields: []migrations.FieldState{
					autoPKField("id"),
					charField("username", 150),
				},
				Options: migrations.ModelOptions{Swapped: "AUTH_USER_MODEL"},
			},
		)
		mAuth.Initial = boolPtr(true)
		mUser.Dependencies = []migrations.MigrationKey{{App: "auth", Name: "0001_initial"}}

		exec, err := migrations.NewMigrationExecutor(ctx, env.db, []*migrations.Migration{mAuth, mUser})
		ormtest.AssertNoError(t, err)
		env.assertTableNotExists(t, "migrations_author")
		env.assertTableNotExists(t, "migrations_tribble")
		state, err := exec.Migrate(ctx, []migrations.MigrationKey{{App: "migrations", Name: "0001_initial"}})
		ormtest.AssertNoError(t, err)
		env.assertTableExists(t, "migrations_author")
		env.assertTableExists(t, "migrations_tribble")
		env.assertTableNotExists(t, "auth_user")

		// Swapped custom user model migration has no unmanaged table to detect missing -> soft-applies cleanly when table exists.
		// Verify soft-apply detection on migrations.0001_initial (real table exists).
		soft, _, err := exec.DetectSoftApplied(ctx, migrations.NewProjectState(), mUser)
		ormtest.AssertNoError(t, err)
		if !soft {
			t.Fatal("expected DetectSoftApplied true for custom user migrations.0001_initial")
		}
		_ = state
		ormtest.AssertNoError(t, exec.BuildGraph(ctx))
		_, err = exec.Migrate(ctx, []migrations.MigrationKey{{App: "migrations", Name: ""}, {App: "auth", Name: ""}})
		ormtest.AssertNoError(t, err)
		env.assertTableNotExists(t, "migrations_author")
		env.assertTableNotExists(t, "migrations_tribble")
	})

	// 10
	run("test_detect_soft_applied_add_field_manytomanyfield", func(t *testing.T, env *migTestEnv) {
		m1 := migrations.NewMigration("migrations", "0001_initial",
			&migrations.CreateModel{Name: "Project", Fields: []migrations.FieldState{autoPKField("id")}},
			&migrations.CreateModel{Name: "Task", Fields: []migrations.FieldState{autoPKField("id")}},
			&migrations.AddField{
				ModelName: "project", Name: "tasks",
				Field: migrations.FieldState{Name: "tasks", Type: "ManyToManyField", Relation: &migrations.RelationState{Kind: "m2m", TargetModel: "Task"}},
			},
		)
		m1.Initial = boolPtr(true)
		m2 := migrations.NewMigration("migrations", "0002_initial",
			&migrations.AddField{
				ModelName: "task", Name: "projects",
				Field: migrations.FieldState{Name: "projects", Type: "ManyToManyField", Relation: &migrations.RelationState{Kind: "m2m", TargetModel: "Project"}},
			},
		)
		m2.Initial = boolPtr(true)
		m2.Dependencies = []migrations.MigrationKey{{App: "migrations", Name: "0001_initial"}}

		tables := []string{"migrations_project", "migrations_task", "migrations_project_tasks", "migrations_task_projects"}
		exec, err := migrations.NewMigrationExecutor(ctx, env.db, []*migrations.Migration{m1, m2})
		ormtest.AssertNoError(t, err)

		_, err = exec.Migrate(ctx, []migrations.MigrationKey{{App: "migrations", Name: "0001_initial"}})
		ormtest.AssertNoError(t, err)
		_, err = exec.Migrate(ctx, []migrations.MigrationKey{{App: "migrations", Name: ""}}, migrations.WithFake(true))
		ormtest.AssertNoError(t, err)
		for _, tbl := range tables[:3] {
			env.assertTableExists(t, tbl)
		}

		soft1, _, err := exec.DetectSoftApplied(ctx, nil, m1)
		ormtest.AssertNoError(t, err)
		if !soft1 {
			t.Fatal("expected 0001_initial DetectSoftApplied=true")
		}
		soft2, _, err := exec.DetectSoftApplied(ctx, nil, m2)
		ormtest.AssertNoError(t, err)
		if soft2 {
			t.Fatal("expected 0002_initial DetectSoftApplied=false")
		}

		ormtest.AssertNoError(t, exec.BuildGraph(ctx))
		_, err = exec.Migrate(ctx, []migrations.MigrationKey{{App: "migrations", Name: "0001_initial"}}, migrations.WithFake(true))
		ormtest.AssertNoError(t, err)
		_, err = exec.Migrate(ctx, []migrations.MigrationKey{{App: "migrations", Name: "0002_initial"}})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, exec.BuildGraph(ctx))
		_, err = exec.Migrate(ctx, []migrations.MigrationKey{{App: "migrations", Name: ""}}, migrations.WithFake(true))
		ormtest.AssertNoError(t, err)
		soft2After, _, err := exec.DetectSoftApplied(ctx, nil, m2)
		ormtest.AssertNoError(t, err)
		if !soft2After {
			t.Fatal("expected 0002_initial DetectSoftApplied=true after table creation")
		}

		// Drop M2M tables: 0001_initial should now report soft=false.
		for _, tbl := range tables[2:] {
			_, err = env.db.ExecContext(ctx, "DROP TABLE "+env.db.Operations().QuoteName(tbl))
			ormtest.AssertNoError(t, err)
		}
		soft1AfterDrop, _, err := exec.DetectSoftApplied(ctx, nil, m1)
		ormtest.AssertNoError(t, err)
		if soft1AfterDrop {
			t.Fatal("expected 0001_initial DetectSoftApplied=false with M2M table missing")
		}
		for _, tbl := range tables[:2] {
			_, err = env.db.ExecContext(ctx, "DROP TABLE "+env.db.Operations().QuoteName(tbl))
			ormtest.AssertNoError(t, err)
		}
		for _, tbl := range tables {
			env.assertTableNotExists(t, tbl)
		}
	})

	lookupErrorFixtures := func() []*migrations.Migration {
		cm := func(app, name string, deps []migrations.MigrationKey, extra ...migrations.FieldState) *migrations.Migration {
			fields := append([]migrations.FieldState{autoPKField("id")}, extra...)
			m := migrations.NewMigration(app, name, &migrations.CreateModel{Name: strings.ToUpper(name[len(name)-2:]), Fields: fields})
			m.Dependencies = deps
			return m
		}
		a1 := cm("lookuperror_a", "0001_initial", nil)
		a1.Operations[0].(*migrations.CreateModel).Name = "A1"
		a2 := migrations.NewMigration("lookuperror_a", "0002_a2", &migrations.CreateModel{Name: "A2", Fields: []migrations.FieldState{autoPKField("id")}})
		a2.Dependencies = []migrations.MigrationKey{{App: "lookuperror_a", Name: "0001_initial"}}
		a3 := migrations.NewMigration("lookuperror_a", "0003_a3", &migrations.CreateModel{
			Name: "A3",
			Fields: []migrations.FieldState{
				autoPKField("id"),
				{Name: "b2", Attname: "b2_id", Column: "b2_id", Type: "ForeignKey", Relation: &migrations.RelationState{Kind: "fk", TargetModel: "lookuperror_b.B2", OnDelete: types.CASCADE}},
				{Name: "c2", Attname: "c2_id", Column: "c2_id", Type: "ForeignKey", Relation: &migrations.RelationState{Kind: "fk", TargetModel: "lookuperror_c.C2", OnDelete: types.CASCADE}},
			},
		})
		a3.Dependencies = []migrations.MigrationKey{
			{App: "lookuperror_c", Name: "0002_c2"},
			{App: "lookuperror_b", Name: "0002_b2"},
			{App: "lookuperror_a", Name: "0002_a2"},
		}
		a4 := migrations.NewMigration("lookuperror_a", "0004_a4", &migrations.CreateModel{Name: "A4", Fields: []migrations.FieldState{autoPKField("id")}})
		a4.Dependencies = []migrations.MigrationKey{{App: "lookuperror_a", Name: "0003_a3"}}

		b1 := migrations.NewMigration("lookuperror_b", "0001_initial", &migrations.CreateModel{Name: "B1", Fields: []migrations.FieldState{autoPKField("id")}})
		b2 := migrations.NewMigration("lookuperror_b", "0002_b2", &migrations.CreateModel{
			Name: "B2",
			Fields: []migrations.FieldState{
				autoPKField("id"),
				{Name: "a1", Attname: "a1_id", Column: "a1_id", Type: "ForeignKey", Relation: &migrations.RelationState{Kind: "fk", TargetModel: "lookuperror_a.A1", OnDelete: types.CASCADE}},
			},
		})
		b2.Dependencies = []migrations.MigrationKey{{App: "lookuperror_a", Name: "0002_a2"}, {App: "lookuperror_b", Name: "0001_initial"}}
		b3 := migrations.NewMigration("lookuperror_b", "0003_b3", &migrations.CreateModel{Name: "B3", Fields: []migrations.FieldState{autoPKField("id")}})
		b3.Dependencies = []migrations.MigrationKey{{App: "lookuperror_b", Name: "0002_b2"}}

		c1 := migrations.NewMigration("lookuperror_c", "0001_initial", &migrations.CreateModel{Name: "C1", Fields: []migrations.FieldState{autoPKField("id")}})
		c2 := migrations.NewMigration("lookuperror_c", "0002_c2", &migrations.CreateModel{
			Name: "C2",
			Fields: []migrations.FieldState{
				autoPKField("id"),
				{Name: "a1", Attname: "a1_id", Column: "a1_id", Type: "ForeignKey", Relation: &migrations.RelationState{Kind: "fk", TargetModel: "lookuperror_a.A1", OnDelete: types.CASCADE}},
			},
		})
		c2.Dependencies = []migrations.MigrationKey{{App: "lookuperror_a", Name: "0002_a2"}, {App: "lookuperror_c", Name: "0001_initial"}}
		c3 := migrations.NewMigration("lookuperror_c", "0003_c3", &migrations.CreateModel{Name: "C3", Fields: []migrations.FieldState{autoPKField("id")}})
		c3.Dependencies = []migrations.MigrationKey{{App: "lookuperror_c", Name: "0002_c2"}}

		return []*migrations.Migration{a1, a2, a3, a4, b1, b2, b3, c1, c2, c3}
	}

	// 11
	run("test_unrelated_model_lookups_forwards", func(t *testing.T, env *migTestEnv) {
		exec, err := migrations.NewMigrationExecutor(ctx, env.db, lookupErrorFixtures())
		ormtest.AssertNoError(t, err)
		_, err = exec.Migrate(ctx, []migrations.MigrationKey{{App: "lookuperror_b", Name: "0003_b3"}})
		ormtest.AssertNoError(t, err)
		env.assertTableExists(t, "lookuperror_b_b3")
		ormtest.AssertNoError(t, exec.BuildGraph(ctx))

		_, err = exec.Migrate(ctx, []migrations.MigrationKey{
			{App: "lookuperror_a", Name: "0004_a4"},
			{App: "lookuperror_c", Name: "0003_c3"},
		})
		ormtest.AssertNoError(t, err)
		env.assertTableExists(t, "lookuperror_a_a4")
		env.assertTableExists(t, "lookuperror_c_c3")
		ormtest.AssertNoError(t, exec.BuildGraph(ctx))

		_, err = exec.Migrate(ctx, []migrations.MigrationKey{
			{App: "lookuperror_a", Name: ""},
			{App: "lookuperror_b", Name: ""},
			{App: "lookuperror_c", Name: ""},
		})
		ormtest.AssertNoError(t, err)
		env.assertTableNotExists(t, "lookuperror_a_a1")
		env.assertTableNotExists(t, "lookuperror_b_b1")
		env.assertTableNotExists(t, "lookuperror_c_c1")
	})

	// 12
	run("test_unrelated_model_lookups_backwards", func(t *testing.T, env *migTestEnv) {
		exec, err := migrations.NewMigrationExecutor(ctx, env.db, lookupErrorFixtures())
		ormtest.AssertNoError(t, err)
		_, err = exec.Migrate(ctx, []migrations.MigrationKey{
			{App: "lookuperror_a", Name: "0004_a4"},
			{App: "lookuperror_b", Name: "0003_b3"},
			{App: "lookuperror_c", Name: "0003_c3"},
		})
		ormtest.AssertNoError(t, err)
		env.assertTableExists(t, "lookuperror_b_b3")
		env.assertTableExists(t, "lookuperror_a_a4")
		env.assertTableExists(t, "lookuperror_c_c3")
		ormtest.AssertNoError(t, exec.BuildGraph(ctx))

		_, err = exec.Migrate(ctx, []migrations.MigrationKey{{App: "lookuperror_a", Name: ""}})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, exec.BuildGraph(ctx))
		_, err = exec.Migrate(ctx, []migrations.MigrationKey{{App: "lookuperror_b", Name: ""}, {App: "lookuperror_c", Name: ""}})
		ormtest.AssertNoError(t, err)
		env.assertTableNotExists(t, "lookuperror_a_a1")
		env.assertTableNotExists(t, "lookuperror_b_b1")
		env.assertTableNotExists(t, "lookuperror_c_c1")
	})

	// 13
	run("test_unrelated_applied_migrations_mutate_state", func(t *testing.T, env *migTestEnv) {
		mb1 := migrations.NewMigration("mutate_state_b", "0001_initial", &migrations.SeparateDatabaseAndState{
			StateOperations: []migrations.Operation{
				&migrations.CreateModel{Name: "B", Fields: []migrations.FieldState{autoPKField("id")}},
			},
		})
		mb2 := migrations.NewMigration("mutate_state_b", "0002_add_field", &migrations.SeparateDatabaseAndState{
			StateOperations: []migrations.Operation{
				&migrations.AddField{ModelName: "B", Name: "added", Field: migrations.FieldState{Name: "added", Column: "added", Type: "TextField"}},
			},
		})
		mb2.Dependencies = []migrations.MigrationKey{{App: "mutate_state_b", Name: "0001_initial"}}
		ma1 := migrations.NewMigration("mutate_state_a", "0001_initial", &migrations.SeparateDatabaseAndState{
			StateOperations: []migrations.Operation{
				&migrations.CreateModel{Name: "A", Fields: []migrations.FieldState{autoPKField("id")}},
			},
		})
		ma1.Dependencies = []migrations.MigrationKey{{App: "mutate_state_b", Name: "0001_initial"}}

		exec, err := migrations.NewMigrationExecutor(ctx, env.db, []*migrations.Migration{mb1, mb2, ma1})
		ormtest.AssertNoError(t, err)
		_, err = exec.Migrate(ctx, []migrations.MigrationKey{{App: "mutate_state_b", Name: "0002_add_field"}})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, exec.BuildGraph(ctx))

		stFwd, err := exec.Migrate(ctx, []migrations.MigrationKey{{App: "mutate_state_a", Name: "0001_initial"}})
		ormtest.AssertNoError(t, err)
		if bSt, ok := stFwd.GetModel("mutate_state_b", "b"); !ok {
			t.Fatal("missing mutate_state_b.b")
		} else if _, hasAdded := bSt.GetField("added"); !hasAdded {
			t.Fatal("expected added field on forward state")
		}

		ormtest.AssertNoError(t, exec.BuildGraph(ctx))
		stBack, err := exec.Migrate(ctx, []migrations.MigrationKey{{App: "mutate_state_a", Name: ""}})
		ormtest.AssertNoError(t, err)
		if bSt, ok := stBack.GetModel("mutate_state_b", "b"); !ok {
			t.Fatal("missing mutate_state_b.b on backward state")
		} else if _, hasAdded := bSt.GetField("added"); !hasAdded {
			t.Fatal("expected added field on backward state")
		}

		_, err = exec.Migrate(ctx, []migrations.MigrationKey{{App: "mutate_state_b", Name: ""}})
		ormtest.AssertNoError(t, err)
	})

	// 14
	run("test_process_callback", func(t *testing.T, env *migTestEnv) {
		type cbCall struct {
			action string
			mig    *migrations.Migration
			fake   bool
		}
		var calls []cbCall
		cb := func(action string, m *migrations.Migration, fake bool) {
			calls = append(calls, cbCall{action: action, mig: m, fake: fake})
		}
		migs := basicMigrationsFixtures()
		exec, err := migrations.NewMigrationExecutor(ctx, env.db, migs, migrations.WithProgressCallback(cb))
		ormtest.AssertNoError(t, err)

		_, err = exec.Migrate(ctx, []migrations.MigrationKey{
			{App: "migrations", Name: "0001_initial"},
			{App: "migrations", Name: "0002_second"},
		})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, exec.BuildGraph(ctx))
		_, err = exec.Migrate(ctx, []migrations.MigrationKey{
			{App: "migrations", Name: ""},
			{App: "migrations", Name: ""},
		})
		ormtest.AssertNoError(t, err)
		env.assertTableNotExists(t, "migrations_author")
		env.assertTableNotExists(t, "migrations_tribble")

		m1 := exec.Graph.Nodes[migrations.MigrationKey{App: "migrations", Name: "0001_initial"}]
		m2 := exec.Graph.Nodes[migrations.MigrationKey{App: "migrations", Name: "0002_second"}]
		want := []cbCall{
			{action: "render_start"},
			{action: "render_success"},
			{action: "apply_start", mig: m1, fake: false},
			{action: "apply_success", mig: m1, fake: false},
			{action: "apply_start", mig: m2, fake: false},
			{action: "apply_success", mig: m2, fake: false},
			{action: "render_start"},
			{action: "render_success"},
			{action: "unapply_start", mig: m2, fake: false},
			{action: "unapply_success", mig: m2, fake: false},
			{action: "unapply_start", mig: m1, fake: false},
			{action: "unapply_success", mig: m1, fake: false},
		}
		if !reflect.DeepEqual(calls, want) {
			t.Fatalf("callbacks mismatch:\ngot:  %+v\nwant: %+v", calls, want)
		}
	})

	// 15
	run("test_alter_id_type_with_fk", func(t *testing.T, env *migTestEnv) {
		a1 := migrations.NewMigration("author_app", "0001_initial", &migrations.CreateModel{
			Name:   "Author",
			Fields: []migrations.FieldState{autoPKField("id"), charField("name", 50)},
		})
		b1 := migrations.NewMigration("book_app", "0001_initial", &migrations.CreateModel{
			Name: "Book",
			Fields: []migrations.FieldState{
				autoPKField("id"),
				charField("title", 50),
				{
					Name: "author", Attname: "author_id", Column: "author_id", Type: "ForeignKey",
					Relation: &migrations.RelationState{Kind: "fk", TargetModel: "author_app.Author", OnDelete: types.CASCADE},
				},
			},
		})
		b1.Dependencies = []migrations.MigrationKey{{App: "author_app", Name: "0001_initial"}}
		a2 := migrations.NewMigration("author_app", "0002_alter_id", &migrations.AlterField{
			ModelName: "author",
			Name:      "id",
			Field:     migrations.FieldState{Name: "id", Column: "id", Type: "CharField", MaxLength: 10, PrimaryKey: true},
		})
		a2.Dependencies = []migrations.MigrationKey{
			{App: "author_app", Name: "0001_initial"},
			{App: "book_app", Name: "0001_initial"},
		}
		exec, err := migrations.NewMigrationExecutor(ctx, env.db, []*migrations.Migration{a1, b1, a2})
		ormtest.AssertNoError(t, err)
		_, err = exec.Migrate(ctx, []migrations.MigrationKey{
			{App: "author_app", Name: "0001_initial"},
			{App: "book_app", Name: "0001_initial"},
		})
		ormtest.AssertNoError(t, err)
		env.assertTableExists(t, "author_app_author")
		env.assertTableExists(t, "book_app_book")
		ormtest.AssertNoError(t, exec.BuildGraph(ctx))

		_, err = exec.Migrate(ctx, []migrations.MigrationKey{{App: "author_app", Name: "0002_alter_id"}})
		ormtest.AssertNoError(t, err)

		// Clean up tables since int <- varchar cannot be implicitly reverted cleanly across all backends.
		for _, tbl := range []string{"book_app_book", "author_app_author"} {
			_, _ = env.db.ExecContext(ctx, "DROP TABLE "+env.db.Operations().QuoteName(tbl))
		}
		ormtest.AssertNoError(t, exec.BuildGraph(ctx))
		_, err = exec.Migrate(ctx, []migrations.MigrationKey{{App: "author_app", Name: ""}}, migrations.WithFake(true))
		ormtest.AssertNoError(t, err)
	})

	// 16
	run("test_apply_all_replaced_marks_replacement_as_applied", func(t *testing.T, env *migTestEnv) {
		migs := squashedMigrationsFixtures()
		rec := migrations.NewMigrationRecorder(env.db)
		ormtest.AssertNoError(t, rec.RecordApplied(ctx, "migrations", "0001_initial"))

		exec, err := migrations.NewMigrationExecutor(ctx, env.db, migs)
		ormtest.AssertNoError(t, err)
		_, err = exec.Migrate(ctx, []migrations.MigrationKey{{App: "migrations", Name: "0002_second"}}, migrations.WithFake(true))
		ormtest.AssertNoError(t, err)

		applied, err := rec.AppliedMigrations(ctx)
		ormtest.AssertNoError(t, err)
		if _, ok := applied[migrations.MigrationKey{App: "migrations", Name: "0001_squashed_0002"}]; !ok {
			t.Fatal("expected replacement 0001_squashed_0002 to be marked applied")
		}
	})

	// 17
	run("test_migrate_marks_replacement_applied_even_if_it_did_nothing", func(t *testing.T, env *migTestEnv) {
		migs := squashedMigrationsFixtures()
		rec := migrations.NewMigrationRecorder(env.db)
		ormtest.AssertNoError(t, rec.RecordApplied(ctx, "migrations", "0001_initial"))
		ormtest.AssertNoError(t, rec.RecordApplied(ctx, "migrations", "0002_second"))

		exec, err := migrations.NewMigrationExecutor(ctx, env.db, migs)
		ormtest.AssertNoError(t, err)
		_, err = exec.Migrate(ctx, []migrations.MigrationKey{{App: "migrations", Name: "0001_squashed_0002"}})
		ormtest.AssertNoError(t, err)

		applied, err := rec.AppliedMigrations(ctx)
		ormtest.AssertNoError(t, err)
		if _, ok := applied[migrations.MigrationKey{App: "migrations", Name: "0001_squashed_0002"}]; !ok {
			t.Fatal("expected replacement 0001_squashed_0002 to be marked applied")
		}
	})

	// 18
	run("test_migrate_marks_replacement_unapplied", func(t *testing.T, env *migTestEnv) {
		migs := squashedMigrationsFixtures()
		exec, err := migrations.NewMigrationExecutor(ctx, env.db, migs)
		ormtest.AssertNoError(t, err)
		sqKey := migrations.MigrationKey{App: "migrations", Name: "0001_squashed_0002"}
		_, err = exec.Migrate(ctx, []migrations.MigrationKey{sqKey})
		ormtest.AssertNoError(t, err)
		applied, err := exec.Recorder.AppliedMigrations(ctx)
		ormtest.AssertNoError(t, err)
		if _, ok := applied[sqKey]; !ok {
			t.Fatal("expected replacement recorded as applied")
		}
		ormtest.AssertNoError(t, exec.BuildGraph(ctx))
		_, err = exec.Migrate(ctx, []migrations.MigrationKey{{App: "migrations", Name: ""}})
		ormtest.AssertNoError(t, err)
		applied, err = exec.Recorder.AppliedMigrations(ctx)
		ormtest.AssertNoError(t, err)
		if _, ok := applied[sqKey]; ok {
			t.Fatal("expected replacement unapplied")
		}
	})

	// 19
	run("test_migrations_applied_and_recorded_atomically", func(t *testing.T, env *migTestEnv) {
		if env.db.Features() == nil || !env.db.Features().CanRollbackDDL() {
			t.Skip("backend does not support atomic DDL rollback")
		}
		m := migrations.NewMigration("record_migration", "0001_initial", &migrations.CreateModel{
			Name:   "model",
			Fields: []migrations.FieldState{autoPKField("id")},
		})
		exec, err := migrations.NewMigrationExecutor(ctx, env.db, []*migrations.Migration{m})
		ormtest.AssertNoError(t, err)
		exec.RecordMigrationFn = func(context.Context, *migrations.Migration) error {
			return errors.New("Recording migration failed.")
		}
		_, err = exec.ApplyMigration(ctx, migrations.NewProjectState(), m, false, false)
		if err == nil || !strings.Contains(err.Error(), "Recording migration failed.") {
			t.Fatalf("expected Recording migration failed error, got %v", err)
		}
		applied, err := migrations.NewMigrationRecorder(env.db).AppliedMigrations(ctx)
		ormtest.AssertNoError(t, err)
		if _, ok := applied[migrations.MigrationKey{App: "record_migration", Name: "0001_initial"}]; ok {
			t.Fatal("did not expect migration to be recorded")
		}
		env.assertTableNotExists(t, "record_migration_model")
	})

	// 20
	run("test_migrations_not_applied_on_deferred_sql_failure", func(t *testing.T, env *migTestEnv) {
		m := migrations.NewMigration("deferred_sql", "0001_initial", &migrations.RunGo{
			Code: func(apps *migrations.StateApps, se backend.SchemaEditor) error {
				if me, ok := se.(*migrations.MigrationSchemaEditor); ok {
					me.AddDeferredSQL(func(context.Context) error {
						return errors.New("Failed to apply deferred SQL")
					})
				}
				return nil
			},
		})
		m.Atomic = boolPtr(false)
		exec, err := migrations.NewMigrationExecutor(ctx, env.db, []*migrations.Migration{m})
		ormtest.AssertNoError(t, err)
		_, err = exec.ApplyMigration(ctx, migrations.NewProjectState(), m, false, false)
		if err == nil || !strings.Contains(err.Error(), "Failed to apply deferred SQL") {
			t.Fatalf("expected Failed to apply deferred SQL error, got %v", err)
		}
		applied, err := migrations.NewMigrationRecorder(env.db).AppliedMigrations(ctx)
		ormtest.AssertNoError(t, err)
		if _, ok := applied[migrations.MigrationKey{App: "deferred_sql", Name: "0001_initial"}]; ok {
			t.Fatal("did not expect failed deferred_sql migration to be recorded")
		}
	})

	// 21
	run("test_migrate_skips_schema_creation", func(t *testing.T, env *migTestEnv) {
		exec, err := migrations.NewMigrationExecutor(ctx, env.db, nil)
		ormtest.AssertNoError(t, err)
		has, err := exec.Recorder.HasTable(ctx)
		ormtest.AssertNoError(t, err)
		if has {
			t.Fatal("expected clean DB without django_migrations")
		}
		_, err = exec.Migrate(ctx, nil, migrations.WithPlan([]migrations.PlanStep{}))
		ormtest.AssertNoError(t, err)
		hasAfter, err := exec.Recorder.HasTable(ctx)
		ormtest.AssertNoError(t, err)
		if hasAfter {
			t.Fatal("expected django_migrations table not to be created on empty plan")
		}
	})
}

func TestExecutorUnitTests(t *testing.T) {
	ctx := context.Background()
	run := func(name string, fn func(t *testing.T)) {
		t.Run("ExecutorUnitTests/"+name, fn)
	}

	buildUnitExecutor := func(nodes map[migrations.MigrationKey]*migrations.Migration, deps [][2]migrations.MigrationKey, applied []migrations.MigrationKey) *migrations.MigrationExecutor {
		g := migrations.NewMigrationGraph()
		for k, m := range nodes {
			_ = g.AddNode(k, m)
		}
		for _, d := range deps {
			_ = g.AddDependency(nil, d[0], d[1], false)
		}
		appMap := make(map[migrations.MigrationKey]migrations.MigrationRecord, len(applied))
		for _, k := range applied {
			appMap[k] = migrations.MigrationRecord{App: k.App, Name: k.Name}
		}
		return &migrations.MigrationExecutor{
			Graph:             g,
			AppliedMigrations: appMap,
			ReplaceMigrations: true,
		}
	}

	// 1
	run("test_minimize_rollbacks", func(t *testing.T) {
		a1 := migrations.MigrationKey{App: "a", Name: "1"}
		a2 := migrations.MigrationKey{App: "a", Name: "2"}
		b1 := migrations.MigrationKey{App: "b", Name: "1"}
		a1m := migrations.NewMigration("a", "1")
		a2m := migrations.NewMigration("a", "2")
		b1m := migrations.NewMigration("b", "1")
		exec := buildUnitExecutor(
			map[migrations.MigrationKey]*migrations.Migration{a1: a1m, a2: a2m, b1: b1m},
			[][2]migrations.MigrationKey{{b1, a1}, {a2, a1}},
			[]migrations.MigrationKey{a1, b1, a2},
		)
		plan, err := exec.MigrationPlan(ctx, []migrations.MigrationKey{a1}, false)
		ormtest.AssertNoError(t, err)
		want := []migrations.PlanStep{{Migration: a2m, Backwards: true}}
		if !reflect.DeepEqual(plan, want) {
			t.Fatalf("plan = %+v, want %+v", plan, want)
		}
	})

	// 2
	run("test_minimize_rollbacks_branchy", func(t *testing.T) {
		a1 := migrations.MigrationKey{App: "a", Name: "1"}
		a2 := migrations.MigrationKey{App: "a", Name: "2"}
		a3 := migrations.MigrationKey{App: "a", Name: "3"}
		a4 := migrations.MigrationKey{App: "a", Name: "4"}
		b1 := migrations.MigrationKey{App: "b", Name: "1"}
		b2 := migrations.MigrationKey{App: "b", Name: "2"}
		a1m := migrations.NewMigration("a", "1")
		a2m := migrations.NewMigration("a", "2")
		a3m := migrations.NewMigration("a", "3")
		a4m := migrations.NewMigration("a", "4")
		b1m := migrations.NewMigration("b", "1")
		b2m := migrations.NewMigration("b", "2")
		exec := buildUnitExecutor(
			map[migrations.MigrationKey]*migrations.Migration{a1: a1m, a2: a2m, a3: a3m, a4: a4m, b1: b1m, b2: b2m},
			[][2]migrations.MigrationKey{{a2, a1}, {a3, a1}, {a4, a2}, {a4, a3}, {b2, b1}, {b1, a1}, {b2, a2}},
			[]migrations.MigrationKey{a1, b1, a2, b2, a3, a4},
		)
		plan, err := exec.MigrationPlan(ctx, []migrations.MigrationKey{a1}, false)
		ormtest.AssertNoError(t, err)
		want := []migrations.PlanStep{
			{Migration: b2m, Backwards: true},
			{Migration: a4m, Backwards: true},
			{Migration: a2m, Backwards: true},
			{Migration: a3m, Backwards: true},
		}
		if !reflect.DeepEqual(plan, want) {
			t.Fatalf("plan = %+v, want %+v", plan, want)
		}
	})

	// 3
	run("test_backwards_nothing_to_do", func(t *testing.T) {
		a1 := migrations.MigrationKey{App: "a", Name: "1"}
		a2 := migrations.MigrationKey{App: "a", Name: "2"}
		b1 := migrations.MigrationKey{App: "b", Name: "1"}
		c1 := migrations.MigrationKey{App: "c", Name: "1"}
		exec := buildUnitExecutor(
			map[migrations.MigrationKey]*migrations.Migration{
				a1: migrations.NewMigration("a", "1"),
				a2: migrations.NewMigration("a", "2"),
				b1: migrations.NewMigration("b", "1"),
				c1: migrations.NewMigration("c", "1"),
			},
			[][2]migrations.MigrationKey{{a2, a1}, {b1, a1}, {c1, a1}},
			[]migrations.MigrationKey{a1, b1},
		)
		plan, err := exec.MigrationPlan(ctx, []migrations.MigrationKey{a1}, false)
		ormtest.AssertNoError(t, err)
		if len(plan) != 0 {
			t.Fatalf("expected empty plan, got %+v", plan)
		}
	})
}
