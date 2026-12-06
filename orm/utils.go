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

// ResolveDefaultAutoField resolves a Django DEFAULT_AUTO_FIELD / AppConfig.default_auto_field
// dotted path into a Field constructor, matching Django's AutoField resolution and error messages.
func ResolveDefaultAutoField(
	appConfigName string,
	appDefault *string,
	settingDefault *string,
	customFields map[string]func(string) Field,
) (func(string) Field, error) {
	var source string
	var dotted string
	if appDefault != nil {
		source = appConfigName + ".default_auto_field"
		dotted = *appDefault
	} else if settingDefault != nil {
		source = "DEFAULT_AUTO_FIELD"
		dotted = *settingDefault
	} else {
		dotted = "django.db.models.AutoField"
		source = "DEFAULT_AUTO_FIELD"
	}

	if strings.TrimSpace(dotted) == "" {
		return nil, dberr.NewImproperlyConfiguredError(fmt.Sprintf("%s must not be empty.", source), nil)
	}

	builtin := map[string]func(string) Field{
		"django.db.models.AutoField":      func(name string) Field { return NewAutoField(name, WithPrimaryKey(), WithAutoCreated(), WithBlank(), WithUnique()) },
		"django.db.models.BigAutoField":   func(name string) Field { return NewBigAutoField(name, WithPrimaryKey(), WithAutoCreated(), WithBlank(), WithUnique()) },
		"django.db.models.SmallAutoField": func(name string) Field { return NewSmallAutoField(name, WithPrimaryKey(), WithAutoCreated(), WithBlank(), WithUnique()) },
		"django.db.models.TextField":      func(name string) Field { return NewTextField(name) },
		"django.db.models.CharField":      func(name string) Field { return NewCharField(name) },
		"django.db.models.IntegerField":   func(name string) Field { return NewIntegerField(name) },
	}
	var factory func(string) Field
	if fn, ok := customFields[dotted]; ok {
		factory = fn
	} else if fn, ok := builtin[dotted]; ok {
		factory = fn
	}
	if factory == nil {
		var msg string
		if appDefault != nil {
			msg = fmt.Sprintf("%s refers to the module '%s' that could not be imported.", source, dotted)
		} else {
			msg = fmt.Sprintf("DEFAULT_AUTO_FIELD refers to the module '%s' that could not be imported.", dotted)
		}
		return nil, dberr.NewImproperlyConfiguredError(msg, nil)
	}
	probe := factory("id")
	if probe == nil || !probe.IsAutoField() {
		return nil, dberr.NewFieldError(
			fmt.Sprintf("Primary key '%s' referred by %s must subclass AutoField.", dotted, source),
			nil,
		)
	}
	return factory, nil
}
