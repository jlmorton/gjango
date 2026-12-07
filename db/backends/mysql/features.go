package mysql

import (
	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/db/dberr"
)

// Compile-time interface satisfaction check.
var _ backend.Features = MySQLFeatures{}

// MySQLFeatures exposes MySQL 8.0+ backend capabilities matching Django 5.2's
// django.db.backends.mysql.features.DatabaseFeatures.
type MySQLFeatures struct {
	backend.BaseFeatures
}

// NewFeatures returns MySQLFeatures configured for MySQL 8.0+ (InnoDB).
func NewFeatures() MySQLFeatures {
	f := backend.DefaultBaseFeatures()

	// RETURNING support (not supported in MySQL)
	f.HasCanReturnColumnsFromInsert = false
	f.HasCanReturnRowsFromInsert = false
	f.HasCanReturnColumnsFromBulkInsert = false

	// Transactions, savepoints, and DDL
	f.HasSupportsTransactions = true
	f.HasUsesSavepoints = true
	f.HasCanReleaseSavepoints = false
	f.HasCanRollbackDDL = false
	f.HasCanCreateInlineFK = true
	f.HasCanRenameIndex = true
	f.HasUpdateCanSelfSelect = false
	f.HasDeleteCanSelfReferenceSubquery = false
	f.HasAllowsAutoPK0 = false

	// Types and timezones
	f.HasSupportsTimezones = false
	f.HasNativeJSON = true
	f.HasSupportsJSONFieldContains = true
	f.HasJSONKeyContainsListMatchingRequiresList = false
	f.HasNativeUUID = false
	f.HasNativeDuration = false
	f.HasSupportsTemporalSubtraction = true
	f.HasSupportsUnlimitedCharField = false

	// Locking
	f.HasSupportsSelectForUpdate = true
	f.HasSupportsSelectForUpdateNowait = true
	f.HasSupportsSelectForUpdateSkipLocked = true
	f.HasSupportsSelectForUpdateOf = true
	f.HasSupportsSelectForUpdateWithLimit = true

	// Ordering, grouping, compound queries, window/aggregate clauses
	f.HasCanDistinctOnFields = false
	f.HasSupportsNullsOrder = false
	f.HasNullsOrderLargest = false
	f.HasOrderByNullsFirst = true
	f.HasRequiresExplicitNullOrderingWhenGrouping = true
	f.HasGreatestLeastIgnoresNulls = false
	f.HasSupportsOverClause = true
	f.HasSupportsAggregateFilterClause = false
	f.HasSupportsLogicalXOR = true
	f.HasSupportsSlicingOrderingInCompound = true
	f.HasSupportsSelectIntersection = true
	f.HasSupportsSelectDifference = true

	// Indexes, constraints, generated columns, and upsert
	f.HasSupportsPartialIndexes = false
	f.HasSupportsExpressionIndexes = true
	f.HasSupportsCompositePrimaryKeys = true
	f.HasSupportsGeneratedColumns = true
	f.HasSupportsStoredGeneratedColumns = true
	f.HasSupportsVirtualGeneratedColumns = true
	f.HasSupportsUpdateConflicts = true
	f.HasSupportsUpdateConflictsWithTarget = false

	// Pattern matching, comments, and defaults
	f.HasSupportsRegexBackreferencing = false
	f.CaseInsensitiveLike = false
	f.HasSupportsComments = true
	f.HasSupportsCommentsInline = true
	f.HasSupportsExpressionDefaults = true
	f.HasSupportsColumnCheckConstraints = true
	f.HasSupportsTableCheckConstraints = true
	f.ClosedCursorErrKind = dberr.ErrProgramming
	f.MinDatabaseVersion = []int{8, 0, 11}

	return MySQLFeatures{BaseFeatures: f}
}
