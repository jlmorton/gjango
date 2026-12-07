package postgresql

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/db/types"
)

// Compile-time interface satisfaction check.
var (
	_ backend.Introspection    = (*PostgresIntrospection)(nil)
	_ backend.IntrospectionExt = (*PostgresIntrospection)(nil)
)

// PostgresIntrospection implements backend.Introspection for PostgreSQL via pg_catalog.
type PostgresIntrospection struct {
	exec backend.Executor
}

// NewIntrospection returns a PostgresIntrospection bound to exec.
func NewIntrospection(exec backend.Executor) *PostgresIntrospection {
	return &PostgresIntrospection{exec: exec}
}

// oidToFieldType maps PostgreSQL built-in type OIDs to Django internal field types,
// matching Django 5.2's postgresql/introspection.py.
var oidToFieldType = map[uint32]string{
	16:   "BooleanField",
	17:   "BinaryField",
	20:   "BigIntegerField",
	21:   "SmallIntegerField",
	23:   "IntegerField",
	25:   "TextField",
	114:  "JSONField",
	700:  "FloatField",
	701:  "FloatField",
	869:  "GenericIPAddressField",
	1042: "CharField",
	1043: "CharField",
	1082: "DateField",
	1083: "TimeField",
	1114: "DateTimeField",
	1184: "DateTimeField",
	1186: "DurationField",
	1266: "TimeField",
	1700: "DecimalField",
	2950: "UUIDField",
	3802: "JSONField",
	3904: "IntegerRangeField",
	3906: "DecimalRangeField",
	3908: "DateTimeRangeField",
	3910: "DateTimeRangeField",
	3912: "DateRangeField",
	3926: "BigIntegerRangeField",
}

var typeNameToFieldType = map[string]string{
	"bool":        "BooleanField",
	"bytea":       "BinaryField",
	"int8":        "BigIntegerField",
	"int2":        "SmallIntegerField",
	"int4":        "IntegerField",
	"text":        "TextField",
	"json":        "JSONField",
	"jsonb":       "JSONField",
	"float4":      "FloatField",
	"float8":      "FloatField",
	"inet":        "GenericIPAddressField",
	"bpchar":      "CharField",
	"varchar":     "CharField",
	"date":        "DateField",
	"time":        "TimeField",
	"timestamp":   "DateTimeField",
	"timestamptz": "DateTimeField",
	"interval":    "DurationField",
	"timetz":      "TimeField",
	"numeric":     "DecimalField",
	"uuid":        "UUIDField",
	"int4range":   "IntegerRangeField",
	"int8range":   "BigIntegerRangeField",
	"numrange":    "DecimalRangeField",
	"tsrange":     "DateTimeRangeField",
	"tstzrange":   "DateTimeRangeField",
	"daterange":   "DateRangeField",
	"hstore":      "HStoreField",
	"citext":      "CITextField",
	"tsvector":    "SearchVectorField",
}

func mapPostgresFieldType(typeOID uint32, typeName string, isIdentity bool, dflt string) string {
	fieldType, ok := oidToFieldType[typeOID]
	if !ok {
		fieldType, ok = typeNameToFieldType[strings.ToLower(typeName)]
		if !ok {
			fieldType = "TextField"
		}
	}
	if isIdentity || strings.Contains(dflt, "nextval(") {
		switch fieldType {
		case "IntegerField":
			return "AutoField"
		case "BigIntegerField":
			return "BigAutoField"
		case "SmallIntegerField":
			return "SmallAutoField"
		}
	}
	return fieldType
}

// IdentifierConverter returns name unchanged for PostgreSQL (case-sensitive).
func (i *PostgresIntrospection) IdentifierConverter(name string) string {
	return name
}

// TableList returns TableInfo descriptors for user tables, views, materialized views,
// and partitions visible in the current search_path, matching Django 5.2's get_table_list.
func (i *PostgresIntrospection) TableList(ctx context.Context) ([]backend.TableInfo, error) {
	const query = `
		SELECT
			c.relname,
			CASE
				WHEN c.relispartition THEN 'p'
				WHEN c.relkind IN ('m', 'v') THEN 'v'
				ELSE 't'
			END,
			COALESCE(pg_catalog.obj_description(c.oid, 'pg_class'), '')
		FROM pg_catalog.pg_class c
		LEFT JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
		WHERE c.relkind IN ('f', 'm', 'p', 'r', 'v')
			AND n.nspname NOT IN ('pg_catalog', 'pg_toast', 'information_schema')
			AND pg_catalog.pg_table_is_visible(c.oid)
		ORDER BY c.relname
	`
	rows, err := i.exec.QueryContext(ctx, query)
	if err != nil {
		return nil, translatePostgresError(err)
	}
	defer rows.Close()

	var list []backend.TableInfo
	for rows.Next() {
		var ti backend.TableInfo
		if err := rows.Scan(&ti.Name, &ti.Type, &ti.Comment); err != nil {
			return nil, translatePostgresError(err)
		}
		list = append(list, ti)
	}
	if err := rows.Err(); err != nil {
		return nil, translatePostgresError(err)
	}
	return list, nil
}

// TableNames returns visible user tables (and views if includeViews is true) sorted alphabetically.
func (i *PostgresIntrospection) TableNames(ctx context.Context, includeViews bool) ([]string, error) {
	relKinds := "('f', 'p', 'r')"
	if includeViews {
		relKinds = "('f', 'm', 'p', 'r', 'v')"
	}
	query := fmt.Sprintf(`
		SELECT c.relname
		FROM pg_catalog.pg_class c
		LEFT JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
		WHERE c.relkind IN %s
			AND n.nspname NOT IN ('pg_catalog', 'pg_toast', 'information_schema')
			AND pg_catalog.pg_table_is_visible(c.oid)
		ORDER BY c.relname
	`, relKinds)

	rows, err := i.exec.QueryContext(ctx, query)
	if err != nil {
		return nil, translatePostgresError(err)
	}
	defer rows.Close()

	var names []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, translatePostgresError(err)
		}
		names = append(names, name)
	}
	if err := rows.Err(); err != nil {
		return nil, translatePostgresError(err)
	}
	return names, nil
}

// TableDescription returns ColumnInfo descriptors for each column in tableName.
func (i *PostgresIntrospection) TableDescription(ctx context.Context, tableName string) ([]backend.ColumnInfo, error) {
	schema, rel := backend.SplitIdentifier(tableName)
	var rows *sql.Rows
	var err error
	if schema == "" {
		const query = `
			SELECT
				a.attname AS column_name,
				pg_catalog.format_type(a.atttypid, a.atttypmod) AS formatted_type,
				t.oid AS type_oid,
				t.typname AS type_name,
				a.atttypmod AS type_mod,
				a.attlen AS internal_size,
				NOT (a.attnotnull OR (t.typtype = 'd' AND t.typnotnull)) AS is_nullable,
				pg_catalog.pg_get_expr(ad.adbin, ad.adrelid) AS column_default,
				CASE WHEN co.collname = 'default' OR co.collname IS NULL THEN '' ELSE co.collname END AS collation,
				a.attidentity != '' AS is_identity
			FROM pg_catalog.pg_attribute a
			LEFT JOIN pg_catalog.pg_attrdef ad ON a.attrelid = ad.adrelid AND a.attnum = ad.adnum
			LEFT JOIN pg_catalog.pg_collation co ON a.attcollation = co.oid
			JOIN pg_catalog.pg_type t ON a.atttypid = t.oid
			JOIN pg_catalog.pg_class c ON a.attrelid = c.oid
			JOIN pg_catalog.pg_namespace n ON c.relnamespace = n.oid
			WHERE c.relkind IN ('f', 'm', 'p', 'r', 'v')
				AND c.relname = $1
				AND n.nspname NOT IN ('pg_catalog', 'pg_toast', 'information_schema')
				AND pg_catalog.pg_table_is_visible(c.oid)
				AND a.attnum > 0
				AND NOT a.attisdropped
			ORDER BY a.attnum
		`
		rows, err = i.exec.QueryContext(ctx, query, rel)
	} else {
		const query = `
			SELECT
				a.attname AS column_name,
				pg_catalog.format_type(a.atttypid, a.atttypmod) AS formatted_type,
				t.oid AS type_oid,
				t.typname AS type_name,
				a.atttypmod AS type_mod,
				a.attlen AS internal_size,
				NOT (a.attnotnull OR (t.typtype = 'd' AND t.typnotnull)) AS is_nullable,
				pg_catalog.pg_get_expr(ad.adbin, ad.adrelid) AS column_default,
				CASE WHEN co.collname = 'default' OR co.collname IS NULL THEN '' ELSE co.collname END AS collation,
				a.attidentity != '' AS is_identity
			FROM pg_catalog.pg_attribute a
			LEFT JOIN pg_catalog.pg_attrdef ad ON a.attrelid = ad.adrelid AND a.attnum = ad.adnum
			LEFT JOIN pg_catalog.pg_collation co ON a.attcollation = co.oid
			JOIN pg_catalog.pg_type t ON a.atttypid = t.oid
			JOIN pg_catalog.pg_class c ON a.attrelid = c.oid
			JOIN pg_catalog.pg_namespace n ON c.relnamespace = n.oid
			WHERE c.relkind IN ('f', 'm', 'p', 'r', 'v')
				AND c.relname = $1
				AND n.nspname = $2
				AND a.attnum > 0
				AND NOT a.attisdropped
			ORDER BY a.attnum
		`
		rows, err = i.exec.QueryContext(ctx, query, rel, schema)
	}
	if err != nil {
		return nil, translatePostgresError(err)
	}
	defer rows.Close()

	var cols []backend.ColumnInfo
	for rows.Next() {
		var (
			name       string
			fmtType    string
			typeOID    uint32
			typeName   string
			typeMod    int
			internalSz int
			nullable   bool
			colDefault sql.NullString
			collation  string
			isIdentity bool
		)
		if err := rows.Scan(&name, &fmtType, &typeOID, &typeName, &typeMod, &internalSz, &nullable, &colDefault, &collation, &isIdentity); err != nil {
			return nil, translatePostgresError(err)
		}

		var displaySize, precision, scale int
		outInternal := internalSz
		if outInternal < 0 {
			outInternal = 0
		}
		if typeMod > 4 {
			switch typeOID {
			case 1042, 1043: // bpchar, varchar
				displaySize = typeMod - 4
				outInternal = typeMod - 4
			case 1700: // numeric
				mod := typeMod - 4
				precision = (mod >> 16) & 0xffff
				scale = mod & 0xffff
			}
		}

		dflt := types.None[string]()
		if colDefault.Valid {
			dflt = types.Some(colDefault.String)
		}

		hasAuto := isIdentity || strings.Contains(colDefault.String, "nextval(")
		cols = append(cols, backend.ColumnInfo{
			Name:             name,
			TypeName:         fmtType,
			FieldType:        mapPostgresFieldType(typeOID, typeName, isIdentity, colDefault.String),
			DisplaySize:      displaySize,
			InternalSize:     outInternal,
			Precision:        precision,
			Scale:            scale,
			Nullable:         nullable,
			Default:          dflt,
			Collation:        collation,
			HasAutoIncrement: hasAuto,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, translatePostgresError(err)
	}
	if len(cols) == 0 {
		return nil, dberr.NewDatabaseError(fmt.Sprintf("table %q does not exist", tableName), nil)
	}
	if cmts, cerr := i.ColumnComments(ctx, tableName); cerr == nil && len(cmts) > 0 {
		for idx := range cols {
			if cmt, ok := cmts[cols[idx].Name]; ok {
				cols[idx].Comment = cmt
			}
		}
	}
	return cols, nil
}

// Constraints returns constraints and standalone indexes on tableName keyed by name.
func (i *PostgresIntrospection) Constraints(ctx context.Context, tableName string) (map[string]backend.ConstraintInfo, error) {
	schema, rel := backend.SplitIdentifier(tableName)
	var rows *sql.Rows
	var err error
	if schema == "" {
		const conQuery = `
			SELECT
				c.conname,
				c.contype::text,
				COALESCE(a.attname, ''),
				COALESCE(fkc.relname, ''),
				COALESCE(fka.attname, '')
			FROM pg_catalog.pg_constraint c
			JOIN pg_catalog.pg_class cl ON c.conrelid = cl.oid
			LEFT JOIN LATERAL unnest(c.conkey) WITH ORDINALITY cols(colid, arridx) ON true
			LEFT JOIN pg_catalog.pg_attribute a ON a.attrelid = c.conrelid AND a.attnum = cols.colid
			LEFT JOIN pg_catalog.pg_class fkc ON c.confrelid = fkc.oid
			LEFT JOIN pg_catalog.pg_attribute fka ON fka.attrelid = c.confrelid AND fka.attnum = c.confkey[1]
			WHERE cl.relname = $1
				AND pg_catalog.pg_table_is_visible(cl.oid)
			ORDER BY c.conname, cols.arridx
		`
		rows, err = i.exec.QueryContext(ctx, conQuery, rel)
	} else {
		const conQuery = `
			SELECT
				c.conname,
				c.contype::text,
				COALESCE(a.attname, ''),
				COALESCE(fkc.relname, ''),
				COALESCE(fka.attname, '')
			FROM pg_catalog.pg_constraint c
			JOIN pg_catalog.pg_class cl ON c.conrelid = cl.oid
			JOIN pg_catalog.pg_namespace n ON cl.relnamespace = n.oid
			LEFT JOIN LATERAL unnest(c.conkey) WITH ORDINALITY cols(colid, arridx) ON true
			LEFT JOIN pg_catalog.pg_attribute a ON a.attrelid = c.conrelid AND a.attnum = cols.colid
			LEFT JOIN pg_catalog.pg_class fkc ON c.confrelid = fkc.oid
			LEFT JOIN pg_catalog.pg_attribute fka ON fka.attrelid = c.confrelid AND fka.attnum = c.confkey[1]
			WHERE cl.relname = $1
				AND n.nspname = $2
			ORDER BY c.conname, cols.arridx
		`
		rows, err = i.exec.QueryContext(ctx, conQuery, rel, schema)
	}
	if err != nil {
		return nil, translatePostgresError(err)
	}
	defer rows.Close()

	constraints := make(map[string]backend.ConstraintInfo)
	for rows.Next() {
		var name, kind, colName, fkTable, fkCol string
		if err := rows.Scan(&name, &kind, &colName, &fkTable, &fkCol); err != nil {
			return nil, translatePostgresError(err)
		}
		ci, exists := constraints[name]
		if !exists {
			ci = backend.ConstraintInfo{
				Name:       name,
				PrimaryKey: kind == "p",
				Unique:     kind == "p" || kind == "u",
				Check:      kind == "c",
				Exclusion:  kind == "x",
			}
			if kind == "f" && fkTable != "" {
				ci.ForeignKey = &backend.ForeignKeyTarget{
					Table:  fkTable,
					Column: fkCol,
				}
			}
		}
		if colName != "" {
			ci.Columns = append(ci.Columns, colName)
		}
		constraints[name] = ci
	}
	if err := rows.Err(); err != nil {
		return nil, translatePostgresError(err)
	}

	indexes, err := i.Indexes(ctx, tableName)
	if err != nil {
		return nil, err
	}
	for idxName, idxInfo := range indexes {
		if _, exists := constraints[idxName]; exists {
			continue
		}
		typ := idxInfo.Type
		if typ == "btree" && !strings.HasSuffix(idxName, "_btree") {
			typ = "idx"
		}
		constraints[idxName] = backend.ConstraintInfo{
			Name:       idxName,
			Columns:    idxInfo.Columns,
			PrimaryKey: idxInfo.PrimaryKey,
			Unique:     idxInfo.Unique,
			Index:      true,
			Orders:     idxInfo.Orders,
			Type:       typ,
			Options:    idxInfo.Options,
		}
	}

	return constraints, nil
}

// Indexes returns all indexes on tableName keyed by index name.
func (i *PostgresIntrospection) Indexes(ctx context.Context, tableName string) (map[string]backend.IndexInfo, error) {
	schema, rel := backend.SplitIdentifier(tableName)
	var rows *sql.Rows
	var err error
	if schema == "" {
		const idxQuery = `
			SELECT
				c2.relname AS indexname,
				i.indisunique,
				i.indisprimary,
				am.amname,
				COALESCE(attr.attname, ''),
				CASE WHEN am.amname = 'btree' THEN
					CASE (COALESCE(koi.option, 0) & 1) WHEN 1 THEN 'DESC' ELSE 'ASC' END
				ELSE '' END AS ordering
			FROM pg_catalog.pg_index i
			JOIN pg_catalog.pg_class c ON i.indrelid = c.oid
			JOIN pg_catalog.pg_class c2 ON i.indexrelid = c2.oid
			JOIN pg_catalog.pg_am am ON c2.relam = am.oid
			LEFT JOIN LATERAL unnest(i.indkey, i.indoption) WITH ORDINALITY koi(key, option, arridx) ON true
			LEFT JOIN pg_catalog.pg_attribute attr ON attr.attrelid = c.oid AND attr.attnum = koi.key AND koi.key > 0
			WHERE c.relname = $1
				AND pg_catalog.pg_table_is_visible(c.oid)
			ORDER BY c2.relname, koi.arridx
		`
		rows, err = i.exec.QueryContext(ctx, idxQuery, rel)
	} else {
		const idxQuery = `
			SELECT
				c2.relname AS indexname,
				i.indisunique,
				i.indisprimary,
				am.amname,
				COALESCE(attr.attname, ''),
				CASE WHEN am.amname = 'btree' THEN
					CASE (COALESCE(koi.option, 0) & 1) WHEN 1 THEN 'DESC' ELSE 'ASC' END
				ELSE '' END AS ordering
			FROM pg_catalog.pg_index i
			JOIN pg_catalog.pg_class c ON i.indrelid = c.oid
			JOIN pg_catalog.pg_namespace n ON c.relnamespace = n.oid
			JOIN pg_catalog.pg_class c2 ON i.indexrelid = c2.oid
			JOIN pg_catalog.pg_am am ON c2.relam = am.oid
			LEFT JOIN LATERAL unnest(i.indkey, i.indoption) WITH ORDINALITY koi(key, option, arridx) ON true
			LEFT JOIN pg_catalog.pg_attribute attr ON attr.attrelid = c.oid AND attr.attnum = koi.key AND koi.key > 0
			WHERE c.relname = $1
				AND n.nspname = $2
			ORDER BY c2.relname, koi.arridx
		`
		rows, err = i.exec.QueryContext(ctx, idxQuery, rel, schema)
	}
	if err != nil {
		return nil, translatePostgresError(err)
	}
	defer rows.Close()

	result := make(map[string]backend.IndexInfo)
	for rows.Next() {
		var (
			idxName  string
			unique   bool
			primary  bool
			amName   string
			colName  string
			ordering string
		)
		if err := rows.Scan(&idxName, &unique, &primary, &amName, &colName, &ordering); err != nil {
			return nil, translatePostgresError(err)
		}
		info, exists := result[idxName]
		if !exists {
			info = backend.IndexInfo{
				Name:       idxName,
				Unique:     unique,
				PrimaryKey: primary,
				Type:       amName,
			}
		}
		if colName != "" || ordering != "" {
			info.Columns = append(info.Columns, colName)
		}
		if ordering != "" {
			info.Orders = append(info.Orders, ordering)
		}
		result[idxName] = info
	}
	if err := rows.Err(); err != nil {
		return nil, translatePostgresError(err)
	}
	return result, nil
}

// IndexOptions returns reloptions (e.g. ["fastupdate=off"]) keyed by index name for tableName.
func (i *PostgresIntrospection) IndexOptions(ctx context.Context, tableName string) (map[string][]string, error) {
	schema, rel := backend.SplitIdentifier(tableName)
	var rows *sql.Rows
	var err error
	if schema == "" {
		rows, err = i.exec.QueryContext(ctx, `
			SELECT c2.relname, COALESCE(pg_catalog.array_to_string(c2.reloptions, ','), '')
			FROM pg_catalog.pg_index i
			JOIN pg_catalog.pg_class c ON i.indrelid = c.oid
			JOIN pg_catalog.pg_class c2 ON i.indexrelid = c2.oid
			WHERE c.relname = $1 AND pg_catalog.pg_table_is_visible(c.oid)
		`, rel)
	} else {
		rows, err = i.exec.QueryContext(ctx, `
			SELECT c2.relname, COALESCE(pg_catalog.array_to_string(c2.reloptions, ','), '')
			FROM pg_catalog.pg_index i
			JOIN pg_catalog.pg_class c ON i.indrelid = c.oid
			JOIN pg_catalog.pg_namespace n ON c.relnamespace = n.oid
			JOIN pg_catalog.pg_class c2 ON i.indexrelid = c2.oid
			WHERE c.relname = $1 AND n.nspname = $2
		`, rel, schema)
	}
	if err != nil {
		return nil, translatePostgresError(err)
	}
	defer rows.Close()
	out := make(map[string][]string)
	for rows.Next() {
		var name, relOpts string
		if err := rows.Scan(&name, &relOpts); err != nil {
			return nil, translatePostgresError(err)
		}
		if relOpts != "" {
			out[name] = strings.Split(relOpts, ",")
		}
	}
	return out, translatePostgresError(rows.Err())
}

// TableComment returns the PostgreSQL COMMENT ON TABLE for tableName, or "".
func (i *PostgresIntrospection) TableComment(ctx context.Context, tableName string) (string, error) {
	schema, rel := backend.SplitIdentifier(tableName)
	var comment sql.NullString
	var err error
	if schema == "" {
		err = i.exec.QueryRowContext(ctx, `
			SELECT pg_catalog.obj_description(c.oid, 'pg_class')
			FROM pg_catalog.pg_class c
			WHERE c.relname = $1 AND pg_catalog.pg_table_is_visible(c.oid)
			LIMIT 1
		`, rel).Scan(&comment)
	} else {
		err = i.exec.QueryRowContext(ctx, `
			SELECT pg_catalog.obj_description(c.oid, 'pg_class')
			FROM pg_catalog.pg_class c
			JOIN pg_catalog.pg_namespace n ON c.relnamespace = n.oid
			WHERE c.relname = $1 AND n.nspname = $2
			LIMIT 1
		`, rel, schema).Scan(&comment)
	}
	if err != nil {
		if err == sql.ErrNoRows {
			return "", nil
		}
		return "", translatePostgresError(err)
	}
	return comment.String, nil
}

// ColumnComments returns a map of column name -> PostgreSQL column comment for tableName.
func (i *PostgresIntrospection) ColumnComments(ctx context.Context, tableName string) (map[string]string, error) {
	schema, rel := backend.SplitIdentifier(tableName)
	var rows *sql.Rows
	var err error
	if schema == "" {
		rows, err = i.exec.QueryContext(ctx, `
			SELECT a.attname, COALESCE(pg_catalog.col_description(c.oid, a.attnum), '')
			FROM pg_catalog.pg_attribute a
			JOIN pg_catalog.pg_class c ON a.attrelid = c.oid
			WHERE c.relname = $1 AND pg_catalog.pg_table_is_visible(c.oid) AND a.attnum > 0 AND NOT a.attisdropped
		`, rel)
	} else {
		rows, err = i.exec.QueryContext(ctx, `
			SELECT a.attname, COALESCE(pg_catalog.col_description(c.oid, a.attnum), '')
			FROM pg_catalog.pg_attribute a
			JOIN pg_catalog.pg_class c ON a.attrelid = c.oid
			JOIN pg_catalog.pg_namespace n ON c.relnamespace = n.oid
			WHERE c.relname = $1 AND n.nspname = $2 AND a.attnum > 0 AND NOT a.attisdropped
		`, rel, schema)
	}
	if err != nil {
		return nil, translatePostgresError(err)
	}
	defer rows.Close()
	out := make(map[string]string)
	for rows.Next() {
		var col, cmt string
		if err := rows.Scan(&col, &cmt); err != nil {
			return nil, translatePostgresError(err)
		}
		if cmt != "" {
			out[col] = cmt
		}
	}
	return out, translatePostgresError(rows.Err())
}

// Sequences returns a map of column name -> sequence name for sequences owned by tableName.
func (i *PostgresIntrospection) Sequences(ctx context.Context, tableName string) (map[string]string, error) {
	_, rel := backend.SplitIdentifier(tableName)
	rows, err := i.exec.QueryContext(ctx, `
		SELECT a.attname, s.relname
		FROM pg_catalog.pg_class s
		JOIN pg_catalog.pg_depend d ON d.objid = s.oid
		JOIN pg_catalog.pg_class t ON d.refobjid = t.oid
		JOIN pg_catalog.pg_attribute a ON a.attrelid = t.oid AND a.attnum = d.refobjsubid
		WHERE s.relkind = 'S' AND t.relname = $1 AND pg_catalog.pg_table_is_visible(t.oid)
	`, rel)
	if err != nil {
		return nil, translatePostgresError(err)
	}
	defer rows.Close()
	out := make(map[string]string)
	for rows.Next() {
		var col, seq string
		if err := rows.Scan(&col, &seq); err != nil {
			return nil, translatePostgresError(err)
		}
		out[col] = seq
	}
	return out, translatePostgresError(rows.Err())
}

// IsCollationDeterministic returns (deterministic, found, err) for collationName in pg_collation.
func (i *PostgresIntrospection) IsCollationDeterministic(ctx context.Context, collationName string) (bool, bool, error) {
	var det bool
	err := i.exec.QueryRowContext(ctx, `
		SELECT collisdeterministic
		FROM pg_catalog.pg_collation
		WHERE collname = $1
		LIMIT 1
	`, collationName).Scan(&det)
	if err != nil {
		if err == sql.ErrNoRows {
			return false, false, nil
		}
		return false, false, translatePostgresError(err)
	}
	return det, true, nil
}

// ConstraintOpclasses returns the pg_opclass names for the index/constraint named constraintName.
func (i *PostgresIntrospection) ConstraintOpclasses(ctx context.Context, constraintName string) ([]string, error) {
	rows, err := i.exec.QueryContext(ctx, `
		SELECT oc.opcname
		FROM pg_catalog.pg_opclass AS oc
		JOIN pg_catalog.pg_index AS i ON oc.oid = ANY(i.indclass)
		JOIN pg_catalog.pg_class AS c ON c.oid = i.indexrelid
		WHERE c.relname = $1
	`, constraintName)
	if err != nil {
		return nil, translatePostgresError(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, translatePostgresError(err)
		}
		out = append(out, name)
	}
	return out, translatePostgresError(rows.Err())
}

// PrimaryKeyColumns returns ordered primary key column names for tableName, or nil if none.
func (i *PostgresIntrospection) PrimaryKeyColumns(ctx context.Context, tableName string) ([]string, error) {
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
func (i *PostgresIntrospection) PrimaryKeyColumn(ctx context.Context, tableName string) (string, error) {
	cols, err := i.PrimaryKeyColumns(ctx, tableName)
	if err != nil || len(cols) == 0 {
		return "", err
	}
	return cols[0], nil
}

// SequenceList returns SequenceInfo descriptors for all sequences owned by tableName.
func (i *PostgresIntrospection) SequenceList(ctx context.Context, tableName string) ([]backend.SequenceInfo, error) {
	_, rel := backend.SplitIdentifier(tableName)
	rows, err := i.exec.QueryContext(ctx, `
		SELECT s.relname, a.attname
		FROM pg_catalog.pg_class s
		JOIN pg_catalog.pg_depend d ON d.objid = s.oid
			AND d.classid = 'pg_class'::regclass
			AND d.refclassid = 'pg_class'::regclass
		JOIN pg_catalog.pg_attribute a ON d.refobjid = a.attrelid AND d.refobjsubid = a.attnum
		JOIN pg_catalog.pg_class t ON d.refobjid = t.oid
			AND t.relname = $1
			AND pg_catalog.pg_table_is_visible(t.oid)
		WHERE s.relkind = 'S'
		ORDER BY a.attnum
	`, rel)
	if err != nil {
		return nil, translatePostgresError(err)
	}
	defer rows.Close()
	var out []backend.SequenceInfo
	for rows.Next() {
		var seq, col string
		if err := rows.Scan(&seq, &col); err != nil {
			return nil, translatePostgresError(err)
		}
		out = append(out, backend.SequenceInfo{
			Name:   seq,
			Table:  tableName,
			Column: col,
		})
	}
	return out, translatePostgresError(rows.Err())
}

// Relations returns {column_name: ForeignKeyTarget{Table, Column}} for all foreign keys in tableName.
func (i *PostgresIntrospection) Relations(ctx context.Context, tableName string) (map[string]backend.ForeignKeyTarget, error) {
	schema, rel := backend.SplitIdentifier(tableName)
	var rows *sql.Rows
	var err error
	if schema == "" {
		rows, err = i.exec.QueryContext(ctx, `
			SELECT a1.attname, c2.relname, a2.attname
			FROM pg_catalog.pg_constraint con
			LEFT JOIN pg_catalog.pg_class c1 ON con.conrelid = c1.oid
			LEFT JOIN pg_catalog.pg_class c2 ON con.confrelid = c2.oid
			LEFT JOIN pg_catalog.pg_attribute a1 ON c1.oid = a1.attrelid AND a1.attnum = con.conkey[1]
			LEFT JOIN pg_catalog.pg_attribute a2 ON c2.oid = a2.attrelid AND a2.attnum = con.confkey[1]
			WHERE c1.relname = $1
				AND con.contype = 'f'
				AND c1.relnamespace = c2.relnamespace
				AND pg_catalog.pg_table_is_visible(c1.oid)
		`, rel)
	} else {
		rows, err = i.exec.QueryContext(ctx, `
			SELECT a1.attname, c2.relname, a2.attname
			FROM pg_catalog.pg_constraint con
			JOIN pg_catalog.pg_namespace n ON n.nspname = $2
			LEFT JOIN pg_catalog.pg_class c1 ON con.conrelid = c1.oid
			LEFT JOIN pg_catalog.pg_class c2 ON con.confrelid = c2.oid
			LEFT JOIN pg_catalog.pg_attribute a1 ON c1.oid = a1.attrelid AND a1.attnum = con.conkey[1]
			LEFT JOIN pg_catalog.pg_attribute a2 ON c2.oid = a2.attrelid AND a2.attnum = con.confkey[1]
			WHERE c1.relname = $1
				AND c1.relnamespace = n.oid
				AND con.contype = 'f'
				AND c1.relnamespace = c2.relnamespace
		`, rel, schema)
	}
	if err != nil {
		return nil, translatePostgresError(err)
	}
	defer rows.Close()

	out := make(map[string]backend.ForeignKeyTarget)
	for rows.Next() {
		var col, refTable, refCol string
		if err := rows.Scan(&col, &refTable, &refCol); err != nil {
			return nil, translatePostgresError(err)
		}
		out[col] = backend.ForeignKeyTarget{
			Table:  refTable,
			Column: refCol,
		}
	}
	return out, translatePostgresError(rows.Err())
}
