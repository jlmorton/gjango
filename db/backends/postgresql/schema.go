package postgresql

import (
	"context"
	"database/sql/driver"
	"encoding/hex"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/db/types"
)

// Compile-time interface satisfaction check.
var _ backend.SchemaEditor = (*PostgresSchemaEditor)(nil)

// PostgresSchemaEditor implements backend.SchemaEditor for PostgreSQL, matching Django 5.2.
type PostgresSchemaEditor struct {
	exec backend.Executor
	ops  PostgresOperations
}

// NewSchemaEditor returns a PostgresSchemaEditor bound to exec.
func NewSchemaEditor(exec backend.Executor) *PostgresSchemaEditor {
	return &PostgresSchemaEditor{exec: exec}
}

func (s *PostgresSchemaEditor) execSQL(ctx context.Context, query string, args ...any) error {
	if _, err := s.exec.ExecContext(ctx, query, args...); err != nil {
		return translatePostgresError(err)
	}
	return nil
}

// QuoteValue formats a Go literal as a PostgreSQL SQL literal.
func (s *PostgresSchemaEditor) QuoteValue(val any) (string, error) {
	if val == nil {
		return "NULL", nil
	}
	switch v := val.(type) {
	case bool:
		if v {
			return "true", nil
		}
		return "false", nil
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
		return quoteFloat(float64(v), 32), nil
	case float64:
		return quoteFloat(v, 64), nil
	case types.Decimal:
		return v.String(), nil
	case string:
		if strings.IndexByte(v, 0) >= 0 {
			return "", dberr.NewDataError("PostgreSQL text fields cannot contain NUL (0x00) bytes", nil)
		}
		return "'" + strings.ReplaceAll(v, "'", "''") + "'", nil
	case []byte:
		return `'\x` + hex.EncodeToString(v) + `'`, nil
	case types.Date:
		adapted, err := s.ops.AdaptDateValue(v)
		if err != nil {
			return "", err
		}
		return s.QuoteValue(adapted)
	case time.Time:
		utc := v.UTC()
		us := utc.Nanosecond() / 1000
		if us == 0 {
			return fmt.Sprintf("'%s+00:00'", utc.Format("2006-01-02 15:04:05")), nil
		}
		return fmt.Sprintf("'%s.%06d+00:00'", utc.Format("2006-01-02 15:04:05"), us), nil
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
	case interface{ PGQuoteLiteral() string }:
		return v.PGQuoteLiteral(), nil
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

func quoteFloat(v float64, bitSize int) string {
	switch {
	case math.IsNaN(v):
		return "'NaN'::double precision"
	case math.IsInf(v, 1):
		return "'Infinity'::double precision"
	case math.IsInf(v, -1):
		return "'-Infinity'::double precision"
	default:
		return strconv.FormatFloat(v, 'g', -1, bitSize)
	}
}

func (s *PostgresSchemaEditor) columnTypeAndCheck(col backend.ColumnSpec) (sqlType string, autoCheck string, isAuto bool, err error) {
	if col.DBType != "" {
		return col.DBType, "", col.AutoIncrement, nil
	}
	qCol := s.ops.QuoteName(col.Name)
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

func (s *PostgresSchemaEditor) columnDefaultSQL(col backend.ColumnSpec) (string, error) {
	if col.DBDefaultSQL != "" {
		return col.DBDefaultSQL, nil
	}
	if col.HasDefault {
		return s.QuoteValue(col.Default)
	}
	return "", nil
}

func (s *PostgresSchemaEditor) columnDefinitionSQL(col backend.ColumnSpec, includeDefault bool, allowPrimaryKey bool) (string, error) {
	colType, typeCheck, isAuto, err := s.columnTypeAndCheck(col)
	if err != nil {
		return "", err
	}

	parts := []string{colType}
	if col.Collation != "" {
		parts = append(parts, "COLLATE "+s.ops.QuoteName(col.Collation))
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
			defSQL, err := s.columnDefaultSQL(col)
			if err != nil {
				return "", err
			}
			if defSQL != "" {
				parts = append(parts, "DEFAULT "+defSQL)
			}
		}
		if !col.Nullable {
			parts = append(parts, "NOT NULL")
		}
		if isAuto || col.AutoIncrement {
			parts = append(parts, "GENERATED BY DEFAULT AS IDENTITY")
		}
	}

	if allowPrimaryKey && col.PrimaryKey {
		parts = append(parts, "PRIMARY KEY")
		if col.Tablespace != "" {
			parts = append(parts, "USING INDEX TABLESPACE "+s.ops.QuoteName(col.Tablespace))
		}
	} else if col.Unique {
		parts = append(parts, "UNIQUE")
		if col.Tablespace != "" {
			parts = append(parts, "USING INDEX TABLESPACE "+s.ops.QuoteName(col.Tablespace))
		}
	}

	if typeCheck != "" {
		parts = append(parts, fmt.Sprintf("CHECK (%s)", typeCheck))
	}
	if col.CheckSQL != "" {
		parts = append(parts, fmt.Sprintf("CHECK (%s)", col.CheckSQL))
	}

	if col.References != nil && col.References.CreateConstraint {
		fkSQL := s.inlineFKSQL(col.References)
		if col.References.ConstraintName != "" {
			fkSQL = fmt.Sprintf("CONSTRAINT %s %s", s.ops.QuoteName(col.References.ConstraintName), fkSQL)
		}
		parts = append(parts, fkSQL)
	}

	return strings.Join(parts, " "), nil
}

func (s *PostgresSchemaEditor) inlineFKSQL(fk *backend.ForeignKeySpec) string {
	sqlStr := fmt.Sprintf("REFERENCES %s (%s)", s.ops.QuoteName(fk.ToTable), s.ops.QuoteName(fk.ToColumn))
	if clause := onDeleteClause(fk.OnDelete); clause != "" {
		sqlStr += " " + clause
	}
	return sqlStr + deferrableClause(fk.Deferrable, backend.DeferrableDeferred)
}

func deferrableClause(mode, fallback backend.DeferrableMode) string {
	effective := mode
	if effective == backend.DeferrableNone {
		effective = fallback
	}
	switch effective {
	case backend.DeferrableDeferred:
		return " DEFERRABLE INITIALLY DEFERRED"
	case backend.DeferrableImmediate:
		return " DEFERRABLE INITIALLY IMMEDIATE"
	default:
		return ""
	}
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

func (s *PostgresSchemaEditor) constraintDefinitionSQL(c backend.ConstraintSpec) (string, error) {
	var body string
	switch c.Type {
	case backend.ConstraintPrimaryKey:
		body = fmt.Sprintf("PRIMARY KEY (%s)", s.joinQuotedNames(c.Columns))
		if len(c.Include) > 0 {
			body += fmt.Sprintf(" INCLUDE (%s)", s.joinQuotedNames(c.Include))
		}
		body += deferrableClause(c.Deferrable, backend.DeferrableNone)
	case backend.ConstraintUnique:
		nullsClause := ""
		if c.NullsDistinct != nil {
			if *c.NullsDistinct {
				nullsClause = " NULLS DISTINCT"
			} else {
				nullsClause = " NULLS NOT DISTINCT"
			}
		}
		body = fmt.Sprintf("UNIQUE%s (%s)", nullsClause, s.joinQuotedNames(c.Columns))
		if len(c.Include) > 0 {
			body += fmt.Sprintf(" INCLUDE (%s)", s.joinQuotedNames(c.Include))
		}
		body += deferrableClause(c.Deferrable, backend.DeferrableNone)
	case backend.ConstraintCheck:
		body = fmt.Sprintf("CHECK (%s)", c.CheckSQL)
	case backend.ConstraintForeignKey:
		if c.ForeignKey == nil {
			return "", dberr.NewFieldError("foreign key constraint missing ForeignKeySpec", nil)
		}
		body = fmt.Sprintf("FOREIGN KEY (%s) %s", s.joinQuotedNames(c.Columns), s.inlineFKSQL(c.ForeignKey))
	case backend.ConstraintExclusion:
		expr := strings.TrimSpace(c.CheckSQL)
		switch {
		case expr != "":
			upper := strings.ToUpper(expr)
			switch {
			case strings.HasPrefix(upper, "EXCLUDE"):
				body = expr
			case strings.HasPrefix(upper, "USING"), strings.HasPrefix(expr, "("):
				body = "EXCLUDE " + expr
			default:
				body = fmt.Sprintf("EXCLUDE (%s)", expr)
			}
		case len(c.Columns) > 0:
			body = fmt.Sprintf("EXCLUDE (%s)", strings.Join(c.Columns, ", "))
		default:
			return "", dberr.NewFieldError("exclusion constraint missing definition", nil)
		}
		if len(c.Include) > 0 && !strings.Contains(strings.ToUpper(body), "INCLUDE") {
			body += fmt.Sprintf(" INCLUDE (%s)", s.joinQuotedNames(c.Include))
		}
		if c.Where != "" && !strings.Contains(strings.ToUpper(body), " WHERE ") {
			body += fmt.Sprintf(" WHERE (%s)", c.Where)
		}
		body += deferrableClause(c.Deferrable, backend.DeferrableNone)
	default:
		return "", dberr.NewNotSupportedError(fmt.Sprintf("unsupported PostgreSQL constraint type %q", c.Type), nil)
	}

	if c.Name != "" {
		cName := c.Name
		if maxLen := s.ops.MaxNameLength(); maxLen > 0 {
			cName = s.ops.TruncateName(cName, maxLen)
		}
		body = fmt.Sprintf("CONSTRAINT %s %s", s.ops.QuoteName(cName), body)
	}
	if c.NotValid {
		body += " NOT VALID"
	}
	return body, nil
}

func (s *PostgresSchemaEditor) joinQuotedNames(names []string) string {
	quoted := make([]string, len(names))
	for i, n := range names {
		quoted[i] = s.ops.QuoteName(n)
	}
	return strings.Join(quoted, ", ")
}

func (s *PostgresSchemaEditor) fkIndexName(tableName, colName string) string {
	digest := backend.NamesDigestLen(8, tableName, colName)
	raw := fmt.Sprintf("%s_%s_%s_idx", strings.Trim(tableName, `"`), strings.Trim(colName, `"`), digest)
	return s.ops.TruncateName(raw, s.ops.MaxNameLength())
}

// CreateTable creates a PostgreSQL table along with its constraints, comments,
// standalone foreign key indexes, and explicit indexes.
func (s *PostgresSchemaEditor) CreateTable(ctx context.Context, table backend.TableSpec) error {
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

	inlineCols := make(map[string]bool, len(table.Columns))
	for _, col := range table.Columns {
		if (!hasCompositePK && col.PrimaryKey) || col.Unique {
			inlineCols[col.Name] = true
		}
	}

	var deferredUnique []backend.ConstraintSpec
	for _, c := range table.Constraints {
		if c.Type == backend.ConstraintUnique && len(c.Columns) == 1 && inlineCols[c.Columns[0]] && len(c.Include) == 0 && c.Deferrable == "" && c.NullsDistinct == nil {
			deferredUnique = append(deferredUnique, c)
			continue
		}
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
	query := fmt.Sprintf("%s %s (%s)", createKw, s.ops.QuoteName(table.Name), strings.Join(defs, ", "))
	if table.Tablespace != "" {
		query += " TABLESPACE " + s.ops.QuoteName(table.Tablespace)
	}
	if err := s.execSQL(ctx, query); err != nil {
		return err
	}
	for _, c := range deferredUnique {
		if err := s.AddConstraint(ctx, table.Name, c); err != nil {
			return err
		}
	}

	if table.Comment != "" {
		qComment, err := s.QuoteValue(table.Comment)
		if err != nil {
			return err
		}
		if err := s.execSQL(ctx, fmt.Sprintf("COMMENT ON TABLE %s IS %s", s.ops.QuoteName(table.Name), qComment)); err != nil {
			return err
		}
	}

	for _, col := range table.Columns {
		if col.Comment != "" {
			qComment, err := s.QuoteValue(col.Comment)
			if err != nil {
				return err
			}
			if err := s.execSQL(ctx, fmt.Sprintf("COMMENT ON COLUMN %s.%s IS %s", s.ops.QuoteName(table.Name), s.ops.QuoteName(col.Name), qComment)); err != nil {
				return err
			}
		}
	}

	// Track columns already covered by an explicit index in table.Indexes so we don't duplicate FK indexes.
	explicitIndexedCols := make(map[string]bool)
	for _, idx := range table.Indexes {
		if len(idx.Columns) == 1 && len(idx.Expressions) == 0 && idx.Where == "" {
			explicitIndexedCols[strings.ToLower(idx.Columns[0])] = true
		}
	}

	for _, col := range table.Columns {
		if col.References != nil && !col.PrimaryKey && !col.Unique && !explicitIndexedCols[strings.ToLower(col.Name)] {
			fkIdx := backend.IndexSpec{
				Name:       s.fkIndexName(table.Name, col.Name),
				Table:      table.Name,
				Columns:    []string{col.Name},
				Tablespace: col.Tablespace,
			}
			if err := s.CreateIndex(ctx, table.Name, fkIdx); err != nil {
				return err
			}
		}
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

// DropTable drops tableName, optionally with CASCADE.
func (s *PostgresSchemaEditor) DropTable(ctx context.Context, tableName string, cascade bool) error {
	query := fmt.Sprintf("DROP TABLE %s", s.ops.QuoteName(tableName))
	if cascade {
		query += " CASCADE"
	}
	return s.execSQL(ctx, query)
}

// RenameTable renames oldName to newName.
func (s *PostgresSchemaEditor) RenameTable(ctx context.Context, oldName, newName string) error {
	if oldName == newName {
		return nil
	}
	return s.execSQL(ctx, fmt.Sprintf("ALTER TABLE %s RENAME TO %s", s.ops.QuoteName(oldName), s.ops.QuoteName(newName)))
}

// AddColumn adds col to tableName and creates a standalone FK index when appropriate.
func (s *PostgresSchemaEditor) AddColumn(ctx context.Context, tableName string, col backend.ColumnSpec) error {
	def, err := s.columnDefinitionSQL(col, true, true)
	if err != nil {
		return err
	}
	query := fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s %s", s.ops.QuoteName(tableName), s.ops.QuoteName(col.Name), def)
	if err := s.execSQL(ctx, query); err != nil {
		return err
	}
	if col.Comment != "" {
		qComment, err := s.QuoteValue(col.Comment)
		if err != nil {
			return err
		}
		if err := s.execSQL(ctx, fmt.Sprintf("COMMENT ON COLUMN %s.%s IS %s", s.ops.QuoteName(tableName), s.ops.QuoteName(col.Name), qComment)); err != nil {
			return err
		}
	}
	if col.References != nil && !col.PrimaryKey && !col.Unique {
		fkIdx := backend.IndexSpec{
			Name:    s.fkIndexName(tableName, col.Name),
			Table:   tableName,
			Columns: []string{col.Name},
		}
		if err := s.CreateIndex(ctx, tableName, fkIdx); err != nil {
			return err
		}
	}
	return nil
}

// DropColumn removes colName from tableName using CASCADE.
func (s *PostgresSchemaEditor) DropColumn(ctx context.Context, tableName, colName string) error {
	return s.execSQL(ctx, fmt.Sprintf("ALTER TABLE %s DROP COLUMN %s CASCADE", s.ops.QuoteName(tableName), s.ops.QuoteName(colName)))
}

// AlterColumn updates oldCol to newCol using PostgreSQL ALTER TABLE ... ALTER COLUMN statements.
func (s *PostgresSchemaEditor) AlterColumn(ctx context.Context, tableName string, oldCol, newCol backend.ColumnSpec) error {
	qTable := s.ops.QuoteName(tableName)
	colName := newCol.Name
	if colName == "" {
		colName = oldCol.Name
	}

	if oldCol.Name != "" && newCol.Name != "" && oldCol.Name != newCol.Name {
		q := fmt.Sprintf("ALTER TABLE %s RENAME COLUMN %s TO %s", qTable, s.ops.QuoteName(oldCol.Name), s.ops.QuoteName(newCol.Name))
		if err := s.execSQL(ctx, q); err != nil {
			return err
		}
	}

	qCol := s.ops.QuoteName(colName)
	oldType, oldAutoCheck, oldIsAuto, err := s.columnTypeAndCheck(oldCol)
	if err != nil {
		return err
	}
	newType, newAutoCheck, newIsAuto, err := s.columnTypeAndCheck(newCol)
	if err != nil {
		return err
	}
	oldAuto := oldIsAuto || oldCol.AutoIncrement
	newAuto := newIsAuto || newCol.AutoIncrement

	if oldAutoCheck != "" && oldAutoCheck != newAutoCheck {
		oldColCheckTarget := colName
		if oldCol.Name != "" {
			oldColCheckTarget = oldCol.Name
		}
		if cons, cerr := NewIntrospection(s.exec).Constraints(ctx, tableName); cerr == nil {
			for cName, ci := range cons {
				if ci.Check && len(ci.Columns) == 1 && (ci.Columns[0] == colName || ci.Columns[0] == oldColCheckTarget) {
					if err := s.execSQL(ctx, fmt.Sprintf("ALTER TABLE %s DROP CONSTRAINT %s", qTable, s.ops.QuoteName(cName))); err != nil {
						return err
					}
				}
			}
		}
	}

	if oldAuto && !newAuto {
		q := fmt.Sprintf("ALTER TABLE %s ALTER COLUMN %s DROP IDENTITY IF EXISTS", qTable, qCol)
		if err := s.execSQL(ctx, q); err != nil {
			return err
		}
	}

	if oldType != newType || oldCol.Collation != newCol.Collation {
		clause := fmt.Sprintf("ALTER TABLE %s ALTER COLUMN %s TYPE %s", qTable, qCol, newType)
		if newCol.Collation != "" {
			clause += " COLLATE " + s.ops.QuoteName(newCol.Collation)
		}
		if oldType != newType && newCol.GeneratedSQL == "" {
			clause += fmt.Sprintf(" USING %s::%s", qCol, newType)
		}
		if err := s.execSQL(ctx, clause); err != nil {
			return err
		}
	}

	if !oldAuto && newAuto {
		q := fmt.Sprintf("ALTER TABLE %s ALTER COLUMN %s ADD GENERATED BY DEFAULT AS IDENTITY", qTable, qCol)
		if err := s.execSQL(ctx, q); err != nil {
			return err
		}
	}

	if newAutoCheck != "" && oldAutoCheck != newAutoCheck {
		if err := s.execSQL(ctx, fmt.Sprintf("ALTER TABLE %s ADD CHECK (%s)", qTable, newAutoCheck)); err != nil {
			return err
		}
	}

	if oldCol.Nullable != newCol.Nullable {
		action := "DROP NOT NULL"
		if !newCol.Nullable {
			action = "SET NOT NULL"
		}
		if err := s.execSQL(ctx, fmt.Sprintf("ALTER TABLE %s ALTER COLUMN %s %s", qTable, qCol, action)); err != nil {
			return err
		}
	}

	oldDefSQL, err := s.columnDefaultSQL(oldCol)
	if err != nil {
		return err
	}
	newDefSQL, err := s.columnDefaultSQL(newCol)
	if err != nil {
		return err
	}
	if newDefSQL != oldDefSQL {
		if newDefSQL != "" {
			if err := s.execSQL(ctx, fmt.Sprintf("ALTER TABLE %s ALTER COLUMN %s SET DEFAULT %s", qTable, qCol, newDefSQL)); err != nil {
				return err
			}
		} else {
			if err := s.execSQL(ctx, fmt.Sprintf("ALTER TABLE %s ALTER COLUMN %s DROP DEFAULT", qTable, qCol)); err != nil {
				return err
			}
		}
	}

	if oldCol.Comment != newCol.Comment {
		if newCol.Comment != "" {
			qComment, err := s.QuoteValue(newCol.Comment)
			if err != nil {
				return err
			}
			if err := s.execSQL(ctx, fmt.Sprintf("COMMENT ON COLUMN %s.%s IS %s", qTable, qCol, qComment)); err != nil {
				return err
			}
		} else {
			if err := s.execSQL(ctx, fmt.Sprintf("COMMENT ON COLUMN %s.%s IS NULL", qTable, qCol)); err != nil {
				return err
			}
		}
	}

	return nil
}

// CreateIndexSQL returns the CREATE [UNIQUE] INDEX statement for tableName and idx.
func (s *PostgresSchemaEditor) CreateIndexSQL(tableName string, idx backend.IndexSpec) string {
	if tableName == "" {
		tableName = idx.Table
	}
	var terms []string
	if len(idx.Expressions) > 0 {
		terms = append(terms, idx.Expressions...)
	} else {
		for i, col := range idx.Columns {
			term := s.ops.QuoteName(col)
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
	if idx.Concurrently {
		kw += " CONCURRENTLY"
	}
	usingClause := ""
	if idx.Type != "" {
		usingClause = " USING " + idx.Type
	}
	idxName := idx.Name
	if maxLen := s.ops.MaxNameLength(); maxLen > 0 {
		idxName = s.ops.TruncateName(idxName, maxLen)
	}
	query := fmt.Sprintf("%s %s ON %s%s (%s)", kw, s.ops.QuoteName(idxName), s.ops.QuoteName(tableName), usingClause, strings.Join(terms, ", "))
	if idx.Unique && idx.NullsDistinct != nil {
		if *idx.NullsDistinct {
			query += " NULLS DISTINCT"
		} else {
			query += " NULLS NOT DISTINCT"
		}
	}
	if len(idx.Include) > 0 {
		query += fmt.Sprintf(" INCLUDE (%s)", s.joinQuotedNames(idx.Include))
	}
	if len(idx.With) > 0 {
		query += fmt.Sprintf(" WITH (%s)", strings.Join(idx.With, ", "))
	}
	if idx.Tablespace != "" {
		query += " TABLESPACE " + s.ops.QuoteName(idx.Tablespace)
	}
	if idx.Where != "" {
		query += " WHERE " + idx.Where
	}
	return query
}

// CreateIndex creates an index on tableName, supporting USING, expressions,
// INCLUDE covering columns, WITH storage options, TABLESPACE, and partial WHERE predicates.
func (s *PostgresSchemaEditor) CreateIndex(ctx context.Context, tableName string, idx backend.IndexSpec) error {
	return s.execSQL(ctx, s.CreateIndexSQL(tableName, idx))
}

// DropIndex drops indexName if it exists.
func (s *PostgresSchemaEditor) DropIndex(ctx context.Context, _ string, indexName string) error {
	return s.execSQL(ctx, fmt.Sprintf("DROP INDEX IF EXISTS %s", s.ops.QuoteName(indexName)))
}

// DropIndexConcurrently drops indexName using DROP INDEX CONCURRENTLY IF EXISTS.
func (s *PostgresSchemaEditor) DropIndexConcurrently(ctx context.Context, _ string, indexName string) error {
	return s.execSQL(ctx, fmt.Sprintf("DROP INDEX CONCURRENTLY IF EXISTS %s", s.ops.QuoteName(indexName)))
}

// AddConstraint adds constraint c to tableName via ALTER TABLE ... ADD.
func (s *PostgresSchemaEditor) AddConstraint(ctx context.Context, tableName string, c backend.ConstraintSpec) error {
	cDef, err := s.constraintDefinitionSQL(c)
	if err != nil {
		return err
	}
	return s.execSQL(ctx, fmt.Sprintf("ALTER TABLE %s ADD %s", s.ops.QuoteName(tableName), cDef))
}

// DropConstraint drops constraintName from tableName via ALTER TABLE ... DROP CONSTRAINT.
func (s *PostgresSchemaEditor) DropConstraint(ctx context.Context, tableName, constraintName string) error {
	return s.execSQL(ctx, fmt.Sprintf("ALTER TABLE %s DROP CONSTRAINT %s", s.ops.QuoteName(tableName), s.ops.QuoteName(constraintName)))
}
