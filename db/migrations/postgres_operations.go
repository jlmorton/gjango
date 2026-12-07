package migrations

import (
	"context"
	"fmt"
	"reflect"
	"strings"

	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/db/types"
	"github.com/jlmorton/gjango/orm"
)

const pgOperationsModule = "django.contrib.postgres.operations"

func ensureNotInTransaction(ctx context.Context, se backend.SchemaEditor, opName string) error {
	if se == nil {
		return nil
	}
	inTx := false
	if me := asMigrationEditor(se); me != nil {
		if me.atomicMigration {
			inTx = true
		} else if me.db != nil && conn.InAtomicBlock(ctx, me.db) {
			inTx = true
		}
	} else if db := dbFromEditor(se); db != nil && conn.InAtomicBlock(ctx, db) {
		inTx = true
	}
	if inTx {
		return dberr.NewNotSupportedError(fmt.Sprintf(
			"The %s operation cannot be executed inside a transaction (set atomic = False on the migration).",
			opName,
		), nil)
	}
	return nil
}

func quoteNameFromEditor(se backend.SchemaEditor, name string) string {
	if b := backendFromEditor(se); b != nil && b.Operations() != nil {
		return b.Operations().QuoteName(name)
	}
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

func dbFromEditor(se backend.SchemaEditor) *conn.DB {
	if me := asMigrationEditor(se); me != nil {
		return me.db
	}
	return nil
}

func executeOnEditor(ctx context.Context, se backend.SchemaEditor, query string, args ...any) error {
	if me := asMigrationEditor(se); me != nil {
		return me.Execute(ctx, query, args...)
	}
	if ex, ok := se.(interface {
		Execute(context.Context, string, ...any) error
	}); ok {
		return ex.Execute(ctx, query, args...)
	}
	if db := dbFromEditor(se); db != nil {
		_, err := db.ExecContext(ctx, query, args...)
		return err
	}
	return dberr.NewInterfaceError("schema editor does not support raw Execute", nil)
}

// DropIndexConcurrently drops an index concurrently on PostgreSQL.
func (m *MigrationSchemaEditor) DropIndexConcurrently(ctx context.Context, tableName, indexName string) error {
	if !m.CollectSQL && m.editor != nil {
		type concurrentlyDropper interface {
			DropIndexConcurrently(context.Context, string, string) error
		}
		if cd, ok := m.editor.(concurrentlyDropper); ok {
			return cd.DropIndexConcurrently(ctx, tableName, indexName)
		}
	}
	return m.Execute(ctx, fmt.Sprintf("DROP INDEX CONCURRENTLY IF EXISTS %s", quoteNameFromEditor(m, indexName)))
}

// CreateExtension installs a PostgreSQL extension in forwards migrations and drops it in backwards migrations.
type CreateExtension struct {
	Name       string
	ClassName  string
	IsElidable bool
}

var (
	_ Operation       = (*CreateExtension)(nil)
	_ WriterOperation = (*CreateExtension)(nil)
)

// NewCreateExtension creates a CreateExtension operation for extension name.
func NewCreateExtension(name string) *CreateExtension {
	return &CreateExtension{Name: name, ClassName: "CreateExtension"}
}

// BloomExtension creates a CreateExtension operation for the "bloom" extension.
func BloomExtension() *CreateExtension {
	return &CreateExtension{Name: "bloom", ClassName: "BloomExtension"}
}

// BtreeGinExtension creates a CreateExtension operation for the "btree_gin" extension.
func BtreeGinExtension() *CreateExtension {
	return &CreateExtension{Name: "btree_gin", ClassName: "BtreeGinExtension"}
}

// BtreeGistExtension creates a CreateExtension operation for the "btree_gist" extension.
func BtreeGistExtension() *CreateExtension {
	return &CreateExtension{Name: "btree_gist", ClassName: "BtreeGistExtension"}
}

// CITextExtension creates a CreateExtension operation for the "citext" extension.
func CITextExtension() *CreateExtension {
	return &CreateExtension{Name: "citext", ClassName: "CITextExtension"}
}

// CryptoExtension creates a CreateExtension operation for the "pgcrypto" extension.
func CryptoExtension() *CreateExtension {
	return &CreateExtension{Name: "pgcrypto", ClassName: "CryptoExtension"}
}

// HStoreExtension creates a CreateExtension operation for the "hstore" extension.
func HStoreExtension() *CreateExtension {
	return &CreateExtension{Name: "hstore", ClassName: "HStoreExtension"}
}

// TrigramExtension creates a CreateExtension operation for the "pg_trgm" extension.
func TrigramExtension() *CreateExtension {
	return &CreateExtension{Name: "pg_trgm", ClassName: "TrigramExtension"}
}

// UnaccentExtension creates a CreateExtension operation for the "unaccent" extension.
func UnaccentExtension() *CreateExtension {
	return &CreateExtension{Name: "unaccent", ClassName: "UnaccentExtension"}
}

func (op *CreateExtension) OperationModule() string    { return pgOperationsModule }
func (op *CreateExtension) OperationArgNames() []string {
	if op.ClassName != "" && op.ClassName != "CreateExtension" {
		return nil
	}
	return []string{"name"}
}
func (op *CreateExtension) SerializationExpandArgs() []string { return nil }
func (op *CreateExtension) Category() OperationCategory       { return CategoryAddition }
func (op *CreateExtension) Reversible() bool                  { return true }
func (op *CreateExtension) Atomic() *bool                     { return nil }
func (op *CreateExtension) Elidable() bool                    { return op.IsElidable }
func (op *CreateExtension) Describe() string                  { return "Creates extension " + op.Name }
func (op *CreateExtension) MigrationNameFragment() string {
	return "create_extension_" + op.Name
}
func (op *CreateExtension) ReferencesModel(string, string) bool         { return false }
func (op *CreateExtension) ReferencesField(string, string, string) bool { return false }
func (op *CreateExtension) StateForwards(string, *ProjectState) error   { return nil }

func (op *CreateExtension) Deconstruct() (string, []any, map[string]any) {
	cls := op.ClassName
	if cls == "" {
		cls = "CreateExtension"
	}
	if cls != "CreateExtension" {
		return cls, nil, nil
	}
	return cls, nil, map[string]any{"name": op.Name}
}

func (op *CreateExtension) extensionExists(ctx context.Context, schemaEditor backend.SchemaEditor) (bool, error) {
	db := dbFromEditor(schemaEditor)
	if db == nil {
		return false, nil
	}
	return orm.ExtensionExists(ctx, db, op.Name)
}

func (op *CreateExtension) DatabaseForwards(ctx context.Context, appLabel string, schemaEditor backend.SchemaEditor, fromState, toState *ProjectState) error {
	b := backendFromEditor(schemaEditor)
	if b != nil && b.Vendor() != "postgresql" {
		return nil
	}
	if !allowMigrateHintsOp(schemaEditor, appLabel, nil) {
		return nil
	}
	exists, err := op.extensionExists(ctx, schemaEditor)
	if err != nil {
		return err
	}
	if !exists {
		qName := quoteNameFromEditor(schemaEditor, op.Name)
		if err := executeOnEditor(ctx, schemaEditor, "CREATE EXTENSION IF NOT EXISTS "+qName); err != nil {
			return err
		}
	}
	orm.ClearOIDCache()
	if db := dbFromEditor(schemaEditor); db != nil {
		_ = orm.RegisterTypeHandlers(ctx, db)
	}
	return nil
}

func (op *CreateExtension) DatabaseBackwards(ctx context.Context, appLabel string, schemaEditor backend.SchemaEditor, fromState, toState *ProjectState) error {
	if !allowMigrateHintsOp(schemaEditor, appLabel, nil) {
		return nil
	}
	exists, err := op.extensionExists(ctx, schemaEditor)
	if err != nil {
		return err
	}
	if exists {
		qName := quoteNameFromEditor(schemaEditor, op.Name)
		if err := executeOnEditor(ctx, schemaEditor, "DROP EXTENSION IF EXISTS "+qName); err != nil {
			return err
		}
	}
	orm.ClearOIDCache()
	return nil
}

func (op *CreateExtension) Reduce(other Operation, appLabel string) ReduceResult {
	if res, ok := reduceElidable(op, other); ok {
		return res
	}
	return ReduceResult{}
}

// AddIndexConcurrently creates an index using PostgreSQL CREATE INDEX CONCURRENTLY.
type AddIndexConcurrently struct {
	ModelName  string
	Index      IndexState
	IsElidable bool
}

var (
	_ Operation       = (*AddIndexConcurrently)(nil)
	_ WriterOperation = (*AddIndexConcurrently)(nil)
)

func (op *AddIndexConcurrently) OperationModule() string         { return pgOperationsModule }
func (op *AddIndexConcurrently) OperationArgNames() []string     { return []string{"model_name", "index"} }
func (op *AddIndexConcurrently) SerializationExpandArgs() []string { return nil }
func (op *AddIndexConcurrently) Category() OperationCategory       { return CategoryAddition }
func (op *AddIndexConcurrently) Reversible() bool                  { return true }
func (op *AddIndexConcurrently) Atomic() *bool                     { return Bool(false) }
func (op *AddIndexConcurrently) Elidable() bool                    { return op.IsElidable }

func (op *AddIndexConcurrently) Deconstruct() (string, []any, map[string]any) {
	return "AddIndexConcurrently", nil, map[string]any{"model_name": op.ModelName, "index": op.Index}
}

func (op *AddIndexConcurrently) Describe() string {
	return fmt.Sprintf("Concurrently create index %s on field(s) %s of model %s",
		op.Index.Name, strings.Join(op.Index.Fields, ", "), op.ModelName)
}

func (op *AddIndexConcurrently) MigrationNameFragment() string {
	return fmt.Sprintf("%s_%s", strings.ToLower(op.ModelName), strings.ToLower(op.Index.Name))
}

func (op *AddIndexConcurrently) ReferencesModel(name, appLabel string) bool {
	return strings.EqualFold(name, op.ModelName)
}

func (op *AddIndexConcurrently) ReferencesField(modelName, name, appLabel string) bool {
	return (&AddIndex{ModelName: op.ModelName, Index: op.Index}).ReferencesField(modelName, name, appLabel)
}

func (op *AddIndexConcurrently) StateForwards(appLabel string, state *ProjectState) error {
	if op.Index.Name == "" {
		return dberr.NewFieldError("AddIndexConcurrently requires Index.Name to be set", nil)
	}
	return state.AddIndex(appLabel, op.ModelName, op.Index)
}

func (op *AddIndexConcurrently) DatabaseForwards(ctx context.Context, appLabel string, schemaEditor backend.SchemaEditor, fromState, toState *ProjectState) error {
	if err := ensureNotInTransaction(ctx, schemaEditor, "AddIndexConcurrently"); err != nil {
		return err
	}
	ms, ok := toState.GetModel(appLabel, op.ModelName)
	if !ok || !allowMigrateModelOp(schemaEditor, appLabel, ms) {
		return nil
	}
	spec, err := op.Index.ToIndexSpec(ms, backendFromEditor(schemaEditor))
	if err != nil {
		return err
	}
	spec.Concurrently = true
	return schemaEditor.CreateIndex(ctx, ms.EffectiveDBTable(), spec)
}

func (op *AddIndexConcurrently) DatabaseBackwards(ctx context.Context, appLabel string, schemaEditor backend.SchemaEditor, fromState, toState *ProjectState) error {
	if err := ensureNotInTransaction(ctx, schemaEditor, "AddIndexConcurrently"); err != nil {
		return err
	}
	ms, ok := fromState.GetModel(appLabel, op.ModelName)
	if !ok || !allowMigrateModelOp(schemaEditor, appLabel, ms) {
		return nil
	}
	return dropIndexConcurrently(ctx, schemaEditor, ms.EffectiveDBTable(), op.Index.Name)
}

func (op *AddIndexConcurrently) Reduce(other Operation, appLabel string) ReduceResult {
	if res, ok := reduceElidable(op, other); ok {
		return res
	}
	switch o := other.(type) {
	case *RemoveIndex:
		if strings.EqualFold(op.ModelName, o.ModelName) && op.Index.Name == o.Name {
			return ReduceResult{Reduced: true, Ops: nil}
		}
	case *RemoveIndexConcurrently:
		if strings.EqualFold(op.ModelName, o.ModelName) && op.Index.Name == o.Name {
			return ReduceResult{Reduced: true, Ops: nil}
		}
	case *RenameIndex:
		if strings.EqualFold(op.ModelName, o.ModelName) && op.Index.Name == o.OldName {
			idx := op.Index.Clone()
			idx.Name = o.NewName
			return ReduceResult{Reduced: true, Ops: []Operation{&AddIndexConcurrently{
				ModelName: op.ModelName,
				Index:     idx,
			}}}
		}
	}
	base := &AddIndex{ModelName: op.ModelName, Index: op.Index}
	return ReduceResult{CanSkip: !base.referencesOtherModelOrFields(other, appLabel)}
}

func dropIndexConcurrently(ctx context.Context, se backend.SchemaEditor, tableName, indexName string) error {
	type concurrentlyDropper interface {
		DropIndexConcurrently(context.Context, string, string) error
	}
	if cd, ok := se.(concurrentlyDropper); ok {
		return cd.DropIndexConcurrently(ctx, tableName, indexName)
	}
	return executeOnEditor(ctx, se, fmt.Sprintf("DROP INDEX CONCURRENTLY IF EXISTS %s", quoteNameFromEditor(se, indexName)))
}

// RemoveIndexConcurrently removes an index using PostgreSQL DROP INDEX CONCURRENTLY.
type RemoveIndexConcurrently struct {
	ModelName  string
	Name       string
	IsElidable bool
}

var (
	_ Operation       = (*RemoveIndexConcurrently)(nil)
	_ WriterOperation = (*RemoveIndexConcurrently)(nil)
)

func (op *RemoveIndexConcurrently) OperationModule() string         { return pgOperationsModule }
func (op *RemoveIndexConcurrently) OperationArgNames() []string     { return []string{"model_name", "name"} }
func (op *RemoveIndexConcurrently) SerializationExpandArgs() []string { return nil }
func (op *RemoveIndexConcurrently) Category() OperationCategory       { return CategoryRemoval }
func (op *RemoveIndexConcurrently) Reversible() bool                  { return true }
func (op *RemoveIndexConcurrently) Atomic() *bool                     { return Bool(false) }
func (op *RemoveIndexConcurrently) Elidable() bool                    { return op.IsElidable }

func (op *RemoveIndexConcurrently) Deconstruct() (string, []any, map[string]any) {
	return "RemoveIndexConcurrently", nil, map[string]any{"model_name": op.ModelName, "name": op.Name}
}

func (op *RemoveIndexConcurrently) Describe() string {
	return fmt.Sprintf("Concurrently remove index %s from %s", op.Name, op.ModelName)
}

func (op *RemoveIndexConcurrently) MigrationNameFragment() string {
	return fmt.Sprintf("remove_%s_%s", strings.ToLower(op.ModelName), strings.ToLower(op.Name))
}

func (op *RemoveIndexConcurrently) ReferencesModel(name, appLabel string) bool {
	return strings.EqualFold(name, op.ModelName)
}

func (op *RemoveIndexConcurrently) ReferencesField(modelName, name, appLabel string) bool {
	return op.ReferencesModel(modelName, appLabel)
}

func (op *RemoveIndexConcurrently) StateForwards(appLabel string, state *ProjectState) error {
	return state.RemoveIndex(appLabel, op.ModelName, op.Name)
}

func (op *RemoveIndexConcurrently) DatabaseForwards(ctx context.Context, appLabel string, schemaEditor backend.SchemaEditor, fromState, toState *ProjectState) error {
	if err := ensureNotInTransaction(ctx, schemaEditor, "RemoveIndexConcurrently"); err != nil {
		return err
	}
	ms, ok := fromState.GetModel(appLabel, op.ModelName)
	if !ok || !allowMigrateModelOp(schemaEditor, appLabel, ms) {
		return nil
	}
	return dropIndexConcurrently(ctx, schemaEditor, ms.EffectiveDBTable(), op.Name)
}

func (op *RemoveIndexConcurrently) DatabaseBackwards(ctx context.Context, appLabel string, schemaEditor backend.SchemaEditor, fromState, toState *ProjectState) error {
	if err := ensureNotInTransaction(ctx, schemaEditor, "RemoveIndexConcurrently"); err != nil {
		return err
	}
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
	spec.Concurrently = true
	return schemaEditor.CreateIndex(ctx, ms.EffectiveDBTable(), spec)
}

func (op *RemoveIndexConcurrently) Reduce(other Operation, appLabel string) ReduceResult {
	if res, ok := reduceElidable(op, other); ok {
		return res
	}
	if dm, ok := other.(*DeleteModel); ok && strings.EqualFold(op.ModelName, dm.Name) {
		return ReduceResult{Reduced: true, Ops: []Operation{dm}}
	}
	return ReduceResult{CanSkip: !other.ReferencesModel(op.ModelName, appLabel)}
}

// CollationOption configures CreateCollation and RemoveCollation.
type CollationOption func(*collationConfig)

type collationConfig struct {
	provider      string
	deterministic *bool
}

// WithCollationProvider sets the collation provider (default "libc", e.g. "icu").
func WithCollationProvider(provider string) CollationOption {
	return func(c *collationConfig) { c.provider = provider }
}

// WithCollationDeterministic sets the deterministic flag on CREATE COLLATION.
func WithCollationDeterministic(deterministic bool) CollationOption {
	return func(c *collationConfig) { c.deterministic = &deterministic }
}

// CreateCollation creates a PostgreSQL collation.
type CreateCollation struct {
	Name          string
	Locale        string
	Provider      string
	Deterministic *bool
	IsElidable    bool
}

var (
	_ Operation       = (*CreateCollation)(nil)
	_ WriterOperation = (*CreateCollation)(nil)
)

// NewCreateCollation constructs a CreateCollation operation with Django defaults (provider="libc", deterministic=true).
func NewCreateCollation(name, locale string, opts ...CollationOption) *CreateCollation {
	cfg := collationConfig{provider: "libc"}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return &CreateCollation{
		Name:          name,
		Locale:        locale,
		Provider:      cfg.provider,
		Deterministic: cfg.deterministic,
	}
}

func (op *CreateCollation) OperationModule() string { return pgOperationsModule }
func (op *CreateCollation) OperationArgNames() []string {
	return []string{"name", "locale", "provider", "deterministic"}
}
func (op *CreateCollation) SerializationExpandArgs() []string { return nil }
func (op *CreateCollation) Category() OperationCategory       { return CategoryAddition }
func (op *CreateCollation) Reversible() bool                  { return true }
func (op *CreateCollation) Atomic() *bool                     { return nil }
func (op *CreateCollation) Elidable() bool                    { return op.IsElidable }
func (op *CreateCollation) Describe() string                  { return "Create collation " + op.Name }
func (op *CreateCollation) MigrationNameFragment() string {
	return "create_collation_" + strings.ToLower(op.Name)
}
func (op *CreateCollation) ReferencesModel(string, string) bool         { return false }
func (op *CreateCollation) ReferencesField(string, string, string) bool { return false }
func (op *CreateCollation) StateForwards(string, *ProjectState) error   { return nil }

func (op *CreateCollation) Deconstruct() (string, []any, map[string]any) {
	return collationDeconstruct("CreateCollation", op.Name, op.Locale, op.Provider, op.Deterministic)
}

func (op *CreateCollation) DatabaseForwards(ctx context.Context, appLabel string, schemaEditor backend.SchemaEditor, fromState, toState *ProjectState) error {
	b := backendFromEditor(schemaEditor)
	if b != nil && b.Vendor() != "postgresql" {
		return nil
	}
	if !allowMigrateHintsOp(schemaEditor, appLabel, nil) {
		return nil
	}
	sqlStr := orm.CreateCollationSQL(func(s string) string { return quoteNameFromEditor(schemaEditor, s) }, op.Name, op.Locale, op.Provider, op.Deterministic)
	return executeOnEditor(ctx, schemaEditor, sqlStr)
}

func (op *CreateCollation) DatabaseBackwards(ctx context.Context, appLabel string, schemaEditor backend.SchemaEditor, fromState, toState *ProjectState) error {
	if !allowMigrateHintsOp(schemaEditor, appLabel, nil) {
		return nil
	}
	sqlStr := orm.DropCollationSQL(func(s string) string { return quoteNameFromEditor(schemaEditor, s) }, op.Name)
	return executeOnEditor(ctx, schemaEditor, sqlStr)
}

func (op *CreateCollation) Reduce(other Operation, appLabel string) ReduceResult {
	if res, ok := reduceElidable(op, other); ok {
		return res
	}
	if rc, ok := other.(*RemoveCollation); ok && op.Name == rc.Name {
		return ReduceResult{Reduced: true, Ops: nil}
	}
	return ReduceResult{}
}

// RemoveCollation drops a PostgreSQL collation.
type RemoveCollation struct {
	Name          string
	Locale        string
	Provider      string
	Deterministic *bool
	IsElidable    bool
}

var (
	_ Operation       = (*RemoveCollation)(nil)
	_ WriterOperation = (*RemoveCollation)(nil)
)

// NewRemoveCollation constructs a RemoveCollation operation.
func NewRemoveCollation(name, locale string, opts ...CollationOption) *RemoveCollation {
	cfg := collationConfig{provider: "libc"}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return &RemoveCollation{
		Name:          name,
		Locale:        locale,
		Provider:      cfg.provider,
		Deterministic: cfg.deterministic,
	}
}

func (op *RemoveCollation) OperationModule() string { return pgOperationsModule }
func (op *RemoveCollation) OperationArgNames() []string {
	return []string{"name", "locale", "provider", "deterministic"}
}
func (op *RemoveCollation) SerializationExpandArgs() []string { return nil }
func (op *RemoveCollation) Category() OperationCategory       { return CategoryRemoval }
func (op *RemoveCollation) Reversible() bool                  { return true }
func (op *RemoveCollation) Atomic() *bool                     { return nil }
func (op *RemoveCollation) Elidable() bool                    { return op.IsElidable }
func (op *RemoveCollation) Describe() string                  { return "Remove collation " + op.Name }
func (op *RemoveCollation) MigrationNameFragment() string {
	return "remove_collation_" + strings.ToLower(op.Name)
}
func (op *RemoveCollation) ReferencesModel(string, string) bool         { return false }
func (op *RemoveCollation) ReferencesField(string, string, string) bool { return false }
func (op *RemoveCollation) StateForwards(string, *ProjectState) error   { return nil }

func (op *RemoveCollation) Deconstruct() (string, []any, map[string]any) {
	return collationDeconstruct("RemoveCollation", op.Name, op.Locale, op.Provider, op.Deterministic)
}

func (op *RemoveCollation) DatabaseForwards(ctx context.Context, appLabel string, schemaEditor backend.SchemaEditor, fromState, toState *ProjectState) error {
	b := backendFromEditor(schemaEditor)
	if b != nil && b.Vendor() != "postgresql" {
		return nil
	}
	if !allowMigrateHintsOp(schemaEditor, appLabel, nil) {
		return nil
	}
	sqlStr := orm.DropCollationSQL(func(s string) string { return quoteNameFromEditor(schemaEditor, s) }, op.Name)
	return executeOnEditor(ctx, schemaEditor, sqlStr)
}

func (op *RemoveCollation) DatabaseBackwards(ctx context.Context, appLabel string, schemaEditor backend.SchemaEditor, fromState, toState *ProjectState) error {
	if !allowMigrateHintsOp(schemaEditor, appLabel, nil) {
		return nil
	}
	sqlStr := orm.CreateCollationSQL(func(s string) string { return quoteNameFromEditor(schemaEditor, s) }, op.Name, op.Locale, op.Provider, op.Deterministic)
	return executeOnEditor(ctx, schemaEditor, sqlStr)
}

func (op *RemoveCollation) Reduce(other Operation, appLabel string) ReduceResult {
	if res, ok := reduceElidable(op, other); ok {
		return res
	}
	return ReduceResult{}
}

func collationDeconstruct(opName, name, locale, provider string, deterministic *bool) (string, []any, map[string]any) {
	kwargs := map[string]any{
		"name":   name,
		"locale": locale,
	}
	if provider != "" && provider != "libc" {
		kwargs["provider"] = provider
	}
	if deterministic != nil && !*deterministic {
		kwargs["deterministic"] = false
	}
	return opName, nil, kwargs
}

// AddConstraintNotValid adds a CHECK constraint with PostgreSQL NOT VALID syntax.
type AddConstraintNotValid struct {
	ModelName  string
	Constraint ConstraintState
	IsElidable bool
}

var (
	_ Operation       = (*AddConstraintNotValid)(nil)
	_ WriterOperation = (*AddConstraintNotValid)(nil)
)

// NewAddConstraintNotValid constructs an AddConstraintNotValid operation, validating that constraint is a CheckConstraint.
func NewAddConstraintNotValid(modelName string, constraint ConstraintState) (*AddConstraintNotValid, error) {
	if constraint.Kind != backend.ConstraintCheck {
		return nil, dberr.NewFieldError("AddConstraintNotValid.constraint must be a check constraint.", nil)
	}
	return &AddConstraintNotValid{ModelName: modelName, Constraint: constraint}, nil
}

func (op *AddConstraintNotValid) OperationModule() string { return pgOperationsModule }
func (op *AddConstraintNotValid) OperationArgNames() []string {
	return []string{"model_name", "constraint"}
}
func (op *AddConstraintNotValid) SerializationExpandArgs() []string { return nil }
func (op *AddConstraintNotValid) Category() OperationCategory       { return CategoryAddition }
func (op *AddConstraintNotValid) Reversible() bool                  { return true }
func (op *AddConstraintNotValid) Atomic() *bool                     { return Bool(false) }
func (op *AddConstraintNotValid) Elidable() bool                    { return op.IsElidable }

func (op *AddConstraintNotValid) Deconstruct() (string, []any, map[string]any) {
	return "AddConstraintNotValid", nil, map[string]any{
		"model_name": op.ModelName,
		"constraint": op.Constraint,
	}
}

func (op *AddConstraintNotValid) Describe() string {
	return fmt.Sprintf("Create not valid constraint %s on model %s", op.Constraint.Name, op.ModelName)
}

func (op *AddConstraintNotValid) MigrationNameFragment() string {
	return fmt.Sprintf("%s_%s_not_valid", strings.ToLower(op.ModelName), strings.ToLower(op.Constraint.Name))
}

func (op *AddConstraintNotValid) ReferencesModel(name, appLabel string) bool {
	return strings.EqualFold(name, op.ModelName)
}

func (op *AddConstraintNotValid) ReferencesField(modelName, name, appLabel string) bool {
	return (&AddConstraint{ModelName: op.ModelName, Constraint: op.Constraint}).ReferencesField(modelName, name, appLabel)
}

func (op *AddConstraintNotValid) StateForwards(appLabel string, state *ProjectState) error {
	return state.AddConstraint(appLabel, op.ModelName, op.Constraint)
}

func (op *AddConstraintNotValid) DatabaseForwards(ctx context.Context, appLabel string, schemaEditor backend.SchemaEditor, fromState, toState *ProjectState) error {
	ms, ok := fromState.GetModel(appLabel, op.ModelName)
	if !ok {
		ms, ok = toState.GetModel(appLabel, op.ModelName)
	}
	if !ok || !allowMigrateModelOp(schemaEditor, appLabel, ms) {
		return nil
	}
	b := backendFromEditor(schemaEditor)
	if !op.Constraint.SupportsOnBackend(b) {
		return nil
	}
	spec, err := op.Constraint.ToConstraintSpec(ms, b)
	if err != nil {
		return err
	}
	spec.NotValid = true
	return schemaEditor.AddConstraint(ctx, ms.EffectiveDBTable(), spec)
}

func (op *AddConstraintNotValid) DatabaseBackwards(ctx context.Context, appLabel string, schemaEditor backend.SchemaEditor, fromState, toState *ProjectState) error {
	ms, ok := fromState.GetModel(appLabel, op.ModelName)
	if !ok {
		ms, ok = toState.GetModel(appLabel, op.ModelName)
	}
	if !ok || !allowMigrateModelOp(schemaEditor, appLabel, ms) {
		return nil
	}
	return schemaEditor.DropConstraint(ctx, ms.EffectiveDBTable(), op.Constraint.Name)
}

func (op *AddConstraintNotValid) Reduce(other Operation, appLabel string) ReduceResult {
	if res, ok := reduceElidable(op, other); ok {
		return res
	}
	return (&AddConstraint{ModelName: op.ModelName, Constraint: op.Constraint}).Reduce(other, appLabel)
}

// ValidateConstraint executes ALTER TABLE <table> VALIDATE CONSTRAINT <name>.
type ValidateConstraint struct {
	ModelName  string
	Name       string
	IsElidable bool
}

var (
	_ Operation       = (*ValidateConstraint)(nil)
	_ WriterOperation = (*ValidateConstraint)(nil)
)

func (op *ValidateConstraint) OperationModule() string         { return pgOperationsModule }
func (op *ValidateConstraint) OperationArgNames() []string     { return []string{"model_name", "name"} }
func (op *ValidateConstraint) SerializationExpandArgs() []string { return nil }
func (op *ValidateConstraint) Category() OperationCategory       { return CategoryAlteration }
func (op *ValidateConstraint) Reversible() bool                  { return true }
func (op *ValidateConstraint) Atomic() *bool                     { return nil }
func (op *ValidateConstraint) Elidable() bool                    { return op.IsElidable }

func (op *ValidateConstraint) Deconstruct() (string, []any, map[string]any) {
	return "ValidateConstraint", nil, map[string]any{
		"model_name": op.ModelName,
		"name":       op.Name,
	}
}

func (op *ValidateConstraint) Describe() string {
	return fmt.Sprintf("Validate constraint %s on model %s", op.Name, op.ModelName)
}

func (op *ValidateConstraint) MigrationNameFragment() string {
	return fmt.Sprintf("%s_validate_%s", strings.ToLower(op.ModelName), strings.ToLower(op.Name))
}

func (op *ValidateConstraint) ReferencesModel(name, appLabel string) bool {
	return strings.EqualFold(name, op.ModelName)
}

func (op *ValidateConstraint) ReferencesField(modelName, name, appLabel string) bool {
	return op.ReferencesModel(modelName, appLabel)
}

func (op *ValidateConstraint) StateForwards(string, *ProjectState) error { return nil }

func (op *ValidateConstraint) DatabaseForwards(ctx context.Context, appLabel string, schemaEditor backend.SchemaEditor, fromState, toState *ProjectState) error {
	ms, ok := fromState.GetModel(appLabel, op.ModelName)
	if !ok || !allowMigrateModelOp(schemaEditor, appLabel, ms) {
		return nil
	}
	sqlStr := orm.ValidateConstraintSQL(func(s string) string { return quoteNameFromEditor(schemaEditor, s) }, ms.EffectiveDBTable(), op.Name)
	return executeOnEditor(ctx, schemaEditor, sqlStr)
}

func (op *ValidateConstraint) DatabaseBackwards(ctx context.Context, appLabel string, schemaEditor backend.SchemaEditor, fromState, toState *ProjectState) error {
	// PostgreSQL does not provide a way to make a constraint invalid.
	return nil
}

func (op *ValidateConstraint) Reduce(other Operation, appLabel string) ReduceResult {
	if res, ok := reduceElidable(op, other); ok {
		return res
	}
	return ReduceResult{}
}

// rangeSerializer serializes orm.RangeValue values for MigrationWriter (matching django.contrib.postgres.serializers.RangeSerializer).
type rangeSerializer struct {
	value orm.RangeValue
}

func serializeRangeBound(v any) (string, map[string]struct{}, error) {
	if v == nil {
		return "None", nil, nil
	}
	if d, ok := v.(types.Decimal); ok {
		v = DecimalValue{Value: d.String()}
	} else if dp, ok := v.(*types.Decimal); ok && dp != nil {
		v = DecimalValue{Value: dp.String()}
	}
	return serializeValue(v)
}

func (s rangeSerializer) Serialize() (string, []string, error) {
	r := s.value
	if r.Empty {
		return "psycopg.types.range.Range(empty=True)", []string{"import psycopg.types.range"}, nil
	}
	imports := []string{"import psycopg.types.range"}
	lStr, lImps, err := serializeRangeBound(r.Lower)
	if err != nil {
		return "", nil, err
	}
	for imp := range lImps {
		imports = append(imports, imp)
	}
	uStr, uImps, err := serializeRangeBound(r.Upper)
	if err != nil {
		return "", nil, err
	}
	for imp := range uImps {
		imports = append(imports, imp)
	}
	bounds := r.EffectiveBounds()
	return fmt.Sprintf("psycopg.types.range.Range(%s, %s, %s)", lStr, uStr, pythonReprString(bounds)), imports, nil
}

func rangeSerializerFactory(v any) BaseSerializer {
	switch rv := v.(type) {
	case orm.RangeValue:
		return rangeSerializer{value: rv}
	case *orm.RangeValue:
		if rv == nil {
			return rangeSerializer{value: orm.NewEmptyRange()}
		}
		return rangeSerializer{value: *rv}
	default:
		return rangeSerializer{}
	}
}

// RegisterPostgresSerializers registers PostgreSQL value serializers (such as orm.RangeValue) with MigrationWriter.
func RegisterPostgresSerializers() {
	_ = RegisterSerializer(reflect.TypeOf(orm.RangeValue{}), rangeSerializerFactory)
	_ = RegisterSerializer(reflect.TypeOf((*orm.RangeValue)(nil)), rangeSerializerFactory)
}

// UnregisterPostgresSerializers removes PostgreSQL value serializers from MigrationWriter.
func UnregisterPostgresSerializers() {
	UnregisterSerializer(reflect.TypeOf(orm.RangeValue{}))
	UnregisterSerializer(reflect.TypeOf((*orm.RangeValue)(nil)))
}
