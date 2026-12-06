package migrations_test

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/migrations"
	"github.com/jlmorton/gjango/db/types"
	"github.com/jlmorton/gjango/ormtest"
)

type migTestEnv struct {
	db *conn.DB
}

func openMigTestDB(t *testing.T) *migTestEnv {
	t.Helper()
	db, err := ormtest.OpenTestDB()
	ormtest.AssertNoError(t, err)
	t.Cleanup(func() {
		cleanupMigTables(t, db)
		_ = db.Close()
	})
	cleanupMigTables(t, db)
	return &migTestEnv{db: db}
}

func cleanupMigTables(t *testing.T, db *conn.DB) {
	t.Helper()
	if db == nil || db.Introspection() == nil {
		return
	}
	ctx := context.Background()
	tbls, err := db.Introspection().TableNames(ctx, false)
	if err != nil {
		return
	}
	isSQLite := db.Backend().Vendor() == "sqlite"
	if isSQLite {
		_, _ = db.ExecContext(ctx, "PRAGMA foreign_keys = OFF")
		defer func() { _, _ = db.ExecContext(ctx, "PRAGMA foreign_keys = ON") }()
	}
	for _, tbl := range tbls {
		if strings.HasPrefix(tbl, "sqlite_") {
			continue
		}
		q := db.Operations().QuoteName(tbl)
		if db.Backend().Vendor() == "postgresql" {
			_, _ = db.ExecContext(ctx, fmt.Sprintf("DROP TABLE IF EXISTS %s CASCADE", q))
		} else {
			_, _ = db.ExecContext(ctx, fmt.Sprintf("DROP TABLE IF EXISTS %s", q))
		}
	}
}

func (e *migTestEnv) assertTableExists(t *testing.T, table string) {
	t.Helper()
	tbls, err := e.db.Introspection().TableNames(context.Background(), false)
	ormtest.AssertNoError(t, err)
	if !slices.Contains(tbls, table) {
		t.Fatalf("expected table %q in %v", table, tbls)
	}
}

func (e *migTestEnv) assertTableNotExists(t *testing.T, table string) {
	t.Helper()
	tbls, err := e.db.Introspection().TableNames(context.Background(), false)
	ormtest.AssertNoError(t, err)
	if slices.Contains(tbls, table) {
		t.Fatalf("did not expect table %q in %v", table, tbls)
	}
}

func (e *migTestEnv) getTableDescription(t *testing.T, table string) []backend.ColumnInfo {
	t.Helper()
	cols, err := e.db.Introspection().TableDescription(context.Background(), table)
	ormtest.AssertNoError(t, err)
	return cols
}

func (e *migTestEnv) assertColumnExists(t *testing.T, table, column string) {
	t.Helper()
	for _, c := range e.getTableDescription(t, table) {
		if c.Name == column {
			return
		}
	}
	t.Fatalf("expected column %q on table %q", column, table)
}

func (e *migTestEnv) assertColumnNotExists(t *testing.T, table, column string) {
	t.Helper()
	for _, c := range e.getTableDescription(t, table) {
		if c.Name == column {
			t.Fatalf("did not expect column %q on table %q", column, table)
		}
	}
}

func (e *migTestEnv) assertColumnNull(t *testing.T, table, column string) {
	t.Helper()
	for _, c := range e.getTableDescription(t, table) {
		if c.Name == column {
			if !c.Nullable {
				t.Fatalf("expected %s.%s to allow NULL", table, column)
			}
			return
		}
	}
	t.Fatalf("column %s.%s not found", table, column)
}

func (e *migTestEnv) assertColumnNotNull(t *testing.T, table, column string) {
	t.Helper()
	for _, c := range e.getTableDescription(t, table) {
		if c.Name == column {
			if c.Nullable {
				t.Fatalf("expected %s.%s to be NOT NULL", table, column)
			}
			return
		}
	}
	t.Fatalf("column %s.%s not found", table, column)
}

func assertOptimizesTo(t *testing.T, ops []migrations.Operation, expected []migrations.Operation, appLabel string, exactIter int, maxIterLessThan int) {
	t.Helper()
	if appLabel == "" {
		appLabel = "migrations"
	}
	opt := migrations.NewMigrationOptimizer()
	res := opt.Optimize(ops, appLabel)
	if !operationsEqual(res, expected) {
		t.Fatalf("optimized mismatch:\ngot:  %s\nwant: %s", formatOps(res), formatOps(expected))
	}
	if exactIter > 0 && opt.Iterations != exactIter {
		t.Fatalf("expected %d optimizer iterations, got %d", exactIter, opt.Iterations)
	}
	if maxIterLessThan > 0 && opt.Iterations >= maxIterLessThan {
		t.Fatalf("expected < %d optimizer iterations, got %d", maxIterLessThan, opt.Iterations)
	}
}

func assertDoesNotOptimize(t *testing.T, ops []migrations.Operation, appLabel string) {
	t.Helper()
	assertOptimizesTo(t, ops, ops, appLabel, 0, 0)
}

func operationsEqual(a, b []migrations.Operation) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		na, aa, ka := a[i].Deconstruct()
		nb, ab, kb := b[i].Deconstruct()
		if na != nb || !reflect.DeepEqual(aa, ab) || !reflect.DeepEqual(ka, kb) {
			return false
		}
	}
	return true
}

func formatOps(ops []migrations.Operation) string {
	var parts []string
	for _, op := range ops {
		n, _, kw := op.Deconstruct()
		parts = append(parts, fmt.Sprintf("%s(%v)", n, kw))
	}
	return "[" + strings.Join(parts, ", ") + "]"
}

func intField(name string, null bool, def ...any) migrations.FieldState {
	f := migrations.FieldState{Name: name, Attname: name, Column: name, Type: "IntegerField", Null: null}
	if len(def) > 0 {
		f.HasDefault = true
		f.Default = def[0]
	}
	return f
}

func charField(name string, maxLen int) migrations.FieldState {
	return migrations.FieldState{Name: name, Attname: name, Column: name, Type: "CharField", MaxLength: maxLen}
}

func fkField(name, target string, onDel ...types.OnDelete) migrations.FieldState {
	od := types.CASCADE
	if len(onDel) > 0 {
		od = onDel[0]
	}
	return migrations.FieldState{
		Name: name, Attname: name + "_id", Column: name + "_id", Type: "ForeignKey",
		Relation: &migrations.RelationState{Kind: "fk", TargetModel: target, OnDelete: od},
	}
}
