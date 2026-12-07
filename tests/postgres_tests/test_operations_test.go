package postgres_tests

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/db/migrations"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

// TestOperations ports postgres_tests/test_operations.py (24 tests).
func TestOperations(t *testing.T) {
	suite := setupPostgresSuite(t)
	ttc := suite.TransactionTestCase(t)

	noMigrateRouter := migrations.DatabaseRouterFunc(func(string, string, map[string]any) *bool {
		f := false
		return &f
	})

	setUpPonyModel := func(t *testing.T, ctx context.Context, db *conn.DB, appLabel string, withIndex bool) *migrations.ProjectState {
		t.Helper()
		state := migrations.NewProjectState()
		createModel := &migrations.CreateModel{
			Name: "Pony",
			Fields: []migrations.FieldState{
				{Name: "id", Type: "AutoField", PrimaryKey: true},
				{Name: "pink", Type: "IntegerField", Default: int64(3)},
				{Name: "weight", Type: "FloatField"},
			},
		}
		ormtest.AssertNoError(t, createModel.StateForwards(appLabel, state))
		editor := migrations.NewMigrationSchemaEditor(ctx, db, false)
		ormtest.AssertNoError(t, createModel.DatabaseForwards(ctx, appLabel, editor, migrations.NewProjectState(), state))

		tableName := appLabel + "_pony"
		t.Cleanup(func() {
			_, _ = db.ExecContext(context.Background(), "DROP TABLE IF EXISTS "+db.Backend().Operations().QuoteName(tableName)+" CASCADE")
		})

		if withIndex {
			idx := migrations.IndexStateFromORM(orm.Index([]string{"pink"}, orm.WithIndexName("pony_pink_idx")))
			addIdx := &migrations.AddIndex{ModelName: "Pony", Index: idx}
			next := state.Clone()
			ormtest.AssertNoError(t, addIdx.StateForwards(appLabel, next))
			ormtest.AssertNoError(t, addIdx.DatabaseForwards(ctx, appLabel, editor, state, next))
			state = next
		}
		return state
	}

	assertIndexExists := func(t *testing.T, ctx context.Context, db *conn.DB, tableName, idxName string, wantExists bool, wantType ...string) {
		t.Helper()
		idxs, err := db.Backend().Introspection(db).Indexes(ctx, tableName)
		ormtest.AssertNoError(t, err)
		info, ok := idxs[idxName]
		if ok != wantExists {
			t.Fatalf("table %s index %s exists=%v, want %v (idxs=%v)", tableName, idxName, ok, wantExists, idxs)
		}
		if wantExists && len(wantType) > 0 && wantType[0] != "" && info.Type != wantType[0] {
			t.Fatalf("index %s type=%q, want %q", idxName, info.Type, wantType[0])
		}
	}

	assertConstraintExists := func(t *testing.T, ctx context.Context, db *conn.DB, tableName, conName string, wantExists bool) {
		t.Helper()
		cons, err := db.Backend().Introspection(db).Constraints(ctx, tableName)
		ormtest.AssertNoError(t, err)
		_, ok := cons[conName]
		if ok != wantExists {
			t.Fatalf("table %s constraint %s exists=%v, want %v", tableName, conName, ok, wantExists)
		}
	}

	// =========================================================================
	// AddIndexConcurrentlyTests (7)
	// =========================================================================

	ttc.RunCtx("AddIndexConcurrentlyTests/test_requires_atomic_false", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		appLabel := "test_add_conc_atomic"
		projectState := setUpPonyModel(t, ctx, db, appLabel, false)
		newState := projectState.Clone()
		idx := migrations.IndexStateFromORM(orm.Index([]string{"pink"}, orm.WithIndexName("pony_pink_idx")))
		op := &migrations.AddIndexConcurrently{ModelName: "Pony", Index: idx}
		editor := migrations.NewMigrationSchemaEditor(ctx, db, true)
		err := op.DatabaseForwards(ctx, appLabel, editor, projectState, newState)
		ormtest.AssertErrorIs(t, err, dberr.ErrNotSupported)
		wantMsg := "The AddIndexConcurrently operation cannot be executed inside a transaction (set atomic = False on the migration)."
		if !strings.Contains(err.Error(), wantMsg) {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	ttc.RunCtx("AddIndexConcurrentlyTests/test_add", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		appLabel := "test_add_conc"
		projectState := setUpPonyModel(t, ctx, db, appLabel, false)
		tableName := appLabel + "_pony"
		idx := migrations.IndexStateFromORM(orm.Index([]string{"pink"}, orm.WithIndexName("pony_pink_idx")))
		newState := projectState.Clone()
		op := &migrations.AddIndexConcurrently{ModelName: "Pony", Index: idx}
		if got := op.Describe(); got != "Concurrently create index pony_pink_idx on field(s) pink of model Pony" {
			t.Fatalf("Describe=%q", got)
		}
		if got := migrations.FormattedDescription(op); got != "+ Concurrently create index pony_pink_idx on field(s) pink of model Pony" {
			t.Fatalf("FormattedDescription=%q", got)
		}
		ormtest.AssertNoError(t, op.StateForwards(appLabel, newState))
		ms, _ := newState.GetModel(appLabel, "pony")
		if len(ms.Options.Indexes) != 1 {
			t.Fatalf("expected 1 index in state, got %d", len(ms.Options.Indexes))
		}
		assertIndexExists(t, ctx, db, tableName, "pony_pink_idx", false)

		editor := migrations.NewMigrationSchemaEditor(ctx, db, false)
		ormtest.AssertNoError(t, op.DatabaseForwards(ctx, appLabel, editor, projectState, newState))
		assertIndexExists(t, ctx, db, tableName, "pony_pink_idx", true)

		ormtest.AssertNoError(t, op.DatabaseBackwards(ctx, appLabel, editor, newState, projectState))
		assertIndexExists(t, ctx, db, tableName, "pony_pink_idx", false)

		name, args, kwargs := op.Deconstruct()
		if name != "AddIndexConcurrently" || len(args) != 0 || kwargs["model_name"] != "Pony" {
			t.Fatalf("Deconstruct=(%q, %v, %v)", name, args, kwargs)
		}
	})

	ttc.RunCtx("AddIndexConcurrentlyTests/test_add_other_index_type", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		appLabel := "test_add_conc_brin"
		projectState := setUpPonyModel(t, ctx, db, appLabel, false)
		tableName := appLabel + "_pony"
		newState := projectState.Clone()
		idx := migrations.IndexStateFromORM(orm.BrinIndex([]string{"pink"}, orm.WithIndexName("pony_pink_brin_idx")))
		op := &migrations.AddIndexConcurrently{ModelName: "Pony", Index: idx}
		ormtest.AssertNoError(t, op.StateForwards(appLabel, newState))
		assertIndexExists(t, ctx, db, tableName, "pony_pink_brin_idx", false)

		editor := migrations.NewMigrationSchemaEditor(ctx, db, false)
		ormtest.AssertNoError(t, op.DatabaseForwards(ctx, appLabel, editor, projectState, newState))
		assertIndexExists(t, ctx, db, tableName, "pony_pink_brin_idx", true, "brin")

		ormtest.AssertNoError(t, op.DatabaseBackwards(ctx, appLabel, editor, newState, projectState))
		assertIndexExists(t, ctx, db, tableName, "pony_pink_brin_idx", false)
	})

	ttc.RunCtx("AddIndexConcurrentlyTests/test_add_with_options", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		appLabel := "test_add_conc_opts"
		projectState := setUpPonyModel(t, ctx, db, appLabel, false)
		tableName := appLabel + "_pony"
		newState := projectState.Clone()
		idx := migrations.IndexStateFromORM(orm.BTreeIndex([]string{"pink"}, orm.WithIndexName("pony_pink_btree_idx"), orm.WithFillfactor(70)))
		op := &migrations.AddIndexConcurrently{ModelName: "Pony", Index: idx}
		ormtest.AssertNoError(t, op.StateForwards(appLabel, newState))
		assertIndexExists(t, ctx, db, tableName, "pony_pink_btree_idx", false)

		editor := migrations.NewMigrationSchemaEditor(ctx, db, false)
		ormtest.AssertNoError(t, op.DatabaseForwards(ctx, appLabel, editor, projectState, newState))
		assertIndexExists(t, ctx, db, tableName, "pony_pink_btree_idx", true, "btree")

		ormtest.AssertNoError(t, op.DatabaseBackwards(ctx, appLabel, editor, newState, projectState))
		assertIndexExists(t, ctx, db, tableName, "pony_pink_btree_idx", false)
	})

	ttc.RunCtx("AddIndexConcurrentlyTests/test_reduce_add_remove_concurrently", func(t *testing.T, _ context.Context, _ *conn.DB) {
		idx := migrations.IndexStateFromORM(orm.Index([]string{"pink"}, orm.WithIndexName("pony_pink_idx")))
		opt := (&migrations.MigrationOptimizer{}).Optimize([]migrations.Operation{
			&migrations.AddIndexConcurrently{ModelName: "Pony", Index: idx},
			&migrations.RemoveIndex{ModelName: "Pony", Name: "pony_pink_idx"},
		}, "test_app")
		if len(opt) != 0 {
			t.Fatalf("expected [], got %v", opt)
		}
	})

	ttc.RunCtx("AddIndexConcurrentlyTests/test_reduce_add_remove", func(t *testing.T, _ context.Context, _ *conn.DB) {
		idx := migrations.IndexStateFromORM(orm.Index([]string{"pink"}, orm.WithIndexName("pony_pink_idx")))
		opt := (&migrations.MigrationOptimizer{}).Optimize([]migrations.Operation{
			&migrations.AddIndexConcurrently{ModelName: "Pony", Index: idx},
			&migrations.RemoveIndexConcurrently{ModelName: "Pony", Name: "pony_pink_idx"},
		}, "test_app")
		if len(opt) != 0 {
			t.Fatalf("expected [], got %v", opt)
		}
	})

	ttc.RunCtx("AddIndexConcurrentlyTests/test_reduce_add_rename", func(t *testing.T, _ context.Context, _ *conn.DB) {
		idx := migrations.IndexStateFromORM(orm.Index([]string{"pink"}, orm.WithIndexName("pony_pink_idx")))
		opt := (&migrations.MigrationOptimizer{}).Optimize([]migrations.Operation{
			&migrations.AddIndexConcurrently{ModelName: "Pony", Index: idx},
			&migrations.RenameIndex{ModelName: "Pony", OldName: "pony_pink_idx", NewName: "pony_pink_index"},
		}, "test_app")
		if len(opt) != 1 {
			t.Fatalf("expected 1 op, got %v", opt)
		}
		got, ok := opt[0].(*migrations.AddIndexConcurrently)
		if !ok || got.Index.Name != "pony_pink_index" {
			t.Fatalf("expected AddIndexConcurrently pony_pink_index, got %#v", opt[0])
		}
	})

	// =========================================================================
	// RemoveIndexConcurrentlyTests (2)
	// =========================================================================

	ttc.RunCtx("RemoveIndexConcurrentlyTests/test_requires_atomic_false", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		appLabel := "test_rm_conc_atomic"
		projectState := setUpPonyModel(t, ctx, db, appLabel, true)
		newState := projectState.Clone()
		op := &migrations.RemoveIndexConcurrently{ModelName: "Pony", Name: "pony_pink_idx"}
		editor := migrations.NewMigrationSchemaEditor(ctx, db, true)
		err := op.DatabaseForwards(ctx, appLabel, editor, projectState, newState)
		ormtest.AssertErrorIs(t, err, dberr.ErrNotSupported)
		wantMsg := "The RemoveIndexConcurrently operation cannot be executed inside a transaction (set atomic = False on the migration)."
		if !strings.Contains(err.Error(), wantMsg) {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	ttc.RunCtx("RemoveIndexConcurrentlyTests/test_remove", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		appLabel := "test_rm_conc"
		projectState := setUpPonyModel(t, ctx, db, appLabel, true)
		tableName := appLabel + "_pony"
		newState := projectState.Clone()
		op := &migrations.RemoveIndexConcurrently{ModelName: "Pony", Name: "pony_pink_idx"}
		if got := op.Describe(); got != "Concurrently remove index pony_pink_idx from Pony" {
			t.Fatalf("Describe=%q", got)
		}
		if got := migrations.FormattedDescription(op); got != "- Concurrently remove index pony_pink_idx from Pony" {
			t.Fatalf("FormattedDescription=%q", got)
		}
		ormtest.AssertNoError(t, op.StateForwards(appLabel, newState))
		ms, _ := newState.GetModel(appLabel, "pony")
		if len(ms.Options.Indexes) != 0 {
			t.Fatalf("expected 0 indexes in state, got %d", len(ms.Options.Indexes))
		}
		assertIndexExists(t, ctx, db, tableName, "pony_pink_idx", true)

		editor := migrations.NewMigrationSchemaEditor(ctx, db, false)
		ormtest.AssertNoError(t, op.DatabaseForwards(ctx, appLabel, editor, projectState, newState))
		assertIndexExists(t, ctx, db, tableName, "pony_pink_idx", false)

		ormtest.AssertNoError(t, op.DatabaseBackwards(ctx, appLabel, editor, newState, projectState))
		assertIndexExists(t, ctx, db, tableName, "pony_pink_idx", true)

		name, args, kwargs := op.Deconstruct()
		if name != "RemoveIndexConcurrently" || len(args) != 0 || !reflect.DeepEqual(kwargs, map[string]any{"model_name": "Pony", "name": "pony_pink_idx"}) {
			t.Fatalf("Deconstruct=(%q, %v, %v)", name, args, kwargs)
		}
	})

	// =========================================================================
	// CreateExtensionTests (4)
	// =========================================================================

	ttc.RunCtx("CreateExtensionTests/test_no_allow_migrate", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		op := migrations.NewCreateExtension("tablefunc")
		if got := migrations.FormattedDescription(op); got != "+ Creates extension tablefunc" {
			t.Fatalf("FormattedDescription=%q", got)
		}
		ps, ns := migrations.NewProjectState(), migrations.NewProjectState()
		editor := migrations.NewMigrationSchemaEditor(ctx, db, false)
		editor.SetRouters(noMigrateRouter)

		queries := ormtest.CaptureQueries(t, db, func() {
			ormtest.AssertNoError(t, op.DatabaseForwards(ctx, "test_allow_ext", editor, ps, ns))
		})
		if len(queries) != 0 {
			t.Fatalf("expected 0 queries on forwards, got %d", len(queries))
		}
		queries = ormtest.CaptureQueries(t, db, func() {
			ormtest.AssertNoError(t, op.DatabaseBackwards(ctx, "test_allow_ext", editor, ns, ps))
		})
		if len(queries) != 0 {
			t.Fatalf("expected 0 queries on backwards, got %d", len(queries))
		}
	})

	ttc.RunCtx("CreateExtensionTests/test_allow_migrate", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		_, _ = db.ExecContext(ctx, `DROP EXTENSION IF EXISTS "tablefunc"`)
		op := migrations.NewCreateExtension("tablefunc")
		if got := op.MigrationNameFragment(); got != "create_extension_tablefunc" {
			t.Fatalf("fragment=%q", got)
		}
		ps, ns := migrations.NewProjectState(), migrations.NewProjectState()
		editor := migrations.NewMigrationSchemaEditor(ctx, db, false)
		defer func() {
			_, _ = db.ExecContext(context.Background(), `DROP EXTENSION IF EXISTS "tablefunc"`)
		}()

		queries := ormtest.CaptureQueries(t, db, func() {
			ormtest.AssertNoError(t, op.DatabaseForwards(ctx, "test_allow_ext", editor, ps, ns))
		})
		if len(queries) != 4 || !strings.Contains(queries[1].SQL, "CREATE EXTENSION IF NOT EXISTS") {
			t.Fatalf("expected 4 queries with CREATE EXTENSION, got %v", queries)
		}
		queries = ormtest.CaptureQueries(t, db, func() {
			ormtest.AssertNoError(t, op.DatabaseBackwards(ctx, "test_allow_ext", editor, ns, ps))
		})
		if len(queries) != 2 || !strings.Contains(queries[1].SQL, "DROP EXTENSION IF EXISTS") {
			t.Fatalf("expected 2 queries with DROP EXTENSION, got %v", queries)
		}
	})

	ttc.RunCtx("CreateExtensionTests/test_create_existing_extension", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		op := migrations.BloomExtension()
		if got := op.MigrationNameFragment(); got != "create_extension_bloom" {
			t.Fatalf("fragment=%q", got)
		}
		ps, ns := migrations.NewProjectState(), migrations.NewProjectState()
		editor := migrations.NewMigrationSchemaEditor(ctx, db, false)
		queries := ormtest.CaptureQueries(t, db, func() {
			ormtest.AssertNoError(t, op.DatabaseForwards(ctx, "test_allow_ext", editor, ps, ns))
		})
		if len(queries) != 3 || !strings.Contains(queries[0].SQL, "SELECT") {
			t.Fatalf("expected 3 queries starting with SELECT, got %v", queries)
		}
	})

	ttc.RunCtx("CreateExtensionTests/test_drop_nonexistent_extension", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		_, _ = db.ExecContext(ctx, `DROP EXTENSION IF EXISTS "tablefunc"`)
		op := migrations.NewCreateExtension("tablefunc")
		ps, ns := migrations.NewProjectState(), migrations.NewProjectState()
		editor := migrations.NewMigrationSchemaEditor(ctx, db, false)
		queries := ormtest.CaptureQueries(t, db, func() {
			ormtest.AssertNoError(t, op.DatabaseBackwards(ctx, "test_allow_ext", editor, ps, ns))
		})
		if len(queries) != 1 || !strings.Contains(queries[0].SQL, "SELECT") {
			t.Fatalf("expected 1 SELECT query, got %v", queries)
		}
	})

	// =========================================================================
	// CreateCollationTests (6)
	// =========================================================================

	ttc.RunCtx("CreateCollationTests/test_no_allow_migrate", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		op := migrations.NewCreateCollation("C_test", "C")
		ps, ns := migrations.NewProjectState(), migrations.NewProjectState()
		editor := migrations.NewMigrationSchemaEditor(ctx, db, false)
		editor.SetRouters(noMigrateRouter)
		queries := ormtest.CaptureQueries(t, db, func() {
			ormtest.AssertNoError(t, op.DatabaseForwards(ctx, "test_allow_coll", editor, ps, ns))
		})
		if len(queries) != 0 {
			t.Fatalf("expected 0 queries, got %v", queries)
		}
		queries = ormtest.CaptureQueries(t, db, func() {
			ormtest.AssertNoError(t, op.DatabaseBackwards(ctx, "test_allow_coll", editor, ns, ps))
		})
		if len(queries) != 0 {
			t.Fatalf("expected 0 queries, got %v", queries)
		}
	})

	ttc.RunCtx("CreateCollationTests/test_create", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		_, _ = db.ExecContext(ctx, `DROP COLLATION IF EXISTS "C_test"`)
		defer func() { _, _ = db.ExecContext(context.Background(), `DROP COLLATION IF EXISTS "C_test"`) }()

		op := migrations.NewCreateCollation("C_test", "C")
		if got := op.MigrationNameFragment(); got != "create_collation_c_test" {
			t.Fatalf("fragment=%q", got)
		}
		if got := op.Describe(); got != "Create collation C_test" {
			t.Fatalf("Describe=%q", got)
		}
		if got := migrations.FormattedDescription(op); got != "+ Create collation C_test" {
			t.Fatalf("FormattedDescription=%q", got)
		}
		ps, ns := migrations.NewProjectState(), migrations.NewProjectState()
		editor := migrations.NewMigrationSchemaEditor(ctx, db, false)

		queries := ormtest.CaptureQueries(t, db, func() {
			ormtest.AssertNoError(t, op.DatabaseForwards(ctx, "test_allow_coll", editor, ps, ns))
		})
		if len(queries) != 1 || !strings.Contains(queries[0].SQL, "CREATE COLLATION") {
			t.Fatalf("expected CREATE COLLATION, got %v", queries)
		}
		err := op.DatabaseForwards(ctx, "test_allow_coll", editor, ps, ns)
		if err == nil || !strings.Contains(err.Error(), "already exists") {
			t.Fatalf("expected already exists error, got %v", err)
		}

		queries = ormtest.CaptureQueries(t, db, func() {
			ormtest.AssertNoError(t, op.DatabaseBackwards(ctx, "test_allow_coll", editor, ns, ps))
		})
		if len(queries) != 1 || !strings.Contains(queries[0].SQL, "DROP COLLATION") {
			t.Fatalf("expected DROP COLLATION, got %v", queries)
		}

		name, args, kwargs := op.Deconstruct()
		if name != "CreateCollation" || len(args) != 0 || !reflect.DeepEqual(kwargs, map[string]any{"name": "C_test", "locale": "C"}) {
			t.Fatalf("Deconstruct=(%q, %v, %v)", name, args, kwargs)
		}
	})

	ttc.RunCtx("CreateCollationTests/test_create_non_deterministic_collation", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		_, _ = db.ExecContext(ctx, `DROP COLLATION IF EXISTS "case_insensitive_test"`)
		defer func() {
			_, _ = db.ExecContext(context.Background(), `DROP COLLATION IF EXISTS "case_insensitive_test"`)
		}()
		op := migrations.NewCreateCollation("case_insensitive_test", "und-u-ks-level2", migrations.WithCollationProvider("icu"), migrations.WithCollationDeterministic(false))
		ps, ns := migrations.NewProjectState(), migrations.NewProjectState()
		editor := migrations.NewMigrationSchemaEditor(ctx, db, false)

		queries := ormtest.CaptureQueries(t, db, func() {
			ormtest.AssertNoError(t, op.DatabaseForwards(ctx, "test_allow_coll", editor, ps, ns))
		})
		if len(queries) != 1 || !strings.Contains(queries[0].SQL, "CREATE COLLATION") {
			t.Fatalf("expected CREATE COLLATION, got %v", queries)
		}
		queries = ormtest.CaptureQueries(t, db, func() {
			ormtest.AssertNoError(t, op.DatabaseBackwards(ctx, "test_allow_coll", editor, ns, ps))
		})
		if len(queries) != 1 || !strings.Contains(queries[0].SQL, "DROP COLLATION") {
			t.Fatalf("expected DROP COLLATION, got %v", queries)
		}
		name, args, kwargs := op.Deconstruct()
		want := map[string]any{"name": "case_insensitive_test", "locale": "und-u-ks-level2", "provider": "icu", "deterministic": false}
		if name != "CreateCollation" || len(args) != 0 || !reflect.DeepEqual(kwargs, want) {
			t.Fatalf("Deconstruct=(%q, %v, %v)", name, args, kwargs)
		}
	})

	ttc.RunCtx("CreateCollationTests/test_create_collation_alternate_provider", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		_, _ = db.ExecContext(ctx, `DROP COLLATION IF EXISTS "german_phonebook_test"`)
		defer func() {
			_, _ = db.ExecContext(context.Background(), `DROP COLLATION IF EXISTS "german_phonebook_test"`)
		}()
		op := migrations.NewCreateCollation("german_phonebook_test", "de-u-co-phonebk", migrations.WithCollationProvider("icu"))
		ps, ns := migrations.NewProjectState(), migrations.NewProjectState()
		editor := migrations.NewMigrationSchemaEditor(ctx, db, false)
		queries := ormtest.CaptureQueries(t, db, func() {
			ormtest.AssertNoError(t, op.DatabaseForwards(ctx, "test_allow_coll", editor, ps, ns))
		})
		if len(queries) != 1 || !strings.Contains(queries[0].SQL, "CREATE COLLATION") {
			t.Fatalf("expected CREATE COLLATION, got %v", queries)
		}
		queries = ormtest.CaptureQueries(t, db, func() {
			ormtest.AssertNoError(t, op.DatabaseBackwards(ctx, "test_allow_coll", editor, ns, ps))
		})
		if len(queries) != 1 || !strings.Contains(queries[0].SQL, "DROP COLLATION") {
			t.Fatalf("expected DROP COLLATION, got %v", queries)
		}
	})

	ttc.RunCtx("CreateCollationTests/test_writer", func(t *testing.T, _ context.Context, _ *conn.DB) {
		op := migrations.NewCreateCollation("sample_collation", "und-u-ks-level2", migrations.WithCollationProvider("icu"), migrations.WithCollationDeterministic(false))
		buff, imports, err := migrations.NewOperationWriter(op, 0).Serialize()
		ormtest.AssertNoError(t, err)
		if _, ok := imports["import django.contrib.postgres.operations"]; !ok {
			t.Fatalf("imports=%v", imports)
		}
		want := strings.Join([]string{
			"django.contrib.postgres.operations.CreateCollation(",
			"    name='sample_collation',",
			"    locale='und-u-ks-level2',",
			"    provider='icu',",
			"    deterministic=False,",
			"),",
		}, "\n")
		if buff != want {
			t.Fatalf("buff:\n%s\nwant:\n%s", buff, want)
		}
	})

	ttc.RunCtx("CreateCollationTests/test_reduce_create_remove", func(t *testing.T, _ context.Context, _ *conn.DB) {
		opt := (&migrations.MigrationOptimizer{}).Optimize([]migrations.Operation{
			migrations.NewCreateCollation("sample_collation", "und-u-ks-level2", migrations.WithCollationProvider("icu"), migrations.WithCollationDeterministic(false)),
			migrations.NewRemoveCollation("sample_collation", "de-u-ks-level1"),
		}, "test_app")
		if len(opt) != 0 {
			t.Fatalf("expected [], got %v", opt)
		}
	})

	// =========================================================================
	// RemoveCollationTests (2)
	// =========================================================================

	ttc.RunCtx("RemoveCollationTests/test_no_allow_migrate", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		op := migrations.NewRemoveCollation("C_test", "C")
		ps, ns := migrations.NewProjectState(), migrations.NewProjectState()
		editor := migrations.NewMigrationSchemaEditor(ctx, db, false)
		editor.SetRouters(noMigrateRouter)
		queries := ormtest.CaptureQueries(t, db, func() {
			ormtest.AssertNoError(t, op.DatabaseForwards(ctx, "test_allow_rm_coll", editor, ps, ns))
		})
		if len(queries) != 0 {
			t.Fatalf("expected 0 queries, got %v", queries)
		}
		queries = ormtest.CaptureQueries(t, db, func() {
			ormtest.AssertNoError(t, op.DatabaseBackwards(ctx, "test_allow_rm_coll", editor, ns, ps))
		})
		if len(queries) != 0 {
			t.Fatalf("expected 0 queries, got %v", queries)
		}
	})

	ttc.RunCtx("RemoveCollationTests/test_remove", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		_, _ = db.ExecContext(ctx, `DROP COLLATION IF EXISTS "C_test"`)
		defer func() { _, _ = db.ExecContext(context.Background(), `DROP COLLATION IF EXISTS "C_test"`) }()

		createOp := migrations.NewCreateCollation("C_test", "C")
		ps, ns := migrations.NewProjectState(), migrations.NewProjectState()
		editor := migrations.NewMigrationSchemaEditor(ctx, db, false)
		ormtest.AssertNoError(t, createOp.DatabaseForwards(ctx, "test_allow_rm_coll", editor, ps, ns))

		op := migrations.NewRemoveCollation("C_test", "C")
		if got := op.MigrationNameFragment(); got != "remove_collation_c_test" {
			t.Fatalf("fragment=%q", got)
		}
		if got := op.Describe(); got != "Remove collation C_test" {
			t.Fatalf("Describe=%q", got)
		}
		if got := migrations.FormattedDescription(op); got != "- Remove collation C_test" {
			t.Fatalf("FormattedDescription=%q", got)
		}
		queries := ormtest.CaptureQueries(t, db, func() {
			ormtest.AssertNoError(t, op.DatabaseForwards(ctx, "test_allow_rm_coll", editor, ps, ns))
		})
		if len(queries) != 1 || !strings.Contains(queries[0].SQL, "DROP COLLATION") {
			t.Fatalf("expected DROP COLLATION, got %v", queries)
		}
		err := op.DatabaseForwards(ctx, "test_allow_rm_coll", editor, ps, ns)
		if err == nil || !strings.Contains(err.Error(), "does not exist") {
			t.Fatalf("expected does not exist error, got %v", err)
		}
		queries = ormtest.CaptureQueries(t, db, func() {
			ormtest.AssertNoError(t, op.DatabaseBackwards(ctx, "test_allow_rm_coll", editor, ns, ps))
		})
		if len(queries) != 1 || !strings.Contains(queries[0].SQL, "CREATE COLLATION") {
			t.Fatalf("expected CREATE COLLATION, got %v", queries)
		}
		name, args, kwargs := op.Deconstruct()
		if name != "RemoveCollation" || len(args) != 0 || !reflect.DeepEqual(kwargs, map[string]any{"name": "C_test", "locale": "C"}) {
			t.Fatalf("Deconstruct=(%q, %v, %v)", name, args, kwargs)
		}
	})

	// =========================================================================
	// AddConstraintNotValidTests (2)
	// =========================================================================

	ttc.RunCtx("AddConstraintNotValidTests/test_non_check_constraint_not_supported", func(t *testing.T, _ context.Context, _ *conn.DB) {
		con := migrations.ConstraintStateFromORM(orm.UniqueConstraint("pony_pink_uniq", []string{"pink"}))
		_, err := migrations.NewAddConstraintNotValid("pony", con)
		if err == nil || !strings.Contains(err.Error(), "AddConstraintNotValid.constraint must be a check constraint.") {
			t.Fatalf("expected TypeError/FieldError message, got %v", err)
		}
	})

	ttc.RunCtx("AddConstraintNotValidTests/test_add", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		appLabel := "test_add_con_nv"
		tableName := appLabel + "_pony"
		conName := "pony_pink_gte_check"
		projectState := setUpPonyModel(t, ctx, db, appLabel, false)
		cDef := orm.CheckConstraint(conName, orm.Q(orm.KV{"pink__gte": 4}))
		op, err := migrations.NewAddConstraintNotValid("Pony", migrations.ConstraintStateFromORM(cDef))
		ormtest.AssertNoError(t, err)
		newState := projectState.Clone()
		ormtest.AssertNoError(t, op.StateForwards(appLabel, newState))

		if got := op.Describe(); got != fmt.Sprintf("Create not valid constraint %s on model Pony", conName) {
			t.Fatalf("Describe=%q", got)
		}
		if got := migrations.FormattedDescription(op); got != fmt.Sprintf("+ Create not valid constraint %s on model Pony", conName) {
			t.Fatalf("FormattedDescription=%q", got)
		}
		if got := op.MigrationNameFragment(); got != fmt.Sprintf("pony_%s_not_valid", conName) {
			t.Fatalf("fragment=%q", got)
		}
		ms, _ := newState.GetModel(appLabel, "pony")
		if len(ms.Options.Constraints) != 1 {
			t.Fatalf("expected 1 constraint in state, got %d", len(ms.Options.Constraints))
		}
		assertConstraintExists(t, ctx, db, tableName, conName, false)

		_, err = db.ExecContext(ctx, fmt.Sprintf(`INSERT INTO %s ("pink", "weight") VALUES (2, 1.0)`, db.Backend().Operations().QuoteName(tableName)))
		ormtest.AssertNoError(t, err)

		editor := migrations.NewMigrationSchemaEditor(ctx, db, true)
		ormtest.AssertNoError(t, op.DatabaseForwards(ctx, appLabel, editor, projectState, newState))
		assertConstraintExists(t, ctx, db, tableName, conName, true)

		_, err = db.ExecContext(ctx, fmt.Sprintf(`INSERT INTO %s ("pink", "weight") VALUES (3, 1.0)`, db.Backend().Operations().QuoteName(tableName)))
		if err == nil || !strings.Contains(err.Error(), fmt.Sprintf(`check constraint "%s"`, conName)) {
			t.Fatalf("expected check constraint violation, got %v", err)
		}

		ormtest.AssertNoError(t, op.DatabaseBackwards(ctx, appLabel, editor, projectState, newState))
		assertConstraintExists(t, ctx, db, tableName, conName, false)

		_, err = db.ExecContext(ctx, fmt.Sprintf(`INSERT INTO %s ("pink", "weight") VALUES (3, 1.0)`, db.Backend().Operations().QuoteName(tableName)))
		ormtest.AssertNoError(t, err)

		name, args, kwargs := op.Deconstruct()
		if name != "AddConstraintNotValid" || len(args) != 0 || kwargs["model_name"] != "Pony" {
			t.Fatalf("Deconstruct=(%q, %v, %v)", name, args, kwargs)
		}
	})

	// =========================================================================
	// ValidateConstraintTests (1)
	// =========================================================================

	ttc.RunCtx("ValidateConstraintTests/test_validate", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		appLabel := "test_val_con"
		tableName := appLabel + "_pony"
		conName := "pony_pink_gte_check"
		projectState := setUpPonyModel(t, ctx, db, appLabel, false)
		cDef := orm.CheckConstraint(conName, orm.Q(orm.KV{"pink__gte": 4}))
		addOp, err := migrations.NewAddConstraintNotValid("Pony", migrations.ConstraintStateFromORM(cDef))
		ormtest.AssertNoError(t, err)
		newState := projectState.Clone()
		ormtest.AssertNoError(t, addOp.StateForwards(appLabel, newState))

		qTable := db.Backend().Operations().QuoteName(tableName)
		_, err = db.ExecContext(ctx, fmt.Sprintf(`INSERT INTO %s ("pink", "weight") VALUES (2, 1.0)`, qTable))
		ormtest.AssertNoError(t, err)

		editor := migrations.NewMigrationSchemaEditor(ctx, db, true)
		ormtest.AssertNoError(t, addOp.DatabaseForwards(ctx, appLabel, editor, projectState, newState))

		projectState = newState
		newState = newState.Clone()
		valOp := &migrations.ValidateConstraint{ModelName: "Pony", Name: conName}
		ormtest.AssertNoError(t, valOp.StateForwards(appLabel, newState))

		if got := valOp.Describe(); got != fmt.Sprintf("Validate constraint %s on model Pony", conName) {
			t.Fatalf("Describe=%q", got)
		}
		if got := migrations.FormattedDescription(valOp); got != fmt.Sprintf("~ Validate constraint %s on model Pony", conName) {
			t.Fatalf("FormattedDescription=%q", got)
		}
		if got := valOp.MigrationNameFragment(); got != fmt.Sprintf("pony_validate_%s", conName) {
			t.Fatalf("fragment=%q", got)
		}

		err = valOp.DatabaseForwards(ctx, appLabel, editor, projectState, newState)
		if err == nil || !strings.Contains(err.Error(), fmt.Sprintf(`check constraint "%s"`, conName)) {
			t.Fatalf("expected check constraint error on validate, got %v", err)
		}

		_, err = db.ExecContext(ctx, fmt.Sprintf(`UPDATE %s SET "pink" = 5`, qTable))
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, valOp.DatabaseForwards(ctx, appLabel, editor, projectState, newState))

		queries := ormtest.CaptureQueries(t, db, func() {
			ormtest.AssertNoError(t, valOp.DatabaseBackwards(ctx, appLabel, editor, newState, projectState))
		})
		if len(queries) != 0 {
			t.Fatalf("expected 0 queries on ValidateConstraint backwards, got %v", queries)
		}

		name, args, kwargs := valOp.Deconstruct()
		if name != "ValidateConstraint" || len(args) != 0 || !reflect.DeepEqual(kwargs, map[string]any{"model_name": "Pony", "name": conName}) {
			t.Fatalf("Deconstruct=(%q, %v, %v)", name, args, kwargs)
		}
	})
}
