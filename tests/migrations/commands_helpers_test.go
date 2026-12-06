package migrations_test

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/migrations"
	"github.com/jlmorton/gjango/db/types"
	"github.com/jlmorton/gjango/ormtest"
)

func cmdBoolPtr(b bool) *bool { return &b }
func cmdIntPtr(v int) *int    { return &v }

func openSecondTestDB(t *testing.T, defaultDB *conn.DB) *conn.DB {
	t.Helper()
	ctx := context.Background()
	if defaultDB.Backend().Vendor() == "postgresql" {
		schemaName := "gjango_test_other"
		_, err := defaultDB.ExecContext(ctx, fmt.Sprintf("DROP SCHEMA IF EXISTS %s CASCADE", schemaName))
		ormtest.AssertNoError(t, err)
		_, err = defaultDB.ExecContext(ctx, fmt.Sprintf("CREATE SCHEMA %s", schemaName))
		ormtest.AssertNoError(t, err)

		dsn := os.Getenv("ORMTEST_DSN")
		u, err := url.Parse(dsn)
		ormtest.AssertNoError(t, err)
		q := u.Query()
		q.Set("search_path", schemaName)
		u.RawQuery = q.Encode()

		otherDB, err := conn.Open("other", defaultDB.Backend(), u.String())
		ormtest.AssertNoError(t, err)
		t.Cleanup(func() {
			_ = otherDB.Close()
			_, _ = defaultDB.ExecContext(ctx, fmt.Sprintf("DROP SCHEMA IF EXISTS %s CASCADE", schemaName))
		})
		return otherDB
	}

	otherDB, err := conn.Open("other", defaultDB.Backend(), "file:"+filepath.Join(t.TempDir(), "other.db"))
	ormtest.AssertNoError(t, err)
	t.Cleanup(func() {
		_ = otherDB.Close()
	})
	return otherDB
}

func assertTableExistsDB(t *testing.T, db *conn.DB, table string) {
	t.Helper()
	tbls, err := db.Introspection().TableNames(context.Background(), false)
	ormtest.AssertNoError(t, err)
	if !slices.Contains(tbls, table) {
		t.Fatalf("expected table %q in %v", table, tbls)
	}
}

func assertTableNotExistsDB(t *testing.T, db *conn.DB, table string) {
	t.Helper()
	tbls, err := db.Introspection().TableNames(context.Background(), false)
	ormtest.AssertNoError(t, err)
	if slices.Contains(tbls, table) {
		t.Fatalf("did not expect table %q in %v", table, tbls)
	}
}

func cmdAutoPK(name string) migrations.FieldState {
	return migrations.FieldState{
		Name:        name,
		Attname:     name,
		Column:      name,
		Type:        "AutoField",
		PrimaryKey:  true,
		AutoCreated: true,
	}
}

func cmdBoolField(name string, def bool) migrations.FieldState {
	return migrations.FieldState{
		Name:       name,
		Attname:    name,
		Column:     name,
		Type:       "BooleanField",
		HasDefault: true,
		Default:    def,
	}
}

func cmdIntField(name string, def int) migrations.FieldState {
	return migrations.FieldState{
		Name:       name,
		Attname:    name,
		Column:     name,
		Type:       "IntegerField",
		HasDefault: true,
		Default:    def,
	}
}

func cmdCharField(name string, maxLen int, opts ...func(*migrations.FieldState)) migrations.FieldState {
	f := migrations.FieldState{
		Name:      name,
		Attname:   name,
		Column:    name,
		Type:      "CharField",
		MaxLength: maxLen,
	}
	for _, o := range opts {
		o(&f)
	}
	return f
}

func cmdSlugField(name string, null bool) migrations.FieldState {
	return migrations.FieldState{
		Name:      name,
		Attname:   name,
		Column:    name,
		Type:      "SlugField",
		MaxLength: 50,
		Null:      null,
	}
}

func cmdFKField(name, toModel string, onDelete types.OnDelete, null bool) migrations.FieldState {
	col := name + "_id"
	return migrations.FieldState{
		Name:    name,
		Attname: col,
		Column:  col,
		Type:    "ForeignKey",
		Null:    null,
		Relation: &migrations.RelationState{
			TargetModel: toModel,
			OnDelete:    onDelete,
			ToField:     "id",
		},
	}
}

func testRouter() migrations.DatabaseRouterFunc {
	return func(dbAlias, appLabel string, hints map[string]any) *bool {
		modelName, _ := hints["model_name"].(string)
		if modelName == "" {
			if ms, ok := hints["model"].(*migrations.ModelState); ok && ms != nil {
				modelName = ms.Name
			}
		}
		if strings.EqualFold(modelName, "tribble") {
			v := dbAlias == "other"
			return &v
		}
		if dbAlias != "default" {
			v := false
			return &v
		}
		return nil
	}
}

func defaultOtherRouter() migrations.DatabaseRouterFunc {
	return func(dbAlias, appLabel string, hints map[string]any) *bool {
		v := dbAlias == "default" || dbAlias == "other"
		return &v
	}
}

func seedTempMigDir(t *testing.T, withInit bool, migs ...*migrations.Migration) string {
	t.Helper()
	dir := t.TempDir()
	if withInit {
		ormtest.AssertNoError(t, os.WriteFile(filepath.Join(dir, "__init__.py"), nil, 0o644))
	}
	for _, m := range migs {
		w := migrations.NewMigrationWriter(m, false)
		txt, err := w.AsString()
		if err != nil {
			txt = ""
		}
		ormtest.AssertNoError(t, os.WriteFile(filepath.Join(dir, m.Name+".py"), []byte(txt), 0o644))
	}
	return dir
}

// Fixtures matching Django's migrations/test_migrations/*
func fixtureTestMigrations(appLabel string) []*migrations.Migration {
	if appLabel == "" {
		appLabel = "migrations"
	}
	m1 := migrations.NewMigration(appLabel, "0001_initial",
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
		&migrations.AddField{
			ModelName: "tribble",
			Name:      "bool",
			Field:     cmdBoolField("bool", false),
		},
		&migrations.AlterUniqueTogether{
			Name:          "author",
			UniqueTogether: [][]string{{"name", "slug"}},
		},
	)
	m1.Initial = cmdBoolPtr(true)

	m2 := migrations.NewMigration(appLabel, "0002_second",
		&migrations.DeleteModel{Name: "Tribble"},
		&migrations.RemoveField{ModelName: "Author", Name: "silly_field"},
		&migrations.AddField{ModelName: "Author", Name: "rating", Field: cmdIntField("rating", 0)},
		&migrations.CreateModel{
			Name: "Book",
			Fields: []migrations.FieldState{
				cmdAutoPK("id"),
				cmdFKField("author", appLabel+".Author", types.SET_NULL, true),
			},
		},
	)
	m2.Dependencies = []migrations.MigrationKey{{App: appLabel, Name: "0001_initial"}}
	return []*migrations.Migration{m1, m2}
}

func fixtureTestMigrationsPlan() []*migrations.Migration {
	m1 := migrations.NewMigration("migrations", "0001_initial",
		&migrations.CreateModel{
			Name: "Salamander",
			Fields: []migrations.FieldState{
				cmdAutoPK("id"),
				cmdIntField("tail", 0),
				cmdBoolField("silly_field", false),
			},
		},
		&migrations.RunGo{
			Code:        migrations.RunGoNoop,
			ReverseCode: migrations.RunGoNoop,
			Doc:         "Grow salamander tail.",
			ReverseDoc:  "Shrink salamander tail.",
		},
	)
	m1.Initial = cmdBoolPtr(true)

	m2 := migrations.NewMigration("migrations", "0002_second",
		&migrations.CreateModel{Name: "Book", Fields: []migrations.FieldState{cmdAutoPK("id")}},
		&migrations.RunSQL{
			Statements:        []backend.SQLFragment{{SQL: "SELECT * FROM migrations_book"}},
			ReverseStatements: []backend.SQLFragment{{SQL: "SELECT * FROM migrations_salamander"}},
		},
	)
	m2.Dependencies = []migrations.MigrationKey{{App: "migrations", Name: "0001_initial"}}

	m3 := migrations.NewMigration("migrations", "0003_third",
		&migrations.CreateModel{Name: "Author", Fields: []migrations.FieldState{cmdAutoPK("id")}},
		&migrations.RunSQL{
			Statements:        []backend.SQLFragment{{SQL: "SELECT * FROM migrations_author"}},
			ReverseStatements: []backend.SQLFragment{{SQL: "SELECT * FROM migrations_book"}},
		},
	)
	m3.Dependencies = []migrations.MigrationKey{{App: "migrations", Name: "0002_second"}}

	m4 := migrations.NewMigration("migrations", "0004_fourth",
		&migrations.RunSQL{
			SQL: "SELECT * FROM migrations_author WHERE id = 1",
		},
	)
	m4.Dependencies = []migrations.MigrationKey{{App: "migrations", Name: "0003_third"}}

	m5 := migrations.NewMigration("migrations", "0005_fifth",
		&migrations.RunGo{Code: migrations.RunGoNoop, CodeRef: &migrations.FunctionRef{Module: "django.db.migrations", Qualname: "RunPython.noop"}},
		&migrations.RunGo{Code: migrations.RunGoNoop, CodeRef: &migrations.FunctionRef{Module: "migrations.0005_fifth", Qualname: "grow_tail"}},
		&migrations.RunGo{Code: migrations.RunGoNoop, ReverseCode: migrations.RunGoNoop, CodeRef: &migrations.FunctionRef{Module: "migrations.0005_fifth", Qualname: "feed"}, ReverseCodeRef: &migrations.FunctionRef{Module: "django.db.migrations", Qualname: "RunPython.noop"}, Doc: "Feed salamander."},
	)
	m5.Dependencies = []migrations.MigrationKey{{App: "migrations", Name: "0004_fourth"}}

	return []*migrations.Migration{m1, m2, m3, m4, m5}
}

func fixtureTestMigrationsSquashed(appLabel string) []*migrations.Migration {
	if appLabel == "" {
		appLabel = "migrations"
	}
	m1 := migrations.NewMigration(appLabel, "0001_initial",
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
	)
	m2 := migrations.NewMigration(appLabel, "0002_second",
		&migrations.DeleteModel{Name: "Tribble"},
		&migrations.RemoveField{ModelName: "Author", Name: "silly_field"},
		&migrations.AddField{ModelName: "Author", Name: "rating", Field: cmdIntField("rating", 0)},
		&migrations.CreateModel{
			Name: "Book",
			Fields: []migrations.FieldState{
				cmdAutoPK("id"),
				cmdFKField("author", appLabel+".Author", types.SET_NULL, true),
			},
		},
	)
	m2.Dependencies = []migrations.MigrationKey{{App: appLabel, Name: "0001_initial"}}

	sq := migrations.NewMigration(appLabel, "0001_squashed_0002",
		&migrations.CreateModel{
			Name: "Author",
			Fields: []migrations.FieldState{
				cmdAutoPK("id"),
				cmdCharField("name", 255),
				cmdSlugField("slug", true),
				cmdIntField("age", 0),
				cmdIntField("rating", 0),
			},
		},
		&migrations.CreateModel{
			Name: "Book",
			Fields: []migrations.FieldState{
				cmdAutoPK("id"),
				cmdFKField("author", appLabel+".Author", types.SET_NULL, true),
			},
		},
	)
	sq.Replaces = []migrations.MigrationKey{{App: appLabel, Name: "0001_initial"}, {App: appLabel, Name: "0002_second"}}
	return []*migrations.Migration{m1, m2, sq}
}

func fixtureTestMigrationsConflict(appLabel string) []*migrations.Migration {
	if appLabel == "" {
		appLabel = "migrations"
	}
	m1 := migrations.NewMigration(appLabel, "0001_initial",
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
	)
	m2a := migrations.NewMigration(appLabel, "0002_second",
		&migrations.DeleteModel{Name: "Tribble"},
		&migrations.RemoveField{ModelName: "Author", Name: "silly_field"},
		&migrations.AddField{ModelName: "Author", Name: "rating", Field: cmdIntField("rating", 0)},
		&migrations.CreateModel{
			Name: "Book",
			Fields: []migrations.FieldState{
				cmdAutoPK("id"),
				cmdFKField("author", appLabel+".Author", types.SET_NULL, true),
			},
		},
	)
	m2a.Dependencies = []migrations.MigrationKey{{App: appLabel, Name: "0001_initial"}}

	m2b := migrations.NewMigration(appLabel, "0002_conflicting_second",
		&migrations.CreateModel{Name: "Something", Fields: []migrations.FieldState{cmdAutoPK("id")}},
	)
	m2b.Dependencies = []migrations.MigrationKey{{App: appLabel, Name: "0001_initial"}}
	return []*migrations.Migration{m1, m2a, m2b}
}

func fixtureTestMigrationsManualPorting() []*migrations.Migration {
	m1 := migrations.NewMigration("migrations", "0001_initial",
		&migrations.CreateModel{
			Name:   "SomeModel",
			Fields: []migrations.FieldState{cmdAutoPK("id"), cmdCharField("name", 255)},
		},
	)
	m1.Initial = cmdBoolPtr(true)

	m2 := migrations.NewMigration("migrations", "0002_second",
		&migrations.RunGo{
			Code:           migrations.RunGoNoop,
			ReverseCode:    migrations.RunGoNoop,
			CodeRef:        &migrations.FunctionRef{Module: "migrations.0002_second", Qualname: "forwards"},
			ReverseCodeRef: &migrations.FunctionRef{Module: "django.db.migrations", Qualname: "RunPython.noop"},
		},
	)
	m2.Dependencies = []migrations.MigrationKey{{App: "migrations", Name: "0001_initial"}}

	m3 := migrations.NewMigration("migrations", "0003_third",
		&migrations.AlterUniqueTogether{Name: "somemodel", UniqueTogether: [][]string{{"id", "name"}}},
		&migrations.AlterUniqueTogether{Name: "somemodel", UniqueTogether: [][]string{{"name"}}},
		&migrations.RunGo{
			Code:           migrations.RunGoNoop,
			ReverseCode:    migrations.RunGoNoop,
			CodeRef:        &migrations.FunctionRef{Module: "migrations.0003_third", Qualname: "forwards"},
			ReverseCodeRef: &migrations.FunctionRef{Module: "django.db.migrations", Qualname: "RunPython.noop"},
		},
	)
	m3.Dependencies = []migrations.MigrationKey{{App: "migrations", Name: "0002_second"}}

	m4 := migrations.NewMigration("migrations", "0004_fourth",
		&migrations.AlterUniqueTogether{Name: "somemodel", UniqueTogether: [][]string{{"id", "name"}}},
		&migrations.AlterUniqueTogether{Name: "somemodel", UniqueTogether: [][]string{{"name"}}},
		&migrations.RunGo{
			Code:           migrations.RunGoNoop,
			ReverseCode:    migrations.RunGoNoop,
			CodeRef:        &migrations.FunctionRef{Module: "migrations.0004_fourth", Qualname: "forwards"},
			ReverseCodeRef: &migrations.FunctionRef{Module: "django.db.migrations", Qualname: "RunPython.noop"},
		},
	)
	m4.Dependencies = []migrations.MigrationKey{{App: "migrations", Name: "0002_second"}}
	m4.Replaces = []migrations.MigrationKey{{App: "migrations", Name: "0003_third"}}
	return []*migrations.Migration{m1, m2, m3, m4}
}

func fixtureTestMigrationsNoChanges() []*migrations.Migration {
	m1 := fixtureTestMigrations("migrations")[0]
	// note: test_migrations_no_changes/0001_initial doesn't have add_field/alter_unique_together, only Author+Tribble
	m1Clean := migrations.NewMigration("migrations", "0001_initial", m1.Operations[:2]...)
	m2 := fixtureTestMigrations("migrations")[1]
	m3 := migrations.NewMigration("migrations", "0003_third",
		&migrations.CreateModel{Name: "ModelWithCustomBase", Fields: []migrations.FieldState{cmdAutoPK("id")}, Bases: []string{"models.Model"}},
		&migrations.CreateModel{Name: "UnmigratedModel", Fields: []migrations.FieldState{cmdAutoPK("id")}, Bases: []string{"models.Model"}},
		&migrations.DeleteModel{Name: "Author"},
		&migrations.DeleteModel{Name: "Book"},
	)
	m3.Dependencies = []migrations.MigrationKey{{App: "migrations", Name: "0002_second"}}
	return []*migrations.Migration{m1Clean, m2, m3}
}
