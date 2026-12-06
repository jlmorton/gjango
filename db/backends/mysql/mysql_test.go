package mysql_test

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"math"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	mysqldriver "github.com/go-sql-driver/mysql"

	"github.com/go-django-orm/go-django-orm/db/backend"
	"github.com/go-django-orm/go-django-orm/db/backends/mysql"
	"github.com/go-django-orm/go-django-orm/db/conn"
	"github.com/go-django-orm/go-django-orm/db/dberr"
	"github.com/go-django-orm/go-django-orm/db/types"
)

// --- Lightweight recording *sql.DB mock driver ---

type recordedQuery struct {
	SQL  string
	Args []any
}

type scriptedResult struct {
	Columns []string
	Rows    [][]driver.Value
}

type mockStore struct {
	mu      sync.Mutex
	queries []recordedQuery
	matcher func(query string, args []driver.NamedValue) (scriptedResult, bool)
}

func (m *mockStore) record(query string, args []driver.NamedValue) {
	m.mu.Lock()
	defer m.mu.Unlock()
	plainArgs := make([]any, len(args))
	for i, a := range args {
		plainArgs[i] = a.Value
	}
	m.queries = append(m.queries, recordedQuery{SQL: query, Args: plainArgs})
}

func (m *mockStore) sqls() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]string, len(m.queries))
	for i, q := range m.queries {
		out[i] = q.SQL
	}
	return out
}

func (m *mockStore) lastSQL() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.queries) == 0 {
		return ""
	}
	return m.queries[len(m.queries)-1].SQL
}

type mockConnector struct {
	store *mockStore
}

func (c *mockConnector) Connect(context.Context) (driver.Conn, error) {
	return &mockConn{store: c.store}, nil
}

func (c *mockConnector) Driver() driver.Driver {
	return mockDriver{}
}

type mockDriver struct{}

func (mockDriver) Open(string) (driver.Conn, error) {
	return &mockConn{store: &mockStore{}}, nil
}

type mockConn struct {
	store *mockStore
}

func (*mockConn) Prepare(string) (driver.Stmt, error) { return nil, errors.New("not implemented") }
func (*mockConn) Close() error                        { return nil }
func (*mockConn) Begin() (driver.Tx, error)           { return &mockTx{}, nil }

func (c *mockConn) ExecContext(_ context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	c.store.record(query, args)
	return driver.RowsAffected(1), nil
}

func (c *mockConn) QueryContext(_ context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	c.store.record(query, args)
	if c.store.matcher != nil {
		if res, ok := c.store.matcher(query, args); ok {
			return &mockRows{cols: res.Columns, rows: res.Rows}, nil
		}
	}
	return &mockRows{cols: []string{"col"}}, nil
}

type mockTx struct{}

func (*mockTx) Commit() error   { return nil }
func (*mockTx) Rollback() error { return nil }

type mockRows struct {
	cols []string
	rows [][]driver.Value
	idx  int
}

func (r *mockRows) Columns() []string { return r.cols }
func (r *mockRows) Close() error      { return nil }
func (r *mockRows) Next(dest []driver.Value) error {
	if r.idx >= len(r.rows) {
		return io.EOF
	}
	copy(dest, r.rows[r.idx])
	r.idx++
	return nil
}

func newMockDB(t *testing.T, matcher func(query string, args []driver.NamedValue) (scriptedResult, bool)) (*sql.DB, *mockStore) {
	t.Helper()
	store := &mockStore{matcher: matcher}
	db := sql.OpenDB(&mockConnector{store: store})
	t.Cleanup(func() { _ = db.Close() })
	return db, store
}

// --- Tests ---

func TestBackendMetadataAndOpenDSN(t *testing.T) {
	b := mysql.New()
	if b.Vendor() != "mysql" {
		t.Errorf("Vendor() = %q, want %q", b.Vendor(), "mysql")
	}
	if b.DisplayName() != "MySQL" {
		t.Errorf("DisplayName() = %q, want %q", b.DisplayName(), "MySQL")
	}

	// Open without parseTime -> normalized with parseTime=true without dialing immediately
	db, err := b.Open("user:pass@tcp(127.0.0.1:3306)/appdb?charset=utf8mb4")
	if err != nil {
		t.Fatalf("Open(valid DSN) failed: %v", err)
	}
	_ = db.Close()

	// Open with explicit parseTime=false -> accepted cleanly
	db2, err := b.Open("user:pass@tcp(127.0.0.1:3306)/appdb?parseTime=false")
	if err != nil {
		t.Fatalf("Open(explicit parseTime=false) failed: %v", err)
	}
	_ = db2.Close()

	// Invalid DSN -> translated to DatabaseError
	if _, err := b.Open("invalid-dsn-missing-slash"); err == nil || !errors.Is(err, dberr.ErrDatabase) {
		t.Errorf("Open(invalid DSN) err = %v, want dberr.ErrDatabase", err)
	}
}

func TestTranslateError(t *testing.T) {
	b := mysql.New()

	if b.TranslateError(nil) != nil {
		t.Error("TranslateError(nil) != nil")
	}

	existing := dberr.NewIntegrityError("already wrapped", nil)
	if b.TranslateError(existing) != existing {
		t.Error("TranslateError did not preserve existing dberr error")
	}

	if tr := b.TranslateError(errors.New("plain error")); !errors.Is(tr, dberr.ErrDatabase) {
		t.Errorf("plain error translated to %T, want DatabaseError", tr)
	}

	cases := []struct {
		code   uint16
		target error
		name   string
	}{
		// IntegrityError
		{1062, dberr.ErrIntegrity, "IntegrityError"},
		{1451, dberr.ErrIntegrity, "IntegrityError"},
		{1452, dberr.ErrIntegrity, "IntegrityError"},
		{1048, dberr.ErrIntegrity, "IntegrityError"},
		{1216, dberr.ErrIntegrity, "IntegrityError"},
		{1217, dberr.ErrIntegrity, "IntegrityError"},
		{3819, dberr.ErrIntegrity, "IntegrityError"},
		{4025, dberr.ErrIntegrity, "IntegrityError"},
		// DataError
		{1406, dberr.ErrData, "DataError"},
		{1264, dberr.ErrData, "DataError"},
		{1265, dberr.ErrData, "DataError"},
		{1292, dberr.ErrData, "DataError"},
		{1366, dberr.ErrData, "DataError"},
		// ProgrammingError
		{1064, dberr.ErrProgramming, "ProgrammingError"},
		{1146, dberr.ErrProgramming, "ProgrammingError"},
		{1054, dberr.ErrProgramming, "ProgrammingError"},
		{1051, dberr.ErrProgramming, "ProgrammingError"},
		{1050, dberr.ErrProgramming, "ProgrammingError"},
		// OperationalError
		{1205, dberr.ErrOperational, "OperationalError"},
		{1213, dberr.ErrOperational, "OperationalError"},
		{2006, dberr.ErrOperational, "OperationalError"},
		{2013, dberr.ErrOperational, "OperationalError"},
		// Fallback DatabaseError
		{9999, dberr.ErrDatabase, "DatabaseError"},
	}

	for _, tc := range cases {
		me := &mysqldriver.MySQLError{Number: tc.code, Message: "synthetic error"}
		tr := b.TranslateError(me)
		if !errors.Is(tr, tc.target) || !errors.Is(tr, dberr.ErrDatabase) {
			t.Errorf("MySQL code %d translated to %T (%v), want %s", tc.code, tr, tr, tc.name)
		}
		var unwrapped *mysqldriver.MySQLError
		if !errors.As(tr, &unwrapped) || unwrapped.Number != tc.code {
			t.Errorf("MySQL code %d could not unwrap *MySQLError from %v", tc.code, tr)
		}
	}

	// Ensure fallback 9999 is not misclassified into a subclass.
	fallback := b.TranslateError(&mysqldriver.MySQLError{Number: 9999, Message: "unknown"})
	for _, sub := range []error{dberr.ErrIntegrity, dberr.ErrData, dberr.ErrProgramming, dberr.ErrOperational} {
		if errors.Is(fallback, sub) {
			t.Errorf("fallback code 9999 unexpectedly matched %v", sub)
		}
	}
}

func TestOperations(t *testing.T) {
	b := mysql.New()
	ops := b.Operations()

	// QuoteName
	quoteCases := []struct {
		in, want string
	}{
		{"users", "`users`"},
		{"`users`", "`users`"},
		{"a`b", "`a``b`"},
		{"`a``b`", "`a``b`"},
	}
	for _, tc := range quoteCases {
		if got := ops.QuoteName(tc.in); got != tc.want {
			t.Errorf("QuoteName(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}

	if ops.Placeholder(1) != "?" || ops.Placeholder(42) != "?" {
		t.Errorf("Placeholder unexpected: %q, %q", ops.Placeholder(1), ops.Placeholder(42))
	}
	if ops.SupportsReturning() {
		t.Error("SupportsReturning() = true, want false")
	}
	if ops.NoLimitValue() != math.MaxInt64 {
		t.Errorf("NoLimitValue() = %d, want %d", ops.NoLimitValue(), int64(math.MaxInt64))
	}
	if ops.RandomFunctionSQL() != "RAND()" {
		t.Errorf("RandomFunctionSQL() = %q, want RAND()", ops.RandomFunctionSQL())
	}
	if ops.MaxNameLength() != 64 {
		t.Errorf("MaxNameLength() = %d, want 64", ops.MaxNameLength())
	}

	// LimitOffsetSQL
	limitCases := []struct {
		limit, offset int64
		want          string
	}{
		{10, 0, "LIMIT 10"},
		{10, 20, "LIMIT 10 OFFSET 20"},
		{-1, 5, "LIMIT 9223372036854775807 OFFSET 5"},
		{-1, 0, ""},
	}
	for _, tc := range limitCases {
		if got := ops.LimitOffsetSQL(tc.limit, tc.offset); got != tc.want {
			t.Errorf("LimitOffsetSQL(%d, %d) = %q, want %q", tc.limit, tc.offset, got, tc.want)
		}
	}

	// ForUpdateSQL
	if got := ops.ForUpdateSQL(false, false, nil, false); got != "FOR UPDATE" {
		t.Errorf("ForUpdateSQL = %q", got)
	}
	if got := ops.ForUpdateSQL(true, false, nil, false); got != "FOR UPDATE NOWAIT" {
		t.Errorf("ForUpdateSQL(nowait) = %q", got)
	}
	if got := ops.ForUpdateSQL(false, true, []string{"`orders`"}, false); got != "FOR UPDATE OF `orders` SKIP LOCKED" {
		t.Errorf("ForUpdateSQL(skipLocked, of) = %q", got)
	}
	if got := ops.ForUpdateSQL(false, false, nil, true); got != "FOR UPDATE" {
		t.Errorf("ForUpdateSQL(noKey) = %q, want FOR UPDATE", got)
	}

	// Savepoints
	if ops.SavepointCreateSQL("sp_1") != "SAVEPOINT sp_1" {
		t.Errorf("SavepointCreateSQL = %q", ops.SavepointCreateSQL("sp_1"))
	}
	if ops.SavepointReleaseSQL("sp_1") != "RELEASE SAVEPOINT sp_1" {
		t.Errorf("SavepointReleaseSQL = %q", ops.SavepointReleaseSQL("sp_1"))
	}
	if ops.SavepointRollbackSQL("sp_1") != "ROLLBACK TO SAVEPOINT sp_1" {
		t.Errorf("SavepointRollbackSQL = %q", ops.SavepointRollbackSQL("sp_1"))
	}

	// LastInsertID via mock executor
	db, store := newMockDB(t, func(query string, _ []driver.NamedValue) (scriptedResult, bool) {
		if query == "SELECT LAST_INSERT_ID()" {
			return scriptedResult{Columns: []string{"id"}, Rows: [][]driver.Value{{int64(77)}}}, true
		}
		return scriptedResult{}, false
	})
	id, err := ops.LastInsertID(context.Background(), db, "users", "id")
	if err != nil || id != 77 {
		t.Fatalf("LastInsertID = (%d, %v), want (77, nil)", id, err)
	}
	if store.lastSQL() != "SELECT LAST_INSERT_ID()" {
		t.Errorf("LastInsertID SQL = %q", store.lastSQL())
	}

	// DateExtractSQL & TimeExtractSQL
	extractTests := []struct {
		lookup string
		want   string
	}{
		{"year", "EXTRACT(YEAR FROM `d`)"},
		{"quarter", "EXTRACT(QUARTER FROM `d`)"},
		{"month", "EXTRACT(MONTH FROM `d`)"},
		{"day", "EXTRACT(DAY FROM `d`)"},
		{"week_day", "DAYOFWEEK(`d`)"},
		{"iso_week_day", "WEEKDAY(`d`) + 1"},
		{"week", "WEEK(`d`, 3)"},
		{"iso_year", "TRUNCATE(YEARWEEK(`d`, 3), -2) / 100"},
	}
	for _, tc := range extractTests {
		sqlStr, params, err := ops.DateExtractSQL(tc.lookup, "`d`", []any{"p1"})
		if err != nil || sqlStr != tc.want || len(params) != 1 || params[0] != "p1" {
			t.Errorf("DateExtractSQL(%q) = (%q, %v, %v), want (%q, [p1], nil)", tc.lookup, sqlStr, params, err, tc.want)
		}
	}
	if _, _, err := ops.DateExtractSQL("bad;sql", "`d`", nil); !errors.Is(err, dberr.ErrProgramming) {
		t.Errorf("DateExtractSQL(bad) err = %v, want ErrProgramming", err)
	}
	if sqlStr, _, err := ops.TimeExtractSQL("microsecond", "`t`", nil); err != nil || sqlStr != "EXTRACT(MICROSECOND FROM `t`)" {
		t.Errorf("TimeExtractSQL(microsecond) = (%q, %v)", sqlStr, err)
	}

	// DatetimeExtractSQL with timezone conversion
	dtSQL, dtParams, err := ops.DatetimeExtractSQL("hour", "`created_at`", []any{"x"}, "America/New_York")
	if err != nil || dtSQL != "EXTRACT(HOUR FROM CONVERT_TZ(`created_at`, ?, ?))" ||
		len(dtParams) != 3 || dtParams[0] != "x" || dtParams[1] != "UTC" || dtParams[2] != "America/New_York" {
		t.Errorf("DatetimeExtractSQL = (%q, %v, %v)", dtSQL, dtParams, err)
	}
	dtOffsetSQL, dtOffsetParams, err := ops.DatetimeExtractSQL("day", "`created_at`", nil, "UTC+03:00")
	if err != nil || dtOffsetSQL != "EXTRACT(DAY FROM CONVERT_TZ(`created_at`, ?, ?))" ||
		len(dtOffsetParams) != 2 || dtOffsetParams[0] != "UTC" || dtOffsetParams[1] != "+03:00" {
		t.Errorf("DatetimeExtractSQL(offset) = (%q, %v, %v)", dtOffsetSQL, dtOffsetParams, err)
	}

	// DateTruncSQL
	dTruncSQL, dTruncParams, err := ops.DateTruncSQL("month", "`d`", nil, "")
	if err != nil || dTruncSQL != "CAST(DATE_FORMAT(`d`, ?) AS DATE)" || len(dTruncParams) != 1 || dTruncParams[0] != "%Y-%m-01" {
		t.Errorf("DateTruncSQL(month) = (%q, %v, %v)", dTruncSQL, dTruncParams, err)
	}
	qTruncSQL, qTruncParams, err := ops.DateTruncSQL("quarter", "`d`", []any{1}, "")
	if err != nil || qTruncSQL != "MAKEDATE(YEAR(`d`), 1) + INTERVAL QUARTER(`d`) QUARTER - INTERVAL 1 QUARTER" || len(qTruncParams) != 2 {
		t.Errorf("DateTruncSQL(quarter) = (%q, %v, %v)", qTruncSQL, qTruncParams, err)
	}

	// DatetimeTruncSQL
	dtTruncSQL, dtTruncParams, err := ops.DatetimeTruncSQL("minute", "`ts`", nil, "UTC")
	if err != nil || dtTruncSQL != "CAST(DATE_FORMAT(`ts`, ?) AS DATETIME)" || len(dtTruncParams) != 1 || dtTruncParams[0] != "%Y-%m-%d %H:%i:00" {
		t.Errorf("DatetimeTruncSQL(minute) = (%q, %v, %v)", dtTruncSQL, dtTruncParams, err)
	}
	dtWeekSQL, dtWeekParams, err := ops.DatetimeTruncSQL("week", "`ts`", nil, "")
	if err != nil || dtWeekSQL != "CAST(DATE_FORMAT(DATE_SUB(`ts`, INTERVAL WEEKDAY(`ts`) DAY), ?) AS DATETIME)" || len(dtWeekParams) != 1 || dtWeekParams[0] != "%Y-%m-%d 00:00:00" {
		t.Errorf("DatetimeTruncSQL(week) = (%q, %v, %v)", dtWeekSQL, dtWeekParams, err)
	}

	// TimeTruncSQL & CastDate/CastTime
	tTruncSQL, tTruncParams, err := ops.TimeTruncSQL("hour", "`tm`", nil, "")
	if err != nil || tTruncSQL != "CAST(DATE_FORMAT(`tm`, ?) AS TIME)" || len(tTruncParams) != 1 || tTruncParams[0] != "%H:00:00" {
		t.Errorf("TimeTruncSQL(hour) = (%q, %v, %v)", tTruncSQL, tTruncParams, err)
	}
	castDateSQL, castDateParams, err := ops.DatetimeCastDateSQL("`ts`", nil, "Asia/Tokyo")
	if err != nil || castDateSQL != "DATE(CONVERT_TZ(`ts`, ?, ?))" || len(castDateParams) != 2 || castDateParams[1] != "Asia/Tokyo" {
		t.Errorf("DatetimeCastDateSQL = (%q, %v, %v)", castDateSQL, castDateParams, err)
	}
	castTimeSQL, _, err := ops.DatetimeCastTimeSQL("`ts`", nil, "")
	if err != nil || castTimeSQL != "TIME(`ts`)" {
		t.Errorf("DatetimeCastTimeSQL = (%q, %v)", castTimeSQL, err)
	}

	// CastSQL
	castCases := []struct {
		expr, dbType, want string
	}{
		{"`x`", "SIGNED", "CAST(`x` AS SIGNED)"},
		{"`x`", "integer", "CAST(`x` AS SIGNED INTEGER)"},
		{"`x`", "integer UNSIGNED", "CAST(`x` AS UNSIGNED INTEGER)"},
		{"`x`", "varchar(50)", "CAST(`x` AS CHAR(50))"},
		{"`x`", "longtext", "CAST(`x` AS CHAR)"},
		{"`x`", "numeric(10, 2)", "CAST(`x` AS DECIMAL(10, 2))"},
		{"`x`", "double precision", "CAST(`x` AS DOUBLE)"},
	}
	for _, tc := range castCases {
		if got := ops.CastSQL(tc.expr, tc.dbType); got != tc.want {
			t.Errorf("CastSQL(%q, %q) = %q, want %q", tc.expr, tc.dbType, got, tc.want)
		}
	}

	// RegexLookupSQL
	if got, err := ops.RegexLookupSQL("regex", "`name`", "?"); err != nil || got != "REGEXP_LIKE(`name`, ?, 'c')" {
		t.Errorf("RegexLookupSQL(regex) = (%q, %v)", got, err)
	}
	if got, err := ops.RegexLookupSQL("iregex", "`name`", "?"); err != nil || got != "REGEXP_LIKE(`name`, ?, 'i')" {
		t.Errorf("RegexLookupSQL(iregex) = (%q, %v)", got, err)
	}
	if _, err := ops.RegexLookupSQL("bad", "`name`", "?"); !errors.Is(err, dberr.ErrProgramming) {
		t.Errorf("RegexLookupSQL(bad) err = %v, want ErrProgramming", err)
	}

	// FormatForLike
	if got := ops.FormatForLike(`50%_off\now`); got != `50\%\_off\\now` {
		t.Errorf("FormatForLike = %q", got)
	}

	// Adapters
	d, err := ops.AdaptDateValue(types.NewDate(2024, 3, 17))
	if err != nil || d != "2024-03-17" {
		t.Errorf("AdaptDateValue = (%v, %v)", d, err)
	}
	if _, err := ops.AdaptDateValue(types.Date{}); !errors.Is(err, dberr.ErrData) {
		t.Errorf("AdaptDateValue(zero) err = %v, want ErrData", err)
	}

	locPlus2 := time.FixedZone("UTC+2", 2*3600)
	dt := time.Date(2024, 3, 17, 14, 5, 9, 123456000, locPlus2)
	if got, err := ops.AdaptDatetimeValue(dt); err != nil || got != "2024-03-17 12:05:09.123456" {
		t.Errorf("AdaptDatetimeValue = (%v, %v), want 2024-03-17 12:05:09.123456", got, err)
	}
	dtZeroUS := time.Date(2024, 3, 17, 12, 0, 0, 0, time.UTC)
	if got, err := ops.AdaptDatetimeValue(dtZeroUS); err != nil || got != "2024-03-17 12:00:00.000000" {
		t.Errorf("AdaptDatetimeValue(0us) = (%v, %v), want 2024-03-17 12:00:00.000000", got, err)
	}

	if got, err := ops.AdaptTimeValue(types.NewTime(9, 8, 7, 0)); err != nil || got != "09:08:07.000000" {
		t.Errorf("AdaptTimeValue(0us) = (%v, %v), want 09:08:07.000000", got, err)
	}
	if got, err := ops.AdaptTimeValue(types.NewTime(9, 8, 7, 42)); err != nil || got != "09:08:07.000042" {
		t.Errorf("AdaptTimeValue(42us) = (%v, %v), want 09:08:07.000042", got, err)
	}

	if got, err := ops.AdaptDurationValue(types.DurationFromMicroseconds(1500250)); err != nil || got != int64(1500250) {
		t.Errorf("AdaptDurationValue = (%v, %v)", got, err)
	}

	u, _ := types.ParseUUID("550e8400-e29b-41d4-a716-446655440000")
	if got, err := ops.AdaptUUIDValue(u); err != nil || got != "550e8400e29b41d4a716446655440000" {
		t.Errorf("AdaptUUIDValue = (%v, %v)", got, err)
	}

	dec, _ := types.ParseDecimal("12.3")
	if got, err := ops.AdaptDecimalValue(dec, 10, 2); err != nil || got != "12.30" {
		t.Errorf("AdaptDecimalValue = (%v, %v)", got, err)
	}
}

func TestFeatures(t *testing.T) {
	f := mysql.New().Features()

	checks := []struct {
		name string
		got  bool
		want bool
	}{
		{"CanReturnColumnsFromInsert", f.CanReturnColumnsFromInsert(), false},
		{"CanReturnRowsFromInsert", f.CanReturnRowsFromInsert(), false},
		{"CanReturnColumnsFromBulkInsert", f.CanReturnColumnsFromBulkInsert(), false},
		{"SupportsTransactions", f.SupportsTransactions(), true},
		{"UsesSavepoints", f.UsesSavepoints(), true},
		{"CanReleaseSavepoints", f.CanReleaseSavepoints(), false},
		{"SupportsSelectForUpdate", f.SupportsSelectForUpdate(), true},
		{"SupportsSelectForUpdateNowait", f.SupportsSelectForUpdateNowait(), true},
		{"SupportsSelectForUpdateSkipLocked", f.SupportsSelectForUpdateSkipLocked(), true},
		{"SupportsSelectForUpdateOf", f.SupportsSelectForUpdateOf(), true},
		{"CanDistinctOnFields", f.CanDistinctOnFields(), false},
		{"SupportsNullsOrder", f.SupportsNullsOrder(), false},
		{"OrderByNullsFirst", f.OrderByNullsFirst(), true},
		{"RequiresExplicitNullOrderingWhenGrouping", f.RequiresExplicitNullOrderingWhenGrouping(), true},
		{"CanRollbackDDL", f.CanRollbackDDL(), false},
		{"SupportsPartialIndexes", f.SupportsPartialIndexes(), false},
		{"SupportsExpressionIndexes", f.SupportsExpressionIndexes(), true},
		{"SupportsTimezones", f.SupportsTimezones(), false},
		{"HasNativeJSONField", f.HasNativeJSONField(), true},
		{"HasNativeUUIDField", f.HasNativeUUIDField(), false},
		{"HasNativeDurationField", f.HasNativeDurationField(), false},
		{"SupportsGeneratedColumns", f.SupportsGeneratedColumns(), true},
		{"SupportsStoredGeneratedColumns", f.SupportsStoredGeneratedColumns(), true},
		{"SupportsVirtualGeneratedColumns", f.SupportsVirtualGeneratedColumns(), true},
		{"SupportsUpdateConflicts", f.SupportsUpdateConflicts(), true},
		{"SupportsUpdateConflictsWithTarget", f.SupportsUpdateConflictsWithTarget(), false},
		{"SupportsLogicalXOR", f.SupportsLogicalXOR(), true},
		{"SupportsComments", f.SupportsComments(), true},
		{"SupportsCommentsInline", f.SupportsCommentsInline(), true},
		{"CanRenameIndex", f.CanRenameIndex(), true},
		{"SupportsRegexBackreferencing", f.SupportsRegexBackreferencing(), false},
		{"SupportsTemporalSubtraction", f.SupportsTemporalSubtraction(), true},
		{"SupportsOverClause", f.SupportsOverClause(), true},
		{"SupportsAggregateFilterClause", f.SupportsAggregateFilterClause(), false},
		{"SupportsUnlimitedCharField", f.SupportsUnlimitedCharField(), false},
	}

	for _, tc := range checks {
		if tc.got != tc.want {
			t.Errorf("Features.%s() = %v, want %v", tc.name, tc.got, tc.want)
		}
	}
}

func TestSchemaEditorDDL(t *testing.T) {
	ctx := context.Background()
	b := mysql.New()

	db, store := newMockDB(t, func(query string, args []driver.NamedValue) (scriptedResult, bool) {
		if strings.Contains(query, "information_schema.table_constraints") && len(args) == 2 {
			name, _ := args[1].Value.(string)
			switch name {
			case "uniq_books_title":
				return scriptedResult{Columns: []string{"constraint_type"}, Rows: [][]driver.Value{{"UNIQUE"}}}, true
			case "fk_books_author":
				return scriptedResult{Columns: []string{"constraint_type"}, Rows: [][]driver.Value{{"FOREIGN KEY"}}}, true
			case "chk_books_price":
				return scriptedResult{Columns: []string{"constraint_type"}, Rows: [][]driver.Value{{"CHECK"}}}, true
			}
		}
		return scriptedResult{}, false
	})
	se := b.SchemaEditor(db)

	// QuoteValue checks
	qvCases := []struct {
		in   any
		want string
	}{
		{nil, "NULL"},
		{true, "1"},
		{false, "0"},
		{42, "42"},
		{int64(-9), "-9"},
		{3.5, "3.5"},
		{"it's \\ line\n", `'it''s \\ line\n'`},
		{[]byte{0xde, 0xad, 0xbe, 0xef}, "X'deadbeef'"},
		{types.NewDate(2024, 5, 1), "'2024-05-01'"},
		{types.NewTime(1, 2, 3, 4), "'01:02:03.000004'"},
		{types.DurationFromMicroseconds(500), "500"},
	}
	for _, tc := range qvCases {
		got, err := se.QuoteValue(tc.in)
		if err != nil || got != tc.want {
			t.Errorf("QuoteValue(%#v) = (%q, %v), want (%q, nil)", tc.in, got, err, tc.want)
		}
	}
	if _, err := se.QuoteValue(struct{}{}); !errors.Is(err, dberr.ErrProgramming) {
		t.Errorf("QuoteValue(struct{}) err = %v, want ErrProgramming", err)
	}

	// CreateTable covering core MySQL column types, FK, constraints, indexes, ENGINE=InnoDB
	err := se.CreateTable(ctx, backend.TableSpec{
		Name:    "books",
		Comment: "Book catalog",
		Columns: []backend.ColumnSpec{
			{Name: "id", Type: "BigAutoField", PrimaryKey: true, AutoIncrement: true},
			{Name: "title", Type: "CharField", MaxLength: 120, Collation: "utf8mb4_bin", Comment: "Title"},
			{Name: "summary", Type: "TextField", Nullable: true},
			{Name: "published", Type: "BooleanField", HasDefault: true, Default: true},
			{Name: "pub_date", Type: "DateField"},
			{Name: "pub_time", Type: "TimeField"},
			{Name: "created_at", Type: "DateTimeField"},
			{Name: "read_dur", Type: "DurationField", Nullable: true},
			{Name: "uid", Type: "UUIDField", Unique: true},
			{Name: "cover", Type: "BinaryField", Nullable: true},
			{Name: "meta", Type: "JSONField", Nullable: true},
			{Name: "price", Type: "DecimalField", MaxDigits: 8, DecimalPlaces: 2},
			{Name: "stock", Type: "PositiveIntegerField", HasDefault: true, Default: 0},
			{Name: "slug", Type: "CharField", MaxLength: 120, GeneratedSQL: "LOWER(title)", GeneratedPersisted: true},
			{
				Name: "author_id",
				Type: "BigIntegerField",
				References: &backend.ForeignKeySpec{
					ToTable:          "authors",
					ToColumn:         "id",
					OnDelete:         types.CASCADE,
					ConstraintName:   "fk_books_author",
					CreateConstraint: true,
				},
			},
		},
		Constraints: []backend.ConstraintSpec{
			{Name: "uniq_books_title", Type: backend.ConstraintUnique, Columns: []string{"title"}},
			{Name: "chk_books_price", Type: backend.ConstraintCheck, CheckSQL: "`price` >= 0"},
		},
		Indexes: []backend.IndexSpec{
			{Name: "idx_books_pub_date", Columns: []string{"pub_date"}, Orders: []string{"DESC"}},
		},
	})
	if err != nil {
		t.Fatalf("CreateTable failed: %v", err)
	}

	sqls := store.sqls()
	if len(sqls) != 2 {
		t.Fatalf("expected 2 SQL statements (CREATE TABLE + CREATE INDEX), got %d: %v", len(sqls), sqls)
	}
	createSQL := sqls[0]
	for _, wantSubstr := range []string{
		"CREATE TABLE `books`",
		"`id` bigint AUTO_INCREMENT NOT NULL PRIMARY KEY",
		"`title` varchar(120) COLLATE utf8mb4_bin NOT NULL COMMENT 'Title'",
		"`summary` longtext NULL",
		"`published` bool NOT NULL DEFAULT 1",
		"`pub_date` date NOT NULL",
		"`pub_time` time(6) NOT NULL",
		"`created_at` datetime(6) NOT NULL",
		"`read_dur` bigint NULL",
		"`uid` char(32) NOT NULL UNIQUE",
		"`cover` longblob NULL",
		"`meta` json NULL",
		"`price` numeric(8, 2) NOT NULL",
		"`stock` integer UNSIGNED NOT NULL DEFAULT 0 CHECK (`stock` >= 0)",
		"`slug` varchar(120) GENERATED ALWAYS AS (LOWER(title)) STORED NOT NULL",
		"CONSTRAINT `fk_books_author` FOREIGN KEY (`author_id`) REFERENCES `authors` (`id`) ON DELETE CASCADE",
		"CONSTRAINT `uniq_books_title` UNIQUE (`title`)",
		"CONSTRAINT `chk_books_price` CHECK (`price` >= 0)",
		"ENGINE=InnoDB COMMENT = 'Book catalog'",
	} {
		if !strings.Contains(createSQL, wantSubstr) {
			t.Errorf("CreateTable SQL missing %q\nGot: %s", wantSubstr, createSQL)
		}
	}
	if sqls[1] != "CREATE INDEX `idx_books_pub_date` ON `books` (`pub_date` DESC)" {
		t.Errorf("CreateIndex SQL = %q", sqls[1])
	}

	// AddColumn with FK
	if err := se.AddColumn(ctx, "books", backend.ColumnSpec{
		Name:     "editor_id",
		Type:     "IntegerField",
		Nullable: true,
		References: &backend.ForeignKeySpec{
			ToTable:          "editors",
			ToColumn:         "id",
			OnDelete:         types.SET_NULL,
			ConstraintName:   "fk_books_editor",
			CreateConstraint: true,
		},
	}); err != nil {
		t.Fatalf("AddColumn failed: %v", err)
	}
	if got := store.lastSQL(); got != "ALTER TABLE `books` ADD COLUMN `editor_id` integer NULL, ADD CONSTRAINT `fk_books_editor` FOREIGN KEY (`editor_id`) REFERENCES `editors` (`id`) ON DELETE SET NULL" {
		t.Errorf("AddColumn SQL = %q", got)
	}

	// AlterColumn: rename only -> RENAME COLUMN
	if err := se.AlterColumn(ctx, "books",
		backend.ColumnSpec{Name: "summary", Type: "TextField", Nullable: true},
		backend.ColumnSpec{Name: "synopsis", Type: "TextField", Nullable: true},
	); err != nil {
		t.Fatalf("AlterColumn(rename) failed: %v", err)
	}
	if got := store.lastSQL(); got != "ALTER TABLE `books` RENAME COLUMN `summary` TO `synopsis`" {
		t.Errorf("AlterColumn(rename) SQL = %q", got)
	}

	// AlterColumn: rename + type change -> CHANGE
	if err := se.AlterColumn(ctx, "books",
		backend.ColumnSpec{Name: "synopsis", Type: "TextField", Nullable: true},
		backend.ColumnSpec{Name: "short_desc", Type: "CharField", MaxLength: 255, Nullable: false},
	); err != nil {
		t.Fatalf("AlterColumn(change) failed: %v", err)
	}
	if got := store.lastSQL(); got != "ALTER TABLE `books` CHANGE `synopsis` `short_desc` varchar(255) NOT NULL" {
		t.Errorf("AlterColumn(change) SQL = %q", got)
	}

	// AlterColumn: modify same column (staying unique should not re-emit UNIQUE)
	if err := se.AlterColumn(ctx, "books",
		backend.ColumnSpec{Name: "uid", Type: "UUIDField", Unique: true},
		backend.ColumnSpec{Name: "uid", Type: "UUIDField", Unique: true, Comment: "UUID"},
	); err != nil {
		t.Fatalf("AlterColumn(modify) failed: %v", err)
	}
	if got := store.lastSQL(); got != "ALTER TABLE `books` MODIFY `uid` char(32) NOT NULL COMMENT 'UUID'" {
		t.Errorf("AlterColumn(modify) SQL = %q", got)
	}

	// DropColumn
	if err := se.DropColumn(ctx, "books", "short_desc"); err != nil {
		t.Fatalf("DropColumn failed: %v", err)
	}
	if got := store.lastSQL(); got != "ALTER TABLE `books` DROP COLUMN `short_desc`" {
		t.Errorf("DropColumn SQL = %q", got)
	}

	// CreateIndex expression + unsupported partial/include
	if err := se.CreateIndex(ctx, "books", backend.IndexSpec{
		Name:        "idx_lower_title",
		Expressions: []string{"LOWER(`title`)"},
		Unique:      true,
	}); err != nil {
		t.Fatalf("CreateIndex(expr) failed: %v", err)
	}
	if got := store.lastSQL(); got != "CREATE UNIQUE INDEX `idx_lower_title` ON `books` ((LOWER(`title`)))" {
		t.Errorf("CreateIndex(expr) SQL = %q", got)
	}
	if err := se.CreateIndex(ctx, "books", backend.IndexSpec{Name: "p", Columns: []string{"title"}, Where: "published = 1"}); !errors.Is(err, dberr.ErrNotSupported) {
		t.Errorf("CreateIndex(partial) err = %v, want ErrNotSupported", err)
	}
	if err := se.CreateIndex(ctx, "books", backend.IndexSpec{Name: "inc", Columns: []string{"title"}, Include: []string{"price"}}); !errors.Is(err, dberr.ErrNotSupported) {
		t.Errorf("CreateIndex(include) err = %v, want ErrNotSupported", err)
	}

	// DropIndex
	if err := se.DropIndex(ctx, "books", "idx_lower_title"); err != nil {
		t.Fatalf("DropIndex failed: %v", err)
	}
	if got := store.lastSQL(); got != "DROP INDEX `idx_lower_title` ON `books`" {
		t.Errorf("DropIndex SQL = %q", got)
	}

	// AddConstraint & DropConstraint
	if err := se.AddConstraint(ctx, "books", backend.ConstraintSpec{
		Name:     "chk_stock",
		Type:     backend.ConstraintCheck,
		CheckSQL: "`stock` < 10000",
	}); err != nil {
		t.Fatalf("AddConstraint failed: %v", err)
	}
	if got := store.lastSQL(); got != "ALTER TABLE `books` ADD CONSTRAINT `chk_stock` CHECK (`stock` < 10000)" {
		t.Errorf("AddConstraint SQL = %q", got)
	}
	if err := se.AddConstraint(ctx, "books", backend.ConstraintSpec{
		Name:       "uniq_def",
		Type:       backend.ConstraintUnique,
		Columns:    []string{"title"},
		Deferrable: backend.DeferrableDeferred,
	}); !errors.Is(err, dberr.ErrNotSupported) {
		t.Errorf("AddConstraint(deferrable) err = %v, want ErrNotSupported", err)
	}

	dropConstraintCases := []struct {
		name string
		want string
	}{
		{"PRIMARY", "ALTER TABLE `books` DROP PRIMARY KEY"},
		{"uniq_books_title", "ALTER TABLE `books` DROP INDEX `uniq_books_title`"},
		{"fk_books_author", "ALTER TABLE `books` DROP FOREIGN KEY `fk_books_author`"},
		{"chk_books_price", "ALTER TABLE `books` DROP CHECK `chk_books_price`"},
	}
	for _, tc := range dropConstraintCases {
		if err := se.DropConstraint(ctx, "books", tc.name); err != nil {
			t.Fatalf("DropConstraint(%q) failed: %v", tc.name, err)
		}
		if got := store.lastSQL(); got != tc.want {
			t.Errorf("DropConstraint(%q) SQL = %q, want %q", tc.name, got, tc.want)
		}
	}

	// RenameTable & DropTable
	if err := se.RenameTable(ctx, "books", "volumes"); err != nil {
		t.Fatalf("RenameTable failed: %v", err)
	}
	if got := store.lastSQL(); got != "RENAME TABLE `books` TO `volumes`" {
		t.Errorf("RenameTable SQL = %q", got)
	}
	if err := se.DropTable(ctx, "volumes", true); err != nil {
		t.Fatalf("DropTable failed: %v", err)
	}
	if got := store.lastSQL(); got != "DROP TABLE `volumes`" {
		t.Errorf("DropTable SQL = %q", got)
	}
}

func TestIntrospection(t *testing.T) {
	ctx := context.Background()
	b := mysql.New()

	db, _ := newMockDB(t, func(query string, args []driver.NamedValue) (scriptedResult, bool) {
		switch {
		case strings.Contains(query, "FROM information_schema.tables") && strings.Contains(query, "table_collation"):
			return scriptedResult{
				Columns: []string{"table_collation"},
				Rows:    [][]driver.Value{{"utf8mb4_0900_ai_ci"}},
			}, true
		case strings.Contains(query, "FROM information_schema.tables"):
			if strings.Contains(query, "'VIEW'") {
				return scriptedResult{
					Columns: []string{"table_name"},
					Rows:    [][]driver.Value{{"authors"}, {"books"}, {"books_view"}},
				}, true
			}
			return scriptedResult{
				Columns: []string{"table_name"},
				Rows:    [][]driver.Value{{"authors"}, {"books"}},
			}, true
		case strings.Contains(query, "FROM information_schema.columns"):
			tbl, _ := args[0].Value.(string)
			if tbl != "books" {
				return scriptedResult{Columns: []string{"column_name"}}, true
			}
			return scriptedResult{
				Columns: []string{
					"column_name", "data_type", "column_type",
					"character_maximum_length", "numeric_precision", "numeric_scale",
					"is_nullable", "column_default", "extra", "collation_name",
				},
				Rows: [][]driver.Value{
					{"id", "bigint", "bigint", nil, int64(19), int64(0), "NO", nil, "auto_increment", nil},
					{"title", "varchar", "varchar(120)", int64(120), nil, nil, "NO", nil, "", "utf8mb4_bin"},
					{"active", "tinyint", "tinyint(1)", nil, int64(3), int64(0), "NO", "1", "", nil},
					{"price", "decimal", "decimal(8,2)", nil, int64(8), int64(2), "NO", nil, "", nil},
					{"rating", "int", "int unsigned", nil, int64(10), int64(0), "YES", "5", "", nil},
					{"meta", "json", "json", nil, nil, nil, "YES", nil, "", nil},
				},
			}, true
		case strings.Contains(query, "FROM information_schema.key_column_usage"):
			return scriptedResult{
				Columns: []string{"constraint_name", "column_name", "referenced_table_name", "referenced_column_name", "constraint_type"},
				Rows: [][]driver.Value{
					{"PRIMARY", "id", nil, nil, "PRIMARY KEY"},
					{"uniq_title", "title", nil, nil, "UNIQUE"},
					{"fk_author", "author_id", "authors", "id", "FOREIGN KEY"},
				},
			}, true
		case strings.Contains(query, "FROM information_schema.check_constraints"):
			return scriptedResult{
				Columns: []string{"constraint_name", "check_clause"},
				Rows:    [][]driver.Value{{"chk_price", "(`price` >= 0)"}},
			}, true
		case strings.Contains(query, "FROM information_schema.statistics"):
			return scriptedResult{
				Columns: []string{"index_name", "non_unique", "seq_in_index", "column_name", "collation", "index_type"},
				Rows: [][]driver.Value{
					{"PRIMARY", int64(0), int64(1), "id", "A", "BTREE"},
					{"uniq_title", int64(0), int64(1), "title", "A", "BTREE"},
					{"idx_price_desc", int64(1), int64(1), "price", "D", "BTREE"},
				},
			}, true
		}
		return scriptedResult{}, false
	})

	intro := b.Introspection(db)

	tables, err := intro.TableNames(ctx, false)
	if err != nil || strings.Join(tables, ",") != "authors,books" {
		t.Fatalf("TableNames(false) = (%v, %v)", tables, err)
	}
	withViews, err := intro.TableNames(ctx, true)
	if err != nil || strings.Join(withViews, ",") != "authors,books,books_view" {
		t.Fatalf("TableNames(true) = (%v, %v)", withViews, err)
	}

	cols, err := intro.TableDescription(ctx, "books")
	if err != nil || len(cols) != 6 {
		t.Fatalf("TableDescription(books) = (%+v, %v)", cols, err)
	}
	if cols[0].FieldType != "BigAutoField" || cols[0].Nullable {
		t.Errorf("col[0] id = %+v", cols[0])
	}
	if cols[1].FieldType != "CharField" || cols[1].DisplaySize != 120 || cols[1].Collation != "utf8mb4_bin" {
		t.Errorf("col[1] title = %+v", cols[1])
	}
	if cols[2].FieldType != "BooleanField" || !cols[2].Default.Valid || cols[2].Default.V != "1" {
		t.Errorf("col[2] active = %+v", cols[2])
	}
	if cols[3].FieldType != "DecimalField" || cols[3].Precision != 8 || cols[3].Scale != 2 {
		t.Errorf("col[3] price = %+v", cols[3])
	}
	if cols[4].FieldType != "PositiveIntegerField" || !cols[4].Nullable {
		t.Errorf("col[4] rating = %+v", cols[4])
	}
	if cols[5].FieldType != "JSONField" {
		t.Errorf("col[5] meta = %+v", cols[5])
	}
	if _, err := intro.TableDescription(ctx, "missing"); !errors.Is(err, dberr.ErrDatabase) {
		t.Errorf("TableDescription(missing) err = %v, want ErrDatabase", err)
	}

	cons, err := intro.Constraints(ctx, "books")
	if err != nil {
		t.Fatalf("Constraints failed: %v", err)
	}
	if pk := cons["PRIMARY"]; !pk.PrimaryKey || !pk.Unique || !pk.Index || len(pk.Columns) != 1 || pk.Columns[0] != "id" {
		t.Errorf("PRIMARY = %+v", pk)
	}
	if fk := cons["fk_author"]; fk.ForeignKey == nil || fk.ForeignKey.Table != "authors" || fk.ForeignKey.Column != "id" {
		t.Errorf("fk_author = %+v", fk)
	}
	if chk := cons["chk_price"]; !chk.Check || len(chk.Columns) != 1 || chk.Columns[0] != "price" {
		t.Errorf("chk_price = %+v", chk)
	}

	idxs, err := intro.Indexes(ctx, "books")
	if err != nil {
		t.Fatalf("Indexes failed: %v", err)
	}
	if idx := idxs["idx_price_desc"]; idx.Unique || idx.PrimaryKey || len(idx.Orders) != 1 || idx.Orders[0] != "DESC" || idx.Type != "btree" {
		t.Errorf("idx_price_desc = %+v", idx)
	}
}

func TestLiveMySQLIntegration(t *testing.T) {
	dsn := os.Getenv("ORMTEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("ORMTEST_MYSQL_DSN not set; skipping live MySQL integration tests")
	}

	ctx := context.Background()
	b := mysql.New()
	db, err := conn.Open(conn.DefaultAlias, b, dsn)
	if err != nil {
		t.Fatalf("conn.Open failed: %v", err)
	}
	defer db.Close()

	tableName := "orm_test_mysql_items"
	se := b.SchemaEditor(db)
	intro := b.Introspection(db)

	_ = se.DropTable(ctx, tableName, false)
	t.Cleanup(func() {
		_ = se.DropTable(ctx, tableName, false)
	})

	if err := se.CreateTable(ctx, backend.TableSpec{
		Name: tableName,
		Columns: []backend.ColumnSpec{
			{Name: "id", Type: "BigAutoField", PrimaryKey: true, AutoIncrement: true},
			{Name: "code", Type: "CharField", MaxLength: 50, Unique: true},
			{Name: "created_at", Type: "DateTimeField"},
		},
	}); err != nil {
		t.Fatalf("CreateTable failed: %v", err)
	}

	// Verify parseTime=true works seamlessly with time.Time scans and Atomic savepoints work.
	now := time.Now().UTC().Truncate(time.Microsecond)
	adaptedNow, _ := b.Operations().AdaptDatetimeValue(now)
	err = conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
		if _, err := db.ExecContext(txCtx, "INSERT INTO `"+tableName+"` (`code`, `created_at`) VALUES (?, ?)", "alpha", adaptedNow); err != nil {
			return err
		}
		lastID, err := b.Operations().LastInsertID(txCtx, db, tableName, "id")
		if err != nil || lastID <= 0 {
			t.Fatalf("LastInsertID = (%d, %v)", lastID, err)
		}

		// Inner savepoint rolls back on duplicate key error (1062 -> ErrIntegrity).
		spErr := conn.Atomic(txCtx, db, conn.AtomicOptions{}, func(spCtx context.Context) error {
			_, err := db.ExecContext(spCtx, "INSERT INTO `"+tableName+"` (`code`, `created_at`) VALUES (?, ?)", "alpha", adaptedNow)
			return err
		})
		if !errors.Is(spErr, dberr.ErrIntegrity) {
			t.Fatalf("expected ErrIntegrity on duplicate insert, got %v", spErr)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("Atomic failed: %v", err)
	}

	var scannedAt time.Time
	if err := db.QueryRowContext(ctx, "SELECT `created_at` FROM `"+tableName+"` WHERE `code` = ?", "alpha").Scan(&scannedAt); err != nil {
		t.Fatalf("Scan(time.Time) failed: %v", err)
	}

	cols, err := intro.TableDescription(ctx, tableName)
	if err != nil || len(cols) != 3 {
		t.Fatalf("TableDescription = (%+v, %v)", cols, err)
	}
}
