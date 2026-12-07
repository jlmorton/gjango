package migrations

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/db/types"
	"github.com/jlmorton/gjango/orm"
)

// SchemaLogRecord captures a SQL statement executed (or collected) by DjangoSchemaEditor,
// matching Django 5.2's django.db.backends.schema logger record format.
type SchemaLogRecord struct {
	SQL       string
	Params    []any
	HasParams bool
	Message   string
}

// DeferredStatement tracks a deferred DDL SQL statement (such as a foreign-key constraint)
// together with the table and column identifiers it references so renames/removals can
// update or prune it before Close() flushes DeferredSQL.
type DeferredStatement struct {
	SQL          string
	Table        string
	Column       string
	TargetTable  string
	TargetColumn string
	Builder      func() string
}

// ReferencesTable reports whether the statement references tableName.
func (d DeferredStatement) ReferencesTable(tableName string) bool {
	_, t := backend.SplitIdentifier(tableName)
	_, dt := backend.SplitIdentifier(d.Table)
	_, tt := backend.SplitIdentifier(d.TargetTable)
	return strings.EqualFold(dt, t) || strings.EqualFold(tt, t)
}

// ReferencesColumn reports whether the statement references (tableName, colName).
func (d DeferredStatement) ReferencesColumn(tableName, colName string) bool {
	_, t := backend.SplitIdentifier(tableName)
	_, dt := backend.SplitIdentifier(d.Table)
	_, tt := backend.SplitIdentifier(d.TargetTable)
	if strings.EqualFold(dt, t) && strings.EqualFold(d.Column, colName) {
		return true
	}
	if strings.EqualFold(tt, t) && strings.EqualFold(d.TargetColumn, colName) {
		return true
	}
	return false
}

// Render returns the SQL string for the deferred statement.
func (d DeferredStatement) Render() string {
	if d.Builder != nil {
		return d.Builder()
	}
	return d.SQL
}

// SchemaEditorOption configures a DjangoSchemaEditor.
type SchemaEditorOption func(*DjangoSchemaEditor)

// WithCollectSQL enables collect_sql mode where statements are recorded in CollectedSQL
// instead of executed against the database.
func WithCollectSQL(collect bool) SchemaEditorOption {
	return func(e *DjangoSchemaEditor) { e.CollectSQL = collect }
}

// WithSchemaAtomic configures whether the schema editor considers itself inside an atomic block.
func WithSchemaAtomic(atomic bool) SchemaEditorOption {
	return func(e *DjangoSchemaEditor) { e.Atomic = atomic }
}

// WithNowFunc overrides time.Now for auto_now / auto_now_add effective_default calculations.
func WithNowFunc(fn func() time.Time) SchemaEditorOption {
	return func(e *DjangoSchemaEditor) { e.nowFunc = fn }
}

// WithRegistry sets the *orm.Registry used for resolving relations (defaults to orm.DefaultRegistry).
func WithRegistry(reg *orm.Registry) SchemaEditorOption {
	return func(e *DjangoSchemaEditor) { e.Registry = reg }
}

// DjangoSchemaEditor implements Django 5.2 model-level SchemaEditor semantics over
// *conn.DB and backend.SchemaEditor for both SQLite3 and PostgreSQL.
type DjangoSchemaEditor struct {
	DB           *conn.DB
	Backend      backend.Backend
	Registry     *orm.Registry
	CollectSQL   bool
	CollectedSQL []string
	Atomic       bool
	DeferredSQL  []DeferredStatement
	Logs         []SchemaLogRecord

	nowFunc          func() time.Time
	sqliteFKDisabled bool
	closed           bool
}

// NewDjangoSchemaEditor constructs a DjangoSchemaEditor and performs backend entry setup
// (such as disabling SQLite foreign key constraint checking for the duration of the editor).
func NewDjangoSchemaEditor(ctx context.Context, db *conn.DB, opts ...SchemaEditorOption) (*DjangoSchemaEditor, error) {
	if db == nil {
		return nil, dberr.NewInterfaceError("NewDjangoSchemaEditor requires non-nil *conn.DB", nil)
	}
	ed := &DjangoSchemaEditor{
		DB:       db,
		Backend:  db.Backend(),
		Registry: orm.DefaultRegistry,
		Atomic:   true,
		nowFunc:  time.Now,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(ed)
		}
	}
	if ed.Backend != nil && ed.Backend.Vendor() == "sqlite" && !ed.CollectSQL {
		var enabled int
		if err := ed.DB.QueryRowContext(ctx, "PRAGMA foreign_keys").Scan(&enabled); err == nil && enabled != 0 {
			if _, err := ed.DB.ExecContext(ctx, "PRAGMA foreign_keys = OFF"); err == nil {
				var after int
				if err := ed.DB.QueryRowContext(ctx, "PRAGMA foreign_keys").Scan(&after); err == nil {
					if after == 0 {
						ed.sqliteFKDisabled = true
					} else {
						return nil, dberr.NewNotSupportedError(
							"SQLite schema editor cannot be used while foreign key constraint checks are enabled. Make sure to disable them before entering a transaction.atomic() context because SQLite does not support disabling them in the middle of a multi-statement transaction.",
							nil,
						)
					}
				}
			}
		}
	}
	return ed, nil
}

// Close flushes DeferredSQL, checks constraints on SQLite if needed, and re-enables FK checks.
func (e *DjangoSchemaEditor) Close(ctx context.Context) error {
	if e == nil || e.closed {
		return nil
	}
	e.closed = true
	var firstErr error
	if err := e.FlushDeferredSQL(ctx); err != nil {
		firstErr = err
	}
	if e.sqliteFKDisabled && !e.CollectSQL {
		if firstErr == nil {
			if err := e.checkSQLiteConstraints(ctx); err != nil {
				firstErr = err
			}
		}
		_, _ = e.DB.ExecContext(ctx, "PRAGMA foreign_keys = ON")
		e.sqliteFKDisabled = false
	}
	return firstErr
}

// FlushDeferredSQL executes and clears all pending DeferredSQL statements.
func (e *DjangoSchemaEditor) FlushDeferredSQL(ctx context.Context) error {
	for _, stmt := range e.DeferredSQL {
		sqlStr := stmt.Render()
		if sqlStr == "" {
			continue
		}
		if err := e.Execute(ctx, sqlStr); err != nil {
			return err
		}
	}
	e.DeferredSQL = nil
	return nil
}

func (e *DjangoSchemaEditor) checkSQLiteConstraints(ctx context.Context) error {
	rows, err := e.DB.QueryContext(ctx, "PRAGMA foreign_key_check")
	if err != nil {
		return err
	}
	defer rows.Close()
	if rows.Next() {
		var tbl, parent string
		var rowid, fkid int64
		_ = rows.Scan(&tbl, &rowid, &parent, &fkid)
		return dberr.NewIntegrityError(fmt.Sprintf("FOREIGN KEY constraint failed on %s (row %d -> %s)", tbl, rowid, parent), nil)
	}
	return rows.Err()
}

// QuoteName quotes an identifier using the active backend's DatabaseOperations.
func (e *DjangoSchemaEditor) QuoteName(name string) string {
	if e.Backend != nil && e.Backend.Operations() != nil {
		return e.Backend.Operations().QuoteName(name)
	}
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

// QuoteValue formats val as a SQL literal using the active backend's SchemaEditor.
func (e *DjangoSchemaEditor) QuoteValue(val any) (string, error) {
	if e.Backend != nil {
		if se := e.Backend.SchemaEditor(e.DB); se != nil {
			return se.QuoteValue(val)
		}
	}
	if val == nil {
		return "NULL", nil
	}
	return fmt.Sprintf("'%v'", val), nil
}

// CreateIndexName computes Django's deterministic truncated index/constraint name.
func (e *DjangoSchemaEditor) CreateIndexName(tableName string, columnNames []string, suffix string) string {
	var ops backend.Operations
	if e.Backend != nil {
		ops = e.Backend.Operations()
	}
	return backend.CreateIndexName(ops, tableName, columnNames, suffix)
}

// Execute logs and runs (or collects if CollectSQL is true) sqlStr with optional params.
// When the backend sets SchemaEditorUsesClientsideParamBinding, %s placeholders are
// merged client-side using QuoteValue and logged with nil params, matching Django 5.2.
func (e *DjangoSchemaEditor) Execute(ctx context.Context, sqlStr string, params ...any) error {
	if e == nil || e.DB == nil {
		return dberr.NewInterfaceError("DjangoSchemaEditor has nil *conn.DB", nil)
	}
	if sqlStr == "" {
		return nil
	}
	if e.Backend != nil && e.Backend.Features() != nil && !e.Backend.Features().CanRollbackDDL() {
		if conn.InAtomicBlock(ctx, e.DB) {
			return dberr.NewTransactionManagementError("Executing DDL statements while in a transaction on databases that can't perform a rollback is prohibited.", nil)
		}
	}

	loggedSQL := sqlStr
	var loggedParams []any
	hasParams := len(params) > 0
	if hasParams {
		loggedParams = params
	}

	execSQL := sqlStr
	var execArgs []any
	if len(params) > 0 {
		if e.Backend != nil && e.Backend.Features() != nil && e.Backend.Features().SchemaEditorUsesClientsideParamBinding() {
			formatted, err := e.composeClientSideSQL(sqlStr, params)
			if err != nil {
				return err
			}
			loggedSQL = formatted
			loggedParams = nil
			hasParams = false
			execSQL = formatted
		} else {
			execArgs = params
		}
	}

	paramsRepr := "None"
	if hasParams {
		paramsRepr = fmt.Sprintf("%v", loggedParams)
	}
	e.Logs = append(e.Logs, SchemaLogRecord{
		SQL:       loggedSQL,
		Params:    loggedParams,
		HasParams: hasParams,
		Message:   fmt.Sprintf("%s; (params %s)", loggedSQL, paramsRepr),
	})

	if e.CollectSQL {
		e.CollectedSQL = append(e.CollectedSQL, execSQL)
		return nil
	}
	_, err := e.DB.ExecContext(ctx, execSQL, execArgs...)
	return err
}

func (e *DjangoSchemaEditor) composeClientSideSQL(sqlStr string, params []any) (string, error) {
	var sb strings.Builder
	paramIdx := 0
	for i := 0; i < len(sqlStr); i++ {
		if sqlStr[i] == '%' && i+1 < len(sqlStr) && sqlStr[i+1] == 's' && paramIdx < len(params) {
			quoted, err := e.QuoteValue(params[paramIdx])
			if err != nil {
				return "", err
			}
			sb.WriteString(quoted)
			paramIdx++
			i++
			continue
		}
		sb.WriteByte(sqlStr[i])
	}
	return sb.String(), nil
}

func (e *DjangoSchemaEditor) vendor() string {
	if e.Backend != nil {
		return e.Backend.Vendor()
	}
	return ""
}

func (e *DjangoSchemaEditor) features() backend.Features {
	if e.Backend != nil {
		return e.Backend.Features()
	}
	return nil
}

// CreateModel creates the database table, constraints, comments, indexes, and implicit M2M
// tables for meta, matching Django 5.2's SchemaEditor.create_model.
func (e *DjangoSchemaEditor) CreateModel(ctx context.Context, meta *orm.ModelMeta) error {
	if meta == nil || !meta.Managed || meta.Proxy || meta.Abstract {
		return nil
	}
	spec, err := orm.TableSpecFromModel(e.Registry, e.Backend, meta)
	if err != nil {
		return err
	}
	for i, f := range meta.LocalConcreteFields {
		if i < len(spec.Columns) {
			if resolved, rErr := e.resolveEffectiveColumnSpec(meta, f); rErr == nil {
				spec.Columns[i] = resolved
			}
		}
	}
	// Django's CREATE TABLE never emits Python/Go defaults (only DBDefaultSQL).
	for i := range spec.Columns {
		if spec.Columns[i].DBDefaultSQL == "" {
			spec.Columns[i].HasDefault = false
			spec.Columns[i].Default = nil
		}
	}
	// Filter out table/column comments if backend doesn't support comments.
	if f := e.features(); f != nil && !f.SupportsComments() {
		spec.Comment = ""
		for i := range spec.Columns {
			spec.Columns[i].Comment = ""
		}
	}
	// Normalize single-column db_index names to Django's CreateIndexName(..., suffix="")
	// and strip TableSpec.Indexes so we create them cleanly via Execute (honoring CollectSQL & _like).
	explicitIndexes := make([]backend.IndexSpec, 0, len(spec.Indexes))
	for _, idx := range meta.Indexes {
		is, err := orm.IndexSpecFromDef(e.Backend, meta, idx)
		if err != nil {
			return err
		}
		explicitIndexes = append(explicitIndexes, is)
	}
	explicitCount := len(meta.Indexes)
	// Note: TableSpecFromModel puts: [db_index fields..., unique_constraint_as_index..., meta.Indexes...]
	// Rebuild Indexes cleanly: field db_index + FK indexes + _like indexes + conditional/expr unique constraints + meta.Indexes + index_together.
	var fieldIndexes []backend.IndexSpec
	for _, f := range meta.LocalConcreteFields {
		fieldIndexes = append(fieldIndexes, e.fieldIndexesForCreate(ctx, meta, f)...)
	}
	// Keep conditional/expression UniqueConstraint indexes generated by TableSpecFromModel
	// (they sit between field db_indexes and the last len(meta.Indexes) items).
	var constraintIndexes []backend.IndexSpec
	endOfSpecial := len(spec.Indexes) - explicitCount
	for _, idx := range spec.Indexes[:maxInt(0, endOfSpecial)] {
		if idx.Unique && (idx.Where != "" || len(idx.Expressions) > 0) {
			// Preserve NullsDistinct if matching constraint in meta.Constraints.
			for _, c := range meta.Constraints {
				if c.Name == idx.Name && c.NullsDistinct != nil {
					idx.NullsDistinct = c.NullsDistinct
				}
			}
			constraintIndexes = append(constraintIndexes, idx)
		}
	}
	spec.Indexes = nil

	// Check if any FK references a table that doesn't exist yet or self-referential when CanCreateInlineFK is false?
	// On PostgreSQL, inline FKs work out of order unless deferred; wait: in PG, REFERENCES table(col) requires target table to exist!
	// If target table does NOT exist yet in DB, defer the FK constraint (like Django's deferred_sql)!
	if e.vendor() == "postgresql" {
		existingTables := e.existingTableSet(ctx)
		for i := range spec.Columns {
			col := &spec.Columns[i]
			if col.References != nil && col.References.CreateConstraint {
				_, refTbl := backend.SplitIdentifier(col.References.ToTable)
				_, selfTbl := backend.SplitIdentifier(meta.DBTable)
				if strings.EqualFold(refTbl, selfTbl) {
					// Self-referential FK works inline in PG CREATE TABLE.
					continue
				}
				if _, ok := existingTables[strings.ToLower(refTbl)]; !ok {
					fkCopy := *col.References
					colName := col.Name
					tableRef := meta.DBTable
					if fkCopy.ConstraintName == "" {
						fkCopy.ConstraintName = e.CreateIndexName(tableRef, []string{colName}, "_fk_"+strings.Trim(fkCopy.ToTable, `"`)+"_"+fkCopy.ToColumn)
					}
					col.References = nil
					e.DeferredSQL = append(e.DeferredSQL, DeferredStatement{
						Table:        tableRef,
						Column:       colName,
						TargetTable:  fkCopy.ToTable,
						TargetColumn: fkCopy.ToColumn,
						Builder: func() string {
							return e.createFKSQL(tableRef, colName, fkCopy)
						},
					})
				}
			}
		}
	}

	if err := e.execCreateTable(ctx, spec); err != nil {
		return err
	}
	for _, idx := range constraintIndexes {
		if err := e.execCreateIndex(ctx, meta.DBTable, idx); err != nil {
			return err
		}
	}
	for _, idx := range fieldIndexes {
		if err := e.execCreateIndex(ctx, meta.DBTable, idx); err != nil {
			return err
		}
	}
	for _, idx := range explicitIndexes {
		if err := e.execCreateIndex(ctx, meta.DBTable, idx); err != nil {
			return err
		}
	}

	// Create auto-created M2M through tables.
	for _, m2m := range meta.ManyToMany {
		if m2m.Through != nil && m2m.Through.AutoCreated {
			if err := e.createM2MThroughModel(ctx, m2m); err != nil {
				return err
			}
		}
	}
	return nil
}

func (e *DjangoSchemaEditor) createM2MThroughModel(ctx context.Context, m2m *orm.ManyToManyField) error {
	if m2m == nil || m2m.Through == nil {
		return nil
	}
	if m2m.DBConstraint {
		return e.CreateModel(ctx, m2m.Through)
	}
	// Clone through model with DBConstraint=false on its FK columns.
	through := m2m.Through
	fields := make([]orm.Field, len(through.LocalFields))
	for i, lf := range through.LocalFields {
		cp := lf.Clone()
		if fk, ok := cp.(*orm.ForeignKey); ok {
			fk.DBConstraint = false
		}
		fields[i] = cp
	}
	cloned := &orm.ModelMeta{
		AppLabel:       through.AppLabel,
		ModelName:      through.ModelName,
		ObjectName:     through.ObjectName,
		DBTable:        through.DBTable,
		Managed:        through.Managed,
		ManagedSet:     through.ManagedSet,
		AutoCreated:    through.AutoCreated,
		LocalFields:    fields,
		UniqueTogether: through.UniqueTogether,
	}
	cloned.Normalize()
	return e.CreateModel(ctx, cloned)
}

// DeleteModel drops auto-created M2M tables, removes deferred SQL referencing meta's table,
// and drops meta's table, matching Django 5.2's SchemaEditor.delete_model.
func (e *DjangoSchemaEditor) DeleteModel(ctx context.Context, meta *orm.ModelMeta) error {
	return e.deleteModelInternal(ctx, meta, true)
}

func (e *DjangoSchemaEditor) deleteModelInternal(ctx context.Context, meta *orm.ModelMeta, handleAutoM2M bool) error {
	if meta == nil || !meta.Managed || meta.Proxy || meta.Abstract {
		return nil
	}
	if handleAutoM2M {
		for _, m2m := range meta.ManyToMany {
			if m2m.Through != nil && m2m.Through.AutoCreated {
				if err := e.DeleteModel(ctx, m2m.Through); err != nil {
					return err
				}
			}
		}
	}

	query := fmt.Sprintf("DROP TABLE %s", e.QuoteName(meta.DBTable))
	if e.vendor() == "postgresql" {
		query += " CASCADE"
	}
	if err := e.Execute(ctx, query); err != nil {
		return err
	}

	kept := e.DeferredSQL[:0]
	for _, stmt := range e.DeferredSQL {
		if !stmt.ReferencesTable(meta.DBTable) {
			kept = append(kept, stmt)
		}
	}
	e.DeferredSQL = kept
	return nil
}

// AlterDBTable renames a model's database table and updates any DeferredSQL references.
func (e *DjangoSchemaEditor) AlterDBTable(ctx context.Context, meta *orm.ModelMeta, oldDBTable, newDBTable string) error {
	if oldDBTable == newDBTable {
		return nil
	}
	if oldDBTable != "" && newDBTable != "" {
		if f := e.features(); f != nil && f.IgnoresTableNameCase() && strings.EqualFold(oldDBTable, newDBTable) {
			return nil
		}
	}
	if err := e.Execute(ctx, fmt.Sprintf("ALTER TABLE %s RENAME TO %s", e.QuoteName(oldDBTable), e.QuoteName(newDBTable))); err != nil {
		return err
	}
	for i := range e.DeferredSQL {
		if strings.EqualFold(stripIdentQuotes(e.DeferredSQL[i].Table), stripIdentQuotes(oldDBTable)) {
			e.DeferredSQL[i].Table = newDBTable
		}
		if strings.EqualFold(stripIdentQuotes(e.DeferredSQL[i].TargetTable), stripIdentQuotes(oldDBTable)) {
			e.DeferredSQL[i].TargetTable = newDBTable
		}
	}
	return nil
}

// AlterDBTableComment updates the table comment if supported by the backend.
func (e *DjangoSchemaEditor) AlterDBTableComment(ctx context.Context, meta *orm.ModelMeta, oldComment, newComment string) error {
	if f := e.features(); f != nil && !f.SupportsComments() {
		return nil
	}
	if oldComment == newComment {
		return nil
	}
	if e.vendor() == "postgresql" {
		if newComment == "" {
			return e.Execute(ctx, fmt.Sprintf("COMMENT ON TABLE %s IS NULL", e.QuoteName(meta.DBTable)))
		}
		qComment, err := e.QuoteValue(newComment)
		if err != nil {
			return err
		}
		return e.Execute(ctx, fmt.Sprintf("COMMENT ON TABLE %s IS %s", e.QuoteName(meta.DBTable), qComment))
	}
	return nil
}

// AddIndex creates an index on meta's table.
func (e *DjangoSchemaEditor) AddIndex(ctx context.Context, meta *orm.ModelMeta, idx orm.IndexDef) error {
	if len(idx.Expressions) > 0 {
		if f := e.features(); f != nil && !f.SupportsExpressionIndexes() {
			return nil
		}
		if err := validateIndexExpressions(e.Backend, idx.Expressions); err != nil {
			return err
		}
	}
	if idx.Condition != nil {
		if f := e.features(); f != nil && !f.SupportsPartialIndexes() {
			return nil
		}
	}
	spec, err := orm.IndexSpecFromDef(e.Backend, meta, idx)
	if err != nil {
		return err
	}
	return e.execCreateIndex(ctx, meta.DBTable, spec)
}

func validateIndexExpressions(b backend.Backend, exprs []orm.Expression) error {
	collateAsExpr := b != nil && b.Features() != nil && b.Features().CollateAsIndexExpression()
	for _, ex := range exprs {
		cur := ex
		seenOrderBy := false
		seenCollate := false
		for cur != nil {
			if ob, ok := cur.(*orm.OrderBy); ok {
				if seenOrderBy {
					return dberr.NewFieldError("Multiple references to OrderBy, Collate can't be used in an indexed expression.", nil)
				}
				seenOrderBy = true
				cur = ob.Expr
				continue
			}
			if !collateAsExpr {
				if fn, ok := cur.(*orm.Func); ok && fn.Function == "COLLATE" && len(fn.Expressions) > 0 {
					if seenCollate {
						return dberr.NewFieldError("Multiple references to OrderBy, Collate can't be used in an indexed expression.", nil)
					}
					seenCollate = true
					cur = fn.Expressions[0]
					continue
				}
			}
			break
		}
		if containsWrapperExpr(cur, collateAsExpr) {
			return dberr.NewFieldError("OrderBy, Collate must be topmost expressions in an indexed expression.", nil)
		}
	}
	return nil
}

func containsWrapperExpr(ex orm.Expression, collateAsExpr bool) bool {
	switch v := ex.(type) {
	case *orm.OrderBy:
		return true
	case *orm.Func:
		if !collateAsExpr && v.Function == "COLLATE" {
			return true
		}
		for _, sub := range v.Expressions {
			if containsWrapperExpr(sub, collateAsExpr) {
				return true
			}
		}
	case *orm.CombinedExpression:
		return containsWrapperExpr(v.LHS, collateAsExpr) || containsWrapperExpr(v.RHS, collateAsExpr)
	}
	return false
}

// RemoveIndex drops idx from meta's table.
func (e *DjangoSchemaEditor) RemoveIndex(ctx context.Context, meta *orm.ModelMeta, idx orm.IndexDef) error {
	if len(idx.Expressions) > 0 {
		if f := e.features(); f != nil && !f.SupportsExpressionIndexes() {
			return nil
		}
	}
	spec, err := orm.IndexSpecFromDef(e.Backend, meta, idx)
	if err != nil {
		return err
	}
	return e.execDropIndex(ctx, meta.DBTable, spec.Name)
}

// RenameIndex renames an index from oldIdx to newIdx.
func (e *DjangoSchemaEditor) RenameIndex(ctx context.Context, meta *orm.ModelMeta, oldIdx, newIdx orm.IndexDef) error {
	oldSpec, err := orm.IndexSpecFromDef(e.Backend, meta, oldIdx)
	if err != nil {
		return err
	}
	newSpec, err := orm.IndexSpecFromDef(e.Backend, meta, newIdx)
	if err != nil {
		return err
	}
	if oldSpec.Name == newSpec.Name {
		return nil
	}
	if f := e.features(); f != nil && f.CanRenameIndex() {
		return e.Execute(ctx, fmt.Sprintf("ALTER INDEX %s RENAME TO %s", e.QuoteName(oldSpec.Name), e.QuoteName(newSpec.Name)))
	}
	if err := e.execDropIndex(ctx, meta.DBTable, oldSpec.Name); err != nil {
		return err
	}
	return e.execCreateIndex(ctx, meta.DBTable, newSpec)
}

// AddConstraint adds a ConstraintDef to meta's table.
func (e *DjangoSchemaEditor) AddConstraint(ctx context.Context, meta *orm.ModelMeta, con orm.ConstraintDef) error {
	if con.NullsDistinct != nil {
		if f := e.features(); f != nil && !f.SupportsNullsDistinctUniqueConstraints() {
			return nil
		}
	}
	if len(con.Expressions) > 0 {
		if f := e.features(); f != nil && !f.SupportsExpressionIndexes() {
			return nil
		}
	}
	if con.Condition != nil {
		if f := e.features(); f != nil && !f.SupportsPartialIndexes() {
			return nil
		}
	}
	if len(con.Include) > 0 {
		if f := e.features(); f != nil && !f.SupportsCoveringIndexes() {
			return nil
		}
	}

	if e.vendor() == "sqlite" && !(con.Kind == backend.ConstraintUnique && (con.Condition != nil || len(con.Expressions) > 0 || len(con.Include) > 0 || con.Deferrable != "")) {
		remakeMeta := *meta
		consCopy := make([]orm.ConstraintDef, 0, len(meta.Constraints)+1)
		found := false
		for _, existing := range meta.Constraints {
			if existing.Name == con.Name && con.Name != "" {
				found = true
			}
			consCopy = append(consCopy, existing)
		}
		if !found {
			consCopy = append(consCopy, con)
		}
		remakeMeta.Constraints = consCopy
		return e.sqliteRemakeTable(ctx, &remakeMeta, sqliteRemakeOpts{})
	}

	tmpMeta := *meta
	tmpMeta.Constraints = []orm.ConstraintDef{con}
	tmpMeta.Indexes = nil
	tmpMeta.UniqueTogether = nil
	spec, err := orm.TableSpecFromModel(e.Registry, e.Backend, &tmpMeta)
	if err != nil {
		return err
	}
	for _, idx := range spec.Indexes {
		if idx.Unique && con.NullsDistinct != nil {
			idx.NullsDistinct = con.NullsDistinct
		}
		if err := e.execCreateIndex(ctx, meta.DBTable, idx); err != nil {
			return err
		}
	}
	for _, c := range spec.Constraints {
		if err := e.execAddConstraint(ctx, meta.DBTable, meta, c); err != nil {
			return err
		}
	}
	return nil
}

// RemoveConstraint removes a ConstraintDef from meta's table.
func (e *DjangoSchemaEditor) RemoveConstraint(ctx context.Context, meta *orm.ModelMeta, con orm.ConstraintDef) error {
	if con.NullsDistinct != nil {
		if f := e.features(); f != nil && !f.SupportsNullsDistinctUniqueConstraints() {
			return nil
		}
	}
	if len(con.Expressions) > 0 {
		if f := e.features(); f != nil && !f.SupportsExpressionIndexes() {
			return nil
		}
	}
	if e.vendor() == "sqlite" && !(con.Kind == backend.ConstraintUnique && (con.Condition != nil || len(con.Expressions) > 0 || len(con.Include) > 0 || con.Deferrable != "")) {
		remakeMeta := *meta
		filtered := make([]orm.ConstraintDef, 0, len(meta.Constraints))
		for _, existing := range meta.Constraints {
			if existing.Name == con.Name && con.Name != "" {
				continue
			}
			filtered = append(filtered, existing)
		}
		remakeMeta.Constraints = filtered
		return e.sqliteRemakeTable(ctx, &remakeMeta, sqliteRemakeOpts{})
	}
	if con.Kind == backend.ConstraintUnique && (con.Condition != nil || len(con.Expressions) > 0) {
		return e.execDropIndex(ctx, meta.DBTable, con.Name)
	}
	return e.execDropConstraint(ctx, meta.DBTable, meta, con.Name)
}

// AlterUniqueTogether updates unique_together constraints on meta's table.
func (e *DjangoSchemaEditor) AlterUniqueTogether(ctx context.Context, meta *orm.ModelMeta, oldUT, newUT [][]string) error {
	oldMap := make(map[string][]string)
	for _, g := range oldUT {
		cols := e.resolveColumns(meta, g)
		oldMap[strings.Join(cols, "\x00")] = cols
	}
	newMap := make(map[string][]string)
	for _, g := range newUT {
		cols := e.resolveColumns(meta, g)
		newMap[strings.Join(cols, "\x00")] = cols
	}
	if e.vendor() == "sqlite" {
		changed := len(oldMap) != len(newMap)
		if !changed {
			for k := range oldMap {
				if _, ok := newMap[k]; !ok {
					changed = true
					break
				}
			}
		}
		if !changed {
			return nil
		}
		remakeMeta := *meta
		remakeMeta.UniqueTogether = newUT
		return e.sqliteRemakeTable(ctx, &remakeMeta, sqliteRemakeOpts{})
	}
	for k, cols := range oldMap {
		if _, keep := newMap[k]; !keep {
			if err := e.deleteComposedConstraint(ctx, meta, cols, false, true); err != nil {
				return err
			}
		}
	}
	for k, cols := range newMap {
		if _, exists := oldMap[k]; !exists {
			name := e.CreateIndexName(meta.DBTable, cols, "_uniq")
			c := backend.ConstraintSpec{
				Name:    name,
				Type:    backend.ConstraintUnique,
				Columns: cols,
			}
			if err := e.execAddConstraint(ctx, meta.DBTable, meta, c); err != nil {
				return err
			}
		}
	}
	return nil
}

// AlterIndexTogether updates index_together indexes on meta's table.
func (e *DjangoSchemaEditor) AlterIndexTogether(ctx context.Context, meta *orm.ModelMeta, oldIT, newIT [][]string) error {
	oldMap := make(map[string][]string)
	for _, g := range oldIT {
		cols := e.resolveColumns(meta, g)
		oldMap[strings.Join(cols, "\x00")] = cols
	}
	newMap := make(map[string][]string)
	for _, g := range newIT {
		cols := e.resolveColumns(meta, g)
		newMap[strings.Join(cols, "\x00")] = cols
	}
	for k, cols := range oldMap {
		if _, keep := newMap[k]; !keep {
			if err := e.deleteComposedConstraint(ctx, meta, cols, true, false); err != nil {
				return err
			}
		}
	}
	for k, cols := range newMap {
		if _, exists := oldMap[k]; !exists {
			idx := backend.IndexSpec{
				Name:    e.CreateIndexName(meta.DBTable, cols, ""),
				Table:   meta.DBTable,
				Columns: cols,
			}
			if err := e.execCreateIndex(ctx, meta.DBTable, idx); err != nil {
				return err
			}
		}
	}
	return nil
}

// AddField adds field to meta's table, matching Django 5.2's SchemaEditor.add_field.
func (e *DjangoSchemaEditor) AddField(ctx context.Context, meta *orm.ModelMeta, field orm.Field) error {
	if field == nil || meta == nil {
		return nil
	}
	if m2m, ok := field.(*orm.ManyToManyField); ok {
		if m2m.Through != nil && m2m.Through.AutoCreated {
			return e.createM2MThroughModel(ctx, m2m)
		}
		return nil
	}
	if !field.IsConcrete() {
		return nil
	}

	colSpec, err := e.resolveEffectiveColumnSpec(meta, field)
	if err != nil {
		return err
	}
	if f := e.features(); f != nil && !f.SupportsComments() {
		colSpec.Comment = ""
	}

	effDefault, hasEffDefault := e.effectiveDefault(field)

	if e.vendor() == "sqlite" {
		needsRemake := colSpec.PrimaryKey ||
			colSpec.Unique ||
			!colSpec.Nullable ||
			hasEffDefault ||
			colSpec.DBDefaultSQL != "" ||
			colSpec.GeneratedPersisted
		if needsRemake {
			return e.sqliteRemakeTable(ctx, meta, sqliteRemakeOpts{
				createField: field,
			})
		}
		// Nullable column with no default can use ALTER TABLE ADD COLUMN directly.
		colCopy := colSpec
		colCopy.HasDefault = false
		colCopy.Default = nil
		if err := e.execSQLiteAddColumn(ctx, meta.DBTable, colCopy); err != nil {
			return err
		}
		for _, idx := range e.fieldIndexesForCreate(ctx, meta, field) {
			if err := e.execCreateIndex(ctx, meta.DBTable, idx); err != nil {
				return err
			}
		}
		return nil
	}

	// PostgreSQL path.
	dropDefault := false
	isAutoCol := colSpec.AutoIncrement || isAutoFieldType(colSpec.Type)
	if colSpec.DBDefaultSQL == "" && colSpec.GeneratedSQL == "" && !isAutoCol {
		if !colSpec.Nullable && hasEffDefault {
			colSpec.HasDefault = true
			colSpec.Default = effDefault
			dropDefault = true
		} else {
			colSpec.HasDefault = false
			colSpec.Default = nil
		}
	} else if colSpec.GeneratedSQL != "" || isAutoCol {
		colSpec.HasDefault = false
		colSpec.Default = nil
	}

	defSQL, err := e.postgresColumnDefSQL(colSpec, true, true)
	if err != nil {
		return err
	}
	addSQL := fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s %s", e.QuoteName(meta.DBTable), e.QuoteName(colSpec.Name), defSQL)
	if colSpec.References != nil && colSpec.References.CreateConstraint && e.vendor() == "postgresql" {
		fkName := colSpec.References.ConstraintName
		if fkName == "" {
			fkName = e.CreateIndexName(meta.DBTable, []string{colSpec.Name}, "_fk_"+strings.Trim(colSpec.References.ToTable, `"`)+"_"+colSpec.References.ToColumn)
			colSpec.References.ConstraintName = fkName
			defSQL, err = e.postgresColumnDefSQL(colSpec, true, true)
			if err != nil {
				return err
			}
			addSQL = fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s %s", e.QuoteName(meta.DBTable), e.QuoteName(colSpec.Name), defSQL)
		}
		ns, _ := backend.SplitIdentifier(meta.DBTable)
		nsPrefix := ""
		if ns != "" {
			nsPrefix = e.QuoteName(ns) + "."
		}
		addSQL += fmt.Sprintf("; SET CONSTRAINTS %s%s IMMEDIATE", nsPrefix, e.QuoteName(fkName))
	}
	if err := e.Execute(ctx, addSQL); err != nil {
		return err
	}
	if dropDefault {
		if err := e.Execute(ctx, fmt.Sprintf("ALTER TABLE %s ALTER COLUMN %s DROP DEFAULT", e.QuoteName(meta.DBTable), e.QuoteName(colSpec.Name))); err != nil {
			return err
		}
	}
	if colSpec.Comment != "" {
		qComment, err := e.QuoteValue(colSpec.Comment)
		if err != nil {
			return err
		}
		if err := e.Execute(ctx, fmt.Sprintf("COMMENT ON COLUMN %s.%s IS %s", e.QuoteName(meta.DBTable), e.QuoteName(colSpec.Name), qComment)); err != nil {
			return err
		}
	}
	for _, idx := range e.fieldIndexesForCreate(ctx, meta, field) {
		if err := e.execCreateIndex(ctx, meta.DBTable, idx); err != nil {
			return err
		}
	}
	return nil
}

// RemoveField removes field from meta's table, matching Django 5.2's SchemaEditor.remove_field.
func (e *DjangoSchemaEditor) RemoveField(ctx context.Context, meta *orm.ModelMeta, field orm.Field) error {
	if field == nil || meta == nil {
		return nil
	}
	if m2m, ok := field.(*orm.ManyToManyField); ok {
		if m2m.Through != nil && m2m.Through.AutoCreated {
			return e.DeleteModel(ctx, m2m.Through)
		}
		return nil
	}
	if !field.IsConcrete() {
		return nil
	}

	colName := field.Column()
	kept := e.DeferredSQL[:0]
	for _, stmt := range e.DeferredSQL {
		if !stmt.ReferencesColumn(meta.DBTable, colName) {
			kept = append(kept, stmt)
		}
	}
	e.DeferredSQL = kept

	if e.vendor() == "sqlite" {
		canDropDirectly := !field.IsPrimaryKey() &&
			!field.IsUnique() &&
			!field.IsDBIndex() &&
			!(isFKRelation(field) && hasDBConstraint(field))
		if canDropDirectly {
			// Check if any Meta constraint/index references the column; if so, remakeTable cleans it properly.
			intro := e.DB.Introspection()
			cons, _ := intro.Constraints(ctx, meta.DBTable)
			for _, ci := range cons {
				if slices.Contains(ci.Columns, colName) {
					canDropDirectly = false
					break
				}
			}
		}
		if canDropDirectly {
			return e.Execute(ctx, fmt.Sprintf("ALTER TABLE %s DROP COLUMN %s", e.QuoteName(meta.DBTable), e.QuoteName(colName)))
		}
		return e.sqliteRemakeTable(ctx, meta, sqliteRemakeOpts{
			deleteField: field,
		})
	}

	// PostgreSQL: drop _like index if present, drop column-level check/unique/FK constraints if needed, then DROP COLUMN CASCADE.
	if e.vendor() == "postgresql" && (field.IsDBIndex() || field.IsUnique()) {
		colSpec, err := e.resolveEffectiveColumnSpec(meta, field)
		if err == nil && isPostgresLikeType(colSpec) {
			likeName := e.CreateIndexName(meta.DBTable, []string{colName}, "_like")
			_ = e.execDropIndex(ctx, meta.DBTable, likeName)
		}
	}
	return e.Execute(ctx, fmt.Sprintf("ALTER TABLE %s DROP COLUMN %s CASCADE", e.QuoteName(meta.DBTable), e.QuoteName(colName)))
}

// AlterField updates oldField to newField on meta's table, matching Django 5.2's SchemaEditor.alter_field.
func (e *DjangoSchemaEditor) AlterField(ctx context.Context, meta *orm.ModelMeta, oldField, newField orm.Field, strict bool) error {
	if meta == nil || oldField == nil || newField == nil {
		return nil
	}

	oldM2M, oldIsM2M := oldField.(*orm.ManyToManyField)
	newM2M, newIsM2M := newField.(*orm.ManyToManyField)
	if oldIsM2M != newIsM2M {
		return dberr.NewFieldError(fmt.Sprintf("Cannot alter field %s into %s - they are not compatible types (you cannot alter to or from M2M fields, or add or remove through= on M2M fields)", oldField.Name(), newField.Name()), nil)
	}
	if oldIsM2M && newIsM2M {
		return e.alterManyToMany(ctx, meta, oldM2M, newM2M, strict)
	}
	if !oldField.IsConcrete() || !newField.IsConcrete() {
		return nil
	}

	oldSpec, err := e.resolveEffectiveColumnSpec(meta, oldField)
	if err != nil {
		return err
	}
	newSpec, err := e.resolveEffectiveColumnSpec(meta, newField)
	if err != nil {
		return err
	}
	if f := e.features(); f != nil && !f.SupportsComments() {
		oldSpec.Comment = ""
		newSpec.Comment = ""
	}

	if !e.fieldShouldBeAltered(oldField, newField, oldSpec, newSpec) {
		return nil
	}

	// Check interprets_empty_strings_as_nulls skip (not applicable to PG/SQLite, but faithful).
	if f := e.features(); f != nil && f.InterpretsEmptyStringsAsNulls() {
		if oldSpec.Nullable != newSpec.Nullable && isTextualInternalType(newField.InternalType()) {
			newSpec.Nullable = oldSpec.Nullable
		}
	}

	if e.vendor() == "sqlite" {
		return e.alterFieldSQLite(ctx, meta, oldField, newField, oldSpec, newSpec)
	}
	return e.alterFieldPostgres(ctx, meta, oldField, newField, oldSpec, newSpec, strict)
}

func (e *DjangoSchemaEditor) fieldShouldBeAltered(oldField, newField orm.Field, oldSpec, newSpec backend.ColumnSpec) bool {
	if oldField.IsPrimaryKey() != newField.IsPrimaryKey() ||
		oldField.IsUnique() != newField.IsUnique() ||
		oldField.IsDBIndex() != newField.IsDBIndex() ||
		oldSpec.Name != newSpec.Name ||
		oldSpec.Type != newSpec.Type ||
		oldSpec.DBType != newSpec.DBType ||
		oldSpec.MaxLength != newSpec.MaxLength ||
		oldSpec.MaxDigits != newSpec.MaxDigits ||
		oldSpec.DecimalPlaces != newSpec.DecimalPlaces ||
		oldSpec.Nullable != newSpec.Nullable ||
		oldSpec.AutoIncrement != newSpec.AutoIncrement ||
		oldSpec.DBDefaultSQL != newSpec.DBDefaultSQL ||
		oldSpec.Collation != newSpec.Collation ||
		oldSpec.Comment != newSpec.Comment ||
		oldSpec.CheckSQL != newSpec.CheckSQL ||
		oldSpec.GeneratedSQL != newSpec.GeneratedSQL ||
		oldSpec.GeneratedPersisted != newSpec.GeneratedPersisted {
		return true
	}
	// Check FK constraint differences (ignoring OnDelete / RelatedName / Editable / Choices / Python Default).
	oldHasFK := oldSpec.References != nil && oldSpec.References.CreateConstraint
	newHasFK := newSpec.References != nil && newSpec.References.CreateConstraint
	if oldHasFK != newHasFK {
		return true
	}
	if oldHasFK && newHasFK {
		if oldSpec.References.ToTable != newSpec.References.ToTable ||
			oldSpec.References.ToColumn != newSpec.References.ToColumn ||
			oldSpec.References.Deferrable != newSpec.References.Deferrable {
			return true
		}
	}
	return false
}

func (e *DjangoSchemaEditor) alterManyToMany(ctx context.Context, meta *orm.ModelMeta, oldM2M, newM2M *orm.ManyToManyField, strict bool) error {
	oldAuto := oldM2M.Through != nil && oldM2M.Through.AutoCreated
	newAuto := newM2M.Through != nil && newM2M.Through.AutoCreated
	if oldAuto && newAuto {
		if oldM2M.Through.DBTable != newM2M.Through.DBTable {
			if err := e.AlterDBTable(ctx, oldM2M.Through, oldM2M.Through.DBTable, newM2M.Through.DBTable); err != nil {
				return err
			}
		}
		// Alter fields on through table (e.g. target model repoint or column rename).
		for _, oldTF := range oldM2M.Through.LocalConcreteFields {
			if oldTF.IsPrimaryKey() {
				continue
			}
			for _, newTF := range newM2M.Through.LocalConcreteFields {
				if newTF.IsPrimaryKey() {
					continue
				}
				if oldTF.Name() == newTF.Name() || (oldTF.Name() != meta.ModelName && newTF.Name() != meta.ModelName) {
					if err := e.AlterField(ctx, newM2M.Through, oldTF, newTF, strict); err != nil {
						return err
					}
					break
				}
			}
		}
		return nil
	}
	if oldAuto != newAuto {
		return dberr.NewFieldError(fmt.Sprintf("Cannot alter field %s into %s - they are not compatible types (you cannot alter to or from M2M fields, or add or remove through= on M2M fields)", oldM2M.Name(), newM2M.Name()), nil)
	}
	return nil
}

func (e *DjangoSchemaEditor) alterFieldSQLite(ctx context.Context, meta *orm.ModelMeta, oldField, newField orm.Field, oldSpec, newSpec backend.ColumnSpec) error {
	// If only the column name changed and no other schema/FK attributes changed, RENAME COLUMN directly.
	if oldSpec.Name != newSpec.Name {
		oldCheck := oldSpec
		oldCheck.Name = newSpec.Name
		hasFK := (oldSpec.References != nil && oldSpec.References.CreateConstraint) ||
			(newSpec.References != nil && newSpec.References.CreateConstraint)
		if oldCheck.Type == newSpec.Type &&
			oldCheck.DBType == newSpec.DBType &&
			oldCheck.MaxLength == newSpec.MaxLength &&
			oldCheck.MaxDigits == newSpec.MaxDigits &&
			oldCheck.DecimalPlaces == newSpec.DecimalPlaces &&
			oldCheck.Nullable == newSpec.Nullable &&
			oldCheck.PrimaryKey == newSpec.PrimaryKey &&
			oldCheck.AutoIncrement == newSpec.AutoIncrement &&
			oldCheck.Unique == newSpec.Unique &&
			oldCheck.DBDefaultSQL == newSpec.DBDefaultSQL &&
			oldCheck.Collation == newSpec.Collation &&
			oldCheck.CheckSQL == newSpec.CheckSQL &&
			oldCheck.GeneratedSQL == newSpec.GeneratedSQL &&
			oldField.IsDBIndex() == newField.IsDBIndex() &&
			!hasFK {
			if err := e.Execute(ctx, fmt.Sprintf("ALTER TABLE %s RENAME COLUMN %s TO %s", e.QuoteName(meta.DBTable), e.QuoteName(oldSpec.Name), e.QuoteName(newSpec.Name))); err != nil {
				return err
			}
			for i := range e.DeferredSQL {
				if e.DeferredSQL[i].ReferencesColumn(meta.DBTable, oldSpec.Name) {
					if strings.EqualFold(stripIdentQuotes(e.DeferredSQL[i].Table), stripIdentQuotes(meta.DBTable)) && strings.EqualFold(e.DeferredSQL[i].Column, oldSpec.Name) {
						e.DeferredSQL[i].Column = newSpec.Name
					}
					if strings.EqualFold(stripIdentQuotes(e.DeferredSQL[i].TargetTable), stripIdentQuotes(meta.DBTable)) && strings.EqualFold(e.DeferredSQL[i].TargetColumn, oldSpec.Name) {
						e.DeferredSQL[i].TargetColumn = newSpec.Name
					}
				}
			}
			return nil
		}
	}
	return e.sqliteRemakeTable(ctx, meta, sqliteRemakeOpts{
		alterOld: oldField,
		alterNew: newField,
	})
}

func (e *DjangoSchemaEditor) alterFieldPostgres(ctx context.Context, meta *orm.ModelMeta, oldField, newField orm.Field, oldSpec, newSpec backend.ColumnSpec, strict bool) error {
	qTable := e.QuoteName(meta.DBTable)
	intro := e.DB.Introspection()
	cons, err := intro.Constraints(ctx, meta.DBTable)
	if err != nil {
		return err
	}

	oldCol := oldSpec.Name
	newCol := newSpec.Name

	// 1. Drop old FK constraint if FK changed or removed.
	oldFK := oldSpec.References != nil && oldSpec.References.CreateConstraint
	newFK := newSpec.References != nil && newSpec.References.CreateConstraint
	fkChanged := oldFK && (!newFK ||
		oldSpec.References.ToTable != newSpec.References.ToTable ||
		oldSpec.References.ToColumn != newSpec.References.ToColumn ||
		oldSpec.References.Deferrable != newSpec.References.Deferrable)

	var droppedFKNames []string
	if fkChanged {
		for name, ci := range cons {
			if ci.ForeignKey != nil && len(ci.Columns) == 1 && ci.Columns[0] == oldCol {
				droppedFKNames = append(droppedFKNames, name)
			}
		}
		slices.Sort(droppedFKNames)
		for _, fkName := range droppedFKNames {
			if err := e.Execute(ctx, fmt.Sprintf("SET CONSTRAINTS %s IMMEDIATE; ALTER TABLE %s DROP CONSTRAINT %s", e.QuoteName(fkName), qTable, e.QuoteName(fkName))); err != nil {
				return err
			}
		}
	}

	// 2. Drop old unique constraint if unique was removed (or became PK).
	oldUnique := oldField.IsUnique() && !oldField.IsPrimaryKey()
	newUnique := newField.IsUnique() && !newField.IsPrimaryKey()
	if oldUnique && !newUnique {
		metaUniqueNames := e.metaConstraintNameSet(meta)
		var uniqNames []string
		for name, ci := range cons {
			if ci.Unique && !ci.PrimaryKey && !ci.Index && len(ci.Columns) == 1 && ci.Columns[0] == oldCol {
				if _, isMeta := metaUniqueNames[name]; !isMeta {
					uniqNames = append(uniqNames, name)
				}
			}
		}
		slices.Sort(uniqNames)
		for _, un := range uniqNames {
			if err := e.Execute(ctx, fmt.Sprintf("ALTER TABLE %s DROP CONSTRAINT %s", qTable, e.QuoteName(un))); err != nil {
				return err
			}
		}
		// Also drop _uniq index if created via unique index.
		for name, ci := range cons {
			if ci.Unique && ci.Index && len(ci.Columns) == 1 && ci.Columns[0] == oldCol {
				if _, isMeta := metaUniqueNames[name]; !isMeta {
					_ = e.execDropIndex(ctx, meta.DBTable, name)
				}
			}
		}
	}

	// 3. Drop old db_index if removed or moved to unique (or FK index removed).
	oldHadIdx := (oldField.IsDBIndex() || (oldFK && e.features().IndexesForeignKeys())) && !oldField.IsPrimaryKey() && !oldField.IsUnique()
	newHasIdx := (newField.IsDBIndex() || (newFK && e.features().IndexesForeignKeys())) && !newField.IsPrimaryKey() && !newField.IsUnique()
	if oldHadIdx && !newHasIdx {
		metaIdxNames := e.metaIndexNameSet(meta)
		likeName := e.CreateIndexName(meta.DBTable, []string{oldCol}, "_like")
		var idxNames []string
		for name, ci := range cons {
			if ci.Index && !ci.Unique && len(ci.Columns) == 1 && ci.Columns[0] == oldCol {
				if _, isMeta := metaIdxNames[name]; isMeta || name == likeName {
					continue
				}
				idxNames = append(idxNames, name)
			}
		}
		slices.Sort(idxNames)
		for _, idxName := range idxNames {
			if err := e.execDropIndex(ctx, meta.DBTable, idxName); err != nil {
				return err
			}
		}
	}

	// 4. Drop _like index if unique/db_index removed or changing away from varchar/text.
	oldTypeSQL, oldAutoCheck, oldIsAuto, err := e.postgresColType(oldSpec)
	if err != nil {
		return err
	}
	newTypeSQL, newAutoCheck, newIsAuto, err := e.postgresColType(newSpec)
	if err != nil {
		return err
	}
	oldHadLike := (oldField.IsDBIndex() || oldField.IsUnique()) && isPostgresLikeType(oldSpec)
	changingFromLike := oldHadLike && ((strings.HasPrefix(oldTypeSQL, "varchar") && !strings.HasPrefix(newTypeSQL, "varchar")) ||
		(strings.HasPrefix(oldTypeSQL, "text") && !strings.HasPrefix(newTypeSQL, "text")))
	removingLike := oldHadLike && !(newField.IsDBIndex() || newField.IsUnique())
	if changingFromLike || removingLike {
		likeName := e.CreateIndexName(meta.DBTable, []string{oldCol}, "_like")
		_ = e.execDropIndex(ctx, meta.DBTable, likeName)
	}

	// 5. Drop old column check constraints if changed.
	if oldAutoCheck != newAutoCheck || oldSpec.CheckSQL != newSpec.CheckSQL {
		metaChkNames := e.metaConstraintNameSet(meta)
		var chkNames []string
		for name, ci := range cons {
			if ci.Check && len(ci.Columns) == 1 && ci.Columns[0] == oldCol {
				if _, isMeta := metaChkNames[name]; !isMeta {
					chkNames = append(chkNames, name)
				}
			}
		}
		slices.Sort(chkNames)
		for _, cn := range chkNames {
			if err := e.Execute(ctx, fmt.Sprintf("ALTER TABLE %s DROP CONSTRAINT %s", qTable, e.QuoteName(cn))); err != nil {
				return err
			}
		}
	}

	// 6. Drop primary key if field is no longer PK.
	if oldField.IsPrimaryKey() && !newField.IsPrimaryKey() {
		for name, ci := range cons {
			if ci.PrimaryKey {
				if err := e.Execute(ctx, fmt.Sprintf("ALTER TABLE %s DROP CONSTRAINT %s", qTable, e.QuoteName(name))); err != nil {
					return err
				}
				break
			}
		}
	}

	// 7. Rename column if needed.
	if oldCol != newCol {
		if err := e.Execute(ctx, fmt.Sprintf("ALTER TABLE %s RENAME COLUMN %s TO %s", qTable, e.QuoteName(oldCol), e.QuoteName(newCol))); err != nil {
			return err
		}
		for i := range e.DeferredSQL {
			if strings.EqualFold(stripIdentQuotes(e.DeferredSQL[i].Table), stripIdentQuotes(meta.DBTable)) && strings.EqualFold(e.DeferredSQL[i].Column, oldCol) {
				e.DeferredSQL[i].Column = newCol
			}
			if strings.EqualFold(stripIdentQuotes(e.DeferredSQL[i].TargetTable), stripIdentQuotes(meta.DBTable)) && strings.EqualFold(e.DeferredSQL[i].TargetColumn, oldCol) {
				e.DeferredSQL[i].TargetColumn = newCol
			}
		}
	}
	qCol := e.QuoteName(newCol)

	// 8. Handle Generated field changes (drop and re-add if generated expression/persisted changed).
	if oldSpec.GeneratedSQL != newSpec.GeneratedSQL || oldSpec.GeneratedPersisted != newSpec.GeneratedPersisted {
		if err := e.Execute(ctx, fmt.Sprintf("ALTER TABLE %s DROP COLUMN %s CASCADE", qTable, qCol)); err != nil {
			return err
		}
		defSQL, err := e.postgresColumnDefSQL(newSpec, true, true)
		if err != nil {
			return err
		}
		return e.Execute(ctx, fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s %s", qTable, qCol, defSQL))
	}

	// 9. Handle type, identity, sequence, collation changes.
	oldAuto := oldIsAuto || oldSpec.AutoIncrement
	newAuto := newIsAuto || newSpec.AutoIncrement
	if oldTypeSQL != newTypeSQL || oldSpec.Collation != newSpec.Collation || oldAuto != newAuto {
		if oldAuto && !newAuto {
			if err := e.Execute(ctx, fmt.Sprintf("ALTER TABLE %s ALTER COLUMN %s DROP IDENTITY IF EXISTS", qTable, qCol)); err != nil {
				return err
			}
		}
		if oldTypeSQL != newTypeSQL || oldSpec.Collation != newSpec.Collation {
			clause := fmt.Sprintf("ALTER TABLE %s ALTER COLUMN %s TYPE %s", qTable, qCol, newTypeSQL)
			if newSpec.Collation != "" {
				clause += " COLLATE " + e.QuoteName(newSpec.Collation)
			}
			if oldTypeSQL != newTypeSQL && postgresBaseDataType(oldField, oldSpec) != postgresBaseDataType(newField, newSpec) {
				clause += fmt.Sprintf(" USING %s::%s", qCol, newTypeSQL)
			}
			if err := e.Execute(ctx, clause); err != nil {
				return err
			}
		}
		if !oldAuto && newAuto {
			if err := e.Execute(ctx, fmt.Sprintf("ALTER TABLE %s ALTER COLUMN %s ADD GENERATED BY DEFAULT AS IDENTITY", qTable, qCol)); err != nil {
				return err
			}
		}
		if pgIntro, ok := intro.(interface {
			Sequences(context.Context, string) (map[string]string, error)
		}); ok {
			seqs, _ := pgIntro.Sequences(ctx, meta.DBTable)
			if seqName, hasSeq := seqs[newCol]; hasSeq && seqName != "" {
				if oldAuto && !newAuto {
					if err := e.Execute(ctx, fmt.Sprintf("DROP SEQUENCE IF EXISTS %s CASCADE", e.QuoteName(seqName))); err != nil {
						return err
					}
				} else if oldAuto && newAuto && oldTypeSQL != newTypeSQL {
					if err := e.Execute(ctx, fmt.Sprintf("ALTER SEQUENCE IF EXISTS %s AS %s", e.QuoteName(seqName), newTypeSQL)); err != nil {
						return err
					}
				}
			}
		}
	}

	// 10. Handle DBDefaultSQL changes (never touch Python/Go defaults here unless NULL->NOT NULL below!).
	if oldSpec.DBDefaultSQL != newSpec.DBDefaultSQL {
		if newSpec.DBDefaultSQL != "" {
			if err := e.Execute(ctx, fmt.Sprintf("ALTER TABLE %s ALTER COLUMN %s SET DEFAULT %s", qTable, qCol, newSpec.DBDefaultSQL)); err != nil {
				return err
			}
		} else {
			if err := e.Execute(ctx, fmt.Sprintf("ALTER TABLE %s ALTER COLUMN %s DROP DEFAULT", qTable, qCol)); err != nil {
				return err
			}
		}
	}

	// 11. Handle nullability changes.
	if oldSpec.Nullable != newSpec.Nullable {
		if !newSpec.Nullable {
			// Populate NULL rows using effective_default (or DBDefaultSQL) before SET NOT NULL.
			if newSpec.DBDefaultSQL != "" {
				if err := e.Execute(ctx, fmt.Sprintf("UPDATE %s SET %s = %s WHERE %s IS NULL; SET CONSTRAINTS ALL IMMEDIATE", qTable, qCol, newSpec.DBDefaultSQL, qCol)); err != nil {
					return err
				}
			} else if effDefault, hasEff := e.effectiveDefault(newField); hasEff {
				qDef, err := e.QuoteValue(effDefault)
				if err != nil {
					return err
				}
				if err := e.Execute(ctx, fmt.Sprintf("UPDATE %s SET %s = %s WHERE %s IS NULL; SET CONSTRAINTS ALL IMMEDIATE", qTable, qCol, qDef, qCol)); err != nil {
					return err
				}
			} else if strict {
				// Let SET NOT NULL fail if NULL values exist.
			}
			if err := e.Execute(ctx, fmt.Sprintf("ALTER TABLE %s ALTER COLUMN %s SET NOT NULL", qTable, qCol)); err != nil {
				return err
			}
		} else {
			if err := e.Execute(ctx, fmt.Sprintf("ALTER TABLE %s ALTER COLUMN %s DROP NOT NULL", qTable, qCol)); err != nil {
				return err
			}
		}
	}

	// 12. Handle comment changes.
	if oldSpec.Comment != newSpec.Comment {
		if newSpec.Comment == "" {
			if err := e.Execute(ctx, fmt.Sprintf("COMMENT ON COLUMN %s.%s IS NULL", qTable, qCol)); err != nil {
				return err
			}
		} else {
			qComment, err := e.QuoteValue(newSpec.Comment)
			if err != nil {
				return err
			}
			if err := e.Execute(ctx, fmt.Sprintf("COMMENT ON COLUMN %s.%s IS %s", qTable, qCol, qComment)); err != nil {
				return err
			}
		}
	}

	// 13. Add PK if field became PK.
	if !oldField.IsPrimaryKey() && newField.IsPrimaryKey() {
		// Remove any existing PK if present and different.
		for name, ci := range cons {
			if ci.PrimaryKey && !(len(ci.Columns) == 1 && ci.Columns[0] == newCol) {
				if err := e.Execute(ctx, fmt.Sprintf("ALTER TABLE %s DROP CONSTRAINT %s", qTable, e.QuoteName(name))); err != nil {
					return err
				}
				break
			}
		}
		pkName := e.CreateIndexName(meta.DBTable, []string{newCol}, "_pk")
		if err := e.Execute(ctx, fmt.Sprintf("ALTER TABLE %s ADD CONSTRAINT %s PRIMARY KEY (%s)", qTable, e.QuoteName(pkName), qCol)); err != nil {
			return err
		}
	}

	// 14. Add new unique constraint if unique added (and not PK).
	if !oldUnique && newUnique {
		uniqName := e.CreateIndexName(meta.DBTable, []string{newCol}, "_uniq")
		if err := e.Execute(ctx, fmt.Sprintf("ALTER TABLE %s ADD CONSTRAINT %s UNIQUE (%s)", qTable, e.QuoteName(uniqName), qCol)); err != nil {
			return err
		}
	}

	// 15. Add new check constraint if added/changed.
	if oldAutoCheck != newAutoCheck || oldSpec.CheckSQL != newSpec.CheckSQL {
		var checks []string
		if newAutoCheck != "" {
			checks = append(checks, newAutoCheck)
		}
		if newSpec.CheckSQL != "" {
			checks = append(checks, newSpec.CheckSQL)
		}
		if len(checks) > 0 {
			chkName := e.CreateIndexName(meta.DBTable, []string{newCol}, "_chk")
			if err := e.Execute(ctx, fmt.Sprintf("ALTER TABLE %s ADD CONSTRAINT %s CHECK (%s)", qTable, e.QuoteName(chkName), strings.Join(checks, " AND "))); err != nil {
				return err
			}
		}
	}

	// 16. Add new db_index / FK index if needed.
	if !oldHadIdx && newHasIdx {
		idxName := e.CreateIndexName(meta.DBTable, []string{newCol}, "")
		if err := e.execCreateIndex(ctx, meta.DBTable, backend.IndexSpec{
			Name:    idxName,
			Table:   meta.DBTable,
			Columns: []string{newCol},
		}); err != nil {
			return err
		}
	}

	// 17. Add _like index if needed.
	newNeedsLike := (newField.IsDBIndex() || newField.IsUnique()) && isPostgresLikeType(newSpec)
	if newNeedsLike && (!oldHadLike || changingFromLike || oldSpec.Collation != newSpec.Collation) {
		if likeIdx := e.createLikeIndexSpec(ctx, meta.DBTable, newSpec); likeIdx != nil {
			if err := e.execCreateIndex(ctx, meta.DBTable, *likeIdx); err != nil {
				return err
			}
		}
	}

	// 18. Re-add / add FK constraint if added or repointed.
	if newFK && (!oldFK || fkChanged) {
		fk := *newSpec.References
		if fk.ConstraintName == "" {
			fk.ConstraintName = e.CreateIndexName(meta.DBTable, []string{newCol}, "_fk_"+strings.Trim(fk.ToTable, `"`)+"_"+fk.ToColumn)
		}
		if err := e.Execute(ctx, e.createFKSQL(meta.DBTable, newCol, fk)); err != nil {
			return err
		}
	}

	return nil
}

// --- SQLite table remake helper ---

type sqliteRemakeOpts struct {
	createField orm.Field
	deleteField orm.Field
	alterOld    orm.Field
	alterNew    orm.Field
}

func (e *DjangoSchemaEditor) sqliteRemakeTable(ctx context.Context, meta *orm.ModelMeta, opts sqliteRemakeOpts) error {
	// Collect current concrete fields in order.
	body := make([]orm.Field, 0, len(meta.LocalConcreteFields)+1)
	body = append(body, meta.LocalConcreteFields...)

	oldColByNewCol := make(map[string]string, len(body))
	for _, f := range body {
		if f.IsGenerated() {
			continue
		}
		oldColByNewCol[f.Column()] = f.Column()
	}

	var restorePK orm.Field
	introducingPK := (opts.createField != nil && opts.createField.IsPrimaryKey()) ||
		(opts.alterNew != nil && opts.alterNew.IsPrimaryKey())

	if introducingPK {
		filtered := body[:0]
		for _, f := range body {
			isSameAlter := opts.alterOld != nil && f.Name() == opts.alterOld.Name()
			if f.IsPrimaryKey() && !isSameAlter {
				if f.IsAutoCreated() {
					delete(oldColByNewCol, f.Column())
					continue
				}
				// Clone field with PrimaryKey = false for the new table definition.
				cp := cloneFieldWithoutPK(f)
				restorePK = f
				filtered = append(filtered, cp)
				continue
			}
			filtered = append(filtered, f)
		}
		body = filtered
	}

	var copyExprByNewCol = make(map[string]string, len(body)+1)
	for _, f := range body {
		if f.IsGenerated() {
			continue
		}
		copyExprByNewCol[f.Column()] = e.QuoteName(f.Column())
	}

	if opts.createField != nil {
		alreadyPresent := false
		for _, bf := range body {
			if bf.Name() == opts.createField.Name() || bf.Column() == opts.createField.Column() {
				alreadyPresent = true
				break
			}
		}
		if !alreadyPresent {
			body = append(body, opts.createField)
		}
		if !opts.createField.IsGenerated() && !opts.createField.IsManyToMany() && opts.createField.IsConcrete() {
			if opts.createField.HasDBDefault() {
				if spec, err := opts.createField.ColumnSpec(e.Registry, e.Backend); err == nil && spec.DBDefaultSQL != "" {
					copyExprByNewCol[opts.createField.Column()] = spec.DBDefaultSQL
				}
			} else if eff, hasEff := e.effectiveDefault(opts.createField); hasEff {
				qVal, err := e.QuoteValue(eff)
				if err != nil {
					return err
				}
				copyExprByNewCol[opts.createField.Column()] = qVal
			}
		}
	}

	renameMap := make(map[string]string)
	if opts.alterOld != nil && opts.alterNew != nil {
		delete(copyExprByNewCol, opts.alterOld.Column())
		replaced := false
		for i, f := range body {
			if f.Name() == opts.alterOld.Name() || f.Column() == opts.alterOld.Column() {
				body[i] = opts.alterNew
				replaced = true
				break
			}
		}
		if !replaced {
			body = append(body, opts.alterNew)
		}
		renameMap[opts.alterOld.Name()] = opts.alterNew.Name()
		if !opts.alterNew.IsGenerated() {
			if opts.alterOld.IsNull() && !opts.alterNew.IsNull() {
				if opts.alterNew.HasDBDefault() {
					if spec, err := opts.alterNew.ColumnSpec(e.Registry, e.Backend); err == nil && spec.DBDefaultSQL != "" {
						copyExprByNewCol[opts.alterNew.Column()] = fmt.Sprintf("COALESCE(%s, %s)", e.QuoteName(opts.alterOld.Column()), spec.DBDefaultSQL)
					}
				} else if eff, hasEff := e.effectiveDefault(opts.alterNew); hasEff {
					qVal, err := e.QuoteValue(eff)
					if err != nil {
						return err
					}
					copyExprByNewCol[opts.alterNew.Column()] = fmt.Sprintf("COALESCE(%s, %s)", e.QuoteName(opts.alterOld.Column()), qVal)
				} else {
					copyExprByNewCol[opts.alterNew.Column()] = e.QuoteName(opts.alterOld.Column())
				}
			} else {
				copyExprByNewCol[opts.alterNew.Column()] = e.QuoteName(opts.alterOld.Column())
			}
		}
	}

	if opts.deleteField != nil {
		delete(copyExprByNewCol, opts.deleteField.Column())
		filtered := body[:0]
		for _, f := range body {
			if f.Name() != opts.deleteField.Name() && f.Column() != opts.deleteField.Column() {
				filtered = append(filtered, f)
			}
		}
		body = filtered
	}

	// Build temporary ModelMeta for new__<table>.
	_, rawTbl := backend.SplitIdentifier(meta.DBTable)
	tmpTable := "new__" + rawTbl

	newUT := make([][]string, 0, len(meta.UniqueTogether))
	for _, g := range meta.UniqueTogether {
		if opts.deleteField != nil && slices.Contains(g, opts.deleteField.Name()) {
			continue
		}
		grp := make([]string, len(g))
		for i, fn := range g {
			if rn, ok := renameMap[fn]; ok {
				grp[i] = rn
			} else {
				grp[i] = fn
			}
		}
		newUT = append(newUT, grp)
	}

	var newIdxs []orm.IndexDef
	for _, idx := range meta.Indexes {
		if opts.deleteField != nil && slices.Contains(idx.Fields, opts.deleteField.Name()) {
			continue
		}
		newIdxs = append(newIdxs, idx)
	}

	tmpMeta := &orm.ModelMeta{
		AppLabel:          meta.AppLabel,
		ModelName:         meta.ModelName,
		ObjectName:        meta.ObjectName,
		DBTable:           tmpTable,
		Managed:           true,
		ManagedSet:        true,
		LocalFields:       body,
		UniqueTogether:    newUT,
		Indexes:           newIdxs,
		Constraints:       meta.Constraints,
		CompositePKFields: meta.CompositePKFields,
	}
	tmpMeta.Normalize()

	// Build TableSpec using tmpMeta for columns/constraints, then create table ONLY (indexes created after rename).
	spec, err := orm.TableSpecFromModel(e.Registry, e.Backend, tmpMeta)
	if err != nil {
		return err
	}
	for i, f := range tmpMeta.LocalConcreteFields {
		if i < len(spec.Columns) {
			if resolved, rErr := e.resolveEffectiveColumnSpec(tmpMeta, f); rErr == nil {
				spec.Columns[i] = resolved
			}
		}
	}
	for i := range spec.Columns {
		if spec.Columns[i].DBDefaultSQL == "" {
			spec.Columns[i].HasDefault = false
			spec.Columns[i].Default = nil
		}
	}
	spec.Indexes = nil
	// Recompute UniqueTogether constraint names against original meta.DBTable so names stay stable.
	for i := range spec.Constraints {
		if spec.Constraints[i].Type == backend.ConstraintUnique && strings.HasPrefix(spec.Constraints[i].Name, tmpTable+"_") && strings.HasSuffix(spec.Constraints[i].Name, "_uniq") {
			spec.Constraints[i].Name = e.CreateIndexName(meta.DBTable, spec.Constraints[i].Columns, "_uniq")
		}
	}

	if err := e.execCreateTable(ctx, spec); err != nil {
		return err
	}

	// Copy rows.
	var destCols, srcExprs []string
	for _, f := range body {
		if f.IsGenerated() || !f.IsConcrete() {
			continue
		}
		col := f.Column()
		if expr, ok := copyExprByNewCol[col]; ok {
			destCols = append(destCols, e.QuoteName(col))
			srcExprs = append(srcExprs, expr)
		}
	}
	if len(destCols) > 0 {
		copySQL := fmt.Sprintf(
			"INSERT INTO %s (%s) SELECT %s FROM %s",
			e.QuoteName(tmpTable),
			strings.Join(destCols, ", "),
			strings.Join(srcExprs, ", "),
			e.QuoteName(meta.DBTable),
		)
		if err := e.Execute(ctx, copySQL); err != nil {
			return err
		}
	}

	if err := e.deleteModelInternal(ctx, meta, false); err != nil {
		return err
	}
	if err := e.AlterDBTable(ctx, tmpMeta, tmpTable, meta.DBTable); err != nil {
		return err
	}

	// Recreate indexes using the restored meta.DBTable name.
	restoredMeta := &orm.ModelMeta{
		AppLabel:          meta.AppLabel,
		ModelName:         meta.ModelName,
		ObjectName:        meta.ObjectName,
		DBTable:           meta.DBTable,
		Managed:           true,
		ManagedSet:        true,
		LocalFields:       body,
		UniqueTogether:    newUT,
		Indexes:           newIdxs,
		Constraints:       meta.Constraints,
		CompositePKFields: meta.CompositePKFields,
	}
	restoredMeta.Normalize()
	restoredSpec, err := orm.TableSpecFromModel(e.Registry, e.Backend, restoredMeta)
	if err != nil {
		return err
	}
	var explicitIndexes []backend.IndexSpec
	for _, idx := range newIdxs {
		is, err := orm.IndexSpecFromDef(e.Backend, restoredMeta, idx)
		if err != nil {
			return err
		}
		explicitIndexes = append(explicitIndexes, is)
	}
	var fieldIndexes []backend.IndexSpec
	for _, f := range restoredMeta.LocalConcreteFields {
		fieldIndexes = append(fieldIndexes, e.fieldIndexesForCreate(ctx, restoredMeta, f)...)
	}
	var constraintIndexes []backend.IndexSpec
	endOfSpecial := len(restoredSpec.Indexes) - len(newIdxs)
	for _, idx := range restoredSpec.Indexes[:maxInt(0, endOfSpecial)] {
		if idx.Unique && (idx.Where != "" || len(idx.Expressions) > 0) {
			constraintIndexes = append(constraintIndexes, idx)
		}
	}
	for _, idx := range constraintIndexes {
		if err := e.execCreateIndex(ctx, meta.DBTable, idx); err != nil {
			return err
		}
	}
	for _, idx := range fieldIndexes {
		if err := e.execCreateIndex(ctx, meta.DBTable, idx); err != nil {
			return err
		}
	}
	for _, idx := range explicitIndexes {
		if err := e.execCreateIndex(ctx, meta.DBTable, idx); err != nil {
			return err
		}
	}
	_ = restorePK
	return nil
}

// --- Low-level SQL builders & helpers routed through Execute ---

func (e *DjangoSchemaEditor) execCreateTable(ctx context.Context, table backend.TableSpec) error {
	hasCompositePK := len(table.PrimaryKey) > 1
	defs := make([]string, 0, len(table.Columns)+len(table.Constraints)+1)

	for _, col := range table.Columns {
		var def string
		var err error
		if e.vendor() == "postgresql" {
			def, err = e.postgresColumnDefSQL(col, true, !hasCompositePK)
		} else {
			def, err = e.sqliteColumnDefSQL(col, true, !hasCompositePK)
		}
		if err != nil {
			return err
		}
		defs = append(defs, fmt.Sprintf("%s %s", e.QuoteName(col.Name), def))
	}

	if hasCompositePK {
		defs = append(defs, fmt.Sprintf("PRIMARY KEY (%s)", e.joinQuotedNames(table.PrimaryKey)))
	}

	for _, c := range table.Constraints {
		if e.vendor() == "sqlite" {
			if c.Type == backend.ConstraintUnique && (len(c.Include) > 0 || c.Deferrable != backend.DeferrableNone) {
				continue
			}
		}
		cDef, err := e.constraintDefSQL(c)
		if err != nil {
			return err
		}
		defs = append(defs, cDef)
	}

	createKw := "CREATE TABLE"
	if table.Temporary {
		createKw = "CREATE TEMPORARY TABLE"
	}
	query := fmt.Sprintf("%s %s (%s)", createKw, e.QuoteName(table.Name), strings.Join(defs, ", "))
	if e.vendor() == "postgresql" && table.Tablespace != "" {
		query += " TABLESPACE " + e.QuoteName(table.Tablespace)
	}
	if err := e.Execute(ctx, query); err != nil {
		return err
	}

	if e.vendor() == "postgresql" {
		if table.Comment != "" {
			qComment, err := e.QuoteValue(table.Comment)
			if err != nil {
				return err
			}
			if err := e.Execute(ctx, fmt.Sprintf("COMMENT ON TABLE %s IS %s", e.QuoteName(table.Name), qComment)); err != nil {
				return err
			}
		}
		for _, col := range table.Columns {
			if col.Comment != "" {
				qComment, err := e.QuoteValue(col.Comment)
				if err != nil {
					return err
				}
				if err := e.Execute(ctx, fmt.Sprintf("COMMENT ON COLUMN %s.%s IS %s", e.QuoteName(table.Name), e.QuoteName(col.Name), qComment)); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func (e *DjangoSchemaEditor) execSQLiteAddColumn(ctx context.Context, tableName string, col backend.ColumnSpec) error {
	def, err := e.sqliteColumnDefSQL(col, true, false)
	if err != nil {
		return err
	}
	return e.Execute(ctx, fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s %s", e.QuoteName(tableName), e.QuoteName(col.Name), def))
}

func (e *DjangoSchemaEditor) execCreateIndex(ctx context.Context, tableName string, idx backend.IndexSpec) error {
	if tableName == "" {
		tableName = idx.Table
	}
	var sqlStr string
	if e.vendor() == "postgresql" {
		sqlStr = e.postgresCreateIndexSQL(tableName, idx)
	} else {
		sqlStr = e.sqliteCreateIndexSQL(tableName, idx)
	}
	return e.Execute(ctx, sqlStr)
}

func (e *DjangoSchemaEditor) execDropIndex(ctx context.Context, tableName, indexName string) error {
	if e.vendor() == "postgresql" {
		ns, _ := backend.SplitIdentifier(tableName)
		qIdx := e.QuoteName(indexName)
		if ns != "" {
			qIdx = e.QuoteName(ns) + "." + qIdx
		}
		return e.Execute(ctx, fmt.Sprintf("DROP INDEX IF EXISTS %s", qIdx))
	}
	return e.Execute(ctx, fmt.Sprintf("DROP INDEX %s", e.QuoteName(indexName)))
}

func (e *DjangoSchemaEditor) execAddConstraint(ctx context.Context, tableName string, meta *orm.ModelMeta, c backend.ConstraintSpec) error {
	if e.vendor() == "sqlite" {
		return e.sqliteRemakeTable(ctx, meta, sqliteRemakeOpts{})
	}
	cDef, err := e.constraintDefSQL(c)
	if err != nil {
		return err
	}
	return e.Execute(ctx, fmt.Sprintf("ALTER TABLE %s ADD %s", e.QuoteName(tableName), cDef))
}

func (e *DjangoSchemaEditor) execDropConstraint(ctx context.Context, tableName string, meta *orm.ModelMeta, constraintName string) error {
	if e.vendor() == "sqlite" {
		if err := e.Execute(ctx, fmt.Sprintf("DROP INDEX IF EXISTS %s", e.QuoteName(constraintName))); err != nil {
			return err
		}
		return nil
	}
	return e.Execute(ctx, fmt.Sprintf("ALTER TABLE %s DROP CONSTRAINT %s", e.QuoteName(tableName), e.QuoteName(constraintName)))
}

func (e *DjangoSchemaEditor) deleteComposedConstraint(ctx context.Context, meta *orm.ModelMeta, cols []string, isIndex, isUnique bool) error {
	intro := e.DB.Introspection()
	cons, err := intro.Constraints(ctx, meta.DBTable)
	if err != nil {
		return err
	}
	metaNames := e.metaConstraintNameSet(meta)
	if isIndex {
		metaNames = e.metaIndexNameSet(meta)
	}
	var matched []string
	for name, ci := range cons {
		if _, isMeta := metaNames[name]; isMeta {
			continue
		}
		if slices.Equal(ci.Columns, cols) {
			if isUnique && ci.Unique && !ci.PrimaryKey && !ci.Index {
				matched = append(matched, name)
			} else if isIndex && ci.Index && !ci.Unique {
				matched = append(matched, name)
			}
		}
	}
	if e.vendor() == "sqlite" && isUnique {
		return e.sqliteRemakeTable(ctx, meta, sqliteRemakeOpts{})
	}
	if len(matched) == 0 && e.vendor() == "sqlite" && isUnique {
		return e.sqliteRemakeTable(ctx, meta, sqliteRemakeOpts{})
	}
	for _, name := range matched {
		if isIndex || e.vendor() == "sqlite" {
			if err := e.execDropIndex(ctx, meta.DBTable, name); err != nil {
				return err
			}
		} else {
			if err := e.Execute(ctx, fmt.Sprintf("ALTER TABLE %s DROP CONSTRAINT %s", e.QuoteName(meta.DBTable), e.QuoteName(name))); err != nil {
				return err
			}
		}
	}
	return nil
}

func (e *DjangoSchemaEditor) createFKSQL(tableName, colName string, fk backend.ForeignKeySpec) string {
	name := fk.ConstraintName
	if name == "" {
		_, tbl := backend.SplitIdentifier(fk.ToTable)
		name = e.CreateIndexName(tableName, []string{colName}, "_fk_"+tbl+"_"+fk.ToColumn)
	}
	onDel := ""
	switch fk.OnDelete {
	case types.CASCADE:
		onDel = " ON DELETE CASCADE"
	case types.SET_NULL:
		onDel = " ON DELETE SET NULL"
	case types.SET_DEFAULT:
		onDel = " ON DELETE SET DEFAULT"
	case types.RESTRICT:
		onDel = " ON DELETE RESTRICT"
	}
	defClause := " DEFERRABLE INITIALLY DEFERRED"
	if fk.Deferrable == backend.DeferrableImmediate {
		defClause = " DEFERRABLE INITIALLY IMMEDIATE"
	}
	return fmt.Sprintf(
		"ALTER TABLE %s ADD CONSTRAINT %s FOREIGN KEY (%s) REFERENCES %s (%s)%s%s",
		e.QuoteName(tableName),
		e.QuoteName(name),
		e.QuoteName(colName),
		e.QuoteName(fk.ToTable),
		e.QuoteName(fk.ToColumn),
		onDel,
		defClause,
	)
}

func (e *DjangoSchemaEditor) fieldIndexesForCreate(ctx context.Context, meta *orm.ModelMeta, f orm.Field) []backend.IndexSpec {
	if !f.IsConcrete() {
		return nil
	}
	colSpec, err := e.resolveEffectiveColumnSpec(meta, f)
	if err != nil {
		return nil
	}
	var out []backend.IndexSpec
	isFK := isFKRelation(f)
	wantsIndex := f.IsDBIndex() || (isFK && (e.features() == nil || e.features().IndexesForeignKeys()))
	if wantsIndex && !f.IsPrimaryKey() && !f.IsUnique() {
		out = append(out, backend.IndexSpec{
			Name:    e.CreateIndexName(meta.DBTable, []string{colSpec.Name}, ""),
			Table:   meta.DBTable,
			Columns: []string{colSpec.Name},
		})
	}
	if e.vendor() == "postgresql" && (f.IsDBIndex() || f.IsUnique()) && !f.IsPrimaryKey() {
		if like := e.createLikeIndexSpec(ctx, meta.DBTable, colSpec); like != nil {
			out = append(out, *like)
		}
	}
	return out
}

func (e *DjangoSchemaEditor) createLikeIndexSpec(ctx context.Context, tableName string, col backend.ColumnSpec) *backend.IndexSpec {
	if !isPostgresLikeType(col) {
		return nil
	}
	if col.Collation != "" {
		if pgIntro, ok := e.DB.Introspection().(interface {
			IsCollationDeterministic(context.Context, string) (bool, bool, error)
		}); ok {
			det, found, err := pgIntro.IsCollationDeterministic(ctx, col.Collation)
			if err == nil && found && !det {
				return nil
			}
		}
	}
	colType, _, _, err := e.postgresColType(col)
	if err != nil {
		return nil
	}
	if strings.Contains(colType, "[") {
		return nil
	}
	opclass := ""
	if strings.HasPrefix(colType, "varchar") {
		opclass = "varchar_pattern_ops"
	} else if strings.HasPrefix(colType, "text") {
		opclass = "text_pattern_ops"
	}
	if opclass == "" {
		return nil
	}
	return &backend.IndexSpec{
		Name:      e.CreateIndexName(tableName, []string{col.Name}, "_like"),
		Table:     tableName,
		Columns:   []string{col.Name},
		OpClasses: []string{opclass},
	}
}

func isPostgresLikeType(col backend.ColumnSpec) bool {
	switch col.Type {
	case "CharField", "SlugField", "FileField", "ImageField", "FilePathField", "EmailField", "URLField", "TextField":
		return true
	}
	return strings.HasPrefix(col.DBType, "varchar") || strings.HasPrefix(col.DBType, "text")
}

func (e *DjangoSchemaEditor) effectiveDefault(field orm.Field) (any, bool) {
	if field == nil {
		return nil, false
	}
	if field.HasDefault() {
		def := field.GetDefault()
		if prep, err := field.GetDBPrepSave(def, e.Backend); err == nil {
			def = prep
		}
		return def, true
	}
	nowFn := e.nowFunc
	if nowFn == nil {
		nowFn = time.Now
	}
	switch tf := field.(type) {
	case *orm.DateField:
		if tf.AutoNow || tf.AutoNowAdd {
			n := nowFn().UTC()
			return types.Date{Year: n.Year(), Month: n.Month(), Day: n.Day()}, true
		}
	case *orm.DateTimeField:
		if tf.AutoNow || tf.AutoNowAdd {
			return nowFn().UTC(), true
		}
	case *orm.TimeField:
		if tf.AutoNow || tf.AutoNowAdd {
			return types.TimeFromTime(nowFn().UTC()), true
		}
	}
	if !field.IsNull() && isTextualInternalType(field.InternalType()) {
		return "", true
	}
	if !field.IsNull() && field.InternalType() == "BinaryField" {
		return []byte{}, true
	}
	return nil, false
}

func isAutoFieldType(t string) bool {
	return t == "AutoField" || t == "BigAutoField" || t == "SmallAutoField"
}

func postgresBaseDataType(f orm.Field, spec backend.ColumnSpec) string {
	if af, ok := f.(*orm.ArrayField); ok && af.BaseFieldElem != nil {
		elemSpec, _ := af.BaseFieldElem.ColumnSpec(nil, nil)
		return "array:" + postgresBaseDataType(af.BaseFieldElem, elemSpec)
	}
	if spec.DBType != "" {
		return spec.DBType
	}
	switch spec.Type {
	case "CharField", "SlugField", "FileField", "ImageField", "FilePathField", "EmailField", "URLField":
		return "varchar"
	case "AutoField", "IntegerField", "PositiveIntegerField", "OneToOneField", "ForeignKey":
		return "integer"
	case "BigAutoField", "BigIntegerField", "PositiveBigIntegerField":
		return "bigint"
	case "SmallAutoField", "SmallIntegerField", "PositiveSmallIntegerField":
		return "smallint"
	default:
		return spec.Type
	}
}

func isTextualInternalType(internalType string) bool {
	switch internalType {
	case "CharField", "TextField", "SlugField", "EmailField", "URLField", "FileField", "ImageField", "FilePathField":
		return true
	}
	return false
}

func isFKRelation(f orm.Field) bool {
	switch f.(type) {
	case *orm.ForeignKey, *orm.OneToOneField:
		return true
	}
	return false
}

func hasDBConstraint(f orm.Field) bool {
	switch rf := f.(type) {
	case *orm.ForeignKey:
		return rf.DBConstraint
	case *orm.OneToOneField:
		return rf.DBConstraint
	}
	return false
}

func (e *DjangoSchemaEditor) resolveColumns(meta *orm.ModelMeta, fieldNames []string) []string {
	cols := make([]string, 0, len(fieldNames))
	for _, fn := range fieldNames {
		if f, err := meta.GetField(fn); err == nil {
			cols = append(cols, f.Column())
		} else {
			cols = append(cols, fn)
		}
	}
	return cols
}

func (e *DjangoSchemaEditor) metaConstraintNameSet(meta *orm.ModelMeta) map[string]struct{} {
	out := make(map[string]struct{}, len(meta.Constraints))
	for _, c := range meta.Constraints {
		if c.Name != "" {
			out[c.Name] = struct{}{}
		}
	}
	return out
}

func (e *DjangoSchemaEditor) metaIndexNameSet(meta *orm.ModelMeta) map[string]struct{} {
	out := make(map[string]struct{}, len(meta.Indexes))
	for _, idx := range meta.Indexes {
		if idx.Name != "" {
			out[idx.Name] = struct{}{}
		}
	}
	return out
}

func (e *DjangoSchemaEditor) existingTableSet(ctx context.Context) map[string]struct{} {
	out := make(map[string]struct{})
	if e.DB == nil || e.DB.Introspection() == nil {
		return out
	}
	tbls, err := e.DB.Introspection().TableNames(ctx, false)
	if err != nil {
		return out
	}
	for _, t := range tbls {
		out[strings.ToLower(t)] = struct{}{}
	}
	return out
}

func (e *DjangoSchemaEditor) joinQuotedNames(names []string) string {
	out := make([]string, len(names))
	for i, n := range names {
		out[i] = e.QuoteName(n)
	}
	return strings.Join(out, ", ")
}

func (e *DjangoSchemaEditor) postgresColType(col backend.ColumnSpec) (string, string, bool, error) {
	if col.DBType != "" {
		return col.DBType, "", col.AutoIncrement, nil
	}
	qCol := e.QuoteName(col.Name)
	switch col.Type {
	case "AutoField":
		return "integer", "", true, nil
	case "BigAutoField":
		return "bigint", "", true, nil
	case "SmallAutoField":
		return "smallint", "", true, nil
	case "BinaryField":
		return "bytea", "", false, nil
	case "BooleanField":
		return "boolean", "", false, nil
	case "CharField", "SlugField", "FileField", "ImageField", "FilePathField", "EmailField", "URLField":
		if col.MaxLength > 0 {
			return fmt.Sprintf("varchar(%d)", col.MaxLength), "", false, nil
		}
		return "varchar", "", false, nil
	case "DateField":
		return "date", "", false, nil
	case "DateTimeField":
		return "timestamp with time zone", "", false, nil
	case "DecimalField":
		if col.MaxDigits > 0 {
			return fmt.Sprintf("numeric(%d, %d)", col.MaxDigits, col.DecimalPlaces), "", false, nil
		}
		return "numeric", "", false, nil
	case "DurationField":
		return "interval", "", false, nil
	case "FloatField":
		return "double precision", "", false, nil
	case "IntegerField", "OneToOneField", "ForeignKey":
		return "integer", "", false, nil
	case "BigIntegerField":
		return "bigint", "", false, nil
	case "SmallIntegerField":
		return "smallint", "", false, nil
	case "PositiveBigIntegerField":
		return "bigint", fmt.Sprintf("%s >= 0", qCol), false, nil
	case "PositiveIntegerField":
		return "integer", fmt.Sprintf("%s >= 0", qCol), false, nil
	case "PositiveSmallIntegerField":
		return "smallint", fmt.Sprintf("%s >= 0", qCol), false, nil
	case "IPAddressField", "GenericIPAddressField":
		return "inet", "", false, nil
	case "JSONField":
		return "jsonb", "", false, nil
	case "TextField":
		return "text", "", false, nil
	case "TimeField":
		return "time", "", false, nil
	case "UUIDField":
		return "uuid", "", false, nil
	default:
		if col.Type == "" {
			return "", "", false, dberr.NewFieldError(fmt.Sprintf("column %q missing Type and DBType", col.Name), nil)
		}
		return col.Type, "", false, nil
	}
}

func (e *DjangoSchemaEditor) postgresColumnDefSQL(col backend.ColumnSpec, includeDefault, allowPK bool) (string, error) {
	colType, typeCheck, isAuto, err := e.postgresColType(col)
	if err != nil {
		return "", err
	}
	parts := []string{colType}
	if col.Collation != "" {
		parts = append(parts, "COLLATE "+e.QuoteName(col.Collation))
	}
	if col.GeneratedSQL != "" {
		if !col.GeneratedPersisted {
			return "", dberr.NewNotSupportedError("PostgreSQL does not support virtual generated columns", nil)
		}
		parts = append(parts, fmt.Sprintf("GENERATED ALWAYS AS (%s) STORED", col.GeneratedSQL))
		if !col.Nullable {
			parts = append(parts, "NOT NULL")
		}
	} else {
		if includeDefault {
			if col.DBDefaultSQL != "" {
				parts = append(parts, "DEFAULT "+col.DBDefaultSQL)
			} else if col.HasDefault {
				q, err := e.QuoteValue(col.Default)
				if err != nil {
					return "", err
				}
				parts = append(parts, "DEFAULT "+q)
			}
		}
		if !col.Nullable {
			parts = append(parts, "NOT NULL")
		}
		if isAuto || col.AutoIncrement {
			parts = append(parts, "GENERATED BY DEFAULT AS IDENTITY")
		}
	}
	if allowPK && col.PrimaryKey {
		parts = append(parts, "PRIMARY KEY")
	} else if col.Unique {
		parts = append(parts, "UNIQUE")
	}
	if typeCheck != "" {
		parts = append(parts, fmt.Sprintf("CHECK (%s)", typeCheck))
	}
	if col.CheckSQL != "" {
		parts = append(parts, fmt.Sprintf("CHECK (%s)", col.CheckSQL))
	}
	if col.References != nil && col.References.CreateConstraint {
		fkSQL := e.inlineFKSQL(col.References, " DEFERRABLE INITIALLY DEFERRED")
		if col.References.ConstraintName != "" {
			fkSQL = fmt.Sprintf("CONSTRAINT %s %s", e.QuoteName(col.References.ConstraintName), fkSQL)
		}
		parts = append(parts, fkSQL)
	}
	return strings.Join(parts, " "), nil
}

func (e *DjangoSchemaEditor) sqliteColumnDefSQL(col backend.ColumnSpec, includeDefault, allowPK bool) (string, error) {
	colType, typeCheck, isAuto := sqliteColTypeAndCheck(col, e.QuoteName(col.Name))
	parts := []string{colType}
	if col.Collation != "" {
		parts = append(parts, "COLLATE "+col.Collation)
	}
	if col.GeneratedSQL != "" {
		storage := "VIRTUAL"
		if col.GeneratedPersisted {
			storage = "STORED"
		}
		parts = append(parts, fmt.Sprintf("GENERATED ALWAYS AS (%s) %s", col.GeneratedSQL, storage))
		if !col.Nullable {
			parts = append(parts, "NOT NULL")
		}
	} else {
		if includeDefault {
			if col.DBDefaultSQL != "" {
				parts = append(parts, "DEFAULT "+col.DBDefaultSQL)
			} else if col.HasDefault {
				q, err := e.QuoteValue(col.Default)
				if err != nil {
					return "", err
				}
				parts = append(parts, "DEFAULT "+q)
			}
		}
		if !col.Nullable {
			parts = append(parts, "NOT NULL")
		}
	}
	if allowPK && col.PrimaryKey {
		if isAuto || col.AutoIncrement {
			parts = append(parts, "PRIMARY KEY AUTOINCREMENT")
		} else {
			parts = append(parts, "PRIMARY KEY")
		}
	} else if col.Unique {
		parts = append(parts, "UNIQUE")
	}
	if typeCheck != "" {
		parts = append(parts, fmt.Sprintf("CHECK (%s)", typeCheck))
	}
	if col.CheckSQL != "" {
		parts = append(parts, fmt.Sprintf("CHECK (%s)", col.CheckSQL))
	}
	if col.References != nil && col.References.CreateConstraint {
		parts = append(parts, e.inlineFKSQL(col.References, " DEFERRABLE INITIALLY DEFERRED"))
	}
	return strings.Join(parts, " "), nil
}

func sqliteColTypeAndCheck(col backend.ColumnSpec, qCol string) (string, string, bool) {
	if col.DBType != "" {
		return col.DBType, "", col.AutoIncrement
	}
	switch col.Type {
	case "AutoField", "BigAutoField", "SmallAutoField":
		return "integer", "", true
	case "BinaryField":
		return "BLOB", "", false
	case "BooleanField":
		return "bool", "", false
	case "CharField", "SlugField", "FileField", "ImageField", "FilePathField", "EmailField", "URLField":
		if col.MaxLength > 0 {
			return fmt.Sprintf("varchar(%d)", col.MaxLength), "", false
		}
		return "varchar", "", false
	case "DateField":
		return "date", "", false
	case "DateTimeField":
		return "datetime", "", false
	case "DecimalField":
		return "decimal", "", false
	case "DurationField":
		return "bigint", "", false
	case "FloatField":
		return "real", "", false
	case "IntegerField", "BigIntegerField", "SmallIntegerField", "OneToOneField", "ForeignKey":
		return "integer", "", false
	case "PositiveBigIntegerField", "PositiveIntegerField", "PositiveSmallIntegerField":
		return "integer", fmt.Sprintf("%s >= 0", qCol), false
	case "IPAddressField", "GenericIPAddressField":
		return "char(39)", "", false
	case "JSONField", "TextField":
		return "text", "", false
	case "TimeField":
		return "time", "", false
	case "UUIDField":
		return "char(32)", "", false
	default:
		return col.Type, "", false
	}
}

func (e *DjangoSchemaEditor) inlineFKSQL(fk *backend.ForeignKeySpec, defaultDefer string) string {
	sqlStr := fmt.Sprintf("REFERENCES %s (%s)", e.QuoteName(fk.ToTable), e.QuoteName(fk.ToColumn))
	switch fk.OnDelete {
	case types.CASCADE:
		sqlStr += " ON DELETE CASCADE"
	case types.SET_NULL:
		sqlStr += " ON DELETE SET NULL"
	case types.SET_DEFAULT:
		sqlStr += " ON DELETE SET DEFAULT"
	case types.RESTRICT:
		sqlStr += " ON DELETE RESTRICT"
	}
	switch fk.Deferrable {
	case backend.DeferrableDeferred:
		sqlStr += " DEFERRABLE INITIALLY DEFERRED"
	case backend.DeferrableImmediate:
		sqlStr += " DEFERRABLE INITIALLY IMMEDIATE"
	default:
		sqlStr += defaultDefer
	}
	return sqlStr
}

func (e *DjangoSchemaEditor) constraintDefSQL(c backend.ConstraintSpec) (string, error) {
	var body string
	switch c.Type {
	case backend.ConstraintPrimaryKey:
		body = fmt.Sprintf("PRIMARY KEY (%s)", e.joinQuotedNames(c.Columns))
	case backend.ConstraintUnique:
		nulls := ""
		if c.NullsDistinct != nil {
			if *c.NullsDistinct {
				nulls = " NULLS DISTINCT"
			} else {
				nulls = " NULLS NOT DISTINCT"
			}
		}
		body = fmt.Sprintf("UNIQUE%s (%s)", nulls, e.joinQuotedNames(c.Columns))
		if len(c.Include) > 0 {
			body += fmt.Sprintf(" INCLUDE (%s)", e.joinQuotedNames(c.Include))
		}
		if c.Deferrable == backend.DeferrableDeferred {
			body += " DEFERRABLE INITIALLY DEFERRED"
		} else if c.Deferrable == backend.DeferrableImmediate {
			body += " DEFERRABLE INITIALLY IMMEDIATE"
		}
	case backend.ConstraintCheck:
		body = fmt.Sprintf("CHECK (%s)", c.CheckSQL)
	case backend.ConstraintForeignKey:
		if c.ForeignKey == nil {
			return "", dberr.NewFieldError("foreign key constraint missing ForeignKeySpec", nil)
		}
		body = fmt.Sprintf("FOREIGN KEY (%s) %s", e.joinQuotedNames(c.Columns), e.inlineFKSQL(c.ForeignKey, " DEFERRABLE INITIALLY DEFERRED"))
	default:
		return "", dberr.NewNotSupportedError(fmt.Sprintf("unsupported constraint type %q", c.Type), nil)
	}
	if c.Name != "" {
		cName := c.Name
		if e.Backend != nil && e.Backend.Operations() != nil {
			if maxLen := e.Backend.Operations().MaxNameLength(); maxLen > 0 {
				cName = e.Backend.Operations().TruncateName(cName, maxLen)
			}
		}
		return fmt.Sprintf("CONSTRAINT %s %s", e.QuoteName(cName), body), nil
	}
	return body, nil
}

func (e *DjangoSchemaEditor) postgresCreateIndexSQL(tableName string, idx backend.IndexSpec) string {
	var terms []string
	if len(idx.Expressions) > 0 {
		terms = append(terms, idx.Expressions...)
	} else {
		for i, col := range idx.Columns {
			term := e.QuoteName(col)
			if i < len(idx.OpClasses) && idx.OpClasses[i] != "" {
				term += " " + idx.OpClasses[i]
			}
			if i < len(idx.Orders) && strings.EqualFold(idx.Orders[i], "DESC") {
				term += " DESC"
			}
			terms = append(terms, term)
		}
	}
	kw := "CREATE INDEX"
	if idx.Unique {
		kw = "CREATE UNIQUE INDEX"
	}
	usingClause := ""
	if idx.Type != "" {
		usingClause = " USING " + idx.Type
	}
	idxName := idx.Name
	if e.Backend != nil && e.Backend.Operations() != nil {
		if maxLen := e.Backend.Operations().MaxNameLength(); maxLen > 0 {
			idxName = e.Backend.Operations().TruncateName(idxName, maxLen)
		}
	}
	q := fmt.Sprintf("%s %s ON %s%s (%s)", kw, e.QuoteName(idxName), e.QuoteName(tableName), usingClause, strings.Join(terms, ", "))
	if idx.Unique && idx.NullsDistinct != nil {
		if *idx.NullsDistinct {
			q += " NULLS DISTINCT"
		} else {
			q += " NULLS NOT DISTINCT"
		}
	}
	if len(idx.Include) > 0 {
		q += fmt.Sprintf(" INCLUDE (%s)", e.joinQuotedNames(idx.Include))
	}
	if idx.Tablespace != "" {
		q += " TABLESPACE " + e.QuoteName(idx.Tablespace)
	}
	if idx.Where != "" {
		q += " WHERE " + idx.Where
	}
	return q
}

func (e *DjangoSchemaEditor) sqliteCreateIndexSQL(tableName string, idx backend.IndexSpec) string {
	var terms []string
	if len(idx.Expressions) > 0 {
		terms = append(terms, idx.Expressions...)
	} else {
		for i, col := range idx.Columns {
			term := e.QuoteName(col)
			if i < len(idx.Orders) && strings.EqualFold(idx.Orders[i], "DESC") {
				term += " DESC"
			}
			terms = append(terms, term)
		}
	}
	kw := "CREATE INDEX"
	if idx.Unique {
		kw = "CREATE UNIQUE INDEX"
	}
	q := fmt.Sprintf("%s %s ON %s (%s)", kw, e.QuoteName(idx.Name), e.QuoteName(tableName), strings.Join(terms, ", "))
	if idx.Where != "" {
		q += " WHERE " + idx.Where
	}
	return q
}

func cloneFieldWithoutPK(f orm.Field) orm.Field {
	cp := f.Clone()
	if bf, ok := cp.(interface{ SetPrimaryKey(bool) }); ok {
		bf.SetPrimaryKey(false)
	}
	return cp
}

func stripIdentQuotes(s string) string {
	return strings.Trim(s, `"`)
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func (e *DjangoSchemaEditor) resolveEffectiveColumnSpec(meta *orm.ModelMeta, f orm.Field) (backend.ColumnSpec, error) {
	spec, err := f.ColumnSpec(e.Registry, e.Backend)
	if err != nil {
		return spec, err
	}
	if spec.Collation == "" {
		switch rf := f.(type) {
		case *orm.ForeignKey:
			if tf := resolveTargetFieldFromRel(e.Registry, meta, rf.TargetMeta, rf.TargetModel, rf.ToField); tf != nil {
				if tfSpec, tErr := tf.ColumnSpec(e.Registry, e.Backend); tErr == nil {
					if tfSpec.Collation != "" {
						spec.Collation = tfSpec.Collation
					}
					if isPostgresLikeType(tfSpec) {
						spec.Type = tfSpec.Type
					}
				}
			}
		case *orm.OneToOneField:
			if tf := resolveTargetFieldFromRel(e.Registry, meta, rf.TargetMeta, rf.TargetModel, rf.ToField); tf != nil {
				if tfSpec, tErr := tf.ColumnSpec(e.Registry, e.Backend); tErr == nil {
					if tfSpec.Collation != "" {
						spec.Collation = tfSpec.Collation
					}
					if isPostgresLikeType(tfSpec) {
						spec.Type = tfSpec.Type
					}
				}
			}
		case *orm.ArrayField:
			if c := arrayBaseCollation(rf.BaseFieldElem); c != "" {
				spec.Collation = c
			}
		}
	}
	if gf, ok := f.(*orm.GeneratedField); ok && gf.RawSQL == "" && gf.Expression != nil && meta != nil {
		if compiled, cErr := e.compileGeneratedExpr(meta, gf.Expression); cErr == nil && compiled != "" {
			spec.GeneratedSQL = compiled
		}
	}
	return spec, nil
}

func resolveTargetFieldFromRel(reg *orm.Registry, srcMeta *orm.ModelMeta, targetMeta *orm.ModelMeta, targetModel, toField string) orm.Field {
	tm := targetMeta
	if tm == nil && reg != nil && targetModel != "" {
		app := ""
		if srcMeta != nil {
			app = srcMeta.AppLabel
		}
		if resolved, err := orm.ResolveModelLabel(reg, app, targetModel); err == nil {
			tm = resolved
		}
	}
	if tm == nil {
		return nil
	}
	if toField != "" {
		if f, err := tm.GetField(toField); err == nil {
			return f
		}
	}
	return tm.PK
}

func arrayBaseCollation(f orm.Field) string {
	for f != nil {
		if spec, err := f.ColumnSpec(nil, nil); err == nil && spec.Collation != "" {
			return spec.Collation
		}
		af, ok := f.(*orm.ArrayField)
		if !ok {
			break
		}
		f = af.BaseFieldElem
	}
	return ""
}

func (e *DjangoSchemaEditor) compileGeneratedExpr(meta *orm.ModelMeta, expr orm.Expression) (string, error) {
	q := orm.NewQuery(meta)
	q.AliasCols = false
	res, err := expr.ResolveExpression(q, false, nil, false, false)
	if err != nil {
		return "", err
	}
	compiler := orm.NewSQLCompiler(q, e.Backend)
	sqlStr, params, err := compiler.Compile(res)
	if err != nil {
		return "", err
	}
	if len(params) == 0 {
		return sqlStr, nil
	}
	var sb strings.Builder
	paramIdx := 0
	for i := 0; i < len(sqlStr); i++ {
		if e.Backend != nil && e.Backend.Operations() != nil {
			ph := e.Backend.Operations().Placeholder(paramIdx + 1)
			if ph != "" && strings.HasPrefix(sqlStr[i:], ph) && paramIdx < len(params) {
				qVal, qErr := e.QuoteValue(params[paramIdx])
				if qErr != nil {
					return "", qErr
				}
				sb.WriteString(qVal)
				paramIdx++
				i += len(ph) - 1
				continue
			}
		}
		sb.WriteByte(sqlStr[i])
	}
	return sb.String(), nil
}
