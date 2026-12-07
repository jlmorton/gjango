package backend

import (
	"fmt"
	"strings"
)

// Reference defines the DDL reference interface matching Django's
// django.db.backends.ddl_references.Reference.
type Reference interface {
	ReferencesTable(table string) bool
	ReferencesColumn(table, column string) bool
	ReferencesIndex(table, index string) bool
	RenameTableReferences(oldTable, newTable string)
	RenameColumnReferences(table, oldColumn, newColumn string)
	String() string
}

// Table holds a reference to a database table name.
type Table struct {
	TableName string
	QuoteName func(string) string
}

// NewTable constructs a Table reference.
func NewTable(table string, quoteName func(string) string) *Table {
	return &Table{TableName: table, QuoteName: quoteName}
}

func (t *Table) ReferencesTable(table string) bool { return t.TableName == table }
func (t *Table) ReferencesColumn(string, string) bool { return false }
func (t *Table) ReferencesIndex(table, index string) bool {
	return t.ReferencesTable(table) && t.String() == index
}
func (t *Table) RenameTableReferences(oldTable, newTable string) {
	if t.TableName == oldTable {
		t.TableName = newTable
	}
}
func (t *Table) RenameColumnReferences(string, string, string) {}
func (t *Table) String() string {
	if t.QuoteName != nil {
		return t.QuoteName(t.TableName)
	}
	return t.TableName
}
func (t *Table) Repr() string { return fmt.Sprintf("<Table '%s'>", t.String()) }

// TableColumns is a base reference to multiple columns of a table.
type TableColumns struct {
	TableName string
	Cols      []string
}

// NewTableColumns constructs a TableColumns reference.
func NewTableColumns(table string, columns []string) *TableColumns {
	copied := make([]string, len(columns))
	copy(copied, columns)
	return &TableColumns{TableName: table, Cols: copied}
}

func (tc *TableColumns) ReferencesTable(table string) bool { return tc.TableName == table }
func (tc *TableColumns) ReferencesColumn(table, column string) bool {
	if tc.TableName != table {
		return false
	}
	for _, c := range tc.Cols {
		if c == column {
			return true
		}
	}
	return false
}
func (tc *TableColumns) ReferencesIndex(string, string) bool { return false }
func (tc *TableColumns) RenameTableReferences(oldTable, newTable string) {
	if tc.TableName == oldTable {
		tc.TableName = newTable
	}
}
func (tc *TableColumns) RenameColumnReferences(table, oldColumn, newColumn string) {
	if tc.TableName != table {
		return
	}
	for i, c := range tc.Cols {
		if c == oldColumn {
			tc.Cols[i] = newColumn
		}
	}
}

// Columns holds a reference to one or more columns of a table with optional suffixes.
type Columns struct {
	*TableColumns
	QuoteName   func(string) string
	ColSuffixes []string
}

// NewColumns constructs a Columns reference.
func NewColumns(table string, columns []string, quoteName func(string) string, colSuffixes ...string) *Columns {
	return &Columns{
		TableColumns: NewTableColumns(table, columns),
		QuoteName:    quoteName,
		ColSuffixes:  append([]string(nil), colSuffixes...),
	}
}

func (c *Columns) ReferencesIndex(table, index string) bool {
	return c.ReferencesTable(table) && c.String() == index
}

func (c *Columns) String() string {
	parts := make([]string, len(c.Cols))
	for i, col := range c.Cols {
		q := col
		if c.QuoteName != nil {
			q = c.QuoteName(col)
		}
		if i < len(c.ColSuffixes) && c.ColSuffixes[i] != "" {
			q = q + " " + c.ColSuffixes[i]
		}
		parts[i] = q
	}
	return strings.Join(parts, ", ")
}

func (c *Columns) Repr() string { return fmt.Sprintf("<Columns '%s'>", c.String()) }

// IndexName holds a reference to an index name.
type IndexName struct {
	*TableColumns
	Suffix          string
	CreateIndexName func(tableName string, columnNames []string, suffix string) string
}

// NewIndexName constructs an IndexName reference.
func NewIndexName(table string, columns []string, suffix string, createIndexName func(string, []string, string) string) *IndexName {
	return &IndexName{
		TableColumns:    NewTableColumns(table, columns),
		Suffix:          suffix,
		CreateIndexName: createIndexName,
	}
}

func (n *IndexName) ReferencesIndex(table, index string) bool {
	return n.ReferencesTable(table) && n.String() == index
}

func (n *IndexName) String() string {
	return n.CreateIndexName(n.TableName, n.Cols, n.Suffix)
}

func (n *IndexName) Repr() string { return fmt.Sprintf("<IndexName '%s'>", n.String()) }

// IndexColumns holds a reference to index columns with opclasses and optional ASC/DESC suffixes.
type IndexColumns struct {
	*Columns
	OpClasses []string
}

// NewIndexColumns constructs an IndexColumns reference.
func NewIndexColumns(table string, columns []string, quoteName func(string) string, colSuffixes, opClasses []string) *IndexColumns {
	return &IndexColumns{
		Columns:   NewColumns(table, columns, quoteName, colSuffixes...),
		OpClasses: append([]string(nil), opClasses...),
	}
}

func (ic *IndexColumns) String() string {
	parts := make([]string, len(ic.Cols))
	for i, col := range ic.Cols {
		q := col
		if ic.QuoteName != nil {
			q = ic.QuoteName(col)
		}
		if i < len(ic.OpClasses) && ic.OpClasses[i] != "" {
			q = q + " " + ic.OpClasses[i]
		}
		if i < len(ic.ColSuffixes) && ic.ColSuffixes[i] != "" {
			q = q + " " + ic.ColSuffixes[i]
		}
		parts[i] = q
	}
	return strings.Join(parts, ", ")
}

func (ic *IndexColumns) Repr() string { return fmt.Sprintf("<IndexColumns '%s'>", ic.String()) }

// ForeignKeyName holds a reference to a foreign key constraint name across both
// source and target tables/columns.
type ForeignKeyName struct {
	*TableColumns
	ToReference    *TableColumns
	SuffixTemplate string
	CreateFKName   func(tableName string, columnNames []string, suffix string) string
}

// NewForeignKeyName constructs a ForeignKeyName reference.
func NewForeignKeyName(
	fromTable string,
	fromColumns []string,
	toTable string,
	toColumns []string,
	suffixTemplate string,
	createFKName func(string, []string, string) string,
) *ForeignKeyName {
	return &ForeignKeyName{
		TableColumns:   NewTableColumns(fromTable, fromColumns),
		ToReference:    NewTableColumns(toTable, toColumns),
		SuffixTemplate: suffixTemplate,
		CreateFKName:   createFKName,
	}
}

func (fk *ForeignKeyName) ReferencesTable(table string) bool {
	return fk.TableColumns.ReferencesTable(table) || fk.ToReference.ReferencesTable(table)
}

func (fk *ForeignKeyName) ReferencesColumn(table, column string) bool {
	return fk.TableColumns.ReferencesColumn(table, column) || fk.ToReference.ReferencesColumn(table, column)
}

func (fk *ForeignKeyName) ReferencesIndex(table, index string) bool {
	return fk.ReferencesTable(table) && fk.String() == index
}

func (fk *ForeignKeyName) RenameTableReferences(oldTable, newTable string) {
	fk.TableColumns.RenameTableReferences(oldTable, newTable)
	fk.ToReference.RenameTableReferences(oldTable, newTable)
}

func (fk *ForeignKeyName) RenameColumnReferences(table, oldColumn, newColumn string) {
	fk.TableColumns.RenameColumnReferences(table, oldColumn, newColumn)
	fk.ToReference.RenameColumnReferences(table, oldColumn, newColumn)
}

func (fk *ForeignKeyName) String() string {
	toCol := ""
	if len(fk.ToReference.Cols) > 0 {
		toCol = fk.ToReference.Cols[0]
	}
	r := strings.NewReplacer(
		"%(to_table)s", fk.ToReference.TableName,
		"%(to_column)s", toCol,
	)
	suffix := r.Replace(fk.SuffixTemplate)
	return fk.CreateFKName(fk.TableName, fk.Cols, suffix)
}

func (fk *ForeignKeyName) Repr() string { return fmt.Sprintf("<ForeignKeyName '%s'>", fk.String()) }

// Statement is a template + named parts container matching django.db.backends.ddl_references.Statement.
// Template placeholders use Python-style `%(key)s` syntax.
type Statement struct {
	Template string
	Parts    map[string]any
}

// NewStatement constructs a Statement reference.
func NewStatement(template string, parts map[string]any) *Statement {
	copied := make(map[string]any, len(parts))
	for k, v := range parts {
		copied[k] = v
	}
	return &Statement{Template: template, Parts: copied}
}

func (s *Statement) ReferencesTable(table string) bool {
	for _, p := range s.Parts {
		if r, ok := p.(interface{ ReferencesTable(string) bool }); ok && r.ReferencesTable(table) {
			return true
		}
	}
	return false
}

func (s *Statement) ReferencesColumn(table, column string) bool {
	for _, p := range s.Parts {
		if r, ok := p.(interface{ ReferencesColumn(string, string) bool }); ok && r.ReferencesColumn(table, column) {
			return true
		}
	}
	return false
}

func (s *Statement) ReferencesIndex(table, index string) bool {
	for _, p := range s.Parts {
		if r, ok := p.(interface{ ReferencesIndex(string, string) bool }); ok && r.ReferencesIndex(table, index) {
			return true
		}
	}
	return false
}

func (s *Statement) RenameTableReferences(oldTable, newTable string) {
	for _, p := range s.Parts {
		if r, ok := p.(interface{ RenameTableReferences(string, string) }); ok {
			r.RenameTableReferences(oldTable, newTable)
		}
	}
}

func (s *Statement) RenameColumnReferences(table, oldColumn, newColumn string) {
	for _, p := range s.Parts {
		if r, ok := p.(interface{ RenameColumnReferences(string, string, string) }); ok {
			r.RenameColumnReferences(table, oldColumn, newColumn)
		}
	}
}

func (s *Statement) String() string {
	out := s.Template
	for k, v := range s.Parts {
		out = strings.ReplaceAll(out, "%("+k+")s", fmt.Sprint(v))
	}
	return out
}

func (s *Statement) Repr() string { return fmt.Sprintf("<Statement '%s'>", s.String()) }
