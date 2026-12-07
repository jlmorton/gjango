package postgresql

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/db/types"
)

// Compile-time interface satisfaction check.
var _ backend.Operations = PostgresOperations{}

var (
	extractFormatRe = regexp.MustCompile(`^[A-Z_]+$`)
	truncFormatRe   = regexp.MustCompile(`^[a-z_]+$`)
	tzOffsetRe      = regexp.MustCompile(`^\d{1,2}:\d{2}(:\d{2})?$`)
)

// PostgresOperations implements backend.Operations for PostgreSQL, matching Django 5.2.
type PostgresOperations struct {
	backend.BaseOperations
}

// QuoteName quotes a PostgreSQL identifier with double quotes, escaping internal quotes.
// Pre-quoted schema-qualified identifiers (`"schema"."table"`) are returned unchanged.
func (PostgresOperations) QuoteName(name string) string {
	if len(name) >= 2 && name[0] == '"' && name[len(name)-1] == '"' {
		inner := name[1 : len(name)-1]
		if !strings.Contains(strings.ReplaceAll(inner, `""`, ""), `"`) {
			return name
		}
		if idx := strings.Index(inner, `"."`); idx > 0 {
			p1 := inner[:idx]
			p2 := inner[idx+3:]
			if !strings.Contains(strings.ReplaceAll(p1, `""`, ""), `"`) &&
				!strings.Contains(strings.ReplaceAll(p2, `""`, ""), `"`) {
				return name
			}
		}
	}
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

// Placeholder returns PostgreSQL positional parameter syntax "$1", "$2", ...
func (PostgresOperations) Placeholder(index int) string {
	return fmt.Sprintf("$%d", index)
}

// SupportsReturning returns true for PostgreSQL INSERT/UPDATE ... RETURNING support.
func (PostgresOperations) SupportsReturning() bool {
	return true
}

// LastInsertID returns SELECT LASTVAL() from the connection.
func (PostgresOperations) LastInsertID(ctx context.Context, exec backend.Executor, tableName, pkColumn string) (int64, error) {
	var id int64
	if err := exec.QueryRowContext(ctx, "SELECT LASTVAL()").Scan(&id); err != nil {
		return 0, translatePostgresError(err)
	}
	return id, nil
}

// SequenceResetSQL returns a PostgreSQL statement that synchronizes the serial or
// identity sequence for tableName.pkColumn to the current maximum primary key value,
// matching Django 5.2's postgresql/operations.py sequence_reset_sql().
func (o PostgresOperations) SequenceResetSQL(tableName, pkColumn string) string {
	qTable := o.QuoteName(tableName)
	qCol := o.QuoteName(pkColumn)
	escTable := strings.ReplaceAll(qTable, "'", "''")
	escCol := strings.ReplaceAll(pkColumn, "'", "''")
	return fmt.Sprintf(
		"SELECT setval(pg_get_serial_sequence('%s', '%s'), COALESCE(MAX(%s), 1), MAX(%s) IS NOT NULL) FROM %s",
		escTable, escCol, qCol, qCol, qTable,
	)
}

// MaxNameLength returns 63, PostgreSQL's default NAMEDATALEN - 1 identifier limit.
func (PostgresOperations) MaxNameLength() int {
	return 63
}

// RandomFunctionSQL returns "RANDOM()".
func (PostgresOperations) RandomFunctionSQL() string {
	return "RANDOM()"
}

func cloneParams(params []any) []any {
	if len(params) == 0 {
		return nil
	}
	out := make([]any, len(params))
	copy(out, params)
	return out
}

// prepareTznameDelta flips the sign of an explicit UTC offset (e.g. "+03:00" -> "-03:00")
// to match PostgreSQL AT TIME ZONE POSIX offset sign semantics.
func prepareTznameDelta(tzName string) string {
	for _, sign := range []string{"+", "-"} {
		if idx := strings.LastIndex(tzName, sign); idx >= 0 {
			name := tzName[:idx]
			offset := tzName[idx+1:]
			if tzOffsetRe.MatchString(offset) {
				flipped := "-"
				if sign == "-" {
					flipped = "+"
				}
				return name + flipped + offset
			}
		}
	}
	return tzName
}

func convertSQLToTZ(sqlExpr string, params []any, tzName string) (string, []any) {
	args := cloneParams(params)
	if tzName != "" {
		args = append(args, prepareTznameDelta(tzName))
		return sqlExpr + " AT TIME ZONE ?", args
	}
	return sqlExpr, args
}

// DateExtractSQL returns SQL and parameters for extracting a component from a date expression,
// matching Django 5.2's postgresql/operations.py.
func (PostgresOperations) DateExtractSQL(lookupType, sqlExpr string, params []any) (string, []any, error) {
	args := cloneParams(params)
	switch strings.ToLower(lookupType) {
	case "week_day":
		return fmt.Sprintf("EXTRACT(DOW FROM %s) + 1", sqlExpr), args, nil
	case "iso_week_day":
		return fmt.Sprintf("EXTRACT(ISODOW FROM %s)", sqlExpr), args, nil
	case "iso_year":
		return fmt.Sprintf("EXTRACT(ISOYEAR FROM %s)", sqlExpr), args, nil
	}

	upper := strings.ToUpper(lookupType)
	if !extractFormatRe.MatchString(upper) {
		return "", nil, dberr.NewProgrammingError(fmt.Sprintf("invalid extract lookup type: %q", lookupType), nil)
	}
	return fmt.Sprintf("EXTRACT(%s FROM %s)", upper, sqlExpr), args, nil
}

// DatetimeExtractSQL returns SQL and parameters for extracting a component from a datetime expression.
func (o PostgresOperations) DatetimeExtractSQL(lookupType, sqlExpr string, params []any, tzName string) (string, []any, error) {
	convertedSQL, args := convertSQLToTZ(sqlExpr, params, tzName)
	if strings.EqualFold(lookupType, "second") {
		return fmt.Sprintf("EXTRACT(SECOND FROM DATE_TRUNC('second', %s))", convertedSQL), args, nil
	}
	return o.DateExtractSQL(lookupType, convertedSQL, args)
}

// TimeExtractSQL returns SQL and parameters for extracting a component from a time expression.
func (o PostgresOperations) TimeExtractSQL(lookupType, sqlExpr string, params []any) (string, []any, error) {
	if strings.EqualFold(lookupType, "second") {
		return fmt.Sprintf("EXTRACT(SECOND FROM DATE_TRUNC('second', %s))", sqlExpr), cloneParams(params), nil
	}
	return o.DateExtractSQL(lookupType, sqlExpr, params)
}

// DateTruncSQL returns SQL and parameters for DATE_TRUNC on a date expression.
func (PostgresOperations) DateTruncSQL(lookupType, sqlExpr string, params []any, tzName string) (string, []any, error) {
	unit := strings.ToLower(lookupType)
	if !truncFormatRe.MatchString(unit) {
		return "", nil, dberr.NewProgrammingError(fmt.Sprintf("invalid trunc lookup type: %q", lookupType), nil)
	}
	convertedSQL, args := convertSQLToTZ(sqlExpr, params, tzName)
	return fmt.Sprintf("DATE_TRUNC('%s', %s)", unit, convertedSQL), args, nil
}

// DatetimeTruncSQL returns SQL and parameters for DATE_TRUNC on a datetime expression.
func (PostgresOperations) DatetimeTruncSQL(lookupType, sqlExpr string, params []any, tzName string) (string, []any, error) {
	unit := strings.ToLower(lookupType)
	if !truncFormatRe.MatchString(unit) {
		return "", nil, dberr.NewProgrammingError(fmt.Sprintf("invalid trunc lookup type: %q", lookupType), nil)
	}
	convertedSQL, args := convertSQLToTZ(sqlExpr, params, tzName)
	return fmt.Sprintf("DATE_TRUNC('%s', %s)", unit, convertedSQL), args, nil
}

// TimeTruncSQL returns SQL and parameters for DATE_TRUNC(...)::time on a time/datetime expression.
func (PostgresOperations) TimeTruncSQL(lookupType, sqlExpr string, params []any, tzName string) (string, []any, error) {
	unit := strings.ToLower(lookupType)
	if !truncFormatRe.MatchString(unit) {
		return "", nil, dberr.NewProgrammingError(fmt.Sprintf("invalid trunc lookup type: %q", lookupType), nil)
	}
	convertedSQL, args := convertSQLToTZ(sqlExpr, params, tzName)
	return fmt.Sprintf("DATE_TRUNC('%s', %s)::time", unit, convertedSQL), args, nil
}

// DatetimeCastDateSQL casts a datetime expression to date (after timezone conversion if tzName != "").
func (PostgresOperations) DatetimeCastDateSQL(sqlExpr string, params []any, tzName string) (string, []any, error) {
	convertedSQL, args := convertSQLToTZ(sqlExpr, params, tzName)
	return fmt.Sprintf("(%s)::date", convertedSQL), args, nil
}

// DatetimeCastTimeSQL casts a datetime expression to time (after timezone conversion if tzName != "").
func (PostgresOperations) DatetimeCastTimeSQL(sqlExpr string, params []any, tzName string) (string, []any, error) {
	convertedSQL, args := convertSQLToTZ(sqlExpr, params, tzName)
	return fmt.Sprintf("(%s)::time", convertedSQL), args, nil
}

// RegexLookupSQL builds a PostgreSQL POSIX regex comparison (~ or ~*).
func (PostgresOperations) RegexLookupSQL(lookupType, lhsExpr, rhsExpr string) (string, error) {
	switch lookupType {
	case "regex":
		return fmt.Sprintf("%s ~ %s", lhsExpr, rhsExpr), nil
	case "iregex":
		return fmt.Sprintf("%s ~* %s", lhsExpr, rhsExpr), nil
	default:
		return "", dberr.NewProgrammingError(fmt.Sprintf("unsupported regex lookup type: %q", lookupType), nil)
	}
}

// LookupCast returns PostgreSQL casts needed when string lookups target non-text columns,
// matching Django 5.2's postgresql/operations.py lookup_cast().
func (PostgresOperations) LookupCast(lookupType, internalType string) string {
	switch lookupType {
	case "iexact", "contains", "icontains", "startswith", "istartswith", "endswith", "iendswith", "regex", "iregex":
		if (internalType == "JSONField" || internalType == "ArrayField" || internalType == "HStoreField" || strings.HasSuffix(internalType, "RangeField")) && lookupType == "contains" {
			return "%s"
		}
		switch internalType {
		case "":
			return "%s::text"
		case "GenericIPAddressField":
			return "HOST(%s)"
		case "AutoField", "BigAutoField", "SmallAutoField",
			"IntegerField", "BigIntegerField", "SmallIntegerField",
			"PositiveIntegerField", "PositiveBigIntegerField", "PositiveSmallIntegerField",
			"FloatField", "DecimalField",
			"DateField", "DateTimeField", "TimeField", "UUIDField", "JSONField",
			"ArrayField", "HStoreField",
			"IntegerRangeField", "BigIntegerRangeField", "DecimalRangeField", "DateTimeRangeField", "DateRangeField":
			return "%s::text"
		}
	}
	return "%s"
}

// AdaptDurationValue adapts a Duration to a PostgreSQL interval string literal ("[-]HH:MM:SS[.ffffff]").
func (PostgresOperations) AdaptDurationValue(v types.Duration) (any, error) {
	return formatPGInterval(v), nil
}

func formatPGInterval(v types.Duration) string {
	us := v.Microseconds()
	sign := ""
	if us < 0 {
		sign = "-"
		us = -us
	}
	hours := us / 3_600_000_000
	rem := us % 3_600_000_000
	mins := rem / 60_000_000
	rem = rem % 60_000_000
	secs := rem / 1_000_000
	frac := rem % 1_000_000
	if frac == 0 {
		return fmt.Sprintf("%s%02d:%02d:%02d", sign, hours, mins, secs)
	}
	return fmt.Sprintf("%s%02d:%02d:%02d.%06d", sign, hours, mins, secs, frac)
}

// SQLFlush generates PostgreSQL TRUNCATE statements matching Django 5.2's postgresql/operations.py sql_flush().
func (o PostgresOperations) SQLFlush(tables []string, resetSequences, allowCascade bool) []string {
	if len(tables) == 0 {
		return nil
	}
	quoted := make([]string, len(tables))
	for i, t := range tables {
		quoted[i] = o.QuoteName(t)
	}
	stmt := "TRUNCATE " + strings.Join(quoted, ", ")
	if resetSequences {
		stmt += " RESTART IDENTITY"
	}
	if allowCascade {
		stmt += " CASCADE"
	}
	stmt += ";"
	return []string{stmt}
}

// ComposeSQL renders sqlStr with bound parameters escaped as PostgreSQL literals,
// matching Django 5.2's postgresql/operations.py compose_sql().
func (PostgresOperations) ComposeSQL(sqlStr string, params []any) string {
	if len(params) == 0 {
		return sqlStr
	}
	var out strings.Builder
	idx := 0
	for i := 0; i < len(sqlStr); i++ {
		if sqlStr[i] == '%' && i+1 < len(sqlStr) {
			if sqlStr[i+1] == '%' {
				out.WriteByte('%')
				i++
				continue
			}
			if sqlStr[i+1] == 's' && idx < len(params) {
				out.WriteString(formatPGLiteral(params[idx]))
				idx++
				i++
				continue
			}
		}
		if sqlStr[i] == '?' && idx < len(params) {
			out.WriteString(formatPGLiteral(params[idx]))
			idx++
			continue
		}
		out.WriteByte(sqlStr[i])
	}
	return out.String()
}

// LastExecutedQuery returns ComposeSQL(sqlStr, params).
func (o PostgresOperations) LastExecutedQuery(sqlStr string, params []any) string {
	return o.ComposeSQL(sqlStr, params)
}

func formatPGLiteral(v any) string {
	if v == nil {
		return "NULL"
	}
	switch x := v.(type) {
	case string:
		return "'" + strings.ReplaceAll(x, "'", "''") + "'"
	case bool:
		if x {
			return "true"
		}
		return "false"
	case int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64, float32, float64:
		return fmt.Sprint(x)
	default:
		return "'" + strings.ReplaceAll(fmt.Sprint(x), "'", "''") + "'"
	}
}

var psycopgVerRe = regexp.MustCompile(`^(\d+)\.(\d+)(?:\.(\d+))?`)

// PsycopgVersion parses a psycopg version string into integer tuple components,
// matching django.db.backends.postgresql.base.psycopg_version().
func PsycopgVersion(versionStr string) []int {
	m := psycopgVerRe.FindStringSubmatch(strings.TrimSpace(versionStr))
	if len(m) < 3 {
		return nil
	}
	var out []int
	for _, part := range m[1:] {
		if part == "" {
			continue
		}
		n, err := strconv.Atoi(part)
		if err != nil {
			break
		}
		out = append(out, n)
	}
	return out
}
