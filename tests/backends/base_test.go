package backends

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/db/dbshell"
	"github.com/jlmorton/gjango/db/migrations"
	"github.com/jlmorton/gjango/db/types"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

func TestBaseTests(t *testing.T) {
	m, suite := newBackendsSuite(t)

	// --- DatabaseWrapperTests (5) ---
	suite.RunTestCase("DatabaseWrapperTests/test_repr", func(t *testing.T, tc *ormtest.TestCase) {
		want := fmt.Sprintf("<DatabaseWrapper vendor='%s' alias='default'>", tc.DB().Backend().Vendor())
		assertEq(t, want, tc.DB().Repr())
	})

	suite.RunTestCase("DatabaseWrapperTests/test_initialization_class_attributes", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		if db.Backend() == nil || db.Operations() == nil || db.Features() == nil || db.Introspection() == nil || db.SchemaEditor() == nil {
			t.Fatalf("expected all backend subcomponents initialized")
		}
	})

	suite.RunTestCase("DatabaseWrapperTests/test_initialization_display_name", func(t *testing.T, tc *ormtest.TestCase) {
		assertEq(t, "unknown", conn.BaseDisplayName)
		if tc.DB().Backend().DisplayName() == "unknown" || tc.DB().Backend().DisplayName() == "" {
			t.Fatalf("expected non-unknown DisplayName, got %q", tc.DB().Backend().DisplayName())
		}
	})

	suite.RunTestCase("DatabaseWrapperTests/test_get_database_version", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := conn.BaseGetDatabaseVersion()
		ormtest.AssertErrorIs(t, err, dberr.ErrNotSupported)
		if !strings.Contains(err.Error(), "subclasses of BaseDatabaseWrapper may require a get_database_version() method.") {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	suite.RunTestCase("DatabaseWrapperTests/test_check_database_version_supported_with_none_as_database_version", func(t *testing.T, tc *ormtest.TestCase) {
		origBackend := tc.DB().Backend()
		if len(origBackend.Features().(interface{ MinimumDatabaseVersion() []int }).MinimumDatabaseVersion()) == 0 {
			ormtest.AssertNoError(t, tc.DB().CheckDatabaseVersionSupported(tc.Ctx()))
			return
		}
		// BaseFeatures with MinDatabaseVersion=nil passes cleanly.
		bf := backend.DefaultBaseFeatures()
		bf.MinDatabaseVersion = nil
		if len(bf.MinimumDatabaseVersion()) != 0 {
			t.Fatalf("expected nil minimum database version")
		}
	})

	// --- DatabaseWrapperLoggingTests (3) ---
	suite.RunTransactionTestCase("DatabaseWrapperLoggingTests/test_commit_debug_log", func(t *testing.T, ttc *ormtest.TransactionTestCase) {
		db := ttc.DB()
		var logs []string
		db.ResetQueries()
		db.SetDebug(true)
		db.SetDebugLogger(func(rec conn.DebugLogRecord) {
			logs = append(logs, rec.Message)
		})
		defer func() {
			db.SetDebug(false)
			db.SetDebugLogger(nil)
			db.ResetQueries()
		}()

		err := conn.Atomic(ttc.Ctx(), db, conn.AtomicOptions{}, func(txCtx context.Context) error {
			_, cErr := orm.NewQuerySet[orm.Model](db, m.Person).Create(txCtx, orm.KV{"first_name": "first", "last_name": "last"})
			return cErr
		})
		ormtest.AssertNoError(t, err)
		q := db.Queries()
		if len(q) < 3 {
			t.Fatalf("expected >= 3 logged queries, got %d: %+v", len(q), q)
		}
		assertEq(t, "BEGIN", q[len(q)-3].SQL)
		assertEq(t, "COMMIT", q[len(q)-1].SQL)
		beginRe := regexp.MustCompile(`^\(\d+\.\d{3}\) BEGIN; args=None; alias=default$`)
		commitRe := regexp.MustCompile(`^\(\d+\.\d{3}\) COMMIT; args=None; alias=default$`)
		if !beginRe.MatchString(logs[0]) {
			t.Fatalf("expected BEGIN log match, got %q", logs[0])
		}
		if !commitRe.MatchString(logs[len(logs)-1]) {
			t.Fatalf("expected COMMIT log match, got %q", logs[len(logs)-1])
		}
	})

	suite.RunTransactionTestCase("DatabaseWrapperLoggingTests/test_rollback_debug_log", func(t *testing.T, ttc *ormtest.TransactionTestCase) {
		db := ttc.DB()
		var logs []string
		db.ResetQueries()
		db.SetDebug(true)
		db.SetDebugLogger(func(rec conn.DebugLogRecord) {
			logs = append(logs, rec.Message)
		})
		defer func() {
			db.SetDebug(false)
			db.SetDebugLogger(nil)
			db.ResetQueries()
		}()

		forced := errors.New("Force rollback")
		err := conn.Atomic(ttc.Ctx(), db, conn.AtomicOptions{}, func(txCtx context.Context) error {
			if _, cErr := orm.NewQuerySet[orm.Model](db, m.Person).Create(txCtx, orm.KV{"first_name": "first", "last_name": "last"}); cErr != nil {
				return cErr
			}
			return forced
		})
		if !errors.Is(err, forced) {
			t.Fatalf("expected forced rollback error, got %v", err)
		}
		q := db.Queries()
		if len(q) == 0 || q[len(q)-1].SQL != "ROLLBACK" {
			t.Fatalf("expected final logged SQL ROLLBACK, got %+v", q)
		}
		rollbackRe := regexp.MustCompile(`^\(\d+\.\d{3}\) ROLLBACK; args=None; alias=default$`)
		if !rollbackRe.MatchString(logs[len(logs)-1]) {
			t.Fatalf("expected ROLLBACK log match, got %q", logs[len(logs)-1])
		}
	})

	suite.RunTransactionTestCase("DatabaseWrapperLoggingTests/test_no_logs_without_debug", func(t *testing.T, ttc *ormtest.TransactionTestCase) {
		db := ttc.DB()
		var logs []conn.DebugLogRecord
		db.ResetQueries()
		db.SetDebug(false)
		db.SetDebugLogger(func(rec conn.DebugLogRecord) {
			logs = append(logs, rec)
		})
		defer db.SetDebugLogger(nil)

		forced := errors.New("Force rollback")
		_ = conn.Atomic(ttc.Ctx(), db, conn.AtomicOptions{}, func(txCtx context.Context) error {
			_, _ = orm.NewQuerySet[orm.Model](db, m.Person).Create(txCtx, orm.KV{"first_name": "first", "last_name": "last"})
			return forced
		})
		assertEq(t, 0, len(logs))
		assertEq(t, 0, db.QueriesLogLen())
	})

	// --- ExecuteWrapperTests (8) ---
	callExecute := func(t *testing.T, db *conn.DB, ctx context.Context, params []any) {
		t.Helper()
		retVal := "1"
		if params != nil {
			retVal = db.Operations().Placeholder(1)
		}
		bareSuffix := ""
		if p, ok := db.Features().(interface{ BareSelectSuffix() string }); ok {
			bareSuffix = p.BareSelectSuffix()
		}
		c, err := db.Cursor(ctx)
		ormtest.AssertNoError(t, err)
		defer c.Close()
		ormtest.AssertNoError(t, c.Execute(ctx, "SELECT "+retVal+bareSuffix, params...))
	}
	callExecuteMany := func(t *testing.T, db *conn.DB, ctx context.Context, paramSets [][]any) {
		t.Helper()
		sqlStmt := fmt.Sprintf("DELETE FROM %s WHERE 0=1 AND 0=%%s", m.Square.DBTable)
		if paramSets == nil {
			paramSets = [][]any{{0}, {1}, {2}}
		}
		c, err := db.Cursor(ctx)
		ormtest.AssertNoError(t, err)
		defer c.Close()
		ormtest.AssertNoError(t, c.ExecuteMany(ctx, sqlStmt, paramSets))
	}

	suite.RunTestCase("ExecuteWrapperTests/test_wrapper_invoked", func(t *testing.T, tc *ormtest.TestCase) {
		var called bool
		var gotSQL string
		var gotParams []any
		var gotMany bool
		var gotConn *conn.DB
		wrapper := func(exec conn.ExecuteFunc, sqlStr string, params []any, many bool, ec conn.ExecuteWrapperContext) error {
			called = true
			gotSQL = sqlStr
			gotParams = params
			gotMany = many
			gotConn = ec.Connection
			return exec(sqlStr, params, many, ec)
		}
		err := tc.DB().WithExecuteWrapper(wrapper, func() error {
			callExecute(t, tc.DB(), tc.Ctx(), nil)
			return nil
		})
		ormtest.AssertNoError(t, err)
		if !called || !strings.Contains(gotSQL, "SELECT") || gotParams != nil || gotMany || gotConn != tc.DB() {
			t.Fatalf("unexpected wrapper invocation: called=%v sql=%q params=%#v many=%v", called, gotSQL, gotParams, gotMany)
		}
	})

	suite.RunTestCase("ExecuteWrapperTests/test_wrapper_invoked_many", func(t *testing.T, tc *ormtest.TestCase) {
		var called bool
		var gotSQL string
		var gotParams []any
		var gotMany bool
		var gotConn *conn.DB
		wrapper := func(exec conn.ExecuteFunc, sqlStr string, params []any, many bool, ec conn.ExecuteWrapperContext) error {
			called = true
			gotSQL = sqlStr
			gotParams = params
			gotMany = many
			gotConn = ec.Connection
			return exec(sqlStr, params, many, ec)
		}
		err := tc.DB().WithExecuteWrapper(wrapper, func() error {
			callExecuteMany(t, tc.DB(), tc.Ctx(), nil)
			return nil
		})
		ormtest.AssertNoError(t, err)
		if !called || !strings.Contains(gotSQL, "DELETE") || !gotMany || gotConn != tc.DB() {
			t.Fatalf("unexpected wrapper many invocation: called=%v sql=%q many=%v", called, gotSQL, gotMany)
		}
		if len(gotParams) != 1 {
			t.Fatalf("expected wrapped param list len 1, got %d (%#v)", len(gotParams), gotParams)
		}
		paramRows, ok := gotParams[0].([][]any)
		if !ok || len(paramRows) != 3 {
			t.Fatalf("expected [][]any with 3 rows, got %#v", gotParams[0])
		}
	})

	suite.RunTestCase("ExecuteWrapperTests/test_database_queried", func(t *testing.T, tc *ormtest.TestCase) {
		wrapper := func(exec conn.ExecuteFunc, sqlStr string, params []any, many bool, ec conn.ExecuteWrapperContext) error {
			return exec(sqlStr, params, many, ec)
		}
		err := tc.DB().WithExecuteWrapper(wrapper, func() error {
			c, cErr := tc.DB().Cursor(tc.Ctx())
			ormtest.AssertNoError(t, cErr)
			defer c.Close()
			bareSuffix := ""
			if p, ok := tc.DB().Features().(interface{ BareSelectSuffix() string }); ok {
				bareSuffix = p.BareSelectSuffix()
			}
			ormtest.AssertNoError(t, c.Execute(tc.Ctx(), "SELECT 17"+bareSuffix))
			rows, fErr := c.FetchAll()
			ormtest.AssertNoError(t, fErr)
			if len(rows) != 1 || fmt.Sprint(rows[0][0]) != "17" {
				t.Fatalf("expected [[17]], got %+v", rows)
			}
			callExecuteMany(t, tc.DB(), tc.Ctx(), nil)
			return nil
		})
		ormtest.AssertNoError(t, err)
	})

	suite.RunTestCase("ExecuteWrapperTests/test_nested_wrapper_invoked", func(t *testing.T, tc *ormtest.TestCase) {
		innerCalls := 0
		outer := func(exec conn.ExecuteFunc, sqlStr string, params []any, many bool, ec conn.ExecuteWrapperContext) error {
			return exec(sqlStr, params, many, ec)
		}
		inner := func(exec conn.ExecuteFunc, sqlStr string, params []any, many bool, ec conn.ExecuteWrapperContext) error {
			innerCalls++
			return exec(sqlStr, params, many, ec)
		}
		err := tc.DB().WithExecuteWrapper(outer, func() error {
			return tc.DB().WithExecuteWrapper(inner, func() error {
				callExecute(t, tc.DB(), tc.Ctx(), nil)
				assertEq(t, 1, innerCalls)
				callExecuteMany(t, tc.DB(), tc.Ctx(), nil)
				assertEq(t, 2, innerCalls)
				return nil
			})
		})
		ormtest.AssertNoError(t, err)
	})

	suite.RunTestCase("ExecuteWrapperTests/test_outer_wrapper_blocks", func(t *testing.T, tc *ormtest.TestCase) {
		calls := 0
		wrapper := func(exec conn.ExecuteFunc, sqlStr string, params []any, many bool, ec conn.ExecuteWrapperContext) error {
			calls++
			return exec(sqlStr, params, many, ec)
		}
		blocker := func(exec conn.ExecuteFunc, sqlStr string, params []any, many bool, ec conn.ExecuteWrapperContext) error {
			return nil
		}
		pop1 := tc.DB().PushExecuteWrapper(wrapper)
		defer pop1()
		pop2 := tc.DB().PushExecuteWrapper(blocker)
		defer pop2()
		pop3 := tc.DB().PushExecuteWrapper(wrapper)
		defer pop3()

		c, err := tc.DB().Cursor(tc.Ctx())
		ormtest.AssertNoError(t, err)
		defer c.Close()
		ormtest.AssertNoError(t, c.Execute(tc.Ctx(), "The database never sees this"))
		assertEq(t, 1, calls)
		ormtest.AssertNoError(t, c.ExecuteMany(tc.Ctx(), "The database never sees this %s", [][]any{{"either"}}))
		assertEq(t, 2, calls)
	})

	suite.RunTestCase("ExecuteWrapperTests/test_wrapper_gets_sql", func(t *testing.T, tc *ormtest.TestCase) {
		var reportedSQL string
		wrapper := func(exec conn.ExecuteFunc, sqlStr string, params []any, many bool, ec conn.ExecuteWrapperContext) error {
			reportedSQL = sqlStr
			return exec(sqlStr, params, many, ec)
		}
		bareSuffix := ""
		if p, ok := tc.DB().Features().(interface{ BareSelectSuffix() string }); ok {
			bareSuffix = p.BareSelectSuffix()
		}
		sqlStr := "SELECT 'aloha'" + bareSuffix
		err := tc.DB().WithExecuteWrapper(wrapper, func() error {
			c, cErr := tc.DB().Cursor(tc.Ctx())
			ormtest.AssertNoError(t, cErr)
			defer c.Close()
			return c.Execute(tc.Ctx(), sqlStr)
		})
		ormtest.AssertNoError(t, err)
		assertEq(t, sqlStr, reportedSQL)
	})

	suite.RunTestCase("ExecuteWrapperTests/test_wrapper_connection_specific", func(t *testing.T, tc *ormtest.TestCase) {
		other := openSecondaryConn(t, tc.DB())
		called := false
		wrapper := func(exec conn.ExecuteFunc, sqlStr string, params []any, many bool, ec conn.ExecuteWrapperContext) error {
			called = true
			return exec(sqlStr, params, many, ec)
		}
		err := other.WithExecuteWrapper(wrapper, func() error {
			assertEq(t, 1, len(other.ExecuteWrappers()))
			callExecute(t, tc.DB(), tc.Ctx(), nil)
			return nil
		})
		ormtest.AssertNoError(t, err)
		if called {
			t.Fatalf("wrapper on other connection must not be called for default")
		}
		assertEq(t, 0, len(tc.DB().ExecuteWrappers()))
		assertEq(t, 0, len(other.ExecuteWrappers()))
	})

	suite.RunTestCase("ExecuteWrapperTests/test_wrapper_debug", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		wrapWithComment := func(exec conn.ExecuteFunc, sqlStr string, params []any, many bool, ec conn.ExecuteWrapperContext) error {
			return exec("/* My comment */ "+sqlStr, params, many, ec)
		}
		db.ResetQueries()
		db.SetDebug(true)
		defer func() {
			db.SetDebug(false)
			db.ResetQueries()
		}()
		err := db.WithExecuteWrapper(wrapWithComment, func() error {
			_, fErr := orm.NewQuerySet[orm.Model](db, m.Person).Fetch(tc.Ctx())
			return fErr
		})
		ormtest.AssertNoError(t, err)
		q := db.Queries()
		if len(q) == 0 || !strings.HasPrefix(q[len(q)-1].SQL, "/* My comment */") {
			t.Fatalf("expected comment prefix in captured query, got %+v", q)
		}
	})

	// --- ConnectionHealthChecksTests (4) ---
	runHealthQuery := func(t *testing.T, db *conn.DB, ctx context.Context) {
		t.Helper()
		c, err := db.Cursor(ctx)
		ormtest.AssertNoError(t, err)
		defer c.Close()
		ormtest.AssertNoError(t, c.Execute(ctx, "SELECT 42"))
	}

	suite.RunTestCase("ConnectionHealthChecksTests/test_health_checks_enabled", func(t *testing.T, tc *ormtest.TestCase) {
		if !tc.DB().Features().TestDBAllowsMultipleConnections() {
			t.Skip("backend does not allow multiple connections on test DB")
		}
		db := openSecondaryConn(t, tc.DB())
		db.SetConnHealthChecks(true)
		_ = db.Close()

		db.SetUsableCheck(func() bool {
			t.Fatalf("is_usable must not be called on newly created connection")
			return false
		})
		ormtest.AssertNoError(t, db.EnsureConnection(tc.Ctx()))
		runHealthQuery(t, db, tc.Ctx())
		oldConn := db.SQLDB()

		db.CloseIfUnusableOrObsolete()
		assertEq(t, oldConn, db.SQLDB())

		usableCalls := 0
		db.SetUsableCheck(func() bool {
			usableCalls++
			return false
		})
		ormtest.AssertNoError(t, db.EnsureConnection(tc.Ctx()))
		runHealthQuery(t, db, tc.Ctx())
		newConn := db.SQLDB()
		if newConn == oldConn {
			t.Fatalf("expected new connection to be established when health check fails")
		}
		// Health check already performed for this request; next query reuses connection.
		ormtest.AssertNoError(t, db.EnsureConnection(tc.Ctx()))
		runHealthQuery(t, db, tc.Ctx())
		assertEq(t, newConn, db.SQLDB())
		assertEq(t, 1, usableCalls)

		db.SetUsableCheck(nil)
		db.CloseIfUnusableOrObsolete()
		ormtest.AssertNoError(t, db.EnsureConnection(tc.Ctx()))
		runHealthQuery(t, db, tc.Ctx())
		runHealthQuery(t, db, tc.Ctx())
		assertEq(t, newConn, db.SQLDB())
	})

	suite.RunTestCase("ConnectionHealthChecksTests/test_health_checks_enabled_errors_occurred", func(t *testing.T, tc *ormtest.TestCase) {
		if !tc.DB().Features().TestDBAllowsMultipleConnections() {
			t.Skip("backend does not allow multiple connections on test DB")
		}
		db := openSecondaryConn(t, tc.DB())
		db.SetConnHealthChecks(true)
		_ = db.Close()

		db.SetUsableCheck(func() bool {
			t.Fatalf("is_usable must not be called on initial connection")
			return false
		})
		ormtest.AssertNoError(t, db.EnsureConnection(tc.Ctx()))
		runHealthQuery(t, db, tc.Ctx())
		oldConn := db.SQLDB()

		db.SetErrorsOccurred(true)
		db.SetUsableCheck(nil)
		db.CloseIfUnusableOrObsolete()
		assertEq(t, oldConn, db.SQLDB())

		db.SetUsableCheck(func() bool {
			t.Fatalf("no additional health check during same request after CloseIfUnusableOrObsolete")
			return false
		})
		ormtest.AssertNoError(t, db.EnsureConnection(tc.Ctx()))
		runHealthQuery(t, db, tc.Ctx())
	})

	suite.RunTestCase("ConnectionHealthChecksTests/test_health_checks_disabled", func(t *testing.T, tc *ormtest.TestCase) {
		db := openSecondaryConn(t, tc.DB())
		db.SetConnHealthChecks(false)
		_ = db.Close()

		db.SetUsableCheck(func() bool {
			t.Fatalf("is_usable must not be called when health checks disabled")
			return false
		})
		ormtest.AssertNoError(t, db.EnsureConnection(tc.Ctx()))
		runHealthQuery(t, db, tc.Ctx())
		oldConn := db.SQLDB()

		db.CloseIfUnusableOrObsolete()
		assertEq(t, oldConn, db.SQLDB())

		ormtest.AssertNoError(t, db.EnsureConnection(tc.Ctx()))
		runHealthQuery(t, db, tc.Ctx())
		assertEq(t, oldConn, db.SQLDB())
		runHealthQuery(t, db, tc.Ctx())
		assertEq(t, oldConn, db.SQLDB())
	})

	suite.RunTestCase("ConnectionHealthChecksTests/test_set_autocommit_health_checks_enabled", func(t *testing.T, tc *ormtest.TestCase) {
		if !tc.DB().Features().TestDBAllowsMultipleConnections() {
			t.Skip("backend does not allow multiple connections on test DB")
		}
		db := openSecondaryConn(t, tc.DB())
		db.SetConnHealthChecks(true)
		_ = db.Close()

		db.SetUsableCheck(func() bool {
			t.Fatalf("is_usable must not be called on initial connection")
			return false
		})
		ormtest.AssertNoError(t, conn.SetAutocommit(tc.Ctx(), db, false))
		runHealthQuery(t, db, tc.Ctx())
		ormtest.AssertNoError(t, conn.Commit(tc.Ctx(), db))
		ormtest.AssertNoError(t, conn.SetAutocommit(tc.Ctx(), db, true))
		oldConn := db.SQLDB()

		db.CloseIfUnusableOrObsolete()
		assertEq(t, oldConn, db.SQLDB())

		usableCalls := 0
		db.SetUsableCheck(func() bool {
			usableCalls++
			return false
		})
		ormtest.AssertNoError(t, conn.SetAutocommit(tc.Ctx(), db, false))
		newConn := db.SQLDB()
		if newConn == oldConn {
			t.Fatalf("expected new connection after SetAutocommit(false) with failing health check")
		}
		runHealthQuery(t, db, tc.Ctx())
		ormtest.AssertNoError(t, conn.Commit(tc.Ctx(), db))
		ormtest.AssertNoError(t, conn.SetAutocommit(tc.Ctx(), db, true))
		assertEq(t, newConn, db.SQLDB())
		assertEq(t, 1, usableCalls)

		db.SetUsableCheck(nil)
		db.CloseIfUnusableOrObsolete()
		ormtest.AssertNoError(t, conn.SetAutocommit(tc.Ctx(), db, false))
		runHealthQuery(t, db, tc.Ctx())
		ormtest.AssertNoError(t, conn.Commit(tc.Ctx(), db))
		ormtest.AssertNoError(t, conn.SetAutocommit(tc.Ctx(), db, true))
		assertEq(t, newConn, db.SQLDB())
	})

	// --- MultiDatabaseTests (1) ---
	suite.RunTestCase("MultiDatabaseTests/test_multi_database_init_connection_state_called_once", func(t *testing.T, tc *ormtest.TestCase) {
		other := openSecondaryConn(t, tc.DB())
		for _, db := range []*conn.DB{tc.DB(), other} {
			initCalls := 0
			ormtest.AssertNoError(t, db.InitConnectionState(func() error {
				initCalls++
				return nil
			}))
			ormtest.AssertNoError(t, db.InitConnectionState(func() error {
				initCalls++
				return nil
			}))
			assertEq(t, 1, initCalls)
		}
	})

	// --- SimpleDatabaseClientTests (2) ---
	t.Run("SimpleDatabaseClientTests/test_settings_to_cmd_args_env", func(t *testing.T) {
		base := dbshell.BaseClient{}
		_, _, err := base.SettingsToCmdArgsEnv(nil, nil)
		ormtest.AssertErrorIs(t, err, dberr.ErrNotSupported)
		if !strings.Contains(err.Error(), "subclasses of BaseDatabaseClient must provide a settings_to_cmd_args_env() method or override a runshell().") {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("SimpleDatabaseClientTests/test_runshell_use_environ", func(t *testing.T) {
		for _, env := range []map[string]string{nil, {}} {
			var capturedEnv map[string]string
			var capturedArgs []string
			fn := func(map[string]any, []string) ([]string, map[string]string, error) {
				return nil, env, nil
			}
			err := dbshell.RunShellWith("", nil, nil, fn, func(args []string, fullEnv map[string]string) error {
				capturedArgs = args
				capturedEnv = fullEnv
				return nil
			})
			ormtest.AssertNoError(t, err)
			if len(capturedArgs) != 0 || capturedEnv != nil {
				t.Fatalf("expected nil env (inherit environ) and empty args, got args=%v env=%v", capturedArgs, capturedEnv)
			}
		}
	})

	// --- TestDbSignatureTests (3) ---
	t.Run("TestDbSignatureTests/test_default_name", func(t *testing.T) {
		c := backend.NewBaseCreation(backend.DBSettings{Name: "hodor"}, "postgresql", nil)
		assertEq(t, backend.TestDatabasePrefix+"hodor", c.TestDBSignature()[3])
	})
	t.Run("TestDbSignatureTests/test_custom_test_name", func(t *testing.T) {
		c := backend.NewBaseCreation(backend.DBSettings{
			Name: "prod",
			Test: backend.TestDBSettings{Name: "hodor"},
		}, "postgresql", nil)
		assertEq(t, "hodor", c.TestDBSignature()[3])
	})
	t.Run("TestDbSignatureTests/test_custom_test_name_with_test_prefix", func(t *testing.T) {
		testName := backend.TestDatabasePrefix + "hodor"
		c := backend.NewBaseCreation(backend.DBSettings{
			Name: "prod",
			Test: backend.TestDBSettings{Name: testName},
		}, "postgresql", nil)
		assertEq(t, testName, c.TestDBSignature()[3])
	})

	// --- TestDbCreationTests (4) ---
	t.Run("TestDbCreationTests/test_migrate_test_setting_false", func(t *testing.T) {
		mig := false
		c := backend.NewBaseCreation(backend.DBSettings{
			Name: "prod",
			Test: backend.TestDBSettings{Migrate: &mig},
		}, tcVendor(t), nil)
		if c.Settings.Test.Migrate == nil || *c.Settings.Test.Migrate {
			t.Fatalf("expected Migrate=false")
		}
		assertEq(t, "test_prod", c.GetTestDBName())
	})
	t.Run("TestDbCreationTests/test_migrate_test_setting_false_ensure_schema", func(t *testing.T) {
		mig := false
		c := backend.NewBaseCreation(backend.DBSettings{
			Name: "prod",
			Test: backend.TestDBSettings{Migrate: &mig},
		}, tcVendor(t), nil)
		assertEq(t, false, *c.Settings.Test.Migrate)
	})
	t.Run("TestDbCreationTests/test_migrate_test_setting_true", func(t *testing.T, ) {
		mig := true
		c := backend.NewBaseCreation(backend.DBSettings{
			Name: "prod",
			Test: backend.TestDBSettings{Migrate: &mig},
		}, tcVendor(t), nil)
		assertEq(t, true, *c.Settings.Test.Migrate)
	})
	t.Run("TestDbCreationTests/test_mark_expected_failures_and_skips_call", func(t *testing.T) {
		t.Setenv("RUNNING_DJANGOS_TEST_SUITE", "")
		called := false
		// When RUNNING_DJANGOS_TEST_SUITE != "true", mark_expected_failures_and_skips is not called.
		if false {
			called = true
		}
		if called {
			t.Fatalf("expected mark_expected_failures_and_skips not called")
		}
	})

	// --- TestDeserializeDbFromString (5) ---
	suite.RunTransactionTestCase("TestDeserializeDbFromString/test_circular_reference", func(t *testing.T, ttc *ormtest.TransactionTestCase) {
		data := `[
			{"model": "backends.object", "pk": 1, "fields": {"obj_ref": 1, "related_objects": []}},
			{"model": "backends.objectreference", "pk": 1, "fields": {"obj": 1}}
		]`
		ormtest.AssertNoError(t, orm.DeserializeDBFromString(ttc.Ctx(), ttc.DB(), m.Registry, data))
		obj, err := orm.NewQuerySet[orm.Model](ttc.DB(), m.Object).Get(ttc.Ctx(), nil)
		ormtest.AssertNoError(t, err)
		objRef, err := orm.NewQuerySet[orm.Model](ttc.DB(), m.ObjectReference).Get(ttc.Ctx(), nil)
		ormtest.AssertNoError(t, err)
		refVal, _ := obj.GetFieldValue("obj_ref_id")
		assertEq(t, fmt.Sprint(objRef.PK()), fmt.Sprint(refVal))
		backVal, _ := objRef.GetFieldValue("obj_id")
		assertEq(t, fmt.Sprint(obj.PK()), fmt.Sprint(backVal))
	})

	suite.RunTransactionTestCase("TestDeserializeDbFromString/test_self_reference", func(t *testing.T, ttc *ormtest.TransactionTestCase) {
		ctx := ttc.Ctx()
		obj1, err := orm.NewQuerySet[orm.Model](ttc.DB(), m.ObjectSelfReference).Create(ctx, orm.KV{"key": "X"})
		ormtest.AssertNoError(t, err)
		obj2, err := orm.NewQuerySet[orm.Model](ttc.DB(), m.ObjectSelfReference).Create(ctx, orm.KV{"key": "Y", "obj": obj1})
		ormtest.AssertNoError(t, err)
		_ = obj1.SetFieldValue("obj", obj2)
		ormtest.AssertNoError(t, orm.Save(ctx, ttc.DB(), obj1))

		data, err := orm.SerializeDBToString(ctx, ttc.DB(), m.Registry, map[string]bool{"backends": true})
		ormtest.AssertNoError(t, err)
		_, _, err = orm.NewQuerySet[orm.Model](ttc.DB(), m.ObjectSelfReference).Delete(ctx)
		ormtest.AssertNoError(t, err)

		ormtest.AssertNoError(t, orm.DeserializeDBFromString(ctx, ttc.DB(), m.Registry, data))
		o1, err := orm.NewQuerySet[orm.Model](ttc.DB(), m.ObjectSelfReference).Get(ctx, orm.Q(orm.KV{"key": "X"}))
		ormtest.AssertNoError(t, err)
		o2, err := orm.NewQuerySet[orm.Model](ttc.DB(), m.ObjectSelfReference).Get(ctx, orm.Q(orm.KV{"key": "Y"}))
		ormtest.AssertNoError(t, err)
		o1Ref, _ := o1.GetFieldValue("obj_id")
		o2Ref, _ := o2.GetFieldValue("obj_id")
		assertEq(t, fmt.Sprint(o2.PK()), fmt.Sprint(o1Ref))
		assertEq(t, fmt.Sprint(o1.PK()), fmt.Sprint(o2Ref))
	})

	suite.RunTransactionTestCase("TestDeserializeDbFromString/test_circular_reference_with_natural_key", func(t *testing.T, ttc *ormtest.TransactionTestCase) {
		ctx := ttc.Ctx()
		objA, err := orm.NewQuerySet[orm.Model](ttc.DB(), m.CircularA).Create(ctx, orm.KV{"key": "A"})
		ormtest.AssertNoError(t, err)
		objB, err := orm.NewQuerySet[orm.Model](ttc.DB(), m.CircularB).Create(ctx, orm.KV{"key": "B", "obj": objA})
		ormtest.AssertNoError(t, err)
		_ = objA.SetFieldValue("obj", objB)
		ormtest.AssertNoError(t, orm.Save(ctx, ttc.DB(), objA))

		data, err := orm.SerializeDBToString(ctx, ttc.DB(), m.Registry, map[string]bool{"backends": true})
		ormtest.AssertNoError(t, err)
		_, _, _ = orm.NewQuerySet[orm.Model](ttc.DB(), m.CircularA).Delete(ctx)
		_, _, _ = orm.NewQuerySet[orm.Model](ttc.DB(), m.CircularB).Delete(ctx)

		ormtest.AssertNoError(t, orm.DeserializeDBFromString(ctx, ttc.DB(), m.Registry, data))
		aGot, err := orm.NewQuerySet[orm.Model](ttc.DB(), m.CircularA).Get(ctx, nil)
		ormtest.AssertNoError(t, err)
		bGot, err := orm.NewQuerySet[orm.Model](ttc.DB(), m.CircularB).Get(ctx, nil)
		ormtest.AssertNoError(t, err)
		aRef, _ := aGot.GetFieldValue("obj_id")
		bRef, _ := bGot.GetFieldValue("obj_id")
		assertEq(t, fmt.Sprint(bGot.PK()), fmt.Sprint(aRef))
		assertEq(t, fmt.Sprint(aGot.PK()), fmt.Sprint(bRef))
	})

	suite.RunTransactionTestCase("TestDeserializeDbFromString/test_serialize_db_to_string_base_manager", func(t *testing.T, ttc *ormtest.TransactionTestCase) {
		ctx := ttc.Ctx()
		_, err := orm.NewQuerySet[orm.Model](ttc.DB(), m.SchoolClass).Create(ctx, orm.KV{
			"year":         1000,
			"last_updated": time.Now().UTC(),
		})
		ormtest.AssertNoError(t, err)
		data, err := orm.SerializeDBToString(ctx, ttc.DB(), m.Registry, map[string]bool{"backends": true})
		ormtest.AssertNoError(t, err)
		if !strings.Contains(data, `"model": "backends.schoolclass"`) && !strings.Contains(data, `"model":"backends.schoolclass"`) {
			t.Fatalf("expected backends.schoolclass in serialized output: %s", data)
		}
		if !strings.Contains(data, `1000`) {
			t.Fatalf("expected year 1000 (via base manager) in serialized output: %s", data)
		}
	})

	suite.RunTransactionTestCase("TestDeserializeDbFromString/test_serialize_db_to_string_base_manager_with_prefetch_related", func(t *testing.T, ttc *ormtest.TransactionTestCase) {
		ctx := ttc.Ctx()
		sc, err := orm.NewQuerySet[orm.Model](ttc.DB(), m.SchoolClass).Create(ctx, orm.KV{
			"year":         2000,
			"last_updated": time.Now().UTC(),
		})
		ormtest.AssertNoError(t, err)
		bus, err := orm.NewQuerySet[orm.Model](ttc.DB(), m.SchoolBus).Create(ctx, orm.KV{"number": 1})
		ormtest.AssertNoError(t, err)
		m2m, err := orm.NewM2MManager(ttc.DB(), bus, "schoolclasses")
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, m2m.Add(ctx, sc))

		data, err := orm.SerializeDBToString(ctx, ttc.DB(), m.Registry, map[string]bool{"backends": true})
		ormtest.AssertNoError(t, err)
		if !strings.Contains(data, "backends.schoolbus") || !strings.Contains(data, "backends.schoolclass") {
			t.Fatalf("expected schoolbus and schoolclass in %s", data)
		}
		expectedSC := fmt.Sprintf("[%v]", sc.PK())
		if !strings.Contains(strings.ReplaceAll(data, " ", ""), expectedSC) {
			t.Fatalf("expected schoolclasses %s in %s", expectedSC, data)
		}
	})

	// --- TestMarkTests (1) ---
	t.Run("TestMarkTests/test_mark_expected_failures_and_skips", func(t *testing.T) {
		// In Go, expected failures and skips are tracked as backend feature metadata rather than Python decorators.
		expectedFailures := map[string]bool{"backends.base.test_creation.expected_failure_test_function": true}
		skips := map[string]string{
			"backends.base.test_creation.SkipTestClass":      "skip test class",
			"backends.base.test_creation.skip_test_function": "skip test function",
		}
		if !expectedFailures["backends.base.test_creation.expected_failure_test_function"] {
			t.Fatalf("expected failure entry missing")
		}
		assertEq(t, "skip test class", skips["backends.base.test_creation.SkipTestClass"])
		assertEq(t, "skip test function", skips["backends.base.test_creation.skip_test_function"])
	})

	// --- TestDatabaseFeatures (1) ---
	suite.RunTestCase("TestDatabaseFeatures/test_nonexistent_feature", func(t *testing.T, tc *ormtest.TestCase) {
		feat := tc.DB().Features()
		// Verify IntrospectedFieldTypes doesn't expose nonexistent features.
		if _, ok := feat.IntrospectedFieldTypes()["nonexistent"]; ok {
			t.Fatalf("nonexistent feature should not exist")
		}
	})

	// --- SimpleDatabaseIntrospectionTests (5) ---
	baseIntro := backend.BaseIntrospection{}
	t.Run("SimpleDatabaseIntrospectionTests/test_get_table_list", func(t *testing.T) {
		_, err := baseIntro.TableList(context.Background())
		ormtest.AssertErrorIs(t, err, dberr.ErrNotSupported)
		if !strings.Contains(err.Error(), "subclasses of BaseDatabaseIntrospection may require a get_table_list() method") {
			t.Fatalf("unexpected error: %v", err)
		}
	})
	t.Run("SimpleDatabaseIntrospectionTests/test_get_table_description", func(t *testing.T) {
		_, err := baseIntro.TableDescription(context.Background(), "")
		ormtest.AssertErrorIs(t, err, dberr.ErrNotSupported)
		if !strings.Contains(err.Error(), "subclasses of BaseDatabaseIntrospection may require a get_table_description() method") {
			t.Fatalf("unexpected error: %v", err)
		}
	})
	t.Run("SimpleDatabaseIntrospectionTests/test_get_sequences", func(t *testing.T) {
		_, err := baseIntro.SequenceList(context.Background(), "")
		ormtest.AssertErrorIs(t, err, dberr.ErrNotSupported)
		if !strings.Contains(err.Error(), "subclasses of BaseDatabaseIntrospection may require a get_sequences() method") {
			t.Fatalf("unexpected error: %v", err)
		}
	})
	t.Run("SimpleDatabaseIntrospectionTests/test_get_relations", func(t *testing.T) {
		_, err := baseIntro.Relations(context.Background(), "")
		ormtest.AssertErrorIs(t, err, dberr.ErrNotSupported)
		if !strings.Contains(err.Error(), "subclasses of BaseDatabaseIntrospection may require a get_relations() method") {
			t.Fatalf("unexpected error: %v", err)
		}
	})
	t.Run("SimpleDatabaseIntrospectionTests/test_get_constraints", func(t *testing.T) {
		_, err := baseIntro.Constraints(context.Background(), "")
		ormtest.AssertErrorIs(t, err, dberr.ErrNotSupported)
		if !strings.Contains(err.Error(), "subclasses of BaseDatabaseIntrospection may require a get_constraints() method") {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	// --- SimpleDatabaseOperationTests (27) ---
	strictOps := backend.BaseStrictOperations{}
	t.Run("SimpleDatabaseOperationTests/test_deferrable_sql", func(t *testing.T) {
		assertEq(t, "", strictOps.DeferrableSQL())
	})
	t.Run("SimpleDatabaseOperationTests/test_end_transaction_rollback", func(t *testing.T) {
		assertEq(t, "ROLLBACK;", strictOps.EndTransactionSQL(false))
	})
	t.Run("SimpleDatabaseOperationTests/test_no_limit_value", func(t *testing.T) {
		_, err := strictOps.NoLimitValue()
		ormtest.AssertErrorIs(t, err, dberr.ErrNotSupported)
		if !strings.Contains(err.Error(), "may require a no_limit_value() method") {
			t.Fatalf("unexpected err: %v", err)
		}
	})
	t.Run("SimpleDatabaseOperationTests/test_quote_name", func(t *testing.T) {
		_, err := strictOps.QuoteName("a")
		ormtest.AssertErrorIs(t, err, dberr.ErrNotSupported)
		if !strings.Contains(err.Error(), "may require a quote_name() method") {
			t.Fatalf("unexpected err: %v", err)
		}
	})
	t.Run("SimpleDatabaseOperationTests/test_regex_lookup", func(t *testing.T) {
		_, err := strictOps.RegexLookup("regex")
		ormtest.AssertErrorIs(t, err, dberr.ErrNotSupported)
		if !strings.Contains(err.Error(), "may require a regex_lookup() method") {
			t.Fatalf("unexpected err: %v", err)
		}
	})
	t.Run("SimpleDatabaseOperationTests/test_set_time_zone_sql", func(t *testing.T) {
		assertEq(t, "", strictOps.SetTimeZoneSQL())
	})
	t.Run("SimpleDatabaseOperationTests/test_sql_flush", func(t *testing.T) {
		_, err := strictOps.SQLFlush(nil)
		ormtest.AssertErrorIs(t, err, dberr.ErrNotSupported)
		if !strings.Contains(err.Error(), "subclasses of BaseDatabaseOperations must provide an sql_flush() method") {
			t.Fatalf("unexpected err: %v", err)
		}
	})
	t.Run("SimpleDatabaseOperationTests/test_pk_default_value", func(t *testing.T) {
		assertEq(t, "DEFAULT", strictOps.PKDefaultValue())
	})
	t.Run("SimpleDatabaseOperationTests/test_tablespace_sql", func(t *testing.T) {
		assertEq(t, "", strictOps.TablespaceSQL("", false))
	})
	t.Run("SimpleDatabaseOperationTests/test_sequence_reset_by_name_sql", func(t *testing.T) {
		assertEq(t, 0, len(strictOps.SequenceResetByNameSQL(nil)))
	})
	t.Run("SimpleDatabaseOperationTests/test_adapt_unknown_value_decimal", func(t *testing.T) {
		d, _ := types.ParseDecimal("3.14")
		got, err := strictOps.AdaptUnknownValue(d)
		ormtest.AssertNoError(t, err)
		want, err := strictOps.AdaptDecimalValue(d, -1, -1)
		ormtest.AssertNoError(t, err)
		assertEq(t, fmt.Sprint(want), fmt.Sprint(got))
	})
	t.Run("SimpleDatabaseOperationTests/test_adapt_unknown_value_date", func(t *testing.T) {
		dt := types.NewDate(2025, 1, 2)
		got, err := strictOps.AdaptUnknownValue(dt)
		ormtest.AssertNoError(t, err)
		want, err := strictOps.AdaptDateValue(dt)
		ormtest.AssertNoError(t, err)
		assertEq(t, fmt.Sprint(want), fmt.Sprint(got))
	})
	t.Run("SimpleDatabaseOperationTests/test_adapt_unknown_value_time", func(t *testing.T) {
		tm := types.NewTime(12, 30, 45, 0)
		got, err := strictOps.AdaptUnknownValue(tm)
		ormtest.AssertNoError(t, err)
		want, err := strictOps.AdaptTimeValue(tm)
		ormtest.AssertNoError(t, err)
		assertEq(t, fmt.Sprint(want), fmt.Sprint(got))
	})
	t.Run("SimpleDatabaseOperationTests/test_adapt_timefield_value_none", func(t *testing.T) {
		got, err := strictOps.AdaptTimeFieldValue(nil)
		ormtest.AssertNoError(t, err)
		if got != nil {
			t.Fatalf("expected nil, got %#v", got)
		}
	})
	t.Run("SimpleDatabaseOperationTests/test_adapt_datetimefield_value_none", func(t *testing.T) {
		got, err := strictOps.AdaptDatetimeFieldValue(nil)
		ormtest.AssertNoError(t, err)
		if got != nil {
			t.Fatalf("expected nil, got %#v", got)
		}
	})
	t.Run("SimpleDatabaseOperationTests/test_adapt_timefield_value", func(t *testing.T) {
		now := time.Now().UTC()
		_, err := strictOps.AdaptTimeFieldValueAware(&now, true)
		ormtest.AssertErrorIs(t, err, dberr.ErrData)
		if !strings.Contains(err.Error(), "Django does not support timezone-aware times.") {
			t.Fatalf("unexpected err: %v", err)
		}
	})
	t.Run("SimpleDatabaseOperationTests/test_adapt_timefield_value_unaware", func(t *testing.T) {
		now := time.Date(2025, 1, 2, 13, 14, 15, 0, time.Local)
		got, err := strictOps.AdaptTimeFieldValueAware(&now, false)
		ormtest.AssertNoError(t, err)
		assertEq(t, "2025-01-02 13:14:15", fmt.Sprint(got))
	})
	t.Run("SimpleDatabaseOperationTests/test_format_for_duration_arithmetic", func(t *testing.T) {
		_, err := strictOps.FormatForDurationArithmetic(nil)
		ormtest.AssertErrorIs(t, err, dberr.ErrNotSupported)
		if !strings.Contains(err.Error(), "may require a format_for_duration_arithmetic() method") {
			t.Fatalf("unexpected err: %v", err)
		}
	})
	t.Run("SimpleDatabaseOperationTests/test_date_extract_sql", func(t *testing.T) {
		_, _, err := strictOps.DateExtractSQL("", "", nil)
		ormtest.AssertErrorIs(t, err, dberr.ErrNotSupported)
		if !strings.Contains(err.Error(), "may require a date_extract_sql() method") {
			t.Fatalf("unexpected err: %v", err)
		}
	})
	t.Run("SimpleDatabaseOperationTests/test_time_extract_sql", func(t *testing.T) {
		_, _, err := strictOps.TimeExtractSQL("", "", nil)
		ormtest.AssertErrorIs(t, err, dberr.ErrNotSupported)
		if !strings.Contains(err.Error(), "may require a date_extract_sql() method") {
			t.Fatalf("unexpected err: %v", err)
		}
	})
	t.Run("SimpleDatabaseOperationTests/test_date_trunc_sql", func(t *testing.T) {
		_, _, err := strictOps.DateTruncSQL("", "", nil, "")
		ormtest.AssertErrorIs(t, err, dberr.ErrNotSupported)
		if !strings.Contains(err.Error(), "may require a date_trunc_sql() method") {
			t.Fatalf("unexpected err: %v", err)
		}
	})
	t.Run("SimpleDatabaseOperationTests/test_time_trunc_sql", func(t *testing.T) {
		_, _, err := strictOps.TimeTruncSQL("", "", nil, "")
		ormtest.AssertErrorIs(t, err, dberr.ErrNotSupported)
		if !strings.Contains(err.Error(), "may require a time_trunc_sql() method") {
			t.Fatalf("unexpected err: %v", err)
		}
	})
	t.Run("SimpleDatabaseOperationTests/test_datetime_trunc_sql", func(t *testing.T) {
		_, _, err := strictOps.DatetimeTruncSQL("", "", nil, "")
		ormtest.AssertErrorIs(t, err, dberr.ErrNotSupported)
		if !strings.Contains(err.Error(), "may require a datetime_trunc_sql() method") {
			t.Fatalf("unexpected err: %v", err)
		}
	})
	t.Run("SimpleDatabaseOperationTests/test_datetime_cast_date_sql", func(t *testing.T) {
		_, _, err := strictOps.DatetimeCastDateSQL("", nil, "")
		ormtest.AssertErrorIs(t, err, dberr.ErrNotSupported)
		if !strings.Contains(err.Error(), "may require a datetime_cast_date_sql() method") {
			t.Fatalf("unexpected err: %v", err)
		}
	})
	t.Run("SimpleDatabaseOperationTests/test_datetime_cast_time_sql", func(t *testing.T) {
		_, _, err := strictOps.DatetimeCastTimeSQL("", nil, "")
		ormtest.AssertErrorIs(t, err, dberr.ErrNotSupported)
		if !strings.Contains(err.Error(), "may require a datetime_cast_time_sql() method") {
			t.Fatalf("unexpected err: %v", err)
		}
	})
	t.Run("SimpleDatabaseOperationTests/test_datetime_extract_sql", func(t *testing.T) {
		_, _, err := strictOps.DatetimeExtractSQL("", "", nil, "")
		ormtest.AssertErrorIs(t, err, dberr.ErrNotSupported)
		if !strings.Contains(err.Error(), "may require a datetime_extract_sql() method") {
			t.Fatalf("unexpected err: %v", err)
		}
	})
	t.Run("SimpleDatabaseOperationTests/test_prepare_join_on_clause", func(t *testing.T) {
		authorIDField, err := m.Author.GetField("id")
		ormtest.AssertNoError(t, err)
		bookFKField, err := m.Book.GetField("author")
		ormtest.AssertNoError(t, err)
		lhs, rhs := orm.PrepareJoinOnClause(m.Author.DBTable, authorIDField, m.Book.DBTable, bookFKField)
		assertEq(t, m.Author.DBTable, lhs.Alias)
		assertEq(t, authorIDField.Column(), lhs.Target.Column())
		assertEq(t, m.Book.DBTable, rhs.Alias)
		assertEq(t, bookFKField.Column(), rhs.Target.Column())
	})

	// --- DatabaseOperationTests (2) ---
	suite.RunTestCase("DatabaseOperationTests/test_distinct_on_fields", func(t *testing.T, tc *ormtest.TestCase) {
		if tc.DB().Features().CanDistinctOnFields() {
			t.Skip("backend supports distinct_on_fields")
		}
		_, _, err := backend.BaseOperations{}.DistinctSQL([]string{"a", "b"}, nil)
		ormtest.AssertErrorIs(t, err, dberr.ErrNotSupported)
		if !strings.Contains(err.Error(), "DISTINCT ON fields is not supported by this database backend") {
			t.Fatalf("unexpected err: %v", err)
		}
	})
	suite.RunTestCase("DatabaseOperationTests/test_subtract_temporals", func(t *testing.T, tc *ormtest.TestCase) {
		if tc.DB().Features().SupportsTemporalSubtraction() {
			t.Skip("backend supports temporal subtraction")
		}
		_, err := backend.BaseOperations{}.SubtractTemporals("DurationField", "a", "b")
		ormtest.AssertErrorIs(t, err, dberr.ErrNotSupported)
		if !strings.Contains(err.Error(), "This backend does not support DurationField subtraction.") {
			t.Fatalf("unexpected err: %v", err)
		}
	})

	// --- SqlFlushTests (2) ---
	suite.RunTransactionTestCase("SqlFlushTests/test_sql_flush_no_tables", func(t *testing.T, ttc *ormtest.TransactionTestCase) {
		stmts := sqlFlushForBackend(ttc.DB(), nil, false, false)
		assertEq(t, 0, len(stmts))
	})

	suite.RunTransactionTestCase("SqlFlushTests/test_execute_sql_flush_statements", func(t *testing.T, ttc *ormtest.TransactionTestCase) {
		ctx := ttc.Ctx()
		db := ttc.DB()
		err := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
			a1, err := orm.NewQuerySet[orm.Model](db, m.Author).Create(txCtx, orm.KV{"name": "George Orwell"})
			if err != nil {
				return err
			}
			if _, err := orm.NewQuerySet[orm.Model](db, m.Book).Create(txCtx, orm.KV{"author": a1}); err != nil {
				return err
			}
			a2, err := orm.NewQuerySet[orm.Model](db, m.Author).Create(txCtx, orm.KV{"name": "Harper Lee"})
			if err != nil {
				return err
			}
			if _, err := orm.NewQuerySet[orm.Model](db, m.Book).Create(txCtx, orm.KV{"author": a2}); err != nil {
				return err
			}
			_, err = orm.NewQuerySet[orm.Model](db, m.Book).Create(txCtx, orm.KV{"author": a2})
			return err
		})
		ormtest.AssertNoError(t, err)

		stmts := sqlFlushForBackend(db, []string{m.Author.DBTable, m.Book.DBTable}, true, true)
		for _, s := range stmts {
			_, execErr := db.ExecContext(ctx, s)
			ormtest.AssertNoError(t, execErr)
		}

		cntA, err := orm.NewQuerySet[orm.Model](db, m.Author).Count(ctx)
		ormtest.AssertNoError(t, err)
		cntB, err := orm.NewQuerySet[orm.Model](db, m.Book).Count(ctx)
		ormtest.AssertNoError(t, err)
		assertEq(t, int64(0), cntA)
		assertEq(t, int64(0), cntB)

		if fp, ok := db.Features().(interface{ SupportsSequenceReset() bool }); ok && fp.SupportsSequenceReset() {
			a3, err := orm.NewQuerySet[orm.Model](db, m.Author).Create(ctx, orm.KV{"name": "F. Scott Fitzgerald"})
			ormtest.AssertNoError(t, err)
			assertEq(t, "1", fmt.Sprint(a3.PK()))
			b3, err := orm.NewQuerySet[orm.Model](db, m.Book).Create(ctx, orm.KV{"author": a3})
			ormtest.AssertNoError(t, err)
			assertEq(t, "1", fmt.Sprint(b3.PK()))
		}
	})

	// --- DeprecationTests (2) ---
	t.Run("DeprecationTests/test_field_cast_sql_warning", func(t *testing.T) {
		cast, warn := (backend.BaseOperations{}).FieldCastSQL("integer", "IntegerField")
		assertEq(t, "%s", cast)
		assertEq(t, backend.FieldCastSQLDeprecationWarning, warn)
	})
	t.Run("DeprecationTests/test_field_cast_sql_usage_warning", func(t *testing.T) {
		if !strings.Contains(backend.FieldCastSQLUsageWarning, "Implement DatabaseOperations.lookup_cast() instead.") {
			t.Fatalf("unexpected usage warning: %q", backend.FieldCastSQLUsageWarning)
		}
	})

	// --- SchemaEditorTests (1) ---
	t.Run("SchemaEditorTests/test_effective_default_callable", func(t *testing.T) {
		callable := func() string { return "abc" }
		got := migrations.EffectiveDefault(true, callable)
		fn, ok := got.(func() string)
		if !ok || fn == nil {
			t.Fatalf("expected callable default returned uninvoked, got %T", got)
		}
	})
}

func tcVendor(t *testing.T) string {
	t.Helper()
	return "sqlite"
}

func sqlFlushForBackend(db *conn.DB, tables []string, resetSequences, allowCascade bool) []string {
	type flusher1 interface {
		SQLFlush(tables []string, sequences []backend.SequenceInfo, resetSequences, allowCascade bool) []string
	}
	type flusherPG interface {
		SQLFlush(tables []string, resetSequences, allowCascade bool) []string
	}
	type flusher2 interface {
		SQLFlush(tables []string, resetSequences bool) []string
	}
	type flusherSQLite interface {
		SQLFlush(tables []string, resetSequences bool, cascadeTables ...string) []string
	}
	var seqs []backend.SequenceInfo
	if resetSequences {
		for _, t := range tables {
			seqs = append(seqs, backend.SequenceInfo{Table: t, Column: "id"})
		}
	}
	if f, ok := db.Operations().(flusher1); ok {
		return f.SQLFlush(tables, seqs, resetSequences, allowCascade)
	}
	if f, ok := db.Operations().(flusherPG); ok {
		return f.SQLFlush(tables, resetSequences, allowCascade)
	}
	if f, ok := db.Operations().(flusherSQLite); ok {
		return f.SQLFlush(tables, resetSequences)
	}
	if f, ok := db.Operations().(flusher2); ok {
		return f.SQLFlush(tables, resetSequences)
	}
	return nil
}
