package sqlite3

import (
	"context"
	"crypto/md5"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"database/sql"
	"encoding/hex"
	"errors"
	"math"
	"path/filepath"
	"strings"
	"testing"
	"time"

	sqlite3 "github.com/mattn/go-sqlite3"

	"github.com/go-django-orm/go-django-orm/db/backend"
	"github.com/go-django-orm/go-django-orm/db/dberr"
	"github.com/go-django-orm/go-django-orm/db/types"
)

func openTestDB(t *testing.T) (*SQLiteBackend, *sql.DB) {
	t.Helper()
	b := New()
	db, err := b.Open(":memory:")
	if err != nil {
		t.Fatalf("Open(:memory:) failed: %v", err)
	}
	t.Cleanup(func() {
		_ = db.Close()
	})
	return b, db
}

func TestBackendMetadataAndPragmas(t *testing.T) {
	b, db := openTestDB(t)

	if b.Vendor() != "sqlite" {
		t.Errorf("Vendor() = %q, want %q", b.Vendor(), "sqlite")
	}
	if b.DisplayName() != "SQLite" {
		t.Errorf("DisplayName() = %q, want %q", b.DisplayName(), "SQLite")
	}

	var fk int
	if err := db.QueryRow("PRAGMA foreign_keys").Scan(&fk); err != nil {
		t.Fatalf("PRAGMA foreign_keys failed: %v", err)
	}
	if fk != 1 {
		t.Errorf("PRAGMA foreign_keys = %d, want 1", fk)
	}

	var legacy int
	if err := db.QueryRow("PRAGMA legacy_alter_table").Scan(&legacy); err != nil {
		t.Fatalf("PRAGMA legacy_alter_table failed: %v", err)
	}
	if legacy != 0 {
		t.Errorf("PRAGMA legacy_alter_table = %d, want 0", legacy)
	}

	// Ensure in-memory pool keeps state across sequential queries.
	if _, err := db.Exec(`CREATE TABLE mem_check (id INTEGER PRIMARY KEY, val TEXT)`); err != nil {
		t.Fatalf("create mem_check failed: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO mem_check (val) VALUES ('ok')`); err != nil {
		t.Fatalf("insert mem_check failed: %v", err)
	}
	var got string
	if err := db.QueryRow(`SELECT val FROM mem_check`).Scan(&got); err != nil || got != "ok" {
		t.Fatalf("select mem_check = (%q, %v), want ('ok', nil)", got, err)
	}

	// File-based DB opens cleanly too.
	fileDB, err := b.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("Open(file) failed: %v", err)
	}
	_ = fileDB.Close()
}

func TestCustomTemporalAndRegexFunctions(t *testing.T) {
	_, db := openTestDB(t)

	// regexp and REGEXP operator
	var matched bool
	if err := db.QueryRow(`SELECT 'Hello World' REGEXP '^Hello'`).Scan(&matched); err != nil || !matched {
		t.Fatalf("REGEXP = (%v, %v), want (true, nil)", matched, err)
	}
	if err := db.QueryRow(`SELECT 'Hello World' REGEXP '(?i)' || 'world$'`).Scan(&matched); err != nil || !matched {
		t.Fatalf("iregex REGEXP = (%v, %v), want (true, nil)", matched, err)
	}
	if err := db.QueryRow(`SELECT 'Hello' REGEXP '^world'`).Scan(&matched); err != nil || matched {
		t.Fatalf("non-matching REGEXP = (%v, %v), want (false, nil)", matched, err)
	}
	var nullMatch sql.NullBool
	if err := db.QueryRow(`SELECT regexp(NULL, 'abc')`).Scan(&nullMatch); err != nil || nullMatch.Valid {
		t.Fatalf("regexp(NULL, 'abc') = (%+v, %v), want NULL", nullMatch, err)
	}

	// django_date_extract & django_datetime_extract
	// 2024-03-17 is a Sunday: week_day=1, iso_week_day=7, week=11, quarter=1
	extractCases := []struct {
		query string
		want  int64
	}{
		{`SELECT django_date_extract('year', '2024-03-17')`, 2024},
		{`SELECT django_date_extract('quarter', '2024-03-17')`, 1},
		{`SELECT django_date_extract('month', '2024-03-17')`, 3},
		{`SELECT django_date_extract('day', '2024-03-17')`, 17},
		{`SELECT django_date_extract('week_day', '2024-03-17')`, 1},
		{`SELECT django_date_extract('iso_week_day', '2024-03-17')`, 7},
		{`SELECT django_date_extract('week', '2024-03-17')`, 11},
		{`SELECT django_date_extract('iso_year', '2024-03-17')`, 2024},
		{`SELECT django_datetime_extract('hour', '2024-03-17 02:30:45', 'America/New_York', 'UTC')`, 22},
		{`SELECT django_datetime_extract('day', '2024-03-17 02:30:45', 'America/New_York', 'UTC')`, 16},
		{`SELECT django_datetime_extract('hour', '2024-03-17 22:30:45', '+03:00', 'UTC')`, 1},
		{`SELECT django_time_extract('hour', '14:25:36.123456')`, 14},
		{`SELECT django_time_extract('minute', '14:25:36.123456')`, 25},
		{`SELECT django_time_extract('second', '14:25:36.123456')`, 36},
		{`SELECT django_time_extract('microsecond', '14:25:36.123456')`, 123456},
	}
	for _, tc := range extractCases {
		var got int64
		if err := db.QueryRow(tc.query).Scan(&got); err != nil {
			t.Errorf("%s failed: %v", tc.query, err)
			continue
		}
		if got != tc.want {
			t.Errorf("%s = %d, want %d", tc.query, got, tc.want)
		}
	}

	// trunc & cast functions
	strCases := []struct {
		query string
		want  string
	}{
		{`SELECT django_date_trunc('year', '2024-05-17', NULL, NULL)`, "2024-01-01"},
		{`SELECT django_date_trunc('quarter', '2024-05-17', NULL, NULL)`, "2024-04-01"},
		{`SELECT django_date_trunc('month', '2024-05-17', NULL, NULL)`, "2024-05-01"},
		{`SELECT django_date_trunc('week', '2024-05-17', NULL, NULL)`, "2024-05-13"},
		{`SELECT django_date_trunc('day', '2024-05-17', NULL, NULL)`, "2024-05-17"},
		{`SELECT django_datetime_trunc('quarter', '2024-05-17 15:23:45', NULL, NULL)`, "2024-04-01 00:00:00"},
		{`SELECT django_datetime_trunc('hour', '2024-05-17 15:23:45', NULL, NULL)`, "2024-05-17 15:00:00"},
		{`SELECT django_datetime_trunc('minute', '2024-05-17 15:23:45', NULL, NULL)`, "2024-05-17 15:23:00"},
		{`SELECT django_datetime_trunc('second', '2024-05-17 15:23:45.123456', NULL, NULL)`, "2024-05-17 15:23:45"},
		{`SELECT django_time_trunc('hour', '15:23:45', NULL, NULL)`, "15:00:00"},
		{`SELECT django_time_trunc('minute', '15:23:45', NULL, NULL)`, "15:23:00"},
		{`SELECT django_time_trunc('second', '15:23:45.999', NULL, NULL)`, "15:23:45"},
		{`SELECT django_datetime_cast_date('2024-03-17 02:30:45', 'America/New_York', 'UTC')`, "2024-03-16"},
		{`SELECT django_datetime_cast_time('2024-03-17 02:30:45.000500', 'UTC', 'UTC')`, "02:30:45.000500"},
		{`SELECT django_format_dtdelta('+', '2024-03-17 10:00:00', 3600000000)`, "2024-03-17 11:00:00"},
		{`SELECT django_format_dtdelta('-', '2024-03-18 12:30:00', '2024-03-17 10:00:00')`, "1 day, 2:30:00"},
	}
	for _, tc := range strCases {
		var got string
		if err := db.QueryRow(tc.query).Scan(&got); err != nil {
			t.Errorf("%s failed: %v", tc.query, err)
			continue
		}
		if got != tc.want {
			t.Errorf("%s = %q, want %q", tc.query, got, tc.want)
		}
	}

	// diff functions
	var diff int64
	if err := db.QueryRow(`SELECT django_time_diff('12:00:05', '12:00:00')`).Scan(&diff); err != nil || diff != 5_000_000 {
		t.Errorf("django_time_diff = (%d, %v), want 5000000", diff, err)
	}
	if err := db.QueryRow(`SELECT django_timestamp_diff('2024-03-17 12:00:05', '2024-03-17 12:00:00')`).Scan(&diff); err != nil || diff != 5_000_000 {
		t.Errorf("django_timestamp_diff = (%d, %v), want 5000000", diff, err)
	}

	var scaled float64
	if err := db.QueryRow(`SELECT django_format_dtdelta('*', 1000, 2.5)`).Scan(&scaled); err != nil || scaled != 2500 {
		t.Errorf("django_format_dtdelta(*) = (%v, %v), want 2500", scaled, err)
	}
	if err := db.QueryRow(`SELECT django_format_dtdelta('/', 1000, 4)`).Scan(&scaled); err != nil || scaled != 250 {
		t.Errorf("django_format_dtdelta(/) = (%v, %v), want 250", scaled, err)
	}
}

func TestCustomMathStringHashAndAggregateFunctions(t *testing.T) {
	_, db := openTestDB(t)

	floatTests := []struct {
		query string
		want  float64
	}{
		{`SELECT ACOS(1)`, 0},
		{`SELECT ASIN(0)`, 0},
		{`SELECT ATAN(0)`, 0},
		{`SELECT ATAN2(1, 1)`, math.Pi / 4},
		{`SELECT CEILING(2.3)`, 3},
		{`SELECT COS(0)`, 1},
		{`SELECT COT(PI() / 4)`, 1},
		{`SELECT DEGREES(PI())`, 180},
		{`SELECT EXP(0)`, 1},
		{`SELECT FLOOR(2.9)`, 2},
		{`SELECT LN(EXP(2))`, 2},
		{`SELECT LOG(10, 1000)`, 3},
		{`SELECT MOD(10, 3)`, 1},
		{`SELECT PI()`, math.Pi},
		{`SELECT POWER(2, 10)`, 1024},
		{`SELECT RADIANS(180)`, math.Pi},
		{`SELECT SIN(PI() / 2)`, 1},
		{`SELECT SQRT(81)`, 9},
		{`SELECT TAN(0)`, 0},
	}
	for _, tc := range floatTests {
		var got float64
		if err := db.QueryRow(tc.query).Scan(&got); err != nil {
			t.Errorf("%s failed: %v", tc.query, err)
			continue
		}
		if math.Abs(got-tc.want) > 1e-9 {
			t.Errorf("%s = %v, want %v", tc.query, got, tc.want)
		}
	}

	var rnd float64
	if err := db.QueryRow(`SELECT RAND()`).Scan(&rnd); err != nil || rnd < 0 || rnd >= 1 {
		t.Errorf("RAND() = (%v, %v), want [0, 1)", rnd, err)
	}

	// Bitwise & Sign
	intTests := []struct {
		query string
		want  int64
	}{
		{`SELECT BITAND(6, 3)`, 2},
		{`SELECT BITOR(6, 3)`, 7},
		{`SELECT BITXOR(6, 3)`, 5},
		{`SELECT SIGN(-42)`, -1},
		{`SELECT SIGN(0)`, 0},
		{`SELECT SIGN(42)`, 1},
	}
	for _, tc := range intTests {
		var got int64
		if err := db.QueryRow(tc.query).Scan(&got); err != nil || got != tc.want {
			t.Errorf("%s = (%d, %v), want %d", tc.query, got, err, tc.want)
		}
	}

	// String & Hash
	sumMD5 := md5.Sum([]byte("django"))
	sumSHA1 := sha1.Sum([]byte("django"))
	sumSHA224 := sha256.Sum224([]byte("django"))
	sumSHA256 := sha256.Sum256([]byte("django"))
	sumSHA384 := sha512.Sum384([]byte("django"))
	sumSHA512 := sha512.Sum512([]byte("django"))

	strHashTests := []struct {
		query string
		want  string
	}{
		{`SELECT LPAD('42', 5, '0')`, "00042"},
		{`SELECT LPAD('hello', 3, '0')`, "hel"},
		{`SELECT RPAD('42', 5, '0')`, "42000"},
		{`SELECT REPEAT('ab', 3)`, "ababab"},
		{`SELECT REVERSE('héllo')`, "olléh"},
		{`SELECT MD5('django')`, hex.EncodeToString(sumMD5[:])},
		{`SELECT SHA1('django')`, hex.EncodeToString(sumSHA1[:])},
		{`SELECT SHA224('django')`, hex.EncodeToString(sumSHA224[:])},
		{`SELECT SHA256('django')`, hex.EncodeToString(sumSHA256[:])},
		{`SELECT SHA384('django')`, hex.EncodeToString(sumSHA384[:])},
		{`SELECT SHA512('django')`, hex.EncodeToString(sumSHA512[:])},
	}
	for _, tc := range strHashTests {
		var got string
		if err := db.QueryRow(tc.query).Scan(&got); err != nil || got != tc.want {
			t.Errorf("%s = (%q, %v), want %q", tc.query, got, err, tc.want)
		}
	}

	// Aggregates
	if _, err := db.Exec(`CREATE TABLE nums (v REAL)`); err != nil {
		t.Fatal(err)
	}
	// Empty table -> all NULL
	var emptyVal sql.NullFloat64
	for _, fn := range []string{"STDDEV_POP", "STDDEV_SAMP", "VAR_POP", "VAR_SAMP"} {
		if err := db.QueryRow("SELECT " + fn + "(v) FROM nums").Scan(&emptyVal); err != nil || emptyVal.Valid {
			t.Errorf("%s on empty table = (%+v, %v), want NULL", fn, emptyVal, err)
		}
	}

	// Single row -> 0 for POP, NULL for SAMP
	if _, err := db.Exec(`INSERT INTO nums VALUES (10), (NULL)`); err != nil {
		t.Fatal(err)
	}
	var popVal float64
	if err := db.QueryRow(`SELECT STDDEV_POP(v) FROM nums`).Scan(&popVal); err != nil || popVal != 0 {
		t.Errorf("STDDEV_POP single = (%v, %v), want 0", popVal, err)
	}
	if err := db.QueryRow(`SELECT VAR_SAMP(v) FROM nums`).Scan(&emptyVal); err != nil || emptyVal.Valid {
		t.Errorf("VAR_SAMP single = (%+v, %v), want NULL", emptyVal, err)
	}

	// Values [2, 4, 4, 4, 5, 5, 7, 9]: mean=5, var_pop=4.0, stddev_pop=2.0, var_samp=32/7, stddev_samp=sqrt(32/7)
	if _, err := db.Exec(`DELETE FROM nums`); err != nil {
		t.Fatal(err)
	}
	for _, v := range []float64{2, 4, 4, 4, 5, 5, 7, 9} {
		if _, err := db.Exec(`INSERT INTO nums VALUES (?)`, v); err != nil {
			t.Fatal(err)
		}
	}
	var stdPop, stdSamp, varPop, varSamp float64
	if err := db.QueryRow(`SELECT STDDEV_POP(v), STDDEV_SAMP(v), VAR_POP(v), VAR_SAMP(v) FROM nums`).
		Scan(&stdPop, &stdSamp, &varPop, &varSamp); err != nil {
		t.Fatalf("aggregates query failed: %v", err)
	}
	if math.Abs(varPop-4.0) > 1e-9 || math.Abs(stdPop-2.0) > 1e-9 ||
		math.Abs(varSamp-(32.0/7.0)) > 1e-9 || math.Abs(stdSamp-math.Sqrt(32.0/7.0)) > 1e-9 {
		t.Errorf("aggregates = (%v, %v, %v, %v)", stdPop, stdSamp, varPop, varSamp)
	}
}

func TestOperationsAndFeatures(t *testing.T) {
	b, db := openTestDB(t)
	ops := b.Operations()
	feat := b.Features()

	if ops.QuoteName("users") != `"users"` {
		t.Errorf("QuoteName(users) = %q", ops.QuoteName("users"))
	}
	if ops.QuoteName(`bad"col`) != `"bad""col"` {
		t.Errorf("QuoteName(bad\"col) = %q", ops.QuoteName(`bad"col`))
	}
	if ops.QuoteName(`"already"`) != `"already"` {
		t.Errorf("QuoteName(\"already\") = %q", ops.QuoteName(`"already"`))
	}
	if ops.Placeholder(1) != "?" || ops.Placeholder(5) != "?" {
		t.Error("Placeholder should always return ?")
	}
	if !ops.SupportsReturning() {
		t.Error("SupportsReturning() = false, want true")
	}
	if ops.NoLimitValue() != -1 {
		t.Errorf("NoLimitValue() = %d, want -1", ops.NoLimitValue())
	}
	if got := ops.LimitOffsetSQL(-1, 5); got != "LIMIT -1 OFFSET 5" {
		t.Errorf("LimitOffsetSQL(-1, 5) = %q, want %q", got, "LIMIT -1 OFFSET 5")
	}
	if got := ops.LimitOffsetSQL(10, 5); got != "LIMIT 10 OFFSET 5" {
		t.Errorf("LimitOffsetSQL(10, 5) = %q", got)
	}
	if got := ops.ForUpdateSQL(true, true, []string{"t"}, false); got != "" {
		t.Errorf("ForUpdateSQL = %q, want empty string", got)
	}
	if ops.RandomFunctionSQL() != "RAND()" {
		t.Errorf("RandomFunctionSQL() = %q", ops.RandomFunctionSQL())
	}

	// Verify LimitOffsetSQL(-1, 5) actually executes validly on SQLite!
	if _, err := db.Exec(`CREATE TABLE lim_t (id INTEGER PRIMARY KEY)`); err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 7; i++ {
		if _, err := db.Exec(`INSERT INTO lim_t (id) VALUES (?)`, i); err != nil {
			t.Fatal(err)
		}
	}
	rows, err := db.Query("SELECT id FROM lim_t ORDER BY id " + ops.LimitOffsetSQL(-1, 5))
	if err != nil {
		t.Fatalf("LIMIT -1 OFFSET 5 failed: %v", err)
	}
	var ids []int64
	for rows.Next() {
		var id int64
		_ = rows.Scan(&id)
		ids = append(ids, id)
	}
	_ = rows.Close()
	if len(ids) != 2 || ids[0] != 6 || ids[1] != 7 {
		t.Errorf("LIMIT -1 OFFSET 5 ids = %v, want [6 7]", ids)
	}

	// LastInsertID
	id, err := ops.LastInsertID(context.Background(), db, "lim_t", "id")
	if err != nil || id != 7 {
		t.Errorf("LastInsertID = (%d, %v), want 7", id, err)
	}

	// Adapt values
	if v, err := ops.AdaptDateValue(types.NewDate(2025, time.February, 3)); err != nil || v != "2025-02-03" {
		t.Errorf("AdaptDateValue = (%v, %v)", v, err)
	}
	// Zero microseconds -> no fractional part
	dtNoUs := time.Date(2025, time.March, 4, 10, 20, 30, 0, time.FixedZone("EST", -5*3600))
	if v, err := ops.AdaptDatetimeValue(dtNoUs); err != nil || v != "2025-03-04 15:20:30" {
		t.Errorf("AdaptDatetimeValue(no us) = (%v, %v)", v, err)
	}
	// Non-zero microseconds -> .000000
	dtWithUs := time.Date(2025, time.March, 4, 10, 20, 30, 45000, time.UTC)
	if v, err := ops.AdaptDatetimeValue(dtWithUs); err != nil || v != "2025-03-04 10:20:30.000045" {
		t.Errorf("AdaptDatetimeValue(with us) = (%v, %v)", v, err)
	}
	if v, err := ops.AdaptTimeValue(types.NewTime(8, 9, 10, 0)); err != nil || v != "08:09:10" {
		t.Errorf("AdaptTimeValue(no us) = (%v, %v)", v, err)
	}
	if v, err := ops.AdaptTimeValue(types.NewTime(8, 9, 10, 7)); err != nil || v != "08:09:10.000007" {
		t.Errorf("AdaptTimeValue(with us) = (%v, %v)", v, err)
	}
	if v, err := ops.AdaptDurationValue(types.DurationFromMicroseconds(1234567)); err != nil || v != int64(1234567) {
		t.Errorf("AdaptDurationValue = (%v, %v)", v, err)
	}
	u, err := types.ParseUUID("550e8400-e29b-41d4-a716-446655440000")
	if err != nil {
		t.Fatal(err)
	}
	if v, err := ops.AdaptUUIDValue(u); err != nil || v != "550e8400e29b41d4a716446655440000" {
		t.Errorf("AdaptUUIDValue = (%v, %v)", v, err)
	}
	dec, _ := types.ParseDecimal("42.5")
	if v, err := ops.AdaptDecimalValue(dec, 6, 2); err != nil || v != "42.50" {
		t.Errorf("AdaptDecimalValue = (%v, %v)", v, err)
	}

	// SQL builders executed against SQLite
	sqlExpr, args, err := ops.DatetimeExtractSQL("month", "?", []any{"2025-07-15 10:00:00"}, "")
	if err != nil {
		t.Fatal(err)
	}
	var m int
	if err := db.QueryRow("SELECT "+sqlExpr, args...).Scan(&m); err != nil || m != 7 {
		t.Errorf("DatetimeExtractSQL exec = (%d, %v), want 7", m, err)
	}

	// Features assertions matching Django 5.2 SQLite
	if !feat.CanReturnColumnsFromInsert() || !feat.CanReturnRowsFromInsert() || !feat.CanReturnColumnsFromBulkInsert() {
		t.Error("expected RETURNING features to be true")
	}
	if !feat.UsesSavepoints() || !feat.CanReleaseSavepoints() || !feat.CanRollbackDDL() {
		t.Error("expected savepoints & rollback DDL to be true")
	}
	if feat.SupportsSelectForUpdate() || feat.SupportsTimezones() || feat.CanCreateInlineFK() {
		t.Error("expected SelectForUpdate, SupportsTimezones, CanCreateInlineFK to be false")
	}
	if !feat.SupportsNullsOrder() || !feat.OrderByNullsFirst() || !feat.SupportsCompositePrimaryKeys() {
		t.Error("expected NullsOrder, OrderByNullsFirst, CompositePrimaryKeys to be true")
	}
	if !feat.SupportsGeneratedColumns() || !feat.SupportsStoredGeneratedColumns() || !feat.SupportsVirtualGeneratedColumns() {
		t.Error("expected generated columns features to be true")
	}
	if !feat.SupportsUpdateConflicts() || !feat.SupportsUpdateConflictsWithTarget() {
		t.Error("expected update conflict features to be true")
	}
	if feat.MaxQueryParams() != 999 {
		t.Errorf("MaxQueryParams() = %d, want 999", feat.MaxQueryParams())
	}
}

func TestSchemaEditorAndIntrospection(t *testing.T) {
	b, db := openTestDB(t)
	ctx := context.Background()
	se := b.SchemaEditor(db)
	intro := b.Introspection(db)

	// QuoteValue checks
	qv, err := se.QuoteValue("O'Reilly")
	if err != nil || qv != "'O''Reilly'" {
		t.Errorf("QuoteValue(string) = (%q, %v)", qv, err)
	}
	qv, err = se.QuoteValue([]byte{0xde, 0xad, 0xbe, 0xef})
	if err != nil || qv != "X'deadbeef'" {
		t.Errorf("QuoteValue([]byte) = (%q, %v)", qv, err)
	}
	qv, err = se.QuoteValue(true)
	if err != nil || qv != "1" {
		t.Errorf("QuoteValue(bool) = (%q, %v)", qv, err)
	}
	uid, err := types.ParseUUID("550e8400-e29b-41d4-a716-446655440000")
	if err != nil {
		t.Fatal(err)
	}
	qv, err = se.QuoteValue(uid)
	if err != nil || qv != "'550e8400e29b41d4a716446655440000'" {
		t.Errorf("QuoteValue(UUID) = (%q, %v)", qv, err)
	}

	// Create parent table
	err = se.CreateTable(ctx, backend.TableSpec{
		Name: "authors",
		Columns: []backend.ColumnSpec{
			{Name: "id", Type: "AutoField", PrimaryKey: true, AutoIncrement: true},
			{Name: "name", Type: "CharField", MaxLength: 100, Collation: "nocase"},
			{Name: "uid", Type: "UUIDField", Unique: true},
			{Name: "meta", Type: "JSONField", Nullable: true},
			{Name: "rating", Type: "PositiveIntegerField", HasDefault: true, Default: 5},
		},
		Indexes: []backend.IndexSpec{
			{Name: "idx_authors_name", Columns: []string{"name"}, Orders: []string{"DESC"}},
		},
	})
	if err != nil {
		t.Fatalf("CreateTable(authors) failed: %v", err)
	}

	// Create child table with FK
	err = se.CreateTable(ctx, backend.TableSpec{
		Name: "books",
		Columns: []backend.ColumnSpec{
			{Name: "id", Type: "BigAutoField", PrimaryKey: true, AutoIncrement: true},
			{Name: "title", Type: "CharField", MaxLength: 200},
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
			{Name: "price", Type: "DecimalField", MaxDigits: 10, DecimalPlaces: 2},
			{Name: "read_time", Type: "DurationField", Nullable: true},
			{Name: "cover", Type: "BinaryField", Nullable: true},
		},
		Constraints: []backend.ConstraintSpec{
			{Name: "uniq_author_title", Type: backend.ConstraintUnique, Columns: []string{"author_id", "title"}},
			{Name: "chk_title_nonempty", Type: backend.ConstraintCheck, CheckSQL: `"title" != ''`},
		},
	})
	if err != nil {
		t.Fatalf("CreateTable(books) failed: %v", err)
	}

	// Verify TableNames
	names, err := intro.TableNames(ctx, false)
	if err != nil {
		t.Fatalf("TableNames failed: %v", err)
	}
	if strings.Join(names, ",") != "authors,books" {
		t.Errorf("TableNames = %v, want [authors books]", names)
	}

	// Verify TableDescription
	authorCols, err := intro.TableDescription(ctx, "authors")
	if err != nil {
		t.Fatalf("TableDescription(authors) failed: %v", err)
	}
	if len(authorCols) != 5 {
		t.Fatalf("len(authorCols) = %d, want 5", len(authorCols))
	}
	if authorCols[0].FieldType != "AutoField" {
		t.Errorf("id FieldType = %q, want AutoField", authorCols[0].FieldType)
	}
	if authorCols[1].FieldType != "CharField" || authorCols[1].DisplaySize != 100 || authorCols[1].Collation != "nocase" {
		t.Errorf("name ColumnInfo = %+v", authorCols[1])
	}
	if authorCols[3].FieldType != "JSONField" || !authorCols[3].Nullable {
		t.Errorf("meta ColumnInfo = %+v", authorCols[3])
	}
	if authorCols[4].FieldType != "PositiveIntegerField" || !authorCols[4].Default.Valid || authorCols[4].Default.V != "5" {
		t.Errorf("rating ColumnInfo = %+v", authorCols[4])
	}

	// Verify Constraints & Indexes
	bookCons, err := intro.Constraints(ctx, "books")
	if err != nil {
		t.Fatalf("Constraints(books) failed: %v", err)
	}
	if pk, ok := bookCons["__primary__"]; !ok || !pk.PrimaryKey || len(pk.Columns) != 1 || pk.Columns[0] != "id" {
		t.Errorf("books PK constraint = %+v", bookCons["__primary__"])
	}
	if uc, ok := bookCons["uniq_author_title"]; !ok || !uc.Unique || len(uc.Columns) != 2 {
		t.Errorf("books unique constraint = %+v", bookCons["uniq_author_title"])
	}
	if cc, ok := bookCons["chk_title_nonempty"]; !ok || !cc.Check {
		t.Errorf("books check constraint = %+v", bookCons["chk_title_nonempty"])
	}
	if fk, ok := bookCons["fk_0"]; !ok || fk.ForeignKey == nil || fk.ForeignKey.Table != "authors" {
		t.Errorf("books FK constraint = %+v", bookCons["fk_0"])
	}

	authorIdxs, err := intro.Indexes(ctx, "authors")
	if err != nil {
		t.Fatalf("Indexes(authors) failed: %v", err)
	}
	if idx, ok := authorIdxs["idx_authors_name"]; !ok || len(idx.Orders) != 1 || idx.Orders[0] != "DESC" {
		t.Errorf("idx_authors_name = %+v", authorIdxs["idx_authors_name"])
	}

	// Insert sample data to verify table-rebuild mutations preserve data!
	if _, err := db.Exec(`INSERT INTO authors (id, name, uid, meta, rating) VALUES (1, 'Alice', '550e8400e29b41d4a716446655440000', '{"k":1}', 10)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO books (id, title, author_id, price) VALUES (1, 'Go ORM', 1, 29.99)`); err != nil {
		t.Fatal(err)
	}

	// AddColumn: nullable directly, and NOT NULL with default via table rebuild
	if err := se.AddColumn(ctx, "authors", backend.ColumnSpec{
		Name:     "bio",
		Type:     "TextField",
		Nullable: true,
	}); err != nil {
		t.Fatalf("AddColumn(bio) failed: %v", err)
	}
	if err := se.AddColumn(ctx, "authors", backend.ColumnSpec{
		Name:       "active",
		Type:       "BooleanField",
		Nullable:   false,
		HasDefault: true,
		Default:    true,
		Unique:     true, // triggers remakeTable
	}); err != nil {
		t.Fatalf("AddColumn(active via rebuild) failed: %v", err)
	}

	var activeVal bool
	var authorName string
	if err := db.QueryRow(`SELECT name, active FROM authors WHERE id = 1`).Scan(&authorName, &activeVal); err != nil || authorName != "Alice" || !activeVal {
		t.Fatalf("after AddColumn rebuild: name=%q active=%v err=%v", authorName, activeVal, err)
	}
	// Standalone index should still exist after rebuild!
	authorIdxs, err = intro.Indexes(ctx, "authors")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := authorIdxs["idx_authors_name"]; !ok {
		t.Error("idx_authors_name lost after table rebuild")
	}

	// AlterColumn: rename column directly + change nullable->NOT NULL via rebuild
	if err := se.AlterColumn(ctx, "authors",
		backend.ColumnSpec{Name: "bio", Type: "TextField", Nullable: true},
		backend.ColumnSpec{Name: "biography", Type: "TextField", Nullable: false, HasDefault: true, Default: "N/A"},
	); err != nil {
		t.Fatalf("AlterColumn(bio->biography) failed: %v", err)
	}
	var bio string
	if err := db.QueryRow(`SELECT biography FROM authors WHERE id = 1`).Scan(&bio); err != nil || bio != "N/A" {
		t.Errorf("after AlterColumn coalesce: bio=%q err=%v", bio, err)
	}

	// Rename only (no constraint changes -> ALTER TABLE RENAME COLUMN)
	if err := se.AlterColumn(ctx, "books",
		backend.ColumnSpec{Name: "cover", Type: "BinaryField", Nullable: true},
		backend.ColumnSpec{Name: "cover_img", Type: "BinaryField", Nullable: true},
	); err != nil {
		t.Fatalf("AlterColumn(cover->cover_img) failed: %v", err)
	}

	// AddConstraint & DropConstraint
	if err := se.AddConstraint(ctx, "books", backend.ConstraintSpec{
		Name:     "chk_price_pos",
		Type:     backend.ConstraintCheck,
		CheckSQL: `"price" >= 0`,
	}); err != nil {
		t.Fatalf("AddConstraint failed: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO books (title, author_id, price) VALUES ('Bad', 1, -5)`); err == nil {
		t.Error("expected CHECK constraint failure on negative price")
	}
	if err := se.DropConstraint(ctx, "books", "chk_price_pos"); err != nil {
		t.Fatalf("DropConstraint failed: %v", err)
	}

	// DropColumn (direct & rebuild)
	if err := se.DropColumn(ctx, "books", "cover_img"); err != nil {
		t.Fatalf("DropColumn(cover_img) failed: %v", err)
	}
	if err := se.DropColumn(ctx, "authors", "active"); err != nil {
		t.Fatalf("DropColumn(active unique) failed: %v", err)
	}

	// DropIndex, RenameTable, DropTable
	if err := se.DropIndex(ctx, "authors", "idx_authors_name"); err != nil {
		t.Fatalf("DropIndex failed: %v", err)
	}
	if err := se.RenameTable(ctx, "books", "volumes"); err != nil {
		t.Fatalf("RenameTable failed: %v", err)
	}
	if err := se.DropTable(ctx, "volumes", false); err != nil {
		t.Fatalf("DropTable(volumes) failed: %v", err)
	}
	if err := se.DropTable(ctx, "authors", false); err != nil {
		t.Fatalf("DropTable(authors) failed: %v", err)
	}
}

func TestTranslateError(t *testing.T) {
	b, db := openTestDB(t)

	if b.TranslateError(nil) != nil {
		t.Error("TranslateError(nil) != nil")
	}

	// Real SQLite constraint errors
	if _, err := db.Exec(`CREATE TABLE err_t (id INTEGER PRIMARY KEY, code TEXT NOT NULL UNIQUE, age INTEGER CHECK (age >= 0))`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO err_t (id, code, age) VALUES (1, 'a', 10)`); err != nil {
		t.Fatal(err)
	}

	// Unique violation -> IntegrityError
	_, err := db.Exec(`INSERT INTO err_t (id, code, age) VALUES (2, 'a', 10)`)
	translated := b.TranslateError(err)
	if !errors.Is(translated, dberr.ErrIntegrity) || !errors.Is(translated, dberr.ErrDatabase) {
		t.Errorf("unique violation translated = %T (%v), want IntegrityError", translated, translated)
	}

	// NOT NULL violation -> IntegrityError
	_, err = db.Exec(`INSERT INTO err_t (id, code, age) VALUES (3, NULL, 10)`)
	if !errors.Is(b.TranslateError(err), dberr.ErrIntegrity) {
		t.Errorf("NOT NULL violation want IntegrityError, got %T", b.TranslateError(err))
	}

	// CHECK violation -> IntegrityError
	_, err = db.Exec(`INSERT INTO err_t (id, code, age) VALUES (4, 'b', -1)`)
	if !errors.Is(b.TranslateError(err), dberr.ErrIntegrity) {
		t.Errorf("CHECK violation want IntegrityError, got %T", b.TranslateError(err))
	}

	// Syntax error / no such table -> ProgrammingError (and DatabaseError)
	_, err = db.Query(`SELECT * FROM nonexistent_table`)
	translated = b.TranslateError(err)
	if !errors.Is(translated, dberr.ErrProgramming) || !errors.Is(translated, dberr.ErrDatabase) {
		t.Errorf("no such table translated = %T (%v), want ProgrammingError", translated, translated)
	}
	_, err = db.Exec(`SELEC BAD SYNTAX`)
	if !errors.Is(b.TranslateError(err), dberr.ErrProgramming) {
		t.Errorf("syntax error want ProgrammingError, got %T", b.TranslateError(err))
	}

	// Direct sqlite3.Error code mappings
	opCodes := []sqlite3.ErrNo{sqlite3.ErrBusy, sqlite3.ErrLocked, sqlite3.ErrCantOpen, sqlite3.ErrIoErr}
	for _, code := range opCodes {
		tr := b.TranslateError(sqlite3.Error{Code: code})
		if !errors.Is(tr, dberr.ErrOperational) {
			t.Errorf("code %v translated = %T, want OperationalError", code, tr)
		}
	}
	if tr := b.TranslateError(sqlite3.Error{Code: sqlite3.ErrTooBig}); !errors.Is(tr, dberr.ErrData) {
		t.Errorf("ErrTooBig translated = %T, want DataError", tr)
	}
	if tr := b.TranslateError(errors.New("generic failure")); !errors.Is(tr, dberr.ErrDatabase) {
		t.Errorf("generic error translated = %T, want DatabaseError", tr)
	}
}
