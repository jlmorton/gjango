package sqlite3

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/db/types"
)

// Compile-time interface satisfaction check.
var _ backend.Operations = SQLiteOperations{}

// SQLiteOperations implements backend.Operations for SQLite3, matching Django 5.2.
type SQLiteOperations struct {
	backend.BaseOperations
}

// QuoteName quotes a SQLite identifier with double quotes, escaping internal quotes.
func (SQLiteOperations) QuoteName(name string) string {
	if len(name) >= 2 && name[0] == '"' && name[len(name)-1] == '"' {
		inner := name[1 : len(name)-1]
		if !strings.Contains(strings.ReplaceAll(inner, `""`, ""), `"`) {
			return name
		}
	}
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

// Placeholder returns "?" for SQLite positional parameters.
func (SQLiteOperations) Placeholder(int) string {
	return "?"
}

// SupportsReturning returns true (SQLite 3.35+ supports INSERT ... RETURNING).
func (SQLiteOperations) SupportsReturning() bool {
	return true
}

// LastInsertID returns last_insert_rowid() from the connection.
func (SQLiteOperations) LastInsertID(ctx context.Context, exec backend.Executor, tableName, pkColumn string) (int64, error) {
	var id int64
	if err := exec.QueryRowContext(ctx, "SELECT last_insert_rowid()").Scan(&id); err != nil {
		return 0, translateSQLiteError(err)
	}
	return id, nil
}

// NoLimitValue returns -1, SQLite's sentinel for unlimited rows when OFFSET is used.
func (SQLiteOperations) NoLimitValue() int64 {
	return -1
}

// LimitOffsetSQL builds SQLite's LIMIT/OFFSET clause, emitting "LIMIT -1 OFFSET N"
// when offset > 0 and limit < 0 because SQLite forbids OFFSET without LIMIT.
func (SQLiteOperations) LimitOffsetSQL(limit, offset int64) string {
	switch {
	case limit >= 0 && offset > 0:
		return fmt.Sprintf("LIMIT %d OFFSET %d", limit, offset)
	case limit >= 0:
		return fmt.Sprintf("LIMIT %d", limit)
	case offset > 0:
		return fmt.Sprintf("LIMIT -1 OFFSET %d", offset)
	default:
		return ""
	}
}

// ForUpdateSQL returns "" because SQLite does not support SELECT ... FOR UPDATE.
func (SQLiteOperations) ForUpdateSQL(bool, bool, []string, bool) string {
	return ""
}

// RandomFunctionSQL returns "RAND()", the Django-registered [0, 1) float PRNG.
func (SQLiteOperations) RandomFunctionSQL() string {
	return "RAND()"
}

func convertTznamesToSQL(tzName string) (any, any) {
	if tzName != "" {
		if tz, connTz, ok := strings.Cut(tzName, "@"); ok {
			return tz, connTz
		}
		return tzName, "UTC"
	}
	return nil, nil
}

// DateExtractSQL returns SQL and parameters for django_date_extract(lookupType, sqlExpr).
func (SQLiteOperations) DateExtractSQL(lookupType, sqlExpr string, params []any) (string, []any, error) {
	args := make([]any, 0, 1+len(params))
	args = append(args, strings.ToLower(lookupType))
	args = append(args, params...)
	return fmt.Sprintf("django_date_extract(?, %s)", sqlExpr), args, nil
}

// DatetimeExtractSQL returns SQL and parameters for django_datetime_extract.
func (SQLiteOperations) DatetimeExtractSQL(lookupType, sqlExpr string, params []any, tzName string) (string, []any, error) {
	tz, connTz := convertTznamesToSQL(tzName)
	args := make([]any, 0, 3+len(params))
	args = append(args, strings.ToLower(lookupType))
	args = append(args, params...)
	args = append(args, tz, connTz)
	return fmt.Sprintf("django_datetime_extract(?, %s, ?, ?)", sqlExpr), args, nil
}

// TimeExtractSQL returns SQL and parameters for django_time_extract.
func (SQLiteOperations) TimeExtractSQL(lookupType, sqlExpr string, params []any) (string, []any, error) {
	args := make([]any, 0, 1+len(params))
	args = append(args, strings.ToLower(lookupType))
	args = append(args, params...)
	return fmt.Sprintf("django_time_extract(?, %s)", sqlExpr), args, nil
}

// DateTruncSQL returns SQL and parameters for django_date_trunc.
func (SQLiteOperations) DateTruncSQL(lookupType, sqlExpr string, params []any, tzName string) (string, []any, error) {
	tz, connTz := convertTznamesToSQL(tzName)
	args := make([]any, 0, 3+len(params))
	args = append(args, strings.ToLower(lookupType))
	args = append(args, params...)
	args = append(args, tz, connTz)
	return fmt.Sprintf("django_date_trunc(?, %s, ?, ?)", sqlExpr), args, nil
}

// DatetimeTruncSQL returns SQL and parameters for django_datetime_trunc.
func (SQLiteOperations) DatetimeTruncSQL(lookupType, sqlExpr string, params []any, tzName string) (string, []any, error) {
	tz, connTz := convertTznamesToSQL(tzName)
	args := make([]any, 0, 3+len(params))
	args = append(args, strings.ToLower(lookupType))
	args = append(args, params...)
	args = append(args, tz, connTz)
	return fmt.Sprintf("django_datetime_trunc(?, %s, ?, ?)", sqlExpr), args, nil
}

// TimeTruncSQL returns SQL and parameters for django_time_trunc.
func (SQLiteOperations) TimeTruncSQL(lookupType, sqlExpr string, params []any, tzName string) (string, []any, error) {
	tz, connTz := convertTznamesToSQL(tzName)
	args := make([]any, 0, 3+len(params))
	args = append(args, strings.ToLower(lookupType))
	args = append(args, params...)
	args = append(args, tz, connTz)
	return fmt.Sprintf("django_time_trunc(?, %s, ?, ?)", sqlExpr), args, nil
}

// DatetimeCastDateSQL returns SQL and parameters for django_datetime_cast_date.
func (SQLiteOperations) DatetimeCastDateSQL(sqlExpr string, params []any, tzName string) (string, []any, error) {
	tz, connTz := convertTznamesToSQL(tzName)
	args := make([]any, 0, 2+len(params))
	args = append(args, params...)
	args = append(args, tz, connTz)
	return fmt.Sprintf("django_datetime_cast_date(%s, ?, ?)", sqlExpr), args, nil
}

// DatetimeCastTimeSQL returns SQL and parameters for django_datetime_cast_time.
func (SQLiteOperations) DatetimeCastTimeSQL(sqlExpr string, params []any, tzName string) (string, []any, error) {
	tz, connTz := convertTznamesToSQL(tzName)
	args := make([]any, 0, 2+len(params))
	args = append(args, params...)
	args = append(args, tz, connTz)
	return fmt.Sprintf("django_datetime_cast_time(%s, ?, ?)", sqlExpr), args, nil
}

// RegexLookupSQL builds a SQLite REGEXP comparison expression.
func (SQLiteOperations) RegexLookupSQL(lookupType, lhsExpr, rhsExpr string) (string, error) {
	switch lookupType {
	case "regex":
		return fmt.Sprintf("%s REGEXP %s", lhsExpr, rhsExpr), nil
	case "iregex":
		return fmt.Sprintf("%s REGEXP '(?i)' || %s", lhsExpr, rhsExpr), nil
	default:
		return "", dberr.NewProgrammingError(fmt.Sprintf("unsupported regex lookup type: %q", lookupType), nil)
	}
}

// AdaptDatetimeValue formats a time.Time in UTC using Django's SQLite wire format:
// "2006-01-02 15:04:05" when microseconds == 0, or "2006-01-02 15:04:05.000000" otherwise.
func (SQLiteOperations) AdaptDatetimeValue(v time.Time) (any, error) {
	utc := v.UTC()
	us := utc.Nanosecond() / 1000
	if us == 0 {
		return utc.Format("2006-01-02 15:04:05"), nil
	}
	return fmt.Sprintf("%s.%06d", utc.Format("2006-01-02 15:04:05"), us), nil
}

// AdaptUUIDValue formats a UUID as a 32-character lowercase hex string without hyphens,
// matching Django's char(32) UUIDField storage on SQLite.
func (SQLiteOperations) AdaptUUIDValue(v types.UUID) (any, error) {
	return types.UUIDCompact(v), nil
}

// SQLFlush generates SQLite DELETE statements and optional sqlite_sequence resets,
// matching Django 5.2's sqlite3/operations.py sql_flush().
func (o SQLiteOperations) SQLFlush(tables []string, resetSequences bool, cascadeTables ...string) []string {
	if len(tables) == 0 && len(cascadeTables) == 0 {
		return nil
	}
	seen := make(map[string]bool)
	var allTables []string
	for _, t := range tables {
		if !seen[t] {
			seen[t] = true
			allTables = append(allTables, t)
		}
	}
	for _, t := range cascadeTables {
		if !seen[t] {
			seen[t] = true
			allTables = append(allTables, t)
		}
	}
	stmts := make([]string, 0, len(allTables)+1)
	for _, t := range allTables {
		stmts = append(stmts, fmt.Sprintf("DELETE FROM %s;", o.QuoteName(t)))
	}
	if resetSequences && len(allTables) > 0 {
		quotedNames := make([]string, len(allTables))
		for i, t := range allTables {
			quotedNames[i] = "'" + strings.ReplaceAll(t, "'", "''") + "'"
		}
		stmts = append(stmts, fmt.Sprintf(
			`UPDATE "sqlite_sequence" SET "seq" = 0 WHERE "name" IN (%s);`,
			strings.Join(quotedNames, ", "),
		))
	}
	return stmts
}

// LastExecutedQuery interpolates params into sqlStr for debug logging on SQLite,
// avoiding SQLite's MAX_VARIABLE_NUMBER/MAX_COLUMN limit by formatting client-side.
func (SQLiteOperations) LastExecutedQuery(sqlStr string, params []any) string {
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
				out.WriteString(formatSQLiteParam(params[idx]))
				idx++
				i++
				continue
			}
		}
		if sqlStr[i] == '?' && idx < len(params) {
			out.WriteString(formatSQLiteParam(params[idx]))
			idx++
			continue
		}
		out.WriteByte(sqlStr[i])
	}
	return out.String()
}

func formatSQLiteParam(v any) string {
	if v == nil {
		return "NULL"
	}
	switch x := v.(type) {
	case string:
		return "'" + strings.ReplaceAll(x, "'", "''") + "'"
	case bool:
		if x {
			return "1"
		}
		return "0"
	case int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64, float32, float64:
		return fmt.Sprint(x)
	default:
		return "'" + strings.ReplaceAll(fmt.Sprint(x), "'", "''") + "'"
	}
}

// BulkBatchSize returns the maximum number of rows per SQLite batch insert,
// capped at 500 for single-field inserts or MaxQueryParams()/numFields otherwise.
func (SQLiteOperations) BulkBatchSize(fieldParamCounts []int, numObjects int) int {
	if len(fieldParamCounts) == 0 {
		if numObjects == 0 {
			return 0
		}
		return numObjects
	}
	totalPerRow := 0
	for _, c := range fieldParamCounts {
		if c <= 0 {
			c = 1
		}
		totalPerRow += c
	}
	if len(fieldParamCounts) == 1 && totalPerRow == 1 {
		return 500
	}
	const maxQueryParams = 999
	batch := maxQueryParams / totalPerRow
	if batch < 1 {
		return 1
	}
	return batch
}

// CheckDistinctAggregateSupport rejects DISTINCT on multi-argument SQLite aggregates.
func (SQLiteOperations) CheckDistinctAggregateSupport(numSourceExprs int, distinct bool) error {
	if distinct && numSourceExprs > 1 {
		return dberr.NewNotSupportedError(
			"SQLite doesn't support DISTINCT on aggregate functions accepting multiple arguments.",
			nil,
		)
	}
	return nil
}
