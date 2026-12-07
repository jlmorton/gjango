// Package backend defines the database backend Service Provider Interface (SPI)
// for gjango, modeled on Django 5.2's django.db.backends.base.
//
// This package depends only on the Go standard library, db/dberr, and db/types.
// It must never import orm or driver-specific packages.
package backend

import (
	"context"
	"crypto/md5"
	"database/sql"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/db/types"
)

// Executor abstracts query execution over *sql.DB, *sql.Conn, *sql.Tx, or conn.DB.
type Executor interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// Backend is the top-level SPI implemented by SQLite3, PostgreSQL, MySQL, and
// custom database backends.
type Backend interface {
	// Vendor returns the lowercase vendor identifier (e.g. "sqlite", "postgresql", "mysql").
	Vendor() string
	// DisplayName returns the human-readable backend name (e.g. "SQLite", "PostgreSQL", "MySQL").
	DisplayName() string
	// Open opens and configures a *sql.DB pool for the given DSN.
	Open(dsn string) (*sql.DB, error)
	// Operations returns the SQL generation and value adaptation operations for this backend.
	Operations() Operations
	// Features returns the capability flags for this backend.
	Features() Features
	// SchemaEditor constructs a SchemaEditor bound to exec.
	SchemaEditor(exec Executor) SchemaEditor
	// Introspection constructs an Introspection helper bound to exec.
	Introspection(exec Executor) Introspection
	// TranslateError maps a driver-level error into the dberr exception hierarchy.
	// If err is nil, TranslateError returns nil.
	TranslateError(err error) error
}

// Operations encapsulates backend-specific SQL syntax generation and value adaptation,
// matching Django 5.2's BaseDatabaseOperations.
type Operations interface {
	// QuoteName quotes a SQL identifier (table, column, index, constraint).
	QuoteName(name string) string
	// Placeholder returns the parameter placeholder for 1-based parameter index (e.g. "$1" or "?").
	Placeholder(index int) string
	// SupportsReturning reports whether INSERT ... RETURNING is supported.
	SupportsReturning() bool
	// LastInsertID retrieves the primary key of the most recently inserted row.
	LastInsertID(ctx context.Context, exec Executor, tableName, pkColumn string) (int64, error)
	// LimitOffsetSQL builds the LIMIT / OFFSET clause. A negative limit means no limit.
	LimitOffsetSQL(limit, offset int64) string
	// ForUpdateSQL builds the SELECT ... FOR UPDATE locking clause.
	ForUpdateSQL(nowait, skipLocked bool, of []string, noKey bool) string
	// SavepointCreateSQL returns the SQL statement to create savepoint sid.
	SavepointCreateSQL(sid string) string
	// SavepointReleaseSQL returns the SQL statement to release/commit savepoint sid.
	SavepointReleaseSQL(sid string) string
	// SavepointRollbackSQL returns the SQL statement to roll back to savepoint sid.
	SavepointRollbackSQL(sid string) string
	// DateExtractSQL returns SQL and parameters for extracting lookupType from a date expression.
	DateExtractSQL(lookupType, sqlExpr string, params []any) (string, []any, error)
	// DatetimeExtractSQL returns SQL and parameters for extracting lookupType from a datetime expression.
	DatetimeExtractSQL(lookupType, sqlExpr string, params []any, tzName string) (string, []any, error)
	// TimeExtractSQL returns SQL and parameters for extracting lookupType from a time expression.
	TimeExtractSQL(lookupType, sqlExpr string, params []any) (string, []any, error)
	// DateTruncSQL returns SQL and parameters for truncating a date expression to lookupType.
	DateTruncSQL(lookupType, sqlExpr string, params []any, tzName string) (string, []any, error)
	// DatetimeTruncSQL returns SQL and parameters for truncating a datetime expression to lookupType.
	DatetimeTruncSQL(lookupType, sqlExpr string, params []any, tzName string) (string, []any, error)
	// TimeTruncSQL returns SQL and parameters for truncating a time expression to lookupType.
	TimeTruncSQL(lookupType, sqlExpr string, params []any, tzName string) (string, []any, error)
	// DatetimeCastDateSQL casts a datetime expression to a date in tzName.
	DatetimeCastDateSQL(sqlExpr string, params []any, tzName string) (string, []any, error)
	// DatetimeCastTimeSQL casts a datetime expression to a time in tzName.
	DatetimeCastTimeSQL(sqlExpr string, params []any, tzName string) (string, []any, error)
	// CastSQL wraps sqlExpr in a CAST(... AS dbType) expression.
	CastSQL(sqlExpr, dbType string) string
	// RegexLookupSQL builds a regex comparison expression for lookupType ("regex" or "iregex").
	RegexLookupSQL(lookupType, lhsExpr, rhsExpr string) (string, error)
	// LookupCast returns a printf-style format template (e.g. "%s::text", "HOST(%s)", or "%s")
	// applied to the LHS expression when performing string-oriented lookups.
	LookupCast(lookupType, internalType string) string
	// AdaptDateValue adapts a civil Date to a driver parameter value.
	AdaptDateValue(v types.Date) (any, error)
	// AdaptDatetimeValue adapts a time.Time to a driver parameter value.
	AdaptDatetimeValue(v time.Time) (any, error)
	// AdaptTimeValue adapts a Time to a driver parameter value.
	AdaptTimeValue(v types.Time) (any, error)
	// AdaptDurationValue adapts a Duration to a driver parameter value.
	AdaptDurationValue(v types.Duration) (any, error)
	// AdaptUUIDValue adapts a UUID to a driver parameter value.
	AdaptUUIDValue(v types.UUID) (any, error)
	// AdaptDecimalValue adapts a Decimal to a driver parameter value.
	AdaptDecimalValue(v types.Decimal, maxDigits, decimalPlaces int) (any, error)
	// FormatForLike escapes wildcard characters in value for SQL LIKE queries.
	FormatForLike(value string) string
	// RandomFunctionSQL returns the SQL function call for a random float in [0, 1).
	RandomFunctionSQL() string
	// NoLimitValue returns the sentinel limit value used when OFFSET is specified without LIMIT,
	// or -1 when no artificial limit is needed.
	NoLimitValue() int64
	// MaxNameLength returns the maximum identifier length, or 0 if effectively unlimited.
	MaxNameLength() int
	// TruncateName shortens identifier to at most length characters using a deterministic hash suffix.
	TruncateName(identifier string, length int) string
}

// BaseOperations provides sensible Django 5.2 default implementations of shared
// Operations methods that concrete backends may embed and override.
type BaseOperations struct{}

// FormatForLike escapes '\', '%', and '_' with backslashes, matching Django's prep_for_like_query.
func (BaseOperations) FormatForLike(value string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return r.Replace(value)
}

// RandomFunctionSQL returns "RANDOM()" by default.
func (BaseOperations) RandomFunctionSQL() string {
	return "RANDOM()"
}

// NoLimitValue returns -1 by default (no artificial limit required).
func (BaseOperations) NoLimitValue() int64 {
	return -1
}

// MaxNameLength returns 0 by default (unlimited).
func (BaseOperations) MaxNameLength() int {
	return 0
}

// SupportsReturning returns false by default.
func (BaseOperations) SupportsReturning() bool {
	return false
}

// CastSQL returns a standard SQL CAST expression.
func (BaseOperations) CastSQL(sqlExpr, dbType string) string {
	return fmt.Sprintf("CAST(%s AS %s)", sqlExpr, dbType)
}

// LookupCast returns "%s" by default (no LHS cast required).
func (BaseOperations) LookupCast(string, string) string {
	return "%s"
}

// LimitOffsetSQL builds a standard SQL LIMIT/OFFSET clause.
// If limit < 0 and offset > 0 and noLimit > 0, noLimit is used as the LIMIT value.
func (b BaseOperations) LimitOffsetSQL(limit, offset int64) string {
	return FormatLimitOffsetSQL(limit, offset, b.NoLimitValue())
}

// FormatLimitOffsetSQL formats LIMIT and OFFSET using the provided noLimit sentinel.
func FormatLimitOffsetSQL(limit, offset, noLimit int64) string {
	var parts []string
	if limit >= 0 {
		parts = append(parts, fmt.Sprintf("LIMIT %d", limit))
	} else if offset > 0 && noLimit >= 0 {
		parts = append(parts, fmt.Sprintf("LIMIT %d", noLimit))
	}
	if offset > 0 {
		parts = append(parts, fmt.Sprintf("OFFSET %d", offset))
	}
	return strings.Join(parts, " ")
}

// ForUpdateSQL builds a standard FOR UPDATE clause.
func (BaseOperations) ForUpdateSQL(nowait, skipLocked bool, of []string, noKey bool) string {
	clause := "FOR UPDATE"
	if noKey {
		clause = "FOR NO KEY UPDATE"
	}
	var parts []string
	parts = append(parts, clause)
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

// SavepointCreateSQL returns "SAVEPOINT <sid>".
func (BaseOperations) SavepointCreateSQL(sid string) string {
	return "SAVEPOINT " + sid
}

// SavepointReleaseSQL returns "RELEASE SAVEPOINT <sid>".
func (BaseOperations) SavepointReleaseSQL(sid string) string {
	return "RELEASE SAVEPOINT " + sid
}

// SavepointRollbackSQL returns "ROLLBACK TO SAVEPOINT <sid>".
func (BaseOperations) SavepointRollbackSQL(sid string) string {
	return "ROLLBACK TO SAVEPOINT " + sid
}

// AdaptDateValue formats a Date as YYYY-MM-DD by default.
func (BaseOperations) AdaptDateValue(v types.Date) (any, error) {
	if v.IsZero() {
		return nil, dberr.NewDataError("cannot adapt zero Date value", nil)
	}
	return v.String(), nil
}

// AdaptDatetimeValue returns the UTC time.Time by default.
func (BaseOperations) AdaptDatetimeValue(v time.Time) (any, error) {
	return v, nil
}

// AdaptTimeValue formats a Time as HH:MM:SS[.ffffff] by default.
func (BaseOperations) AdaptTimeValue(v types.Time) (any, error) {
	return v.String(), nil
}

// AdaptDurationValue converts Duration to int64 microseconds by default.
func (BaseOperations) AdaptDurationValue(v types.Duration) (any, error) {
	return v.Microseconds(), nil
}

// AdaptUUIDValue formats UUID as hyphenated string by default.
func (BaseOperations) AdaptUUIDValue(v types.UUID) (any, error) {
	return v.String(), nil
}

// AdaptDecimalValue formats Decimal according to decimalPlaces by default.
func (BaseOperations) AdaptDecimalValue(v types.Decimal, maxDigits, decimalPlaces int) (any, error) {
	if decimalPlaces >= 0 {
		return v.StringFixed(int32(decimalPlaces)), nil
	}
	return v.String(), nil
}

// TruncateName shortens identifier to at most length characters using a 4-hex-digit
// MD5 digest suffix, matching Django's django.db.backends.utils.truncate_name.
func (BaseOperations) TruncateName(identifier string, length int) string {
	namespace, name := splitIdentifier(identifier)
	if length <= 0 || len(name) <= length {
		return identifier
	}
	const hashLen = 4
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

// NamesDigest generates a repeatable lowercase hex digest of length characters
// matching Django's django.db.backends.utils.names_digest.
func NamesDigest(parts ...string) string {
	h := md5.New()
	for _, p := range parts {
		_, _ = h.Write([]byte(p))
	}
	return hex.EncodeToString(h.Sum(nil))
}

// NamesDigestLen returns the first length hex characters of NamesDigest(args...).
func NamesDigestLen(length int, parts ...string) string {
	d := NamesDigest(parts...)
	if length >= len(d) {
		return d
	}
	if length <= 0 {
		return ""
	}
	return d[:length]
}

// SplitIdentifier splits an optionally schema-qualified identifier such as
// `"schema"."table"` into (schema, table).
func SplitIdentifier(identifier string) (string, string) {
	if idx := strings.Index(identifier, `"."`); idx >= 0 {
		ns := strings.Trim(identifier[:idx], `"`)
		name := strings.Trim(identifier[idx+3:], `"`)
		return ns, name
	}
	return "", strings.Trim(identifier, `"`)
}

func splitIdentifier(identifier string) (string, string) {
	return SplitIdentifier(identifier)
}

// CreateIndexName generates a deterministic index/constraint name matching Django 5.2's
// BaseDatabaseSchemaEditor._create_index_name.
func CreateIndexName(ops Operations, tableName string, columnNames []string, suffix string) string {
	_, tbl := splitIdentifier(tableName)
	hashParts := make([]string, 0, 1+len(columnNames))
	hashParts = append(hashParts, tbl)
	hashParts = append(hashParts, columnNames...)
	hashSuffixPart := NamesDigestLen(8, hashParts...) + suffix

	maxLength := 200
	if ops != nil && ops.MaxNameLength() > 0 {
		maxLength = ops.MaxNameLength()
	}

	colsJoined := strings.Join(columnNames, "_")
	indexName := fmt.Sprintf("%s_%s_%s", tbl, colsJoined, hashSuffixPart)
	if len(indexName) <= maxLength {
		return indexName
	}
	if len(hashSuffixPart) > maxLength/3 {
		hashSuffixPart = hashSuffixPart[:maxLength/3]
	}
	otherLength := (maxLength-len(hashSuffixPart))/2 - 1
	if otherLength < 0 {
		otherLength = 0
	}
	if len(tbl) > otherLength {
		tbl = tbl[:otherLength]
	}
	if len(colsJoined) > otherLength {
		colsJoined = colsJoined[:otherLength]
	}
	indexName = fmt.Sprintf("%s_%s_%s", tbl, colsJoined, hashSuffixPart)
	if len(indexName) > 0 && (indexName[0] == '_' || (indexName[0] >= '0' && indexName[0] <= '9')) {
		indexName = "D" + indexName[:len(indexName)-1]
	}
	return indexName
}

// Features exposes backend capabilities matching Django 5.2's BaseDatabaseFeatures.
type Features interface {
	CanReturnColumnsFromBulkInsert() bool
	CanReturnColumnsFromInsert() bool
	CanReturnRowsFromInsert() bool
	SupportsTransactions() bool
	UsesSavepoints() bool
	CanReleaseSavepoints() bool
	SupportsMicrosecondPrecision() bool
	SupportsTimezones() bool
	IgnoresNullsInUniqueConstraints() bool
	SupportsNullsDistinctUniqueConstraints() bool
	SupportsPartialIndexes() bool
	SupportsExpressionIndexes() bool
	SupportsDeferrableUniqueConstraints() bool
	SupportsJSONField() bool
	HasNativeJSONField() bool
	SupportsJSONFieldContains() bool
	HasJSONOperators() bool
	JSONKeyContainsListMatchingRequiresList() bool
	HasNativeUUIDField() bool
	HasNativeDurationField() bool
	SupportsReturningOnUpdate() bool
	SupportsSelectForUpdate() bool
	SupportsSelectForUpdateNowait() bool
	SupportsSelectForUpdateSkipLocked() bool
	SupportsSelectForUpdateOf() bool
	SupportsSelectForUpdateWithLimit() bool
	SupportsNullsOrder() bool
	NullsOrderLargest() bool
	OrderByNullsFirst() bool
	RequiresExplicitNullOrderingWhenGrouping() bool
	GreatestLeastIgnoresNulls() bool
	SupportsCompositePrimaryKeys() bool
	SupportsGeneratedColumns() bool
	SupportsStoredGeneratedColumns() bool
	SupportsVirtualGeneratedColumns() bool
	HasBulkInsert() bool
	SupportsIgnoreConflicts() bool
	SupportsUpdateConflicts() bool
	SupportsUpdateConflictsWithTarget() bool
	AllowsMultipleConstraintsOnSameFields() bool
	SupportsForeignKeys() bool
	CanCreateInlineFK() bool
	CanRollbackDDL() bool
	SupportsCombinedAlters() bool
	CanRenameIndex() bool
	IndexesForeignKeys() bool
	SupportsColumnCheckConstraints() bool
	SupportsTableCheckConstraints() bool
	RequiresLiteralDefaults() bool
	SupportsExpressionDefaults() bool
	SupportsDefaultKeywordInInsert() bool
	SupportsDefaultKeywordInBulkInsert() bool
	InterpretsEmptyStringsAsNulls() bool
	SupportsTemporalSubtraction() bool
	SupportsOverClause() bool
	SupportsWindowQualify() bool
	SupportsFrameExclusion() bool
	OnlySupportsUnboundedWithPrecedingAndFollowing() bool
	SupportsAggregateFilterClause() bool
	SupportsBooleanExprInSelectClause() bool
	SupportsComparingBooleanExpr() bool
	SupportsLogicalXOR() bool
	SupportsSelectUnion() bool
	SupportsSelectIntersection() bool
	SupportsSelectDifference() bool
	SupportsSlicingOrderingInCompound() bool
	SupportsParenthesesInCompound() bool
	RequiresCompoundOrderBySubquery() bool
	SupportsRegexBackreferencing() bool
	HasCaseInsensitiveLike() bool
	CanDistinctOnFields() bool
	SupportsComments() bool
	SupportsCommentsInline() bool
	SupportsUnlimitedCharField() bool
	SupportsTupleLookups() bool
	CanDeferConstraintChecks() bool
	TestDBAllowsMultipleConnections() bool
	UpdateCanSelfSelect() bool
	DeleteCanSelfReferenceSubquery() bool
	AllowsAutoPK0() bool
	AllowsGroupBySelectedPKs() bool
	SupportsSubqueriesInGroupBy() bool
	RelatedFieldsMatchType() bool
	SupportsPrimitivesInJSONField() bool
	SupportsTablespaces() bool
	CanIntrospectCheckConstraints() bool
	CanIntrospectForeignKeys() bool
	CanIntrospectDefault() bool
	CollateAsIndexExpression() bool
	IgnoresTableNameCase() bool
	SupportsCollationOnCharField() bool
	SupportsCollationOnTextField() bool
	SupportsNonDeterministicCollations() bool
	SupportsCoveringIndexes() bool
	SupportsIndexOnTextField() bool
	SchemaEditorUsesClientsideParamBinding() bool
	TestCollations() map[string]string
	MaxQueryParams() int
	MaxInListSize() int
	IntrospectedFieldTypes() map[string]string
	BareSelectSuffix() string
	SupportsSequenceReset() bool
	CanIntrospectMaterializedViews() bool
	CanIntrospectJSONField() bool
	HasRealDatatype() bool
	SupportsIndexColumnOrdering() bool
	SupportsParamstylePyformat() bool
	SupportsCallprocKwargs() bool
	CreateTestProcedureWithoutParamsSQL() string
	CreateTestProcedureWithIntParamSQL() string
	ClosedCursorErrorKind() error
	MinimumDatabaseVersion() []int
}

// BaseFeatures is a struct-backed implementation of Features matching Django 5.2's
// BaseDatabaseFeatures defaults. Backends can embed BaseFeatures initialized via
// DefaultBaseFeatures() and override only backend-specific fields.
type BaseFeatures struct {
	HasCanReturnColumnsFromBulkInsert          bool
	HasCanReturnColumnsFromInsert              bool
	HasCanReturnRowsFromInsert                 bool
	HasSupportsTransactions                    bool
	HasUsesSavepoints                          bool
	HasCanReleaseSavepoints                    bool
	HasSupportsMicrosecondPrecision            bool
	HasSupportsTimezones                       bool
	HasIgnoresNullsInUniqueConstraints         bool
	HasSupportsNullsDistinctUniqueConstraints  bool
	HasSupportsPartialIndexes                  bool
	HasSupportsExpressionIndexes               bool
	HasSupportsDeferrableUniqueConstraints     bool
	HasSupportsJSONField                       bool
	HasNativeJSON                              bool
	HasSupportsJSONFieldContains               bool
	HasHasJSONOperators                        bool
	HasJSONKeyContainsListMatchingRequiresList bool
	HasNativeUUID                              bool
	HasNativeDuration                          bool
	HasSupportsReturningOnUpdate               bool
	HasSupportsSelectForUpdate                 bool
	HasSupportsSelectForUpdateNowait           bool
	HasSupportsSelectForUpdateSkipLocked       bool
	HasSupportsSelectForUpdateOf               bool
	HasSupportsSelectForUpdateWithLimit        bool
	HasSupportsNullsOrder                      bool
	HasNullsOrderLargest                       bool
	HasOrderByNullsFirst                       bool
	HasRequiresExplicitNullOrderingWhenGrouping bool
	HasGreatestLeastIgnoresNulls               bool
	HasSupportsCompositePrimaryKeys            bool
	HasSupportsGeneratedColumns                bool
	HasSupportsStoredGeneratedColumns          bool
	HasSupportsVirtualGeneratedColumns         bool
	BulkInsert                                 bool
	HasSupportsIgnoreConflicts                 bool
	HasSupportsUpdateConflicts                 bool
	HasSupportsUpdateConflictsWithTarget       bool
	HasAllowsMultipleConstraintsOnSameFields   bool
	HasSupportsForeignKeys                     bool
	HasCanCreateInlineFK                       bool
	HasCanRollbackDDL                          bool
	HasSupportsCombinedAlters                  bool
	HasCanRenameIndex                          bool
	HasIndexesForeignKeys                      bool
	HasSupportsColumnCheckConstraints          bool
	HasSupportsTableCheckConstraints           bool
	HasRequiresLiteralDefaults                 bool
	HasSupportsExpressionDefaults              bool
	HasSupportsDefaultKeywordInInsert          bool
	HasSupportsDefaultKeywordInBulkInsert      bool
	HasInterpretsEmptyStringsAsNulls           bool
	HasSupportsTemporalSubtraction             bool
	HasSupportsOverClause                                bool
	HasSupportsWindowQualify                             bool
	HasSupportsFrameExclusion                            bool
	HasOnlySupportsUnboundedWithPrecedingAndFollowing    bool
	HasSupportsAggregateFilterClause                     bool
	HasSupportsBooleanExprInSelectClause       bool
	HasSupportsComparingBooleanExpr            bool
	HasSupportsLogicalXOR                      bool
	HasSupportsSelectUnion                     bool
	HasSupportsSelectIntersection              bool
	HasSupportsSelectDifference                bool
	HasSupportsSlicingOrderingInCompound       bool
	HasSupportsParenthesesInCompound           bool
	HasRequiresCompoundOrderBySubquery         bool
	HasSupportsRegexBackreferencing            bool
	CaseInsensitiveLike                        bool
	HasCanDistinctOnFields                     bool
	HasSupportsComments                        bool
	HasSupportsCommentsInline                  bool
	HasSupportsUnlimitedCharField              bool
	HasSupportsTupleLookups                    bool
	HasCanDeferConstraintChecks                bool
	HasTestDBAllowsMultipleConnections         bool
	HasUpdateCanSelfSelect                     bool
	HasDeleteCanSelfReferenceSubquery          bool
	HasAllowsAutoPK0                           bool
	HasAllowsGroupBySelectedPKs                bool
	HasSupportsSubqueriesInGroupBy             bool
	HasRelatedFieldsMatchType                  bool
	HasSupportsPrimitivesInJSONField           bool
	HasSupportsTablespaces                     bool
	HasCanIntrospectCheckConstraints           bool
	HasCanIntrospectForeignKeys                bool
	HasCanIntrospectDefault                    bool
	HasCollateAsIndexExpression                bool
	HasIgnoresTableNameCase                    bool
	HasSupportsCollationOnCharField            bool
	HasSupportsCollationOnTextField            bool
	HasSupportsNonDeterministicCollations      bool
	HasSupportsCoveringIndexes                 bool
	HasSupportsIndexOnTextField                bool
	HasSchemaEditorUsesClientsideParamBinding  bool
	TestCollationsMap                          map[string]string
	MaxQueryParamsLimit                        int
	MaxInListLimit                             int
	IntrospectedFieldTypesMap                  map[string]string
	BareSelectSuffixStr                        string
	HasSupportsSequenceReset                   bool
	HasCanIntrospectMaterializedViews          bool
	HasCanIntrospectJSONField                  bool
	HasHasRealDatatype                         bool
	HasSupportsIndexColumnOrdering             bool
	HasSupportsParamstylePyformat              bool
	HasSupportsCallprocKwargs                  bool
	CreateTestProcWithoutParamsSQL             string
	CreateTestProcWithIntParamSQL              string
	ClosedCursorErrKind                        error
	MinDatabaseVersion                         []int
}

// DefaultBaseFeatures returns a BaseFeatures populated with Django 5.2
// BaseDatabaseFeatures default values.
func DefaultBaseFeatures() BaseFeatures {
	return BaseFeatures{
		HasSupportsTransactions:                  true,
		HasUsesSavepoints:                        true,
		HasSupportsMicrosecondPrecision:          true,
		HasSupportsTimezones:                     true,
		HasIgnoresNullsInUniqueConstraints:       true,
		HasSupportsPartialIndexes:                true,
		HasSupportsExpressionIndexes:             true,
		HasSupportsJSONField:                     true,
		HasSupportsJSONFieldContains:             true,
		HasSupportsSelectForUpdateWithLimit:      true,
		HasSupportsNullsOrder:                    true,
		BulkInsert:                               true,
		HasSupportsIgnoreConflicts:               true,
		HasAllowsMultipleConstraintsOnSameFields: true,
		HasSupportsForeignKeys:                   true,
		HasCanCreateInlineFK:                     true,
		HasIndexesForeignKeys:                    true,
		HasSupportsColumnCheckConstraints:        true,
		HasSupportsTableCheckConstraints:         true,
		HasSupportsExpressionDefaults:            true,
		HasSupportsDefaultKeywordInInsert:        true,
		HasSupportsDefaultKeywordInBulkInsert:    true,
		HasSupportsBooleanExprInSelectClause:     true,
		HasSupportsComparingBooleanExpr:          true,
		HasSupportsSelectUnion:                   true,
		HasSupportsSelectIntersection:            true,
		HasSupportsSelectDifference:              true,
		HasSupportsParenthesesInCompound:         true,
		HasSupportsRegexBackreferencing:          true,
		HasSupportsTupleLookups:                  true,
		HasTestDBAllowsMultipleConnections:       true,
		HasUpdateCanSelfSelect:                   true,
		HasDeleteCanSelfReferenceSubquery:        true,
		HasAllowsAutoPK0:                         true,
		HasSupportsSubqueriesInGroupBy:           true,
		HasSupportsPrimitivesInJSONField:         true,
		HasCanIntrospectCheckConstraints:         true,
		HasCanIntrospectForeignKeys:              true,
		HasCanIntrospectDefault:                  true,
		HasSupportsCollationOnCharField:          true,
		HasSupportsCollationOnTextField:          true,
		HasSupportsNonDeterministicCollations:    true,
		HasSupportsIndexOnTextField:              true,
		HasSupportsSequenceReset:                 true,
		HasSupportsIndexColumnOrdering:           true,
		HasCanIntrospectJSONField:                true,
		ClosedCursorErrKind:                      dberr.ErrProgramming,
		IntrospectedFieldTypesMap: map[string]string{
			"AutoField":                 "AutoField",
			"BigAutoField":              "BigAutoField",
			"BigIntegerField":           "BigIntegerField",
			"BinaryField":               "BinaryField",
			"BooleanField":              "BooleanField",
			"CharField":                 "CharField",
			"DurationField":             "DurationField",
			"GenericIPAddressField":     "GenericIPAddressField",
			"IntegerField":              "IntegerField",
			"PositiveBigIntegerField":   "PositiveBigIntegerField",
			"PositiveIntegerField":      "PositiveIntegerField",
			"PositiveSmallIntegerField": "PositiveSmallIntegerField",
			"SmallAutoField":            "SmallAutoField",
			"SmallIntegerField":         "SmallIntegerField",
			"TimeField":                 "TimeField",
		},
	}
}

func (f BaseFeatures) CanReturnColumnsFromBulkInsert() bool   { return f.HasCanReturnColumnsFromBulkInsert }
func (f BaseFeatures) CanReturnColumnsFromInsert() bool       { return f.HasCanReturnColumnsFromInsert }
func (f BaseFeatures) CanReturnRowsFromInsert() bool          { return f.HasCanReturnRowsFromInsert }
func (f BaseFeatures) SupportsTransactions() bool             { return f.HasSupportsTransactions }
func (f BaseFeatures) UsesSavepoints() bool                   { return f.HasUsesSavepoints }
func (f BaseFeatures) CanReleaseSavepoints() bool             { return f.HasCanReleaseSavepoints }
func (f BaseFeatures) SupportsMicrosecondPrecision() bool     { return f.HasSupportsMicrosecondPrecision }
func (f BaseFeatures) SupportsTimezones() bool                { return f.HasSupportsTimezones }
func (f BaseFeatures) IgnoresNullsInUniqueConstraints() bool  { return f.HasIgnoresNullsInUniqueConstraints }
func (f BaseFeatures) SupportsNullsDistinctUniqueConstraints() bool {
	return f.HasSupportsNullsDistinctUniqueConstraints
}
func (f BaseFeatures) SupportsPartialIndexes() bool              { return f.HasSupportsPartialIndexes }
func (f BaseFeatures) SupportsExpressionIndexes() bool           { return f.HasSupportsExpressionIndexes }
func (f BaseFeatures) SupportsDeferrableUniqueConstraints() bool { return f.HasSupportsDeferrableUniqueConstraints }
func (f BaseFeatures) SupportsJSONField() bool                           { return f.HasSupportsJSONField }
func (f BaseFeatures) HasNativeJSONField() bool                          { return f.HasNativeJSON }
func (f BaseFeatures) SupportsJSONFieldContains() bool                   { return f.HasSupportsJSONFieldContains }
func (f BaseFeatures) HasJSONOperators() bool                            { return f.HasHasJSONOperators }
func (f BaseFeatures) JSONKeyContainsListMatchingRequiresList() bool     { return f.HasJSONKeyContainsListMatchingRequiresList }
func (f BaseFeatures) HasNativeUUIDField() bool                  { return f.HasNativeUUID }
func (f BaseFeatures) HasNativeDurationField() bool              { return f.HasNativeDuration }
func (f BaseFeatures) SupportsReturningOnUpdate() bool           { return f.HasSupportsReturningOnUpdate }
func (f BaseFeatures) SupportsSelectForUpdate() bool             { return f.HasSupportsSelectForUpdate }
func (f BaseFeatures) SupportsSelectForUpdateNowait() bool       { return f.HasSupportsSelectForUpdateNowait }
func (f BaseFeatures) SupportsSelectForUpdateSkipLocked() bool   { return f.HasSupportsSelectForUpdateSkipLocked }
func (f BaseFeatures) SupportsSelectForUpdateOf() bool           { return f.HasSupportsSelectForUpdateOf }
func (f BaseFeatures) SupportsSelectForUpdateWithLimit() bool    { return f.HasSupportsSelectForUpdateWithLimit }
func (f BaseFeatures) SupportsNullsOrder() bool                  { return f.HasSupportsNullsOrder }
func (f BaseFeatures) NullsOrderLargest() bool                   { return f.HasNullsOrderLargest }
func (f BaseFeatures) OrderByNullsFirst() bool                   { return f.HasOrderByNullsFirst }
func (f BaseFeatures) RequiresExplicitNullOrderingWhenGrouping() bool {
	return f.HasRequiresExplicitNullOrderingWhenGrouping
}
func (f BaseFeatures) GreatestLeastIgnoresNulls() bool             { return f.HasGreatestLeastIgnoresNulls }
func (f BaseFeatures) SupportsCompositePrimaryKeys() bool          { return f.HasSupportsCompositePrimaryKeys }
func (f BaseFeatures) SupportsGeneratedColumns() bool              { return f.HasSupportsGeneratedColumns }
func (f BaseFeatures) SupportsStoredGeneratedColumns() bool        { return f.HasSupportsStoredGeneratedColumns }
func (f BaseFeatures) SupportsVirtualGeneratedColumns() bool       { return f.HasSupportsVirtualGeneratedColumns }
func (f BaseFeatures) HasBulkInsert() bool                         { return f.BulkInsert }
func (f BaseFeatures) SupportsIgnoreConflicts() bool               { return f.HasSupportsIgnoreConflicts }
func (f BaseFeatures) SupportsUpdateConflicts() bool               { return f.HasSupportsUpdateConflicts }
func (f BaseFeatures) SupportsUpdateConflictsWithTarget() bool     { return f.HasSupportsUpdateConflictsWithTarget }
func (f BaseFeatures) AllowsMultipleConstraintsOnSameFields() bool { return f.HasAllowsMultipleConstraintsOnSameFields }
func (f BaseFeatures) SupportsForeignKeys() bool                   { return f.HasSupportsForeignKeys }
func (f BaseFeatures) CanCreateInlineFK() bool                     { return f.HasCanCreateInlineFK }
func (f BaseFeatures) CanRollbackDDL() bool                        { return f.HasCanRollbackDDL }
func (f BaseFeatures) SupportsCombinedAlters() bool                { return f.HasSupportsCombinedAlters }
func (f BaseFeatures) CanRenameIndex() bool                        { return f.HasCanRenameIndex }
func (f BaseFeatures) IndexesForeignKeys() bool                    { return f.HasIndexesForeignKeys }
func (f BaseFeatures) SupportsColumnCheckConstraints() bool        { return f.HasSupportsColumnCheckConstraints }
func (f BaseFeatures) SupportsTableCheckConstraints() bool         { return f.HasSupportsTableCheckConstraints }
func (f BaseFeatures) RequiresLiteralDefaults() bool               { return f.HasRequiresLiteralDefaults }
func (f BaseFeatures) SupportsExpressionDefaults() bool            { return f.HasSupportsExpressionDefaults }
func (f BaseFeatures) SupportsDefaultKeywordInInsert() bool        { return f.HasSupportsDefaultKeywordInInsert }
func (f BaseFeatures) SupportsDefaultKeywordInBulkInsert() bool    { return f.HasSupportsDefaultKeywordInBulkInsert }
func (f BaseFeatures) InterpretsEmptyStringsAsNulls() bool         { return f.HasInterpretsEmptyStringsAsNulls }
func (f BaseFeatures) SupportsTemporalSubtraction() bool           { return f.HasSupportsTemporalSubtraction }
func (f BaseFeatures) SupportsOverClause() bool          { return f.HasSupportsOverClause }
func (f BaseFeatures) SupportsWindowQualify() bool       { return f.HasSupportsWindowQualify }
func (f BaseFeatures) SupportsFrameExclusion() bool      { return f.HasSupportsFrameExclusion }
func (f BaseFeatures) OnlySupportsUnboundedWithPrecedingAndFollowing() bool {
	return f.HasOnlySupportsUnboundedWithPrecedingAndFollowing
}
func (f BaseFeatures) SupportsAggregateFilterClause() bool { return f.HasSupportsAggregateFilterClause }
func (f BaseFeatures) SupportsBooleanExprInSelectClause() bool     { return f.HasSupportsBooleanExprInSelectClause }
func (f BaseFeatures) SupportsComparingBooleanExpr() bool          { return f.HasSupportsComparingBooleanExpr }
func (f BaseFeatures) SupportsLogicalXOR() bool                    { return f.HasSupportsLogicalXOR }
func (f BaseFeatures) SupportsSelectUnion() bool                   { return f.HasSupportsSelectUnion }
func (f BaseFeatures) SupportsSelectIntersection() bool            { return f.HasSupportsSelectIntersection }
func (f BaseFeatures) SupportsSelectDifference() bool              { return f.HasSupportsSelectDifference }
func (f BaseFeatures) SupportsSlicingOrderingInCompound() bool     { return f.HasSupportsSlicingOrderingInCompound }
func (f BaseFeatures) SupportsParenthesesInCompound() bool         { return f.HasSupportsParenthesesInCompound }
func (f BaseFeatures) RequiresCompoundOrderBySubquery() bool       { return f.HasRequiresCompoundOrderBySubquery }
func (f BaseFeatures) SupportsRegexBackreferencing() bool          { return f.HasSupportsRegexBackreferencing }
func (f BaseFeatures) HasCaseInsensitiveLike() bool                { return f.CaseInsensitiveLike }
func (f BaseFeatures) CanDistinctOnFields() bool                   { return f.HasCanDistinctOnFields }
func (f BaseFeatures) SupportsComments() bool                      { return f.HasSupportsComments }
func (f BaseFeatures) SupportsCommentsInline() bool                { return f.HasSupportsCommentsInline }
func (f BaseFeatures) SupportsUnlimitedCharField() bool            { return f.HasSupportsUnlimitedCharField }
func (f BaseFeatures) SupportsTupleLookups() bool                  { return f.HasSupportsTupleLookups }
func (f BaseFeatures) CanDeferConstraintChecks() bool              { return f.HasCanDeferConstraintChecks }
func (f BaseFeatures) TestDBAllowsMultipleConnections() bool       { return f.HasTestDBAllowsMultipleConnections }
func (f BaseFeatures) UpdateCanSelfSelect() bool                   { return f.HasUpdateCanSelfSelect }
func (f BaseFeatures) DeleteCanSelfReferenceSubquery() bool        { return f.HasDeleteCanSelfReferenceSubquery }
func (f BaseFeatures) AllowsAutoPK0() bool                         { return f.HasAllowsAutoPK0 }
func (f BaseFeatures) AllowsGroupBySelectedPKs() bool              { return f.HasAllowsGroupBySelectedPKs }
func (f BaseFeatures) SupportsSubqueriesInGroupBy() bool           { return f.HasSupportsSubqueriesInGroupBy }
func (f BaseFeatures) RelatedFieldsMatchType() bool                { return f.HasRelatedFieldsMatchType }
func (f BaseFeatures) SupportsPrimitivesInJSONField() bool         { return f.HasSupportsPrimitivesInJSONField }
func (f BaseFeatures) SupportsTablespaces() bool                   { return f.HasSupportsTablespaces }
func (f BaseFeatures) CanIntrospectCheckConstraints() bool         { return f.HasCanIntrospectCheckConstraints }
func (f BaseFeatures) CanIntrospectForeignKeys() bool              { return f.HasCanIntrospectForeignKeys }
func (f BaseFeatures) CanIntrospectDefault() bool                  { return f.HasCanIntrospectDefault }
func (f BaseFeatures) CollateAsIndexExpression() bool              { return f.HasCollateAsIndexExpression }
func (f BaseFeatures) IgnoresTableNameCase() bool                  { return f.HasIgnoresTableNameCase }
func (f BaseFeatures) SupportsCollationOnCharField() bool          { return f.HasSupportsCollationOnCharField }
func (f BaseFeatures) SupportsCollationOnTextField() bool          { return f.HasSupportsCollationOnTextField }
func (f BaseFeatures) SupportsNonDeterministicCollations() bool    { return f.HasSupportsNonDeterministicCollations }
func (f BaseFeatures) SupportsCoveringIndexes() bool               { return f.HasSupportsCoveringIndexes }
func (f BaseFeatures) SupportsIndexOnTextField() bool              { return f.HasSupportsIndexOnTextField }
func (f BaseFeatures) SchemaEditorUsesClientsideParamBinding() bool {
	return f.HasSchemaEditorUsesClientsideParamBinding
}
func (f BaseFeatures) TestCollations() map[string]string { return f.TestCollationsMap }
func (f BaseFeatures) MaxQueryParams() int               { return f.MaxQueryParamsLimit }
func (f BaseFeatures) MaxInListSize() int                { return f.MaxInListLimit }
func (f BaseFeatures) IntrospectedFieldTypes() map[string]string {
	return f.IntrospectedFieldTypesMap
}
func (f BaseFeatures) BareSelectSuffix() string                { return f.BareSelectSuffixStr }
func (f BaseFeatures) SupportsSequenceReset() bool           { return f.HasSupportsSequenceReset }
func (f BaseFeatures) CanIntrospectMaterializedViews() bool  { return f.HasCanIntrospectMaterializedViews }
func (f BaseFeatures) CanIntrospectJSONField() bool          { return f.HasCanIntrospectJSONField }
func (f BaseFeatures) HasRealDatatype() bool                 { return f.HasHasRealDatatype }
func (f BaseFeatures) SupportsIndexColumnOrdering() bool     { return f.HasSupportsIndexColumnOrdering }
func (f BaseFeatures) SupportsParamstylePyformat() bool      { return f.HasSupportsParamstylePyformat }
func (f BaseFeatures) SupportsCallprocKwargs() bool          { return f.HasSupportsCallprocKwargs }
func (f BaseFeatures) CreateTestProcedureWithoutParamsSQL() string {
	return f.CreateTestProcWithoutParamsSQL
}
func (f BaseFeatures) CreateTestProcedureWithIntParamSQL() string {
	return f.CreateTestProcWithIntParamSQL
}
func (f BaseFeatures) ClosedCursorErrorKind() error  { return f.ClosedCursorErrKind }
func (f BaseFeatures) MinimumDatabaseVersion() []int { return f.MinDatabaseVersion }

// DeferrableMode specifies constraint deferrability.
type DeferrableMode string

const (
	DeferrableNone      DeferrableMode = ""
	DeferrableDeferred  DeferrableMode = "DEFERRED"
	DeferrableImmediate DeferrableMode = "IMMEDIATE"
)

// ConstraintType identifies the kind of table constraint in ConstraintSpec.
type ConstraintType string

const (
	ConstraintUnique     ConstraintType = "UNIQUE"
	ConstraintCheck      ConstraintType = "CHECK"
	ConstraintForeignKey ConstraintType = "FOREIGN KEY"
	ConstraintPrimaryKey ConstraintType = "PRIMARY KEY"
	ConstraintExclusion  ConstraintType = "EXCLUDE"
)

// SQLFragment pairs a parameterized SQL statement with its bound arguments.
type SQLFragment struct {
	SQL  string
	Args []any
}

// ForeignKeySpec describes a foreign key target and referential behavior.
type ForeignKeySpec struct {
	ToTable          string
	ToColumn         string
	OnDelete         types.OnDelete
	Deferrable       DeferrableMode
	ConstraintName   string
	CreateConstraint bool
}

// ColumnSpec is a database-neutral column definition for SchemaEditor DDL.
type ColumnSpec struct {
	Name               string
	Type               string // Django internal type (e.g. "AutoField", "CharField", "IntegerField")
	DBType             string // Optional explicit SQL column type override
	MaxLength          int
	MaxDigits          int
	DecimalPlaces      int
	Nullable           bool
	PrimaryKey         bool
	AutoIncrement      bool
	Unique             bool
	HasDefault         bool
	Default            any
	DBDefaultSQL       string
	Collation          string
	Comment            string
	Tablespace         string
	CheckSQL           string
	GeneratedSQL       string
	GeneratedPersisted bool
	References         *ForeignKeySpec
}

// IndexSpec is a database-neutral index definition for SchemaEditor DDL.
type IndexSpec struct {
	Name          string
	Table         string
	Columns       []string
	Orders        []string // "ASC" or "DESC" per column
	Unique        bool
	NullsDistinct *bool
	Where         string   // Partial index predicate (without leading WHERE)
	Expressions   []string // Optional expression index terms
	Include       []string // Covering index INCLUDE columns
	Type          string   // e.g. "btree", "hash", "gin"
	OpClasses     []string
	With          []string // Storage parameters (e.g. "fastupdate = off")
	Tablespace    string
	Concurrently  bool
}

// ConstraintSpec is a database-neutral table constraint definition for SchemaEditor DDL.
type ConstraintSpec struct {
	Name                  string
	Type                  ConstraintType
	Columns               []string
	CheckSQL              string
	Where                 string // Optional WHERE predicate (e.g. for exclusion constraints)
	Deferrable            DeferrableMode
	NullsDistinct         *bool
	Include               []string
	ForeignKey            *ForeignKeySpec
	NotValid              bool
	ViolationErrorMessage string
}

// TableSpec is a database-neutral table definition for SchemaEditor DDL.
type TableSpec struct {
	Name        string
	Columns     []ColumnSpec
	PrimaryKey  []string // Used for composite primary keys
	Constraints []ConstraintSpec
	Indexes     []IndexSpec
	Comment     string
	Tablespace  string
	Temporary   bool
}

// SchemaEditor performs DDL mutations against a database connection/executor.
type SchemaEditor interface {
	CreateTable(ctx context.Context, table TableSpec) error
	DropTable(ctx context.Context, tableName string, cascade bool) error
	RenameTable(ctx context.Context, oldName, newName string) error
	AddColumn(ctx context.Context, tableName string, col ColumnSpec) error
	DropColumn(ctx context.Context, tableName, colName string) error
	AlterColumn(ctx context.Context, tableName string, oldCol, newCol ColumnSpec) error
	CreateIndex(ctx context.Context, tableName string, idx IndexSpec) error
	DropIndex(ctx context.Context, tableName, indexName string) error
	AddConstraint(ctx context.Context, tableName string, c ConstraintSpec) error
	DropConstraint(ctx context.Context, tableName, constraintName string) error
	QuoteValue(val any) (string, error)
}

// TableInfo describes a table or view returned by introspection.
type TableInfo struct {
	Name    string
	Type    string // "t" for table, "v" for view, "m" for materialized view
	Comment string
}

// ColumnInfo describes a table column returned by Introspection.TableDescription.
type ColumnInfo struct {
	Name             string
	TypeName         string
	FieldType        string
	DisplaySize      int
	InternalSize     int
	Precision        int
	Scale            int
	Nullable         bool
	Default          types.Null[string]
	Collation        string
	Comment          string
	HasAutoIncrement bool
}

// SequenceInfo describes an auto-increment/serial sequence owned by a table column.
type SequenceInfo struct {
	Name   string
	Table  string
	Column string
}

// ForeignKeyTarget describes the referenced table and column of a foreign key constraint.
type ForeignKeyTarget struct {
	Table  string
	Column string
}

// ConstraintInfo describes a constraint or index returned by Introspection.Constraints.
type ConstraintInfo struct {
	Name       string
	Columns    []string
	PrimaryKey bool
	Unique     bool
	ForeignKey *ForeignKeyTarget
	Check      bool
	Index      bool
	Exclusion  bool
	Orders     []string
	Type       string
	Options    []string
}

// IndexInfo describes an index returned by Introspection.Indexes.
type IndexInfo struct {
	Name       string
	Columns    []string
	Unique     bool
	PrimaryKey bool
	Orders     []string
	Type       string
	Options    []string
}

// Introspection inspects existing database tables, columns, constraints, and indexes.
type Introspection interface {
	TableNames(ctx context.Context, includeViews bool) ([]string, error)
	TableDescription(ctx context.Context, tableName string) ([]ColumnInfo, error)
	Constraints(ctx context.Context, tableName string) (map[string]ConstraintInfo, error)
	Indexes(ctx context.Context, tableName string) (map[string]IndexInfo, error)
}
