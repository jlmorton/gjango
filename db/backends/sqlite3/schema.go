package sqlite3

import (
	"context"
	"database/sql/driver"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/go-django-orm/go-django-orm/db/backend"
	"github.com/go-django-orm/go-django-orm/db/dberr"
	"github.com/go-django-orm/go-django-orm/db/types"
)

// Compile-time interface satisfaction check.
var _ backend.SchemaEditor = (*SQLiteSchemaEditor)(nil)

// SQLiteSchemaEditor implements backend.SchemaEditor for SQLite3, matching Django 5.2
// including table rebuilds when ALTER TABLE cannot express a mutation directly.
type SQLiteSchemaEditor struct {
	exec backend.Executor
	ops  SQLiteOperations
}

// NewSchemaEditor returns a SQLiteSchemaEditor bound to exec.
func NewSchemaEditor(exec backend.Executor) *SQLiteSchemaEditor {
	return &SQLiteSchemaEditor{exec: exec}
}

func (s *SQLiteSchemaEditor) execSQL(ctx context.Context, query string, args ...any) error {
	if _, err := s.exec.ExecContext(ctx, query, args...); err != nil {
		return translateSQLiteError(err)
	}
	return nil
}

// QuoteValue formats a Go literal as a SQLite SQL literal.
func (s *SQLiteSchemaEditor) QuoteValue(val any) (string, error) {
	if val == nil {
		return "NULL", nil
	}
	switch v := val.(type) {
	case bool:
		if v {
			return "1", nil
		}
		return "0", nil
	case int:
		return strconv.Itoa(v), nil
	case int8:
		return strconv.FormatInt(int64(v), 10), nil
	case int16:
		return strconv.FormatInt(int64(v), 10), nil
	case int32:
		return strconv.FormatInt(int64(v), 10), nil
	case int64:
		return strconv.FormatInt(v, 10), nil
	case uint:
		return strconv.FormatUint(uint64(v), 10), nil
	case uint8:
		return strconv.FormatUint(uint64(v), 10), nil
	case uint16:
		return strconv.FormatUint(uint64(v), 10), nil
	case uint32:
		return strconv.FormatUint(uint64(v), 10), nil
	case uint64:
		return strconv.FormatUint(v, 10), nil
	case float32:
		return strconv.FormatFloat(float64(v), 'g', -1, 32), nil
	case float64:
		return strconv.FormatFloat(v, 'g', -1, 64), nil
	case types.Decimal:
		return v.String(), nil
	case string:
		return "'" + strings.ReplaceAll(v, "'", "''") + "'", nil
	case []byte:
		return "X'" + hex.EncodeToString(v) + "'", nil
	case types.Date:
		adapted, err := s.ops.AdaptDateValue(v)
		if err != nil {
			return "", err
		}
		return s.QuoteValue(adapted)
	case time.Time:
		adapted, err := s.ops.AdaptDatetimeValue(v)
		if err != nil {
			return "", err
		}
		return s.QuoteValue(adapted)
	case types.Time:
		adapted, err := s.ops.AdaptTimeValue(v)
		if err != nil {
			return "", err
		}
		return s.QuoteValue(adapted)
	case types.Duration:
		adapted, err := s.ops.AdaptDurationValue(v)
		if err != nil {
			return "", err
		}
		return s.QuoteValue(adapted)
	case types.UUID:
		adapted, err := s.ops.AdaptUUIDValue(v)
		if err != nil {
			return "", err
		}
		return s.QuoteValue(adapted)
	case driver.Valuer:
		dv, err := v.Value()
		if err != nil {
			return "", err
		}
		return s.QuoteValue(dv)
	default:
		return "", dberr.NewProgrammingError(fmt.Sprintf("cannot quote value of type %T", val), nil)
	}
}

func (s *SQLiteSchemaEditor) columnTypeAndCheck(col backend.ColumnSpec) (sqlType string, autoCheck string, isAuto bool, err error) {
	if col.DBType != "" {
		return col.DBType, "", col.AutoIncrement, nil
	}
	qCol := s.ops.QuoteName(col.Name)
	switch col.Type {
	case "AutoField", "BigAutoField", "SmallAutoField":
		return "integer", "", true, nil
	case "BinaryField":
		return "BLOB", "", false, nil
	case "BooleanField":
		return "bool", "", false, nil
	case "CharField", "SlugField", "FileField", "FilePathField", "EmailField", "URLField":
		if col.MaxLength > 0 {
			return fmt.Sprintf("varchar(%d)", col.MaxLength), "", false, nil
		}
		return "varchar", "", false, nil
	case "DateField":
		return "date", "", false, nil
	case "DateTimeField":
		return "datetime", "", false, nil
	case "DecimalField":
		return "decimal", "", false, nil
	case "DurationField":
		return "bigint", "", false, nil
	case "FloatField":
		return "real", "", false, nil
	case "IntegerField", "OneToOneField", "ForeignKey":
		return "integer", "", false, nil
	case "BigIntegerField":
		return "bigint", "", false, nil
	case "SmallIntegerField":
		return "smallint", "", false, nil
	case "PositiveBigIntegerField":
		return "bigint unsigned", fmt.Sprintf("%s >= 0", qCol), false, nil
	case "PositiveIntegerField":
		return "integer unsigned", fmt.Sprintf("%s >= 0", qCol), false, nil
	case "PositiveSmallIntegerField":
		return "smallint unsigned", fmt.Sprintf("%s >= 0", qCol), false, nil
	case "IPAddressField":
		return "char(15)", "", false, nil
	case "GenericIPAddressField":
		return "char(39)", "", false, nil
	case "JSONField":
		return "text", fmt.Sprintf("(JSON_VALID(%s) OR %s IS NULL)", qCol, qCol), false, nil
	case "TextField":
		return "text", "", false, nil
	case "TimeField":
		return "time", "", false, nil
	case "UUIDField":
		return "char(32)", "", false, nil
	default:
		if col.Type == "" {
			return "", "", false, dberr.NewFieldError(fmt.Sprintf("column %q missing Type and DBType", col.Name), nil)
		}
		return col.Type, "", false, nil
	}
}

func (s *SQLiteSchemaEditor) columnDefinitionSQL(col backend.ColumnSpec, includeDefault bool, allowPrimaryKey bool) (string, error) {
	colType, typeCheck, isAuto, err := s.columnTypeAndCheck(col)
	if err != nil {
		return "", err
	}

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
	} else {
		if includeDefault {
			if col.DBDefaultSQL != "" {
				parts = append(parts, "DEFAULT "+col.DBDefaultSQL)
			} else if col.HasDefault {
				quoted, err := s.QuoteValue(col.Default)
				if err != nil {
					return "", err
				}
				parts = append(parts, "DEFAULT "+quoted)
			}
		}
		if !col.Nullable {
			parts = append(parts, "NOT NULL")
		} else {
			parts = append(parts, "NULL")
		}
	}

	if allowPrimaryKey && col.PrimaryKey {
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
	if allowPrimaryKey && col.PrimaryKey && (isAuto || col.AutoIncrement) {
		parts = append(parts, "AUTOINCREMENT")
	}

	if col.References != nil && col.References.CreateConstraint {
		parts = append(parts, s.inlineFKSQL(col.References))
	}

	return strings.Join(parts, " "), nil
}

func (s *SQLiteSchemaEditor) inlineFKSQL(fk *backend.ForeignKeySpec) string {
	sqlStr := fmt.Sprintf("REFERENCES %s (%s)", s.ops.QuoteName(fk.ToTable), s.ops.QuoteName(fk.ToColumn))
	if clause := onDeleteClause(fk.OnDelete); clause != "" {
		sqlStr += " " + clause
	}
	switch fk.Deferrable {
	case backend.DeferrableImmediate:
		sqlStr += " DEFERRABLE INITIALLY IMMEDIATE"
	default:
		// Django defaults SQLite FKs to DEFERRABLE INITIALLY DEFERRED.
		sqlStr += " DEFERRABLE INITIALLY DEFERRED"
	}
	return sqlStr
}

func onDeleteClause(od types.OnDelete) string {
	switch od {
	case types.CASCADE:
		return "ON DELETE CASCADE"
	case types.SET_NULL:
		return "ON DELETE SET NULL"
	case types.SET_DEFAULT:
		return "ON DELETE SET DEFAULT"
	case types.RESTRICT:
		return "ON DELETE RESTRICT"
	default:
		return ""
	}
}

func (s *SQLiteSchemaEditor) constraintDefinitionSQL(c backend.ConstraintSpec) (string, error) {
	var body string
	switch c.Type {
	case backend.ConstraintPrimaryKey:
		body = fmt.Sprintf("PRIMARY KEY (%s)", s.joinQuotedNames(c.Columns))
	case backend.ConstraintUnique:
		body = fmt.Sprintf("UNIQUE (%s)", s.joinQuotedNames(c.Columns))
	case backend.ConstraintCheck:
		body = fmt.Sprintf("CHECK (%s)", c.CheckSQL)
	case backend.ConstraintForeignKey:
		if c.ForeignKey == nil {
			return "", dberr.NewFieldError("foreign key constraint missing ForeignKeySpec", nil)
		}
		body = fmt.Sprintf("FOREIGN KEY (%s) %s", s.joinQuotedNames(c.Columns), s.inlineFKSQL(c.ForeignKey))
	default:
		return "", dberr.NewNotSupportedError(fmt.Sprintf("unsupported SQLite constraint type %q", c.Type), nil)
	}
	if c.Name != "" {
		return fmt.Sprintf("CONSTRAINT %s %s", s.ops.QuoteName(c.Name), body), nil
	}
	return body, nil
}

func (s *SQLiteSchemaEditor) joinQuotedNames(names []string) string {
	quoted := make([]string, len(names))
	for i, n := range names {
		quoted[i] = s.ops.QuoteName(n)
	}
	return strings.Join(quoted, ", ")
}

// CreateTable creates a SQLite table with its columns, constraints, and indexes.
func (s *SQLiteSchemaEditor) CreateTable(ctx context.Context, table backend.TableSpec) error {
	hasCompositePK := len(table.PrimaryKey) > 1
	defs := make([]string, 0, len(table.Columns)+len(table.Constraints)+1)

	for _, col := range table.Columns {
		def, err := s.columnDefinitionSQL(col, true, !hasCompositePK)
		if err != nil {
			return err
		}
		defs = append(defs, fmt.Sprintf("%s %s", s.ops.QuoteName(col.Name), def))
	}

	if hasCompositePK {
		defs = append(defs, fmt.Sprintf("PRIMARY KEY (%s)", s.joinQuotedNames(table.PrimaryKey)))
	}

	for _, c := range table.Constraints {
		// Partial/expression unique constraints on SQLite are created via CREATE UNIQUE INDEX.
		if c.Type == backend.ConstraintUnique && len(c.Include) == 0 && c.Deferrable == backend.DeferrableNone {
			cDef, err := s.constraintDefinitionSQL(c)
			if err != nil {
				return err
			}
			defs = append(defs, cDef)
			continue
		}
		if c.Type != backend.ConstraintUnique {
			cDef, err := s.constraintDefinitionSQL(c)
			if err != nil {
				return err
			}
			defs = append(defs, cDef)
		}
	}

	createKw := "CREATE TABLE"
	if table.Temporary {
		createKw = "CREATE TEMPORARY TABLE"
	}
	query := fmt.Sprintf("%s %s (%s)", createKw, s.ops.QuoteName(table.Name), strings.Join(defs, ", "))
	if err := s.execSQL(ctx, query); err != nil {
		return err
	}

	for _, idx := range table.Indexes {
		tbl := idx.Table
		if tbl == "" {
			tbl = table.Name
		}
		if err := s.CreateIndex(ctx, tbl, idx); err != nil {
			return err
		}
	}
	return nil
}

// DropTable drops tableName. SQLite does not support CASCADE on DROP TABLE.
func (s *SQLiteSchemaEditor) DropTable(ctx context.Context, tableName string, _ bool) error {
	return s.execSQL(ctx, fmt.Sprintf("DROP TABLE %s", s.ops.QuoteName(tableName)))
}

// RenameTable renames oldName to newName.
func (s *SQLiteSchemaEditor) RenameTable(ctx context.Context, oldName, newName string) error {
	if oldName == newName {
		return nil
	}
	return s.execSQL(ctx, fmt.Sprintf("ALTER TABLE %s RENAME TO %s", s.ops.QuoteName(oldName), s.ops.QuoteName(newName)))
}

// AddColumn adds col to tableName, using ALTER TABLE ADD COLUMN when supported by SQLite
// or rebuilding the table when constraints/defaults require it.
func (s *SQLiteSchemaEditor) AddColumn(ctx context.Context, tableName string, col backend.ColumnSpec) error {
	canAlterDirectly := !col.PrimaryKey &&
		!col.Unique &&
		!col.GeneratedPersisted &&
		col.DBDefaultSQL == "" &&
		(col.Nullable || col.HasDefault) &&
		!(col.References != nil && col.References.CreateConstraint && !col.Nullable)

	if canAlterDirectly {
		def, err := s.columnDefinitionSQL(col, true, false)
		if err != nil {
			return err
		}
		return s.execSQL(ctx, fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s %s", s.ops.QuoteName(tableName), s.ops.QuoteName(col.Name), def))
	}

	return s.remakeTable(ctx, tableName, remakeOpts{addCol: &col})
}

// DropColumn removes colName from tableName, using ALTER TABLE DROP COLUMN when possible
// or rebuilding the table when constraints or indexes reference the column.
func (s *SQLiteSchemaEditor) DropColumn(ctx context.Context, tableName, colName string) error {
	intro := NewIntrospection(s.exec)
	constraints, err := intro.Constraints(ctx, tableName)
	if err != nil {
		return err
	}
	indexes, err := intro.Indexes(ctx, tableName)
	if err != nil {
		return err
	}

	canDropDirectly := true
	for _, ci := range constraints {
		for _, c := range ci.Columns {
			if strings.EqualFold(c, colName) {
				canDropDirectly = false
				break
			}
		}
		if !canDropDirectly {
			break
		}
	}
	if canDropDirectly {
		for _, idx := range indexes {
			for _, c := range idx.Columns {
				if strings.EqualFold(c, colName) {
					canDropDirectly = false
					break
				}
			}
			if !canDropDirectly {
				break
			}
		}
	}

	if canDropDirectly {
		return s.execSQL(ctx, fmt.Sprintf("ALTER TABLE %s DROP COLUMN %s", s.ops.QuoteName(tableName), s.ops.QuoteName(colName)))
	}
	return s.remakeTable(ctx, tableName, remakeOpts{dropCol: colName})
}

// AlterColumn updates oldCol to newCol, using RENAME COLUMN if only the name changed
// without constraint implications, or rebuilding the table otherwise.
func (s *SQLiteSchemaEditor) AlterColumn(ctx context.Context, tableName string, oldCol, newCol backend.ColumnSpec) error {
	if oldCol.Name != newCol.Name {
		oldCheck := oldCol
		oldCheck.Name = newCol.Name
		oldDef, err1 := s.columnDefinitionSQL(oldCheck, true, true)
		newDef, err2 := s.columnDefinitionSQL(newCol, true, true)
		hasFK := (oldCol.References != nil && oldCol.References.CreateConstraint) ||
			(newCol.References != nil && newCol.References.CreateConstraint)
		if err1 == nil && err2 == nil && oldDef == newDef && !hasFK {
			return s.execSQL(ctx, fmt.Sprintf(
				"ALTER TABLE %s RENAME COLUMN %s TO %s",
				s.ops.QuoteName(tableName),
				s.ops.QuoteName(oldCol.Name),
				s.ops.QuoteName(newCol.Name),
			))
		}
	}
	return s.remakeTable(ctx, tableName, remakeOpts{oldCol: &oldCol, newCol: &newCol})
}

// CreateIndexSQL returns the CREATE [UNIQUE] INDEX statement for tableName and idx.
func (s *SQLiteSchemaEditor) CreateIndexSQL(tableName string, idx backend.IndexSpec) string {
	var terms []string
	if len(idx.Expressions) > 0 {
		terms = append(terms, idx.Expressions...)
	} else {
		for i, col := range idx.Columns {
			term := s.ops.QuoteName(col)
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
	query := fmt.Sprintf("%s %s ON %s (%s)", kw, s.ops.QuoteName(idx.Name), s.ops.QuoteName(tableName), strings.Join(terms, ", "))
	if idx.Where != "" {
		query += " WHERE " + idx.Where
	}
	return query
}

// CreateIndex creates an index on tableName.
func (s *SQLiteSchemaEditor) CreateIndex(ctx context.Context, tableName string, idx backend.IndexSpec) error {
	return s.execSQL(ctx, s.CreateIndexSQL(tableName, idx))
}

// DropIndex drops indexName.
func (s *SQLiteSchemaEditor) DropIndex(ctx context.Context, _ string, indexName string) error {
	return s.execSQL(ctx, fmt.Sprintf("DROP INDEX %s", s.ops.QuoteName(indexName)))
}

// AddConstraint adds constraint c to tableName.
func (s *SQLiteSchemaEditor) AddConstraint(ctx context.Context, tableName string, c backend.ConstraintSpec) error {
	return s.remakeTable(ctx, tableName, remakeOpts{addConstraint: &c})
}

// DropConstraint drops constraintName from tableName (via DROP INDEX if it is a standalone
// unique index, or by rebuilding the table otherwise).
func (s *SQLiteSchemaEditor) DropConstraint(ctx context.Context, tableName, constraintName string) error {
	intro := NewIntrospection(s.exec)
	idxSQL, err := intro.fetchObjectSQL(ctx, "index", constraintName)
	if err != nil {
		return err
	}
	if idxSQL != "" {
		return s.DropIndex(ctx, tableName, constraintName)
	}
	return s.remakeTable(ctx, tableName, remakeOpts{dropConstraint: constraintName})
}

// --- Table rebuild support ---

type remakeOpts struct {
	addCol         *backend.ColumnSpec
	dropCol        string
	oldCol         *backend.ColumnSpec
	newCol         *backend.ColumnSpec
	addConstraint  *backend.ConstraintSpec
	dropConstraint string
}

func (s *SQLiteSchemaEditor) remakeTable(ctx context.Context, tableName string, opts remakeOpts) error {
	intro := NewIntrospection(s.exec)
	tableSQL, err := intro.fetchObjectSQL(ctx, "table", tableName)
	if err != nil {
		return err
	}
	if tableSQL == "" {
		return dberr.NewDatabaseError(fmt.Sprintf("table %q does not exist", tableName), nil)
	}

	// Save standalone indexes so they can be recreated after rebuild.
	savedIndexSQLs, err := s.fetchStandaloneIndexes(ctx, tableName)
	if err != nil {
		return err
	}

	parsed := parseCreateTableSQL(tableSQL)
	var newDefs []string
	var destCols []string
	var srcExprs []string

	// Track whether a new PK is being introduced so we can strip any previous PK.
	introducingPK := (opts.addCol != nil && opts.addCol.PrimaryKey) ||
		(opts.newCol != nil && opts.newCol.PrimaryKey)

	for _, col := range parsed.columns {
		if opts.dropCol != "" && strings.EqualFold(col.name, opts.dropCol) {
			continue
		}
		if opts.oldCol != nil && opts.newCol != nil && strings.EqualFold(col.name, opts.oldCol.Name) {
			def, err := s.columnDefinitionSQL(*opts.newCol, true, true)
			if err != nil {
				return err
			}
			newDefs = append(newDefs, fmt.Sprintf("%s %s", s.ops.QuoteName(opts.newCol.Name), def))
			if opts.newCol.GeneratedSQL == "" {
				destCols = append(destCols, s.ops.QuoteName(opts.newCol.Name))
				srcExpr, err := s.alterCopyExpr(*opts.oldCol, *opts.newCol)
				if err != nil {
					return err
				}
				srcExprs = append(srcExprs, srcExpr)
			}
			continue
		}

		rawDef := col.raw
		if introducingPK {
			rawDef = stripInlinePK(rawDef)
		}
		newDefs = append(newDefs, rawDef)
		// Skip generated columns during INSERT ... SELECT copy.
		if !isGeneratedColumnDef(col.raw) {
			destCols = append(destCols, s.ops.QuoteName(col.name))
			srcExprs = append(srcExprs, s.ops.QuoteName(col.name))
		}
	}

	if opts.addCol != nil {
		def, err := s.columnDefinitionSQL(*opts.addCol, true, true)
		if err != nil {
			return err
		}
		newDefs = append(newDefs, fmt.Sprintf("%s %s", s.ops.QuoteName(opts.addCol.Name), def))
		if opts.addCol.GeneratedSQL == "" {
			if opts.addCol.HasDefault {
				quoted, err := s.QuoteValue(opts.addCol.Default)
				if err != nil {
					return err
				}
				destCols = append(destCols, s.ops.QuoteName(opts.addCol.Name))
				srcExprs = append(srcExprs, quoted)
			} else if opts.addCol.DBDefaultSQL != "" {
				destCols = append(destCols, s.ops.QuoteName(opts.addCol.Name))
				srcExprs = append(srcExprs, opts.addCol.DBDefaultSQL)
			}
		}
	}

	for _, con := range parsed.constraints {
		if opts.dropConstraint != "" && strings.EqualFold(con.name, opts.dropConstraint) {
			continue
		}
		if opts.dropCol != "" && constraintReferencesColumn(con.raw, opts.dropCol) {
			continue
		}
		rawCon := con.raw
		if opts.oldCol != nil && opts.newCol != nil && opts.oldCol.Name != opts.newCol.Name {
			rawCon = renameIdentifierInSQL(rawCon, opts.oldCol.Name, opts.newCol.Name)
		}
		newDefs = append(newDefs, rawCon)
	}

	if opts.addConstraint != nil {
		cDef, err := s.constraintDefinitionSQL(*opts.addConstraint)
		if err != nil {
			return err
		}
		newDefs = append(newDefs, cDef)
	}

	// Best-effort disable FK checks outside transactions during rebuild, matching SQLite docs.
	fkWasEnabled := s.disableFKIfEnabled(ctx)
	if fkWasEnabled {
		defer s.enableFK(ctx)
	}

	tmpTable := "new__" + strings.Trim(tableName, `"`)
	createTmp := fmt.Sprintf("CREATE TABLE %s (%s)", s.ops.QuoteName(tmpTable), strings.Join(newDefs, ", "))
	if err := s.execSQL(ctx, createTmp); err != nil {
		return err
	}

	if len(destCols) > 0 {
		copySQL := fmt.Sprintf(
			"INSERT INTO %s (%s) SELECT %s FROM %s",
			s.ops.QuoteName(tmpTable),
			strings.Join(destCols, ", "),
			strings.Join(srcExprs, ", "),
			s.ops.QuoteName(tableName),
		)
		if err := s.execSQL(ctx, copySQL); err != nil {
			_ = s.DropTable(ctx, tmpTable, false)
			return err
		}
	}

	if err := s.DropTable(ctx, tableName, false); err != nil {
		return err
	}
	if err := s.RenameTable(ctx, tmpTable, tableName); err != nil {
		return err
	}

	for _, idx := range savedIndexSQLs {
		if opts.dropConstraint != "" && strings.EqualFold(idx.name, opts.dropConstraint) {
			continue
		}
		if opts.dropCol != "" && constraintReferencesColumn(idx.sqlText, opts.dropCol) {
			continue
		}
		sqlText := idx.sqlText
		if opts.oldCol != nil && opts.newCol != nil && opts.oldCol.Name != opts.newCol.Name {
			sqlText = renameIdentifierInSQL(sqlText, opts.oldCol.Name, opts.newCol.Name)
		}
		if err := s.execSQL(ctx, sqlText); err != nil {
			return err
		}
	}
	return nil
}

func (s *SQLiteSchemaEditor) alterCopyExpr(oldCol, newCol backend.ColumnSpec) (string, error) {
	qOld := s.ops.QuoteName(oldCol.Name)
	if oldCol.Nullable && !newCol.Nullable {
		if newCol.HasDefault {
			quoted, err := s.QuoteValue(newCol.Default)
			if err != nil {
				return "", err
			}
			return fmt.Sprintf("COALESCE(%s, %s)", qOld, quoted), nil
		}
		if newCol.DBDefaultSQL != "" {
			return fmt.Sprintf("COALESCE(%s, %s)", qOld, newCol.DBDefaultSQL), nil
		}
	}
	return qOld, nil
}

type savedIndexSQL struct {
	name    string
	sqlText string
}

func (s *SQLiteSchemaEditor) fetchStandaloneIndexes(ctx context.Context, tableName string) ([]savedIndexSQL, error) {
	rows, err := s.exec.QueryContext(
		ctx,
		"SELECT name, sql FROM sqlite_master WHERE type = 'index' AND tbl_name = ? AND sql IS NOT NULL",
		tableName,
	)
	if err != nil {
		return nil, translateSQLiteError(err)
	}
	defer rows.Close()

	var out []savedIndexSQL
	for rows.Next() {
		var item savedIndexSQL
		if err := rows.Scan(&item.name, &item.sqlText); err != nil {
			return nil, translateSQLiteError(err)
		}
		out = append(out, item)
	}
	return out, translateSQLiteError(rows.Err())
}

func (s *SQLiteSchemaEditor) disableFKIfEnabled(ctx context.Context) bool {
	var enabled int
	if err := s.exec.QueryRowContext(ctx, "PRAGMA foreign_keys").Scan(&enabled); err != nil || enabled == 0 {
		return false
	}
	if err := s.execSQL(ctx, "PRAGMA foreign_keys = OFF"); err != nil {
		return false
	}
	var after int
	if err := s.exec.QueryRowContext(ctx, "PRAGMA foreign_keys").Scan(&after); err != nil {
		return false
	}
	return after == 0
}

func (s *SQLiteSchemaEditor) enableFK(ctx context.Context) {
	_ = s.execSQL(ctx, "PRAGMA foreign_keys = ON")
}

func isGeneratedColumnDef(def string) bool {
	toks := tokenizeSQL(def)
	for i := 0; i+1 < len(toks); i++ {
		if toks[i].kind == tokWord && strings.EqualFold(toks[i].val, "GENERATED") &&
			toks[i+1].kind == tokWord && strings.EqualFold(toks[i+1].val, "ALWAYS") {
			return true
		}
	}
	return false
}

func stripInlinePK(def string) string {
	toks := tokenizeSQL(def)
	var out []string
	for i := 0; i < len(toks); i++ {
		if toks[i].kind == tokWord && strings.EqualFold(toks[i].val, "PRIMARY") &&
			i+1 < len(toks) && toks[i+1].kind == tokWord && strings.EqualFold(toks[i+1].val, "KEY") {
			i++
			continue
		}
		if toks[i].kind == tokWord && strings.EqualFold(toks[i].val, "AUTOINCREMENT") {
			continue
		}
		out = append(out, toks[i].raw)
	}
	return strings.Join(out, " ")
}

func isDDLKeyword(w string) bool {
	switch strings.ToUpper(w) {
	case "CREATE", "TABLE", "UNIQUE", "INDEX", "ON", "WHERE", "CHECK", "CONSTRAINT",
		"PRIMARY", "KEY", "FOREIGN", "REFERENCES", "DEFERRABLE", "INITIALLY", "DEFERRED",
		"IMMEDIATE", "NOT", "NULL", "DEFAULT", "COLLATE", "ASC", "DESC", "AND", "OR", "IS",
		"IN", "AUTOINCREMENT", "GENERATED", "ALWAYS", "AS", "STORED", "VIRTUAL", "DELETE",
		"CASCADE", "SET", "RESTRICT", "ACTION", "NO":
		return true
	default:
		return false
	}
}

func constraintReferencesColumn(sqlText, colName string) bool {
	toks := tokenizeSQL(sqlText)
	for _, t := range toks {
		if t.kind == tokIdent && strings.EqualFold(t.val, colName) {
			return true
		}
		if t.kind == tokWord && !isDDLKeyword(t.val) && strings.EqualFold(t.val, colName) {
			return true
		}
	}
	return false
}

func renameIdentifierInSQL(sqlText, oldName, newName string) string {
	toks := tokenizeSQL(sqlText)
	var out []string
	quotedNew := `"` + strings.ReplaceAll(newName, `"`, `""`) + `"`
	for _, t := range toks {
		if (t.kind == tokIdent || (t.kind == tokWord && !isDDLKeyword(t.val))) && strings.EqualFold(t.val, oldName) {
			out = append(out, quotedNew)
		} else {
			out = append(out, t.raw)
		}
	}
	return strings.Join(out, " ")
}
