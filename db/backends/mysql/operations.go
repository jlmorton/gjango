package mysql

import (
	"context"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/db/types"
)

// Compile-time interface satisfaction check.
var _ backend.Operations = MySQLOperations{}

var extractFormatRe = regexp.MustCompile(`^[A-Z_]+$`)

// MySQLOperations implements backend.Operations for MySQL 8.0+, matching Django 5.2.
type MySQLOperations struct {
	backend.BaseOperations
}

// QuoteName quotes a MySQL identifier with backticks, escaping internal backticks as ``.
func (MySQLOperations) QuoteName(name string) string {
	if len(name) >= 2 && name[0] == '`' && name[len(name)-1] == '`' {
		inner := name[1 : len(name)-1]
		if !strings.Contains(strings.ReplaceAll(inner, "``", ""), "`") {
			return name
		}
	}
	return "`" + strings.ReplaceAll(name, "`", "``") + "`"
}

// Placeholder returns "?" for MySQL positional parameters.
func (MySQLOperations) Placeholder(int) string {
	return "?"
}

// SupportsReturning returns false because MySQL does not support INSERT ... RETURNING.
func (MySQLOperations) SupportsReturning() bool {
	return false
}

// LastInsertID retrieves the most recent AUTO_INCREMENT value via SELECT LAST_INSERT_ID().
func (MySQLOperations) LastInsertID(ctx context.Context, exec backend.Executor, tableName, pkColumn string) (int64, error) {
	var id int64
	if err := exec.QueryRowContext(ctx, "SELECT LAST_INSERT_ID()").Scan(&id); err != nil {
		return 0, translateMySQLError(err)
	}
	return id, nil
}

// NoLimitValue returns math.MaxInt64 so LIMIT 9223372036854775807 OFFSET N
// works safely within int64 when OFFSET is specified without LIMIT.
func (MySQLOperations) NoLimitValue() int64 {
	return math.MaxInt64
}

// LimitOffsetSQL builds MySQL's LIMIT/OFFSET clause using NoLimitValue when
// offset > 0 and limit < 0.
func (o MySQLOperations) LimitOffsetSQL(limit, offset int64) string {
	return backend.FormatLimitOffsetSQL(limit, offset, o.NoLimitValue())
}

// ForUpdateSQL builds MySQL's SELECT ... FOR UPDATE locking clause.
func (MySQLOperations) ForUpdateSQL(nowait, skipLocked bool, of []string, _ bool) string {
	parts := []string{"FOR UPDATE"}
	if len(of) > 0 {
		parts = append(parts, "OF "+strings.Join(of, ", "))
	}
	if nowait {
		parts = append(parts, "NOWAIT")
	} else if skipLocked {
		parts = append(parts, "SKIP LOCKED")
	}
	return strings.Join(parts, " ")
}

// RandomFunctionSQL returns "RAND()".
func (MySQLOperations) RandomFunctionSQL() string {
	return "RAND()"
}

// MaxNameLength returns 64, MySQL's maximum identifier length.
func (MySQLOperations) MaxNameLength() int {
	return 64
}

// CastSQL wraps sqlExpr in MySQL's CAST(... AS <target>) expression, translating
// MySQL column types (such as "integer", "varchar(N)", "longtext") into valid
// MySQL CAST target types when needed.
func (MySQLOperations) CastSQL(sqlExpr, dbType string) string {
	return fmt.Sprintf("CAST(%s AS %s)", sqlExpr, mysqlCastType(dbType))
}

func mysqlCastType(dbType string) string {
	trimmed := strings.TrimSpace(dbType)
	lower := strings.ToLower(trimmed)
	switch lower {
	case "integer", "bigint", "smallint", "int", "tinyint", "mediumint",
		"integer auto_increment", "bigint auto_increment", "smallint auto_increment":
		return "SIGNED INTEGER"
	case "integer unsigned", "bigint unsigned", "smallint unsigned":
		return "UNSIGNED INTEGER"
	case "bool", "boolean":
		return "UNSIGNED INTEGER"
	case "longtext", "mediumtext", "tinytext", "text":
		return "CHAR"
	case "longblob", "mediumblob", "tinyblob", "blob":
		return "BINARY"
	case "double precision":
		return "DOUBLE"
	}
	if strings.HasPrefix(lower, "varchar(") && strings.HasSuffix(lower, ")") {
		return "CHAR" + trimmed[len("varchar"):]
	}
	if strings.HasPrefix(lower, "numeric(") && strings.HasSuffix(lower, ")") {
		return "DECIMAL" + trimmed[len("numeric"):]
	}
	return trimmed
}

// RegexLookupSQL builds a MySQL REGEXP_LIKE comparison expression for "regex"
// (case-sensitive) or "iregex" (case-insensitive).
func (MySQLOperations) RegexLookupSQL(lookupType, lhsExpr, rhsExpr string) (string, error) {
	switch lookupType {
	case "regex":
		return fmt.Sprintf("REGEXP_LIKE(%s, %s, 'c')", lhsExpr, rhsExpr), nil
	case "iregex":
		return fmt.Sprintf("REGEXP_LIKE(%s, %s, 'i')", lhsExpr, rhsExpr), nil
	default:
		return "", dberr.NewProgrammingError(fmt.Sprintf("unsupported regex lookup type: %q", lookupType), nil)
	}
}

func prepareTznameDelta(tzName string) string {
	for _, sign := range []string{"+", "-"} {
		if idx := strings.LastIndex(tzName, sign); idx >= 0 {
			offset := tzName[idx+1:]
			if isValidOffset(offset) {
				if !strings.Contains(offset, ":") {
					offset += ":00"
				}
				return sign + offset
			}
		}
	}
	return tzName
}

func isValidOffset(offset string) bool {
	if offset == "" {
		return false
	}
	parts := strings.Split(offset, ":")
	if len(parts) > 3 {
		return false
	}
	for _, p := range parts {
		if p == "" {
			return false
		}
		if _, err := strconv.Atoi(p); err != nil {
			return false
		}
	}
	return true
}

func convertSQLToTZ(sqlExpr string, params []any, tzName string) (string, []any) {
	if tzName != "" && !strings.EqualFold(tzName, "UTC") {
		args := cloneArgs(params, 2)
		args = append(args, "UTC", prepareTznameDelta(tzName))
		return fmt.Sprintf("CONVERT_TZ(%s, ?, ?)", sqlExpr), args
	}
	return sqlExpr, params
}

func cloneArgs(params []any, extraCap int) []any {
	out := make([]any, len(params), len(params)+extraCap)
	copy(out, params)
	return out
}

func concatArgs(a, b []any, extraCap int) []any {
	out := make([]any, 0, len(a)+len(b)+extraCap)
	out = append(out, a...)
	out = append(out, b...)
	return out
}

// DateExtractSQL returns SQL and parameters for extracting lookupType from a date expression.
func (MySQLOperations) DateExtractSQL(lookupType, sqlExpr string, params []any) (string, []any, error) {
	lookup := strings.ToLower(lookupType)
	switch lookup {
	case "week_day":
		return fmt.Sprintf("DAYOFWEEK(%s)", sqlExpr), params, nil
	case "iso_week_day":
		return fmt.Sprintf("WEEKDAY(%s) + 1", sqlExpr), params, nil
	case "week":
		return fmt.Sprintf("WEEK(%s, 3)", sqlExpr), params, nil
	case "iso_year":
		return fmt.Sprintf("TRUNCATE(YEARWEEK(%s, 3), -2) / 100", sqlExpr), params, nil
	default:
		upper := strings.ToUpper(lookup)
		if !extractFormatRe.MatchString(upper) {
			return "", nil, dberr.NewProgrammingError(fmt.Sprintf("invalid extract lookup type: %q", lookupType), nil)
		}
		return fmt.Sprintf("EXTRACT(%s FROM %s)", upper, sqlExpr), params, nil
	}
}

// DatetimeExtractSQL returns SQL and parameters for extracting lookupType from a datetime expression.
func (o MySQLOperations) DatetimeExtractSQL(lookupType, sqlExpr string, params []any, tzName string) (string, []any, error) {
	convertedSQL, convertedParams := convertSQLToTZ(sqlExpr, params, tzName)
	return o.DateExtractSQL(lookupType, convertedSQL, convertedParams)
}

// TimeExtractSQL returns SQL and parameters for extracting lookupType from a time expression.
func (o MySQLOperations) TimeExtractSQL(lookupType, sqlExpr string, params []any) (string, []any, error) {
	return o.DateExtractSQL(lookupType, sqlExpr, params)
}

// DateTruncSQL returns SQL and parameters for truncating a date expression to lookupType.
func (MySQLOperations) DateTruncSQL(lookupType, sqlExpr string, params []any, tzName string) (string, []any, error) {
	convertedSQL, convertedParams := convertSQLToTZ(sqlExpr, params, tzName)
	switch strings.ToLower(lookupType) {
	case "year":
		return fmt.Sprintf("CAST(DATE_FORMAT(%s, ?) AS DATE)", convertedSQL), append(cloneArgs(convertedParams, 1), "%Y-01-01"), nil
	case "month":
		return fmt.Sprintf("CAST(DATE_FORMAT(%s, ?) AS DATE)", convertedSQL), append(cloneArgs(convertedParams, 1), "%Y-%m-01"), nil
	case "quarter":
		return fmt.Sprintf("MAKEDATE(YEAR(%s), 1) + INTERVAL QUARTER(%s) QUARTER - INTERVAL 1 QUARTER", convertedSQL, convertedSQL), concatArgs(convertedParams, convertedParams, 0), nil
	case "week":
		return fmt.Sprintf("DATE_SUB(%s, INTERVAL WEEKDAY(%s) DAY)", convertedSQL, convertedSQL), concatArgs(convertedParams, convertedParams, 0), nil
	default:
		return fmt.Sprintf("DATE(%s)", convertedSQL), convertedParams, nil
	}
}

// DatetimeTruncSQL returns SQL and parameters for truncating a datetime expression to lookupType.
func (MySQLOperations) DatetimeTruncSQL(lookupType, sqlExpr string, params []any, tzName string) (string, []any, error) {
	convertedSQL, convertedParams := convertSQLToTZ(sqlExpr, params, tzName)
	switch strings.ToLower(lookupType) {
	case "quarter":
		return fmt.Sprintf("CAST(DATE_FORMAT(MAKEDATE(YEAR(%s), 1) + INTERVAL QUARTER(%s) QUARTER - INTERVAL 1 QUARTER, ?) AS DATETIME)", convertedSQL, convertedSQL),
			append(concatArgs(convertedParams, convertedParams, 1), "%Y-%m-01 00:00:00"), nil
	case "week":
		return fmt.Sprintf("CAST(DATE_FORMAT(DATE_SUB(%s, INTERVAL WEEKDAY(%s) DAY), ?) AS DATETIME)", convertedSQL, convertedSQL),
			append(concatArgs(convertedParams, convertedParams, 1), "%Y-%m-%d 00:00:00"), nil
	case "year":
		return fmt.Sprintf("CAST(DATE_FORMAT(%s, ?) AS DATETIME)", convertedSQL), append(cloneArgs(convertedParams, 1), "%Y-01-01 00:00:00"), nil
	case "month":
		return fmt.Sprintf("CAST(DATE_FORMAT(%s, ?) AS DATETIME)", convertedSQL), append(cloneArgs(convertedParams, 1), "%Y-%m-01 00:00:00"), nil
	case "day":
		return fmt.Sprintf("CAST(DATE_FORMAT(%s, ?) AS DATETIME)", convertedSQL), append(cloneArgs(convertedParams, 1), "%Y-%m-%d 00:00:00"), nil
	case "hour":
		return fmt.Sprintf("CAST(DATE_FORMAT(%s, ?) AS DATETIME)", convertedSQL), append(cloneArgs(convertedParams, 1), "%Y-%m-%d %H:00:00"), nil
	case "minute":
		return fmt.Sprintf("CAST(DATE_FORMAT(%s, ?) AS DATETIME)", convertedSQL), append(cloneArgs(convertedParams, 1), "%Y-%m-%d %H:%i:00"), nil
	case "second":
		return fmt.Sprintf("CAST(DATE_FORMAT(%s, ?) AS DATETIME)", convertedSQL), append(cloneArgs(convertedParams, 1), "%Y-%m-%d %H:%i:%s"), nil
	default:
		return convertedSQL, convertedParams, nil
	}
}

// TimeTruncSQL returns SQL and parameters for truncating a time expression to lookupType.
func (MySQLOperations) TimeTruncSQL(lookupType, sqlExpr string, params []any, tzName string) (string, []any, error) {
	convertedSQL, convertedParams := convertSQLToTZ(sqlExpr, params, tzName)
	switch strings.ToLower(lookupType) {
	case "hour":
		return fmt.Sprintf("CAST(DATE_FORMAT(%s, ?) AS TIME)", convertedSQL), append(cloneArgs(convertedParams, 1), "%H:00:00"), nil
	case "minute":
		return fmt.Sprintf("CAST(DATE_FORMAT(%s, ?) AS TIME)", convertedSQL), append(cloneArgs(convertedParams, 1), "%H:%i:00"), nil
	case "second":
		return fmt.Sprintf("CAST(DATE_FORMAT(%s, ?) AS TIME)", convertedSQL), append(cloneArgs(convertedParams, 1), "%H:%i:%s"), nil
	default:
		return fmt.Sprintf("TIME(%s)", convertedSQL), convertedParams, nil
	}
}

// DatetimeCastDateSQL casts a datetime expression to a MySQL DATE.
func (MySQLOperations) DatetimeCastDateSQL(sqlExpr string, params []any, tzName string) (string, []any, error) {
	convertedSQL, convertedParams := convertSQLToTZ(sqlExpr, params, tzName)
	return fmt.Sprintf("DATE(%s)", convertedSQL), convertedParams, nil
}

// DatetimeCastTimeSQL casts a datetime expression to a MySQL TIME.
func (MySQLOperations) DatetimeCastTimeSQL(sqlExpr string, params []any, tzName string) (string, []any, error) {
	convertedSQL, convertedParams := convertSQLToTZ(sqlExpr, params, tzName)
	return fmt.Sprintf("TIME(%s)", convertedSQL), convertedParams, nil
}

// AdaptDatetimeValue formats a time.Time in UTC as "2006-01-02 15:04:05.000000"
// for MySQL DATETIME(6) columns.
func (MySQLOperations) AdaptDatetimeValue(v time.Time) (any, error) {
	return v.UTC().Format("2006-01-02 15:04:05.000000"), nil
}

// AdaptTimeValue formats a types.Time with microsecond precision ("15:04:05.000000")
// matching Django's MySQL time adapter.
func (MySQLOperations) AdaptTimeValue(v types.Time) (any, error) {
	return fmt.Sprintf("%02d:%02d:%02d.%06d", v.Hour, v.Minute, v.Second, v.Microsecond), nil
}

// AdaptUUIDValue formats a UUID as a 32-character lowercase hex string without hyphens,
// matching Django's char(32) UUIDField storage on MySQL.
func (MySQLOperations) AdaptUUIDValue(v types.UUID) (any, error) {
	return types.UUIDCompact(v), nil
}

// SQLFlush returns the SQL statements required to truncate the given tables
// and optionally reset their sequences (AUTO_INCREMENT).
func (o MySQLOperations) SQLFlush(tables []string, resetSequences bool) []string {
	if len(tables) == 0 {
		return nil
	}
	stmts := []string{"SET FOREIGN_KEY_CHECKS = 0;"}
	if resetSequences {
		for _, t := range tables {
			stmts = append(stmts, fmt.Sprintf("TRUNCATE %s;", o.QuoteName(t)))
		}
	} else {
		for _, t := range tables {
			stmts = append(stmts, fmt.Sprintf("DELETE FROM %s;", o.QuoteName(t)))
		}
	}
	stmts = append(stmts, "SET FOREIGN_KEY_CHECKS = 1;")
	return stmts
}

