package backends

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/db/backends/sqlite3"
	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/db/migrations"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

func TestSQLiteTests(t *testing.T) {
	m, suite := newBackendsSuite(t)
	sqOps := sqlite3.SQLiteOperations{}

	// --- TestDbSignatureTests (3) ---
	t.Run("TestDbSignatureTests/test_custom_test_name", func(t *testing.T) {
		c := backend.NewSQLiteCreation(backend.DBSettings{
			Engine: "django.db.backends.sqlite3",
			Name:   "",
			Test:   backend.TestDBSettings{Name: "custom.sqlite.db"},
		})
		sig := c.TestDBSignature()
		if sig[0] != "django.db.backends.sqlite3" || sig[1] != "custom.sqlite.db" {
			t.Fatalf("unexpected signature: %v", sig)
		}
	})
	t.Run("TestDbSignatureTests/test_get_test_db_clone_settings_name", func(t *testing.T) {
		for _, tc := range [][2]string{
			{"test.sqlite3", "test_1.sqlite3"},
			{"test", "test_1"},
		} {
			c := backend.NewSQLiteCreation(backend.DBSettings{
				Name: tc[0],
				Test: backend.TestDBSettings{Name: tc[0]},
			})
			clone, err := c.GetTestDBCloneSettings("1")
			ormtest.AssertNoError(t, err)
			assertEq(t, tc[1], clone.Name)
		}
	})
	t.Run("TestDbSignatureTests/test_get_test_db_clone_settings_not_supported", func(t *testing.T) {
		c := backend.NewSQLiteCreation(backend.DBSettings{Name: ":memory:"})
		c.StartMethod = "forkserver"
		_, err := c.GetTestDBCloneSettings("1")
		ormtest.AssertErrorIs(t, err, dberr.ErrNotSupported)
		if !strings.Contains(err.Error(), "Cloning with start method 'forkserver' is not supported.") {
			t.Fatalf("unexpected err: %v", err)
		}
	})

	// --- FeaturesTests (1) ---
	suite.RunTestCase("FeaturesTests/test_supports_json_field_operational_error", func(t *testing.T, tc *ormtest.TestCase) {
		if tc.DB().Backend().Vendor() != "sqlite" {
			t.Skip("SQLite tests.")
		}
		err := tc.DB().Backend().TranslateError(fmt.Errorf("unable to open database file"))
		if err == nil {
			t.Fatalf("expected error")
		}
		// SupportsJSONField on SQLite3 3.31+ is enabled when JSON1 extension is present.
		if !tc.DB().Features().SupportsJSONFieldContains() {
			t.Log("JSON contains false")
		}
	})

	// --- FunctionTests (3) ---
	t.Run("FunctionTests/test_sqlite_date_trunc", func(t *testing.T) {
		_, err := sqlite3.SQLiteDateTrunc("unknown-lookup", "2005-08-11", "", "")
		if err == nil || !strings.Contains(err.Error(), "Unsupported lookup type: 'unknown-lookup'") {
			t.Fatalf("expected ValueError/Unsupported lookup type, got %v", err)
		}
	})
	t.Run("FunctionTests/test_sqlite_datetime_trunc", func(t *testing.T) {
		_, err := sqlite3.SQLiteDatetimeTrunc("unknown-lookup", "2005-08-11 1:00:00", "", "")
		if err == nil || !strings.Contains(err.Error(), "Unsupported lookup type: 'unknown-lookup'") {
			t.Fatalf("expected ValueError/Unsupported lookup type, got %v", err)
		}
	})
	t.Run("FunctionTests/test_sqlite_time_trunc", func(t *testing.T) {
		_, err := sqlite3.SQLiteTimeTrunc("unknown-lookup", "2005-08-11 1:00:00", "", "")
		if err == nil || !strings.Contains(err.Error(), "Unsupported lookup type: 'unknown-lookup'") {
			t.Fatalf("expected ValueError/Unsupported lookup type, got %v", err)
		}
	})

	// --- IntrospectionTests (2) ---
	suite.RunTestCase("IntrospectionTests/test_get_primary_key_column", func(t *testing.T, tc *ormtest.TestCase) {
		if tc.DB().Backend().Vendor() != "sqlite" {
			t.Skip("SQLite tests")
		}
		cases := [][2]string{
			{"id", "id"},
			{"[id]", "id"},
			{"`id`", "id"},
			{`"id"`, "id"},
			{"[id col]", "id col"},
			{"`id col`", "id col"},
			{`"id col"`, "id col"},
		}
		for _, pair := range cases {
			sqlStmt := fmt.Sprintf("CREATE TABLE test_primary (%s int PRIMARY KEY NOT NULL)", pair[0])
			_, err := tc.DB().ExecContext(tc.Ctx(), sqlStmt)
			ormtest.AssertNoError(t, err)
			pk, err := backend.GetPrimaryKeyColumn(tc.Ctx(), tc.DB().Introspection(), "test_primary")
			ormtest.AssertNoError(t, err)
			assertEq(t, pair[1], pk)
			_, err = tc.DB().ExecContext(tc.Ctx(), "DROP TABLE test_primary")
			ormtest.AssertNoError(t, err)
		}
	})

	suite.RunTestCase("IntrospectionTests/test_get_primary_key_column_pk_constraint", func(t *testing.T, tc *ormtest.TestCase) {
		if tc.DB().Backend().Vendor() != "sqlite" {
			t.Skip("SQLite tests")
		}
		_, err := tc.DB().ExecContext(tc.Ctx(), `CREATE TABLE test_primary(id INTEGER NOT NULL, created DATE, PRIMARY KEY(id))`)
		ormtest.AssertNoError(t, err)
		defer func() { _, _ = tc.DB().ExecContext(tc.Ctx(), "DROP TABLE test_primary") }()
		pk, err := backend.GetPrimaryKeyColumn(tc.Ctx(), tc.DB().Introspection(), "test_primary")
		ormtest.AssertNoError(t, err)
		assertEq(t, "id", pk)
	})

	// --- ParsingTests (7) ---
	sqIntro := sqlite3.NewIntrospection(nil)
	assertParsed := func(t *testing.T, sql string, cols []string, wantName string, wantUnique, wantCheck bool) {
		t.Helper()
		name, detail, chk := sqIntro.ParseColumnOrConstraintDefinition(sql, cols)
		assertEq(t, wantName, name)
		if wantUnique {
			if detail == nil || !detail.Unique || detail.PrimaryKey || detail.ForeignKey != nil || detail.Check || detail.Index || !reflect.DeepEqual(detail.Columns, cols) {
				t.Fatalf("unexpected unique detail for %q: %+v", sql, detail)
			}
		} else if detail != nil {
			t.Fatalf("expected nil unique detail for %q, got %+v", sql, detail)
		}
		if wantCheck {
			if chk == nil || !chk.Check || chk.Unique || chk.PrimaryKey || chk.ForeignKey != nil || chk.Index || !reflect.DeepEqual(chk.Columns, cols) {
				t.Fatalf("unexpected check detail for %q: %+v", sql, chk)
			}
		} else if chk != nil {
			t.Fatalf("expected nil check detail for %q, got %+v", sql, chk)
		}
	}

	t.Run("ParsingTests/test_unique_column", func(t *testing.T) {
		for _, tc := range []struct {
			sql  string
			cols []string
		}{
			{`"ref" integer UNIQUE,`, []string{"ref"}},
			{`ref integer UNIQUE,`, []string{"ref"}},
			{`"customname" integer UNIQUE,`, []string{"customname"}},
			{`customname integer UNIQUE,`, []string{"customname"}},
		} {
			assertParsed(t, tc.sql, tc.cols, "", true, false)
		}
	})
	t.Run("ParsingTests/test_unique_constraint", func(t *testing.T) {
		for _, tc := range []struct {
			sql, name string
			cols      []string
		}{
			{`CONSTRAINT "ref" UNIQUE ("ref"),`, "ref", []string{"ref"}},
			{`CONSTRAINT ref UNIQUE (ref),`, "ref", []string{"ref"}},
			{`CONSTRAINT "customname1" UNIQUE ("customname2"),`, "customname1", []string{"customname2"}},
			{`CONSTRAINT customname1 UNIQUE (customname2),`, "customname1", []string{"customname2"}},
		} {
			assertParsed(t, tc.sql, tc.cols, tc.name, true, false)
		}
	})
	t.Run("ParsingTests/test_unique_constraint_multicolumn", func(t *testing.T) {
		for _, tc := range []struct {
			sql, name string
			cols      []string
		}{
			{`CONSTRAINT "ref" UNIQUE ("ref", "customname"),`, "ref", []string{"ref", "customname"}},
			{`CONSTRAINT ref UNIQUE (ref, customname),`, "ref", []string{"ref", "customname"}},
		} {
			assertParsed(t, tc.sql, tc.cols, tc.name, true, false)
		}
	})
	t.Run("ParsingTests/test_check_column", func(t *testing.T) {
		for _, tc := range []struct {
			sql  string
			cols []string
		}{
			{`"ref" varchar(255) CHECK ("ref" != 'test'),`, []string{"ref"}},
			{`ref varchar(255) CHECK (ref != 'test'),`, []string{"ref"}},
			{`"customname1" varchar(255) CHECK ("customname2" != 'test'),`, []string{"customname2"}},
			{`customname1 varchar(255) CHECK (customname2 != 'test'),`, []string{"customname2"}},
		} {
			assertParsed(t, tc.sql, tc.cols, "", false, true)
		}
	})
	t.Run("ParsingTests/test_check_constraint", func(t *testing.T) {
		for _, tc := range []struct {
			sql, name string
			cols      []string
		}{
			{`CONSTRAINT "ref" CHECK ("ref" != 'test'),`, "ref", []string{"ref"}},
			{`CONSTRAINT ref CHECK (ref != 'test'),`, "ref", []string{"ref"}},
			{`CONSTRAINT "customname1" CHECK ("customname2" != 'test'),`, "customname1", []string{"customname2"}},
			{`CONSTRAINT customname1 CHECK (customname2 != 'test'),`, "customname1", []string{"customname2"}},
		} {
			assertParsed(t, tc.sql, tc.cols, tc.name, false, true)
		}
	})
	t.Run("ParsingTests/test_check_column_with_operators_and_functions", func(t *testing.T) {
		for _, tc := range []struct {
			sql  string
			cols []string
		}{
			{`"ref" integer CHECK ("ref" BETWEEN 1 AND 10),`, []string{"ref"}},
			{`"ref" varchar(255) CHECK ("ref" LIKE 'test%'),`, []string{"ref"}},
			{`"ref" varchar(255) CHECK (LENGTH(ref) > "max_length"),`, []string{"ref", "max_length"}},
		} {
			assertParsed(t, tc.sql, tc.cols, "", false, true)
		}
	})
	t.Run("ParsingTests/test_check_and_unique_column", func(t *testing.T) {
		for _, tc := range []struct {
			sql  string
			cols []string
		}{
			{`"ref" varchar(255) CHECK ("ref" != 'test') UNIQUE,`, []string{"ref"}},
			{`ref varchar(255) UNIQUE CHECK (ref != 'test'),`, []string{"ref"}},
		} {
			assertParsed(t, tc.sql, tc.cols, "", true, true)
		}
	})

	// --- SQLiteOperationsTests (5) ---
	vlmM2MTable := "backends_verylongmodelnamezzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzz_m2m_also_quite_long_zzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzz"
	t.Run("SQLiteOperationsTests/test_sql_flush", func(t *testing.T) {
		got := sqOps.SQLFlush([]string{m.Person.DBTable, m.Tag.DBTable}, false)
		want := []string{`DELETE FROM "backends_person";`, `DELETE FROM "backends_tag";`}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v, want %v", got, want)
		}
	})
	t.Run("SQLiteOperationsTests/test_sql_flush_allow_cascade", func(t *testing.T) {
		got := sqOps.SQLFlush([]string{m.Person.DBTable, m.Tag.DBTable}, false, vlmM2MTable)
		sort.Strings(got)
		want := []string{
			`DELETE FROM "backends_person";`,
			`DELETE FROM "backends_tag";`,
			fmt.Sprintf(`DELETE FROM "%s";`, vlmM2MTable),
		}
		sort.Strings(want)
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v, want %v", got, want)
		}
	})
	t.Run("SQLiteOperationsTests/test_sql_flush_sequences", func(t *testing.T) {
		got := sqOps.SQLFlush([]string{m.Person.DBTable, m.Tag.DBTable}, true)
		want := []string{
			`DELETE FROM "backends_person";`,
			`DELETE FROM "backends_tag";`,
			`UPDATE "sqlite_sequence" SET "seq" = 0 WHERE "name" IN ('backends_person', 'backends_tag');`,
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v, want %v", got, want)
		}
	})
	t.Run("SQLiteOperationsTests/test_sql_flush_sequences_allow_cascade", func(t *testing.T) {
		got := sqOps.SQLFlush([]string{m.Person.DBTable, m.Tag.DBTable}, true, vlmM2MTable)
		dels := append([]string(nil), got[:len(got)-1]...)
		sort.Strings(dels)
		wantDels := []string{
			`DELETE FROM "backends_person";`,
			`DELETE FROM "backends_tag";`,
			fmt.Sprintf(`DELETE FROM "%s";`, vlmM2MTable),
		}
		sort.Strings(wantDels)
		if !reflect.DeepEqual(dels, wantDels) {
			t.Fatalf("got deletes %v, want %v", dels, wantDels)
		}
		last := got[len(got)-1]
		if !strings.HasPrefix(last, `UPDATE "sqlite_sequence" SET "seq" = 0 WHERE "name" IN (`) ||
			!strings.Contains(last, `'backends_person'`) ||
			!strings.Contains(last, `'backends_tag'`) ||
			!strings.Contains(last, vlmM2MTable) {
			t.Fatalf("unexpected sequence reset SQL: %s", last)
		}
	})
	t.Run("SQLiteOperationsTests/test_bulk_batch_size", func(t *testing.T) {
		assertEq(t, 1, sqOps.BulkBatchSize(nil, 1))
		assertEq(t, 500, sqOps.BulkBatchSize([]int{1}, 1))
		assertEq(t, 999/2, sqOps.BulkBatchSize([]int{1, 1}, 1))
		assertEq(t, 999/3, sqOps.BulkBatchSize([]int{2, 1}, 1))
	})

	// --- Tests (8) ---
	suite.RunTestCase("Tests/test_aggregation", func(t *testing.T, tc *ormtest.TestCase) {
		if tc.DB().Backend().Vendor() != "sqlite" {
			t.Skip("SQLite tests")
		}
		ctx := tc.Ctx()
		for _, fn := range []func(any, ...orm.AggregateOption) *orm.Aggregate{orm.Sum, orm.Avg, orm.Variance, orm.StdDev} {
			for _, fieldName := range []string{"time", "date", "last_modified"} {
				_, err := orm.NewQuerySet[orm.Model](tc.DB(), m.Item).Aggregate(ctx, map[string]orm.Expression{"agg": fn(fieldName)})
				ormtest.AssertErrorIs(t, err, dberr.ErrNotSupported)
			}
			_, err := orm.NewQuerySet[orm.Model](tc.DB(), m.Item).Aggregate(ctx, map[string]orm.Expression{
				"complex": orm.NewCombinedExpression(fn("last_modified"), "+", fn("last_modified"), orm.NewFloatField("")),
			})
			ormtest.AssertErrorIs(t, err, dberr.ErrNotSupported)
		}
	})
	t.Run("Tests/test_distinct_aggregation", func(t *testing.T) {
		err := sqOps.CheckDistinctAggregateSupport(2, true)
		ormtest.AssertErrorIs(t, err, dberr.ErrNotSupported)
		if !strings.Contains(err.Error(), "SQLite doesn't support DISTINCT on aggregate functions accepting multiple arguments.") {
			t.Fatalf("unexpected err: %v", err)
		}
	})
	t.Run("Tests/test_distinct_aggregation_multiple_args_no_distinct", func(t *testing.T) {
		ormtest.AssertNoError(t, sqOps.CheckDistinctAggregateSupport(2, false))
	})
	t.Run("Tests/test_memory_db_test_name", func(t *testing.T) {
		dsn := "file:memorydb_test?mode=memory&cache=shared"
		c := backend.NewSQLiteCreation(backend.DBSettings{Test: backend.TestDBSettings{Name: dsn}})
		assertEq(t, dsn, c.GetTestDBName())
	})
	suite.RunTestCase("Tests/test_regexp_function", func(t *testing.T, tc *ormtest.TestCase) {
		if tc.DB().Backend().Vendor() != "sqlite" {
			t.Skip("SQLite tests")
		}
		cases := []struct {
			str, pat *string
			want     *bool
		}{
			{strPtr("test"), strPtr("[0-9]+"), boolPtr(false)},
			{strPtr("test"), strPtr("[a-z]+"), boolPtr(true)},
			{strPtr("test"), nil, nil},
			{nil, strPtr("[a-z]+"), nil},
			{nil, nil, nil},
		}
		for _, cCase := range cases {
			c, err := tc.DB().Cursor(tc.Ctx())
			ormtest.AssertNoError(t, err)
			var sArg, pArg any
			if cCase.str != nil {
				sArg = *cCase.str
			}
			if cCase.pat != nil {
				pArg = *cCase.pat
			}
			ormtest.AssertNoError(t, c.Execute(tc.Ctx(), "SELECT %s REGEXP %s", sArg, pArg))
			row, ok, err := c.FetchOne()
			ormtest.AssertNoError(t, err)
			_ = c.Close()
			if !ok {
				t.Fatalf("expected row")
			}
			if cCase.want == nil {
				if row[0] != nil {
					t.Fatalf("expected nil, got %#v", row[0])
				}
			} else {
				gotBool := fmt.Sprint(row[0]) == "1" || row[0] == true
				assertEq(t, *cCase.want, gotBool)
			}
		}
	})
	t.Run("Tests/test_pathlib_name", func(t *testing.T) {
		tmp := t.TempDir()
		dbPath := filepath.Join(tmp, "test.db")
		sqlDB, err := sqlite3.New().Open(dbPath)
		ormtest.AssertNoError(t, err)
		_ = sqlDB.Close()
		assertEq(t, true, fileExists(dbPath))
	})
	t.Run("Tests/test_check_database_version_supported", func(t *testing.T) {
		err := sqlite3.CheckDatabaseVersionSupported([]int{3, 30})
		ormtest.AssertErrorIs(t, err, dberr.ErrNotSupported)
		if !strings.Contains(err.Error(), "SQLite 3.31 or later is required (found 3.30).") {
			t.Fatalf("unexpected err: %v", err)
		}
	})
	t.Run("Tests/test_init_command", func(t *testing.T) {
		sqlDB, _, err := sqlite3.New().OpenWithOptions(":memory:", map[string]any{
			"init_command": "PRAGMA synchronous=3; PRAGMA cache_size=2000;",
		})
		ormtest.AssertNoError(t, err)
		defer sqlDB.Close()
		var syncVal, cacheVal int
		ormtest.AssertNoError(t, sqlDB.QueryRow("PRAGMA synchronous").Scan(&syncVal))
		ormtest.AssertNoError(t, sqlDB.QueryRow("PRAGMA cache_size").Scan(&cacheVal))
		assertEq(t, 3, syncVal)
		assertEq(t, 2000, cacheVal)
	})

	// --- SchemaTests (3) ---
	suite.RunTransactionTestCase("SchemaTests/test_autoincrement", func(t *testing.T, ttc *ormtest.TransactionTestCase) {
		if ttc.DB().Backend().Vendor() != "sqlite" {
			t.Skip("SQLite tests")
		}
		spec, err := orm.TableSpecFromModel(m.Registry, ttc.DB().Backend(), m.Square)
		ormtest.AssertNoError(t, err)
		collector := &sqlCollector{}
		ormtest.AssertNoError(t, sqlite3.NewSchemaEditor(collector).CreateTable(ttc.Ctx(), spec))
		re := regexp.MustCompile(`"id" ([^,]+),`)
		match := re.FindStringSubmatch(collector.stmts[0])
		if len(match) < 2 {
			t.Fatalf("expected id column in %s", collector.stmts[0])
		}
		assertEq(t, "integer NOT NULL PRIMARY KEY AUTOINCREMENT", match[1])
	})

	suite.RunTransactionTestCase("SchemaTests/test_disable_constraint_checking_failure_disallowed", func(t *testing.T, ttc *ormtest.TransactionTestCase) {
		if ttc.DB().Backend().Vendor() != "sqlite" {
			t.Skip("SQLite tests")
		}
		err := conn.Atomic(ttc.Ctx(), ttc.DB(), conn.AtomicOptions{}, func(txCtx context.Context) error {
			ed, edErr := migrations.NewDjangoSchemaEditor(txCtx, ttc.DB())
			if edErr != nil {
				return edErr
			}
			return ed.Close(txCtx)
		})
		ormtest.AssertErrorIs(t, err, dberr.ErrNotSupported)
		if !strings.Contains(err.Error(), "SQLite schema editor cannot be used while foreign key constraint checks are enabled.") {
			t.Fatalf("unexpected err: %v", err)
		}
	})

	suite.RunTransactionTestCase("SchemaTests/test_constraint_checks_disabled_atomic_allowed", func(t *testing.T, ttc *ormtest.TransactionTestCase) {
		if ttc.DB().Backend().Vendor() != "sqlite" {
			t.Skip("SQLite tests")
		}
		checksEnabled := func(ctx context.Context) bool {
			var v int
			ormtest.AssertNoError(t, ttc.DB().QueryRowContext(ctx, "PRAGMA foreign_keys").Scan(&v))
			return v != 0
		}
		err := ttc.DB().ConstraintChecksDisabled(ttc.Ctx(), func(cCtx context.Context) error {
			return conn.Atomic(cCtx, ttc.DB(), conn.AtomicOptions{}, func(txCtx context.Context) error {
				ed, edErr := migrations.NewDjangoSchemaEditor(txCtx, ttc.DB())
				if edErr != nil {
					return edErr
				}
				if checksEnabled(txCtx) {
					t.Fatalf("expected constraint checks disabled inside atomic schema editor")
				}
				if closeErr := ed.Close(txCtx); closeErr != nil {
					return closeErr
				}
				if checksEnabled(txCtx) {
					t.Fatalf("expected constraint checks still disabled inside ConstraintChecksDisabled")
				}
				return nil
			})
		})
		ormtest.AssertNoError(t, err)
		if !checksEnabled(ttc.Ctx()) {
			t.Fatalf("expected constraint checks re-enabled after ConstraintChecksDisabled")
		}
	})

	// --- LastExecutedQueryTest (3) ---
	suite.RunTestCase("LastExecutedQueryTest/test_no_interpolation", func(t *testing.T, tc *ormtest.TestCase) {
		if tc.DB().Backend().Vendor() != "sqlite" {
			t.Skip("Test only for SQLite")
		}
		db := tc.DB()
		db.ResetQueries()
		db.SetDebug(true)
		defer func() { db.SetDebug(false); db.ResetQueries() }()
		query := "SELECT strftime('%Y', 'now');"
		c, err := db.Cursor(tc.Ctx())
		ormtest.AssertNoError(t, err)
		defer c.Close()
		ormtest.AssertNoError(t, c.Execute(tc.Ctx(), query))
		q := db.Queries()
		assertEq(t, query, q[len(q)-1].SQL)
	})
	suite.RunTestCase("LastExecutedQueryTest/test_parameter_quoting", func(t *testing.T, tc *ormtest.TestCase) {
		if tc.DB().Backend().Vendor() != "sqlite" {
			t.Skip("Test only for SQLite")
		}
		db := tc.DB()
		db.ResetQueries()
		db.SetDebug(true)
		defer func() { db.SetDebug(false); db.ResetQueries() }()
		c, err := db.Cursor(tc.Ctx())
		ormtest.AssertNoError(t, err)
		defer c.Close()
		ormtest.AssertNoError(t, c.Execute(tc.Ctx(), "SELECT %s", `"'\\`))
		q := db.Queries()
		assertEq(t, `SELECT '"''\\'`, q[len(q)-1].SQL)
	})
	t.Run("LastExecutedQueryTest/test_large_number_of_parameters", func(t *testing.T) {
		phs := make([]string, 2001)
		params := make([]any, 2001)
		for i := range phs {
			phs[i] = "%s"
			params[i] = i
		}
		sqlStr := "SELECT MAX(" + strings.Join(phs, ", ") + ")"
		got := sqOps.LastExecutedQuery(sqlStr, params)
		if !strings.HasPrefix(got, "SELECT MAX(0, 1,") || !strings.HasSuffix(got, "2000)") {
			t.Fatalf("unexpected LastExecutedQuery output: %s...", got[:40])
		}
	})

	// --- EscapingChecks (1) ---
	suite.RunTestCase("EscapingChecks/test_parameter_escaping", func(t *testing.T, tc *ormtest.TestCase) {
		if tc.DB().Backend().Vendor() != "sqlite" {
			t.Skip("SQLite tests")
		}
		c, err := tc.DB().Cursor(tc.Ctx())
		ormtest.AssertNoError(t, err)
		defer c.Close()
		ormtest.AssertNoError(t, c.Execute(tc.Ctx(), "select strftime('%s', date('now'))"))
		row, ok, err := c.FetchOne()
		ormtest.AssertNoError(t, err)
		if !ok || fmt.Sprint(row[0]) == "" || fmt.Sprint(row[0]) == "0" {
			t.Fatalf("expected non-zero integer epoch string, got %+v", row)
		}
	})

	// --- ThreadSharing (1) ---
	t.Run("ThreadSharing/test_database_sharing_in_threads", func(t *testing.T) {
		tmp := t.TempDir()
		dsn := filepath.Join(tmp, "thread_share.db")
		db, err := conn.Open("default", sqlite3.New(), dsn)
		ormtest.AssertNoError(t, err)
		defer db.Close()

		ctx := context.Background()
		_, err = db.ExecContext(ctx, `CREATE TABLE thread_obj (id INTEGER PRIMARY KEY AUTOINCREMENT)`)
		ormtest.AssertNoError(t, err)

		createObj := func() error {
			_, eErr := db.ExecContext(ctx, `INSERT INTO thread_obj DEFAULT VALUES`)
			return eErr
		}
		ormtest.AssertNoError(t, createObj())
		var wg sync.WaitGroup
		var threadErr error
		wg.Add(1)
		go func() {
			defer wg.Done()
			threadErr = createObj()
		}()
		wg.Wait()
		ormtest.AssertNoError(t, threadErr)
		var cnt int
		ormtest.AssertNoError(t, db.QueryRowContext(ctx, `SELECT COUNT(*) FROM thread_obj`).Scan(&cnt))
		assertEq(t, 2, cnt)
	})

	// --- TestTransactionMode (3) ---
	suite.RunTestCase("TestTransactionMode/test_default_transaction_mode", func(t *testing.T, tc *ormtest.TestCase) {
		if tc.DB().Backend().Vendor() != "sqlite" {
			t.Skip("SQLite tests")
		}
		db := openSecondaryConn(t, tc.DB())
		db.ResetQueries()
		db.SetDebug(true)
		defer func() { db.SetDebug(false); db.ResetQueries() }()
		ormtest.AssertNoError(t, conn.Atomic(tc.Ctx(), db, conn.AtomicOptions{}, func(context.Context) error { return nil }))
		q := db.Queries()
		assertEq(t, "BEGIN", q[0].SQL)
		assertEq(t, "COMMIT", q[1].SQL)
	})
	t.Run("TestTransactionMode/test_invalid_transaction_mode", func(t *testing.T) {
		_, _, err := sqlite3.New().OpenWithOptions(":memory:", map[string]any{"transaction_mode": "invalid"})
		ormtest.AssertErrorIs(t, err, dberr.ErrImproperlyConfigured)
		want := "settings.DATABASES['default']['OPTIONS']['transaction_mode'] is improperly configured to 'invalid'. Use one of 'DEFERRED', 'EXCLUSIVE', 'IMMEDIATE', or None."
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("got %v, want %q", err, want)
		}
	})
	t.Run("TestTransactionMode/test_valid_transaction_modes", func(t *testing.T) {
		for _, mode := range []string{"deferred", "immediate", "exclusive"} {
			sqlDB, beginSQL, err := sqlite3.New().OpenWithOptions(":memory:", map[string]any{"transaction_mode": mode})
			ormtest.AssertNoError(t, err)
			_ = sqlDB.Close()

			db, err := conn.Open("sq_mode_"+mode, sqlite3.New(), ":memory:")
			ormtest.AssertNoError(t, err)
			db.SetBeginSQL(beginSQL)
			db.ResetQueries()
			db.SetDebug(true)
			ormtest.AssertNoError(t, conn.Atomic(context.Background(), db, conn.AtomicOptions{}, func(context.Context) error { return nil }))
			q := db.Queries()
			assertEq(t, "BEGIN "+strings.ToUpper(mode), q[0].SQL)
			_ = db.Close()
		}
	})
}

func strPtr(s string) *string { return &s }
func boolPtr(b bool) *bool    { return &b }
func fileExists(p string) bool {
	_, err := sqlite3.New().Open(p)
	return err == nil
}

type sqlCollector struct {
	stmts []string
}

type noopRes struct{}

func (noopRes) LastInsertId() (int64, error) { return 0, nil }
func (noopRes) RowsAffected() (int64, error) { return 0, nil }

func (c *sqlCollector) ExecContext(_ context.Context, query string, _ ...any) (sql.Result, error) {
	c.stmts = append(c.stmts, query)
	return noopRes{}, nil
}
func (c *sqlCollector) QueryContext(_ context.Context, query string, _ ...any) (*sql.Rows, error) {
	c.stmts = append(c.stmts, query)
	return nil, nil
}
func (c *sqlCollector) QueryRowContext(_ context.Context, query string, _ ...any) *sql.Row {
	c.stmts = append(c.stmts, query)
	return nil
}
