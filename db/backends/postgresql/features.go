package postgresql

import (
	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/db/dberr"
)

// Compile-time interface satisfaction check.
var _ backend.Features = PostgresFeatures{}

// PostgresFeatures exposes PostgreSQL backend capabilities matching Django 5.2's
// django.db.backends.postgresql.features.DatabaseFeatures.
type PostgresFeatures struct {
	backend.BaseFeatures
}

// NewFeatures returns PostgresFeatures configured for PostgreSQL 15+.
func NewFeatures() PostgresFeatures {
	f := backend.DefaultBaseFeatures()

	// RETURNING support
	f.HasCanReturnColumnsFromInsert = true
	f.HasCanReturnRowsFromInsert = true
	f.HasCanReturnColumnsFromBulkInsert = true
	f.HasSupportsReturningOnUpdate = true

	// Transactions, savepoints, and DDL
	f.HasSupportsTransactions = true
	f.HasUsesSavepoints = true
	f.HasCanReleaseSavepoints = true
	f.HasCanRollbackDDL = true
	f.HasSupportsCombinedAlters = true
	f.HasCanRenameIndex = true
	f.HasCanCreateInlineFK = true
	f.HasIndexesForeignKeys = true
	f.HasCanDeferConstraintChecks = true

	// Native types and timezones
	f.HasSupportsTimezones = true
	f.HasNativeJSON = true
	f.HasNativeUUID = true
	f.HasNativeDuration = true
	f.HasSupportsTemporalSubtraction = true
	f.HasSupportsUnlimitedCharField = true

	// Locking
	f.HasSupportsSelectForUpdate = true
	f.HasSupportsSelectForUpdateNowait = true
	f.HasSupportsSelectForUpdateSkipLocked = true
	f.HasSupportsSelectForUpdateOf = true
	f.HasSupportsSelectForUpdateWithLimit = true

	// Ordering, compound queries, window/aggregate clauses
	f.HasSupportsNullsOrder = true
	f.HasNullsOrderLargest = true
	f.HasOrderByNullsFirst = false
	f.HasGreatestLeastIgnoresNulls = true
	f.HasCanDistinctOnFields = true
	f.HasSupportsOverClause = true
	f.HasSupportsFrameExclusion = true
	f.HasOnlySupportsUnboundedWithPrecedingAndFollowing = true
	f.HasSupportsAggregateFilterClause = true
	f.HasSupportsSlicingOrderingInCompound = true
	f.HasAllowsGroupBySelectedPKs = true

	// Constraints, indexes, generated columns, composite PKs, and upsert
	f.HasSupportsPartialIndexes = true
	f.HasSupportsExpressionIndexes = true
	f.HasSupportsDeferrableUniqueConstraints = true
	f.HasSupportsNullsDistinctUniqueConstraints = true
	f.HasSupportsCompositePrimaryKeys = true
	f.HasSupportsGeneratedColumns = true
	f.HasSupportsStoredGeneratedColumns = true
	f.HasSupportsVirtualGeneratedColumns = false
	f.HasSupportsJSONFieldContains = true
	f.HasHasJSONOperators = true
	f.HasJSONKeyContainsListMatchingRequiresList = true
	f.HasSupportsUpdateConflicts = true
	f.HasSupportsUpdateConflictsWithTarget = true

	// Comments and DDL behavior
	f.HasSupportsComments = true
	f.HasSupportsCommentsInline = false
	f.HasSupportsTablespaces = true
	f.HasSupportsCoveringIndexes = true
	f.HasSchemaEditorUsesClientsideParamBinding = true
	f.TestCollationsMap = map[string]string{
		"deterministic": "C",
		"non_default":   "sv-x-icu",
		"swedish_ci":    "sv-x-icu",
		"virtual":       "sv-x-icu",
	}
	f.IntrospectedFieldTypesMap["PositiveBigIntegerField"] = "BigIntegerField"
	f.IntrospectedFieldTypesMap["PositiveIntegerField"] = "IntegerField"
	f.IntrospectedFieldTypesMap["PositiveSmallIntegerField"] = "SmallIntegerField"
	f.HasCanIntrospectMaterializedViews = true
	f.HasHasRealDatatype = true
	f.HasSupportsParamstylePyformat = true
	f.ClosedCursorErrKind = dberr.ErrInterface
	f.MinDatabaseVersion = []int{14}
	f.CreateTestProcWithoutParamsSQL = `
		CREATE FUNCTION test_procedure () RETURNS void AS $$
		DECLARE
			V_I INTEGER;
		BEGIN
			V_I := 1;
		END;
	$$ LANGUAGE plpgsql;`
	f.CreateTestProcWithIntParamSQL = `
		CREATE FUNCTION test_procedure (P_I INTEGER) RETURNS void AS $$
		DECLARE
			V_I INTEGER;
		BEGIN
			V_I := P_I;
		END;
	$$ LANGUAGE plpgsql;`

	return PostgresFeatures{BaseFeatures: f}
}
