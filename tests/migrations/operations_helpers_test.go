package migrations_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/migrations"
	"github.com/jlmorton/gjango/db/types"
	"github.com/jlmorton/gjango/ormtest"
)

type setUpTestModelOpts struct {
	secondModel    bool
	thirdModel     bool
	index          bool
	multicolIndex  bool
	relatedModel   bool
	mtiModel       bool
	proxyModel     bool
	managerModel   bool
	uniqueTogether bool
	options        bool
	dbTable        string
	swappable      string
	constraints    []migrations.ConstraintState
	indexes        []migrations.IndexState
}

func (e *migTestEnv) schemaEditor(ctx context.Context, atomic bool) *migrations.MigrationSchemaEditor {
	return migrations.NewMigrationSchemaEditor(ctx, e.db, atomic)
}

func (e *migTestEnv) applyOperations(t *testing.T, appLabel string, ps *migrations.ProjectState, ops ...migrations.Operation) *migrations.ProjectState {
	t.Helper()
	ctx := context.Background()
	mig := migrations.NewMigration(appLabel, "name", ops...)
	se := e.schemaEditor(ctx, true)
	out, err := mig.Apply(ctx, ps, se)
	ormtest.AssertNoError(t, err)
	return out
}

func (e *migTestEnv) unapplyOperations(t *testing.T, appLabel string, ps *migrations.ProjectState, ops ...migrations.Operation) *migrations.ProjectState {
	t.Helper()
	ctx := context.Background()
	mig := migrations.NewMigration(appLabel, "name", ops...)
	se := e.schemaEditor(ctx, true)
	out, err := mig.Unapply(ctx, ps, se)
	ormtest.AssertNoError(t, err)
	return out
}

func (e *migTestEnv) makeTestState(t *testing.T, appLabel string, op migrations.Operation, opts setUpTestModelOpts) (*migrations.ProjectState, *migrations.ProjectState) {
	t.Helper()
	ps := e.setUpTestModel(t, appLabel, opts)
	newState := ps.Clone()
	ormtest.AssertNoError(t, op.StateForwards(appLabel, newState))
	return ps, newState
}

func (e *migTestEnv) setUpTestModel(t *testing.T, appLabel string, opts setUpTestModelOpts) *migrations.ProjectState {
	t.Helper()
	swappable := opts.swappable
	if swappable == "" {
		swappable = "" // Tests testing active migration DDL leave Swapped empty unless SwappableOperationTests sets it.
	}
	modelOpts := migrations.ModelOptions{
		Swapped: swappable,
		DBTable: opts.dbTable,
	}
	if opts.uniqueTogether {
		modelOpts.UniqueTogether = [][]string{{"pink", "weight"}}
	}
	if opts.options {
		modelOpts.Permissions = [][2]string{{"can_groom", "Can groom"}}
	}
	ops := []migrations.Operation{
		&migrations.CreateModel{
			Name: "Pony",
			Fields: []migrations.FieldState{
				autoPKField("id"),
				{Name: "pink", Attname: "pink", Column: "pink", Type: "IntegerField", HasDefault: true, Default: 3},
				{Name: "weight", Attname: "weight", Column: "weight", Type: "FloatField"},
				{Name: "green", Attname: "green", Column: "green", Type: "IntegerField", Null: true},
				{Name: "yellow", Attname: "yellow", Column: "yellow", Type: "CharField", MaxLength: 20, Blank: true, Null: true, HasDBDefault: true, DBDefaultSQL: "'Yellow'"},
			},
			Options: modelOpts,
		},
	}
	if opts.index {
		ops = append(ops, &migrations.AddIndex{
			ModelName: "Pony",
			Index:     migrations.IndexState{Name: "pony_pink_idx", Fields: []string{"pink"}},
		})
	}
	if opts.multicolIndex {
		ops = append(ops, &migrations.AddIndex{
			ModelName: "Pony",
			Index:     migrations.IndexState{Name: "pony_test_idx", Fields: []string{"pink", "weight"}},
		})
	}
	for _, idx := range opts.indexes {
		ops = append(ops, &migrations.AddIndex{ModelName: "Pony", Index: idx})
	}
	for _, con := range opts.constraints {
		ops = append(ops, &migrations.AddConstraint{ModelName: "Pony", Constraint: con})
	}
	if opts.secondModel {
		ops = append(ops, &migrations.CreateModel{
			Name:   "Stable",
			Fields: []migrations.FieldState{autoPKField("id")},
		})
	}
	if opts.thirdModel {
		ops = append(ops, &migrations.CreateModel{
			Name:   "Van",
			Fields: []migrations.FieldState{autoPKField("id")},
		})
	}
	if opts.relatedModel {
		ops = append(ops, &migrations.CreateModel{
			Name: "Rider",
			Fields: []migrations.FieldState{
				autoPKField("id"),
				{Name: "pony", Attname: "pony_id", Column: "pony_id", Type: "ForeignKey", Relation: &migrations.RelationState{Kind: "fk", TargetModel: "Pony", OnDelete: types.CASCADE}},
				{Name: "friend", Attname: "friend_id", Column: "friend_id", Type: "ForeignKey", Null: true, Relation: &migrations.RelationState{Kind: "fk", TargetModel: "self", OnDelete: types.CASCADE}},
			},
		})
	}
	if opts.mtiModel {
		ops = append(ops, &migrations.CreateModel{
			Name: "ShetlandPony",
			Fields: []migrations.FieldState{
				{
					Name: "pony_ptr", Attname: "pony_ptr_id", Column: "pony_ptr_id", Type: "OneToOneField",
					PrimaryKey: true, AutoCreated: true,
					Relation: &migrations.RelationState{Kind: "o2o", TargetModel: "Pony", ToField: "id", OnDelete: types.CASCADE, ParentLink: true},
				},
				{Name: "cuteness", Attname: "cuteness", Column: "cuteness", Type: "IntegerField", HasDefault: true, Default: 1},
			},
			Bases: []string{fmt.Sprintf("%s.Pony", appLabel)},
		})
	}
	if opts.proxyModel {
		ops = append(ops, &migrations.CreateModel{
			Name:    "ProxyPony",
			Options: migrations.ModelOptions{Proxy: true},
			Bases:   []string{fmt.Sprintf("%s.Pony", appLabel)},
		})
	}
	if opts.managerModel {
		ops = append(ops, &migrations.CreateModel{
			Name:     "Food",
			Fields:   []migrations.FieldState{autoPKField("id")},
			Managers: []string{"food_qs", "food_mgr", "food_mgr_kwargs"},
		})
	}
	return e.applyOperations(t, appLabel, migrations.NewProjectState(), ops...)
}

func (e *migTestEnv) constraints(t *testing.T, table string) map[string]backend.ConstraintInfo {
	t.Helper()
	cons, err := e.db.Introspection().Constraints(context.Background(), table)
	ormtest.AssertNoError(t, err)
	return cons
}

func (e *migTestEnv) assertFKExists(t *testing.T, table string, cols []string, toTable, toCol string) {
	t.Helper()
	for _, ci := range e.constraints(t, table) {
		if ci.ForeignKey != nil && slices.Equal(ci.Columns, cols) &&
			strings.EqualFold(ci.ForeignKey.Table, toTable) && strings.EqualFold(ci.ForeignKey.Column, toCol) {
			return
		}
	}
	t.Fatalf("expected FK on %s(%v) -> %s(%s), got %+v", table, cols, toTable, toCol, e.constraints(t, table))
}

func (e *migTestEnv) assertFKNotExists(t *testing.T, table string, cols []string, toTable, toCol string) {
	t.Helper()
	for _, ci := range e.constraints(t, table) {
		if ci.ForeignKey != nil && slices.Equal(ci.Columns, cols) &&
			strings.EqualFold(ci.ForeignKey.Table, toTable) && strings.EqualFold(ci.ForeignKey.Column, toCol) {
			t.Fatalf("did not expect FK on %s(%v) -> %s(%s)", table, cols, toTable, toCol)
		}
	}
}

func (e *migTestEnv) assertIndexExists(t *testing.T, table string, cols ...string) {
	t.Helper()
	for _, ci := range e.constraints(t, table) {
		if (ci.Index || ci.Unique) && slices.Equal(ci.Columns, cols) {
			return
		}
	}
	t.Fatalf("expected index on %s(%v), got %+v", table, cols, e.constraints(t, table))
}

func (e *migTestEnv) assertIndexNotExists(t *testing.T, table string, cols ...string) {
	t.Helper()
	for _, ci := range e.constraints(t, table) {
		if ci.Index && !ci.Unique && slices.Equal(ci.Columns, cols) {
			t.Fatalf("did not expect index on %s(%v)", table, cols)
		}
	}
}

func (e *migTestEnv) assertIndexNameExists(t *testing.T, table, indexName string) {
	t.Helper()
	for name, ci := range e.constraints(t, table) {
		if name == indexName && ci.Index {
			return
		}
	}
	t.Fatalf("expected index %q on %s, got %+v", indexName, table, e.constraints(t, table))
}

func (e *migTestEnv) assertIndexNameNotExists(t *testing.T, table, indexName string) {
	t.Helper()
	for name, ci := range e.constraints(t, table) {
		if name == indexName && ci.Index {
			t.Fatalf("did not expect index %q on %s", indexName, table)
		}
	}
}

func (e *migTestEnv) assertConstraintExists(t *testing.T, table, name string, checkConstraint ...bool) {
	t.Helper()
	wantCheck := false
	if len(checkConstraint) > 0 {
		wantCheck = checkConstraint[0]
	}
	for cName, ci := range e.constraints(t, table) {
		if cName == name {
			if wantCheck && !ci.Check {
				t.Fatalf("expected %q to be check constraint: %+v", name, ci)
			}
			return
		}
	}
	t.Fatalf("expected constraint %q on %s, got %+v", name, table, e.constraints(t, table))
}

func (e *migTestEnv) assertConstraintNotExists(t *testing.T, table, name string) {
	t.Helper()
	for cName := range e.constraints(t, table) {
		if cName == name {
			t.Fatalf("did not expect constraint %q on %s", name, table)
		}
	}
}

func (e *migTestEnv) assertNumQueries(t *testing.T, want int, fn func()) []conn.LoggedQuery {
	t.Helper()
	qs := ormtest.CaptureQueries(t, e.db, fn)
	if len(qs) != want {
		t.Fatalf("captured %d queries, want %d:\n%v", len(qs), want, qs)
	}
	return qs
}

func (e *migTestEnv) execSQL(t *testing.T, query string, args ...any) {
	t.Helper()
	_, err := e.db.ExecContext(context.Background(), query, args...)
	ormtest.AssertNoError(t, err)
}

func (e *migTestEnv) execErrSQL(t *testing.T, query string, args ...any) error {
	t.Helper()
	_, err := e.db.ExecContext(context.Background(), query, args...)
	if err == nil {
		t.Fatalf("expected SQL error for %q", query)
	}
	return err
}

func (e *migTestEnv) tableComment(t *testing.T, table string) string {
	t.Helper()
	if e.db.Backend().Vendor() != "postgresql" {
		return ""
	}
	var comment *string
	err := e.db.QueryRowContext(context.Background(), "SELECT obj_description($1::regclass, 'pg_class')", table).Scan(&comment)
	ormtest.AssertNoError(t, err)
	if comment == nil {
		return ""
	}
	return *comment
}
