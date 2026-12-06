package mysql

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
var _ backend.SchemaEditor = (*MySQLSchemaEditor)(nil)

// MySQLSchemaEditor implements backend.SchemaEditor for MySQL 8.0+ (InnoDB),
// matching Django 5.2's django.db.backends.mysql.schema.DatabaseSchemaEditor.
type MySQLSchemaEditor struct {
	exec backend.Executor
	ops  MySQLOperations
}

// NewSchemaEditor returns a MySQLSchemaEditor bound to exec.
func NewSchemaEditor(exec backend.Executor) *MySQLSchemaEditor {
	return &MySQLSchemaEditor{exec: exec}
}

func (s *MySQLSchemaEditor) execSQL(ctx context.Context, query string, args ...any) error {
	if _, err := s.exec.ExecContext(ctx, query, args...); err != nil {
		return translateMySQLError(err)
	}
	return nil
}

var mysqlStringEscaper = strings.NewReplacer(
	`\`, `\\`,
	`'`, `''`,
	"\x00", `\0`,
	"\n", `\n`,
	"\r", `\r`,
	"\x1a", `\Z`,
)

// QuoteValue formats a Go literal as a MySQL SQL literal.
func (s *MySQLSchemaEditor) QuoteValue(val any) (string, error) {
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
		return "'" + mysqlStringEscaper.Replace(v) + "'", nil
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

func (s *MySQLSchemaEditor) columnTypeAndCheck(col backend.ColumnSpec) (sqlType string, autoCheck string, isAuto bool, err error) {
	if col.DBType != "" {
		return col.DBType, "", col.AutoIncrement, nil
	}
	qCol := s.ops.QuoteName(col.Name)
	switch col.Type {
	case "AutoField":
		return "integer AUTO_INCREMENT", "", true, nil
	case "BigAutoField":
		return "bigint AUTO_INCREMENT", "", true, nil
	case "SmallAutoField":
		return "smallint AUTO_INCREMENT", "", true, nil
	case "BinaryField":
		return "longblob", "", false, nil
	case "BooleanField":
		return "bool", "", false, nil
	case "CharField", "SlugField", "FileField", "FilePathField", "EmailField", "URLField":
		if col.MaxLength > 0 {
			return fmt.Sprintf("varchar(%d)", col.MaxLength), "", false, nil
		}
		return "varchar(255)", "", false, nil
	case "DateField":
		return "date", "", false, nil
	case "DateTimeField":
		return "datetime(6)", "", false, nil
	case "DecimalField":
		if col.MaxDigits > 0 {
			return fmt.Sprintf("numeric(%d, %d)", col.MaxDigits, col.DecimalPlaces), "", false, nil
		}
		return "numeric(10, 0)", "", false, nil
	case "DurationField":
		return "bigint", "", false, nil
	case "FloatField":
		return "double precision", "", false, nil
	case "IntegerField", "OneToOneField", "ForeignKey":
		return "integer", "", false, nil
	case "BigIntegerField":
		return "bigint", "", false, nil
	case "SmallIntegerField":
		return "smallint", "", false, nil
	case "PositiveBigIntegerField":
		return "bigint UNSIGNED", fmt.Sprintf("%s >= 0", qCol), false, nil
	case "PositiveIntegerField":
		return "integer UNSIGNED", fmt.Sprintf("%s >= 0", qCol), false, nil
	case "PositiveSmallIntegerField":
		return "smallint UNSIGNED", fmt.Sprintf("%s >= 0", qCol), false, nil
	case "IPAddressField":
		return "char(15)", "", false, nil
	case "GenericIPAddressField":
		return "char(39)", "", false, nil
	case "JSONField":
		return "json", "", false, nil
	case "TextField":
		return "longtext", "", false, nil
	case "TimeField":
		return "time(6)", "", false, nil
	case "UUIDField":
		return "char(32)", "", false, nil
	default:
		if col.Type == "" {
			return "", "", false, dberr.NewFieldError(fmt.Sprintf("column %q missing Type and DBType", col.Name), nil)
		}
		return col.Type, "", false, nil
	}
}

func isLimitedDataType(colType string) bool {
	switch strings.ToLower(strings.TrimSpace(colType)) {
	case "tinyblob", "blob", "mediumblob", "longblob",
		"tinytext", "text", "mediumtext", "longtext", "json":
		return true
	default:
		return false
	}
}

func isEmptyTextOrBlobDefault(val any) bool {
	switch v := val.(type) {
	case string:
		return v == ""
	case []byte:
		return len(v) == 0
	default:
		return false
	}
}

func (s *MySQLSchemaEditor) columnDefinitionSQL(col backend.ColumnSpec, includeDefault, allowPrimaryKey, allowUnique bool) (string, error) {
	colType, typeCheck, isAuto, err := s.columnTypeAndCheck(col)
	if err != nil {
		return "", err
	}

	parts := []string{colType}
	if !isAuto && col.AutoIncrement && !strings.Contains(strings.ToUpper(colType), "AUTO_INCREMENT") {
		parts = append(parts, "AUTO_INCREMENT")
	}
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
		} else {
			parts = append(parts, "NULL")
		}
	} else {
		if !col.Nullable {
			parts = append(parts, "NOT NULL")
		} else {
			parts = append(parts, "NULL")
		}
		if includeDefault {
			if col.DBDefaultSQL != "" {
				defExpr := strings.TrimSpace(col.DBDefaultSQL)
				if isLimitedDataType(colType) && !strings.HasPrefix(defExpr, "(") {
					defExpr = "(" + defExpr + ")"
				}
				parts = append(parts, "DEFAULT "+defExpr)
			} else if col.HasDefault {
				if !isLimitedDataType(colType) || !isEmptyTextOrBlobDefault(col.Default) {
					quoted, err := s.QuoteValue(col.Default)
					if err != nil {
						return "", err
					}
					if isLimitedDataType(colType) {
						quoted = "(" + quoted + ")"
					}
					parts = append(parts, "DEFAULT "+quoted)
				}
			}
		}
	}

	if allowPrimaryKey && col.PrimaryKey {
		parts = append(parts, "PRIMARY KEY")
	} else if allowUnique && col.Unique {
		parts = append(parts, "UNIQUE")
	}

	if col.Comment != "" {
		quotedComment, err := s.QuoteValue(col.Comment)
		if err != nil {
			return "", err
		}
		parts = append(parts, "COMMENT "+quotedComment)
	}

	if typeCheck != "" {
		parts = append(parts, fmt.Sprintf("CHECK (%s)", typeCheck))
	}
	if col.CheckSQL != "" {
		parts = append(parts, fmt.Sprintf("CHECK (%s)", col.CheckSQL))
	}

	return strings.Join(parts, " "), nil
}

func onDeleteClause(od types.OnDelete) string {
	switch od {
	case types.CASCADE:
		return "ON DELETE CASCADE"
	case types.SET_NULL:
		return "ON DELETE SET NULL"
	case types.RESTRICT:
		return "ON DELETE RESTRICT"
	default:
		return ""
	}
}

func (s *MySQLSchemaEditor) fkName(tableName, colName string, fk *backend.ForeignKeySpec) string {
	if fk.ConstraintName != "" {
		return fk.ConstraintName
	}
	base := fmt.Sprintf("%s_%s_%s_%s_fk", tableName, colName, fk.ToTable, fk.ToColumn)
	return s.ops.TruncateName(base, s.ops.MaxNameLength())
}

func (s *MySQLSchemaEditor) fkReferenceSQL(fk *backend.ForeignKeySpec) string {
	sqlStr := fmt.Sprintf("REFERENCES %s (%s)", s.ops.QuoteName(fk.ToTable), s.ops.QuoteName(fk.ToColumn))
	if clause := onDeleteClause(fk.OnDelete); clause != "" {
		sqlStr += " " + clause
	}
	return sqlStr
}

func (s *MySQLSchemaEditor) constraintDefinitionSQL(c backend.ConstraintSpec) (string, error) {
	if c.Deferrable != backend.DeferrableNone {
		return "", dberr.NewNotSupportedError("MySQL does not support DEFERRABLE constraints", nil)
	}
	if c.NullsDistinct != nil {
		return "", dberr.NewNotSupportedError("MySQL does not support NULLS [NOT] DISTINCT unique constraints", nil)
	}
	if len(c.Include) > 0 {
		return "", dberr.NewNotSupportedError("MySQL does not support INCLUDE columns on constraints", nil)
	}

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
		body = fmt.Sprintf("FOREIGN KEY (%s) %s", s.joinQuotedNames(c.Columns), s.fkReferenceSQL(c.ForeignKey))
	default:
		return "", dberr.NewNotSupportedError(fmt.Sprintf("unsupported MySQL constraint type %q", c.Type), nil)
	}
	if c.Name != "" {
		return fmt.Sprintf("CONSTRAINT %s %s", s.ops.QuoteName(c.Name), body), nil
	}
	return body, nil
}

func (s *MySQLSchemaEditor) joinQuotedNames(names []string) string {
	quoted := make([]string, len(names))
	for i, n := range names {
		quoted[i] = s.ops.QuoteName(n)
	}
	return strings.Join(quoted, ", ")
}

// CreateTable creates a MySQL InnoDB table with its columns, constraints, and indexes.
func (s *MySQLSchemaEditor) CreateTable(ctx context.Context, table backend.TableSpec) error {
	hasCompositePK := len(table.PrimaryKey) > 1
	defs := make([]string, 0, len(table.Columns)+len(table.Constraints)+1)
	fkDefs := make([]string, 0)

	for _, col := range table.Columns {
		def, err := s.columnDefinitionSQL(col, true, !hasCompositePK, true)
		if err != nil {
			return err
		}
		defs = append(defs, fmt.Sprintf("%s %s", s.ops.QuoteName(col.Name), def))

		if col.References != nil && col.References.CreateConstraint {
			fkName := s.fkName(table.Name, col.Name, col.References)
			fkDefs = append(fkDefs, fmt.Sprintf(
				"CONSTRAINT %s FOREIGN KEY (%s) %s",
				s.ops.QuoteName(fkName),
				s.ops.QuoteName(col.Name),
				s.fkReferenceSQL(col.References),
			))
		}
	}

	if hasCompositePK {
		defs = append(defs, fmt.Sprintf("PRIMARY KEY (%s)", s.joinQuotedNames(table.PrimaryKey)))
	}

	defs = append(defs, fkDefs...)

	for _, c := range table.Constraints {
		cDef, err := s.constraintDefinitionSQL(c)
		if err != nil {
			return err
		}
		defs = append(defs, cDef)
	}

	createKw := "CREATE TABLE"
	if table.Temporary {
		createKw = "CREATE TEMPORARY TABLE"
	}
	query := fmt.Sprintf("%s %s (%s) ENGINE=InnoDB", createKw, s.ops.QuoteName(table.Name), strings.Join(defs, ", "))
	if table.Comment != "" {
		quotedComment, err := s.QuoteValue(table.Comment)
		if err != nil {
			return err
		}
		query += " COMMENT = " + quotedComment
	}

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

// DropTable drops tableName. MySQL ignores CASCADE (which is undocumented).
func (s *MySQLSchemaEditor) DropTable(ctx context.Context, tableName string, _ bool) error {
	return s.execSQL(ctx, fmt.Sprintf("DROP TABLE %s", s.ops.QuoteName(tableName)))
}

// RenameTable renames oldName to newName using MySQL's RENAME TABLE syntax.
func (s *MySQLSchemaEditor) RenameTable(ctx context.Context, oldName, newName string) error {
	if oldName == newName {
		return nil
	}
	return s.execSQL(ctx, fmt.Sprintf("RENAME TABLE %s TO %s", s.ops.QuoteName(oldName), s.ops.QuoteName(newName)))
}

// AddColumn adds col to tableName (with optional foreign key constraint).
func (s *MySQLSchemaEditor) AddColumn(ctx context.Context, tableName string, col backend.ColumnSpec) error {
	def, err := s.columnDefinitionSQL(col, true, col.PrimaryKey, true)
	if err != nil {
		return err
	}
	query := fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s %s", s.ops.QuoteName(tableName), s.ops.QuoteName(col.Name), def)
	if col.References != nil && col.References.CreateConstraint {
		fkName := s.fkName(tableName, col.Name, col.References)
		query += fmt.Sprintf(
			", ADD CONSTRAINT %s FOREIGN KEY (%s) %s",
			s.ops.QuoteName(fkName),
			s.ops.QuoteName(col.Name),
			s.fkReferenceSQL(col.References),
		)
	}
	return s.execSQL(ctx, query)
}

// DropColumn removes colName from tableName.
func (s *MySQLSchemaEditor) DropColumn(ctx context.Context, tableName, colName string) error {
	return s.execSQL(ctx, fmt.Sprintf("ALTER TABLE %s DROP COLUMN %s", s.ops.QuoteName(tableName), s.ops.QuoteName(colName)))
}

// AlterColumn alters oldCol to newCol using RENAME COLUMN, CHANGE, or MODIFY.
func (s *MySQLSchemaEditor) AlterColumn(ctx context.Context, tableName string, oldCol, newCol backend.ColumnSpec) error {
	qTable := s.ops.QuoteName(tableName)
	allowPK := !oldCol.PrimaryKey && newCol.PrimaryKey
	allowUnique := !oldCol.Unique && newCol.Unique

	if oldCol.Name != newCol.Name {
		oldCheck := oldCol
		oldCheck.Name = newCol.Name
		oldDef, err1 := s.columnDefinitionSQL(oldCheck, true, true, true)
		newDefCheck, err2 := s.columnDefinitionSQL(newCol, true, true, true)
		if err1 == nil && err2 == nil && oldDef == newDefCheck {
			return s.execSQL(ctx, fmt.Sprintf(
				"ALTER TABLE %s RENAME COLUMN %s TO %s",
				qTable,
				s.ops.QuoteName(oldCol.Name),
				s.ops.QuoteName(newCol.Name),
			))
		}
		newDef, err := s.columnDefinitionSQL(newCol, true, allowPK, allowUnique)
		if err != nil {
			return err
		}
		return s.execSQL(ctx, fmt.Sprintf(
			"ALTER TABLE %s CHANGE %s %s %s",
			qTable,
			s.ops.QuoteName(oldCol.Name),
			s.ops.QuoteName(newCol.Name),
			newDef,
		))
	}

	newDef, err := s.columnDefinitionSQL(newCol, true, allowPK, allowUnique)
	if err != nil {
		return err
	}
	return s.execSQL(ctx, fmt.Sprintf(
		"ALTER TABLE %s MODIFY %s %s",
		qTable,
		s.ops.QuoteName(newCol.Name),
		newDef,
	))
}

// CreateIndex creates an index on tableName.
func (s *MySQLSchemaEditor) CreateIndex(ctx context.Context, tableName string, idx backend.IndexSpec) error {
	if idx.Where != "" {
		return dberr.NewNotSupportedError("MySQL does not support partial indexes", nil)
	}
	if len(idx.Include) > 0 {
		return dberr.NewNotSupportedError("MySQL does not support INCLUDE columns on indexes", nil)
	}

	var terms []string
	if len(idx.Expressions) > 0 {
		for _, expr := range idx.Expressions {
			trimmed := strings.TrimSpace(expr)
			if !strings.HasPrefix(trimmed, "(") || !strings.HasSuffix(trimmed, ")") {
				trimmed = "(" + trimmed + ")"
			}
			terms = append(terms, trimmed)
		}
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
	if idx.Type != "" && !strings.EqualFold(idx.Type, "btree") {
		query += " USING " + strings.ToUpper(idx.Type)
	}
	return s.execSQL(ctx, query)
}

// DropIndex drops indexName from tableName.
func (s *MySQLSchemaEditor) DropIndex(ctx context.Context, tableName, indexName string) error {
	return s.execSQL(ctx, fmt.Sprintf("DROP INDEX %s ON %s", s.ops.QuoteName(indexName), s.ops.QuoteName(tableName)))
}

// AddConstraint adds constraint c to tableName.
func (s *MySQLSchemaEditor) AddConstraint(ctx context.Context, tableName string, c backend.ConstraintSpec) error {
	cDef, err := s.constraintDefinitionSQL(c)
	if err != nil {
		return err
	}
	return s.execSQL(ctx, fmt.Sprintf("ALTER TABLE %s ADD %s", s.ops.QuoteName(tableName), cDef))
}

// DropConstraint drops constraintName from tableName after resolving its type
// from information_schema.table_constraints.
func (s *MySQLSchemaEditor) DropConstraint(ctx context.Context, tableName, constraintName string) error {
	qTable := s.ops.QuoteName(tableName)
	if strings.EqualFold(constraintName, "PRIMARY") {
		return s.execSQL(ctx, fmt.Sprintf("ALTER TABLE %s DROP PRIMARY KEY", qTable))
	}

	const q = `SELECT constraint_type FROM information_schema.table_constraints WHERE table_schema = DATABASE() AND table_name = ? AND constraint_name = ?`
	rows, err := s.exec.QueryContext(ctx, q, tableName, constraintName)
	if err != nil {
		return translateMySQLError(err)
	}
	defer rows.Close()

	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return translateMySQLError(err)
		}
		return dberr.NewDatabaseError(fmt.Sprintf("constraint %q on table %q does not exist", constraintName, tableName), nil)
	}

	var constraintType string
	if err := rows.Scan(&constraintType); err != nil {
		return translateMySQLError(err)
	}
	if err := rows.Err(); err != nil {
		return translateMySQLError(err)
	}
	_ = rows.Close()

	qName := s.ops.QuoteName(constraintName)
	switch strings.ToUpper(constraintType) {
	case "PRIMARY KEY":
		return s.execSQL(ctx, fmt.Sprintf("ALTER TABLE %s DROP PRIMARY KEY", qTable))
	case "UNIQUE":
		return s.execSQL(ctx, fmt.Sprintf("ALTER TABLE %s DROP INDEX %s", qTable, qName))
	case "FOREIGN KEY":
		return s.execSQL(ctx, fmt.Sprintf("ALTER TABLE %s DROP FOREIGN KEY %s", qTable, qName))
	case "CHECK":
		return s.execSQL(ctx, fmt.Sprintf("ALTER TABLE %s DROP CHECK %s", qTable, qName))
	default:
		return s.execSQL(ctx, fmt.Sprintf("ALTER TABLE %s DROP CONSTRAINT %s", qTable, qName))
	}
}
