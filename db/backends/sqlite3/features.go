package sqlite3

import (
	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/db/dberr"
)

// Compile-time interface satisfaction check.
var _ backend.Features = SQLiteFeatures{}

// SQLiteFeatures exposes SQLite3 backend capabilities matching Django 5.2's
// django.db.backends.sqlite3.features.DatabaseFeatures.
type SQLiteFeatures struct {
	backend.BaseFeatures
}

// NewFeatures returns SQLiteFeatures configured for SQLite 3.35+ (3.53.0 bundled).
func NewFeatures() SQLiteFeatures {
	f := backend.DefaultBaseFeatures()

	// RETURNING support (SQLite >= 3.35)
	f.HasCanReturnColumnsFromInsert = true
	f.HasCanReturnRowsFromInsert = true
	f.HasCanReturnColumnsFromBulkInsert = true

	// Transactions and DDL
	f.HasSupportsTransactions = true
	f.HasUsesSavepoints = true
	f.HasCanReleaseSavepoints = true
	f.HasCanRollbackDDL = true
	f.HasCanCreateInlineFK = false
	f.HasRequiresLiteralDefaults = true
	f.HasSupportsDefaultKeywordInInsert = false
	f.HasCanDeferConstraintChecks = true
	f.HasIgnoresTableNameCase = true
	f.HasTestDBAllowsMultipleConnections = false
	f.TestCollationsMap = map[string]string{
		"ci":          "nocase",
		"cs":          "binary",
		"non_default": "nocase",
		"virtual":     "nocase",
	}

	// Types and timezones
	f.HasSupportsTimezones = false
	f.HasSupportsTemporalSubtraction = true
	f.HasSupportsUnlimitedCharField = true
	f.HasSupportsJSONFieldContains = false

	// Locking
	f.HasSupportsSelectForUpdate = false
	f.HasSupportsSelectForUpdateNowait = false
	f.HasSupportsSelectForUpdateSkipLocked = false
	f.HasSupportsSelectForUpdateOf = false

	// Ordering, compound queries, window/aggregate clauses
	f.HasSupportsNullsOrder = true
	f.HasOrderByNullsFirst = true
	f.HasSupportsOverClause = true
	f.HasSupportsFrameExclusion = true
	f.HasSupportsAggregateFilterClause = true
	f.HasSupportsParenthesesInCompound = false
	f.HasSupportsTupleLookups = false

	// Generated columns, composite PKs, and upsert
	f.HasSupportsCompositePrimaryKeys = true
	f.HasSupportsGeneratedColumns = true
	f.HasSupportsStoredGeneratedColumns = true
	f.HasSupportsVirtualGeneratedColumns = true
	f.HasSupportsUpdateConflicts = true
	f.HasSupportsUpdateConflictsWithTarget = true

	// Pattern matching & limits
	f.CaseInsensitiveLike = true
	f.HasSupportsRegexBackreferencing = false
	f.HasSupportsSequenceReset = false
	f.MaxQueryParamsLimit = 999
	f.ClosedCursorErrKind = dberr.ErrProgramming
	f.MinDatabaseVersion = []int{3, 31}
	f.IntrospectedFieldTypesMap["BigAutoField"] = "AutoField"
	f.IntrospectedFieldTypesMap["DurationField"] = "BigIntegerField"
	f.IntrospectedFieldTypesMap["GenericIPAddressField"] = "CharField"
	f.IntrospectedFieldTypesMap["SmallAutoField"] = "AutoField"

	return SQLiteFeatures{BaseFeatures: f}
}
