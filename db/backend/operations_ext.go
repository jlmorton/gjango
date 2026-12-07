package backend

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/db/types"
)

// ErrRounded is returned by FormatNumber when rounding would occur without decimalPlaces.
var ErrRounded = errors.New("decimal.Rounded")

// TruncateNameHashLen shortens identifier to at most length characters using hashLen
// hex digits of MD5 digest, matching django.db.backends.utils.truncate_name.
func TruncateNameHashLen(identifier string, length, hashLen int) string {
	namespace, name := splitIdentifier(identifier)
	if length <= 0 || len(name) <= length {
		return identifier
	}
	if hashLen <= 0 {
		hashLen = 4
	}
	if length <= hashLen {
		digest := NamesDigestLen(length, name)
		if namespace != "" {
			return namespace + `"."` + digest
		}
		return digest
	}
	digest := NamesDigestLen(hashLen, name)
	truncated := name[:length-hashLen] + digest
	if namespace != "" {
		return namespace + `"."` + truncated
	}
	return truncated
}

// StripQuotes strips surrounding double quotes from a SQL identifier,
// matching django.db.backends.utils.strip_quotes.
func StripQuotes(tableName string) string {
	if len(tableName) >= 2 && tableName[0] == '"' && tableName[len(tableName)-1] == '"' {
		return tableName[1 : len(tableName)-1]
	}
	return tableName
}

// SplitTznameDelta splits a timezone name into (name, sign, offset),
// matching django.db.backends.utils.split_tzname_delta.
func SplitTznameDelta(tzname string) (string, string, string) {
	for _, sign := range []string{"+", "-"} {
		if idx := strings.LastIndex(tzname, sign); idx >= 0 {
			name := tzname[:idx]
			offset := tzname[idx+1:]
			if offset != "" && isValidTimeOffset(offset) {
				if !strings.Contains(offset, ":") {
					offset += ":00"
				}
				return name, sign, offset
			}
		}
	}
	return tzname, "", ""
}

func isValidTimeOffset(s string) bool {
	parts := strings.Split(s, ":")
	if len(parts) < 2 || len(parts) > 3 {
		return false
	}
	for i, p := range parts {
		if len(p) == 0 || len(p) > 2 {
			return false
		}
		var n int
		for j := 0; j < len(p); j++ {
			if p[j] < '0' || p[j] > '9' {
				return false
			}
			n = n*10 + int(p[j]-'0')
		}
		if i == 0 && n > 23 {
			return false
		}
		if i > 0 && n > 59 {
			return false
		}
	}
	return true
}

// FormatNumber formats a Decimal according to maxDigits and decimalPlaces,
// matching django.db.backends.utils.format_number.
func FormatNumber(value *types.Decimal, maxDigits *int, decimalPlaces *int) (string, bool, error) {
	if value == nil {
		return "", false, nil
	}
	v := *value
	if decimalPlaces != nil {
		rounded := v.RoundBank(int32(*decimalPlaces))
		return rounded.StringFixed(int32(*decimalPlaces)), true, nil
	}
	if maxDigits != nil {
		coeff := v.Coefficient().String()
		if len(coeff) > *maxDigits {
			return "", false, fmt.Errorf("%w: %s exceeds max_digits=%d", ErrRounded, v.String(), *maxDigits)
		}
	}
	return v.String(), true, nil
}

// --- Extended BaseOperations methods matching Django 5.2 BaseDatabaseOperations ---

// DeferrableSQL returns "" by default.
func (BaseOperations) DeferrableSQL() string {
	return ""
}

// EndTransactionSQL returns "COMMIT;" or "ROLLBACK;".
func (BaseOperations) EndTransactionSQL(success bool) string {
	if success {
		return "COMMIT;"
	}
	return "ROLLBACK;"
}

// SetTimeZoneSQL returns "" by default.
func (BaseOperations) SetTimeZoneSQL() string {
	return ""
}

// PKDefaultValue returns "DEFAULT".
func (BaseOperations) PKDefaultValue() string {
	return "DEFAULT"
}

// TablespaceSQL returns "" by default.
func (BaseOperations) TablespaceSQL(tablespace string, inline bool) string {
	return ""
}

// SequenceResetByNameSQL returns nil by default.
func (BaseOperations) SequenceResetByNameSQL([]SequenceInfo) []string {
	return nil
}

// AdaptTimeFieldValue adapts a time.Time (or nil) for a TimeField, rejecting tz-aware times.
func (BaseOperations) AdaptTimeFieldValue(v *time.Time) (any, error) {
	if v == nil {
		return nil, nil
	}
	_, offset := v.Zone()
	if v.Location() == time.UTC || offset != 0 || (v.Location() != nil && v.Location().String() != "Local" && v.Location().String() != "") {
		// In Go, time.Time always carries a Location; treat explicit non-local/UTC
		// locations as timezone-aware when caller indicates or non-empty zone name.
		if name, _ := v.Zone(); name != "" {
			return nil, dberr.NewDataError("Django does not support timezone-aware times.", nil)
		}
	}
	return v.Format("15:04:05.999999"), nil
}

// AdaptTimeFieldValueAware explicitly controls whether v is timezone-aware.
func (BaseOperations) AdaptTimeFieldValueAware(v *time.Time, isAware bool) (any, error) {
	if v == nil {
		return nil, nil
	}
	if isAware {
		return nil, dberr.NewDataError("Django does not support timezone-aware times.", nil)
	}
	if ns := v.Nanosecond(); ns == 0 {
		return v.Format("2006-01-02 15:04:05"), nil
	}
	return fmt.Sprintf("%s.%06d", v.Format("2006-01-02 15:04:05"), v.Nanosecond()/1000), nil
}

// AdaptDatetimeFieldValue returns nil when v is nil, or the adapted datetime value.
func (b BaseOperations) AdaptDatetimeFieldValue(v *time.Time) (any, error) {
	if v == nil {
		return nil, nil
	}
	return b.AdaptDatetimeValue(*v)
}

// AdaptUnknownValue adapts Decimal, Date, Time, or arbitrary values to driver values.
func (b BaseOperations) AdaptUnknownValue(v any) (any, error) {
	switch x := v.(type) {
	case types.Decimal:
		return b.AdaptDecimalValue(x, -1, -1)
	case *types.Decimal:
		if x == nil {
			return nil, nil
		}
		return b.AdaptDecimalValue(*x, -1, -1)
	case types.Date:
		return b.AdaptDateValue(x)
	case types.Time:
		return b.AdaptTimeValue(x)
	default:
		return v, nil
	}
}

// DistinctSQL returns NotSupportedError on BaseOperations when DISTINCT ON fields are given.
func (BaseOperations) DistinctSQL(fields []string, params []any) ([]string, []any, error) {
	if len(fields) > 0 {
		return nil, nil, dberr.NewNotSupportedError("DISTINCT ON fields is not supported by this database backend", nil)
	}
	return []string{"DISTINCT"}, nil, nil
}

// SubtractTemporals returns NotSupportedError on BaseOperations.
func (BaseOperations) SubtractTemporals(internalType string, lhs, rhs string) (string, error) {
	return "", dberr.NewNotSupportedError(
		fmt.Sprintf("This backend does not support %s subtraction.", internalType),
		nil,
	)
}

// BulkBatchSize computes the maximum batch size given per-field parameter counts and maxQueryParams.
func BulkBatchSize(fieldParamCounts []int, numObjects int, maxQueryParams int) int {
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
	if totalPerRow <= 0 {
		return numObjects
	}
	if maxQueryParams <= 0 {
		return numObjects
	}
	batch := maxQueryParams / totalPerRow
	if batch < 1 {
		return 1
	}
	return batch
}

// BaseStrictOperations returns NotImplementedError/ErrNotSupported for methods
// that subclasses of BaseDatabaseOperations must implement.
type BaseStrictOperations struct {
	BaseOperations
}

func baseOpNotImpl(name string) error {
	return dberr.NewNotSupportedError(fmt.Sprintf("subclasses of BaseDatabaseOperations may require a %s() method", name), nil)
}

func (BaseStrictOperations) NoLimitValue() (int64, error) {
	return 0, baseOpNotImpl("no_limit_value")
}
func (BaseStrictOperations) QuoteName(string) (string, error) {
	return "", baseOpNotImpl("quote_name")
}
func (BaseStrictOperations) RegexLookup(string) (string, error) {
	return "", baseOpNotImpl("regex_lookup")
}
func (BaseStrictOperations) SQLFlush([]string) ([]string, error) {
	return nil, dberr.NewNotSupportedError("subclasses of BaseDatabaseOperations must provide an sql_flush() method", nil)
}
func (BaseStrictOperations) FormatForDurationArithmetic(any) (string, error) {
	return "", baseOpNotImpl("format_for_duration_arithmetic")
}
func (BaseStrictOperations) DateExtractSQL(string, string, []any) (string, []any, error) {
	return "", nil, baseOpNotImpl("date_extract_sql")
}
func (BaseStrictOperations) TimeExtractSQL(string, string, []any) (string, []any, error) {
	return "", nil, baseOpNotImpl("date_extract_sql")
}
func (BaseStrictOperations) DateTruncSQL(string, string, []any, string) (string, []any, error) {
	return "", nil, baseOpNotImpl("date_trunc_sql")
}
func (BaseStrictOperations) TimeTruncSQL(string, string, []any, string) (string, []any, error) {
	return "", nil, baseOpNotImpl("time_trunc_sql")
}
func (BaseStrictOperations) DatetimeTruncSQL(string, string, []any, string) (string, []any, error) {
	return "", nil, baseOpNotImpl("datetime_trunc_sql")
}
func (BaseStrictOperations) DatetimeCastDateSQL(string, []any, string) (string, []any, error) {
	return "", nil, baseOpNotImpl("datetime_cast_date_sql")
}
func (BaseStrictOperations) DatetimeCastTimeSQL(string, []any, string) (string, []any, error) {
	return "", nil, baseOpNotImpl("datetime_cast_time_sql")
}
func (BaseStrictOperations) DatetimeExtractSQL(string, string, []any, string) (string, []any, error) {
	return "", nil, baseOpNotImpl("datetime_extract_sql")
}

// FieldCastSQLDeprecationWarning is the Django deprecation warning for field_cast_sql().
const FieldCastSQLDeprecationWarning = "DatabaseOperations.field_cast_sql() is deprecated use DatabaseOperations.lookup_cast() instead."

// FieldCastSQLUsageWarning is emitted when custom lookup code calls field_cast_sql().
const FieldCastSQLUsageWarning = "The usage of DatabaseOperations.field_cast_sql() is deprecated. Implement DatabaseOperations.lookup_cast() instead."

// FieldCastSQL returns "%s" and the deprecation warning message.
func (BaseOperations) FieldCastSQL(dbType, internalType string) (string, string) {
	return "%s", FieldCastSQLDeprecationWarning
}
