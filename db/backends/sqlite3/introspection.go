package sqlite3

import (
	"context"
	"database/sql"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/db/types"
)

// Compile-time interface satisfaction check.
var (
	_ backend.Introspection    = (*SQLiteIntrospection)(nil)
	_ backend.IntrospectionExt = (*SQLiteIntrospection)(nil)
)

// SQLiteIntrospection implements backend.Introspection for SQLite3.
type SQLiteIntrospection struct {
	exec backend.Executor
	ops  SQLiteOperations
}

// NewIntrospection returns a SQLiteIntrospection bound to exec.
func NewIntrospection(exec backend.Executor) *SQLiteIntrospection {
	return &SQLiteIntrospection{exec: exec}
}

var (
	fieldSizeRe         = regexp.MustCompile(`(?i)^\s*(?:var)?char\s*\(\s*(\d+)\s*\)\s*$`)
	decimalPrecisionRe  = regexp.MustCompile(`(?i)^\s*decimal\s*\(\s*(\d+)\s*(?:,\s*(\d+)\s*)?\)\s*$`)
	jsonValidConstraint = regexp.MustCompile(`(?i)json_valid\s*\(\s*"?([^")\s]+)"?\s*\)`)
)

var baseDataTypesReverse = map[string]string{
	"bool":              "BooleanField",
	"boolean":           "BooleanField",
	"smallint":          "SmallIntegerField",
	"smallint unsigned": "PositiveSmallIntegerField",
	"smallinteger":      "SmallIntegerField",
	"int":               "IntegerField",
	"integer":           "IntegerField",
	"bigint":            "BigIntegerField",
	"integer unsigned":  "PositiveIntegerField",
	"bigint unsigned":   "PositiveBigIntegerField",
	"decimal":           "DecimalField",
	"real":              "FloatField",
	"float":             "FloatField",
	"double":            "FloatField",
	"double precision":  "FloatField",
	"text":              "TextField",
	"char":              "CharField",
	"varchar":           "CharField",
	"blob":              "BinaryField",
	"date":              "DateField",
	"datetime":          "DateTimeField",
	"timestamp":         "DateTimeField",
	"time":              "TimeField",
}

func mapSQLiteFieldType(dataType string, isSinglePK, hasJSONConstraint bool) string {
	if hasJSONConstraint {
		return "JSONField"
	}
	key := strings.ToLower(strings.TrimSpace(dataType))
	if idx := strings.IndexByte(key, '('); idx >= 0 {
		key = strings.TrimSpace(key[:idx])
	}
	fieldType, ok := baseDataTypesReverse[key]
	if !ok {
		fieldType = "TextField"
	}
	if isSinglePK {
		switch fieldType {
		case "BigIntegerField", "IntegerField", "SmallIntegerField":
			return "AutoField"
		}
	}
	return fieldType
}

// IdentifierConverter returns name unchanged for SQLite.
func (i *SQLiteIntrospection) IdentifierConverter(name string) string {
	return name
}

// TableList returns TableInfo descriptors for tables and views, excluding internal sqlite_* tables.
func (i *SQLiteIntrospection) TableList(ctx context.Context) ([]backend.TableInfo, error) {
	const query = `
		SELECT name, substr(type, 1, 1)
		FROM sqlite_master
		WHERE type IN ('table', 'view')
			AND name != 'sqlite_sequence'
			AND name NOT LIKE 'sqlite_%'
		ORDER BY name
	`
	rows, err := i.exec.QueryContext(ctx, query)
	if err != nil {
		return nil, translateSQLiteError(err)
	}
	defer rows.Close()

	var list []backend.TableInfo
	for rows.Next() {
		var ti backend.TableInfo
		if err := rows.Scan(&ti.Name, &ti.Type); err != nil {
			return nil, translateSQLiteError(err)
		}
		list = append(list, ti)
	}
	if err := rows.Err(); err != nil {
		return nil, translateSQLiteError(err)
	}
	return list, nil
}

// TableNames returns table (and optionally view) names ordered alphabetically,
// excluding internal SQLite system tables such as sqlite_sequence.
func (i *SQLiteIntrospection) TableNames(ctx context.Context, includeViews bool) ([]string, error) {
	list, err := i.TableList(ctx)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, ti := range list {
		if ti.Type == "t" || (includeViews && ti.Type == "v") {
			names = append(names, ti.Name)
		}
	}
	return names, nil
}

type rawColumnInfo struct {
	cid     int
	name    string
	typ     string
	notnull int
	dflt    sql.NullString
	pk      int
	hidden  int
}

// TableDescription returns ColumnInfo descriptors for each visible/generated column in tableName.
func (i *SQLiteIntrospection) TableDescription(ctx context.Context, tableName string) ([]backend.ColumnInfo, error) {
	q := fmt.Sprintf("PRAGMA table_xinfo(%s)", i.ops.QuoteName(tableName))
	rows, err := i.exec.QueryContext(ctx, q)
	if err != nil {
		return nil, translateSQLiteError(err)
	}
	defer rows.Close()

	var rawCols []rawColumnInfo
	pkCount := 0
	for rows.Next() {
		var r rawColumnInfo
		if err := rows.Scan(&r.cid, &r.name, &r.typ, &r.notnull, &r.dflt, &r.pk, &r.hidden); err != nil {
			return nil, translateSQLiteError(err)
		}
		// 0 = normal, 2 = virtual generated, 3 = stored generated
		if r.hidden != 0 && r.hidden != 2 && r.hidden != 3 {
			continue
		}
		if r.pk > 0 {
			pkCount++
		}
		rawCols = append(rawCols, r)
	}
	if err := rows.Err(); err != nil {
		return nil, translateSQLiteError(err)
	}
	if len(rawCols) == 0 {
		return nil, dberr.NewDatabaseError(fmt.Sprintf("table %q does not exist", tableName), nil)
	}

	tableSQL, _ := i.fetchObjectSQL(ctx, "table", tableName)
	collations := make(map[string]string)
	jsonCols := make(map[string]bool)
	if tableSQL != "" {
		parsed := parseCreateTableSQL(tableSQL)
		for _, col := range parsed.columns {
			if col.collation != "" {
				collations[col.name] = col.collation
			}
			if hasJSONValidForColumn(col.raw, col.name) {
				jsonCols[col.name] = true
			}
		}
		for _, con := range parsed.constraints {
			for _, m := range jsonValidConstraint.FindAllStringSubmatch(con.raw, -1) {
				jsonCols[m[1]] = true
			}
		}
	}

	cols := make([]backend.ColumnInfo, 0, len(rawCols))
	for _, r := range rawCols {
		isSinglePK := pkCount == 1 && r.pk > 0
		fieldType := mapSQLiteFieldType(r.typ, isSinglePK, jsonCols[r.name])

		var displaySize, internalSize, precision, scale int
		if m := fieldSizeRe.FindStringSubmatch(r.typ); len(m) == 2 {
			if sz, err := strconv.Atoi(m[1]); err == nil {
				displaySize = sz
				internalSize = sz
			}
		} else if m := decimalPrecisionRe.FindStringSubmatch(r.typ); len(m) >= 2 {
			if p, err := strconv.Atoi(m[1]); err == nil {
				precision = p
			}
			if len(m) >= 3 && m[2] != "" {
				if s, err := strconv.Atoi(m[2]); err == nil {
					scale = s
				}
			}
		}

		dflt := types.None[string]()
		if r.dflt.Valid {
			dflt = types.Some(r.dflt.String)
		}

		cols = append(cols, backend.ColumnInfo{
			Name:             r.name,
			TypeName:         r.typ,
			FieldType:        fieldType,
			DisplaySize:      displaySize,
			InternalSize:     internalSize,
			Precision:        precision,
			Scale:            scale,
			Nullable:         r.notnull == 0,
			Default:          dflt,
			Collation:        collations[r.name],
			HasAutoIncrement: fieldType == "AutoField",
		})
	}
	return cols, nil
}

func hasJSONValidForColumn(def, colName string) bool {
	for _, m := range jsonValidConstraint.FindAllStringSubmatch(def, -1) {
		if strings.EqualFold(m[1], colName) {
			return true
		}
	}
	return false
}

// Constraints returns constraints and indexes on tableName keyed by constraint/index name.
func (i *SQLiteIntrospection) Constraints(ctx context.Context, tableName string) (map[string]backend.ConstraintInfo, error) {
	constraints := make(map[string]backend.ConstraintInfo)

	tableSQL, err := i.fetchObjectSQL(ctx, "table", tableName)
	if err != nil {
		return nil, err
	}
	if tableSQL != "" {
		cols, err := i.TableDescription(ctx, tableName)
		if err != nil {
			return nil, err
		}
		colSet := make(map[string]bool, len(cols))
		for _, c := range cols {
			colSet[c.Name] = true
		}
		for name, ci := range parseTableConstraints(tableSQL, colSet) {
			constraints[name] = ci
		}
	}

	// Standalone indexes from PRAGMA index_list
	idxRows, err := i.listIndexesRaw(ctx, tableName)
	if err != nil {
		return nil, err
	}
	for _, idx := range idxRows {
		idxSQL, err := i.fetchObjectSQL(ctx, "index", idx.name)
		if err != nil {
			return nil, err
		}
		if idxSQL == "" {
			// Auto-created index for inline UNIQUE or PRIMARY KEY constraint.
			continue
		}
		cols, err := i.indexColumns(ctx, idx.name)
		if err != nil {
			return nil, err
		}
		orders := parseIndexOrders(idxSQL)
		constraints[idx.name] = backend.ConstraintInfo{
			Name:    idx.name,
			Columns: cols,
			Unique:  idx.unique != 0,
			Index:   true,
			Orders:  orders,
			Type:    "idx",
		}
	}

	// Primary key columns
	pkCols, err := i.primaryKeyColumns(ctx, tableName)
	if err != nil {
		return nil, err
	}
	if len(pkCols) > 0 {
		constraints["__primary__"] = backend.ConstraintInfo{
			Name:       "__primary__",
			Columns:    pkCols,
			PrimaryKey: true,
		}
	}

	// Foreign keys
	fks, err := i.foreignKeysRaw(ctx, tableName)
	if err != nil {
		return nil, err
	}
	for idx, fk := range fks {
		name := fmt.Sprintf("fk_%d", idx)
		constraints[name] = backend.ConstraintInfo{
			Name:    name,
			Columns: []string{fk.fromCol},
			ForeignKey: &backend.ForeignKeyTarget{
				Table:  fk.refTable,
				Column: fk.toCol,
			},
		}
	}

	return constraints, nil
}

// Indexes returns all indexes on tableName (including SQLite autoindexes for unique/PK).
func (i *SQLiteIntrospection) Indexes(ctx context.Context, tableName string) (map[string]backend.IndexInfo, error) {
	idxRows, err := i.listIndexesRaw(ctx, tableName)
	if err != nil {
		return nil, err
	}
	result := make(map[string]backend.IndexInfo, len(idxRows))
	for _, idx := range idxRows {
		cols, err := i.indexColumns(ctx, idx.name)
		if err != nil {
			return nil, err
		}
		idxSQL, err := i.fetchObjectSQL(ctx, "index", idx.name)
		if err != nil {
			return nil, err
		}
		var orders []string
		if idxSQL != "" {
			orders = parseIndexOrders(idxSQL)
		}
		result[idx.name] = backend.IndexInfo{
			Name:       idx.name,
			Columns:    cols,
			Unique:     idx.unique != 0,
			PrimaryKey: idx.origin == "pk",
			Orders:     orders,
			Type:       "btree",
		}
	}
	return result, nil
}

type rawIndexInfo struct {
	seq     int
	name    string
	unique  int
	origin  string
	partial int
}

func (i *SQLiteIntrospection) listIndexesRaw(ctx context.Context, tableName string) ([]rawIndexInfo, error) {
	q := fmt.Sprintf("PRAGMA index_list(%s)", i.ops.QuoteName(tableName))
	rows, err := i.exec.QueryContext(ctx, q)
	if err != nil {
		return nil, translateSQLiteError(err)
	}
	defer rows.Close()

	var out []rawIndexInfo
	for rows.Next() {
		var r rawIndexInfo
		if err := rows.Scan(&r.seq, &r.name, &r.unique, &r.origin, &r.partial); err != nil {
			return nil, translateSQLiteError(err)
		}
		out = append(out, r)
	}
	return out, translateSQLiteError(rows.Err())
}

func (i *SQLiteIntrospection) indexColumns(ctx context.Context, indexName string) ([]string, error) {
	q := fmt.Sprintf("PRAGMA index_info(%s)", i.ops.QuoteName(indexName))
	rows, err := i.exec.QueryContext(ctx, q)
	if err != nil {
		return nil, translateSQLiteError(err)
	}
	defer rows.Close()

	type colEntry struct {
		seqno int
		name  sql.NullString
	}
	var entries []colEntry
	for rows.Next() {
		var seqno, cid int
		var name sql.NullString
		if err := rows.Scan(&seqno, &cid, &name); err != nil {
			return nil, translateSQLiteError(err)
		}
		entries = append(entries, colEntry{seqno: seqno, name: name})
	}
	if err := rows.Err(); err != nil {
		return nil, translateSQLiteError(err)
	}
	sort.Slice(entries, func(a, b int) bool { return entries[a].seqno < entries[b].seqno })
	cols := make([]string, 0, len(entries))
	for _, e := range entries {
		if e.name.Valid {
			cols = append(cols, e.name.String)
		} else {
			cols = append(cols, "")
		}
	}
	return cols, nil
}

// PrimaryKeyColumns returns ordered primary key column names for tableName, or nil if none.
func (i *SQLiteIntrospection) PrimaryKeyColumns(ctx context.Context, tableName string) ([]string, error) {
	return i.primaryKeyColumns(ctx, tableName)
}

// PrimaryKeyColumn returns the first primary key column name for tableName, or "".
func (i *SQLiteIntrospection) PrimaryKeyColumn(ctx context.Context, tableName string) (string, error) {
	cols, err := i.primaryKeyColumns(ctx, tableName)
	if err != nil || len(cols) == 0 {
		return "", err
	}
	return cols[0], nil
}

// Relations returns {column_name: ForeignKeyTarget{Table, Column}} for all foreign keys in tableName.
func (i *SQLiteIntrospection) Relations(ctx context.Context, tableName string) (map[string]backend.ForeignKeyTarget, error) {
	fks, err := i.foreignKeysRaw(ctx, tableName)
	if err != nil {
		return nil, err
	}
	out := make(map[string]backend.ForeignKeyTarget, len(fks))
	for _, fk := range fks {
		out[fk.fromCol] = backend.ForeignKeyTarget{
			Table:  fk.refTable,
			Column: fk.toCol,
		}
	}
	return out, nil
}

// SequenceList returns SequenceInfo for tableName's primary key column (SQLite style).
func (i *SQLiteIntrospection) SequenceList(ctx context.Context, tableName string) ([]backend.SequenceInfo, error) {
	pkCol, err := i.PrimaryKeyColumn(ctx, tableName)
	if err != nil {
		return nil, err
	}
	if pkCol == "" {
		return nil, nil
	}
	return []backend.SequenceInfo{{Table: tableName, Column: pkCol}}, nil
}

func (i *SQLiteIntrospection) primaryKeyColumns(ctx context.Context, tableName string) ([]string, error) {
	q := fmt.Sprintf("PRAGMA table_info(%s)", i.ops.QuoteName(tableName))
	rows, err := i.exec.QueryContext(ctx, q)
	if err != nil {
		return nil, translateSQLiteError(err)
	}
	defer rows.Close()

	type pkCol struct {
		pos  int
		name string
	}
	var pks []pkCol
	for rows.Next() {
		var cid, notnull, pk int
		var name, typ string
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &typ, &notnull, &dflt, &pk); err != nil {
			return nil, translateSQLiteError(err)
		}
		if pk > 0 {
			pks = append(pks, pkCol{pos: pk, name: name})
		}
	}
	if err := rows.Err(); err != nil {
		return nil, translateSQLiteError(err)
	}
	sort.Slice(pks, func(a, b int) bool { return pks[a].pos < pks[b].pos })
	out := make([]string, len(pks))
	for idx, p := range pks {
		out[idx] = p.name
	}
	return out, nil
}

type rawForeignKey struct {
	id       int
	seq      int
	refTable string
	fromCol  string
	toCol    string
	onUpdate string
	onDelete string
	match    string
}

func (i *SQLiteIntrospection) foreignKeysRaw(ctx context.Context, tableName string) ([]rawForeignKey, error) {
	q := fmt.Sprintf("PRAGMA foreign_key_list(%s)", i.ops.QuoteName(tableName))
	rows, err := i.exec.QueryContext(ctx, q)
	if err != nil {
		return nil, translateSQLiteError(err)
	}
	defer rows.Close()

	var fks []rawForeignKey
	for rows.Next() {
		var fk rawForeignKey
		var toCol sql.NullString
		if err := rows.Scan(&fk.id, &fk.seq, &fk.refTable, &fk.fromCol, &toCol, &fk.onUpdate, &fk.onDelete, &fk.match); err != nil {
			return nil, translateSQLiteError(err)
		}
		fk.toCol = toCol.String
		fks = append(fks, fk)
	}
	return fks, translateSQLiteError(rows.Err())
}

func (i *SQLiteIntrospection) fetchObjectSQL(ctx context.Context, objType, name string) (string, error) {
	var sqlText sql.NullString
	err := i.exec.QueryRowContext(
		ctx,
		"SELECT sql FROM sqlite_master WHERE type = ? AND name = ?",
		objType,
		name,
	).Scan(&sqlText)
	if err == sql.ErrNoRows {
		return "", nil
	}
	if err != nil {
		return "", translateSQLiteError(err)
	}
	return sqlText.String, nil
}

// --- Lightweight SQLite DDL tokenizer and parser ---

type sqlTokenKind int

const (
	tokWord sqlTokenKind = iota
	tokIdent
	tokString
	tokPunct
)

type sqlToken struct {
	kind sqlTokenKind
	raw  string
	val  string
}

func tokenizeSQL(s string) []sqlToken {
	var tokens []sqlToken
	n := len(s)
	i := 0
	for i < n {
		c := s[i]
		// Whitespace
		if c == ' ' || c == '\t' || c == '\r' || c == '\n' {
			i++
			continue
		}
		// Line comment
		if c == '-' && i+1 < n && s[i+1] == '-' {
			i += 2
			for i < n && s[i] != '\n' {
				i++
			}
			continue
		}
		// Block comment
		if c == '/' && i+1 < n && s[i+1] == '*' {
			i += 2
			for i+1 < n && !(s[i] == '*' && s[i+1] == '/') {
				i++
			}
			i += 2
			continue
		}
		// Quoted identifier "..." or `...`
		if c == '"' || c == '`' {
			quote := c
			start := i
			i++
			var buf strings.Builder
			for i < n {
				if s[i] == quote {
					if i+1 < n && s[i+1] == quote {
						buf.WriteByte(quote)
						i += 2
						continue
					}
					i++
					break
				}
				buf.WriteByte(s[i])
				i++
			}
			tokens = append(tokens, sqlToken{kind: tokIdent, raw: s[start:i], val: buf.String()})
			continue
		}
		// Bracketed identifier [...]
		if c == '[' {
			start := i
			i++
			var buf strings.Builder
			for i < n && s[i] != ']' {
				buf.WriteByte(s[i])
				i++
			}
			if i < n {
				i++
			}
			tokens = append(tokens, sqlToken{kind: tokIdent, raw: s[start:i], val: buf.String()})
			continue
		}
		// String literal '...'
		if c == '\'' {
			start := i
			i++
			var buf strings.Builder
			for i < n {
				if s[i] == '\'' {
					if i+1 < n && s[i+1] == '\'' {
						buf.WriteByte('\'')
						i += 2
						continue
					}
					i++
					break
				}
				buf.WriteByte(s[i])
				i++
			}
			tokens = append(tokens, sqlToken{kind: tokString, raw: s[start:i], val: buf.String()})
			continue
		}
		// Punctuation
		if c == '(' || c == ')' || c == ',' || c == ';' || c == '.' {
			tokens = append(tokens, sqlToken{kind: tokPunct, raw: string(c), val: string(c)})
			i++
			continue
		}
		// Word / operator / number
		start := i
		if isWordChar(c) {
			for i < n && isWordChar(s[i]) {
				i++
			}
			w := s[start:i]
			tokens = append(tokens, sqlToken{kind: tokWord, raw: w, val: w})
			continue
		}
		i++
		tokens = append(tokens, sqlToken{kind: tokPunct, raw: s[start:i], val: s[start:i]})
	}
	return tokens
}

func isWordChar(c byte) bool {
	return (c >= 'a' && c <= 'z') ||
		(c >= 'A' && c <= 'Z') ||
		(c >= '0' && c <= '9') ||
		c == '_' || c == '$'
}

type parsedTableItem struct {
	name      string
	collation string
	raw       string
}

type parsedCreateTable struct {
	columns     []parsedTableItem
	constraints []parsedTableItem
}

func extractTopLevelParenBody(sqlText string) string {
	start := -1
	end := -1
	depth := 0
	inSingle := false
	inDouble := false
	for i := 0; i < len(sqlText); i++ {
		c := sqlText[i]
		if inSingle {
			if c == '\'' {
				if i+1 < len(sqlText) && sqlText[i+1] == '\'' {
					i++
				} else {
					inSingle = false
				}
			}
			continue
		}
		if inDouble {
			if c == '"' {
				if i+1 < len(sqlText) && sqlText[i+1] == '"' {
					i++
				} else {
					inDouble = false
				}
			}
			continue
		}
		switch c {
		case '\'':
			inSingle = true
		case '"':
			inDouble = true
		case '(':
			if depth == 0 && start < 0 {
				start = i + 1
			}
			depth++
		case ')':
			depth--
			if depth == 0 && start >= 0 {
				end = i
				return sqlText[start:end]
			}
		}
	}
	return ""
}

func splitTopLevelCommas(body string) []string {
	var parts []string
	depth := 0
	inSingle := false
	inDouble := false
	last := 0
	for i := 0; i < len(body); i++ {
		c := body[i]
		if inSingle {
			if c == '\'' {
				if i+1 < len(body) && body[i+1] == '\'' {
					i++
				} else {
					inSingle = false
				}
			}
			continue
		}
		if inDouble {
			if c == '"' {
				if i+1 < len(body) && body[i+1] == '"' {
					i++
				} else {
					inDouble = false
				}
			}
			continue
		}
		switch c {
		case '\'':
			inSingle = true
		case '"':
			inDouble = true
		case '(':
			depth++
		case ')':
			if depth > 0 {
				depth--
			}
		case ',':
			if depth == 0 {
				part := strings.TrimSpace(body[last:i])
				if part != "" {
					parts = append(parts, part)
				}
				last = i + 1
			}
		}
	}
	if tail := strings.TrimSpace(body[last:]); tail != "" {
		parts = append(parts, tail)
	}
	return parts
}

func isTableConstraintStart(tokens []sqlToken) bool {
	if len(tokens) == 0 {
		return false
	}
	if tokens[0].kind != tokWord {
		return false
	}
	switch strings.ToUpper(tokens[0].val) {
	case "CONSTRAINT", "PRIMARY", "UNIQUE", "CHECK", "FOREIGN":
		return true
	default:
		return false
	}
}

func parseCreateTableSQL(sqlText string) parsedCreateTable {
	body := extractTopLevelParenBody(sqlText)
	if body == "" {
		return parsedCreateTable{}
	}
	items := splitTopLevelCommas(body)
	var res parsedCreateTable
	for _, item := range items {
		toks := tokenizeSQL(item)
		if len(toks) == 0 {
			continue
		}
		if isTableConstraintStart(toks) {
			var name string
			if strings.EqualFold(toks[0].val, "CONSTRAINT") && len(toks) >= 2 {
				name = toks[1].val
			}
			res.constraints = append(res.constraints, parsedTableItem{
				name: name,
				raw:  item,
			})
			continue
		}
		colName := toks[0].val
		var collation string
		depth := 0
		for j := 0; j < len(toks); j++ {
			if toks[j].raw == "(" {
				depth++
			} else if toks[j].raw == ")" && depth > 0 {
				depth--
			} else if depth == 0 && toks[j].kind == tokWord && strings.EqualFold(toks[j].val, "COLLATE") && j+1 < len(toks) {
				collation = toks[j+1].val
				break
			}
		}
		res.columns = append(res.columns, parsedTableItem{
			name:      colName,
			collation: collation,
			raw:       item,
		})
	}
	return res
}

// ParseColumnOrConstraintDefinition parses a single SQLite column or table constraint
// definition fragment, matching Django's SQLite DatabaseIntrospection._parse_column_or_constraint_definition.
func (i *SQLiteIntrospection) ParseColumnOrConstraintDefinition(defSQL string, columns []string) (string, *backend.ConstraintInfo, *backend.ConstraintInfo) {
	colSet := make(map[string]bool, len(columns))
	for _, c := range columns {
		colSet[c] = true
	}
	trimmed := strings.TrimSpace(defSQL)
	trimmed = strings.TrimRight(trimmed, ",;")
	toks := tokenizeSQL(trimmed)
	if len(toks) == 0 {
		return "", nil, nil
	}
	isTableConstraint := isTableConstraintStart(toks)
	var fieldName, constraintName string
	if isTableConstraint {
		if strings.EqualFold(toks[0].val, "CONSTRAINT") && len(toks) >= 2 {
			constraintName = toks[1].val
		}
	} else {
		fieldName = toks[0].val
	}
	var uniqueCols []string
	var checkCols []string
	for j := 0; j < len(toks); j++ {
		t := toks[j]
		if t.kind != tokWord {
			continue
		}
		upper := strings.ToUpper(t.val)
		if upper == "UNIQUE" {
			if isTableConstraint {
				colsInParens, nextIdx := extractParenIdentList(toks, j+1)
				uniqueCols = append(uniqueCols, colsInParens...)
				j = nextIdx
			} else if fieldName != "" {
				uniqueCols = []string{fieldName}
			}
		} else if upper == "CHECK" {
			exprToks, nextIdx := extractParenTokens(toks, j+1)
			seen := make(map[string]bool)
			for _, et := range exprToks {
				if (et.kind == tokWord || et.kind == tokIdent) && colSet[et.val] && !seen[et.val] {
					seen[et.val] = true
					checkCols = append(checkCols, et.val)
				}
			}
			j = nextIdx
		}
	}
	var uniqueCI, checkCI *backend.ConstraintInfo
	if len(uniqueCols) > 0 {
		uniqueCI = &backend.ConstraintInfo{
			Columns: uniqueCols,
			Unique:  true,
		}
	}
	if len(checkCols) > 0 {
		checkCI = &backend.ConstraintInfo{
			Columns: checkCols,
			Check:   true,
		}
	}
	return constraintName, uniqueCI, checkCI
}

func parseTableConstraints(sqlText string, cols map[string]bool) map[string]backend.ConstraintInfo {
	out := make(map[string]backend.ConstraintInfo)
	parsed := parseCreateTableSQL(sqlText)
	unnamedIdx := 0

	nextUnnamed := func() string {
		unnamedIdx++
		return fmt.Sprintf("__unnamed_constraint_%d__", unnamedIdx)
	}

	// Parse table-level constraints and inline column constraints
	allDefs := make([]struct {
		isTableConstraint bool
		fieldName         string
		constraintName    string
		tokens            []sqlToken
	}, 0, len(parsed.columns)+len(parsed.constraints))

	for _, c := range parsed.columns {
		allDefs = append(allDefs, struct {
			isTableConstraint bool
			fieldName         string
			constraintName    string
			tokens            []sqlToken
		}{
			isTableConstraint: false,
			fieldName:         c.name,
			tokens:            tokenizeSQL(c.raw),
		})
	}
	for _, c := range parsed.constraints {
		allDefs = append(allDefs, struct {
			isTableConstraint bool
			fieldName         string
			constraintName    string
			tokens            []sqlToken
		}{
			isTableConstraint: true,
			constraintName:    c.name,
			tokens:            tokenizeSQL(c.raw),
		})
	}

	for _, def := range allDefs {
		toks := def.tokens
		var uniqueCols []string
		var checkCols []string

		for j := 0; j < len(toks); j++ {
			t := toks[j]
			if t.kind != tokWord {
				continue
			}
			upper := strings.ToUpper(t.val)
			if upper == "UNIQUE" {
				if def.isTableConstraint {
					colsInParens, nextIdx := extractParenIdentList(toks, j+1)
					uniqueCols = append(uniqueCols, colsInParens...)
					j = nextIdx
				} else if def.fieldName != "" {
					uniqueCols = []string{def.fieldName}
				}
			} else if upper == "CHECK" {
				exprToks, nextIdx := extractParenTokens(toks, j+1)
				seen := make(map[string]bool)
				for _, et := range exprToks {
					if (et.kind == tokWord || et.kind == tokIdent) && cols[et.val] && !seen[et.val] {
						seen[et.val] = true
						checkCols = append(checkCols, et.val)
					}
				}
				j = nextIdx
			}
		}

		if len(uniqueCols) > 0 {
			name := def.constraintName
			if name == "" {
				name = nextUnnamed()
			}
			out[name] = backend.ConstraintInfo{
				Name:    name,
				Columns: uniqueCols,
				Unique:  true,
			}
		}
		if len(checkCols) > 0 {
			name := def.constraintName
			if name == "" {
				name = nextUnnamed()
			}
			out[name] = backend.ConstraintInfo{
				Name:    name,
				Columns: checkCols,
				Check:   true,
			}
		}
	}

	return out
}

func extractParenTokens(toks []sqlToken, start int) ([]sqlToken, int) {
	if start >= len(toks) || toks[start].raw != "(" {
		return nil, start
	}
	depth := 0
	var inside []sqlToken
	for j := start; j < len(toks); j++ {
		if toks[j].raw == "(" {
			depth++
			if depth > 1 {
				inside = append(inside, toks[j])
			}
		} else if toks[j].raw == ")" {
			depth--
			if depth == 0 {
				return inside, j
			}
			inside = append(inside, toks[j])
		} else {
			inside = append(inside, toks[j])
		}
	}
	return inside, len(toks) - 1
}

func extractParenIdentList(toks []sqlToken, start int) ([]string, int) {
	inside, endIdx := extractParenTokens(toks, start)
	if len(inside) == 0 {
		return nil, endIdx
	}
	var cols []string
	depth := 0
	for _, t := range inside {
		if t.raw == "(" {
			depth++
		} else if t.raw == ")" {
			if depth > 0 {
				depth--
			}
		} else if depth == 0 && (t.kind == tokIdent || t.kind == tokWord) && t.raw != "," {
			cols = append(cols, t.val)
		}
	}
	return cols, endIdx
}

func parseIndexOrders(indexSQL string) []string {
	body := extractTopLevelParenBody(indexSQL)
	if body == "" {
		return nil
	}
	parts := splitTopLevelCommas(body)
	orders := make([]string, 0, len(parts))
	for _, p := range parts {
		toks := tokenizeSQL(p)
		order := "ASC"
		if len(toks) > 0 && toks[len(toks)-1].kind == tokWord && strings.EqualFold(toks[len(toks)-1].val, "DESC") {
			order = "DESC"
		}
		orders = append(orders, order)
	}
	return orders
}
