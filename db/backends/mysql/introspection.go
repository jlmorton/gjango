package mysql

import (
	"context"
	"database/sql"
	"fmt"
	"regexp"
	"strings"

	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/db/types"
)

// Compile-time interface satisfaction check.
var (
	_ backend.Introspection    = (*MySQLIntrospection)(nil)
	_ backend.IntrospectionExt = (*MySQLIntrospection)(nil)
)

// MySQLIntrospection implements backend.Introspection for MySQL 8.0+
// using information_schema views.
type MySQLIntrospection struct {
	exec backend.Executor
	ops  MySQLOperations
}

// NewIntrospection returns a MySQLIntrospection bound to exec.
func NewIntrospection(exec backend.Executor) *MySQLIntrospection {
	return &MySQLIntrospection{exec: exec}
}

var backtickIdentRe = regexp.MustCompile("`([^`]+)`")

func mapMySQLFieldType(dataType, columnType, extra string) string {
	dt := strings.ToLower(strings.TrimSpace(dataType))
	ct := strings.ToLower(strings.TrimSpace(columnType))
	isAuto := strings.Contains(strings.ToLower(extra), "auto_increment")
	isUnsigned := strings.Contains(ct, "unsigned")

	if dt == "bool" || dt == "boolean" || ct == "tinyint(1)" {
		return "BooleanField"
	}

	var fieldType string
	switch dt {
	case "tinyint", "smallint", "year":
		fieldType = "SmallIntegerField"
	case "int", "integer", "mediumint":
		fieldType = "IntegerField"
	case "bigint":
		fieldType = "BigIntegerField"
	case "decimal", "numeric":
		fieldType = "DecimalField"
	case "float", "double", "double precision", "real":
		fieldType = "FloatField"
	case "char", "varchar":
		fieldType = "CharField"
	case "tinytext", "text", "mediumtext", "longtext":
		fieldType = "TextField"
	case "tinyblob", "blob", "mediumblob", "longblob", "binary", "varbinary":
		fieldType = "BinaryField"
	case "date":
		fieldType = "DateField"
	case "datetime", "timestamp":
		fieldType = "DateTimeField"
	case "time":
		fieldType = "TimeField"
	case "json":
		fieldType = "JSONField"
	case "uuid":
		fieldType = "UUIDField"
	default:
		fieldType = "TextField"
	}

	if isAuto {
		switch fieldType {
		case "IntegerField":
			return "AutoField"
		case "BigIntegerField":
			return "BigAutoField"
		case "SmallIntegerField":
			return "SmallAutoField"
		}
	}

	if isUnsigned {
		switch fieldType {
		case "BigIntegerField":
			return "PositiveBigIntegerField"
		case "IntegerField":
			return "PositiveIntegerField"
		case "SmallIntegerField":
			return "PositiveSmallIntegerField"
		}
	}

	return fieldType
}

// IdentifierConverter returns name unchanged (or lowercased when IgnoresTableNameCase).
func (i *MySQLIntrospection) IdentifierConverter(name string) string {
	return name
}

// TableList returns TableInfo descriptors from information_schema.tables.
func (i *MySQLIntrospection) TableList(ctx context.Context) ([]backend.TableInfo, error) {
	const query = `
		SELECT table_name,
			CASE WHEN table_type = 'VIEW' THEN 'v' ELSE 't' END,
			COALESCE(table_comment, '')
		FROM information_schema.tables
		WHERE table_schema = DATABASE()
			AND table_type IN ('BASE TABLE', 'VIEW')
		ORDER BY table_name
	`
	rows, err := i.exec.QueryContext(ctx, query)
	if err != nil {
		return nil, translateMySQLError(err)
	}
	defer rows.Close()

	var list []backend.TableInfo
	for rows.Next() {
		var ti backend.TableInfo
		if err := rows.Scan(&ti.Name, &ti.Type, &ti.Comment); err != nil {
			return nil, translateMySQLError(err)
		}
		list = append(list, ti)
	}
	if err := rows.Err(); err != nil {
		return nil, translateMySQLError(err)
	}
	return list, nil
}

// TableNames returns table (and optionally view) names in the current database
// ordered alphabetically, queried from information_schema.tables.
func (i *MySQLIntrospection) TableNames(ctx context.Context, includeViews bool) ([]string, error) {
	query := `SELECT table_name FROM information_schema.tables WHERE table_schema = DATABASE() AND table_type = 'BASE TABLE' ORDER BY table_name`
	if includeViews {
		query = `SELECT table_name FROM information_schema.tables WHERE table_schema = DATABASE() AND table_type IN ('BASE TABLE', 'VIEW') ORDER BY table_name`
	}

	rows, err := i.exec.QueryContext(ctx, query)
	if err != nil {
		return nil, translateMySQLError(err)
	}
	defer rows.Close()

	var names []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, translateMySQLError(err)
		}
		names = append(names, name)
	}
	if err := rows.Err(); err != nil {
		return nil, translateMySQLError(err)
	}
	return names, nil
}

// TableDescription returns ColumnInfo descriptors for tableName from
// information_schema.columns and information_schema.tables.
func (i *MySQLIntrospection) TableDescription(ctx context.Context, tableName string) ([]backend.ColumnInfo, error) {
	var tableCollation sql.NullString
	_ = i.exec.QueryRowContext(
		ctx,
		`SELECT table_collation FROM information_schema.tables WHERE table_schema = DATABASE() AND table_name = ?`,
		tableName,
	).Scan(&tableCollation)

	const colQuery = `
		SELECT
			column_name,
			data_type,
			column_type,
			character_maximum_length,
			numeric_precision,
			numeric_scale,
			is_nullable,
			column_default,
			extra,
			collation_name
		FROM information_schema.columns
		WHERE table_schema = DATABASE() AND table_name = ?
		ORDER BY ordinal_position
	`
	rows, err := i.exec.QueryContext(ctx, colQuery, tableName)
	if err != nil {
		return nil, translateMySQLError(err)
	}
	defer rows.Close()

	var cols []backend.ColumnInfo
	for rows.Next() {
		var (
			name       string
			dataType   string
			columnType string
			charMaxLen sql.NullInt64
			numPrec    sql.NullInt64
			numScale   sql.NullInt64
			isNullable string
			colDefault sql.NullString
			extra      string
			collation  sql.NullString
		)
		if err := rows.Scan(
			&name,
			&dataType,
			&columnType,
			&charMaxLen,
			&numPrec,
			&numScale,
			&isNullable,
			&colDefault,
			&extra,
			&collation,
		); err != nil {
			return nil, translateMySQLError(err)
		}

		typeName := columnType
		if typeName == "" {
			typeName = dataType
		}

		var displaySize, internalSize int
		if charMaxLen.Valid {
			displaySize = int(charMaxLen.Int64)
			internalSize = int(charMaxLen.Int64)
		}

		var precision, scale int
		if numPrec.Valid {
			precision = int(numPrec.Int64)
		}
		if numScale.Valid {
			scale = int(numScale.Int64)
		}

		dflt := types.None[string]()
		if colDefault.Valid {
			dflt = types.Some(colDefault.String)
		}

		colCollation := ""
		if collation.Valid && (!tableCollation.Valid || collation.String != tableCollation.String) {
			colCollation = collation.String
		}

		cols = append(cols, backend.ColumnInfo{
			Name:         name,
			TypeName:     typeName,
			FieldType:    mapMySQLFieldType(dataType, columnType, extra),
			DisplaySize:  displaySize,
			InternalSize: internalSize,
			Precision:    precision,
			Scale:        scale,
			Nullable:     strings.EqualFold(isNullable, "YES"),
			Default:      dflt,
			Collation:    colCollation,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, translateMySQLError(err)
	}
	if len(cols) == 0 {
		return nil, dberr.NewDatabaseError(fmt.Sprintf("table %q does not exist", tableName), nil)
	}
	return cols, nil
}

// Constraints returns constraints and indexes on tableName keyed by constraint/index name
// using information_schema.table_constraints, information_schema.key_column_usage,
// information_schema.check_constraints, and information_schema.statistics.
func (i *MySQLIntrospection) Constraints(ctx context.Context, tableName string) (map[string]backend.ConstraintInfo, error) {
	constraints := make(map[string]backend.ConstraintInfo)

	const keyQuery = `
		SELECT
			kc.constraint_name,
			kc.column_name,
			kc.referenced_table_name,
			kc.referenced_column_name,
			c.constraint_type
		FROM information_schema.key_column_usage AS kc
		JOIN information_schema.table_constraints AS c
			ON c.table_schema = kc.table_schema
			AND c.table_name = kc.table_name
			AND c.constraint_name = kc.constraint_name
		WHERE kc.table_schema = DATABASE()
			AND (kc.referenced_table_schema = DATABASE() OR kc.referenced_table_schema IS NULL)
			AND c.constraint_type != 'CHECK'
			AND kc.table_name = ?
		ORDER BY kc.constraint_name, kc.ordinal_position
	`
	rows, err := i.exec.QueryContext(ctx, keyQuery, tableName)
	if err != nil {
		return nil, translateMySQLError(err)
	}
	defer rows.Close()

	for rows.Next() {
		var (
			name      string
			col       string
			refTable  sql.NullString
			refCol    sql.NullString
			kind      string
		)
		if err := rows.Scan(&name, &col, &refTable, &refCol, &kind); err != nil {
			return nil, translateMySQLError(err)
		}
		ci, exists := constraints[name]
		if !exists {
			var fk *backend.ForeignKeyTarget
			if refTable.Valid && refCol.Valid {
				fk = &backend.ForeignKeyTarget{
					Table:  refTable.String,
					Column: refCol.String,
				}
			}
			ci = backend.ConstraintInfo{
				Name:       name,
				PrimaryKey: strings.EqualFold(kind, "PRIMARY KEY"),
				Unique:     strings.EqualFold(kind, "PRIMARY KEY") || strings.EqualFold(kind, "UNIQUE"),
				ForeignKey: fk,
			}
		}
		ci.Columns = appendUniqueString(ci.Columns, col)
		constraints[name] = ci
	}
	if err := rows.Err(); err != nil {
		return nil, translateMySQLError(err)
	}
	_ = rows.Close()

	// Check constraints (MySQL 8.0.16+)
	const checkQuery = `
		SELECT cc.constraint_name, cc.check_clause
		FROM information_schema.check_constraints AS cc
		JOIN information_schema.table_constraints AS tc
			ON tc.table_schema = cc.constraint_schema
			AND tc.constraint_name = cc.constraint_name
		WHERE cc.constraint_schema = DATABASE()
			AND tc.constraint_type = 'CHECK'
			AND tc.table_name = ?
		ORDER BY cc.constraint_name
	`
	chkRows, err := i.exec.QueryContext(ctx, checkQuery, tableName)
	if err == nil {
		defer chkRows.Close()
		for chkRows.Next() {
			var name, clause string
			if err := chkRows.Scan(&name, &clause); err != nil {
				return nil, translateMySQLError(err)
			}
			constraints[name] = backend.ConstraintInfo{
				Name:    name,
				Columns: parseCheckColumns(clause),
				Check:   true,
			}
		}
		if err := chkRows.Err(); err != nil {
			return nil, translateMySQLError(err)
		}
		_ = chkRows.Close()
	}

	// Indexes from information_schema.statistics
	stats, err := i.fetchStatistics(ctx, tableName)
	if err != nil {
		return nil, err
	}
	for _, st := range stats {
		ci, exists := constraints[st.indexName]
		if !exists {
			ci = backend.ConstraintInfo{
				Name:       st.indexName,
				PrimaryKey: st.indexName == "PRIMARY",
				Unique:     st.nonUnique == 0,
			}
		}
		ci.Index = true
		ci.Type = normalizeIndexType(st.indexType)
		if st.columnName.Valid {
			ci.Columns = appendUniqueString(ci.Columns, st.columnName.String)
		}
		ci.Orders = append(ci.Orders, normalizeIndexOrder(st.collation))
		constraints[st.indexName] = ci
	}

	return constraints, nil
}

// Indexes returns all indexes on tableName from information_schema.statistics.
func (i *MySQLIntrospection) Indexes(ctx context.Context, tableName string) (map[string]backend.IndexInfo, error) {
	stats, err := i.fetchStatistics(ctx, tableName)
	if err != nil {
		return nil, err
	}
	result := make(map[string]backend.IndexInfo)
	for _, st := range stats {
		ii, exists := result[st.indexName]
		if !exists {
			ii = backend.IndexInfo{
				Name:       st.indexName,
				Unique:     st.nonUnique == 0,
				PrimaryKey: st.indexName == "PRIMARY",
				Type:       normalizeIndexType(st.indexType),
			}
		}
		if st.columnName.Valid {
			ii.Columns = append(ii.Columns, st.columnName.String)
		} else {
			ii.Columns = append(ii.Columns, "")
		}
		ii.Orders = append(ii.Orders, normalizeIndexOrder(st.collation))
		result[st.indexName] = ii
	}
	return result, nil
}

type statisticRow struct {
	indexName  string
	nonUnique  int
	seqInIndex int
	columnName sql.NullString
	collation  sql.NullString
	indexType  string
}

func (i *MySQLIntrospection) fetchStatistics(ctx context.Context, tableName string) ([]statisticRow, error) {
	const statsQuery = `
		SELECT
			index_name,
			non_unique,
			seq_in_index,
			column_name,
			collation,
			index_type
		FROM information_schema.statistics
		WHERE table_schema = DATABASE()
			AND table_name = ?
		ORDER BY index_name, seq_in_index
	`
	rows, err := i.exec.QueryContext(ctx, statsQuery, tableName)
	if err != nil {
		return nil, translateMySQLError(err)
	}
	defer rows.Close()

	var out []statisticRow
	for rows.Next() {
		var r statisticRow
		if err := rows.Scan(
			&r.indexName,
			&r.nonUnique,
			&r.seqInIndex,
			&r.columnName,
			&r.collation,
			&r.indexType,
		); err != nil {
			return nil, translateMySQLError(err)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, translateMySQLError(err)
	}
	return out, nil
}

func normalizeIndexType(indexType string) string {
	if strings.EqualFold(indexType, "BTREE") || indexType == "" {
		return "btree"
	}
	return strings.ToLower(indexType)
}

func normalizeIndexOrder(collation sql.NullString) string {
	if collation.Valid && strings.EqualFold(collation.String, "D") {
		return "DESC"
	}
	return "ASC"
}

func parseCheckColumns(clause string) []string {
	matches := backtickIdentRe.FindAllStringSubmatch(clause, -1)
	var cols []string
	for _, m := range matches {
		cols = appendUniqueString(cols, m[1])
	}
	return cols
}

// ParseConstraintColumns extracts backtick-quoted column names referenced in checkClause
// that belong to tableColumns, matching Django's MySQL _parse_constraint_columns.
func (i *MySQLIntrospection) ParseConstraintColumns(checkClause string, tableColumns []string) []string {
	colSet := make(map[string]bool, len(tableColumns))
	for _, c := range tableColumns {
		colSet[c] = true
	}
	matches := backtickIdentRe.FindAllStringSubmatch(checkClause, -1)
	var cols []string
	for _, m := range matches {
		if colSet[m[1]] {
			cols = appendUniqueString(cols, m[1])
		}
	}
	return cols
}

// PrimaryKeyColumns returns ordered primary key column names for tableName, or nil.
func (i *MySQLIntrospection) PrimaryKeyColumns(ctx context.Context, tableName string) ([]string, error) {
	cons, err := i.Constraints(ctx, tableName)
	if err != nil {
		return nil, err
	}
	for _, c := range cons {
		if c.PrimaryKey && len(c.Columns) > 0 {
			return c.Columns, nil
		}
	}
	return nil, nil
}

// PrimaryKeyColumn returns the first primary key column name for tableName, or "".
func (i *MySQLIntrospection) PrimaryKeyColumn(ctx context.Context, tableName string) (string, error) {
	cols, err := i.PrimaryKeyColumns(ctx, tableName)
	if err != nil || len(cols) == 0 {
		return "", err
	}
	return cols[0], nil
}

// Relations returns {column_name: ForeignKeyTarget{Table, Column}} for foreign keys in tableName.
func (i *MySQLIntrospection) Relations(ctx context.Context, tableName string) (map[string]backend.ForeignKeyTarget, error) {
	const query = `
		SELECT column_name, referenced_column_name, referenced_table_name
		FROM information_schema.key_column_usage
		WHERE table_name = ?
			AND table_schema = DATABASE()
			AND referenced_table_schema = DATABASE()
			AND referenced_table_name IS NOT NULL
			AND referenced_column_name IS NOT NULL
	`
	rows, err := i.exec.QueryContext(ctx, query, tableName)
	if err != nil {
		return nil, translateMySQLError(err)
	}
	defer rows.Close()
	out := make(map[string]backend.ForeignKeyTarget)
	for rows.Next() {
		var col, refCol, refTable string
		if err := rows.Scan(&col, &refCol, &refTable); err != nil {
			return nil, translateMySQLError(err)
		}
		out[col] = backend.ForeignKeyTarget{Table: refTable, Column: refCol}
	}
	return out, translateMySQLError(rows.Err())
}

// SequenceList returns SequenceInfo for tableName's auto-increment column if present.
func (i *MySQLIntrospection) SequenceList(ctx context.Context, tableName string) ([]backend.SequenceInfo, error) {
	cols, err := i.TableDescription(ctx, tableName)
	if err != nil {
		return nil, err
	}
	var out []backend.SequenceInfo
	for _, c := range cols {
		if c.FieldType == "AutoField" || c.FieldType == "BigAutoField" || c.FieldType == "SmallAutoField" {
			out = append(out, backend.SequenceInfo{Table: tableName, Column: c.Name})
		}
	}
	return out, nil
}

func appendUniqueString(slice []string, item string) []string {
	for _, existing := range slice {
		if existing == item {
			return slice
		}
	}
	return append(slice, item)
}
