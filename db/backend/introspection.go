package backend

import (
	"context"
	"sort"

	"github.com/jlmorton/gjango/db/dberr"
)

// IntrospectionExt provides extended Django DatabaseIntrospection operations
// beyond the core Introspection interface.
type IntrospectionExt interface {
	Introspection
	TableList(ctx context.Context) ([]TableInfo, error)
	Relations(ctx context.Context, tableName string) (map[string]ForeignKeyTarget, error)
	PrimaryKeyColumns(ctx context.Context, tableName string) ([]string, error)
	PrimaryKeyColumn(ctx context.Context, tableName string) (string, error)
	SequenceList(ctx context.Context, tableName string) ([]SequenceInfo, error)
	IdentifierConverter(name string) string
}

// BaseIntrospection provides Django 5.2's BaseDatabaseIntrospection defaults.
// Methods that must be implemented by concrete backends return ErrNotSupported
// with Django-compatible messages.
type BaseIntrospection struct{}

// IdentifierConverter normalizes an identifier for comparison (identity by default).
func (BaseIntrospection) IdentifierConverter(name string) string {
	return name
}

// TableList returns NotSupportedError unless overridden.
func (BaseIntrospection) TableList(context.Context) ([]TableInfo, error) {
	return nil, dberr.NewNotSupportedError(
		"subclasses of BaseDatabaseIntrospection may require a get_table_list() method",
		nil,
	)
}

// TableNames returns sorted table names (and optionally views) from TableList.
func (b BaseIntrospection) TableNames(ctx context.Context, includeViews bool) ([]string, error) {
	list, err := b.TableList(ctx)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, ti := range list {
		if includeViews || ti.Type == "t" {
			names = append(names, ti.Name)
		}
	}
	sort.Strings(names)
	return names, nil
}

// TableDescription returns NotSupportedError unless overridden.
func (BaseIntrospection) TableDescription(context.Context, string) ([]ColumnInfo, error) {
	return nil, dberr.NewNotSupportedError(
		"subclasses of BaseDatabaseIntrospection may require a get_table_description() method.",
		nil,
	)
}

// SequenceList returns NotSupportedError unless overridden.
func (BaseIntrospection) SequenceList(context.Context, string) ([]SequenceInfo, error) {
	return nil, dberr.NewNotSupportedError(
		"subclasses of BaseDatabaseIntrospection may require a get_sequences() method",
		nil,
	)
}

// Relations returns NotSupportedError unless overridden.
func (BaseIntrospection) Relations(context.Context, string) (map[string]ForeignKeyTarget, error) {
	return nil, dberr.NewNotSupportedError(
		"subclasses of BaseDatabaseIntrospection may require a get_relations() method.",
		nil,
	)
}

// Constraints returns NotSupportedError unless overridden.
func (BaseIntrospection) Constraints(context.Context, string) (map[string]ConstraintInfo, error) {
	return nil, dberr.NewNotSupportedError(
		"subclasses of BaseDatabaseIntrospection may require a get_constraints() method",
		nil,
	)
}

// Indexes returns NotSupportedError unless overridden.
func (BaseIntrospection) Indexes(context.Context, string) (map[string]IndexInfo, error) {
	return nil, dberr.NewNotSupportedError(
		"subclasses of BaseDatabaseIntrospection may require a get_constraints() method",
		nil,
	)
}

// PrimaryKeyColumns returns primary key column names from Constraints, or nil if none.
func (b BaseIntrospection) PrimaryKeyColumns(ctx context.Context, tableName string) ([]string, error) {
	cons, err := b.Constraints(ctx, tableName)
	if err != nil {
		return nil, err
	}
	for _, c := range cons {
		if c.PrimaryKey {
			return c.Columns, nil
		}
	}
	return nil, nil
}

// PrimaryKeyColumn returns the first primary key column name, or "".
func (b BaseIntrospection) PrimaryKeyColumn(ctx context.Context, tableName string) (string, error) {
	cols, err := b.PrimaryKeyColumns(ctx, tableName)
	if err != nil {
		return "", err
	}
	if len(cols) > 0 {
		return cols[0], nil
	}
	return "", nil
}

// GetTableList calls TableList if intro implements IntrospectionExt, otherwise falls back to TableNames.
func GetTableList(ctx context.Context, intro Introspection) ([]TableInfo, error) {
	if ext, ok := intro.(interface {
		TableList(context.Context) ([]TableInfo, error)
	}); ok {
		return ext.TableList(ctx)
	}
	names, err := intro.TableNames(ctx, true)
	if err != nil {
		return nil, err
	}
	tables, err := intro.TableNames(ctx, false)
	if err != nil {
		return nil, err
	}
	tableSet := make(map[string]bool, len(tables))
	for _, t := range tables {
		tableSet[t] = true
	}
	out := make([]TableInfo, 0, len(names))
	for _, n := range names {
		typ := "v"
		if tableSet[n] {
			typ = "t"
		}
		out = append(out, TableInfo{Name: n, Type: typ})
	}
	return out, nil
}

// GetRelations returns foreign key column -> target mappings for tableName.
func GetRelations(ctx context.Context, intro Introspection, tableName string) (map[string]ForeignKeyTarget, error) {
	if ext, ok := intro.(interface {
		Relations(context.Context, string) (map[string]ForeignKeyTarget, error)
	}); ok {
		return ext.Relations(ctx, tableName)
	}
	cons, err := intro.Constraints(ctx, tableName)
	if err != nil {
		return nil, err
	}
	out := make(map[string]ForeignKeyTarget)
	for _, c := range cons {
		if c.ForeignKey != nil && len(c.Columns) > 0 {
			out[c.Columns[0]] = *c.ForeignKey
		}
	}
	return out, nil
}

// GetPrimaryKeyColumns returns ordered primary key column names for tableName.
func GetPrimaryKeyColumns(ctx context.Context, intro Introspection, tableName string) ([]string, error) {
	if ext, ok := intro.(interface {
		PrimaryKeyColumns(context.Context, string) ([]string, error)
	}); ok {
		return ext.PrimaryKeyColumns(ctx, tableName)
	}
	cons, err := intro.Constraints(ctx, tableName)
	if err != nil {
		return nil, err
	}
	for _, c := range cons {
		if c.PrimaryKey {
			return c.Columns, nil
		}
	}
	return nil, nil
}

// GetPrimaryKeyColumn returns the first primary key column name for tableName, or "".
func GetPrimaryKeyColumn(ctx context.Context, intro Introspection, tableName string) (string, error) {
	if ext, ok := intro.(interface {
		PrimaryKeyColumn(context.Context, string) (string, error)
	}); ok {
		return ext.PrimaryKeyColumn(ctx, tableName)
	}
	cols, err := GetPrimaryKeyColumns(ctx, intro, tableName)
	if err != nil {
		return "", err
	}
	if len(cols) > 0 {
		return cols[0], nil
	}
	return "", nil
}

// GetSequences returns sequence metadata for tableName if supported.
func GetSequences(ctx context.Context, intro Introspection, tableName string) ([]SequenceInfo, error) {
	if ext, ok := intro.(interface {
		SequenceList(context.Context, string) ([]SequenceInfo, error)
	}); ok {
		return ext.SequenceList(ctx, tableName)
	}
	if ext, ok := intro.(interface {
		Sequences(context.Context, string) (map[string]string, error)
	}); ok {
		m, err := ext.Sequences(ctx, tableName)
		if err != nil {
			return nil, err
		}
		out := make([]SequenceInfo, 0, len(m))
		for col, seq := range m {
			out = append(out, SequenceInfo{Name: seq, Table: tableName, Column: col})
		}
		sort.Slice(out, func(i, j int) bool { return out[i].Column < out[j].Column })
		return out, nil
	}
	return nil, nil
}

// IdentifierConverter applies backend identifier normalization if supported.
func IdentifierConverter(intro Introspection, name string) string {
	if ext, ok := intro.(interface {
		IdentifierConverter(string) string
	}); ok {
		return ext.IdentifierConverter(name)
	}
	return name
}
