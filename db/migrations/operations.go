package migrations

import (
	"context"
	"database/sql"
	"fmt"
	"reflect"
	"slices"
	"strings"

	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/dberr"
)

// ReduceResult describes the outcome of Operation.Reduce(other, appLabel).
type ReduceResult struct {
	// Reduced is true if this operation and `other` were combined into Ops (which may be empty).
	Reduced bool
	// Ops holds the replacement operations when Reduced is true.
	Ops []Operation
	// CanSkip is true if `other` does not block optimizing past it (Django's `return True`).
	CanSkip bool
}

// Operation is the interface implemented by all schema and data migration operations.
type Operation interface {
	Deconstruct() (name string, args []any, kwargs map[string]any)
	StateForwards(appLabel string, state *ProjectState) error
	DatabaseForwards(ctx context.Context, appLabel string, schemaEditor backend.SchemaEditor, fromState, toState *ProjectState) error
	DatabaseBackwards(ctx context.Context, appLabel string, schemaEditor backend.SchemaEditor, fromState, toState *ProjectState) error
	Describe() string
	MigrationNameFragment() string
	ReferencesModel(name, appLabel string) bool
	ReferencesField(modelName, name, appLabel string) bool
	Reduce(operation Operation, appLabel string) ReduceResult
	Reversible() bool
	Atomic() *bool
	Elidable() bool
}

// MigrationSchemaEditor wraps a backend.SchemaEditor together with *conn.DB and context.Context
// so migration operations and RunGo callbacks have full access to DDL helpers, backend features,
// and raw SQL execution while still satisfying backend.SchemaEditor.
type MigrationSchemaEditor struct {
	editor          backend.SchemaEditor
	db              *conn.DB
	ctx             context.Context
	atomicMigration bool
	routers         []DatabaseRouter
	deferredSQL     []func(context.Context) error
	CollectSQL      bool
	CollectedSQL    []string
}

var _ backend.SchemaEditor = (*MigrationSchemaEditor)(nil)

// NewMigrationSchemaEditor constructs a MigrationSchemaEditor wrapping db.SchemaEditor().
func NewMigrationSchemaEditor(ctx context.Context, db *conn.DB, atomicMigration bool) *MigrationSchemaEditor {
	var ed backend.SchemaEditor
	if db != nil {
		ed = db.SchemaEditor()
	}
	return &MigrationSchemaEditor{
		editor:          ed,
		db:              db,
		ctx:             ctx,
		atomicMigration: atomicMigration,
	}
}

type collectSQLExecutor struct {
	collected *[]string
	queryDB   *conn.DB
}

type collectSQLResult struct{}

func (collectSQLResult) LastInsertId() (int64, error) { return 0, nil }
func (collectSQLResult) RowsAffected() (int64, error) { return 0, nil }

func (c *collectSQLExecutor) ExecContext(_ context.Context, query string, _ ...any) (sql.Result, error) {
	stmt := strings.TrimSpace(query)
	if stmt != "" && !strings.HasSuffix(stmt, ";") {
		stmt += ";"
	}
	if stmt != "" {
		*c.collected = append(*c.collected, stmt)
	}
	return collectSQLResult{}, nil
}

func (c *collectSQLExecutor) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	if c.queryDB == nil {
		return nil, dberr.NewInterfaceError("collectSQLExecutor has nil queryDB", nil)
	}
	return c.queryDB.QueryContext(ctx, query, args...)
}

func (c *collectSQLExecutor) QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row {
	if c.queryDB == nil {
		return nil
	}
	return c.queryDB.QueryRowContext(ctx, query, args...)
}

// NewCollectSQLSchemaEditor constructs a MigrationSchemaEditor that collects DDL/SQL
// statements into CollectedSQL without modifying the database.
func NewCollectSQLSchemaEditor(ctx context.Context, db *conn.DB, atomicMigration bool) *MigrationSchemaEditor {
	me := &MigrationSchemaEditor{
		db:              db,
		ctx:             ctx,
		atomicMigration: atomicMigration,
		CollectSQL:      true,
	}
	if db != nil && db.Backend() != nil {
		exec := &collectSQLExecutor{collected: &me.CollectedSQL, queryDB: db}
		me.editor = db.Backend().SchemaEditor(exec)
	}
	return me
}

func (m *MigrationSchemaEditor) DB() *conn.DB { return m.db }
func (m *MigrationSchemaEditor) Backend() backend.Backend {
	if m.db == nil {
		return nil
	}
	return m.db.Backend()
}
func (m *MigrationSchemaEditor) Operations() backend.Operations {
	if m.db == nil {
		return nil
	}
	return m.db.Operations()
}
func (m *MigrationSchemaEditor) Features() backend.Features {
	if m.db == nil {
		return nil
	}
	return m.db.Features()
}
func (m *MigrationSchemaEditor) Context() context.Context {
	if m.ctx == nil {
		return context.Background()
	}
	return m.ctx
}
func (m *MigrationSchemaEditor) Unwrap() backend.SchemaEditor { return m.editor }

func (m *MigrationSchemaEditor) CreateTable(ctx context.Context, table backend.TableSpec) error {
	return m.editor.CreateTable(ctx, table)
}
func (m *MigrationSchemaEditor) DropTable(ctx context.Context, tableName string, cascade bool) error {
	return m.editor.DropTable(ctx, tableName, cascade)
}
func (m *MigrationSchemaEditor) RenameTable(ctx context.Context, oldName, newName string) error {
	return m.editor.RenameTable(ctx, oldName, newName)
}
func (m *MigrationSchemaEditor) AddColumn(ctx context.Context, tableName string, col backend.ColumnSpec) error {
	return m.editor.AddColumn(ctx, tableName, col)
}
func (m *MigrationSchemaEditor) DropColumn(ctx context.Context, tableName, colName string) error {
	err := m.editor.DropColumn(ctx, tableName, colName)
	if err != nil && m.CollectSQL && m.db != nil && m.db.Operations() != nil {
		q := m.db.Operations().QuoteName
		return m.Execute(ctx, fmt.Sprintf("ALTER TABLE %s DROP COLUMN %s", q(tableName), q(colName)))
	}
	return err
}
func (m *MigrationSchemaEditor) AlterColumn(ctx context.Context, tableName string, oldCol, newCol backend.ColumnSpec) error {
	err := m.editor.AlterColumn(ctx, tableName, oldCol, newCol)
	if err != nil && m.CollectSQL && m.db != nil && m.db.Operations() != nil {
		q := m.db.Operations().QuoteName
		return m.Execute(ctx, fmt.Sprintf("-- Alter column %s on %s", q(newCol.Name), q(tableName)))
	}
	return err
}
func (m *MigrationSchemaEditor) CreateIndex(ctx context.Context, tableName string, idx backend.IndexSpec) error {
	return m.editor.CreateIndex(ctx, tableName, idx)
}
func (m *MigrationSchemaEditor) DropIndex(ctx context.Context, tableName, indexName string) error {
	return m.editor.DropIndex(ctx, tableName, indexName)
}
func (m *MigrationSchemaEditor) AddConstraint(ctx context.Context, tableName string, c backend.ConstraintSpec) error {
	err := m.editor.AddConstraint(ctx, tableName, c)
	if err != nil && m.CollectSQL && m.db != nil && m.db.Operations() != nil {
		q := m.db.Operations().QuoteName
		if c.Type == backend.ConstraintUnique && len(c.Columns) > 0 {
			cols := make([]string, len(c.Columns))
			for i, f := range c.Columns {
				cols[i] = q(f)
			}
			return m.Execute(ctx, fmt.Sprintf("CREATE UNIQUE INDEX %s ON %s (%s)", q(c.Name), q(tableName), strings.Join(cols, ", ")))
		}
		return m.Execute(ctx, fmt.Sprintf("ALTER TABLE %s ADD CONSTRAINT %s ...", q(tableName), q(c.Name)))
	}
	return err
}
func (m *MigrationSchemaEditor) DropConstraint(ctx context.Context, tableName, constraintName string) error {
	err := m.editor.DropConstraint(ctx, tableName, constraintName)
	if err != nil && m.CollectSQL && m.db != nil && m.db.Operations() != nil {
		q := m.db.Operations().QuoteName
		return m.Execute(ctx, fmt.Sprintf("DROP INDEX %s", q(constraintName)))
	}
	return err
}
func (m *MigrationSchemaEditor) QuoteValue(val any) (string, error) {
	return m.editor.QuoteValue(val)
}

// Execute executes raw SQL against the underlying conn.DB (or appends to CollectedSQL when CollectSQL is true).
func (m *MigrationSchemaEditor) Execute(ctx context.Context, query string, args ...any) error {
	if m.CollectSQL {
		stmt := strings.TrimSpace(query)
		if stmt != "" && !strings.HasSuffix(stmt, ";") {
			stmt += ";"
		}
		if stmt != "" {
			m.CollectedSQL = append(m.CollectedSQL, stmt)
		}
		return nil
	}
	if m.db == nil {
		return dberr.NewInterfaceError("MigrationSchemaEditor has nil *conn.DB", nil)
	}
	_, err := m.db.ExecContext(ctx, query, args...)
	return err
}

func asMigrationEditor(se backend.SchemaEditor) *MigrationSchemaEditor {
	if me, ok := se.(*MigrationSchemaEditor); ok {
		return me
	}
	return nil
}

func backendFromEditor(se backend.SchemaEditor) backend.Backend {
	if me := asMigrationEditor(se); me != nil {
		return me.Backend()
	}
	return nil
}

func shouldMigrateModel(ms *ModelState) bool {
	if ms == nil {
		return false
	}
	return ms.Options.IsManaged() && !ms.Options.Abstract && !ms.Options.Proxy && ms.Options.Swapped == ""
}

func reduceElidable(self, other Operation) (ReduceResult, bool) {
	if self.Elidable() {
		return ReduceResult{Reduced: true, Ops: []Operation{other}}, true
	}
	if other.Elidable() {
		return ReduceResult{Reduced: true, Ops: []Operation{self}}, true
	}
	return ReduceResult{}, false
}

// OperationCategory classifies schema operations matching Django 5.2 OperationCategory.
type OperationCategory string

const (
	CategoryAddition   OperationCategory = "+"
	CategoryRemoval    OperationCategory = "-"
	CategoryAlteration OperationCategory = "~"
	CategoryMixed      OperationCategory = "?"
)

// Category returns the Django OperationCategory symbol for op.
func Category(op Operation) OperationCategory {
	if c, ok := op.(interface{ Category() OperationCategory }); ok {
		return c.Category()
	}
	switch op.(type) {
	case *CreateModel, *AddField, *AddIndex, *AddConstraint:
		return CategoryAddition
	case *DeleteModel, *RemoveField, *RemoveIndex, *RemoveConstraint:
		return CategoryRemoval
	case *RenameModel, *AlterModelTable, *AlterModelTableComment, *AlterModelOptions,
		*AlterUniqueTogether, *AlterIndexTogether, *AlterOrderWithRespectTo, *AlterModelManagers,
		*AlterField, *RenameField, *RenameIndex, *AlterConstraint:
		return CategoryAlteration
	default:
		return CategoryMixed
	}
}

// FormattedDescription returns "<category> <describe>" matching Django Operation.formatted_description().
func FormattedDescription(op Operation) string {
	if op == nil {
		return "? Operation: ((), {})"
	}
	return fmt.Sprintf("%s %s", Category(op), op.Describe())
}

// NewCreateModel validates CreateModel fields, bases, and managers against duplicates.
func NewCreateModel(appLabel, name string, fields []FieldState, opts ModelOptions, bases []string, managers []string) (*CreateModel, error) {
	seenFields := make(map[string]struct{}, len(fields))
	for _, f := range fields {
		k := strings.ToLower(f.Name)
		if _, dup := seenFields[k]; dup {
			return nil, dberr.NewValidationError(fmt.Sprintf("Found duplicate value %s in CreateModel fields argument.", f.Name), "invalid", nil)
		}
		seenFields[k] = struct{}{}
	}
	seenBases := make(map[string]struct{}, len(bases))
	for _, base := range bases {
		norm := strings.ToLower(base)
		if !strings.Contains(norm, ".") && appLabel != "" && norm != "models.model" {
			norm = strings.ToLower(appLabel) + "." + norm
		}
		if _, dup := seenBases[norm]; dup {
			return nil, dberr.NewValidationError(fmt.Sprintf("Found duplicate value %s in CreateModel bases argument.", norm), "invalid", nil)
		}
		seenBases[norm] = struct{}{}
	}
	seenMgrs := make(map[string]struct{}, len(managers))
	for _, m := range managers {
		if _, dup := seenMgrs[m]; dup {
			return nil, dberr.NewValidationError(fmt.Sprintf("Found duplicate value %s in CreateModel managers argument.", m), "invalid", nil)
		}
		seenMgrs[m] = struct{}{}
	}
	return &CreateModel{
		Name:     name,
		Fields:   fields,
		Options:  opts,
		Bases:    bases,
		Managers: managers,
	}, nil
}

// NewAddIndex validates that idx has an explicit name before constructing AddIndex.
func NewAddIndex(modelName string, idx IndexState) (*AddIndex, error) {
	if idx.Name == "" {
		return nil, dberr.NewValidationError(fmt.Sprintf("Indexes passed to AddIndex operations require a name argument. <Index: fields=%v> doesn't have one.", idx.Fields), "invalid", nil)
	}
	return &AddIndex{ModelName: modelName, Index: idx}, nil
}

// NewRenameIndex validates mutually exclusive old_name and old_fields arguments.
func NewRenameIndex(modelName, newName, oldName string, oldFields ...string) (*RenameIndex, error) {
	if oldName != "" && len(oldFields) > 0 {
		return nil, dberr.NewValidationError("RenameIndex.old_name and old_fields are mutually exclusive.", "invalid", nil)
	}
	if oldName == "" && len(oldFields) == 0 {
		return nil, dberr.NewValidationError("RenameIndex requires one of old_name and old_fields arguments to be set.", "invalid", nil)
	}
	return &RenameIndex{
		ModelName: modelName,
		NewName:   newName,
		OldName:   oldName,
		OldFields: oldFields,
	}, nil
}

// --- Model Operations ---

// CreateModel creates a model's database table and registers it in ProjectState.
type CreateModel struct {
	Name       string
	Fields     []FieldState
	Options    ModelOptions
	Bases      []string
	Managers   []string
	IsElidable bool
}

func (op *CreateModel) Deconstruct() (string, []any, map[string]any) {
	kwargs := map[string]any{
		"name":   op.Name,
		"fields": op.Fields,
	}
	if !reflect.DeepEqual(op.Options, ModelOptions{}) {
		kwargs["options"] = op.Options
	}
	if len(op.Bases) > 0 {
		kwargs["bases"] = op.Bases
	}
	if len(op.Managers) > 0 {
		kwargs["managers"] = op.Managers
	}
	return "CreateModel", nil, kwargs
}

func (op *CreateModel) Reversible() bool { return true }
func (op *CreateModel) Atomic() *bool    { return Bool(false) }
func (op *CreateModel) Elidable() bool   { return op.IsElidable }
func (op *CreateModel) Describe() string {
	if op.Options.Proxy {
		return "Create proxy model " + op.Name
	}
	return "Create model " + op.Name
}
func (op *CreateModel) MigrationNameFragment() string {
	return strings.ToLower(op.Name)
}

func (op *CreateModel) ReferencesModel(name, appLabel string) bool {
	nameLower := strings.ToLower(name)
	if nameLower == strings.ToLower(op.Name) {
		return true
	}
	targetKey := NewModelKey(appLabel, nameLower)
	for _, b := range op.Bases {
		if b != "" && b != "models.Model" && parseModelRef(appLabel, b) == targetKey {
			return true
		}
	}
	for _, f := range op.Fields {
		if f.Relation == nil {
			continue
		}
		if tk, ok := f.ResolvedTargetKey(appLabel, op.Name); ok && tk == targetKey {
			return true
		}
		if f.Relation.Through != "" && parseModelRef(appLabel, f.Relation.Through) == targetKey {
			return true
		}
	}
	return false
}

func (op *CreateModel) ReferencesField(modelName, name, appLabel string) bool {
	if strings.EqualFold(modelName, op.Name) {
		for _, f := range op.Fields {
			if f.Name == name {
				return true
			}
		}
	}
	return op.ReferencesModel(modelName, appLabel)
}

func (op *CreateModel) StateForwards(appLabel string, state *ProjectState) error {
	bases := op.Bases
	if len(bases) == 0 {
		bases = []string{"models.Model"}
	}
	ms := NewModelState(appLabel, op.Name, op.Fields, op.Options, bases...)
	ms.Managers = append([]string(nil), op.Managers...)
	state.AddModel(ms)
	return nil
}

func (op *CreateModel) DatabaseForwards(ctx context.Context, appLabel string, schemaEditor backend.SchemaEditor, fromState, toState *ProjectState) error {
	ms, ok := toState.GetModel(appLabel, op.Name)
	if !ok || !allowMigrateModelOp(schemaEditor, appLabel, ms) {
		return nil
	}
	b := backendFromEditor(schemaEditor)
	spec, err := ms.ToTableSpec(toState, b)
	if err != nil {
		return err
	}
	if err := schemaEditor.CreateTable(ctx, spec); err != nil {
		return err
	}
	m2mSpecs, err := ms.ImplicitM2MTableSpecs(toState, b)
	if err != nil {
		return err
	}
	for _, m2mSpec := range m2mSpecs {
		if err := schemaEditor.CreateTable(ctx, m2mSpec); err != nil {
			return err
		}
	}
	return nil
}

func (op *CreateModel) DatabaseBackwards(ctx context.Context, appLabel string, schemaEditor backend.SchemaEditor, fromState, toState *ProjectState) error {
	ms, ok := fromState.GetModel(appLabel, op.Name)
	if !ok || !allowMigrateModelOp(schemaEditor, appLabel, ms) {
		return nil
	}
	b := backendFromEditor(schemaEditor)
	m2mSpecs, err := ms.ImplicitM2MTableSpecs(fromState, b)
	if err != nil {
		return err
	}
	for i := len(m2mSpecs) - 1; i >= 0; i-- {
		if err := schemaEditor.DropTable(ctx, m2mSpecs[i].Name, false); err != nil {
			return err
		}
	}
	return schemaEditor.DropTable(ctx, ms.EffectiveDBTable(), false)
}

func (op *CreateModel) Reduce(other Operation, appLabel string) ReduceResult {
	if res, ok := reduceElidable(op, other); ok {
		return res
	}
	nameLower := strings.ToLower(op.Name)
	switch o := other.(type) {
	case *DeleteModel:
		if nameLower == strings.ToLower(o.Name) && !op.Options.Proxy {
			return ReduceResult{Reduced: true, Ops: nil}
		}
	case *RenameModel:
		if nameLower == strings.ToLower(o.OldName) {
			return ReduceResult{Reduced: true, Ops: []Operation{&CreateModel{
				Name:     o.NewName,
				Fields:   cloneFields(op.Fields),
				Options:  op.Options.Clone(),
				Bases:    append([]string(nil), op.Bases...),
				Managers: append([]string(nil), op.Managers...),
			}}}
		}
	case *AlterModelOptions:
		if nameLower == strings.ToLower(o.Name) {
			opts := op.Options.Clone()
			applyAlterModelOptions(&opts, o.Options)
			return ReduceResult{Reduced: true, Ops: []Operation{&CreateModel{
				Name:     op.Name,
				Fields:   cloneFields(op.Fields),
				Options:  opts,
				Bases:    append([]string(nil), op.Bases...),
				Managers: append([]string(nil), op.Managers...),
			}}}
		}
	case *AlterModelManagers:
		if nameLower == strings.ToLower(o.Name) {
			return ReduceResult{Reduced: true, Ops: []Operation{&CreateModel{
				Name:     op.Name,
				Fields:   cloneFields(op.Fields),
				Options:  op.Options.Clone(),
				Bases:    append([]string(nil), op.Bases...),
				Managers: append([]string(nil), o.Managers...),
			}}}
		}
	case *AlterModelTable:
		if nameLower == strings.ToLower(o.Name) {
			opts := op.Options.Clone()
			opts.DBTable = o.Table
			return ReduceResult{Reduced: true, Ops: []Operation{&CreateModel{
				Name:     op.Name,
				Fields:   cloneFields(op.Fields),
				Options:  opts,
				Bases:    append([]string(nil), op.Bases...),
				Managers: append([]string(nil), op.Managers...),
			}}}
		}
	case *AlterModelTableComment:
		if nameLower == strings.ToLower(o.Name) {
			opts := op.Options.Clone()
			opts.DBTableComment = o.TableComment
			return ReduceResult{Reduced: true, Ops: []Operation{&CreateModel{
				Name:     op.Name,
				Fields:   cloneFields(op.Fields),
				Options:  opts,
				Bases:    append([]string(nil), op.Bases...),
				Managers: append([]string(nil), op.Managers...),
			}}}
		}
	case *AlterUniqueTogether:
		if nameLower == strings.ToLower(o.Name) {
			opts := op.Options.Clone()
			opts.UniqueTogether = cloneStringSlices(o.UniqueTogether)
			return ReduceResult{Reduced: true, Ops: []Operation{&CreateModel{
				Name:     op.Name,
				Fields:   cloneFields(op.Fields),
				Options:  opts,
				Bases:    append([]string(nil), op.Bases...),
				Managers: append([]string(nil), op.Managers...),
			}}}
		}
	case *AlterIndexTogether:
		if nameLower == strings.ToLower(o.Name) {
			opts := op.Options.Clone()
			opts.IndexTogether = cloneStringSlices(o.IndexTogether)
			return ReduceResult{Reduced: true, Ops: []Operation{&CreateModel{
				Name:     op.Name,
				Fields:   cloneFields(op.Fields),
				Options:  opts,
				Bases:    append([]string(nil), op.Bases...),
				Managers: append([]string(nil), op.Managers...),
			}}}
		}
	case *AlterOrderWithRespectTo:
		if nameLower == strings.ToLower(o.Name) {
			opts := op.Options.Clone()
			opts.OrderWithRespectTo = o.OrderWithRespectTo
			return ReduceResult{Reduced: true, Ops: []Operation{&CreateModel{
				Name:     op.Name,
				Fields:   cloneFields(op.Fields),
				Options:  opts,
				Bases:    append([]string(nil), op.Bases...),
				Managers: append([]string(nil), op.Managers...),
			}}}
		}
	case *AddField:
		if nameLower == strings.ToLower(o.ModelName) {
			f := o.Field.Clone()
			if f.Name == "" {
				f.Name = o.Name
			}
			fields := append(cloneFields(op.Fields), f)
			return ReduceResult{Reduced: true, Ops: []Operation{&CreateModel{
				Name:     op.Name,
				Fields:   fields,
				Options:  op.Options.Clone(),
				Bases:    append([]string(nil), op.Bases...),
				Managers: append([]string(nil), op.Managers...),
			}}}
		}
	case *AlterField:
		if nameLower == strings.ToLower(o.ModelName) {
			fields := cloneFields(op.Fields)
			for i := range fields {
				if fields[i].Name == o.Name {
					nf := o.Field.Clone()
					if nf.Name == "" {
						nf.Name = o.Name
					}
					fields[i] = nf
				}
			}
			return ReduceResult{Reduced: true, Ops: []Operation{&CreateModel{
				Name:     op.Name,
				Fields:   fields,
				Options:  op.Options.Clone(),
				Bases:    append([]string(nil), op.Bases...),
				Managers: append([]string(nil), op.Managers...),
			}}}
		}
	case *RemoveField:
		if nameLower == strings.ToLower(o.ModelName) {
			fields := make([]FieldState, 0, len(op.Fields))
			for _, f := range op.Fields {
				if !strings.EqualFold(f.Name, o.Name) {
					fields = append(fields, f.Clone())
				}
			}
			opts := op.Options.Clone()
			opts.UniqueTogether = filterTogetherField(opts.UniqueTogether, o.Name)
			opts.IndexTogether = filterTogetherField(opts.IndexTogether, o.Name)
			if strings.EqualFold(opts.OrderWithRespectTo, o.Name) {
				opts.OrderWithRespectTo = ""
			}
			return ReduceResult{Reduced: true, Ops: []Operation{&CreateModel{
				Name:     op.Name,
				Fields:   fields,
				Options:  opts,
				Bases:    append([]string(nil), op.Bases...),
				Managers: append([]string(nil), op.Managers...),
			}}}
		}
	case *RenameField:
		if nameLower == strings.ToLower(o.ModelName) {
			fields := cloneFields(op.Fields)
			for i := range fields {
				if fields[i].Name == o.OldName {
					oldAtt := fields[i].EffectiveAttname()
					oldCol := fields[i].EffectiveColumn()
					fields[i].Name = o.NewName
					if fields[i].Attname == "" || fields[i].Attname == oldAtt {
						if fields[i].Type == "ForeignKey" || fields[i].Type == "OneToOneField" {
							fields[i].Attname = o.NewName + "_id"
						} else {
							fields[i].Attname = o.NewName
						}
					}
					if fields[i].Column == "" || fields[i].Column == oldCol {
						fields[i].Column = fields[i].Attname
					}
					fields[i].ORMField = nil
				}
			}
			opts := op.Options.Clone()
			opts.UniqueTogether = renameTogetherField(opts.UniqueTogether, o.OldName, o.NewName)
			opts.IndexTogether = renameTogetherField(opts.IndexTogether, o.OldName, o.NewName)
			if opts.OrderWithRespectTo == o.OldName {
				opts.OrderWithRespectTo = o.NewName
			}
			return ReduceResult{Reduced: true, Ops: []Operation{&CreateModel{
				Name:     op.Name,
				Fields:   fields,
				Options:  opts,
				Bases:    append([]string(nil), op.Bases...),
				Managers: append([]string(nil), op.Managers...),
			}}}
		}
	case *AddIndex:
		if nameLower == strings.ToLower(o.ModelName) {
			opts := op.Options.Clone()
			opts.Indexes = append(opts.Indexes, o.Index.Clone())
			return ReduceResult{Reduced: true, Ops: []Operation{&CreateModel{
				Name:     op.Name,
				Fields:   cloneFields(op.Fields),
				Options:  opts,
				Bases:    append([]string(nil), op.Bases...),
				Managers: append([]string(nil), op.Managers...),
			}}}
		}
	case *RemoveIndex:
		if nameLower == strings.ToLower(o.ModelName) {
			opts := op.Options.Clone()
			kept := make([]IndexState, 0, len(opts.Indexes))
			for _, idx := range opts.Indexes {
				if idx.Name != o.Name {
					kept = append(kept, idx)
				}
			}
			opts.Indexes = kept
			return ReduceResult{Reduced: true, Ops: []Operation{&CreateModel{
				Name:     op.Name,
				Fields:   cloneFields(op.Fields),
				Options:  opts,
				Bases:    append([]string(nil), op.Bases...),
				Managers: append([]string(nil), op.Managers...),
			}}}
		}
	case *RenameIndex:
		if nameLower == strings.ToLower(o.ModelName) && len(o.OldFields) > 0 {
			opts := op.Options.Clone()
			opts.Indexes = append(opts.Indexes, IndexState{
				Name:   o.NewName,
				Fields: append([]string(nil), o.OldFields...),
			})
			targetKey := togetherKey(o.OldFields)
			keptIT := make([][]string, 0, len(opts.IndexTogether))
			for _, it := range opts.IndexTogether {
				if togetherKey(it) != targetKey {
					keptIT = append(keptIT, it)
				}
			}
			opts.IndexTogether = keptIT
			return ReduceResult{Reduced: true, Ops: []Operation{&CreateModel{
				Name:     op.Name,
				Fields:   cloneFields(op.Fields),
				Options:  opts,
				Bases:    append([]string(nil), op.Bases...),
				Managers: append([]string(nil), op.Managers...),
			}}}
		}
	case *AddConstraint:
		if nameLower == strings.ToLower(o.ModelName) {
			opts := op.Options.Clone()
			opts.Constraints = append(opts.Constraints, o.Constraint.Clone())
			return ReduceResult{Reduced: true, Ops: []Operation{&CreateModel{
				Name:     op.Name,
				Fields:   cloneFields(op.Fields),
				Options:  opts,
				Bases:    append([]string(nil), op.Bases...),
				Managers: append([]string(nil), op.Managers...),
			}}}
		}
	case *AlterConstraint:
		if nameLower == strings.ToLower(o.ModelName) {
			opts := op.Options.Clone()
			for i := range opts.Constraints {
				if opts.Constraints[i].Name == o.Name {
					opts.Constraints[i] = o.Constraint.Clone()
				}
			}
			return ReduceResult{Reduced: true, Ops: []Operation{&CreateModel{
				Name:     op.Name,
				Fields:   cloneFields(op.Fields),
				Options:  opts,
				Bases:    append([]string(nil), op.Bases...),
				Managers: append([]string(nil), op.Managers...),
			}}}
		}
	case *RemoveConstraint:
		if nameLower == strings.ToLower(o.ModelName) {
			opts := op.Options.Clone()
			kept := make([]ConstraintState, 0, len(opts.Constraints))
			for _, c := range opts.Constraints {
				if c.Name != o.Name {
					kept = append(kept, c)
				}
			}
			opts.Constraints = kept
			return ReduceResult{Reduced: true, Ops: []Operation{&CreateModel{
				Name:     op.Name,
				Fields:   cloneFields(op.Fields),
				Options:  opts,
				Bases:    append([]string(nil), op.Bases...),
				Managers: append([]string(nil), op.Managers...),
			}}}
		}
	}
	return ReduceResult{CanSkip: !other.ReferencesModel(op.Name, appLabel)}
}

// DeleteModel drops a model's table and removes it from ProjectState.
type DeleteModel struct {
	Name       string
	IsElidable bool
}

func (op *DeleteModel) Deconstruct() (string, []any, map[string]any) {
	return "DeleteModel", nil, map[string]any{"name": op.Name}
}
func (op *DeleteModel) Reversible() bool              { return true }
func (op *DeleteModel) Atomic() *bool                 { return Bool(false) }
func (op *DeleteModel) Elidable() bool                { return op.IsElidable }
func (op *DeleteModel) Describe() string              { return "Delete model " + op.Name }
func (op *DeleteModel) MigrationNameFragment() string { return "delete_" + strings.ToLower(op.Name) }
func (op *DeleteModel) ReferencesModel(name, appLabel string) bool {
	// Deleted model could have referenced any model via FK/M2M.
	return true
}
func (op *DeleteModel) ReferencesField(modelName, name, appLabel string) bool {
	return true
}
func (op *DeleteModel) StateForwards(appLabel string, state *ProjectState) error {
	return state.RemoveModel(appLabel, op.Name)
}
func (op *DeleteModel) DatabaseForwards(ctx context.Context, appLabel string, schemaEditor backend.SchemaEditor, fromState, toState *ProjectState) error {
	ms, ok := fromState.GetModel(appLabel, op.Name)
	if !ok || !allowMigrateModelOp(schemaEditor, appLabel, ms) {
		return nil
	}
	b := backendFromEditor(schemaEditor)
	m2mSpecs, err := ms.ImplicitM2MTableSpecs(fromState, b)
	if err != nil {
		return err
	}
	for i := len(m2mSpecs) - 1; i >= 0; i-- {
		if err := schemaEditor.DropTable(ctx, m2mSpecs[i].Name, false); err != nil {
			return err
		}
	}
	return schemaEditor.DropTable(ctx, ms.EffectiveDBTable(), false)
}
func (op *DeleteModel) DatabaseBackwards(ctx context.Context, appLabel string, schemaEditor backend.SchemaEditor, fromState, toState *ProjectState) error {
	ms, ok := toState.GetModel(appLabel, op.Name)
	if !ok || !allowMigrateModelOp(schemaEditor, appLabel, ms) {
		return nil
	}
	b := backendFromEditor(schemaEditor)
	spec, err := ms.ToTableSpec(toState, b)
	if err != nil {
		return err
	}
	if err := schemaEditor.CreateTable(ctx, spec); err != nil {
		return err
	}
	m2mSpecs, err := ms.ImplicitM2MTableSpecs(toState, b)
	if err != nil {
		return err
	}
	for _, m2mSpec := range m2mSpecs {
		if err := schemaEditor.CreateTable(ctx, m2mSpec); err != nil {
			return err
		}
	}
	return nil
}
func (op *DeleteModel) Reduce(other Operation, appLabel string) ReduceResult {
	if res, ok := reduceElidable(op, other); ok {
		return res
	}
	return ReduceResult{CanSkip: !other.ReferencesModel(op.Name, appLabel)}
}

// RenameModel renames a model (and its default database table) in state and database.
type RenameModel struct {
	OldName    string
	NewName    string
	IsElidable bool
}

func (op *RenameModel) Deconstruct() (string, []any, map[string]any) {
	return "RenameModel", nil, map[string]any{
		"old_name": op.OldName,
		"new_name": op.NewName,
	}
}
func (op *RenameModel) Reversible() bool { return true }
func (op *RenameModel) Atomic() *bool    { return Bool(false) }
func (op *RenameModel) Elidable() bool   { return op.IsElidable }
func (op *RenameModel) Describe() string {
	return fmt.Sprintf("Rename model %s to %s", op.OldName, op.NewName)
}
func (op *RenameModel) MigrationNameFragment() string {
	return fmt.Sprintf("rename_%s_%s", strings.ToLower(op.OldName), strings.ToLower(op.NewName))
}
func (op *RenameModel) ReferencesModel(name, appLabel string) bool {
	return strings.EqualFold(name, op.OldName) || strings.EqualFold(name, op.NewName)
}
func (op *RenameModel) ReferencesField(modelName, name, appLabel string) bool {
	return op.ReferencesModel(modelName, appLabel)
}
func (op *RenameModel) StateForwards(appLabel string, state *ProjectState) error {
	return state.RenameModel(appLabel, op.OldName, op.NewName)
}
func (op *RenameModel) DatabaseForwards(ctx context.Context, appLabel string, schemaEditor backend.SchemaEditor, fromState, toState *ProjectState) error {
	return renameModelDB(ctx, appLabel, op.OldName, op.NewName, schemaEditor, fromState, toState)
}
func (op *RenameModel) DatabaseBackwards(ctx context.Context, appLabel string, schemaEditor backend.SchemaEditor, fromState, toState *ProjectState) error {
	return renameModelDB(ctx, appLabel, op.NewName, op.OldName, schemaEditor, fromState, toState)
}
func renameModelDB(ctx context.Context, appLabel, oldName, newName string, schemaEditor backend.SchemaEditor, fromState, toState *ProjectState) error {
	newModel, ok := toState.GetModel(appLabel, newName)
	if !ok || !allowMigrateModelOp(schemaEditor, appLabel, newModel) {
		return nil
	}
	oldModel, ok := fromState.GetModel(appLabel, oldName)
	if !ok {
		return nil
	}
	oldTable := oldModel.EffectiveDBTable()
	newTable := newModel.EffectiveDBTable()
	if oldTable != newTable {
		if err := schemaEditor.RenameTable(ctx, oldTable, newTable); err != nil {
			return err
		}
	}
	b := backendFromEditor(schemaEditor)
	oldM2M, err := oldModel.ImplicitM2MTableSpecs(fromState, b)
	if err != nil {
		return err
	}
	newM2M, err := newModel.ImplicitM2MTableSpecs(toState, b)
	if err != nil {
		return err
	}
	for i := 0; i < len(oldM2M) && i < len(newM2M); i++ {
		if oldM2M[i].Name != newM2M[i].Name {
			if err := schemaEditor.RenameTable(ctx, oldM2M[i].Name, newM2M[i].Name); err != nil {
				return err
			}
		}
		for c := 0; c < len(oldM2M[i].Columns) && c < len(newM2M[i].Columns); c++ {
			if oldM2M[i].Columns[c].Name != newM2M[i].Columns[c].Name {
				if err := schemaEditor.AlterColumn(ctx, newM2M[i].Name, oldM2M[i].Columns[c], newM2M[i].Columns[c]); err != nil {
					return err
				}
			}
		}
	}
	// Rename columns on other models' implicit M2M tables targeting the renamed model.
	oldKey := NewModelKey(appLabel, oldName)
	for _, k := range toState.SortedModelKeys() {
		otherTo := toState.Models[k]
		if otherTo == nil || !shouldMigrateModel(otherTo) || otherTo.Key() == newModel.Key() {
			continue
		}
		otherFrom, ok := fromState.Models[k]
		if !ok {
			continue
		}
		for _, tf := range otherTo.Fields {
			if !tf.IsManyToMany() || tf.Relation == nil || tf.Relation.Through != "" {
				continue
			}
			ff, ok := otherFrom.GetField(tf.Name)
			if !ok || !ff.IsManyToMany() || ff.Relation == nil || ff.Relation.Through != "" {
				continue
			}
			fk, ok := ff.ResolvedTargetKey(otherFrom.AppLabel, otherFrom.Name)
			if !ok || fk != oldKey {
				continue
			}
			oldSpec, err := implicitM2MTableSpec(fromState, otherFrom, *ff, b)
			if err != nil {
				return err
			}
			newSpec, err := implicitM2MTableSpec(toState, otherTo, tf, b)
			if err != nil {
				return err
			}
			for c := 0; c < len(oldSpec.Columns) && c < len(newSpec.Columns); c++ {
				if oldSpec.Columns[c].Name != newSpec.Columns[c].Name {
					if err := schemaEditor.AlterColumn(ctx, newSpec.Name, oldSpec.Columns[c], newSpec.Columns[c]); err != nil {
						return err
					}
				}
			}
		}
	}
	return nil
}

func (op *RenameModel) Reduce(other Operation, appLabel string) ReduceResult {
	if res, ok := reduceElidable(op, other); ok {
		return res
	}
	if rm, ok := other.(*RenameModel); ok && strings.EqualFold(op.NewName, rm.OldName) {
		return ReduceResult{Reduced: true, Ops: []Operation{&RenameModel{
			OldName: op.OldName,
			NewName: rm.NewName,
		}}}
	}
	return ReduceResult{CanSkip: !other.ReferencesModel(op.NewName, appLabel)}
}

// AlterModelTable changes a model's database table name (Meta.db_table).
type AlterModelTable struct {
	Name       string
	Table      string
	IsElidable bool
}

func (op *AlterModelTable) Deconstruct() (string, []any, map[string]any) {
	return "AlterModelTable", nil, map[string]any{"name": op.Name, "table": op.Table}
}
func (op *AlterModelTable) Reversible() bool { return true }
func (op *AlterModelTable) Atomic() *bool    { return Bool(false) }
func (op *AlterModelTable) Elidable() bool   { return op.IsElidable }
func (op *AlterModelTable) Describe() string {
	tbl := op.Table
	if tbl == "" {
		tbl = "(default)"
	}
	return fmt.Sprintf("Rename table for %s to %s", op.Name, tbl)
}
func (op *AlterModelTable) MigrationNameFragment() string {
	return fmt.Sprintf("alter_%s_table", strings.ToLower(op.Name))
}
func (op *AlterModelTable) ReferencesModel(name, appLabel string) bool {
	return strings.EqualFold(name, op.Name)
}
func (op *AlterModelTable) ReferencesField(modelName, name, appLabel string) bool {
	return op.ReferencesModel(modelName, appLabel)
}
func (op *AlterModelTable) StateForwards(appLabel string, state *ProjectState) error {
	return state.AlterModelOptions(appLabel, op.Name, func(o *ModelOptions) {
		o.DBTable = op.Table
	})
}
func (op *AlterModelTable) DatabaseForwards(ctx context.Context, appLabel string, schemaEditor backend.SchemaEditor, fromState, toState *ProjectState) error {
	newModel, ok := toState.GetModel(appLabel, op.Name)
	if !ok || !allowMigrateModelOp(schemaEditor, appLabel, newModel) {
		return nil
	}
	oldModel, ok := fromState.GetModel(appLabel, op.Name)
	if !ok {
		return nil
	}
	if oldModel.EffectiveDBTable() != newModel.EffectiveDBTable() {
		if err := schemaEditor.RenameTable(ctx, oldModel.EffectiveDBTable(), newModel.EffectiveDBTable()); err != nil {
			return err
		}
	}
	b := backendFromEditor(schemaEditor)
	oldM2M, err := oldModel.ImplicitM2MTableSpecs(fromState, b)
	if err != nil {
		return err
	}
	newM2M, err := newModel.ImplicitM2MTableSpecs(toState, b)
	if err != nil {
		return err
	}
	for i := 0; i < len(oldM2M) && i < len(newM2M); i++ {
		if oldM2M[i].Name != newM2M[i].Name {
			if err := schemaEditor.RenameTable(ctx, oldM2M[i].Name, newM2M[i].Name); err != nil {
				return err
			}
		}
	}
	return nil
}
func (op *AlterModelTable) DatabaseBackwards(ctx context.Context, appLabel string, schemaEditor backend.SchemaEditor, fromState, toState *ProjectState) error {
	return op.DatabaseForwards(ctx, appLabel, schemaEditor, fromState, toState)
}
func (op *AlterModelTable) Reduce(other Operation, appLabel string) ReduceResult {
	if res, ok := reduceElidable(op, other); ok {
		return res
	}
	switch o := other.(type) {
	case *AlterModelTable:
		if strings.EqualFold(op.Name, o.Name) {
			return ReduceResult{Reduced: true, Ops: []Operation{o}}
		}
	case *DeleteModel:
		if strings.EqualFold(op.Name, o.Name) {
			return ReduceResult{Reduced: true, Ops: []Operation{o}}
		}
	}
	return ReduceResult{CanSkip: !other.ReferencesModel(op.Name, appLabel)}
}

// AlterModelTableComment sets or clears a model's table comment (Meta.db_table_comment).
type AlterModelTableComment struct {
	Name         string
	TableComment string
	IsElidable   bool
}

func (op *AlterModelTableComment) Deconstruct() (string, []any, map[string]any) {
	return "AlterModelTableComment", nil, map[string]any{
		"name":          op.Name,
		"table_comment": op.TableComment,
	}
}
func (op *AlterModelTableComment) Reversible() bool { return true }
func (op *AlterModelTableComment) Atomic() *bool    { return Bool(false) }
func (op *AlterModelTableComment) Elidable() bool   { return op.IsElidable }
func (op *AlterModelTableComment) Describe() string {
	return fmt.Sprintf("Alter %s table comment", op.Name)
}
func (op *AlterModelTableComment) MigrationNameFragment() string {
	return fmt.Sprintf("alter_%s_table_comment", strings.ToLower(op.Name))
}
func (op *AlterModelTableComment) ReferencesModel(name, appLabel string) bool {
	return strings.EqualFold(name, op.Name)
}
func (op *AlterModelTableComment) ReferencesField(modelName, name, appLabel string) bool {
	return op.ReferencesModel(modelName, appLabel)
}
func (op *AlterModelTableComment) StateForwards(appLabel string, state *ProjectState) error {
	return state.AlterModelOptions(appLabel, op.Name, func(o *ModelOptions) {
		o.DBTableComment = op.TableComment
	})
}
func (op *AlterModelTableComment) DatabaseForwards(ctx context.Context, appLabel string, schemaEditor backend.SchemaEditor, fromState, toState *ProjectState) error {
	newModel, ok := toState.GetModel(appLabel, op.Name)
	if !ok || !allowMigrateModelOp(schemaEditor, appLabel, newModel) {
		return nil
	}
	me := asMigrationEditor(schemaEditor)
	if me == nil || me.Features() == nil || !me.Features().SupportsComments() {
		return nil
	}
	ops := me.Operations()
	qTable := ops.QuoteName(newModel.EffectiveDBTable())
	switch me.Backend().Vendor() {
	case "postgresql":
		if newModel.Options.DBTableComment == "" {
			return me.Execute(ctx, fmt.Sprintf("COMMENT ON TABLE %s IS NULL", qTable))
		}
		qComment, err := schemaEditor.QuoteValue(newModel.Options.DBTableComment)
		if err != nil {
			return err
		}
		return me.Execute(ctx, fmt.Sprintf("COMMENT ON TABLE %s IS %s", qTable, qComment))
	case "mysql":
		qComment, err := schemaEditor.QuoteValue(newModel.Options.DBTableComment)
		if err != nil {
			return err
		}
		return me.Execute(ctx, fmt.Sprintf("ALTER TABLE %s COMMENT = %s", qTable, qComment))
	default:
		return nil
	}
}
func (op *AlterModelTableComment) DatabaseBackwards(ctx context.Context, appLabel string, schemaEditor backend.SchemaEditor, fromState, toState *ProjectState) error {
	return op.DatabaseForwards(ctx, appLabel, schemaEditor, fromState, toState)
}
func (op *AlterModelTableComment) Reduce(other Operation, appLabel string) ReduceResult {
	if res, ok := reduceElidable(op, other); ok {
		return res
	}
	switch o := other.(type) {
	case *AlterModelTableComment:
		if strings.EqualFold(op.Name, o.Name) {
			return ReduceResult{Reduced: true, Ops: []Operation{o}}
		}
	case *DeleteModel:
		if strings.EqualFold(op.Name, o.Name) {
			return ReduceResult{Reduced: true, Ops: []Operation{o}}
		}
	}
	return ReduceResult{CanSkip: !other.ReferencesModel(op.Name, appLabel)}
}

// AlterModelOptions updates non-DDL Meta options on a model in state.
type AlterModelOptions struct {
	Name       string
	Options    map[string]any
	IsElidable bool
}

func (op *AlterModelOptions) Deconstruct() (string, []any, map[string]any) {
	return "AlterModelOptions", nil, map[string]any{
		"name":    op.Name,
		"options": op.Options,
	}
}
func (op *AlterModelOptions) Reversible() bool { return true }
func (op *AlterModelOptions) Atomic() *bool    { return Bool(false) }
func (op *AlterModelOptions) Elidable() bool   { return op.IsElidable }
func (op *AlterModelOptions) Describe() string { return "Change Meta options on " + op.Name }
func (op *AlterModelOptions) MigrationNameFragment() string {
	return fmt.Sprintf("alter_%s_options", strings.ToLower(op.Name))
}
func (op *AlterModelOptions) ReferencesModel(name, appLabel string) bool {
	return strings.EqualFold(name, op.Name)
}
func (op *AlterModelOptions) ReferencesField(modelName, name, appLabel string) bool {
	return op.ReferencesModel(modelName, appLabel)
}
func (op *AlterModelOptions) StateForwards(appLabel string, state *ProjectState) error {
	return state.AlterModelOptions(appLabel, op.Name, func(o *ModelOptions) {
		applyAlterModelOptions(o, op.Options)
	})
}
func (op *AlterModelOptions) DatabaseForwards(context.Context, string, backend.SchemaEditor, *ProjectState, *ProjectState) error {
	return nil
}
func (op *AlterModelOptions) DatabaseBackwards(context.Context, string, backend.SchemaEditor, *ProjectState, *ProjectState) error {
	return nil
}
func (op *AlterModelOptions) Reduce(other Operation, appLabel string) ReduceResult {
	if res, ok := reduceElidable(op, other); ok {
		return res
	}
	switch o := other.(type) {
	case *AlterModelOptions:
		if strings.EqualFold(op.Name, o.Name) {
			return ReduceResult{Reduced: true, Ops: []Operation{o}}
		}
	case *DeleteModel:
		if strings.EqualFold(op.Name, o.Name) {
			return ReduceResult{Reduced: true, Ops: []Operation{o}}
		}
	}
	return ReduceResult{CanSkip: !other.ReferencesModel(op.Name, appLabel)}
}

func applyAlterModelOptions(dst *ModelOptions, src map[string]any) {
	if dst == nil {
		return
	}
	if v, ok := src["ordering"].([]string); ok {
		dst.Ordering = append([]string(nil), v...)
	} else if _, exists := src["ordering"]; !exists {
		dst.Ordering = nil
	}
	if v, ok := src["get_latest_by"].([]string); ok {
		dst.GetLatestBy = append([]string(nil), v...)
	} else if _, exists := src["get_latest_by"]; !exists {
		dst.GetLatestBy = nil
	}
	if v, ok := src["managed"].(bool); ok {
		dst.Managed = Bool(v)
	} else if _, exists := src["managed"]; !exists {
		dst.Managed = nil
	}
	if v, ok := src["default_related_name"].(string); ok {
		dst.DefaultRelatedName = v
	} else if _, exists := src["default_related_name"]; !exists {
		dst.DefaultRelatedName = ""
	}
	if v, ok := src["select_on_save"].(bool); ok {
		dst.SelectOnSave = v
	} else if _, exists := src["select_on_save"]; !exists {
		dst.SelectOnSave = false
	}
	if v, ok := src["verbose_name"].(string); ok {
		dst.VerboseName = v
	} else if _, exists := src["verbose_name"]; !exists {
		dst.VerboseName = ""
	}
	if v, ok := src["verbose_name_plural"].(string); ok {
		dst.VerboseNamePlural = v
	} else if _, exists := src["verbose_name_plural"]; !exists {
		dst.VerboseNamePlural = ""
	}
	if v, ok := src["base_manager_name"].(string); ok {
		dst.BaseManagerName = v
	} else if _, exists := src["base_manager_name"]; !exists {
		dst.BaseManagerName = ""
	}
	if v, ok := src["default_manager_name"].(string); ok {
		dst.DefaultManagerName = v
	} else if _, exists := src["default_manager_name"]; !exists {
		dst.DefaultManagerName = ""
	}
	if v, ok := src["permissions"].([][2]string); ok {
		dst.Permissions = append([][2]string(nil), v...)
	} else if _, exists := src["permissions"]; !exists {
		dst.Permissions = nil
	}
	if v, ok := src["default_permissions"].([]string); ok {
		dst.DefaultPermissions = append([]string(nil), v...)
	} else if _, exists := src["default_permissions"]; !exists {
		dst.DefaultPermissions = nil
	}
}

// AlterUniqueTogether updates Meta.unique_together on a model.
type AlterUniqueTogether struct {
	Name           string
	UniqueTogether [][]string
	IsElidable     bool
}

func (op *AlterUniqueTogether) Deconstruct() (string, []any, map[string]any) {
	return "AlterUniqueTogether", nil, map[string]any{
		"name":            op.Name,
		"unique_together": op.UniqueTogether,
	}
}
func (op *AlterUniqueTogether) Reversible() bool { return true }
func (op *AlterUniqueTogether) Atomic() *bool    { return Bool(false) }
func (op *AlterUniqueTogether) Elidable() bool   { return op.IsElidable }
func (op *AlterUniqueTogether) Describe() string {
	return fmt.Sprintf("Alter unique_together for %s (%d constraint(s))", op.Name, len(op.UniqueTogether))
}
func (op *AlterUniqueTogether) MigrationNameFragment() string {
	return fmt.Sprintf("alter_%s_unique_together", strings.ToLower(op.Name))
}
func (op *AlterUniqueTogether) ReferencesModel(name, appLabel string) bool {
	return strings.EqualFold(name, op.Name)
}
func (op *AlterUniqueTogether) ReferencesField(modelName, name, appLabel string) bool {
	if !op.ReferencesModel(modelName, appLabel) {
		return false
	}
	if len(op.UniqueTogether) == 0 {
		return true
	}
	for _, ut := range op.UniqueTogether {
		for _, f := range ut {
			if f == name {
				return true
			}
		}
	}
	return false
}
func (op *AlterUniqueTogether) StateForwards(appLabel string, state *ProjectState) error {
	return state.AlterModelOptions(appLabel, op.Name, func(o *ModelOptions) {
		o.UniqueTogether = cloneStringSlices(op.UniqueTogether)
	})
}
func (op *AlterUniqueTogether) DatabaseForwards(ctx context.Context, appLabel string, schemaEditor backend.SchemaEditor, fromState, toState *ProjectState) error {
	newModel, ok := toState.GetModel(appLabel, op.Name)
	if !ok || !allowMigrateModelOp(schemaEditor, appLabel, newModel) {
		return nil
	}
	oldModel, ok := fromState.GetModel(appLabel, op.Name)
	if !ok {
		return nil
	}
	b := backendFromEditor(schemaEditor)
	tableName := newModel.EffectiveDBTable()
	oldSet := togetherSet(oldModel.Options.UniqueTogether)
	newSet := togetherSet(newModel.Options.UniqueTogether)

	for _, ut := range oldModel.Options.UniqueTogether {
		if _, kept := newSet[togetherKey(ut)]; !kept {
			cols := oldModel.resolveFieldColumns(ut)
			cSpec := uniqueTogetherConstraintSpec(tableName, cols, b)
			if err := schemaEditor.DropConstraint(ctx, tableName, cSpec.Name); err != nil {
				return err
			}
		}
	}
	for _, ut := range newModel.Options.UniqueTogether {
		if _, existed := oldSet[togetherKey(ut)]; !existed {
			cols := newModel.resolveFieldColumns(ut)
			cSpec := uniqueTogetherConstraintSpec(tableName, cols, b)
			if err := schemaEditor.AddConstraint(ctx, tableName, cSpec); err != nil {
				return err
			}
		}
	}
	return nil
}
func (op *AlterUniqueTogether) DatabaseBackwards(ctx context.Context, appLabel string, schemaEditor backend.SchemaEditor, fromState, toState *ProjectState) error {
	return op.DatabaseForwards(ctx, appLabel, schemaEditor, fromState, toState)
}
func (op *AlterUniqueTogether) Reduce(other Operation, appLabel string) ReduceResult {
	if res, ok := reduceElidable(op, other); ok {
		return res
	}
	switch o := other.(type) {
	case *AlterUniqueTogether:
		if strings.EqualFold(op.Name, o.Name) {
			return ReduceResult{Reduced: true, Ops: []Operation{o}}
		}
	case *DeleteModel:
		if strings.EqualFold(op.Name, o.Name) {
			return ReduceResult{Reduced: true, Ops: []Operation{o}}
		}
	case *AlterIndexTogether:
		if strings.EqualFold(op.Name, o.Name) {
			return ReduceResult{CanSkip: true}
		}
	}
	return ReduceResult{CanSkip: !other.ReferencesModel(op.Name, appLabel)}
}

// AlterIndexTogether updates legacy Meta.index_together on a model.
type AlterIndexTogether struct {
	Name          string
	IndexTogether [][]string
	IsElidable    bool
}

func (op *AlterIndexTogether) Deconstruct() (string, []any, map[string]any) {
	return "AlterIndexTogether", nil, map[string]any{
		"name":           op.Name,
		"index_together": op.IndexTogether,
	}
}
func (op *AlterIndexTogether) Reversible() bool { return true }
func (op *AlterIndexTogether) Atomic() *bool    { return Bool(false) }
func (op *AlterIndexTogether) Elidable() bool   { return op.IsElidable }
func (op *AlterIndexTogether) Describe() string {
	return fmt.Sprintf("Alter index_together for %s (%d constraint(s))", op.Name, len(op.IndexTogether))
}
func (op *AlterIndexTogether) MigrationNameFragment() string {
	return fmt.Sprintf("alter_%s_index_together", strings.ToLower(op.Name))
}
func (op *AlterIndexTogether) ReferencesModel(name, appLabel string) bool {
	return strings.EqualFold(name, op.Name)
}
func (op *AlterIndexTogether) ReferencesField(modelName, name, appLabel string) bool {
	if !op.ReferencesModel(modelName, appLabel) {
		return false
	}
	if len(op.IndexTogether) == 0 {
		return true
	}
	for _, it := range op.IndexTogether {
		for _, f := range it {
			if f == name {
				return true
			}
		}
	}
	return false
}
func (op *AlterIndexTogether) StateForwards(appLabel string, state *ProjectState) error {
	return state.AlterModelOptions(appLabel, op.Name, func(o *ModelOptions) {
		o.IndexTogether = cloneStringSlices(op.IndexTogether)
	})
}
func (op *AlterIndexTogether) DatabaseForwards(ctx context.Context, appLabel string, schemaEditor backend.SchemaEditor, fromState, toState *ProjectState) error {
	newModel, ok := toState.GetModel(appLabel, op.Name)
	if !ok || !allowMigrateModelOp(schemaEditor, appLabel, newModel) {
		return nil
	}
	oldModel, ok := fromState.GetModel(appLabel, op.Name)
	if !ok {
		return nil
	}
	b := backendFromEditor(schemaEditor)
	tableName := newModel.EffectiveDBTable()
	oldSet := togetherSet(oldModel.Options.IndexTogether)
	newSet := togetherSet(newModel.Options.IndexTogether)

	for _, it := range oldModel.Options.IndexTogether {
		if _, kept := newSet[togetherKey(it)]; !kept {
			cols := oldModel.resolveFieldColumns(it)
			iSpec := indexTogetherIndexSpec(tableName, cols, b)
			if err := schemaEditor.DropIndex(ctx, tableName, iSpec.Name); err != nil {
				return err
			}
		}
	}
	for _, it := range newModel.Options.IndexTogether {
		if _, existed := oldSet[togetherKey(it)]; !existed {
			cols := newModel.resolveFieldColumns(it)
			iSpec := indexTogetherIndexSpec(tableName, cols, b)
			if err := schemaEditor.CreateIndex(ctx, tableName, iSpec); err != nil {
				return err
			}
		}
	}
	return nil
}
func (op *AlterIndexTogether) DatabaseBackwards(ctx context.Context, appLabel string, schemaEditor backend.SchemaEditor, fromState, toState *ProjectState) error {
	return op.DatabaseForwards(ctx, appLabel, schemaEditor, fromState, toState)
}
func (op *AlterIndexTogether) Reduce(other Operation, appLabel string) ReduceResult {
	if res, ok := reduceElidable(op, other); ok {
		return res
	}
	switch o := other.(type) {
	case *AlterIndexTogether:
		if strings.EqualFold(op.Name, o.Name) {
			return ReduceResult{Reduced: true, Ops: []Operation{o}}
		}
	case *DeleteModel:
		if strings.EqualFold(op.Name, o.Name) {
			return ReduceResult{Reduced: true, Ops: []Operation{o}}
		}
	case *AlterUniqueTogether:
		if strings.EqualFold(op.Name, o.Name) {
			return ReduceResult{CanSkip: true}
		}
	}
	return ReduceResult{CanSkip: !other.ReferencesModel(op.Name, appLabel)}
}

// AlterOrderWithRespectTo updates Meta.order_with_respect_to and manages the _order column.
type AlterOrderWithRespectTo struct {
	Name               string
	OrderWithRespectTo string
	IsElidable         bool
}

func (op *AlterOrderWithRespectTo) Deconstruct() (string, []any, map[string]any) {
	return "AlterOrderWithRespectTo", nil, map[string]any{
		"name":                  op.Name,
		"order_with_respect_to": op.OrderWithRespectTo,
	}
}
func (op *AlterOrderWithRespectTo) Reversible() bool { return true }
func (op *AlterOrderWithRespectTo) Atomic() *bool    { return Bool(false) }
func (op *AlterOrderWithRespectTo) Elidable() bool   { return op.IsElidable }
func (op *AlterOrderWithRespectTo) Describe() string {
	return fmt.Sprintf("Set order_with_respect_to on %s to %s", op.Name, op.OrderWithRespectTo)
}
func (op *AlterOrderWithRespectTo) MigrationNameFragment() string {
	return fmt.Sprintf("alter_%s_order_with_respect_to", strings.ToLower(op.Name))
}
func (op *AlterOrderWithRespectTo) ReferencesModel(name, appLabel string) bool {
	return strings.EqualFold(name, op.Name)
}
func (op *AlterOrderWithRespectTo) ReferencesField(modelName, name, appLabel string) bool {
	return op.ReferencesModel(modelName, appLabel) && (op.OrderWithRespectTo == "" || op.OrderWithRespectTo == name)
}
func (op *AlterOrderWithRespectTo) StateForwards(appLabel string, state *ProjectState) error {
	return state.AlterModelOptions(appLabel, op.Name, func(o *ModelOptions) {
		o.OrderWithRespectTo = op.OrderWithRespectTo
	})
}
func (op *AlterOrderWithRespectTo) DatabaseForwards(ctx context.Context, appLabel string, schemaEditor backend.SchemaEditor, fromState, toState *ProjectState) error {
	newModel, ok := toState.GetModel(appLabel, op.Name)
	if !ok || !allowMigrateModelOp(schemaEditor, appLabel, newModel) {
		return nil
	}
	oldModel, ok := fromState.GetModel(appLabel, op.Name)
	if !ok {
		return nil
	}
	hadOrder := oldModel.Options.OrderWithRespectTo != ""
	hasOrder := newModel.Options.OrderWithRespectTo != ""
	if hadOrder && !hasOrder {
		return schemaEditor.DropColumn(ctx, newModel.EffectiveDBTable(), "_order")
	}
	if !hadOrder && hasOrder {
		return schemaEditor.AddColumn(ctx, newModel.EffectiveDBTable(), backend.ColumnSpec{
			Name:       "_order",
			Type:       "IntegerField",
			Nullable:   false,
			HasDefault: true,
			Default:    0,
		})
	}
	return nil
}
func (op *AlterOrderWithRespectTo) DatabaseBackwards(ctx context.Context, appLabel string, schemaEditor backend.SchemaEditor, fromState, toState *ProjectState) error {
	return op.DatabaseForwards(ctx, appLabel, schemaEditor, fromState, toState)
}
func (op *AlterOrderWithRespectTo) Reduce(other Operation, appLabel string) ReduceResult {
	if res, ok := reduceElidable(op, other); ok {
		return res
	}
	switch o := other.(type) {
	case *AlterOrderWithRespectTo:
		if strings.EqualFold(op.Name, o.Name) {
			return ReduceResult{Reduced: true, Ops: []Operation{o}}
		}
	case *DeleteModel:
		if strings.EqualFold(op.Name, o.Name) {
			return ReduceResult{Reduced: true, Ops: []Operation{o}}
		}
	}
	return ReduceResult{CanSkip: !other.ReferencesModel(op.Name, appLabel)}
}

// AlterModelManagers alters the managers list on a model in state.
type AlterModelManagers struct {
	Name       string
	Managers   []string
	IsElidable bool
}

func (op *AlterModelManagers) Deconstruct() (string, []any, map[string]any) {
	return "AlterModelManagers", []any{op.Name, op.Managers}, nil
}
func (op *AlterModelManagers) Reversible() bool { return true }
func (op *AlterModelManagers) Atomic() *bool    { return Bool(false) }
func (op *AlterModelManagers) Elidable() bool   { return op.IsElidable }
func (op *AlterModelManagers) Describe() string { return "Change managers on " + op.Name }
func (op *AlterModelManagers) MigrationNameFragment() string {
	return fmt.Sprintf("alter_%s_managers", strings.ToLower(op.Name))
}
func (op *AlterModelManagers) ReferencesModel(name, appLabel string) bool {
	return strings.EqualFold(name, op.Name)
}
func (op *AlterModelManagers) ReferencesField(modelName, name, appLabel string) bool {
	return op.ReferencesModel(modelName, appLabel)
}
func (op *AlterModelManagers) StateForwards(appLabel string, state *ProjectState) error {
	return state.AlterModelManagers(appLabel, op.Name, op.Managers)
}
func (op *AlterModelManagers) DatabaseForwards(context.Context, string, backend.SchemaEditor, *ProjectState, *ProjectState) error {
	return nil
}
func (op *AlterModelManagers) DatabaseBackwards(context.Context, string, backend.SchemaEditor, *ProjectState, *ProjectState) error {
	return nil
}
func (op *AlterModelManagers) Reduce(other Operation, appLabel string) ReduceResult {
	if res, ok := reduceElidable(op, other); ok {
		return res
	}
	switch o := other.(type) {
	case *AlterModelManagers:
		if strings.EqualFold(op.Name, o.Name) {
			return ReduceResult{Reduced: true, Ops: []Operation{o}}
		}
	case *DeleteModel:
		if strings.EqualFold(op.Name, o.Name) {
			return ReduceResult{Reduced: true, Ops: []Operation{o}}
		}
	}
	return ReduceResult{CanSkip: !other.ReferencesModel(op.Name, appLabel)}
}

// --- Field Operations ---

func fieldReferencesModel(modelName, appLabel string, field FieldState, targetName, targetApp string) bool {
	targetKey := NewModelKey(targetApp, targetName)
	if field.Relation == nil {
		return false
	}
	if tk, ok := field.ResolvedTargetKey(appLabel, modelName); ok && tk == targetKey {
		return true
	}
	if field.Relation.Through != "" && parseModelRef(appLabel, field.Relation.Through) == targetKey {
		return true
	}
	return false
}

func fieldReferencesField(opModelName string, field *FieldState, appLabel, modelName, fieldName string) bool {
	if strings.EqualFold(modelName, opModelName) {
		if field != nil && field.Relation != nil {
			for _, ff := range field.Relation.FromFields {
				if ff == fieldName {
					return true
				}
			}
		}
	}
	if field != nil && field.Relation != nil {
		targetQuery := NewModelKey(appLabel, modelName)
		if tk, ok := field.ResolvedTargetKey(appLabel, opModelName); ok && tk == targetQuery {
			if field.Relation.ToField == "" && len(field.Relation.ToFields) == 0 {
				return true
			}
			if field.Relation.ToField == fieldName {
				return true
			}
			for _, tf := range field.Relation.ToFields {
				if tf == fieldName {
					return true
				}
			}
		}
		if field.Relation.Through != "" {
			if parseModelRef(appLabel, field.Relation.Through) == targetQuery {
				if field.Relation.ThroughFields == [2]string{} {
					return true
				}
				if field.Relation.ThroughFields[0] == fieldName || field.Relation.ThroughFields[1] == fieldName {
					return true
				}
			}
		}
	}
	return false
}

// AddField adds a field to a model.
type AddField struct {
	ModelName       string
	Name            string
	Field           FieldState
	PreserveDefault *bool // nil defaults to true
	IsElidable      bool
}

func (op *AddField) preserveDefault() bool {
	if op.PreserveDefault == nil {
		return true
	}
	return *op.PreserveDefault
}
func (op *AddField) Deconstruct() (string, []any, map[string]any) {
	kwargs := map[string]any{
		"model_name": op.ModelName,
		"name":       op.Name,
		"field":      op.Field,
	}
	if op.PreserveDefault != nil && !*op.PreserveDefault {
		kwargs["preserve_default"] = false
	}
	return "AddField", nil, kwargs
}
func (op *AddField) Reversible() bool { return true }
func (op *AddField) Atomic() *bool    { return Bool(false) }
func (op *AddField) Elidable() bool   { return op.IsElidable }
func (op *AddField) Describe() string {
	return fmt.Sprintf("Add field %s to %s", op.Name, op.ModelName)
}
func (op *AddField) MigrationNameFragment() string {
	return fmt.Sprintf("%s_%s", strings.ToLower(op.ModelName), strings.ToLower(op.Name))
}
func (op *AddField) ReferencesModel(name, appLabel string) bool {
	if strings.EqualFold(name, op.ModelName) {
		return true
	}
	return fieldReferencesModel(op.ModelName, appLabel, op.Field, name, appLabel)
}
func (op *AddField) ReferencesField(modelName, name, appLabel string) bool {
	if strings.EqualFold(modelName, op.ModelName) && name == op.Name {
		return true
	}
	return fieldReferencesField(op.ModelName, &op.Field, appLabel, modelName, name)
}
func (op *AddField) StateForwards(appLabel string, state *ProjectState) error {
	f := op.Field.Clone()
	if f.Name == "" {
		f.Name = op.Name
	}
	return state.AddField(appLabel, op.ModelName, f, op.preserveDefault())
}
func (op *AddField) DatabaseForwards(ctx context.Context, appLabel string, schemaEditor backend.SchemaEditor, fromState, toState *ProjectState) error {
	toModel, ok := toState.GetModel(appLabel, op.ModelName)
	if !ok || !allowMigrateModelOp(schemaEditor, appLabel, toModel) {
		return nil
	}
	field, ok := toModel.GetField(op.Name)
	if !ok {
		return dberr.NewFieldError(fmt.Sprintf("field %s.%s.%s not found in toState", appLabel, op.ModelName, op.Name), nil)
	}
	b := backendFromEditor(schemaEditor)
	if field.IsManyToMany() {
		if field.Relation != nil && field.Relation.Through == "" {
			m2mSpec, err := implicitM2MTableSpec(toState, toModel, *field, b)
			if err != nil {
				return err
			}
			return schemaEditor.CreateTable(ctx, m2mSpec)
		}
		return nil
	}
	if !field.IsConcrete() {
		return nil
	}
	fCopy := field.Clone()
	if !op.preserveDefault() && op.Field.HasDefault {
		fCopy.HasDefault = true
		fCopy.Default = op.Field.Default
	}
	colSpec, err := fCopy.ColumnSpec(toState, toModel, b)
	if err != nil {
		return err
	}
	tableName := toModel.EffectiveDBTable()
	if err := schemaEditor.AddColumn(ctx, tableName, colSpec); err != nil {
		return err
	}
	if fCopy.DBIndex && !fCopy.PrimaryKey && !fCopy.Unique {
		if !fCopy.IsRelation() || b == nil || b.Features().IndexesForeignKeys() {
			idxDigest := backend.NamesDigestLen(8, tableName, colSpec.Name)
			if err := schemaEditor.CreateIndex(ctx, tableName, backend.IndexSpec{
				Name:    truncateName(b, fmt.Sprintf("%s_%s_%s_idx", tableName, colSpec.Name, idxDigest)),
				Table:   tableName,
				Columns: []string{colSpec.Name},
			}); err != nil {
				return err
			}
		}
	}
	return nil
}
func (op *AddField) DatabaseBackwards(ctx context.Context, appLabel string, schemaEditor backend.SchemaEditor, fromState, toState *ProjectState) error {
	fromModel, ok := fromState.GetModel(appLabel, op.ModelName)
	if !ok || !allowMigrateModelOp(schemaEditor, appLabel, fromModel) {
		return nil
	}
	field, ok := fromModel.GetField(op.Name)
	if !ok {
		return nil
	}
	b := backendFromEditor(schemaEditor)
	if field.IsManyToMany() {
		if field.Relation != nil && field.Relation.Through == "" {
			m2mSpec, err := implicitM2MTableSpec(fromState, fromModel, *field, b)
			if err != nil {
				return err
			}
			return schemaEditor.DropTable(ctx, m2mSpec.Name, false)
		}
		return nil
	}
	if !field.IsConcrete() {
		return nil
	}
	return schemaEditor.DropColumn(ctx, fromModel.EffectiveDBTable(), field.EffectiveColumn())
}
func (op *AddField) Reduce(other Operation, appLabel string) ReduceResult {
	if res, ok := reduceElidable(op, other); ok {
		return res
	}
	switch o := other.(type) {
	case *AlterField:
		if strings.EqualFold(op.ModelName, o.ModelName) && strings.EqualFold(op.Name, o.Name) {
			return ReduceResult{Reduced: true, Ops: []Operation{&AddField{
				ModelName:       op.ModelName,
				Name:            o.Name,
				Field:           o.Field.Clone(),
				PreserveDefault: o.PreserveDefault,
			}}}
		}
	case *RemoveField:
		if strings.EqualFold(op.ModelName, o.ModelName) && strings.EqualFold(op.Name, o.Name) {
			return ReduceResult{Reduced: true, Ops: nil}
		}
	case *RenameField:
		if strings.EqualFold(op.ModelName, o.ModelName) && strings.EqualFold(op.Name, o.OldName) {
			f := op.Field.Clone()
			oldAtt := f.EffectiveAttname()
			oldCol := f.EffectiveColumn()
			f.Name = o.NewName
			if f.Attname == "" || f.Attname == oldAtt {
				if f.Type == "ForeignKey" || f.Type == "OneToOneField" {
					f.Attname = o.NewName + "_id"
				} else {
					f.Attname = o.NewName
				}
			}
			if f.Column == "" || f.Column == oldCol {
				f.Column = f.Attname
			}
			f.ORMField = nil
			return ReduceResult{Reduced: true, Ops: []Operation{&AddField{
				ModelName:       op.ModelName,
				Name:            o.NewName,
				Field:           f,
				PreserveDefault: op.PreserveDefault,
			}}}
		}
	}
	return ReduceResult{CanSkip: !other.ReferencesField(op.ModelName, op.Name, appLabel)}
}

// RemoveField removes a field from a model.
type RemoveField struct {
	ModelName  string
	Name       string
	IsElidable bool
}

func (op *RemoveField) Deconstruct() (string, []any, map[string]any) {
	return "RemoveField", nil, map[string]any{
		"model_name": op.ModelName,
		"name":       op.Name,
	}
}
func (op *RemoveField) Reversible() bool { return true }
func (op *RemoveField) Atomic() *bool    { return Bool(false) }
func (op *RemoveField) Elidable() bool   { return op.IsElidable }
func (op *RemoveField) Describe() string {
	return fmt.Sprintf("Remove field %s from %s", op.Name, op.ModelName)
}
func (op *RemoveField) MigrationNameFragment() string {
	return fmt.Sprintf("remove_%s_%s", strings.ToLower(op.ModelName), strings.ToLower(op.Name))
}
func (op *RemoveField) ReferencesModel(name, appLabel string) bool {
	return strings.EqualFold(name, op.ModelName)
}
func (op *RemoveField) ReferencesField(modelName, name, appLabel string) bool {
	return strings.EqualFold(modelName, op.ModelName) && name == op.Name
}
func (op *RemoveField) StateForwards(appLabel string, state *ProjectState) error {
	return state.RemoveField(appLabel, op.ModelName, op.Name)
}
func (op *RemoveField) DatabaseForwards(ctx context.Context, appLabel string, schemaEditor backend.SchemaEditor, fromState, toState *ProjectState) error {
	fromModel, ok := fromState.GetModel(appLabel, op.ModelName)
	if !ok || !allowMigrateModelOp(schemaEditor, appLabel, fromModel) {
		return nil
	}
	field, ok := fromModel.GetField(op.Name)
	if !ok {
		return dberr.NewFieldError(fmt.Sprintf("field %s.%s.%s not found in fromState", appLabel, op.ModelName, op.Name), nil)
	}
	b := backendFromEditor(schemaEditor)
	if field.IsManyToMany() {
		if field.Relation != nil && field.Relation.Through == "" {
			m2mSpec, err := implicitM2MTableSpec(fromState, fromModel, *field, b)
			if err != nil {
				return err
			}
			return schemaEditor.DropTable(ctx, m2mSpec.Name, false)
		}
		return nil
	}
	if !field.IsConcrete() {
		return nil
	}
	return schemaEditor.DropColumn(ctx, fromModel.EffectiveDBTable(), field.EffectiveColumn())
}
func (op *RemoveField) DatabaseBackwards(ctx context.Context, appLabel string, schemaEditor backend.SchemaEditor, fromState, toState *ProjectState) error {
	toModel, ok := toState.GetModel(appLabel, op.ModelName)
	if !ok || !allowMigrateModelOp(schemaEditor, appLabel, toModel) {
		return nil
	}
	field, ok := toModel.GetField(op.Name)
	if !ok {
		return dberr.NewFieldError(fmt.Sprintf("field %s.%s.%s not found in toState", appLabel, op.ModelName, op.Name), nil)
	}
	b := backendFromEditor(schemaEditor)
	if field.IsManyToMany() {
		if field.Relation != nil && field.Relation.Through == "" {
			m2mSpec, err := implicitM2MTableSpec(toState, toModel, *field, b)
			if err != nil {
				return err
			}
			return schemaEditor.CreateTable(ctx, m2mSpec)
		}
		return nil
	}
	if !field.IsConcrete() {
		return nil
	}
	colSpec, err := field.ColumnSpec(toState, toModel, b)
	if err != nil {
		return err
	}
	return schemaEditor.AddColumn(ctx, toModel.EffectiveDBTable(), colSpec)
}
func (op *RemoveField) Reduce(other Operation, appLabel string) ReduceResult {
	if res, ok := reduceElidable(op, other); ok {
		return res
	}
	if dm, ok := other.(*DeleteModel); ok && strings.EqualFold(op.ModelName, dm.Name) {
		return ReduceResult{Reduced: true, Ops: []Operation{dm}}
	}
	return ReduceResult{CanSkip: !other.ReferencesField(op.ModelName, op.Name, appLabel)}
}

// AlterField alters a field's definition on a model.
type AlterField struct {
	ModelName       string
	Name            string
	Field           FieldState
	PreserveDefault *bool // nil defaults to true
	IsElidable      bool
}

func (op *AlterField) preserveDefault() bool {
	if op.PreserveDefault == nil {
		return true
	}
	return *op.PreserveDefault
}
func (op *AlterField) Deconstruct() (string, []any, map[string]any) {
	kwargs := map[string]any{
		"model_name": op.ModelName,
		"name":       op.Name,
		"field":      op.Field,
	}
	if op.PreserveDefault != nil && !*op.PreserveDefault {
		kwargs["preserve_default"] = false
	}
	return "AlterField", nil, kwargs
}
func (op *AlterField) Reversible() bool { return true }
func (op *AlterField) Atomic() *bool    { return Bool(false) }
func (op *AlterField) Elidable() bool   { return op.IsElidable }
func (op *AlterField) Describe() string {
	return fmt.Sprintf("Alter field %s on %s", op.Name, op.ModelName)
}
func (op *AlterField) MigrationNameFragment() string {
	return fmt.Sprintf("alter_%s_%s", strings.ToLower(op.ModelName), strings.ToLower(op.Name))
}
func (op *AlterField) ReferencesModel(name, appLabel string) bool {
	if strings.EqualFold(name, op.ModelName) {
		return true
	}
	return fieldReferencesModel(op.ModelName, appLabel, op.Field, name, appLabel)
}
func (op *AlterField) ReferencesField(modelName, name, appLabel string) bool {
	if strings.EqualFold(modelName, op.ModelName) && name == op.Name {
		return true
	}
	return fieldReferencesField(op.ModelName, &op.Field, appLabel, modelName, name)
}
func (op *AlterField) StateForwards(appLabel string, state *ProjectState) error {
	f := op.Field.Clone()
	if f.Name == "" {
		f.Name = op.Name
	}
	return state.AlterField(appLabel, op.ModelName, op.Name, f, op.preserveDefault())
}
func (op *AlterField) DatabaseForwards(ctx context.Context, appLabel string, schemaEditor backend.SchemaEditor, fromState, toState *ProjectState) error {
	toModel, ok := toState.GetModel(appLabel, op.ModelName)
	if !ok || !allowMigrateModelOp(schemaEditor, appLabel, toModel) {
		return nil
	}
	fromModel, ok := fromState.GetModel(appLabel, op.ModelName)
	if !ok {
		return nil
	}
	oldField, ok1 := fromModel.GetField(op.Name)
	newField, ok2 := toModel.GetField(op.Name)
	if !ok1 || !ok2 {
		return nil
	}
	b := backendFromEditor(schemaEditor)
	if oldField.IsManyToMany() && newField.IsManyToMany() {
		if oldField.Relation != nil && newField.Relation != nil && oldField.Relation.Through == "" && newField.Relation.Through == "" {
			oldM2M, err := implicitM2MTableSpec(fromState, fromModel, *oldField, b)
			if err != nil {
				return err
			}
			newM2M, err := implicitM2MTableSpec(toState, toModel, *newField, b)
			if err != nil {
				return err
			}
			if oldM2M.Name != newM2M.Name {
				return schemaEditor.RenameTable(ctx, oldM2M.Name, newM2M.Name)
			}
		}
		return nil
	}
	if !oldField.IsConcrete() || !newField.IsConcrete() {
		return nil
	}
	if oldField.GeneratedSQL != "" || newField.GeneratedSQL != "" {
		if oldField.GeneratedSQL != newField.GeneratedSQL || oldField.GeneratedPersist != newField.GeneratedPersist {
			return dberr.NewValidationError(fmt.Sprintf(
				"Modifying GeneratedFields is not supported - the field %s.%s.%s must be removed and re-added with the new definition.",
				appLabel, toModel.Name, op.Name,
			), "invalid", nil)
		}
	}
	newCopy := newField.Clone()
	if !op.preserveDefault() && op.Field.HasDefault {
		newCopy.HasDefault = true
		newCopy.Default = op.Field.Default
	}
	oldCol, err := oldField.ColumnSpec(fromState, fromModel, b)
	if err != nil {
		return err
	}
	newCol, err := newCopy.ColumnSpec(toState, toModel, b)
	if err != nil {
		return err
	}
	hadIdx := oldField.DBIndex && !oldField.PrimaryKey && !oldField.Unique
	hasIdx := newCopy.DBIndex && !newCopy.PrimaryKey && !newCopy.Unique
	if !columnSpecAlterNeeded(oldCol, newCol) && hadIdx == hasIdx {
		return nil
	}
	tableName := toModel.EffectiveDBTable()
	relUpdates, err := prepareReferencingFKUpdates(ctx, schemaEditor, fromState, toState, fromModel, toModel, *oldField, newCopy, oldCol, newCol, b)
	if err != nil {
		return err
	}
	for _, ru := range relUpdates {
		for _, fkName := range ru.fkConstraintNames {
			if err := schemaEditor.DropConstraint(ctx, ru.relTable, fkName); err != nil {
				return err
			}
		}
	}
	me := asMigrationEditor(schemaEditor)
	if oldCol.Nullable && !newCol.Nullable && me != nil && me.DB() != nil && me.Backend() != nil && me.Backend().Vendor() != "sqlite" {
		ops := me.Operations()
		qt := ops.QuoteName(tableName)
		qc := ops.QuoteName(newCol.Name)
		if newCol.DBDefaultSQL != "" {
			if err := me.Execute(ctx, fmt.Sprintf("UPDATE %s SET %s = %s WHERE %s IS NULL", qt, qc, newCol.DBDefaultSQL, qc)); err != nil {
				return err
			}
		} else if !op.preserveDefault() && newCol.HasDefault {
			if qDef, qerr := schemaEditor.QuoteValue(newCol.Default); qerr == nil {
				if err := me.Execute(ctx, fmt.Sprintf("UPDATE %s SET %s = %s WHERE %s IS NULL", qt, qc, qDef, qc)); err != nil {
					return err
				}
			}
		}
	}
	oldOwnFK := oldCol.References != nil && oldCol.References.CreateConstraint
	newOwnFK := newCol.References != nil && newCol.References.CreateConstraint
	ownFKChanged := oldOwnFK && (!newOwnFK ||
		oldCol.References.ToTable != newCol.References.ToTable ||
		oldCol.References.ToColumn != newCol.References.ToColumn ||
		oldCol.References.Deferrable != newCol.References.Deferrable)
	isNonSQLite := me != nil && me.DB() != nil && me.Backend() != nil && me.Backend().Vendor() != "sqlite"

	if ownFKChanged && isNonSQLite && me.DB().Introspection() != nil {
		if cons, cerr := me.DB().Introspection().Constraints(ctx, tableName); cerr == nil {
			for cName, ci := range cons {
				if ci.ForeignKey != nil && len(ci.Columns) == 1 && ci.Columns[0] == oldCol.Name {
					if err := schemaEditor.DropConstraint(ctx, tableName, cName); err != nil {
						return err
					}
				}
			}
		}
	}
	if oldCol.PrimaryKey && !newCol.PrimaryKey && isNonSQLite && me.DB().Introspection() != nil {
		if cons, cerr := me.DB().Introspection().Constraints(ctx, tableName); cerr == nil {
			for cName, ci := range cons {
				if ci.PrimaryKey {
					if err := schemaEditor.DropConstraint(ctx, tableName, cName); err != nil {
						return err
					}
					break
				}
			}
		}
	}
	if err := schemaEditor.AlterColumn(ctx, tableName, oldCol, newCol); err != nil {
		return err
	}
	if newOwnFK && (!oldOwnFK || ownFKChanged) && isNonSQLite {
		fkName := truncateName(b, fmt.Sprintf("%s_%s_%s_fk_%s_%s", tableName, newCol.Name, backend.NamesDigestLen(8, tableName, newCol.Name), newCol.References.ToTable, newCol.References.ToColumn))
		if err := schemaEditor.AddConstraint(ctx, tableName, backend.ConstraintSpec{
			Type:       backend.ConstraintForeignKey,
			Name:       fkName,
			Columns:    []string{newCol.Name},
			ForeignKey: newCol.References,
		}); err != nil {
			return err
		}
	}
	if !oldCol.PrimaryKey && newCol.PrimaryKey && isNonSQLite {
		if err := schemaEditor.AddConstraint(ctx, tableName, backend.ConstraintSpec{
			Type:    backend.ConstraintPrimaryKey,
			Name:    truncateName(b, tableName+"_pkey"),
			Columns: []string{newCol.Name},
		}); err != nil {
			return err
		}
	}
	for _, ru := range relUpdates {
		if err := schemaEditor.AlterColumn(ctx, ru.relTable, ru.oldRelCol, ru.newRelCol); err != nil {
			return err
		}
		if ru.readdFK && ru.newRelCol.References != nil {
			fkName := ru.readdName
			if fkName == "" {
				fkName = truncateName(b, fmt.Sprintf("%s_%s_%s_fk_%s_%s", ru.relTable, ru.newRelCol.Name, backend.NamesDigestLen(8, ru.relTable, ru.newRelCol.Name), ru.newRelCol.References.ToTable, ru.newRelCol.References.ToColumn))
			}
			if err := schemaEditor.AddConstraint(ctx, ru.relTable, backend.ConstraintSpec{
				Type:       backend.ConstraintForeignKey,
				Name:       fkName,
				Columns:    []string{ru.newRelCol.Name},
				ForeignKey: ru.newRelCol.References,
			}); err != nil {
				return err
			}
		}
	}
	// Handle DBIndex transitions on AlterField.
	if hadIdx && !hasIdx {
		idxName := truncateName(b, fmt.Sprintf("%s_%s_%s_idx", tableName, oldCol.Name, backend.NamesDigestLen(8, tableName, oldCol.Name)))
		_ = schemaEditor.DropIndex(ctx, tableName, idxName)
	} else if !hadIdx && hasIdx {
		idxName := truncateName(b, fmt.Sprintf("%s_%s_%s_idx", tableName, newCol.Name, backend.NamesDigestLen(8, tableName, newCol.Name)))
		if err := schemaEditor.CreateIndex(ctx, tableName, backend.IndexSpec{
			Name:    idxName,
			Table:   tableName,
			Columns: []string{newCol.Name},
		}); err != nil {
			return err
		}
	}
	return nil
}
func (op *AlterField) DatabaseBackwards(ctx context.Context, appLabel string, schemaEditor backend.SchemaEditor, fromState, toState *ProjectState) error {
	return op.DatabaseForwards(ctx, appLabel, schemaEditor, fromState, toState)
}

func columnSpecAlterNeeded(oldCol, newCol backend.ColumnSpec) bool {
	if oldCol.Name != newCol.Name ||
		oldCol.Type != newCol.Type ||
		oldCol.DBType != newCol.DBType ||
		oldCol.MaxLength != newCol.MaxLength ||
		oldCol.MaxDigits != newCol.MaxDigits ||
		oldCol.DecimalPlaces != newCol.DecimalPlaces ||
		oldCol.Nullable != newCol.Nullable ||
		oldCol.PrimaryKey != newCol.PrimaryKey ||
		oldCol.AutoIncrement != newCol.AutoIncrement ||
		oldCol.Unique != newCol.Unique ||
		oldCol.DBDefaultSQL != newCol.DBDefaultSQL ||
		oldCol.Collation != newCol.Collation ||
		oldCol.Comment != newCol.Comment ||
		oldCol.CheckSQL != newCol.CheckSQL ||
		oldCol.GeneratedSQL != newCol.GeneratedSQL ||
		oldCol.GeneratedPersisted != newCol.GeneratedPersisted {
		return true
	}
	oldFK := oldCol.References != nil && oldCol.References.CreateConstraint
	newFK := newCol.References != nil && newCol.References.CreateConstraint
	if oldFK != newFK {
		return true
	}
	if oldFK && newFK {
		if oldCol.References.ToTable != newCol.References.ToTable ||
			oldCol.References.ToColumn != newCol.References.ToColumn ||
			oldCol.References.Deferrable != newCol.References.Deferrable {
			return true
		}
	}
	return false
}

type referencingFKUpdate struct {
	relTable          string
	oldRelCol         backend.ColumnSpec
	newRelCol         backend.ColumnSpec
	fkConstraintNames []string
	readdFK           bool
	readdName         string
}

func prepareReferencingFKUpdates(
	ctx context.Context,
	schemaEditor backend.SchemaEditor,
	fromState, toState *ProjectState,
	fromModel, toModel *ModelState,
	oldField, newField FieldState,
	oldCol, newCol backend.ColumnSpec,
	b backend.Backend,
) ([]referencingFKUpdate, error) {
	if oldCol.Type == newCol.Type &&
		oldCol.MaxLength == newCol.MaxLength &&
		oldCol.MaxDigits == newCol.MaxDigits &&
		oldCol.DecimalPlaces == newCol.DecimalPlaces &&
		oldCol.DBType == newCol.DBType &&
		oldCol.Collation == newCol.Collation {
		return nil, nil
	}
	me := asMigrationEditor(schemaEditor)
	isSQLite := me != nil && me.Backend() != nil && me.Backend().Vendor() == "sqlite"
	targetKey := NewModelKey(toModel.AppLabel, toModel.Name)
	oldTable := fromModel.EffectiveDBTable()
	var intro backend.Introspection
	if !isSQLite && me != nil && me.DB() != nil {
		intro = me.DB().Introspection()
	}

	var updates []referencingFKUpdate
	for _, k := range toState.SortedModelKeys() {
		relToModel := toState.Models[k]
		if !shouldMigrateModel(relToModel) {
			continue
		}
		relFromModel, ok := fromState.Models[k]
		if !ok {
			continue
		}
		for _, rf := range relToModel.Fields {
			if rf.Relation == nil || (rf.Relation.Kind != "fk" && rf.Relation.Kind != "o2o" && rf.Type != "ForeignKey" && rf.Type != "OneToOneField") {
				continue
			}
			tk, ok := rf.ResolvedTargetKey(relToModel.AppLabel, relToModel.Name)
			if !ok || tk != targetKey {
				continue
			}
			pointsToField := rf.Relation.ToField == oldField.Name || (rf.Relation.ToField == "" && oldField.PrimaryKey)
			if !pointsToField {
				continue
			}
			oldRF, ok := relFromModel.GetField(rf.Name)
			if !ok {
				continue
			}
			oldRelCol, err := oldRF.ColumnSpec(fromState, relFromModel, b)
			if err != nil {
				return nil, err
			}
			newRelCol, err := rf.ColumnSpec(toState, relToModel, b)
			if err != nil {
				return nil, err
			}
			relTable := relToModel.EffectiveDBTable()
			var fkNames []string
			if intro != nil {
				cons, err := intro.Constraints(ctx, relTable)
				if err != nil {
					return nil, err
				}
				for cName, ci := range cons {
					if ci.ForeignKey != nil && strings.EqualFold(ci.ForeignKey.Table, oldTable) && len(ci.Columns) == 1 && ci.Columns[0] == oldRelCol.Name {
						fkNames = append(fkNames, cName)
					}
				}
			}
			readdName := ""
			if len(fkNames) > 0 {
				readdName = fkNames[0]
			}
			updates = append(updates, referencingFKUpdate{
				relTable:          relTable,
				oldRelCol:         oldRelCol,
				newRelCol:         newRelCol,
				fkConstraintNames: fkNames,
				readdFK:           !isSQLite && rf.Relation.HasDBConstraint() && newRelCol.References != nil && newRelCol.References.CreateConstraint,
				readdName:         readdName,
			})
		}

		if !oldField.PrimaryKey {
			continue
		}
		for _, m2m := range relToModel.Fields {
			if !m2m.IsManyToMany() || m2m.Relation == nil || m2m.Relation.Through != "" {
				continue
			}
			oldM2MField, ok := relFromModel.GetField(m2m.Name)
			if !ok {
				continue
			}
			oldM2MSpec, err := implicitM2MTableSpec(fromState, relFromModel, *oldM2MField, b)
			if err != nil {
				return nil, err
			}
			newM2MSpec, err := implicitM2MTableSpec(toState, relToModel, m2m, b)
			if err != nil {
				return nil, err
			}
			m2mTable := newM2MSpec.Name
			var cons map[string]backend.ConstraintInfo
			for ciIdx := 0; ciIdx < len(oldM2MSpec.Columns) && ciIdx < len(newM2MSpec.Columns); ciIdx++ {
				oc := oldM2MSpec.Columns[ciIdx]
				nc := newM2MSpec.Columns[ciIdx]
				if oc.References == nil || !strings.EqualFold(oc.References.ToTable, oldTable) || oc.References.ToColumn != oldCol.Name {
					continue
				}
				var fkNames []string
				if intro != nil {
					if cons == nil {
						cons, err = intro.Constraints(ctx, m2mTable)
						if err != nil {
							return nil, err
						}
					}
					for cName, cInfo := range cons {
						if cInfo.ForeignKey != nil && strings.EqualFold(cInfo.ForeignKey.Table, oldTable) && len(cInfo.Columns) == 1 && cInfo.Columns[0] == oc.Name {
							fkNames = append(fkNames, cName)
						}
					}
				}
				readdName := ""
				if len(fkNames) > 0 {
					readdName = fkNames[0]
				}
				updates = append(updates, referencingFKUpdate{
					relTable:          m2mTable,
					oldRelCol:         oc,
					newRelCol:         nc,
					fkConstraintNames: fkNames,
					readdFK:           !isSQLite && m2m.Relation.HasDBConstraint() && nc.References != nil && nc.References.CreateConstraint,
					readdName:         readdName,
				})
			}
		}
	}
	return updates, nil
}
func (op *AlterField) Reduce(other Operation, appLabel string) ReduceResult {
	if res, ok := reduceElidable(op, other); ok {
		return res
	}
	switch o := other.(type) {
	case *AlterField:
		if strings.EqualFold(op.ModelName, o.ModelName) && strings.EqualFold(op.Name, o.Name) {
			return ReduceResult{Reduced: true, Ops: []Operation{o}}
		}
	case *RemoveField:
		if strings.EqualFold(op.ModelName, o.ModelName) && strings.EqualFold(op.Name, o.Name) {
			return ReduceResult{Reduced: true, Ops: []Operation{o}}
		}
	case *RenameField:
		if strings.EqualFold(op.ModelName, o.ModelName) && strings.EqualFold(op.Name, o.OldName) && !op.Field.DBColumnSet && (op.Field.Column == "" || op.Field.Column == op.Field.EffectiveAttname()) {
			nf := op.Field.Clone()
			oldAtt := nf.EffectiveAttname()
			oldCol := nf.EffectiveColumn()
			nf.Name = o.NewName
			if nf.Attname == "" || nf.Attname == oldAtt {
				if nf.Type == "ForeignKey" || nf.Type == "OneToOneField" {
					nf.Attname = o.NewName + "_id"
				} else {
					nf.Attname = o.NewName
				}
			}
			if nf.Column == "" || nf.Column == oldCol {
				nf.Column = nf.Attname
			}
			nf.ORMField = nil
			return ReduceResult{Reduced: true, Ops: []Operation{
				o,
				&AlterField{
					ModelName:       op.ModelName,
					Name:            o.NewName,
					Field:           nf,
					PreserveDefault: op.PreserveDefault,
				},
			}}
		}
	}
	return ReduceResult{CanSkip: !other.ReferencesField(op.ModelName, op.Name, appLabel)}
}

// RenameField renames a field on a model (and its column unless explicitly overridden).
type RenameField struct {
	ModelName  string
	OldName    string
	NewName    string
	IsElidable bool
}

func (op *RenameField) Deconstruct() (string, []any, map[string]any) {
	return "RenameField", nil, map[string]any{
		"model_name": op.ModelName,
		"old_name":   op.OldName,
		"new_name":   op.NewName,
	}
}
func (op *RenameField) Reversible() bool { return true }
func (op *RenameField) Atomic() *bool    { return Bool(false) }
func (op *RenameField) Elidable() bool   { return op.IsElidable }
func (op *RenameField) Describe() string {
	return fmt.Sprintf("Rename field %s on %s to %s", op.OldName, op.ModelName, op.NewName)
}
func (op *RenameField) MigrationNameFragment() string {
	return fmt.Sprintf("rename_%s_%s_%s", strings.ToLower(op.OldName), strings.ToLower(op.ModelName), strings.ToLower(op.NewName))
}
func (op *RenameField) ReferencesModel(name, appLabel string) bool {
	return strings.EqualFold(name, op.ModelName)
}
func (op *RenameField) ReferencesField(modelName, name, appLabel string) bool {
	return op.ReferencesModel(modelName, appLabel) && (strings.EqualFold(name, op.OldName) || strings.EqualFold(name, op.NewName))
}
func (op *RenameField) StateForwards(appLabel string, state *ProjectState) error {
	return state.RenameField(appLabel, op.ModelName, op.OldName, op.NewName)
}
func (op *RenameField) DatabaseForwards(ctx context.Context, appLabel string, schemaEditor backend.SchemaEditor, fromState, toState *ProjectState) error {
	return renameFieldDB(ctx, appLabel, op.ModelName, op.OldName, op.NewName, schemaEditor, fromState, toState)
}
func (op *RenameField) DatabaseBackwards(ctx context.Context, appLabel string, schemaEditor backend.SchemaEditor, fromState, toState *ProjectState) error {
	return renameFieldDB(ctx, appLabel, op.ModelName, op.NewName, op.OldName, schemaEditor, fromState, toState)
}
func renameFieldDB(ctx context.Context, appLabel, modelName, oldName, newName string, schemaEditor backend.SchemaEditor, fromState, toState *ProjectState) error {
	toModel, ok := toState.GetModel(appLabel, modelName)
	if !ok || !allowMigrateModelOp(schemaEditor, appLabel, toModel) {
		return nil
	}
	fromModel, ok := fromState.GetModel(appLabel, modelName)
	if !ok {
		return nil
	}
	oldField, ok1 := fromModel.GetField(oldName)
	newField, ok2 := toModel.GetField(newName)
	if !ok1 || !ok2 {
		return nil
	}
	b := backendFromEditor(schemaEditor)
	if oldField.IsManyToMany() && newField.IsManyToMany() {
		if oldField.Relation != nil && newField.Relation != nil && oldField.Relation.Through == "" && newField.Relation.Through == "" {
			oldM2M, err := implicitM2MTableSpec(fromState, fromModel, *oldField, b)
			if err != nil {
				return err
			}
			newM2M, err := implicitM2MTableSpec(toState, toModel, *newField, b)
			if err != nil {
				return err
			}
			if oldM2M.Name != newM2M.Name {
				return schemaEditor.RenameTable(ctx, oldM2M.Name, newM2M.Name)
			}
		}
		return nil
	}
	if !oldField.IsConcrete() || !newField.IsConcrete() {
		return nil
	}
	oldCol, err := oldField.ColumnSpec(fromState, fromModel, b)
	if err != nil {
		return err
	}
	newCol, err := newField.ColumnSpec(toState, toModel, b)
	if err != nil {
		return err
	}
	if oldCol.Name == newCol.Name {
		return nil
	}
	return schemaEditor.AlterColumn(ctx, toModel.EffectiveDBTable(), oldCol, newCol)
}
func (op *RenameField) Reduce(other Operation, appLabel string) ReduceResult {
	if res, ok := reduceElidable(op, other); ok {
		return res
	}
	if rf, ok := other.(*RenameField); ok && strings.EqualFold(op.ModelName, rf.ModelName) && strings.EqualFold(op.NewName, rf.OldName) {
		return ReduceResult{Reduced: true, Ops: []Operation{&RenameField{
			ModelName: op.ModelName,
			OldName:   op.OldName,
			NewName:   rf.NewName,
		}}}
	}
	return ReduceResult{CanSkip: !other.ReferencesField(op.ModelName, op.OldName, appLabel) && !other.ReferencesField(op.ModelName, op.NewName, appLabel)}
}

// --- Index & Constraint Operations ---

// AddIndex adds an index to a model.
type AddIndex struct {
	ModelName  string
	Index      IndexState
	IsElidable bool
}

func (op *AddIndex) Deconstruct() (string, []any, map[string]any) {
	return "AddIndex", nil, map[string]any{"model_name": op.ModelName, "index": op.Index}
}
func (op *AddIndex) Reversible() bool { return true }
func (op *AddIndex) Atomic() *bool    { return Bool(false) }
func (op *AddIndex) Elidable() bool   { return op.IsElidable }
func (op *AddIndex) Describe() string {
	return fmt.Sprintf("Create index %s on model %s", op.Index.Name, op.ModelName)
}
func (op *AddIndex) MigrationNameFragment() string {
	return fmt.Sprintf("%s_%s", strings.ToLower(op.ModelName), strings.ToLower(op.Index.Name))
}
func (op *AddIndex) ReferencesModel(name, appLabel string) bool {
	return strings.EqualFold(name, op.ModelName)
}
func (op *AddIndex) ReferencesField(modelName, name, appLabel string) bool {
	if !op.ReferencesModel(modelName, appLabel) {
		return false
	}
	for _, f := range op.Index.Fields {
		if strings.TrimPrefix(f, "-") == name {
			return true
		}
	}
	for _, c := range op.Index.Columns {
		if c == name {
			return true
		}
	}
	for _, inc := range op.Index.Include {
		if inc == name {
			return true
		}
	}
	return len(op.Index.Expressions) > 0
}
func (op *AddIndex) StateForwards(appLabel string, state *ProjectState) error {
	if op.Index.Name == "" {
		return dberr.NewFieldError("AddIndex requires Index.Name to be set", nil)
	}
	return state.AddIndex(appLabel, op.ModelName, op.Index)
}
func (op *AddIndex) DatabaseForwards(ctx context.Context, appLabel string, schemaEditor backend.SchemaEditor, fromState, toState *ProjectState) error {
	ms, ok := toState.GetModel(appLabel, op.ModelName)
	if !ok || !allowMigrateModelOp(schemaEditor, appLabel, ms) {
		return nil
	}
	spec, err := op.Index.ToIndexSpec(ms, backendFromEditor(schemaEditor))
	if err != nil {
		return err
	}
	return schemaEditor.CreateIndex(ctx, ms.EffectiveDBTable(), spec)
}
func (op *AddIndex) DatabaseBackwards(ctx context.Context, appLabel string, schemaEditor backend.SchemaEditor, fromState, toState *ProjectState) error {
	ms, ok := fromState.GetModel(appLabel, op.ModelName)
	if !ok || !allowMigrateModelOp(schemaEditor, appLabel, ms) {
		return nil
	}
	return schemaEditor.DropIndex(ctx, ms.EffectiveDBTable(), op.Index.Name)
}
func (op *AddIndex) Reduce(other Operation, appLabel string) ReduceResult {
	if res, ok := reduceElidable(op, other); ok {
		return res
	}
	switch o := other.(type) {
	case *RemoveIndex:
		if strings.EqualFold(op.ModelName, o.ModelName) && op.Index.Name == o.Name {
			return ReduceResult{Reduced: true, Ops: nil}
		}
	case *RenameIndex:
		if strings.EqualFold(op.ModelName, o.ModelName) && op.Index.Name == o.OldName {
			idx := op.Index.Clone()
			idx.Name = o.NewName
			return ReduceResult{Reduced: true, Ops: []Operation{&AddIndex{
				ModelName: op.ModelName,
				Index:     idx,
			}}}
		}
	}
	return ReduceResult{CanSkip: !op.referencesOtherModelOrFields(other, appLabel)}
}
func (op *AddIndex) referencesOtherModelOrFields(other Operation, appLabel string) bool {
	if !other.ReferencesModel(op.ModelName, appLabel) {
		return false
	}
	if len(op.Index.Fields) == 0 && len(op.Index.Columns) == 0 {
		return true
	}
	for _, f := range op.Index.Fields {
		if other.ReferencesField(op.ModelName, strings.TrimPrefix(f, "-"), appLabel) {
			return true
		}
	}
	for _, c := range op.Index.Columns {
		if other.ReferencesField(op.ModelName, c, appLabel) {
			return true
		}
	}
	return false
}

// RemoveIndex removes an index by name from a model.
type RemoveIndex struct {
	ModelName  string
	Name       string
	IsElidable bool
}

func (op *RemoveIndex) Deconstruct() (string, []any, map[string]any) {
	return "RemoveIndex", nil, map[string]any{"model_name": op.ModelName, "name": op.Name}
}
func (op *RemoveIndex) Reversible() bool { return true }
func (op *RemoveIndex) Atomic() *bool    { return Bool(false) }
func (op *RemoveIndex) Elidable() bool   { return op.IsElidable }
func (op *RemoveIndex) Describe() string {
	return fmt.Sprintf("Remove index %s from %s", op.Name, op.ModelName)
}
func (op *RemoveIndex) MigrationNameFragment() string {
	return fmt.Sprintf("remove_%s_%s", strings.ToLower(op.ModelName), strings.ToLower(op.Name))
}
func (op *RemoveIndex) ReferencesModel(name, appLabel string) bool {
	return strings.EqualFold(name, op.ModelName)
}
func (op *RemoveIndex) ReferencesField(modelName, name, appLabel string) bool {
	return op.ReferencesModel(modelName, appLabel)
}
func (op *RemoveIndex) StateForwards(appLabel string, state *ProjectState) error {
	return state.RemoveIndex(appLabel, op.ModelName, op.Name)
}
func (op *RemoveIndex) DatabaseForwards(ctx context.Context, appLabel string, schemaEditor backend.SchemaEditor, fromState, toState *ProjectState) error {
	ms, ok := fromState.GetModel(appLabel, op.ModelName)
	if !ok || !allowMigrateModelOp(schemaEditor, appLabel, ms) {
		return nil
	}
	return schemaEditor.DropIndex(ctx, ms.EffectiveDBTable(), op.Name)
}
func (op *RemoveIndex) DatabaseBackwards(ctx context.Context, appLabel string, schemaEditor backend.SchemaEditor, fromState, toState *ProjectState) error {
	ms, ok := toState.GetModel(appLabel, op.ModelName)
	if !ok || !allowMigrateModelOp(schemaEditor, appLabel, ms) {
		return nil
	}
	idx, found := ms.GetIndexByName(op.Name)
	if !found {
		return dberr.NewFieldError(fmt.Sprintf("index %q not found on %s.%s in toState", op.Name, appLabel, op.ModelName), nil)
	}
	spec, err := idx.ToIndexSpec(ms, backendFromEditor(schemaEditor))
	if err != nil {
		return err
	}
	return schemaEditor.CreateIndex(ctx, ms.EffectiveDBTable(), spec)
}
func (op *RemoveIndex) Reduce(other Operation, appLabel string) ReduceResult {
	if res, ok := reduceElidable(op, other); ok {
		return res
	}
	if dm, ok := other.(*DeleteModel); ok && strings.EqualFold(op.ModelName, dm.Name) {
		return ReduceResult{Reduced: true, Ops: []Operation{dm}}
	}
	return ReduceResult{CanSkip: !other.ReferencesModel(op.ModelName, appLabel)}
}

// RenameIndex renames an index (from OldName or unnamed OldFields) to NewName.
type RenameIndex struct {
	ModelName  string
	NewName    string
	OldName    string
	OldFields  []string
	IsElidable bool
}

func (op *RenameIndex) Deconstruct() (string, []any, map[string]any) {
	kwargs := map[string]any{
		"model_name": op.ModelName,
		"new_name":   op.NewName,
	}
	if op.OldName != "" {
		kwargs["old_name"] = op.OldName
	}
	if len(op.OldFields) > 0 {
		kwargs["old_fields"] = op.OldFields
	}
	return "RenameIndex", nil, kwargs
}
func (op *RenameIndex) Reversible() bool { return true }
func (op *RenameIndex) Atomic() *bool    { return Bool(false) }
func (op *RenameIndex) Elidable() bool   { return op.IsElidable }
func (op *RenameIndex) Describe() string {
	if op.OldName != "" {
		return fmt.Sprintf("Rename index %s on %s to %s", op.OldName, op.ModelName, op.NewName)
	}
	return fmt.Sprintf("Rename unnamed index for %v on %s to %s", op.OldFields, op.ModelName, op.NewName)
}
func (op *RenameIndex) MigrationNameFragment() string {
	if op.OldName != "" {
		return fmt.Sprintf("rename_%s_%s", strings.ToLower(op.OldName), strings.ToLower(op.NewName))
	}
	return fmt.Sprintf("rename_%s_%s_%s", strings.ToLower(op.ModelName), strings.Join(op.OldFields, "_"), strings.ToLower(op.NewName))
}
func (op *RenameIndex) ReferencesModel(name, appLabel string) bool {
	return strings.EqualFold(name, op.ModelName)
}
func (op *RenameIndex) ReferencesField(modelName, name, appLabel string) bool {
	if !op.ReferencesModel(modelName, appLabel) {
		return false
	}
	if len(op.OldFields) == 0 {
		return true
	}
	for _, f := range op.OldFields {
		if strings.TrimPrefix(f, "-") == name {
			return true
		}
	}
	return false
}
func (op *RenameIndex) StateForwards(appLabel string, state *ProjectState) error {
	if len(op.OldFields) > 0 {
		if err := state.AddIndex(appLabel, op.ModelName, IndexState{
			Name:   op.NewName,
			Fields: append([]string(nil), op.OldFields...),
		}); err != nil {
			return err
		}
		return state.AlterModelOptions(appLabel, op.ModelName, func(o *ModelOptions) {
			key := togetherKey(op.OldFields)
			kept := make([][]string, 0, len(o.IndexTogether))
			for _, it := range o.IndexTogether {
				if togetherKey(it) != key {
					kept = append(kept, it)
				}
			}
			o.IndexTogether = kept
		})
	}
	return state.RenameIndex(appLabel, op.ModelName, op.OldName, op.NewName)
}
func (op *RenameIndex) DatabaseForwards(ctx context.Context, appLabel string, schemaEditor backend.SchemaEditor, fromState, toState *ProjectState) error {
	return renameIndexDB(ctx, appLabel, op.ModelName, op.OldName, op.NewName, op.OldFields, schemaEditor, fromState, toState)
}
func (op *RenameIndex) DatabaseBackwards(ctx context.Context, appLabel string, schemaEditor backend.SchemaEditor, fromState, toState *ProjectState) error {
	if len(op.OldFields) > 0 {
		return nil
	}
	return renameIndexDB(ctx, appLabel, op.ModelName, op.NewName, op.OldName, nil, schemaEditor, fromState, toState)
}

func renameIndexDB(ctx context.Context, appLabel, modelName, oldName, newName string, oldFields []string, schemaEditor backend.SchemaEditor, fromState, toState *ProjectState) error {
	toModel, ok := toState.GetModel(appLabel, modelName)
	if !ok || !allowMigrateModelOp(schemaEditor, appLabel, toModel) {
		return nil
	}
	fromModel, ok := fromState.GetModel(appLabel, modelName)
	if !ok {
		return nil
	}
	b := backendFromEditor(schemaEditor)
	tableName := toModel.EffectiveDBTable()
	effectiveOldName := oldName
	me := asMigrationEditor(schemaEditor)
	if len(oldFields) > 0 {
		cols := fromModel.resolveFieldColumns(oldFields)
		if me != nil && me.DB() != nil && me.DB().Introspection() != nil {
			cons, err := me.DB().Introspection().Constraints(ctx, tableName)
			if err != nil {
				return err
			}
			var matching []string
			for cName, ci := range cons {
				if ci.Index && !ci.Unique && !ci.PrimaryKey && slices.Equal(ci.Columns, cols) {
					matching = append(matching, cName)
				}
			}
			if len(matching) != 1 {
				return dberr.NewValidationError(fmt.Sprintf(
					"Found wrong number (%d) of indexes for %s(%s).",
					len(matching), tableName, strings.Join(cols, ", "),
				), "invalid", nil)
			}
			effectiveOldName = matching[0]
		} else {
			effectiveOldName = indexTogetherIndexSpec(tableName, cols, b).Name
		}
	}
	if effectiveOldName == "" || effectiveOldName == newName {
		return nil
	}
	if me != nil && me.Features() != nil && me.Features().CanRenameIndex() {
		ops := me.Operations()
		switch me.Backend().Vendor() {
		case "postgresql":
			return me.Execute(ctx, fmt.Sprintf("ALTER INDEX %s RENAME TO %s", ops.QuoteName(effectiveOldName), ops.QuoteName(newName)))
		case "mysql":
			return me.Execute(ctx, fmt.Sprintf("ALTER TABLE %s RENAME INDEX %s TO %s", ops.QuoteName(tableName), ops.QuoteName(effectiveOldName), ops.QuoteName(newName)))
		}
	}
	// Fallback (SQLite3): drop old index and recreate with new name.
	newIdx, found := toModel.GetIndexByName(newName)
	if !found {
		return dberr.NewFieldError(fmt.Sprintf("index %q not found on %s.%s in toState", newName, appLabel, modelName), nil)
	}
	spec, err := newIdx.ToIndexSpec(toModel, b)
	if err != nil {
		return err
	}
	if err := schemaEditor.DropIndex(ctx, tableName, effectiveOldName); err != nil {
		return err
	}
	return schemaEditor.CreateIndex(ctx, tableName, spec)
}

func (op *RenameIndex) Reduce(other Operation, appLabel string) ReduceResult {
	if res, ok := reduceElidable(op, other); ok {
		return res
	}
	if ri, ok := other.(*RenameIndex); ok &&
		strings.EqualFold(op.ModelName, ri.ModelName) &&
		ri.OldName != "" &&
		strings.EqualFold(op.NewName, ri.OldName) {
		return ReduceResult{Reduced: true, Ops: []Operation{&RenameIndex{
			ModelName: op.ModelName,
			OldName:   op.OldName,
			OldFields: append([]string(nil), op.OldFields...),
			NewName:   ri.NewName,
		}}}
	}
	return ReduceResult{CanSkip: !other.ReferencesModel(op.ModelName, appLabel)}
}

// AddConstraint adds a table constraint to a model.
type AddConstraint struct {
	ModelName  string
	Constraint ConstraintState
	IsElidable bool
}

func (op *AddConstraint) Deconstruct() (string, []any, map[string]any) {
	return "AddConstraint", nil, map[string]any{"model_name": op.ModelName, "constraint": op.Constraint}
}
func (op *AddConstraint) Reversible() bool { return true }
func (op *AddConstraint) Atomic() *bool    { return Bool(false) }
func (op *AddConstraint) Elidable() bool   { return op.IsElidable }
func (op *AddConstraint) Describe() string {
	return fmt.Sprintf("Create constraint %s on model %s", op.Constraint.Name, op.ModelName)
}
func (op *AddConstraint) MigrationNameFragment() string {
	return fmt.Sprintf("%s_%s", strings.ToLower(op.ModelName), strings.ToLower(op.Constraint.Name))
}
func (op *AddConstraint) ReferencesModel(name, appLabel string) bool {
	return strings.EqualFold(name, op.ModelName)
}
func (op *AddConstraint) ReferencesField(modelName, name, appLabel string) bool {
	if !op.ReferencesModel(modelName, appLabel) {
		return false
	}
	for _, f := range op.Constraint.Fields {
		if f == name {
			return true
		}
	}
	for _, c := range op.Constraint.Columns {
		if c == name {
			return true
		}
	}
	for _, inc := range op.Constraint.Include {
		if inc == name {
			return true
		}
	}
	return op.Constraint.CheckSQL != ""
}
func (op *AddConstraint) StateForwards(appLabel string, state *ProjectState) error {
	return state.AddConstraint(appLabel, op.ModelName, op.Constraint)
}
func (op *AddConstraint) DatabaseForwards(ctx context.Context, appLabel string, schemaEditor backend.SchemaEditor, fromState, toState *ProjectState) error {
	ms, ok := toState.GetModel(appLabel, op.ModelName)
	if !ok || !allowMigrateModelOp(schemaEditor, appLabel, ms) {
		return nil
	}
	b := backendFromEditor(schemaEditor)
	if !op.Constraint.SupportsOnBackend(b) {
		return nil
	}
	if op.Constraint.IsUniqueIndex() {
		idxSpec, err := op.Constraint.ToUniqueIndexSpec(ms, b)
		if err != nil {
			return err
		}
		return schemaEditor.CreateIndex(ctx, ms.EffectiveDBTable(), idxSpec)
	}
	spec, err := op.Constraint.ToConstraintSpec(ms, b)
	if err != nil {
		return err
	}
	return schemaEditor.AddConstraint(ctx, ms.EffectiveDBTable(), spec)
}
func (op *AddConstraint) DatabaseBackwards(ctx context.Context, appLabel string, schemaEditor backend.SchemaEditor, fromState, toState *ProjectState) error {
	ms, ok := fromState.GetModel(appLabel, op.ModelName)
	if !ok || !allowMigrateModelOp(schemaEditor, appLabel, ms) {
		return nil
	}
	b := backendFromEditor(schemaEditor)
	if !op.Constraint.SupportsOnBackend(b) {
		return nil
	}
	if op.Constraint.IsUniqueIndex() {
		return schemaEditor.DropIndex(ctx, ms.EffectiveDBTable(), op.Constraint.Name)
	}
	spec, err := op.Constraint.ToConstraintSpec(ms, b)
	if err != nil {
		return err
	}
	return schemaEditor.DropConstraint(ctx, ms.EffectiveDBTable(), spec.Name)
}
func (op *AddConstraint) Reduce(other Operation, appLabel string) ReduceResult {
	if res, ok := reduceElidable(op, other); ok {
		return res
	}
	switch o := other.(type) {
	case *RemoveConstraint:
		if strings.EqualFold(op.ModelName, o.ModelName) && op.Constraint.Name == o.Name {
			return ReduceResult{Reduced: true, Ops: nil}
		}
	case *AlterConstraint:
		if strings.EqualFold(op.ModelName, o.ModelName) && op.Constraint.Name == o.Name {
			return ReduceResult{Reduced: true, Ops: []Operation{&AddConstraint{
				ModelName:  op.ModelName,
				Constraint: o.Constraint.Clone(),
			}}}
		}
	}
	return ReduceResult{CanSkip: !other.ReferencesModel(op.ModelName, appLabel)}
}

// RemoveConstraint drops a named constraint from a model.
type RemoveConstraint struct {
	ModelName  string
	Name       string
	IsElidable bool
}

func (op *RemoveConstraint) Deconstruct() (string, []any, map[string]any) {
	return "RemoveConstraint", nil, map[string]any{"model_name": op.ModelName, "name": op.Name}
}
func (op *RemoveConstraint) Reversible() bool { return true }
func (op *RemoveConstraint) Atomic() *bool    { return Bool(false) }
func (op *RemoveConstraint) Elidable() bool   { return op.IsElidable }
func (op *RemoveConstraint) Describe() string {
	return fmt.Sprintf("Remove constraint %s from model %s", op.Name, op.ModelName)
}
func (op *RemoveConstraint) MigrationNameFragment() string {
	return fmt.Sprintf("remove_%s_%s", strings.ToLower(op.ModelName), strings.ToLower(op.Name))
}
func (op *RemoveConstraint) ReferencesModel(name, appLabel string) bool {
	return strings.EqualFold(name, op.ModelName)
}
func (op *RemoveConstraint) ReferencesField(modelName, name, appLabel string) bool {
	return op.ReferencesModel(modelName, appLabel)
}
func (op *RemoveConstraint) StateForwards(appLabel string, state *ProjectState) error {
	return state.RemoveConstraint(appLabel, op.ModelName, op.Name)
}
func (op *RemoveConstraint) DatabaseForwards(ctx context.Context, appLabel string, schemaEditor backend.SchemaEditor, fromState, toState *ProjectState) error {
	ms, ok := fromState.GetModel(appLabel, op.ModelName)
	if !ok || !allowMigrateModelOp(schemaEditor, appLabel, ms) {
		return nil
	}
	b := backendFromEditor(schemaEditor)
	if c, found := ms.GetConstraintByName(op.Name); found {
		if !c.SupportsOnBackend(b) {
			return nil
		}
		if c.IsUniqueIndex() {
			return schemaEditor.DropIndex(ctx, ms.EffectiveDBTable(), c.Name)
		}
	}
	return schemaEditor.DropConstraint(ctx, ms.EffectiveDBTable(), op.Name)
}
func (op *RemoveConstraint) DatabaseBackwards(ctx context.Context, appLabel string, schemaEditor backend.SchemaEditor, fromState, toState *ProjectState) error {
	ms, ok := toState.GetModel(appLabel, op.ModelName)
	if !ok || !allowMigrateModelOp(schemaEditor, appLabel, ms) {
		return nil
	}
	c, found := ms.GetConstraintByName(op.Name)
	if !found {
		return dberr.NewFieldError(fmt.Sprintf("constraint %q not found on %s.%s in toState", op.Name, appLabel, op.ModelName), nil)
	}
	b := backendFromEditor(schemaEditor)
	if !c.SupportsOnBackend(b) {
		return nil
	}
	if c.IsUniqueIndex() {
		idxSpec, err := c.ToUniqueIndexSpec(ms, b)
		if err != nil {
			return err
		}
		return schemaEditor.CreateIndex(ctx, ms.EffectiveDBTable(), idxSpec)
	}
	spec, err := c.ToConstraintSpec(ms, b)
	if err != nil {
		return err
	}
	return schemaEditor.AddConstraint(ctx, ms.EffectiveDBTable(), spec)
}
func (op *RemoveConstraint) Reduce(other Operation, appLabel string) ReduceResult {
	if res, ok := reduceElidable(op, other); ok {
		return res
	}
	if dm, ok := other.(*DeleteModel); ok && strings.EqualFold(op.ModelName, dm.Name) {
		return ReduceResult{Reduced: true, Ops: []Operation{dm}}
	}
	return ReduceResult{CanSkip: !other.ReferencesModel(op.ModelName, appLabel)}
}

// AlterConstraint updates non-DDL constraint metadata (e.g. ViolationErrorMessage) in state.
type AlterConstraint struct {
	ModelName  string
	Name       string
	Constraint ConstraintState
	IsElidable bool
}

func (op *AlterConstraint) Deconstruct() (string, []any, map[string]any) {
	return "AlterConstraint", nil, map[string]any{
		"model_name": op.ModelName,
		"name":       op.Name,
		"constraint": op.Constraint,
	}
}
func (op *AlterConstraint) Reversible() bool { return true }
func (op *AlterConstraint) Atomic() *bool    { return Bool(false) }
func (op *AlterConstraint) Elidable() bool   { return op.IsElidable }
func (op *AlterConstraint) Describe() string {
	return fmt.Sprintf("Alter constraint %s on %s", op.Name, op.ModelName)
}
func (op *AlterConstraint) MigrationNameFragment() string {
	return fmt.Sprintf("alter_%s_%s", strings.ToLower(op.ModelName), strings.ToLower(op.Constraint.Name))
}
func (op *AlterConstraint) ReferencesModel(name, appLabel string) bool {
	return strings.EqualFold(name, op.ModelName)
}
func (op *AlterConstraint) ReferencesField(modelName, name, appLabel string) bool {
	return op.ReferencesModel(modelName, appLabel)
}
func (op *AlterConstraint) StateForwards(appLabel string, state *ProjectState) error {
	return state.AlterConstraint(appLabel, op.ModelName, op.Name, op.Constraint)
}
func (op *AlterConstraint) DatabaseForwards(context.Context, string, backend.SchemaEditor, *ProjectState, *ProjectState) error {
	return nil
}
func (op *AlterConstraint) DatabaseBackwards(context.Context, string, backend.SchemaEditor, *ProjectState, *ProjectState) error {
	return nil
}
func (op *AlterConstraint) Reduce(other Operation, appLabel string) ReduceResult {
	if res, ok := reduceElidable(op, other); ok {
		return res
	}
	switch o := other.(type) {
	case *AlterConstraint:
		if strings.EqualFold(op.ModelName, o.ModelName) && op.Name == o.Name {
			return ReduceResult{Reduced: true, Ops: []Operation{o}}
		}
	case *RemoveConstraint:
		if strings.EqualFold(op.ModelName, o.ModelName) && op.Name == o.Name {
			return ReduceResult{Reduced: true, Ops: []Operation{o}}
		}
	}
	return ReduceResult{CanSkip: !other.ReferencesModel(op.ModelName, appLabel)}
}

// --- Special Operations ---

// SeparateDatabaseAndState applies different operations to the database and in-memory ProjectState.
type SeparateDatabaseAndState struct {
	DatabaseOperations []Operation
	StateOperations    []Operation
	IsElidable         bool
}

func (op *SeparateDatabaseAndState) Deconstruct() (string, []any, map[string]any) {
	kwargs := map[string]any{}
	if len(op.DatabaseOperations) > 0 {
		kwargs["database_operations"] = op.DatabaseOperations
	}
	if len(op.StateOperations) > 0 {
		kwargs["state_operations"] = op.StateOperations
	}
	return "SeparateDatabaseAndState", nil, kwargs
}
func (op *SeparateDatabaseAndState) Reversible() bool {
	for _, dop := range op.DatabaseOperations {
		if !dop.Reversible() {
			return false
		}
	}
	for _, sop := range op.StateOperations {
		if !sop.Reversible() {
			return false
		}
	}
	return true
}
func (op *SeparateDatabaseAndState) Atomic() *bool                 { return Bool(false) }
func (op *SeparateDatabaseAndState) Elidable() bool                { return op.IsElidable }
func (op *SeparateDatabaseAndState) Describe() string              { return "Custom state/database change combination" }
func (op *SeparateDatabaseAndState) MigrationNameFragment() string { return "" }
func (op *SeparateDatabaseAndState) ReferencesModel(name, appLabel string) bool {
	for _, sop := range op.StateOperations {
		if sop.ReferencesModel(name, appLabel) {
			return true
		}
	}
	for _, dop := range op.DatabaseOperations {
		if dop.ReferencesModel(name, appLabel) {
			return true
		}
	}
	return false
}
func (op *SeparateDatabaseAndState) ReferencesField(modelName, name, appLabel string) bool {
	for _, sop := range op.StateOperations {
		if sop.ReferencesField(modelName, name, appLabel) {
			return true
		}
	}
	for _, dop := range op.DatabaseOperations {
		if dop.ReferencesField(modelName, name, appLabel) {
			return true
		}
	}
	return false
}
func (op *SeparateDatabaseAndState) StateForwards(appLabel string, state *ProjectState) error {
	for _, sop := range op.StateOperations {
		if err := sop.StateForwards(appLabel, state); err != nil {
			return err
		}
	}
	return nil
}
func (op *SeparateDatabaseAndState) DatabaseForwards(ctx context.Context, appLabel string, schemaEditor backend.SchemaEditor, fromState, toState *ProjectState) error {
	curFrom := fromState.Clone()
	for _, dbOp := range op.DatabaseOperations {
		curTo := curFrom.Clone()
		if err := dbOp.StateForwards(appLabel, curTo); err != nil {
			return err
		}
		if err := dbOp.DatabaseForwards(ctx, appLabel, schemaEditor, curFrom, curTo); err != nil {
			return err
		}
		curFrom = curTo
	}
	return nil
}
func (op *SeparateDatabaseAndState) DatabaseBackwards(ctx context.Context, appLabel string, schemaEditor backend.SchemaEditor, fromState, toState *ProjectState) error {
	type stepState struct {
		op        Operation
		fromState *ProjectState
		toState   *ProjectState
	}
	steps := make([]stepState, 0, len(op.DatabaseOperations))
	cur := toState.Clone()
	for _, dbOp := range op.DatabaseOperations {
		prev := cur
		next := cur.Clone()
		if err := dbOp.StateForwards(appLabel, next); err != nil {
			return err
		}
		steps = append(steps, stepState{op: dbOp, fromState: next, toState: prev})
		cur = next
	}
	for i := len(steps) - 1; i >= 0; i-- {
		s := steps[i]
		if err := s.op.DatabaseBackwards(ctx, appLabel, schemaEditor, s.fromState, s.toState); err != nil {
			return err
		}
	}
	return nil
}
func (op *SeparateDatabaseAndState) Reduce(other Operation, appLabel string) ReduceResult {
	if res, ok := reduceElidable(op, other); ok {
		return res
	}
	return ReduceResult{}
}

// RunSQLNoop is the sentinel SQL value indicating an intentional no-op SQL direction (for reversibility).
const RunSQLNoop = "-- noop"

// RunSQL executes raw SQL statements forwards and optionally backwards, with optional StateOperations.
type RunSQL struct {
	SQL               string
	Statements        []backend.SQLFragment
	ReverseSQL        string
	ReverseStatements []backend.SQLFragment
	ReverseNoop       bool
	StateOperations   []Operation
	Hints             map[string]any
	IsElidable        bool
}

func (op *RunSQL) Deconstruct() (string, []any, map[string]any) {
	kwargs := map[string]any{}
	if len(op.Statements) > 0 {
		kwargs["sql"] = op.Statements
	} else {
		kwargs["sql"] = op.SQL
	}
	if op.ReverseNoop {
		kwargs["reverse_sql"] = RunSQLNoop
	} else if len(op.ReverseStatements) > 0 {
		kwargs["reverse_sql"] = op.ReverseStatements
	} else if op.ReverseSQL != "" {
		kwargs["reverse_sql"] = op.ReverseSQL
	}
	if len(op.StateOperations) > 0 {
		kwargs["state_operations"] = op.StateOperations
	}
	if len(op.Hints) > 0 {
		kwargs["hints"] = op.Hints
	}
	return "RunSQL", nil, kwargs
}
func (op *RunSQL) Reversible() bool {
	return op.ReverseNoop || op.ReverseSQL != "" || len(op.ReverseStatements) > 0
}
func (op *RunSQL) Atomic() *bool                 { return Bool(false) }
func (op *RunSQL) Elidable() bool                { return op.IsElidable }
func (op *RunSQL) Describe() string              { return "Raw SQL operation" }
func (op *RunSQL) MigrationNameFragment() string { return "" }
func (op *RunSQL) ReferencesModel(name, appLabel string) bool {
	for _, sop := range op.StateOperations {
		if sop.ReferencesModel(name, appLabel) {
			return true
		}
	}
	return true
}
func (op *RunSQL) ReferencesField(modelName, name, appLabel string) bool {
	for _, sop := range op.StateOperations {
		if sop.ReferencesField(modelName, name, appLabel) {
			return true
		}
	}
	return true
}
func (op *RunSQL) StateForwards(appLabel string, state *ProjectState) error {
	for _, sop := range op.StateOperations {
		if err := sop.StateForwards(appLabel, state); err != nil {
			return err
		}
	}
	return nil
}
func (op *RunSQL) DatabaseForwards(ctx context.Context, appLabel string, schemaEditor backend.SchemaEditor, fromState, toState *ProjectState) error {
	if !allowMigrateHintsOp(schemaEditor, appLabel, op.Hints) {
		return nil
	}
	return executeSQLList(ctx, schemaEditor, op.SQL, op.Statements, false)
}
func (op *RunSQL) DatabaseBackwards(ctx context.Context, appLabel string, schemaEditor backend.SchemaEditor, fromState, toState *ProjectState) error {
	if !op.Reversible() {
		return &IrreversibleError{Message: "RunSQL operation is not reversible (no reverse SQL provided)"}
	}
	if !allowMigrateHintsOp(schemaEditor, appLabel, op.Hints) {
		return nil
	}
	return executeSQLList(ctx, schemaEditor, op.ReverseSQL, op.ReverseStatements, op.ReverseNoop)
}
func (op *RunSQL) Reduce(other Operation, appLabel string) ReduceResult {
	if res, ok := reduceElidable(op, other); ok {
		return res
	}
	return ReduceResult{}
}

func executeSQLList(ctx context.Context, schemaEditor backend.SchemaEditor, rawSQL string, stmts []backend.SQLFragment, noop bool) error {
	if noop {
		return nil
	}
	me := asMigrationEditor(schemaEditor)
	if me == nil {
		return dberr.NewInterfaceError("RunSQL requires MigrationSchemaEditor (with *conn.DB)", nil)
	}
	if len(stmts) > 0 {
		for _, s := range stmts {
			if strings.TrimSpace(s.SQL) == "" || strings.TrimSpace(s.SQL) == RunSQLNoop {
				continue
			}
			if err := me.Execute(ctx, s.SQL, s.Args...); err != nil {
				return err
			}
		}
		return nil
	}
	trimmed := strings.TrimSpace(rawSQL)
	if trimmed == "" || trimmed == RunSQLNoop {
		return nil
	}
	for _, stmt := range splitSQLStatements(trimmed) {
		if strings.TrimSpace(stmt) == "" {
			continue
		}
		if err := me.Execute(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

func splitSQLStatements(script string) []string {
	var stmts []string
	var cur strings.Builder
	inSingle := false
	inDouble := false
	for i := 0; i < len(script); i++ {
		ch := script[i]
		if ch == '\'' && !inDouble {
			inSingle = !inSingle
			cur.WriteByte(ch)
			continue
		}
		if ch == '"' && !inSingle {
			inDouble = !inDouble
			cur.WriteByte(ch)
			continue
		}
		if ch == ';' && !inSingle && !inDouble {
			s := strings.TrimSpace(cur.String())
			if s != "" {
				stmts = append(stmts, s)
			}
			cur.Reset()
			continue
		}
		cur.WriteByte(ch)
	}
	if tail := strings.TrimSpace(cur.String()); tail != "" {
		stmts = append(stmts, tail)
	}
	return stmts
}

// RunGoFunc is the callback signature for RunGo / RunCode operations (replacing Django's RunPython).
type RunGoFunc func(apps *StateApps, schemaEditor backend.SchemaEditor) error

// RunGoNoop is a no-op RunGoFunc useful for making data migrations trivially reversible.
func RunGoNoop(*StateApps, backend.SchemaEditor) error { return nil }

// RunCode is an alias for RunGo.
type RunCode = RunGo

// RunGo executes a Go callback against versioned StateApps and SchemaEditor.
type RunGo struct {
	Code           RunGoFunc
	ReverseCode    RunGoFunc
	CodeRef        *FunctionRef
	ReverseCodeRef *FunctionRef
	Doc            string
	ReverseDoc     string
	IsAtomic       *bool
	Hints          map[string]any
	IsElidable     bool
}

func (op *RunGo) Deconstruct() (string, []any, map[string]any) {
	kwargs := map[string]any{}
	if op.CodeRef != nil {
		kwargs["code"] = *op.CodeRef
	} else if op.Code != nil {
		kwargs["code"] = op.Code
	}
	if op.ReverseCodeRef != nil {
		kwargs["reverse_code"] = *op.ReverseCodeRef
	} else if op.ReverseCode != nil {
		kwargs["reverse_code"] = op.ReverseCode
	}
	if op.IsAtomic != nil {
		kwargs["atomic"] = *op.IsAtomic
	}
	if len(op.Hints) > 0 {
		kwargs["hints"] = op.Hints
	}
	return "RunGo", nil, kwargs
}
func (op *RunGo) Reversible() bool { return op.ReverseCode != nil || op.ReverseCodeRef != nil }
func (op *RunGo) Atomic() *bool                 { return op.IsAtomic }
func (op *RunGo) Elidable() bool                { return op.IsElidable }
func (op *RunGo) Describe() string              { return "Raw Go operation" }
func (op *RunGo) MigrationNameFragment() string { return "" }
func (op *RunGo) ReferencesModel(string, string) bool {
	return true
}
func (op *RunGo) ReferencesField(string, string, string) bool {
	return true
}
func (op *RunGo) StateForwards(string, *ProjectState) error {
	return nil
}
func (op *RunGo) DatabaseForwards(ctx context.Context, appLabel string, schemaEditor backend.SchemaEditor, fromState, toState *ProjectState) error {
	if op.Code == nil {
		return dberr.NewInterfaceError("RunGo Code callback must not be nil", nil)
	}
	if !allowMigrateHintsOp(schemaEditor, appLabel, op.Hints) {
		return nil
	}
	apps, err := fromState.Apps()
	if err != nil {
		return err
	}
	bindAppsContext(apps, ctx, schemaEditor)
	return op.Code(apps, schemaEditor)
}
func (op *RunGo) DatabaseBackwards(ctx context.Context, appLabel string, schemaEditor backend.SchemaEditor, fromState, toState *ProjectState) error {
	if op.ReverseCode == nil {
		return &IrreversibleError{Message: "RunGo operation is not reversible (no ReverseCode provided)"}
	}
	if !allowMigrateHintsOp(schemaEditor, appLabel, op.Hints) {
		return nil
	}
	apps, err := fromState.Apps()
	if err != nil {
		return err
	}
	bindAppsContext(apps, ctx, schemaEditor)
	return op.ReverseCode(apps, schemaEditor)
}
func (op *RunGo) Reduce(other Operation, appLabel string) ReduceResult {
	if res, ok := reduceElidable(op, other); ok {
		return res
	}
	return ReduceResult{}
}

func bindAppsContext(apps *StateApps, ctx context.Context, schemaEditor backend.SchemaEditor) {
	if apps == nil {
		return
	}
	apps.ctx = ctx
	if me := asMigrationEditor(schemaEditor); me != nil {
		apps.db = me.DB()
	}
}

// --- Helpers ---

func cloneFields(fields []FieldState) []FieldState {
	if len(fields) == 0 {
		return nil
	}
	out := make([]FieldState, len(fields))
	for i, f := range fields {
		out[i] = f.Clone()
	}
	return out
}

func cloneStringSlices(in [][]string) [][]string {
	if len(in) == 0 {
		return nil
	}
	out := make([][]string, len(in))
	for i, s := range in {
		out[i] = append([]string(nil), s...)
	}
	return out
}

func filterTogetherField(together [][]string, fieldName string) [][]string {
	var out [][]string
	for _, group := range together {
		var kept []string
		for _, f := range group {
			if !strings.EqualFold(f, fieldName) {
				kept = append(kept, f)
			}
		}
		if len(kept) > 0 {
			out = append(out, kept)
		}
	}
	return out
}

func renameTogetherField(together [][]string, oldName, newName string) [][]string {
	if len(together) == 0 {
		return nil
	}
	out := make([][]string, len(together))
	for i, group := range together {
		out[i] = make([]string, len(group))
		for j, f := range group {
			if f == oldName {
				out[i][j] = newName
			} else {
				out[i][j] = f
			}
		}
	}
	return out
}

func togetherKey(fields []string) string {
	return strings.Join(fields, "\x00")
}

func togetherSet(groups [][]string) map[string]struct{} {
	set := make(map[string]struct{}, len(groups))
	for _, g := range groups {
		set[togetherKey(g)] = struct{}{}
	}
	return set
}
