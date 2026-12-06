package orm

import (
	"context"
	"fmt"
	"strings"

	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/dberr"
)

// NamedTupleRow represents an immutable row created by CreateNamedTupleClass,
// matching django.db.models.utils.create_namedtuple_class.
type NamedTupleRow struct {
	fields []string
	index  map[string]int
	values []any
}

// Fields returns a copy of the field names in positional order.
func (r *NamedTupleRow) Fields() []string {
	out := make([]string, len(r.fields))
	copy(out, r.fields)
	return out
}

// Get retrieves the value of field name.
func (r *NamedTupleRow) Get(name string) (any, error) {
	idx, ok := r.index[name]
	if !ok {
		return nil, dberr.NewFieldDoesNotExistError("Row", name, "", nil)
	}
	return r.values[idx], nil
}

// At retrieves the value at positional index i.
func (r *NamedTupleRow) At(i int) (any, error) {
	if i < 0 || i >= len(r.values) {
		return nil, fmt.Errorf("tuple index out of range: %d", i)
	}
	return r.values[i], nil
}

// Set rejects attribute mutation to preserve namedtuple immutability.
func (r *NamedTupleRow) Set(name string, _ any) error {
	return dberr.NewFieldError(fmt.Sprintf("attribute %q of 'Row' objects is not writable", name), nil)
}

// CreateNamedTupleClass returns a constructor for immutable NamedTupleRow instances
// with the given field names, matching django.db.models.utils.create_namedtuple_class.
func CreateNamedTupleClass(fields ...string) func(values ...any) (*NamedTupleRow, error) {
	fieldCopy := append([]string(nil), fields...)
	idx := make(map[string]int, len(fieldCopy))
	for i, f := range fieldCopy {
		idx[f] = i
	}
	return func(values ...any) (*NamedTupleRow, error) {
		if len(values) != len(fieldCopy) {
			return nil, fmt.Errorf("Row() takes %d positional arguments but %d were given", len(fieldCopy), len(values))
		}
		valCopy := append([]any(nil), values...)
		return &NamedTupleRow{
			fields: fieldCopy,
			index:  idx,
			values: valCopy,
		}, nil
	}
}

// SQLFlush generates SQL statements to flush all managed tables in reg (optionally filtered by appLabels),
// returning (stdout, stderr, err) matching Django's sqlflush management command.
func SQLFlush(ctx context.Context, db *conn.DB, reg *Registry, appLabels ...string) (string, string, error) {
	if db == nil {
		return "", "", dberr.NewInterfaceError("database connection must not be nil", nil)
	}
	if reg == nil {
		reg = DefaultRegistry
	}
	appSet := make(map[string]struct{}, len(appLabels))
	for _, a := range appLabels {
		appSet[a] = struct{}{}
	}
	var tables []string
	var seqTables []*ModelMeta
	seen := make(map[string]struct{})
	for _, m := range reg.AllModels() {
		if m.Abstract || m.Proxy || !m.Managed || m.DBTable == "" {
			continue
		}
		if len(appSet) > 0 {
			if _, ok := appSet[m.AppLabel]; !ok {
				continue
			}
		}
		if _, dup := seen[m.DBTable]; dup {
			continue
		}
		seen[m.DBTable] = struct{}{}
		tables = append(tables, m.DBTable)
		if m.PK != nil && m.PK.IsAutoField() {
			seqTables = append(seqTables, m)
		}
	}
	if len(tables) == 0 {
		return "", "No tables found.\n", nil
	}
	ops := db.Operations()
	var stmts []string
	if db.Backend().Vendor() == "postgresql" {
		quoted := make([]string, len(tables))
		for i, t := range tables {
			quoted[i] = ops.QuoteName(t)
		}
		stmts = append(stmts, fmt.Sprintf("TRUNCATE %s RESTART IDENTITY CASCADE;", strings.Join(quoted, ", ")))
	} else {
		for _, t := range tables {
			stmts = append(stmts, fmt.Sprintf("DELETE FROM %s;", ops.QuoteName(t)))
		}
		for _, m := range seqTables {
			if sr, ok := ops.(interface {
				SequenceResetSQL(tableName, pkColumn string) string
			}); ok {
				if sql := sr.SequenceResetSQL(m.DBTable, m.PK.Column()); sql != "" {
					stmts = append(stmts, sql)
				}
			}
		}
	}
	return strings.Join(stmts, "\n") + "\n", "", nil
}

// SQLSequenceReset generates SQL statements to reset auto-increment sequences for reg,
// returning (stdout, stderr, err) matching Django's sqlsequencereset management command.
func SQLSequenceReset(_ context.Context, db *conn.DB, reg *Registry, appLabels ...string) (string, string, error) {
	if db == nil {
		return "", "", dberr.NewInterfaceError("database connection must not be nil", nil)
	}
	if reg == nil {
		reg = DefaultRegistry
	}
	appSet := make(map[string]struct{}, len(appLabels))
	for _, a := range appLabels {
		appSet[a] = struct{}{}
	}
	ops := db.Operations()
	var stmts []string
	seen := make(map[string]struct{})
	for _, m := range reg.AllModels() {
		if m.Abstract || m.Proxy || !m.Managed || m.DBTable == "" || m.PK == nil || !m.PK.IsAutoField() {
			continue
		}
		if len(appSet) > 0 {
			if _, ok := appSet[m.AppLabel]; !ok {
				continue
			}
		}
		if _, dup := seen[m.DBTable]; dup {
			continue
		}
		seen[m.DBTable] = struct{}{}
		if sr, ok := ops.(interface {
			SequenceResetSQL(tableName, pkColumn string) string
		}); ok {
			if sql := sr.SequenceResetSQL(m.DBTable, m.PK.Column()); sql != "" {
				stmts = append(stmts, sql)
			}
		}
	}
	if len(stmts) == 0 {
		return "", "No sequences found.\n", nil
	}
	return strings.Join(stmts, "\n") + "\n", "", nil
}
