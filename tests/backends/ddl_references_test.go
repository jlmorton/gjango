package backends

import (
	"strings"
	"testing"

	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/db/migrations"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

type mockDDLReference struct {
	repr   string
	tables map[string]bool
	cols   map[[2]string]bool
	idxs   map[[2]string]bool
}

func (m *mockDDLReference) ReferencesTable(t string) bool       { return m.tables[t] }
func (m *mockDDLReference) ReferencesColumn(t, c string) bool { return m.cols[[2]string{t, c}] }
func (m *mockDDLReference) ReferencesIndex(t, i string) bool  { return m.idxs[[2]string{t, i}] }
func (m *mockDDLReference) RenameTableReferences(oldT, newT string) {
	if m.tables[oldT] {
		delete(m.tables, oldT)
		m.tables[newT] = true
	}
}
func (m *mockDDLReference) RenameColumnReferences(t, oldC, newC string) {
	k := [2]string{t, oldC}
	if m.cols[k] {
		delete(m.cols, k)
		m.cols[[2]string{t, newC}] = true
	}
}
func (m *mockDDLReference) String() string { return m.repr }

func TestDDLReferencesTests(t *testing.T) {
	// TableTests (4)
	t.Run("TableTests/test_references_table", func(t *testing.T) {
		ref := backend.NewTable("table", strings.ToUpper)
		if !ref.ReferencesTable("table") || ref.ReferencesTable("other") {
			t.Fatalf("unexpected ReferencesTable")
		}
	})
	t.Run("TableTests/test_rename_table_references", func(t *testing.T) {
		ref := backend.NewTable("table", strings.ToUpper)
		ref.RenameTableReferences("other", "table")
		if !ref.ReferencesTable("table") || ref.ReferencesTable("other") {
			t.Fatalf("unexpected state after no-op rename")
		}
		ref.RenameTableReferences("table", "other")
		if ref.ReferencesTable("table") || !ref.ReferencesTable("other") {
			t.Fatalf("expected rename to other")
		}
	})
	t.Run("TableTests/test_repr", func(t *testing.T) {
		ref := backend.NewTable("table", strings.ToUpper)
		assertEq(t, "<Table 'TABLE'>", ref.Repr())
	})
	t.Run("TableTests/test_str", func(t *testing.T) {
		ref := backend.NewTable("table", strings.ToUpper)
		assertEq(t, "TABLE", ref.String())
	})

	// ColumnsTests (4)
	newCols := func() *backend.Columns {
		return backend.NewColumns("table", []string{"first_column", "second_column"}, strings.ToUpper)
	}
	t.Run("ColumnsTests/test_references_column", func(t *testing.T) {
		ref := newCols()
		if ref.ReferencesColumn("other", "first_column") || ref.ReferencesColumn("table", "third_column") || !ref.ReferencesColumn("table", "first_column") {
			t.Fatalf("unexpected ReferencesColumn")
		}
	})
	t.Run("ColumnsTests/test_rename_column_references", func(t *testing.T) {
		ref := newCols()
		ref.RenameColumnReferences("other", "first_column", "third_column")
		if !ref.ReferencesColumn("table", "first_column") || ref.ReferencesColumn("table", "third_column") || ref.ReferencesColumn("other", "third_column") {
			t.Fatalf("unexpected rename on other table")
		}
		ref.RenameColumnReferences("table", "third_column", "first_column")
		if !ref.ReferencesColumn("table", "first_column") || ref.ReferencesColumn("table", "third_column") {
			t.Fatalf("unexpected rename when old column absent")
		}
		ref.RenameColumnReferences("table", "first_column", "third_column")
		if ref.ReferencesColumn("table", "first_column") || !ref.ReferencesColumn("table", "third_column") {
			t.Fatalf("expected first_column renamed to third_column")
		}
	})
	t.Run("ColumnsTests/test_repr", func(t *testing.T) {
		assertEq(t, "<Columns 'FIRST_COLUMN, SECOND_COLUMN'>", newCols().Repr())
	})
	t.Run("ColumnsTests/test_str", func(t *testing.T) {
		assertEq(t, "FIRST_COLUMN, SECOND_COLUMN", newCols().String())
	})

	// IndexNameTests (2)
	createIndexName := func(tableName string, columnNames []string, suffix string) string {
		parts := make([]string, len(columnNames))
		for i, col := range columnNames {
			parts[i] = tableName + "_" + col + "_" + suffix
		}
		return strings.Join(parts, ", ")
	}
	newIndexName := func() *backend.IndexName {
		return backend.NewIndexName("table", []string{"first_column", "second_column"}, "suffix", createIndexName)
	}
	t.Run("IndexNameTests/test_repr", func(t *testing.T) {
		assertEq(t, "<IndexName 'table_first_column_suffix, table_second_column_suffix'>", newIndexName().Repr())
	})
	t.Run("IndexNameTests/test_str", func(t *testing.T) {
		assertEq(t, "table_first_column_suffix, table_second_column_suffix", newIndexName().String())
	})

	// ForeignKeyNameTests (6)
	newFKName := func() *backend.ForeignKeyName {
		return backend.NewForeignKeyName(
			"table",
			[]string{"first_column", "second_column"},
			"to_table",
			[]string{"to_first_column", "to_second_column"},
			"%(to_table)s_%(to_column)s_fk",
			createIndexName,
		)
	}
	t.Run("ForeignKeyNameTests/test_references_table", func(t *testing.T) {
		ref := newFKName()
		if !ref.ReferencesTable("table") || !ref.ReferencesTable("to_table") || ref.ReferencesTable("other") {
			t.Fatalf("unexpected ReferencesTable")
		}
	})
	t.Run("ForeignKeyNameTests/test_references_column", func(t *testing.T) {
		ref := newFKName()
		if !ref.ReferencesColumn("table", "first_column") || ref.ReferencesColumn("to_table", "second_column") || !ref.ReferencesColumn("to_table", "to_second_column") {
			t.Fatalf("unexpected ReferencesColumn")
		}
	})
	t.Run("ForeignKeyNameTests/test_rename_table_references", func(t *testing.T) {
		ref := newFKName()
		ref.RenameTableReferences("table", "other")
		if ref.ReferencesTable("table") || !ref.ReferencesTable("other") {
			t.Fatalf("expected source table rename")
		}
		ref.RenameTableReferences("to_table", "other_to_table")
		if !ref.ReferencesTable("other_to_table") || ref.ReferencesTable("to_table") {
			t.Fatalf("expected target table rename")
		}
	})
	t.Run("ForeignKeyNameTests/test_rename_column_references", func(t *testing.T) {
		ref := newFKName()
		ref.RenameColumnReferences("to_table", "second_column", "third_column")
		if !ref.ReferencesColumn("table", "second_column") || !ref.ReferencesColumn("to_table", "to_second_column") {
			t.Fatalf("unexpected column rename on unrelated column")
		}
		ref.RenameColumnReferences("to_table", "to_first_column", "to_third_column")
		if ref.ReferencesColumn("to_table", "to_first_column") || !ref.ReferencesColumn("to_table", "to_third_column") {
			t.Fatalf("expected to_first_column renamed to to_third_column")
		}
	})
	t.Run("ForeignKeyNameTests/test_repr", func(t *testing.T) {
		assertEq(t,
			"<ForeignKeyName 'table_first_column_to_table_to_first_column_fk, table_second_column_to_table_to_first_column_fk'>",
			newFKName().Repr(),
		)
	})
	t.Run("ForeignKeyNameTests/test_str", func(t *testing.T) {
		assertEq(t,
			"table_first_column_to_table_to_first_column_fk, table_second_column_to_table_to_first_column_fk",
			newFKName().String(),
		)
	})

	// StatementTests (7)
	t.Run("StatementTests/test_references_table", func(t *testing.T) {
		ref := &mockDDLReference{tables: map[string]bool{"table": true}}
		stmt := backend.NewStatement("", map[string]any{"reference": ref, "non_reference": ""})
		if !stmt.ReferencesTable("table") || stmt.ReferencesTable("other") {
			t.Fatalf("unexpected Statement.ReferencesTable")
		}
	})
	t.Run("StatementTests/test_references_column", func(t *testing.T) {
		ref := &mockDDLReference{cols: map[[2]string]bool{{"table", "column"}: true}}
		stmt := backend.NewStatement("", map[string]any{"reference": ref, "non_reference": ""})
		if !stmt.ReferencesColumn("table", "column") || stmt.ReferencesColumn("other", "column") {
			t.Fatalf("unexpected Statement.ReferencesColumn")
		}
	})
	t.Run("StatementTests/test_references_index", func(t *testing.T) {
		ref := &mockDDLReference{idxs: map[[2]string]bool{{"table", "index"}: true}}
		stmt := backend.NewStatement("", map[string]any{"reference": ref, "non_reference": ""})
		if !stmt.ReferencesIndex("table", "index") || stmt.ReferencesIndex("other", "index") {
			t.Fatalf("unexpected Statement.ReferencesIndex")
		}
	})
	t.Run("StatementTests/test_rename_table_references", func(t *testing.T) {
		ref := &mockDDLReference{tables: map[string]bool{"table": true}}
		stmt := backend.NewStatement("", map[string]any{"reference": ref, "non_reference": ""})
		stmt.RenameTableReferences("table", "other")
		if ref.tables["table"] || !ref.tables["other"] {
			t.Fatalf("expected table renamed in Statement: %+v", ref.tables)
		}
	})
	t.Run("StatementTests/test_rename_column_references", func(t *testing.T) {
		ref := &mockDDLReference{cols: map[[2]string]bool{{"table", "column"}: true}}
		stmt := backend.NewStatement("", map[string]any{"reference": ref, "non_reference": ""})
		stmt.RenameColumnReferences("table", "column", "other")
		if ref.cols[[2]string{"table", "column"}] || !ref.cols[[2]string{"table", "other"}] {
			t.Fatalf("expected column renamed in Statement: %+v", ref.cols)
		}
	})
	t.Run("StatementTests/test_repr", func(t *testing.T) {
		ref := &mockDDLReference{repr: "reference"}
		stmt := backend.NewStatement("%(reference)s - %(non_reference)s", map[string]any{"reference": ref, "non_reference": "non_reference"})
		assertEq(t, "<Statement 'reference - non_reference'>", stmt.Repr())
	})
	t.Run("StatementTests/test_str", func(t *testing.T) {
		ref := &mockDDLReference{repr: "reference"}
		stmt := backend.NewStatement("%(reference)s - %(non_reference)s", map[string]any{"reference": ref, "non_reference": "non_reference"})
		assertEq(t, "reference - non_reference", stmt.String())
	})

	// ExpressionsTests (6)
	m, suite := newBackendsSuite(t)
	makeExpressions := func(t *testing.T, ttc *ormtest.TransactionTestCase, aliasCols bool) (*migrations.Expressions, *orm.SQLCompiler) {
		t.Helper()
		q := orm.NewQuery(m.Person)
		if !aliasCols {
			q.AliasCols = false
		}
		compiler := orm.NewSQLCompiler(q, ttc.DB().Backend())
		var exprList *orm.ExpressionList
		if aliasCols {
			exprList = orm.NewExpressionList(
				migrations.NewIndexExpression(orm.F("first_name")),
				migrations.NewIndexExpression(orm.NewOrderBy(orm.F("last_name"), true)),
				migrations.NewIndexExpression(orm.Upper(orm.F("last_name"))),
			)
		} else {
			exprList = orm.NewExpressionList(
				migrations.NewIndexExpression(orm.Upper(orm.F("last_name"))),
				migrations.NewIndexExpression(orm.F("first_name")),
			)
		}
		resolved, err := exprList.ResolveExpression(compiler.Query, true, nil, false, false)
		ormtest.AssertNoError(t, err)
		editor := ttc.DB().SchemaEditor()
		exprs := migrations.NewExpressions(m.Person.DBTable, resolved, compiler, ttc.DB().Backend(), editor.QuoteValue)
		return exprs, compiler
	}

	suite.RunTransactionTestCase("ExpressionsTests/test_references_table", func(t *testing.T, ttc *ormtest.TransactionTestCase) {
		exprs, _ := makeExpressions(t, ttc, true)
		if !exprs.ReferencesTable(m.Person.DBTable) || exprs.ReferencesTable("other") {
			t.Fatalf("unexpected Expressions.ReferencesTable")
		}
	})
	suite.RunTransactionTestCase("ExpressionsTests/test_references_column", func(t *testing.T, ttc *ormtest.TransactionTestCase) {
		exprs, _ := makeExpressions(t, ttc, true)
		table := m.Person.DBTable
		if !exprs.ReferencesColumn(table, "first_name") || !exprs.ReferencesColumn(table, "last_name") || exprs.ReferencesColumn(table, "other") {
			t.Fatalf("unexpected Expressions.ReferencesColumn")
		}
	})
	suite.RunTransactionTestCase("ExpressionsTests/test_rename_table_references", func(t *testing.T, ttc *ormtest.TransactionTestCase) {
		exprs, _ := makeExpressions(t, ttc, true)
		table := m.Person.DBTable
		exprs.RenameTableReferences(table, "other")
		if exprs.ReferencesTable(table) || !exprs.ReferencesTable("other") {
			t.Fatalf("expected table renamed")
		}
		ops := ttc.DB().Operations()
		want := ops.QuoteName("other") + "." + ops.QuoteName("first_name")
		if !strings.Contains(exprs.String(), want) {
			t.Fatalf("expected %q in %q", want, exprs.String())
		}
	})
	suite.RunTransactionTestCase("ExpressionsTests/test_rename_table_references_without_alias", func(t *testing.T, ttc *ormtest.TransactionTestCase) {
		exprs, _ := makeExpressions(t, ttc, false)
		table := m.Person.DBTable
		exprs.RenameTableReferences(table, "other")
		if exprs.ReferencesTable(table) || !exprs.ReferencesTable("other") {
			t.Fatalf("expected table renamed")
		}
		ops := ttc.DB().Operations()
		expected := "(UPPER(" + ops.QuoteName("last_name") + ")), " + ops.QuoteName("first_name")
		assertEq(t, expected, exprs.String())
	})
	suite.RunTransactionTestCase("ExpressionsTests/test_rename_column_references", func(t *testing.T, ttc *ormtest.TransactionTestCase) {
		exprs, _ := makeExpressions(t, ttc, true)
		table := m.Person.DBTable
		exprs.RenameColumnReferences(table, "first_name", "other")
		if !exprs.ReferencesColumn(table, "other") || exprs.ReferencesColumn(table, "first_name") {
			t.Fatalf("expected column renamed")
		}
		ops := ttc.DB().Operations()
		want := ops.QuoteName(table) + "." + ops.QuoteName("other")
		if !strings.Contains(exprs.String(), want) {
			t.Fatalf("expected %q in %q", want, exprs.String())
		}
	})
	suite.RunTransactionTestCase("ExpressionsTests/test_str", func(t *testing.T, ttc *ormtest.TransactionTestCase) {
		exprs, _ := makeExpressions(t, ttc, true)
		ops := ttc.DB().Operations()
		tn := ops.QuoteName(m.Person.DBTable)
		expected := tn + "." + ops.QuoteName("first_name") + ", " + tn + "." + ops.QuoteName("last_name") + " DESC, (UPPER(" + tn + "." + ops.QuoteName("last_name") + "))"
		assertEq(t, expected, exprs.String())
	})
}
