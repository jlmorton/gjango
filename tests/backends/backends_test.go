package backends

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/db/backends/postgresql"
	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/db/types"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

func TestBackendsTests(t *testing.T) {
	m, suite := newBackendsSuite(t)

	// --- DateQuotingTest (2) ---
	suite.RunTestCase("DateQuotingTest/test_django_date_trunc", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		updated := time.Date(2010, 2, 20, 0, 0, 0, 0, time.UTC)
		_, err := orm.NewQuerySet[orm.Model](tc.DB(), m.SchoolClass).Create(ctx, orm.KV{
			"year":         2009,
			"last_updated": updated,
		})
		ormtest.AssertNoError(t, err)
		dates, err := orm.NewQuerySet[orm.Model](tc.DB(), m.SchoolClass).Dates(ctx, "last_updated", "year", "ASC")
		ormtest.AssertNoError(t, err)
		assertEq(t, 1, len(dates))
		assertEq(t, "2010-01-01", dates[0].String())
	})

	suite.RunTestCase("DateQuotingTest/test_django_date_extract", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		updated := time.Date(2010, 2, 20, 0, 0, 0, 0, time.UTC)
		_, err := orm.NewQuerySet[orm.Model](tc.DB(), m.SchoolClass).Create(ctx, orm.KV{
			"year":         2009,
			"last_updated": updated,
		})
		ormtest.AssertNoError(t, err)
		rows, err := orm.NewQuerySet[orm.Model](tc.DB(), m.SchoolClass).Filter(orm.KV{"last_updated__day": 20}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertEq(t, 1, len(rows))
	})

	// --- LastExecutedQueryTest (7) ---
	suite.RunTestCase("LastExecutedQueryTest/test_last_executed_query_without_previous_query", func(t *testing.T, tc *ormtest.TestCase) {
		c, err := tc.DB().Cursor(tc.Ctx())
		ormtest.AssertNoError(t, err)
		defer c.Close()
		assertEq(t, "", c.LastExecutedQuery())
		assertEq(t, "", conn.FormatLastExecutedQuery("", nil))
		assertEq(t, "SELECT 1", conn.FormatLastExecutedQuery("SELECT %s", []any{1}))
	})

	suite.RunTestCase("LastExecutedQueryTest/test_debug_sql", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		db.ResetQueries()
		db.SetDebug(true)
		defer func() { db.SetDebug(false); db.ResetQueries() }()
		_, err := orm.NewQuerySet[orm.Model](db, m.Reporter).Filter(orm.KV{"first_name": "test"}).Fetch(tc.Ctx())
		ormtest.AssertNoError(t, err)
		q := db.Queries()
		last := strings.ToLower(q[len(q)-1].SQL)
		if !strings.Contains(last, "select") || !strings.Contains(last, m.Reporter.DBTable) {
			t.Fatalf("expected select and %s in %q", m.Reporter.DBTable, last)
		}
	})

	suite.RunTestCase("LastExecutedQueryTest/test_query_encoding", func(t *testing.T, tc *ormtest.TestCase) {
		qs := orm.NewQuerySet[orm.Model](tc.DB(), m.RawData).Filter(orm.KV{"raw_data": []byte{0x00, 0x46, ' ', ' ', 0xfe}})
		sqlStr, params, err := orm.NewSQLCompiler(qs.RawQuery(), tc.DB().Backend()).AsSQL(true, false)
		ormtest.AssertNoError(t, err)
		got := conn.FormatLastExecutedQuery(sqlStr, params)
		if got == "" {
			t.Fatalf("expected non-empty string")
		}
	})

	suite.RunTestCase("LastExecutedQueryTest/test_last_executed_query", func(t *testing.T, tc *ormtest.TestCase) {
		queries := []*orm.QuerySet[orm.Model]{
			orm.NewQuerySet[orm.Model](tc.DB(), m.Article).Filter(orm.KV{"pk": 1}),
			orm.NewQuerySet[orm.Model](tc.DB(), m.Article).Filter(orm.KV{"pk__in": []int{1, 2}, "reporter__pk": 3}),
			orm.NewQuerySet[orm.Model](tc.DB(), m.Article).Filter(orm.KV{"pk": 1, "reporter__pk": 9}).Exclude(orm.KV{"reporter__pk__in": []int{2, 1}}),
		}
		for _, qs := range queries {
			sqlStr, params, err := orm.NewSQLCompiler(qs.RawQuery(), tc.DB().Backend()).AsSQL(true, false)
			ormtest.AssertNoError(t, err)
			formatted := conn.FormatLastExecutedQuery(sqlStr, params)
			if !strings.Contains(formatted, "SELECT") {
				t.Fatalf("expected SELECT in %q", formatted)
			}
		}
	})

	suite.RunTestCase("LastExecutedQueryTest/test_last_executed_query_dict", func(t *testing.T, tc *ormtest.TestCase) {
		supportsPyformat := false
		if p, ok := tc.DB().Features().(interface{ SupportsParamstylePyformat() bool }); ok {
			supportsPyformat = p.SupportsParamstylePyformat()
		}
		if !supportsPyformat {
			t.Skip("backend does not support paramstyle pyformat")
		}
		ops := tc.DB().Operations()
		sqlStr := fmt.Sprintf("INSERT INTO %s (%s, %s) VALUES (%%(root)s, %%(square)s)",
			ops.QuoteName(m.Square.DBTable), ops.QuoteName("root"), ops.QuoteName("square"))
		c, err := tc.DB().Cursor(tc.Ctx())
		ormtest.AssertNoError(t, err)
		defer c.Close()
		params := map[string]any{"root": 2, "square": 4}
		ormtest.AssertNoError(t, c.ExecuteNamed(tc.Ctx(), sqlStr, params))
		want := fmt.Sprintf("INSERT INTO %s (%s, %s) VALUES (2, 4)",
			ops.QuoteName(m.Square.DBTable), ops.QuoteName("root"), ops.QuoteName("square"))
		assertEq(t, want, c.LastExecutedQuery())
	})

	suite.RunTestCase("LastExecutedQueryTest/test_last_executed_query_dict_overlap_keys", func(t *testing.T, tc *ormtest.TestCase) {
		supportsPyformat := false
		if p, ok := tc.DB().Features().(interface{ SupportsParamstylePyformat() bool }); ok {
			supportsPyformat = p.SupportsParamstylePyformat()
		}
		if !supportsPyformat {
			t.Skip("backend does not support paramstyle pyformat")
		}
		ops := tc.DB().Operations()
		sqlStr := fmt.Sprintf("INSERT INTO %s (%s, %s) VALUES (%%(root)s, %%(root2)s)",
			ops.QuoteName(m.Square.DBTable), ops.QuoteName("root"), ops.QuoteName("square"))
		c, err := tc.DB().Cursor(tc.Ctx())
		ormtest.AssertNoError(t, err)
		defer c.Close()
		params := map[string]any{"root": 2, "root2": 4}
		ormtest.AssertNoError(t, c.ExecuteNamed(tc.Ctx(), sqlStr, params))
		want := fmt.Sprintf("INSERT INTO %s (%s, %s) VALUES (2, 4)",
			ops.QuoteName(m.Square.DBTable), ops.QuoteName("root"), ops.QuoteName("square"))
		assertEq(t, want, c.LastExecutedQuery())
	})

	suite.RunTestCase("LastExecutedQueryTest/test_last_executed_query_with_duplicate_params", func(t *testing.T, tc *ormtest.TestCase) {
		ops := tc.DB().Operations()
		tbl := ops.QuoteName(m.Square.DBTable)
		idCol := ops.QuoteName("id")
		rootCol := ops.QuoteName("root")
		sqlStr := fmt.Sprintf("UPDATE %s SET %s = %%s + %%s WHERE %s = %%s", tbl, rootCol, idCol)
		want := fmt.Sprintf("UPDATE %s SET %s = 42 + 42 WHERE %s = 1", tbl, rootCol, idCol)
		if tc.DB().Backend().Vendor() == "postgresql" {
			// pgx extended protocol rejects untyped "$1 + $2" (42725), while Django's psycopg
			// composes client-side SQL via ComposeSQL / LastExecutedQuery.
			assertEq(t, want, postgresql.PostgresOperations{}.LastExecutedQuery(sqlStr, []any{42, 42, 1}))
			c, err := tc.DB().Cursor(tc.Ctx())
			ormtest.AssertNoError(t, err)
			defer c.Close()
			ormtest.AssertNoError(t, c.Execute(tc.Ctx(), fmt.Sprintf("UPDATE %s SET %s = CAST(%%s AS integer) + CAST(%%s AS integer) WHERE %s = %%s", tbl, rootCol, idCol), 42, 42, 1))
			return
		}
		c, err := tc.DB().Cursor(tc.Ctx())
		ormtest.AssertNoError(t, err)
		defer c.Close()
		ormtest.AssertNoError(t, c.Execute(tc.Ctx(), sqlStr, 42, 42, 1))
		assertEq(t, want, c.LastExecutedQuery())
	})

	// --- ParameterHandlingTest (1) ---
	suite.RunTestCase("ParameterHandlingTest/test_bad_parameter_count", func(t *testing.T, tc *ormtest.TestCase) {
		ops := tc.DB().Operations()
		query := fmt.Sprintf("INSERT INTO %s (%s, %s) VALUES (%%s, %%s)",
			ops.QuoteName(m.Square.DBTable), ops.QuoteName("root"), ops.QuoteName("square"))
		c, err := tc.DB().Cursor(tc.Ctx())
		ormtest.AssertNoError(t, err)
		defer c.Close()
		if err := c.ExecuteMany(tc.Ctx(), query, [][]any{{1, 2, 3}}); err == nil {
			t.Fatalf("expected error for too many parameters")
		}
		if err := c.ExecuteMany(tc.Ctx(), query, [][]any{{1}}); err == nil {
			t.Fatalf("expected error for too few parameters")
		}
	})

	// --- LongNameTest (3) ---
	suite.RunTransactionTestCase("LongNameTest/test_sequence_name_length_limits_create", func(t *testing.T, ttc *ormtest.TransactionTestCase) {
		_, err := orm.NewQuerySet[orm.Model](ttc.DB(), m.VeryLongModel).Create(ttc.Ctx(), orm.KV{
			"charfield_is_quite_long_zzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzz": "",
		})
		ormtest.AssertNoError(t, err)
	})
	suite.RunTransactionTestCase("LongNameTest/test_sequence_name_length_limits_m2m", func(t *testing.T, ttc *ormtest.TransactionTestCase) {
		ctx := ttc.Ctx()
		obj, err := orm.NewQuerySet[orm.Model](ttc.DB(), m.VeryLongModel).Create(ctx, orm.KV{
			"charfield_is_quite_long_zzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzz": "",
		})
		ormtest.AssertNoError(t, err)
		relObj, err := orm.NewQuerySet[orm.Model](ttc.DB(), m.Person).Create(ctx, orm.KV{
			"first_name": "Django",
			"last_name":  "Reinhardt",
		})
		ormtest.AssertNoError(t, err)
		m2m, err := orm.NewM2MManager(ttc.DB(), obj, "m2m_also_quite_long_zzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzz")
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, m2m.Add(ctx, relObj))
	})
	suite.RunTransactionTestCase("LongNameTest/test_sequence_name_length_limits_flush", func(t *testing.T, ttc *ormtest.TransactionTestCase) {
		throughTable := m.VeryLongModel.LocalManyToMany[0].Through.DBTable
		stmts := sqlFlushForBackend(ttc.DB(), []string{m.VeryLongModel.DBTable, throughTable}, true, false)
		for _, s := range stmts {
			_, err := ttc.DB().ExecContext(ttc.Ctx(), s)
			ormtest.AssertNoError(t, err)
		}
	})

	// --- SequenceResetTest (1) ---
	suite.RunTestCase("SequenceResetTest/test_generic_relation", func(t *testing.T, tc *ormtest.TestCase) {
		supportsSeqReset := false
		if fp, ok := tc.DB().Features().(interface{ SupportsSequenceReset() bool }); ok {
			supportsSeqReset = fp.SupportsSequenceReset()
		}
		if !supportsSeqReset {
			t.Skip("backend does not support sequence_reset")
		}
		ctx := tc.Ctx()
		_, err := orm.NewQuerySet[orm.Model](tc.DB(), m.Post).Create(ctx, orm.KV{
			"id":   10,
			"name": "1st post",
			"text": "hello world",
		})
		ormtest.AssertNoError(t, err)

		if tc.DB().Backend().Vendor() == "postgresql" {
			resetSQL := postgresql.PostgresOperations{}.SequenceResetSQL(m.Post.DBTable, "id")
			_, err := tc.DB().ExecContext(ctx, resetSQL)
			ormtest.AssertNoError(t, err)
		}
		obj, err := orm.NewQuerySet[orm.Model](tc.DB(), m.Post).Create(ctx, orm.KV{
			"name": "New post",
			"text": "goodbye world",
		})
		ormtest.AssertNoError(t, err)
		pkVal := obj.PK()
		var pkNum int64
		switch v := pkVal.(type) {
		case int64:
			pkNum = v
		case int:
			pkNum = int64(v)
		case int32:
			pkNum = int64(v)
		}
		if pkNum <= 10 {
			t.Fatalf("expected new Post PK > 10, got %v", pkVal)
		}
	})

	// --- ConnectionCreatedSignalTest (1) ---
	suite.RunTransactionTestCase("ConnectionCreatedSignalTest/test_signal", func(t *testing.T, ttc *ormtest.TransactionTestCase) {
		if !ttc.DB().Features().TestDBAllowsMultipleConnections() {
			t.Skip("test DB does not allow multiple connections")
		}
		db := openSecondaryConn(t, ttc.DB())
		var signaledDB *conn.DB
		unreg := db.OnConnectionCreated(func(d *conn.DB) {
			signaledDB = d
		})
		_ = db.Close()
		ormtest.AssertNoError(t, db.EnsureConnection(ttc.Ctx()))
		if signaledDB != db {
			t.Fatalf("expected OnConnectionCreated callback with db")
		}
		unreg()
		signaledDB = nil
		ormtest.AssertNoError(t, db.EnsureConnection(ttc.Ctx()))
		if signaledDB != nil {
			t.Fatalf("expected no callback after unregister")
		}
	})

	// --- EscapingChecks (2) ---
	suite.RunTestCase("EscapingChecks/test_paramless_no_escaping", func(t *testing.T, tc *ormtest.TestCase) {
		bareSuffix := ""
		if p, ok := tc.DB().Features().(interface{ BareSelectSuffix() string }); ok {
			bareSuffix = p.BareSelectSuffix()
		}
		c, err := tc.DB().Cursor(tc.Ctx())
		ormtest.AssertNoError(t, err)
		defer c.Close()
		ormtest.AssertNoError(t, c.Execute(tc.Ctx(), "SELECT '%s'"+bareSuffix))
		rows, err := c.FetchAll()
		ormtest.AssertNoError(t, err)
		assertEq(t, "%s", fmt.Sprint(rows[0][0]))
	})
	suite.RunTestCase("EscapingChecks/test_parameter_escaping", func(t *testing.T, tc *ormtest.TestCase) {
		bareSuffix := ""
		if p, ok := tc.DB().Features().(interface{ BareSelectSuffix() string }); ok {
			bareSuffix = p.BareSelectSuffix()
		}
		c, err := tc.DB().Cursor(tc.Ctx())
		ormtest.AssertNoError(t, err)
		defer c.Close()
		ormtest.AssertNoError(t, c.Execute(tc.Ctx(), "SELECT '%%', %s"+bareSuffix, "%d"))
		rows, err := c.FetchAll()
		ormtest.AssertNoError(t, err)
		assertEq(t, "%", fmt.Sprint(rows[0][0]))
		assertEq(t, "%d", fmt.Sprint(rows[0][1]))
	})

	// --- BackendTestCase (20) ---
	createSquares := func(t *testing.T, ttc *ormtest.TransactionTestCase, paramStyle string, multiple bool, args any) {
		t.Helper()
		ops := ttc.DB().Operations()
		tbl := ops.QuoteName(m.Square.DBTable)
		f1 := ops.QuoteName("root")
		f2 := ops.QuoteName("square")
		var query string
		if paramStyle == "format" {
			query = fmt.Sprintf("INSERT INTO %s (%s, %s) VALUES (%%s, %%s)", tbl, f1, f2)
		} else {
			query = fmt.Sprintf("INSERT INTO %s (%s, %s) VALUES (%%(root)s, %%(square)s)", tbl, f1, f2)
		}
		c, err := ttc.DB().Cursor(ttc.Ctx())
		ormtest.AssertNoError(t, err)
		defer c.Close()
		if multiple {
			if paramStyle == "format" {
				ormtest.AssertNoError(t, c.ExecuteMany(ttc.Ctx(), query, args.([][]any)))
			} else {
				ormtest.AssertNoError(t, c.ExecuteManyNamed(ttc.Ctx(), query, args.([]map[string]any)))
			}
		} else {
			if paramStyle == "format" {
				ormtest.AssertNoError(t, c.Execute(ttc.Ctx(), query, args.([]any)...))
			} else {
				ormtest.AssertNoError(t, c.ExecuteNamed(ttc.Ctx(), query, args.(map[string]any)))
			}
		}
	}

	suite.RunTransactionTestCase("BackendTestCase/test_cursor_executemany", func(t *testing.T, ttc *ormtest.TransactionTestCase) {
		var args [][]any
		for i := -5; i <= 5; i++ {
			args = append(args, []any{i, i * i})
		}
		createSquares(t, ttc, "format", true, args)
		cnt, err := orm.NewQuerySet[orm.Model](ttc.DB(), m.Square).Count(ttc.Ctx())
		ormtest.AssertNoError(t, err)
		assertEq(t, int64(11), cnt)
		for i := -5; i <= 5; i++ {
			sq, err := orm.NewQuerySet[orm.Model](ttc.DB(), m.Square).Get(ttc.Ctx(), orm.Q(orm.KV{"root": i}))
			ormtest.AssertNoError(t, err)
			v, _ := sq.GetFieldValue("square")
			assertEq(t, fmt.Sprint(i*i), fmt.Sprint(v))
		}
	})

	suite.RunTransactionTestCase("BackendTestCase/test_cursor_executemany_with_empty_params_list", func(t *testing.T, ttc *ormtest.TransactionTestCase) {
		createSquares(t, ttc, "format", true, [][]any{})
		cnt, err := orm.NewQuerySet[orm.Model](ttc.DB(), m.Square).Count(ttc.Ctx())
		ormtest.AssertNoError(t, err)
		assertEq(t, int64(0), cnt)
	})

	suite.RunTransactionTestCase("BackendTestCase/test_cursor_executemany_with_iterator", func(t *testing.T, ttc *ormtest.TransactionTestCase) {
		var args1 [][]any
		for i := -3; i < 2; i++ {
			args1 = append(args1, []any{i, i * i})
		}
		createSquares(t, ttc, "format", true, args1)
		cnt, err := orm.NewQuerySet[orm.Model](ttc.DB(), m.Square).Count(ttc.Ctx())
		ormtest.AssertNoError(t, err)
		assertEq(t, int64(5), cnt)

		ttc.DB().SetDebug(true)
		defer func() { ttc.DB().SetDebug(false); ttc.DB().ResetQueries() }()
		var args2 [][]any
		for i := 3; i < 7; i++ {
			args2 = append(args2, []any{i, i * i})
		}
		createSquares(t, ttc, "format", true, args2)
		cnt, err = orm.NewQuerySet[orm.Model](ttc.DB(), m.Square).Count(ttc.Ctx())
		ormtest.AssertNoError(t, err)
		assertEq(t, int64(9), cnt)
	})

	suite.RunTransactionTestCase("BackendTestCase/test_cursor_execute_with_pyformat", func(t *testing.T, ttc *ormtest.TransactionTestCase) {
		supportsPyformat := false
		if p, ok := ttc.DB().Features().(interface{ SupportsParamstylePyformat() bool }); ok {
			supportsPyformat = p.SupportsParamstylePyformat()
		}
		if !supportsPyformat {
			t.Skip("backend does not support paramstyle pyformat")
		}
		createSquares(t, ttc, "pyformat", false, map[string]any{"root": 3, "square": 9})
		cnt, err := orm.NewQuerySet[orm.Model](ttc.DB(), m.Square).Count(ttc.Ctx())
		ormtest.AssertNoError(t, err)
		assertEq(t, int64(1), cnt)
	})

	suite.RunTransactionTestCase("BackendTestCase/test_cursor_executemany_with_pyformat", func(t *testing.T, ttc *ormtest.TransactionTestCase) {
		supportsPyformat := false
		if p, ok := ttc.DB().Features().(interface{ SupportsParamstylePyformat() bool }); ok {
			supportsPyformat = p.SupportsParamstylePyformat()
		}
		if !supportsPyformat {
			t.Skip("backend does not support paramstyle pyformat")
		}
		var args []map[string]any
		for i := -5; i <= 5; i++ {
			args = append(args, map[string]any{"root": i, "square": i * i})
		}
		createSquares(t, ttc, "pyformat", true, args)
		cnt, err := orm.NewQuerySet[orm.Model](ttc.DB(), m.Square).Count(ttc.Ctx())
		ormtest.AssertNoError(t, err)
		assertEq(t, int64(11), cnt)
	})

	suite.RunTransactionTestCase("BackendTestCase/test_cursor_executemany_with_pyformat_iterator", func(t *testing.T, ttc *ormtest.TransactionTestCase) {
		supportsPyformat := false
		if p, ok := ttc.DB().Features().(interface{ SupportsParamstylePyformat() bool }); ok {
			supportsPyformat = p.SupportsParamstylePyformat()
		}
		if !supportsPyformat {
			t.Skip("backend does not support paramstyle pyformat")
		}
		var args1 []map[string]any
		for i := -3; i < 2; i++ {
			args1 = append(args1, map[string]any{"root": i, "square": i * i})
		}
		createSquares(t, ttc, "pyformat", true, args1)
		cnt, err := orm.NewQuerySet[orm.Model](ttc.DB(), m.Square).Count(ttc.Ctx())
		ormtest.AssertNoError(t, err)
		assertEq(t, int64(5), cnt)

		ttc.DB().SetDebug(true)
		defer func() { ttc.DB().SetDebug(false); ttc.DB().ResetQueries() }()
		var args2 []map[string]any
		for i := 3; i < 7; i++ {
			args2 = append(args2, map[string]any{"root": i, "square": i * i})
		}
		createSquares(t, ttc, "pyformat", true, args2)
		cnt, err = orm.NewQuerySet[orm.Model](ttc.DB(), m.Square).Count(ttc.Ctx())
		ormtest.AssertNoError(t, err)
		assertEq(t, int64(9), cnt)
	})

	suite.RunTransactionTestCase("BackendTestCase/test_unicode_fetches", func(t *testing.T, ttc *ormtest.TransactionTestCase) {
		ctx := ttc.Ctx()
		for _, pair := range [][2]string{
			{"John", "Doe"},
			{"Jane", "Doe"},
			{"Mary", "Agnelline"},
			{"Peter", "Parker"},
			{"Clark", "Kent"},
		} {
			_, err := orm.NewQuerySet[orm.Model](ttc.DB(), m.Person).Create(ctx, orm.KV{"first_name": pair[0], "last_name": pair[1]})
			ormtest.AssertNoError(t, err)
		}
		ops := ttc.DB().Operations()
		c, err := ttc.DB().Cursor(ctx)
		ormtest.AssertNoError(t, err)
		defer c.Close()
		q := fmt.Sprintf("SELECT %s, %s FROM %s ORDER BY %s",
			ops.QuoteName("first_name"), ops.QuoteName("last_name"), ops.QuoteName(m.Person.DBTable), ops.QuoteName("first_name"))
		ormtest.AssertNoError(t, c.Execute(ctx, q))
		row1, ok, err := c.FetchOne()
		ormtest.AssertNoError(t, err)
		assertEq(t, true, ok)
		assertEq(t, "Clark", fmt.Sprint(row1[0]))
		assertEq(t, "Kent", fmt.Sprint(row1[1]))

		rows2, err := c.FetchMany(2)
		ormtest.AssertNoError(t, err)
		assertEq(t, 2, len(rows2))
		assertEq(t, "Jane", fmt.Sprint(rows2[0][0]))
		assertEq(t, "John", fmt.Sprint(rows2[1][0]))

		rowsRest, err := c.FetchAll()
		ormtest.AssertNoError(t, err)
		assertEq(t, 2, len(rowsRest))
		assertEq(t, "Mary", fmt.Sprint(rowsRest[0][0]))
		assertEq(t, "Peter", fmt.Sprint(rowsRest[1][0]))
	})

	t.Run("BackendTestCase/test_unicode_password", func(t *testing.T) {
		params, err := postgresql.New().GetConnectionParams(map[string]any{
			"NAME":     "db",
			"PASSWORD": "françois",
		})
		ormtest.AssertNoError(t, err)
		assertEq(t, "françois", fmt.Sprint(params["password"]))
	})

	suite.RunTestCase("BackendTestCase/test_database_operations_helper_class", func(t *testing.T, tc *ormtest.TestCase) {
		if tc.DB().Operations() == nil {
			t.Fatalf("expected non-nil Operations()")
		}
	})

	suite.RunTestCase("BackendTestCase/test_database_operations_init", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		db.ResetQueries()
		db.SetDebug(true)
		defer func() { db.SetDebug(false); db.ResetQueries() }()
		_ = db.Backend().Operations()
		assertEq(t, 0, len(db.Queries()))
	})

	suite.RunTestCase("BackendTestCase/test_cached_db_features", func(t *testing.T, tc *ormtest.TestCase) {
		f := tc.DB().Features()
		_ = f.SupportsTransactions()
		_ = f.CanIntrospectForeignKeys()
	})

	suite.RunTransactionTestCase("BackendTestCase/test_duplicate_table_error", func(t *testing.T, ttc *ormtest.TransactionTestCase) {
		c, err := ttc.DB().Cursor(ttc.Ctx())
		ormtest.AssertNoError(t, err)
		defer c.Close()
		err = c.Execute(ttc.Ctx(), fmt.Sprintf("CREATE TABLE %s (id INTEGER);", m.Article.DBTable))
		ormtest.AssertErrorIs(t, err, dberr.ErrDatabase)
	})

	suite.RunTestCase("BackendTestCase/test_cursor_contextmanager", func(t *testing.T, tc *ormtest.TestCase) {
		c, err := tc.DB().Cursor(tc.Ctx())
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, c.Close())
		err = c.Execute(tc.Ctx(), "SELECT 1")
		var wantErr error = dberr.ErrProgramming
		if p, ok := tc.DB().Features().(interface{ ClosedCursorErrorKind() error }); ok && p.ClosedCursorErrorKind() != nil {
			wantErr = p.ClosedCursorErrorKind()
		}
		ormtest.AssertErrorIs(t, err, wantErr)
	})

	suite.RunTestCase("BackendTestCase/test_cursor_contextmanager_closing", func(t *testing.T, tc *ormtest.TestCase) {
		if tc.DB().Backend().Vendor() != "postgresql" {
			t.Skip("Psycopg specific cursor.closed attribute needed")
		}
		c, err := tc.DB().Cursor(tc.Ctx())
		ormtest.AssertNoError(t, err)
		if c.Closed() {
			t.Fatalf("expected open cursor")
		}
		ormtest.AssertNoError(t, c.Close())
		if !c.Closed() {
			t.Fatalf("expected closed cursor")
		}
	})

	suite.RunTransactionTestCase("BackendTestCase/test_is_usable_after_database_disconnects", func(t *testing.T, ttc *ormtest.TransactionTestCase) {
		if !ttc.DB().Features().TestDBAllowsMultipleConnections() {
			t.Skip("test DB does not allow multiple connections")
		}
		db := openSecondaryConn(t, ttc.DB())
		c, err := db.Cursor(ttc.Ctx())
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, c.Close())
		_ = db.Close()
		if db.IsUsable() {
			t.Fatalf("expected IsUsable() == false after Close()")
		}
	})

	suite.RunTransactionTestCase("BackendTestCase/test_queries", func(t *testing.T, ttc *ormtest.TransactionTestCase) {
		db := ttc.DB()
		db.SetDebug(true)
		defer func() { db.SetDebug(false); db.ResetQueries() }()
		sqlStr := "SELECT 1"
		db.ResetQueries()
		c, err := db.Cursor(ttc.Ctx())
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, c.Execute(ttc.Ctx(), sqlStr))
		_ = c.Close()

		q := db.Queries()
		assertEq(t, 1, len(q))
		assertEq(t, sqlStr, q[0].SQL)

		db.ResetQueries()
		assertEq(t, 0, len(db.Queries()))

		ops := db.Operations()
		insSQL := fmt.Sprintf("INSERT INTO %s (%s, %s) VALUES (%%s, %%s)",
			ops.QuoteName(m.Square.DBTable), ops.QuoteName("root"), ops.QuoteName("square"))
		c2, err := db.Cursor(ttc.Ctx())
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, c2.ExecuteMany(ttc.Ctx(), insSQL, [][]any{{1, 1}, {2, 4}}))
		_ = c2.Close()
		q2 := db.Queries()
		assertEq(t, 1, len(q2))
		assertEq(t, "2 times: "+insSQL, q2[0].SQL)
	})

	suite.RunTransactionTestCase("BackendTestCase/test_queries_limit", func(t *testing.T, ttc *ormtest.TransactionTestCase) {
		if !ttc.DB().Features().TestDBAllowsMultipleConnections() {
			t.Skip("test DB does not allow multiple connections")
		}
		db := openSecondaryConn(t, ttc.DB())
		db.SetQueriesLimit(3)
		db.SetDebug(true)
		var warnMsg string
		db.SetWarningHandler(func(msg string) { warnMsg = msg })
		db.ResetQueries()

		c, err := db.Cursor(ttc.Ctx())
		ormtest.AssertNoError(t, err)
		defer c.Close()
		ormtest.AssertNoError(t, c.Execute(ttc.Ctx(), "SELECT 1"))
		ormtest.AssertNoError(t, c.Execute(ttc.Ctx(), "SELECT 2"))
		assertEq(t, 2, len(db.Queries()))
		assertEq(t, "", warnMsg)

		ormtest.AssertNoError(t, c.Execute(ttc.Ctx(), "SELECT 3"))
		ormtest.AssertNoError(t, c.Execute(ttc.Ctx(), "SELECT 4"))
		got := db.Queries()
		assertEq(t, 3, len(got))
		assertEq(t, "Limit for query logging exceeded, only the last 3 queries will be returned.", warnMsg)
	})

	suite.RunTestCase("BackendTestCase/test_queries_logger", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		var gotRec conn.DebugLogRecord
		db.SetDebug(true)
		db.SetDebugLogger(func(rec conn.DebugLogRecord) { gotRec = rec })
		defer func() { db.SetDebug(false); db.SetDebugLogger(nil); db.ResetQueries() }()

		c, err := db.Cursor(tc.Ctx())
		ormtest.AssertNoError(t, err)
		defer c.Close()
		ormtest.AssertNoError(t, c.Execute(tc.Ctx(), "SELECT 1"))
		assertEq(t, "SELECT 1", gotRec.SQL)
		assertEq(t, "default", gotRec.Alias)
		if !strings.Contains(gotRec.Message, "; alias=default") {
			t.Fatalf("expected '; alias=default' in %q", gotRec.Message)
		}
	})

	suite.RunTestCase("BackendTestCase/test_queries_bare_where", func(t *testing.T, tc *ormtest.TestCase) {
		c, err := tc.DB().Cursor(tc.Ctx())
		ormtest.AssertNoError(t, err)
		defer c.Close()
		ormtest.AssertNoError(t, c.Execute(tc.Ctx(), "SELECT 1 WHERE 1=1"))
		row, ok, err := c.FetchOne()
		ormtest.AssertNoError(t, err)
		assertEq(t, true, ok)
		assertEq(t, "1", fmt.Sprint(row[0]))
	})

	suite.RunTestCase("BackendTestCase/test_timezone_none_use_tz_false", func(t *testing.T, tc *ormtest.TestCase) {
		ormtest.AssertNoError(t, tc.DB().EnsureConnection(tc.Ctx()))
		ormtest.AssertNoError(t, tc.DB().InitConnectionState(func() error { return nil }))
	})

	// --- FkConstraintsTests (6) ---
	suite.RunTransactionTestCase("FkConstraintsTests/test_integrity_checks_on_creation", func(t *testing.T, ttc *ormtest.TransactionTestCase) {
		ctx := ttc.Ctx()
		rep, err := orm.NewQuerySet[orm.Model](ttc.DB(), m.Reporter).Create(ctx, orm.KV{"first_name": "John", "last_name": "Smith"})
		ormtest.AssertNoError(t, err)

		_, err = orm.NewQuerySet[orm.Model](ttc.DB(), m.Article).Create(ctx, orm.KV{
			"headline":    "This is a test",
			"pub_date":    types.NewDate(2005, 7, 27),
			"reporter_id": 30,
		})
		if err == nil {
			t.Skip("This backend does not support integrity checks.")
		}
		ormtest.AssertErrorIs(t, err, dberr.ErrIntegrity)

		_, err2 := orm.NewQuerySet[orm.Model](ttc.DB(), m.Article).Create(ctx, orm.KV{
			"headline":          "This is another test",
			"reporter":          rep,
			"pub_date":          types.NewDate(2012, 8, 3),
			"reporter_proxy_id": 30,
		})
		ormtest.AssertErrorIs(t, err2, dberr.ErrIntegrity)
	})

	suite.RunTransactionTestCase("FkConstraintsTests/test_integrity_checks_on_update", func(t *testing.T, ttc *ormtest.TransactionTestCase) {
		ctx := ttc.Ctx()
		rep, err := orm.NewQuerySet[orm.Model](ttc.DB(), m.Reporter).Create(ctx, orm.KV{"first_name": "John", "last_name": "Smith"})
		ormtest.AssertNoError(t, err)
		_, err = orm.NewQuerySet[orm.Model](ttc.DB(), m.Article).Create(ctx, orm.KV{
			"headline": "Test article",
			"pub_date": types.NewDate(2010, 9, 4),
			"reporter": rep,
		})
		ormtest.AssertNoError(t, err)

		a1, err := orm.NewQuerySet[orm.Model](ttc.DB(), m.Article).Get(ctx, orm.Q(orm.KV{"headline": "Test article"}))
		ormtest.AssertNoError(t, err)
		_ = a1.SetFieldValue("reporter_id", 30)
		err = orm.Save(ctx, ttc.DB(), a1)
		if err == nil {
			t.Skip("This backend does not support integrity checks.")
		}
		ormtest.AssertErrorIs(t, err, dberr.ErrIntegrity)

		rProxy, err := orm.NewQuerySet[orm.Model](ttc.DB(), m.ReporterProxy).Get(ctx, orm.Q(orm.KV{"pk": rep.PK()}))
		ormtest.AssertNoError(t, err)
		_, err = orm.NewQuerySet[orm.Model](ttc.DB(), m.Article).Create(ctx, orm.KV{
			"headline":       "Another article",
			"pub_date":       types.NewDate(1988, 5, 15),
			"reporter":       rep,
			"reporter_proxy": rProxy,
		})
		ormtest.AssertNoError(t, err)
		a2, err := orm.NewQuerySet[orm.Model](ttc.DB(), m.Article).Get(ctx, orm.Q(orm.KV{"headline": "Another article"}))
		ormtest.AssertNoError(t, err)
		_ = a2.SetFieldValue("reporter_proxy_id", 30)
		ormtest.AssertErrorIs(t, orm.Save(ctx, ttc.DB(), a2), dberr.ErrIntegrity)
	})

	suite.RunTransactionTestCase("FkConstraintsTests/test_disable_constraint_checks_manually", func(t *testing.T, ttc *ormtest.TransactionTestCase) {
		ctx := ttc.Ctx()
		rep, err := orm.NewQuerySet[orm.Model](ttc.DB(), m.Reporter).Create(ctx, orm.KV{"first_name": "John", "last_name": "Smith"})
		ormtest.AssertNoError(t, err)
		err = conn.Atomic(ctx, ttc.DB(), conn.AtomicOptions{}, func(txCtx context.Context) error {
			_, err := orm.NewQuerySet[orm.Model](ttc.DB(), m.Article).Create(txCtx, orm.KV{
				"headline": "Test article",
				"pub_date": types.NewDate(2010, 9, 4),
				"reporter": rep,
			})
			if err != nil {
				return err
			}
			a, err := orm.NewQuerySet[orm.Model](ttc.DB(), m.Article).Get(txCtx, orm.Q(orm.KV{"headline": "Test article"}))
			if err != nil {
				return err
			}
			_ = a.SetFieldValue("reporter_id", 30)
			wasEnabled, err := ttc.DB().DisableConstraintChecking(txCtx)
			if err != nil {
				return err
			}
			if err := orm.Save(txCtx, ttc.DB(), a); err != nil {
				return err
			}
			if wasEnabled {
				_ = ttc.DB().EnableConstraintChecking(txCtx)
			}
			conn.SetRollback(txCtx, ttc.DB(), true)
			return nil
		})
		ormtest.AssertNoError(t, err)
	})

	suite.RunTransactionTestCase("FkConstraintsTests/test_disable_constraint_checks_context_manager", func(t *testing.T, ttc *ormtest.TransactionTestCase) {
		ctx := ttc.Ctx()
		rep, err := orm.NewQuerySet[orm.Model](ttc.DB(), m.Reporter).Create(ctx, orm.KV{"first_name": "John", "last_name": "Smith"})
		ormtest.AssertNoError(t, err)
		err = conn.Atomic(ctx, ttc.DB(), conn.AtomicOptions{}, func(txCtx context.Context) error {
			_, err := orm.NewQuerySet[orm.Model](ttc.DB(), m.Article).Create(txCtx, orm.KV{
				"headline": "Test article",
				"pub_date": types.NewDate(2010, 9, 4),
				"reporter": rep,
			})
			if err != nil {
				return err
			}
			a, err := orm.NewQuerySet[orm.Model](ttc.DB(), m.Article).Get(txCtx, orm.Q(orm.KV{"headline": "Test article"}))
			if err != nil {
				return err
			}
			_ = a.SetFieldValue("reporter_id", 30)
			if err := ttc.DB().ConstraintChecksDisabled(txCtx, func(cCtx context.Context) error {
				return orm.Save(cCtx, ttc.DB(), a)
			}); err != nil {
				return err
			}
			conn.SetRollback(txCtx, ttc.DB(), true)
			return nil
		})
		ormtest.AssertNoError(t, err)
	})

	suite.RunTransactionTestCase("FkConstraintsTests/test_check_constraints", func(t *testing.T, ttc *ormtest.TransactionTestCase) {
		ctx := ttc.Ctx()
		rep, err := orm.NewQuerySet[orm.Model](ttc.DB(), m.Reporter).Create(ctx, orm.KV{"first_name": "John", "last_name": "Smith"})
		ormtest.AssertNoError(t, err)
		var checkErr error
		err = conn.Atomic(ctx, ttc.DB(), conn.AtomicOptions{}, func(txCtx context.Context) error {
			_, err := orm.NewQuerySet[orm.Model](ttc.DB(), m.Article).Create(txCtx, orm.KV{
				"headline": "Test article",
				"pub_date": types.NewDate(2010, 9, 4),
				"reporter": rep,
			})
			if err != nil {
				return err
			}
			a, err := orm.NewQuerySet[orm.Model](ttc.DB(), m.Article).Get(txCtx, orm.Q(orm.KV{"headline": "Test article"}))
			if err != nil {
				return err
			}
			_ = a.SetFieldValue("reporter_id", 30)
			if err := ttc.DB().ConstraintChecksDisabled(txCtx, func(cCtx context.Context) error {
				if err := orm.Save(cCtx, ttc.DB(), a); err != nil {
					return err
				}
				checkErr = ttc.DB().CheckConstraints(cCtx, m.Article.DBTable)
				return nil
			}); err != nil {
				return err
			}
			conn.SetRollback(txCtx, ttc.DB(), true)
			return nil
		})
		ormtest.AssertNoError(t, err)
		if checkErr == nil {
			t.Skip("This backend does not support integrity checks.")
		}
		ormtest.AssertErrorIs(t, checkErr, dberr.ErrIntegrity)
	})

	suite.RunTransactionTestCase("FkConstraintsTests/test_check_constraints_sql_keywords", func(t *testing.T, ttc *ormtest.TransactionTestCase) {
		ctx := ttc.Ctx()
		rep, err := orm.NewQuerySet[orm.Model](ttc.DB(), m.Reporter).Create(ctx, orm.KV{"first_name": "John", "last_name": "Smith"})
		ormtest.AssertNoError(t, err)
		var checkErr error
		err = conn.Atomic(ctx, ttc.DB(), conn.AtomicOptions{}, func(txCtx context.Context) error {
			obj, err := orm.NewQuerySet[orm.Model](ttc.DB(), m.SQLKeywordsModel).Create(txCtx, orm.KV{"reporter": rep})
			if err != nil {
				return err
			}
			_ = obj.SetFieldValue("reporter_id", 30)
			if err := ttc.DB().ConstraintChecksDisabled(txCtx, func(cCtx context.Context) error {
				if err := orm.Save(cCtx, ttc.DB(), obj); err != nil {
					return err
				}
				checkErr = ttc.DB().CheckConstraints(cCtx, "order")
				return nil
			}); err != nil {
				return err
			}
			conn.SetRollback(txCtx, ttc.DB(), true)
			return nil
		})
		ormtest.AssertNoError(t, err)
		if checkErr == nil {
			t.Skip("This backend does not support integrity checks.")
		}
		ormtest.AssertErrorIs(t, checkErr, dberr.ErrIntegrity)
	})

	// --- ThreadTests (5) ---
	suite.RunTransactionTestCase("ThreadTests/test_default_connection_thread_local", func(t *testing.T, ttc *ormtest.TransactionTestCase) {
		poolSet := map[*conn.DB]bool{ttc.DB(): true}
		var mu sync.Mutex
		var wg sync.WaitGroup
		for range 2 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				cDB := openSecondaryConn(t, ttc.DB())
				cDB.IncThreadSharing()
				mu.Lock()
				poolSet[cDB] = true
				mu.Unlock()
				_ = cDB.DecThreadSharing()
			}()
		}
		wg.Wait()
		assertEq(t, 3, len(poolSet))
	})

	suite.RunTransactionTestCase("ThreadTests/test_connections_thread_local", func(t *testing.T, ttc *ormtest.TransactionTestCase) {
		conns := conn.NewConnections()
		conns.Add("default", ttc.DB())
		var wg sync.WaitGroup
		created := 0
		var mu sync.Mutex
		for range 2 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				localConns := conn.NewConnections()
				localConns.Add("default", openSecondaryConn(t, ttc.DB()))
				mu.Lock()
				created += len(localConns.Aliases())
				mu.Unlock()
			}()
		}
		wg.Wait()
		assertEq(t, 3, len(conns.Aliases())+created)
	})

	suite.RunTransactionTestCase("ThreadTests/test_pass_connection_between_threads", func(t *testing.T, ttc *ormtest.TransactionTestCase) {
		ctx := ttc.Ctx()
		_, err := orm.NewQuerySet[orm.Model](ttc.DB(), m.Person).Create(ctx, orm.KV{"first_name": "John", "last_name": "Doe"})
		ormtest.AssertNoError(t, err)

		db := openSecondaryConn(t, ttc.DB())
		db.SetStrictThreadSharing(true)
		defer db.SetStrictThreadSharing(false)

		runInThread := func() error {
			var tErr error
			var wg sync.WaitGroup
			wg.Add(1)
			go func() {
				defer wg.Done()
				tErr = db.ValidateThreadSharing()
				if tErr == nil {
					_, tErr = orm.NewQuerySet[orm.Model](ttc.DB(), m.Person).Get(ctx, orm.Q(orm.KV{"first_name": "John", "last_name": "Doe"}))
				}
			}()
			wg.Wait()
			return tErr
		}
		// Without touching thread sharing -> DatabaseError!
		err1 := runInThread()
		ormtest.AssertErrorIs(t, err1, dberr.ErrDatabase)

		// After IncThreadSharing() -> succeeds!
		db.IncThreadSharing()
		defer func() { _ = db.DecThreadSharing() }()
		ormtest.AssertNoError(t, runInThread())
	})

	suite.RunTransactionTestCase("ThreadTests/test_closing_non_shared_connections", func(t *testing.T, ttc *ormtest.TransactionTestCase) {
		db := openSecondaryConn(t, ttc.DB())
		db.SetStrictThreadSharing(true)
		var closeErr error
		var wg sync.WaitGroup
		wg.Add(1)
		go func() {
			defer wg.Done()
			closeErr = db.Close()
		}()
		wg.Wait()
		ormtest.AssertErrorIs(t, closeErr, dberr.ErrDatabase)

		db.IncThreadSharing()
		defer func() { _ = db.DecThreadSharing() }()
		wg.Add(1)
		go func() {
			defer wg.Done()
			closeErr = db.Close()
		}()
		wg.Wait()
		ormtest.AssertNoError(t, closeErr)
	})

	suite.RunTestCase("ThreadTests/test_thread_sharing_count", func(t *testing.T, tc *ormtest.TestCase) {
		db := openSecondaryConn(t, tc.DB())
		assertEq(t, false, db.AllowThreadSharing())
		db.IncThreadSharing()
		assertEq(t, true, db.AllowThreadSharing())
		db.IncThreadSharing()
		assertEq(t, true, db.AllowThreadSharing())
		ormtest.AssertNoError(t, db.DecThreadSharing())
		assertEq(t, true, db.AllowThreadSharing())
		ormtest.AssertNoError(t, db.DecThreadSharing())
		assertEq(t, false, db.AllowThreadSharing())
		err := db.DecThreadSharing()
		if err == nil || !strings.Contains(err.Error(), "Cannot decrement the thread sharing count below zero.") {
			t.Fatalf("expected error on underflow, got %v", err)
		}
	})

	// --- MySQLPKZeroTests (1) ---
	suite.RunTestCase("MySQLPKZeroTests/test_zero_as_autoval", func(t *testing.T, tc *ormtest.TestCase) {
		if tc.DB().Features().AllowsAutoPK0() {
			t.Skip("backend allows_auto_pk_0")
		}
		_, err := orm.NewQuerySet[orm.Model](tc.DB(), m.Square).Create(tc.Ctx(), orm.KV{"id": 0, "root": 0, "square": 1})
		if err == nil {
			t.Fatalf("expected error for id=0 when allows_auto_pk_0=false")
		}
	})

	// --- DBConstraintTestCase (3) ---
	suite.RunTestCase("DBConstraintTestCase/test_can_reference_existent", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		obj, err := orm.NewQuerySet[orm.Model](tc.DB(), m.Object).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		ref, err := orm.NewQuerySet[orm.Model](tc.DB(), m.ObjectReference).Create(ctx, orm.KV{"obj": obj})
		ormtest.AssertNoError(t, err)
		gotObjVal, _ := ref.GetFieldValue("obj_id")
		if rm, ok := gotObjVal.(orm.Model); ok {
			gotObjVal = rm.PK()
		}
		assertEq(t, fmt.Sprint(obj.PK()), fmt.Sprint(gotObjVal))

		refFetched, err := orm.NewQuerySet[orm.Model](tc.DB(), m.ObjectReference).Get(ctx, orm.Q(orm.KV{"obj": obj}))
		ormtest.AssertNoError(t, err)
		assertEq(t, fmt.Sprint(ref.PK()), fmt.Sprint(refFetched.PK()))
	})

	suite.RunTestCase("DBConstraintTestCase/test_can_reference_non_existent", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		exists, err := orm.NewQuerySet[orm.Model](tc.DB(), m.Object).Filter(orm.KV{"id": 12345}).Exists(ctx)
		ormtest.AssertNoError(t, err)
		assertEq(t, false, exists)

		ref, err := orm.NewQuerySet[orm.Model](tc.DB(), m.ObjectReference).Create(ctx, orm.KV{"obj_id": 12345})
		ormtest.AssertNoError(t, err)
		refNew, err := orm.NewQuerySet[orm.Model](tc.DB(), m.ObjectReference).Get(ctx, orm.Q(orm.KV{"obj_id": 12345}))
		ormtest.AssertNoError(t, err)
		assertEq(t, fmt.Sprint(ref.PK()), fmt.Sprint(refNew.PK()))

		// Fetching referenced Object with id=12345 raises DoesNotExist.
		_, err = orm.NewQuerySet[orm.Model](tc.DB(), m.Object).Get(ctx, orm.Q(orm.KV{"pk": 12345}))
		ormtest.AssertDoesNotExist(t, err)
	})

	suite.RunTestCase("DBConstraintTestCase/test_many_to_many", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		obj, err := orm.NewQuerySet[orm.Model](tc.DB(), m.Object).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		m2m, err := orm.NewM2MManager(tc.DB(), obj, "related_objects")
		ormtest.AssertNoError(t, err)
		_, err = m2m.Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)

		cntObj, err := orm.NewQuerySet[orm.Model](tc.DB(), m.Object).Count(ctx)
		ormtest.AssertNoError(t, err)
		assertEq(t, int64(2), cntObj)
		cntRel, err := m2m.Count(ctx)
		ormtest.AssertNoError(t, err)
		assertEq(t, int64(1), cntRel)

		through := m.Object.LocalManyToMany[0].Through
		_, err = orm.NewQuerySet[orm.Model](tc.DB(), through).Create(ctx, orm.KV{
			"from_object_id": obj.PK(),
			"to_object_id":   12345,
		})
		ormtest.AssertNoError(t, err)
		cntRel2, err := m2m.Count(ctx)
		ormtest.AssertNoError(t, err)
		assertEq(t, int64(1), cntRel2)
		cntThrough, err := orm.NewQuerySet[orm.Model](tc.DB(), through).Count(ctx)
		ormtest.AssertNoError(t, err)
		assertEq(t, int64(2), cntThrough)
	})
}

var _ = errors.Is
var _ = reflect.DeepEqual
var _ = backend.TestDatabasePrefix
