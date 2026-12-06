package postgresql

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"math"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/go-django-orm/go-django-orm/db/backend"
	"github.com/go-django-orm/go-django-orm/db/dberr"
	"github.com/go-django-orm/go-django-orm/db/types"
)

// --- Recording mock backend.Executor for DDL tests ---

type recordedQuery struct {
	query string
	args  []any
}

type recordingExecutor struct {
	queries []recordedQuery
	execErr error
}

func (r *recordingExecutor) ExecContext(_ context.Context, query string, args ...any) (sql.Result, error) {
	r.queries = append(r.queries, recordedQuery{query: query, args: args})
	if r.execErr != nil {
		return nil, r.execErr
	}
	return driver.RowsAffected(0), nil
}

func (r *recordingExecutor) QueryContext(context.Context, string, ...any) (*sql.Rows, error) {
	return nil, errors.New("QueryContext not implemented on recordingExecutor")
}

func (r *recordingExecutor) QueryRowContext(context.Context, string, ...any) *sql.Row {
	return nil
}

func (r *recordingExecutor) sqls() []string {
	out := make([]string, len(r.queries))
	for i, q := range r.queries {
		out[i] = q.query
	}
	return out
}

// --- Lightweight sql.OpenDB mock driver for Introspection & LastInsertID unit tests ---

type mockQueryResponse struct {
	matchSubstr string
	columns     []string
	rows        [][]driver.Value
	err         error
}

type mockConnector struct {
	responses []mockQueryResponse
	recorded  *[]string
}

func (c *mockConnector) Connect(context.Context) (driver.Conn, error) {
	return &mockConn{responses: c.responses, recorded: c.recorded}, nil
}

func (c *mockConnector) Driver() driver.Driver { return nil }

type mockConn struct {
	responses []mockQueryResponse
	recorded  *[]string
}

func (m *mockConn) Prepare(string) (driver.Stmt, error) { return nil, errors.New("unused") }
func (m *mockConn) Close() error                        { return nil }
func (m *mockConn) Begin() (driver.Tx, error)           { return nil, errors.New("unused") }

func (m *mockConn) QueryContext(_ context.Context, query string, _ []driver.NamedValue) (driver.Rows, error) {
	if m.recorded != nil {
		*m.recorded = append(*m.recorded, query)
	}
	for _, resp := range m.responses {
		if resp.matchSubstr == "" || strings.Contains(query, resp.matchSubstr) {
			if resp.err != nil {
				return nil, resp.err
			}
			return &mockRows{columns: resp.columns, data: resp.rows}, nil
		}
	}
	return &mockRows{}, nil
}

type mockRows struct {
	columns []string
	data    [][]driver.Value
	idx     int
}

func (r *mockRows) Columns() []string { return r.columns }
func (r *mockRows) Close() error      { return nil }
func (r *mockRows) Next(dest []driver.Value) error {
	if r.idx >= len(r.data) {
		return io.EOF
	}
	copy(dest, r.data[r.idx])
	r.idx++
	return nil
}

func newMockSQLDB(responses []mockQueryResponse, recorded *[]string) *sql.DB {
	return sql.OpenDB(&mockConnector{responses: responses, recorded: recorded})
}

// --- Backend & Open tests ---

func TestBackendMetadataAndOpen(t *testing.T) {
	b := New()
	if b.Vendor() != "postgresql" {
		t.Errorf("Vendor() = %q, want %q", b.Vendor(), "postgresql")
	}
	if b.DisplayName() != "PostgreSQL" {
		t.Errorf("DisplayName() = %q, want %q", b.DisplayName(), "PostgreSQL")
	}
	if b.Operations() == nil || b.Features() == nil || b.SchemaEditor(nil) == nil || b.Introspection(nil) == nil {
		t.Fatal("expected non-nil backend components")
	}

	// Open with valid DSN succeeds lazily without live server.
	db, err := b.Open("postgres://user:pass@localhost:5432/appdb?sslmode=disable")
	if err != nil {
		t.Fatalf("Open(valid DSN) failed: %v", err)
	}
	_ = db.Close()

	// Open with keyword/value DSN including explicit TimeZone succeeds.
	db2, err := b.Open("host=localhost port=5432 user=postgres dbname=appdb TimeZone=America/New_York")
	if err != nil {
		t.Fatalf("Open(kv DSN) failed: %v", err)
	}
	_ = db2.Close()

	// Invalid DSN returns translated error.
	if _, err := b.Open("://bad-dsn"); err == nil {
		t.Error("expected error for malformed DSN")
	} else if !errors.Is(err, dberr.ErrDatabase) {
		t.Errorf("malformed DSN error = %T, want DatabaseError", err)
	}
}

// --- Error translation tests ---

func TestTranslateError(t *testing.T) {
	b := New()

	if b.TranslateError(nil) != nil {
		t.Error("TranslateError(nil) != nil")
	}

	already := dberr.NewIntegrityError("already", nil)
	if got := b.TranslateError(already); got != already {
		t.Errorf("TranslateError(already) = %v, want %v", got, already)
	}

	cases := []struct {
		code       string
		wantTarget error
	}{
		// IntegrityError (23xxx)
		{"23000", dberr.ErrIntegrity},
		{"23502", dberr.ErrIntegrity},
		{"23503", dberr.ErrIntegrity},
		{"23505", dberr.ErrIntegrity},
		{"23514", dberr.ErrIntegrity},
		{"23P01", dberr.ErrIntegrity},
		// DataError (22xxx)
		{"22001", dberr.ErrData},
		{"22003", dberr.ErrData},
		{"22007", dberr.ErrData},
		{"22012", dberr.ErrData},
		{"22P02", dberr.ErrData},
		// ProgrammingError (42xxx)
		{"42601", dberr.ErrProgramming},
		{"42703", dberr.ErrProgramming},
		{"42P01", dberr.ErrProgramming},
		{"42501", dberr.ErrProgramming},
		// OperationalError (08/57/40/53/55xxx)
		{"08006", dberr.ErrOperational},
		{"57014", dberr.ErrOperational},
		{"57P01", dberr.ErrOperational},
		{"40001", dberr.ErrOperational},
		{"40P01", dberr.ErrOperational},
		{"53200", dberr.ErrOperational},
		{"53300", dberr.ErrOperational},
		{"55P03", dberr.ErrOperational},
		// NotSupportedError (0Axxx)
		{"0A000", dberr.ErrNotSupported},
		// Fallback -> DatabaseError
		{"XX000", dberr.ErrDatabase},
		{"99000", dberr.ErrDatabase},
	}

	for _, tc := range cases {
		pgErr := &pgconn.PgError{
			Severity: "ERROR",
			Code:     tc.code,
			Message:  "synthetic error " + tc.code,
		}
		wrapped := errors.Join(pgErr)
		got := b.TranslateError(wrapped)
		if !errors.Is(got, tc.wantTarget) {
			t.Errorf("SQLSTATE %s: got %T (%v), want errors.Is(_, %v)", tc.code, got, got, tc.wantTarget)
		}
		if !errors.Is(got, dberr.ErrDatabase) {
			t.Errorf("SQLSTATE %s: got %T, expected DatabaseError parent", tc.code, got)
		}
		// Ensure fallback codes don't accidentally match a narrower subclass.
		if tc.wantTarget == dberr.ErrDatabase {
			if errors.Is(got, dberr.ErrIntegrity) || errors.Is(got, dberr.ErrProgramming) ||
				errors.Is(got, dberr.ErrOperational) || errors.Is(got, dberr.ErrData) || errors.Is(got, dberr.ErrNotSupported) {
				t.Errorf("SQLSTATE %s: fallback matched narrower class %T", tc.code, got)
			}
		}
	}

	// Non-PgError maps to DatabaseError.
	generic := errors.New("network timeout")
	if got := b.TranslateError(generic); !errors.Is(got, dberr.ErrDatabase) {
		t.Errorf("generic error translated = %T, want DatabaseError", got)
	}
}

// --- Operations tests ---

func TestPostgresOperationsSQL(t *testing.T) {
	ops := New().Operations()

	// QuoteName
	if got := ops.QuoteName("users"); got != `"users"` {
		t.Errorf("QuoteName(users) = %q", got)
	}
	if got := ops.QuoteName(`bad"col`); got != `"bad""col"` {
		t.Errorf("QuoteName(bad\"col) = %q", got)
	}
	if got := ops.QuoteName(`"already"`); got != `"already"` {
		t.Errorf("QuoteName(\"already\") = %q", got)
	}

	// Placeholders & basic metadata
	if ops.Placeholder(1) != "$1" || ops.Placeholder(12) != "$12" {
		t.Errorf("Placeholder mismatch: %q, %q", ops.Placeholder(1), ops.Placeholder(12))
	}
	if !ops.SupportsReturning() {
		t.Error("SupportsReturning() = false, want true")
	}
	if ops.MaxNameLength() != 63 {
		t.Errorf("MaxNameLength() = %d, want 63", ops.MaxNameLength())
	}
	if ops.RandomFunctionSQL() != "RANDOM()" {
		t.Errorf("RandomFunctionSQL() = %q", ops.RandomFunctionSQL())
	}
	if ops.NoLimitValue() != -1 {
		t.Errorf("NoLimitValue() = %d, want -1", ops.NoLimitValue())
	}
	if ops.CastSQL(`"x"`, "text") != `CAST("x" AS text)` {
		t.Errorf("CastSQL mismatch")
	}
	if got := ops.FormatForLike(`50%_off\now`); got != `50\%\_off\\now` {
		t.Errorf("FormatForLike = %q", got)
	}

	// LimitOffsetSQL
	limitCases := []struct {
		limit, offset int64
		want          string
	}{
		{10, 5, "LIMIT 10 OFFSET 5"},
		{10, 0, "LIMIT 10"},
		{-1, 5, "OFFSET 5"},
		{-1, 0, ""},
		{0, 0, "LIMIT 0"},
	}
	for _, tc := range limitCases {
		if got := ops.LimitOffsetSQL(tc.limit, tc.offset); got != tc.want {
			t.Errorf("LimitOffsetSQL(%d, %d) = %q, want %q", tc.limit, tc.offset, got, tc.want)
		}
	}

	// ForUpdateSQL
	if got := ops.ForUpdateSQL(false, false, nil, false); got != "FOR UPDATE" {
		t.Errorf("ForUpdateSQL basic = %q", got)
	}
	if got := ops.ForUpdateSQL(true, false, []string{`"auth_user"`}, true); got != `FOR NO KEY UPDATE OF "auth_user" NOWAIT` {
		t.Errorf("ForUpdateSQL noKey/of/nowait = %q", got)
	}
	if got := ops.ForUpdateSQL(false, true, []string{"t1", "t2"}, false); got != "FOR UPDATE OF t1, t2 SKIP LOCKED" {
		t.Errorf("ForUpdateSQL skipLocked = %q", got)
	}

	// Savepoints
	if ops.SavepointCreateSQL("sp_1") != "SAVEPOINT sp_1" ||
		ops.SavepointReleaseSQL("sp_1") != "RELEASE SAVEPOINT sp_1" ||
		ops.SavepointRollbackSQL("sp_1") != "ROLLBACK TO SAVEPOINT sp_1" {
		t.Error("Savepoint SQL mismatch")
	}

	// RegexLookupSQL
	if got, err := ops.RegexLookupSQL("regex", `"name"`, "$1"); err != nil || got != `"name" ~ $1` {
		t.Errorf("RegexLookupSQL(regex) = (%q, %v)", got, err)
	}
	if got, err := ops.RegexLookupSQL("iregex", `"name"`, "$1"); err != nil || got != `"name" ~* $1` {
		t.Errorf("RegexLookupSQL(iregex) = (%q, %v)", got, err)
	}
	if _, err := ops.RegexLookupSQL("bad", `"name"`, "$1"); !errors.Is(err, dberr.ErrProgramming) {
		t.Errorf("RegexLookupSQL(bad) err = %v, want ProgrammingError", err)
	}

	// LastInsertID executes SELECT LASTVAL()
	var recorded []string
	mockDB := newMockSQLDB([]mockQueryResponse{
		{
			matchSubstr: "LASTVAL()",
			columns:     []string{"lastval"},
			rows:        [][]driver.Value{{int64(42)}},
		},
	}, &recorded)
	defer mockDB.Close()

	id, err := ops.LastInsertID(context.Background(), mockDB, "books", "id")
	if err != nil || id != 42 {
		t.Fatalf("LastInsertID = (%d, %v), want (42, nil)", id, err)
	}
	if len(recorded) != 1 || recorded[0] != "SELECT LASTVAL()" {
		t.Errorf("LastInsertID query = %v, want [SELECT LASTVAL()]", recorded)
	}
}

func TestPostgresOperationsTemporalSQL(t *testing.T) {
	ops := New().Operations()

	// DateExtractSQL
	extractCases := []struct {
		lookup string
		expr   string
		want   string
	}{
		{"year", `"d"`, `EXTRACT(YEAR FROM "d")`},
		{"quarter", `"d"`, `EXTRACT(QUARTER FROM "d")`},
		{"month", `"d"`, `EXTRACT(MONTH FROM "d")`},
		{"day", `"d"`, `EXTRACT(DAY FROM "d")`},
		{"week", `"d"`, `EXTRACT(WEEK FROM "d")`},
		{"week_day", `"d"`, `EXTRACT(DOW FROM "d") + 1`},
		{"iso_week_day", `"d"`, `EXTRACT(ISODOW FROM "d")`},
		{"iso_year", `"d"`, `EXTRACT(ISOYEAR FROM "d")`},
	}
	for _, tc := range extractCases {
		got, args, err := ops.DateExtractSQL(tc.lookup, tc.expr, []any{"p1"})
		if err != nil || got != tc.want || len(args) != 1 || args[0] != "p1" {
			t.Errorf("DateExtractSQL(%q) = (%q, %v, %v), want %q", tc.lookup, got, args, err, tc.want)
		}
	}
	if _, _, err := ops.DateExtractSQL("bad;sql", `"d"`, nil); !errors.Is(err, dberr.ErrProgramming) {
		t.Errorf("DateExtractSQL(invalid) err = %v, want ProgrammingError", err)
	}

	// DatetimeExtractSQL with timezone & offset sign inversion
	got, args, err := ops.DatetimeExtractSQL("hour", `"ts"`, nil, "America/New_York")
	if err != nil || got != `EXTRACT(HOUR FROM "ts" AT TIME ZONE ?)` || len(args) != 1 || args[0] != "America/New_York" {
		t.Errorf("DatetimeExtractSQL(hour, tz) = (%q, %v, %v)", got, args, err)
	}
	got, args, err = ops.DatetimeExtractSQL("second", `COALESCE("ts", $1)`, []any{"2024-01-01"}, "+03:00")
	if err != nil || got != `EXTRACT(SECOND FROM DATE_TRUNC('second', COALESCE("ts", $1) AT TIME ZONE ?))` ||
		len(args) != 2 || args[0] != "2024-01-01" || args[1] != "-03:00" {
		t.Errorf("DatetimeExtractSQL(second, +03:00) = (%q, %v, %v)", got, args, err)
	}
	got, args, err = ops.DatetimeExtractSQL("iso_week_day", `"ts"`, nil, "")
	if err != nil || got != `EXTRACT(ISODOW FROM "ts")` || len(args) != 0 {
		t.Errorf("DatetimeExtractSQL(iso_week_day, no tz) = (%q, %v, %v)", got, args, err)
	}

	// TimeExtractSQL
	got, _, err = ops.TimeExtractSQL("second", `"tm"`, nil)
	if err != nil || got != `EXTRACT(SECOND FROM DATE_TRUNC('second', "tm"))` {
		t.Errorf("TimeExtractSQL(second) = (%q, %v)", got, err)
	}
	got, _, err = ops.TimeExtractSQL("minute", `"tm"`, nil)
	if err != nil || got != `EXTRACT(MINUTE FROM "tm")` {
		t.Errorf("TimeExtractSQL(minute) = (%q, %v)", got, err)
	}

	// TruncSQL
	got, args, err = ops.DateTruncSQL("month", `"d"`, nil, "")
	if err != nil || got != `DATE_TRUNC('month', "d")` || len(args) != 0 {
		t.Errorf("DateTruncSQL = (%q, %v, %v)", got, args, err)
	}
	got, args, err = ops.DatetimeTruncSQL("day", `"ts"`, []any{1}, "UTC")
	if err != nil || got != `DATE_TRUNC('day', "ts" AT TIME ZONE ?)` || len(args) != 2 || args[0] != 1 || args[1] != "UTC" {
		t.Errorf("DatetimeTruncSQL = (%q, %v, %v)", got, args, err)
	}
	got, args, err = ops.TimeTruncSQL("hour", `"tm"`, nil, "-05:30")
	if err != nil || got != `DATE_TRUNC('hour', "tm" AT TIME ZONE ?)::time` || len(args) != 1 || args[0] != "+05:30" {
		t.Errorf("TimeTruncSQL = (%q, %v, %v)", got, args, err)
	}

	// Cast date/time
	got, args, err = ops.DatetimeCastDateSQL(`"ts"`, nil, "Europe/London")
	if err != nil || got != `("ts" AT TIME ZONE ?)::date` || len(args) != 1 || args[0] != "Europe/London" {
		t.Errorf("DatetimeCastDateSQL = (%q, %v, %v)", got, args, err)
	}
	got, args, err = ops.DatetimeCastTimeSQL(`"ts"`, nil, "")
	if err != nil || got != `("ts")::time` || len(args) != 0 {
		t.Errorf("DatetimeCastTimeSQL = (%q, %v, %v)", got, args, err)
	}
}

func TestPostgresOperationsAdapters(t *testing.T) {
	ops := New().Operations()

	if v, err := ops.AdaptDateValue(types.NewDate(2025, time.February, 3)); err != nil || v != "2025-02-03" {
		t.Errorf("AdaptDateValue = (%v, %v)", v, err)
	}
	if _, err := ops.AdaptDateValue(types.Date{}); !errors.Is(err, dberr.ErrData) {
		t.Errorf("AdaptDateValue(zero) err = %v, want DataError", err)
	}

	dt := time.Date(2025, time.March, 4, 10, 20, 30, 45000, time.UTC)
	if v, err := ops.AdaptDatetimeValue(dt); err != nil || v != dt {
		t.Errorf("AdaptDatetimeValue = (%v, %v)", v, err)
	}

	if v, err := ops.AdaptTimeValue(types.NewTime(8, 9, 10, 7)); err != nil || v != "08:09:10.000007" {
		t.Errorf("AdaptTimeValue = (%v, %v)", v, err)
	}

	if v, err := ops.AdaptDurationValue(types.DurationFromMicroseconds(1234567)); err != nil || v != "00:00:01.234567" {
		t.Errorf("AdaptDurationValue(+us) = (%v, %v)", v, err)
	}
	if v, err := ops.AdaptDurationValue(types.Duration(-5 * time.Second)); err != nil || v != "-00:00:05" {
		t.Errorf("AdaptDurationValue(-5s) = (%v, %v)", v, err)
	}
	if v, err := ops.AdaptDurationValue(types.Duration(26*time.Hour + 3*time.Minute)); err != nil || v != "26:03:00" {
		t.Errorf("AdaptDurationValue(26h3m) = (%v, %v)", v, err)
	}

	u, err := types.ParseUUID("550e8400-e29b-41d4-a716-446655440000")
	if err != nil {
		t.Fatal(err)
	}
	if v, err := ops.AdaptUUIDValue(u); err != nil || v != "550e8400-e29b-41d4-a716-446655440000" {
		t.Errorf("AdaptUUIDValue = (%v, %v), want hyphenated UUID", v, err)
	}

	dec, _ := types.ParseDecimal("42.5")
	if v, err := ops.AdaptDecimalValue(dec, 6, 2); err != nil || v != "42.50" {
		t.Errorf("AdaptDecimalValue = (%v, %v)", v, err)
	}
}

// --- Features tests ---

func TestPostgresFeatures(t *testing.T) {
	f := New().Features()

	trueFlags := []struct {
		name string
		val  bool
	}{
		{"CanReturnColumnsFromInsert", f.CanReturnColumnsFromInsert()},
		{"CanReturnRowsFromInsert", f.CanReturnRowsFromInsert()},
		{"CanReturnColumnsFromBulkInsert", f.CanReturnColumnsFromBulkInsert()},
		{"SupportsReturningOnUpdate", f.SupportsReturningOnUpdate()},
		{"SupportsTransactions", f.SupportsTransactions()},
		{"UsesSavepoints", f.UsesSavepoints()},
		{"CanReleaseSavepoints", f.CanReleaseSavepoints()},
		{"CanRollbackDDL", f.CanRollbackDDL()},
		{"SupportsCombinedAlters", f.SupportsCombinedAlters()},
		{"CanRenameIndex", f.CanRenameIndex()},
		{"CanCreateInlineFK", f.CanCreateInlineFK()},
		{"IndexesForeignKeys", f.IndexesForeignKeys()},
		{"SupportsSelectForUpdate", f.SupportsSelectForUpdate()},
		{"SupportsSelectForUpdateNowait", f.SupportsSelectForUpdateNowait()},
		{"SupportsSelectForUpdateSkipLocked", f.SupportsSelectForUpdateSkipLocked()},
		{"SupportsSelectForUpdateOf", f.SupportsSelectForUpdateOf()},
		{"CanDistinctOnFields", f.CanDistinctOnFields()},
		{"HasNativeUUIDField", f.HasNativeUUIDField()},
		{"HasNativeJSONField", f.HasNativeJSONField()},
		{"HasNativeDurationField", f.HasNativeDurationField()},
		{"SupportsTimezones", f.SupportsTimezones()},
		{"SupportsPartialIndexes", f.SupportsPartialIndexes()},
		{"SupportsExpressionIndexes", f.SupportsExpressionIndexes()},
		{"SupportsDeferrableUniqueConstraints", f.SupportsDeferrableUniqueConstraints()},
		{"SupportsNullsDistinctUniqueConstraints", f.SupportsNullsDistinctUniqueConstraints()},
		{"SupportsUpdateConflicts", f.SupportsUpdateConflicts()},
		{"SupportsUpdateConflictsWithTarget", f.SupportsUpdateConflictsWithTarget()},
		{"SupportsCompositePrimaryKeys", f.SupportsCompositePrimaryKeys()},
		{"SupportsGeneratedColumns", f.SupportsGeneratedColumns()},
		{"SupportsStoredGeneratedColumns", f.SupportsStoredGeneratedColumns()},
		{"SupportsOverClause", f.SupportsOverClause()},
		{"SupportsAggregateFilterClause", f.SupportsAggregateFilterClause()},
		{"SupportsTemporalSubtraction", f.SupportsTemporalSubtraction()},
		{"SupportsComments", f.SupportsComments()},
		{"SupportsUnlimitedCharField", f.SupportsUnlimitedCharField()},
		{"NullsOrderLargest", f.NullsOrderLargest()},
		{"GreatestLeastIgnoresNulls", f.GreatestLeastIgnoresNulls()},
		{"SupportsSlicingOrderingInCompound", f.SupportsSlicingOrderingInCompound()},
		{"SupportsTupleLookups", f.SupportsTupleLookups()},
	}
	for _, tc := range trueFlags {
		if !tc.val {
			t.Errorf("Features.%s() = false, want true", tc.name)
		}
	}

	falseFlags := []struct {
		name string
		val  bool
	}{
		{"SupportsVirtualGeneratedColumns", f.SupportsVirtualGeneratedColumns()},
		{"OrderByNullsFirst", f.OrderByNullsFirst()},
		{"HasCaseInsensitiveLike", f.HasCaseInsensitiveLike()},
		{"RequiresLiteralDefaults", f.RequiresLiteralDefaults()},
		{"SupportsCommentsInline", f.SupportsCommentsInline()},
		{"InterpretsEmptyStringsAsNulls", f.InterpretsEmptyStringsAsNulls()},
		{"SupportsLogicalXOR", f.SupportsLogicalXOR()},
	}
	for _, tc := range falseFlags {
		if tc.val {
			t.Errorf("Features.%s() = true, want false", tc.name)
		}
	}
}

// --- SchemaEditor QuoteValue & DDL generation tests ---

func TestSchemaEditorQuoteValue(t *testing.T) {
	se := New().SchemaEditor(&recordingExecutor{})

	uid, _ := types.ParseUUID("550e8400-e29b-41d4-a716-446655440000")
	dec, _ := types.ParseDecimal("19.95")

	cases := []struct {
		in   any
		want string
	}{
		{nil, "NULL"},
		{true, "true"},
		{false, "false"},
		{42, "42"},
		{int64(-99), "-99"},
		{float64(3.5), "3.5"},
		{math.NaN(), "'NaN'::double precision"},
		{math.Inf(1), "'Infinity'::double precision"},
		{math.Inf(-1), "'-Infinity'::double precision"},
		{dec, "19.95"},
		{"O'Reilly", "'O''Reilly'"},
		{[]byte{0xde, 0xad, 0xbe, 0xef}, `'\xdeadbeef'`},
		{types.NewDate(2025, time.January, 15), "'2025-01-15'"},
		{time.Date(2025, 1, 15, 12, 30, 0, 0, time.UTC), "'2025-01-15 12:30:00+00:00'"},
		{time.Date(2025, 1, 15, 12, 30, 0, 5000, time.UTC), "'2025-01-15 12:30:00.000005+00:00'"},
		{types.NewTime(9, 8, 7, 123), "'09:08:07.000123'"},
		{types.DurationFromMicroseconds(1500000), "'00:00:01.500000'"},
		{uid, "'550e8400-e29b-41d4-a716-446655440000'"},
	}
	for _, tc := range cases {
		got, err := se.QuoteValue(tc.in)
		if err != nil || got != tc.want {
			t.Errorf("QuoteValue(%#v) = (%q, %v), want %q", tc.in, got, err, tc.want)
		}
	}

	if _, err := se.QuoteValue("bad\x00nul"); !errors.Is(err, dberr.ErrData) {
		t.Errorf("QuoteValue(NUL) err = %v, want DataError", err)
	}
}

func TestSchemaEditorCreateTableAndFieldTypes(t *testing.T) {
	ctx := context.Background()
	rec := &recordingExecutor{}
	se := New().SchemaEditor(rec)

	err := se.CreateTable(ctx, backend.TableSpec{
		Name:       "articles",
		Comment:    "Blog articles",
		Tablespace: "fast_ssd",
		Columns: []backend.ColumnSpec{
			{Name: "id", Type: "BigAutoField", PrimaryKey: true, AutoIncrement: true},
			{Name: "title", Type: "CharField", MaxLength: 150, Comment: "Article title"},
			{Name: "slug", Type: "CharField"}, // unlimited varchar
			{Name: "body", Type: "TextField"},
			{Name: "published", Type: "BooleanField", HasDefault: true, Default: false},
			{Name: "views", Type: "PositiveIntegerField"},
			{Name: "rating", Type: "FloatField", Nullable: true},
			{Name: "price", Type: "DecimalField", MaxDigits: 10, DecimalPlaces: 2},
			{Name: "pub_date", Type: "DateField"},
			{Name: "created_at", Type: "DateTimeField"},
			{Name: "pub_time", Type: "TimeField"},
			{Name: "read_dur", Type: "DurationField"},
			{Name: "uuid", Type: "UUIDField", Unique: true},
			{Name: "raw_blob", Type: "BinaryField", Nullable: true},
			{Name: "meta", Type: "JSONField"},
			{Name: "ip", Type: "GenericIPAddressField", Nullable: true},
			{Name: "full_label", Type: "TextField", GeneratedSQL: `"title" || '!'`, GeneratedPersisted: true},
			{
				Name: "author_id",
				Type: "BigIntegerField",
				References: &backend.ForeignKeySpec{
					ToTable:          "authors",
					ToColumn:         "id",
					OnDelete:         types.CASCADE,
					CreateConstraint: true,
				},
			},
		},
		Constraints: []backend.ConstraintSpec{
			{Name: "chk_views", Type: backend.ConstraintCheck, CheckSQL: `"views" < 1000000`},
		},
		Indexes: []backend.IndexSpec{
			{Name: "idx_articles_title", Columns: []string{"title"}, Orders: []string{"DESC"}},
		},
	})
	if err != nil {
		t.Fatalf("CreateTable failed: %v", err)
	}

	sqls := rec.sqls()
	if len(sqls) != 5 {
		t.Fatalf("got %d statements, want 5 (CREATE TABLE, COMMENT TABLE, COMMENT COL, FK INDEX, EXPLICIT INDEX): %v", len(sqls), sqls)
	}

	createSQL := sqls[0]
	expectedFragments := []string{
		`CREATE TABLE "articles"`,
		`"id" bigint NOT NULL GENERATED BY DEFAULT AS IDENTITY PRIMARY KEY`,
		`"title" varchar(150) NOT NULL`,
		`"slug" varchar NOT NULL`,
		`"body" text NOT NULL`,
		`"published" boolean DEFAULT false NOT NULL`,
		`"views" integer NOT NULL CHECK ("views" >= 0)`,
		`"rating" double precision`,
		`"price" numeric(10, 2) NOT NULL`,
		`"pub_date" date NOT NULL`,
		`"created_at" timestamp with time zone NOT NULL`,
		`"pub_time" time NOT NULL`,
		`"read_dur" interval NOT NULL`,
		`"uuid" uuid NOT NULL UNIQUE`,
		`"raw_blob" bytea`,
		`"meta" jsonb NOT NULL`,
		`"ip" inet`,
		`"full_label" text GENERATED ALWAYS AS ("title" || '!') STORED NOT NULL`,
		`"author_id" bigint NOT NULL REFERENCES "authors" ("id") ON DELETE CASCADE DEFERRABLE INITIALLY DEFERRED`,
		`CONSTRAINT "chk_views" CHECK ("views" < 1000000)`,
		`TABLESPACE "fast_ssd"`,
	}
	for _, frag := range expectedFragments {
		if !strings.Contains(createSQL, frag) {
			t.Errorf("CREATE TABLE missing %q\nfull SQL: %s", frag, createSQL)
		}
	}

	if sqls[1] != `COMMENT ON TABLE "articles" IS 'Blog articles'` {
		t.Errorf("table comment SQL = %q", sqls[1])
	}
	if sqls[2] != `COMMENT ON COLUMN "articles"."title" IS 'Article title'` {
		t.Errorf("col comment SQL = %q", sqls[2])
	}
	if !strings.HasPrefix(sqls[3], `CREATE INDEX `) || !strings.Contains(sqls[3], `ON "articles" ("author_id")`) {
		t.Errorf("standalone FK index SQL = %q", sqls[3])
	}
	if sqls[4] != `CREATE INDEX "idx_articles_title" ON "articles" ("title" DESC)` {
		t.Errorf("explicit index SQL = %q", sqls[4])
	}

	// Virtual generated columns must be rejected with NotSupportedError.
	err = se.CreateTable(ctx, backend.TableSpec{
		Name: "bad_gen",
		Columns: []backend.ColumnSpec{
			{Name: "v", Type: "IntegerField", GeneratedSQL: "1 + 1", GeneratedPersisted: false},
		},
	})
	if !errors.Is(err, dberr.ErrNotSupported) {
		t.Errorf("virtual generated column err = %v, want NotSupportedError", err)
	}
}

func TestSchemaEditorMutationsConstraintsAndIndexes(t *testing.T) {
	ctx := context.Background()
	rec := &recordingExecutor{}
	se := New().SchemaEditor(rec)

	// DropTable / RenameTable / DropColumn
	_ = se.DropTable(ctx, "articles", true)
	_ = se.DropTable(ctx, "articles", false)
	_ = se.RenameTable(ctx, "articles", "posts")
	_ = se.DropColumn(ctx, "posts", "legacy_col")

	// AddColumn with FK creates standalone index
	err := se.AddColumn(ctx, "posts", backend.ColumnSpec{
		Name: "category_id",
		Type: "IntegerField",
		References: &backend.ForeignKeySpec{
			ToTable:          "categories",
			ToColumn:         "id",
			OnDelete:         types.SET_NULL,
			CreateConstraint: true,
			ConstraintName:   "fk_posts_category",
		},
		Nullable: true,
	})
	if err != nil {
		t.Fatalf("AddColumn failed: %v", err)
	}

	// AlterColumn: rename, type change with USING, nullability, default
	err = se.AlterColumn(ctx, "posts",
		backend.ColumnSpec{Name: "code", Type: "CharField", MaxLength: 10, Nullable: true},
		backend.ColumnSpec{Name: "ref_code", Type: "IntegerField", Nullable: false, HasDefault: true, Default: 0},
	)
	if err != nil {
		t.Fatalf("AlterColumn (set) failed: %v", err)
	}
	err = se.AlterColumn(ctx, "posts",
		backend.ColumnSpec{Name: "ref_code", Type: "IntegerField", Nullable: false, HasDefault: true, Default: 0},
		backend.ColumnSpec{Name: "ref_code", Type: "IntegerField", Nullable: true, HasDefault: false},
	)
	if err != nil {
		t.Fatalf("AlterColumn (drop) failed: %v", err)
	}

	// CreateIndex / DropIndex: partial WHERE, expression, INCLUDE, USING
	err = se.CreateIndex(ctx, "posts", backend.IndexSpec{
		Name:        "idx_posts_gin",
		Type:        "gin",
		Columns:     []string{"meta"},
		OpClasses:   []string{"jsonb_path_ops"},
		Include:     []string{"title"},
		Where:       `"published" = true`,
		Tablespace:  "idx_ts",
	})
	if err != nil {
		t.Fatalf("CreateIndex(gin) failed: %v", err)
	}
	err = se.CreateIndex(ctx, "posts", backend.IndexSpec{
		Name:        "idx_posts_lower_slug",
		Unique:      true,
		Expressions: []string{`LOWER("slug")`},
	})
	if err != nil {
		t.Fatalf("CreateIndex(expr) failed: %v", err)
	}
	_ = se.DropIndex(ctx, "posts", "idx_posts_gin")

	// AddConstraint / DropConstraint
	fFalse := false
	_ = se.AddConstraint(ctx, "posts", backend.ConstraintSpec{
		Name:          "uniq_posts_nulls_not_distinct",
		Type:          backend.ConstraintUnique,
		Columns:       []string{"slug"},
		NullsDistinct: &fFalse,
		Include:       []string{"title"},
		Deferrable:    backend.DeferrableDeferred,
	})
	_ = se.AddConstraint(ctx, "posts", backend.ConstraintSpec{
		Name:     "chk_posts_len",
		Type:     backend.ConstraintCheck,
		CheckSQL: `char_length("title") > 0`,
	})
	_ = se.AddConstraint(ctx, "bookings", backend.ConstraintSpec{
		Name:       "excl_bookings_overlap",
		Type:       backend.ConstraintExclusion,
		CheckSQL:   `USING gist ("room" WITH =, "during" WITH &&)`,
		Deferrable: backend.DeferrableImmediate,
	})
	_ = se.DropConstraint(ctx, "posts", "chk_posts_len")

	wantContains := []string{
		`DROP TABLE "articles" CASCADE`,
		`DROP TABLE "articles"`,
		`ALTER TABLE "articles" RENAME TO "posts"`,
		`ALTER TABLE "posts" DROP COLUMN "legacy_col" CASCADE`,
		`ALTER TABLE "posts" ADD COLUMN "category_id" integer CONSTRAINT "fk_posts_category" REFERENCES "categories" ("id") ON DELETE SET NULL DEFERRABLE INITIALLY DEFERRED`,
		`ON "posts" ("category_id")`,
		`ALTER TABLE "posts" RENAME COLUMN "code" TO "ref_code"`,
		`ALTER TABLE "posts" ALTER COLUMN "ref_code" TYPE integer USING "ref_code"::integer`,
		`ALTER TABLE "posts" ALTER COLUMN "ref_code" SET NOT NULL`,
		`ALTER TABLE "posts" ALTER COLUMN "ref_code" SET DEFAULT 0`,
		`ALTER TABLE "posts" ALTER COLUMN "ref_code" DROP NOT NULL`,
		`ALTER TABLE "posts" ALTER COLUMN "ref_code" DROP DEFAULT`,
		`CREATE INDEX "idx_posts_gin" ON "posts" USING gin ("meta" jsonb_path_ops) INCLUDE ("title") TABLESPACE "idx_ts" WHERE "published" = true`,
		`CREATE UNIQUE INDEX "idx_posts_lower_slug" ON "posts" (LOWER("slug"))`,
		`DROP INDEX IF EXISTS "idx_posts_gin"`,
		`ALTER TABLE "posts" ADD CONSTRAINT "uniq_posts_nulls_not_distinct" UNIQUE NULLS NOT DISTINCT ("slug") INCLUDE ("title") DEFERRABLE INITIALLY DEFERRED`,
		`ALTER TABLE "posts" ADD CONSTRAINT "chk_posts_len" CHECK (char_length("title") > 0)`,
		`ALTER TABLE "bookings" ADD CONSTRAINT "excl_bookings_overlap" EXCLUDE USING gist ("room" WITH =, "during" WITH &&) DEFERRABLE INITIALLY IMMEDIATE`,
		`ALTER TABLE "posts" DROP CONSTRAINT "chk_posts_len"`,
	}

	joined := strings.Join(rec.sqls(), "\n")
	for _, want := range wantContains {
		if !strings.Contains(joined, want) {
			t.Errorf("missing expected DDL statement: %s\nActual SQLs:\n%s", want, joined)
		}
	}
}

// --- Introspection unit tests using mock sql.OpenDB ---

func TestPostgresIntrospection(t *testing.T) {
	ctx := context.Background()

	db := newMockSQLDB([]mockQueryResponse{
		{
			matchSubstr: "FROM pg_catalog.pg_class c",
			columns:     []string{"relname"},
			rows: [][]driver.Value{
				{"authors"},
				{"books"},
			},
		},
		{
			matchSubstr: "FROM pg_catalog.pg_attribute a",
			columns: []string{
				"column_name", "formatted_type", "type_oid", "type_name",
				"type_mod", "internal_size", "is_nullable", "column_default",
				"collation", "is_identity",
			},
			rows: [][]driver.Value{
				{"id", "integer", int64(23), "int4", int64(-1), int64(4), false, nil, "", true},
				{"title", "character varying(120)", int64(1043), "varchar", int64(124), int64(-1), false, "'Untitled'::character varying", "C", false},
				{"price", "numeric(10,2)", int64(1700), "numeric", int64((10<<16)|2 + 4), int64(-1), true, nil, "", false},
				{"meta", "jsonb", int64(3802), "jsonb", int64(-1), int64(-1), true, nil, "", false},
				{"uid", "uuid", int64(2950), "uuid", int64(-1), int64(16), false, nil, "", false},
			},
		},
		{
			matchSubstr: "FROM pg_catalog.pg_constraint c",
			columns:     []string{"conname", "contype", "attname", "fktable", "fkcol"},
			rows: [][]driver.Value{
				{"books_pkey", "p", "id", "", ""},
				{"books_author_fk", "f", "author_id", "authors", "id"},
				{"chk_price", "c", "price", "", ""},
			},
		},
		{
			matchSubstr: "FROM pg_catalog.pg_index i",
			columns:     []string{"indexname", "indisunique", "indisprimary", "amname", "attname", "ordering"},
			rows: [][]driver.Value{
				{"books_pkey", true, true, "btree", "id", "ASC"},
				{"idx_books_title", false, false, "btree", "title", "DESC"},
			},
		},
	}, nil)
	defer db.Close()

	intro := New().Introspection(db)

	tables, err := intro.TableNames(ctx, false)
	if err != nil || len(tables) != 2 || tables[0] != "authors" || tables[1] != "books" {
		t.Fatalf("TableNames = (%v, %v)", tables, err)
	}

	cols, err := intro.TableDescription(ctx, "books")
	if err != nil || len(cols) != 5 {
		t.Fatalf("TableDescription = (%d cols, %v)", len(cols), err)
	}
	if cols[0].FieldType != "AutoField" || cols[0].Nullable {
		t.Errorf("col[0] = %+v", cols[0])
	}
	if cols[1].FieldType != "CharField" || cols[1].DisplaySize != 120 || cols[1].Collation != "C" || !cols[1].Default.Valid {
		t.Errorf("col[1] = %+v", cols[1])
	}
	if cols[2].FieldType != "DecimalField" || cols[2].Precision != 10 || cols[2].Scale != 2 || !cols[2].Nullable {
		t.Errorf("col[2] = %+v", cols[2])
	}
	if cols[3].FieldType != "JSONField" || cols[4].FieldType != "UUIDField" {
		t.Errorf("col[3], col[4] = %+v, %+v", cols[3], cols[4])
	}

	cons, err := intro.Constraints(ctx, "books")
	if err != nil {
		t.Fatalf("Constraints failed: %v", err)
	}
	if pk := cons["books_pkey"]; !pk.PrimaryKey || len(pk.Columns) != 1 || pk.Columns[0] != "id" {
		t.Errorf("books_pkey = %+v", pk)
	}
	if fk := cons["books_author_fk"]; fk.ForeignKey == nil || fk.ForeignKey.Table != "authors" || fk.ForeignKey.Column != "id" {
		t.Errorf("books_author_fk = %+v", fk)
	}
	if idx := cons["idx_books_title"]; !idx.Index || len(idx.Orders) != 1 || idx.Orders[0] != "DESC" {
		t.Errorf("idx_books_title in Constraints = %+v", idx)
	}

	idxs, err := intro.Indexes(ctx, "books")
	if err != nil {
		t.Fatalf("Indexes failed: %v", err)
	}
	if len(idxs) != 2 || idxs["idx_books_title"].Type != "btree" {
		t.Errorf("Indexes = %+v", idxs)
	}
}

// --- Optional live PostgreSQL integration test ---

func TestLivePostgreSQLIntegration(t *testing.T) {
	dsn := os.Getenv("ORMTEST_PG_DSN")
	if dsn == "" {
		t.Skip("ORMTEST_PG_DSN not set; skipping live PostgreSQL integration tests")
	}

	b := New()
	db, err := b.Open(dsn)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	defer db.Close()

	ctx := context.Background()
	if err := db.PingContext(ctx); err != nil {
		t.Fatalf("PingContext failed: %v", err)
	}

	se := b.SchemaEditor(db)
	intro := b.Introspection(db)

	_ = se.DropTable(ctx, "pgtest_books", true)
	_ = se.DropTable(ctx, "pgtest_authors", true)
	t.Cleanup(func() {
		_ = se.DropTable(ctx, "pgtest_books", true)
		_ = se.DropTable(ctx, "pgtest_authors", true)
	})

	err = se.CreateTable(ctx, backend.TableSpec{
		Name: "pgtest_authors",
		Columns: []backend.ColumnSpec{
			{Name: "id", Type: "AutoField", PrimaryKey: true, AutoIncrement: true},
			{Name: "name", Type: "CharField", MaxLength: 100},
			{Name: "uid", Type: "UUIDField", Unique: true},
		},
	})
	if err != nil {
		t.Fatalf("CreateTable(pgtest_authors) failed: %v", err)
	}

	err = se.CreateTable(ctx, backend.TableSpec{
		Name: "pgtest_books",
		Columns: []backend.ColumnSpec{
			{Name: "id", Type: "BigAutoField", PrimaryKey: true, AutoIncrement: true},
			{Name: "title", Type: "CharField", MaxLength: 200},
			{
				Name: "author_id",
				Type: "IntegerField",
				References: &backend.ForeignKeySpec{
					ToTable:          "pgtest_authors",
					ToColumn:         "id",
					OnDelete:         types.CASCADE,
					CreateConstraint: true,
				},
			},
			{Name: "meta", Type: "JSONField", Nullable: true},
			{Name: "dur", Type: "DurationField", Nullable: true},
		},
	})
	if err != nil {
		t.Fatalf("CreateTable(pgtest_books) failed: %v", err)
	}

	uid := types.NewUUID()
	adaptedUID, _ := b.Operations().AdaptUUIDValue(uid)
	if _, err := db.ExecContext(ctx, `INSERT INTO pgtest_authors (name, uid) VALUES ($1, $2)`, "Alice", adaptedUID); err != nil {
		t.Fatalf("insert author failed: %v", err)
	}
	lastID, err := b.Operations().LastInsertID(ctx, db, "pgtest_authors", "id")
	if err != nil || lastID < 1 {
		t.Fatalf("LastInsertID = (%d, %v)", lastID, err)
	}

	// Duplicate unique UUID triggers IntegrityError via TranslateError.
	_, err = db.ExecContext(ctx, `INSERT INTO pgtest_authors (name, uid) VALUES ($1, $2)`, "Bob", adaptedUID)
	if !errors.Is(b.TranslateError(err), dberr.ErrIntegrity) {
		t.Errorf("duplicate insert translated = %v, want IntegrityError", b.TranslateError(err))
	}

	cols, err := intro.TableDescription(ctx, "pgtest_books")
	if err != nil || len(cols) != 5 {
		t.Fatalf("TableDescription(pgtest_books) = (%d, %v)", len(cols), err)
	}
	cons, err := intro.Constraints(ctx, "pgtest_books")
	if err != nil || len(cons) == 0 {
		t.Fatalf("Constraints(pgtest_books) = (%v, %v)", cons, err)
	}
}
